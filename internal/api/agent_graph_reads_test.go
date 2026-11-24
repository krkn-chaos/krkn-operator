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

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// TestAgentGraphReadsAuth covers the auth and method gates for the graph run read
// routes.
func TestAgentGraphReadsAuth(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		w := httptest.NewRecorder()
		h.AgentListGraphRuns(w, agentDiscoveryPost(AgentGraphRunsListPath, "", "{}"))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("non-POST method is rejected", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)

		r := agentDiscoveryPost(AgentGraphRunsGetPath, token, "{}")
		r.Method = http.MethodGet
		w := httptest.NewRecorder()
		h.AgentGetGraphRun(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})
}

// TestAgentGraphReadsList covers graph-run list: visibility-filtered lightweight list
// projection (Nodes/Definition/ResiliencyScores cleared, global summary
// preserved) and pagination clamping.
func TestAgentGraphReadsList(t *testing.T) {
	t.Run("lists only visible graph runs in the lightweight projection", func(t *testing.T) {
		g1 := graphFixture("g1", map[string][]string{"krkn-operator": {"cluster-a", "cluster-b"}})
		g1.Status.Summary = krknv1alpha1.GraphRunSummary{TotalNodes: 1, RunningNodes: 1}
		g2 := graphFixture("g2", map[string][]string{"krkn-operator": {"cluster-b"}})
		h := newMCPGraphsTestHandler(t, g1, g2, graphTargetRequest("tr-g1"), graphTargetRequest("tr-g2"))
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentListGraphRuns(w, agentDiscoveryPost(AgentGraphRunsListPath, token, "{}"))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentListGraphRunsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.Total, "g2 (hidden cluster only) must not be listed")
		require.Len(t, resp.GraphRuns, 1)
		gr := resp.GraphRuns[0]
		assert.Equal(t, "g1", gr.Name)
		assert.True(t, gr.PartialView)
		assert.Empty(t, gr.Nodes, "list projection clears node statuses")
		assert.Empty(t, gr.Definition, "list projection clears definitions")
		assert.Empty(t, gr.ResiliencyScores, "list projection clears scores")
		assert.Equal(t, 1, gr.Summary.TotalNodes, "global summary counts are preserved")
		assert.Equal(t, 20, resp.Limit)
		assert.Equal(t, 0, resp.Offset)
		assert.NotContains(t, w.Body.String(), "cluster-b")
	})

	t.Run("pagination is clamped (limit>100 -> 100, offset<0 -> 0)", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentListGraphRuns(w, agentDiscoveryPost(AgentGraphRunsListPath, token,
			`{"limit":500,"offset":-3}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentListGraphRunsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 100, resp.Limit)
		assert.Equal(t, 0, resp.Offset)
	})
}

// TestAgentGraphReadsGet covers graph-run get: the full visibility-filtered projection
// (cleared node messages on partial view, filtered targets/scores, preserved
// global summary) and hidden-vs-missing indistinguishability.
func TestAgentGraphReadsGet(t *testing.T) {
	t.Run("full projection mirrors the partial-view redaction exactly", func(t *testing.T) {
		g1 := graphFixture("g1", map[string][]string{"krkn-operator": {"cluster-a", "cluster-b"}})
		g1.Status.Summary = krknv1alpha1.GraphRunSummary{TotalNodes: 1, RunningNodes: 1}
		h := newMCPGraphsTestHandler(t, g1, graphTargetRequest("tr-g1"))
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetGraphRun(w, agentDiscoveryPost(AgentGraphRunsGetPath, token,
			`{"graphRunName":"g1"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var gr AgentGetGraphRunResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &gr))
		assert.Equal(t, "g1", gr.Name)
		assert.Equal(t, "mcpclient:ci-bot", gr.OwnerID)
		assert.Equal(t, "tr-g1", gr.TargetRequestID)
		assert.True(t, gr.PartialView)
		require.Len(t, gr.Nodes, 1, "node identities and statuses are retained")
		assert.Equal(t, "node-1", gr.Nodes[0].NodeID)
		assert.Empty(t, gr.Nodes[0].Message, "node messages are cleared on partial view")
		require.Len(t, gr.TargetClusters["krkn-operator"], 1)
		assert.Equal(t, "cluster-a", gr.TargetClusters["krkn-operator"][0])
		assert.Equal(t, 1, gr.Summary.TotalNodes, "global summary is preserved, not recomputed")
		require.Len(t, gr.ResiliencyScores, 1)
		assert.Equal(t, "cluster-a", gr.ResiliencyScores[0].ClusterName)

		// No hidden-cluster or env-value leakage.
		assert.NotContains(t, w.Body.String(), "cluster-b")
		assert.NotContains(t, w.Body.String(), "zzz")
		assert.NotContains(t, w.Body.String(), "cluster B exploded")
	})

	t.Run("hidden and missing graph runs are byte-equal not-founds", func(t *testing.T) {
		g2 := graphFixture("g2", map[string][]string{"krkn-operator": {"cluster-b"}})
		h := newMCPGraphsTestHandler(t, g2, graphTargetRequest("tr-g2"))
		token := issueCIBotToken(t, h)

		bodies := make(map[string]string)
		for _, name := range []string{"g2", "no-such-graph"} {
			w := httptest.NewRecorder()
			h.AgentGetGraphRun(w, agentDiscoveryPost(AgentGraphRunsGetPath, token,
				`{"graphRunName":"`+name+`"}`))
			assert.Equal(t, http.StatusNotFound, w.Code, "graph run %s", name)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeNotFound, env.Error.Code)
			bodies[name] = w.Body.String()
		}
		require.Equal(t, bodies["g2"], bodies["no-such-graph"],
			"hidden and missing graph runs must render byte-equal envelopes")
		assert.NotContains(t, bodies["g2"], "g2")
	})
}
