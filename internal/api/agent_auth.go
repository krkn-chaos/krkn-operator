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

package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
)

// Typed authentication errors for the agent facade. They carry no token
// material: messages must never echo the presented credential.
var (
	// errAgentAuthMissingToken: no Authorization header on the request (401).
	errAgentAuthMissingToken = errors.New("missing authorization header")
	// errAgentAuthMalformedHeader: Authorization header present but not a
	// single well-formed "Bearer <token>" value (401).
	errAgentAuthMalformedHeader = errors.New("malformed authorization header")
	// errAgentTokenInvalid: the presented token failed verification for a
	// reason other than expiry or revocation (401).
	errAgentTokenInvalid = errors.New("invalid agent token")
	// errAgentTokenExpired: the token was correctly issued but its TTL has
	// elapsed (403).
	errAgentTokenExpired = errors.New("agent token expired")
	// errAgentTokenRevoked: the token was revoked (secret deleted) or its
	// robot is disabled (403).
	errAgentTokenRevoked = errors.New("agent token revoked")
)

// AgentRobotContext is the verified identity of a robot principal behind an
// authenticated agent request. It is a snapshot taken at authentication time
// and deliberately excludes all credential material: only identity and token
// lifecycle metadata are exposed. Authentication is re-run on every request;
// callers must not cache contexts across requests.
type AgentRobotContext struct {
	// RobotName is the name of the verified KrknRobot.
	RobotName string
	// RobotUID is the UID of the verified robot incarnation. Tokens are
	// UID-bound, so a recreated robot with the same name never authenticates
	// with a predecessor's token.
	RobotUID string
	// ExpiresAt is when the verified token expires.
	ExpiresAt time.Time
	// ValidatedAt is when verification succeeded (the snapshot time).
	ValidatedAt time.Time
}

// Principal returns the mcpserver principal for the verified robot, the same
// way the MCP mount resolves robot principals.
func (c AgentRobotContext) Principal() mcpserver.Principal {
	return mcpPrincipal(c.RobotName)
}

// AuthenticateAgent authenticates a request to the (future) typed
// /api/v1/agent routes using a robot opaque Bearer token. The robot is
// resolved FROM the token, never from a name header or any other request
// attribute; there is no fallback to human JWTs, service accounts, headers or
// query parameters.
//
// Verification reuses the operator's robot token service (UID-bound hash
// comparison, expiry, revocation) on every call. Failures are closed and
// mapped to typed errors: errAgentAuthMissingToken, errAgentAuthMalformedHeader
// and errAgentTokenInvalid are suitable for 401 responses;
// errAgentTokenExpired and errAgentTokenRevoked for 403. Any other error is an
// infrastructure failure and should surface as 500.
func (h *Handler) AuthenticateAgent(ctx context.Context, r *http.Request) (AgentRobotContext, error) {
	token, err := agentBearerToken(r)
	if err != nil {
		return AgentRobotContext{}, err
	}

	identity, err := h.robotTokens.Verify(ctx, token)
	if err != nil {
		if errors.Is(err, errRobotTokenInvalid) {
			// Verify intentionally collapses every authentication failure
			// into one sentinel; classify the failure so callers can answer
			// 401 vs 403. Classification never turns a failure into success.
			return AgentRobotContext{}, h.classifyRobotTokenFailure(ctx, token)
		}
		return AgentRobotContext{}, fmt.Errorf("agent authentication failed: %w", err)
	}

	// Verify confirms name and expiry but does not return the robot UID; load
	// the (just-verified) robot to snapshot it.
	robot := &krknv1alpha1.KrknRobot{}
	if err := h.client.Get(ctx, client.ObjectKey{Name: identity.Name, Namespace: h.namespace}, robot); err != nil {
		return AgentRobotContext{}, fmt.Errorf("failed to load robot %q after token verification: %w", identity.Name, err)
	}

	return AgentRobotContext{
		RobotName:   identity.Name,
		RobotUID:    string(robot.UID),
		ExpiresAt:   identity.ExpiresAt,
		ValidatedAt: h.robotTokens.now(),
	}, nil
}

// agentBearerToken extracts the opaque token from a single well-formed
// "Authorization: Bearer <token>" header. Anything else fails closed.
func agentBearerToken(r *http.Request) (string, error) {
	raw := r.Header.Get("Authorization")
	if raw == "" {
		return "", errAgentAuthMissingToken
	}
	scheme, token, ok := strings.Cut(raw, " ")
	if !ok || scheme != "Bearer" || token == "" || strings.Contains(token, " ") {
		return "", errAgentAuthMalformedHeader
	}
	return token, nil
}

// classifyRobotTokenFailure distinguishes expiry and revocation from other
// invalidity, but ONLY for callers who demonstrated possession of the real
// credential: lifecycle-specific errors (revoked, expired) are returned
// exclusively when the presented token's hash matches the stored token hash.
// Any other failure — unknown robot, missing secret, wrong hash, malformed
// token — collapses to the single generic errAgentTokenInvalid, so an
// unauthenticated caller cannot probe robot names or lifecycle states and
// cannot amplify API-server load into distinguishable responses. It never
// authenticates. Infrastructure errors are returned wrapped for a 500
// response (without echoing the robot name).
func (h *Handler) classifyRobotTokenFailure(ctx context.Context, token string) error {
	robotName, err := parseRobotToken(token)
	if err != nil {
		return errAgentTokenInvalid
	}

	robot := &krknv1alpha1.KrknRobot{}
	if err := h.client.Get(ctx, client.ObjectKey{Name: robotName, Namespace: h.namespace}, robot); err != nil {
		if apierrors.IsNotFound(err) {
			return errAgentTokenInvalid
		}
		return fmt.Errorf("failed to load robot for token verification: %w", err)
	}

	secret := &corev1.Secret{}
	if err := h.client.Get(ctx, client.ObjectKey{Name: robotTokenSecretName(robotName), Namespace: h.namespace}, secret); err != nil {
		if apierrors.IsNotFound(err) {
			// Revoke deletes the token Secret. Without hash proof of
			// possession we still report generic invalid credentials.
			return errAgentTokenInvalid
		}
		return fmt.Errorf("failed to load token secret for verification: %w", err)
	}

	sum := sha256.Sum256([]byte(token))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), secret.Data["tokenHash"]) != 1 {
		// The presented token is not the active credential: no possession
		// proof, so no lifecycle information is disclosed.
		return errAgentTokenInvalid
	}

	// From here the caller possessed the real credential.
	if robot.Spec.Disabled {
		return errAgentTokenRevoked
	}
	expiresAt, err := time.Parse(time.RFC3339, string(secret.Data["expiresAt"]))
	if err != nil || !h.robotTokens.now().Before(expiresAt) {
		return errAgentTokenExpired
	}
	return errAgentTokenInvalid
}

// agentAuthErrorStatus maps a typed agent authentication error to the HTTP
// status a handler should respond with.
func agentAuthErrorStatus(err error) int {
	switch {
	case errors.Is(err, errAgentTokenExpired), errors.Is(err, errAgentTokenRevoked):
		return http.StatusForbidden
	case errors.Is(err, errAgentAuthMissingToken), errors.Is(err, errAgentAuthMalformedHeader), errors.Is(err, errAgentTokenInvalid):
		return http.StatusUnauthorized
	default:
		return http.StatusInternalServerError
	}
}
