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

// Typed agent facade handlers for platform resource reads.
//
// Three read-only routes are served (all POST, mcpClient opaque Bearer tokens
// only):
//
//	POST /api/v1/agent/registries/list (krkn_list_registries)
//	POST /api/v1/agent/targets/list    (krkn_list_registered_targets)
//	POST /api/v1/agent/providers/config (krkn_get_provider_config)
//
// All three dispatch in-process to the existing REST handlers with mcpClient
// claims, so the operator's own access checks (canAccessRegistry
// visible/hidden filtering) run unchanged. Responses are re-projected onto
// allowlisted facade DTOs: no credentials, tokens, kubeconfig or other secret
// material ever crosses the facade. Registry CREATE is deliberately not implemented, and
// the targets list is metadata-only and is
// distinct from the mutating cluster discovery route.
package api

import (
	"net/http"
	"time"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/registry"
)

// ---------------------------------------------------------------------------
// krkn_list_registries — POST /api/v1/agent/registries/list
// ---------------------------------------------------------------------------

// AgentRegistriesListRequest is the empty input of the registries-list route
// (backing handler takes no parameters; body is {}).
type AgentRegistriesListRequest struct{}

// AgentRegistrySummaryOutput is one registry visible to the caller: safe
// metadata only (URL shape and AI tag metadata), never credentials.
type AgentRegistrySummaryOutput struct {
	Name                string            `json:"name"`
	RegistryURL         string            `json:"registryUrl"`
	ScenarioRepository  string            `json:"scenarioRepository"`
	Description         string            `json:"description,omitempty"`
	AIOrchestratorTag   string            `json:"aiOrchestratorTag,omitempty"`
	AIResultUploaderTag string            `json:"aiResultUploaderTag,omitempty"`
	WorkloadImageTags   map[string]string `json:"workloadImageTags,omitempty"`
}

// AgentRegistriesListResponse lists the registries visible to the caller.
type AgentRegistriesListResponse struct {
	Registries []AgentRegistrySummaryOutput `json:"registries"`
}

// AgentListRegistries serves POST /api/v1/agent/registries/list
// (krkn_list_registries). Read-only listing over
// GET /api/v1/registries/available: public and own-group registries are
// listed, everything else is absent (the operator's canAccessRegistry filter
// runs on the mcpClient claims). This route never creates target requests and
// never returns credential material.
func (h *Handler) AgentListRegistries(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentRegistriesListRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	res, err := h.dispatchAsMCPClient(r.Context(), mcpClient.MCPClientName, http.MethodGet, RegistriesAvailablePath, nil, nil, nil, h.ListAvailableRegistries)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if err := backendErrorFromDispatch(res); err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	var resp registry.AvailableRegistriesResponse
	if err := decodeJSON(res.Body, &resp); err != nil {
		agentWriteEnvelope(w, r, AgentUpstreamMalformedError())
		return
	}
	registries := make([]AgentRegistrySummaryOutput, 0, len(resp.Registries))
	for _, reg := range resp.Registries {
		registries = append(registries, AgentRegistrySummaryOutput{
			Name:                reg.Name,
			RegistryURL:         reg.RegistryURL,
			ScenarioRepository:  reg.ScenarioRepository,
			Description:         reg.Description,
			AIOrchestratorTag:   reg.AITagMetadata.AIOrchestratorTag,
			AIResultUploaderTag: reg.AITagMetadata.AIResultUploaderTag,
			WorkloadImageTags:   reg.AITagMetadata.WorkloadImageTags,
		})
	}
	writeJSON(w, http.StatusOK, AgentRegistriesListResponse{Registries: registries})
}

// ---------------------------------------------------------------------------
// krkn_list_registered_targets — POST /api/v1/agent/targets/list
// ---------------------------------------------------------------------------

// AgentTargetsListRequest is the empty input of the registered-targets route
// (backing handler takes no parameters; body is {}).
type AgentTargetsListRequest struct{}

// AgentRegisteredTargetOutput is one registered operator target: metadata
// only (name, uuid, API URL shape, ready flag). The kubeconfig-bearing Secret
// is referenced by UUID and is never included.
type AgentRegisteredTargetOutput struct {
	UUID          string     `json:"uuid"`
	ClusterName   string     `json:"clusterName"`
	ClusterAPIURL string     `json:"clusterApiUrl"`
	SecretType    string     `json:"secretType"`
	Ready         bool       `json:"ready"`
	CreatedAt     *time.Time `json:"createdAt,omitempty"`
}

// AgentTargetsListResponse lists registered targets.
type AgentTargetsListResponse struct {
	Targets []AgentRegisteredTargetOutput `json:"targets"`
}

// AgentListRegisteredTargets serves POST /api/v1/agent/targets/list
// (krkn_list_registered_targets). Read-only metadata over
// GET /api/v1/operator/targets: uuids are usable as target references by the
// existing run tools. This is deliberately distinct from the mutating cluster
// cluster discovery (POST /api/v1/agent/clusters/discover), which may create
// target requests; this route creates nothing.
func (h *Handler) AgentListRegisteredTargets(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentTargetsListRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	res, err := h.dispatchAsMCPClient(r.Context(), mcpClient.MCPClientName, http.MethodGet, OperatorTargetsPath, nil, nil, nil, h.ListTargets)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if err := backendErrorFromDispatch(res); err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	var resp ListTargetsResponse
	if err := decodeJSON(res.Body, &resp); err != nil {
		agentWriteEnvelope(w, r, AgentUpstreamMalformedError())
		return
	}
	targets := make([]AgentRegisteredTargetOutput, 0, len(resp.Targets))
	for _, t := range resp.Targets {
		targets = append(targets, AgentRegisteredTargetOutput{
			UUID:          t.UUID,
			ClusterName:   t.ClusterName,
			ClusterAPIURL: t.ClusterAPIURL,
			SecretType:    t.SecretType,
			Ready:         t.Ready,
			CreatedAt:     t.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, AgentTargetsListResponse{Targets: targets})
}

// ---------------------------------------------------------------------------
// krkn_get_provider_config — POST /api/v1/agent/providers/config
// ---------------------------------------------------------------------------

// AgentProviderConfigRequest identifies a provider config request by UUID.
type AgentProviderConfigRequest struct {
	UUID string `json:"uuid"`
}

// AgentProviderConfigDataOutput is one provider's contributed config
// descriptor, allowlisted to the typed CR fields (ConfigMap reference,
// namespace, JSON schema). No secret or kubeconfig material exists in this
// projection.
type AgentProviderConfigDataOutput struct {
	ConfigMap    string `json:"config-map,omitempty"`
	Namespace    string `json:"namespace,omitempty"`
	ConfigSchema string `json:"config-schema,omitempty"`
}

// AgentProviderConfigResponse is the provider config read: a pending request
// resolves to {status:"pending"} (the operator's 202 mapped to a 200
// acknowledgement), a completed one carries the allowlisted config data.
type AgentProviderConfigResponse struct {
	UUID       string                                   `json:"uuid,omitempty"`
	Status     string                                   `json:"status"`
	ConfigData map[string]AgentProviderConfigDataOutput `json:"configData,omitempty"`
}

// AgentGetProviderConfig serves POST /api/v1/agent/providers/config
// (krkn_get_provider_config). Read-only over
// GET /api/v1/provider-config/{uuid}: the facade maps the operator's 202
// pending acknowledgement to a 200 {status:"pending"} result instead of an
// error. The admin-only POST update on the same path is not exposed.
func (h *Handler) AgentGetProviderConfig(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentProviderConfigRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if !agentIsValidUUID(req.UUID) {
		agentWriteEnvelope(w, r, AgentInvalidArgumentError("uuid must be a non-empty alphanumeric/hyphen identifier"))
		return
	}

	res, err := h.dispatchAsMCPClient(r.Context(), mcpClient.MCPClientName, http.MethodGet, ProviderConfigPath+"/"+req.UUID, nil, nil, nil, h.GetProviderConfigByUUID)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	switch {
	case res.Status == http.StatusOK:
		var resp struct {
			UUID       string                                     `json:"uuid"`
			Status     string                                     `json:"status"`
			ConfigData map[string]krknv1alpha1.ProviderConfigData `json:"config_data"`
		}
		if err := decodeJSON(res.Body, &resp); err != nil {
			agentWriteEnvelope(w, r, AgentUpstreamMalformedError())
			return
		}
		configData := make(map[string]AgentProviderConfigDataOutput, len(resp.ConfigData))
		for provider, data := range resp.ConfigData {
			configData[provider] = AgentProviderConfigDataOutput{
				ConfigMap:    data.ConfigMap,
				Namespace:    data.Namespace,
				ConfigSchema: data.ConfigSchema,
			}
		}
		writeJSON(w, http.StatusOK, AgentProviderConfigResponse{
			UUID:       resp.UUID,
			Status:     resp.Status,
			ConfigData: configData,
		})
	case res.Status == http.StatusAccepted:
		writeJSON(w, http.StatusOK, AgentProviderConfigResponse{Status: "pending"})
	default:
		agentWriteBackendError(w, r, backendErrorFromDispatch(res))
	}
}

// agentIsValidUUID accepts only plain UUID-shaped identifiers so a crafted
// uuid can never alter the dispatched path (no slashes, dots or escapes).
func agentIsValidUUID(uuid string) bool {
	if uuid == "" || len(uuid) > 64 {
		return false
	}
	for _, c := range uuid {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-':
		default:
			return false
		}
	}
	return true
}
