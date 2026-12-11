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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// agentDiscoveryPost builds an authenticated facade POST request with the
// given JSON body ("" means no body at all).
func agentDiscoveryPost(path, token, body string) *http.Request {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(http.MethodPost, path, nil)
	} else {
		r = httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return r
}

// issueCIBotToken issues a mcpClient token for the fixture mcpClient.
func issueCIBotToken(t *testing.T, h *Handler) string {
	t.Helper()
	issued, err := h.mcpClientTokens.Issue(context.Background(), "ci-bot")
	require.NoError(t, err)
	return issued.Token
}

// decodeAgentEnvelope decodes an error envelope from a recorder.
func decodeAgentEnvelope(t *testing.T, w *httptest.ResponseRecorder) AgentErrorEnvelope {
	t.Helper()
	var env AgentErrorEnvelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), "body: %s", w.Body.String())
	return env
}

func TestAgentWhoAmI(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)

		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, "", "{}"))

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
		assert.Equal(t, "authentication required", env.Error.Message)
		assert.NotContains(t, w.Body.String(), "ci-bot")
	})

	t.Run("invalid token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)

		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, "not-a-mcp-client-token", "{}"))

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("revoked token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)
		require.NoError(t, h.mcpClientTokens.Revoke(context.Background(), "ci-bot"))

		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, "{}"))

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
		assert.Equal(t, "authentication required", env.Error.Message)
	})

	t.Run("non-POST method is rejected", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		r := agentDiscoveryPost(AgentWhoAmIPath, token, "{}")
		r.Method = http.MethodGet
		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})

	t.Run("valid token returns mcpClient identity, groups and expiry without token material", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, "{}"))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		assert.Equal(t, "application/json", w.Header().Get("Content-Type"))

		var resp AgentWhoAmIResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "ci-bot", resp.MCPClientName)
		assert.Equal(t, []string{"sre"}, resp.Groups)
		assert.False(t, resp.TokenExpiresAt.IsZero(), "tokenExpiresAt must be set")
		require.Len(t, resp.Permissions, 1)
		assert.Equal(t, urlA, resp.Permissions[0].ClusterAPIURL)
		assert.Equal(t, []string{"cancel", "run", "view"}, resp.Permissions[0].Actions)

		// No credential material of any kind in the response body.
		body := w.Body.String()
		assert.NotContains(t, body, token)
		assert.NotContains(t, strings.ToLower(body), "hash")
		assert.NotContains(t, body, "secret")
	})

	t.Run("empty body and empty object are both accepted", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		for _, body := range []string{"", "{}"} {
			w := httptest.NewRecorder()
			h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, body))
			assert.Equal(t, http.StatusOK, w.Code, "body %q: %s", body, w.Body.String())
		}
	})
}

func TestAgentListClusters(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)

		w := httptest.NewRecorder()
		h.AgentListClusters(w, agentDiscoveryPost(AgentClustersDiscoverPath, "", "{}"))

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("happy path returns only clusters the mcpClient has actions on", func(t *testing.T) {
		tr := completedTRForMCPClient("tr-recent", 2*time.Minute)
		h, _, _ := newMCPRunsTestHandler(t, tr)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentListClusters(w, agentDiscoveryPost(AgentClustersDiscoverPath, token,
			`{"targetRequestId":"tr-recent"}`))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentListClustersResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "tr-recent", resp.TargetRequestID)
		assert.Equal(t, "Completed", resp.Status)
		require.Len(t, resp.Clusters, 1, "cluster-b is on unlisted URL B and must be filtered out")
		cluster := resp.Clusters[0]
		assert.Equal(t, "cluster-a", cluster.ClusterName)
		assert.Equal(t, "krkn-operator", cluster.ProviderName)
		assert.Equal(t, urlA, cluster.ClusterAPIURL)
		assert.Equal(t, []string{"cancel", "run", "view"}, cluster.Actions)

		// No credential material in the discovery response.
		assert.NotContains(t, w.Body.String(), token)
	})

	t.Run("empty body reuses the recent mcpClient-owned target request", func(t *testing.T) {
		tr := completedTRForMCPClient("tr-recent", 2*time.Minute)
		h, c, _ := newMCPRunsTestHandler(t, tr)
		token := issueCIBotToken(t, h)

		before := countTargetRequests(t, c)
		w := httptest.NewRecorder()
		h.AgentListClusters(w, agentDiscoveryPost(AgentClustersDiscoverPath, token, ""))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentListClustersResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "tr-recent", resp.TargetRequestID)
		assert.Equal(t, before, countTargetRequests(t, c), "no new target request must be created")
	})

	t.Run("pending discovery is a 200 acknowledgement", func(t *testing.T) {
		oldTimeout := mcpTargetPollTimeout
		mcpTargetPollTimeout = 50 * time.Millisecond
		defer func() { mcpTargetPollTimeout = oldTimeout }()

		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentListClusters(w, agentDiscoveryPost(AgentClustersDiscoverPath, token, "{}"))

		require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
		var resp AgentListClustersResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "Pending", resp.Status)
		assert.Empty(t, resp.Clusters)
	})

	t.Run("unknown target request is an indistinguishable not-found envelope", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentListClusters(w, agentDiscoveryPost(AgentClustersDiscoverPath, token,
			`{"targetRequestId":"tr-ghost"}`))

		assert.Equal(t, http.StatusNotFound, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeNotFound, env.Error.Code)
		// Hidden vs missing must be indistinguishable and name-free.
		assert.Equal(t, AgentHiddenNotFound(), env)
		assert.NotContains(t, w.Body.String(), "tr-ghost")
	})

	t.Run("malformed JSON body is 400 invalid_argument", func(t *testing.T) {
		h, _, _ := newMCPRunsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentListClusters(w, agentDiscoveryPost(AgentClustersDiscoverPath, token, "{not json"))

		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})

	t.Run("unknown JSON fields are tolerated", func(t *testing.T) {
		tr := completedTRForMCPClient("tr-recent", 2*time.Minute)
		h, _, _ := newMCPRunsTestHandler(t, tr)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentListClusters(w, agentDiscoveryPost(AgentClustersDiscoverPath, token,
			`{"targetRequestId":"tr-recent","extra":"ignored"}`))

		assert.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	})
}

// TestAgentRoutesRegistered asserts both facade routes are wired on the
// server mux and reachable end-to-end (auth still enforced).
func TestAgentRoutesRegistered(t *testing.T) {
	srv := newMCPServerTest(t)

	for _, path := range []string{AgentWhoAmIPath, AgentClustersDiscoverPath} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
		w := httptest.NewRecorder()
		srv.HTTPHandler().ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code, "path %s", path)
		var env AgentErrorEnvelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), "path %s body: %s", path, w.Body.String())
		assert.Equal(t, CodeUnauthenticated, env.Error.Code, "path %s", path)
	}
}

// TestAgentWhoAmI_NoCredentialValues guards the no-credentials invariant end-to-end:
// the whoami response exposes identity, groups, expiry and permissions only.
func TestAgentWhoAmI_NoCredentialValues(t *testing.T) {
	h, _, _ := newMCPRunsTestHandler(t)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentWhoAmI(w, agentDiscoveryPost(AgentWhoAmIPath, token, "{}"))
	require.Equal(t, http.StatusOK, w.Code)

	var raw map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	for _, forbidden := range []string{"token", "credential", "secret", "password", "apiToken"} {
		assert.NotContains(t, raw, forbidden)
	}

	// The mcpClient's token Secret must not leak either: the response only has
	// the four contracted keys.
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	assert.ElementsMatch(t, []string{"mcpClientName", "groups", "tokenExpiresAt", "permissions", "principalKind"}, keys)
}
