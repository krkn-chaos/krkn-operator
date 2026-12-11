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
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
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
	// reason other than account-level denial (401).
	errAgentTokenInvalid = errors.New("invalid agent token")
	// errAgentTokenExpired: the token was correctly issued but its TTL has
	// elapsed (403).
	errAgentTokenExpired = errors.New("agent token expired")
	// errAgentTokenRevoked: the token was revoked (secret deleted) or its
	// mcpClient is disabled (403).
	errAgentTokenRevoked = errors.New("agent token revoked")
	// errAgentAccountForbidden: the credential verified, but the account it
	// belongs to is blocked or disabled (403). Only reachable after the
	// signature or token hash proved possession.
	errAgentAccountForbidden = errors.New("agent account forbidden")
)

// AgentCallerKind distinguishes machine and human callers on the agent
// facade. Both are authorized with their krkn groups; neither gains admin
// powers through the agent surface.
type AgentCallerKind string

const (
	// AgentCallerMCPClient is a machine caller holding an opaque
	// KrknMCPClient token.
	AgentCallerMCPClient AgentCallerKind = "mcpClient"
	// AgentCallerUser is a human caller presenting a token issued by an
	// identity provider the operator trusts.
	AgentCallerUser AgentCallerKind = "user"
)

// AgentCallerContext is the verified identity of the principal behind an
// authenticated agent request. It is a snapshot taken at authentication time
// and deliberately excludes all credential material: only identity and token
// lifecycle metadata are exposed. Authentication is re-run on every request;
// callers must not cache contexts across requests.
type AgentCallerContext struct {
	// Kind selects which of the identity fields below is populated.
	Kind AgentCallerKind
	// PrincipalID is the ownership and authorization identifier: a
	// "mcpclient:<name>" principal for machine callers, the KrknUser's
	// Spec.UserID for human callers.
	PrincipalID string
	// MCPClientName and MCPClientUID identify the verified KrknMCPClient
	// (Kind == mcpClient). Tokens are UID-bound, so a recreated mcpClient
	// with the same name never authenticates with a predecessor's token.
	MCPClientName string
	MCPClientUID  string
	// UserID, Username, Provider, Groups and the External* fields describe
	// the verified human caller (Kind == user). Groups are the exact values
	// of the provider's groups claim.
	UserID          string
	Username        string
	Provider        string
	Groups          []string
	ExternalIssuer  string
	ExternalSubject string
	AccountUID      string
	// ExpiresAt is when the verified token expires.
	ExpiresAt time.Time
	// ValidatedAt is when verification succeeded (the snapshot time).
	ValidatedAt time.Time
}

// Principal returns the mcpserver principal for the verified caller: the
// mcpClient principal for machine callers, the user principal for humans.
func (c AgentCallerContext) Principal() mcpserver.Principal {
	if c.Kind == AgentCallerUser {
		return mcpserver.Principal{UserID: c.UserID}
	}
	return mcpserver.Principal{MCPClientName: c.MCPClientName}
}

// authContext returns ctx extended with the caller's session claims for
// human callers, so group authorization resolves the caller's external
// groups exactly as console sign-in does. Machine callers return ctx
// unchanged: their groups resolve through the KrknMCPClient resource. The
// role is always "user": the agent surface never grants admin powers, even
// when the underlying KrknUser was promoted in the console.
func (c AgentCallerContext) authContext(ctx context.Context) context.Context {
	if c.Kind != AgentCallerUser {
		return ctx
	}
	return context.WithValue(ctx, auth.UserClaimsKey, &auth.Claims{
		UserID:          c.UserID,
		Role:            "user",
		Provider:        c.Provider,
		Groups:          c.Groups,
		ExternalIssuer:  c.ExternalIssuer,
		ExternalSubject: c.ExternalSubject,
		AccountUID:      c.AccountUID,
	})
}

// AuthenticateAgent authenticates a request to the typed /api/v1/agent
// routes. Two credential types are accepted:
//
//   - Opaque mcpClient tokens (prefix krkn_mcpclient_): resolved through the
//     operator's mcpClient token service (UID-bound hash comparison, expiry,
//     revocation). The mcpClient is resolved FROM the token, never from a
//     name header or any other request attribute.
//   - Tokens issued by an identity provider the operator trusts: verified
//     against the provider that configured agent tokens (signature, issuer,
//     audience, expiry) and mapped to the operator user account for the
//     verified external identity.
//
// There is no fallback to headers or query parameters. Failures are closed
// and mapped to typed errors: errAgentAuthMissingToken,
// errAgentAuthMalformedHeader, errAgentTokenInvalid and errAgentTokenExpired
// are suitable for 401 responses; errAgentTokenRevoked and
// errAgentAccountForbidden for 403. Any other error is an infrastructure
// failure and should surface as 500.
func (h *Handler) AuthenticateAgent(ctx context.Context, r *http.Request) (AgentCallerContext, error) {
	token, err := agentBearerToken(r)
	if err != nil {
		return AgentCallerContext{}, err
	}

	switch {
	case strings.HasPrefix(token, mcpClientTokenPrefix):
		return h.authenticateAgentMCPClient(ctx, token)
	case looksLikeJWT(token):
		return h.authenticateAgentIdPToken(ctx, token)
	default:
		return AgentCallerContext{}, errAgentTokenInvalid
	}
}

// authenticateAgentMCPClient verifies an opaque mcpClient bearer token.
func (h *Handler) authenticateAgentMCPClient(ctx context.Context, token string) (AgentCallerContext, error) {
	identity, err := h.mcpClientTokens.Verify(ctx, token)
	if err != nil {
		if errors.Is(err, errMCPClientTokenInvalid) {
			// Verify intentionally collapses every authentication failure
			// into one sentinel; classify the failure so callers can answer
			// 401 vs 403. Classification never turns a failure into success.
			return AgentCallerContext{}, h.classifyMCPClientTokenFailure(ctx, token)
		}
		return AgentCallerContext{}, fmt.Errorf("agent authentication failed: %w", err)
	}

	// Verify confirms name and expiry but does not return the mcpClient UID; load
	// the (just-verified) mcpClient to snapshot it.
	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := h.client.Get(ctx, client.ObjectKey{Name: identity.Name, Namespace: h.namespace}, mcpClient); err != nil {
		return AgentCallerContext{}, fmt.Errorf("failed to load mcpClient %q after token verification: %w", identity.Name, err)
	}

	return AgentCallerContext{
		Kind:          AgentCallerMCPClient,
		PrincipalID:   "mcpclient:" + identity.Name,
		MCPClientName: identity.Name,
		MCPClientUID:  string(mcpClient.UID),
		ExpiresAt:     identity.ExpiresAt,
		ValidatedAt:   h.mcpClientTokens.now(),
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

// looksLikeJWT reports whether token has the three-segment shape of a JWS.
// It is a routing hint only: segments are neither decoded nor trusted here.
func looksLikeJWT(token string) bool {
	if len(token) > 16384 {
		return false
	}
	first, rest, ok := strings.Cut(token, ".")
	if !ok || first == "" {
		return false
	}
	second, third, ok := strings.Cut(rest, ".")
	return ok && second != "" && third != ""
}

// classifyMCPClientTokenFailure distinguishes expiry and revocation from other
// invalidity, but ONLY for callers who demonstrated possession of the real
// credential: lifecycle-specific errors (revoked, expired) are returned
// exclusively when the presented token's hash matches the stored token hash.
// Any other failure — unknown mcpClient, missing secret, wrong hash, malformed
// token — collapses to the single generic errAgentTokenInvalid, so an
// unauthenticated caller cannot probe mcpClient names or lifecycle states and
// cannot amplify API-server load into distinguishable responses. It never
// authenticates. Infrastructure errors are returned wrapped for a 500
// response (without echoing the mcpClient name).
func (h *Handler) classifyMCPClientTokenFailure(ctx context.Context, token string) error {
	mcpClientName, err := parseMCPClientToken(token)
	if err != nil {
		return errAgentTokenInvalid
	}

	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := h.client.Get(ctx, client.ObjectKey{Name: mcpClientName, Namespace: h.namespace}, mcpClient); err != nil {
		if apierrors.IsNotFound(err) {
			return errAgentTokenInvalid
		}
		return fmt.Errorf("failed to load mcpClient for token verification: %w", err)
	}

	secret := &corev1.Secret{}
	if err := h.client.Get(ctx, client.ObjectKey{Name: mcpClientTokenSecretName(mcpClientName), Namespace: h.namespace}, secret); err != nil {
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
	if mcpClient.Spec.Disabled {
		return errAgentTokenRevoked
	}
	expiresAt, err := time.Parse(time.RFC3339, string(secret.Data["expiresAt"]))
	if err != nil || !h.mcpClientTokens.now().Before(expiresAt) {
		return errAgentTokenExpired
	}
	return errAgentTokenInvalid
}

// agentAuthErrorStatus maps a typed agent authentication error to the HTTP
// status a handler should respond with.
func agentAuthErrorStatus(err error) int {
	switch {
	case errors.Is(err, errAgentTokenExpired), errors.Is(err, errAgentTokenRevoked),
		errors.Is(err, errAgentAccountForbidden):
		return http.StatusForbidden
	case errors.Is(err, errAgentAuthMissingToken), errors.Is(err, errAgentAuthMalformedHeader), errors.Is(err, errAgentTokenInvalid):
		return http.StatusUnauthorized
	default:
		return http.StatusInternalServerError
	}
}
