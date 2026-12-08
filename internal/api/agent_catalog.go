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

// Typed agent facade handlers for the scenario catalog and available
// resources.
//
// Three routes are served (all POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/scenarios/list    (krkn_list_scenarios)
//	POST /api/v1/agent/scenarios/detail  (krkn_get_scenario_detail)
//	POST /api/v1/agent/resources/available (krkn_list_available_resources)
//
// The scenario list and scenario detail routes dispatch in-process to the existing REST scenario handlers with
// mcpClient claims (the same internal path the MCP mount uses); registry access
// checks stay there. The available-resources route aggregates registries, cloud credentials and files
// the mcpClient can use — never secret values or file bodies.
package api

import (
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// AgentListScenarios serves POST /api/v1/agent/scenarios/list
// (krkn_list_scenarios). Catalog entries carry name, signature status
// and last-modified only; no registry credentials.
func (h *Handler) AgentListScenarios(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentListScenariosRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.ListScenariosInput{RegistryName: req.RegistryName}
	out, err := (&mcpBackend{h: h}).ListScenarios(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	scenarios := make([]AgentScenarioSummaryOutput, 0, len(out.Scenarios))
	for _, s := range out.Scenarios {
		scenarios = append(scenarios, AgentScenarioSummaryOutput{
			Name:            s.Name,
			SignatureStatus: s.SignatureStatus,
			LastModified:    s.LastModified,
		})
	}
	writeJSON(w, http.StatusOK, AgentListScenariosResponse{Scenarios: scenarios})
}

// AgentGetScenarioDetail serves POST /api/v1/agent/scenarios/detail
// (krkn_get_scenario_detail). Input-field metadata (defaults,
// validators, secret flags) is copied exactly — this is a metadata
// projection, not blanket secret-value redaction.
func (h *Handler) AgentGetScenarioDetail(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentGetScenarioDetailRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if agentRejectInvalid(w, r, agentValidateScenarioName(req.ScenarioName)) {
		return
	}

	in := mcpserver.ScenarioDetailInput{
		ScenarioName: req.ScenarioName,
		RegistryName: req.RegistryName,
	}
	out, err := (&mcpBackend{h: h}).GetScenarioDetail(r.Context(), mcpClient.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentScenarioDetailOutputFrom(out))
}

// AgentListAvailableResources serves POST /api/v1/agent/resources/available
// (krkn_list_available_resources). The request body is the empty object.
func (h *Handler) AgentListAvailableResources(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentListAvailableResourcesRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	out, err := (&mcpBackend{h: h}).ListAvailableResources(r.Context(), mcpClient.Principal(), struct{}{})
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	registries := make([]AgentNamedResourceOutput, 0, len(out.Registries))
	for _, reg := range out.Registries {
		registries = append(registries, AgentNamedResourceOutput{
			Name:        reg.Name,
			Description: reg.Description,
		})
	}
	creds := make([]AgentNamedResourceOutput, 0, len(out.CloudCredentials))
	for _, c := range out.CloudCredentials {
		creds = append(creds, AgentNamedResourceOutput{
			Name:        c.Name,
			Description: c.Description,
		})
	}
	files := make([]AgentFileResourceOutput, 0, len(out.Files))
	for _, f := range out.Files {
		files = append(files, AgentFileResourceOutput{
			FileID:  f.FileID,
			Name:    f.Name,
			Purpose: f.Purpose,
		})
	}
	writeJSON(w, http.StatusOK, AgentListAvailableResourcesResponse{
		Registries:       registries,
		CloudCredentials: creds,
		Files:            files,
	})
}

// agentScenarioDetailOutputFrom converts the backend scenario detail to the
// facade DTO (field-for-field mirror of the input-field metadata, including
// the snake_case JSON tags of the source projection).
func agentScenarioDetailOutputFrom(out mcpserver.ScenarioDetailOutput) AgentScenarioDetailOutput {
	fields := make([]AgentScenarioInputFieldOutput, 0, len(out.Fields))
	for _, f := range out.Fields {
		fields = append(fields, AgentScenarioInputFieldOutput{
			Name:              f.Name,
			ShortDescription:  f.ShortDescription,
			Description:       f.Description,
			Variable:          f.Variable,
			Type:              f.Type,
			Default:           f.Default,
			Validator:         f.Validator,
			ValidationMessage: f.ValidationMessage,
			Separator:         f.Separator,
			AllowedValues:     f.AllowedValues,
			Required:          f.Required,
			MountPath:         f.MountPath,
			Requires:          f.Requires,
			MutuallyExcludes:  f.MutuallyExcludes,
			Secret:            f.Secret,
			Group:             f.Group,
		})
	}
	return AgentScenarioDetailOutput{
		Name:            out.Name,
		Digest:          out.Digest,
		Size:            out.Size,
		SignatureStatus: out.SignatureStatus,
		LastModified:    out.LastModified,
		Title:           out.Title,
		Description:     out.Description,
		Fields:          fields,
	}
}
