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

// Typed agent facade handlers for report download and graph run
// configuration.
//
// Two routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/scenario-runs/report (krkn_download_report)
//	POST /api/v1/agent/graph-runs/config    (krkn_get_graph_run_config)
//
// report download delivers the ACTUAL report artifact inline (standard base64 in the
// typed response; never a public or bearer-bearing link) by dispatching
// in-process to the operator's DownloadReport with mcpClient claims, so the
// run-wide view check AND the per-report source-job view check run unchanged
// (reports without job attribution remain admin-only and render forbidden
// for principals). The facade prechecks visibility (hidden/missing runs are
// indistinguishable not-founds), report readiness (not-ready renders
// not_found; failed generation renders the typed unavailable envelope, not
// the operator's raw 500) and the 8 MiB artifact budget via
// ReportStatus.FileSize before any bytes are fetched.
//
// graph-run config returns the replay-safe creation payload by dispatching to the
// operator's GetGraphRunConfig and rebuilding the response from an explicit
// field allowlist (never a raw object dump): workspaces are already resolved
// to their public form, categories are filtered to the caller-visible set,
// and a workspace that is no longer available renders conflict. Hidden runs
// (no view on any target cluster) render the same not_found as missing ones.
package api

import (
	"encoding/base64"
	"errors"
	"net/http"
	"sort"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// agentReportMaxBytes is the delivered-artifact budget.
const agentReportMaxBytes = 8 << 20

// AgentDownloadReport serves POST /api/v1/agent/scenario-runs/report
// (krkn_download_report). Supported formats are html and pdf; the
// artifact is delivered as standard base64 in the typed response.
func (h *Handler) AgentDownloadReport(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	caller, r, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentDownloadReportRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	format := req.Format
	if format == "" {
		format = "html"
	}
	if format != "html" && format != "pdf" {
		agentWriteEnvelope(w, r, AgentInvalidArgumentError("format must be html or pdf"))
		return
	}

	// Precheck visibility so hidden and missing runs are indistinguishable
	// not-founds (the dispatched handler re-runs its own checks).
	run, err := (&mcpBackend{h: h}).getVisibleScenarioRun(r.Context(), caller.Principal(), req.ScenarioRunName)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}

	// Readiness and size prechecks (typed errors, never a raw 500).
	rs := run.Status.ReportStatus
	if rs == nil || !rs.Generated {
		if rs != nil && rs.Message != "" {
			// The operator renders this case as a 500 carrying the
			// generation message; the facade types it as unavailable with a
			// fixed safe message instead.
			agentWriteEnvelope(w, r, AgentUnavailableError())
			return
		}
		agentWriteEnvelope(w, r, AgentHiddenNotFound())
		return
	}
	if format == "html" && !rs.HTMLAvailable {
		agentWriteEnvelope(w, r, AgentHiddenNotFound())
		return
	}
	if format == "pdf" && !rs.PDFAvailable {
		agentWriteEnvelope(w, r, AgentHiddenNotFound())
		return
	}
	if rs.FileSize > 0 && rs.FileSize > agentReportMaxBytes {
		agentWriteEnvelope(w, r, AgentBudgetExceededError())
		return
	}

	// Authenticated, in-process delivery through the operator's own
	// DownloadReport path (run-wide + per-report source-job view checks).
	path := ScenariosRunPath + "/" + req.ScenarioRunName + "/reports/summary." + format
	res, err := h.dispatchAsCaller(r.Context(), caller.Principal(),
		http.MethodGet, path, nil, nil, nil, h.DownloadReport)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if res.Status != http.StatusOK {
		agentWriteBackendError(w, r, backendErrorFromDispatch(res))
		return
	}
	if len(res.Body) > agentReportMaxBytes {
		agentWriteEnvelope(w, r, AgentBudgetExceededError())
		return
	}

	contentType := "text/html; charset=utf-8"
	if format == "pdf" {
		contentType = "application/pdf"
	}
	writeJSON(w, http.StatusOK, AgentDownloadReportResponse{
		ScenarioRunName: req.ScenarioRunName,
		Format:          format,
		ContentType:     contentType,
		SizeBytes:       len(res.Body),
		ContentBase64:   base64.StdEncoding.EncodeToString(res.Body),
	})
}

// AgentGetGraphRunConfig serves POST /api/v1/agent/graph-runs/config
// (krkn_get_graph_run_config). Hidden and missing graph runs render
// byte-equal not-founds; a workspace that is no longer available renders
// conflict.
func (h *Handler) AgentGetGraphRunConfig(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	caller, r, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentGraphRunConfigRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if req.GraphRunName == "" || !isValidConfigMapKey(req.GraphRunName) {
		agentWriteEnvelope(w, r, AgentInvalidArgumentError("graphRunName must be a graph run name"))
		return
	}

	res, err := h.dispatchAsCaller(r.Context(), caller.Principal(),
		http.MethodGet, GraphRunsPath+"/"+req.GraphRunName+"/config", nil, nil, nil, h.GetGraphRunConfig)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if res.Status != http.StatusOK {
		dispatchErr := backendErrorFromDispatch(res)
		var be *mcpserver.BackendError
		if errors.As(dispatchErr, &be) &&
			(be.Code == mcpserver.CodeNotFound || be.Code == mcpserver.CodeForbidden) {
			// Existing-but-unviewable and missing runs are indistinguishable.
			agentWriteEnvelope(w, r, AgentHiddenNotFound())
			return
		}
		agentWriteBackendError(w, r, dispatchErr)
		return
	}
	var payload GraphRunCreateRequest
	if err := decodeJSON(res.Body, &payload); err != nil {
		agentWriteEnvelope(w, r, AgentUpstreamMalformedError())
		return
	}

	graph := make(map[string]AgentGraphConfigNodeOutput, len(payload.Graph))
	for id, node := range payload.Graph {
		graph[id] = agentGraphConfigNodeFrom(node)
	}
	writeJSON(w, http.StatusOK, AgentGraphRunConfigResponse{
		Graph:              graph,
		TargetRequestID:    payload.TargetRequestID,
		TargetClusters:     payload.TargetClusters,
		Categories:         payload.Categories,
		CloudCredentialRef: payload.CloudCredentialRef,
		MaxRetries:         payload.MaxRetries,
	})
}

// sortedEnvKeys returns the environment variable names in sorted order (nil
// when there are none); values are dropped.
func sortedEnvKeys(env map[string]string) []string {
	if len(env) == 0 {
		return nil
	}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// agentGraphConfigNodeFrom projects one node of the operator's replay-safe
// payload into the facade DTO. Explicit allowlist: every GraphScenarioNode
// field except the legacy ignored Image is mirrored, with the environment
// reduced to its sorted names so no value can leave the operator.
func agentGraphConfigNodeFrom(node krknv1alpha1.GraphScenarioNode) AgentGraphConfigNodeOutput {
	out := AgentGraphConfigNodeOutput{
		Comment:            node.Comment,
		Name:               node.Name,
		RegistryName:       node.RegistryName,
		EnvKeys:            sortedEnvKeys(node.Env),
		Volumes:            node.Volumes,
		RollbackEnabled:    node.RollbackEnabled,
		ResiliencyWeight:   node.ResiliencyWeight,
		DependsOn:          node.DependsOn,
		CloudCredentialRef: node.CloudCredentialRef,
		Scenario: AgentGraphConfigScenarioRef{
			Name:         node.Scenario.Name,
			Private:      node.Scenario.Private,
			RegistryName: node.Scenario.RegistryName,
		},
	}
	if node.Workspace != nil {
		out.Workspace = &AgentGraphConfigWorkspaceRef{
			Name:         node.Workspace.Name,
			WorkspaceUID: node.Workspace.WorkspaceUID,
			ClaimName:    node.Workspace.ClaimName,
			ClaimUID:     node.Workspace.ClaimUID,
		}
	}
	return out
}
