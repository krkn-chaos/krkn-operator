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

// Typed agent facade handlers for scenario-run destructive writes.
//
// Two routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/scenario-runs/cancel-job (krkn_cancel_job)
//	POST /api/v1/agent/scenario-runs/delete     (krkn_delete_scenario_run)
//
// Both handlers reuse the common facade pattern: authenticate, decode the typed
// Agent<Op>Request, invoke the existing mcpBackend write method in-process
// with the mcpClient Principal, convert the output field-for-field and encode it
// bare as 200. There is no approval gate and no approvalReference
// field; authorization is the existing mcpClient/group/cluster model enforced
// inside the backend (cancel-job checks cancel on that job's cluster, delete performs
// complete deletion including jobs via DeleteScenarioRunComplete, rechecking
// cancel on every nonempty job cluster URL). Writes are never auto-retried
// by this facade, and a denied write mutates nothing.
//
// Both responses acknowledge the REQUEST, not its completion: an accepted
// cancellation is not a cancelled job, and a delete message is not proof of
// CR/jobs cleanup on its own.
package api

import (
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// AgentCancelJob serves POST /api/v1/agent/scenario-runs/cancel-job
// (krkn_cancel_job). The run must be visible and the job must belong to
// it; the backend then checks cancel permission on that job's cluster only —
// this is not a global delete permission. Authorization runs before the state
// check: a job already in a terminal phase (Succeeded, Cancelled,
// MaxRetriesExceeded) is a 409 conflict for an authorized caller.
func (h *Handler) AgentCancelJob(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentCancelJobRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.CancelJobInput{
		ScenarioRunName: req.ScenarioRunName,
		JobID:           req.JobID,
	}
	out, err := (&mcpBackend{h: h}).CancelJob(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentActionOutputFrom(out))
}

// AgentDeleteScenarioRun serves POST /api/v1/agent/scenario-runs/delete
// (krkn_delete_scenario_run). This is the COMPLETE deletion path
// (DeleteScenarioRunComplete, including jobs), not the legacy view-only
// delete: the backend rechecks cancel permission on every nonempty job
// cluster URL, skipping empty URLs exactly as the existing helper does.
func (h *Handler) AgentDeleteScenarioRun(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentDeleteCompleteScenarioRunRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.ScenarioRunRefInput{ScenarioRunName: req.ScenarioRunName}
	out, err := (&mcpBackend{h: h}).DeleteCompleteScenarioRun(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentActionOutputFrom(out))
}
