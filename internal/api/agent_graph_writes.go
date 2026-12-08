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

// Typed agent facade handlers for graph-run writes.
//
// Three routes are served (all POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/graph-runs/start-workflow (krkn_run_workflow)
//	POST /api/v1/agent/graph-runs/replay         (krkn_replay_graph_run)
//	POST /api/v1/agent/graph-runs/delete         (krkn_delete_graph_run)
//
// All handlers reuse the common facade pattern: authenticate, decode the typed
// Agent<Op>Request, invoke the existing mcpBackend write method in-process
// with the mcpClient Principal, convert the output field-for-field and encode it
// bare as 200. There is no approval gate and no approvalReference
// field; authorization is the existing mcpClient/group/cluster/ownership model
// enforced inside the backend. Writes are never auto-retried by this facade,
// and a denied write mutates nothing.
//
// run-workflow rechecks workflow availability plus per-target run permission
// (scoring enabled without a resiliencyBaseline is rejected), with the same
// 1-64 character idempotencyKey syntax as run-scenario. Graph replay replays the original
// graph server-side — reconstruction never leaks stored node env to the
// caller — with an optional fresh targetRequestId. Graph-run delete requires
// OwnerUserID=mcpclient:<name> ownership plus cancel permission on every
// declared target; hidden runs render the indistinguishable 404 envelope
// and visible non-owned runs render 403.
package api

import (
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// AgentRunWorkflow serves POST /api/v1/agent/graph-runs/start-workflow
// (krkn_run_workflow). All 10 request fields are mirrored exactly into
// the backend input — including the targetClusters map and the pointer
// fields — and scoring headers are built internally from the typed fields;
// arbitrary caller headers are never accepted.
func (h *Handler) AgentRunWorkflow(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentRunWorkflowRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if agentRejectInvalid(w, r, agentValidateTargetRequestID(req.TargetRequestID)) {
		return
	}

	in := mcpserver.RunWorkflowInput{
		WorkflowID:             req.WorkflowID,
		TargetRequestID:        req.TargetRequestID,
		TargetClusters:         req.TargetClusters,
		Categories:             req.Categories,
		CloudCredentialRef:     req.CloudCredentialRef,
		MaxRetries:             req.MaxRetries,
		ResiliencyScoreEnabled: req.ResiliencyScoreEnabled,
		ResiliencyBaseline:     req.ResiliencyBaseline,
		ResiliencyMountPath:    req.ResiliencyMountPath,
		IdempotencyKey:         req.IdempotencyKey,
	}
	out, err := (&mcpBackend{h: h}).RunWorkflow(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentRunStartedOutputFrom(out))
}

// AgentReplayGraphRun serves POST /api/v1/agent/graph-runs/replay
// (krkn_replay_graph_run). The original graph must be visible; the
// owning mcpClient may additionally supply a fresh targetRequestId when the
// original target resolution fails (a non-owner then sees the hidden 404).
// The graph is reconstructed server-side and its stored contents are never
// echoed back. There is no idempotencyKey — no automatic replay retries.
func (h *Handler) AgentReplayGraphRun(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentReplayGraphRunRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if agentRejectInvalid(w, r, agentValidateTargetRequestID(req.TargetRequestID)) {
		return
	}

	in := mcpserver.ReplayGraphRunInput{
		GraphRunName:    req.GraphRunName,
		TargetRequestID: req.TargetRequestID,
	}
	out, err := (&mcpBackend{h: h}).ReplayGraphRun(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentRunStartedOutputFrom(out))
}

// AgentDeleteGraphRun serves POST /api/v1/agent/graph-runs/delete
// (krkn_delete_graph_run). Visibility is checked before ownership: a
// run the mcpClient cannot see renders the same indistinguishable 404 envelope
// as a missing run, while a visible run owned by someone else renders 403.
// Deletion additionally requires cancel permission on every declared
// target; an unresolvable target URL denies.
func (h *Handler) AgentDeleteGraphRun(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentDeleteGraphRunRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.GraphRunRefInput{GraphRunName: req.GraphRunName}
	out, err := (&mcpBackend{h: h}).DeleteGraphRun(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentActionOutputFrom(out))
}
