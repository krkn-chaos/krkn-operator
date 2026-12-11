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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// agentScenarioWriteBody is a minimal valid run-scenario request body.
const agentScenarioWriteBody = `{
	"targetRequestId": "tr1",
	"targetClusters": {"krkn-operator": ["cluster-a"]},
	"scenarioName": "scenario-x"
}`

// getScenarioRun fetches a scenario run by name (fails the test if absent).
func getScenarioRun(t *testing.T, c client.Client, name string) *krknv1alpha1.KrknScenarioRun {
	t.Helper()
	run := &krknv1alpha1.KrknScenarioRun{}
	require.NoError(t, c.Get(t.Context(), client.ObjectKey{Name: name, Namespace: "default"}, run))
	return run
}

func TestAgentScenarioWritesRunScenario(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())

		w := httptest.NewRecorder()
		h.AgentRunScenario(w, agentDiscoveryPost(AgentScenarioRunStartPath, "", agentScenarioWriteBody))

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("revoked token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)
		require.NoError(t, h.mcpClientTokens.Revoke(t.Context(), "ci-bot"))

		w := httptest.NewRecorder()
		h.AgentRunScenario(w, agentDiscoveryPost(AgentScenarioRunStartPath, token, agentScenarioWriteBody))

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("non-POST method is 400 invalid_argument", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)

		r := agentDiscoveryPost(AgentScenarioRunStartPath, token, agentScenarioWriteBody)
		r.Method = http.MethodGet
		w := httptest.NewRecorder()
		h.AgentRunScenario(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})

	t.Run("malformed JSON body is 400 invalid_argument", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentRunScenario(w, agentDiscoveryPost(AgentScenarioRunStartPath, token, "{not json"))

		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})

	t.Run("authorized start returns accepted run with pending job placeholders", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)
		before := countScenarioRuns(t, c)

		body := `{
			"targetRequestId": "tr1",
			"targetClusters": {"krkn-operator": ["cluster-a"]},
			"scenarioName": "scenario-x",
			"environment": {"PASSWORD": "s3cr3t"},
			"customRunName": "agent-start-1"
		}`
		w := httptest.NewRecorder()
		h.AgentRunScenario(w, agentDiscoveryPost(AgentScenarioRunStartPath, token, body))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentRunScenarioResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "scenario_run", resp.Kind)
		assert.Equal(t, "agent-start-1", resp.Name)
		require.Len(t, resp.Jobs, 1)
		assert.Equal(t, "cluster-a", resp.Jobs[0].ClusterName)
		assert.True(t, resp.Jobs[0].Success)
		// A start response is acceptance, never successful completion.
		assert.NotEqual(t, "Succeeded", resp.Jobs[0].Status)

		// The run CR exists and carries the env server-side only.
		run := getScenarioRun(t, c, "agent-start-1")
		assert.Equal(t, "s3cr3t", run.Spec.Environment["PASSWORD"])
		assert.Equal(t, countScenarioRuns(t, c), before+1)

		// No credential or env material in the response body.
		assert.NotContains(t, w.Body.String(), "s3cr3t")
		assert.NotContains(t, w.Body.String(), token)
		assert.NotContains(t, strings.ToLower(w.Body.String()), "approvalreference")
	})

	t.Run("start denied without run permission is 403 with zero mutation", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)
		before := countScenarioRuns(t, c)

		body := `{
			"targetRequestId": "tr1",
			"targetClusters": {"krkn-operator": ["cluster-a", "cluster-b"]},
			"scenarioName": "scenario-x"
		}`
		w := httptest.NewRecorder()
		h.AgentRunScenario(w, agentDiscoveryPost(AgentScenarioRunStartPath, token, body))

		assert.Equal(t, http.StatusForbidden, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeForbidden, env.Error.Code)
		assert.Equal(t, before, countScenarioRuns(t, c), "denied write must not create a run")
	})

	t.Run("invalid idempotency key syntax is 400 invalid_argument", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)
		before := countScenarioRuns(t, c)

		for _, key := range []string{"-leading", "trailing-", "has space", strings.Repeat("a", 65)} {
			w := httptest.NewRecorder()
			h.AgentRunScenario(w, agentDiscoveryPost(AgentScenarioRunStartPath, token,
				`{"targetRequestId":"tr1","targetClusters":{"krkn-operator":["cluster-a"]},"scenarioName":"scenario-x","idempotencyKey":"`+key+`"}`))

			assert.Equal(t, http.StatusBadRequest, w.Code, "key %q", key)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeInvalidArgument, env.Error.Code, "key %q", key)
		}
		assert.Equal(t, before, countScenarioRuns(t, c), "no run may be created from invalid keys")
	})

	t.Run("valid idempotency key deduplicates on retry", func(t *testing.T) {
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)
		before := countScenarioRuns(t, c)

		body := `{
			"targetRequestId": "tr1",
			"targetClusters": {"krkn-operator": ["cluster-a"]},
			"scenarioName": "scenario-x",
			"idempotencyKey": "agent-idem-1"
		}`
		first := httptest.NewRecorder()
		h.AgentRunScenario(first, agentDiscoveryPost(AgentScenarioRunStartPath, token, body))
		require.Equal(t, http.StatusOK, first.Code, "body: %s", first.Body.String())

		second := httptest.NewRecorder()
		h.AgentRunScenario(second, agentDiscoveryPost(AgentScenarioRunStartPath, token, body))
		require.Equal(t, http.StatusOK, second.Code, "body: %s", second.Body.String())

		var respFirst, respSecond AgentRunScenarioResponse
		require.NoError(t, json.Unmarshal(first.Body.Bytes(), &respFirst))
		require.NoError(t, json.Unmarshal(second.Body.Bytes(), &respSecond))
		assert.Equal(t, respFirst.Name, respSecond.Name, "retry with the same key must return the existing run")
		assert.Equal(t, before+1, countScenarioRuns(t, c), "retry must not create a duplicate run")
	})
}

func TestAgentScenarioWritesReplayScenarioRun(t *testing.T) {
	t.Run("replay of a visible run creates a new accepted run without leaking env", func(t *testing.T) {
		// r1a is visible to ci-bot and targets only cluster-a, where the
		// mcpClient holds run permission (the fixture r1 spans cluster-b, whose
		// run check replay legitimately revalidates and denies).
		runA := &krknv1alpha1.KrknScenarioRun{
			ObjectMeta: metav1.ObjectMeta{Name: "r1a", Namespace: "default"},
			Spec: krknv1alpha1.KrknScenarioRunSpec{
				TargetRequestID: "tr1",
				TargetClusters:  map[string][]string{"krkn-operator": {"cluster-a"}},
				Scenario:        krknv1alpha1.ScenarioReference{Name: "scenario-x", Private: &[]bool{false}[0]},
				Environment:     map[string]string{"PASSWORD": "s3cr3t"},
			},
			Status: krknv1alpha1.KrknScenarioRunStatus{
				ClusterJobs: []krknv1alpha1.ClusterJobStatus{
					{ClusterName: "cluster-a", ClusterAPIURL: urlA, JobID: "job-r1a", Phase: "Succeeded"},
				},
			},
		}
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), runA)
		token := issueCIBotToken(t, h)
		before := countScenarioRuns(t, c)

		w := httptest.NewRecorder()
		h.AgentReplayScenarioRun(w, agentDiscoveryPost(AgentScenarioRunReplayPath, token,
			`{"scenarioRunName":"r1a"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentReplayScenarioRunResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "scenario_run", resp.Kind)
		assert.NotEqual(t, "r1", resp.Name)
		assert.Equal(t, before+1, countScenarioRuns(t, c))

		// Stored env is reconstructed server-side, never echoed back.
		assert.NotContains(t, w.Body.String(), "s3cr3t")
		assert.NotContains(t, w.Body.String(), token)
	})

	t.Run("hidden run is an indistinguishable 404", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, targetRequestTR1())
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentReplayScenarioRun(w, agentDiscoveryPost(AgentScenarioRunReplayPath, token,
			`{"scenarioRunName":"r2"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeNotFound, env.Error.Code)
		// Byte-equality with the missing-run envelope: no existence oracle.
		missing := httptest.NewRecorder()
		h.AgentReplayScenarioRun(missing, agentDiscoveryPost(AgentScenarioRunReplayPath, token,
			`{"scenarioRunName":"no-such-run"}`))
		assert.Equal(t, http.StatusNotFound, missing.Code)
		assert.Equal(t, missing.Body.String(), w.Body.String())
		assert.NotContains(t, w.Body.String(), "r2")
	})

	t.Run("stale target request is 400 pointing at discovery", func(t *testing.T) {
		// r1 exists but its target request does not.
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentReplayScenarioRun(w, agentDiscoveryPost(AgentScenarioRunReplayPath, token,
			`{"scenarioRunName":"r1"}`))

		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})
}

// TestAgentScenarioWritesTargetRequestIDValidation proves an unknown
// targetRequestId is a 404 not_found (it used to render 500 internal) and a
// malformed one is a 400 invalid_argument, with no run created either way.
func TestAgentScenarioWritesTargetRequestIDValidation(t *testing.T) {
	cases := []struct {
		name       string
		id         string
		wantStatus int
		wantCode   AgentErrorCode
	}{
		{name: "unknown targetRequestId", id: "no-such-request", wantStatus: http.StatusNotFound, wantCode: CodeNotFound},
		{name: "malformed targetRequestId", id: "../tr 1", wantStatus: http.StatusBadRequest, wantCode: CodeInvalidArgument},
		{name: "uppercase targetRequestId", id: "TR_1", wantStatus: http.StatusBadRequest, wantCode: CodeInvalidArgument},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
			token := issueCIBotToken(t, h)
			before := countScenarioRuns(t, c)

			w := httptest.NewRecorder()
			h.AgentRunScenario(w, agentDiscoveryPost(AgentScenarioRunStartPath, token,
				`{"targetRequestId":"`+tc.id+`","targetClusters":{"krkn-operator":["cluster-a"]},"scenarioName":"scenario-x"}`))

			require.Equal(t, tc.wantStatus, w.Code, "body: %s", w.Body.String())
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, tc.wantCode, env.Error.Code)
			assert.NotContains(t, w.Body.String(), "internal", "no internal detail may leak")
			assert.Equal(t, before, countScenarioRuns(t, c), "a rejected start must create nothing")
		})
	}
}
