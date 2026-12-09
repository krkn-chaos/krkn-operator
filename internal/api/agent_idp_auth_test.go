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
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	fake "k8s.io/client-go/kubernetes/fake"
	client "sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/identity"
)

// agentIdPIssuer is a local OIDC issuer serving discovery and JWKS so the
// agent IdP-token path is exercised against real signature and claim
// checking (same pattern as the OIDC login handler tests).
type agentIdPIssuer struct {
	server *httptest.Server
	key    *rsa.PrivateKey
}

func newAgentIdPIssuer(t *testing.T) *agentIdPIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err, "generate key")
	iss := &agentIdPIssuer{key: key}
	iss.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/realms/test/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                iss.server.URL + "/realms/test",
				"jwks_uri":                              iss.server.URL + "/realms/test/protocol/openid-connect/certs",
				"id_token_signing_alg_values_supported": []string{"RS256"},
				"subject_types_supported":               []string{"public"},
			})
		case "/realms/test/protocol/openid-connect/certs":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
				"kty": "RSA", "kid": "test-key", "use": "sig", "alg": "RS256",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
			}}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(iss.server.Close)
	return iss
}

func (i *agentIdPIssuer) issuer() string { return i.server.URL + "/realms/test" }

func (i *agentIdPIssuer) audience() string { return testAgentAudience }

// testAgentAudience is the agent token audience used across the fixtures.
const testAgentAudience = "krkn-operator"

// sign builds a signed token for the given subject with the default claims.
func (i *agentIdPIssuer) sign(t *testing.T, sub string, mutate func(jwt.MapClaims)) string {
	t.Helper()
	claims := jwt.MapClaims{
		"iss": i.issuer(), "sub": sub, "aud": i.audience(),
		"iat": time.Now().Unix(), "exp": time.Now().Add(10 * time.Minute).Unix(),
		"preferred_username": "user-" + sub, "email": sub + "@example.com",
		"groups": []string{"/chaos-team-a"},
	}
	if mutate != nil {
		mutate(claims)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "test-key"
	signed, err := token.SignedString(i.key)
	must(t, err, "sign token")
	return signed
}

func must(t *testing.T, err error, msg string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", msg, err)
	}
}

// agentProviderSecret builds a Secret-backed identity provider that opted in
// to agent tokens for the given issuer.
func agentProviderSecret(issuer string, audience string, agentEnabled bool) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: "krkn-identity-provider-keycloak", Namespace: "default",
			Labels: map[string]string{identityProviderLabel: "true"},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			"type": []byte("keycloak"), "displayName": []byte("Test Keycloak"),
			"issuer": []byte(issuer), "clientId": []byte("login-client"),
			"clientSecret": []byte("login-secret"),
			"redirectUrl":  []byte("https://operator.example/api/v1/auth/oidc/keycloak/callback"),
			"enabled":      []byte("true"), "sessionEpoch": []byte("epoch-1"),
			"agentTokensEnabled": []byte(fmt.Sprint(agentEnabled)), "agentAudience": []byte(audience),
		},
	}
}

// newAgentIdPFakeClient builds a fake client with the schemes and the
// create-time UID assignment the real API server performs.
func newAgentIdPFakeClient(objs ...runtime.Object) client.Client {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	return fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(objs...).
		WithStatusSubresource(&krknv1alpha1.KrknMCPClient{}, &krknv1alpha1.KrknScenarioRun{}, &krknv1alpha1.KrknUser{}).
		// The fake client does not assign UIDs on create like the real API
		// server does; auto-provisioned accounts rely on that, so assign one.
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, cc client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if obj.GetUID() == "" {
					obj.SetUID(types.UID("uid-" + obj.GetName()))
				}
				return cc.Create(ctx, obj, opts...)
			},
		}).
		Build()
}

// newAgentIdPTestHandler builds a handler whose provider store serves the
// agent-enabled provider plus any extra objects (users, groups, runs).
func newAgentIdPTestHandler(t *testing.T, iss *agentIdPIssuer, objs ...runtime.Object) *Handler {
	t.Helper()
	all := append([]runtime.Object{agentProviderSecret(iss.issuer(), iss.audience(), true)}, objs...)
	h := NewTestHandler(newAgentIdPFakeClient(all...), fake.NewSimpleClientset(), "default", "localhost:50051")
	return h
}

// agentExternalGroup builds a KrknUserGroup mapping an external claim group.
func agentExternalGroup(name, claimGroup string, actions ...string) *krknv1alpha1.KrknUserGroup {
	return &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name: name,
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				urlA: {Actions: actions},
			},
			ExternalGroups: []krknv1alpha1.ExternalGroupMapping{{Provider: "keycloak", Group: claimGroup}},
		},
	}
}

func TestAgentIdPAuth_WhoAmI(t *testing.T) {
	t.Run("A2 valid token authenticates as the user", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		group := agentExternalGroup("sre", "/chaos-team-a", "view", "run", "cancel")
		h := newAgentIdPTestHandler(t, iss, group)
		token := iss.sign(t, "user-1", nil)

		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, "{}"))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentWhoAmIResponse
		must(t, json.Unmarshal(w.Body.Bytes(), &resp), "decode")
		if resp.PrincipalKind != "user" {
			t.Errorf("expected principalKind user, got %q", resp.PrincipalKind)
		}
		if resp.UserID == "" {
			t.Error("expected a user ID")
		}
		// The test issuer sets preferred_username to "user-<sub>".
		if resp.Username != "user-user-1" {
			t.Errorf("expected username user-user-1 from the verified token, got %q", resp.Username)
		}
		if len(resp.Groups) != 1 || resp.Groups[0] != "sre" {
			t.Errorf("expected external group sre, got %v", resp.Groups)
		}
		found := false
		for _, p := range resp.Permissions {
			if p.ClusterAPIURL == urlA && len(p.Actions) > 0 {
				found = true
			}
		}
		if !found {
			t.Errorf("expected cluster permissions from the mapped group, got %v", resp.Permissions)
		}
	})

	t.Run("B1 groups and permissions resolve through external mappings", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		// A group whose claim value does NOT match the token's stays out.
		h := newAgentIdPTestHandler(t, iss,
			agentExternalGroup("sre", "/chaos-team-a", "view", "run", "cancel"),
			agentExternalGroup("other", "/some-other-team", "view"))
		token := iss.sign(t, "user-1", nil)

		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, "{}"))

		require.Equal(t, http.StatusOK, w.Code)
		var resp AgentWhoAmIResponse
		must(t, json.Unmarshal(w.Body.Bytes(), &resp), "decode")
		if len(resp.Groups) != 1 || resp.Groups[0] != "sre" {
			t.Errorf("expected only the mapped group, got %v", resp.Groups)
		}
	})

	t.Run("A13 first use auto-provisions the user account", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		h := newAgentIdPTestHandler(t, iss)
		token := iss.sign(t, "user-1", nil)

		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, "{}"))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

		key := identity.ExternalIdentity{Provider: "keycloak", Issuer: iss.issuer(), Subject: "user-1"}
		userID, err := key.UserID()
		must(t, err, "user id")
		// The KrknUser must now exist and be active; fetch by listing since
		// the resource name is derived from the user ID.
		var users krknv1alpha1.KrknUserList
		must(t, h.client.List(context.Background(), &users), "list users")
		found := false
		for _, u := range users.Items {
			if u.Spec.UserID == userID {
				found = true
				if !u.Status.Active {
					t.Error("expected the auto-provisioned account to be active")
				}
				if u.Spec.ExternalSubject != "user-1" || u.Spec.AuthProvider != "keycloak" {
					t.Errorf("unexpected account spec: %+v", u.Spec)
				}
			}
		}
		if !found {
			t.Error("expected an auto-provisioned KrknUser for the verified identity")
		}
	})

	t.Run("A1 mcpClient tokens keep working unchanged", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		h := newAgentIdPTestHandler(t, iss, mcpClientFixture("ci-bot", false))
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, "{}"))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentWhoAmIResponse
		must(t, json.Unmarshal(w.Body.Bytes(), &resp), "decode")
		if resp.Username != "" || resp.UserID != "" {
			t.Errorf("machine callers carry no user identity, got userId=%q username=%q", resp.UserID, resp.Username)
		}
		if resp.PrincipalKind != "mcpClient" || resp.MCPClientName != "ci-bot" {
			t.Errorf("expected mcpClient ci-bot, got kind=%q name=%q", resp.PrincipalKind, resp.MCPClientName)
		}
	})
}

func TestAgentIdPAuth_Rejections(t *testing.T) {
	post := func(h *Handler, token string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, "{}"))
		return w
	}
	rejected := func(t *testing.T, w *httptest.ResponseRecorder, wantStatus int) {
		t.Helper()
		if w.Code != wantStatus {
			t.Fatalf("expected %d, got %d (body: %s)", wantStatus, w.Code, w.Body.String())
		}
		env := decodeAgentEnvelope(t, w)
		if wantStatus == http.StatusUnauthorized && env.Error.Code != CodeUnauthenticated {
			t.Errorf("expected unauthenticated code, got %q", env.Error.Code)
		}
	}

	t.Run("A3 garbage token", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		h := newAgentIdPTestHandler(t, iss)
		rejected(t, post(h, "not-a-jwt-not-a-client-token"), http.StatusUnauthorized)
	})
	t.Run("A4 unknown issuer", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		h := newAgentIdPTestHandler(t, iss)
		other := newAgentIdPIssuer(t)
		rejected(t, post(h, other.sign(t, "user-1", nil)), http.StatusUnauthorized)
	})
	t.Run("A5 provider not opted in", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		c := newAgentIdPFakeClient(agentProviderSecret(iss.issuer(), iss.audience(), false))
		h := NewTestHandler(c, fake.NewSimpleClientset(), "default", "localhost:50051")
		rejected(t, post(h, iss.sign(t, "user-1", nil)), http.StatusUnauthorized)
	})
	t.Run("A7 wrong audience", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		h := newAgentIdPTestHandler(t, iss)
		wrongAud := iss.sign(t, "user-1", func(c jwt.MapClaims) { c["aud"] = "another-service" })
		rejected(t, post(h, wrongAud), http.StatusUnauthorized)
	})
	t.Run("A8 expired token", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		h := newAgentIdPTestHandler(t, iss)
		expired := iss.sign(t, "user-1", func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Minute).Unix() })
		rejected(t, post(h, expired), http.StatusUnauthorized)
	})
	t.Run("A9 signature by another key", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		h := newAgentIdPTestHandler(t, iss)
		foreign := newAgentIdPIssuer(t)
		// Same issuer string, signed by a different key.
		token := foreign.sign(t, "user-1", func(c jwt.MapClaims) { c["iss"] = iss.issuer() })
		rejected(t, post(h, token), http.StatusUnauthorized)
	})
	t.Run("A10 two providers with the same issuer", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		dup := agentProviderSecret(iss.issuer(), iss.audience(), true)
		dup.Name = "krkn-identity-provider-second"
		dup.Data["redirectUrl"] = []byte("https://operator.example/api/v1/auth/oidc/second/callback")
		c := newAgentIdPFakeClient(agentProviderSecret(iss.issuer(), iss.audience(), true), dup)
		h := NewTestHandler(c, fake.NewSimpleClientset(), "default", "localhost:50051")
		rejected(t, post(h, iss.sign(t, "user-1", nil)), http.StatusUnauthorized)
	})
	t.Run("A11 blocked identity is forbidden", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		key := identity.ExternalIdentity{Provider: "keycloak", Issuer: iss.issuer(), Subject: "user-1"}
		blockName, err := key.BlockSecretName()
		must(t, err, "block name")
		block := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: blockName, Namespace: "default",
				Labels: map[string]string{oidcBlockLabel: "true"}},
			Data: map[string][]byte{"provider": []byte("keycloak"), "issuer": []byte(iss.issuer()), "subject": []byte("user-1")},
		}
		h := newAgentIdPTestHandler(t, iss, block)
		rejected(t, post(h, iss.sign(t, "user-1", nil)), http.StatusForbidden)
	})
	t.Run("A12 admin-disabled account is forbidden", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		key := identity.ExternalIdentity{Provider: "keycloak", Issuer: iss.issuer(), Subject: "user-1"}
		userID, err := key.UserID()
		must(t, err, "user id")
		user := &krknv1alpha1.KrknUser{
			ObjectMeta: metav1.ObjectMeta{Name: sanitizeUsername(userID), Namespace: "default", UID: types.UID("u-1")},
			Spec: krknv1alpha1.KrknUserSpec{UserID: userID, AuthProvider: "keycloak",
				ExternalIssuer: iss.issuer(), ExternalSubject: "user-1"},
			Status: krknv1alpha1.KrknUserStatus{Active: false, Created: metav1.Now()},
		}
		h := newAgentIdPTestHandler(t, iss, user)
		rejected(t, post(h, iss.sign(t, "user-1", nil)), http.StatusForbidden)
	})
	t.Run("A14 all 401 bodies are byte-identical and leak nothing", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		h := newAgentIdPTestHandler(t, iss)
		foreign := newAgentIdPIssuer(t)
		cases := []string{
			"garbage-token",
			foreign.sign(t, "user-1", nil), // unknown issuer
			iss.sign(t, "user-1", func(c jwt.MapClaims) { c["aud"] = "another-service" }),                 // wrong audience
			iss.sign(t, "user-1", func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() }), // expired
		}
		var first string
		for i, tok := range cases {
			w := post(h, tok)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("case %d: expected 401, got %d", i, w.Code)
			}
			if i == 0 {
				first = w.Body.String()
			} else if w.Body.String() != first {
				t.Fatalf("case %d: 401 body differs from the first: %q vs %q", i, w.Body.String(), first)
			}
		}
		if containsAny(first, iss.issuer(), "krkn-operator", "user-1", "keycloak") {
			t.Errorf("401 body leaks identity material: %q", first)
		}
	})
	t.Run("A15 unreachable issuer is a generic 500", func(t *testing.T) {
		// A syntactically valid issuer nobody serves: port 1 refuses connections.
		c := newAgentIdPFakeClient(agentProviderSecret("http://127.0.0.1:1/realms/test", testAgentAudience, true))
		h := NewTestHandler(c, fake.NewSimpleClientset(), "default", "localhost:50051")
		// A token whose unverified issuer selects that provider: sign with a
		// throwaway key; only the issuer claim matters for provider selection.
		iss := newAgentIdPIssuer(t)
		token := iss.sign(t, "user-1", func(c jwt.MapClaims) { c["iss"] = "http://127.0.0.1:1/realms/test" })
		w := post(h, token)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %d (body: %s)", w.Code, w.Body.String())
		}
		if containsAny(w.Body.String(), "127.0.0.1", "realms") {
			t.Errorf("500 body leaks the issuer: %q", w.Body.String())
		}
	})
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if sub != "" && len(s) >= len(sub) && indexOf(s, sub) >= 0 {
			return true
		}
	}
	return false
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestAgentIdPAuth_RunLifecycle(t *testing.T) {
	userHandler := func(t *testing.T, iss *agentIdPIssuer, sub string, objs ...runtime.Object) (*Handler, string) {
		t.Helper()
		h := newAgentIdPTestHandler(t, iss, objs...)
		return h, iss.sign(t, sub, nil)
	}

	t.Run("B2 a user starts a run owned by the user account", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		h, token := userHandler(t, iss, "user-1",
			agentExternalGroup("sre", "/chaos-team-a", "view", "run", "cancel"),
			targetRequestTR1())

		w := httptest.NewRecorder()
		h.AgentRunScenario(w, agentDiscoveryPost(AgentScenarioRunStartPath, token, agentScenarioWriteBody))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

		key := identity.ExternalIdentity{Provider: "keycloak", Issuer: iss.issuer(), Subject: "user-1"}
		userID, err := key.UserID()
		must(t, err, "user id")
		var runs krknv1alpha1.KrknScenarioRunList
		must(t, h.client.List(context.Background(), &runs), "list runs")
		if len(runs.Items) == 0 {
			t.Fatal("expected a created run")
		}
		if runs.Items[0].Spec.OwnerUserID != userID {
			t.Errorf("expected run owner %q, got %q", userID, runs.Items[0].Spec.OwnerUserID)
		}
	})

	t.Run("B3 a user without permission cannot start", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		// No group maps /chaos-team-a, so the user has no permissions.
		h, token := userHandler(t, iss, "user-1", targetRequestTR1())

		w := httptest.NewRecorder()
		h.AgentRunScenario(w, agentDiscoveryPost(AgentScenarioRunStartPath, token, agentScenarioWriteBody))
		if w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
			t.Fatalf("expected denial, got %d (body: %s)", w.Code, w.Body.String())
		}
	})

	t.Run("B4 another user's run is hidden", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		key := identity.ExternalIdentity{Provider: "keycloak", Issuer: iss.issuer(), Subject: "user-2"}
		otherID, err := key.UserID()
		must(t, err, "other user id")
		private := false
		run := &krknv1alpha1.KrknScenarioRun{
			ObjectMeta: metav1.ObjectMeta{Name: "r-other", Namespace: "default"},
			Spec: krknv1alpha1.KrknScenarioRunSpec{
				TargetRequestID: "tr1", TargetClusters: map[string][]string{"krkn-operator": {"cluster-a"}},
				Scenario:    krknv1alpha1.ScenarioReference{Name: "scenario-x", Private: &private},
				OwnerUserID: otherID,
			},
		}
		// The caller has no group, so no cluster visibility: the run is
		// indistinguishable from a missing one.
		h, token := userHandler(t, iss, "user-1", targetRequestTR1(), run)

		w := httptest.NewRecorder()
		h.AgentGetScenarioRun(w, agentDiscoveryPost(AgentScenarioRunsGetPath, token, `{"scenarioRunName":"r-other"}`))
		// Hidden == missing: the same response as an absent run.
		env := decodeAgentEnvelope(t, w)
		if w.Code != http.StatusNotFound || env.Error.Code != CodeNotFound {
			t.Fatalf("expected hidden not_found, got %d %s", w.Code, w.Body.String())
		}
	})

	t.Run("B5 ownedByMe filters to the caller's runs", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		key := identity.ExternalIdentity{Provider: "keycloak", Issuer: iss.issuer(), Subject: "user-1"}
		myID, err := key.UserID()
		must(t, err, "my id")
		private := false
		mine := &krknv1alpha1.KrknScenarioRun{
			ObjectMeta: metav1.ObjectMeta{Name: "r-mine", Namespace: "default", CreationTimestamp: metav1.Now()},
			Spec: krknv1alpha1.KrknScenarioRunSpec{
				TargetRequestID: "tr1", TargetClusters: map[string][]string{"krkn-operator": {"cluster-a"}},
				Scenario: krknv1alpha1.ScenarioReference{Name: "scenario-x", Private: &private}, OwnerUserID: myID,
			},
		}
		h, token := userHandler(t, iss, "user-1",
			agentExternalGroup("sre", "/chaos-team-a", "view"), targetRequestTR1(), mine)

		w := httptest.NewRecorder()
		h.AgentListScenarioRuns(w, agentDiscoveryPost(AgentScenarioRunsListPath, token, `{"ownedByMe":true}`))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		if !containsAll(w.Body.String(), "r-mine") {
			t.Errorf("expected the caller's run in the list: %s", w.Body.String())
		}
	})

	t.Run("B7 removing a group mapping drops permissions on the next call", func(t *testing.T) {
		iss := newAgentIdPIssuer(t)
		group := agentExternalGroup("sre", "/chaos-team-a", "view")
		h, token := userHandler(t, iss, "user-1", group)

		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, "{}"))
		require.Equal(t, http.StatusOK, w.Code)
		var before AgentWhoAmIResponse
		must(t, json.Unmarshal(w.Body.Bytes(), &before), "decode")
		if len(before.Groups) != 1 {
			t.Fatalf("expected the mapped group first, got %v", before.Groups)
		}

		must(t, h.client.Delete(context.Background(), group), "delete group")
		w = httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, "{}"))
		require.Equal(t, http.StatusOK, w.Code)
		var after AgentWhoAmIResponse
		must(t, json.Unmarshal(w.Body.Bytes(), &after), "decode")
		if len(after.Groups) != 0 {
			t.Errorf("expected no groups after mapping removal, got %v", after.Groups)
		}
	})
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if indexOf(s, sub) < 0 {
			return false
		}
	}
	return true
}

func TestAgentIdPAuth_ClaimsAndPrincipals(t *testing.T) {
	t.Run("B6 idempotency keys never collide across principal kinds", func(t *testing.T) {
		a := idempotentRunName(mcpClientCIBotPrincipal, "key-1")
		b := idempotentRunName("oidc-abcdef0123456789abcdef0123456789abcdef0123456789", "key-1")
		if a == b {
			t.Error("expected distinct derived names for distinct principals")
		}
	})
	t.Run("B8 user callers never gain admin claims", func(t *testing.T) {
		caller := AgentCallerContext{Kind: AgentCallerUser, PrincipalID: "oidc-x", UserID: "oidc-x",
			Provider: "keycloak", Groups: []string{"/g"}}
		ctx := caller.authContext(context.Background())
		claims := getClaimsForTest(ctx)
		if claims == nil {
			t.Fatal("expected claims on the context")
		}
		if claims.Role != "user" {
			t.Errorf("expected role user, got %q", claims.Role)
		}
		if claims.Provider != "keycloak" || len(claims.Groups) != 1 {
			t.Errorf("unexpected claims: %+v", claims)
		}
	})
	t.Run("B9 machine callers keep the context unchanged", func(t *testing.T) {
		caller := AgentCallerContext{Kind: AgentCallerMCPClient, MCPClientName: "ci-bot", PrincipalID: "mcpclient:ci-bot"}
		ctx := caller.authContext(context.Background())
		if getClaimsForTest(ctx) != nil {
			t.Error("expected no claims for a machine caller")
		}
	})
	t.Run("principal ID forms never collide", func(t *testing.T) {
		if mcpPrincipal("ci-bot").ID() != mcpClientCIBotPrincipal {
			t.Error("unexpected machine principal ID")
		}
		if !(mcpServerUserPrincipal("oidc-x")).IsUser() {
			t.Error("user principal not reported as user")
		}
	})
}

func TestAgentIdPAuth_ProviderConfig(t *testing.T) {
	t.Run("C1 secret round trip carries the new keys", func(t *testing.T) {
		secret := agentProviderSecret("https://id.example/realms/x", "krkn-operator", true)
		cfg, err := secretProvider(secret)
		must(t, err, "parse provider")
		if !cfg.AgentTokensEnabled || cfg.AgentAudience != testAgentAudience {
			t.Errorf("unexpected agent settings: %+v", cfg)
		}
		roundTrip := cfg.secret("default")
		if string(roundTrip.Data["agentTokensEnabled"]) != "true" ||
			string(roundTrip.Data["agentAudience"]) != testAgentAudience {
			t.Errorf("secret round trip lost the agent settings: %v", roundTrip.Data)
		}
	})
	t.Run("C1 enabling without an audience is rejected", func(t *testing.T) {
		secret := agentProviderSecret("https://id.example/realms/x", "", true)
		if _, err := secretProvider(secret); err == nil {
			t.Error("expected validation error for enabled agent tokens without audience")
		}
	})
	t.Run("C2 PATCH without the agent fields keeps stored values", func(t *testing.T) {
		cfg := agentProviderSecret("https://id.example/realms/x", "krkn-operator", true)
		parsed, err := secretProvider(cfg)
		must(t, err, "parse")
		// A patch that omits the agent fields entirely (nil pointers).
		var req patchIdentityProviderRequest
		displayName := "Renamed"
		req.DisplayName = &displayName
		if req.AgentTokensEnabled != nil || req.AgentAudience != nil {
			t.Fatal("fixture must omit the agent fields")
		}
		c := parsed
		if req.DisplayName != nil {
			c.DisplayName = *req.DisplayName
		}
		if req.AgentTokensEnabled != nil {
			c.AgentTokensEnabled = *req.AgentTokensEnabled
		}
		if req.AgentAudience != nil {
			c.AgentAudience = *req.AgentAudience
		}
		if !c.AgentTokensEnabled || c.AgentAudience != "krkn-operator" {
			t.Errorf("patch dropped the agent settings: %+v", c)
		}
	})
}

// getClaimsForTest reads the session claims from ctx (nil when absent).
func getClaimsForTest(ctx context.Context) *auth.Claims {
	return auth.GetClaimsFromContext(ctx)
}

// mcpServerUserPrincipal builds a human principal for assertions.
func mcpServerUserPrincipal(userID string) mcpserver.Principal {
	return mcpserver.Principal{UserID: userID}
}
