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
	"strings"
	"testing"

	krknctlconfig "github.com/krkn-chaos/krknctl/pkg/config"
	krknctlmodels "github.com/krkn-chaos/krknctl/pkg/provider/models"
	"github.com/krkn-chaos/krknctl/pkg/verify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/kubernetes/fake"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

const testGraphRunName = "graphrun-1a2b3c4d"

// TestScenarioRunName_IsValidNameAndLabel checks node IDs that ValidateGraph
// accepts. The name is used for the KrknScenarioRun and as a label value on its
// pods and ConfigMaps, so it has to be valid as both.
func TestScenarioRunName_IsValidNameAndLabel(t *testing.T) {
	for _, nodeID := range []string{
		"node-one",
		"node.one",
		"Node One",
		"node_one",
		"a.-b",
		"a..b",
		strings.Repeat("x", 45),
		strings.Repeat("x", 46),
		strings.Repeat("x", MaxLabelValueLength),
		strings.Repeat("x", 253),
		strings.Repeat("x", 35) + "_" + strings.Repeat("y", 20),
	} {
		t.Run(nodeID, func(t *testing.T) {
			name := scenarioRunName(testGraphRunName, sanitizeNodeID(nodeID))

			assert.Empty(t, validation.IsDNS1123Subdomain(name), "resource name %q", name)
			assert.Empty(t, validation.IsValidLabelValue(name), "label value %q", name)
		})
	}
}

// TestReconcile_CreatesScenarioRunWithValidName checks the name on the created
// run. The fake client, unlike the API server, accepts invalid names.
func TestReconcile_CreatesScenarioRunWithValidName(t *testing.T) {
	for _, nodeID := range []string{"node_one", strings.Repeat("x", MaxLabelValueLength)} {
		t.Run(nodeID, func(t *testing.T) {
			ctx := context.Background()
			scheme := runtime.NewScheme()
			require.NoError(t, krknv1alpha1.AddToScheme(scheme))
			require.NoError(t, corev1.AddToScheme(scheme))

			graphRun := &krknv1alpha1.KrknGraphRun{
				ObjectMeta: metav1.ObjectMeta{
					Name:       testGraphRunName,
					Namespace:  "default",
					Finalizers: []string{FinalizerName},
				},
				Spec: krknv1alpha1.KrknGraphRunSpec{
					Graph: map[string]krknv1alpha1.GraphScenarioNode{
						nodeID: {Scenario: publicScenarioReference("dummy-scenario")},
					},
					TargetRequestID: "request",
					TargetClusters:  map[string][]string{"local": {"cluster1"}},
				},
				Status: krknv1alpha1.KrknGraphRunStatus{
					Phase:          "Pending",
					ResolvedLevels: [][]string{{nodeID}},
					NodeStatuses:   []krknv1alpha1.NodeStatus{{NodeID: nodeID, Phase: "Pending"}},
				},
			}
			require.NoError(t, graphRun.ValidateGraph())

			fakeClient := fakeclient.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(graphRun).
				WithStatusSubresource(graphRun).
				Build()
			reconciler := &KrknGraphRunReconciler{
				Client:    fakeClient,
				Scheme:    scheme,
				Clientset: fake.NewSimpleClientset(),
				Namespace: "default",
				imageResolver: func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2) (string, error) {
					return "quay.io/krkn-chaos/krkn-hub:dummy-scenario@sha256:abc123", nil
				},
				signatureVerifier: func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2, string) (verify.SignatureStatus, error) {
					return verify.SignatureSigned, nil
				},
			}

			key := client.ObjectKeyFromObject(graphRun)
			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
			require.NoError(t, err)

			var runs krknv1alpha1.KrknScenarioRunList
			require.NoError(t, fakeClient.List(ctx, &runs, client.InNamespace("default")))
			require.Len(t, runs.Items, 1)
			run := runs.Items[0]
			assert.Empty(t, validation.IsDNS1123Subdomain(run.Name), "resource name %q", run.Name)
			assert.Empty(t, validation.IsValidLabelValue(run.Name), "label value %q", run.Name)
			assert.Equal(t, sanitizeNodeID(nodeID), run.Labels[GraphNodeLabelKey], "runs are matched to nodes by this label")
		})
	}
}

// TestScenarioRunName_KeepsValidNames checks that names that already work do
// not change.
func TestScenarioRunName_KeepsValidNames(t *testing.T) {
	for _, nodeID := range []string{"node-one", "node.one", strings.Repeat("x", 45)} {
		assert.Equal(t, testGraphRunName+"-"+nodeID, scenarioRunName(testGraphRunName, nodeID))
	}
}

// TestScenarioRunName_IsUnique checks that node IDs which differ only in the
// part that is replaced or cut off still get different names.
func TestScenarioRunName_IsUnique(t *testing.T) {
	long := strings.Repeat("x", 60)
	nodeIDs := []string{"a-b", "a_b", "a.b", "a_-b", "a.-b", long + "1", long + "2"}

	seen := make(map[string]string)
	for _, nodeID := range nodeIDs {
		name := scenarioRunName(testGraphRunName, nodeID)
		assert.Equal(t, name, scenarioRunName(testGraphRunName, nodeID), "name must be stable")
		if other, ok := seen[name]; ok {
			t.Errorf("node IDs %q and %q share the name %q", other, nodeID, name)
		}
		seen[name] = nodeID
	}
}
