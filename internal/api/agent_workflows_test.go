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
)

// TestAgentWorkflowsAuth covers the auth and method gates for the workflow read
// routes.
func TestAgentWorkflowsAuth(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		w := httptest.NewRecorder()
		h.AgentListWorkflows(w, agentDiscoveryPost(AgentWorkflowsListPath, "", "{}"))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("non-POST method is rejected", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)

		r := agentDiscoveryPost(AgentWorkflowGetPath, token, "{}")
		r.Method = http.MethodGet
		w := httptest.NewRecorder()
		h.AgentGetWorkflow(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})
}

// TestAgentWorkflowsList covers workflow list: only accessible workflows are listed,
// with summary fields only (never node configuration).
func TestAgentWorkflowsList(t *testing.T) {
	public := workflowConfigMap("wf-public", nil, true)
	sre := workflowConfigMap("wf-sre", []string{"sre"}, false)
	ops := workflowConfigMap("wf-ops", []string{"ops"}, false)
	h := newMCPGraphsTestHandler(t, public, sre, ops)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentListWorkflows(w, agentDiscoveryPost(AgentWorkflowsListPath, token, "{}"))

	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentListWorkflowsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	ids := make(map[string]bool, len(resp.Workflows))
	for _, wf := range resp.Workflows {
		ids[wf.WorkflowID] = true
		assert.NotZero(t, wf.NodeCount)
	}
	assert.True(t, ids["wf-public"], "available-to-all workflow must be listed")
	assert.True(t, ids["wf-sre"], "sre-scoped workflow must be listed for the sre mcpClient")
	assert.False(t, ids["wf-ops"], "ops-scoped workflow must not leak to the sre mcpClient")
}

// TestAgentWorkflowsGet covers workflow get: redacted node definitions (env keys and
// volume references only) and hidden-vs-missing indistinguishability.
func TestAgentWorkflowsGet(t *testing.T) {
	t.Run("happy path redacts env values and studio layout", func(t *testing.T) {
		wf := workflowConfigMap("wf-sre", []string{"sre"}, false)
		h := newMCPGraphsTestHandler(t, wf)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetWorkflow(w, agentDiscoveryPost(AgentWorkflowGetPath, token,
			`{"workflowId":"wf-sre"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentGetWorkflowResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "wf-sre", resp.WorkflowID)
		require.Len(t, resp.Nodes, 1)
		assert.Equal(t, []string{"API_KEY"}, resp.Nodes[0].EnvKeys,
			"environment keys only, never values")
		assert.NotContains(t, w.Body.String(), "zzz")
		assert.NotContains(t, w.Body.String(), "studioLayout")
		assert.NotContains(t, w.Body.String(), "positions")
	})

	t.Run("inaccessible and missing workflows are byte-equal not-founds", func(t *testing.T) {
		wf := workflowConfigMap("wf-ops", []string{"ops"}, false)
		h := newMCPGraphsTestHandler(t, wf)
		token := issueCIBotToken(t, h)

		bodies := make(map[string]string)
		for _, id := range []string{"wf-ops", "no-such-workflow"} {
			w := httptest.NewRecorder()
			h.AgentGetWorkflow(w, agentDiscoveryPost(AgentWorkflowGetPath, token,
				`{"workflowId":"`+id+`"}`))
			assert.Equal(t, http.StatusNotFound, w.Code, "workflow %s", id)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeNotFound, env.Error.Code)
			bodies[id] = w.Body.String()
		}
		require.Equal(t, bodies["wf-ops"], bodies["no-such-workflow"],
			"inaccessible and missing workflows must render byte-equal envelopes")
		assert.NotContains(t, bodies["wf-ops"], "wf-ops")
	})
}
