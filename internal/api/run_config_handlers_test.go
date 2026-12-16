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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/cloudcreds"
)

// --- ScenarioRun Config Tests ---

func TestGetScenarioRunConfig_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))
	require.NoError(t, corev1.AddToScheme(scheme))

	scenarioRunName := "my-scenario-run"

	scenarioRun := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scenarioRunName,
			Namespace: "krkn-operator-system",
			Labels: map[string]string{
				krknv1alpha1.CategoryEntityLabelPrefix + "network": "true",
			},
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID: "target-123",
			TargetClusters: map[string][]string{
				"krkn-operator": {"cluster1", "cluster2"},
			},
			Scenario: publicScenarioReference("dummy-scenario"),
			Environment: map[string]string{
				"EXIT_STATUS": "0",
			},
			KubeconfigPath:     "/home/krkn/.kube/config",
			CloudCredentialRef: "aws-ci",
			Files: []krknv1alpha1.FileMount{
				{
					Name:      "config.yaml",
					Content:   "base64content",
					MountPath: "/etc/krkn/config.yaml",
					FileID:    "file-uuid-001",
				},
			},
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			ClusterJobs: []krknv1alpha1.ClusterJobStatus{
				{ScenarioImage: "quay.io/krkn-chaos/krkn-hub:dummy-scenario"},
			},
		},
	}
	category := runCategoryFixture("network", "")
	category.Namespace = "krkn-operator-system"
	credential := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: "aws-ci", Namespace: "krkn-operator-system",
		Labels: map[string]string{
			cloudcreds.AppComponentLabel:   cloudcreds.ComponentCloudCredential,
			cloudcreds.AvailableToAllLabel: "true",
		},
	}}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(scenarioRun, category, credential).
		Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/scenarios/run/"+scenarioRunName+"/config", nil)
	claims := &auth.Claims{
		UserID: "admin@test.com",
		Role:   "admin",
	}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetScenarioRunConfig(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var payload ScenarioRunRequest
	err := json.Unmarshal(w.Body.Bytes(), &payload)
	require.NoError(t, err)

	assert.Equal(t, "target-123", payload.TargetRequestID)
	assert.Equal(t, []string{"network"}, payload.Categories)
	assert.Equal(t, "dummy-scenario", payload.Scenario.Name)
	assert.Equal(t, "quay.io/krkn-chaos/krkn-hub:dummy-scenario", payload.ScenarioImage)
	assert.NotNil(t, payload.Scenario.Private)
	assert.False(t, *payload.Scenario.Private)
	assert.Equal(t, map[string][]string{"krkn-operator": {"cluster1", "cluster2"}}, payload.TargetClusters)
	assert.Equal(t, map[string]string{"EXIT_STATUS": "0"}, payload.Environment)
	assert.Equal(t, "/home/krkn/.kube/config", payload.KubeconfigPath)
	assert.Equal(t, "aws-ci", payload.CloudCredentialRef)

	require.Len(t, payload.FileReferences, 1)
	assert.Equal(t, "file-uuid-001", payload.FileReferences[0].FileID)
	assert.Equal(t, "/etc/krkn/config.yaml", payload.FileReferences[0].MountPath)

}

func TestGetScenarioRunConfig_MissingTargetRequestUsesVisibleJobs(t *testing.T) {
	const namespace = "krkn-operator-system"
	const clusterURL = "https://cluster.example"
	for _, tc := range []struct {
		name             string
		actions          []string
		jobProvider      string
		jobURL           string
		secondTarget     bool
		missingSecondJob bool
		secondActions    []string
		intent           string
		wantStatus       int
		wantPartial      bool
	}{
		{name: "mapped OIDC group", actions: []string{"view", "run"}, jobProvider: "krkn-operator", jobURL: clusterURL, wantStatus: http.StatusOK},
		{name: "view only group", actions: []string{"view"}, jobProvider: "krkn-operator", jobURL: clusterURL, wantStatus: http.StatusOK},
		{name: "run only group", actions: []string{"run"}, jobProvider: "krkn-operator", jobURL: clusterURL, wantStatus: http.StatusForbidden},
		{name: "missing cluster URL", actions: []string{"view"}, jobProvider: "krkn-operator", wantStatus: http.StatusForbidden},
		{name: "different provider with same API URL", actions: []string{"view"}, jobProvider: "other-provider", jobURL: clusterURL, wantStatus: http.StatusOK, wantPartial: true},
		{name: "multi-cluster run with one visible cluster", actions: []string{"view"}, jobProvider: "krkn-operator", jobURL: clusterURL, secondTarget: true, wantStatus: http.StatusOK, wantPartial: true},
		{name: "replay denied with view only", actions: []string{"view"}, jobProvider: "krkn-operator", jobURL: clusterURL, intent: "replay", wantStatus: http.StatusForbidden},
		{name: "replay denied with partial run access", actions: []string{"view", "run"}, jobProvider: "krkn-operator", jobURL: clusterURL, secondTarget: true, intent: "replay", wantStatus: http.StatusForbidden},
		{name: "replay allowed on every target", actions: []string{"view", "run"}, jobProvider: "krkn-operator", jobURL: clusterURL, secondTarget: true, secondActions: []string{"run"}, intent: "replay", wantStatus: http.StatusOK},
		{name: "replay denied for unresolved target", actions: []string{"view", "run"}, jobProvider: "krkn-operator", jobURL: clusterURL, secondTarget: true, missingSecondJob: true, secondActions: []string{"run"}, intent: "replay", wantStatus: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			require.NoError(t, krknv1alpha1.AddToScheme(scheme))
			run := &krknv1alpha1.KrknScenarioRun{
				ObjectMeta: metav1.ObjectMeta{Name: "historical-run", Namespace: namespace},
				Spec: krknv1alpha1.KrknScenarioRunSpec{
					TargetRequestID: "removed-target",
					TargetClusters:  map[string][]string{"krkn-operator": {"cluster1"}},
					Scenario:        publicScenarioReference("dummy-scenario"),
					Duration:        "45m",
					Environment:     map[string]string{"SECRET_VALUE": "shared-sensitive-value"},
				},
				Status: krknv1alpha1.KrknScenarioRunStatus{ClusterJobs: []krknv1alpha1.ClusterJobStatus{{
					ProviderName: tc.jobProvider, ClusterName: "cluster1", ClusterAPIURL: tc.jobURL,
				}}},
			}
			if tc.secondTarget {
				run.Spec.TargetClusters["krkn-operator"] = append(run.Spec.TargetClusters["krkn-operator"], "cluster2")
				if !tc.missingSecondJob {
					run.Status.ClusterJobs = append(run.Status.ClusterJobs, krknv1alpha1.ClusterJobStatus{
						ProviderName: "krkn-operator", ClusterName: "cluster2", ClusterAPIURL: "https://other-cluster.example",
					})
				}
			}
			permissions := map[string]krknv1alpha1.ClusterPermissionSet{clusterURL: {Actions: tc.actions}}
			if tc.secondActions != nil {
				permissions["https://other-cluster.example"] = krknv1alpha1.ClusterPermissionSet{Actions: tc.secondActions}
			}
			group := &krknv1alpha1.KrknUserGroup{
				ObjectMeta: metav1.ObjectMeta{Name: "operators", Namespace: namespace},
				Spec: krknv1alpha1.KrknUserGroupSpec{
					ExternalGroups:     []krknv1alpha1.ExternalGroupMapping{{Provider: "local-keycloak", Group: "/krkn-ops"}},
					ClusterPermissions: permissions,
				},
			}
			handler := &Handler{
				client:    fake.NewClientBuilder().WithScheme(scheme).WithObjects(run, group).Build(),
				namespace: namespace,
			}
			url := "/api/v1/scenarios/run/historical-run/config"
			if tc.intent != "" {
				url += "?intent=" + tc.intent
			}
			req := httptest.NewRequest(http.MethodGet, url, nil)
			req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
				UserID: "oidc-user", Role: "user", Provider: "local-keycloak", Groups: []string{"/krkn-ops"},
			}))
			w := httptest.NewRecorder()
			handler.GetScenarioRunConfig(w, req)
			require.Equal(t, tc.wantStatus, w.Code, w.Body.String())
			if tc.wantStatus == http.StatusOK {
				var payload ScenarioRunRequest
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
				assert.Equal(t, "dummy-scenario", payload.Scenario.Name)
				assert.Equal(t, "45m", payload.Duration)
				if tc.wantPartial {
					assert.Empty(t, payload.TargetRequestID)
					assert.Empty(t, payload.Environment)
					assert.Empty(t, payload.Files)
					assert.Empty(t, payload.FileReferences)
					assert.NotContains(t, w.Body.String(), "shared-sensitive-value")
					assert.NotContains(t, w.Body.String(), "cluster2")
					assert.Contains(t, w.Body.String(), `"partialView":true`)
				} else {
					assert.Equal(t, "removed-target", payload.TargetRequestID)
					assert.Equal(t, "shared-sensitive-value", payload.Environment["SECRET_VALUE"])
				}
			}
		})
	}
}

func TestReconstructScenarioRunPayload_AlwaysSerializesScenarioImage(t *testing.T) {
	scenarioRun := &krknv1alpha1.KrknScenarioRun{
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario: publicScenarioReference("pending-scenario"),
		},
	}

	payload, err := (&Handler{}).reconstructScenarioRunPayload(context.Background(), scenarioRun)
	require.NoError(t, err)

	encoded, err := json.Marshal(payload)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"scenarioImage":""`)
}

func TestGetScenarioRunConfig_NotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/scenarios/run/nonexistent/config", nil)
	claims := &auth.Claims{
		UserID: "admin@test.com",
		Role:   "admin",
	}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetScenarioRunConfig(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)

	var errResp ErrorResponse
	err := json.Unmarshal(w.Body.Bytes(), &errResp)
	require.NoError(t, err)
	assert.Equal(t, "not_found", errResp.Error)
}

func TestGetScenarioRunConfig_Unauthorized(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))

	scenarioRun := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-run",
			Namespace: "krkn-operator-system",
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID: "target-123",
			TargetClusters:  map[string][]string{"krkn-operator": {"cluster1"}},
			Scenario:        publicScenarioReference("dummy-scenario"),
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(scenarioRun).
		Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/scenarios/run/test-run/config", nil)

	w := httptest.NewRecorder()
	handler.GetScenarioRunConfig(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)

	var errResp ErrorResponse
	err := json.Unmarshal(w.Body.Bytes(), &errResp)
	require.NoError(t, err)
	assert.Equal(t, "unauthorized", errResp.Error)
}

func TestGetScenarioRunConfig_WithInlineAndRefFiles(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))

	scenarioRun := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mixed-files-run",
			Namespace: "krkn-operator-system",
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID: "target-456",
			TargetClusters:  map[string][]string{"krkn-operator": {"cluster1"}},
			Scenario:        publicScenarioReference("test-scenario"),
			Files: []krknv1alpha1.FileMount{
				{
					Name:      "inline.yaml",
					Content:   "inline-content",
					MountPath: "/tmp/inline.yaml",
				},
				{
					Name:      "ref.yaml",
					Content:   "ref-content",
					MountPath: "/tmp/ref.yaml",
					FileID:    "uuid-ref-001",
				},
			},
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(scenarioRun).
		Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/scenarios/run/mixed-files-run/config", nil)
	claims := &auth.Claims{
		UserID: "admin@test.com",
		Role:   "admin",
	}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetScenarioRunConfig(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var payload ScenarioRunRequest
	err := json.Unmarshal(w.Body.Bytes(), &payload)
	require.NoError(t, err)

	require.Len(t, payload.Files, 1)
	assert.Equal(t, "inline.yaml", payload.Files[0].Name)

	require.Len(t, payload.FileReferences, 1)
	assert.Equal(t, "uuid-ref-001", payload.FileReferences[0].FileID)
}

// --- GraphRun Config Tests ---

func TestGetGraphRunConfig_Success(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))
	require.NoError(t, corev1.AddToScheme(scheme))

	graphRunName := "my-graph-run"

	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      graphRunName,
			Namespace: "krkn-operator-system",
			Labels: map[string]string{
				krknv1alpha1.CategoryEntityLabelPrefix + "resilience": "true",
			},
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"node-1": {
					Scenario: publicScenarioReference("scenario-a"),
					Env:      map[string]string{"EXIT_STATUS": "0"},
				},
				"node-2": {
					Scenario:  publicScenarioReference("scenario-b"),
					DependsOn: strPtr("node-1"),
				},
			},
			TargetRequestID: "target-graph-123",
			TargetClusters: map[string][]string{
				"krkn-operator": {"cluster1"},
			},
			MaxRetries:         0,
			CloudCredentialRef: "aws-ci",
			OwnerUserID:        "owner@test.com",
		},
	}
	category := runCategoryFixture("resilience", "")
	category.Namespace = "krkn-operator-system"
	credential := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: "aws-ci", Namespace: "krkn-operator-system",
		Labels: map[string]string{
			cloudcreds.AppComponentLabel:   cloudcreds.ComponentCloudCredential,
			cloudcreds.AvailableToAllLabel: "true",
		},
	}}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(graphRun, category, credential).
		Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/graphruns/"+graphRunName+"/config", nil)
	claims := &auth.Claims{
		UserID: "admin@test.com",
		Role:   "admin",
	}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetGraphRunConfig(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var payload GraphRunCreateRequest
	err := json.Unmarshal(w.Body.Bytes(), &payload)
	require.NoError(t, err)

	assert.Equal(t, "target-graph-123", payload.TargetRequestID)
	assert.Equal(t, []string{"resilience"}, payload.Categories)
	assert.Equal(t, map[string][]string{"krkn-operator": {"cluster1"}}, payload.TargetClusters)
	require.NotNil(t, payload.MaxRetries)
	assert.Equal(t, 0, *payload.MaxRetries)
	assert.Equal(t, "aws-ci", payload.CloudCredentialRef)

	require.Len(t, payload.Graph, 2)
	assert.Equal(t, "scenario-a", payload.Graph["node-1"].Scenario.Name)
	assert.Equal(t, "scenario-b", payload.Graph["node-2"].Scenario.Name)
	assert.Equal(t, "node-1", *payload.Graph["node-2"].DependsOn)
}

func TestGetGraphRunConfig_NotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/graphruns/nonexistent/config", nil)
	claims := &auth.Claims{
		UserID: "admin@test.com",
		Role:   "admin",
	}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetGraphRunConfig(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)

	var errResp ErrorResponse
	err := json.Unmarshal(w.Body.Bytes(), &errResp)
	require.NoError(t, err)
	assert.Equal(t, "not_found", errResp.Error)
}

func TestGetGraphRunConfig_Unauthorized(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))

	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-graph",
			Namespace: "krkn-operator-system",
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"node-1": {Scenario: publicScenarioReference("s1")},
			},
			TargetRequestID: "target-123",
			TargetClusters:  map[string][]string{"krkn-operator": {"cluster1"}},
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(graphRun).
		Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/graphruns/test-graph/config", nil)

	w := httptest.NewRecorder()
	handler.GetGraphRunConfig(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)

	var errResp ErrorResponse
	err := json.Unmarshal(w.Body.Bytes(), &errResp)
	require.NoError(t, err)
	assert.Equal(t, "unauthorized", errResp.Error)
}

// --- Router integration tests (v1) ---

func TestScenariosRunRouter_ConfigEndpoint(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))

	scenarioRun := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "router-test-run",
			Namespace: "krkn-operator-system",
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID: "target-rt",
			TargetClusters:  map[string][]string{"krkn-operator": {"c1"}},
			Scenario:        publicScenarioReference("scenario-rt"),
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(scenarioRun).
		Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/scenarios/run/router-test-run/config", nil)
	claims := &auth.Claims{
		UserID: "admin@test.com",
		Role:   "admin",
	}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ScenariosRunRouter(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var payload ScenarioRunRequest
	err := json.Unmarshal(w.Body.Bytes(), &payload)
	require.NoError(t, err)
	assert.Equal(t, "scenario-rt", payload.Scenario.Name)
}

func TestGraphRunsRouter_ConfigEndpoint(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))

	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "router-test-graph",
			Namespace: "krkn-operator-system",
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"n1": {Scenario: publicScenarioReference("s1")},
			},
			TargetRequestID: "target-rt",
			TargetClusters:  map[string][]string{"krkn-operator": {"c1"}},
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(graphRun).
		Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/graphruns/router-test-graph/config", nil)
	claims := &auth.Claims{
		UserID: "admin@test.com",
		Role:   "admin",
	}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GraphRunsRouter(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var payload GraphRunCreateRequest
	err := json.Unmarshal(w.Body.Bytes(), &payload)
	require.NoError(t, err)
	assert.Equal(t, "target-rt", payload.TargetRequestID)
}

// --- Router integration tests (v2 path normalization) ---

func TestScenariosRunRouter_ConfigEndpoint_V2Path(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))

	scenarioRun := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "v2-test-run",
			Namespace: "krkn-operator-system",
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID: "target-v2",
			TargetClusters:  map[string][]string{"krkn-operator": {"c1"}},
			Scenario:        publicScenarioReference("scenario-v2"),
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(scenarioRun).
		Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v2/scenarios/run/v2-test-run/config", nil)
	claims := &auth.Claims{
		UserID: "admin@test.com",
		Role:   "admin",
	}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ScenariosRunRouter(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var payload ScenarioRunRequest
	err := json.Unmarshal(w.Body.Bytes(), &payload)
	require.NoError(t, err)
	assert.Equal(t, "scenario-v2", payload.Scenario.Name)
}

func TestGraphRunsRouter_ConfigEndpoint_V2Path(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))

	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "v2-test-graph",
			Namespace: "krkn-operator-system",
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"n1": {Scenario: publicScenarioReference("s1")},
			},
			TargetRequestID: "target-v2",
			TargetClusters:  map[string][]string{"krkn-operator": {"c1"}},
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(graphRun).
		Build()

	handler := &Handler{
		client:    fakeClient,
		namespace: "krkn-operator-system",
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v2/graphruns/v2-test-graph/config", nil)
	claims := &auth.Claims{
		UserID: "admin@test.com",
		Role:   "admin",
	}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GraphRunsRouter(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var payload GraphRunCreateRequest
	err := json.Unmarshal(w.Body.Bytes(), &payload)
	require.NoError(t, err)
	assert.Equal(t, "target-v2", payload.TargetRequestID)
}

// --- Method not allowed tests ---

func TestScenariosRunRouter_ConfigMethodNotAllowed(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	handler := &Handler{client: fakeClient, namespace: "krkn-operator-system"}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/scenarios/run/some-run/config", nil)
	claims := &auth.Claims{UserID: "admin@test.com", Role: "admin"}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ScenariosRunRouter(w, req)

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestGraphRunsRouter_ConfigMethodNotAllowed(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))
	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	handler := &Handler{client: fakeClient, namespace: "krkn-operator-system"}

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/graphruns/some-graph/config", nil)
	claims := &auth.Claims{UserID: "admin@test.com", Role: "admin"}
	ctx := context.WithValue(req.Context(), auth.UserClaimsKey, claims)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GraphRunsRouter(w, req)

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}
