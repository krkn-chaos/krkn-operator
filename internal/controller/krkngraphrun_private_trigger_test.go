/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"errors"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/registry"
	"github.com/krkn-chaos/krkn-operator/pkg/signatureverification"
	krknctlconfig "github.com/krkn-chaos/krknctl/pkg/config"
	krknctlmodels "github.com/krkn-chaos/krknctl/pkg/provider/models"
	"github.com/krkn-chaos/krknctl/pkg/verify"
)

// privateTriggerGraphRun builds a one-node trigger graph run whose trigger
// image comes from the selected private registry "corp".
func privateTriggerGraphRun() *krknv1alpha1.KrknGraphRun {
	return &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "private-trigger-graphrun",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"node-1": {
					NodeType: krknv1alpha1.GraphNodeTypeTrigger,
					Scenario: privateReference(krknv1alpha1.GraphNodeTypeTrigger, "corp"),
				},
			},
			TargetRequestID: "test-target",
			TargetClusters:  map[string][]string{"local": {"cluster1"}},
		},
		Status: krknv1alpha1.KrknGraphRunStatus{
			Phase: "Running",
			NodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "node-1", Phase: "Pending"},
			},
		},
	}
}

// privateTriggerRegistrySecret builds the registry Secret "corp" accepted by
// resolvePrivateRegistry.
func privateTriggerRegistrySecret() *corev1.Secret {
	auth, err := registry.BuildDockerConfigJSON("registry.example:5000", "synthetic-user", "synthetic-password")
	if err != nil {
		panic(err)
	}
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "corp",
			Namespace:   "default",
			Labels:      registry.BuildRegistryLabels(registry.AuthTypePassword, nil, false),
			Annotations: registry.BuildRegistryAnnotations("registry.example:5000", "team/shared", "", false, false, "test"),
		},
		Type: corev1.SecretTypeDockerConfigJson,
		Data: map[string][]byte{corev1.DockerConfigJsonKey: auth},
	}
}

// TestCreateScenarioRun_PrivateTriggerResolvesSelectedRegistry verifies that a
// private trigger reference resolves its image through the scenario reference
// path — the selected registry is loaded, the tag is resolved and digest
// pinned by the resolver, and the created scenario run preserves the trigger
// identity so its reconciler attaches the registry pull secret.
func TestCreateScenarioRun_PrivateTriggerResolvesSelectedRegistry(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	graphRun := privateTriggerGraphRun()
	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(graphRun, privateTriggerRegistrySecret()).
		WithStatusSubresource(graphRun).
		Build()

	var resolvedReference krknv1alpha1.ScenarioReference
	var resolvedRegistry *krknctlmodels.RegistryV2
	var verifiedImage string
	pinnedImage := "registry.example:5000/team/shared@sha256:" + strings.Repeat("a", 64)

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeClient,
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(),
		Namespace: "default",
		imageResolver: func(_ context.Context, _ *krknctlconfig.Config, reference krknv1alpha1.ScenarioReference, privateRegistry *krknctlmodels.RegistryV2) (string, error) {
			resolvedReference = reference
			resolvedRegistry = privateRegistry
			return pinnedImage, nil
		},
		signatureVerifier: func(_ context.Context, _ *krknctlconfig.Config, _ krknv1alpha1.ScenarioReference, _ *krknctlmodels.RegistryV2, image string) (verify.SignatureStatus, error) {
			verifiedImage = image
			return verify.SignatureSigned, nil
		},
	}

	modified, err := reconciler.createScenarioRun(ctx, graphRun, "node-1")
	if err != nil {
		t.Fatalf("createScenarioRun failed: %v", err)
	}
	if !modified {
		t.Fatal("expected node status to be modified")
	}

	// The resolver must have received the trigger reference and the selected
	// registry, proving the private trigger did not take the public
	// TriggerNodeImage path.
	if resolvedReference.Name != krknv1alpha1.GraphNodeTypeTrigger ||
		resolvedReference.Private == nil || !*resolvedReference.Private ||
		resolvedReference.RegistryName != "corp" {
		t.Errorf("resolver received unexpected reference: %+v", resolvedReference)
	}
	if resolvedRegistry == nil || resolvedRegistry.RegistryURL != "registry.example:5000" {
		t.Errorf("resolver received unexpected registry: %+v", resolvedRegistry)
	}
	if verifiedImage != pinnedImage {
		t.Errorf("verifier received %q, want the digest-pinned %q", verifiedImage, pinnedImage)
	}

	// The created scenario run preserves the private trigger identity so the
	// scenario run reconciler attaches the registry pull secret.
	var runs krknv1alpha1.KrknScenarioRunList
	if err := fakeClient.List(ctx, &runs); err != nil {
		t.Fatalf("failed to list scenario runs: %v", err)
	}
	if len(runs.Items) != 1 {
		t.Fatalf("expected 1 scenario run, got %d", len(runs.Items))
	}
	spec := runs.Items[0].Spec
	if spec.NodeType != krknv1alpha1.GraphNodeTypeTrigger {
		t.Errorf("scenario run nodeType = %q, want trigger", spec.NodeType)
	}
	if spec.ScenarioName != krknv1alpha1.GraphNodeTypeTrigger {
		t.Errorf("scenario run scenarioName = %q, want trigger", spec.ScenarioName)
	}
	if spec.Scenario.Name != krknv1alpha1.GraphNodeTypeTrigger ||
		spec.Scenario.Private == nil || !*spec.Scenario.Private ||
		spec.Scenario.RegistryName != "corp" {
		t.Errorf("scenario run lost the private trigger reference: %+v", spec.Scenario)
	}
}

// TestCreateScenarioRun_PrivateTriggerEnforcesSignature verifies that a
// private trigger image is user-selected content: the public trigger's
// report-only signature bypass must not apply, and an unverified image fails
// the node with a terminal error.
func TestCreateScenarioRun_PrivateTriggerEnforcesSignature(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	graphRun := privateTriggerGraphRun()
	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(graphRun, privateTriggerRegistrySecret()).
		WithStatusSubresource(graphRun).
		Build()

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeClient,
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(),
		Namespace: "default",
		imageResolver: func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2) (string, error) {
			return "registry.example:5000/team/shared@sha256:" + strings.Repeat("b", 64), nil
		},
		signatureVerifier: func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2, string) (verify.SignatureStatus, error) {
			return verify.SignatureUnsigned, nil
		},
	}

	_, err := reconciler.createScenarioRun(ctx, graphRun, "node-1")

	var invalidSignatureErr *InvalidImageSignatureError
	if !errors.As(err, &invalidSignatureErr) {
		t.Fatalf("expected InvalidImageSignatureError for unverified private trigger image, got %v", err)
	}
	nodeStatus := reconciler.findNodeStatus(graphRun, "node-1")
	if nodeStatus == nil {
		t.Fatal("node status not found")
	}
	if nodeStatus.Phase != "Failed" {
		t.Errorf("expected node phase Failed, got %q", nodeStatus.Phase)
	}
	if !strings.Contains(nodeStatus.Message, "does not have a valid signature") {
		t.Errorf("node message does not explain the signature failure: %q", nodeStatus.Message)
	}

	var runs krknv1alpha1.KrknScenarioRunList
	if err := fakeClient.List(ctx, &runs); err != nil {
		t.Fatalf("failed to list scenario runs: %v", err)
	}
	if len(runs.Items) != 0 {
		t.Errorf("no scenario run must be created for an unverified image, got %d", len(runs.Items))
	}
}

// TestCreateScenarioRun_PrivateTriggerMissingTagFailsBeforePodCreation
// verifies a missing trigger tag in the selected registry surfaces the
// resolver error instead of silently falling back to the public image.
func TestCreateScenarioRun_PrivateTriggerMissingTagFailsBeforePodCreation(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	graphRun := privateTriggerGraphRun()
	// Signature verification stays disabled for this test; the registry
	// resolution failure must occur first.
	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(
			graphRun,
			privateTriggerRegistrySecret(),
			&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: signatureverification.ConfigMapName, Namespace: "default"},
				Data:       map[string]string{signatureverification.EnabledKey: "false"},
			},
		).
		WithStatusSubresource(graphRun).
		Build()

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeClient,
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(),
		Namespace: "default",
		imageResolver: func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2) (string, error) {
			return "", errors.New("failed to resolve image digest for \"trigger\": manifest unknown")
		},
	}

	_, err := reconciler.createScenarioRun(ctx, graphRun, "node-1")
	if err == nil || !strings.Contains(err.Error(), "failed to resolve scenario image") {
		t.Fatalf("expected scenario image resolution error, got %v", err)
	}

	var runs krknv1alpha1.KrknScenarioRunList
	if err := fakeClient.List(ctx, &runs); err != nil {
		t.Fatalf("failed to list scenario runs: %v", err)
	}
	if len(runs.Items) != 0 {
		t.Errorf("no scenario run must be created when the trigger tag is missing, got %d", len(runs.Items))
	}
}
