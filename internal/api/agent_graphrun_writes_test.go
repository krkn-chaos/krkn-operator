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

// Facade tests for the graph-run write routes: direct graph-run creation and
// facade-composed graph-run cancellation.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"sigs.k8s.io/controller-runtime/pkg/client"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// boundedTwoNodeGraphJSON is a bounded two-node runnable graph fixture.
const boundedTwoNodeGraphJSON = `{"node-1":{"scenario":{"name":"s1","private":false}},` +
	`"node-2":{"scenario":{"name":"s2","private":false},"depends_on":"node-1"}}`

// directCreateBody builds a direct graph-run create request body against the tr1 target
// request.
func directCreateBody(graph, clusters string) string {
	return `{"graph":` + graph + `,"targetRequestId":"tr1","targetClusters":` + clusters + `}`
}

// cancelGraphRunFixture builds a graph run whose target request is tr1 and
// whose nodes carry the given statuses.
func cancelGraphRunFixture(name, phase string, nodes ...krknv1alpha1.NodeStatus) *krknv1alpha1.KrknGraphRun {
	gr := graphFixture(name, map[string][]string{"krkn-operator": {"cluster-a"}})
	gr.Spec.TargetRequestID = "tr1"
	gr.Status.Phase = phase
	gr.Status.NodeStatuses = nodes
	return gr
}

// childScenarioRun builds a child scenario run of a graph node.
func childScenarioRun(name string, jobs ...krknv1alpha1.ClusterJobStatus) *krknv1alpha1.KrknScenarioRun {
	private := false
	return &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID: "tr1",
			TargetClusters:  map[string][]string{"krkn-operator": {"cluster-a"}},
			Scenario:        krknv1alpha1.ScenarioReference{Name: "scenario-x", Private: &private},
			OwnerUserID:     "mcpclient:ci-bot",
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{Phase: "Running", ClusterJobs: jobs},
	}
}

// runningJob builds a Running cluster job.
func runningJob(jobID, clusterName, clusterURL string) krknv1alpha1.ClusterJobStatus {
	return krknv1alpha1.ClusterJobStatus{
		ProviderName:  "krkn-operator",
		ClusterName:   clusterName,
		ClusterAPIURL: clusterURL,
		JobID:         jobID,
		Phase:         "Running",
	}
}

// agentCancelGraphRun invokes the graph-run cancel facade route.
func agentCancelGraphRun(t *testing.T, h *Handler, token, graphRunName string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.AgentCancelGraphRun(w, agentDiscoveryPost(AgentGraphRunCancelPath, token,
		`{"graphRunName":"`+graphRunName+`"}`))
	return w
}

// childJobCancelRequested reads CancelRequested of the given job from a child
// scenario run.
func childJobCancelRequested(t *testing.T, c client.Client, runName, jobID string) bool {
	t.Helper()
	run := &krknv1alpha1.KrknScenarioRun{}
	require.NoError(t, c.Get(context.Background(), client.ObjectKey{Name: runName, Namespace: "default"}, run))
	for _, job := range run.Status.ClusterJobs {
		if job.JobID == jobID {
			return job.CancelRequested
		}
	}
	t.Fatalf("job %q not found in run %q", jobID, runName)
	return false
}

// TestAgentCreateGraphRunDirectHappyPath covers direct graph-run create allow: direct
// submit → list → get with a bounded two-node graph.
func TestAgentCreateGraphRunDirectHappyPath(t *testing.T) {
	h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
	token := issueCIBotToken(t, h)
	baseline := countGraphRuns(t, c)

	w := httptest.NewRecorder()
	h.AgentCreateGraphRun(w, agentDiscoveryPost(AgentGraphRunCreatePath, token,
		directCreateBody(boundedTwoNodeGraphJSON, `{"krkn-operator":["cluster-a"]}`)))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var started AgentCreateGraphRunResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &started))
	assert.Equal(t, "graph_run", started.Kind)
	require.NotEmpty(t, started.Name)
	require.Len(t, started.Jobs, 1)
	assert.Equal(t, "cluster-a", started.Jobs[0].ClusterName)
	assert.NotContains(t, w.Body.String(), "resiliency", "resiliency headers stay console-only")

	// The CR was created, owned by the mcpClient, with the bounded 2-node graph.
	created := &krknv1alpha1.KrknGraphRun{}
	require.NoError(t, c.Get(context.Background(), client.ObjectKey{Name: started.Name, Namespace: "default"}, created))
	assert.Equal(t, "mcpclient:ci-bot", created.Spec.OwnerUserID)
	assert.Len(t, created.Spec.Graph, 2)
	assert.Equal(t, baseline+1, countGraphRuns(t, c))

	// The run is visible through the existing graph-run list and graph-run get tools.
	w = httptest.NewRecorder()
	h.AgentListGraphRuns(w, agentDiscoveryPost(AgentGraphRunsListPath, token, "{}"))
	require.Equal(t, http.StatusOK, w.Code)
	var list AgentListGraphRunsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	found := false
	for _, gr := range list.GraphRuns {
		if gr.Name == started.Name {
			found = true
		}
	}
	assert.True(t, found, "created run must appear in the list")

	w = httptest.NewRecorder()
	h.AgentGetGraphRun(w, agentDiscoveryPost(AgentGraphRunsGetPath, token,
		`{"graphRunName":"`+started.Name+`"}`))
	require.Equal(t, http.StatusOK, w.Code)
}

// TestAgentCreateGraphRunDirectMixedTargetDenied covers direct graph-run create deny: one
// unauthorized target cluster in targetClusters → forbidden and NO KrknGraphRun
// created (authorize every target before creating anything).
func TestAgentCreateGraphRunDirectMixedTargetDenied(t *testing.T) {
	h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentCreateGraphRun(w, agentDiscoveryPost(AgentGraphRunCreatePath, token,
		directCreateBody(boundedTwoNodeGraphJSON, `{"krkn-operator":["cluster-a","cluster-b"]}`)))
	assert.Equal(t, http.StatusForbidden, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeForbidden, env.Error.Code)
	assert.NotContains(t, w.Body.String(), urlB, "denial must not name the hidden cluster")

	assert.Zero(t, countGraphRuns(t, c), "mixed-target denial must create nothing")
}

// TestAgentCreateGraphRunDirectPendingTargetRequest covers direct graph-run create deny: a
// target request that has not Completed is invalid_argument and creates
// nothing.
func TestAgentCreateGraphRunDirectPendingTargetRequest(t *testing.T) {
	pending := targetRequestTR1()
	pending.Status.Status = "Pending"
	h, c, _ := newMCPRunsTestHandler(t, pending)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentCreateGraphRun(w, agentDiscoveryPost(AgentGraphRunCreatePath, token,
		directCreateBody(boundedTwoNodeGraphJSON, `{"krkn-operator":["cluster-a"]}`)))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeInvalidArgument, env.Error.Code)

	assert.Zero(t, countGraphRuns(t, c), "pending target request must create nothing")
}

// TestAgentCreateGraphRunDirectRejectsInvalidNodes proves the facade rejects
// graph nodes without a complete scenario reference with 400 invalid_argument
// BEFORE anything is created (the legacy node.name must not be promoted to a
// scenario identity), and rejects malformed targetRequestIds the same way.
func TestAgentCreateGraphRunDirectRejectsInvalidNodes(t *testing.T) {
	clusters := `{"krkn-operator":["cluster-a"]}`
	cases := []struct {
		name  string
		graph string
		body  string
	}{
		{name: "node with only a legacy name", graph: `{"n1":{"name":"x"}}`},
		{name: "node with no scenario at all", graph: `{"n1":{}}`},
		{name: "scenario with empty name", graph: `{"n1":{"scenario":{"name":"","private":false}}}`},
		{name: "scenario missing private", graph: `{"n1":{"scenario":{"name":"x"}}}`},
		{name: "second node invalid", graph: `{"n1":{"scenario":{"name":"x","private":false}},"n2":{"name":"y","depends_on":"n1"}}`},
		{name: "private without registry", graph: `{"n1":{"scenario":{"name":"x","private":true}}}`},
		{name: "malformed targetRequestId", graph: boundedTwoNodeGraphJSON,
			body: `{"graph":` + boundedTwoNodeGraphJSON + `,"targetRequestId":"../tr 1","targetClusters":` + clusters + `}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
			token := issueCIBotToken(t, h)
			baseline := countGraphRuns(t, c)
			body := tc.body
			if body == "" {
				body = directCreateBody(tc.graph, clusters)
			}

			w := httptest.NewRecorder()
			h.AgentCreateGraphRun(w, agentDiscoveryPost(AgentGraphRunCreatePath, token, body))

			require.Equal(t, http.StatusBadRequest, w.Code, "body: %s", w.Body.String())
			assert.Equal(t, CodeInvalidArgument, decodeAgentEnvelope(t, w).Error.Code)
			assert.Equal(t, baseline, countGraphRuns(t, c), "a rejected request must create nothing")
		})
	}
}

// TestAgentCreateGraphRunDirectEmptyGraph records the empty-draft vs
// runnable-graph distinction from the direct graph-run create side: an empty graph (a valid
// saved draft, see TestAgentWorkflowCreateEmptyDraftAllowed) is rejected for
// direct runs.
func TestAgentCreateGraphRunDirectEmptyGraph(t *testing.T) {
	h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentCreateGraphRun(w, agentDiscoveryPost(AgentGraphRunCreatePath, token,
		directCreateBody(`{}`, `{"krkn-operator":["cluster-a"]}`)))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeInvalidArgument, env.Error.Code)

	assert.Zero(t, countGraphRuns(t, c))
}

// TestAgentCreateGraphRunDirectNegativeMaxRetries covers the maxRetries
// contract (nil→default, negative rejected).
func TestAgentCreateGraphRunDirectNegativeMaxRetries(t *testing.T) {
	h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
	token := issueCIBotToken(t, h)

	body := `{"graph":` + boundedTwoNodeGraphJSON + `,"targetRequestId":"tr1",` +
		`"targetClusters":{"krkn-operator":["cluster-a"]},"maxRetries":-1}`
	w := httptest.NewRecorder()
	h.AgentCreateGraphRun(w, agentDiscoveryPost(AgentGraphRunCreatePath, token, body))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeInvalidArgument, env.Error.Code)

	assert.Zero(t, countGraphRuns(t, c))
}

// TestAgentCancelGraphRunRunning covers graph-run cancel allow: cancelling a running
// graph run records CancelRequested on the active child job, the run record
// remains available after cancellation, and repeat cancellation is IDEMPOTENT
// while the job is still active (the per-job cancel path re-sets
// CancelRequested; only a job in a terminal phase conflicts).
func TestAgentCancelGraphRunRunning(t *testing.T) {
	gr := cancelGraphRunFixture("gc-run", "Running",
		krknv1alpha1.NodeStatus{NodeID: "node-1", NodeName: "n1", Phase: "Running", ScenarioRunRef: "child-1"})
	child := childScenarioRun("child-1", runningJob("job-c1", "cluster-a", urlA))
	h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), gr, child)
	token := issueCIBotToken(t, h)

	w := agentCancelGraphRun(t, h, token, "gc-run")
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentCancelGraphRunResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "gc-run", resp.GraphRunName)
	assert.Equal(t, 1, resp.Requested)
	assert.Equal(t, 1, resp.Accepted)
	assert.Zero(t, resp.Failed)
	require.Len(t, resp.Jobs, 1)
	assert.Equal(t, "job-c1", resp.Jobs[0].JobID)
	assert.True(t, resp.Jobs[0].Accepted)

	assert.True(t, childJobCancelRequested(t, c, "child-1", "job-c1"),
		"CancelRequested must be set on the active job")

	// The run record remains available after cancellation.
	w = httptest.NewRecorder()
	h.AgentGetGraphRun(w, agentDiscoveryPost(AgentGraphRunsGetPath, token, `{"graphRunName":"gc-run"}`))
	require.Equal(t, http.StatusOK, w.Code, "run record must remain queryable after cancellation")

	// Repeat cancellation is idempotent: 200, no error, no conflict.
	w = agentCancelGraphRun(t, h, token, "gc-run")
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.Accepted)
	assert.True(t, childJobCancelRequested(t, c, "child-1", "job-c1"))
}

// TestAgentCancelGraphRunTerminal covers graph-run cancel terminal case: a completed
// graph run has no active jobs, so cancellation is a 200 no-op (recorded
// actual behavior — skipped, not a conflict).
func TestAgentCancelGraphRunTerminal(t *testing.T) {
	gr := cancelGraphRunFixture("gc-done", "Completed",
		krknv1alpha1.NodeStatus{NodeID: "node-1", NodeName: "n1", Phase: "Completed", ScenarioRunRef: "child-2"})
	child := childScenarioRun("child-2", runningJob("job-c2", "cluster-a", urlA))
	child.Status.ClusterJobs[0].Phase = "Succeeded"
	child.Status.Phase = "Succeeded"
	h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), gr, child)
	token := issueCIBotToken(t, h)

	w := agentCancelGraphRun(t, h, token, "gc-done")
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentCancelGraphRunResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Zero(t, resp.Requested, "terminal jobs must be skipped")
	assert.Empty(t, resp.Jobs)
	assert.Contains(t, resp.Message, "no active jobs")
	assert.False(t, childJobCancelRequested(t, c, "child-2", "job-c2"),
		"terminal job must not be mutated")
}

// TestAgentCancelGraphRunConcurrentStateTransition covers graph-run cancel: when a job
// completes while a sibling is still running, the fan-out targets only the
// still-active job and reports it per-job.
func TestAgentCancelGraphRunConcurrentStateTransition(t *testing.T) {
	gr := cancelGraphRunFixture("gc-mixed", "Running",
		krknv1alpha1.NodeStatus{NodeID: "node-1", NodeName: "n1", Phase: "Running", ScenarioRunRef: "child-3"})
	child := childScenarioRun("child-3",
		runningJob("job-c3a", "cluster-a", urlA),
		runningJob("job-c3b", "cluster-a", urlA))
	child.Status.ClusterJobs[1].Phase = "Succeeded" // completed mid-flight
	h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), gr, child)
	token := issueCIBotToken(t, h)

	w := agentCancelGraphRun(t, h, token, "gc-mixed")
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentCancelGraphRunResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.Requested, "only the still-running job is targeted")
	require.Len(t, resp.Jobs, 1)
	assert.Equal(t, "job-c3a", resp.Jobs[0].JobID)
	assert.True(t, childJobCancelRequested(t, c, "child-3", "job-c3a"))
	assert.False(t, childJobCancelRequested(t, c, "child-3", "job-c3b"),
		"the job that completed concurrently must not be mutated")
}

// TestAgentCancelGraphRunMixedTargetDenied covers graph-run cancel deny: a job on a
// cluster the mcpClient cannot cancel aborts the whole request with forbidden
// BEFORE the first write — nothing is cancelled.
func TestAgentCancelGraphRunMixedTargetDenied(t *testing.T) {
	gr := cancelGraphRunFixture("gc-deny", "Running",
		krknv1alpha1.NodeStatus{NodeID: "node-1", NodeName: "n1", Phase: "Running", ScenarioRunRef: "child-4"})
	child := childScenarioRun("child-4",
		runningJob("job-c4a", "cluster-a", urlA),
		runningJob("job-c4b", "cluster-b", urlB)) // ci-bot has no cancel on B
	h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), gr, child)
	token := issueCIBotToken(t, h)

	w := agentCancelGraphRun(t, h, token, "gc-deny")
	assert.Equal(t, http.StatusForbidden, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeForbidden, env.Error.Code)

	assert.False(t, childJobCancelRequested(t, c, "child-4", "job-c4a"),
		"mixed-target denial must cancel nothing (precheck aborts before the first write)")
	assert.False(t, childJobCancelRequested(t, c, "child-4", "job-c4b"))
}

// TestAgentCancelGraphRunPartialFailurePerJob covers graph-run cancel partial failure:
// per-job results are returned when one job's cancellation fails. A job with
// no cluster API URL is skipped by the precheck (mirroring the scenario-run delete semantics)
// but denied by the per-job cancel path, so its failure is reported per-job
// while the sibling job is still cancelled — no auto-retry occurs.
func TestAgentCancelGraphRunPartialFailurePerJob(t *testing.T) {
	gr := cancelGraphRunFixture("gc-partial", "Running",
		krknv1alpha1.NodeStatus{NodeID: "node-1", NodeName: "n1", Phase: "Running", ScenarioRunRef: "child-5"})
	child := childScenarioRun("child-5",
		runningJob("job-c5a", "cluster-a", urlA),
		runningJob("job-c5b", "cluster-x", "")) // no cluster API URL
	h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), gr, child)
	token := issueCIBotToken(t, h)

	w := agentCancelGraphRun(t, h, token, "gc-partial")
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentCancelGraphRunResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 2, resp.Requested)
	assert.Equal(t, 1, resp.Accepted)
	assert.Equal(t, 1, resp.Failed)
	require.Len(t, resp.Jobs, 2)
	byJob := map[string]AgentJobCancelResultOutput{}
	for _, job := range resp.Jobs {
		byJob[job.JobID] = job
	}
	assert.True(t, byJob["job-c5a"].Accepted)
	assert.False(t, byJob["job-c5b"].Accepted)
	assert.NotEmpty(t, byJob["job-c5b"].ErrorCode, "per-job failure must carry an error code")
	assert.Contains(t, resp.Message, "per-job failures")

	assert.True(t, childJobCancelRequested(t, c, "child-5", "job-c5a"),
		"the authorized job must still be cancelled on partial failure")
	assert.False(t, childJobCancelRequested(t, c, "child-5", "job-c5b"))
}

// TestAgentCancelGraphRunHidden covers graph-run cancel not_found: a graph run the
// mcpClient cannot view is an indistinguishable not-found.
func TestAgentCancelGraphRunHidden(t *testing.T) {
	gr := cancelGraphRunFixture("gc-hidden", "Running",
		krknv1alpha1.NodeStatus{NodeID: "node-1", NodeName: "n1", Phase: "Running", ScenarioRunRef: "child-6"})
	gr.Spec.TargetClusters = map[string][]string{"krkn-operator": {"cluster-b"}}
	h := newMCPGraphsTestHandler(t, targetRequestTR1(), gr)
	token := issueCIBotToken(t, h)

	w := agentCancelGraphRun(t, h, token, "gc-hidden")
	assert.Equal(t, http.StatusNotFound, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeNotFound, env.Error.Code)

	w = agentCancelGraphRun(t, h, token, "no-such-run")
	assert.Equal(t, http.StatusNotFound, w.Code)
	// Hidden and missing render the same envelope shape (no name leakage).
	env2 := decodeAgentEnvelope(t, w)
	assert.Equal(t, env.Error.Code, env2.Error.Code)
}

// TestAgentWorkflowDeleteKeepsExistingRuns evidences that deleting
// a workflow template does not affect an existing run, because the run copies
// the graph into KrknGraphRun.Spec at creation and never references the
// template at runtime.
func TestAgentWorkflowDeleteKeepsExistingRuns(t *testing.T) {
	h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1())
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, token,
		createWorkflowBody("runsrc-wf", singleNodeGraphJSON, `"groups":["sre"]`)))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var created AgentCreateWorkflowResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))

	// Start a direct graph run with the same graph (runs never reference the
	// template; they carry a copy of the graph).
	w = httptest.NewRecorder()
	h.AgentCreateGraphRun(w, agentDiscoveryPost(AgentGraphRunCreatePath, token,
		`{"graph":`+singleNodeGraphJSON+`,"targetRequestId":"tr1","targetClusters":{"krkn-operator":["cluster-a"]}}`))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var run AgentCreateGraphRunResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &run))
	require.NotEmpty(t, run.Name)

	// Delete the template.
	w = httptest.NewRecorder()
	h.AgentDeleteWorkflow(w, agentDiscoveryPost(AgentWorkflowDeletePath, token,
		`{"workflowId":"`+created.WorkflowID+`"}`))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	// The run record is still queryable and still carries its graph copy.
	w = httptest.NewRecorder()
	h.AgentGetGraphRun(w, agentDiscoveryPost(AgentGraphRunsGetPath, token,
		`{"graphRunName":"`+run.Name+`"}`))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var gr AgentGetGraphRunResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &gr))
	assert.Equal(t, run.Name, gr.Name)

	stored := &krknv1alpha1.KrknGraphRun{}
	require.NoError(t, c.Get(context.Background(), client.ObjectKey{Name: run.Name, Namespace: "default"}, stored))
	assert.Len(t, stored.Spec.Graph, 1, "run keeps its copied graph after template deletion")
}

// TestAgentGraphRunWritesAuth covers the method and auth gates for the graph-run write
// routes.
func TestAgentGraphRunWritesAuth(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		w := httptest.NewRecorder()
		h.AgentCreateGraphRun(w, agentDiscoveryPost(AgentGraphRunCreatePath, "", "{}"))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("non-POST method is rejected", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)
		r := agentDiscoveryPost(AgentGraphRunCancelPath, token, "{}")
		r.Method = http.MethodGet
		w := httptest.NewRecorder()
		h.AgentCancelGraphRun(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})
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

// TestAgentCancelGraphRunTerminalAuthorizesFirst proves the authorization
// check is not skipped on the terminal (no active job) path: a view-only
// caller is denied with 403 and nothing changes, a caller that cannot see the
// run gets the indistinguishable 404, and an authorized owner still gets the
// benign no-op.
func TestAgentCancelGraphRunTerminalAuthorizesFirst(t *testing.T) {
	newTerminalFixture := func(t *testing.T) (*Handler, client.Client) {
		gr := cancelGraphRunFixture("gc-term", "Completed",
			krknv1alpha1.NodeStatus{NodeID: "node-1", NodeName: "n1", Phase: "Completed", ScenarioRunRef: "child-t"})
		child := childScenarioRun("child-t", runningJob("job-t", "cluster-a", urlA))
		child.Status.ClusterJobs[0].Phase = "Succeeded"
		child.Status.Phase = "Succeeded"
		h, c, _ := newMCPRunsTestHandler(t, targetRequestTR1(), gr, child)
		return h, c
	}
	assertUnchanged := func(t *testing.T, c client.Client) {
		t.Helper()
		assert.False(t, childJobCancelRequested(t, c, "child-t", "job-t"), "terminal job must not be mutated")
		gr := &krknv1alpha1.KrknGraphRun{}
		require.NoError(t, c.Get(t.Context(), client.ObjectKey{Name: "gc-term", Namespace: "default"}, gr))
		assert.Equal(t, "Completed", gr.Status.Phase)
	}

	t.Run("view-only caller is forbidden with no state change", func(t *testing.T) {
		h, c := newTerminalFixture(t)
		viewerToken := issueViewOnlyToken(t, h, urlA)

		w := agentCancelGraphRun(t, h, viewerToken, "gc-term")

		require.Equal(t, http.StatusForbidden, w.Code, "body: %s", w.Body.String())
		assert.Equal(t, CodeForbidden, decodeAgentEnvelope(t, w).Error.Code)
		assert.NotContains(t, w.Body.String(), "no active jobs", "the run state must not leak to a denied caller")
		assertUnchanged(t, c)
	})

	t.Run("caller without view permission gets the hidden not_found", func(t *testing.T) {
		h, c := newTerminalFixture(t)
		viewerToken := issueViewOnlyToken(t, h, urlB) // sees only cluster B

		w := agentCancelGraphRun(t, h, viewerToken, "gc-term")
		missing := agentCancelGraphRun(t, h, viewerToken, "no-such-run")

		require.Equal(t, http.StatusNotFound, w.Code, "body: %s", w.Body.String())
		assert.Equal(t, missing.Body.String(), w.Body.String(), "hidden must equal missing")
		assertUnchanged(t, c)
	})

	t.Run("authorized owner gets the benign no-op", func(t *testing.T) {
		h, c := newTerminalFixture(t)
		token := issueCIBotToken(t, h)

		w := agentCancelGraphRun(t, h, token, "gc-term")

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentCancelGraphRunResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Zero(t, resp.Requested)
		assert.Contains(t, resp.Message, "no active jobs")
		assertUnchanged(t, c)
	})
}
