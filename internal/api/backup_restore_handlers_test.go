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
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/krkn-chaos/krkn-operator/internal/kubeconfig"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krknctl/pkg/backup"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestPostBackupMethodNotAllowed(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest("GET", BackupPath, nil)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostBackup(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected 405 Method Not Allowed, got %d", w.Code)
	}
}

func TestPostBackupAdminOnly(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest("POST", BackupPath, nil)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "user1",
		Role:   "user",
	}))

	handler.PostBackup(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected 403 Forbidden, got %d", w.Code)
	}

	var errResp ErrorResponse
	json.NewDecoder(w.Body).Decode(&errResp)
	if errResp.Error != "forbidden" {
		t.Errorf("Expected 'forbidden' error, got %s", errResp.Error)
	}
}

func TestPostBackupReturnsErrorOnEmptyCluster(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest("POST", BackupPath, nil)
	req.Header.Set("X-Backup-Allow-Unencrypted", "true")
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostBackup(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("Expected 500 Internal Server Error on empty cluster, got %d", w.Code)
	}
}

func TestPostBackupRequiresPassphraseByDefault(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest(http.MethodPost, BackupPath, nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	w := httptest.NewRecorder()

	handler.PostBackup(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("PostBackup() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	var errResp ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&errResp); err != nil {
		t.Fatalf("Failed to decode error response: %v", err)
	}
	if errResp.Error != "passphrase_required" {
		t.Fatalf("error code = %q, want passphrase_required", errResp.Error)
	}
}

func TestPostBackupDeclaresGeneratedArchiveFormat(t *testing.T) {
	tests := []struct {
		name          string
		passphrase    string
		allowPlain    bool
		wantEncrypted string
		wantSuffix    string
	}{
		{
			name:          "encrypted",
			passphrase:    "valid backup passphrase",
			wantEncrypted: "true",
			wantSuffix:    ".tar.gz.enc\"",
		},
		{
			name:          "explicit plaintext",
			allowPlain:    true,
			wantEncrypted: "false",
			wantSuffix:    ".tar.gz\"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := createTestHandler()
			defer handler.Shutdown()
			listKinds := make(map[schema.GroupVersionResource]string)
			for _, spec := range backup.AllResourceSpecs() {
				listKinds[spec.GVR] = spec.GVR.Resource + "List"
			}
			handler.backupHandler.dynamicClient = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
				runtime.NewScheme(),
				listKinds,
				newTargetStatusObject("backup-target", "backup-secret", true),
			)

			req := httptest.NewRequest(http.MethodPost, BackupPath, nil)
			if tt.passphrase != "" {
				req.Header.Set("X-Backup-Passphrase", base64.StdEncoding.EncodeToString([]byte(tt.passphrase)))
			}
			if tt.allowPlain {
				req.Header.Set("X-Backup-Allow-Unencrypted", "true")
			}
			req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
				UserID: "admin",
				Role:   "admin",
			}))
			w := httptest.NewRecorder()

			handler.PostBackup(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("PostBackup() status = %d, want %d: %s", w.Code, http.StatusOK, w.Body.String())
			}
			if got := w.Header().Get(backupEncryptedHeader); got != tt.wantEncrypted {
				t.Fatalf("%s = %q, want %q", backupEncryptedHeader, got, tt.wantEncrypted)
			}
			if got := w.Header().Get("Content-Disposition"); !strings.HasSuffix(got, tt.wantSuffix) {
				t.Fatalf("Content-Disposition = %q, want suffix %q", got, tt.wantSuffix)
			}
		})
	}
}

func TestPostRestoreMethodNotAllowed(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest("GET", RestorePath, nil)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestore(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected 405 Method Not Allowed, got %d", w.Code)
	}
}

func TestPostRestoreAdminOnly(t *testing.T) {
	handler := createTestHandler()

	body, contentType := createMultipartBody(t, "backup", "test.tar.gz", []byte("fake"))
	req := httptest.NewRequest("POST", RestorePath, body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "user1",
		Role:   "user",
	}))

	handler.PostRestore(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected 403 Forbidden, got %d", w.Code)
	}

	var errResp ErrorResponse
	json.NewDecoder(w.Body).Decode(&errResp)
	if errResp.Error != "forbidden" {
		t.Errorf("Expected 'forbidden' error, got %s", errResp.Error)
	}
}

func TestPostRestoreNoFile(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest("POST", RestorePath, bytes.NewReader([]byte("not multipart")))
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestore(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 Bad Request for non-multipart body, got %d", w.Code)
	}
}

func TestIsRequestBodyTooLarge(t *testing.T) {
	wrapped := fmt.Errorf("multipart parse failed: %w", &http.MaxBytesError{Limit: maxUploadSize})
	if !isRequestBodyTooLarge(wrapped) {
		t.Fatal("expected wrapped MaxBytesError to be recognized")
	}
	if !isRequestBodyTooLarge(fmt.Errorf("multipart parse failed: %w", multipart.ErrMessageTooLarge)) {
		t.Fatal("expected ErrMessageTooLarge to be recognized")
	}
	if isRequestBodyTooLarge(fmt.Errorf("unrelated parse error")) {
		t.Fatal("did not expect unrelated error to be recognized as a size error")
	}
}

func TestPostRestoreMissingFileField(t *testing.T) {
	handler := createTestHandler()

	body, contentType := createMultipartBody(t, "wrong_field", "test.tar.gz", []byte("fake"))
	req := httptest.NewRequest("POST", RestorePath, body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestore(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 Bad Request for wrong field name, got %d", w.Code)
	}

	var errResp ErrorResponse
	json.NewDecoder(w.Body).Decode(&errResp)
	if errResp.Message != "Missing required file field 'backup'" {
		t.Errorf("Expected missing field error, got: %s", errResp.Message)
	}
}

func TestPostRestoreInvalidExtension(t *testing.T) {
	handler := createTestHandler()

	body, contentType := createMultipartBody(t, "backup", "test.zip", []byte("fake"))
	req := httptest.NewRequest("POST", RestorePath, body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestore(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 Bad Request for non-.tar.gz file, got %d", w.Code)
	}

	var errResp ErrorResponse
	json.NewDecoder(w.Body).Decode(&errResp)
	if errResp.Message != "Backup file must be a .tar.gz or .tar.gz.enc archive" {
		t.Errorf("Expected extension validation error, got: %s", errResp.Message)
	}
}

func TestPostRestoreInvalidPassphraseRemovesTemporaryFile(t *testing.T) {
	handler := createTestHandler()
	defer handler.Shutdown()

	before, err := filepath.Glob(filepath.Join(os.TempDir(), "krkn-restore-*.tar.gz"))
	if err != nil {
		t.Fatalf("Glob() error = %v", err)
	}
	beforeSet := make(map[string]struct{}, len(before))
	for _, path := range before {
		beforeSet[path] = struct{}{}
	}

	body, contentType := createMultipartBody(t, "backup", "test.tar.gz", []byte("fake archive"))
	req := httptest.NewRequest(http.MethodPost, RestorePath, body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Backup-Passphrase", "not-base64!")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	w := httptest.NewRecorder()

	handler.PostRestore(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("Expected 400 Bad Request, got %d", w.Code)
	}
	var errResp ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&errResp); err != nil {
		t.Fatalf("Failed to decode error response: %v", err)
	}
	if errResp.Error != "invalid_passphrase" {
		t.Fatalf("Expected invalid_passphrase error, got %q", errResp.Error)
	}

	after, err := filepath.Glob(filepath.Join(os.TempDir(), "krkn-restore-*.tar.gz"))
	if err != nil {
		t.Fatalf("Glob() error = %v", err)
	}
	for _, path := range after {
		if _, existed := beforeSet[path]; !existed {
			t.Errorf("temporary restore file was not removed: %s", path)
		}
	}
}

func TestPostRestoreRejectsWhenAnotherRestoreIsActive(t *testing.T) {
	handler := createTestHandler()
	handler.backupHandler.restoreSlots <- struct{}{}

	body, contentType := createMultipartBody(t, "backup", "test.tar.gz", []byte("fake"))
	req := httptest.NewRequest("POST", RestorePath, body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestore(w, req)

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("Expected 429 Too Many Requests, got %d", w.Code)
	}

	var errResp ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&errResp); err != nil {
		t.Fatalf("Failed to decode error response: %v", err)
	}
	if errResp.Error != "restore_in_progress" {
		t.Errorf("Expected restore_in_progress error, got %q", errResp.Error)
	}
}

func TestPostRestoreReleasesSlotOnInvalidRequest(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest("POST", RestorePath, bytes.NewReader([]byte("not multipart")))
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestore(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("Expected 400 Bad Request, got %d", w.Code)
	}
	select {
	case handler.backupHandler.restoreSlots <- struct{}{}:
		<-handler.backupHandler.restoreSlots
	default:
		t.Fatal("restore slot was not released after request failure")
	}
}

func TestPostRestoreAcceptsUpload(t *testing.T) {
	handler := createTestHandler()

	body, contentType := createMultipartBody(t, "backup", "my-backup.tar.gz", []byte("fake archive content"))
	req := httptest.NewRequest("POST", RestorePath, body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Backup-Allow-Unencrypted", "true")
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestore(w, req)

	if w.Code != http.StatusAccepted {
		t.Errorf("Expected 202 Accepted, got %d", w.Code)
	}

	var resp RestoreResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.Status != "in_progress" {
		t.Errorf("Expected status 'in_progress', got %s", resp.Status)
	}
	if resp.JobID == "" {
		t.Error("Expected non-empty jobID")
	}
	if resp.Message == "" {
		t.Error("Expected non-empty message")
	}
}

func TestPostRestoreRejectsUnencryptedByDefault(t *testing.T) {
	handler := createTestHandler()
	defer handler.Shutdown()

	body, contentType := createMultipartBody(t, "backup", "my-backup.tar.gz", []byte("fake archive content"))
	req := httptest.NewRequest(http.MethodPost, RestorePath, body)
	req.Header.Set("Content-Type", contentType)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	w := httptest.NewRecorder()

	handler.PostRestore(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("PostRestore() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	var errResp ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&errResp); err != nil {
		t.Fatalf("Failed to decode error response: %v", err)
	}
	if errResp.Error != "unencrypted_not_allowed" {
		t.Fatalf("error code = %q, want unencrypted_not_allowed", errResp.Error)
	}
}

func TestPostRestoreRefreshesRestoredTargetStatus(t *testing.T) {
	dynamicClient := newTestDynamicClient()
	const namespace = "default"
	const targetName = "target-one"
	const secretName = "target-secret"

	kubeconfigBase64, err := kubeconfig.GenerateFromToken(targetName, "http://127.0.0.1:1", "", "token", true)
	if err != nil {
		t.Fatalf("GenerateFromToken() error = %v", err)
	}
	secretData, err := kubeconfig.MarshalSecretData(kubeconfigBase64)
	if err != nil {
		t.Fatalf("MarshalSecretData() error = %v", err)
	}
	secret := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata": map[string]interface{}{
			"name":      secretName,
			"namespace": namespace,
			"labels": map[string]interface{}{
				"krkn-target-uuid": targetName,
			},
		},
		"data": map[string]interface{}{
			"kubeconfig": base64.StdEncoding.EncodeToString(secretData),
		},
	}}
	_, err = dynamicClient.Resource(secretResource).Namespace(namespace).Create(context.Background(), secret, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Create(secret) error = %v", err)
	}
	_, err = dynamicClient.Resource(krknOperatorTargetResource).Namespace(namespace).Create(context.Background(), newTargetStatusObject(targetName, secretName, true), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Create(target) error = %v", err)
	}

	archivePath, err := backup.CreateBackup(context.Background(), dynamicClient, backup.BackupConfig{
		Namespace:  namespace,
		OutputDir:  t.TempDir(),
		BackupName: "restore-target-status",
		Passphrase: "test-passphrase",
	})
	if err != nil {
		t.Fatalf("CreateBackup() error = %v", err)
	}
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	handler := NewHandler(fake.NewClientBuilder().Build(), nil, namespace, "", &auth.SecretManager{}, KrknAIServiceConfig{}, dynamicClient)
	defer handler.Shutdown()
	body, contentType := createMultipartBody(t, "backup", "restore-target-status.tar.gz.enc", archive)
	req := httptest.NewRequest(http.MethodPost, RestorePath, body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Backup-Passphrase", base64.StdEncoding.EncodeToString([]byte("test-passphrase")))
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	w := httptest.NewRecorder()
	handler.PostRestore(w, req)

	if w.Code != http.StatusAccepted {
		t.Fatalf("PostRestore() status = %d, want %d: %s", w.Code, http.StatusAccepted, w.Body.String())
	}
	var response RestoreResponse
	if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
		t.Fatalf("Decode(response) error = %v", err)
	}

	var job JobStatus
	deadline := time.Now().Add(10 * time.Second)
	for {
		var ok bool
		job, ok = handler.backupHandler.jobTracker.Get(response.JobID)
		if !ok {
			t.Fatalf("restore job %q was not tracked", response.JobID)
		}
		if job.Status != "in_progress" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("restore job did not finish: %+v", job)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if job.Status != "completed" {
		t.Fatalf("restore job status = %q, want completed; error = %q", job.Status, job.Error)
	}

	assertTargetStatus(t, dynamicClient, targetName, false)
}

func TestGetRestoreStatusUnknownJob(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest("GET", RestorePath+"/nonexistent-id", nil)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.GetRestoreStatus(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404 Not Found for unknown restore job, got %d", w.Code)
	}
}

func TestGetRestoreStatusTrackedJob(t *testing.T) {
	handler := createTestHandler()

	handler.backupHandler.jobTracker.Start("restore-job-1", "restore")

	req := httptest.NewRequest("GET", RestorePath+"/restore-job-1", nil)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.GetRestoreStatus(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 OK for tracked restore job, got %d", w.Code)
	}

	var resp RestoreResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if resp.JobID != "restore-job-1" {
		t.Errorf("Expected jobID 'restore-job-1', got %s", resp.JobID)
	}
	if resp.Status != "in_progress" {
		t.Errorf("Expected status 'in_progress', got %s", resp.Status)
	}
}

func TestGetRestoreStatusAdminOnly(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest("GET", RestorePath+"/some-id", nil)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "user1",
		Role:   "user",
	}))

	handler.GetRestoreStatus(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected 403 Forbidden for non-admin, got %d", w.Code)
	}
}

func TestJobTrackerLifecycle(t *testing.T) {
	jt := NewJobTracker()

	_, ok := jt.Get("nonexistent")
	if ok {
		t.Error("Expected Get to return false for unknown job")
	}

	jt.Start("job-1", "restore")
	job, ok := jt.Get("job-1")
	if !ok {
		t.Fatal("Expected Get to find job-1")
	}
	if job.Status != "in_progress" {
		t.Errorf("Expected status 'in_progress', got %s", job.Status)
	}
	if job.Type != "restore" {
		t.Errorf("Expected type 'restore', got %s", job.Type)
	}
	if job.CompletedAt != nil {
		t.Error("Expected nil CompletedAt for in-progress job")
	}

	jt.Complete("job-1")
	job, _ = jt.Get("job-1")
	if job.Status != "completed" {
		t.Errorf("Expected status 'completed', got %s", job.Status)
	}
	if job.CompletedAt == nil {
		t.Error("Expected non-nil CompletedAt for completed job")
	}
}

func TestJobTrackerFail(t *testing.T) {
	jt := NewJobTracker()

	jt.Start("job-2", "restore")
	jt.Fail("job-2", "disk full")

	job, ok := jt.Get("job-2")
	if !ok {
		t.Fatal("Expected Get to find job-2")
	}
	if job.Status != "failed" {
		t.Errorf("Expected status 'failed', got %s", job.Status)
	}
	if job.Error != "disk full" {
		t.Errorf("Expected error 'disk full', got %s", job.Error)
	}
	if job.CompletedAt == nil {
		t.Error("Expected non-nil CompletedAt for failed job")
	}
}

func TestJobTrackerGetReturnsCopy(t *testing.T) {
	jt := NewJobTracker()
	jt.Start("job-3", "restore")

	job1, _ := jt.Get("job-3")
	job1.Status = "tampered"

	job2, _ := jt.Get("job-3")
	if job2.Status != "in_progress" {
		t.Errorf("Mutating returned value should not affect tracker, got status %s", job2.Status)
	}
}

func TestJobTrackerEviction(t *testing.T) {
	jt := NewJobTracker()

	for i := 0; i < maxTrackedJobs+5; i++ {
		id := fmt.Sprintf("job-%d", i)
		jt.Start(id, "restore")
		jt.Complete(id)
	}

	jt.Start("new-job", "restore")

	if len(jt.jobs) > maxTrackedJobs {
		t.Errorf("Expected at most %d jobs after eviction, got %d", maxTrackedJobs, len(jt.jobs))
	}

	_, ok := jt.Get("new-job")
	if !ok {
		t.Error("Newly added job should not be evicted")
	}
}

func TestHandlerShutdownCancelsContext(t *testing.T) {
	handler := createTestHandler()

	ctx := handler.backupHandler.baseCtx
	select {
	case <-ctx.Done():
		t.Fatal("Context should not be cancelled before Shutdown")
	default:
	}

	handler.Shutdown()

	select {
	case <-ctx.Done():
		// expected
	default:
		t.Fatal("Context should be cancelled after Shutdown")
	}
}

func createMultipartBody(t *testing.T, fieldName, filename string, content []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile(fieldName, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, writer.FormDataContentType()
}

// createTestHandler creates a handler with a fake K8s client for testing.
func createTestHandler() *Handler {
	fakeClient := fake.NewClientBuilder().Build()
	dynamicClient := newTestDynamicClient()
	return NewHandler(fakeClient, nil, "default", "", &auth.SecretManager{}, KrknAIServiceConfig{Enabled: true}, dynamicClient)
}

func newTestDynamicClient() *dynamicfake.FakeDynamicClient {
	scheme := runtime.NewScheme()
	listKinds := map[schema.GroupVersionResource]string{
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknusers"}:                   "KrknUserList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknusergroups"}:              "KrknUserGroupList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krkncategories"}:              "KrknCategoryList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknoperatortargets"}:         "KrknOperatorTargetList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknscenarioruns"}:            "KrknScenarioRunList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krkngraphruns"}:               "KrknGraphRunList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknoperatortargetproviders"}: "KrknOperatorTargetProviderList",
		{Group: "", Version: "v1", Resource: "secrets"}:                                              "SecretList",
		{Group: "", Version: "v1", Resource: "configmaps"}:                                           "ConfigMapList",
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, listKinds)
}
