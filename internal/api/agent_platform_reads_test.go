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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/groupauth"
	"github.com/krkn-chaos/krkn-operator/pkg/registry"
)

// agentRegistrySecret builds a registry Secret fixture. Credential-shaped data
// is included on purpose so tests can assert it never reaches a facade
// response.
func agentRegistrySecret(name string, groups []string, availableToAll bool) *corev1.Secret {
	labels := map[string]string{
		registry.AppNameLabel:      registry.AppName,
		registry.AppComponentLabel: registry.ComponentRegistry,
		registry.AuthTypeLabel:     registry.AuthTypePassword,
	}
	if availableToAll {
		labels[registry.AvailableToAllLabel] = "true"
	}
	for _, g := range groups {
		labels[groupauth.GroupLabelKey(g)] = "true"
	}
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "default",
			Labels:    labels,
			Annotations: map[string]string{
				registry.RegistryURLAnnotation:        "registry.example.com/" + name,
				registry.ScenarioRepositoryAnnotation: "krkn-chaos/krkn-hub",
				registry.DescriptionAnnotation:        "fixture registry " + name,
			},
		},
		Data: map[string][]byte{
			"username": []byte("reg-user"),
			"password": []byte("reg-pass-s3cr3t"),
		},
	}
}

// agentOperatorTarget builds a KrknOperatorTarget fixture.
func agentOperatorTarget(uuid, clusterName, apiURL string, ready bool) *krknv1alpha1.KrknOperatorTarget {
	return &krknv1alpha1.KrknOperatorTarget{
		ObjectMeta: metav1.ObjectMeta{Name: "target-" + uuid, Namespace: "default"},
		Spec: krknv1alpha1.KrknOperatorTargetSpec{
			UUID:          uuid,
			ClusterName:   clusterName,
			ClusterAPIURL: apiURL,
			SecretType:    "kubeconfig",
			SecretUUID:    "secret-" + uuid,
		},
		Status: krknv1alpha1.KrknOperatorTargetStatus{Ready: ready},
	}
}

// TestAgentPlatformReadsAuth covers the auth and method gates for the platform read
// routes.
func TestAgentPlatformReadsAuth(t *testing.T) {
	routes := []struct {
		name string
		path string
		call func(h *Handler, w http.ResponseWriter, r *http.Request)
	}{
		{"registries", AgentRegistriesListPath, (*Handler).AgentListRegistries},
		{"targets", AgentTargetsListPath, (*Handler).AgentListRegisteredTargets},
		{"providers", AgentProvidersConfigPath, (*Handler).AgentGetProviderConfig},
	}
	for _, tc := range routes {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
				h := newMCPGraphsTestHandler(t)
				w := httptest.NewRecorder()
				tc.call(h, w, agentDiscoveryPost(tc.path, "", "{}"))
				assert.Equal(t, http.StatusUnauthorized, w.Code)
				env := decodeAgentEnvelope(t, w)
				assert.Equal(t, CodeUnauthenticated, env.Error.Code)
			})
			t.Run("non-POST method is rejected", func(t *testing.T) {
				h := newMCPGraphsTestHandler(t)
				token := issueCIBotToken(t, h)
				r := agentDiscoveryPost(tc.path, token, "{}")
				r.Method = http.MethodGet
				w := httptest.NewRecorder()
				tc.call(h, w, r)
				assert.Equal(t, http.StatusBadRequest, w.Code)
				env := decodeAgentEnvelope(t, w)
				assert.Equal(t, CodeInvalidArgument, env.Error.Code)
			})
		})
	}
}

// TestAgentListRegistries covers registries list: visible/hidden registries per caller
// and no credential fields in the response.
func TestAgentListRegistries(t *testing.T) {
	public := agentRegistrySecret("reg-public", nil, true)
	sre := agentRegistrySecret("reg-sre", []string{"sre"}, false)
	ops := agentRegistrySecret("reg-ops", []string{"ops"}, false)
	h := newMCPGraphsTestHandler(t, public, sre, ops)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentListRegistries(w, agentDiscoveryPost(AgentRegistriesListPath, token, "{}"))

	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentRegistriesListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	names := make(map[string]bool, len(resp.Registries))
	for _, reg := range resp.Registries {
		names[reg.Name] = true
		assert.NotEmpty(t, reg.RegistryURL)
	}
	assert.True(t, names["reg-public"], "available-to-all registry must be listed")
	assert.True(t, names["reg-sre"], "sre-scoped registry must be listed for the sre mcpClient")
	assert.False(t, names["reg-ops"], "ops-scoped registry must not leak to the sre mcpClient")

	// Credential scan: no username/password values or keys anywhere.
	assert.NotContains(t, w.Body.String(), "reg-pass-s3cr3t")
	assert.NotContains(t, w.Body.String(), "reg-user")
	assert.NotContains(t, w.Body.String(), "username")
	assert.NotContains(t, w.Body.String(), "password")
}

// TestAgentListRegisteredTargets covers targets list: metadata-only target list with
// ready flags and no kubeconfig/secret material.
func TestAgentListRegisteredTargets(t *testing.T) {
	t1 := agentOperatorTarget("uuid-1", "cluster-a", urlA, true)
	t2 := agentOperatorTarget("uuid-2", "cluster-b", urlB, false)
	h := newMCPGraphsTestHandler(t, t1, t2)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentListRegisteredTargets(w, agentDiscoveryPost(AgentTargetsListPath, token, "{}"))

	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentTargetsListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	byUUID := make(map[string]AgentRegisteredTargetOutput, len(resp.Targets))
	for _, target := range resp.Targets {
		byUUID[target.UUID] = target
	}
	require.Len(t, resp.Targets, 2)
	assert.Equal(t, "cluster-a", byUUID["uuid-1"].ClusterName)
	assert.Equal(t, urlA, byUUID["uuid-1"].ClusterAPIURL)
	assert.True(t, byUUID["uuid-1"].Ready)
	assert.False(t, byUUID["uuid-2"].Ready)

	// Metadata-only scan: the kubeconfig-bearing Secret reference must not
	// appear, and no secret value keys exist in the projection.
	assert.NotContains(t, w.Body.String(), "secret-uuid-1")
	assert.NotContains(t, w.Body.String(), "secretUUID")
	assert.NotContains(t, w.Body.String(), "secret-")
}

// TestAgentGetProviderConfig covers provider config: completed and pending configs, bad
// references and the allowlisted projection.
func TestAgentGetProviderConfig(t *testing.T) {
	completed := &krknv1alpha1.KrknOperatorTargetProviderConfig{
		ObjectMeta: metav1.ObjectMeta{Name: "pc-done", Namespace: "default"},
		Spec:       krknv1alpha1.KrknOperatorTargetProviderConfigSpec{UUID: "pc-done"},
		Status: krknv1alpha1.KrknOperatorTargetProviderConfigStatus{
			Status: "Completed",
			ConfigData: map[string]krknv1alpha1.ProviderConfigData{
				"vsphere": {ConfigMap: "vsphere-cfg", Namespace: "default", ConfigSchema: `{"type":"object"}`},
			},
		},
	}
	pending := &krknv1alpha1.KrknOperatorTargetProviderConfig{
		ObjectMeta: metav1.ObjectMeta{Name: "pc-pending", Namespace: "default"},
		Spec:       krknv1alpha1.KrknOperatorTargetProviderConfigSpec{UUID: "pc-pending"},
		Status:     krknv1alpha1.KrknOperatorTargetProviderConfigStatus{Status: "Pending"},
	}
	h := newMCPGraphsTestHandler(t, completed, pending)
	token := issueCIBotToken(t, h)

	t.Run("completed config returns allowlisted config data", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.AgentGetProviderConfig(w, agentDiscoveryPost(AgentProvidersConfigPath, token, `{"uuid":"pc-done"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentProviderConfigResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "Completed", resp.Status)
		require.Contains(t, resp.ConfigData, "vsphere")
		assert.Equal(t, "vsphere-cfg", resp.ConfigData["vsphere"].ConfigMap)
		assert.Equal(t, `{"type":"object"}`, resp.ConfigData["vsphere"].ConfigSchema)
	})

	t.Run("pending config maps the operator 202 to a pending result", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.AgentGetProviderConfig(w, agentDiscoveryPost(AgentProvidersConfigPath, token, `{"uuid":"pc-pending"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentProviderConfigResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "pending", resp.Status)
		assert.Empty(t, resp.ConfigData)
	})

	t.Run("unknown uuid is a hidden not_found", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.AgentGetProviderConfig(w, agentDiscoveryPost(AgentProvidersConfigPath, token, `{"uuid":"no-such-config"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeNotFound, env.Error.Code)
		assert.NotContains(t, w.Body.String(), "no-such-config")
	})

	t.Run("malformed uuid is invalid_argument, never dispatched", func(t *testing.T) {
		for _, uuid := range []string{"", "../etc", "a/b", "spaces in it"} {
			w := httptest.NewRecorder()
			h.AgentGetProviderConfig(w, agentDiscoveryPost(AgentProvidersConfigPath, token, `{"uuid":"`+uuid+`"}`))
			assert.Equal(t, http.StatusBadRequest, w.Code, "uuid %q", uuid)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeInvalidArgument, env.Error.Code)
		}
	})
}
