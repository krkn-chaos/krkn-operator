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

// Typed agent facade handlers for whoami and target discovery.
//
// Two routes are served (both POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/whoami           (krkn_whoami)
//	POST /api/v1/agent/clusters/discover (krkn_list_clusters)
//
// Both handlers follow the same pattern, intended for reuse by the remaining
// facade operations:
//
//  1. authenticate every request via h.AuthenticateAgent (the mcpClient is
//     resolved from the token, re-verified on every call, never cached),
//  2. decode the typed Agent<Op>Request body (empty bodies are the empty
//     request; unknown JSON fields are tolerated per the facade contract),
//  3. invoke the existing mcpBackend method in-process with the mcpClient
//     Principal — the same internal path the MCP mount uses, never the MCP
//     wire protocol,
//  4. encode the Agent<Op>Response bare as 200, or render the safe error
//     envelope from agent_errors.go.
//
// Cluster discovery is MUTATING (ReadOnlyHint=false semantics): the backend may
// create or reuse a mcpClient-owned KrknTargetRequest and poll it for up to 20s;
// a Pending result is a valid 200 acknowledgement, never an error, and this
// route must never be advertised as read-only. No approval gate is
// consulted.
package api

import (
	"errors"
	"io"
	"net/http"

	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// maxAgentRequestBody caps the decoded facade request body at 1 MiB. Requests
// over the budget fail with the too_large envelope instead of being buffered.
const maxAgentRequestBody = 1 << 20

// AgentWhoAmI serves POST /api/v1/agent/whoami (krkn_whoami). The request
// body is the empty object; the response is the bound mcpClient's identity,
// groups and per-cluster permissions — never any credential material.
func (h *Handler) AgentWhoAmI(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	caller, r, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentWhoAmIRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	out, err := (&mcpBackend{h: h}).WhoAmI(r.Context(), caller.Principal(), caller.ExpiresAt)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	// The backend principal carries only the stable user ID; the display
	// username comes from the verified token and is known only here.
	if caller.Kind == AgentCallerUser {
		out.Username = caller.Username
	}
	writeJSON(w, http.StatusOK, agentWhoAmIResponseFrom(out))
}

// AgentListClusters serves POST /api/v1/agent/clusters/discover
// (krkn_list_clusters). MUTATING discovery: with no targetRequestId the
// backend reuses the newest completed mcpClient-owned KrknTargetRequest (up to 10
// minutes old) or creates a new one, then polls it for up to 20s; Pending is
// returned as a 200 acknowledgement.
func (h *Handler) AgentListClusters(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	caller, r, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentListClustersRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	in := mcpserver.ListClustersInput{TargetRequestID: req.TargetRequestID}
	out, err := (&mcpBackend{h: h}).ListClusters(r.Context(), caller.Principal(), in)
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentListClustersResponseFrom(out))
}

// agentRequirePost enforces the POST facade method contract. A wrong method
// renders the invalid_argument envelope (the facade code set has no 405 code).
func agentRequirePost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		agentWriteEnvelope(w, r, AgentInvalidArgumentError("method must be POST"))
		return false
	}
	return true
}

// agentAuthenticate authenticates the request and renders the safe auth error
// envelope on failure (401 unauthenticated / 403 forbidden / 500 internal).
// It never echoes token material. On success it returns the verified caller
// together with the request, whose context carries the caller's session
// claims for human callers, so group authorization inside handlers resolves
// the caller's external groups exactly as console sign-in does. Handlers must
// use the returned request (passing the original one on would drop the
// claims).
func (h *Handler) agentAuthenticate(w http.ResponseWriter, r *http.Request) (AgentCallerContext, *http.Request, bool) {
	caller, err := h.AuthenticateAgent(r.Context(), r)
	if err == nil {
		return caller, r.WithContext(caller.authContext(r.Context())), true
	}

	var env AgentErrorEnvelope
	switch agentAuthErrorStatus(err) {
	case http.StatusUnauthorized:
		env = AgentUnauthenticatedError()
	case http.StatusForbidden:
		env = AgentForbiddenError()
	default:
		// Infrastructure failure: log the real error, render a generic body.
		log.FromContext(r.Context()).Error(err, "agent facade authentication failed")
		env = AgentInternalError()
	}
	agentWriteEnvelope(w, r, env)
	return AgentCallerContext{}, r, false
}

// agentDecodeBody decodes the typed request body into target. An empty body
// is the empty request (e.g. whoami); unknown JSON fields are tolerated
// per the facade contract; oversized or malformed bodies fail with the
// too_large / invalid_argument envelopes.
func agentDecodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAgentRequestBody))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			agentWriteEnvelope(w, r, AgentTooLargeError())
			return false
		}
		agentWriteEnvelope(w, r, AgentInvalidArgumentError("could not read request body"))
		return false
	}
	if len(body) == 0 {
		return true
	}
	if err := decodeJSON(body, target); err != nil {
		agentWriteEnvelope(w, r, AgentInvalidArgumentError("malformed JSON body"))
		return false
	}
	return true
}

// agentWriteBackendError maps a mcpBackend error to the safe facade envelope.
// Hidden and missing resources are indistinguishable (AgentHiddenNotFound),
// so no hidden-resource name leaks; only invalid-argument detail (built by the
// backend from fixed format strings over caller input) is passed through.
func agentWriteBackendError(w http.ResponseWriter, r *http.Request, err error) {
	var env AgentErrorEnvelope
	var be *mcpserver.BackendError
	if errors.As(err, &be) {
		switch be.Code {
		case mcpserver.CodeNotFound:
			env = AgentHiddenNotFound()
		case mcpserver.CodeForbidden:
			env = AgentForbiddenError()
		case mcpserver.CodeInvalidArg:
			env = AgentInvalidArgumentError(be.Message)
		case mcpserver.CodeConflict:
			env = AgentConflictError()
		case mcpserver.CodeUnavailable:
			env = AgentUnavailableError()
		default:
			log.FromContext(r.Context()).Error(err, "agent facade backend failure")
			env = AgentInternalError()
		}
	} else {
		log.FromContext(r.Context()).Error(err, "agent facade unexpected backend failure")
		env = AgentInternalError()
	}
	agentWriteEnvelope(w, r, env)
}

// agentWriteEnvelope renders an error envelope; a failed write (client gone)
// is logged, never silently swallowed.
func agentWriteEnvelope(w http.ResponseWriter, r *http.Request, env AgentErrorEnvelope) {
	if err := env.Write(w); err != nil {
		log.FromContext(r.Context()).Error(err, "failed to write agent facade error envelope")
	}
}

// agentWhoAmIResponseFrom converts the backend whoami output to the facade
// DTO (field-for-field mirror; no credential material exists in either).
func agentWhoAmIResponseFrom(out mcpserver.WhoAmIOutput) AgentWhoAmIResponse {
	permissions := make([]AgentClusterPermissionOutput, 0, len(out.Permissions))
	for _, p := range out.Permissions {
		permissions = append(permissions, AgentClusterPermissionOutput{
			ClusterAPIURL: p.ClusterAPIURL,
			Actions:       p.Actions,
		})
	}
	return AgentWhoAmIResponse{
		MCPClientName:  out.MCPClientName,
		Groups:         out.Groups,
		TokenExpiresAt: out.TokenExpiresAt,
		Permissions:    permissions,
		PrincipalKind:  out.PrincipalKind,
		UserID:         out.UserID,
		Username:       out.Username,
	}
}

// agentListClustersResponseFrom converts the backend discovery output to the
// facade DTO (field-for-field mirror, including the optional Online flag).
func agentListClustersResponseFrom(out mcpserver.ListClustersOutput) AgentListClustersResponse {
	clusters := make([]AgentClusterOutput, 0, len(out.Clusters))
	for _, c := range out.Clusters {
		clusters = append(clusters, AgentClusterOutput{
			ProviderName:  c.ProviderName,
			ClusterName:   c.ClusterName,
			ClusterAPIURL: c.ClusterAPIURL,
			Online:        c.Online,
			Actions:       c.Actions,
		})
	}
	return AgentListClustersResponse{
		TargetRequestID: out.TargetRequestID,
		Status:          out.Status,
		Clusters:        clusters,
	}
}
