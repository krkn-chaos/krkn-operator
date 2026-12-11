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
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// TestAgentRunDetailAuth covers the auth gate for the run detail routes.
func TestAgentRunDetailAuth(t *testing.T) {
	h, _, _ := newMCPRunsTestHandler(t)

	cases := []struct {
		name   string
		path   string
		body   string
		invoke func(w http.ResponseWriter, body string)
	}{
		{
			name: "job logs without token is 401",
			path: AgentScenarioRunJobLogsPath,
			body: `{"scenarioRunName":"r1","jobId":"j"}`,
			invoke: func(w http.ResponseWriter, body string) {
				h.AgentGetJobLogs(w, agentDiscoveryPost(AgentScenarioRunJobLogsPath, "", body))
			},
		},
		{
			name: "run config without token is 401",
			path: AgentScenarioRunConfigPath,
			body: `{"scenarioRunName":"r1"}`,
			invoke: func(w http.ResponseWriter, body string) {
				h.AgentGetScenarioRunConfig(w, agentDiscoveryPost(AgentScenarioRunConfigPath, "", body))
			},
		},
		{
			name: "report status without token is 401",
			path: AgentScenarioRunReportStatusPath,
			body: `{"scenarioRunName":"r1"}`,
			invoke: func(w http.ResponseWriter, body string) {
				h.AgentGetReportStatus(w, agentDiscoveryPost(AgentScenarioRunReportStatusPath, "", body))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.invoke(w, tc.body)
			assert.Equal(t, http.StatusUnauthorized, w.Code, "path %s", tc.path)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeUnauthenticated, env.Error.Code)
		})
	}
}

// TestAgentRunDetailJobLogs covers job-logs: pass-through of the bounded,
// authorized log excerpt and hidden/missing/invalid-argument handling.
func TestAgentRunDetailJobLogs(t *testing.T) {
	t.Run("happy path passes the bounded excerpt through unchanged", func(t *testing.T) {
		h, _, clientset := newMCPRunsTestHandler(t)
		clientset.PrependReactor("get", "pods/log", func(action k8stesting.Action) (bool, runtime.Object, error) {
			return true, &runtime.Unknown{Raw: []byte("raw-pod-log-line\n")}, nil
		})
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetJobLogs(w, agentDiscoveryPost(AgentScenarioRunJobLogsPath, token,
			`{"scenarioRunName":"r1","jobId":"`+jobAFixture+`","tailLines":50}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentGetJobLogsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, jobAFixture, resp.JobID)
		assert.Equal(t, "pod-a", resp.PodName)
		assert.False(t, resp.Truncated)
		assert.Equal(t, "raw-pod-log-line\n", resp.Logs,
			"logs are passed through per contract; no invented redaction in the facade")
	})

	t.Run("hidden job is an indistinguishable not-found", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetJobLogs(w, agentDiscoveryPost(AgentScenarioRunJobLogsPath, token,
			`{"scenarioRunName":"r1","jobId":"job-b"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, AgentHiddenNotFound(), env)
		assert.NotContains(t, w.Body.String(), "job-b")
	})

	t.Run("negative tail lines are rejected as invalid argument", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetJobLogs(w, agentDiscoveryPost(AgentScenarioRunJobLogsPath, token,
			`{"scenarioRunName":"r1","jobId":"`+jobAFixture+`","tailLines":-1}`))

		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})
}

// TestAgentRunDetailConfig covers scenario-run config: environment keys and file references
// only (never values or contents), run-permission requirement and
// hidden-not-found parity.
func TestAgentRunDetailConfig(t *testing.T) {
	objs := []runtime.Object{
		targetRequestTR1(),
		runnableScenarioRun("r-run", "cred-ops"),
		restrictedCloudCredential("cred-ops"),
	}

	t.Run("happy path returns keys and references, never values", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t, objs...)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetScenarioRunConfig(w, agentDiscoveryPost(AgentScenarioRunConfigPath, token,
			`{"scenarioRunName":"r-run"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentGetScenarioRunConfigResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "r-run", resp.Name)
		assert.Equal(t, "tr1", resp.TargetRequestID)
		assert.Equal(t, []string{"PASSWORD"}, resp.EnvKeys, "environment keys only")
		assert.Equal(t, "scenario-x", resp.Scenario.Name)
		assert.Empty(t, resp.CloudCredentialRef, "inaccessible credential reference must be dropped")
		assert.NotContains(t, w.Body.String(), "hunter2")
	})

	t.Run("view-only mcpClient gets a generic forbidden", func(t *testing.T) {
		all := append(append([]runtime.Object{}, objs...), viewOnlyFixtures()...)
		h, _, _ := newMCPRunsTestHandler(t, all...)
		issued, err := h.mcpClientTokens.Issue(t.Context(), "view-bot")
		require.NoError(t, err)

		w := httptest.NewRecorder()
		h.AgentGetScenarioRunConfig(w, agentDiscoveryPost(AgentScenarioRunConfigPath, issued.Token,
			`{"scenarioRunName":"r-run"}`))

		assert.Equal(t, http.StatusForbidden, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeForbidden, env.Error.Code)
		assert.NotContains(t, w.Body.String(), urlA)
		assert.NotContains(t, w.Body.String(), urlB)
	})

	t.Run("hidden run is an indistinguishable not-found", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetScenarioRunConfig(w, agentDiscoveryPost(AgentScenarioRunConfigPath, token,
			`{"scenarioRunName":"r2"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, AgentHiddenNotFound(), env)
	})
}

// TestAgentRunDetailReportStatus covers report-status: status flags without the report
// Location.
func TestAgentRunDetailReportStatus(t *testing.T) {
	t.Run("happy path exposes flags but never the report location", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetReportStatus(w, agentDiscoveryPost(AgentScenarioRunReportStatusPath, token,
			`{"scenarioRunName":"r1"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentGetReportStatusResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "r1", resp.ScenarioRunName)
		assert.True(t, resp.Generated)
		assert.NotContains(t, w.Body.String(), "krkn-report-r1", "report Location must not leak")
	})

	t.Run("hidden run is an indistinguishable not-found", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetReportStatus(w, agentDiscoveryPost(AgentScenarioRunReportStatusPath, token,
			`{"scenarioRunName":"r2"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Equal(t, AgentHiddenNotFound(), decodeAgentEnvelope(t, w))
	})
}

// TestAgentRunDetailConfigConverterMirrorsFields guards the field-for-field
// mirror of the scenario-run config converter, including nested scenario reference and file
// references.
func TestAgentRunDetailConfigConverterMirrorsFields(t *testing.T) {
	private := true
	now := mcpserver.ScenarioRunConfigOutput{
		Name:                   "run",
		TargetRequestID:        "tr",
		TargetClusters:         map[string][]string{"prov": {"c1", "c2"}},
		Scenario:               mcpserver.ScenarioRefOutput{Name: "s", RegistryName: "reg", Private: &private},
		EnvKeys:                []string{"A", "B"},
		Files:                  []mcpserver.FileRefOutput{{Name: "f", MountPath: "/tmp/f", FileID: "uuid"}},
		CloudCredentialRef:     "cred",
		MaxRetries:             3,
		RetryBackoff:           "exponential",
		RetryDelay:             "10s",
		KubeconfigPath:         "/kc",
		CustomRunName:          "custom",
		ResiliencyScoreEnabled: true,
		PartialView:            true,
	}

	got := agentScenarioRunConfigOutputFrom(now)
	assert.Equal(t, now.Name, got.Name)
	assert.Equal(t, now.TargetRequestID, got.TargetRequestID)
	assert.Equal(t, now.TargetClusters, got.TargetClusters, "target cluster map preserved")
	assert.Equal(t, "s", got.Scenario.Name)
	assert.Equal(t, "reg", got.Scenario.RegistryName)
	assert.NotNil(t, got.Scenario.Private)
	assert.True(t, *got.Scenario.Private)
	assert.Equal(t, now.EnvKeys, got.EnvKeys)
	require.Len(t, got.Files, 1)
	assert.Equal(t, "uuid", got.Files[0].FileID)
	assert.Equal(t, now.CloudCredentialRef, got.CloudCredentialRef)
	assert.Equal(t, now.MaxRetries, got.MaxRetries)
	assert.Equal(t, now.RetryBackoff, got.RetryBackoff)
	assert.Equal(t, now.RetryDelay, got.RetryDelay)
	assert.Equal(t, now.KubeconfigPath, got.KubeconfigPath)
	assert.Equal(t, now.CustomRunName, got.CustomRunName)
	assert.True(t, got.ResiliencyScoreEnabled)
	assert.True(t, got.PartialView)
}
