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

// Typed agent facade handlers for saved workflow create/update/delete.
//
// Three routes are served (all POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/workflows/create (krkn_create_workflow)
//	POST /api/v1/agent/workflows/update (krkn_update_workflow)
//	POST /api/v1/agent/workflows/delete (krkn_delete_workflow)
//
// Each handler follows the common facade pattern (authenticate,
// decode the typed Agent<Op>Request, invoke the existing operator workflow
// CRUD in-process with mcpClient claims, encode the result bare as 200;
// errors render the safe envelope and hidden/missing workflows are
// indistinguishable not-founds). The DTOs mirror
// the operator's Create/UpdateWorkflowRequest field for field (categories is
// nil-preserves vs explicit-[]-clears on update), ownership stays
// owner-or-admin (group membership grants read only), and returned IDs are
// usable by the existing get/run workflow tools.
package api

import (
	"net/http"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/workflows"
)

// AgentCreateWorkflow serves POST /api/v1/agent/workflows/create
// (krkn_create_workflow). The operator validates the DAG, restricts
// group assignment to the mcpClient's own group and reserves the logical
// workflow name atomically.
func (h *Handler) AgentCreateWorkflow(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentCreateWorkflowRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if agentRejectInvalid(w, r, agentValidateGraphNodes(req.Graph)) {
		return
	}

	out, err := (&mcpBackend{h: h}).CreateWorkflow(r.Context(), mcpClient.Principal(), workflows.CreateWorkflowRequest{
		WorkflowName:   req.WorkflowName,
		Description:    req.Description,
		Graph:          agentGraphToAPI(req.Graph),
		StudioLayout:   req.StudioLayout,
		Groups:         req.Groups,
		AvailableToAll: req.AvailableToAll,
		Categories:     req.Categories,
	})
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, AgentCreateWorkflowResponse{
		Message:    out.Message,
		WorkflowID: out.WorkflowID,
	})
}

// AgentUpdateWorkflow serves POST /api/v1/agent/workflows/update
// (krkn_update_workflow). Ownership is owner-or-admin, enforced inside
// the operator's updateFileInternal; categories nil preserves, [] clears.
func (h *Handler) AgentUpdateWorkflow(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentUpdateWorkflowRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if agentRejectInvalid(w, r, agentValidateGraphNodes(req.Graph)) {
		return
	}

	out, err := (&mcpBackend{h: h}).UpdateWorkflow(r.Context(), mcpClient.Principal(), req.WorkflowID, workflows.UpdateWorkflowRequest{
		WorkflowName:   req.WorkflowName,
		Description:    req.Description,
		Graph:          agentGraphToAPI(req.Graph),
		StudioLayout:   req.StudioLayout,
		Groups:         req.Groups,
		AvailableToAll: req.AvailableToAll,
		Categories:     req.Categories,
	})
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, AgentUpdateWorkflowResponse{
		Message:    out.Message,
		WorkflowID: out.WorkflowID,
	})
}

// AgentDeleteWorkflow serves POST /api/v1/agent/workflows/delete
// (krkn_delete_workflow). Deleting the template does not affect
// existing runs: runs copy the graph at creation and never reference the
// template at runtime.
func (h *Handler) AgentDeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentDeleteWorkflowRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	out, err := (&mcpBackend{h: h}).DeleteWorkflow(r.Context(), mcpClient.Principal(), req.WorkflowID)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, AgentDeleteWorkflowResponse{Message: out.Message})
}

// agentGraphToAPI converts the facade graph DTO to the operator's
// GraphScenarioNode map, field for field with identical JSON tags.
func agentGraphToAPI(graph map[string]AgentGraphScenarioNodeInput) map[string]krknv1alpha1.GraphScenarioNode {
	if graph == nil {
		return nil
	}
	out := make(map[string]krknv1alpha1.GraphScenarioNode, len(graph))
	for nodeID, node := range graph {
		converted := krknv1alpha1.GraphScenarioNode{
			Comment: node.Comment,
			Scenario: krknv1alpha1.ScenarioReference{
				Name:         node.Scenario.Name,
				Private:      node.Scenario.Private,
				RegistryName: node.Scenario.RegistryName,
			},
			Image:              node.Image,
			Name:               node.Name,
			RegistryName:       node.RegistryName,
			Env:                node.Env,
			Volumes:            node.Volumes,
			RollbackEnabled:    node.RollbackEnabled,
			ResiliencyWeight:   node.ResiliencyWeight,
			DependsOn:          node.DependsOn,
			CloudCredentialRef: node.CloudCredentialRef,
		}
		if node.Workspace != nil {
			converted.Workspace = &krknv1alpha1.WorkspaceReference{
				Name:         node.Workspace.Name,
				WorkspaceUID: node.Workspace.WorkspaceUID,
				ClaimName:    node.Workspace.ClaimName,
				ClaimUID:     node.Workspace.ClaimUID,
			}
		}
		out[nodeID] = converted
	}
	return out
}
