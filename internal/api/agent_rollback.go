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

// Typed agent facade handlers for run-scoped rollback eligibility and
// trigger.
//
// Two routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/scenario-runs/rollback-availability (krkn_get_rollback_eligibility)
//	POST /api/v1/agent/scenario-runs/rollback              (krkn_trigger_rollback)
//
// Both handlers reuse the established facade pattern: authenticate, decode
// the typed request, then dispatch IN-PROCESS to the operator's existing
// job-scoped rollback lifecycle (HandleScenarioRollback, rollback_handlers.go)
// as the mcpClient principal. The facade first binds the request to a run the
// caller can view (getVisibleScenarioRun); the operator handler then enforces
// the real authorization (ActionView for eligibility, ActionRun for the
// trigger, checked on the job's cluster only) and RECHECKS eligibility at
// execution. The trigger creates exactly one KrknScenarioRun rollback attempt
// via the operator's deterministic attempt-name + identity-recheck logic; it
// is never auto-retried, a denied trigger mutates nothing, and no admin-wide
// restore (Backup/Restore) is involved. Rollback stays fully separate from
// the cancel-job and scenario-run delete facade routes.
package api

import (
	"context"
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// agentRollbackInput identifies one job attempt of a scenario run for the
// rollback eligibility probe and trigger.
type agentRollbackInput struct {
	ScenarioRunName string
	JobID           string
}

// AgentGetRollbackAvailability serves POST
// /api/v1/agent/scenario-runs/rollback-availability. Read-only
// eligibility probe: the run must be visible to the caller; the response
// mirrors RollbackAvailability's allowlisted fields (jobId, state,
// canExecute, rollbackRunName, message).
func (h *Handler) AgentGetRollbackAvailability(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentRollbackAvailabilityRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	out, err := (&mcpBackend{h: h}).GetRollbackAvailability(r.Context(), mcpClient.Principal(),
		agentRollbackInput{ScenarioRunName: req.ScenarioRunName, JobID: req.JobID})
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentRollbackAvailabilityFrom(out))
}

// AgentTriggerRollback serves POST /api/v1/agent/scenario-runs/rollback
// (krkn_trigger_rollback). Triggers the existing job-scoped rollback lifecycle: the request
// is bound to a run the caller can view, the operator rechecks eligibility
// (active attempt, retained files, registry/kubeconfig/inspector image) at
// execution, and the response carries the created rollback run reference for
// tracking via the existing run get/list tools.
func (h *Handler) AgentTriggerRollback(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentTriggerRollbackRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	out, err := (&mcpBackend{h: h}).TriggerRollback(r.Context(), mcpClient.Principal(),
		agentRollbackInput{ScenarioRunName: req.ScenarioRunName, JobID: req.JobID})
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentRollbackAvailabilityFrom(out))
}

// GetRollbackAvailability returns rollback eligibility for one job attempt of
// a run visible to the principal. It dispatches the operator's GET branch of
// HandleScenarioRollback in-process as the mcpClient; hidden runs and hidden
// jobs are indistinguishable not-founds.
func (b *mcpBackend) GetRollbackAvailability(ctx context.Context, p mcpserver.Principal, in agentRollbackInput) (RollbackAvailability, error) {
	return b.dispatchRollback(ctx, p, in, false)
}

// TriggerRollback starts a rollback attempt for one job attempt of a run
// visible to the principal. It dispatches the operator's POST branch of
// HandleScenarioRollback in-process as the mcpClient; eligibility is
// rechecked there and a denial creates nothing.
func (b *mcpBackend) TriggerRollback(ctx context.Context, p mcpserver.Principal, in agentRollbackInput) (RollbackAvailability, error) {
	return b.dispatchRollback(ctx, p, in, true)
}

// dispatchRollback is the shared in-process dispatch over the operator's
// rollback lifecycle. The visibility precheck binds the request to a run the
// mcpClient can view (hidden = not_found before any probe or write). Write
// denials on the trigger are rendered with the generic forbidden message.
func (b *mcpBackend) dispatchRollback(ctx context.Context, p mcpserver.Principal, in agentRollbackInput, trigger bool) (RollbackAvailability, error) {
	if _, err := b.getVisibleScenarioRun(ctx, p, in.ScenarioRunName); err != nil {
		return RollbackAvailability{}, err
	}

	method := http.MethodGet
	if trigger {
		method = http.MethodPost
	}
	// The path mirrors the operator route shape; the handler closure carries
	// the run/job identity directly.
	path := ScenariosRunPath + "/" + in.ScenarioRunName + "/rollback/" + in.JobID
	handler := func(w http.ResponseWriter, r *http.Request) {
		b.h.HandleScenarioRollback(w, r, in.ScenarioRunName, in.JobID)
	}
	res, err := b.h.dispatchAsMCPClient(ctx, p.MCPClientName, method, path, nil, nil, nil, handler)
	if err != nil {
		return RollbackAvailability{}, errMCPInternal()
	}
	if trigger {
		err = backendErrorFromWriteDispatch(res)
	} else {
		err = backendErrorFromDispatch(res)
	}
	if err != nil {
		return RollbackAvailability{}, err
	}
	var out RollbackAvailability
	if err := decodeJSON(res.Body, &out); err != nil {
		return RollbackAvailability{}, errMCPInternal()
	}
	return out, nil
}

// agentRollbackAvailabilityFrom converts the operator's RollbackAvailability
// to the facade DTO (field-for-field mirror of the allowlisted projection;
// no additional fields are introduced).
func agentRollbackAvailabilityFrom(out RollbackAvailability) AgentRollbackAvailabilityResponse {
	return AgentRollbackAvailabilityResponse{
		JobID:           out.JobID,
		State:           string(out.State),
		CanExecute:      out.CanExecute,
		RollbackRunName: out.RollbackRunName,
		Message:         out.Message,
	}
}
