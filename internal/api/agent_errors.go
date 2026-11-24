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

// Safe error envelope for the typed agent facade, as specified by the
// facade contract.
//
// Every facade error is rendered as:
//
//	{"error":{"code":"<code>","message":"<safe message>"}}
//
// Safe-message rules (enforced by convention and asserted in
// agent_contract_test.go):
//   - no hidden-resource names (missing and fully hidden resources return an
//     identical not_found body — see AgentHiddenNotFound),
//   - no internal details, raw backend responses, cluster names or
//     credentials,
//   - no token material of any kind,
//   - generic messages for auth errors, 5xx and write denial.
//
// Codes without a stable source name in the facade contract (authentication failure,
// input too large, malformed upstream, deadline exceeded) are given the typed
// names unauthenticated, too_large, upstream_malformed and deadline here so
// every envelope carries a machine-readable code.
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// AgentErrorCode is a typed facade error code.
type AgentErrorCode string

// Typed error codes per the facade contract. budget_exceeded may render as
// 413 (request-side budget) or 503 (response-side budget); the default status
// mapping below is 413.
const (
	// CodeInvalidArgument maps to 400: malformed or invalid input.
	CodeInvalidArgument AgentErrorCode = "invalid_argument"
	// CodeUnauthenticated maps to 401: missing/invalid/expired/revoked mcpClient token.
	CodeUnauthenticated AgentErrorCode = "unauthenticated"
	// CodeForbidden maps to 403: authenticated but permission denied.
	CodeForbidden AgentErrorCode = "forbidden"
	// CodeNotFound maps to 404: missing or fully hidden resource.
	CodeNotFound AgentErrorCode = "not_found"
	// CodeConflict maps to 409: conflicting state.
	CodeConflict AgentErrorCode = "conflict"
	// CodeTooLarge maps to 413: request over the decoded size budget.
	CodeTooLarge AgentErrorCode = "too_large"
	// CodeBudgetExceeded maps to 413/503: response over output budget; fails
	// safely, never silently truncates object JSON.
	CodeBudgetExceeded AgentErrorCode = "budget_exceeded"
	// CodeUpstreamMalformed maps to 502: backend response undecodable into the
	// typed projection.
	CodeUpstreamMalformed AgentErrorCode = "upstream_malformed"
	// CodeUnavailable maps to 503: dependency unavailable.
	CodeUnavailable AgentErrorCode = "unavailable"
	// CodeDeadline maps to 504: per-call context deadline exceeded.
	CodeDeadline AgentErrorCode = "deadline"
	// CodeInternal maps to 500: unexpected failure (generic safe message).
	CodeInternal AgentErrorCode = "internal"
)

// agentCodeStatus maps each code to its default HTTP status.
var agentCodeStatus = map[AgentErrorCode]int{
	CodeInvalidArgument:   http.StatusBadRequest,
	CodeUnauthenticated:   http.StatusUnauthorized,
	CodeForbidden:         http.StatusForbidden,
	CodeNotFound:          http.StatusNotFound,
	CodeConflict:          http.StatusConflict,
	CodeTooLarge:          http.StatusRequestEntityTooLarge,
	CodeBudgetExceeded:    http.StatusRequestEntityTooLarge,
	CodeUpstreamMalformed: http.StatusBadGateway,
	CodeUnavailable:       http.StatusServiceUnavailable,
	CodeDeadline:          http.StatusGatewayTimeout,
	CodeInternal:          http.StatusInternalServerError,
}

// AgentErrorBody is the inner object of the error envelope.
type AgentErrorBody struct {
	Code    AgentErrorCode `json:"code"`
	Message string         `json:"message"`
}

// AgentErrorEnvelope is the wire shape of every facade error.
type AgentErrorEnvelope struct {
	Error AgentErrorBody `json:"error"`
}

// HTTPStatus returns the HTTP status for the code. Unknown codes map to 500
// so a rendering bug can never produce a success or a misleading 4xx.
func (c AgentErrorCode) HTTPStatus() int {
	if status, ok := agentCodeStatus[c]; ok {
		return status
	}
	return http.StatusInternalServerError
}

// NewAgentError builds an envelope. The message must already be safe
// (caller-supplied detail is only acceptable for invalid_argument; use the
// fixed helpers below for everything else).
func NewAgentError(code AgentErrorCode, message string) AgentErrorEnvelope {
	return AgentErrorEnvelope{Error: AgentErrorBody{Code: code, Message: message}}
}

// Write renders the envelope as a JSON HTTP response with the code's status.
func (e AgentErrorEnvelope) Write(w http.ResponseWriter) error {
	body, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("failed to marshal agent error envelope: %w", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.Error.Code.HTTPStatus())
	if _, err := w.Write(body); err != nil {
		return fmt.Errorf("failed to write agent error envelope: %w", err)
	}
	return nil
}

// Fixed safe messages. These are the only messages used for auth, 5xx and
// write-denial responses; none contain resource names or internal detail.

const (
	msgUnauthenticated = "authentication required"
	msgForbidden       = "permission denied"
	msgNotFound        = "resource not found"
	msgConflict        = "resource state conflicts with the request"
	msgTooLarge        = "request body exceeds the size limit"
	msgBudgetExceeded  = "response exceeds the output budget"
	msgUpstreamMalfunc = "upstream response could not be processed"
	msgUnavailable     = "requested resource is currently unavailable"
	msgDeadline        = "request deadline exceeded"
	msgInternal        = "internal error"
	msgInvalidArgument = "invalid request"
)

// AgentUnauthenticatedError returns the fixed 401 envelope.
func AgentUnauthenticatedError() AgentErrorEnvelope {
	return NewAgentError(CodeUnauthenticated, msgUnauthenticated)
}

// AgentForbiddenError returns the fixed 403 envelope (generic message,
// including write denial).
func AgentForbiddenError() AgentErrorEnvelope {
	return NewAgentError(CodeForbidden, msgForbidden)
}

// AgentNotFoundError returns the 404 envelope for a plainly missing resource.
func AgentNotFoundError() AgentErrorEnvelope {
	return NewAgentError(CodeNotFound, msgNotFound)
}

// AgentHiddenNotFound returns the 404 envelope used when a resource is
// missing OR fully hidden from the caller. It deliberately does NOT
// distinguish hidden from missing: the body is byte-identical to
// AgentNotFoundError(), so no hidden-resource name or existence signal
// leaks. Handlers MUST use this helper for the hidden case and MUST NOT
// embed the resource name in any 404 message.
func AgentHiddenNotFound() AgentErrorEnvelope {
	return AgentNotFoundError()
}

// AgentInvalidArgumentError returns a 400 envelope. The optional detail must
// be caller-facing validation context only (e.g. "tailLines must not be
// negative"); it must never include internal state or hidden resource names.
func AgentInvalidArgumentError(detail string) AgentErrorEnvelope {
	if detail == "" {
		return NewAgentError(CodeInvalidArgument, msgInvalidArgument)
	}
	return NewAgentError(CodeInvalidArgument, fmt.Sprintf("%s: %s", msgInvalidArgument, detail))
}

// AgentConflictError returns the fixed 409 envelope.
func AgentConflictError() AgentErrorEnvelope {
	return NewAgentError(CodeConflict, msgConflict)
}

// AgentTooLargeError returns the fixed 413 envelope for oversized requests.
func AgentTooLargeError() AgentErrorEnvelope {
	return NewAgentError(CodeTooLarge, msgTooLarge)
}

// AgentBudgetExceededError returns the envelope for an over-budget response
// (fails safely; object JSON is never silently truncated). The default
// status is 413; use WithStatus to render 503 for response-side budgets.
func AgentBudgetExceededError() AgentErrorEnvelope {
	return NewAgentError(CodeBudgetExceeded, msgBudgetExceeded)
}

// AgentUpstreamMalformedError returns the fixed 502 envelope.
func AgentUpstreamMalformedError() AgentErrorEnvelope {
	return NewAgentError(CodeUpstreamMalformed, msgUpstreamMalfunc)
}

// AgentUnavailableError returns the fixed 503 envelope.
func AgentUnavailableError() AgentErrorEnvelope {
	return NewAgentError(CodeUnavailable, msgUnavailable)
}

// AgentDeadlineError returns the fixed 504 envelope.
func AgentDeadlineError() AgentErrorEnvelope {
	return NewAgentError(CodeDeadline, msgDeadline)
}

// AgentInternalError returns the fixed 500 envelope (generic safe message).
func AgentInternalError() AgentErrorEnvelope {
	return NewAgentError(CodeInternal, msgInternal)
}
