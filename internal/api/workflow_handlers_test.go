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
	"reflect"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/files"
	"github.com/krkn-chaos/krkn-operator/pkg/groupauth"
	"github.com/krkn-chaos/krkn-operator/pkg/workflows"
)

// setupWorkflowTestHandler creates a test Handler with fake client
func setupWorkflowTestHandler() *Handler {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		Build()

	return &Handler{
		client:    fakeClient,
		namespace: "test-namespace",
	}
}

// validWorkflowGraph returns a valid workflow graph for testing
func validWorkflowGraph() map[string]krknv1alpha1.GraphScenarioNode {
	return map[string]krknv1alpha1.GraphScenarioNode{
		"node1": {
			Name:  "test-scenario-1",
			Image: "quay.io/krkn-chaos/krkn:latest",
		},
		"node2": {
			Name:      "test-scenario-2",
			Image:     "quay.io/krkn-chaos/krkn:latest",
			DependsOn: stringPtr("node1"),
		},
	}
}

// invalidWorkflowGraph returns an invalid workflow graph (circular dependency)
func invalidWorkflowGraph() map[string]krknv1alpha1.GraphScenarioNode {
	return map[string]krknv1alpha1.GraphScenarioNode{
		"node1": {
			Name:      "test-scenario-1",
			Image:     "quay.io/krkn-chaos/krkn:latest",
			DependsOn: stringPtr("node2"),
		},
		"node2": {
			Name:      "test-scenario-2",
			Image:     "quay.io/krkn-chaos/krkn:latest",
			DependsOn: stringPtr("node1"),
		},
	}
}

// stringPtr returns a pointer to a string
func stringPtr(s string) *string {
	return &s
}

func TestCreateWorkflow(t *testing.T) {
	tests := []struct {
		name         string
		request      workflows.CreateWorkflowRequest
		setupGroups  []string
		userGroups   []string
		userID       string
		expectStatus int
		expectInDB   bool
		isAdmin      bool
	}{
		{
			name: "create workflow successfully (admin, public)",
			request: workflows.CreateWorkflowRequest{
				WorkflowName:   "Test Workflow",
				Description:    "Test workflow description",
				Graph:          validWorkflowGraph(),
				AvailableToAll: true,
			},
			userID:       "admin@test.example",
			isAdmin:      true,
			expectStatus: http.StatusCreated,
			expectInDB:   true,
		},
		{
			name: "create workflow successfully (user, own group)",
			request: workflows.CreateWorkflowRequest{
				WorkflowName: "User Workflow",
				Description:  "User workflow description",
				Graph:        validWorkflowGraph(),
				Groups:       []string{"dev-team"},
			},
			setupGroups:  []string{"dev-team"},
			userGroups:   []string{"dev-team"},
			userID:       "user@test.example",
			isAdmin:      false,
			expectStatus: http.StatusCreated,
			expectInDB:   true,
		},
		{
			name: "reject workflow with invalid graph (cycle)",
			request: workflows.CreateWorkflowRequest{
				WorkflowName:   "Invalid Workflow",
				Description:    "Workflow with circular dependency",
				Graph:          invalidWorkflowGraph(),
				AvailableToAll: true,
			},
			userID:       "admin@test.example",
			isAdmin:      true,
			expectStatus: http.StatusBadRequest,
			expectInDB:   false,
		},
		{
			name: "allow workflow with empty graph (work-in-progress template)",
			request: workflows.CreateWorkflowRequest{
				WorkflowName:   "Empty Workflow",
				Description:    "Workflow with no nodes (work-in-progress)",
				Graph:          map[string]krknv1alpha1.GraphScenarioNode{},
				AvailableToAll: true,
			},
			userID:       "admin@test.example",
			isAdmin:      true,
			expectStatus: http.StatusCreated,
			expectInDB:   true,
		},
		{
			name: "reject workflow with empty name",
			request: workflows.CreateWorkflowRequest{
				WorkflowName:   "", // Empty name
				Description:    "Workflow with no name",
				Graph:          validWorkflowGraph(),
				AvailableToAll: true,
			},
			userID:       "admin@test.example",
			isAdmin:      true,
			expectStatus: http.StatusBadRequest,
			expectInDB:   false,
		},
		{
			name: "reject workflow for other group (user)",
			request: workflows.CreateWorkflowRequest{
				WorkflowName: "Other Group Workflow",
				Description:  "Workflow for group user doesn't belong to",
				Graph:        validWorkflowGraph(),
				Groups:       []string{"other-team"},
			},
			setupGroups:  []string{"other-team", "dev-team"}, // Create both groups
			userGroups:   []string{"dev-team"},
			userID:       "user@test.example",
			isAdmin:      false,
			expectStatus: http.StatusBadRequest,
			expectInDB:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create fresh handler for each test to avoid state pollution
			handler := setupWorkflowTestHandler()

			// Create user groups in fake client
			for _, groupName := range tt.setupGroups {
				group := &krknv1alpha1.KrknUserGroup{
					ObjectMeta: metav1.ObjectMeta{
						Name:      groupName,
						Namespace: handler.namespace,
					},
				}
				if err := handler.client.Create(context.Background(), group); err != nil {
					t.Fatalf("Failed to create test group: %v", err)
				}
			}

			// Create user (both admin and regular users need KrknUser CR)
			labels := make(map[string]string)
			for _, group := range tt.userGroups {
				labels["group.krkn.krkn-chaos.dev/"+group] = "true"
			}
			userName := mustSanitizeUserIDForResourceName(t, tt.userID)
			user := &krknv1alpha1.KrknUser{
				ObjectMeta: metav1.ObjectMeta{
					Name:      userName,
					Namespace: handler.namespace,
					Labels:    labels,
				},
				Spec: krknv1alpha1.KrknUserSpec{
					UserID: tt.userID,
				},
			}
			if err := handler.client.Create(context.Background(), user); err != nil {
				t.Fatalf("Failed to create test user: %v", err)
			}

			// Marshal request
			body, err := json.Marshal(tt.request)
			if err != nil {
				t.Fatalf("Failed to marshal request: %v", err)
			}

			// Create request
			req := httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(body))
			if tt.isAdmin {
				req = addAdminContext(req)
			} else {
				req = addUserContext(req, tt.userID, tt.userGroups...)
			}

			// Execute request
			rr := httptest.NewRecorder()
			handler.CreateWorkflow(rr, req)

			// Check status code
			if rr.Code != tt.expectStatus {
				t.Errorf("Expected status %d, got %d. Body: %s", tt.expectStatus, rr.Code, rr.Body.String())
			}

			// Check if workflow was created in DB
			if tt.expectInDB {
				var configMapList corev1.ConfigMapList
				err := handler.client.List(context.Background(), &configMapList, client.InNamespace(handler.namespace))
				if err != nil {
					t.Fatalf("Failed to list ConfigMaps: %v", err)
				}

				found := false
				for _, cm := range configMapList.Items {
					if cm.Labels["files.krkn.krkn-chaos.dev/file-purpose"] == "workflow-template" {
						found = true
						// Verify it contains the graph
						if _, exists := cm.Data["workflow.json"]; !exists {
							t.Errorf("Workflow ConfigMap missing workflow.json data")
						}
						break
					}
				}

				if !found {
					t.Errorf("Expected workflow ConfigMap to be created, but not found")
				}
			}
		})
	}
}

// triggerWorkflowGraphWithEnv returns a single-node trigger workflow graph
// carrying the given env values.
func triggerWorkflowGraphWithEnv(env map[string]string) map[string]krknv1alpha1.GraphScenarioNode {
	private := false
	return map[string]krknv1alpha1.GraphScenarioNode{
		"wait-for-trigger": {
			NodeType: krknv1alpha1.GraphNodeTypeTrigger,
			Scenario: krknv1alpha1.ScenarioReference{Name: krknv1alpha1.GraphNodeTypeTrigger, Private: &private},
			Env:      env,
		},
	}
}

// TestWorkflowRejectsPublicSecretTriggerValues verifies that workflows
// carrying secret trigger values (HTTP and Prometheus bearer tokens) cannot
// be shared publicly: every reader of a public workflow receives the stored
// graph and studio layout and could recover the tokens.
func TestWorkflowRejectsPublicSecretTriggerValues(t *testing.T) {
	for _, operation := range []string{"create", "update"} {
		t.Run(operation, func(t *testing.T) {
			handler := setupWorkflowTestHandler()
			adminUser := &krknv1alpha1.KrknUser{
				ObjectMeta: metav1.ObjectMeta{
					Name:      mustSanitizeUserIDForResourceName(t, "admin@test.example"),
					Namespace: handler.namespace,
				},
				Spec: krknv1alpha1.KrknUserSpec{UserID: "admin@test.example"},
			}
			if err := handler.client.Create(context.Background(), adminUser); err != nil {
				t.Fatalf("Failed to create admin user: %v", err)
			}

			workflowID := ""
			if operation == "update" {
				// Seed a private workflow carrying the token; the update then
				// attempts to flip it to public.
				createBody, err := json.Marshal(workflows.CreateWorkflowRequest{
					WorkflowName: "Token workflow",
					Graph:        triggerWorkflowGraphWithEnv(map[string]string{"TRIGGER_HTTP_BEARER_TOKEN": "secret-token"}),
					Groups:       []string{},
				})
				if err != nil {
					t.Fatalf("Failed to marshal setup request: %v", err)
				}
				createReq := addAdminContext(httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(createBody)))
				createRR := httptest.NewRecorder()
				handler.CreateWorkflow(createRR, createReq)
				if createRR.Code != http.StatusCreated {
					t.Fatalf("Failed to create setup workflow: status %d, body %s", createRR.Code, createRR.Body.String())
				}
				var createResp workflows.CreateWorkflowResponse
				if err := json.Unmarshal(createRR.Body.Bytes(), &createResp); err != nil {
					t.Fatalf("Failed to decode setup response: %v", err)
				}
				workflowID = createResp.WorkflowID
			}

			requestBody := map[string]interface{}{
				"workflowName":   "Token workflow",
				"graph":          triggerWorkflowGraphWithEnv(map[string]string{"TRIGGER_HTTP_BEARER_TOKEN": "secret-token"}),
				"availableToAll": true,
			}
			var req *http.Request
			if operation == "create" {
				body, err := json.Marshal(requestBody)
				if err != nil {
					t.Fatalf("Failed to marshal request: %v", err)
				}
				req = httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(body))
			} else {
				body, err := json.Marshal(requestBody)
				if err != nil {
					t.Fatalf("Failed to marshal request: %v", err)
				}
				req = httptest.NewRequest(http.MethodPut, WorkflowsPath+"/"+workflowID, bytes.NewReader(body))
			}
			req = addAdminContext(req)

			rr := httptest.NewRecorder()
			if operation == "create" {
				handler.CreateWorkflow(rr, req)
			} else {
				handler.UpdateWorkflow(rr, req)
			}

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("Expected status %d, got %d. Body: %s", http.StatusBadRequest, rr.Code, rr.Body.String())
			}
			var errResp ErrorResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &errResp); err != nil {
				t.Fatalf("Failed to decode error response: %v", err)
			}
			if !strings.Contains(errResp.Message, "TRIGGER_HTTP_BEARER_TOKEN") || !strings.Contains(errResp.Message, "publicly") {
				t.Errorf("Error message did not identify the secret value: %s", errResp.Message)
			}
		})
	}
}

// TestWorkflowAllowsSecretTriggerValuesWithGroupAccess verifies group-scoped
// workflows may keep secret trigger values: the restriction applies only to
// public sharing.
func TestWorkflowAllowsSecretTriggerValuesWithGroupAccess(t *testing.T) {
	handler := setupWorkflowTestHandler()
	if err := handler.client.Create(context.Background(), &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "dev-team", Namespace: handler.namespace},
	}); err != nil {
		t.Fatalf("Failed to create test group: %v", err)
	}
	adminUser := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      mustSanitizeUserIDForResourceName(t, "admin@test.example"),
			Namespace: handler.namespace,
		},
		Spec: krknv1alpha1.KrknUserSpec{UserID: "admin@test.example"},
	}
	if err := handler.client.Create(context.Background(), adminUser); err != nil {
		t.Fatalf("Failed to create admin user: %v", err)
	}

	body, err := json.Marshal(workflows.CreateWorkflowRequest{
		WorkflowName: "Group token workflow",
		Graph:        triggerWorkflowGraphWithEnv(map[string]string{"TRIGGER_PROM_TOKEN": "secret-token"}),
		Groups:       []string{"dev-team"},
	})
	if err != nil {
		t.Fatalf("Failed to marshal request: %v", err)
	}

	req := addAdminContext(httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(body)))
	rr := httptest.NewRecorder()
	handler.CreateWorkflow(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("Expected status %d, got %d. Body: %s", http.StatusCreated, rr.Code, rr.Body.String())
	}
}

// TestWorkflowRejectsPublicSecretTriggerValuesInStudioLayout verifies the
// studio layout scan: a token hidden only in the frontend layout data must
// also block public sharing.
func TestWorkflowRejectsPublicSecretTriggerValuesInStudioLayout(t *testing.T) {
	handler := setupWorkflowTestHandler()
	adminUser := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      mustSanitizeUserIDForResourceName(t, "admin@test.example"),
			Namespace: handler.namespace,
		},
		Spec: krknv1alpha1.KrknUserSpec{UserID: "admin@test.example"},
	}
	if err := handler.client.Create(context.Background(), adminUser); err != nil {
		t.Fatalf("Failed to create admin user: %v", err)
	}

	body, err := json.Marshal(workflows.CreateWorkflowRequest{
		WorkflowName:   "Layout token workflow",
		Graph:          triggerWorkflowGraphWithEnv(map[string]string{"TRIGGER_COMMAND": "oc get ns"}),
		AvailableToAll: true,
		StudioLayout: map[string]interface{}{
			"nodes": []interface{}{
				map[string]interface{}{
					"nodeId": "wait-for-trigger",
					"config": map[string]interface{}{
						"scenarioFormValues": map[string]interface{}{
							"TRIGGER_PROM_TOKEN": "secret-token",
						},
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Failed to marshal request: %v", err)
	}

	req := addAdminContext(httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(body)))
	rr := httptest.NewRecorder()
	handler.CreateWorkflow(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("Expected status %d, got %d. Body: %s", http.StatusBadRequest, rr.Code, rr.Body.String())
	}
}

func TestWorkflowCategoryNamesMustBeValid(t *testing.T) {
	for _, operation := range []string{"create", "update"} {
		for _, invalidName := range []string{"", "not a category"} {
			t.Run(operation+"/"+invalidName, func(t *testing.T) {
				handler := setupWorkflowTestHandler()
				adminUser := &krknv1alpha1.KrknUser{
					ObjectMeta: metav1.ObjectMeta{
						Name:      mustSanitizeUserIDForResourceName(t, "admin@test.example"),
						Namespace: handler.namespace,
					},
					Spec: krknv1alpha1.KrknUserSpec{UserID: "admin@test.example"},
				}
				if err := handler.client.Create(context.Background(), adminUser); err != nil {
					t.Fatalf("Failed to create admin user: %v", err)
				}

				workflowID := ""
				if operation == "update" {
					createBody, err := json.Marshal(workflows.CreateWorkflowRequest{
						WorkflowName: "Category validation workflow",
						Graph:        validWorkflowGraph(),
					})
					if err != nil {
						t.Fatalf("Failed to marshal setup request: %v", err)
					}
					createReq := httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(createBody))
					createReq = addAdminContext(createReq)
					createRR := httptest.NewRecorder()
					handler.CreateWorkflow(createRR, createReq)
					if createRR.Code != http.StatusCreated {
						t.Fatalf("Failed to create setup workflow: status %d, body %s", createRR.Code, createRR.Body.String())
					}
					var createResp workflows.CreateWorkflowResponse
					if err := json.Unmarshal(createRR.Body.Bytes(), &createResp); err != nil {
						t.Fatalf("Failed to decode setup response: %v", err)
					}
					workflowID = createResp.WorkflowID
				}

				categories := []string{invalidName}
				var method, path string
				var body []byte
				var err error
				if operation == "create" {
					method = http.MethodPost
					path = WorkflowsPath
					body, err = json.Marshal(workflows.CreateWorkflowRequest{
						WorkflowName: "Invalid category workflow",
						Graph:        validWorkflowGraph(),
						Categories:   categories,
					})
				} else {
					method = http.MethodPut
					path = WorkflowsPath + "/" + workflowID
					body, err = json.Marshal(workflows.UpdateWorkflowRequest{
						WorkflowName: "Category validation workflow",
						Graph:        validWorkflowGraph(),
						Categories:   &categories,
					})
				}
				if err != nil {
					t.Fatalf("Failed to marshal request: %v", err)
				}

				req := httptest.NewRequest(method, path, bytes.NewReader(body))
				req = addAdminContext(req)
				rr := httptest.NewRecorder()
				if operation == "create" {
					handler.CreateWorkflow(rr, req)
				} else {
					handler.UpdateWorkflow(rr, req)
				}
				if rr.Code != http.StatusBadRequest {
					t.Errorf("Expected status 400 for invalid category %q, got %d: %s", invalidName, rr.Code, rr.Body.String())
				}
			})
		}
	}
}

func TestListWorkflows(t *testing.T) {
	handler := setupWorkflowTestHandler()

	// Create test workflow ConfigMaps
	workflow1 := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "file-workflow-1",
			Namespace: handler.namespace,
			Labels: map[string]string{
				"app.kubernetes.io/name":                     "krkn-operator",
				"app.kubernetes.io/component":                "file",
				"files.krkn.krkn-chaos.dev/file-id":          "workflow-1",
				"files.krkn.krkn-chaos.dev/file-purpose":     "workflow-template",
				"files.krkn.krkn-chaos.dev/available-to-all": "true",
			},
			Annotations: map[string]string{
				"files.krkn.krkn-chaos.dev/description": "Test workflow 1",
			},
		},
		Data: map[string]string{
			"workflow.json": `{"node1": {"name": "test", "image": "test:latest"}}`,
		},
	}

	workflow2 := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "file-workflow-2",
			Namespace: handler.namespace,
			Labels: map[string]string{
				"app.kubernetes.io/name":                 "krkn-operator",
				"app.kubernetes.io/component":            "file",
				"files.krkn.krkn-chaos.dev/file-id":      "workflow-2",
				"files.krkn.krkn-chaos.dev/file-purpose": "workflow-template",
				"group.krkn.krkn-chaos.dev/dev-team":     "true",
			},
			Annotations: map[string]string{
				"files.krkn.krkn-chaos.dev/description": "Test workflow 2",
			},
		},
		Data: map[string]string{
			"workflow.json": `{"node1": {"name": "test", "image": "test:latest"}}`,
		},
	}

	// Create workflows in fake client
	if err := handler.client.Create(context.Background(), workflow1); err != nil {
		t.Fatalf("Failed to create test workflow 1: %v", err)
	}
	if err := handler.client.Create(context.Background(), workflow2); err != nil {
		t.Fatalf("Failed to create test workflow 2: %v", err)
	}

	tests := []struct {
		name         string
		isAdmin      bool
		expectStatus int
		expectCount  int
	}{
		{
			name:         "admin sees all workflows",
			isAdmin:      true,
			expectStatus: http.StatusOK,
			expectCount:  2,
		},
		{
			name:         "user gets forbidden",
			isAdmin:      false,
			expectStatus: http.StatusForbidden,
			expectCount:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, WorkflowsPath, nil)
			if tt.isAdmin {
				req = addAdminContext(req)
			} else {
				req = addUserContext(req, "user@test.example")
			}

			rr := httptest.NewRecorder()
			handler.ListWorkflows(rr, req)

			if rr.Code != tt.expectStatus {
				t.Errorf("Expected status %d, got %d. Body: %s", tt.expectStatus, rr.Code, rr.Body.String())
			}

			if tt.expectStatus == http.StatusOK {
				var resp workflows.ListWorkflowsResponse
				if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
					t.Fatalf("Failed to unmarshal response: %v", err)
				}

				if len(resp.Workflows) != tt.expectCount {
					t.Errorf("Expected %d workflows, got %d", tt.expectCount, len(resp.Workflows))
				}
				for _, workflow := range resp.Workflows {
					if workflow.Categories == nil || len(workflow.Categories) != 0 {
						t.Errorf("Expected legacy workflow %q to return an empty categories list, got %#v", workflow.WorkflowID, workflow.Categories)
					}
				}
			}
		})
	}
}

func TestListAvailableWorkflows(t *testing.T) {
	handler := setupWorkflowTestHandler()

	// Create test workflows
	publicWorkflow := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "file-public-workflow",
			Namespace: handler.namespace,
			Labels: map[string]string{
				"app.kubernetes.io/name":                     "krkn-operator",
				"app.kubernetes.io/component":                "file",
				"files.krkn.krkn-chaos.dev/file-id":          "public-wf",
				"files.krkn.krkn-chaos.dev/file-purpose":     "workflow-template",
				"files.krkn.krkn-chaos.dev/available-to-all": "true",
			},
		},
		Data: map[string]string{
			"workflow.json": `{"node1": {"name": "test", "image": "test:latest"}}`,
		},
	}

	groupWorkflow := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "file-group-workflow",
			Namespace: handler.namespace,
			Labels: map[string]string{
				"app.kubernetes.io/name":                 "krkn-operator",
				"app.kubernetes.io/component":            "file",
				"files.krkn.krkn-chaos.dev/file-id":      "group-wf",
				"files.krkn.krkn-chaos.dev/file-purpose": "workflow-template",
				"group.krkn.krkn-chaos.dev/dev-team":     "true",
			},
			Annotations: map[string]string{
				"files.krkn.krkn-chaos.dev/created-by": "user@test.example",
			},
		},
		Data: map[string]string{
			"workflow.json": `{"node1": {"name": "test", "image": "test:latest"}}`,
		},
	}

	if err := handler.client.Create(context.Background(), publicWorkflow); err != nil {
		t.Fatalf("Failed to create public workflow: %v", err)
	}
	if err := handler.client.Create(context.Background(), groupWorkflow); err != nil {
		t.Fatalf("Failed to create group workflow: %v", err)
	}

	// Create user group
	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dev-team",
			Namespace: handler.namespace,
		},
	}
	if err := handler.client.Create(context.Background(), group); err != nil {
		t.Fatalf("Failed to create test group: %v", err)
	}

	// Create user
	userName := mustSanitizeUserIDForResourceName(t, "user@test.example")
	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      userName,
			Namespace: handler.namespace,
			Labels: map[string]string{
				"group.krkn.krkn-chaos.dev/dev-team": "true",
			},
		},
		Spec: krknv1alpha1.KrknUserSpec{
			UserID: "user@test.example",
		},
	}
	if err := handler.client.Create(context.Background(), user); err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	tests := []struct {
		name         string
		isAdmin      bool
		userGroups   []string
		expectStatus int
		expectCount  int
	}{
		{
			name:         "admin sees all workflows",
			isAdmin:      true,
			expectStatus: http.StatusOK,
			expectCount:  2,
		},
		{
			name:         "user sees public and own group workflows",
			isAdmin:      false,
			userGroups:   []string{"dev-team"},
			expectStatus: http.StatusOK,
			expectCount:  2, // public + group
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, WorkflowsAvailablePath, nil)
			if tt.isAdmin {
				req = addAdminContext(req)
			} else {
				req = addUserContext(req, "user@test.example", tt.userGroups...)
			}

			rr := httptest.NewRecorder()
			handler.ListAvailableWorkflows(rr, req)

			if rr.Code != tt.expectStatus {
				t.Errorf("Expected status %d, got %d. Body: %s", tt.expectStatus, rr.Code, rr.Body.String())
			}

			if tt.expectStatus == http.StatusOK {
				var resp workflows.AvailableWorkflowsResponse
				if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
					t.Fatalf("Failed to unmarshal response: %v", err)
				}

				if len(resp.Workflows) != tt.expectCount {
					t.Errorf("Expected %d workflows, got %d", tt.expectCount, len(resp.Workflows))
				}
			}
		})
	}
}

func TestWorkflowResponsesFilterCategoriesByVisibility(t *testing.T) {
	handler := setupWorkflowTestHandler()

	for _, category := range []*krknv1alpha1.KrknCategory{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "public-category",
				Namespace: handler.namespace,
				Labels:    map[string]string{categoryAvailableToAllLabel: "true"},
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "private-category",
				Namespace: handler.namespace,
				Labels:    map[string]string{groupauth.GroupLabelKey("secret-team"): "true"},
				Annotations: map[string]string{
					categoryCreatedByAnnotation: "category-owner@test.example",
				},
			},
		},
	} {
		if err := handler.client.Create(context.Background(), category); err != nil {
			t.Fatalf("Failed to create category %q: %v", category.Name, err)
		}
	}

	workflow := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "file-shared-workflow",
			Namespace: handler.namespace,
			Labels: map[string]string{
				files.AppNameLabel:        files.AppName,
				files.AppComponentLabel:   files.ComponentFile,
				files.FileIDLabel:         "shared-workflow",
				files.FilePurposeLabel:    files.FilePurposeWorkflow,
				files.AvailableToAllLabel: "true",
			},
			Annotations: map[string]string{
				files.WorkflowNameAnnotation:       "Shared Workflow",
				files.WorkflowCategoriesAnnotation: `["public-category","private-category"]`,
			},
		},
		Data: map[string]string{
			files.WorkflowFileName: `{"node1":{"name":"scenario","image":"test:latest"}}`,
		},
	}
	if err := handler.client.Create(context.Background(), workflow); err != nil {
		t.Fatalf("Failed to create shared workflow: %v", err)
	}

	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      mustSanitizeUserIDForResourceName(t, "reader@test.example"),
			Namespace: handler.namespace,
		},
		Spec: krknv1alpha1.KrknUserSpec{UserID: "reader@test.example"},
	}
	if err := handler.client.Create(context.Background(), user); err != nil {
		t.Fatalf("Failed to create reader: %v", err)
	}

	t.Run("get filters hidden categories for a shared workflow", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, WorkflowsPath+"/shared-workflow", nil)
		req = addUserContext(req, "reader@test.example")
		rr := httptest.NewRecorder()
		handler.GetWorkflow(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", rr.Code, rr.Body.String())
		}
		var response workflows.WorkflowResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to decode workflow response: %v", err)
		}
		if !reflect.DeepEqual(response.Categories, []string{"public-category"}) {
			t.Errorf("Expected only public categories, got %v", response.Categories)
		}
	})

	t.Run("available workflows include visible categories only", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, WorkflowsAvailablePath, nil)
		req = addUserContext(req, "reader@test.example")
		rr := httptest.NewRecorder()
		handler.ListAvailableWorkflows(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", rr.Code, rr.Body.String())
		}
		var response workflows.AvailableWorkflowsResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to decode available workflows response: %v", err)
		}
		if len(response.Workflows) != 1 || !reflect.DeepEqual(response.Workflows[0].Categories, []string{"public-category"}) {
			t.Errorf("Expected one workflow with only public categories, got %+v", response.Workflows)
		}
	})

	t.Run("admin can see private category names", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, WorkflowsPath, nil)
		req = addAdminContext(req)
		rr := httptest.NewRecorder()
		handler.ListWorkflows(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", rr.Code, rr.Body.String())
		}
		var response workflows.ListWorkflowsResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to decode admin workflow response: %v", err)
		}
		if len(response.Workflows) != 1 || !reflect.DeepEqual(response.Workflows[0].Categories, []string{"public-category", "private-category"}) {
			t.Errorf("Expected admin to see both categories, got %+v", response.Workflows)
		}
	})
}

func TestGetWorkflow(t *testing.T) {
	handler := setupWorkflowTestHandler()

	// Create test workflow
	workflow := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "file-test-workflow",
			Namespace: handler.namespace,
			Labels: map[string]string{
				"app.kubernetes.io/name":                     "krkn-operator",
				"app.kubernetes.io/component":                "file",
				"files.krkn.krkn-chaos.dev/file-id":          "test-wf-id",
				"files.krkn.krkn-chaos.dev/file-purpose":     "workflow-template",
				"files.krkn.krkn-chaos.dev/available-to-all": "true",
			},
			Annotations: map[string]string{
				"files.krkn.krkn-chaos.dev/description": "Test workflow",
			},
		},
		Data: map[string]string{
			"workflow.json": `{"node1": {"name": "test-node", "image": "test:latest"}}`,
		},
	}

	if err := handler.client.Create(context.Background(), workflow); err != nil {
		t.Fatalf("Failed to create test workflow: %v", err)
	}

	tests := []struct {
		name         string
		workflowID   string
		isAdmin      bool
		expectStatus int
		expectGraph  bool
	}{
		{
			name:         "get workflow successfully",
			workflowID:   "test-wf-id",
			isAdmin:      true,
			expectStatus: http.StatusOK,
			expectGraph:  true,
		},
		{
			name:         "workflow not found",
			workflowID:   "nonexistent-id",
			isAdmin:      true,
			expectStatus: http.StatusNotFound,
			expectGraph:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, WorkflowsPath+"/"+tt.workflowID, nil)
			if tt.isAdmin {
				req = addAdminContext(req)
			} else {
				req = addUserContext(req, "user@test.example")
			}

			rr := httptest.NewRecorder()
			handler.GetWorkflow(rr, req)

			if rr.Code != tt.expectStatus {
				t.Errorf("Expected status %d, got %d. Body: %s", tt.expectStatus, rr.Code, rr.Body.String())
			}

			if tt.expectGraph {
				var resp workflows.WorkflowResponse
				if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
					t.Fatalf("Failed to unmarshal response: %v", err)
				}

				if len(resp.Graph) == 0 {
					t.Errorf("Expected graph to be populated, got empty graph")
				}

				if _, exists := resp.Graph["node1"]; !exists {
					t.Errorf("Expected node1 in graph, not found")
				}
			}
		})
	}
}

func TestNodeCountAccuracy(t *testing.T) {
	handler := setupWorkflowTestHandler()

	// Create workflow with metadata node
	workflow := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "file-test-nodecount",
			Namespace: handler.namespace,
			Labels: map[string]string{
				"app.kubernetes.io/name":                     "krkn-operator",
				"app.kubernetes.io/component":                "file",
				"files.krkn.krkn-chaos.dev/file-id":          "nodecount-test",
				"files.krkn.krkn-chaos.dev/file-purpose":     "workflow-template",
				"files.krkn.krkn-chaos.dev/available-to-all": "true",
			},
			Annotations: map[string]string{
				"files.krkn.krkn-chaos.dev/created-by": "admin@test.example",
			},
		},
		Data: map[string]string{
			"workflow.json": `{
				"node1": {"name": "test1", "image": "test:latest"},
				"node2": {"name": "test2", "image": "test:latest"},
				"_metadata": {"version": "1.0"}
			}`,
		},
	}

	if err := handler.client.Create(context.Background(), workflow); err != nil {
		t.Fatalf("Failed to create test workflow: %v", err)
	}

	userName := mustSanitizeUserIDForResourceName(t, "admin@test.example")
	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      userName,
			Namespace: handler.namespace,
		},
		Spec: krknv1alpha1.KrknUserSpec{
			UserID: "admin@test.example",
		},
	}
	if err := handler.client.Create(context.Background(), user); err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, WorkflowsAvailablePath, nil)
	req = addAdminContext(req)

	rr := httptest.NewRecorder()
	handler.ListAvailableWorkflows(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d. Body: %s", rr.Code, rr.Body.String())
	}

	var resp workflows.AvailableWorkflowsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if len(resp.Workflows) != 1 {
		t.Fatalf("Expected 1 workflow, got %d", len(resp.Workflows))
	}

	// Should count only node1 and node2, not _metadata
	if resp.Workflows[0].NodeCount != 2 {
		t.Errorf("Expected NodeCount 2 (excluding _metadata), got %d", resp.Workflows[0].NodeCount)
	}
}

func TestWorkflowStudioLayout(t *testing.T) {
	handler := setupWorkflowTestHandler()

	// Create admin user
	adminUser := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "krknuser-admin-test-example",
			Namespace: handler.namespace,
		},
		Spec: krknv1alpha1.KrknUserSpec{
			UserID: "admin@test.example",
		},
	}
	if err := handler.client.Create(context.Background(), adminUser); err != nil {
		t.Fatalf("Failed to create admin user: %v", err)
	}
	for _, name := range []string{"graph-runs-example", "other-category"} {
		category := &krknv1alpha1.KrknCategory{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: handler.namespace},
		}
		if err := handler.client.Create(context.Background(), category); err != nil {
			t.Fatalf("Failed to create workflow category %q: %v", name, err)
		}
	}

	// Studio layout data (frontend visual canvas)
	studioLayout := map[string]interface{}{
		"nodes": []map[string]interface{}{
			{
				"nodeId": "node1",
				"position": map[string]interface{}{
					"x": 100.0,
					"y": 200.0,
				},
			},
		},
		"edges": []map[string]interface{}{
			{
				"id":     "edge1",
				"source": "node1",
				"target": "node2",
			},
		},
		"nextNodeNumber": 3.0,
	}

	// Test 1: Create workflow with studioLayout
	createReq := workflows.CreateWorkflowRequest{
		WorkflowName:   "Studio Workflow",
		Description:    "Workflow with studio layout",
		Graph:          validWorkflowGraph(),
		StudioLayout:   studioLayout,
		AvailableToAll: true,
		Categories:     []string{"graph-runs-example", "other-category"},
	}

	body, _ := json.Marshal(createReq)
	req := httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(body))
	req = addAdminContext(req)

	rr := httptest.NewRecorder()
	handler.CreateWorkflow(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("Expected status 201, got %d. Body: %s", rr.Code, rr.Body.String())
	}

	var createResp workflows.CreateWorkflowResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("Failed to unmarshal create response: %v", err)
	}

	workflowID := createResp.WorkflowID

	// Test 2: Get workflow and verify studioLayout is returned
	getReq := httptest.NewRequest(http.MethodGet, WorkflowsPath+"/"+workflowID, nil)
	getReq = addAdminContext(getReq)

	getRr := httptest.NewRecorder()
	handler.GetWorkflow(getRr, getReq)

	if getRr.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d. Body: %s", getRr.Code, getRr.Body.String())
	}

	var getResp workflows.WorkflowResponse
	if err := json.Unmarshal(getRr.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("Failed to unmarshal get response: %v", err)
	}
	if !equalStrings(getResp.Categories, []string{"graph-runs-example", "other-category"}) {
		t.Fatalf("Expected workflow categories to round-trip, got %v", getResp.Categories)
	}
	if !reflect.DeepEqual(getResp.Graph, validWorkflowGraph()) {
		t.Errorf("Expected graph to remain unchanged, got %#v", getResp.Graph)
	}

	// Verify studioLayout was persisted
	if getResp.StudioLayout == nil {
		t.Fatal("Expected studioLayout to be present, got nil")
	}

	// Verify nodes array exists and has correct length
	nodes, ok := getResp.StudioLayout["nodes"].([]interface{})
	if !ok {
		t.Fatal("Expected nodes to be an array")
	}
	if len(nodes) != 1 {
		t.Errorf("Expected 1 node in studioLayout, got %d", len(nodes))
	}

	// Verify nextNodeNumber
	nextNum, ok := getResp.StudioLayout["nextNodeNumber"].(float64)
	if !ok || nextNum != 3.0 {
		t.Errorf("Expected nextNodeNumber=3, got %v", getResp.StudioLayout["nextNodeNumber"])
	}

	// Test 3: Update workflow with new studioLayout
	updatedLayout := map[string]interface{}{
		"nodes": []map[string]interface{}{
			{
				"nodeId": "node1",
				"position": map[string]interface{}{
					"x": 150.0,
					"y": 250.0,
				},
			},
			{
				"nodeId": "node2",
				"position": map[string]interface{}{
					"x": 300.0,
					"y": 250.0,
				},
			},
		},
		"nextNodeNumber": 4.0,
	}

	updateReq := workflows.UpdateWorkflowRequest{
		WorkflowName: "Studio Workflow Updated",
		Graph:        validWorkflowGraph(),
		StudioLayout: updatedLayout,
		// Omitted categories preserve existing assignments.
	}

	updateBody, _ := json.Marshal(updateReq)
	putReq := httptest.NewRequest(http.MethodPut, WorkflowsPath+"/"+workflowID, bytes.NewReader(updateBody))
	putReq = addAdminContext(putReq)

	putRr := httptest.NewRecorder()
	handler.UpdateWorkflow(putRr, putReq)

	if putRr.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d. Body: %s", putRr.Code, putRr.Body.String())
	}

	// Verify updated studioLayout
	getReq2 := httptest.NewRequest(http.MethodGet, WorkflowsPath+"/"+workflowID, nil)
	getReq2 = addAdminContext(getReq2)

	getRr2 := httptest.NewRecorder()
	handler.GetWorkflow(getRr2, getReq2)

	var getResp2 workflows.WorkflowResponse
	if err := json.Unmarshal(getRr2.Body.Bytes(), &getResp2); err != nil {
		t.Fatalf("Failed to unmarshal updated response: %v", err)
	}
	if !equalStrings(getResp2.Categories, []string{"graph-runs-example", "other-category"}) {
		t.Errorf("Expected omitted categories to be preserved, got %v", getResp2.Categories)
	}

	// Verify updated nodes
	updatedNodes, ok := getResp2.StudioLayout["nodes"].([]interface{})
	if !ok || len(updatedNodes) != 2 {
		t.Errorf("Expected 2 nodes after update, got %d", len(updatedNodes))
	}

	// Verify updated nextNodeNumber
	updatedNextNum, ok := getResp2.StudioLayout["nextNodeNumber"].(float64)
	if !ok || updatedNextNum != 4.0 {
		t.Errorf("Expected nextNodeNumber=4 after update, got %v", getResp2.StudioLayout["nextNodeNumber"])
	}

	// An explicitly empty list clears category assignments.
	emptyCategories := []string{}
	clearReq := workflows.UpdateWorkflowRequest{
		WorkflowName: "Studio Workflow Updated",
		Graph:        validWorkflowGraph(),
		StudioLayout: updatedLayout,
		Categories:   &emptyCategories,
	}
	clearBody, _ := json.Marshal(clearReq)
	clearHTTPReq := httptest.NewRequest(http.MethodPut, WorkflowsPath+"/"+workflowID, bytes.NewReader(clearBody))
	clearHTTPReq = addAdminContext(clearHTTPReq)
	clearRR := httptest.NewRecorder()
	handler.UpdateWorkflow(clearRR, clearHTTPReq)
	if clearRR.Code != http.StatusOK {
		t.Fatalf("Expected status 200 when clearing categories, got %d. Body: %s", clearRR.Code, clearRR.Body.String())
	}

	getAfterClearReq := httptest.NewRequest(http.MethodGet, WorkflowsPath+"/"+workflowID, nil)
	getAfterClearReq = addAdminContext(getAfterClearReq)
	getAfterClearRR := httptest.NewRecorder()
	handler.GetWorkflow(getAfterClearRR, getAfterClearReq)
	var getAfterClearResp workflows.WorkflowResponse
	if err := json.Unmarshal(getAfterClearRR.Body.Bytes(), &getAfterClearResp); err != nil {
		t.Fatalf("Failed to unmarshal response after clearing categories: %v", err)
	}
	if getAfterClearResp.Categories == nil || len(getAfterClearResp.Categories) != 0 {
		t.Errorf("Expected categories to be an empty list after clearing, got %#v", getAfterClearResp.Categories)
	}
	clearedNodes, ok := getAfterClearResp.StudioLayout["nodes"].([]interface{})
	if !reflect.DeepEqual(getAfterClearResp.Graph, validWorkflowGraph()) || !ok || len(clearedNodes) != 2 {
		t.Errorf("Expected clearing categories to leave graph and studioLayout unchanged")
	}
}

func TestGetWorkflow_LegacyWithoutCategories(t *testing.T) {
	handler := setupWorkflowTestHandler()
	adminUser := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      mustSanitizeUserIDForResourceName(t, "admin@test.example"),
			Namespace: handler.namespace,
		},
		Spec: krknv1alpha1.KrknUserSpec{UserID: "admin@test.example"},
	}
	if err := handler.client.Create(context.Background(), adminUser); err != nil {
		t.Fatalf("Failed to create admin user: %v", err)
	}

	createReq := workflows.CreateWorkflowRequest{
		WorkflowName: "Legacy Workflow",
		Graph:        validWorkflowGraph(),
	}
	body, _ := json.Marshal(createReq)
	req := httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(body))
	req = addAdminContext(req)
	createRR := httptest.NewRecorder()
	handler.CreateWorkflow(createRR, req)
	if createRR.Code != http.StatusCreated {
		t.Fatalf("Expected status 201, got %d. Body: %s", createRR.Code, createRR.Body.String())
	}
	var createResp workflows.CreateWorkflowResponse
	if err := json.Unmarshal(createRR.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("Failed to decode create response: %v", err)
	}

	getReq := httptest.NewRequest(http.MethodGet, WorkflowsPath+"/"+createResp.WorkflowID, nil)
	getReq = addAdminContext(getReq)
	getRR := httptest.NewRecorder()
	handler.GetWorkflow(getRR, getReq)
	if getRR.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d. Body: %s", getRR.Code, getRR.Body.String())
	}
	var workflowResp workflows.WorkflowResponse
	if err := json.Unmarshal(getRR.Body.Bytes(), &workflowResp); err != nil {
		t.Fatalf("Failed to decode workflow response: %v", err)
	}
	if workflowResp.Categories == nil || len(workflowResp.Categories) != 0 {
		t.Errorf("Expected a legacy workflow without categories to return an empty list, got %#v", workflowResp.Categories)
	}
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func TestCreateWorkflow_DuplicateName(t *testing.T) {
	handler := setupWorkflowTestHandler()

	// Create user
	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      mustSanitizeUserIDForResourceName(t, "admin@test.example"),
			Namespace: handler.namespace,
		},
		Spec: krknv1alpha1.KrknUserSpec{
			UserID: "admin@test.example",
		},
	}
	_ = handler.client.Create(context.Background(), user)

	req1 := workflows.CreateWorkflowRequest{
		WorkflowName:   "My Workflow",
		Description:    "first",
		Graph:          validWorkflowGraph(),
		AvailableToAll: true,
	}
	body, _ := json.Marshal(req1)
	httpReq := httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(body))
	httpReq = addAdminContext(httpReq)
	w := httptest.NewRecorder()
	handler.CreateWorkflow(w, httpReq)

	if w.Code != http.StatusCreated {
		t.Fatalf("Setup: expected 201, got %d: %s", w.Code, w.Body.String())
	}

	// Second workflow with same name should return 409
	req2 := workflows.CreateWorkflowRequest{
		WorkflowName:   "My Workflow",
		Description:    "duplicate",
		Graph:          validWorkflowGraph(),
		AvailableToAll: true,
	}
	body, _ = json.Marshal(req2)
	httpReq = httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(body))
	httpReq = addAdminContext(httpReq)
	w = httptest.NewRecorder()
	handler.CreateWorkflow(w, httpReq)

	if w.Code != http.StatusConflict {
		t.Errorf("Expected 409 Conflict for duplicate workflow name, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUpdateWorkflow_RenameConflict(t *testing.T) {
	handler := setupWorkflowTestHandler()

	// Create user
	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      mustSanitizeUserIDForResourceName(t, "admin@test.example"),
			Namespace: handler.namespace,
		},
		Spec: krknv1alpha1.KrknUserSpec{
			UserID: "admin@test.example",
		},
	}
	_ = handler.client.Create(context.Background(), user)

	// Create workflow A
	reqA := workflows.CreateWorkflowRequest{
		WorkflowName:   "Workflow Alpha",
		Graph:          validWorkflowGraph(),
		AvailableToAll: true,
	}
	body, _ := json.Marshal(reqA)
	httpReq := httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(body))
	httpReq = addAdminContext(httpReq)
	w := httptest.NewRecorder()
	handler.CreateWorkflow(w, httpReq)
	if w.Code != http.StatusCreated {
		t.Fatalf("Setup workflow A: expected 201, got %d: %s", w.Code, w.Body.String())
	}

	// Create workflow B
	reqB := workflows.CreateWorkflowRequest{
		WorkflowName:   "Workflow Beta",
		Graph:          validWorkflowGraph(),
		AvailableToAll: true,
	}
	body, _ = json.Marshal(reqB)
	httpReq = httptest.NewRequest(http.MethodPost, WorkflowsPath, bytes.NewReader(body))
	httpReq = addAdminContext(httpReq)
	w = httptest.NewRecorder()
	handler.CreateWorkflow(w, httpReq)
	if w.Code != http.StatusCreated {
		t.Fatalf("Setup workflow B: expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var respB workflows.CreateWorkflowResponse
	_ = json.Unmarshal(w.Body.Bytes(), &respB)

	// Rename workflow B to "Workflow Alpha" — should conflict
	updateReq := workflows.UpdateWorkflowRequest{
		WorkflowName:   "Workflow Alpha",
		Graph:          validWorkflowGraph(),
		AvailableToAll: true,
	}
	body, _ = json.Marshal(updateReq)
	httpReq = httptest.NewRequest(http.MethodPut, WorkflowsPath+"/"+respB.WorkflowID, bytes.NewReader(body))
	httpReq = addAdminContext(httpReq)
	w = httptest.NewRecorder()
	handler.UpdateWorkflow(w, httpReq)

	if w.Code != http.StatusConflict {
		t.Errorf("Expected 409 Conflict on rename to existing workflow name, got %d: %s", w.Code, w.Body.String())
	}
}
