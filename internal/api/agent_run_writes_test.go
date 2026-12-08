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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// agentCancelJobBody cancels job-a of the fixture run r1 (cluster A).
const agentCancelJobBody = `{"scenarioRunName":"r1","jobId":"` + jobAFixture + `"}`

// runOnlyOnA builds a scenario run whose only job is on cluster A.
func runOnlyOnA(name string) *krknv1alpha1.KrknScenarioRun {
	return &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID: "tr1",
			TargetClusters:  map[string][]string{"krkn-operator": {"cluster-a"}},
			Scenario:        krknv1alpha1.ScenarioReference{Name: "scenario-x"},
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			ClusterJobs: []krknv1alpha1.ClusterJobStatus{
				{ClusterName: "cluster-a", ClusterAPIURL: urlA, JobID: "job-a3", Phase: "Succeeded"},
			},
		},
	}
}

// setJobPhase sets the phase of one job of a scenario run. The shared r1
// fixture's job-a is Succeeded (terminal), which cancellation now rejects with
// a conflict, so tests that exercise an accepted cancel make it Running first.
func setJobPhase(t *testing.T, c client.Client, runName, jobID, phase string) {
	t.Helper()
	run := getScenarioRun(t, c, runName)
	for i := range run.Status.ClusterJobs {
		if run.Status.ClusterJobs[i].JobID == jobID {
			run.Status.ClusterJobs[i].Phase = phase
		}
	}
	require.NoError(t, c.Status().Update(t.Context(), run))
}

// issueViewOnlyToken creates a view-only mcpClient (group "viewers" holding
// only the view action on the given cluster URLs) and returns its token.
func issueViewOnlyToken(t *testing.T, h *Handler, urls ...string) string {
	t.Helper()
	perms := make(map[string]krknv1alpha1.ClusterPermissionSet, len(urls))
	for _, u := range urls {
		perms[u] = krknv1alpha1.ClusterPermissionSet{Actions: []string{"view"}}
	}
	require.NoError(t, h.client.Create(t.Context(), &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "viewers", Namespace: "default"},
		Spec:       krknv1alpha1.KrknUserGroupSpec{Name: "viewers", ClusterPermissions: perms},
	}))
	viewer := mcpClientFixture("viewer-bot", false)
	viewer.Labels = map[string]string{"group.krkn.krkn-chaos.dev/viewers": "true"}
	require.NoError(t, h.client.Create(t.Context(), viewer))
	issued, err := h.mcpClientTokens.Issue(t.Context(), "viewer-bot")
	require.NoError(t, err)
	return issued.Token
}

func TestAgentRunWritesCancelJob(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())

		w := httptest.NewRecorder()
		h.AgentCancelJob(w, agentDiscoveryPost(AgentScenarioRunCancelJobPath, "", agentCancelJobBody))

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("cancel on a cluster with cancel permission is accepted", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		setJobPhase(t, c, "r1", jobAFixture, "Running")
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentCancelJob(w, agentDiscoveryPost(AgentScenarioRunCancelJobPath, token, agentCancelJobBody))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentCancelJobResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.NotEmpty(t, resp.Message)
		// Acknowledgement only: keys are exactly the contracted ones.
		var raw map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
		assert.Len(t, raw, 1)
		assert.Contains(t, raw, "message")
		assert.NotContains(t, w.Body.String(), token)
	})

	t.Run("view-only mcpClient is 403 forbidden with zero mutation", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())

		// A view-only mcpClient cancels job-a, which lives on cluster A.
		viewer := &krknv1alpha1.KrknUserGroup{
			ObjectMeta: metav1.ObjectMeta{Name: "viewers", Namespace: "default"},
			Spec: krknv1alpha1.KrknUserGroupSpec{
				Name: "viewers",
				ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
					urlA: {Actions: []string{"view"}},
				},
			},
		}
		require.NoError(t, h.client.Create(t.Context(), viewer))
		viewerMCPClient := mcpClientFixture("viewer-bot", false)
		viewerMCPClient.Labels = map[string]string{"group.krkn.krkn-chaos.dev/viewers": "true"}
		require.NoError(t, h.client.Create(t.Context(), viewerMCPClient))
		viewerToken, err := h.mcpClientTokens.Issue(t.Context(), "viewer-bot")
		require.NoError(t, err)

		before := getScenarioRun(t, h.client, "r1").Status.ClusterJobs

		w := httptest.NewRecorder()
		h.AgentCancelJob(w, agentDiscoveryPost(AgentScenarioRunCancelJobPath, viewerToken.Token,
			`{"scenarioRunName":"r1","jobId":"`+jobAFixture+`"}`))

		assert.Equal(t, http.StatusForbidden, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeForbidden, env.Error.Code)

		after := getScenarioRun(t, h.client, "r1").Status.ClusterJobs
		assert.Equal(t, before, after, "denied cancel must not request cancellation")
	})

	t.Run("hidden run is an indistinguishable 404", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)

		// r2's only job is on cluster B, invisible to ci-bot.
		w := httptest.NewRecorder()
		h.AgentCancelJob(w, agentDiscoveryPost(AgentScenarioRunCancelJobPath, token,
			`{"scenarioRunName":"r2","jobId":"job-b2"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		missing := httptest.NewRecorder()
		h.AgentCancelJob(missing, agentDiscoveryPost(AgentScenarioRunCancelJobPath, token,
			`{"scenarioRunName":"no-such-run","jobId":"job-x"}`))
		assert.Equal(t, http.StatusNotFound, missing.Code)
		assert.Equal(t, missing.Body.String(), w.Body.String())
		assert.NotContains(t, w.Body.String(), "r2")
	})
}

func TestAgentRunWritesDeleteScenarioRun(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())

		w := httptest.NewRecorder()
		h.AgentDeleteScenarioRun(w, agentDiscoveryPost(AgentScenarioRunDeletePath, "",
			`{"scenarioRunName":"r1"}`))

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("complete delete removes the run CR", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1(), runOnlyOnA("r3"))
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentDeleteScenarioRun(w, agentDiscoveryPost(AgentScenarioRunDeletePath, token,
			`{"scenarioRunName":"r3"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentDeleteCompleteScenarioRunResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.NotEmpty(t, resp.Message)

		err := h.client.Get(t.Context(), client.ObjectKey{Name: "r3", Namespace: "default"}, &krknv1alpha1.KrknScenarioRun{})
		assert.Error(t, err, "r3 must be gone after a complete delete")
		assert.NotContains(t, w.Body.String(), token)
	})

	t.Run("delete denied without cancel on every job cluster is 403 with zero mutation", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)

		// r1 spans A (cancel granted) and B (no permission): forbidden.
		w := httptest.NewRecorder()
		h.AgentDeleteScenarioRun(w, agentDiscoveryPost(AgentScenarioRunDeletePath, token,
			`{"scenarioRunName":"r1"}`))

		assert.Equal(t, http.StatusForbidden, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeForbidden, env.Error.Code)

		// Zero mutation: r1 still exists with its jobs intact.
		run := getScenarioRun(t, h.client, "r1")
		assert.Len(t, run.Status.ClusterJobs, 2)
	})

	t.Run("hidden run is an indistinguishable 404", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentDeleteScenarioRun(w, agentDiscoveryPost(AgentScenarioRunDeletePath, token,
			`{"scenarioRunName":"r2"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		missing := httptest.NewRecorder()
		h.AgentDeleteScenarioRun(missing, agentDiscoveryPost(AgentScenarioRunDeletePath, token,
			`{"scenarioRunName":"no-such-run"}`))
		assert.Equal(t, http.StatusNotFound, missing.Code)
		assert.Equal(t, missing.Body.String(), w.Body.String())
	})
}

// TestAgentRunWritesCancelJobTerminalState proves cancelling a job that has
// already reached a terminal phase is a 409 conflict (it used to report
// "cancellation requested"), that authorization runs before the state check
// (a view-only caller gets 403, a caller that cannot see the run gets the
// hidden 404) and that nothing is mutated.
func TestAgentRunWritesCancelJobTerminalState(t *testing.T) {
	for _, phase := range []string{"Succeeded", "Cancelled", "MaxRetriesExceeded"} {
		t.Run(phase+" job is a conflict with zero mutation", func(t *testing.T) {
			run := runOnlyOnA("r-term")
			run.Status.ClusterJobs[0].Phase = phase
			h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), run)
			token := issueCIBotToken(t, h)

			w := httptest.NewRecorder()
			h.AgentCancelJob(w, agentDiscoveryPost(AgentScenarioRunCancelJobPath, token,
				`{"scenarioRunName":"r-term","jobId":"job-a3"}`))

			require.Equal(t, http.StatusConflict, w.Code, "body: %s", w.Body.String())
			assert.Equal(t, CodeConflict, decodeAgentEnvelope(t, w).Error.Code)
			assert.False(t, getScenarioRun(t, c, "r-term").Status.ClusterJobs[0].CancelRequested,
				"a conflicting cancel must not set CancelRequested")
		})
	}

	t.Run("view-only caller is forbidden, not conflict", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), runOnlyOnA("r-term"))
		viewerToken := issueViewOnlyToken(t, h, urlA)

		w := httptest.NewRecorder()
		h.AgentCancelJob(w, agentDiscoveryPost(AgentScenarioRunCancelJobPath, viewerToken,
			`{"scenarioRunName":"r-term","jobId":"job-a3"}`))

		require.Equal(t, http.StatusForbidden, w.Code, "body: %s", w.Body.String())
		assert.Equal(t, CodeForbidden, decodeAgentEnvelope(t, w).Error.Code)
		assert.False(t, getScenarioRun(t, c, "r-term").Status.ClusterJobs[0].CancelRequested)
	})

	t.Run("caller that cannot see the run gets the hidden not_found", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1(), runOnlyOnA("r-term"))
		viewerToken := issueViewOnlyToken(t, h, urlB)

		w := httptest.NewRecorder()
		h.AgentCancelJob(w, agentDiscoveryPost(AgentScenarioRunCancelJobPath, viewerToken,
			`{"scenarioRunName":"r-term","jobId":"job-a3"}`))
		missing := httptest.NewRecorder()
		h.AgentCancelJob(missing, agentDiscoveryPost(AgentScenarioRunCancelJobPath, viewerToken,
			`{"scenarioRunName":"no-such-run","jobId":"job-a3"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Equal(t, missing.Body.String(), w.Body.String())
	})
}
