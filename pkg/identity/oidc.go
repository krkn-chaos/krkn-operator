package identity

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// OIDCPrincipal is a verified user identity returned by an OIDC authenticator.
// Groups are the exact values emitted by the provider's groups claim.
type OIDCPrincipal struct {
	Identity   ExternalIdentity
	Username   string
	Email      string
	GivenName  string
	FamilyName string
	Groups     []string
}

// OIDCAuthenticator is the public login contract for OIDC providers. The API
// layer owns state, nonce, PKCE verifier storage and operator session issuance;
// implementations own provider discovery, code exchange and ID token checking.
type OIDCAuthenticator interface {
	Name() string
	AuthCodeURL(ctx context.Context, state, nonce, verifier string) (string, error)
	VerifyCode(ctx context.Context, code, verifier, expectedNonce string) (*OIDCPrincipal, error)
}

// OIDCClient implements OIDCAuthenticator for any compliant OIDC issuer.
// Keycloak and Dex differ in configuration and group claim mapping, not flow.
type OIDCClient struct {
	name, issuer, clientID, clientSecret, redirectURL string
	httpClient                                        *http.Client
	extraScopes                                       []string
}

// NewOIDCClient configures a provider without making a network request.
// clientSecret may be empty for a public PKCE client; confidential deployments
// should supply it from a Kubernetes Secret. extraScopes adds provider-specific
// OIDC scopes, such as Dex's "groups" scope, without changing the shared flow.
func NewOIDCClient(name, issuer, clientID, clientSecret, redirectURL string, client *http.Client, extraScopes ...string) (*OIDCClient, error) {
	if name == "" || issuer == "" || clientID == "" || redirectURL == "" {
		return nil, fmt.Errorf("incomplete OIDC provider configuration")
	}
	if client == nil {
		client = http.DefaultClient
	}
	return &OIDCClient{name: name, issuer: issuer, clientID: clientID, clientSecret: clientSecret, redirectURL: redirectURL,
		httpClient: client, extraScopes: append([]string(nil), extraScopes...)}, nil
}

// Name returns the provider alias used in external group mappings.
func (c *OIDCClient) Name() string { return c.name }

func (c *OIDCClient) config(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	ctx, cancel := context.WithTimeout(oidc.ClientContext(ctx, c.httpClient), 10*time.Second)
	defer cancel()
	provider, err := oidc.NewProvider(ctx, c.issuer)
	if err != nil {
		return nil, nil, fmt.Errorf("discover OIDC issuer: %w", err)
	}
	scopes := []string{oidc.ScopeOpenID, "profile", "email"}
	seen := map[string]struct{}{oidc.ScopeOpenID: {}, "profile": {}, "email": {}}
	for _, scope := range c.extraScopes {
		if scope == "" {
			continue
		}
		if _, exists := seen[scope]; exists {
			continue
		}
		seen[scope] = struct{}{}
		scopes = append(scopes, scope)
	}
	return provider, &oauth2.Config{ClientID: c.clientID, ClientSecret: c.clientSecret,
		RedirectURL: c.redirectURL, Endpoint: provider.Endpoint(), Scopes: scopes}, nil
}

// AuthCodeURL starts Authorization Code + PKCE using caller-generated state,
// nonce and verifier. The caller must store and validate these values securely.
func (c *OIDCClient) AuthCodeURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	if state == "" || nonce == "" || verifier == "" {
		return "", fmt.Errorf("incomplete OIDC login transaction")
	}
	_, config, err := c.config(ctx)
	if err != nil {
		return "", err
	}
	return config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

type oidcClaims struct {
	Name       string   `json:"name"`
	Username   string   `json:"preferred_username"`
	Email      string   `json:"email"`
	GivenName  string   `json:"given_name"`
	FamilyName string   `json:"family_name"`
	Groups     []string `json:"groups"`
}

// VerifyCode exchanges the code with PKCE, verifies the ID token's issuer,
// signature, audience, expiry and nonce, then returns the stable identity.
func (c *OIDCClient) VerifyCode(ctx context.Context, code, verifier, expectedNonce string) (*OIDCPrincipal, error) {
	if code == "" || verifier == "" || expectedNonce == "" {
		return nil, fmt.Errorf("incomplete OIDC callback")
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(ctx, c.httpClient), 10*time.Second)
	defer cancel()
	provider, config, err := c.config(ctx)
	if err != nil {
		return nil, err
	}
	tokens, err := config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("OIDC code exchange: %w", err)
	}
	rawID, ok := tokens.Extra("id_token").(string)
	if !ok {
		return nil, fmt.Errorf("missing OIDC ID token")
	}
	id, err := provider.Verifier(&oidc.Config{ClientID: c.clientID}).Verify(ctx, rawID)
	if err != nil || id.Nonce != expectedNonce || id.Subject == "" {
		return nil, fmt.Errorf("invalid OIDC ID token or nonce")
	}
	var claims oidcClaims
	if err := id.Claims(&claims); err != nil {
		return nil, fmt.Errorf("decode OIDC claims: %w", err)
	}
	username := claims.Username
	if username == "" {
		username = claims.Email
	}
	if username == "" {
		username = id.Subject
	}
	givenName, familyName := oidcProfileNames(claims.GivenName, claims.FamilyName, claims.Name)
	return &OIDCPrincipal{Identity: ExternalIdentity{Provider: c.name, Issuer: id.Issuer, Subject: id.Subject},
		Username: username, Email: claims.Email, GivenName: givenName,
		FamilyName: familyName, Groups: claims.Groups}, nil
}

// oidcProfileNames prefers structured OIDC profile claims. If only one
// structured field is present, it derives the other only when that field is a
// matching prefix or suffix of the full name. With neither field, it falls
// back to splitting the full name at the last whitespace boundary.
func oidcProfileNames(givenName, familyName, fullName string) (string, string) {
	givenName = strings.TrimSpace(givenName)
	familyName = strings.TrimSpace(familyName)
	parts := strings.Fields(fullName)
	if len(parts) == 0 || (givenName != "" && familyName != "") {
		return givenName, familyName
	}

	givenParts := strings.Fields(givenName)
	familyParts := strings.Fields(familyName)
	switch {
	case len(givenParts) > 0 && len(familyParts) == 0:
		if len(parts) > len(givenParts) && equalNameParts(parts[:len(givenParts)], givenParts) {
			familyName = strings.Join(parts[len(givenParts):], " ")
		}
	case len(familyParts) > 0 && len(givenParts) == 0:
		if len(parts) > len(familyParts) && equalNameParts(parts[len(parts)-len(familyParts):], familyParts) {
			givenName = strings.Join(parts[:len(parts)-len(familyParts)], " ")
		}
	case len(parts) == 1:
		givenName = parts[0]
	default:
		givenName = strings.Join(parts[:len(parts)-1], " ")
		familyName = parts[len(parts)-1]
	}
	return givenName, familyName
}

func equalNameParts(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
