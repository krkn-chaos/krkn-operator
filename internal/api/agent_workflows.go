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

// Typed agent facade handlers for workflow reads.
//
// Two routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/workflows/list (krkn_list_workflows)
//	POST /api/v1/agent/workflows/get  (krkn_get_workflow)
//
// Both dispatch in-process to the existing workflow file handlers with mcpClient
// claims. The list carries ID/name/description/nodeCount/categories only
// (never node configuration); the detail carries redacted node definitions
// (env keys and volume references, never env values or file contents).
// Inaccessible workflows are indistinguishable not-founds.
package api

import (
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// AgentListWorkflows serves POST /api/v1/agent/workflows/list
// (krkn_list_workflows). The request body is the empty object.
func (h *Handler) AgentListWorkflows(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentListWorkflowsRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	out, err := (&mcpBackend{h: h}).ListWorkflows(r.Context(), mcpClient.Principal(), struct{}{})
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	workflows := make([]AgentWorkflowSummaryOutput, 0, len(out.Workflows))
	for _, wf := range out.Workflows {
		workflows = append(workflows, AgentWorkflowSummaryOutput{
			WorkflowID:   wf.WorkflowID,
			WorkflowName: wf.WorkflowName,
			Description:  wf.Description,
			NodeCount:    wf.NodeCount,
			Categories:   wf.Categories,
		})
	}
	writeJSON(w, http.StatusOK, AgentListWorkflowsResponse{Workflows: workflows})
}

// AgentGetWorkflow serves POST /api/v1/agent/workflows/get
// (krkn_get_workflow). Missing and inaccessible workflows render the
// same hidden-not-found envelope (no existence leakage).
func (h *Handler) AgentGetWorkflow(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentGetWorkflowRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.WorkflowRefInput{WorkflowID: req.WorkflowID}
	out, err := (&mcpBackend{h: h}).GetWorkflow(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	nodes := make([]AgentGraphNodeDefinitionOutput, 0, len(out.Nodes))
	for _, n := range out.Nodes {
		nodes = append(nodes, AgentGraphNodeDefinitionOutput{
			NodeID:             n.NodeID,
			Name:               n.Name,
			ScenarioName:       n.ScenarioName,
			RegistryName:       n.RegistryName,
			Private:            n.Private,
			EnvKeys:            n.EnvKeys,
			Volumes:            n.Volumes,
			DependsOn:          n.DependsOn,
			CloudCredentialRef: n.CloudCredentialRef,
			ResiliencyWeight:   n.ResiliencyWeight,
		})
	}
	writeJSON(w, http.StatusOK, AgentWorkflowOutput{
		WorkflowID:   out.WorkflowID,
		WorkflowName: out.WorkflowName,
		Description:  out.Description,
		Categories:   out.Categories,
		Nodes:        nodes,
	})
}
