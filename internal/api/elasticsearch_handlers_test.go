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
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/elasticsearch"
)

type countingGetClient struct {
	client.Client
	getCalls int
}

func (c *countingGetClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	c.getCalls++
	return c.Client.Get(ctx, key, obj, opts...)
}

// newEsTestSecret creates a pre-built Elasticsearch config Secret for use in tests.
func newEsTestSecret(name, namespace, host string, port int) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels:    elasticsearch.BuildLabels(nil, true),
			Annotations: elasticsearch.BuildAnnotations(
				host, port, "telemetry-idx", "metrics-idx", "alerts-idx", "admin@test.local",
			),
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			elasticsearch.SecretKeyUsername: []byte("elastic"),
			elasticsearch.SecretKeyPassword: []byte("secret-pass"),
		},
	}
}

func newEsScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = krknv1alpha1.AddToScheme(scheme)
	return scheme
}

// ── CreateElasticsearchConfig ────────────────────────────────────────────────

func TestCreateElasticsearchConfig_Success(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.CreateElasticsearchConfigRequest{
		Name:           "prod-es",
		Host:           "https://es.example.com",
		Port:           9200,
		Username:       "elastic",
		Password:       "s3cr3t",
		TelemetryIndex: "krkn-telemetry",
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp elasticsearch.CreateElasticsearchConfigResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Name != "prod-es" {
		t.Errorf("expected name 'prod-es', got %q", resp.Name)
	}
	var stored corev1.Secret
	if err := fakeClient.Get(context.Background(), types.NamespacedName{Namespace: "default", Name: "prod-es"}, &stored); err != nil {
		t.Fatalf("failed to get created secret: %v", err)
	}
	if stored.Labels[elasticsearch.AvailableToAllLabel] != "true" {
		t.Error("expected omitted availableToAll to preserve the public default")
	}
}

func TestCreateElasticsearchConfig_Forbidden(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.CreateElasticsearchConfigRequest{Name: "es", Host: "https://es.example.com"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader(b))
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

func TestCreateElasticsearchConfig_MissingName(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.CreateElasticsearchConfigRequest{Host: "https://es.example.com"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestCreateElasticsearchConfig_MissingHost(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.CreateElasticsearchConfigRequest{Name: "es"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestCreateElasticsearchConfig_InvalidPort(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.CreateElasticsearchConfigRequest{Name: "es", Host: "https://es.example.com", Port: 99999}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestCreateElasticsearchConfig_DuplicateName(t *testing.T) {
	existing := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(existing).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.CreateElasticsearchConfigRequest{Name: "prod-es", Host: "https://es.example.com"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for duplicate, got %d: %s", w.Code, w.Body.String())
	}
}

func TestCreateElasticsearchConfig_InvalidBody(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader([]byte("not-json")))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

// boolPtr returns a pointer to b, for tri-state pointer fields in update tests.
func boolPtr(b bool) *bool { return &b }

func TestCreateElasticsearchConfig_StoresCACert(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.CreateElasticsearchConfigRequest{
		Name:   "ca-es",
		Host:   "https://es.example.com",
		CACert: testCAPEM,
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var stored corev1.Secret
	key := types.NamespacedName{Namespace: "default", Name: "ca-es"}
	if err := fakeClient.Get(context.Background(), key, &stored); err != nil {
		t.Fatalf("failed to get secret: %v", err)
	}
	if got := string(stored.Data[elasticsearch.SecretKeyCACert]); got != testCAPEM {
		t.Errorf("expected caCert stored, got %q", got)
	}
}

func TestCreateElasticsearchConfig_RejectsMalformedCACert(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.CreateElasticsearchConfigRequest{
		Name:   "bad-ca-es",
		Host:   "https://es.example.com",
		CACert: "not-a-pem",
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed caCert, got %d: %s", w.Code, w.Body.String())
	}
	var stored corev1.Secret
	key := types.NamespacedName{Namespace: "default", Name: "bad-ca-es"}
	if err := fakeClient.Get(context.Background(), key, &stored); err == nil {
		t.Error("expected secret not persisted after malformed caCert rejection")
	}
}

func TestCreateElasticsearchConfig_SetsInsecureAnnotation(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.CreateElasticsearchConfigRequest{
		Name:                  "insecure-es",
		Host:                  "https://es.example.com",
		InsecureSkipTLSVerify: true,
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var stored corev1.Secret
	key := types.NamespacedName{Namespace: "default", Name: "insecure-es"}
	if err := fakeClient.Get(context.Background(), key, &stored); err != nil {
		t.Fatalf("failed to get secret: %v", err)
	}
	if got := stored.Annotations[elasticsearch.InsecureSkipTLSVerifyAnnotation]; got != "true" {
		t.Errorf("expected insecure annotation \"true\", got %q", got)
	}
}

func TestCreateElasticsearchConfig_OmitsInsecureAnnotationByDefault(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.CreateElasticsearchConfigRequest{Name: "secure-es", Host: "https://es.example.com"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, ElasticsearchConfigsPath, bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.CreateElasticsearchConfig(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var stored corev1.Secret
	key := types.NamespacedName{Namespace: "default", Name: "secure-es"}
	if err := fakeClient.Get(context.Background(), key, &stored); err != nil {
		t.Fatalf("failed to get secret: %v", err)
	}
	if _, ok := stored.Annotations[elasticsearch.InsecureSkipTLSVerifyAnnotation]; ok {
		t.Error("expected no insecure annotation when not requested")
	}
}

// ── ListElasticsearchConfigs ─────────────────────────────────────────────────

func TestListElasticsearchConfigs_Success(t *testing.T) {
	s1 := newEsTestSecret("es-prod", "default", "https://prod.es.example.com", 9200)
	s2 := newEsTestSecret("es-staging", "default", "https://staging.es.example.com", 9300)
	delete(s1.Labels, elasticsearch.AvailableToAllLabel)
	delete(s2.Labels, elasticsearch.AvailableToAllLabel)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(s1, s2).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath, nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.ListElasticsearchConfigs(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp elasticsearch.ListElasticsearchConfigsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Total != 2 {
		t.Errorf("expected Total=2, got %d", resp.Total)
	}
	if len(resp.Configs) != 2 {
		t.Errorf("expected 2 configs, got %d", len(resp.Configs))
	}
	for _, config := range resp.Configs {
		if !config.AvailableToAll {
			t.Errorf("expected legacy config %q to be public", config.Name)
		}
	}

	var unchanged corev1.Secret
	if err := fakeClient.Get(context.Background(), types.NamespacedName{Namespace: "default", Name: "es-prod"}, &unchanged); err != nil {
		t.Fatalf("failed to get listed config: %v", err)
	}
	if _, ok := unchanged.Labels[elasticsearch.AvailableToAllLabel]; ok {
		t.Error("list should not persist legacy access migration")
	}
}

func TestListElasticsearchConfigs_Empty(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath, nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.ListElasticsearchConfigs(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var resp elasticsearch.ListElasticsearchConfigsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Total != 0 {
		t.Errorf("expected Total=0, got %d", resp.Total)
	}
}

func TestListElasticsearchConfigs_NonAdminAllowed(t *testing.T) {
	s := newEsTestSecret("es-prod", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(s).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath, nil)
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.ListElasticsearchConfigs(w, req)

	// List is open to any authenticated user, not admin-only
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for non-admin list, got %d", w.Code)
	}
}

func TestListElasticsearchConfigs_GroupAccess(t *testing.T) {
	groupSecret := newEsTestSecret("es-group", "default", "https://group.es.example.com", 9200)
	groupSecret.Labels = elasticsearch.BuildLabels([]string{"Platform Team"}, false)
	publicSecret := newEsTestSecret("es-public", "default", "https://public.es.example.com", 9200)
	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "krknuser-user-example-com",
			Namespace: "default",
			Labels:    map[string]string{"group.krkn.krkn-chaos.dev/platform-team": "true"},
		},
		Spec: krknv1alpha1.KrknUserSpec{UserID: "user@example.com"},
	}
	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "platform-team", Namespace: "default"},
		Spec:       krknv1alpha1.KrknUserGroupSpec{Name: "Platform Team"},
	}

	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(groupSecret, publicSecret, user, group).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")
	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath, nil).WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.ListElasticsearchConfigs(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp elasticsearch.ListElasticsearchConfigsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Total != 2 {
		t.Errorf("expected public and authorized group configs, got %d", resp.Total)
	}
}

func TestListElasticsearchConfigs_GroupAccessDenied(t *testing.T) {
	groupSecret := newEsTestSecret("es-group", "default", "https://group.es.example.com", 9200)
	groupSecret.Labels = elasticsearch.BuildLabels([]string{"platform"}, false)
	publicSecret := newEsTestSecret("es-public", "default", "https://public.es.example.com", 9200)
	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{Name: "krknuser-user-example-com", Namespace: "default"},
		Spec:       krknv1alpha1.KrknUserSpec{UserID: "user@example.com"},
	}

	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(groupSecret, publicSecret, user).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")
	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath, nil).WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.ListElasticsearchConfigs(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp elasticsearch.ListElasticsearchConfigsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Total != 1 || resp.Configs[0].Name != "es-public" {
		t.Errorf("expected only public config, got %+v", resp.Configs)
	}
}

func TestListElasticsearchConfigs_ResolvesUserGroupsOnce(t *testing.T) {
	groupSecret1 := newEsTestSecret("es-group-1", "default", "https://group-1.es.example.com", 9200)
	groupSecret1.Labels = elasticsearch.BuildLabels([]string{"platform"}, false)
	groupSecret2 := newEsTestSecret("es-group-2", "default", "https://group-2.es.example.com", 9200)
	groupSecret2.Labels = elasticsearch.BuildLabels([]string{"platform"}, false)
	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "krknuser-user-example-com",
			Namespace: "default",
			Labels:    map[string]string{"group.krkn.krkn-chaos.dev/platform": "true"},
		},
		Spec: krknv1alpha1.KrknUserSpec{UserID: "user@example.com"},
	}
	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "platform", Namespace: "default"},
		Spec:       krknv1alpha1.KrknUserGroupSpec{Name: "platform"},
	}

	baseClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(groupSecret1, groupSecret2, user, group).Build()
	countingClient := &countingGetClient{Client: baseClient}
	handler := NewTestHandler(countingClient, fake.NewSimpleClientset(), "default", "localhost:50051")
	countingClient.getCalls = 0
	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath, nil).WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.ListElasticsearchConfigs(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if countingClient.getCalls != 2 {
		t.Fatalf("expected one user lookup and one group lookup, got %d Get calls", countingClient.getCalls)
	}
}

func TestListElasticsearchConfigs_GroupLookupFailure(t *testing.T) {
	groupSecret := newEsTestSecret("es-group", "default", "https://group.es.example.com", 9200)
	groupSecret.Labels = elasticsearch.BuildLabels([]string{"platform"}, false)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(groupSecret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")
	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath, nil).WithContext(createUserContext("missing@example.com"))
	w := httptest.NewRecorder()

	handler.ListElasticsearchConfigs(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 when group lookup fails, got %d", w.Code)
	}
}

func TestListElasticsearchConfigs_ExcludesNonEsSecrets(t *testing.T) {
	esSecret := newEsTestSecret("es-prod", "default", "https://es.example.com", 9200)
	// A secret without ES labels — must not appear in the list
	otherSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "unrelated-secret",
			Namespace: "default",
			Labels:    map[string]string{"app": "something-else"},
		},
		Type: corev1.SecretTypeOpaque,
	}
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(esSecret, otherSecret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath, nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.ListElasticsearchConfigs(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var resp elasticsearch.ListElasticsearchConfigsResponse
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Total != 1 {
		t.Errorf("expected 1 ES config (not the unrelated secret), got %d", resp.Total)
	}
}

// ── GetElasticsearchConfig ───────────────────────────────────────────────────

func TestGetElasticsearchConfig_Success(t *testing.T) {
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath+"/prod-es", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.GetElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp elasticsearch.ElasticsearchConfigResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Name != "prod-es" {
		t.Errorf("expected name 'prod-es', got %q", resp.Name)
	}
	if resp.Host != "https://es.example.com" {
		t.Errorf("expected host 'https://es.example.com', got %q", resp.Host)
	}
	if resp.Port != 9200 {
		t.Errorf("expected port 9200, got %d", resp.Port)
	}
	if resp.Username != "elastic" {
		t.Errorf("expected username 'elastic', got %q", resp.Username)
	}
}

func TestGetElasticsearchConfig_NotFound(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath+"/nonexistent", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.GetElasticsearchConfig(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestGetElasticsearchConfig_Forbidden(t *testing.T) {
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodGet, ElasticsearchConfigsPath+"/prod-es", nil)
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.GetElasticsearchConfig(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

// ── UpdateElasticsearchConfig ────────────────────────────────────────────────

func TestUpdateElasticsearchConfig_Success(t *testing.T) {
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:           "https://new-es.example.com",
		Port:           9300,
		Username:       "newuser",
		Password:       "newpassword",
		TelemetryIndex: "new-telemetry",
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp elasticsearch.UpdateElasticsearchConfigResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Name != "prod-es" {
		t.Errorf("expected name 'prod-es', got %q", resp.Name)
	}
}

func TestUpdateElasticsearchConfig_PreservesPasswordWhenEmpty(t *testing.T) {
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	// Update with empty password — existing password must be preserved
	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:     "https://new-es.example.com",
		Username: "elastic",
		Password: "",
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// Read the updated secret and verify the password was preserved
	var updatedSecret corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &updatedSecret); err == nil {
		pass := string(updatedSecret.Data[elasticsearch.SecretKeyPassword])
		if pass != "secret-pass" {
			t.Errorf("expected password preserved as 'secret-pass', got %q", pass)
		}
	}
}

func TestUpdateElasticsearchConfig_PreservesUsernameWhenEmpty(t *testing.T) {
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	// Update with empty username — existing username must be preserved
	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:     "https://new-es.example.com",
		Username: "",
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var updatedSecret corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &updatedSecret); err != nil {
		t.Fatalf("failed to get updated secret: %v", err)
	}
	if user := string(updatedSecret.Data[elasticsearch.SecretKeyUsername]); user != "elastic" {
		t.Errorf("expected username preserved as 'elastic', got %q", user)
	}
}

// testCAPEM is a valid PEM certificate used to seed a stored CA in update tests.
const testCAPEM = `-----BEGIN CERTIFICATE-----
MIIBhTCCASugAwIBAgIQIRi6zePL6mKjOipn+dNuaTAKBggqhkjOPQQDAjASMRAw
DgYDVQQKEwdBY21lIENvMB4XDTE3MTAyMDE5NDMwNloXDTE4MTAyMDE5NDMwNlow
EjEQMA4GA1UEChMHQWNtZSBDbzBZMBMGByqGSM49AgEGCCqGSM49AwEHA0IABD0d
7VNhbWvZLWPuj/RtHFjvtJBEwOkhbN/BnnE8rnZR8+sbwnc/KhCk3FhnpHZnQz7B
5aETbbIgmuvewdjvSBSjYzBhMA4GA1UdDwEB/wQEAwICpDATBgNVHSUEDDAKBggr
BgEFBQcDATAPBgNVHRMBAf8EBTADAQH/MCkGA1UdEQQiMCCCDmxvY2FsaG9zdDo1
NDUzgg4xMjcuMC4wLjE6NTQ1MzAKBggqhkjOPQQDAgNIADBFAiEA2zpJEPQyz6/l
Wf86aX6PepsntZv2GYlA5UpabfT2EZICICpJ5h/iI+i341gBmLiAFQOyTDT+/wQc
6MF9+Yw1Yy0t
-----END CERTIFICATE-----`

func TestUpdateElasticsearchConfig_ClearsCACertWhenEmptyStringSupplied(t *testing.T) {
	// A non-nil, empty CACert explicitly clears the stored certificate.
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	secret.Data[elasticsearch.SecretKeyCACert] = []byte(testCAPEM)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:   "https://es.example.com",
		CACert: strPtr(""), // explicit clear
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var updated corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &updated); err != nil {
		t.Fatalf("failed to get updated secret: %v", err)
	}
	if _, ok := updated.Data[elasticsearch.SecretKeyCACert]; ok {
		t.Errorf("expected caCert key removed, still present: %q", updated.Data[elasticsearch.SecretKeyCACert])
	}
}

func TestUpdateElasticsearchConfig_PreservesCACertWhenOmitted(t *testing.T) {
	// A nil CACert (field omitted) leaves the stored certificate untouched.
	stored := []byte(testCAPEM)
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	secret.Data[elasticsearch.SecretKeyCACert] = stored
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{Host: "https://es.example.com"} // CACert nil
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var updated corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &updated); err != nil {
		t.Fatalf("failed to get updated secret: %v", err)
	}
	if got := updated.Data[elasticsearch.SecretKeyCACert]; string(got) != string(stored) {
		t.Errorf("expected caCert preserved, got %q", got)
	}
}

func TestUpdateElasticsearchConfig_RejectsRetainedCredentialsOverPlaintext(t *testing.T) {
	// Existing config has a stored username. The update omits credentials (keeping
	// them) but switches Host to http://. The merged connection therefore has a
	// username over plaintext, which the query client refuses. The update must be
	// rejected rather than persisted.
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:     "http://new-es.example.com",
		Username: "", // preserved -> "elastic"
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for retained credentials over http, got %d: %s", w.Code, w.Body.String())
	}

	// The rejected update must not have been persisted.
	var stored corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &stored); err != nil {
		t.Fatalf("failed to get secret: %v", err)
	}
	if host := stored.Annotations[elasticsearch.HostAnnotation]; host != "https://es.example.com" {
		t.Errorf("expected host unchanged, got %q", host)
	}
}

func TestUpdateElasticsearchConfig_NilDataMapDoesNotPanic(t *testing.T) {
	// Construct a secret that has no Data map (nil) to verify the handler
	// initializes it before writing rather than panicking.
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "no-data-es",
			Namespace: "default",
			Labels:    elasticsearch.BuildLabels(nil, false),
			Annotations: elasticsearch.BuildAnnotations(
				"https://es.example.com", 9200, "", "", "", "admin@test.local",
			),
		},
		Type: corev1.SecretTypeOpaque,
		Data: nil,
	}
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:     "https://new-es.example.com",
		Username: "elastic",
		Password: "s3cr3t",
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/no-data-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 (no panic), got %d: %s", w.Code, w.Body.String())
	}
}

func TestUpdateElasticsearchConfig_NotFound(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{Host: "https://es.example.com"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/nonexistent", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestUpdateElasticsearchConfig_MissingHost(t *testing.T) {
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{Port: 9200} // missing Host
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestUpdateElasticsearchConfig_Forbidden(t *testing.T) {
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{Host: "https://es.example.com"}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

func TestUpdateElasticsearchConfig_StoresCACert(t *testing.T) {
	// An update supplying a new CACert persists it to the Secret's data.
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:   "https://es.example.com",
		CACert: strPtr(testCAPEM),
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var updated corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &updated); err != nil {
		t.Fatalf("failed to get updated secret: %v", err)
	}
	if got := string(updated.Data[elasticsearch.SecretKeyCACert]); got != testCAPEM {
		t.Errorf("expected caCert stored, got %q", got)
	}
}

func TestUpdateElasticsearchConfig_RejectsMalformedCACert(t *testing.T) {
	// A non-nil, malformed CACert is rejected and the config is left unchanged.
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:   "https://es.example.com",
		CACert: strPtr("not-a-pem"),
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed caCert, got %d: %s", w.Code, w.Body.String())
	}
	var stored corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &stored); err != nil {
		t.Fatalf("failed to get secret: %v", err)
	}
	if _, ok := stored.Data[elasticsearch.SecretKeyCACert]; ok {
		t.Error("expected no caCert persisted after rejection")
	}
}

func TestUpdateElasticsearchConfig_RejectsCredentialsOverPlaintext(t *testing.T) {
	// An update explicitly supplying a username over an http:// host is rejected.
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:     "http://new-es.example.com",
		Username: "elastic",
		Password: "s3cr3t",
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for credentials over http, got %d: %s", w.Code, w.Body.String())
	}
	var stored corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &stored); err != nil {
		t.Fatalf("failed to get secret: %v", err)
	}
	if host := stored.Annotations[elasticsearch.HostAnnotation]; host != "https://es.example.com" {
		t.Errorf("expected host unchanged, got %q", host)
	}
}

func TestUpdateElasticsearchConfig_AddsInsecureAnnotation(t *testing.T) {
	// A non-nil true InsecureSkipTLSVerify sets the annotation on a config without it.
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:                  "https://es.example.com",
		InsecureSkipTLSVerify: boolPtr(true),
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var updated corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &updated); err != nil {
		t.Fatalf("failed to get updated secret: %v", err)
	}
	if got := updated.Annotations[elasticsearch.InsecureSkipTLSVerifyAnnotation]; got != "true" {
		t.Errorf("expected insecure annotation \"true\", got %q", got)
	}
}

func TestUpdateElasticsearchConfig_RemovesInsecureAnnotation(t *testing.T) {
	// A non-nil false InsecureSkipTLSVerify removes an existing annotation.
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	secret.Annotations[elasticsearch.InsecureSkipTLSVerifyAnnotation] = "true"
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{
		Host:                  "https://es.example.com",
		InsecureSkipTLSVerify: boolPtr(false),
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var updated corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &updated); err != nil {
		t.Fatalf("failed to get updated secret: %v", err)
	}
	if _, ok := updated.Annotations[elasticsearch.InsecureSkipTLSVerifyAnnotation]; ok {
		t.Error("expected insecure annotation removed")
	}
}

func TestUpdateElasticsearchConfig_PreservesInsecureAnnotationWhenOmitted(t *testing.T) {
	// A nil InsecureSkipTLSVerify (field omitted) leaves an existing annotation untouched.
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	secret.Annotations[elasticsearch.InsecureSkipTLSVerifyAnnotation] = "true"
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body := elasticsearch.UpdateElasticsearchConfigRequest{Host: "https://es.example.com"} // InsecureSkipTLSVerify nil
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, ElasticsearchConfigsPath+"/prod-es", bytes.NewReader(b))
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.UpdateElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var updated corev1.Secret
	key := types.NamespacedName{Namespace: secret.Namespace, Name: secret.Name}
	if err := fakeClient.Get(context.Background(), key, &updated); err != nil {
		t.Fatalf("failed to get updated secret: %v", err)
	}
	if got := updated.Annotations[elasticsearch.InsecureSkipTLSVerifyAnnotation]; got != "true" {
		t.Errorf("expected insecure annotation preserved as \"true\", got %q", got)
	}
}

// ── DeleteElasticsearchConfig ────────────────────────────────────────────────

func TestDeleteElasticsearchConfig_Success(t *testing.T) {
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodDelete, ElasticsearchConfigsPath+"/prod-es", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.DeleteElasticsearchConfig(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp elasticsearch.DeleteElasticsearchConfigResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Message == "" {
		t.Error("expected non-empty message in delete response")
	}
}

func TestDeleteElasticsearchConfig_NotFound(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodDelete, ElasticsearchConfigsPath+"/nonexistent", nil)
	req = req.WithContext(createAdminContext())
	w := httptest.NewRecorder()

	handler.DeleteElasticsearchConfig(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestDeleteElasticsearchConfig_Forbidden(t *testing.T) {
	secret := newEsTestSecret("prod-es", "default", "https://es.example.com", 9200)
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	req := httptest.NewRequest(http.MethodDelete, ElasticsearchConfigsPath+"/prod-es", nil)
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.DeleteElasticsearchConfig(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

// ── ElasticsearchConfigsRouter ───────────────────────────────────────────────

func TestElasticsearchConfigsRouter_RoutesCorrectly(t *testing.T) {
	s1 := newEsTestSecret("es-a", "default", "https://a.example.com", 9200)
	s2 := newEsTestSecret("es-b", "default", "https://b.example.com", 9200)

	tests := []struct {
		method     string
		path       string
		body       interface{}
		wantStatus int
	}{
		{http.MethodGet, ElasticsearchConfigsPath, nil, http.StatusOK},
		{http.MethodPost, ElasticsearchConfigsPath, elasticsearch.CreateElasticsearchConfigRequest{Name: "new-es", Host: "https://new.example.com"}, http.StatusCreated},
		{http.MethodGet, ElasticsearchConfigsPath + "/es-a", nil, http.StatusOK},
		{http.MethodPut, ElasticsearchConfigsPath + "/es-a", elasticsearch.UpdateElasticsearchConfigRequest{Host: "https://updated.example.com"}, http.StatusOK},
		{http.MethodDelete, ElasticsearchConfigsPath + "/es-b", nil, http.StatusOK},
		{http.MethodPatch, ElasticsearchConfigsPath, nil, http.StatusMethodNotAllowed},
		{http.MethodGet, ElasticsearchConfigsPath + "/a/b/extra", nil, http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s %s", tt.method, tt.path), func(t *testing.T) {
			fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(s1.DeepCopy(), s2.DeepCopy()).Build()
			handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

			var bodyReader *bytes.Reader
			if tt.body != nil {
				b, _ := json.Marshal(tt.body)
				bodyReader = bytes.NewReader(b)
			} else {
				bodyReader = bytes.NewReader(nil)
			}

			req := httptest.NewRequest(tt.method, tt.path, bodyReader)
			req = req.WithContext(createAdminContext())
			w := httptest.NewRecorder()

			handler.ElasticsearchConfigsRouter(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("expected %d, got %d: %s", tt.wantStatus, w.Code, w.Body.String())
			}
		})
	}
}

// ── QueryElasticsearchTelemetry ──────────────────────────────────────────────

// newEsTestSecretWithHost builds a config Secret whose host annotation points at
// the given URL (including scheme) and whose telemetry index is set, so the
// query handler can be driven against an httptest server.
func newEsTestSecretWithHost(name, namespace, host, telemetryIndex string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels:    elasticsearch.BuildLabels(nil, true),
			Annotations: elasticsearch.BuildAnnotations(
				host, 9200, telemetryIndex, "", "", "admin@test.local",
			),
		},
		Type: corev1.SecretTypeOpaque,
		// No credentials: the httptest server speaks plaintext HTTP, and the
		// client refuses to send credentials over an unencrypted connection.
		Data: map[string][]byte{},
	}
}

func newEsAlertsTestSecretWithHost(name, namespace, host, alertsIndex string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:        name,
			Namespace:   namespace,
			Labels:      elasticsearch.BuildLabels(nil, true),
			Annotations: elasticsearch.BuildAnnotations(host, 9200, "", "", alertsIndex, "admin@test.local"),
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{},
	}
}

func TestQueryElasticsearchAlerts_Success(t *testing.T) {
	var searchBody map[string]any
	esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/krkn-alerts/_search") {
			t.Errorf("query path = %q, want configured alerts index", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&searchBody); err != nil {
			t.Errorf("decode search body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"hits":{"hits":[{"_id":"alert-1","_source":{"run_uuid":"run-1","phase":"Running","created_at":"2026-09-25T14:32:18Z","severity":"critical","alertname":"APIDown"}}]}}`))
	}))
	defer esServer.Close()

	secret := newEsAlertsTestSecretWithHost("prod-es", "default", esServer.URL, "krkn-alerts")
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")
	body, _ := json.Marshal(map[string]any{
		"configName": "prod-es",
		"size":       25,
		"sortBy":     "uuid",
		"sortOrder":  "asc",
		"filters": []map[string]string{
			{"key": "phase", "value": "during"},
			{"key": "alertname", "value": "api*"},
			{"key": "severity", "value": ""},
		},
	})
	req := httptest.NewRequest(http.MethodPost, ElasticsearchAlertsQueryPath, bytes.NewReader(body)).WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.QueryElasticsearchAlerts(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var response elasticsearch.QueryAlertsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Total != 1 || response.Documents[0].ID != "alert-1" {
		t.Fatalf("unexpected response: %+v", response)
	}
	sort := searchBody["sort"].([]any)
	if got := sort[0].(map[string]any)["run_uuid.keyword"].(map[string]any)["order"]; got != "asc" {
		t.Errorf("alerts sort order = %v, want asc", got)
	}
	if got := searchBody["size"]; got != float64(25) {
		t.Errorf("alerts result size = %v, want 25", got)
	}
	queryFilters := searchBody["query"].(map[string]any)["bool"].(map[string]any)["filter"].([]any)
	if len(queryFilters) != 4 {
		t.Fatalf("query filter count = %d, want date range and 3 alert filters: %v", len(queryFilters), queryFilters)
	}
	phaseFilter := queryFilters[1].(map[string]any)["wildcard"].(map[string]any)["phase.keyword"].(map[string]any)
	if phaseFilter["value"] != "*during*" || phaseFilter["case_insensitive"] != true {
		t.Errorf("phase filter = %v, want case-insensitive substring", phaseFilter)
	}
	alertnameFilter := queryFilters[2].(map[string]any)["wildcard"].(map[string]any)["alertname.keyword"].(map[string]any)
	if alertnameFilter["value"] != "*api\\**" || alertnameFilter["case_insensitive"] != true {
		t.Errorf("alertname filter = %v, want escaped case-insensitive substring", alertnameFilter)
	}
	existsFilter := queryFilters[3].(map[string]any)["exists"].(map[string]any)
	if existsFilter["field"] != "severity" {
		t.Errorf("empty severity filter = %v, want exists query", existsFilter)
	}
}

func TestQueryElasticsearchAlerts_ValidationAndLookup(t *testing.T) {
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")
	cases := []struct {
		name   string
		method string
		body   any
		want   int
	}{
		{name: "method not allowed", method: http.MethodGet, want: http.StatusMethodNotAllowed},
		{name: "missing config name", method: http.MethodPost, body: elasticsearch.QueryAlertsRequest{}, want: http.StatusBadRequest},
		{name: "unknown alert filter", method: http.MethodPost, body: map[string]any{
			"configName": "missing",
			"filters":    []map[string]string{{"key": "labels.component", "value": "api"}},
		}, want: http.StatusBadRequest},
		{name: "config not found", method: http.MethodPost, body: elasticsearch.QueryAlertsRequest{ConfigName: "missing"}, want: http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var reader *bytes.Reader
			if tc.body != nil {
				body, _ := json.Marshal(tc.body)
				reader = bytes.NewReader(body)
			} else {
				reader = bytes.NewReader(nil)
			}
			req := httptest.NewRequest(tc.method, ElasticsearchAlertsQueryPath, reader).WithContext(createUserContext("user@example.com"))
			w := httptest.NewRecorder()
			handler.QueryElasticsearchAlerts(w, req)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", w.Code, tc.want, w.Body.String())
			}
		})
	}
}

func TestQueryElasticsearchAlerts_DeniesInaccessibleConfig(t *testing.T) {
	secret := newEsAlertsTestSecretWithHost("restricted-es", "default", "http://127.0.0.1:1", "krkn-alerts")
	secret.Labels = elasticsearch.BuildLabels([]string{"platform"}, false)
	user := &krknv1alpha1.KrknUser{ObjectMeta: metav1.ObjectMeta{
		Name: sanitizeUsername("user@example.com"), Namespace: "default",
	}, Spec: krknv1alpha1.KrknUserSpec{UserID: "user@example.com"}}
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret, user).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")
	body, _ := json.Marshal(elasticsearch.QueryAlertsRequest{ConfigName: "restricted-es"})
	req := httptest.NewRequest(http.MethodPost, ElasticsearchAlertsQueryPath, bytes.NewReader(body)).WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.QueryElasticsearchAlerts(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403: %s", w.Code, w.Body.String())
	}
}

func TestQueryElasticsearchAlerts_RejectsMissingAlertsIndex(t *testing.T) {
	secret := newEsAlertsTestSecretWithHost("missing-alerts-index", "default", "http://127.0.0.1:1", "")
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")
	body, _ := json.Marshal(elasticsearch.QueryAlertsRequest{ConfigName: "missing-alerts-index"})
	req := httptest.NewRequest(http.MethodPost, ElasticsearchAlertsQueryPath, bytes.NewReader(body)).WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.QueryElasticsearchAlerts(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", w.Code, w.Body.String())
	}
	var response ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Error != "configuration_error" || !strings.Contains(response.Message, "no alerts index configured") {
		t.Fatalf("unexpected response: %+v", response)
	}
}

func TestQueryElasticsearchTelemetry_Success(t *testing.T) {
	var searchBody map[string]any
	esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&searchBody); err != nil {
			t.Errorf("decode search body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"hits":{"total":{"value":1},"hits":[{"_source":{"run_uuid":"abc","job_status":true,"scenarios":[{"scenario_type":"pod","start_timestamp":100,"end_timestamp":200,"exit_status":0,"parameters":[{"config":{"namespace":"ns1"}}]}]}}]},"aggregations":{"stats_job_status":{"doc_count":1,"values":{"buckets":[{"key":1,"key_as_string":"true","doc_count":1}]}},"job_status":{"doc_count":1,"values":{"buckets":[{"key":1,"key_as_string":"true","doc_count":1}]}},"scenario_type":{"doc_count":1,"values":{"buckets":[{"key":"pod","doc_count":1}]}}}}`))
	}))
	defer esServer.Close()

	secret := newEsTestSecretWithHost("prod-es", "default", esServer.URL, "krkn-telemetry")
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body, _ := json.Marshal(elasticsearch.QueryTelemetryRequest{ConfigName: "prod-es", SortBy: "status", SortOrder: "desc"})
	req := httptest.NewRequest(http.MethodPost, ElasticsearchQueryPath, bytes.NewReader(body))
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.QueryElasticsearchTelemetry(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp elasticsearch.QueryTelemetryResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Total != 1 || len(resp.Documents) != 1 {
		t.Fatalf("expected 1 document, got %d", resp.Total)
	}
	if resp.Documents[0].RunUUID != "abc" || resp.Documents[0].ScenarioType != "pod" || resp.Documents[0].Namespace != "ns1" {
		t.Errorf("unexpected document: %+v", resp.Documents[0])
	}
	wantStats := elasticsearch.TelemetryStats{Pass: 1, Fail: 0, PassPercent: 100}
	if resp.Stats != wantStats {
		t.Errorf("got stats %+v, want %+v", resp.Stats, wantStats)
	}
	// Facets from the terms aggregations populate the UI value dropdowns.
	scenarioFacet := resp.Facets["scenario_type"]
	if len(scenarioFacet) != 1 || scenarioFacet[0].Value != "pod" || scenarioFacet[0].Count != 1 {
		t.Errorf("got scenario_type facet %+v, want [{pod 1}]", scenarioFacet)
	}
	if jobStatusFacet := resp.Facets["job_status"]; len(jobStatusFacet) != 1 || jobStatusFacet[0].Value != "true" {
		t.Errorf("got job_status facet %+v, want [{true 1}]", jobStatusFacet)
	}
	sortClauses, ok := searchBody["sort"].([]any)
	if !ok || len(sortClauses) == 0 {
		t.Fatalf("telemetry query sort = %v, want at least one sort clause", searchBody["sort"])
	}
	statusSortClause, ok := sortClauses[0].(map[string]any)
	if !ok {
		t.Fatalf("first telemetry sort clause = %T, want object", sortClauses[0])
	}
	statusSort, ok := statusSortClause["krkn_console_sort_value"].(map[string]any)
	if !ok {
		t.Fatalf("telemetry status sort = %v, want krkn_console_sort_value clause", statusSortClause)
	}
	if statusSort["order"] != "desc" {
		t.Errorf("telemetry status sort order = %v, want desc", statusSort["order"])
	}
}

func TestQueryElasticsearchTelemetry_InlineSuccess(t *testing.T) {
	// The inline destination policy resolves and validates the host, so a real
	// loopback httptest server would be rejected as a private address. Inject a
	// stub Doer and target a literal public IP (validated without DNS) so the
	// success flow is exercised hermetically without any real network access.
	stub := esDoerFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"hits":{"total":{"value":1},"hits":[{"_source":{"run_uuid":"xyz","job_status":true,"scenarios":[{"scenario_type":"node","start_timestamp":100,"end_timestamp":200,"exit_status":0,"parameters":[{"config":{"namespace":"ns2"}}]}]}}]}}`)),
			Header:     make(http.Header),
		}, nil
	})

	// No stored config exists: the inline connection drives the query directly.
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051").
		WithESClient(elasticsearch.NewClient(elasticsearch.WithHTTPClient(stub)))

	body, _ := json.Marshal(elasticsearch.QueryTelemetryRequest{
		Inline: &elasticsearch.InlineConnection{
			Host:           "https://93.184.216.34",
			Port:           443,
			TelemetryIndex: "krkn-telemetry",
		},
	})
	req := httptest.NewRequest(http.MethodPost, ElasticsearchQueryPath, bytes.NewReader(body))
	// A non-admin user: inline query must be allowed without admin privileges.
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.QueryElasticsearchTelemetry(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp elasticsearch.QueryTelemetryResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Total != 1 || len(resp.Documents) != 1 {
		t.Fatalf("expected 1 document, got %d", resp.Total)
	}
	if resp.Documents[0].RunUUID != "xyz" || resp.Documents[0].Namespace != "ns2" {
		t.Errorf("unexpected document: %+v", resp.Documents[0])
	}
}

// esDoerFunc adapts a function to the elasticsearch.Doer interface for injection.
type esDoerFunc func(*http.Request) (*http.Response, error)

func (f esDoerFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

// TestQueryElasticsearchTelemetry_InlineRejectsInternalDestination proves the
// SSRF guard: an inline query targeting an internal address is rejected with 400
// before any outbound request is attempted. The injected Doer fails the test if
// it is ever called.
func TestQueryElasticsearchTelemetry_InlineRejectsInternalDestination(t *testing.T) {
	cases := []string{
		"http://127.0.0.1",
		"https://10.0.0.1",
		"http://169.254.169.254",
		"https://192.168.1.10",
	}
	for _, host := range cases {
		t.Run(host, func(t *testing.T) {
			stub := esDoerFunc(func(r *http.Request) (*http.Response, error) {
				t.Fatalf("outbound request must not be made; got %s", r.URL)
				return nil, nil
			})
			fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
			handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051").
				WithESClient(elasticsearch.NewClient(elasticsearch.WithHTTPClient(stub)))

			body, _ := json.Marshal(elasticsearch.QueryTelemetryRequest{
				Inline: &elasticsearch.InlineConnection{
					Host:           host,
					Port:           9200,
					TelemetryIndex: "krkn-telemetry",
				},
			})
			req := httptest.NewRequest(http.MethodPost, ElasticsearchQueryPath, bytes.NewReader(body))
			req = req.WithContext(createUserContext("user@example.com"))
			w := httptest.NewRecorder()

			handler.QueryElasticsearchTelemetry(w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for internal destination %s, got %d: %s", host, w.Code, w.Body.String())
			}
		})
	}
}

// TestQueryElasticsearchTelemetry_StatusCases covers the request-validation and
// method-guard paths that share one flow: build the handler against an empty
// client (no stored config), issue the request, and assert only the HTTP status.
// Success paths with body/stats assertions are tested separately.
func TestQueryElasticsearchTelemetry_StatusCases(t *testing.T) {
	mustBody := func(req elasticsearch.QueryTelemetryRequest) []byte {
		b, err := json.Marshal(req)
		if err != nil {
			t.Fatalf("failed to marshal request body: %v", err)
		}
		return b
	}

	tests := []struct {
		name       string
		method     string
		body       []byte
		wantStatus int
	}{
		{
			name:   "inline missing host",
			method: http.MethodPost,
			body: mustBody(elasticsearch.QueryTelemetryRequest{
				Inline: &elasticsearch.InlineConnection{TelemetryIndex: "krkn-telemetry"},
			}),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "config not found",
			method:     http.MethodPost,
			body:       mustBody(elasticsearch.QueryTelemetryRequest{ConfigName: "missing"}),
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "missing config name",
			method:     http.MethodPost,
			body:       mustBody(elasticsearch.QueryTelemetryRequest{}),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "method not allowed",
			method:     http.MethodGet,
			body:       nil,
			wantStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).Build()
			handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

			var reqBody io.Reader
			if tt.body != nil {
				reqBody = bytes.NewReader(tt.body)
			}
			req := httptest.NewRequest(tt.method, ElasticsearchQueryPath, reqBody)
			req = req.WithContext(createUserContext("user@example.com"))
			w := httptest.NewRecorder()

			handler.QueryElasticsearchTelemetry(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("expected %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}
}

func TestQueryElasticsearchTelemetry_UpstreamError(t *testing.T) {
	// The upstream body contains a secret-looking marker; the sanitized response
	// must not leak it back to the caller.
	const upstreamSecret = "SENSITIVE-UPSTREAM-DETAIL"
	esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized","reason":"` + upstreamSecret + `"}`))
	}))
	defer esServer.Close()

	secret := newEsTestSecretWithHost("prod-es", "default", esServer.URL, "krkn-telemetry")
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body, _ := json.Marshal(elasticsearch.QueryTelemetryRequest{ConfigName: "prod-es"})
	req := httptest.NewRequest(http.MethodPost, ElasticsearchQueryPath, bytes.NewReader(body))
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.QueryElasticsearchTelemetry(w, req)

	if w.Code != http.StatusBadGateway {
		t.Errorf("expected 502, got %d", w.Code)
	}

	respBody := w.Body.String()
	// The caller must receive a stable, sanitized message with no upstream body
	// content or status details leaked.
	if strings.Contains(respBody, upstreamSecret) {
		t.Errorf("response leaked upstream body content: %s", respBody)
	}
	if strings.Contains(respBody, "401") || strings.Contains(respBody, "unauthorized") {
		t.Errorf("response leaked upstream status detail: %s", respBody)
	}
	if !strings.Contains(respBody, "Failed to query Elasticsearch") {
		t.Errorf("expected stable sanitized message, got: %s", respBody)
	}
}

// TestQueryElasticsearchTelemetry_RouteAndAuth exercises the telemetry query
// endpoint through the real server mux and authentication middleware, rather
// than calling the handler directly. This verifies the route is registered at
// ElasticsearchQueryPath and that RequireAuth gates it: unauthenticated
// requests are rejected, and an authenticated request reaches the handler.
func TestQueryElasticsearchTelemetry_RouteAndAuth(t *testing.T) {
	const namespace = "krkn-operator-system"
	const userID = "user@example.com"

	esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"hits":{"total":{"value":1},"hits":[{"_source":{"run_uuid":"abc","job_status":true,"scenarios":[{"scenario_type":"pod","start_timestamp":100,"end_timestamp":200,"exit_status":0,"parameters":[{"config":{"namespace":"ns1"}}]}]}}]}}`))
	}))
	defer esServer.Close()

	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = krknv1alpha1.AddToScheme(scheme)

	esConfig := newEsTestSecretWithHost("prod-es", namespace, esServer.URL, "krkn-telemetry")
	activeUser := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      sanitizeUsername(userID),
			Namespace: namespace,
		},
		Spec:   krknv1alpha1.KrknUserSpec{UserID: userID, Role: "user"},
		Status: krknv1alpha1.KrknUserStatus{Active: true},
	}

	k8sClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(esConfig, activeUser).
		Build()

	// Start a real SecretManager so the middleware can validate tokens against
	// the same JWT secret the server uses.
	secretManager := auth.NewSecretManager(k8sClient, namespace, TokenDuration, "krkn-operator")
	smCtx, smCancel := context.WithCancel(context.Background())
	defer smCancel()
	go func() { _ = secretManager.Start(smCtx) }()

	deadline := time.Now().Add(5 * time.Second)
	for !secretManager.IsReady() {
		if time.Now().After(deadline) {
			t.Fatal("secret manager did not become ready in time")
		}
		time.Sleep(10 * time.Millisecond)
	}

	server := NewServer(0, k8sClient, fake.NewSimpleClientset(), namespace, "localhost:50051", secretManager, KrknAIServiceConfig{}, dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()))
	defer func() { _ = server.Shutdown() }()
	mux := server.HTTPHandler()

	newRequest := func() *http.Request {
		body, _ := json.Marshal(elasticsearch.QueryTelemetryRequest{ConfigName: "prod-es"})
		req := httptest.NewRequest(http.MethodPost, ElasticsearchQueryPath, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		return req
	}

	t.Run("unauthenticated request is rejected", func(t *testing.T) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, newRequest())
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without a token, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("authenticated request reaches the handler", func(t *testing.T) {
		tokenGen, err := secretManager.GetTokenGenerator()
		if err != nil {
			t.Fatalf("failed to get token generator: %v", err)
		}
		token, err := tokenGen.GenerateToken(userID, "user", "Regular", "User", "Org")
		if err != nil {
			t.Fatalf("failed to generate token: %v", err)
		}

		req := newRequest()
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 with a valid token, got %d: %s", w.Code, w.Body.String())
		}
		var resp elasticsearch.QueryTelemetryResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.Total != 1 || len(resp.Documents) != 1 || resp.Documents[0].RunUUID != "abc" {
			t.Fatalf("unexpected telemetry response: %+v", resp)
		}
	})
}

func TestQueryElasticsearchTelemetry_Filters(t *testing.T) {
	var captured map[string]any
	esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"hits":{"hits":[]},"aggregations":{"job_status":{"buckets":[]}}}`))
	}))
	defer esServer.Close()

	secret := newEsTestSecretWithHost("prod-es", "default", esServer.URL, "krkn-telemetry")
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body, _ := json.Marshal(elasticsearch.QueryTelemetryRequest{
		ConfigName: "prod-es",
		Filters:    map[string][]string{"cloud_type": {"self-managed", "rosa"}},
	})
	req := httptest.NewRequest(http.MethodPost, ElasticsearchQueryPath, bytes.NewReader(body))
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.QueryElasticsearchTelemetry(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	// The selected filter must reach Elasticsearch as a terms clause on the
	// category's keyword field. Facet selections narrow the hits via post_filter so
	// the facet aggregations can still widen; the query carries only the timestamp.
	clauses := captured["post_filter"].(map[string]any)["bool"].(map[string]any)["filter"].([]any)
	found := false
	for _, c := range clauses {
		terms, ok := c.(map[string]any)["terms"].(map[string]any)
		if !ok {
			continue
		}
		vals, ok := terms["cloud_type.keyword"].([]any)
		if !ok {
			continue
		}
		found = true
		if len(vals) != 2 || vals[0] != "self-managed" || vals[1] != "rosa" {
			t.Errorf("got cloud_type terms %v, want [self-managed rosa]", vals)
		}
	}
	if !found {
		t.Errorf("no terms clause for cloud_type.keyword in filter %v", clauses)
	}
}

func TestQueryElasticsearchTelemetry_Pagination(t *testing.T) {
	var captured map[string]any
	esServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"hits":{"total":{"value":137},"hits":[]},"aggregations":{"job_status":{"buckets":[]}}}`))
	}))
	defer esServer.Close()

	secret := newEsTestSecretWithHost("prod-es", "default", esServer.URL, "krkn-telemetry")
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	// Page 3 at size 25 must translate to from=(3-1)*25=50.
	body, _ := json.Marshal(elasticsearch.QueryTelemetryRequest{ConfigName: "prod-es", Size: 25, Page: 3})
	req := httptest.NewRequest(http.MethodPost, ElasticsearchQueryPath, bytes.NewReader(body))
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.QueryElasticsearchTelemetry(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got := captured["from"]; got != float64(50) {
		t.Errorf("from = %v, want 50", got)
	}
	if got := captured["size"]; got != float64(25) {
		t.Errorf("size = %v, want 25", got)
	}
	var resp elasticsearch.QueryTelemetryResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	// Total reflects the whole matched window, not the returned page length.
	if resp.Total != 137 {
		t.Errorf("total = %d, want 137", resp.Total)
	}
}

func TestQueryElasticsearchTelemetry_RejectsDeepPage(t *testing.T) {
	secret := newEsTestSecretWithHost("prod-es", "default", "https://es.example.com", "krkn-telemetry")
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	// from=(201-1)*50=10000 reaches the result window and must be rejected.
	body, _ := json.Marshal(elasticsearch.QueryTelemetryRequest{ConfigName: "prod-es", Size: 50, Page: 201})
	req := httptest.NewRequest(http.MethodPost, ElasticsearchQueryPath, bytes.NewReader(body))
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.QueryElasticsearchTelemetry(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestQueryElasticsearchTelemetry_RejectsUnknownFilter(t *testing.T) {
	secret := newEsTestSecretWithHost("prod-es", "default", "https://es.example.com", "krkn-telemetry")
	fakeClient := fakeclient.NewClientBuilder().WithScheme(newEsScheme()).WithObjects(secret).Build()
	handler := NewTestHandler(fakeClient, fake.NewSimpleClientset(), "default", "localhost:50051")

	body, _ := json.Marshal(elasticsearch.QueryTelemetryRequest{
		ConfigName: "prod-es",
		Filters:    map[string][]string{"not_a_category": {"x"}},
	})
	req := httptest.NewRequest(http.MethodPost, ElasticsearchQueryPath, bytes.NewReader(body))
	req = req.WithContext(createUserContext("user@example.com"))
	w := httptest.NewRecorder()

	handler.QueryElasticsearchTelemetry(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown filter category, got %d: %s", w.Code, w.Body.String())
	}
}
