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
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// reportJobIDAnnotation is the ConfigMap annotation DownloadReport uses to
// attribute a report to its source cluster job.
const reportJobIDAnnotation = "krkn.krkn-chaos.dev/report-job-id"

// agentReportRunFixture builds a scenario run whose report state is rs.
func agentReportRunFixture(name string, clusters []string, jobs []krknv1alpha1.ClusterJobStatus, rs *krknv1alpha1.ReportStatus) *krknv1alpha1.KrknScenarioRun {
	return &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID: "tr-" + name,
			TargetClusters:  map[string][]string{"krkn-operator": clusters},
			OwnerUserID:     "mcpclient:ci-bot",
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase:        "Succeeded",
			ClusterJobs:  jobs,
			ReportStatus: rs,
		},
	}
}

// agentReportConfigMap builds the report storage ConfigMap. An empty jobID
// leaves the report unattributed (pre-attribution legacy reports).
func agentReportConfigMap(runName, jobID, html string, pdf []byte) *corev1.ConfigMap {
	annotations := map[string]string{}
	if jobID != "" {
		annotations[reportJobIDAnnotation] = jobID
	}
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "krkn-report-" + runName,
			Namespace:   "default",
			Annotations: annotations,
		},
		Data:       map[string]string{"summary.html": html},
		BinaryData: map[string][]byte{"summary.pdf": pdf},
	}
}

func agentReportJobs() []krknv1alpha1.ClusterJobStatus {
	return []krknv1alpha1.ClusterJobStatus{
		{ProviderName: "krkn-operator", ClusterName: "cluster-a", ClusterAPIURL: urlA, JobID: jobAFixture, Phase: "Succeeded"},
		{ProviderName: "krkn-operator", ClusterName: "cluster-b", ClusterAPIURL: urlB, JobID: "job-b", Phase: "Succeeded"},
	}
}

func agentGeneratedReportStatus(size int64) *krknv1alpha1.ReportStatus {
	return &krknv1alpha1.ReportStatus{
		Generated:     true,
		HTMLAvailable: true,
		PDFAvailable:  true,
		Location:      "", // set by the caller via Location field below
		FileSize:      size,
	}
}

// TestAgentReportDownloadAuth covers the auth and method gates for report download.
func TestAgentReportDownloadAuth(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		w := httptest.NewRecorder()
		h.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, "",
			`{"scenarioRunName":"r1"}`))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("non-POST method is rejected", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)
		r := agentDiscoveryPost(AgentScenarioRunReportPath, token, `{"scenarioRunName":"r1"}`)
		r.Method = http.MethodGet
		w := httptest.NewRecorder()
		h.AgentDownloadReport(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

// TestAgentReportDownload covers report download: the actual artifact is delivered
// inline (base64), with typed errors for every deny case.
func TestAgentReportDownload(t *testing.T) {
	rs := agentGeneratedReportStatus(1024)
	rs.Location = "krkn-report-rr-ok"
	run := agentReportRunFixture("rr-ok", []string{"cluster-a"}, agentReportJobs()[:1], rs)
	cm := agentReportConfigMap("rr-ok", jobAFixture, "<html>report-ok</html>", []byte("%PDF-1.4 fake-ok"))
	h := newMCPGraphsTestHandler(t, run, graphTargetRequest("tr-rr-ok"), cm)
	token := issueCIBotToken(t, h)

	t.Run("html happy path delivers the actual artifact base64", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token,
			`{"scenarioRunName":"rr-ok","format":"html"}`))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentDownloadReportResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "html", resp.Format)
		assert.Equal(t, "text/html; charset=utf-8", resp.ContentType)
		decoded, err := base64.StdEncoding.DecodeString(resp.ContentBase64)
		require.NoError(t, err)
		assert.Equal(t, "<html>report-ok</html>", string(decoded))
		assert.Equal(t, len(decoded), resp.SizeBytes)
	})

	t.Run("pdf happy path delivers the actual bytes base64", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token,
			`{"scenarioRunName":"rr-ok","format":"pdf"}`))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentDownloadReportResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "application/pdf", resp.ContentType)
		decoded, err := base64.StdEncoding.DecodeString(resp.ContentBase64)
		require.NoError(t, err)
		assert.Equal(t, "%PDF-1.4 fake-ok", string(decoded))
	})

	t.Run("format defaults to html and invalid formats are rejected", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token,
			`{"scenarioRunName":"rr-ok"}`))
		require.Equal(t, http.StatusOK, w.Code)
		var resp AgentDownloadReportResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "html", resp.Format)

		w = httptest.NewRecorder()
		h.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token,
			`{"scenarioRunName":"rr-ok","format":"exe"}`))
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, CodeInvalidArgument, decodeAgentEnvelope(t, w).Error.Code)
	})

	t.Run("not-ready reports are typed not_found, never 500", func(t *testing.T) {
		pending := agentReportRunFixture("rr-pending", []string{"cluster-a"}, agentReportJobs()[:1], nil)
		failed := agentReportRunFixture("rr-failed", []string{"cluster-a"}, agentReportJobs()[:1],
			&krknv1alpha1.ReportStatus{Generated: false, Message: "generator exploded"})
		h2 := newMCPGraphsTestHandler(t, pending, failed, graphTargetRequest("tr-rr-pending"), graphTargetRequest("tr-rr-failed"))
		token2 := issueCIBotToken(t, h2)

		w := httptest.NewRecorder()
		h2.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token2,
			`{"scenarioRunName":"rr-pending"}`))
		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Equal(t, CodeNotFound, decodeAgentEnvelope(t, w).Error.Code)

		w = httptest.NewRecorder()
		h2.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token2,
			`{"scenarioRunName":"rr-failed"}`))
		assert.Equal(t, http.StatusServiceUnavailable, w.Code, "failed generation must be a typed error, not 500")
		assert.Equal(t, CodeUnavailable, decodeAgentEnvelope(t, w).Error.Code)
	})

	t.Run("missing and hidden runs are byte-equal not_founds", func(t *testing.T) {
		hidden := agentReportRunFixture("rr-hidden", []string{"cluster-b"}, agentReportJobs()[1:], agentGeneratedReportStatus(10))
		h3 := newMCPGraphsTestHandler(t, hidden, graphTargetRequest("tr-rr-hidden"))
		token3 := issueCIBotToken(t, h3)

		bodies := make(map[string]string)
		for _, name := range []string{"rr-hidden", "no-such-run"} {
			w := httptest.NewRecorder()
			h3.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token3,
				`{"scenarioRunName":"`+name+`"}`))
			assert.Equal(t, http.StatusNotFound, w.Code, "run %s", name)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeNotFound, env.Error.Code)
			bodies[name] = w.Body.String()
		}
		require.Equal(t, bodies["rr-hidden"], bodies["no-such-run"],
			"hidden and missing runs must render byte-equal envelopes")
	})

	t.Run("unauthorized source job is forbidden", func(t *testing.T) {
		rsB := agentGeneratedReportStatus(1024)
		rsB.Location = "krkn-report-rr-b"
		multi := agentReportRunFixture("rr-b", []string{"cluster-a", "cluster-b"}, agentReportJobs(), rsB)
		cmB := agentReportConfigMap("rr-b", "job-b", "<html>report-b</html>", []byte("%PDF-1.4 b"))
		h4 := newMCPGraphsTestHandler(t, multi, graphTargetRequest("tr-rr-b"), cmB)
		token4 := issueCIBotToken(t, h4)

		// The report is attributed to the cluster-b job, which the sre
		// mcpClient may not view: forbidden, no bytes delivered.
		w := httptest.NewRecorder()
		h4.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token4,
			`{"scenarioRunName":"rr-b"}`))
		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.Equal(t, CodeForbidden, decodeAgentEnvelope(t, w).Error.Code)
		assert.NotContains(t, w.Body.String(), "report-b")
	})

	t.Run("unattributed legacy report is forbidden for principals", func(t *testing.T) {
		rsL := agentGeneratedReportStatus(1024)
		rsL.Location = "krkn-report-rr-legacy"
		legacy := agentReportRunFixture("rr-legacy", []string{"cluster-a"}, agentReportJobs()[:1], rsL)
		cmL := agentReportConfigMap("rr-legacy", "", "<html>legacy</html>", nil)
		h5 := newMCPGraphsTestHandler(t, legacy, graphTargetRequest("tr-rr-legacy"), cmL)
		token5 := issueCIBotToken(t, h5)

		w := httptest.NewRecorder()
		h5.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token5,
			`{"scenarioRunName":"rr-legacy"}`))
		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.Equal(t, CodeForbidden, decodeAgentEnvelope(t, w).Error.Code)
	})

	t.Run("multi-target run returns the single attributed report", func(t *testing.T) {
		rsM := agentGeneratedReportStatus(1024)
		rsM.Location = "krkn-report-rr-multi"
		multi := agentReportRunFixture("rr-multi", []string{"cluster-a", "cluster-b"}, agentReportJobs(), rsM)
		cmM := agentReportConfigMap("rr-multi", jobAFixture, "<html>the attributed report</html>", []byte("%PDF-1.4 m"))
		h6 := newMCPGraphsTestHandler(t, multi, graphTargetRequest("tr-rr-multi"), cmM)
		token6 := issueCIBotToken(t, h6)

		// Attributed to the cluster-a job which the mcpClient may view, even
		// though the run also targeted cluster-b.
		w := httptest.NewRecorder()
		h6.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token6,
			`{"scenarioRunName":"rr-multi"}`))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentDownloadReportResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		decoded, err := base64.StdEncoding.DecodeString(resp.ContentBase64)
		require.NoError(t, err)
		assert.Equal(t, "<html>the attributed report</html>", string(decoded))
	})

	t.Run("oversized report is budget_exceeded with no stream", func(t *testing.T) {
		rsBig := agentGeneratedReportStatus(9 << 20)
		rsBig.Location = "krkn-report-rr-big"
		big := agentReportRunFixture("rr-big", []string{"cluster-a"}, agentReportJobs()[:1], rsBig)
		h7 := newMCPGraphsTestHandler(t, big, graphTargetRequest("tr-rr-big"))
		token7 := issueCIBotToken(t, h7)

		w := httptest.NewRecorder()
		h7.AgentDownloadReport(w, agentDiscoveryPost(AgentScenarioRunReportPath, token7,
			`{"scenarioRunName":"rr-big"}`))
		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeBudgetExceeded, env.Error.Code)
		assert.NotContains(t, w.Body.String(), "contentBase64")
	})
}

// agentGraphConfigRunFixture builds a visible graph run with a rich node.
func agentGraphConfigRunFixture(name string, clusters []string, node krknv1alpha1.GraphScenarioNode) *krknv1alpha1.KrknGraphRun {
	private := false
	_ = private
	return &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "default",
			Labels: map[string]string{
				krknv1alpha1.CategoryEntityLabelPrefix + "cat-public": "true",
				krknv1alpha1.CategoryEntityLabelPrefix + "cat-hidden": "true",
			},
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph:           map[string]krknv1alpha1.GraphScenarioNode{"node-1": node},
			TargetRequestID: "tr-" + name,
			TargetClusters:  map[string][]string{"krkn-operator": clusters},
			MaxRetries:      5,
			OwnerUserID:     "mcpclient:ci-bot",
		},
		Status: krknv1alpha1.KrknGraphRunStatus{Phase: "Succeeded"},
	}
}

func agentCategoryFixture(name string, public bool, groups []string) *krknv1alpha1.KrknCategory {
	labels := map[string]string{}
	if public {
		labels["categories.krkn.krkn-chaos.dev/available-to-all"] = "true"
	}
	for _, g := range groups {
		labels["group.krkn.krkn-chaos.dev/"+g] = "true"
	}
	return &krknv1alpha1.KrknCategory{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: labels},
	}
}

// TestAgentGraphRunConfig covers graph-run config: the replay-safe creation payload is
// rebuilt from an explicit allowlist, with hidden-run indistinguishability
// and workspace-unavailability conflict.
func TestAgentGraphRunConfig(t *testing.T) {
	private := false
	dependsOn := "node-0"
	node := krknv1alpha1.GraphScenarioNode{
		Comment:            "rich node",
		Scenario:           krknv1alpha1.ScenarioReference{Name: "scenario-x", Private: &private, RegistryName: ""},
		Env:                map[string]string{"API_KEY": "zzz"},
		Volumes:            map[string]string{"/tmp/knobs": "knobs.yaml"},
		DependsOn:          &dependsOn,
		CloudCredentialRef: "cred-1",
		ResiliencyWeight:   1.5,
		RollbackEnabled:    true,
	}
	run := agentGraphConfigRunFixture("g-cfg", []string{"cluster-a"}, node)
	h := newMCPGraphsTestHandler(t, run, graphTargetRequest("tr-g-cfg"),
		agentCategoryFixture("cat-public", true, nil),
		agentCategoryFixture("cat-hidden", false, []string{"ops"}))
	token := issueCIBotToken(t, h)

	t.Run("happy path preserves nested fields and hides sensitive ones", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.AgentGetGraphRunConfig(w, agentDiscoveryPost(AgentGraphRunConfigPath, token,
			`{"graphRunName":"g-cfg"}`))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentGraphRunConfigResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		require.Len(t, resp.Graph, 1)
		got := resp.Graph["node-1"]
		assert.Equal(t, "scenario-x", got.Scenario.Name)
		require.NotNil(t, got.Scenario.Private)
		assert.False(t, *got.Scenario.Private)
		assert.Equal(t, []string{"API_KEY"}, got.EnvKeys)
		assert.Equal(t, map[string]string{"/tmp/knobs": "knobs.yaml"}, got.Volumes)
		require.NotNil(t, got.DependsOn)
		assert.Equal(t, "node-0", *got.DependsOn)
		assert.Equal(t, "cred-1", got.CloudCredentialRef)
		assert.Equal(t, 1.5, got.ResiliencyWeight)
		assert.True(t, got.RollbackEnabled)
		assert.Equal(t, "tr-g-cfg", resp.TargetRequestID)
		assert.Equal(t, map[string][]string{"krkn-operator": {"cluster-a"}}, resp.TargetClusters)
		require.NotNil(t, resp.MaxRetries)
		assert.Equal(t, 5, *resp.MaxRetries)
		// Categories are filtered to the caller-visible set.
		assert.Equal(t, []string{"cat-public"}, resp.Categories)

		// Sensitive / non-replay fields are absent from the payload.
		assert.NotContains(t, w.Body.String(), "ownerUserId")
		assert.NotContains(t, w.Body.String(), "nodeStatuses")
		assert.NotContains(t, w.Body.String(), "phase")
		assert.NotContains(t, w.Body.String(), "cat-hidden")
		// Environment values never leave the operator: only names are returned.
		assert.NotContains(t, w.Body.String(), "zzz", "env values must be redacted")
		assert.NotContains(t, w.Body.String(), `"env"`, "the env map must not be present")
		assert.Contains(t, w.Body.String(), `"envKeys":["API_KEY"]`)
		assert.NotContains(t, w.Body.String(), "\"image\"", "legacy ignored image field is not part of the payload")
	})

	t.Run("hidden and missing runs are byte-equal not_founds", func(t *testing.T) {
		hidden := agentGraphConfigRunFixture("g-hidden", []string{"cluster-b"}, node)
		h2 := newMCPGraphsTestHandler(t, hidden, graphTargetRequest("tr-g-hidden"))
		token2 := issueCIBotToken(t, h2)

		bodies := make(map[string]string)
		for _, name := range []string{"g-hidden", "no-such-graph-run"} {
			w := httptest.NewRecorder()
			h2.AgentGetGraphRunConfig(w, agentDiscoveryPost(AgentGraphRunConfigPath, token2,
				`{"graphRunName":"`+name+`"}`))
			assert.Equal(t, http.StatusNotFound, w.Code, "graph run %s", name)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeNotFound, env.Error.Code)
			bodies[name] = w.Body.String()
		}
		require.Equal(t, bodies["g-hidden"], bodies["no-such-graph-run"],
			"hidden and missing graph runs must render byte-equal envelopes")
	})

	t.Run("workspace that is no longer available is conflict", func(t *testing.T) {
		wsNode := node
		wsNode.Workspace = &krknv1alpha1.WorkspaceReference{Name: "ws-gone", WorkspaceUID: "uid-1", ClaimUID: "claim-uid-1"}
		gone := agentGraphConfigRunFixture("g-ws", []string{"cluster-a"}, wsNode)
		h3 := newMCPGraphsTestHandler(t, gone, graphTargetRequest("tr-g-ws"))
		token3 := issueCIBotToken(t, h3)

		w := httptest.NewRecorder()
		h3.AgentGetGraphRunConfig(w, agentDiscoveryPost(AgentGraphRunConfigPath, token3,
			`{"graphRunName":"g-ws"}`))
		assert.Equal(t, http.StatusConflict, w.Code, "body: %s", w.Body.String())
		assert.Equal(t, CodeConflict, decodeAgentEnvelope(t, w).Error.Code)
	})
}

// TestAgentGraphConfigNodeRedactsEnvValues proves the node projection keeps
// environment names (sorted) and drops every value, and omits the field when
// the node has no environment.
func TestAgentGraphConfigNodeRedactsEnvValues(t *testing.T) {
	node := krknv1alpha1.GraphScenarioNode{Env: map[string]string{"ZED": "z-secret", "ALPHA": "a-secret", "MID": ""}}
	out := agentGraphConfigNodeFrom(node)
	assert.Equal(t, []string{"ALPHA", "MID", "ZED"}, out.EnvKeys)

	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "secret")
	assert.NotContains(t, string(raw), `"env"`)

	empty, err := json.Marshal(agentGraphConfigNodeFrom(krknv1alpha1.GraphScenarioNode{}))
	require.NoError(t, err)
	assert.NotContains(t, string(empty), "envKeys", "envKeys is omitted when there is no environment")
}
