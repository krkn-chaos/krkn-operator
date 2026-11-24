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

// Typed agent facade handlers for scenario run reads.
//
// Two routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/scenario-runs/list (krkn_list_scenario_runs)
//	POST /api/v1/agent/scenario-runs/get  (krkn_get_scenario_run)
//
// Both delegate to the existing mcpBackend methods with the mcpClient Principal
// and mirror the backend output field for field. All visibility filtering
// (hidden clusters, partial views, recomputed job counts) stays in the
// backend; the converters below never re-expose filtered fields.
package api

import (
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// AgentListScenarioRuns serves POST /api/v1/agent/scenario-runs/list
// (krkn_list_scenario_runs). The backend returns the visible runs
// newest first with the list projection (jobs omitted), pagination clamped
// (limit<=0->20, >100->100, offset<0->0) and Total counting all visible runs
// after filters.
func (h *Handler) AgentListScenarioRuns(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentListScenarioRunsRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.ListScenarioRunsInput{
		Phase:        req.Phase,
		GraphRunName: req.GraphRunName,
		OwnedByMe:    req.OwnedByMe,
		Limit:        req.Limit,
		Offset:       req.Offset,
	}
	out, err := (&mcpBackend{h: h}).ListScenarioRuns(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentListScenarioRunsResponseFrom(out))
}

// AgentGetScenarioRun serves POST /api/v1/agent/scenario-runs/get
// (krkn_get_scenario_run). Missing or fully hidden runs are
// indistinguishable not-founds (AgentHiddenNotFound).
func (h *Handler) AgentGetScenarioRun(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentGetScenarioRunRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.ScenarioRunRefInput{ScenarioRunName: req.ScenarioRunName}
	out, err := (&mcpBackend{h: h}).GetScenarioRun(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentScenarioRunOutputFrom(out))
}

// agentListScenarioRunsResponseFrom converts the backend list output to the
// facade DTO (field-for-field mirror; runs use the shared run converter).
func agentListScenarioRunsResponseFrom(out mcpserver.ListScenarioRunsOutput) AgentListScenarioRunsResponse {
	runs := make([]AgentScenarioRunOutput, 0, len(out.Runs))
	for _, run := range out.Runs {
		runs = append(runs, agentScenarioRunOutputFrom(run))
	}
	return AgentListScenarioRunsResponse{
		Runs:   runs,
		Total:  out.Total,
		Limit:  out.Limit,
		Offset: out.Offset,
	}
}

// agentScenarioRunOutputFrom converts one backend run projection to the
// facade DTO (field-for-field mirror: maps, nested jobs and scores are
// preserved exactly as the visibility filter produced them, never
// recomputed here).
func agentScenarioRunOutputFrom(out mcpserver.ScenarioRunOutput) AgentScenarioRunOutput {
	jobs := make([]AgentJobOutput, 0, len(out.Jobs))
	for _, j := range out.Jobs {
		jobs = append(jobs, AgentJobOutput{
			JobID:           j.JobID,
			ProviderName:    j.ProviderName,
			ClusterName:     j.ClusterName,
			Phase:           j.Phase,
			PodName:         j.PodName,
			StartTime:       j.StartTime,
			CompletionTime:  j.CompletionTime,
			RetryCount:      j.RetryCount,
			MaxRetries:      j.MaxRetries,
			CancelRequested: j.CancelRequested,
			FailureReason:   j.FailureReason,
			Message:         j.Message,
		})
	}
	scores := make([]AgentClusterScoreOutput, 0, len(out.ResiliencyScores))
	for _, s := range out.ResiliencyScores {
		scores = append(scores, AgentClusterScoreOutput{
			ClusterName: s.ClusterName,
			Score:       s.Score,
			Status:      s.Status,
			Message:     s.Message,
		})
	}
	return AgentScenarioRunOutput{
		Name:             out.Name,
		ScenarioName:     out.ScenarioName,
		Phase:            out.Phase,
		CustomRunName:    out.CustomRunName,
		OwnerID:          out.OwnerID,
		GraphRunName:     out.GraphRunName,
		GraphNodeID:      out.GraphNodeID,
		CreatedAt:        out.CreatedAt,
		PartialView:      out.PartialView,
		VisibleJobs:      out.VisibleJobs,
		SucceededJobs:    out.SucceededJobs,
		FailedJobs:       out.FailedJobs,
		RunningJobs:      out.RunningJobs,
		Jobs:             jobs,
		ResiliencyScore:  out.ResiliencyScore,
		ResiliencyScores: scores,
		TargetClusters:   out.TargetClusters,
	}
}
