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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/elasticsearch"
)

// agentESConfigSecret builds an Elasticsearch config Secret fixture without
// credential data (the ES client refuses credentials over the plaintext
// httptest servers used for queries).
func agentESConfigSecret(name string, groups []string, availableToAll bool, host string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "default",
			Labels:    elasticsearch.BuildLabels(groups, availableToAll),
			Annotations: elasticsearch.BuildAnnotations(host, 9200,
				"krkn-telemetry", "", "krkn-alerts", "admin@test.local"),
		},
	}
}

// agentActiveRunFixture builds a scenario run with one job in the given phase.
func agentActiveRunFixture(name, clusterName, apiURL, phase string) *krknv1alpha1.KrknScenarioRun {
	return &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			Namespace:         "default",
			CreationTimestamp: metav1.NewTime(time.Now().UTC().Add(-time.Hour)),
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID: "tr-" + name,
			TargetClusters:  map[string][]string{"krkn-operator": {clusterName}},
			Scenario:        krknv1alpha1.ScenarioReference{Name: "scenario-x"},
			OwnerUserID:     "mcpclient:ci-bot",
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase: "Running",
			ClusterJobs: []krknv1alpha1.ClusterJobStatus{
				{ProviderName: "krkn-operator", ClusterName: clusterName, ClusterAPIURL: apiURL, JobID: "job-" + name, Phase: phase, PodName: "pod-" + name},
			},
		},
	}
}

// TestAgentElasticsearchAuth covers the auth and method gates for the elasticsearch
// routes.
func TestAgentElasticsearchAuth(t *testing.T) {
	routes := []struct {
		name string
		path string
		call func(h *Handler, w http.ResponseWriter, r *http.Request)
	}{
		{"configsList", AgentElasticsearchConfigsListPath, (*Handler).AgentListElasticsearchConfigs},
		{"query", AgentElasticsearchQueryPath, (*Handler).AgentQueryElasticsearch},
		{"activeRuns", AgentActiveRunsPath, (*Handler).AgentGetActiveRuns},
	}
	for _, tc := range routes {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
				h := newMCPGraphsTestHandler(t)
				w := httptest.NewRecorder()
				tc.call(h, w, agentDiscoveryPost(tc.path, "", "{}"))
				assert.Equal(t, http.StatusUnauthorized, w.Code)
				env := decodeAgentEnvelope(t, w)
				assert.Equal(t, CodeUnauthenticated, env.Error.Code)
			})
			t.Run("non-POST method is rejected", func(t *testing.T) {
				h := newMCPGraphsTestHandler(t)
				token := issueCIBotToken(t, h)
				r := agentDiscoveryPost(tc.path, token, "{}")
				r.Method = http.MethodGet
				w := httptest.NewRecorder()
				tc.call(h, w, r)
				assert.Equal(t, http.StatusBadRequest, w.Code)
				env := decodeAgentEnvelope(t, w)
				assert.Equal(t, CodeInvalidArgument, env.Error.Code)
			})
		})
	}
}

// TestAgentListElasticsearchConfigs covers elasticsearch config list: access-filtered config
// list without passwords.
func TestAgentListElasticsearchConfigs(t *testing.T) {
	pub := agentESConfigSecret("es-public", nil, true, "https://es.example.com")
	// Credential-shaped data is included on purpose so the test can assert it
	// never reaches a facade response.
	pub.Data = map[string][]byte{
		"username": []byte("es-user"),
		"password": []byte("es-pass-s3cr3t"),
	}
	sre := agentESConfigSecret("es-sre", []string{"sre"}, false, "https://es-sre.example.com")
	ops := agentESConfigSecret("es-ops", []string{"ops"}, false, "https://es-ops.example.com")
	h := newMCPGraphsTestHandler(t, pub, sre, ops)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentListElasticsearchConfigs(w, agentDiscoveryPost(AgentElasticsearchConfigsListPath, token, "{}"))

	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentElasticsearchConfigsListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	names := make(map[string]bool, len(resp.Configs))
	for _, c := range resp.Configs {
		names[c.Name] = true
		assert.NotEmpty(t, c.Host)
	}
	assert.True(t, names["es-public"], "available-to-all config must be listed")
	assert.True(t, names["es-sre"], "sre-scoped config must be listed for the sre mcpClient")
	assert.False(t, names["es-ops"], "ops-scoped config must not leak to the sre mcpClient")

	// Credential scan: no password value or key anywhere.
	assert.NotContains(t, w.Body.String(), "es-pass-s3cr3t")
	assert.NotContains(t, w.Body.String(), "password")
}

func TestAgentQueryElasticsearch(t *testing.T) {
	t.Run("denied connection fails forbidden without backend contact", func(t *testing.T) {
		var hits atomic.Int32
		esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}))
		defer esServer.Close()

		restricted := agentESConfigSecret("es-restricted", []string{"ops"}, false, esServer.URL)
		h := newMCPGraphsTestHandler(t, restricted)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentQueryElasticsearch(w, agentDiscoveryPost(AgentElasticsearchQueryPath, token,
			`{"kind":"telemetry","configName":"es-restricted"}`))

		assert.Equal(t, http.StatusForbidden, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeForbidden, env.Error.Code)
		assert.NotContains(t, w.Body.String(), "es-restricted")
		assert.Equal(t, int32(0), hits.Load(), "no HTTP request may reach Elasticsearch on denial")
	})

	t.Run("telemetry query on an accessible config", func(t *testing.T) {
		var searchBody string
		esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			searchBody = string(body)
			assert.True(t, strings.HasSuffix(r.URL.Path, "/krkn-telemetry/_search"), "path %q", r.URL.Path)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"hits":{"total":{"value":1},"hits":[{"_source":{"run_uuid":"abc","job_status":true,"scenarios":[{"scenario_type":"pod","start_timestamp":100,"end_timestamp":200,"exit_status":0,"parameters":[{"config":{"namespace":"ns1"}}]}]}}]},"aggregations":{"stats_job_status":{"doc_count":1,"values":{"buckets":[{"key":1,"key_as_string":"true","doc_count":1}]}},"job_status":{"doc_count":1,"values":{"buckets":[{"key":1,"key_as_string":"true","doc_count":1}]}},"scenario_type":{"doc_count":1,"values":{"buckets":[{"key":"pod","doc_count":1}]}}}}`))
		}))
		defer esServer.Close()

		pub := agentESConfigSecret("es-public", nil, true, esServer.URL)
		h := newMCPGraphsTestHandler(t, pub)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentQueryElasticsearch(w, agentDiscoveryPost(AgentElasticsearchQueryPath, token,
			`{"kind":"telemetry","configName":"es-public","size":10000,"startDate":"2026-01-01","endDate":"2026-02-01"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentElasticsearchQueryResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "telemetry", resp.Kind)
		assert.Equal(t, 1, resp.Total)
		require.NotNil(t, resp.Stats)
		assert.Equal(t, 1, resp.Stats.Pass)
		assert.Contains(t, string(resp.Documents), "abc")
		// Bounded result count: the requested 10000 is clamped to MaxQuerySize.
		assert.Contains(t, searchBody, `"size":500`)
	})

	t.Run("alerts query on an accessible config", func(t *testing.T) {
		esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.True(t, strings.HasSuffix(r.URL.Path, "/krkn-alerts/_search"), "path %q", r.URL.Path)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"hits":{"hits":[{"_id":"alert-1","_source":{"severity":"critical"}}]}}`))
		}))
		defer esServer.Close()

		pub := agentESConfigSecret("es-public", nil, true, esServer.URL)
		h := newMCPGraphsTestHandler(t, pub)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentQueryElasticsearch(w, agentDiscoveryPost(AgentElasticsearchQueryPath, token,
			`{"kind":"alerts","configName":"es-public"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentElasticsearchQueryResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "alerts", resp.Kind)
		assert.Equal(t, 1, resp.Total)
		assert.Contains(t, string(resp.Documents), "alert-1")
	})

	t.Run("empty results", func(t *testing.T) {
		esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"hits":{"total":{"value":0},"hits":[]},"aggregations":{}}`))
		}))
		defer esServer.Close()

		pub := agentESConfigSecret("es-public", nil, true, esServer.URL)
		h := newMCPGraphsTestHandler(t, pub)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentQueryElasticsearch(w, agentDiscoveryPost(AgentElasticsearchQueryPath, token,
			`{"kind":"telemetry","configName":"es-public"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentElasticsearchQueryResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 0, resp.Total)
		var docs []json.RawMessage
		require.NoError(t, json.Unmarshal(resp.Documents, &docs))
		assert.Empty(t, docs)
	})

	t.Run("unknown config is a hidden not_found", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentQueryElasticsearch(w, agentDiscoveryPost(AgentElasticsearchQueryPath, token,
			`{"kind":"telemetry","configName":"no-such-config"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeNotFound, env.Error.Code)
		assert.NotContains(t, w.Body.String(), "no-such-config")
	})

	t.Run("allowlisted shape: unknown filter key and inline mode rejected", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t, agentESConfigSecret("es-public", nil, true, "https://es.example.com"))
		token := issueCIBotToken(t, h)

		for name, body := range map[string]string{
			"unknown filter key":        `{"kind":"telemetry","configName":"es-public","filters":{"not-a-facet":["x"]}}`,
			"inline without configName": `{"kind":"telemetry","inline":{"host":"https://evil.example.com","telemetryIndex":"x"}}`,
			"bad kind":                  `{"kind":"raw","configName":"es-public"}`,
			"end before start":          `{"kind":"telemetry","configName":"es-public","startDate":"2026-02-01","endDate":"2026-01-01"}`,
			"window too wide":           `{"kind":"telemetry","configName":"es-public","startDate":"2024-01-01","endDate":"2026-01-01"}`,
			"bad date format":           `{"kind":"telemetry","configName":"es-public","startDate":"01-2026-01"}`,
		} {
			w := httptest.NewRecorder()
			h.AgentQueryElasticsearch(w, agentDiscoveryPost(AgentElasticsearchQueryPath, token, body))
			assert.Equal(t, http.StatusBadRequest, w.Code, "%s: body %s", name, body)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeInvalidArgument, env.Error.Code, name)
		}
	})

	t.Run("timeout renders the deadline envelope", func(t *testing.T) {
		esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(500 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}))
		defer esServer.Close()

		pub := agentESConfigSecret("es-public", nil, true, esServer.URL)
		h := newMCPGraphsTestHandler(t, pub)
		token := issueCIBotToken(t, h)

		origTimeout := agentESQueryTimeout
		agentESQueryTimeout = 50 * time.Millisecond
		defer func() { agentESQueryTimeout = origTimeout }()

		w := httptest.NewRecorder()
		h.AgentQueryElasticsearch(w, agentDiscoveryPost(AgentElasticsearchQueryPath, token,
			`{"kind":"telemetry","configName":"es-public"}`))

		assert.Equal(t, http.StatusGatewayTimeout, w.Code, "body: %s", w.Body.String())
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeDeadline, env.Error.Code)
	})

	t.Run("malformed backend response renders upstream_malformed", func(t *testing.T) {
		esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`not-json{`))
		}))
		defer esServer.Close()

		pub := agentESConfigSecret("es-public", nil, true, esServer.URL)
		h := newMCPGraphsTestHandler(t, pub)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentQueryElasticsearch(w, agentDiscoveryPost(AgentElasticsearchQueryPath, token,
			`{"kind":"telemetry","configName":"es-public"}`))

		assert.Equal(t, http.StatusBadGateway, w.Code, "body: %s", w.Body.String())
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUpstreamMalformed, env.Error.Code)
		assert.NotContains(t, w.Body.String(), "not-json")
	})
}

// TestAgentGetActiveRuns covers active runs: visibility-scoped summary where hidden
// runs contribute nothing to totals or cluster lists.
func TestAgentGetActiveRuns(t *testing.T) {
	t.Run("only caller-visible active runs are counted", func(t *testing.T) {
		// Visible: Running job on cluster-a (urlA, view granted to ci-bot).
		visible := agentActiveRunFixture("r-vis", "cluster-a", urlA, "Running")
		// Hidden: Running job only on cluster-b (urlB, no view for ci-bot).
		hidden := agentActiveRunFixture("r-hid", "cluster-b", urlB, "Running")
		// Visible but not active: Succeeded job.
		done := agentActiveRunFixture("r-done", "cluster-a", urlA, "Succeeded")
		h := newMCPGraphsTestHandler(t, visible, hidden, done)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetActiveRuns(w, agentDiscoveryPost(AgentActiveRunsPath, token, "{}"))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentActiveRunsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.TotalActiveRuns, "hidden and non-active runs must not count")
		assert.Equal(t, 1, resp.TotalClusters)
		require.Len(t, resp.ClusterRuns["cluster-a"], 1)
		assert.Equal(t, "r-vis", resp.ClusterRuns["cluster-a"][0])
		assert.NotContains(t, w.Body.String(), "r-hid", "hidden run names must not leak")
		assert.NotContains(t, w.Body.String(), "cluster-b", "hidden cluster names must not leak")
		assert.NotContains(t, w.Body.String(), "r-done", "finished runs are not active")
	})

	t.Run("empty result when no visible active runs exist", func(t *testing.T) {
		// Base fixture runs r1/r2 have no Running jobs.
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetActiveRuns(w, agentDiscoveryPost(AgentActiveRunsPath, token, "{}"))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentActiveRunsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 0, resp.TotalActiveRuns)
		assert.Equal(t, 0, resp.TotalClusters)
		assert.Empty(t, resp.ClusterRuns)
	})
}
