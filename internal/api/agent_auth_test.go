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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// newAgentAuthTestHandler builds a Handler wired to a mcpClient token service over
// a fake client with a deterministic clock, reusing the mcpClient token test
// harness. Returns the handler and a pointer to the controllable clock.
func newAgentAuthTestHandler(t *testing.T, mcpClients ...runtime.Object) (*Handler, *time.Time) {
	t.Helper()
	svc, c, now := newMCPClientTokenTestService(t, mcpClients...)
	return &Handler{client: c, namespace: "default", mcpClientTokens: svc}, now
}

// agentAuthRequest builds a GET request with the given Authorization header
// value; an empty value omits the header entirely.
func agentAuthRequest(headerValue string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/scenarios", nil)
	if headerValue != "" {
		r.Header.Set("Authorization", headerValue)
	}
	return r
}

// bearerHeader is the well-formed header for a token.
func bearerHeader(token string) string {
	return "Bearer " + token
}

func TestAuthenticateAgent(t *testing.T) {
	t.Run("valid token returns verified mcpClient context", func(t *testing.T) {
		h, now := newAgentAuthTestHandler(t, mcpClientFixtureWithUID("ci-bot", "uid-ci-bot", false))
		issued, err := h.mcpClientTokens.Issue(context.Background(), "ci-bot")
		if err != nil {
			t.Fatalf("Issue failed: %v", err)
		}

		got, err := h.AuthenticateAgent(context.Background(), agentAuthRequest(bearerHeader(issued.Token)))
		if err != nil {
			t.Fatalf("AuthenticateAgent failed: %v", err)
		}
		if got.MCPClientName != "ci-bot" {
			t.Errorf("MCPClientName = %q, want %q", got.MCPClientName, "ci-bot")
		}
		if got.MCPClientUID != "uid-ci-bot" {
			t.Errorf("MCPClientUID = %q, want %q", got.MCPClientUID, "uid-ci-bot")
		}
		if !got.ExpiresAt.Equal(issued.ExpiresAt) {
			t.Errorf("ExpiresAt = %v, want %v", got.ExpiresAt, issued.ExpiresAt)
		}
		if !got.ValidatedAt.Equal(*now) {
			t.Errorf("ValidatedAt = %v, want %v", got.ValidatedAt, *now)
		}
		if p := got.Principal(); p.MCPClientName != "ci-bot" {
			t.Errorf("Principal().MCPClientName = %q, want %q", p.MCPClientName, "ci-bot")
		}
	})

	tests := []struct {
		name string
		// setup returns the full Authorization header value for the case
		// ("" means no header) and, for leakage checks, the raw token.
		setup   func(t *testing.T, h *Handler, now *time.Time) (header string, token string)
		wantErr error
	}{
		{
			name: "missing authorization header",
			setup: func(t *testing.T, h *Handler, now *time.Time) (string, string) {
				return "", ""
			},
			wantErr: errAgentAuthMissingToken,
		},
		{
			name: "wrong scheme",
			setup: func(t *testing.T, h *Handler, now *time.Time) (string, string) {
				return "Basic krkn_mcpclient_ci-bot.xxx", ""
			},
			wantErr: errAgentAuthMalformedHeader,
		},
		{
			name: "bearer without token",
			setup: func(t *testing.T, h *Handler, now *time.Time) (string, string) {
				return "Bearer ", ""
			},
			wantErr: errAgentAuthMalformedHeader,
		},
		{
			name: "bearer with embedded space",
			setup: func(t *testing.T, h *Handler, now *time.Time) (string, string) {
				return "Bearer one two", ""
			},
			wantErr: errAgentAuthMalformedHeader,
		},
		{
			name: "garbage token",
			setup: func(t *testing.T, h *Handler, now *time.Time) (string, string) {
				token := "not-a-mcp-client-token"
				return bearerHeader(token), token
			},
			wantErr: errAgentTokenInvalid,
		},
		{
			name: "unknown mcpClient name in token",
			setup: func(t *testing.T, h *Handler, now *time.Time) (string, string) {
				token := "krkn_mcpclient_ghost.AAAA"
				return bearerHeader(token), token
			},
			wantErr: errAgentTokenInvalid,
		},
		{
			name: "expired token",
			setup: func(t *testing.T, h *Handler, now *time.Time) (string, string) {
				issued, err := h.mcpClientTokens.Issue(context.Background(), "ci-bot")
				if err != nil {
					t.Fatalf("Issue failed: %v", err)
				}
				*now = now.Add(mcpClientTokenTTL + time.Minute)
				return bearerHeader(issued.Token), issued.Token
			},
			wantErr: errAgentTokenExpired,
		},
		{
			name: "revoked token",
			setup: func(t *testing.T, h *Handler, now *time.Time) (string, string) {
				issued, err := h.mcpClientTokens.Issue(context.Background(), "ci-bot")
				if err != nil {
					t.Fatalf("Issue failed: %v", err)
				}
				if err := h.mcpClientTokens.Revoke(context.Background(), "ci-bot"); err != nil {
					t.Fatalf("Revoke failed: %v", err)
				}
				return bearerHeader(issued.Token), issued.Token
			},
			// Revocation deletes the token Secret, so possession can no
			// longer be hash-proven afterwards: the hardened classifier
			// collapses this to generic invalid credentials (no lifecycle oracle
			// for unauthenticated callers).
			wantErr: errAgentTokenInvalid,
		},
		{
			name: "disabled mcpClient",
			setup: func(t *testing.T, h *Handler, now *time.Time) (string, string) {
				issued, err := h.mcpClientTokens.Issue(context.Background(), "ci-bot")
				if err != nil {
					t.Fatalf("Issue failed: %v", err)
				}
				mcpClient := &krknv1alpha1.KrknMCPClient{}
				if err := h.client.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, mcpClient); err != nil {
					t.Fatalf("get mcpclient: %v", err)
				}
				mcpClient.Spec.Disabled = true
				if err := h.client.Update(context.Background(), mcpClient); err != nil {
					t.Fatalf("disable mcpclient: %v", err)
				}
				return bearerHeader(issued.Token), issued.Token
			},
			wantErr: errAgentTokenRevoked,
		},
		{
			name: "tampered token",
			setup: func(t *testing.T, h *Handler, now *time.Time) (string, string) {
				issued, err := h.mcpClientTokens.Issue(context.Background(), "ci-bot")
				if err != nil {
					t.Fatalf("Issue failed: %v", err)
				}
				tampered := issued.Token + "x"
				return bearerHeader(tampered), tampered
			},
			wantErr: errAgentTokenInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, now := newAgentAuthTestHandler(t, mcpClientFixtureWithUID("ci-bot", "uid-ci-bot", false))
			header, token := tt.setup(t, h, now)

			got, err := h.AuthenticateAgent(context.Background(), agentAuthRequest(header))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("AuthenticateAgent err = %v, want %v", err, tt.wantErr)
			}
			if got.MCPClientName != "" || got.MCPClientUID != "" {
				t.Errorf("context = %+v, want zero value on failure", got)
			}
			if token != "" {
				if msg := err.Error(); strings.Contains(msg, token) {
					t.Errorf("error message leaks token material: %q", msg)
				}
			}
		})
	}
}

func TestAgentAuthErrorStatus(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"missing token", errAgentAuthMissingToken, http.StatusUnauthorized},
		{"malformed header", errAgentAuthMalformedHeader, http.StatusUnauthorized},
		{"invalid token", errAgentTokenInvalid, http.StatusUnauthorized},
		{"expired token", errAgentTokenExpired, http.StatusForbidden},
		{"revoked token", errAgentTokenRevoked, http.StatusForbidden},
		{"wrapped revoked", errors.Join(errAgentTokenRevoked), http.StatusForbidden},
		{"infra error", errors.New("boom"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := agentAuthErrorStatus(tt.err); got != tt.want {
				t.Errorf("agentAuthErrorStatus(%v) = %d, want %d", tt.err, got, tt.want)
			}
		})
	}
}

func TestAuthenticateAgent_RevalidatesEveryRequest(t *testing.T) {
	h, _ := newAgentAuthTestHandler(t, mcpClientFixtureWithUID("ci-bot", "uid-ci-bot", false))
	issued, err := h.mcpClientTokens.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	r := agentAuthRequest(bearerHeader(issued.Token))

	if _, err := h.AuthenticateAgent(context.Background(), r); err != nil {
		t.Fatalf("first AuthenticateAgent failed: %v", err)
	}
	if err := h.mcpClientTokens.Revoke(context.Background(), "ci-bot"); err != nil {
		t.Fatalf("Revoke failed: %v", err)
	}
	// No caching: the very next request must observe the revocation.
	// Revocation deletes the Secret, so the hardened classifier reports
	// generic invalid credentials (possession can no longer be proven);
	// either way the request must fail closed.
	if _, err := h.AuthenticateAgent(context.Background(), r); !errors.Is(err, errAgentTokenInvalid) {
		t.Fatalf("second AuthenticateAgent err = %v, want errAgentTokenInvalid", err)
	}
}
