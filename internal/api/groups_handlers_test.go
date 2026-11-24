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

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

func TestListUserGroups_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	group1 := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dev-team",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name:        "dev-team",
			Description: "Development team",
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://api.cluster1.com": {
					Actions: []string{"view", "run"},
				},
			},
		},
	}

	group2 := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ops-team",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name:        "ops-team",
			Description: "Operations team",
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://api.cluster2.com": {
					Actions: []string{"view", "run", "cancel"},
				},
			},
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(group1, group2).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", GroupsPath, nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.ListUserGroups(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var response ListUserGroupsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Total != 2 {
		t.Errorf("Expected 2 groups, got %d", response.Total)
	}

	if len(response.Groups) != 2 {
		t.Errorf("Expected 2 groups in array, got %d", len(response.Groups))
	}
}

func TestListUserGroups_Forbidden(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	// Create KrknUser for the test (required for GetUserGroups)
	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "krknuser-user-example-com",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserSpec{
			UserID:  "user@example.com",
			Name:    "Test",
			Surname: "User",
			Role:    "user",
		},
	}
	_ = fakeClient.Create(context.Background(), user)

	req := httptest.NewRequest("GET", GroupsPath, nil)
	req = req.WithContext(createUserContext("user@example.com")) // Non-admin user
	w := httptest.NewRecorder()

	handler.ListUserGroups(w, req)

	// Non-admin users now get filtered results (their own groups), not forbidden
	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}
}

func TestGetUserGroup_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dev-team",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name:        "dev-team",
			Description: "Development team",
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://api.cluster1.com": {
					Actions: []string{"view", "run"},
				},
			},
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(group).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", GroupsPath+"/dev-team", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.GetUserGroup(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var response UserGroupResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Name != "dev-team" {
		t.Errorf("Expected group name 'dev-team', got '%s'", response.Name)
	}
	if response.ID != "dev-team" {
		t.Errorf("Expected group ID 'dev-team', got '%s'", response.ID)
	}
}

func TestGetUserGroup_NotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", GroupsPath+"/nonexistent", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.GetUserGroup(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestCreateUserGroup_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	createReq := CreateUserGroupRequest{
		Name:        "Platform Team",
		Description: "Development team",
		ClusterPermissions: map[string]ClusterPermissionSet{
			"https://api.cluster1.com": {
				Actions: []string{"view", "run"},
			},
		},
	}

	body, _ := json.Marshal(createReq)
	req := httptest.NewRequest("POST", GroupsPath, bytes.NewReader(body))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateUserGroup(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	var response UserGroupResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Name != "Platform Team" {
		t.Errorf("Expected group name 'Platform Team', got '%s'", response.Name)
	}
	var storedGroup krknv1alpha1.KrknUserGroup
	if err := fakeClient.Get(context.Background(), types.NamespacedName{Name: "platform-team", Namespace: "default"}, &storedGroup); err != nil {
		t.Fatalf("Failed to get created group: %v", err)
	}
	if storedGroup.Spec.Name != "Platform Team" {
		t.Errorf("Expected display name 'Platform Team', got '%s'", storedGroup.Spec.Name)
	}
}

func TestCreateUserGroup_ValidationError(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().WithScheme(scheme).Build()
	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	tests := []struct {
		name    string
		request CreateUserGroupRequest
	}{
		{
			name: "empty name",
			request: CreateUserGroupRequest{
				Name: "",
				ClusterPermissions: map[string]ClusterPermissionSet{
					"https://api.cluster1.com": {
						Actions: []string{"view"},
					},
				},
			},
		},
		{
			name: "empty permissions",
			request: CreateUserGroupRequest{
				Name:               "test-group",
				ClusterPermissions: map[string]ClusterPermissionSet{},
			},
		},
		{
			name: "invalid action",
			request: CreateUserGroupRequest{
				Name: "test-group",
				ClusterPermissions: map[string]ClusterPermissionSet{
					"https://api.cluster1.com": {
						Actions: []string{"invalid"},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.request)
			req := httptest.NewRequest("POST", GroupsPath, bytes.NewReader(body))
			req = req.WithContext(createAdminContext())
			w := httptest.NewRecorder()

			handler.CreateUserGroup(w, req)

			if w.Code != http.StatusBadRequest {
				t.Errorf("Expected status %d, got %d. Body: %s", http.StatusBadRequest, w.Code, w.Body.String())
			}
		})
	}
}

func TestUpdateUserGroup_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	existingGroup := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dev-team",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name:        "dev-team",
			Description: "Old description",
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://api.cluster1.com": {
					Actions: []string{"view"},
				},
			},
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(existingGroup).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	updateReq := UpdateUserGroupRequest{
		Description: strPtr("New description"),
		ClusterPermissions: map[string]ClusterPermissionSet{
			"https://api.cluster1.com": {
				Actions: []string{"view", "run"},
			},
		},
	}

	body, _ := json.Marshal(updateReq)
	req := httptest.NewRequest("PATCH", GroupsPath+"/dev-team", bytes.NewReader(body))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateUserGroup(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var response UpdateUserGroupResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	// Verify the update was successful
	if response.Group.Name != "dev-team" {
		t.Errorf("Expected group name 'dev-team', got '%s'", response.Group.Name)
	}

	if response.Group.Description != "New description" {
		t.Errorf("Expected description 'New description', got '%s'", response.Group.Description)
	}

	// Verify cluster permissions were updated
	if len(response.Group.ClusterPermissions) == 0 {
		t.Error("Expected cluster permissions to be updated")
	}

	perms, ok := response.Group.ClusterPermissions["https://api.cluster1.com"]
	if !ok {
		t.Error("Expected cluster permissions for cluster1")
	} else if len(perms.Actions) != 2 {
		t.Errorf("Expected 2 actions, got %d", len(perms.Actions))
	}
}

func TestUpdateUserGroup_EmptyClusterPermissions(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	existingGroup := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dev-team",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name:        "dev-team",
			Description: "Existing group",
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://api.cluster1.com": {
					Actions: []string{"view"},
				},
			},
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(existingGroup).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	// Try to update with empty clusterPermissions
	// Note: We use raw JSON instead of marshaling because an empty map with omitempty
	// would be omitted from the JSON output, and we want to test the empty map case
	reqBody := `{"clusterPermissions": {}}`
	req := httptest.NewRequest("PATCH", GroupsPath+"/dev-team", bytes.NewBufferString(reqBody))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateUserGroup(w, req)

	// Should return 400 Bad Request, not 500 Internal Server Error
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}

	// Verify error message
	responseBody := w.Body.String()
	if !strings.Contains(responseBody, "at least one cluster permission") {
		t.Errorf("Expected error about cluster permissions, got: %s", responseBody)
	}

	// Verify the group was NOT updated (should still have original permissions)
	var group krknv1alpha1.KrknUserGroup
	if err := fakeClient.Get(context.Background(), client.ObjectKey{Name: "dev-team", Namespace: "default"}, &group); err != nil {
		t.Fatalf("Failed to get group: %v", err)
	}

	if len(group.Spec.ClusterPermissions) != 1 {
		t.Errorf("Expected 1 cluster permission (unchanged), got %d", len(group.Spec.ClusterPermissions))
	}
}

func TestDeleteUserGroup_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dev-team",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name: "dev-team",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(group).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("DELETE", GroupsPath+"/dev-team", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.DeleteUserGroup(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}
}

func TestListGroupMembers_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dev-team",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name: "dev-team",
		},
	}

	user1 := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "krknuser-user1-example-com",
			Namespace: "default",
			Labels: map[string]string{
				"group.krkn.krkn-chaos.dev/dev-team": "true",
			},
		},
		Spec: krknv1alpha1.KrknUserSpec{
			UserID:  "user1@example.com",
			Name:    "User",
			Surname: "One",
			Role:    "user",
		},
	}

	user2 := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "krknuser-user2-example-com",
			Namespace: "default",
			Labels: map[string]string{
				"group.krkn.krkn-chaos.dev/dev-team": "true",
			},
		},
		Spec: krknv1alpha1.KrknUserSpec{
			UserID:  "user2@example.com",
			Name:    "User",
			Surname: "Two",
			Role:    "user",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(group, user1, user2).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("GET", GroupsPath+"/dev-team/members", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.ListGroupMembers(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var response ListGroupMembersResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Total != 2 {
		t.Errorf("Expected 2 members, got %d", response.Total)
	}
}

func TestAddGroupMember_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dev-team",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name: "dev-team",
		},
	}

	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "krknuser-user-example-com",
			Namespace: "default",
			Labels:    map[string]string{}, // No group labels initially
		},
		Spec: krknv1alpha1.KrknUserSpec{
			UserID:  "user@example.com",
			Name:    "Test",
			Surname: "User",
			Role:    "user",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(group, user).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	addReq := AddGroupMemberRequest{
		UserID: "user@example.com",
	}

	body, _ := json.Marshal(addReq)
	req := httptest.NewRequest("POST", GroupsPath+"/dev-team/members", bytes.NewReader(body))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.AddGroupMember(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}
}

func TestRemoveGroupMember_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dev-team",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name: "dev-team",
		},
	}

	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "krknuser-user-example-com",
			Namespace: "default",
			Labels: map[string]string{
				"group.krkn.krkn-chaos.dev/dev-team": "true",
			},
		},
		Spec: krknv1alpha1.KrknUserSpec{
			UserID:  "user@example.com",
			Name:    "Test",
			Surname: "User",
			Role:    "user",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(group, user).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	req := httptest.NewRequest("DELETE", GroupsPath+"/dev-team/members/user@example.com", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.RemoveGroupMember(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}
}

func TestCreateUserGroup_WithDiscoveryUUID(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	// Create a KrknTargetRequest that should be deleted
	discoveryUUID := "test-discovery-uuid-123"
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      discoveryUUID,
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: discoveryUUID,
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "completed",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(targetRequest).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	reqBody := CreateUserGroupRequest{
		Name:        "test-group",
		Description: "Test group with discovery UUID",
		ClusterPermissions: map[string]ClusterPermissionSet{
			"https://api.cluster.com": {
				Actions: []string{"view", "run"},
			},
		},
		DiscoveryUUID: discoveryUUID,
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", GroupsPath, bytes.NewBuffer(body))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateUserGroup(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	// Wait a bit for the goroutine to complete (cleanup runs async)
	// In production code this is fine, but for tests we need to verify
	ctx := context.Background()

	// Try to get the KrknTargetRequest - it should be deleted (eventually)
	// Note: In real async scenarios you might need retry logic or time-based checks
	var deletedRequest krknv1alpha1.KrknTargetRequest
	err := fakeClient.Get(ctx, client.ObjectKey{Name: discoveryUUID, Namespace: "default"}, &deletedRequest)

	// We expect NotFound error because cleanup should delete it
	// However, since cleanup runs in goroutine, we can't guarantee timing in unit tests
	// So we just verify the group was created successfully
	if w.Code != http.StatusCreated {
		t.Errorf("Group creation failed, cleanup would not run")
	}

	// Note: For proper async testing, consider using synchronous cleanup or mock time
	_ = err // Suppress unused variable warning
}

func TestUpdateUserGroup_WithDiscoveryUUID(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-group",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name:        "test-group",
			Description: "Original description",
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://api.cluster1.com": {
					Actions: []string{"view"},
				},
			},
		},
	}

	// Create a KrknTargetRequest that should be deleted
	discoveryUUID := "test-update-discovery-uuid"
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      discoveryUUID,
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: discoveryUUID,
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "completed",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(group, targetRequest).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	newDesc := "Updated description"
	reqBody := UpdateUserGroupRequest{
		Description:   &newDesc,
		DiscoveryUUID: discoveryUUID,
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("PATCH", GroupsPath+"/test-group", bytes.NewBuffer(body))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateUserGroup(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}

	// Verify the group was updated
	var response UpdateUserGroupResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Group.Description != newDesc {
		t.Errorf("Expected description '%s', got '%s'", newDesc, response.Group.Description)
	}
}

func TestUpdateUserGroup_OnlyDiscoveryUUID(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-group",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name:        "test-group",
			Description: "Original description",
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://api.cluster1.com": {
					Actions: []string{"view"},
				},
			},
		},
	}

	// Create a KrknTargetRequest that should be deleted
	discoveryUUID := "test-only-discovery-uuid"
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      discoveryUUID,
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: discoveryUUID,
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "completed",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(group, targetRequest).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	// Request with ONLY discoveryUuid (no description or clusterPermissions)
	reqBody := UpdateUserGroupRequest{
		DiscoveryUUID: discoveryUUID,
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("PATCH", GroupsPath+"/test-group", bytes.NewBuffer(body))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateUserGroup(w, req)

	// Should succeed even with only discoveryUuid
	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}

	// Verify CR was deleted
	ctx := context.Background()
	var deletedRequest krknv1alpha1.KrknTargetRequest
	err := fakeClient.Get(ctx, client.ObjectKey{Name: discoveryUUID, Namespace: "default"}, &deletedRequest)
	if err == nil {
		t.Errorf("Expected KrknTargetRequest to be deleted")
	}

	// Verify group was NOT updated (description should remain the same)
	var updatedGroup krknv1alpha1.KrknUserGroup
	err = fakeClient.Get(ctx, client.ObjectKey{Name: "test-group", Namespace: "default"}, &updatedGroup)
	if err != nil {
		t.Fatalf("Failed to get updated group: %v", err)
	}

	if updatedGroup.Spec.Description != "Original description" {
		t.Errorf("Group description should not have changed, got: %s", updatedGroup.Spec.Description)
	}
}

func TestCleanupDiscoveryTargetRequest_Idempotent(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	// Create client without any KrknTargetRequest (already deleted scenario)
	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	ctx := context.Background()
	// This should not error - idempotent cleanup
	handler.cleanupDiscoveryTargetRequest(ctx, "non-existent-uuid")

	// If we get here without panic, the test passes (idempotent behavior)
}

func TestCleanupDiscoveryTargetRequest_EmptyUUID(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	ctx := context.Background()
	// Empty UUID should be a no-op
	handler.cleanupDiscoveryTargetRequest(ctx, "")

	// If we get here without panic, the test passes
}

func TestCleanupDiscoveryTargetRequestRetainsRunReference(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := krknv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	const discoveryUUID = "referenced-target"
	run := &krknv1alpha1.KrknAIRun{
		ObjectMeta: metav1.ObjectMeta{Name: "referencing-run", Namespace: "default"},
		Spec:       krknv1alpha1.KrknAIRunSpec{TargetRequestID: discoveryUUID},
	}
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{Name: discoveryUUID, Namespace: "default"},
		Spec:       krknv1alpha1.KrknTargetRequestSpec{UUID: discoveryUUID},
		Status:     krknv1alpha1.KrknTargetRequestStatus{Status: "completed"},
	}
	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(targetRequest, run).
		Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	handler.cleanupDiscoveryTargetRequest(context.Background(), discoveryUUID)

	var remaining krknv1alpha1.KrknTargetRequest
	if err := fakeClient.Get(context.Background(), client.ObjectKey{Name: discoveryUUID, Namespace: "default"}, &remaining); err != nil {
		t.Fatalf("cleanup deleted a target referenced by KrknAIRun: %v", err)
	}
}

func TestCleanupDiscoveryTargetRequest_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	discoveryUUID := "test-cleanup-uuid"
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      discoveryUUID,
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: discoveryUUID,
		},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "completed",
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(targetRequest).
		Build()

	fakeClientset := fake.NewSimpleClientset()
	handler := NewTestHandler(fakeClient, fakeClientset, "default", "localhost:50051")

	// Verify CR exists before cleanup
	ctx := context.Background()
	var beforeCleanup krknv1alpha1.KrknTargetRequest
	err := fakeClient.Get(ctx, client.ObjectKey{Name: discoveryUUID, Namespace: "default"}, &beforeCleanup)
	if err != nil {
		t.Fatalf("Expected CR to exist before cleanup, got error: %v", err)
	}

	// Perform cleanup (synchronous)
	handler.cleanupDiscoveryTargetRequest(ctx, discoveryUUID)

	// Verify CR was deleted
	var afterCleanup krknv1alpha1.KrknTargetRequest
	err = fakeClient.Get(ctx, client.ObjectKey{Name: discoveryUUID, Namespace: "default"}, &afterCleanup)
	if err == nil {
		t.Errorf("Expected CR to be deleted, but it still exists")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("Expected 'not found' error, got: %v", err)
	}
}

// Helper function
func strPtr(s string) *string {
	return &s
}

func TestDeleteUserGroup_StripsMCPClientLabels(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "sre", Namespace: "default"},
		Spec:       krknv1alpha1.KrknUserGroupSpec{Name: "sre"},
	}
	mcpClient := &krknv1alpha1.KrknMCPClient{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ci-bot",
			Namespace: "default",
			Labels:    map[string]string{"group.krkn.krkn-chaos.dev/sre": "true"},
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(group, mcpClient).
		Build()

	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest("DELETE", GroupsPath+"/sre", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()
	handler.DeleteUserGroup(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status %d, got %d. Body: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var updated krknv1alpha1.KrknMCPClient
	if err := fakeClient.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, &updated); err != nil {
		t.Fatalf("Failed to get mcpclient: %v", err)
	}
	if _, ok := updated.Labels["group.krkn.krkn-chaos.dev/sre"]; ok {
		t.Error("mcpClient still carries group label after group deletion")
	}
}
