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

// Typed agent facade handlers for signature verification settings and
// scenario globals READS ONLY.
//
// Two routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/signature-verification/get (krkn_get_signature_verification)
//	POST /api/v1/agent/scenario-globals/get        (krkn_get_scenario_globals)
//
// Signature-verification UPDATE is not implemented and MUST NOT
// be added here: the only mutation surface is PATCH /api/v1/operator/
// signature-verification, which is hard-gated to administrators
// (auth.IsAdmin, signature_verification_handlers.go:42-44). mcpClient
// principals are never admins, so exposing the update would require
// relaxing that guard, which this facade never does. Read only.
//
// Scenario-globals UPDATE is not implemented and MUST NOT be
// added here: the operator has no persistent scenario-globals store at all.
// POST /api/v1/scenarios/globals/{scenarioName} (PostScenarioGlobals) is
// read-only despite its verb — it fetches the scenario's global environment
// fields from its registry provider and mutates no operator state — so there
// is no backing lifecycle to delegate an update to. Read only.
//
// Both reads dispatch in-process to the existing operator handlers as the
// mcpClient principal; neither mutates any state, and denied requests leave
// settings unchanged by construction (there is no write path to reach).
package api

import (
	"context"
	"net/http"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// AgentGetSignatureVerification serves POST
// /api/v1/agent/signature-verification/get. Returns the effective
// operator-wide image signature verification setting as a single typed
// boolean; the operator redacts everything else (there is nothing else in
// the setting), and an unset default is indistinguishable from an explicit
// value by design.
func (h *Handler) AgentGetSignatureVerification(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentGetSignatureVerificationRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	out, err := (&mcpBackend{h: h}).GetSignatureVerification(r.Context(), mcpClient.Principal())
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, AgentGetSignatureVerificationResponse{Enabled: out.Enabled})
}

// AgentGetScenarioGlobals serves POST /api/v1/agent/scenario-globals/get
// (krkn_get_scenario_globals). Read-only globals for one scenario: the typed per-run global
// input fields the scenario accepts, fetched from its registry provider via
// the same dispatch/access path as the scenario-detail tool. The
// response mirrors PostScenarioGlobals' ScenarioDetailResponse shape
// (allowlisted fields only).
func (h *Handler) AgentGetScenarioGlobals(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentGetScenarioGlobalsRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	out, err := (&mcpBackend{h: h}).GetScenarioGlobals(r.Context(), mcpClient.Principal(),
		agentScenarioGlobalsInput{ScenarioName: req.ScenarioName, RegistryName: req.RegistryName})
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentScenarioDetailOutputFrom(out))
}

// agentScenarioGlobalsInput selects a scenario (and optionally a saved
// registry) for the read-only globals read.
type agentScenarioGlobalsInput struct {
	ScenarioName string
	RegistryName string
}

// GetSignatureVerification dispatches the operator's GET branch of
// SignatureVerificationSettingsHandler in-process as the mcpClient. The
// operator gate requires only authentication for GET, so every authenticated
// mcpClient may read the effective value.
func (b *mcpBackend) GetSignatureVerification(ctx context.Context, p mcpserver.Principal) (SignatureVerificationSettingsResponse, error) {
	res, err := b.h.dispatchAsMCPClient(ctx, p.MCPClientName, http.MethodGet,
		SignatureVerificationSettingsPath, nil, nil, nil, b.h.SignatureVerificationSettingsHandler)
	if err != nil {
		return SignatureVerificationSettingsResponse{}, errMCPInternal()
	}
	if err := backendErrorFromDispatch(res); err != nil {
		return SignatureVerificationSettingsResponse{}, err
	}
	var out SignatureVerificationSettingsResponse
	if err := decodeJSON(res.Body, &out); err != nil {
		return SignatureVerificationSettingsResponse{}, errMCPInternal()
	}
	return out, nil
}

// GetScenarioGlobals dispatches POST /api/v1/scenarios/globals/{name} to
// PostScenarioGlobals in-process as the mcpClient. The backing handler is
// read-only (registry round-trip only, no operator state mutated) and uses
// the same registry dispatch/access rules as the scenario-detail read.
func (b *mcpBackend) GetScenarioGlobals(ctx context.Context, p mcpserver.Principal, in agentScenarioGlobalsInput) (mcpserver.ScenarioDetailOutput, error) {
	req := ScenariosRequest{}
	if in.RegistryName != "" {
		name := in.RegistryName
		req.RegistryName = &name
	}
	path := ScenariosGlobalsPath + "/" + in.ScenarioName
	res, err := b.h.dispatchAsMCPClient(ctx, p.MCPClientName, http.MethodPost, path, nil, req, nil, b.h.PostScenarioGlobals)
	if err != nil {
		return mcpserver.ScenarioDetailOutput{}, errMCPInternal()
	}
	if err := backendErrorFromDispatch(res); err != nil {
		return mcpserver.ScenarioDetailOutput{}, err
	}
	var resp ScenarioDetailResponse
	if err := decodeJSON(res.Body, &resp); err != nil {
		return mcpserver.ScenarioDetailOutput{}, errMCPInternal()
	}
	return scenarioDetailToOutput(resp), nil
}
