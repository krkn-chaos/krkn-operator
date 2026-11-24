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

// Typed agent facade handlers for scenario run detail reads.
//
// Three routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/scenario-runs/job-logs      (krkn_get_job_logs)
//	POST /api/v1/agent/scenario-runs/config        (krkn_get_scenario_run_config)
//	POST /api/v1/agent/scenario-runs/report-status (krkn_get_report_status)
//
// Semantics preserved from the backend (never reimplemented here):
//   - job-logs: bounded tails (tailLines<0 invalid; 0->200; >1000->1000; pod log
//     LimitBytes 262144; truncated flag). Logs are untrusted and may contain
//     secrets; they are passed through per contract with no invented
//     redaction (only the fixed KRKN report-block stripping the backend does).
//   - scenario-run config: environment KEYS and file references only — the backend redaction
//     (never values or file contents) is mirrored, not bypassed.
//   - report-status: report status only; the report Location is never exposed.
package api

import (
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// AgentGetJobLogs serves POST /api/v1/agent/scenario-runs/job-logs
// (krkn_get_job_logs). Missing or hidden jobs are indistinguishable
// not-founds; unavailable pod logs render the unavailable envelope.
func (h *Handler) AgentGetJobLogs(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentGetJobLogsRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.JobLogsInput{
		ScenarioRunName: req.ScenarioRunName,
		JobID:           req.JobID,
		TailLines:       req.TailLines,
	}
	out, err := (&mcpBackend{h: h}).GetJobLogs(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, AgentGetJobLogsResponse{
		JobID:     out.JobID,
		PodName:   out.PodName,
		Truncated: out.Truncated,
		Logs:      out.Logs,
	})
}

// AgentGetScenarioRunConfig serves POST /api/v1/agent/scenario-runs/config
// (krkn_get_scenario_run_config). The backend requires run permission on
// every target cluster and returns the redacted configuration; hidden or
// missing runs are indistinguishable not-founds, unauthorized reads are a
// generic forbidden with no cluster details.
func (h *Handler) AgentGetScenarioRunConfig(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentGetScenarioRunConfigRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.ScenarioRunRefInput{ScenarioRunName: req.ScenarioRunName}
	out, err := (&mcpBackend{h: h}).GetScenarioRunConfig(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentScenarioRunConfigOutputFrom(out))
}

// AgentGetReportStatus serves POST /api/v1/agent/scenario-runs/report-status
// (krkn_get_report_status). Status flags only; the report Location from
// the stored status is never part of the output DTO.
func (h *Handler) AgentGetReportStatus(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentGetReportStatusRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.ScenarioRunRefInput{ScenarioRunName: req.ScenarioRunName}
	out, err := (&mcpBackend{h: h}).GetReportStatus(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, AgentGetReportStatusResponse{
		ScenarioRunName: out.ScenarioRunName,
		Generated:       out.Generated,
		HTMLAvailable:   out.HTMLAvailable,
		PDFAvailable:    out.PDFAvailable,
		GeneratedAt:     out.GeneratedAt,
		Message:         out.Message,
	})
}

// agentScenarioRunConfigOutputFrom converts the backend redacted run config
// to the facade DTO (field-for-field mirror of the already-redacted
// projection: environment keys and file references only, never values or
// file contents).
func agentScenarioRunConfigOutputFrom(out mcpserver.ScenarioRunConfigOutput) AgentScenarioRunConfigOutput {
	files := make([]AgentFileRefOutput, 0, len(out.Files))
	for _, f := range out.Files {
		files = append(files, AgentFileRefOutput{
			Name:      f.Name,
			MountPath: f.MountPath,
			FileID:    f.FileID,
		})
	}
	return AgentScenarioRunConfigOutput{
		Name: out.Name,
		Scenario: AgentScenarioRefOutput{
			Name:         out.Scenario.Name,
			RegistryName: out.Scenario.RegistryName,
			Private:      out.Scenario.Private,
		},
		TargetRequestID:        out.TargetRequestID,
		TargetClusters:         out.TargetClusters,
		EnvKeys:                out.EnvKeys,
		Files:                  files,
		CloudCredentialRef:     out.CloudCredentialRef,
		MaxRetries:             out.MaxRetries,
		RetryBackoff:           out.RetryBackoff,
		RetryDelay:             out.RetryDelay,
		KubeconfigPath:         out.KubeconfigPath,
		CustomRunName:          out.CustomRunName,
		ResiliencyScoreEnabled: out.ResiliencyScoreEnabled,
		PartialView:            out.PartialView,
	}
}
