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

// Typed agent facade handlers for scenario-run writes.
//
// Two routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/scenario-runs/start  (krkn_run_scenario)
//	POST /api/v1/agent/scenario-runs/replay (krkn_replay_scenario_run)
//
// Both handlers reuse the common facade pattern: authenticate, decode the typed
// Agent<Op>Request, invoke the existing mcpBackend write method in-process
// with the mcpClient Principal, convert the output field-for-field and encode it
// bare as 200. There is no approval gate and no approvalReference
// field anywhere; authorization is the existing mcpClient/group/cluster/ownership
// model enforced inside the backend. Writes are never auto-retried by this
// facade, and a denied write mutates nothing (the backend authorizes before
// creating resources).
//
// Start and replay acknowledge ACCEPTANCE only: jobs are created as Pending
// placeholders and a 200 never reports successful chaos completion. The
// optional idempotencyKey (run-scenario only) is validated by the backend against the
// 1-64 character label-value syntax; replaying stored env/file contents is
// reconstructed server-side and never echoed back.
package api

import (
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// AgentRunScenario serves POST /api/v1/agent/scenario-runs/start
// (krkn_run_scenario). All 14 request fields are mirrored exactly into
// the backend input — the targetClusters map, environment map and nested
// fileReferences are never flattened. Only saved files (by UUID) and saved
// registries (by name) can be referenced; inline secrets are not accepted.
func (h *Handler) AgentRunScenario(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentRunScenarioRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if agentRejectInvalid(w, r, agentValidateTargetRequestID(req.TargetRequestID)) {
		return
	}

	in := mcpserver.RunScenarioInput{
		TargetRequestID:         req.TargetRequestID,
		TargetClusters:          req.TargetClusters,
		ScenarioName:            req.ScenarioName,
		RegistryName:            req.RegistryName,
		PrivateRegistry:         req.PrivateRegistry,
		Environment:             req.Environment,
		FileReferences:          agentFileReferencesToMCP(req.FileReferences),
		CustomRunName:           req.CustomRunName,
		Categories:              req.Categories,
		MaxRetries:              req.MaxRetries,
		CloudCredentialRef:      req.CloudCredentialRef,
		ElasticsearchConfigName: req.ElasticsearchConfigName,
		ResiliencyScoreEnabled:  req.ResiliencyScoreEnabled,
		IdempotencyKey:          req.IdempotencyKey,
	}
	out, err := (&mcpBackend{h: h}).RunScenario(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentRunStartedOutputFrom(out))
}

// AgentReplayScenarioRun serves POST /api/v1/agent/scenario-runs/replay
// (krkn_replay_scenario_run). The original run must be visible to the
// mcpClient (not owner-only); the reconstructed payload is revalidated against
// the MCP client's current grants and resources. There is no idempotencyKey on
// replay — callers must not blindly retry a failed replay.
func (h *Handler) AgentReplayScenarioRun(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentReplayScenarioRunRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if agentRejectInvalid(w, r, agentValidateTargetRequestID(req.TargetRequestID)) {
		return
	}

	in := mcpserver.ReplayScenarioRunInput{
		ScenarioRunName: req.ScenarioRunName,
		TargetRequestID: req.TargetRequestID,
		CustomRunName:   req.CustomRunName,
	}
	out, err := (&mcpBackend{h: h}).ReplayScenarioRun(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentRunStartedOutputFrom(out))
}

// agentFileReferencesToMCP converts facade file references to the backend
// input type (field-for-field; no contents are or can be referenced).
func agentFileReferencesToMCP(refs []AgentFileReferenceInput) []mcpserver.FileReferenceInput {
	if len(refs) == 0 {
		return nil
	}
	out := make([]mcpserver.FileReferenceInput, 0, len(refs))
	for _, ref := range refs {
		out = append(out, mcpserver.FileReferenceInput{
			FileID:    ref.FileID,
			MountPath: ref.MountPath,
		})
	}
	return out
}

// agentRunStartedOutputFrom converts a backend run-started output to the
// facade DTO (field-for-field mirror; no credential or env material exists
// in either). A start acknowledges acceptance, never completion.
func agentRunStartedOutputFrom(out mcpserver.RunStartedOutput) AgentRunStartedOutput {
	jobs := make([]AgentStartedJobOutput, 0, len(out.Jobs))
	for _, j := range out.Jobs {
		jobs = append(jobs, AgentStartedJobOutput{
			ClusterName: j.ClusterName,
			JobID:       j.JobID,
			Status:      j.Status,
			Success:     j.Success,
			Error:       j.Error,
		})
	}
	return AgentRunStartedOutput{
		Kind: out.Kind,
		Name: out.Name,
		Jobs: jobs,
	}
}

// agentActionOutputFrom converts a backend cancel/delete output to the
// facade DTO (field-for-field mirror).
func agentActionOutputFrom(out mcpserver.ActionOutput) AgentActionOutput {
	return AgentActionOutput{Message: out.Message}
}
