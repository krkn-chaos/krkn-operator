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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"sigs.k8s.io/controller-runtime/pkg/client"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// agentRunWorkflowBody starts wf-sre on cluster A.
const agentRunWorkflowBody = `{
	"workflowId": "wf-sre",
	"targetRequestId": "tr1",
	"targetClusters": {"krkn-operator": ["cluster-a"]}
}`

// agentGraphOtherOwner is the non-ci-bot owner used in visibility fixtures.
const agentGraphOtherOwner = "alice@x.io"

// getGraphRun fetches a graph run by name (fails the test if absent).
func getGraphRun(t *testing.T, c client.Client, name string) *krknv1alpha1.KrknGraphRun {
	t.Helper()
	run := &krknv1alpha1.KrknGraphRun{}
	require.NoError(t, c.Get(t.Context(), client.ObjectKey{Name: name, Namespace: "default"}, run))
	return run
}

func TestAgentGraphWritesRunWorkflow(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1(), workflowConfigMap("wf-sre", []string{"sre"}, false))

		w := httptest.NewRecorder()
		h.AgentRunWorkflow(w, agentDiscoveryPost(AgentGraphRunStartWorkflowPath, "", agentRunWorkflowBody))

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("authorized start creates a mcpClient-owned graph run", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), workflowConfigMap("wf-sre", []string{"sre"}, false))
		token := issueCIBotToken(t, h)
		before := countGraphRuns(t, c)

		w := httptest.NewRecorder()
		h.AgentRunWorkflow(w, agentDiscoveryPost(AgentGraphRunStartWorkflowPath, token, agentRunWorkflowBody))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentRunWorkflowResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "graph_run", resp.Kind)
		assert.NotEmpty(t, resp.Name)

		created := getGraphRun(t, c, resp.Name)
		assert.Equal(t, "mcpclient:ci-bot", created.Spec.OwnerUserID)
		assert.Equal(t, before+1, countGraphRuns(t, c))

		// Start is acceptance, never completion; no secrets in the body.
		for _, job := range resp.Jobs {
			assert.NotEqual(t, "Succeeded", job.Status)
		}
		assert.NotContains(t, w.Body.String(), token)
		assert.NotContains(t, w.Body.String(), "zzz")
		assert.NotContains(t, strings.ToLower(w.Body.String()), "approvalreference")
	})

	t.Run("start denied without run on every target is 403 with zero mutation", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), workflowConfigMap("wf-sre", []string{"sre"}, false))
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentRunWorkflow(w, agentDiscoveryPost(AgentGraphRunStartWorkflowPath, token, `{
			"workflowId": "wf-sre",
			"targetRequestId": "tr1",
			"targetClusters": {"krkn-operator": ["cluster-a", "cluster-b"]}
		}`))

		assert.Equal(t, http.StatusForbidden, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeForbidden, env.Error.Code)
		assert.Equal(t, 0, countGraphRuns(t, c), "denied write must not create a graph run")
	})

	t.Run("inaccessible workflow is an indistinguishable 404", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1(), workflowConfigMap("wf-ops", []string{"ops"}, false))
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentRunWorkflow(w, agentDiscoveryPost(AgentGraphRunStartWorkflowPath, token, `{
			"workflowId": "wf-ops",
			"targetRequestId": "tr1",
			"targetClusters": {"krkn-operator": ["cluster-a"]}
		}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeNotFound, env.Error.Code)
		assert.NotContains(t, w.Body.String(), "wf-ops")
	})

	t.Run("scoring enabled without baseline is 400 with zero mutation", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), workflowConfigMap("wf-sre", []string{"sre"}, false))
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentRunWorkflow(w, agentDiscoveryPost(AgentGraphRunStartWorkflowPath, token, `{
			"workflowId": "wf-sre",
			"targetRequestId": "tr1",
			"targetClusters": {"krkn-operator": ["cluster-a"]},
			"resiliencyScoreEnabled": true
		}`))

		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
		assert.Equal(t, 0, countGraphRuns(t, c))
	})

	t.Run("invalid idempotency key syntax is 400 invalid_argument", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), workflowConfigMap("wf-sre", []string{"sre"}, false))
		token := issueCIBotToken(t, h)

		for _, key := range []string{"-leading", "trailing-", "has space", strings.Repeat("a", 65)} {
			w := httptest.NewRecorder()
			h.AgentRunWorkflow(w, agentDiscoveryPost(AgentGraphRunStartWorkflowPath, token, `{
				"workflowId": "wf-sre",
				"targetRequestId": "tr1",
				"targetClusters": {"krkn-operator": ["cluster-a"]},
				"idempotencyKey": "`+key+`"
			}`))

			assert.Equal(t, http.StatusBadRequest, w.Code, "key %q", key)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeInvalidArgument, env.Error.Code, "key %q", key)
		}
		assert.Equal(t, 0, countGraphRuns(t, c))
	})

	t.Run("valid idempotency key deduplicates on retry", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), workflowConfigMap("wf-sre", []string{"sre"}, false))
		token := issueCIBotToken(t, h)

		body := `{
			"workflowId": "wf-sre",
			"targetRequestId": "tr1",
			"targetClusters": {"krkn-operator": ["cluster-a"]},
			"idempotencyKey": "agent-wf-idem-1"
		}`
		first := httptest.NewRecorder()
		h.AgentRunWorkflow(first, agentDiscoveryPost(AgentGraphRunStartWorkflowPath, token, body))
		require.Equal(t, http.StatusOK, first.Code, "body: %s", first.Body.String())

		second := httptest.NewRecorder()
		h.AgentRunWorkflow(second, agentDiscoveryPost(AgentGraphRunStartWorkflowPath, token, body))
		require.Equal(t, http.StatusOK, second.Code, "body: %s", second.Body.String())

		var respFirst, respSecond AgentRunWorkflowResponse
		require.NoError(t, json.Unmarshal(first.Body.Bytes(), &respFirst))
		require.NoError(t, json.Unmarshal(second.Body.Bytes(), &respSecond))
		assert.Equal(t, respFirst.Name, respSecond.Name)
		assert.Equal(t, 1, countGraphRuns(t, c), "retry must not create a duplicate graph run")
	})
}

func TestAgentGraphWritesReplayGraphRun(t *testing.T) {
	t.Run("replay of a visible graph creates a new accepted run without leaking env", func(t *testing.T) {
		g1 := graphFixture("g1", map[string][]string{"krkn-operator": {"cluster-a"}})
		g1.Spec.TargetRequestID = graphTR1ID
		h, c, _ := newMCPRunsTestHandler(t, g1, targetRequestTR1())
		token := issueCIBotToken(t, h)
		before := countGraphRuns(t, c)

		w := httptest.NewRecorder()
		h.AgentReplayGraphRun(w, agentDiscoveryPost(AgentGraphRunReplayPath, token,
			`{"graphRunName":"g1"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentReplayGraphRunResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "graph_run", resp.Kind)
		assert.NotEqual(t, "g1", resp.Name)
		assert.Equal(t, before+1, countGraphRuns(t, c))

		// The server-side reconstruction preserves node env without echoing it.
		created := getGraphRun(t, c, resp.Name)
		assert.Len(t, created.Spec.Graph, 1)
		assert.NotContains(t, w.Body.String(), "zzz")
		assert.NotContains(t, w.Body.String(), token)
	})

	t.Run("stale target request is 400 pointing at discovery", func(t *testing.T) {
		g1 := graphFixture("g1", map[string][]string{"krkn-operator": {"cluster-a"}})
		h, _, _ := newMCPRunsTestHandler(t, g1) // no TR
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentReplayGraphRun(w, agentDiscoveryPost(AgentGraphRunReplayPath, token,
			`{"graphRunName":"g1"}`))

		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})

	t.Run("hidden graph is an indistinguishable 404", func(t *testing.T) {
		g2 := graphFixture("g2", map[string][]string{"krkn-operator": {"cluster-b"}})
		g2.Spec.TargetRequestID = graphTR1ID
		h, _, _ := newMCPRunsTestHandler(t, g2, targetRequestTR1())
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentReplayGraphRun(w, agentDiscoveryPost(AgentGraphRunReplayPath, token,
			`{"graphRunName":"g2"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		missing := httptest.NewRecorder()
		h.AgentReplayGraphRun(missing, agentDiscoveryPost(AgentGraphRunReplayPath, token,
			`{"graphRunName":"no-such-graph"}`))
		assert.Equal(t, http.StatusNotFound, missing.Code)
		assert.Equal(t, missing.Body.String(), w.Body.String())
	})
}

func TestAgentGraphWritesDeleteGraphRun(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())

		w := httptest.NewRecorder()
		h.AgentDeleteGraphRun(w, agentDiscoveryPost(AgentGraphRunDeletePath, "",
			`{"graphRunName":"g1"}`))

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("owner with cancel on every target deletes the graph run", func(t *testing.T) {
		g1 := graphFixture("g1", map[string][]string{"krkn-operator": {"cluster-a"}})
		g1.Spec.TargetRequestID = graphTR1ID
		h, _, _ := newMCPRunsTestHandler(t, g1, targetRequestTR1())
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentDeleteGraphRun(w, agentDiscoveryPost(AgentGraphRunDeletePath, token,
			`{"graphRunName":"g1"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentDeleteGraphRunResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.NotEmpty(t, resp.Message)

		err := h.client.Get(t.Context(), client.ObjectKey{Name: "g1", Namespace: "default"}, &krknv1alpha1.KrknGraphRun{})
		assert.Error(t, err, "g1 must be gone after delete")
		assert.NotContains(t, w.Body.String(), token)
	})

	t.Run("visible non-owned graph is 403 with zero mutation", func(t *testing.T) {
		g1 := graphFixture("g1", map[string][]string{"krkn-operator": {"cluster-a"}})
		g1.Spec.TargetRequestID = graphTR1ID
		g1.Spec.OwnerUserID = agentGraphOtherOwner
		h, _, _ := newMCPRunsTestHandler(t, g1, targetRequestTR1())
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentDeleteGraphRun(w, agentDiscoveryPost(AgentGraphRunDeletePath, token,
			`{"graphRunName":"g1"}`))

		assert.Equal(t, http.StatusForbidden, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeForbidden, env.Error.Code)
		// Zero mutation: the graph run is untouched.
		assert.NotNil(t, getGraphRun(t, h.client, "g1"))
	})

	t.Run("hidden graph is 404 byte-equal to a missing graph, unlike non-owner 403", func(t *testing.T) {
		// g2 targets only cluster B (invisible to ci-bot) and is owned by
		// someone else: hidden, so 404 — not the non-owner 403.
		g2 := graphFixture("g2", map[string][]string{"krkn-operator": {"cluster-b"}})
		g2.Spec.TargetRequestID = graphTR1ID
		g2.Spec.OwnerUserID = agentGraphOtherOwner
		h, _, _ := newMCPRunsTestHandler(t, g2, targetRequestTR1())
		token := issueCIBotToken(t, h)

		hidden := httptest.NewRecorder()
		h.AgentDeleteGraphRun(hidden, agentDiscoveryPost(AgentGraphRunDeletePath, token,
			`{"graphRunName":"g2"}`))
		missing := httptest.NewRecorder()
		h.AgentDeleteGraphRun(missing, agentDiscoveryPost(AgentGraphRunDeletePath, token,
			`{"graphRunName":"no-such-graph"}`))

		assert.Equal(t, http.StatusNotFound, hidden.Code)
		assert.Equal(t, http.StatusNotFound, missing.Code)
		assert.Equal(t, missing.Body.String(), hidden.Body.String(),
			"hidden and missing graph runs must be byte-identical")
		assert.NotContains(t, hidden.Body.String(), "g2")
		assert.NotContains(t, hidden.Body.String(), "mcpClients can only delete")

		// Zero mutation: the hidden graph run is untouched.
		assert.NotNil(t, getGraphRun(t, h.client, "g2"))
	})
}

// TestAgentWriteRoutesRegistered asserts all seven write facade routes are
// wired on the server mux and reachable end-to-end (auth still enforced).
func TestAgentWriteRoutesRegistered(t *testing.T) {
	srv := newMCPServerTest(t)

	paths := []string{
		AgentScenarioRunStartPath,
		AgentScenarioRunReplayPath,
		AgentScenarioRunCancelJobPath,
		AgentScenarioRunDeletePath,
		AgentGraphRunStartWorkflowPath,
		AgentGraphRunReplayPath,
		AgentGraphRunDeletePath,
	}
	for _, path := range paths {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
		w := httptest.NewRecorder()
		srv.HTTPHandler().ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code, "path %s", path)
		var env AgentErrorEnvelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), "path %s body: %s", path, w.Body.String())
		assert.Equal(t, CodeUnauthenticated, env.Error.Code, "path %s", path)
	}
}
