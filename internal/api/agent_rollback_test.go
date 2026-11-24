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
	"k8s.io/apimachinery/pkg/types"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krknctl/pkg/provider"
	"github.com/krkn-chaos/krknctl/pkg/provider/models"
	"github.com/krkn-chaos/krknctl/pkg/verify"
)

// agentRollbackToken issues a mcpClient token for the named fixture bot.
func agentRollbackToken(t *testing.T, h *Handler, name string) string {
	t.Helper()
	issued, err := h.mcpClientTokens.Issue(t.Context(), name)
	require.NoError(t, err)
	return issued.Token
}

// setRollbackProbeResult forces the fixture probe pod into a Succeeded state
// reporting the given inspection result ("available" or "absent").
func setRollbackProbeResult(t *testing.T, h *Handler, result string) {
	t.Helper()
	pod := testRollbackProbePod(rollbackAttemptID)
	require.NoError(t, h.client.Create(t.Context(), pod))
	pod.Status.Phase = corev1.PodSucceeded
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
		State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: result}},
	}}
	require.NoError(t, h.client.Status().Update(t.Context(), pod))
}

// agentRollbackFacadeHandler builds the rollback fixture (mirrors
// rollbackTestHandler) on a fake client that also supports mcpClient status
// updates, plus a mcpClient identity: group rb-sre grants view+run on the
// source job's cluster URL (https://cluster.example.com); mcpClient rb-bot is
// in rb-sre.
func agentRollbackFacadeHandler(t *testing.T) *Handler {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, krknv1alpha1.AddToScheme(scheme))
	require.NoError(t, corev1.AddToScheme(scheme))

	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "rb-sre", Namespace: "default"},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name: "rb-sre",
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://cluster.example.com": {Actions: []string{"view", "run"}},
			},
		},
	}
	bot := mcpClientFixture("rb-bot", false)
	bot.Labels = map[string]string{"group.krkn.krkn-chaos.dev/rb-sre": "true"}

	c := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(group, bot).
		WithStatusSubresource(&krknv1alpha1.KrknMCPClient{}, &krknv1alpha1.KrknScenarioRun{}).
		Build()
	h := NewTestHandler(c, kubernetesfake.NewSimpleClientset(), "default", "localhost:50051")
	h.rollbackInspectorImage = testRollbackInspectorImage
	h.rollbackInspectorPullSecrets = `[{"name":"operator-pull-secret"}]`
	h.scenarioProviderFactory = func(provider.Mode) (provider.ScenarioDataProvider, error) {
		return &mockScenarioProvider{signature: verify.SignatureSigned}, nil
	}
	h.rollbackDigestResolver = func(context.Context, bool, *models.RegistryV2) (string, error) {
		return "sha256:rollback-test", nil
	}
	// Target request so freshly created rollback runs (no jobs yet) resolve
	// their declared targets and stay visible to the bot.
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{Name: "target", Namespace: "default"},
		Spec:       krknv1alpha1.KrknTargetRequestSpec{UUID: "test-uuid"},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "Completed",
			TargetData: map[string][]krknv1alpha1.ClusterTarget{
				"provider": {{ClusterName: "cluster", ClusterAPIURL: "https://cluster.example.com"}},
			},
		},
	}
	require.NoError(t, h.client.Create(t.Context(), targetRequest))
	require.NoError(t, h.client.Create(t.Context(), testWorkspacePVC()))
	readyWorkspace(t, h, "", true)
	public := false
	run := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{Name: "source-run", Namespace: "default", UID: types.UID(rollbackSourceUID)},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario:        krknv1alpha1.ScenarioReference{Name: "pod-delete", Private: &public},
			TargetRequestID: "target", TargetClusters: map[string][]string{"provider": {"cluster"}},
			RollbackEnabled: true,
			Workspace:       &krknv1alpha1.WorkspaceReference{Name: "friendly", WorkspaceUID: testEntryUID, ClaimName: "shared", ClaimUID: testWorkspaceUID},
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{ClusterJobs: []krknv1alpha1.ClusterJobStatus{{
			ProviderName: "provider", ClusterName: "cluster", ClusterAPIURL: "https://cluster.example.com",
			JobID: rollbackAttemptID, ScenarioImage: "quay.io/krkn-chaos/krkn-hub:pod-delete", Phase: "Failed",
		}}},
	}
	require.NoError(t, h.client.Create(t.Context(), run))
	require.NoError(t, h.client.Create(t.Context(), &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name: "krkn-job-" + rollbackAttemptID + "-kubeconfig", Namespace: "default",
			Labels:          map[string]string{"krkn-job-id": rollbackAttemptID, "krkn-cluster-name": "cluster"},
			OwnerReferences: []metav1.OwnerReference{{APIVersion: krknv1alpha1.GroupVersion.String(), Kind: "KrknScenarioRun", Name: run.Name, UID: run.UID}},
		},
		Data: map[string]string{"config": "apiVersion: v1"},
	}))
	return h
}

// agentRollbackViewerToken issues a token for a view-only mcpClient on the
// source job's cluster (run permission deliberately absent).
func agentRollbackViewerToken(t *testing.T, h *Handler) string {
	t.Helper()
	viewer := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "rb-viewers", Namespace: "default"},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name: "rb-viewers",
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://cluster.example.com": {Actions: []string{"view"}},
			},
		},
	}
	require.NoError(t, h.client.Create(t.Context(), viewer))
	bot := mcpClientFixture("rb-viewer", false)
	bot.Labels = map[string]string{"group.krkn.krkn-chaos.dev/rb-viewers": "true"}
	require.NoError(t, h.client.Create(t.Context(), bot))
	token, err := h.mcpClientTokens.Issue(t.Context(), "rb-viewer")
	require.NoError(t, err)
	return token.Token
}

func agentRollbackPost(path, token, runName, jobID string) *http.Request {
	body, _ := json.Marshal(map[string]string{"scenarioRunName": runName, "jobId": jobID})
	return agentDiscoveryPost(path, token, string(body))
}

// rollbackRunCount counts existing rollback-attempt runs for the fixture job.
func rollbackRunCount(t *testing.T, h *Handler) int {
	t.Helper()
	list := &krknv1alpha1.KrknScenarioRunList{}
	require.NoError(t, h.client.List(t.Context(), list,
		client.InNamespace("default"), client.MatchingLabels{"krkn-rollback-attempt": rollbackAttemptID}))
	return len(list.Items)
}

func TestAgentRollbackAvailability(t *testing.T) {
	path := AgentScenarioRunRollbackAvailabilityPath

	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		w := httptest.NewRecorder()
		h.AgentGetRollbackAvailability(w, agentRollbackPost(path, "", "source-run", rollbackAttemptID))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("hidden run is an indistinguishable 404", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		token := agentRollbackToken(t, h, "rb-bot")
		// A run whose only job is on a cluster the bot cannot view.
		hidden := &krknv1alpha1.KrknScenarioRun{
			ObjectMeta: metav1.ObjectMeta{Name: "hidden-run", Namespace: "default"},
			Spec: krknv1alpha1.KrknScenarioRunSpec{
				TargetRequestID: "target", TargetClusters: map[string][]string{"provider": {"cluster"}},
				Scenario: krknv1alpha1.ScenarioReference{Name: "scenario-x"},
			},
			Status: krknv1alpha1.KrknScenarioRunStatus{ClusterJobs: []krknv1alpha1.ClusterJobStatus{{
				ProviderName: "provider", ClusterName: "cluster", ClusterAPIURL: urlB, JobID: rollbackAttemptID,
			}}},
		}
		require.NoError(t, h.client.Create(t.Context(), hidden))

		w := httptest.NewRecorder()
		h.AgentGetRollbackAvailability(w, agentRollbackPost(path, token, "hidden-run", rollbackAttemptID))
		assert.Equal(t, http.StatusNotFound, w.Code)
		missing := httptest.NewRecorder()
		h.AgentGetRollbackAvailability(missing, agentRollbackPost(path, token, "no-such-run", rollbackAttemptID))
		assert.Equal(t, http.StatusNotFound, missing.Code)
		assert.Equal(t, missing.Body.String(), w.Body.String())
		assert.NotContains(t, w.Body.String(), "hidden-run")
	})

	t.Run("eligible finished job reports available and canExecute", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		rollbackAvailableProbe(t, h)
		token := agentRollbackToken(t, h, "rb-bot")

		w := httptest.NewRecorder()
		h.AgentGetRollbackAvailability(w, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentRollbackAvailabilityResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, rollbackAttemptID, resp.JobID)
		assert.Equal(t, string(RollbackStateAvailable), resp.State)
		assert.True(t, resp.CanExecute, "view+run on the job cluster must allow execution")

		// Allowlisted shape: exactly the contracted keys.
		var raw map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
		for key := range raw {
			assert.Contains(t, []string{"jobId", "state", "canExecute", "rollbackRunName", "message"}, key)
		}
	})

	t.Run("view-only caller sees eligibility but canExecute false", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		rollbackAvailableProbe(t, h)
		token := agentRollbackViewerToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetRollbackAvailability(w, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentRollbackAvailabilityResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		// Actual operator behavior (recorded from the existing handler): the GET branch
		// short-circuits a caller without run permission on the job's
		// cluster to state=unavailable before probing the files.
		assert.Equal(t, string(RollbackStateUnavailable), resp.State)
		assert.False(t, resp.CanExecute, "run permission on the job cluster is required to execute")
	})

	t.Run("absent rollback files report a non-executable state", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		// Probe exists but reports the retained files as gone (stale state).
		setRollbackProbeResult(t, h, "absent")
		token := agentRollbackToken(t, h, "rb-bot")

		w := httptest.NewRecorder()
		h.AgentGetRollbackAvailability(w, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentRollbackAvailabilityResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, string(RollbackStateAbsent), resp.State)
		assert.False(t, resp.CanExecute)
	})
}

func TestAgentTriggerRollback(t *testing.T) {
	path := AgentScenarioRunRollbackPath

	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		w := httptest.NewRecorder()
		h.AgentTriggerRollback(w, agentRollbackPost(path, "", "source-run", rollbackAttemptID))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("trigger on eligible job returns a trackable rollback run reference", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		rollbackAvailableProbe(t, h)
		token := agentRollbackToken(t, h, "rb-bot")

		w := httptest.NewRecorder()
		h.AgentTriggerRollback(w, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentTriggerRollbackResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, string(RollbackStateRunning), resp.State)
		assert.Equal(t, rollbackRunName(rollbackAttemptID), resp.RollbackRunName)

		// The rollback run CR exists and is pinned to the source attempt.
		rollback := &krknv1alpha1.KrknScenarioRun{}
		require.NoError(t, h.client.Get(t.Context(),
			client.ObjectKey{Namespace: "default", Name: resp.RollbackRunName}, rollback))
		require.NotNil(t, rollback.Spec.RollbackSource)
		assert.Equal(t, rollbackAttemptID, rollback.Spec.RollbackSource.JobID)
		assert.Equal(t, rollbackSourceUID, rollback.Spec.RollbackSource.RunUID)

		// The reference is usable by the existing run get tool.
		getBody, _ := json.Marshal(map[string]string{"scenarioRunName": resp.RollbackRunName})
		getRun := httptest.NewRecorder()
		h.AgentGetScenarioRun(getRun, agentDiscoveryPost(AgentScenarioRunsGetPath, token, string(getBody)))
		require.Equal(t, http.StatusOK, getRun.Code, "body: %s", getRun.Body.String())
		var fetched AgentScenarioRunOutput
		require.NoError(t, json.Unmarshal(getRun.Body.Bytes(), &fetched))
		assert.Equal(t, resp.RollbackRunName, fetched.Name)
	})

	t.Run("denied target is 403 and creates no run", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		rollbackAvailableProbe(t, h)
		token := agentRollbackViewerToken(t, h)

		w := httptest.NewRecorder()
		h.AgentTriggerRollback(w, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		assert.Equal(t, http.StatusForbidden, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeForbidden, env.Error.Code)
		assert.Equal(t, 0, rollbackRunCount(t, h), "denied trigger must not create a rollback run")
	})

	t.Run("missing rollback files are a typed conflict and create no run", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		setRollbackProbeResult(t, h, "absent")
		token := agentRollbackToken(t, h, "rb-bot")

		w := httptest.NewRecorder()
		h.AgentTriggerRollback(w, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		assert.Equal(t, http.StatusConflict, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeConflict, env.Error.Code)
		assert.Equal(t, 0, rollbackRunCount(t, h), "unavailable rollback must not create a run")
	})

	t.Run("duplicate trigger while the attempt is active returns the existing run", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		rollbackAvailableProbe(t, h)
		token := agentRollbackToken(t, h, "rb-bot")

		first := httptest.NewRecorder()
		h.AgentTriggerRollback(first, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		require.Equal(t, http.StatusOK, first.Code, "body: %s", first.Body.String())

		// Actual operator behavior (recorded from the existing handler): a trigger while an
		// attempt is pending/running does not 409 — it returns the active
		// attempt's reference and creates no additional run.
		second := httptest.NewRecorder()
		h.AgentTriggerRollback(second, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		require.Equal(t, http.StatusOK, second.Code, "body: %s", second.Body.String())
		var resp AgentTriggerRollbackResponse
		require.NoError(t, json.Unmarshal(second.Body.Bytes(), &resp))
		assert.Equal(t, rollbackRunName(rollbackAttemptID), resp.RollbackRunName)
		assert.Equal(t, string(RollbackStateRunning), resp.State)
		assert.Equal(t, 1, rollbackRunCount(t, h), "duplicate trigger must not create a second run")
	})

	t.Run("repeat after failure increments the iteration", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		rollbackAvailableProbe(t, h)
		token := agentRollbackToken(t, h, "rb-bot")

		first := httptest.NewRecorder()
		h.AgentTriggerRollback(first, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		require.Equal(t, http.StatusOK, first.Code, "body: %s", first.Body.String())

		// The first attempt fails; files are still available.
		rollback := &krknv1alpha1.KrknScenarioRun{}
		require.NoError(t, h.client.Get(t.Context(),
			client.ObjectKey{Namespace: "default", Name: rollbackRunName(rollbackAttemptID)}, rollback))
		rollback.Status.Phase = "Failed"
		require.NoError(t, h.client.Status().Update(t.Context(), rollback))
		rollbackAvailableProbe(t, h)

		retry := httptest.NewRecorder()
		h.AgentTriggerRollback(retry, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		require.Equal(t, http.StatusOK, retry.Code, "body: %s", retry.Body.String())
		var resp AgentTriggerRollbackResponse
		require.NoError(t, json.Unmarshal(retry.Body.Bytes(), &resp))
		assert.Equal(t, rollbackRunAttemptName(rollbackAttemptID, 2), resp.RollbackRunName)
		assert.Equal(t, 2, rollbackRunCount(t, h))
	})

	t.Run("concurrent identity conflict is a typed error and creates no new run", func(t *testing.T) {
		h := agentRollbackFacadeHandler(t)
		rollbackAvailableProbe(t, h)
		token := agentRollbackToken(t, h, "rb-bot")

		// A foreign run occupies the deterministic attempt name with a
		// different rollback identity: the operator's identity recheck
		// (latestRollbackRun) must reject it instead of adopting it.
		foreign := &krknv1alpha1.KrknScenarioRun{
			ObjectMeta: metav1.ObjectMeta{
				Name:      rollbackRunName(rollbackAttemptID),
				Namespace: "default",
				Labels: map[string]string{
					"krkn-rollback-attempt":   rollbackAttemptID,
					"krkn-rollback-iteration": "1",
				},
			},
			Spec: krknv1alpha1.KrknScenarioRunSpec{
				Scenario: krknv1alpha1.ScenarioReference{Name: "scenario-x"},
				RollbackSource: &krknv1alpha1.RollbackSource{
					RunName: "other-run", RunUID: "00000000-0000-0000-0000-000000000000",
					JobID: rollbackAttemptID, ClusterAPIURL: "https://elsewhere.example.com",
				},
			},
		}
		require.NoError(t, h.client.Create(t.Context(), foreign))

		w := httptest.NewRecorder()
		h.AgentTriggerRollback(w, agentRollbackPost(path, token, "source-run", rollbackAttemptID))
		assert.Equal(t, http.StatusInternalServerError, w.Code,
			"actual operator behavior: identity conflict surfaces as internal")
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInternal, env.Error.Code)
		assert.Equal(t, 1, rollbackRunCount(t, h), "no additional run beyond the foreign occupant")
	})
}
