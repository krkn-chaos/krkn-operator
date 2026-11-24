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
)

// TestAgentScenarioReadsAuth covers the shared auth and method gates for the
// scenario run read routes.
func TestAgentScenarioReadsAuth(t *testing.T) {
	routes := []string{AgentScenarioRunsListPath, AgentScenarioRunsGetPath}

	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		for _, path := range routes {
			w := httptest.NewRecorder()
			h.AgentListScenarioRuns(w, agentDiscoveryPost(path, "", "{}"))
			h.AgentGetScenarioRun(w, agentDiscoveryPost(path, "", "{}"))
			assert.Equal(t, http.StatusUnauthorized, w.Code, "path %s", path)
		}
	})

	t.Run("non-POST method is rejected", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		r := agentDiscoveryPost(AgentScenarioRunsListPath, token, "{}")
		r.Method = http.MethodGet
		w := httptest.NewRecorder()
		h.AgentListScenarioRuns(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})
}

// TestAgentScenarioReadsList covers scenario-run list: visible-only listing, the list
// projection (jobs omitted) and pagination clamping.
func TestAgentScenarioReadsList(t *testing.T) {
	t.Run("lists only visible runs without jobs, newest first", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentListScenarioRuns(w, agentDiscoveryPost(AgentScenarioRunsListPath, token, "{}"))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentListScenarioRunsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.Total, "r2 (hidden cluster only) must not be listed")
		require.Len(t, resp.Runs, 1)
		run := resp.Runs[0]
		assert.Equal(t, "r1", run.Name)
		assert.True(t, run.PartialView)
		assert.Empty(t, run.Jobs, "list projection must omit jobs")
		assert.Equal(t, 20, resp.Limit, "default limit")
		assert.Equal(t, 0, resp.Offset)
	})

	t.Run("pagination is clamped (limit>100 -> 100, offset<0 -> 0)", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentListScenarioRuns(w, agentDiscoveryPost(AgentScenarioRunsListPath, token,
			`{"limit":500,"offset":-7}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentListScenarioRunsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 100, resp.Limit)
		assert.Equal(t, 0, resp.Offset)
	})
}

// TestAgentScenarioReadsGet covers scenario-run get: full projection with filtered jobs,
// targets and scores, and hidden-vs-missing indistinguishability.
func TestAgentScenarioReadsGet(t *testing.T) {
	t.Run("full projection preserves maps and nested fields without leaking hidden clusters", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetScenarioRun(w, agentDiscoveryPost(AgentScenarioRunsGetPath, token,
			`{"scenarioRunName":"r1"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var run AgentGetScenarioRunResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &run))
		assert.Equal(t, "r1", run.Name)
		assert.Equal(t, "scenario-x", run.ScenarioName)
		assert.Equal(t, "mcpclient:ci-bot", run.OwnerID)
		assert.True(t, run.PartialView)
		assert.Equal(t, 1, run.VisibleJobs)
		require.Len(t, run.Jobs, 1, "only the job on the visible cluster is included")
		assert.Equal(t, jobAFixture, run.Jobs[0].JobID)
		assert.Equal(t, "cluster-a", run.Jobs[0].ClusterName)
		assert.Nil(t, run.ResiliencyScore, "aggregate score must be omitted on partial view")
		require.Len(t, run.ResiliencyScores, 1)
		assert.Equal(t, "cluster-a", run.ResiliencyScores[0].ClusterName)
		require.Len(t, run.TargetClusters["krkn-operator"], 1)
		assert.Equal(t, "cluster-a", run.TargetClusters["krkn-operator"][0])

		// No hidden-cluster leakage of any kind.
		assert.NotContains(t, w.Body.String(), "cluster-b")
		assert.NotContains(t, w.Body.String(), "job-b")
	})

	t.Run("hidden and missing runs are byte-equal not-founds", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		bodies := make(map[string]string)
		for _, name := range []string{"r2", "no-such-run"} {
			w := httptest.NewRecorder()
			h.AgentGetScenarioRun(w, agentDiscoveryPost(AgentScenarioRunsGetPath, token,
				`{"scenarioRunName":"`+name+`"}`))
			assert.Equal(t, http.StatusNotFound, w.Code, "run %s", name)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeNotFound, env.Error.Code)
			bodies[name] = w.Body.String()
		}
		require.Equal(t, bodies["r2"], bodies["no-such-run"],
			"hidden and missing runs must render byte-equal envelopes")
		assert.NotContains(t, bodies["r2"], "r2")
		assert.NotContains(t, bodies["no-such-run"], "no-such-run")
	})
}

// TestAgentReadRoutesRegistered asserts all facade read routes are wired
// on the server mux and enforce authentication end-to-end.
func TestAgentReadRoutesRegistered(t *testing.T) {
	srv := newMCPServerTest(t)

	paths := []string{
		AgentScenarioRunsListPath,
		AgentScenarioRunsGetPath,
		AgentScenarioRunJobLogsPath,
		AgentScenarioRunConfigPath,
		AgentScenarioRunReportStatusPath,
		AgentScenariosListPath,
		AgentScenarioDetailPath,
		AgentResourcesAvailablePath,
		AgentGraphRunsListPath,
		AgentGraphRunsGetPath,
		AgentWorkflowsListPath,
		AgentWorkflowGetPath,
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
