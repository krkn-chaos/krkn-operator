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

// Facade tests for the workflow write routes (create/update/delete).
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// issueObserverToken issues a token for a second fixture mcpClient, used to
// prove read-only group members cannot mutate workflows they can read.
func issueObserverToken(t *testing.T, h *Handler) string {
	t.Helper()
	issued, err := h.mcpClientTokens.Issue(context.Background(), "ci-observer")
	require.NoError(t, err)
	return issued.Token
}

// agentWorkflowGet fetches a workflow through the workflow get facade route.
func agentWorkflowGet(t *testing.T, h *Handler, token, workflowID string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.AgentGetWorkflow(w, agentDiscoveryPost(AgentWorkflowGetPath, token,
		`{"workflowId":"`+workflowID+`"}`))
	return w
}

// singleNodeGraphJSON is a minimal valid one-node workflow graph.
const singleNodeGraphJSON = `{"node-1":{"scenario":{"name":"s1","private":false}}}`

// createWorkflowBody builds a workflow create request body.
func createWorkflowBody(name, graph string, extra string) string {
	body := `{"workflowName":"` + name + `","description":"first","graph":` + graph
	if extra != "" {
		body += "," + extra
	}
	return body + `}`
}

// TestAgentWorkflowCrudCycle covers the create/update/delete happy path: the created
// workflowId is usable by the existing workflow get tool, omitted categories are
// preserved on update, an explicit empty list clears them, and delete removes
// the template.
func TestAgentWorkflowCrudCycle(t *testing.T) {
	// A public category CR so "chaos" renders as a visible category (the workflow get
	// get filters categories to KrknCategory resources the caller can view).
	chaosCategory := &krknv1alpha1.KrknCategory{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "chaos",
			Namespace: "default",
			Labels:    map[string]string{"categories.krkn.krkn-chaos.dev/available-to-all": "true"},
		},
	}
	h := newMCPGraphsTestHandler(t, chaosCategory)
	token := issueCIBotToken(t, h)

	// Create.
	w := httptest.NewRecorder()
	h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, token,
		createWorkflowBody("cycle-wf", singleNodeGraphJSON, `"groups":["sre"],"categories":["chaos"]`)))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var created AgentCreateWorkflowResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	require.NotEmpty(t, created.WorkflowID)

	// Get (ID usable by the existing read tool).
	w = agentWorkflowGet(t, h, token, created.WorkflowID)
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var got AgentGetWorkflowResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, "cycle-wf", got.WorkflowName)
	assert.Equal(t, []string{"chaos"}, got.Categories)
	require.Len(t, got.Nodes, 1)

	// Update with categories omitted (nil): the assignment is preserved.
	w = httptest.NewRecorder()
	h.AgentUpdateWorkflow(w, agentDiscoveryPost(AgentWorkflowUpdatePath, token,
		`{"workflowId":"`+created.WorkflowID+`","workflowName":"cycle-wf","description":"second","graph":`+singleNodeGraphJSON+`,"groups":["sre"]}`))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	w = agentWorkflowGet(t, h, token, created.WorkflowID)
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, "second", got.Description, "description must be updated")
	assert.Equal(t, []string{"chaos"}, got.Categories, "omitted categories must be preserved")

	// Update with an explicit empty categories list: the assignment is cleared.
	w = httptest.NewRecorder()
	h.AgentUpdateWorkflow(w, agentDiscoveryPost(AgentWorkflowUpdatePath, token,
		`{"workflowId":"`+created.WorkflowID+`","workflowName":"cycle-wf","graph":`+singleNodeGraphJSON+`,"categories":[],"groups":["sre"]}`))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	w = agentWorkflowGet(t, h, token, created.WorkflowID)
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	// Decode into a fresh value: categories is omitempty, so a reused struct
	// would keep the previous decode's value when the field is absent.
	var cleared AgentGetWorkflowResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &cleared))
	assert.Empty(t, cleared.Categories, "explicit empty categories must clear the assignment")

	// Delete, then the workflow is a hidden not-found.
	w = httptest.NewRecorder()
	h.AgentDeleteWorkflow(w, agentDiscoveryPost(AgentWorkflowDeletePath, token,
		`{"workflowId":"`+created.WorkflowID+`"}`))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	w = agentWorkflowGet(t, h, token, created.WorkflowID)
	assert.Equal(t, http.StatusNotFound, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeNotFound, env.Error.Code)
}

// TestAgentWorkflowCreateRejectsCyclicGraph proves a cyclic DAG is rejected
// and nothing is created.
func TestAgentWorkflowCreateRejectsCyclicGraph(t *testing.T) {
	h := newMCPGraphsTestHandler(t)
	token := issueCIBotToken(t, h)

	cyclic := `{"node-a":{"scenario":{"name":"s1","private":false},"depends_on":"node-b"},` +
		`"node-b":{"scenario":{"name":"s2","private":false},"depends_on":"node-a"}}`
	w := httptest.NewRecorder()
	h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, token,
		createWorkflowBody("cyclic-wf", cyclic, "")))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeInvalidArgument, env.Error.Code)

	list := httptest.NewRecorder()
	h.AgentListWorkflows(list, agentDiscoveryPost(AgentWorkflowsListPath, token, "{}"))
	require.Equal(t, http.StatusOK, list.Code)
	var resp AgentListWorkflowsResponse
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &resp))
	assert.Empty(t, resp.Workflows, "no workflow may be created from a cyclic graph")
}

// TestAgentWorkflowRejectsInvalidNodes proves create and update reject a node
// without a complete scenario reference with 400 invalid_argument (including a
// scenario ref missing private, which previously surfaced as conflict) and
// that nothing is created or changed.
func TestAgentWorkflowRejectsInvalidNodes(t *testing.T) {
	graphs := map[string]string{
		"legacy name only":         `{"n1":{"name":"x"}}`,
		"no scenario":              `{"n1":{}}`,
		"scenario missing name":    `{"n1":{"scenario":{"private":false}}}`,
		"scenario missing private": `{"n1":{"scenario":{"name":"x"}}}`,
	}
	for name, graph := range graphs {
		t.Run(name, func(t *testing.T) {
			h := newMCPGraphsTestHandler(t)
			token := issueCIBotToken(t, h)

			w := httptest.NewRecorder()
			h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, token,
				createWorkflowBody("bad-wf", graph, `"groups":["sre"]`)))
			require.Equal(t, http.StatusBadRequest, w.Code, "body: %s", w.Body.String())
			assert.Equal(t, CodeInvalidArgument, decodeAgentEnvelope(t, w).Error.Code)

			// A second identical request must still be a validation 400, never
			// a duplicate-name conflict: the first one created nothing.
			w = httptest.NewRecorder()
			h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, token,
				createWorkflowBody("bad-wf", graph, `"groups":["sre"]`)))
			assert.Equal(t, http.StatusBadRequest, w.Code)

			list := httptest.NewRecorder()
			h.AgentListWorkflows(list, agentDiscoveryPost(AgentWorkflowsListPath, token, "{}"))
			require.Equal(t, http.StatusOK, list.Code)
			var resp AgentListWorkflowsResponse
			require.NoError(t, json.Unmarshal(list.Body.Bytes(), &resp))
			assert.Empty(t, resp.Workflows, "rejected create must not create a workflow")
		})
	}

	t.Run("update", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)
		w := httptest.NewRecorder()
		h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, token,
			createWorkflowBody("upd-wf", singleNodeGraphJSON, `"groups":["sre"]`)))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var created AgentCreateWorkflowResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))

		w = httptest.NewRecorder()
		h.AgentUpdateWorkflow(w, agentDiscoveryPost(AgentWorkflowUpdatePath, token,
			`{"workflowId":"`+created.WorkflowID+`","workflowName":"upd-wf","graph":{"n1":{"name":"x"}},"groups":["sre"]}`))
		require.Equal(t, http.StatusBadRequest, w.Code, "body: %s", w.Body.String())
		assert.Equal(t, CodeInvalidArgument, decodeAgentEnvelope(t, w).Error.Code)

		w = agentWorkflowGet(t, h, token, created.WorkflowID)
		require.Equal(t, http.StatusOK, w.Code)
		var got AgentGetWorkflowResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		assert.Equal(t, "first", got.Description, "rejected update must not change the workflow")
	})
}

// TestAgentWorkflowCreateForeignGroupDenied proves a group reference the
// mcpClient does not belong to is denied (mapped to forbidden;
// the operator renders it as 400 with a fixed message) and nothing is
// created.
func TestAgentWorkflowCreateForeignGroupDenied(t *testing.T) {
	h := newMCPGraphsTestHandler(t)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, token,
		createWorkflowBody("foreign-wf", singleNodeGraphJSON, `"groups":["ops"]`)))
	assert.Equal(t, http.StatusForbidden, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeForbidden, env.Error.Code)

	list := httptest.NewRecorder()
	h.AgentListWorkflows(list, agentDiscoveryPost(AgentWorkflowsListPath, token, "{}"))
	require.Equal(t, http.StatusOK, list.Code)
	var resp AgentListWorkflowsResponse
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &resp))
	assert.Empty(t, resp.Workflows, "denied create must not create a workflow")
}

// TestAgentWorkflowReadOnlyMemberCannotMutate covers workflow update and delete: a
// group member can READ the workflow but update and delete are denied
// with 403 and no mutation occurs. Recorded actual operator behavior: the
// non-owner denial surfaces as a 500 with a fixed ownership message inside the
// operator; the facade maps it to forbidden.
func TestAgentWorkflowReadOnlyMemberCannotMutate(t *testing.T) {
	observer := mcpClientFixture("ci-observer", false)
	observer.Labels = map[string]string{"group.krkn.krkn-chaos.dev/sre": "true"}
	h := newMCPGraphsTestHandler(t, observer)
	ownerToken := issueCIBotToken(t, h)
	observerToken := issueObserverToken(t, h)

	w := httptest.NewRecorder()
	h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, ownerToken,
		createWorkflowBody("shared-wf", singleNodeGraphJSON, `"groups":["sre"]`)))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var created AgentCreateWorkflowResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))

	// The group member can read.
	w = agentWorkflowGet(t, h, observerToken, created.WorkflowID)
	require.Equal(t, http.StatusOK, w.Code, "group member must be able to read")

	// But not update... (the body keeps the sre group assignment, which the
	// observer may reference, so the denial is the ownership check itself)
	w = httptest.NewRecorder()
	h.AgentUpdateWorkflow(w, agentDiscoveryPost(AgentWorkflowUpdatePath, observerToken,
		`{"workflowId":"`+created.WorkflowID+`","workflowName":"shared-wf","description":"hijacked","graph":`+singleNodeGraphJSON+`,"groups":["sre"]}`))
	assert.Equal(t, http.StatusForbidden, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeForbidden, env.Error.Code)

	// ...and not delete.
	w = httptest.NewRecorder()
	h.AgentDeleteWorkflow(w, agentDiscoveryPost(AgentWorkflowDeletePath, observerToken,
		`{"workflowId":"`+created.WorkflowID+`"}`))
	assert.Equal(t, http.StatusForbidden, w.Code)
	env = decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeForbidden, env.Error.Code)

	// No mutation occurred: the owner still reads the original description.
	w = agentWorkflowGet(t, h, ownerToken, created.WorkflowID)
	require.Equal(t, http.StatusOK, w.Code)
	var got AgentGetWorkflowResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, "first", got.Description)
}

// TestAgentWorkflowUpdateRejectsCyclicGraph proves re-validation on update.
func TestAgentWorkflowUpdateRejectsCyclicGraph(t *testing.T) {
	h := newMCPGraphsTestHandler(t)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, token,
		createWorkflowBody("upd-wf", singleNodeGraphJSON, `"groups":["sre"]`)))
	require.Equal(t, http.StatusOK, w.Code)
	var created AgentCreateWorkflowResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))

	cyclic := `{"node-a":{"scenario":{"name":"s1","private":false},"depends_on":"node-b"},` +
		`"node-b":{"scenario":{"name":"s2","private":false},"depends_on":"node-a"}}`
	w = httptest.NewRecorder()
	h.AgentUpdateWorkflow(w, agentDiscoveryPost(AgentWorkflowUpdatePath, token,
		`{"workflowId":"`+created.WorkflowID+`","workflowName":"upd-wf","graph":`+cyclic+`}`))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeInvalidArgument, env.Error.Code)

	// The stored graph is unchanged.
	w = agentWorkflowGet(t, h, token, created.WorkflowID)
	require.Equal(t, http.StatusOK, w.Code)
	var got AgentGetWorkflowResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.Len(t, got.Nodes, 1)
}

// TestAgentWorkflowMutateMissingAndNonWorkflow covers the fail-closed
// reference checks: a missing/hidden workflow is not_found and a non-workflow
// file ID is invalid_argument, before any mutation is dispatched.
func TestAgentWorkflowMutateMissingAndNonWorkflow(t *testing.T) {
	nonWorkflow := workflowConfigMap("file-generic", nil, true)
	nonWorkflow.Labels["files.krkn.krkn-chaos.dev/file-purpose"] = "krkn-ai-config"
	h := newMCPGraphsTestHandler(t, nonWorkflow)
	token := issueCIBotToken(t, h)

	for _, op := range []struct {
		name string
		call func(*Handler, *http.Request) *httptest.ResponseRecorder
	}{
		{"update", func(h *Handler, r *http.Request) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			h.AgentUpdateWorkflow(w, r)
			return w
		}},
		{"delete", func(h *Handler, r *http.Request) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			h.AgentDeleteWorkflow(w, r)
			return w
		}},
	} {
		t.Run(op.name+" missing workflow is not_found", func(t *testing.T) {
			w := op.call(h, agentDiscoveryPost(AgentWorkflowUpdatePath, token,
				`{"workflowId":"no-such-wf","workflowName":"x","graph":`+singleNodeGraphJSON+`}`))
			assert.Equal(t, http.StatusNotFound, w.Code)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeNotFound, env.Error.Code)
		})
	}

	w := httptest.NewRecorder()
	h.AgentDeleteWorkflow(w, agentDiscoveryPost(AgentWorkflowDeletePath, token,
		`{"workflowId":"file-generic"}`))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeInvalidArgument, env.Error.Code)
}

// TestAgentWorkflowCreateEmptyDraftAllowed records the empty-draft vs
// runnable-graph distinction: an EMPTY graph is a valid
// work-in-progress saved template (workflows.ValidateWorkflowGraph explicitly
// allows it), but the same empty graph is rejected by direct graph-run
// creation (direct graph-run creation requires a non-empty runnable graph).
func TestAgentWorkflowCreateEmptyDraftAllowed(t *testing.T) {
	h := newMCPGraphsTestHandler(t)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, token,
		createWorkflowBody("draft-wf", `{}`, `"groups":["sre"]`)))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var created AgentCreateWorkflowResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))

	w = agentWorkflowGet(t, h, token, created.WorkflowID)
	require.Equal(t, http.StatusOK, w.Code)
	var got AgentGetWorkflowResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Empty(t, got.Nodes, "empty draft must be stored with no nodes")
}

// TestAgentWorkflowWritesAuth covers the method and auth gates.
func TestAgentWorkflowWritesAuth(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		w := httptest.NewRecorder()
		h.AgentCreateWorkflow(w, agentDiscoveryPost(AgentWorkflowCreatePath, "", "{}"))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("non-POST method is rejected", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)
		r := agentDiscoveryPost(AgentWorkflowDeletePath, token, "{}")
		r.Method = http.MethodGet
		w := httptest.NewRecorder()
		h.AgentDeleteWorkflow(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})
}
