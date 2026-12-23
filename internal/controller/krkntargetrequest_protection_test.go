/*
Copyright 2026.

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
	"testing"
	"time"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

func newTargetProtectionScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := krknv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("add krkn scheme: %v", err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("add core scheme: %v", err)
	}
	return scheme
}

func newProtectedTargetFixture(name string, createdAt metav1.Time) *krknv1alpha1.KrknTargetRequest {
	return &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			Namespace:         testOperatorNamespace,
			CreationTimestamp: createdAt,
			Finalizers:        []string{krknTargetRequestProtectionFinalizer},
			Labels: map[string]string{
				"krkn.krkn-chaos.dev/uuid": name,
			},
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: name,
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "Completed",
			TargetData: map[string][]krknv1alpha1.ClusterTarget{
				testOperatorName: {{ClusterName: "cluster-1", ClusterAPIURL: "https://api.cluster1.example:6443"}},
			},
		},
	}
}

func TestTargetRequestProtection_HoldsThroughActivePhasesAndReleasesOnCompletion(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name          string
		activePhase   string
		terminalPhase string
	}{
		{name: "pending to failed", activePhase: aiRunPhasePending, terminalPhase: aiRunPhaseFailed},
		{name: "provisioning to succeeded", activePhase: aiRunPhaseProvisioning, terminalPhase: aiRunPhaseSucceeded},
		{name: "running to succeeded", activePhase: aiRunPhaseRunning, terminalPhase: aiRunPhaseSucceeded},
		{name: "cancelling to cancelled", activePhase: aiRunPhaseCancelling, terminalPhase: aiRunPhaseCancelled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scheme := newTargetProtectionScheme(t)
			target := newProtectedTargetFixture("target-1", testNow)
			aiRun := &krknv1alpha1.KrknAIRun{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "ai-run-1",
					Namespace: testOperatorNamespace,
					UID:       types.UID("ai-run-1-uid"),
				},
				Spec: krknv1alpha1.KrknAIRunSpec{
					TargetRequestID: target.Name,
					TargetClusters:  map[string][]string{testOperatorName: {"cluster-1"}},
					ConfigMapName:   "cfg",
				},
				Status: krknv1alpha1.KrknAIRunStatus{Phase: tc.activePhase},
			}
			k8sClient := fake.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(target, aiRun).
				WithStatusSubresource(target, aiRun).
				Build()
			reconciler := &KrknTargetRequestReconciler{
				Client:            k8sClient,
				Scheme:            scheme,
				OperatorName:      testOperatorName,
				OperatorNamespace: testOperatorNamespace,
			}

			if err := k8sClient.Delete(ctx, target); err != nil {
				t.Fatalf("delete target: %v", err)
			}

			key := types.NamespacedName{Name: target.Name, Namespace: target.Namespace}
			req := ctrl.Request{NamespacedName: key}
			res, err := reconciler.Reconcile(ctx, req)
			if err != nil {
				t.Fatalf("reconcile while consumer active: %v", err)
			}
			if res.RequeueAfter == 0 {
				t.Fatal("expected safety RequeueAfter while active consumer still holds target")
			}

			var retained krknv1alpha1.KrknTargetRequest
			if err := k8sClient.Get(ctx, key, &retained); err != nil {
				t.Fatalf("target deleted while consumer in phase %q: %v", tc.activePhase, err)
			}
			if !controllerutil.ContainsFinalizer(&retained, krknTargetRequestProtectionFinalizer) {
				t.Fatalf("protection finalizer removed while consumer in phase %q", tc.activePhase)
			}

			if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(aiRun), aiRun); err != nil {
				t.Fatal(err)
			}
			aiRun.Status.Phase = tc.terminalPhase
			if err := k8sClient.Status().Update(ctx, aiRun); err != nil {
				t.Fatal(err)
			}

			res, err = reconciler.Reconcile(ctx, req)
			if err != nil {
				t.Fatalf("reconcile after terminal transition: %v", err)
			}
			if res != (ctrl.Result{}) {
				t.Fatalf("unexpected requeue after release: %+v", res)
			}

			var deleted krknv1alpha1.KrknTargetRequest
			if err := k8sClient.Get(ctx, key, &deleted); !apierrors.IsNotFound(err) {
				t.Fatalf("expected target to be deleted once run reached %q, got err=%v", tc.terminalPhase, err)
			}
		})
	}
}

func TestTargetRequestProtection_SharedByMultipleConcurrentRuns(t *testing.T) {
	ctx := context.Background()
	scheme := newTargetProtectionScheme(t)
	target := newProtectedTargetFixture("shared-target", testNow)
	run1 := &krknv1alpha1.KrknAIRun{
		ObjectMeta: metav1.ObjectMeta{Name: "run-1", Namespace: testOperatorNamespace, UID: types.UID("run-1")},
		Spec: krknv1alpha1.KrknAIRunSpec{
			TargetRequestID: target.Name,
			TargetClusters:  map[string][]string{testOperatorName: {"cluster-1"}},
			ConfigMapName:   "cfg",
		},
		Status: krknv1alpha1.KrknAIRunStatus{Phase: aiRunPhaseRunning},
	}
	run2 := &krknv1alpha1.KrknAIRun{
		ObjectMeta: metav1.ObjectMeta{Name: "run-2", Namespace: testOperatorNamespace, UID: types.UID("run-2")},
		Spec: krknv1alpha1.KrknAIRunSpec{
			TargetRequestID: target.Name,
			TargetClusters:  map[string][]string{testOperatorName: {"cluster-1"}},
			ConfigMapName:   "cfg",
		},
		Status: krknv1alpha1.KrknAIRunStatus{Phase: aiRunPhaseProvisioning},
	}
	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(target, run1, run2).
		WithStatusSubresource(target, run1, run2).
		Build()
	reconciler := &KrknTargetRequestReconciler{
		Client:            k8sClient,
		Scheme:            scheme,
		OperatorName:      testOperatorName,
		OperatorNamespace: testOperatorNamespace,
	}

	if err := k8sClient.Delete(ctx, target); err != nil {
		t.Fatal(err)
	}
	run1.Status.Phase = aiRunPhaseSucceeded
	if err := k8sClient.Status().Update(ctx, run1); err != nil {
		t.Fatal(err)
	}

	key := client.ObjectKeyFromObject(target)
	if _, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	var stillHeld krknv1alpha1.KrknTargetRequest
	if err := k8sClient.Get(ctx, key, &stillHeld); err != nil {
		t.Fatalf("shared target released while run-2 still active: %v", err)
	}

	run2.Status.Phase = aiRunPhaseCancelled
	if err := k8sClient.Status().Update(ctx, run2); err != nil {
		t.Fatal(err)
	}
	if _, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	if err := k8sClient.Get(ctx, key, &stillHeld); !apierrors.IsNotFound(err) {
		t.Fatalf("shared target still present after all consumers finished: err=%v", err)
	}
}

func TestTargetRequestProtection_HeldByActiveChildScenarioRunAndSkippedByCleanup(t *testing.T) {
	ctx := context.Background()
	scheme := newTargetProtectionScheme(t)
	oldTime := metav1.NewTime(time.Now().Add(-2 * time.Hour))
	target := newProtectedTargetFixture("target-with-child", oldTime)
	parentAI := &krknv1alpha1.KrknAIRun{
		ObjectMeta: metav1.ObjectMeta{Name: "parent-ai", Namespace: testOperatorNamespace, UID: types.UID("parent-ai-uid")},
		Spec:       krknv1alpha1.KrknAIRunSpec{TargetRequestID: target.Name, ConfigMapName: "cfg"},
		Status:     krknv1alpha1.KrknAIRunStatus{Phase: aiRunPhaseFailed},
	}
	aiChild := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "ai-child-run",
			Namespace:       testOperatorNamespace,
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(parentAI, krknv1alpha1.GroupVersion.WithKind("KrknAIRun"))},
		},
		Spec:   krknv1alpha1.KrknScenarioRunSpec{TargetRequestID: target.Name, ScenarioName: "pod-scenarios"},
		Status: krknv1alpha1.KrknScenarioRunStatus{Phase: "Running"},
	}

	standaloneTarget := newProtectedTargetFixture("standalone-old-target", oldTime)
	standaloneTarget.Finalizers = nil
	standaloneScenario := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{Name: "standalone-run", Namespace: testOperatorNamespace},
		Spec:       krknv1alpha1.KrknScenarioRunSpec{TargetRequestID: standaloneTarget.Name, ScenarioName: "pod-scenarios"},
		Status:     krknv1alpha1.KrknScenarioRunStatus{Phase: "Running"},
	}

	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(target, parentAI, aiChild, standaloneTarget, standaloneScenario).
		WithStatusSubresource(target, parentAI, aiChild).
		Build()
	reconciler := &KrknTargetRequestReconciler{
		Client:            k8sClient,
		Scheme:            scheme,
		OperatorName:      testOperatorName,
		OperatorNamespace: testOperatorNamespace,
	}

	deletedCount, err := reconciler.cleanupOldTargetRequests(ctx)
	if err != nil {
		t.Fatalf("cleanupOldTargetRequests failed: %v", err)
	}
	if deletedCount != 1 {
		t.Fatalf("expected only standalone target cleaned up, deleted=%d", deletedCount)
	}

	key := client.ObjectKeyFromObject(target)
	if err := k8sClient.Get(ctx, key, target); err != nil {
		t.Fatalf("target with active AI child run was cleaned up: %v", err)
	}

	if err := k8sClient.Delete(ctx, target); err != nil {
		t.Fatal(err)
	}
	if _, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	if err := k8sClient.Get(ctx, key, target); err != nil {
		t.Fatalf("target released while AI child ScenarioRun remained active: %v", err)
	}

	aiChild.Status.Phase = "Succeeded"
	if err := k8sClient.Status().Update(ctx, aiChild); err != nil {
		t.Fatal(err)
	}
	if _, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	if err := k8sClient.Get(ctx, key, target); !apierrors.IsNotFound(err) {
		t.Fatalf("target not deleted after AI child finished: err=%v", err)
	}
}

func TestTargetRequestProtection_UpgradedCompletedTargetAndInFlightRun(t *testing.T) {
	ctx := context.Background()
	reconciler, k8sClient, aiRun := newAIRunFixture(t)
	targetKey := types.NamespacedName{Name: "self", Namespace: aiRun.Namespace}

	var preUpgradeTarget krknv1alpha1.KrknTargetRequest
	if err := k8sClient.Get(ctx, targetKey, &preUpgradeTarget); err != nil {
		t.Fatal(err)
	}
	if controllerutil.ContainsFinalizer(&preUpgradeTarget, krknTargetRequestProtectionFinalizer) {
		t.Fatal("pre-upgrade fixture unexpectedly starts with protection finalizer")
	}

	// Simulate an existing pre-upgrade running KrknAIRun after upgrade.
	controllerutil.AddFinalizer(aiRun, krknAIRunFinalizer)
	if err := k8sClient.Update(ctx, aiRun); err != nil {
		t.Fatal(err)
	}
	aiRun.Status.Phase = aiRunPhaseRunning
	if err := k8sClient.Status().Update(ctx, aiRun); err != nil {
		t.Fatal(err)
	}

	// Running KrknAIRun reconciler after upgrade attaches protection to BOTH the Completed target and its Secret.
	if _, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(aiRun)}); err != nil {
		t.Fatal(err)
	}
	var protectedTarget krknv1alpha1.KrknTargetRequest
	if err := k8sClient.Get(ctx, targetKey, &protectedTarget); err != nil {
		t.Fatal(err)
	}
	if !controllerutil.ContainsFinalizer(&protectedTarget, krknTargetRequestProtectionFinalizer) {
		t.Fatal("upgraded running KrknAIRun did not protect existing Completed KrknTargetRequest")
	}
	var protectedSecret corev1.Secret
	if err := k8sClient.Get(ctx, targetKey, &protectedSecret); err != nil {
		t.Fatal(err)
	}
	if !controllerutil.ContainsFinalizer(&protectedSecret, krknTargetRequestProtectionFinalizer) {
		t.Fatal("upgraded running KrknAIRun did not protect existing Completed target kubeconfig Secret")
	}

	// Once the active run finishes, reconciling the target releases protection from both Secret and target.
	if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(aiRun), aiRun); err != nil {
		t.Fatal(err)
	}
	aiRun.Status.Phase = aiRunPhaseSucceeded
	if err := k8sClient.Status().Update(ctx, aiRun); err != nil {
		t.Fatal(err)
	}
	targetReconciler := &KrknTargetRequestReconciler{
		Client:            k8sClient,
		Scheme:            reconciler.Scheme,
		OperatorName:      "krkn-operator",
		OperatorNamespace: "operator",
	}
	if _, err := targetReconciler.Reconcile(ctx, ctrl.Request{NamespacedName: targetKey}); err != nil {
		t.Fatal(err)
	}
	if err := k8sClient.Get(ctx, targetKey, &protectedTarget); err != nil {
		t.Fatal(err)
	}
	if controllerutil.ContainsFinalizer(&protectedTarget, krknTargetRequestProtectionFinalizer) {
		t.Fatal("completed target still retained protection finalizer with no active AI consumers")
	}
	if err := k8sClient.Get(ctx, targetKey, &protectedSecret); err != nil {
		t.Fatal(err)
	}
	if controllerutil.ContainsFinalizer(&protectedSecret, krknTargetRequestProtectionFinalizer) {
		t.Fatal("completed target Secret still retained protection finalizer with no active AI consumers")
	}

	// Reconciling an idle pre-existing Completed target with no consumers must not add finalizers (uninstall safety).
	unprotectedSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "legacy-completed",
			Namespace: "operator",
		},
		Data: map[string][]byte{"managed-clusters": []byte(`{}`)},
	}
	unprotectedTarget := newProtectedTargetFixture("legacy-completed", testNow)
	unprotectedTarget.Namespace = "operator"
	unprotectedTarget.Finalizers = nil
	if err := k8sClient.Create(ctx, unprotectedTarget); err != nil {
		t.Fatal(err)
	}
	if err := k8sClient.Create(ctx, unprotectedSecret); err != nil {
		t.Fatal(err)
	}
	if _, err := targetReconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(unprotectedTarget)}); err != nil {
		t.Fatal(err)
	}
	if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(unprotectedTarget), unprotectedTarget); err != nil {
		t.Fatal(err)
	}
	if controllerutil.ContainsFinalizer(unprotectedTarget, krknTargetRequestProtectionFinalizer) {
		t.Fatal("idle Completed KrknTargetRequest with no consumers unexpectedly received protection finalizer")
	}
	if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(unprotectedSecret), unprotectedSecret); err != nil {
		t.Fatal(err)
	}
	if controllerutil.ContainsFinalizer(unprotectedSecret, krknTargetRequestProtectionFinalizer) {
		t.Fatal("idle Completed target Secret with no consumers unexpectedly received protection finalizer")
	}
}

type forbidKrknAIRunReadClient struct {
	client.Client
	t *testing.T
}

func (c *forbidKrknAIRunReadClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if _, ok := obj.(*krknv1alpha1.KrknAIRun); ok {
		c.t.Fatalf("unexpected Get on KrknAIRun while Krkn-AI is disabled: %v", key)
	}
	return c.Client.Get(ctx, key, obj, opts...)
}

func (c *forbidKrknAIRunReadClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if _, ok := list.(*krknv1alpha1.KrknAIRunList); ok {
		c.t.Fatal("unexpected List on KrknAIRunList while Krkn-AI is disabled")
	}
	return c.Client.List(ctx, list, opts...)
}

func TestTargetRequestProtection_DisabledModeNeverReadsKrknAIRunAndReleasesStaleFinalizer(t *testing.T) {
	ctx := context.Background()
	scheme := newTargetProtectionScheme(t)
	target := newProtectedTargetFixture("stale-protected-target", testNow)
	provider := &krknv1alpha1.KrknOperatorTargetProvider{
		ObjectMeta: metav1.ObjectMeta{Name: testOperatorName, Namespace: testOperatorNamespace},
		Spec:       krknv1alpha1.KrknOperatorTargetProviderSpec{OperatorName: testOperatorName, Active: true},
	}
	freshTarget := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{Name: "fresh-target", Namespace: testOperatorNamespace, CreationTimestamp: testNow},
		Spec:       krknv1alpha1.KrknTargetRequestSpec{UUID: "fresh-target"},
	}
	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(target, freshTarget, provider).
		WithStatusSubresource(target, freshTarget, provider).
		Build()
	guardedClient := &forbidKrknAIRunReadClient{Client: k8sClient, t: t}
	reconciler := &KrknTargetRequestReconciler{
		Client:            guardedClient,
		Scheme:            scheme,
		OperatorName:      testOperatorName,
		OperatorNamespace: testOperatorNamespace,
		DisableKrknAI:     true,
	}

	if _, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(freshTarget)}); err != nil {
		t.Fatalf("reconcile fresh target with AI disabled: %v", err)
	}
	var updatedFresh krknv1alpha1.KrknTargetRequest
	if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(freshTarget), &updatedFresh); err != nil {
		t.Fatal(err)
	}
	if controllerutil.ContainsFinalizer(&updatedFresh, krknTargetRequestProtectionFinalizer) {
		t.Fatal("installed AI protection finalizer while Krkn-AI is disabled")
	}

	if err := k8sClient.Delete(ctx, target); err != nil {
		t.Fatal(err)
	}
	if _, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(target)}); err != nil {
		t.Fatalf("reconcile deleting target with AI disabled: %v", err)
	}
	var deleted krknv1alpha1.KrknTargetRequest
	if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(target), &deleted); !apierrors.IsNotFound(err) {
		t.Fatalf("expected stale finalizer to be released while AI disabled, err=%v", err)
	}
}

func TestTargetRequestWatchMappers(t *testing.T) {
	r := &KrknTargetRequestReconciler{OperatorNamespace: testOperatorNamespace}
	aiRun := &krknv1alpha1.KrknAIRun{
		ObjectMeta: metav1.ObjectMeta{Name: "ai-run", Namespace: testOperatorNamespace},
		Spec:       krknv1alpha1.KrknAIRunSpec{TargetRequestID: "target-a"},
	}
	if got := r.mapKrknAIRunToTargetRequest(context.Background(), aiRun); len(got) != 1 || got[0].Name != "target-a" {
		t.Fatalf("unexpected KrknAIRun mapper output: %+v", got)
	}
	if got := r.mapKrknAIRunToTargetRequest(context.Background(), &corev1.Pod{}); len(got) != 0 {
		t.Fatalf("expected empty requests for non-KrknAIRun object: %+v", got)
	}

	aiOwnedScenario := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "child-sr",
			Namespace: testOperatorNamespace,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: krknv1alpha1.GroupVersion.String(),
				Kind:       "KrknAIRun",
				Name:       "ai-run",
				UID:        types.UID("ai-run-uid"),
			}},
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{TargetRequestID: "target-a"},
	}
	if got := r.mapKrknScenarioRunToTargetRequest(context.Background(), aiOwnedScenario); len(got) != 1 || got[0].Name != "target-a" {
		t.Fatalf("unexpected AI-owned KrknScenarioRun mapper output: %+v", got)
	}

	wrongGroupScenario := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wrong-group-sr",
			Namespace: testOperatorNamespace,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "other.example.com/v1alpha1",
				Kind:       "KrknAIRun",
				Name:       "ai-run",
				UID:        types.UID("ai-run-uid"),
			}},
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{TargetRequestID: "target-a"},
	}
	if got := r.mapKrknScenarioRunToTargetRequest(context.Background(), wrongGroupScenario); len(got) != 0 {
		t.Fatalf("expected empty requests for non-krkn group ownerRef: %+v", got)
	}

	standaloneScenario := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{Name: "standalone-sr", Namespace: testOperatorNamespace},
		Spec:       krknv1alpha1.KrknScenarioRunSpec{TargetRequestID: "target-a"},
	}
	if got := r.mapKrknScenarioRunToTargetRequest(context.Background(), standaloneScenario); len(got) != 0 {
		t.Fatalf("expected empty requests for non-AI ScenarioRun: %+v", got)
	}
}

func TestTargetRequestProtection_ProtectsOwnedSecretThroughForegroundDeletion(t *testing.T) {
	ctx := context.Background()
	scheme := newTargetProtectionScheme(t)
	target := newProtectedTargetFixture("fg-target", testNow)
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:       target.Spec.UUID,
			Namespace:  testOperatorNamespace,
			Finalizers: []string{krknTargetRequestProtectionFinalizer},
		},
		Data: map[string][]byte{"managed-clusters": []byte(`{}`)},
	}
	aiRun := &krknv1alpha1.KrknAIRun{
		ObjectMeta: metav1.ObjectMeta{Name: "fg-run", Namespace: testOperatorNamespace, UID: types.UID("fg-run-uid")},
		Spec:       krknv1alpha1.KrknAIRunSpec{TargetRequestID: target.Name, ConfigMapName: "cfg"},
		Status:     krknv1alpha1.KrknAIRunStatus{Phase: aiRunPhaseRunning},
	}
	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(target, secret, aiRun).
		WithStatusSubresource(target, aiRun).
		Build()
	reconciler := &KrknTargetRequestReconciler{
		Client:            k8sClient,
		Scheme:            scheme,
		OperatorName:      testOperatorName,
		OperatorNamespace: testOperatorNamespace,
	}

	// Simulate foreground cascading deletion marking both the Secret and KrknTargetRequest for deletion.
	if err := k8sClient.Delete(ctx, secret); err != nil {
		t.Fatal(err)
	}
	if err := k8sClient.Delete(ctx, target); err != nil {
		t.Fatal(err)
	}
	key := client.ObjectKeyFromObject(target)
	if _, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}

	var retainedSecret corev1.Secret
	if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(secret), &retainedSecret); err != nil {
		t.Fatalf("managed-clusters Secret deleted while active KrknAIRun still ran: %v", err)
	}
	if !controllerutil.ContainsFinalizer(&retainedSecret, krknTargetRequestProtectionFinalizer) {
		t.Fatal("protection finalizer removed from Secret while active KrknAIRun still ran")
	}

	aiRun.Status.Phase = aiRunPhaseSucceeded
	if err := k8sClient.Status().Update(ctx, aiRun); err != nil {
		t.Fatal(err)
	}
	if _, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(secret), &retainedSecret); !apierrors.IsNotFound(err) {
		t.Fatalf("expected protected Secret to finish deleting after run completed, got err=%v", err)
	}
	var deletedTarget krknv1alpha1.KrknTargetRequest
	if err := k8sClient.Get(ctx, key, &deletedTarget); !apierrors.IsNotFound(err) {
		t.Fatalf("expected protected target to finish deleting after run completed, got err=%v", err)
	}
}

func TestTargetRequestProtection_ReleasesOnceWorkloadsStoppedDuringArtifactOutage(t *testing.T) {
	ctx := context.Background()
	aiReconciler, k8sClient, aiRun := newAIRunFixture(t)
	aiReconciler.ServiceURL = "http://127.0.0.1:1"
	if err := k8sClient.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: aiReconciler.ServiceTokenSecretName, Namespace: aiRun.Namespace},
		Data:       map[string][]byte{"token": []byte("test-token")},
	}); err != nil {
		t.Fatal(err)
	}

	controllerutil.AddFinalizer(aiRun, krknAIRunFinalizer)
	if err := k8sClient.Update(ctx, aiRun); err != nil {
		t.Fatal(err)
	}
	aiRun.Status.Phase = aiRunPhaseRunning
	if err := k8sClient.Status().Update(ctx, aiRun); err != nil {
		t.Fatal(err)
	}
	if err := ensureTargetRequestProtectionFinalizer(ctx, k8sClient, aiRun.Namespace, aiRun.Spec.TargetRequestID); err != nil {
		t.Fatal(err)
	}

	// Delete the running KrknAIRun while the artifact service is unreachable: workloads stop,
	// WorkloadsStopped=True is recorded, and the run's own finalizer stays for artifact retry
	// (returning an artifact deletion error for controller-runtime retry).
	if err := k8sClient.Delete(ctx, aiRun); err != nil {
		t.Fatal(err)
	}
	var lastErr error
	for range 3 {
		if _, err := aiReconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(aiRun)}); err != nil {
			lastErr = err
			break
		}
	}
	if lastErr == nil {
		t.Fatal("expected artifact deletion error when ai-service is unreachable")
	}
	var persistedRun krknv1alpha1.KrknAIRun
	if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(aiRun), &persistedRun); err != nil {
		t.Fatal(err)
	}
	if !controllerutil.ContainsFinalizer(&persistedRun, krknAIRunFinalizer) {
		t.Fatal("expected KrknAIRun cleanup finalizer to remain retained while artifact service is down")
	}
	if !meta.IsStatusConditionTrue(persistedRun.Status.Conditions, krknAIRunWorkloadsStoppedCondition) {
		t.Fatalf("expected WorkloadsStopped=True before artifact retry, got %+v", persistedRun.Status.Conditions)
	}

	var target krknv1alpha1.KrknTargetRequest
	targetKey := types.NamespacedName{Name: "self", Namespace: aiRun.Namespace}
	if err := k8sClient.Get(ctx, targetKey, &target); err != nil {
		t.Fatal(err)
	}
	if err := k8sClient.Delete(ctx, &target); err != nil {
		t.Fatal(err)
	}

	targetReconciler := &KrknTargetRequestReconciler{
		Client:            k8sClient,
		Scheme:            aiReconciler.Scheme,
		OperatorName:      "krkn-operator",
		OperatorNamespace: aiRun.Namespace,
	}
	if _, err := targetReconciler.Reconcile(ctx, ctrl.Request{NamespacedName: targetKey}); err != nil {
		t.Fatal(err)
	}
	if err := k8sClient.Get(ctx, targetKey, &target); !apierrors.IsNotFound(err) {
		t.Fatalf("artifact outage blocked deletion of target whose run workloads already stopped: err=%v", err)
	}
}

func TestTargetRequestProtection_LiveAPIReaderOverridesStaleCache(t *testing.T) {
	ctx := context.Background()
	scheme := newTargetProtectionScheme(t)
	target := newProtectedTargetFixture("cached-target", testNow)
	staleCacheClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(target).
		WithStatusSubresource(target).
		Build()

	freshRun := &krknv1alpha1.KrknAIRun{
		ObjectMeta: metav1.ObjectMeta{Name: "new-uncached-run", Namespace: testOperatorNamespace, UID: types.UID("new-run-uid")},
		Spec:       krknv1alpha1.KrknAIRunSpec{TargetRequestID: target.Name, ConfigMapName: "cfg"},
		Status:     krknv1alpha1.KrknAIRunStatus{Phase: aiRunPhasePending},
	}
	liveReader := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(target.DeepCopy(), freshRun).
		WithStatusSubresource(freshRun).
		Build()

	reconciler := &KrknTargetRequestReconciler{
		Client:            staleCacheClient,
		APIReader:         liveReader,
		Scheme:            scheme,
		OperatorName:      testOperatorName,
		OperatorNamespace: testOperatorNamespace,
	}
	if err := staleCacheClient.Delete(ctx, target); err != nil {
		t.Fatal(err)
	}
	key := client.ObjectKeyFromObject(target)
	res, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
	if err != nil {
		t.Fatal(err)
	}
	if res.RequeueAfter == 0 {
		t.Fatal("expected deletion to retain finalizer when live APIReader sees newly created KrknAIRun")
	}
	var retained krknv1alpha1.KrknTargetRequest
	if err := staleCacheClient.Get(ctx, key, &retained); err != nil {
		t.Fatalf("stale informer cache caused target deletion despite live active run: %v", err)
	}
}

func TestTargetRequestProtection_RejectsForgedOrMismatchedChildOwner(t *testing.T) {
	ctx := context.Background()
	scheme := newTargetProtectionScheme(t)
	unrelatedTarget := newProtectedTargetFixture("unrelated-target", testNow)
	realParent := &krknv1alpha1.KrknAIRun{
		ObjectMeta: metav1.ObjectMeta{Name: "real-parent", Namespace: testOperatorNamespace, UID: types.UID("real-uid")},
		Spec:       krknv1alpha1.KrknAIRunSpec{TargetRequestID: "real-target", ConfigMapName: "cfg"},
		Status:     krknv1alpha1.KrknAIRunStatus{Phase: aiRunPhaseSucceeded},
	}

	wrongGroupChild := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "wrong-group-child",
			Namespace: testOperatorNamespace,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "other.example.com/v1alpha1",
				Kind:       "KrknAIRun",
				Name:       realParent.Name,
				UID:        realParent.UID,
			}},
		},
		Spec:   krknv1alpha1.KrknScenarioRunSpec{TargetRequestID: unrelatedTarget.Name, ScenarioName: "pod-scenarios"},
		Status: krknv1alpha1.KrknScenarioRunStatus{Phase: "Running"},
	}
	staleUIDChild := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "stale-uid-child",
			Namespace: testOperatorNamespace,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: krknv1alpha1.GroupVersion.String(),
				Kind:       "KrknAIRun",
				Name:       realParent.Name,
				UID:        types.UID("stale-uid"),
			}},
		},
		Spec:   krknv1alpha1.KrknScenarioRunSpec{TargetRequestID: unrelatedTarget.Name, ScenarioName: "pod-scenarios"},
		Status: krknv1alpha1.KrknScenarioRunStatus{Phase: "Running"},
	}
	mismatchedTargetChild := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "mismatched-target-child",
			Namespace:       testOperatorNamespace,
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(realParent, krknv1alpha1.GroupVersion.WithKind("KrknAIRun"))},
		},
		Spec:   krknv1alpha1.KrknScenarioRunSpec{TargetRequestID: unrelatedTarget.Name, ScenarioName: "pod-scenarios"},
		Status: krknv1alpha1.KrknScenarioRunStatus{Phase: "Running"},
	}

	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(unrelatedTarget, realParent, wrongGroupChild, staleUIDChild, mismatchedTargetChild).
		WithStatusSubresource(unrelatedTarget, realParent).
		Build()

	reconciler := &KrknTargetRequestReconciler{
		Client:            k8sClient,
		Scheme:            scheme,
		OperatorName:      testOperatorName,
		OperatorNamespace: testOperatorNamespace,
	}
	if err := k8sClient.Delete(ctx, unrelatedTarget); err != nil {
		t.Fatal(err)
	}
	key := client.ObjectKeyFromObject(unrelatedTarget)
	if _, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	var deleted krknv1alpha1.KrknTargetRequest
	if err := k8sClient.Get(ctx, key, &deleted); !apierrors.IsNotFound(err) {
		t.Fatalf("forged or mismatched child references pinned unrelated target: err=%v", err)
	}
}
