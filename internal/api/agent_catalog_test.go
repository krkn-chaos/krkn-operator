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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/krkn-chaos/krknctl/pkg/provider"
	"github.com/krkn-chaos/krknctl/pkg/provider/models"
	"github.com/krkn-chaos/krknctl/pkg/verify"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
	"github.com/krkn-chaos/krkn-operator/pkg/cloudcreds"
	"github.com/krkn-chaos/krkn-operator/pkg/files"
	"github.com/krkn-chaos/krkn-operator/pkg/registry"
)

// TestAgentCatalogAuth covers the auth gate for the catalog routes.
func TestAgentCatalogAuth(t *testing.T) {
	h, _, _ := newMCPRunsTestHandler(t)

	cases := []struct {
		name   string
		invoke func(w http.ResponseWriter)
	}{
		{"scenarios list without token is 401", func(w http.ResponseWriter) {
			h.AgentListScenarios(w, agentDiscoveryPost(AgentScenariosListPath, "", "{}"))
		}},
		{"scenario detail without token is 401", func(w http.ResponseWriter) {
			h.AgentGetScenarioDetail(w, agentDiscoveryPost(AgentScenarioDetailPath, "", "{}"))
		}},
		{"available resources without token is 401", func(w http.ResponseWriter) {
			h.AgentListAvailableResources(w, agentDiscoveryPost(AgentResourcesAvailablePath, "", "{}"))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.invoke(w)
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, CodeUnauthenticated, env.Error.Code)
		})
	}
}

// TestAgentCatalogListScenarios covers scenario list through the full facade stack:
// the in-process mcpClient dispatch reaches the scenario catalog and the
// summaries carry name/signature status/last-modified only.
func TestAgentCatalogListScenarios(t *testing.T) {
	h, _, _ := newMCPRunsTestHandler(t)
	digest := "sha256:cpu-hog"
	h.scenarioProviderFactory = func(provider.Mode) (provider.ScenarioDataProvider, error) {
		return &mockScenarioProvider{
			tags:      []models.ScenarioTag{{Name: "cpu-hog", Digest: &digest}},
			signature: verify.SignatureSigned,
			details: map[string]*models.ScenarioDetail{
				"cpu-hog": {ScenarioTag: models.ScenarioTag{Name: "cpu-hog"}, IsAScenario: true},
			},
		}, nil
	}
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentListScenarios(w, agentDiscoveryPost(AgentScenariosListPath, token, "{}"))

	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentListScenariosResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Scenarios, 1)
	assert.Equal(t, "cpu-hog", resp.Scenarios[0].Name)
	assert.NotEmpty(t, resp.Scenarios[0].SignatureStatus)
}

// TestAgentCatalogAvailableResources covers available-resources: registries, cloud
// credentials and files the mcpClient may use, with no secret values or file
// bodies.
func TestAgentCatalogAvailableResources(t *testing.T) {
	dockerCfg := `{"auths":{"https://reg.example.invalid":{"auth":"dXNlcjpwYXNzd29yZA=="}}}`
	registrySecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "reg-one",
			Namespace: "default",
			Labels: map[string]string{
				registry.AppNameLabel:                           registry.AppName,
				registry.AppComponentLabel:                      registry.ComponentRegistry,
				"registry.krkn.krkn-chaos.dev/available-to-all": "true",
			},
			Annotations: map[string]string{
				"registry.krkn.krkn-chaos.dev/registry-url":        "https://reg.example.invalid",
				"registry.krkn.krkn-chaos.dev/scenario-repository": "scenarios",
			},
		},
		Type: corev1.SecretTypeDockerConfigJson,
		Data: map[string][]byte{
			corev1.DockerConfigJsonKey: []byte(dockerCfg),
		},
	}
	fileCM := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "file-uuid-1",
			Namespace: "default",
			Labels: map[string]string{
				files.AppNameLabel:        files.AppName,
				files.AppComponentLabel:   files.ComponentFile,
				files.FileIDLabel:         "uuid-1",
				files.AvailableToAllLabel: "true",
			},
		},
		Data: map[string]string{"kubeconfig": "super-secret-kubeconfig-content"},
	}
	cloudSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cred-one",
			Namespace: "default",
			Labels: map[string]string{
				cloudcreds.AppNameLabel:        cloudcreds.AppName,
				cloudcreds.AppComponentLabel:   cloudcreds.ComponentCloudCredential,
				cloudcreds.AvailableToAllLabel: "true",
			},
		},
		Data: map[string][]byte{"password": []byte("hunter2")},
	}

	h, _, _ := newMCPRunsTestHandler(t, registrySecret, fileCM, cloudSecret)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentListAvailableResources(w, agentDiscoveryPost(AgentResourcesAvailablePath, token, "{}"))

	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentListAvailableResourcesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Len(t, resp.Registries, 1)
	assert.Equal(t, "reg-one", resp.Registries[0].Name)
	assert.Len(t, resp.CloudCredentials, 1)
	assert.Equal(t, "cred-one", resp.CloudCredentials[0].Name)
	require.Len(t, resp.Files, 1)
	assert.Equal(t, "uuid-1", resp.Files[0].FileID)

	lower := strings.ToLower(w.Body.String())
	for _, keyword := range []string{"password", "token", "secret", "kubeconfig", "hunter2"} {
		assert.NotContains(t, lower, keyword, "available resources must never include %q", keyword)
	}
}

// TestAgentCatalogScenarioDetailConverter guards the field-for-field mirror
// of the scenario-detail converter (input-field metadata copied exactly, including the
// snake_case JSON tags). The end-to-end detail path dispatches to the real
// registry provider and is not hermetically testable here; the route-level
// auth and method gates are covered by TestAgentCatalogAuth and
// TestAgentReadRoutesRegistered.
func TestAgentCatalogScenarioDetailConverter(t *testing.T) {
	str := func(s string) *string { return &s }
	i64 := func(i int64) *int64 { return &i }

	out := mcpserver.ScenarioDetailOutput{
		Name:            "cpu-hog",
		Digest:          str("sha256:abc"),
		Size:            i64(1024),
		SignatureStatus: "Signed",
		Title:           "CPU Hog",
		Description:     "Hogs CPU",
		Fields: []mcpserver.ScenarioInputFieldOutput{{
			Name:              str("duration"),
			ShortDescription:  str("short"),
			Description:       str("full"),
			Variable:          str("DURATION"),
			Type:              "string",
			Default:           str("60"),
			Validator:         str("^[0-9]+$"),
			ValidationMessage: str("must be numeric"),
			Separator:         str(","),
			AllowedValues:     str("a,b"),
			Required:          true,
			MountPath:         str("/tmp/x"),
			Requires:          str("other"),
			MutuallyExcludes:  str("third"),
			Secret:            true,
			Group:             str("g1"),
		}},
	}

	got := agentScenarioDetailOutputFrom(out)
	assert.Equal(t, out.Name, got.Name)
	assert.Equal(t, *out.Digest, *got.Digest)
	assert.Equal(t, *out.Size, *got.Size)
	assert.Equal(t, out.SignatureStatus, got.SignatureStatus)
	assert.Equal(t, out.Title, got.Title)
	assert.Equal(t, out.Description, got.Description)
	require.Len(t, got.Fields, 1)
	f := got.Fields[0]
	assert.Equal(t, "duration", *f.Name)
	assert.Equal(t, "short", *f.ShortDescription)
	assert.Equal(t, "full", *f.Description)
	assert.Equal(t, "DURATION", *f.Variable)
	assert.Equal(t, "string", f.Type)
	assert.Equal(t, "60", *f.Default)
	assert.Equal(t, "^[0-9]+$", *f.Validator)
	assert.Equal(t, "must be numeric", *f.ValidationMessage)
	assert.Equal(t, ",", *f.Separator)
	assert.Equal(t, "a,b", *f.AllowedValues)
	assert.True(t, f.Required)
	assert.Equal(t, "/tmp/x", *f.MountPath)
	assert.Equal(t, "other", *f.Requires)
	assert.Equal(t, "third", *f.MutuallyExcludes)
	assert.True(t, f.Secret)
	assert.Equal(t, "g1", *f.Group)

	// JSON tags of the mirrored metadata must stay snake_case like the source.
	encoded, err := json.Marshal(got)
	require.NoError(t, err)
	for _, tag := range []string{"short_description", "validation_message", "allowed_values", "mount_path", "mutually_excludes"} {
		assert.Contains(t, string(encoded), tag)
	}
}

// TestAgentCatalogScenarioDetailRejectsInvalidNames proves scenario names with
// path or shell metacharacters are a 400 invalid_argument at the facade (they
// used to reach the registry provider and render 500 internal).
func TestAgentCatalogScenarioDetailRejectsInvalidNames(t *testing.T) {
	h, _, _ := newMCPRunsTestHandler(t)
	token := issueCIBotToken(t, h)
	for _, name := range []string{"a/b", "../etc/passwd", "x;rm -rf /", "$(id)", "name with space", "`id`", "a?b=c", ""} {
		t.Run(name, func(t *testing.T) {
			body, err := json.Marshal(AgentGetScenarioDetailRequest{ScenarioName: name})
			require.NoError(t, err)
			w := httptest.NewRecorder()
			h.AgentGetScenarioDetail(w, agentDiscoveryPost(AgentScenarioDetailPath, token, string(body)))
			assert.Equal(t, http.StatusBadRequest, w.Code, "body: %s", w.Body.String())
			assert.Equal(t, CodeInvalidArgument, decodeAgentEnvelope(t, w).Error.Code)
		})
	}
}
