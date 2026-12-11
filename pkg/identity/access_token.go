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

package identity

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// AccessTokenVerifier verifies bearer access tokens issued by one OIDC
// provider for one audience. Unlike OIDCClient, which drives the
// authorization-code login flow, this type only validates tokens that were
// issued directly to a caller (for example through token exchange), so there
// is no state, nonce or code exchange involved.
//
// Verification covers the token signature (through the provider's published
// JWKS), the issuer (against the discovered issuer URL), the audience (the
// configured audience must appear in the token's aud claim), the expiry and
// the subject. Remote key sets are cached and refreshed by go-oidc when an
// unknown key id is presented, so key rotation needs no operator action.
type AccessTokenVerifier struct {
	provider   string
	issuer     string
	audience   string
	verifier   *oidc.IDTokenVerifier
	httpClient *httpClientShim
}

// httpClientShim exists only to keep a reference for connection cleanup; the
// client itself is injected through the context during discovery.
type httpClientShim struct{ closeIdle func() }

// NewAccessTokenVerifier performs OIDC discovery for issuer and returns a
// verifier for tokens carrying audience. providerID names the provider for
// error context only; it is never trusted from tokens. httpClient may be nil,
// in which case http.DefaultClient is used. Use identity.NewHTTPClient to
// build a client that trusts a private CA.
func NewAccessTokenVerifier(ctx context.Context, providerID, issuer, audience string,
	httpClient *http.Client) (*AccessTokenVerifier, error) {
	if providerID == "" || issuer == "" || audience == "" {
		return nil, fmt.Errorf("incomplete access token verifier configuration")
	}
	discoveryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if httpClient != nil {
		discoveryCtx = oidc.ClientContext(discoveryCtx, httpClient)
	}
	provider, err := oidc.NewProvider(discoveryCtx, issuer)
	if err != nil {
		return nil, fmt.Errorf("discover OIDC issuer: %w", err)
	}
	// Setting ClientID to the audience makes go-oidc require the audience to
	// appear in the token's aud claim, so a token minted for another consumer
	// of the same provider never verifies.
	verifier := provider.Verifier(&oidc.Config{ClientID: audience})
	shim := &httpClientShim{}
	if httpClient != nil {
		shim.closeIdle = httpClient.CloseIdleConnections
	}
	return &AccessTokenVerifier{provider: providerID, issuer: issuer, audience: audience,
		verifier: verifier, httpClient: shim}, nil
}

// CloseIdleConnections releases cached connections of the injected HTTP
// client, if any.
func (v *AccessTokenVerifier) CloseIdleConnections() {
	if v.httpClient != nil && v.httpClient.closeIdle != nil {
		v.httpClient.closeIdle()
	}
}

// Verify validates rawToken and returns the verified principal together with
// the token's expiry. Any failure — bad signature, wrong issuer, wrong or
// missing audience, expired or not yet valid, missing subject — returns an
// error that carries no token material. Claims are decoded with the same
// claim set as console login (preferred_username, email, given_name,
// family_name, groups); the username falls back to email, then subject.
func (v *AccessTokenVerifier) Verify(ctx context.Context, rawToken string) (*OIDCPrincipal, time.Time, error) {
	if rawToken == "" {
		return nil, time.Time{}, fmt.Errorf("empty access token")
	}
	idToken, err := v.verifier.Verify(ctx, rawToken)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("invalid access token")
	}
	if idToken.Subject == "" {
		return nil, time.Time{}, fmt.Errorf("access token has no subject")
	}
	var claims oidcClaims
	if err := idToken.Claims(&claims); err != nil {
		return nil, time.Time{}, fmt.Errorf("decode access token claims: %w", err)
	}
	username := claims.Username
	if username == "" {
		username = claims.Email
	}
	if username == "" {
		username = idToken.Subject
	}
	principal := &OIDCPrincipal{
		Identity:   ExternalIdentity{Provider: v.provider, Issuer: idToken.Issuer, Subject: idToken.Subject},
		Username:   username,
		Email:      claims.Email,
		GivenName:  claims.GivenName,
		FamilyName: claims.FamilyName,
		Groups:     claims.Groups,
	}
	return principal, idToken.Expiry, nil
}
