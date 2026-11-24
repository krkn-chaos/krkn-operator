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

// Typed agent facade handlers for graph run reads.
//
// Two routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/graph-runs/list (krkn_list_graph_runs)
//	POST /api/v1/agent/graph-runs/get  (krkn_get_graph_run)
//
// Both mirror the backend's EXISTING visibility-filtered projections
// exactly: the list projection clears Nodes/Definition/ResiliencyScores
// while keeping the global summary counts; the full projection keeps node
// identities/statuses and the global summary, clears node messages on
// partial views, and redacts definitions to env keys and volume references.
// The converters below never re-expose filtered fields.
package api

import (
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// AgentListGraphRuns serves POST /api/v1/agent/graph-runs/list
// (krkn_list_graph_runs). Pagination is clamped in the backend
// (limit<=0->20, >100->100, offset<0->0); Total counts visible runs after
// filters.
func (h *Handler) AgentListGraphRuns(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentListGraphRunsRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.ListGraphRunsInput{
		Phase:     req.Phase,
		OwnedByMe: req.OwnedByMe,
		Limit:     req.Limit,
		Offset:    req.Offset,
	}
	out, err := (&mcpBackend{h: h}).ListGraphRuns(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	graphRuns := make([]AgentGraphRunOutput, 0, len(out.GraphRuns))
	for _, gr := range out.GraphRuns {
		graphRuns = append(graphRuns, agentGraphRunOutputFrom(gr))
	}
	writeJSON(w, http.StatusOK, AgentListGraphRunsResponse{
		GraphRuns: graphRuns,
		Total:     out.Total,
		Limit:     out.Limit,
		Offset:    out.Offset,
	})
}

// AgentGetGraphRun serves POST /api/v1/agent/graph-runs/get
// (krkn_get_graph_run). Missing or hidden graph runs are
// indistinguishable not-founds (AgentHiddenNotFound).
func (h *Handler) AgentGetGraphRun(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentGetGraphRunRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.GraphRunRefInput{GraphRunName: req.GraphRunName}
	out, err := (&mcpBackend{h: h}).GetGraphRun(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentGraphRunOutputFrom(out))
}

// agentGraphRunOutputFrom converts one backend graph run projection to the
// facade DTO (field-for-field mirror: the visible target-cluster map, the
// global summary counts, and whatever nodes/definitions/scores the backend
// visibility filter produced are preserved exactly, never recomputed here).
func agentGraphRunOutputFrom(out mcpserver.GraphRunOutput) AgentGraphRunOutput {
	nodes := make([]AgentGraphNodeStatusOutput, 0, len(out.Nodes))
	for _, n := range out.Nodes {
		nodes = append(nodes, AgentGraphNodeStatusOutput{
			NodeID:         n.NodeID,
			NodeName:       n.NodeName,
			Phase:          n.Phase,
			ScenarioRunRef: n.ScenarioRunRef,
			DependsOn:      n.DependsOn,
			Message:        n.Message,
		})
	}
	definition := make([]AgentGraphNodeDefinitionOutput, 0, len(out.Definition))
	for _, d := range out.Definition {
		definition = append(definition, AgentGraphNodeDefinitionOutput{
			NodeID:             d.NodeID,
			Name:               d.Name,
			ScenarioName:       d.ScenarioName,
			RegistryName:       d.RegistryName,
			Private:            d.Private,
			EnvKeys:            d.EnvKeys,
			Volumes:            d.Volumes,
			DependsOn:          d.DependsOn,
			CloudCredentialRef: d.CloudCredentialRef,
			ResiliencyWeight:   d.ResiliencyWeight,
		})
	}
	scores := make([]AgentGraphScoreOutput, 0, len(out.ResiliencyScores))
	for _, s := range out.ResiliencyScores {
		scores = append(scores, AgentGraphScoreOutput{
			ProviderName: s.ProviderName,
			ClusterName:  s.ClusterName,
			Calculated:   s.Calculated,
			Baseline:     s.Baseline,
			Status:       s.Status,
		})
	}
	return AgentGraphRunOutput{
		Name:             out.Name,
		Phase:            out.Phase,
		OwnerID:          out.OwnerID,
		TargetRequestID:  out.TargetRequestID,
		CreatedAt:        out.CreatedAt,
		StartTime:        out.StartTime,
		CompletionTime:   out.CompletionTime,
		PartialView:      out.PartialView,
		TargetClusters:   out.TargetClusters,
		Summary:          agentGraphSummaryOutputFrom(out.Summary),
		Nodes:            nodes,
		Definition:       definition,
		ResiliencyScores: scores,
	}
}

// agentGraphSummaryOutputFrom mirrors the global node-count summary.
func agentGraphSummaryOutputFrom(out mcpserver.GraphSummaryOutput) AgentGraphSummaryOutput {
	return AgentGraphSummaryOutput{
		TotalNodes:     out.TotalNodes,
		CompletedNodes: out.CompletedNodes,
		RunningNodes:   out.RunningNodes,
		FailedNodes:    out.FailedNodes,
		PendingNodes:   out.PendingNodes,
	}
}
