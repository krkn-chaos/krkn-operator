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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
)

// newMCPClientsTestHandler builds a Handler with a fake client for mcpClient admin API tests.
func newMCPClientsTestHandler(t *testing.T, objs ...runtime.Object) (*Handler, client.Client) {
	t.Helper()
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	c := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(objs...).
		WithStatusSubresource(&krknv1alpha1.KrknMCPClient{}).
		Build()

	h := NewTestHandler(c, fake.NewSimpleClientset(), "default", "localhost:50051")
	return h, c
}

func createMCPClientUserContext(role string) context.Context {
	claims := &auth.Claims{UserID: "user1@test.local", Role: role, Name: "User"}
	return context.WithValue(context.Background(), auth.UserClaimsKey, claims)
}

func doMCPClientsRequest(t *testing.T, h *Handler, method, path string, body any, ctx context.Context) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()
	h.MCPClientsRouter(w, req)
	return w
}

func sreGroupFixture() *krknv1alpha1.KrknUserGroup {
	return &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "sre", Namespace: "default"},
		Spec:       krknv1alpha1.KrknUserGroupSpec{Name: "sre"},
	}
}

// TestListMCPClients_ReportsMCPEnabled verifies the list response tells the
// console whether the MCP endpoint is mounted, for both flag states.
func TestListMCPClients_ReportsMCPEnabled(t *testing.T) {
	for _, tc := range []struct {
		env      string
		expected bool
	}{
		{"", false},
		{"false", false},
		{"true", true},
	} {
		t.Run("env="+tc.env, func(t *testing.T) {
			t.Setenv(MCPEnabledEnv, tc.env)
			h, _ := newMCPClientsTestHandler(t, sreGroupFixture())
			w := doMCPClientsRequest(t, h, http.MethodGet, MCPClientsPath, nil, createAdminContext())
			if w.Code != http.StatusOK {
				t.Fatalf("status %d, want 200", w.Code)
			}
			var resp MCPClientListResponse
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if resp.MCPEnabled != tc.expected {
				t.Errorf("mcpEnabled = %v, want %v", resp.MCPEnabled, tc.expected)
			}
		})
	}
}

func TestMCPClientsRouter_NonAdminForbidden(t *testing.T) {
	h, _ := newMCPClientsTestHandler(t, sreGroupFixture())
	admin := createAdminContext()
	user := createMCPClientUserContext("user")

	cases := []struct{ method, path string }{
		{http.MethodGet, MCPClientsPath},
		{http.MethodPost, MCPClientsPath},
		{http.MethodGet, MCPClientsPath + "/ci-bot"},
		{http.MethodPatch, MCPClientsPath + "/ci-bot"},
		{http.MethodDelete, MCPClientsPath + "/ci-bot"},
		{http.MethodPost, MCPClientsPath + "/ci-bot/token"},
		{http.MethodDelete, MCPClientsPath + "/ci-bot/token"},
	}
	for _, tc := range cases {
		w := doMCPClientsRequest(t, h, tc.method, tc.path, nil, user)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s as user: status %d, want 403", tc.method, tc.path, w.Code)
		}
		if !strings.Contains(w.Body.String(), "forbidden") {
			t.Errorf("%s %s as user: body %s lacks forbidden", tc.method, tc.path, w.Body.String())
		}
		// Admin passes the gate (may 404 for missing mcpClient, but never 403).
		w = doMCPClientsRequest(t, h, tc.method, tc.path, nil, admin)
		if w.Code == http.StatusForbidden {
			t.Errorf("%s %s as admin: unexpectedly 403", tc.method, tc.path)
		}
	}
}

func TestCreateMCPClient_Valid(t *testing.T) {
	h, c := newMCPClientsTestHandler(t, sreGroupFixture())
	body := CreateMCPClientRequest{Name: "ci-bot", Description: "CI", Groups: []string{"sre"}}
	w := doMCPClientsRequest(t, h, http.MethodPost, MCPClientsPath, body, createAdminContext())
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d, want 201. Body: %s", w.Code, w.Body.String())
	}
	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, mcpClient); err != nil {
		t.Fatalf("mcpClient CR not created: %v", err)
	}
	if mcpClient.Labels[krknv1alpha1.MCPClientAccountLabel] != "true" {
		t.Error("mcp-client-account label missing")
	}
	if mcpClient.Labels["group.krkn.krkn-chaos.dev/sre"] != "true" {
		t.Error("group label missing")
	}
}

func TestCreateMCPClient_InvalidName(t *testing.T) {
	h, _ := newMCPClientsTestHandler(t, sreGroupFixture())
	for _, name := range []string{"", "Bad", "a_b", strings.Repeat("a", 49)} {
		body := CreateMCPClientRequest{Name: name, Groups: []string{"sre"}}
		w := doMCPClientsRequest(t, h, http.MethodPost, MCPClientsPath, body, createAdminContext())
		if w.Code != http.StatusBadRequest {
			t.Errorf("name %q: status %d, want 400", name, w.Code)
		}
	}
}

func TestCreateMCPClient_UnknownGroup(t *testing.T) {
	h, _ := newMCPClientsTestHandler(t, sreGroupFixture())
	body := CreateMCPClientRequest{Name: "ci-bot", Groups: []string{"nope"}}
	w := doMCPClientsRequest(t, h, http.MethodPost, MCPClientsPath, body, createAdminContext())
	if w.Code != http.StatusBadRequest {
		t.Errorf("status %d, want 400. Body: %s", w.Code, w.Body.String())
	}
}

func TestCreateMCPClient_Duplicate(t *testing.T) {
	h, _ := newMCPClientsTestHandler(t, sreGroupFixture(), mcpClientFixture("ci-bot", false))
	body := CreateMCPClientRequest{Name: "ci-bot"}
	w := doMCPClientsRequest(t, h, http.MethodPost, MCPClientsPath, body, createAdminContext())
	if w.Code != http.StatusConflict {
		t.Errorf("status %d, want 409", w.Code)
	}
}

func TestUpdateMCPClient_ReplacesGroups(t *testing.T) {
	ops := &krknv1alpha1.KrknUserGroup{ObjectMeta: metav1.ObjectMeta{Name: "ops", Namespace: "default"}, Spec: krknv1alpha1.KrknUserGroupSpec{Name: "ops"}}
	mcpClient := mcpClientFixture("ci-bot", false)
	mcpClient.Labels = map[string]string{"group.krkn.krkn-chaos.dev/sre": "true"}
	h, c := newMCPClientsTestHandler(t, sreGroupFixture(), ops, mcpClient)

	groups := []string{"ops"}
	body := UpdateMCPClientRequest{Groups: &groups}
	w := doMCPClientsRequest(t, h, http.MethodPatch, MCPClientsPath+"/ci-bot", body, createAdminContext())
	if w.Code != http.StatusOK {
		t.Fatalf("status %d, want 200. Body: %s", w.Code, w.Body.String())
	}
	updated := &krknv1alpha1.KrknMCPClient{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, updated); err != nil {
		t.Fatal(err)
	}
	if _, ok := updated.Labels["group.krkn.krkn-chaos.dev/sre"]; ok {
		t.Error("sre label still present")
	}
	if updated.Labels["group.krkn.krkn-chaos.dev/ops"] != "true" {
		t.Error("ops label missing")
	}
}

func TestUpdateMCPClient_Disable(t *testing.T) {
	h, c := newMCPClientsTestHandler(t, mcpClientFixture("ci-bot", false))
	_ = c
	disabled := true
	body := UpdateMCPClientRequest{Disabled: &disabled}
	w := doMCPClientsRequest(t, h, http.MethodPatch, MCPClientsPath+"/ci-bot", body, createAdminContext())
	if w.Code != http.StatusOK {
		t.Fatalf("status %d, want 200. Body: %s", w.Code, w.Body.String())
	}
	updated := &krknv1alpha1.KrknMCPClient{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, updated); err != nil {
		t.Fatal(err)
	}
	if !updated.Spec.Disabled {
		t.Error("disabled not persisted")
	}
}

func TestIssueMCPClientToken_ReturnsTokenOnce(t *testing.T) {
	h, _ := newMCPClientsTestHandler(t, mcpClientFixture("ci-bot", false))
	w := doMCPClientsRequest(t, h, http.MethodPost, MCPClientsPath+"/ci-bot/token", nil, createAdminContext())
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d, want 201. Body: %s", w.Code, w.Body.String())
	}
	var resp IssueMCPClientTokenResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Token == "" {
		t.Fatal("token empty in response")
	}

	w = doMCPClientsRequest(t, h, http.MethodGet, MCPClientsPath+"/ci-bot", nil, createAdminContext())
	if w.Code != http.StatusOK {
		t.Fatalf("GET mcpClient status %d", w.Code)
	}
	if strings.Contains(w.Body.String(), resp.Token) {
		t.Error("GET mcpClient response leaks the token")
	}
}

func TestIssueMCPClientToken_Disabled(t *testing.T) {
	h, _ := newMCPClientsTestHandler(t, mcpClientFixture("ci-bot", true))
	w := doMCPClientsRequest(t, h, http.MethodPost, MCPClientsPath+"/ci-bot/token", nil, createAdminContext())
	if w.Code != http.StatusConflict {
		t.Errorf("status %d, want 409", w.Code)
	}
}

func TestRevokeMCPClientToken(t *testing.T) {
	h, c := newMCPClientsTestHandler(t, mcpClientFixture("ci-bot", false))
	if _, err := h.mcpClientTokens.Issue(context.Background(), "ci-bot"); err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	w := doMCPClientsRequest(t, h, http.MethodDelete, MCPClientsPath+"/ci-bot/token", nil, createAdminContext())
	if w.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", w.Code)
	}
	secret := &corev1.Secret{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "krknmcpclient-ci-bot-token", Namespace: "default"}, secret); err == nil {
		t.Error("token Secret still exists after revoke")
	}
	w = doMCPClientsRequest(t, h, http.MethodGet, MCPClientsPath+"/ci-bot", nil, createAdminContext())
	var resp MCPClientResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.TokenID != "" {
		t.Errorf("tokenId = %q, want empty", resp.TokenID)
	}
}

func TestDeleteMCPClient_RemovesTokenSecret(t *testing.T) {
	h, c := newMCPClientsTestHandler(t, mcpClientFixture("ci-bot", false))
	if _, err := h.mcpClientTokens.Issue(context.Background(), "ci-bot"); err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	w := doMCPClientsRequest(t, h, http.MethodDelete, MCPClientsPath+"/ci-bot", nil, createAdminContext())
	if w.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", w.Code)
	}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, &krknv1alpha1.KrknMCPClient{}); err == nil {
		t.Error("mcpClient CR still exists")
	}
	secret := &corev1.Secret{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "krknmcpclient-ci-bot-token", Namespace: "default"}, secret); err == nil {
		t.Error("token Secret still exists")
	}
}

// TestCreateMCPClient_DescriptionLength covers the description limit: the CRD's
// MaxLength=256 counts characters, so a 200-character multibyte description
// must be accepted even though it exceeds 256 bytes, while 257 ASCII
// characters must be rejected.
func TestCreateMCPClient_DescriptionLength(t *testing.T) {
	cases := []struct {
		name string
		desc string
		want int
	}{
		{"multibyte 200 chars accepted", strings.Repeat("漢", 200), http.StatusCreated},
		{"emoji 256 chars accepted", strings.Repeat("🤖", 128), http.StatusCreated},
		{"ascii 256 chars accepted", strings.Repeat("a", 256), http.StatusCreated},
		{"ascii 257 chars rejected", strings.Repeat("a", 257), http.StatusBadRequest},
		{"multibyte 257 chars rejected", strings.Repeat("漢", 257), http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, c := newMCPClientsTestHandler(t, sreGroupFixture())
			body := CreateMCPClientRequest{Name: "ci-bot", Description: tc.desc}
			w := doMCPClientsRequest(t, h, http.MethodPost, MCPClientsPath, body, createAdminContext())
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d. Body: %s", w.Code, tc.want, w.Body.String())
			}
			if tc.want == http.StatusCreated {
				mcpClient := &krknv1alpha1.KrknMCPClient{}
				if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, mcpClient); err != nil {
					t.Fatalf("mcpClient CR not created: %v", err)
				}
				if mcpClient.Spec.Description != tc.desc {
					t.Errorf("description not persisted faithfully")
				}
			}
		})
	}
}

// TestUpdateMCPClient_DescriptionLength mirrors TestCreateMCPClient_DescriptionLength
// on the PATCH path.
func TestUpdateMCPClient_DescriptionLength(t *testing.T) {
	cases := []struct {
		name string
		desc string
		want int
	}{
		{"multibyte 200 chars accepted", strings.Repeat("漢", 200), http.StatusOK},
		{"ascii 257 chars rejected", strings.Repeat("a", 257), http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, c := newMCPClientsTestHandler(t, mcpClientFixture("ci-bot", false))
			desc := tc.desc
			body := UpdateMCPClientRequest{Description: &desc}
			w := doMCPClientsRequest(t, h, http.MethodPatch, MCPClientsPath+"/ci-bot", body, createAdminContext())
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d. Body: %s", w.Code, tc.want, w.Body.String())
			}
			if tc.want == http.StatusOK {
				mcpClient := &krknv1alpha1.KrknMCPClient{}
				if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, mcpClient); err != nil {
					t.Fatal(err)
				}
				if mcpClient.Spec.Description != tc.desc {
					t.Errorf("description not persisted faithfully")
				}
			}
		})
	}
}

// TestResolveGroupLabels_ErrorMapping covers the group lookup error mappings:
// a missing group is a 400 client error, but an infrastructure failure during
// the lookup must be a generic 500 that leaks no internal details.
func TestResolveGroupLabels_ErrorMapping(t *testing.T) {
	cases := []struct {
		name   string
		groups []string
		getErr error
		want   int
		wantIn string
	}{
		{
			name:   "unknown group is a client error",
			groups: []string{"nope"},
			getErr: nil,
			want:   http.StatusBadRequest,
			wantIn: `group \"nope\" not found`,
		},
		{
			name:   "empty group name is a client error",
			groups: []string{"  "},
			getErr: nil,
			want:   http.StatusBadRequest,
			wantIn: "group name must not be empty",
		},
		{
			name:   "lookup failure is a generic server error",
			groups: []string{"sre"},
			getErr: apierrors.NewInternalError(errors.New("etcd connection refused")),
			want:   http.StatusInternalServerError,
			wantIn: "Failed to resolve groups",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := newMCPClientsTestHandler(t, sreGroupFixture())
			if tc.getErr != nil {
				h.client = interceptor.NewClient(h.client.(client.WithWatch), interceptor.Funcs{
					Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
						if _, ok := obj.(*krknv1alpha1.KrknUserGroup); ok {
							return tc.getErr
						}
						return cl.Get(ctx, key, obj, opts...)
					},
				})
			}
			body := CreateMCPClientRequest{Name: "ci-bot", Groups: tc.groups}
			w := doMCPClientsRequest(t, h, http.MethodPost, MCPClientsPath, body, createAdminContext())
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d. Body: %s", w.Code, tc.want, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), tc.wantIn) {
				t.Errorf("body %s lacks %q", w.Body.String(), tc.wantIn)
			}
			if tc.getErr != nil && strings.Contains(w.Body.String(), "etcd") {
				t.Errorf("body leaks internal error details: %s", w.Body.String())
			}
		})
	}
}

// TestUpdateMCPClient_ConflictReturns409 verifies a resourceVersion conflict on
// the mcpClient update maps to 409, not 500.
func TestUpdateMCPClient_ConflictReturns409(t *testing.T) {
	h, _ := newMCPClientsTestHandler(t, mcpClientFixture("ci-bot", false))
	h.client = interceptor.NewClient(h.client.(client.WithWatch), interceptor.Funcs{
		Update: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if _, ok := obj.(*krknv1alpha1.KrknMCPClient); ok {
				return apierrors.NewConflict(schema.GroupResource{Group: "krkn.krkn-chaos.dev", Resource: "krknmcpclients"}, "ci-bot", errors.New("stale resourceVersion"))
			}
			return cl.Update(ctx, obj, opts...)
		},
	})
	desc := "new description"
	body := UpdateMCPClientRequest{Description: &desc}
	w := doMCPClientsRequest(t, h, http.MethodPatch, MCPClientsPath+"/ci-bot", body, createAdminContext())
	if w.Code != http.StatusConflict {
		t.Fatalf("status %d, want 409. Body: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "conflict") {
		t.Errorf("body %s lacks conflict error code", w.Body.String())
	}
}

// TestIssueMCPClientToken_InternalErrorMapsTo500 verifies that an unexpected
// token service failure (here: persistent status conflicts) maps to a generic
// 500 without leaking internals.
func TestIssueMCPClientToken_InternalErrorMapsTo500(t *testing.T) {
	h, _ := newMCPClientsTestHandler(t, mcpClientFixture("ci-bot", false))
	h.client = interceptor.NewClient(h.client.(client.WithWatch), interceptor.Funcs{
		SubResourceUpdate: func(ctx context.Context, cl client.Client, subResourceName string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
			if _, ok := obj.(*krknv1alpha1.KrknMCPClient); ok && subResourceName == "status" {
				return apierrors.NewConflict(schema.GroupResource{Group: "krkn.krkn-chaos.dev", Resource: "krknmcpclients"}, "ci-bot", errors.New("stale resourceVersion"))
			}
			return cl.Status().Update(ctx, obj, opts...)
		},
	})
	// The token service captured the raw client at construction; point it at
	// the intercepted one.
	h.mcpClientTokens.client = h.client
	w := doMCPClientsRequest(t, h, http.MethodPost, MCPClientsPath+"/ci-bot/token", nil, createAdminContext())
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500. Body: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Failed to issue token") {
		t.Errorf("body %s lacks generic message", w.Body.String())
	}
}

func TestMCPClientsRoute_RequiresJWT(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	c := fakeclient.NewClientBuilder().WithScheme(scheme).Build()

	secretManager, err := auth.NewTestSecretManager(c, "default")
	if err != nil {
		t.Fatalf("test secret manager: %v", err)
	}
	srv := NewServer(0, c, fake.NewSimpleClientset(), "default", "localhost:50051", secretManager, KrknAIServiceConfig{})

	req := httptest.NewRequest(http.MethodGet, MCPClientsPath, nil)
	w := httptest.NewRecorder()
	srv.HTTPHandler().ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status %d, want 401 (route must require JWT)", w.Code)
	}
}
