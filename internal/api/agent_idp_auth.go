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
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/krkn-chaos/krkn-operator/pkg/identity"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// agentVerifierCache caches one AccessTokenVerifier per identity provider
// configuration. Discovery is a network round trip to the provider, so it is
// done at most once per TTL per configuration; the cache key covers every
// field that changes trust (provider ID, issuer, audience, session epoch, CA
// certificate, TLS verification), so rotating any of them takes effect on the
// next request. Entry build happens outside the lock so a slow discovery
// never serializes unrelated requests; concurrent misses simply race and the
// last writer wins.
type agentVerifierCache struct {
	mu      sync.Mutex
	entries map[string]agentVerifierEntry
	ttl     time.Duration
	now     func() time.Time
}

type agentVerifierEntry struct {
	verifier   *identity.AccessTokenVerifier
	httpClient *http.Client
	expires    time.Time
}

func newAgentVerifierCache() *agentVerifierCache {
	return &agentVerifierCache{entries: map[string]agentVerifierEntry{}, ttl: 10 * time.Minute, now: time.Now}
}

// get returns a live verifier for cfg, building one when the cached entry is
// missing or expired. Stale entries are evicted and their idle connections
// released.
func (c *agentVerifierCache) get(ctx context.Context, cfg identityProviderConfig) (*identity.AccessTokenVerifier, error) {
	key := agentVerifierKey(cfg)
	c.mu.Lock()
	if entry, ok := c.entries[key]; ok && c.now().Before(entry.expires) {
		c.mu.Unlock()
		return entry.verifier, nil
	}
	c.mu.Unlock()

	httpClient, err := identity.NewHTTPClient(cfg.CACert, cfg.SkipTLSVerify)
	if err != nil {
		return nil, fmt.Errorf("build identity provider HTTP client: %w", err)
	}
	verifier, err := identity.NewAccessTokenVerifier(ctx, cfg.ID, cfg.Issuer, cfg.AgentAudience, httpClient)
	if err != nil {
		httpClient.CloseIdleConnections()
		return nil, fmt.Errorf("discover identity provider: %w", err)
	}

	c.mu.Lock()
	for k, entry := range c.entries {
		if !c.now().Before(entry.expires) {
			delete(c.entries, k)
			entry.httpClient.CloseIdleConnections()
			entry.verifier.CloseIdleConnections()
		}
	}
	c.entries[key] = agentVerifierEntry{verifier: verifier, httpClient: httpClient, expires: c.now().Add(c.ttl)}
	c.mu.Unlock()
	return verifier, nil
}

func agentVerifierKey(cfg identityProviderConfig) string {
	sum := sha256.Sum256([]byte(cfg.CACert))
	return strings.Join([]string{cfg.ID, cfg.Issuer, cfg.AgentAudience, cfg.SessionEpoch,
		fmt.Sprint(cfg.SkipTLSVerify), hex.EncodeToString(sum[:])}, "|")
}

// authenticateAgentIdPToken verifies an identity-provider-issued bearer
// token. The unverified issuer claim is read only to select the provider;
// every security decision is made by the verifier, which checks the
// signature, the discovered issuer, the configured audience and the expiry.
// The verified external identity is then mapped to the operator user account
// exactly as console sign-in does, so the caller's krkn groups come from the
// same KrknUserGroup external mappings.
//
// Failure mapping: every token-level failure (unknown issuer, provider not
// opted in, wrong audience, bad signature, expiry) collapses to the generic
// errAgentTokenInvalid (401) so callers cannot probe provider configuration;
// a blocked or disabled account is errAgentAccountForbidden (403), reachable
// only after the signature proved possession; infrastructure failures are
// returned wrapped for a 500.
func (h *Handler) authenticateAgentIdPToken(ctx context.Context, token string) (AgentCallerContext, error) {
	iss, err := unverifiedIssuer(token)
	if err != nil {
		return AgentCallerContext{}, errAgentTokenInvalid
	}

	providers, _, err := h.providerStore.list(ctx)
	if err != nil {
		return AgentCallerContext{}, fmt.Errorf("list identity providers: %w", err)
	}
	var match *identityProviderConfig
	for i := range providers {
		p := providers[i]
		if p.Enabled && p.AgentTokensEnabled && !p.Deleting && p.Issuer == iss {
			if match != nil {
				log.FromContext(ctx).Info("multiple identity providers accept agent tokens for one issuer",
					"issuer", iss)
				return AgentCallerContext{}, errAgentTokenInvalid
			}
			match = &providers[i]
		}
	}
	if match == nil {
		return AgentCallerContext{}, errAgentTokenInvalid
	}

	verifier, err := h.agentVerifiers.get(ctx, *match)
	if err != nil {
		return AgentCallerContext{}, fmt.Errorf("build agent token verifier: %w", err)
	}
	principal, expiry, err := verifier.Verify(ctx, token)
	if err != nil {
		return AgentCallerContext{}, errAgentTokenInvalid
	}

	user, err := h.ensureExternalUser(ctx, principal.Identity, principal)
	if err != nil {
		if isExternalUserDenied(err) {
			return AgentCallerContext{}, errAgentAccountForbidden
		}
		return AgentCallerContext{}, fmt.Errorf("resolve agent user account: %w", err)
	}

	return AgentCallerContext{
		Kind:            AgentCallerUser,
		PrincipalID:     user.Spec.UserID,
		UserID:          user.Spec.UserID,
		Username:        principal.Username,
		Provider:        match.ID,
		Groups:          principal.Groups,
		ExternalIssuer:  principal.Identity.Issuer,
		ExternalSubject: principal.Identity.Subject,
		AccountUID:      string(user.UID),
		ExpiresAt:       expiry,
		ValidatedAt:     time.Now(),
	}, nil
}

// isExternalUserDenied reports whether err is an account-level denial rather
// than an infrastructure failure.
func isExternalUserDenied(err error) bool {
	return errors.Is(err, errExternalUserDenied)
}

// unverifiedIssuer reads the issuer claim from the token payload WITHOUT
// verifying anything. It is used only to pick the provider whose verifier
// then checks the issuer cryptographically; it must never gate a security
// decision on its own.
func unverifiedIssuer(token string) (string, error) {
	_, rest, ok := strings.Cut(token, ".")
	if !ok {
		return "", errAgentTokenInvalid
	}
	payload, _, ok := strings.Cut(rest, ".")
	if !ok {
		return "", errAgentTokenInvalid
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(payload, "="))
	if err != nil {
		return "", errAgentTokenInvalid
	}
	var claims struct {
		Issuer string `json:"iss"`
	}
	if err := json.Unmarshal(decoded, &claims); err != nil || claims.Issuer == "" {
		return "", errAgentTokenInvalid
	}
	return claims.Issuer, nil
}
