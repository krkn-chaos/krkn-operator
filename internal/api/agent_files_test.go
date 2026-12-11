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
	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/files"
)

// agentFileConfigMap builds a file ConfigMap fixture with the given purpose,
// group scoping and creator.
func agentFileConfigMap(fileID, purpose, createdBy string, groups []string, availableToAll bool, dataKey, content string) *corev1.ConfigMap {
	labels := map[string]string{
		files.AppNameLabel:      files.AppName,
		files.AppComponentLabel: files.ComponentFile,
		files.FileIDLabel:       fileID,
	}
	if purpose != "" {
		labels[files.FilePurposeLabel] = purpose
	}
	if availableToAll {
		labels[files.AvailableToAllLabel] = "true"
	}
	for _, g := range groups {
		labels["group.krkn.krkn-chaos.dev/"+g] = "true"
	}
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "file-" + fileID,
			Namespace: "default",
			Labels:    labels,
			Annotations: map[string]string{
				files.CreatedByAnnotation:    createdBy,
				files.WorkflowNameAnnotation: dataKey,
			},
		},
		Data: map[string]string{dataKey: content},
	}
}

// TestAgentFilesAuth covers the auth and method gates for the file routes.
func TestAgentFilesAuth(t *testing.T) {
	t.Run("missing token is 401 unauthenticated envelope", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		w := httptest.NewRecorder()
		h.AgentListFiles(w, agentDiscoveryPost(AgentFilesListPath, "", "{}"))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeUnauthenticated, env.Error.Code)
	})

	t.Run("non-POST method is rejected", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)

		r := agentDiscoveryPost(AgentFilesUploadPath, token, "{}")
		r.Method = http.MethodGet
		w := httptest.NewRecorder()
		h.AgentUploadFile(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeInvalidArgument, env.Error.Code)
	})
}

// TestAgentFilesUploadListUseDeleteCycle covers the file happy path with
// synthetic data: upload a structured YAML file, list it (metadata only),
// prove the returned fileId is eligible as a run fileReference, then delete
// it and verify it disappears from the list.
func TestAgentFilesUploadListUseDeleteCycle(t *testing.T) {
	h := newMCPGraphsTestHandler(t)
	token := issueCIBotToken(t, h)

	// Upload.
	w := httptest.NewRecorder()
	h.AgentUploadFile(w, agentDiscoveryPost(AgentFilesUploadPath, token,
		`{"fileName":"knobs.yaml","content":"knobs:\n  count: 3\n","description":"synthetic knobs","availableToAll":true}`))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var uploaded AgentUploadFileResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &uploaded))
	require.NotEmpty(t, uploaded.FileID)
	assert.Equal(t, "File created successfully", uploaded.Message)

	// List: metadata only, never file bodies.
	w = httptest.NewRecorder()
	h.AgentListFiles(w, agentDiscoveryPost(AgentFilesListPath, token,
		`{"filePurpose":"file"}`))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var listed AgentListFilesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listed))
	assert.Equal(t, 1, listed.Total)
	require.Len(t, listed.Files, 1)
	assert.Equal(t, uploaded.FileID, listed.Files[0].FileID)
	assert.Equal(t, "knobs.yaml", listed.Files[0].FileName)
	assert.True(t, listed.Files[0].AvailableToAll)
	assert.NotContains(t, w.Body.String(), "count: 3", "list must be metadata only")

	// Use in a run config: the exact eligibility checks PostScenarioRun
	// performs on a fileReference (load by UUID, then canAccessFile).
	ctx := withPrincipalClaims(context.Background(), mcpserver.Principal{MCPClientName: "ci-bot"})
	cm, err := h.loadFileConfigMapByID(ctx, uploaded.FileID)
	require.NoError(t, err, "uploaded fileId must resolve for run fileReferences")
	hasAccess, err := h.canAccessFile(ctx, cm)
	require.NoError(t, err)
	assert.True(t, err == nil && hasAccess, "uploaded file must be accessible to its creator")

	// Delete, then the file is gone from the list.
	w = httptest.NewRecorder()
	h.AgentDeleteFile(w, agentDiscoveryPost(AgentFilesDeletePath, token,
		`{"fileId":"`+uploaded.FileID+`"}`))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())

	w = httptest.NewRecorder()
	h.AgentListFiles(w, agentDiscoveryPost(AgentFilesListPath, token, `{}`))
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listed))
	assert.Equal(t, 0, listed.Total)
}

// TestAgentFilesListVisibility covers the file list allow/deny contract: own-group
// and public files are listed, foreign-group files are absent (not an error),
// and the empty list renders the empty shape.
func TestAgentFilesListVisibility(t *testing.T) {
	own := agentFileConfigMap("f-sre", "file", "someone@x.io", []string{"sre"}, false, "f-sre.yaml", "secret-sre: true")
	pub := agentFileConfigMap("f-pub", "file", "someone@x.io", nil, true, "f-pub.yaml", "secret-pub: true")
	foreign := agentFileConfigMap("f-ops", "file", "someone@x.io", []string{"ops"}, false, "f-ops.yaml", "secret-ops: true")
	wf := agentFileConfigMap("f-wf", "workflow-template", "someone@x.io", nil, true, "workflow.json", "{}")
	h := newMCPGraphsTestHandler(t, own, pub, foreign, wf)
	token := issueCIBotToken(t, h)

	w := httptest.NewRecorder()
	h.AgentListFiles(w, agentDiscoveryPost(AgentFilesListPath, token, `{"filePurpose":"file"}`))
	require.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
	var resp AgentListFilesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	ids := make(map[string]bool, len(resp.Files))
	for _, f := range resp.Files {
		ids[f.FileID] = true
	}
	assert.True(t, ids["f-sre"], "own-group file must be listed")
	assert.True(t, ids["f-pub"], "public file must be listed")
	assert.False(t, ids["f-ops"], "foreign-group file must be absent from the list")
	assert.False(t, ids["f-wf"], "workflow templates are not listed under the file purpose filter")
	assert.NotContains(t, w.Body.String(), "secret-", "list must never carry file bodies")
	assert.Equal(t, 2, resp.Total)

	// Empty list shape.
	h2 := newMCPGraphsTestHandler(t)
	token2 := issueCIBotToken(t, h2)
	w = httptest.NewRecorder()
	h2.AgentListFiles(w, agentDiscoveryPost(AgentFilesListPath, token2, `{}`))
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"files":[],"total":0,"page":1,"pageSize":100}`, w.Body.String())
}

// TestAgentFilesUploadValidation covers the file upload deny contract. Recorded
// actual operator behavior: a foreign-group assignment is rejected 400
// invalid_argument by ValidateUserFilePermissions (bad_request), not 403.
func TestAgentFilesUploadValidation(t *testing.T) {
	h := newMCPGraphsTestHandler(t)
	token := issueCIBotToken(t, h)

	cases := []struct {
		name string
		body string
		code AgentErrorCode
	}{
		{"plain text content is rejected", `{"fileName":"a.txt","content":"just a plain string","availableToAll":true}`, CodeInvalidArgument},
		{"primitive JSON is rejected", `{"fileName":"a.json","content":"123","availableToAll":true}`, CodeInvalidArgument},
		{"empty content is rejected", `{"fileName":"a.yaml","content":"","availableToAll":true}`, CodeInvalidArgument},
		{"invalid fileName is rejected", `{"fileName":"a/b","content":"a: 1","availableToAll":true}`, CodeInvalidArgument},
		{"workflow-template purpose is rejected", `{"fileName":"wf.json","content":"{}","filePurpose":"workflow-template","availableToAll":true}`, CodeInvalidArgument},
		{"unknown filePurpose is rejected", `{"fileName":"a.yaml","content":"a: 1","filePurpose":"bogus","availableToAll":true}`, CodeInvalidArgument},
		{"foreign group assignment is rejected", `{"fileName":"a.yaml","content":"a: 1","groups":["ops"]}`, CodeInvalidArgument},
		{"more than one group is rejected", `{"fileName":"a.yaml","content":"a: 1","groups":["sre","ops"]}`, CodeInvalidArgument},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.AgentUploadFile(w, agentDiscoveryPost(AgentFilesUploadPath, token, tc.body))
			assert.Equal(t, tc.code.HTTPStatus(), w.Code, "body: %s", w.Body.String())
			env := decodeAgentEnvelope(t, w)
			assert.Equal(t, tc.code, env.Error.Code)
		})
	}

	// Nothing was created by any denied write.
	w := httptest.NewRecorder()
	h.AgentListFiles(w, agentDiscoveryPost(AgentFilesListPath, token, `{}`))
	var resp AgentListFilesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 0, resp.Total, "denied uploads must create nothing")

	// Oversize content: the 1 MiB facade body budget renders too_large and
	// nothing is created.
	big := strings.Repeat("x", 1<<20+64)
	w = httptest.NewRecorder()
	h.AgentUploadFile(w, agentDiscoveryPost(AgentFilesUploadPath, token,
		`{"fileName":"big.yaml","content":"`+big+`","availableToAll":true}`))
	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	env := decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeTooLarge, env.Error.Code)

	// Duplicate logical name: second upload of the same fileName conflicts.
	ok1 := httptest.NewRecorder()
	h.AgentUploadFile(w, agentDiscoveryPost(AgentFilesUploadPath, token,
		`{"fileName":"dup.yaml","content":"a: 1","availableToAll":true}`))
	require.Equal(t, http.StatusOK, ok1.Code)
	w = httptest.NewRecorder()
	h.AgentUploadFile(w, agentDiscoveryPost(AgentFilesUploadPath, token,
		`{"fileName":"dup.yaml","content":"a: 2","availableToAll":true}`))
	assert.Equal(t, http.StatusConflict, w.Code)
	env = decodeAgentEnvelope(t, w)
	assert.Equal(t, CodeConflict, env.Error.Code)
}

// TestAgentFilesDelete covers the file delete deny contract: non-owner delete is a
// forbidden no-op, an in-use Krkn-AI config conflicts and stays intact, and a
// missing file is a plain not_found.
func TestAgentFilesDelete(t *testing.T) {
	t.Run("non-owner delete is forbidden and mutates nothing", func(t *testing.T) {
		foreignOwned := agentFileConfigMap("f-notmine", "file", "someone@x.io", []string{"sre"}, false, "f-notmine.yaml", "a: 1")
		h := newMCPGraphsTestHandler(t, foreignOwned)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentDeleteFile(w, agentDiscoveryPost(AgentFilesDeletePath, token, `{"fileId":"f-notmine"}`))
		assert.Equal(t, http.StatusForbidden, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeForbidden, env.Error.Code)

		ctx := context.Background()
		_, err := h.loadFileConfigMapByID(ctx, "f-notmine")
		require.NoError(t, err, "denied delete must leave the file intact")
	})

	t.Run("in-use krkn-ai config conflicts and stays intact", func(t *testing.T) {
		inUse := agentFileConfigMap("f-inuse", files.FilePurposeKrknAIConfig, "mcpclient:ci-bot", nil, false, files.KrknAIConfigFileName, "config: true")
		airun := &krknv1alpha1.KrknAIRun{
			ObjectMeta: metav1.ObjectMeta{Name: "ai-run", Namespace: "default"},
			Spec:       krknv1alpha1.KrknAIRunSpec{ConfigMapName: "file-f-inuse"},
			Status:     krknv1alpha1.KrknAIRunStatus{Phase: "Running"},
		}
		h := newMCPGraphsTestHandler(t, inUse, airun)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentDeleteFile(w, agentDiscoveryPost(AgentFilesDeletePath, token, `{"fileId":"f-inuse"}`))
		assert.Equal(t, http.StatusConflict, w.Code, "body: %s", w.Body.String())
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeConflict, env.Error.Code)

		_, err := h.loadFileConfigMapByID(context.Background(), "f-inuse")
		require.NoError(t, err, "in-use file must be left intact")
	})

	t.Run("missing file is not_found", func(t *testing.T) {
		h := newMCPGraphsTestHandler(t)
		token := issueCIBotToken(t, h)

		w := httptest.NewRecorder()
		h.AgentDeleteFile(w, agentDiscoveryPost(AgentFilesDeletePath, token, `{"fileId":"no-such-file"}`))
		assert.Equal(t, http.StatusNotFound, w.Code)
		env := decodeAgentEnvelope(t, w)
		assert.Equal(t, CodeNotFound, env.Error.Code)
	})
}
