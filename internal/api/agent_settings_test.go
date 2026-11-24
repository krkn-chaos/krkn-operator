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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/signatureverification"
	"github.com/krkn-chaos/krknctl/pkg/provider"
	"github.com/krkn-chaos/krknctl/pkg/provider/models"
	"github.com/krkn-chaos/krknctl/pkg/typing"
	"github.com/krkn-chaos/krknctl/pkg/verify"
)

// agentGlobalsProvider overrides the shared mock's global-environment read.
type agentGlobalsProvider struct {
	mockScenarioProvider
	global *models.ScenarioDetail
}

func (m *agentGlobalsProvider) GetGlobalEnvironment(_ *models.RegistryV2, scenarioName string) (*models.ScenarioDetail, error) {
	if m.global == nil || m.global.Name != scenarioName {
		return nil, nil
	}
	return m.global, nil
}

// agentSettingsHandler builds the standard runs fixture with a scenario
// provider serving one scenario's global environment.
func agentSettingsHandler(t *testing.T) *Handler {
	t.Helper()
	h, _, _ := newMCPRunsTestHandler(t)
	fieldName := "KILL_COUNT"
	fieldVariable := "kill_count"
	h.scenarioProviderFactory = func(provider.Mode) (provider.ScenarioDataProvider, error) {
		return &agentGlobalsProvider{
			mockScenarioProvider: mockScenarioProvider{signature: verify.SignatureSigned},
			global: &models.ScenarioDetail{
				ScenarioTag: models.ScenarioTag{Name: "pod-delete"},
				Title:       "Pod Delete",
				Description: "Deletes pods",
				Fields: []typing.InputField{{
					Name: &fieldName, Variable: &fieldVariable, Type: typing.Number, Required: true,
				}},
			},
		}, nil
	}
	return h
}

// configMapExists reports whether a ConfigMap exists in the handler namespace.
func configMapExists(t *testing.T, h *Handler, name string) bool {
	t.Helper()
	err := h.client.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: name}, &corev1.ConfigMap{})
	return err == nil
}

func agentSettingsPost(path, token, body string) *http.Request {
	return agentDiscoveryPost(path, token, body)
}

func TestAgentSignatureVerificationGet(t *testing.T) {
	path := AgentSignatureVerificationGetPath

	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h := agentSettingsHandler(t)
		w := httptest.NewRecorder()
		h.AgentGetSignatureVerification(w, agentSettingsPost(path, "", "{}"))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("unset setting reports the effective default", func(t *testing.T) {
		h := agentSettingsHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetSignatureVerification(w, agentSettingsPost(path, token, "{}"))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentGetSignatureVerificationResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.True(t, resp.Enabled, "operator default is verification enabled")

		// Redaction: the response carries exactly one key — the boolean.
		// There is no secret material, source ConfigMap name or setter info.
		var raw map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
		assert.Len(t, raw, 1)
		assert.Contains(t, raw, "enabled")
		assert.NotContains(t, w.Body.String(), signatureverification.ConfigMapName)
	})

	t.Run("explicit setting is reflected", func(t *testing.T) {
		h := agentSettingsHandler(t)
		token := issueCIBotToken(t, h)
		require.NoError(t, signatureverification.SetEnabled(t.Context(), h.client, "default", false))

		w := httptest.NewRecorder()
		h.AgentGetSignatureVerification(w, agentSettingsPost(path, token, "{}"))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentGetSignatureVerificationResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.False(t, resp.Enabled)
	})

	t.Run("view-only caller can read", func(t *testing.T) {
		h := agentSettingsHandler(t)
		viewer := &krknv1alpha1.KrknUserGroup{
			ObjectMeta: metav1.ObjectMeta{Name: "settings-viewers", Namespace: "default"},
			Spec: krknv1alpha1.KrknUserGroupSpec{
				Name: "settings-viewers",
				ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
					urlA: {Actions: []string{"view"}},
				},
			},
		}
		require.NoError(t, h.client.Create(t.Context(), viewer))
		bot := mcpClientFixture("settings-viewer", false)
		bot.Labels = map[string]string{"group.krkn.krkn-chaos.dev/settings-viewers": "true"}
		require.NoError(t, h.client.Create(t.Context(), bot))
		token, err := h.mcpClientTokens.Issue(t.Context(), "settings-viewer")
		require.NoError(t, err)

		w := httptest.NewRecorder()
		h.AgentGetSignatureVerification(w, agentSettingsPost(path, token.Token, "{}"))
		assert.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	})

	t.Run("denied and read-only requests leave the setting unchanged", func(t *testing.T) {
		h := agentSettingsHandler(t)

		// A denied (unauthenticated) request carrying an enabled field.
		w := httptest.NewRecorder()
		h.AgentGetSignatureVerification(w, agentSettingsPost(path, "", `{"enabled":false}`))
		assert.Equal(t, http.StatusUnauthorized, w.Code)

		// An authenticated read that tries to smuggle an update payload: the
		// route is read-only, so the body is decoded and ignored.
		token := issueCIBotToken(t, h)
		read := httptest.NewRecorder()
		h.AgentGetSignatureVerification(read, agentSettingsPost(path, token, `{"enabled":false}`))
		require.Equal(t, http.StatusOK, read.Code, "body: %s", read.Body.String())

		enabled, err := signatureverification.GetEnabled(t.Context(), h.client, "default")
		require.NoError(t, err)
		assert.True(t, enabled, "no request to the read route may change the setting")
		// No ConfigMap was created by reading.
		assert.False(t, configMapExists(t, h, signatureverification.ConfigMapName))
	})
}

func TestAgentScenarioGlobalsGet(t *testing.T) {
	path := AgentScenarioGlobalsGetPath

	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h := agentSettingsHandler(t)
		w := httptest.NewRecorder()
		h.AgentGetScenarioGlobals(w, agentSettingsPost(path, "", `{"scenarioName":"pod-delete"}`))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("globals fields round-trip for a public scenario", func(t *testing.T) {
		h := agentSettingsHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetScenarioGlobals(w, agentSettingsPost(path, token, `{"scenarioName":"pod-delete"}`))
		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentGetScenarioGlobalsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "pod-delete", resp.Name)
		assert.Equal(t, "Pod Delete", resp.Title)
		require.Len(t, resp.Fields, 1)
		require.NotNil(t, resp.Fields[0].Name)
		assert.Equal(t, "KILL_COUNT", *resp.Fields[0].Name)
		assert.True(t, resp.Fields[0].Required)

		// Allowlisted shape: only the ScenarioDetailResponse keys appear.
		var raw map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
		for key := range raw {
			assert.Contains(t, []string{
				"name", "digest", "size", "signature_status", "last_modified",
				"title", "description", "fields",
			}, key)
		}
	})

	t.Run("scenario without globals is a typed not_found", func(t *testing.T) {
		h := agentSettingsHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetScenarioGlobals(w, agentSettingsPost(path, token, `{"scenarioName":"no-globals"}`))
		assert.Equal(t, http.StatusNotFound, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeNotFound, env.Error.Code)
		assert.NotContains(t, w.Body.String(), "no-globals")
	})

	t.Run("empty scenario name is a typed invalid_argument", func(t *testing.T) {
		h := agentSettingsHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentGetScenarioGlobals(w, agentSettingsPost(path, token, `{"scenarioName":""}`))
		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})

	t.Run("view-only caller can read public scenario globals", func(t *testing.T) {
		h := agentSettingsHandler(t)
		viewer := &krknv1alpha1.KrknUserGroup{
			ObjectMeta: metav1.ObjectMeta{Name: "globals-viewers", Namespace: "default"},
			Spec: krknv1alpha1.KrknUserGroupSpec{
				Name: "globals-viewers",
				ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
					urlA: {Actions: []string{"view"}},
				},
			},
		}
		require.NoError(t, h.client.Create(t.Context(), viewer))
		bot := mcpClientFixture("globals-viewer", false)
		bot.Labels = map[string]string{"group.krkn.krkn-chaos.dev/globals-viewers": "true"}
		require.NoError(t, h.client.Create(t.Context(), bot))
		token, err := h.mcpClientTokens.Issue(t.Context(), "globals-viewer")
		require.NoError(t, err)

		w := httptest.NewRecorder()
		h.AgentGetScenarioGlobals(w, agentSettingsPost(path, token.Token, `{"scenarioName":"pod-delete"}`))
		assert.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	})
}
