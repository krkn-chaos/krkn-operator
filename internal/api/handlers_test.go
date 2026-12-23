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

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/krkn-chaos/krknctl/pkg/typing"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

func TestGetClusters_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)
	online := true
	checkedAt := metav1.NewTime(time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC))

	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-request",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: "test-uuid",
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "Completed",
			TargetData: map[string][]krknv1alpha1.ClusterTarget{
				"operator-1": {
					{
						ClusterName:   "cluster-1",
						ClusterAPIURL: "https://api.cluster1.example.com",
						ClusterStatus: krknv1alpha1.ClusterStatusHealthy,
						Online:        &online,
						CheckedAt:     &checkedAt,
					},
					{
						ClusterName:   "cluster-2",
						ClusterAPIURL: "https://api.cluster2.example.com",
					},
				},
			},
		},
	}

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(targetRequest).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", ClustersPath+"?id=test-request", nil)
	w := httptest.NewRecorder()
	handler.GetClusters(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status code %d, got %d", http.StatusOK, w.Code)
	}

	var response ClustersResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Status != "Completed" {
		t.Errorf("Expected status 'Completed', got '%s'", response.Status)
	}

	if len(response.TargetData) != 1 {
		t.Errorf("Expected 1 operator in TargetData, got %d", len(response.TargetData))
	}

	if len(response.TargetData["operator-1"]) != 2 {
		t.Errorf("Expected 2 clusters for operator-1, got %d", len(response.TargetData["operator-1"]))
	}

	cluster := response.TargetData["operator-1"][0]
	if cluster.Online == nil || !*cluster.Online {
		t.Errorf("Expected cluster-1 to be online, got %v", cluster.Online)
	}
	if cluster.CheckedAt == nil || !cluster.CheckedAt.Equal(&checkedAt) {
		t.Errorf("Expected checked-at %v, got %v", checkedAt, cluster.CheckedAt)
	}
	if cluster.ClusterStatus != krknv1alpha1.ClusterStatusHealthy {
		t.Errorf("Expected cluster-status %q, got %q", krknv1alpha1.ClusterStatusHealthy, cluster.ClusterStatus)
	}
}

func TestGetClusters_NotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", ClustersPath+"?id=non-existent", nil)
	w := httptest.NewRecorder()
	handler.GetClusters(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status code %d, got %d", http.StatusNotFound, w.Code)
	}

	var response ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Error != "not_found" {
		t.Errorf("Expected error 'not_found', got '%s'", response.Error)
	}
}

func TestHealthCheck(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", HealthPath, nil)
	w := httptest.NewRecorder()
	handler.HealthCheck(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status code %d, got %d", http.StatusOK, w.Code)
	}

	var response struct {
		Status                       string `json:"status"`
		ScenarioRunBaselineSupported bool   `json:"scenarioRunBaselineSupported"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Status != "healthy" {
		t.Errorf("Expected status 'healthy', got '%s'", response.Status)
	}
	if !response.ScenarioRunBaselineSupported {
		t.Error("Expected scenarioRunBaselineSupported to be true")
	}
}

func TestPostTarget_LegacyEndpoint(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("POST", TargetsPath, nil)
	w := httptest.NewRecorder()
	handler.PostTarget(w, req)

	if w.Code != http.StatusAccepted {
		t.Errorf("Expected status code %d (Processing), got %d", http.StatusAccepted, w.Code)
	}

	var response map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response["uuid"] == "" {
		t.Error("Expected uuid in response, got empty string")
	}

	// Verify that KrknTargetRequest CR was created
	var targetRequest krknv1alpha1.KrknTargetRequest
	err := fakeClient.Get(req.Context(), client.ObjectKey{
		Name:      response["uuid"],
		Namespace: "default",
	}, &targetRequest)

	if err != nil {
		t.Errorf("Failed to get created KrknTargetRequest: %v", err)
	}

	if targetRequest.Spec.UUID != response["uuid"] {
		t.Errorf("Expected UUID '%s', got '%s'", response["uuid"], targetRequest.Spec.UUID)
	}
}

func TestGetTargetByUUID_NotCompleted(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-uuid",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: "test-uuid",
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "Pending",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(targetRequest).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", TargetsPath+"/test-uuid", nil)
	w := httptest.NewRecorder()
	handler.GetTargetByUUID(w, req)

	if w.Code != http.StatusAccepted {
		t.Errorf("Expected status code %d (Processing), got %d", http.StatusAccepted, w.Code)
	}
}

func TestGetTargetByUUID_Completed(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-uuid",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: "test-uuid",
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "Completed",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(targetRequest).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", TargetsPath+"/test-uuid", nil)
	w := httptest.NewRecorder()
	handler.GetTargetByUUID(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status code %d (OK), got %d", http.StatusOK, w.Code)
	}
}

func TestGetTargetByUUID_NotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", TargetsPath+"/non-existent-uuid", nil)
	w := httptest.NewRecorder()
	handler.GetTargetByUUID(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status code %d (Not Found), got %d", http.StatusNotFound, w.Code)
	}
}

func TestGetTargetByUUID_DeletingReturnsConflict(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "deleting-uuid",
			Namespace:  "default",
			Finalizers: []string{"krkn.krkn-chaos.dev/ai-target-protection"},
		},
		Spec:   krknv1alpha1.KrknTargetRequestSpec{UUID: "deleting-uuid"},
		Status: krknv1alpha1.KrknTargetRequestStatus{Status: "Completed"},
	}

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(targetRequest).Build()
	if err := fakeClient.Delete(context.Background(), targetRequest); err != nil {
		t.Fatal(err)
	}
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodGet, TargetsPath+"/deleting-uuid", nil)
	w := httptest.NewRecorder()
	handler.GetTargetByUUID(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("GetTargetByUUID status = %d, want %d (%s)", w.Code, http.StatusConflict, w.Body.String())
	}
	var errResp ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&errResp); err != nil {
		t.Fatal(err)
	}
	if errResp.Error != "target_deleting" {
		t.Fatalf("error = %q, want %q", errResp.Error, "target_deleting")
	}
}

func TestGetClusters_DeletingReturnsConflict(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "deleting-clusters-uuid",
			Namespace:  "default",
			Finalizers: []string{"krkn.krkn-chaos.dev/ai-target-protection"},
		},
		Spec:   krknv1alpha1.KrknTargetRequestSpec{UUID: "deleting-clusters-uuid"},
		Status: krknv1alpha1.KrknTargetRequestStatus{Status: "Completed"},
	}

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(targetRequest).Build()
	if err := fakeClient.Delete(context.Background(), targetRequest); err != nil {
		t.Fatal(err)
	}
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodGet, ClustersPath+"?id=deleting-clusters-uuid", nil)
	w := httptest.NewRecorder()
	handler.GetClusters(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("GetClusters status = %d, want %d (%s)", w.Code, http.StatusConflict, w.Body.String())
	}
	var errResp ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&errResp); err != nil {
		t.Fatal(err)
	}
	if errResp.Error != "target_deleting" {
		t.Fatalf("error = %q, want %q", errResp.Error, "target_deleting")
	}
}

// TestDeleteTargetByUUID_Success tests successful deletion of a KrknTargetRequest
func TestDeleteTargetByUUID_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	// Create a KrknTargetRequest to delete
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-uuid-delete",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: "test-uuid-delete",
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "Completed",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(targetRequest, TestJWTSecret("default")).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodDelete, TargetsPath+"/test-uuid-delete", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()
	handler.DeleteTargetByUUID(w, req)

	// Verify response
	if w.Code != http.StatusNoContent {
		t.Errorf("Expected status code %d (No Content), got %d. Body: %s",
			http.StatusNoContent, w.Code, w.Body.String())
	}

	// Verify the KrknTargetRequest was actually deleted
	ctx := context.Background()
	var deletedRequest krknv1alpha1.KrknTargetRequest
	err := fakeClient.Get(ctx, types.NamespacedName{
		Name:      "test-uuid-delete",
		Namespace: "default",
	}, &deletedRequest)

	if err == nil {
		t.Error("Expected KrknTargetRequest to be deleted, but it still exists")
	}
	if !apierrors.IsNotFound(err) {
		t.Errorf("Expected NotFound error, got: %v", err)
	}
}

// TestDeleteTargetByUUID_NotFound tests deletion of non-existent KrknTargetRequest
func TestDeleteTargetByUUID_NotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(TestJWTSecret("default")).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodDelete, TargetsPath+"/non-existent-uuid", nil)
	w := httptest.NewRecorder()
	handler.DeleteTargetByUUID(w, req)

	// Verify 404 response
	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status code %d (Not Found), got %d", http.StatusNotFound, w.Code)
	}

	// Verify error response structure
	var errResp ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("Failed to unmarshal error response: %v", err)
	}

	if errResp.Error != "not_found" {
		t.Errorf("Expected error code 'not_found', got '%s'", errResp.Error)
	}
	if !strings.Contains(errResp.Message, "non-existent-uuid") {
		t.Errorf("Expected error message to contain UUID, got '%s'", errResp.Message)
	}
}

// TestDeleteTargetByUUID_InvalidUUID tests deletion with malformed UUID
func TestDeleteTargetByUUID_InvalidUUID(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(TestJWTSecret("default")).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	// Test with empty UUID (no path suffix)
	req := httptest.NewRequest(http.MethodDelete, TargetsPath+"/", nil)
	w := httptest.NewRecorder()
	handler.DeleteTargetByUUID(w, req)

	// Verify 400 Bad Request response
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status code %d (Bad Request), got %d", http.StatusBadRequest, w.Code)
	}

	var errResp ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("Failed to unmarshal error response: %v", err)
	}

	if errResp.Error != "bad_request" {
		t.Errorf("Expected error code 'bad_request', got '%s'", errResp.Error)
	}
}

// TestPostTarget_SetsOwnerLabel verifies owner label is set correctly on creation
func TestPostTarget_SetsOwnerLabel(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodPost, TargetsPath, nil)
	req = req.WithContext(createUserContext("user@test.local"))
	w := httptest.NewRecorder()
	handler.PostTarget(w, req)

	if w.Code != http.StatusAccepted {
		t.Errorf("Expected status code %d, got %d. Body: %s",
			http.StatusAccepted, w.Code, w.Body.String())
	}

	var response map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	// Verify the created resource has owner label
	var targetRequest krknv1alpha1.KrknTargetRequest
	err := fakeClient.Get(context.Background(), types.NamespacedName{
		Name:      response["uuid"],
		Namespace: "default",
	}, &targetRequest)

	if err != nil {
		t.Fatalf("Failed to get created KrknTargetRequest: %v", err)
	}

	ownerLabel := targetRequest.Labels["krkn.krkn-chaos.dev/owner-user"]
	expectedOwner := "user-test-local" // sanitized from user@test.local
	if ownerLabel != expectedOwner {
		t.Errorf("Expected owner label '%s', got '%s'", expectedOwner, ownerLabel)
	}
}

// TestDeleteTargetByUUID_OwnerCanDelete verifies owner can delete their own resource
func TestDeleteTargetByUUID_OwnerCanDelete(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	// Create a KrknTargetRequest with owner label
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-uuid-owner",
			Namespace: "default",
			Labels: map[string]string{
				"krkn.krkn-chaos.dev/owner-user": "user-test-local",
			},
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: "test-uuid-owner",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(targetRequest, TestJWTSecret("default")).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodDelete, TargetsPath+"/test-uuid-owner", nil)
	req = req.WithContext(createUserContext("user@test.local"))
	w := httptest.NewRecorder()
	handler.DeleteTargetByUUID(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("Expected status code %d (No Content), got %d. Body: %s",
			http.StatusNoContent, w.Code, w.Body.String())
	}

	// Verify the resource was actually deleted
	var deletedRequest krknv1alpha1.KrknTargetRequest
	err := fakeClient.Get(context.Background(), types.NamespacedName{
		Name:      "test-uuid-owner",
		Namespace: "default",
	}, &deletedRequest)

	if err == nil {
		t.Error("Expected KrknTargetRequest to be deleted, but it still exists")
	}
}

// TestDeleteTargetByUUID_NonOwner_Forbidden verifies non-owner cannot delete
func TestDeleteTargetByUUID_NonOwner_Forbidden(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	// Create a KrknTargetRequest owned by user1
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-uuid-nonowner",
			Namespace: "default",
			Labels: map[string]string{
				"krkn.krkn-chaos.dev/owner-user": "user1-test-local",
			},
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: "test-uuid-nonowner",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(targetRequest, TestJWTSecret("default")).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	// Try to delete as user2 (not the owner)
	req := httptest.NewRequest(http.MethodDelete, TargetsPath+"/test-uuid-nonowner", nil)
	req = req.WithContext(createUserContext("user2@test.local"))
	w := httptest.NewRecorder()
	handler.DeleteTargetByUUID(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected status code %d (Forbidden), got %d. Body: %s",
			http.StatusForbidden, w.Code, w.Body.String())
	}

	var errResp ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("Failed to unmarshal error response: %v", err)
	}

	if errResp.Error != "forbidden" {
		t.Errorf("Expected error code 'forbidden', got '%s'", errResp.Error)
	}

	if !strings.Contains(errResp.Message, "You can only delete resources you created") {
		t.Errorf("Expected error message about ownership, got '%s'", errResp.Message)
	}

	// Verify the resource was NOT deleted
	var existingRequest krknv1alpha1.KrknTargetRequest
	err := fakeClient.Get(context.Background(), types.NamespacedName{
		Name:      "test-uuid-nonowner",
		Namespace: "default",
	}, &existingRequest)

	if err != nil {
		t.Errorf("Target should still exist but got error: %v", err)
	}
}

// TestDeleteTargetByUUID_AdminCanDeleteAnyResource verifies admin can delete any resource
func TestDeleteTargetByUUID_AdminCanDeleteAnyResource(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	// Create a KrknTargetRequest owned by user1
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-uuid-admin-delete",
			Namespace: "default",
			Labels: map[string]string{
				"krkn.krkn-chaos.dev/owner-user": "user1-test-local",
			},
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: "test-uuid-admin-delete",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(targetRequest, TestJWTSecret("default")).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	// Delete as admin (not the owner)
	req := httptest.NewRequest(http.MethodDelete, TargetsPath+"/test-uuid-admin-delete", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()
	handler.DeleteTargetByUUID(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("Expected status code %d (No Content), got %d. Body: %s",
			http.StatusNoContent, w.Code, w.Body.String())
	}

	// Verify the resource was deleted
	var deletedRequest krknv1alpha1.KrknTargetRequest
	err := fakeClient.Get(context.Background(), types.NamespacedName{
		Name:      "test-uuid-admin-delete",
		Namespace: "default",
	}, &deletedRequest)

	if err == nil {
		t.Error("Expected KrknTargetRequest to be deleted, but it still exists")
	}
}

// TestTargetsHandler_DELETE tests routing to DeleteTargetByUUID via TargetsHandler
func TestTargetsHandler_DELETE(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	// Create a KrknTargetRequest to delete
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-uuid-handler",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: "test-uuid-handler",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(targetRequest, TestJWTSecret("default")).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	// Test DELETE method is routed correctly
	req := httptest.NewRequest(http.MethodDelete, TargetsPath+"/test-uuid-handler", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()
	handler.TargetsHandler(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("Expected status code %d (No Content), got %d", http.StatusNoContent, w.Code)
	}
}

// TestTargetsHandler_UnsupportedMethod tests that unsupported methods return 405
func TestTargetsHandler_UnsupportedMethod(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(TestJWTSecret("default")).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	// Test unsupported method (PATCH)
	req := httptest.NewRequest(http.MethodPatch, TargetsPath+"/test-uuid", nil)
	w := httptest.NewRecorder()
	handler.TargetsHandler(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected status code %d (Method Not Allowed), got %d", http.StatusMethodNotAllowed, w.Code)
	}

	var errResp ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("Failed to unmarshal error response: %v", err)
	}

	if errResp.Error != "method_not_allowed" {
		t.Errorf("Expected error code 'method_not_allowed', got '%s'", errResp.Error)
	}
	if !strings.Contains(errResp.Message, "GET, POST, and DELETE") {
		t.Errorf("Expected error message to list allowed methods, got '%s'", errResp.Message)
	}
}

func setupScenarioRunTestHandler(targetRequestID string, clusters map[string]string) *Handler {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	// Create managed-clusters structure
	managedClusters := map[string]map[string]map[string]string{
		"krkn-operator-acm": make(map[string]map[string]string),
	}

	for clusterName, kubeconfig := range clusters {
		managedClusters["krkn-operator-acm"][clusterName] = map[string]string{
			"kubeconfig": kubeconfig,
		}
	}

	managedClustersJSON, _ := json.Marshal(managedClusters)

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      targetRequestID,
			Namespace: "default",
		},
		Data: map[string][]byte{
			"managed-clusters": managedClustersJSON,
		},
	}

	// Create KrknTargetRequest with completed status and cluster API URLs
	clusterTargets := make([]krknv1alpha1.ClusterTarget, 0, len(clusters))
	for clusterName := range clusters {
		clusterTargets = append(clusterTargets, krknv1alpha1.ClusterTarget{
			ClusterName:   clusterName,
			ClusterAPIURL: "https://" + clusterName + ".example.com:6443",
		})
	}

	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      targetRequestID,
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: "test-uuid",
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "Completed",
			TargetData: map[string][]krknv1alpha1.ClusterTarget{
				"krkn-operator": clusterTargets,
			},
		},
	}

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(secret, targetRequest).Build()
	fakeClientset := fake.NewSimpleClientset()
	return NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")
}

func TestPostScenarioRun_SingleTarget_Success(t *testing.T) {
	targetRequestID := "test-request-id"
	clusterName := "test-cluster"
	kubeconfig := "YXBpVmVyc2lvbjogdjEKa2luZDogQ29uZmlnCmNsdXN0ZXJzOiBbXQpjb250ZXh0czogW10KdXNlcnM6IFtd"

	handler := setupScenarioRunTestHandler(targetRequestID, map[string]string{
		clusterName: kubeconfig,
	})

	// Test
	reqBody := `{
		"targetRequestID": "test-request-id",
		"targetClusters": {
			"krkn-operator": ["test-cluster"]
		},
		"scenario": {"name": "pod-delete", "private": false}
	}`

	req := httptest.NewRequest("POST", ScenariosRunPath, strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.PostScenarioRun(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status code %d, got %d. Body: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	var response ScenarioRunCreateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.TotalTargets != 1 {
		t.Errorf("Expected TotalTargets=1, got %d", response.TotalTargets)
	}

	// TargetClusters is a map[string][]string (provider -> cluster names)
	totalClusters := 0
	for _, clusters := range response.TargetClusters {
		totalClusters += len(clusters)
	}

	if totalClusters != 1 {
		t.Fatalf("Expected 1 cluster in response, got %d", totalClusters)
	}

	// Verify cluster name exists in any provider
	foundCluster := false
	for _, clusters := range response.TargetClusters {
		for _, cluster := range clusters {
			if cluster == clusterName {
				foundCluster = true
				break
			}
		}
	}

	if !foundCluster {
		t.Errorf("Expected to find cluster '%s' in TargetClusters", clusterName)
	}

	if response.ScenarioRunName == "" {
		t.Error("Expected ScenarioRunName to be set")
	}

	if !strings.HasPrefix(response.ScenarioRunName, "pod-delete-") {
		t.Errorf("Expected ScenarioRunName to start with 'pod-delete-', got '%s'", response.ScenarioRunName)
	}
}

func TestPostScenarioRun_MissingTargetUUIDs(t *testing.T) {
	handler := setupScenarioRunTestHandler("test-id", map[string]string{})

	// Test
	reqBody := `{
		"scenario": {"name": "pod-delete", "private": false}
	}`

	req := httptest.NewRequest("POST", ScenariosRunPath, strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.PostScenarioRun(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status code %d, got %d", http.StatusBadRequest, w.Code)
	}

	var response ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Error != "bad_request" {
		t.Errorf("Expected error='bad_request', got '%s'", response.Error)
	}
}

func TestPostScenarioRun_MultipleTargets_AllSuccess(t *testing.T) {
	kubeconfig := "YXBpVmVyc2lvbjogdjEKa2luZDogQ29uZmlnCmNsdXN0ZXJzOiBbXQpjb250ZXh0czogW10KdXNlcnM6IFtd"

	handler := setupScenarioRunTestHandler("test-request-id", map[string]string{
		"cluster-1": kubeconfig,
		"cluster-2": kubeconfig,
		"cluster-3": kubeconfig,
	})

	// Test
	reqBody := `{
		"targetRequestID": "test-request-id",
		"targetClusters": {
			"krkn-operator": ["cluster-1", "cluster-2", "cluster-3"]
		},
		"scenario": {"name": "pod-delete", "private": false}
	}`

	req := httptest.NewRequest("POST", ScenariosRunPath, strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.PostScenarioRun(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status code %d, got %d. Body: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	var response ScenarioRunCreateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.TotalTargets != 3 {
		t.Errorf("Expected TotalTargets=3, got %d", response.TotalTargets)
	}

	// Count total clusters across all providers
	totalClusters := 0
	for _, clusters := range response.TargetClusters {
		totalClusters += len(clusters)
	}

	if totalClusters != 3 {
		t.Fatalf("Expected 3 clusters in response, got %d", totalClusters)
	}

	if response.ScenarioRunName == "" {
		t.Error("Expected ScenarioRunName to be set")
	}
}

func TestPostScenarioRun_MultipleTargets_PartialFailure(t *testing.T) {
	kubeconfig := "YXBpVmVyc2lvbjogdjEKa2luZDogQ29uZmlnCmNsdXN0ZXJzOiBbXQpjb250ZXh0czogW10KdXNlcnM6IFtd"

	handler := setupScenarioRunTestHandler("test-request-id", map[string]string{
		"cluster-1": kubeconfig,
		"cluster-2": kubeconfig,
		// "invalid" cluster is intentionally not included
	})

	reqBody := `{
		"targetRequestID": "test-request-id",
		"targetClusters": {
			"krkn-operator": ["cluster-1", "invalid", "cluster-2"]
		},
		"scenario": {"name": "pod-delete", "private": false}
	}`

	req := httptest.NewRequest("POST", ScenariosRunPath, strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.PostScenarioRun(w, req)

	// Note: With CRD-based approach, the CR is created successfully even if some clusters are invalid.
	// The controller will handle the failures when reconciling.
	if w.Code != http.StatusCreated {
		t.Errorf("Expected status code %d, got %d", http.StatusCreated, w.Code)
	}

	var response ScenarioRunCreateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.TotalTargets != 3 {
		t.Errorf("Expected TotalTargets=3, got %d", response.TotalTargets)
	}

	// Count total clusters across all providers
	totalClusters := 0
	for _, clusters := range response.TargetClusters {
		totalClusters += len(clusters)
	}

	if totalClusters != 3 {
		t.Fatalf("Expected 3 clusters in response, got %d", totalClusters)
	}

	if response.ScenarioRunName == "" {
		t.Error("Expected ScenarioRunName to be set")
	}
}

func TestPostScenarioRun_MultipleTargets_AllFailure(t *testing.T) {
	// Note: With CRD-based approach, the CR is created successfully even with invalid clusters.
	// The controller will handle the failures when reconciling.
	// Empty cluster map - all requests will fail at reconciliation time
	handler := setupScenarioRunTestHandler("test-request-id", map[string]string{})

	// Test
	reqBody := `{
		"targetRequestID": "test-request-id",
		"targetClusters": {
			"krkn-operator": ["invalid-1", "invalid-2"]
		},
		"scenario": {"name": "pod-delete", "private": false}
	}`

	req := httptest.NewRequest("POST", ScenariosRunPath, strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.PostScenarioRun(w, req)

	// CR creation succeeds even with invalid clusters
	if w.Code != http.StatusCreated {
		t.Errorf("Expected status code %d, got %d", http.StatusCreated, w.Code)
	}

	var response ScenarioRunCreateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.TotalTargets != 2 {
		t.Errorf("Expected TotalTargets=2, got %d", response.TotalTargets)
	}

	if response.ScenarioRunName == "" {
		t.Error("Expected ScenarioRunName to be set")
	}
}

func TestPostScenarioRun_Validation_ClusterNames(t *testing.T) {
	tests := []struct {
		name        string
		reqBody     string
		expectedErr string
	}{
		{
			name:        "Empty array",
			reqBody:     `{"targetRequestID": "test-id", "targetClusters": {"krkn-operator": []}, "scenario": {"name": "test", "private": false}}`,
			expectedErr: "provider 'krkn-operator' must have at least one cluster",
		},
		{
			name:        "Duplicates",
			reqBody:     `{"targetRequestID": "test-id", "targetClusters": {"krkn-operator": ["cluster1", "cluster1"]}, "scenario": {"name": "test", "private": false}}`,
			expectedErr: "cluster 'cluster1' appears in multiple providers",
		},
		{
			name:        "Empty string",
			reqBody:     `{"targetRequestID": "test-id", "targetClusters": {"krkn-operator": ["cluster1", ""]}, "scenario": {"name": "test", "private": false}}`,
			expectedErr: "cluster names cannot be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := setupScenarioRunTestHandler("test-id", map[string]string{})

			req := httptest.NewRequest("POST", ScenariosRunPath, strings.NewReader(tt.reqBody))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.PostScenarioRun(w, req)

			if w.Code != http.StatusBadRequest {
				t.Errorf("Expected status code %d, got %d", http.StatusBadRequest, w.Code)
			}

			var response ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatalf("Failed to unmarshal response: %v", err)
			}

			if !strings.Contains(response.Message, tt.expectedErr) {
				t.Errorf("Expected error message to contain '%s', got '%s'", tt.expectedErr, response.Message)
			}
		})
	}
}

func TestListScenarioRuns_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	scenarioRun1 := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "run-1",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario: publicScenarioReference("pod-delete"),
			TargetClusters: map[string][]string{
				"krkn-operator": {"cluster-1"},
			},
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase:        "Running",
			TotalTargets: 1,
		},
	}

	scenarioRun2 := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "run-2",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario: publicScenarioReference("node-drain"),
			TargetClusters: map[string][]string{
				"krkn-operator": {"cluster-2"},
			},
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase:        "Succeeded",
			TotalTargets: 1,
		},
	}

	scenarioRun3 := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "run-3",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario: publicScenarioReference("pod-delete"),
			TargetClusters: map[string][]string{
				"krkn-operator": {"cluster-3"},
			},
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase:        "Failed",
			TotalTargets: 1,
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(scenarioRun1, scenarioRun2, scenarioRun3).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", ScenariosRunPath, nil)
	w := httptest.NewRecorder()
	handler.ListScenarioRuns(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status code %d, got %d", http.StatusOK, w.Code)
	}

	var response ScenarioRunListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if len(response.ScenarioRuns) != 3 {
		t.Errorf("Expected 3 scenario runs, got %d", len(response.ScenarioRuns))
	}

	// Verify scenario names are populated
	for _, run := range response.ScenarioRuns {
		if run.ScenarioName == "" {
			t.Errorf("Expected ScenarioName to be set for run %s", run.ScenarioRunName)
		}
	}
}

func TestListScenarioRuns_FilterByScenarioName(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	scenarioRun1 := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "run-1",
			Namespace: "default",
			Labels:    map[string]string{"krkn.dev/ai-run": "ai-run"},
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario: publicScenarioReference("pod-delete"),
			TargetClusters: map[string][]string{
				"krkn-operator": {"cluster-1"},
			},
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase:        "Running",
			TotalTargets: 1,
		},
	}

	scenarioRun2 := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "run-2",
			Namespace: "default",
			Labels:    map[string]string{"krkn.dev/ai-run": "other-run"},
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario: publicScenarioReference("node-drain"),
			TargetClusters: map[string][]string{
				"krkn-operator": {"cluster-2"},
			},
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase:        "Running",
			TotalTargets: 1,
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(scenarioRun1, scenarioRun2).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", ScenariosRunPath+"?scenarioName=pod-delete", nil)
	w := httptest.NewRecorder()
	handler.ListScenarioRuns(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status code %d, got %d", http.StatusOK, w.Code)
	}

	var response ScenarioRunListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if len(response.ScenarioRuns) != 1 {
		t.Errorf("Expected 1 scenario run, got %d", len(response.ScenarioRuns))
	}

	if response.ScenarioRuns[0].ScenarioName != "pod-delete" {
		t.Errorf("Expected ScenarioName='pod-delete', got '%s'", response.ScenarioRuns[0].ScenarioName)
	}

	labelReq := httptest.NewRequest(
		"GET", ScenariosRunPath+"?labelSelector=krkn.dev%2Fai-run%3Dai-run", nil,
	)
	labelResponse := httptest.NewRecorder()
	handler.ListScenarioRuns(labelResponse, labelReq)
	if labelResponse.Code != http.StatusOK {
		t.Fatalf("label filter returned status %d: %s", labelResponse.Code, labelResponse.Body.String())
	}
	if err := json.Unmarshal(labelResponse.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to unmarshal label-filtered response: %v", err)
	}
	if len(response.ScenarioRuns) != 1 || response.ScenarioRuns[0].ScenarioRunName != "run-1" {
		t.Fatalf("label filter returned unexpected runs: %+v", response.ScenarioRuns)
	}
}

// NOTE: Tests for deleteTargetRequest were removed - KrknTargetRequest is now owned by ScenarioRun
// and will be automatically deleted via Kubernetes garbage collection when ScenarioRun is deleted.

func TestPostScenarioRun_CustomRunName_StoredAndReturned(t *testing.T) {
	targetRequestID := "test-request-id"
	clusterName := "test-cluster"
	kubeconfig := "YXBpVmVyc2lvbjogdjEKa2luZDogQ29uZmlnCmNsdXN0ZXJzOiBbXQpjb250ZXh0czogW10KdXNlcnM6IFtd"

	handler := setupScenarioRunTestHandler(targetRequestID, map[string]string{
		clusterName: kubeconfig,
	})

	reqBody := `{
		"targetRequestID": "test-request-id",
		"targetClusters": {
			"krkn-operator": ["test-cluster"]
		},
		"scenario": {"name": "pod-delete", "private": false},
		"customRunName": "my-chaos-run"
	}`

	req := httptest.NewRequest("POST", ScenariosRunPath, strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.PostScenarioRun(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("Expected status code %d, got %d. Body: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	var response ScenarioRunCreateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.CustomRunName != "my-chaos-run" {
		t.Errorf("Expected CustomRunName='my-chaos-run' in create response, got '%s'", response.CustomRunName)
	}

	// Verify the CR was created with CustomRunName in spec
	ctx := context.Background()
	var scenarioRun krknv1alpha1.KrknScenarioRun
	if err := handler.client.Get(ctx, client.ObjectKey{Name: response.ScenarioRunName, Namespace: "default"}, &scenarioRun); err != nil {
		t.Fatalf("Failed to fetch created KrknScenarioRun: %v", err)
	}

	if scenarioRun.Spec.CustomRunName != "my-chaos-run" {
		t.Errorf("Expected KrknScenarioRun.Spec.CustomRunName='my-chaos-run', got '%s'", scenarioRun.Spec.CustomRunName)
	}
}

func TestPostScenarioRun_DuplicateCustomRunName_Conflict(t *testing.T) {
	targetRequestID := "test-request-id"
	clusterName := "test-cluster"
	kubeconfig := "YXBpVmVyc2lvbjogdjEKa2luZDogQ29uZmlnCmNsdXN0ZXJzOiBbXQpjb250ZXh0czogW10KdXNlcnM6IFtd"

	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	managedClusters := map[string]map[string]map[string]string{
		"krkn-operator-acm": {
			clusterName: {"kubeconfig": kubeconfig},
		},
	}
	managedClustersJSON, _ := json.Marshal(managedClusters)

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: targetRequestID, Namespace: "default"},
		Data:       map[string][]byte{"managed-clusters": managedClustersJSON},
	}

	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{Name: targetRequestID, Namespace: "default"},
		Spec:       krknv1alpha1.KrknTargetRequestSpec{UUID: "test-uuid"},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "Completed",
			TargetData: map[string][]krknv1alpha1.ClusterTarget{
				"krkn-operator": {{ClusterName: clusterName, ClusterAPIURL: "https://" + clusterName + ".example.com:6443"}},
			},
		},
	}

	// Name must match sanitizeResourceName("my-chaos-run") so the fake client returns
	// AlreadyExists when the handler attempts to create a run with the same custom name.
	existingRun := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-chaos-run",
			Namespace: "default",
			Labels:    map[string]string{"krkn.krkn-chaos.dev/custom-run-name": "my-chaos-run"},
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario:      publicScenarioReference("pod-delete"),
			CustomRunName: "my-chaos-run",
			TargetClusters: map[string][]string{
				"krkn-operator": {"cluster-1"},
			},
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(secret, targetRequest, existingRun).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	reqBody := `{
		"targetRequestID": "test-request-id",
		"targetClusters": {
			"krkn-operator": ["test-cluster"]
		},
		"scenario": {"name": "pod-delete", "private": false},
		"customRunName": "my-chaos-run"
	}`

	req := httptest.NewRequest("POST", ScenariosRunPath, strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.PostScenarioRun(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("Expected status code %d, got %d. Body: %s", http.StatusConflict, w.Code, w.Body.String())
	}

	var errResp ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("Failed to unmarshal error response: %v", err)
	}

	if errResp.Error != "conflict" {
		t.Errorf("Expected error='conflict', got '%s'", errResp.Error)
	}
}

func TestListScenarioRuns_IncludesCustomRunName(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	scenarioRun := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "pod-delete-abc123",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario:      publicScenarioReference("pod-delete"),
			CustomRunName: "my-chaos-run",
			TargetClusters: map[string][]string{
				"krkn-operator": {"cluster-1"},
			},
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase:        "Running",
			TotalTargets: 1,
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(scenarioRun).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", ScenariosRunPath, nil)
	w := httptest.NewRecorder()
	handler.ListScenarioRuns(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status code %d, got %d", http.StatusOK, w.Code)
	}

	var response ScenarioRunListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if len(response.ScenarioRuns) != 1 {
		t.Fatalf("Expected 1 scenario run, got %d", len(response.ScenarioRuns))
	}

	if response.ScenarioRuns[0].CustomRunName != "my-chaos-run" {
		t.Errorf("Expected CustomRunName='my-chaos-run' in list response, got '%s'", response.ScenarioRuns[0].CustomRunName)
	}
}

func TestGetScenarioRunStatus_IncludesCustomRunName(t *testing.T) {
	scheme := runtime.NewScheme()
	krknv1alpha1.AddToScheme(scheme)
	corev1.AddToScheme(scheme)

	scenarioRun := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "pod-delete-abc123",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario:       publicScenarioReference("pod-delete"),
			RollbackSource: &krknv1alpha1.RollbackSource{RunName: "source-run", JobID: "source-attempt"},
			CustomRunName:  "my-chaos-run",
			TargetClusters: map[string][]string{
				"krkn-operator": {"cluster-1"},
			},
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase:        "Running",
			TotalTargets: 1,
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(scenarioRun).
		Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", ScenariosRunPath+"/pod-delete-abc123", nil)
	w := httptest.NewRecorder()
	handler.GetScenarioRunStatus(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status code %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var response ScenarioRunStatusResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.CustomRunName != "my-chaos-run" {
		t.Errorf("Expected CustomRunName='my-chaos-run' in status response, got '%s'", response.CustomRunName)
	}

	if response.ScenarioRunName != "pod-delete-abc123" {
		t.Errorf("Expected ScenarioRunName='pod-delete-abc123', got '%s'", response.ScenarioRunName)
	}

	if response.ScenarioName != "pod-delete" {
		t.Errorf("Expected ScenarioName='pod-delete', got '%s'", response.ScenarioName)
	}
	if !response.IsRollback {
		t.Error("expected rollback identity from spec.rollbackSource in status response")
	}
}

func TestConvertInputFields(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	tests := []struct {
		name     string
		input    []typing.InputField
		expected []InputFieldResponse
	}{
		{
			name:     "empty fields",
			input:    []typing.InputField{},
			expected: []InputFieldResponse{},
		},
		{
			name: "field with group",
			input: []typing.InputField{
				{
					Name:     strPtr("timeout"),
					Variable: strPtr("TIMEOUT"),
					Type:     typing.String,
					Required: true,
					Group:    strPtr("advanced"),
				},
			},
			expected: []InputFieldResponse{
				{
					Name:     strPtr("timeout"),
					Variable: strPtr("TIMEOUT"),
					Type:     "string",
					Required: true,
					Group:    strPtr("advanced"),
				},
			},
		},
		{
			name: "field without group",
			input: []typing.InputField{
				{
					Name:     strPtr("duration"),
					Variable: strPtr("DURATION"),
					Type:     typing.Number,
				},
			},
			expected: []InputFieldResponse{
				{
					Name:     strPtr("duration"),
					Variable: strPtr("DURATION"),
					Type:     "number",
					Group:    nil,
				},
			},
		},
		{
			name: "file field with mount path",
			input: []typing.InputField{
				{
					Name:      strPtr("resiliency-file"),
					Variable:  strPtr("RESILIENCY_FILE"),
					Type:      typing.File,
					MountPath: strPtr("/home/krkn/resiliency-file.yaml"),
				},
			},
			expected: []InputFieldResponse{
				{
					Name:      strPtr("resiliency-file"),
					Variable:  strPtr("RESILIENCY_FILE"),
					Type:      "file",
					MountPath: strPtr("/home/krkn/resiliency-file.yaml"),
				},
			},
		},
		{
			name: "group type field",
			input: []typing.InputField{
				{
					Name:     strPtr("network-settings"),
					Variable: strPtr("network-settings"),
					Type:     typing.Group,
				},
			},
			expected: []InputFieldResponse{
				{
					Name:     strPtr("network-settings"),
					Variable: strPtr("network-settings"),
					Type:     "group",
				},
			},
		},
		{
			name: "multiple fields with mixed groups",
			input: []typing.InputField{
				{
					Name:     strPtr("param1"),
					Variable: strPtr("PARAM1"),
					Type:     typing.String,
					Group:    strPtr("basic"),
				},
				{
					Name:     strPtr("param2"),
					Variable: strPtr("PARAM2"),
					Type:     typing.Boolean,
					Group:    strPtr("advanced"),
					Default:  strPtr("true"),
					Secret:   true,
				},
				{
					Name:     strPtr("param3"),
					Variable: strPtr("PARAM3"),
					Type:     typing.Enum,
				},
			},
			expected: []InputFieldResponse{
				{
					Name:     strPtr("param1"),
					Variable: strPtr("PARAM1"),
					Type:     "string",
					Group:    strPtr("basic"),
				},
				{
					Name:     strPtr("param2"),
					Variable: strPtr("PARAM2"),
					Type:     "boolean",
					Group:    strPtr("advanced"),
					Default:  strPtr("true"),
					Secret:   true,
				},
				{
					Name:     strPtr("param3"),
					Variable: strPtr("PARAM3"),
					Type:     "enum",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := convertInputFields(tt.input)

			if len(result) != len(tt.expected) {
				t.Fatalf("expected %d fields, got %d", len(tt.expected), len(result))
			}

			for i, got := range result {
				exp := tt.expected[i]

				if got.Type != exp.Type {
					t.Errorf("field[%d] Type: expected %q, got %q", i, exp.Type, got.Type)
				}
				if (got.Group == nil) != (exp.Group == nil) {
					t.Errorf("field[%d] Group: expected nil=%v, got nil=%v", i, exp.Group == nil, got.Group == nil)
				} else if got.Group != nil && *got.Group != *exp.Group {
					t.Errorf("field[%d] Group: expected %q, got %q", i, *exp.Group, *got.Group)
				}
				if (got.Name == nil) != (exp.Name == nil) {
					t.Errorf("field[%d] Name: expected nil=%v, got nil=%v", i, exp.Name == nil, got.Name == nil)
				} else if got.Name != nil && *got.Name != *exp.Name {
					t.Errorf("field[%d] Name: expected %q, got %q", i, *exp.Name, *got.Name)
				}
				if got.Required != exp.Required {
					t.Errorf("field[%d] Required: expected %v, got %v", i, exp.Required, got.Required)
				}
				if got.Secret != exp.Secret {
					t.Errorf("field[%d] Secret: expected %v, got %v", i, exp.Secret, got.Secret)
				}

				jsonBytes, err := json.Marshal(got)
				if err != nil {
					t.Fatalf("field[%d] failed to marshal to JSON: %v", i, err)
				}
				var jsonMap map[string]interface{}
				if err := json.Unmarshal(jsonBytes, &jsonMap); err != nil {
					t.Fatalf("field[%d] failed to unmarshal JSON: %v", i, err)
				}
				if exp.Group != nil {
					if jsonMap["group"] != *exp.Group {
						t.Errorf("field[%d] JSON group: expected %q, got %v", i, *exp.Group, jsonMap["group"])
					}
				} else {
					if _, exists := jsonMap["group"]; exists {
						t.Errorf("field[%d] JSON group: expected absent for nil Group, but found %v", i, jsonMap["group"])
					}
				}
			}
		})
	}
}

func TestConvertInputFieldsPreservesClusterObjectMetadata(t *testing.T) {
	var fields []typing.InputField
	input := `[{"name":"target","variable":"TARGET","type":"string","cluster_object":{"source":"pod_name","format":"comma","namespace_variable":"TARGET_NAMESPACE","kind_variable":"OBJECT_TYPE","parent_variable":"PARENT_POD"}}]`
	if err := json.Unmarshal([]byte(input), &fields); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(convertInputFields(fields))
	if err != nil {
		t.Fatal(err)
	}
	var response []map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &response); err != nil {
		t.Fatal(err)
	}
	var metadata map[string]string
	if err := json.Unmarshal(response[0]["cluster_object"], &metadata); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"source": "pod_name", "format": "comma", "namespace_variable": "TARGET_NAMESPACE",
		"kind_variable": "OBJECT_TYPE", "parent_variable": "PARENT_POD",
	}
	if !reflect.DeepEqual(metadata, want) {
		t.Errorf("cluster_object = %v, want %v", metadata, want)
	}
	for _, legacy := range []string{"cluster_object_format", "cluster_object_namespace_variable", "cluster_object_kind_variable", "cluster_object_parent_variable"} {
		if _, found := response[0][legacy]; found {
			t.Errorf("legacy key %q in response: %s", legacy, encoded)
		}
	}
}

func TestMaskToken(t *testing.T) {
	tests := []struct {
		name     string
		token    string
		expected string
	}{
		{
			name:     "empty string",
			token:    "",
			expected: "***",
		},
		{
			name:     "short token under 20 chars",
			token:    "abcdef",
			expected: "***",
		},
		{
			name:     "exactly 20 chars",
			token:    "12345678901234567890",
			expected: "***",
		},
		{
			name:     "21 chars shows first 10 and last 10",
			token:    "123456789012345678901",
			expected: "1234567890...2345678901",
		},
		{
			name:     "long JWT-like token",
			token:    "access_token.eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.payload.signature",
			expected: "access_tok....signature",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := maskToken(tt.token)
			if result != tt.expected {
				t.Errorf("maskToken(%q) = %q, want %q", tt.token, result, tt.expected)
			}
		})
	}
}

// TestSanitizeHeaders verifies that credential-bearing headers are masked while
// non-sensitive headers pass through unchanged, and that the original header map
// is never mutated. Header key matching must be case-insensitive/canonicalized.
func TestSanitizeHeaders(t *testing.T) {
	jwt := "access_token.eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.payload.signature"

	original := http.Header{}
	original.Set("Sec-WebSocket-Protocol", jwt)
	original.Set("Authorization", "Bearer "+jwt)
	original.Set("Cookie", "session="+jwt)
	original.Set("User-Agent", "test-agent/1.0")
	original.Set("Sec-WebSocket-Version", "13")

	sanitized := sanitizeHeaders(original)

	// Sensitive headers must be masked (never contain the raw secret).
	sensitive := []string{"Sec-WebSocket-Protocol", "Authorization", "Cookie"}
	for _, name := range sensitive {
		got := sanitized.Get(name)
		if got == "" {
			t.Errorf("expected header %q to be present (masked), got empty", name)
		}
		if strings.Contains(got, jwt) {
			t.Errorf("header %q leaked raw secret: %q", name, got)
		}
	}

	// Non-sensitive headers must pass through unchanged.
	if got := sanitized.Get("User-Agent"); got != "test-agent/1.0" {
		t.Errorf("User-Agent = %q, want unchanged", got)
	}
	if got := sanitized.Get("Sec-WebSocket-Version"); got != "13" {
		t.Errorf("Sec-WebSocket-Version = %q, want unchanged", got)
	}

	// The original map must not be mutated by sanitization.
	if got := original.Get("Authorization"); got != "Bearer "+jwt {
		t.Errorf("original Authorization header was mutated: %q", got)
	}
	if got := original.Get("Sec-WebSocket-Protocol"); got != jwt {
		t.Errorf("original Sec-WebSocket-Protocol header was mutated: %q", got)
	}
}
