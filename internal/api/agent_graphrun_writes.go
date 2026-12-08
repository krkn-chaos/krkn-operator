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

// Typed agent facade handlers for direct graph-run creation and graph-run
// cancellation.
//
// Two routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/graph-runs/create (krkn_run_graph, direct)
//	POST /api/v1/agent/graph-runs/cancel  (krkn_cancel_graph_run)
//
// direct graph-run create submits a graph directly (no saved template) through the existing
// POST /api/v1/graphruns machinery: the operator authorizes every target
// before creating anything, so a mixed-target denial writes nothing. The
// X-Resiliency-* headers are never exposed (scoring stays console-only).
//
// graph-run cancel is FACADE-COMPOSED: no graph-level cancellation endpoint exists, so
// the backend prechecks visibility and per-job cancel permission on every
// active child job's cluster (a denial aborts before the first write) and
// then fans the existing per-job cancellation out, returning per-job results
// on partial failure. Cancellation, deletion and rollback stay separate, and
// the run record remains available after cancellation.
package api

import (
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// AgentCreateGraphRun serves POST /api/v1/agent/graph-runs/create
// (krkn_run_graph, direct submission without a saved template).
func (h *Handler) AgentCreateGraphRun(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentCreateGraphRunRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	// Validate before anything is created: every node needs a complete
	// scenario reference and the target request ID must be well formed.
	if agentRejectInvalid(w, r, agentValidateGraphNodes(req.Graph)) ||
		agentRejectInvalid(w, r, agentValidateTargetRequestID(req.TargetRequestID)) {
		return
	}

	out, err := (&mcpBackend{h: h}).CreateGraphRunDirect(r.Context(), mcpClient.Principal(), GraphRunCreateRequest{
		Graph:              agentGraphToAPI(req.Graph),
		TargetRequestID:    req.TargetRequestID,
		TargetClusters:     req.TargetClusters,
		Categories:         req.Categories,
		CloudCredentialRef: req.CloudCredentialRef,
		MaxRetries:         req.MaxRetries,
	})
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, AgentCreateGraphRunResponse{
		Kind: out.Kind,
		Name: out.Name,
		Jobs: agentStartedJobsFrom(out.Jobs),
	})
}

// AgentCancelGraphRun serves POST /api/v1/agent/graph-runs/cancel
// (krkn_cancel_graph_run). The response acknowledges per-job
// cancellation REQUESTS, not their completion.
func (h *Handler) AgentCancelGraphRun(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentCancelGraphRunRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	out, err := (&mcpBackend{h: h}).CancelGraphRun(r.Context(), mcpClient.Principal(), req.GraphRunName)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	jobs := make([]AgentJobCancelResultOutput, 0, len(out.Jobs))
	for _, job := range out.Jobs {
		jobs = append(jobs, AgentJobCancelResultOutput(job))
	}
	writeJSON(w, http.StatusOK, AgentCancelGraphRunResponse{
		GraphRunName: out.GraphRunName,
		Phase:        out.Phase,
		Message:      out.Message,
		Jobs:         jobs,
		Requested:    out.Requested,
		Accepted:     out.Accepted,
		Failed:       out.Failed,
	})
}

// agentStartedJobsFrom converts backend started-job placeholders to the
// facade DTO.
func agentStartedJobsFrom(jobs []mcpserver.StartedJobOutput) []AgentStartedJobOutput {
	if len(jobs) == 0 {
		return nil
	}
	out := make([]AgentStartedJobOutput, 0, len(jobs))
	for _, job := range jobs {
		out = append(out, AgentStartedJobOutput{
			ClusterName: job.ClusterName,
			JobID:       job.JobID,
			Status:      job.Status,
			Success:     job.Success,
			Error:       job.Error,
		})
	}
	return out
}
