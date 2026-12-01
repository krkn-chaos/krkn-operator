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

Assisted-by: Claude Sonnet 4.5 (claude-sonnet-4-5@20250929)
*/

package controller

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/internal/kubeconfig"
)

const (
	testOperatorName      = "krkn-operator"
	testOperatorNamespace = "krkn-operator-system"
	testRequestName       = "test-request"
	testUUID              = "test-uuid-123"
)

// testNow returns a recent timestamp to prevent cleanup from deleting test objects
var testNow = metav1.Now()

func setupTestReconciler(objs ...client.Object) *KrknTargetRequestReconciler {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme) // Required for Secret support

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(objs...).
		WithStatusSubresource(&krknv1alpha1.KrknTargetRequest{}, &krknv1alpha1.KrknOperatorTargetProvider{}, &krknv1alpha1.KrknAIRun{}).
		Build()

	return &KrknTargetRequestReconciler{
		Client:            fakeClient,
		Scheme:            scheme,
		OperatorName:      testOperatorName,
		OperatorNamespace: testOperatorNamespace,
	}
}

func TestBuildClusterTargetsRecordsLiveness(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantOnline bool
	}{
		{name: "online target", statusCode: http.StatusOK, wantOnline: true},
		{name: "offline target", statusCode: http.StatusServiceUnavailable, wantOnline: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.statusCode)
			}))
			defer server.Close()

			secretData, err := testTargetSecretData(t, server.URL)
			if err != nil {
				t.Fatalf("failed to create test secret data: %v", err)
			}
			secret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "target-secret",
					Namespace: testOperatorNamespace,
				},
				Data: map[string][]byte{"kubeconfig": secretData},
			}
			target := &krknv1alpha1.KrknOperatorTarget{
				ObjectMeta: metav1.ObjectMeta{Name: "target", Namespace: testOperatorNamespace},
				Spec: krknv1alpha1.KrknOperatorTargetSpec{
					ClusterName:   "cluster",
					ClusterAPIURL: server.URL,
					SecretUUID:    secret.Name,
				},
				Status: krknv1alpha1.KrknOperatorTargetStatus{Ready: true},
			}

			reconciler := setupTestReconciler(secret, target)
			clusterTargets := reconciler.buildClusterTargets(context.Background(), []krknv1alpha1.KrknOperatorTarget{*target})
			if len(clusterTargets) != 1 {
				t.Fatalf("expected one cluster target, got %d", len(clusterTargets))
			}

			result := clusterTargets[0]
			if result.Online == nil || *result.Online != tt.wantOnline {
				t.Fatalf("Online = %v, want %v", result.Online, tt.wantOnline)
			}
			if result.CheckedAt == nil || result.CheckedAt.IsZero() {
				t.Fatal("CheckedAt is nil or zero")
			}
		})
	}
}

func testTargetSecretData(t *testing.T, serverURL string) ([]byte, error) {
	t.Helper()
	config := clientcmdapi.NewConfig()
	config.Clusters["test"] = &clientcmdapi.Cluster{Server: serverURL}
	config.AuthInfos["test-user"] = &clientcmdapi.AuthInfo{}
	config.Contexts["test-context"] = &clientcmdapi.Context{Cluster: "test", AuthInfo: "test-user"}
	config.CurrentContext = "test-context"

	data, err := clientcmd.Write(*config)
	if err != nil {
		return nil, err
	}
	kubeconfigBase64 := base64.StdEncoding.EncodeToString(data)
	return kubeconfig.MarshalSecretData(kubeconfigBase64)
}

func TestReconcile_SetsUUIDLabel(t *testing.T) {
	request := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:              testRequestName,
			Namespace:         testOperatorNamespace,
			CreationTimestamp: testNow,
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: testUUID,
		},
	}

	provider := &krknv1alpha1.KrknOperatorTargetProvider{
		ObjectMeta: metav1.ObjectMeta{
			Name:      testOperatorName,
			Namespace: testOperatorNamespace,
		},
		Spec: krknv1alpha1.KrknOperatorTargetProviderSpec{
			OperatorName: testOperatorName,
			Active:       true,
		},
	}

	reconciler := setupTestReconciler(request, provider)
	ctx := context.Background()

	_, err := reconciler.Reconcile(ctx, ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      testRequestName,
			Namespace: testOperatorNamespace,
		},
	})

	if err != nil {
		t.Fatalf("Reconcile failed: %v", err)
	}

	// Verify UUID label was set
	var updated krknv1alpha1.KrknTargetRequest
	if err := reconciler.Get(ctx, types.NamespacedName{
		Name:      testRequestName,
		Namespace: testOperatorNamespace,
	}, &updated); err != nil {
		t.Fatalf("Failed to get request: %v", err)
	}

	if label, exists := updated.Labels["krkn.krkn-chaos.dev/uuid"]; !exists || label != testUUID {
		t.Errorf("Expected UUID label to be %s, got %s (exists: %v)", testUUID, label, exists)
	}
}

func TestReconcile_InitializesStatus(t *testing.T) {
	request := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:              testRequestName,
			Namespace:         testOperatorNamespace,
			CreationTimestamp: testNow,
			Labels: map[string]string{
				"krkn.krkn-chaos.dev/uuid": testUUID,
			},
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: testUUID,
		},
	}

	provider := &krknv1alpha1.KrknOperatorTargetProvider{
		ObjectMeta: metav1.ObjectMeta{
			Name:      testOperatorName,
			Namespace: testOperatorNamespace,
		},
		Spec: krknv1alpha1.KrknOperatorTargetProviderSpec{
			OperatorName: testOperatorName,
			Active:       true,
		},
	}

	reconciler := setupTestReconciler(request, provider)
	ctx := context.Background()

	_, err := reconciler.Reconcile(ctx, ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      testRequestName,
			Namespace: testOperatorNamespace,
		},
	})

	if err != nil {
		t.Fatalf("Reconcile failed: %v", err)
	}

	// Verify status was initialized and workflow completed
	// Note: With one active provider and no targets, the reconciler will:
	// 1. Initialize status to "pending"
	// 2. Populate TargetData (empty array)
	// 3. Mark as "Completed" since the provider contributed
	var updated krknv1alpha1.KrknTargetRequest
	if err := reconciler.Get(ctx, types.NamespacedName{
		Name:      testRequestName,
		Namespace: testOperatorNamespace,
	}, &updated); err != nil {
		t.Fatalf("Failed to get request: %v", err)
	}

	// Status should be Completed (provider contributed with empty targets)
	if updated.Status.Status != "Completed" {
		t.Errorf("Expected status to be 'Completed', got %s", updated.Status.Status)
	}

	if updated.Status.Completed == nil {
		t.Error("Expected Completed timestamp to be set")
	}

	// Note: CreationTimestamp is automatically set by Kubernetes when the object is created
	if updated.ObjectMeta.CreationTimestamp.IsZero() {
		t.Error("Expected CreationTimestamp to be set")
	}
}

func TestReconcile_PopulatesTargetData(t *testing.T) {
	request := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:              testRequestName,
			Namespace:         testOperatorNamespace,
			CreationTimestamp: testNow,
			Labels: map[string]string{
				"krkn.krkn-chaos.dev/uuid": testUUID,
			},
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: testUUID,
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "pending",
			// Note: CreationTimestamp is set automatically
		},
	}

	target1 := &krknv1alpha1.KrknOperatorTarget{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "target-1",
			Namespace: testOperatorNamespace,
		},
		Spec: krknv1alpha1.KrknOperatorTargetSpec{
			UUID:          "uuid-1",
			ClusterName:   "cluster-1",
			ClusterAPIURL: "https://api.cluster1.com:6443",
		},
		Status: krknv1alpha1.KrknOperatorTargetStatus{
			Ready: true,
		},
	}

	target2 := &krknv1alpha1.KrknOperatorTarget{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "target-2",
			Namespace: testOperatorNamespace,
		},
		Spec: krknv1alpha1.KrknOperatorTargetSpec{
			UUID:          "uuid-2",
			ClusterName:   "cluster-2",
			ClusterAPIURL: "https://api.cluster2.com:6443",
		},
		Status: krknv1alpha1.KrknOperatorTargetStatus{
			Ready: true,
		},
	}

	provider := &krknv1alpha1.KrknOperatorTargetProvider{
		ObjectMeta: metav1.ObjectMeta{
			Name:      testOperatorName,
			Namespace: testOperatorNamespace,
		},
		Spec: krknv1alpha1.KrknOperatorTargetProviderSpec{
			OperatorName: testOperatorName,
			Active:       true,
		},
	}

	reconciler := setupTestReconciler(request, target1, target2, provider)
	ctx := context.Background()

	_, err := reconciler.Reconcile(ctx, ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      testRequestName,
			Namespace: testOperatorNamespace,
		},
	})

	if err != nil {
		t.Fatalf("Reconcile failed: %v", err)
	}

	// Verify target data was populated
	var updated krknv1alpha1.KrknTargetRequest
	if err := reconciler.Get(ctx, types.NamespacedName{
		Name:      testRequestName,
		Namespace: testOperatorNamespace,
	}, &updated); err != nil {
		t.Fatalf("Failed to get request: %v", err)
	}

	targets, exists := updated.Status.TargetData[testOperatorName]
	if !exists {
		t.Fatal("Expected target data to exist for krkn-operator")
	}

	if len(targets) != 2 {
		t.Errorf("Expected 2 targets, got %d", len(targets))
	}

	// Verify target details
	expectedTargets := map[string]string{
		"cluster-1": "https://api.cluster1.com:6443",
		"cluster-2": "https://api.cluster2.com:6443",
	}

	for _, target := range targets {
		expectedURL, exists := expectedTargets[target.ClusterName]
		if !exists {
			t.Errorf("Unexpected cluster name: %s", target.ClusterName)
			continue
		}
		if target.ClusterAPIURL != expectedURL {
			t.Errorf("Expected URL %s for cluster %s, got %s", expectedURL, target.ClusterName, target.ClusterAPIURL)
		}
	}
}

func TestReconcile_MarksCompleted(t *testing.T) {
	request := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:              testRequestName,
			Namespace:         testOperatorNamespace,
			CreationTimestamp: testNow,
			Labels: map[string]string{
				"krkn.krkn-chaos.dev/uuid": testUUID,
			},
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: testUUID,
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "pending",
			// Note: CreationTimestamp is set automatically
		},
	}

	provider := &krknv1alpha1.KrknOperatorTargetProvider{
		ObjectMeta: metav1.ObjectMeta{
			Name:      testOperatorName,
			Namespace: testOperatorNamespace,
		},
		Spec: krknv1alpha1.KrknOperatorTargetProviderSpec{
			OperatorName: testOperatorName,
			Active:       true,
		},
	}

	reconciler := setupTestReconciler(request, provider)
	ctx := context.Background()

	_, err := reconciler.Reconcile(ctx, ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      testRequestName,
			Namespace: testOperatorNamespace,
		},
	})

	if err != nil {
		t.Fatalf("Reconcile failed: %v", err)
	}

	// Verify request was marked as completed
	var updated krknv1alpha1.KrknTargetRequest
	if err := reconciler.Get(ctx, types.NamespacedName{
		Name:      testRequestName,
		Namespace: testOperatorNamespace,
	}, &updated); err != nil {
		t.Fatalf("Failed to get request: %v", err)
	}

	if updated.Status.Status != "Completed" {
		t.Errorf("Expected status to be 'Completed', got %s", updated.Status.Status)
	}

	if updated.Status.Completed == nil {
		t.Error("Expected Completed timestamp to be set")
	}
}

func TestReconcile_SkipsCompletedRequests(t *testing.T) {
	now := metav1.Now()
	request := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:              testRequestName,
			Namespace:         testOperatorNamespace,
			CreationTimestamp: testNow,
			Labels: map[string]string{
				"krkn.krkn-chaos.dev/uuid": testUUID,
			},
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: testUUID,
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "Completed",
			// Note: CreationTimestamp is used instead
			Completed: &now,
		},
	}

	reconciler := setupTestReconciler(request)
	ctx := context.Background()

	_, err := reconciler.Reconcile(ctx, ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      testRequestName,
			Namespace: testOperatorNamespace,
		},
	})

	if err != nil {
		t.Fatalf("Reconcile failed: %v", err)
	}

	// Verify request was not modified
	var updated krknv1alpha1.KrknTargetRequest
	if err := reconciler.Get(ctx, types.NamespacedName{
		Name:      testRequestName,
		Namespace: testOperatorNamespace,
	}, &updated); err != nil {
		t.Fatalf("Failed to get request: %v", err)
	}

	if updated.Status.Status != "Completed" {
		t.Errorf("Expected status to remain 'Completed', got %s", updated.Status.Status)
	}
}

func TestCleanupOldTargetRequestsPreservesActiveRunDependencies(t *testing.T) {
	tests := []struct {
		name        string
		phase       string
		wantDeleted bool
	}{
		{name: "active run retains target", phase: aiRunPhaseRunning},
		{name: "terminal run releases target", phase: aiRunPhaseSucceeded, wantDeleted: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			target := &krknv1alpha1.KrknTargetRequest{
				ObjectMeta: metav1.ObjectMeta{
					Name:              "old-target",
					Namespace:         testOperatorNamespace,
					CreationTimestamp: metav1.NewTime(time.Now().Add(-2 * time.Hour)),
				},
				Status: krknv1alpha1.KrknTargetRequestStatus{Status: "Completed"},
			}
			run := &krknv1alpha1.KrknAIRun{
				ObjectMeta: metav1.ObjectMeta{Name: "run", Namespace: testOperatorNamespace},
				Spec:       krknv1alpha1.KrknAIRunSpec{TargetRequestID: target.Name},
				Status:     krknv1alpha1.KrknAIRunStatus{Phase: test.phase},
			}
			reconciler := setupTestReconciler(target, run)
			deleted, err := reconciler.cleanupOldTargetRequests(context.Background())
			if err != nil {
				t.Fatalf("cleanup failed: %v", err)
			}
			if test.wantDeleted && deleted != 1 {
				t.Fatalf("deleted = %d, want 1", deleted)
			}
			if !test.wantDeleted && deleted != 0 {
				t.Fatalf("deleted = %d, want 0 while run is active", deleted)
			}
			var remaining krknv1alpha1.KrknTargetRequest
			err = reconciler.Get(context.Background(), types.NamespacedName{
				Name: target.Name, Namespace: target.Namespace,
			}, &remaining)
			if test.wantDeleted && err == nil {
				t.Fatal("terminal run target was not cleaned up")
			}
			if !test.wantDeleted && err != nil {
				t.Fatalf("active run target was deleted: %v", err)
			}
		})
	}
}

type krknAIRunListCountingClient struct {
	client.Client
	krknAIRunLists int
}

func (c *krknAIRunListCountingClient) List(ctx context.Context, list client.ObjectList, options ...client.ListOption) error {
	if _, ok := list.(*krknv1alpha1.KrknAIRunList); ok {
		c.krknAIRunLists++
	}
	return c.Client.List(ctx, list, options...)
}

func TestCleanupOldTargetRequestsSkipsKrknAIRunListWhenDisabled(t *testing.T) {
	target := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "old-target",
			Namespace:         testOperatorNamespace,
			CreationTimestamp: metav1.NewTime(time.Now().Add(-2 * time.Hour)),
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{Status: "Completed"},
	}
	reconciler := setupTestReconciler(target)
	reconciler.DisableKrknAI = true
	trackingClient := &krknAIRunListCountingClient{Client: reconciler.Client}
	reconciler.Client = trackingClient

	deleted, err := reconciler.cleanupOldTargetRequests(context.Background())
	if err != nil {
		t.Fatalf("cleanup failed while Krkn-AI was disabled: %v", err)
	}
	if deleted != 0 {
		t.Fatalf("deleted = %d, want 0 while AI reference checks are disabled", deleted)
	}
	if trackingClient.krknAIRunLists != 0 {
		t.Fatalf("KrknAIRun lists = %d, want 0 while Krkn-AI is disabled", trackingClient.krknAIRunLists)
	}
	var remaining krknv1alpha1.KrknTargetRequest
	if err := trackingClient.Get(context.Background(), types.NamespacedName{
		Name: target.Name, Namespace: target.Namespace,
	}, &remaining); err != nil {
		t.Fatalf("target request should be retained when it cannot be checked against AI runs: %v", err)
	}
}

func TestCleanupOldTargetRequestsOptInWhileKrknAIDisabled(t *testing.T) {
	target := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "old-target",
			Namespace:         testOperatorNamespace,
			CreationTimestamp: metav1.NewTime(time.Now().Add(-2 * time.Hour)),
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{Status: "Completed"},
	}
	reconciler := setupTestReconciler(target)
	reconciler.DisableKrknAI = true
	reconciler.CleanupOldTargetRequestsWhenKrknAIDisabled = true
	trackingClient := &krknAIRunListCountingClient{Client: reconciler.Client}
	reconciler.Client = trackingClient

	deleted, err := reconciler.cleanupOldTargetRequests(context.Background())
	if err != nil {
		t.Fatalf("cleanup failed: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1 for an eligible old request", deleted)
	}
	if trackingClient.krknAIRunLists != 0 {
		t.Fatalf("KrknAIRun lists = %d, want 0 while Krkn-AI is disabled", trackingClient.krknAIRunLists)
	}
	var remaining krknv1alpha1.KrknTargetRequest
	err = trackingClient.Get(context.Background(), types.NamespacedName{
		Name: target.Name, Namespace: target.Namespace,
	}, &remaining)
	if !apierrors.IsNotFound(err) {
		t.Fatalf("eligible old target request remains, get error = %v", err)
	}
}

func TestReconcile_HandlesEmptyTargetList(t *testing.T) {
	request := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:              testRequestName,
			Namespace:         testOperatorNamespace,
			CreationTimestamp: testNow,
			Labels: map[string]string{
				"krkn.krkn-chaos.dev/uuid": testUUID,
			},
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: testUUID,
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "pending",
			// Note: CreationTimestamp is set automatically
		},
	}

	provider := &krknv1alpha1.KrknOperatorTargetProvider{
		ObjectMeta: metav1.ObjectMeta{
			Name:      testOperatorName,
			Namespace: testOperatorNamespace,
		},
		Spec: krknv1alpha1.KrknOperatorTargetProviderSpec{
			OperatorName: testOperatorName,
			Active:       true,
		},
	}

	reconciler := setupTestReconciler(request, provider)
	ctx := context.Background()

	_, err := reconciler.Reconcile(ctx, ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      testRequestName,
			Namespace: testOperatorNamespace,
		},
	})

	if err != nil {
		t.Fatalf("Reconcile failed: %v", err)
	}

	// Verify target data is empty but request is still completed
	var updated krknv1alpha1.KrknTargetRequest
	if err := reconciler.Get(ctx, types.NamespacedName{
		Name:      testRequestName,
		Namespace: testOperatorNamespace,
	}, &updated); err != nil {
		t.Fatalf("Failed to get request: %v", err)
	}

	targets, exists := updated.Status.TargetData[testOperatorName]
	if !exists {
		t.Fatal("Expected target data to exist for krkn-operator")
	}

	if len(targets) != 0 {
		t.Errorf("Expected 0 targets, got %d", len(targets))
	}

	if updated.Status.Status != "Completed" {
		t.Errorf("Expected status to be 'Completed', got %s", updated.Status.Status)
	}
}

func TestReconcile_OnlyIncludesReadyTargets(t *testing.T) {
	request := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:              testRequestName,
			Namespace:         testOperatorNamespace,
			CreationTimestamp: testNow,
			Labels: map[string]string{
				"krkn.krkn-chaos.dev/uuid": testUUID,
			},
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: testUUID,
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "pending",
			// Note: CreationTimestamp is set automatically
		},
	}

	readyTarget := &krknv1alpha1.KrknOperatorTarget{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ready-target",
			Namespace: testOperatorNamespace,
		},
		Spec: krknv1alpha1.KrknOperatorTargetSpec{
			UUID:          "uuid-ready",
			ClusterName:   "ready-cluster",
			ClusterAPIURL: "https://api.ready.com:6443",
		},
		Status: krknv1alpha1.KrknOperatorTargetStatus{
			Ready: true,
		},
	}

	notReadyTarget := &krknv1alpha1.KrknOperatorTarget{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "not-ready-target",
			Namespace: testOperatorNamespace,
		},
		Spec: krknv1alpha1.KrknOperatorTargetSpec{
			UUID:          "uuid-not-ready",
			ClusterName:   "not-ready-cluster",
			ClusterAPIURL: "https://api.notready.com:6443",
		},
		Status: krknv1alpha1.KrknOperatorTargetStatus{
			Ready: false,
		},
	}

	provider := &krknv1alpha1.KrknOperatorTargetProvider{
		ObjectMeta: metav1.ObjectMeta{
			Name:      testOperatorName,
			Namespace: testOperatorNamespace,
		},
		Spec: krknv1alpha1.KrknOperatorTargetProviderSpec{
			OperatorName: testOperatorName,
			Active:       true,
		},
	}

	reconciler := setupTestReconciler(request, readyTarget, notReadyTarget, provider)
	ctx := context.Background()

	_, err := reconciler.Reconcile(ctx, ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      testRequestName,
			Namespace: testOperatorNamespace,
		},
	})

	if err != nil {
		t.Fatalf("Reconcile failed: %v", err)
	}

	// Verify only ready target was included
	var updated krknv1alpha1.KrknTargetRequest
	if err := reconciler.Get(ctx, types.NamespacedName{
		Name:      testRequestName,
		Namespace: testOperatorNamespace,
	}, &updated); err != nil {
		t.Fatalf("Failed to get request: %v", err)
	}

	targets, exists := updated.Status.TargetData[testOperatorName]
	if !exists {
		t.Fatal("Expected target data to exist for krkn-operator")
	}

	if len(targets) != 1 {
		t.Errorf("Expected 1 target, got %d", len(targets))
	}

	if targets[0].ClusterName != "ready-cluster" {
		t.Errorf("Expected cluster name 'ready-cluster', got %s", targets[0].ClusterName)
	}
}
