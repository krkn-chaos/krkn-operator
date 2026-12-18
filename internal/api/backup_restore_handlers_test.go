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
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/krkn-chaos/krkn-operator/internal/kubeconfig"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krknctl/pkg/backup"
	"github.com/krkn-chaos/krknctl/pkg/backupstore"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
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
	defer handler.Shutdown()

	req := httptest.NewRequest("POST", BackupPath, nil)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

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

func TestPostBackupS3ReturnsPresignedDownloadJSON(t *testing.T) {
	dynamicClient := newTestDynamicClient()
	_, err := dynamicClient.Resource(schema.GroupVersionResource{
		Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknusers",
	}).Namespace("default").Create(context.Background(), &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "krkn.krkn-chaos.dev/v1alpha1",
		"kind":       "KrknUser",
		"metadata": map[string]interface{}{
			"name":      "backup-user",
			"namespace": "default",
		},
	}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("failed to create backup fixture: %v", err)
	}

	store := &recordingBackupStore{location: backupstore.Location{
		Key:         "krkn-operator/backups/backup.tar.gz",
		Reference:   "s3://backup-bucket/krkn-operator/backups/backup.tar.gz",
		DownloadURL: "https://s3.example.test/backup.tar.gz?signature=test",
	}}
	handler := newHandler(
		fake.NewClientBuilder().Build(),
		nil,
		"default",
		"",
		&auth.SecretManager{},
		KrknAIServiceConfig{},
		dynamicClient,
		store,
		nil,
	)
	defer handler.Shutdown()

	req := httptest.NewRequest(http.MethodPost, BackupPath, nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	req.Header.Set("X-Backup-Passphrase", base64.StdEncoding.EncodeToString([]byte("test-passphrase")))
	w := httptest.NewRecorder()

	handler.PostBackup(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("S3 backup status = %d, want %d: %s", w.Code, http.StatusOK, w.Body.String())
	}
	var response BackupDownloadResponse
	if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
		t.Fatalf("decode S3 backup response: %v", err)
	}
	if response.DownloadURL != store.location.DownloadURL {
		t.Errorf("download URL = %q, want %q", response.DownloadURL, store.location.DownloadURL)
	}
	if response.Filename == "" {
		t.Error("backup filename should not be empty")
	}
	if response.RemoteURL != store.location.Reference {
		t.Errorf("remote URL = %q, want %q", response.RemoteURL, store.location.Reference)
	}
	if len(store.uploaded) == 0 {
		t.Error("S3 store received an empty archive")
	}
}

func TestPostBackupFallsBackToLocalWhenS3UploadFails(t *testing.T) {
	dynamicClient := newTestDynamicClient()
	_, err := dynamicClient.Resource(schema.GroupVersionResource{
		Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknusers",
	}).Namespace("default").Create(context.Background(), &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "krkn.krkn-chaos.dev/v1alpha1",
		"kind":       "KrknUser",
		"metadata": map[string]interface{}{
			"name":      "backup-user",
			"namespace": "default",
		},
	}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("failed to create backup fixture: %v", err)
	}

	store := &recordingBackupStore{putErr: errors.New("S3 unavailable")}
	handler := newHandler(
		fake.NewClientBuilder().Build(),
		nil,
		"default",
		"",
		&auth.SecretManager{},
		KrknAIServiceConfig{},
		dynamicClient,
		store,
		nil,
	)
	defer handler.Shutdown()

	req := httptest.NewRequest(http.MethodPost, BackupPath, nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	req.Header.Set("X-Backup-Passphrase", base64.StdEncoding.EncodeToString([]byte("test-passphrase")))
	req.Header.Set(allowLocalFallbackHeader, "true")
	w := httptest.NewRecorder()

	handler.PostBackup(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("fallback backup status = %d, want %d: %s", w.Code, http.StatusOK, w.Body.String())
	}
	if got := w.Header().Get(backupStorageHeader); got != "local-fallback" {
		t.Errorf("storage header = %q, want local-fallback", got)
	}
	if got := w.Header().Get("Content-Disposition"); !strings.Contains(got, ".tar.gz.enc") {
		t.Errorf("content disposition = %q, want encrypted archive", got)
	}
	if w.Body.Len() == 0 {
		t.Error("local fallback returned an empty archive")
	}
}

func TestPostBackupCanBypassConfiguredRemoteStore(t *testing.T) {
	dynamicClient := newTestDynamicClient()
	_, err := dynamicClient.Resource(schema.GroupVersionResource{
		Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknusers",
	}).Namespace("default").Create(context.Background(), &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "krkn.krkn-chaos.dev/v1alpha1",
		"kind":       "KrknUser",
		"metadata": map[string]interface{}{
			"name":      "backup-user",
			"namespace": "default",
		},
	}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("failed to create backup fixture: %v", err)
	}

	store := &recordingBackupStore{putErr: errors.New("S3 unavailable")}
	handler := newHandler(
		fake.NewClientBuilder().Build(),
		nil,
		"default",
		"",
		&auth.SecretManager{},
		KrknAIServiceConfig{},
		dynamicClient,
		store,
		nil,
	)
	defer handler.Shutdown()

	req := httptest.NewRequest(http.MethodPost, BackupPath, nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	req.Header.Set("X-Backup-Passphrase", base64.StdEncoding.EncodeToString([]byte("test-passphrase")))
	req.Header.Set(preferLocalHeader, "true")
	w := httptest.NewRecorder()

	handler.PostBackup(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("local-only backup status = %d, want %d: %s", w.Code, http.StatusOK, w.Body.String())
	}
	if got := w.Header().Get(backupStorageHeader); got != "local" {
		t.Errorf("storage header = %q, want local", got)
	}
	if len(store.uploaded) != 0 {
		t.Error("configured remote store was used for a local-only backup")
	}
}

func TestPostBackupRejectsUnallowlistedRemoteUploadURL(t *testing.T) {
	t.Setenv(remoteUploadHostsEnv, "storage.example.test")
	handler := createTestHandler()
	defer handler.Shutdown()

	req := httptest.NewRequest(http.MethodPost, BackupPath, nil)
	req.Header.Set("X-Backup-Passphrase", base64.StdEncoding.EncodeToString([]byte("test-passphrase")))
	req.Header.Set(remoteUploadURLHeader, "https://other.example.test/backup.tar.gz")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{UserID: "admin", Role: "admin"}))
	w := httptest.NewRecorder()

	handler.PostBackup(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("PostBackup() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	var response ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if response.Error != "upload_url_not_allowed" {
		t.Errorf("error = %q, want upload_url_not_allowed", response.Error)
	}
}

func TestPostBackupRejectsUnsafeRemoteUploadURL(t *testing.T) {
	t.Setenv(remoteUploadHostsEnv, "storage.example.test")
	handler := createTestHandler()
	defer handler.Shutdown()

	req := httptest.NewRequest(http.MethodPost, BackupPath, nil)
	req.Header.Set("X-Backup-Passphrase", base64.StdEncoding.EncodeToString([]byte("test-passphrase")))
	req.Header.Set(remoteUploadURLHeader, "https://user:password@storage.example.test/backup.tar.gz")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{UserID: "admin", Role: "admin"}))
	w := httptest.NewRecorder()

	handler.PostBackup(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("PostBackup() status = %d, want %d", w.Code, http.StatusBadRequest)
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

	handler := newHandler(fake.NewClientBuilder().Build(), nil, namespace, "", &auth.SecretManager{}, KrknAIServiceConfig{}, dynamicClient, nil, nil)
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

func TestPostRestoreFromURLMethodNotAllowed(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest("GET", RestoreFromURLPath, nil)
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestoreFromURL(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected 405 Method Not Allowed, got %d", w.Code)
	}
}

func TestPostRestoreFromURLAdminOnly(t *testing.T) {
	handler := createTestHandler()

	body, _ := json.Marshal(RestoreFromURLRequest{URL: "https://example.com/backup.tar.gz"})
	req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "user1",
		Role:   "user",
	}))

	handler.PostRestoreFromURL(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected 403 Forbidden, got %d", w.Code)
	}
}

func TestPostRestoreFromURLRejectsHTTP(t *testing.T) {
	handler := createTestHandler()

	body, _ := json.Marshal(RestoreFromURLRequest{URL: "http://example.com/backup.tar.gz"})
	req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestoreFromURL(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 Bad Request for HTTP URL, got %d", w.Code)
	}
	var errResp ErrorResponse
	json.NewDecoder(w.Body).Decode(&errResp)
	if errResp.Message != "Only HTTPS URLs or S3 URIs are allowed" {
		t.Errorf("Expected HTTPS-only error, got: %s", errResp.Message)
	}
}

func TestPostRestoreFromURLDownloadsS3Object(t *testing.T) {
	t.Setenv(backupstore.BucketEnv, "backup-bucket")
	store := &recordingBackupStore{archive: []byte("not a valid archive")}
	handler := newHandler(
		fake.NewClientBuilder().Build(),
		nil,
		"default",
		"",
		&auth.SecretManager{},
		KrknAIServiceConfig{},
		newTestDynamicClient(),
		store,
		nil,
	)
	defer handler.Shutdown()

	body, _ := json.Marshal(RestoreFromURLRequest{URL: "s3://backup-bucket/krkn-operator/backups/backup.tar.gz"})
	req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	w := httptest.NewRecorder()

	handler.PostRestoreFromURL(w, req)

	if w.Code != http.StatusAccepted {
		t.Fatalf("Expected 202 Accepted for S3 restore, got %d: %s", w.Code, w.Body.String())
	}
	// Download is async — wait briefly for the goroutine to call Get()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if store.getRequestedKey() != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if key := store.getRequestedKey(); key != "krkn-operator/backups/backup.tar.gz" {
		t.Fatalf("S3 restore requested key %q", key)
	}
}

func TestPostRestoreFromURLRejectsUnconfiguredS3Bucket(t *testing.T) {
	t.Setenv(backupstore.BucketEnv, "configured-bucket")
	handler := createTestHandler()
	defer handler.Shutdown()

	body, _ := json.Marshal(RestoreFromURLRequest{URL: "s3://other-bucket/backup.tar.gz"})
	req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	w := httptest.NewRecorder()

	handler.PostRestoreFromURL(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("Expected 422 for unconfigured S3 restore, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPostRestoreFromURLRejectsInvalidURL(t *testing.T) {
	handler := createTestHandler()

	body, _ := json.Marshal(RestoreFromURLRequest{URL: "not-a-url"})
	req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestoreFromURL(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 Bad Request for invalid URL, got %d", w.Code)
	}
}

func TestPostRestoreFromURLRejectsEmptyBody(t *testing.T) {
	handler := createTestHandler()

	req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestoreFromURL(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 Bad Request for empty URL, got %d", w.Code)
	}
}

func TestPostRestoreFromURLRejectsWhenRestoreActive(t *testing.T) {
	handler := createTestHandler()
	handler.backupHandler.restoreSlots <- struct{}{}

	body, _ := json.Marshal(RestoreFromURLRequest{URL: "https://example.com/backup.tar.gz"})
	req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))

	handler.PostRestoreFromURL(w, req)

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("Expected 429 Too Many Requests, got %d", w.Code)
	}
}

func TestPostRestoreFromURLRejectsLoopback(t *testing.T) {
	handler := createTestHandler()
	defer handler.Shutdown()

	for _, addr := range []string{"https://127.0.0.1/backup.tar.gz", "https://localhost/backup.tar.gz", "https://[::1]/backup.tar.gz"} {
		body, _ := json.Marshal(RestoreFromURLRequest{URL: addr})
		req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
			UserID: "admin",
			Role:   "admin",
		}))
		w := httptest.NewRecorder()

		handler.PostRestoreFromURL(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected 400 for %q, got %d: %s", addr, w.Code, w.Body.String())
		}
	}
}

func TestPostRestoreFromURLRejectsPrivateIP(t *testing.T) {
	handler := createTestHandler()
	defer handler.Shutdown()

	for _, addr := range []string{"https://10.0.0.1/backup.tar.gz", "https://192.168.1.1/backup.tar.gz", "https://169.254.169.254/latest"} {
		body, _ := json.Marshal(RestoreFromURLRequest{URL: addr})
		req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
			UserID: "admin",
			Role:   "admin",
		}))
		w := httptest.NewRecorder()

		handler.PostRestoreFromURL(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected 400 for %q, got %d: %s", addr, w.Code, w.Body.String())
		}
	}
}

func TestPostRestoreFromURLRejectsEmbeddedCredentialsAndFragments(t *testing.T) {
	handler := createTestHandler()
	defer handler.Shutdown()

	for _, source := range []string{
		"https://user:password@example.com/backup.tar.gz",
		"https://example.com/backup.tar.gz#fragment",
	} {
		body, _ := json.Marshal(RestoreFromURLRequest{URL: source})
		req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
			UserID: "admin",
			Role:   "admin",
		}))
		w := httptest.NewRecorder()

		handler.PostRestoreFromURL(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for %q, got %d: %s", source, w.Code, w.Body.String())
		}
	}
}

func TestPostRestoreFromURLAcceptsPublicURL(t *testing.T) {
	handler := createTestHandler()
	defer handler.Shutdown()

	body, _ := json.Marshal(RestoreFromURLRequest{URL: "https://s3.amazonaws.com/bucket/backup.tar.gz"})
	req := httptest.NewRequest("POST", RestoreFromURLPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	w := httptest.NewRecorder()

	handler.PostRestoreFromURL(w, req)

	// 202 means it passed validation and started the async job
	// (the download will fail in the background since it's not a real URL)
	if w.Code != http.StatusAccepted {
		t.Errorf("Expected 202 for public URL, got %d: %s", w.Code, w.Body.String())
	}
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

func TestRestoreJobStatusIsSharedAcrossHandlers(t *testing.T) {
	dynamicClient := newTestDynamicClient()
	handlerA := newHandler(fake.NewClientBuilder().Build(), nil, "default", "", &auth.SecretManager{}, KrknAIServiceConfig{Enabled: true}, dynamicClient, nil, nil)
	handlerB := newHandler(fake.NewClientBuilder().Build(), nil, "default", "", &auth.SecretManager{}, KrknAIServiceConfig{Enabled: true}, dynamicClient, nil, nil)
	t.Cleanup(func() {
		handlerA.Shutdown()
		handlerB.Shutdown()
	})

	const jobID = "shared-restore-job"
	if err := handlerA.backupHandler.jobTracker.Start(jobID, "restore"); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	getStatus := func(handler *Handler) RestoreResponse {
		req := httptest.NewRequest("GET", RestorePath+"/"+jobID, nil)
		req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
			UserID: "admin",
			Role:   "admin",
		}))
		w := httptest.NewRecorder()
		handler.GetRestoreStatus(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("GetRestoreStatus() status = %d, body = %s", w.Code, w.Body.String())
		}
		var response RestoreResponse
		if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
			t.Fatalf("decode status response: %v", err)
		}
		return response
	}

	response := getStatus(handlerB)
	if response.Status != "in_progress" {
		t.Fatalf("shared status = %q, want in_progress", response.Status)
	}
	if err := handlerA.backupHandler.jobTracker.Complete(jobID); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	response = getStatus(handlerB)
	if response.Status != "completed" {
		t.Fatalf("updated shared status = %q, want completed", response.Status)
	}
}

func TestJobTrackerCompleteAndFailDoNotOverwriteInterrupted(t *testing.T) {
	dynamicClient := newTestDynamicClient()
	handler := newHandler(fake.NewClientBuilder().Build(), nil, "default", "", &auth.SecretManager{}, KrknAIServiceConfig{Enabled: true}, dynamicClient, nil, nil)
	t.Cleanup(handler.Shutdown)

	for _, tc := range []struct {
		name string
		call func(*JobTracker, string) error
	}{
		{
			name: "Complete",
			call: func(jt *JobTracker, id string) error { return jt.Complete(id) },
		},
		{
			name: "Fail",
			call: func(jt *JobTracker, id string) error { return jt.Fail(id, "worker error") },
		},
	} {
		t.Run("persistent/"+tc.name, func(t *testing.T) {
			jobID := "interrupted-" + strings.ToLower(tc.name)
			if err := handler.backupHandler.jobTracker.Start(jobID, "restore"); err != nil {
				t.Fatalf("Start() error = %v", err)
			}
			if err := handler.backupHandler.jobTracker.MarkInterrupted(context.Background(), jobID); err != nil {
				t.Fatalf("MarkInterrupted() error = %v", err)
			}
			if err := tc.call(handler.backupHandler.jobTracker, jobID); err != nil {
				t.Fatalf("%s() error = %v", tc.name, err)
			}
			persisted, ok, err := handler.backupHandler.jobTracker.GetPersistent(context.Background(), jobID)
			if err != nil || !ok {
				t.Fatalf("GetPersistent() ok=%v err=%v", ok, err)
			}
			if persisted.Status != "interrupted" {
				t.Fatalf("persisted Status = %q, want interrupted", persisted.Status)
			}
			local, ok := handler.backupHandler.jobTracker.Get(jobID)
			if !ok || local.Status != "interrupted" {
				t.Fatalf("local Status = %q ok=%v, want interrupted", local.Status, ok)
			}
		})

		t.Run("in-memory/"+tc.name, func(t *testing.T) {
			jt := NewJobTracker()
			const jobID = "in-memory-job"
			if err := jt.Start(jobID, "restore"); err != nil {
				t.Fatalf("Start() error = %v", err)
			}
			if err := jt.MarkInterrupted(context.Background(), jobID); err != nil {
				t.Fatalf("MarkInterrupted() error = %v", err)
			}
			if err := tc.call(jt, jobID); err != nil {
				t.Fatalf("%s() error = %v", tc.name, err)
			}
			local, ok := jt.Get(jobID)
			if !ok || local.Status != "interrupted" {
				t.Fatalf("local Status = %q ok=%v, want interrupted", local.Status, ok)
			}
		})
	}
}

func TestRestoreLeasePreventsConcurrentRestoresAcrossHandlers(t *testing.T) {
	dynamicClient := newTestDynamicClient()
	handlerA := newHandler(fake.NewClientBuilder().Build(), nil, "default", "", &auth.SecretManager{}, KrknAIServiceConfig{Enabled: true}, dynamicClient, nil, nil)
	handlerB := newHandler(fake.NewClientBuilder().Build(), nil, "default", "", &auth.SecretManager{}, KrknAIServiceConfig{Enabled: true}, dynamicClient, nil, nil)
	t.Cleanup(func() {
		handlerA.Shutdown()
		handlerB.Shutdown()
	})

	leaseA, _, err := handlerA.backupHandler.restoreCoordinator.Acquire(context.Background(), "restore-a")
	if err != nil {
		t.Fatalf("first Acquire() error = %v", err)
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := leaseA.Release(releaseCtx); err != nil {
			t.Errorf("first Release() error = %v", err)
		}
	}()

	if _, _, err := handlerB.backupHandler.restoreCoordinator.Acquire(context.Background(), "restore-b"); !errors.Is(err, errRestoreInProgress) {
		t.Fatalf("second Acquire() error = %v, want %v", err, errRestoreInProgress)
	}

	releaseCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	if err := leaseA.Release(releaseCtx); err != nil {
		cancel()
		t.Fatalf("Release() error = %v", err)
	}
	cancel()

	leaseB, _, err := handlerB.backupHandler.restoreCoordinator.Acquire(context.Background(), "restore-b")
	if err != nil {
		t.Fatalf("Acquire() after release error = %v", err)
	}
	releaseCtx, cancel = context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := leaseB.Release(releaseCtx); err != nil {
		t.Fatalf("second Release() error = %v", err)
	}
}

func TestRestoreLeaseTimestampsUseMicrosecondPrecision(t *testing.T) {
	acquiredAt := time.Date(2026, time.December, 16, 22, 14, 22, 575679466, time.UTC)
	lease := newRestoreLeaseObject("restore-id", "krkn-operator-system", acquiredAt)

	for _, field := range []string{"acquireTime", "renewTime"} {
		value, found, err := unstructured.NestedString(lease.Object, "spec", field)
		if err != nil || !found {
			t.Fatalf("Lease spec.%s missing: value=%q found=%t err=%v", field, value, found, err)
		}
		if value != "2026-12-16T22:14:22.575679Z" {
			t.Errorf("Lease spec.%s = %q, want microsecond precision", field, value)
		}
		if _, err := time.Parse(metav1.RFC3339Micro, value); err != nil {
			t.Errorf("Lease spec.%s is not a Kubernetes MicroTime: %v", field, err)
		}
	}

	renewedAt := time.Date(2026, time.December, 16, 22, 14, 23, 987654321, time.UTC)
	setLeaseRenewTime(lease, renewedAt)
	renewed, found, err := unstructured.NestedString(lease.Object, "spec", "renewTime")
	if err != nil || !found {
		t.Fatalf("renewTime missing after renewal: value=%q found=%t err=%v", renewed, found, err)
	}
	if renewed != "2026-12-16T22:14:23.987654Z" {
		t.Errorf("renewed Lease timestamp = %q, want microsecond precision", renewed)
	}
}

func newRestoreTestHandlerWithClock(dynamicClient *dynamicfake.FakeDynamicClient, nowFn func() time.Time) *Handler {
	handler := newHandler(fake.NewClientBuilder().Build(), nil, "default", "", &auth.SecretManager{}, KrknAIServiceConfig{Enabled: true}, dynamicClient, nil, nil)
	if nowFn != nil {
		handler.backupHandler.restoreCoordinator.now = nowFn
	}
	return handler
}

func fetchRestoreStatus(t *testing.T, handler *Handler, jobID string) RestoreResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, RestorePath+"/"+jobID, nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserClaimsKey, &auth.Claims{
		UserID: "admin",
		Role:   "admin",
	}))
	w := httptest.NewRecorder()
	handler.GetRestoreStatus(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GetRestoreStatus(%q) status = %d, body = %s", jobID, w.Code, w.Body.String())
	}
	var status RestoreResponse
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode GetRestoreStatus(%q) response: %v", jobID, err)
	}
	if status.JobID != jobID {
		t.Fatalf("GetRestoreStatus(%q) jobId = %q, want %q", jobID, status.JobID, jobID)
	}
	return status
}

type casHarness struct {
	client *dynamicfake.FakeDynamicClient
	mu     sync.Mutex
	rvSeq  int64
}

func (c *casHarness) nextRVLocked() string {
	c.rvSeq++
	return strconv.FormatInt(c.rvSeq, 10)
}

func (c *casHarness) updateTracked(t *testing.T, gvr schema.GroupVersionResource, name string, mutate func(*unstructured.Unstructured)) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	raw, err := c.client.Tracker().Get(gvr, "default", name)
	if err != nil {
		t.Fatalf("Tracker().Get(%s/%s) error = %v", gvr.Resource, name, err)
	}
	obj := raw.(*unstructured.Unstructured).DeepCopy()
	mutate(obj)
	obj.SetResourceVersion(c.nextRVLocked())
	if err := c.client.Tracker().Update(gvr, obj, "default"); err != nil {
		t.Fatalf("Tracker().Update(%s/%s) error = %v", gvr.Resource, name, err)
	}
}

func (c *casHarness) deleteTracked(t *testing.T, gvr schema.GroupVersionResource, name string) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.client.Tracker().Delete(gvr, "default", name); err != nil {
		t.Fatalf("Tracker().Delete(%s/%s) error = %v", gvr.Resource, name, err)
	}
}

func installResourceVersionCAS(dynamicClient *dynamicfake.FakeDynamicClient, beforeLeaseUpdate func(*casHarness)) *casHarness {
	h := &casHarness{client: dynamicClient}
	var hookOnce atomic.Bool

	dynamicClient.PrependReactor("create", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		createAction, ok := action.(k8stesting.CreateAction)
		if !ok {
			return false, nil, nil
		}
		obj, ok := createAction.GetObject().(*unstructured.Unstructured)
		if !ok {
			return false, nil, nil
		}
		h.mu.Lock()
		if obj.GetResourceVersion() == "" {
			obj.SetResourceVersion(h.nextRVLocked())
		}
		h.mu.Unlock()
		return false, nil, nil
	})

	dynamicClient.PrependReactor("update", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		updateAction, ok := action.(k8stesting.UpdateAction)
		if !ok {
			return false, nil, nil
		}
		obj, ok := updateAction.GetObject().(*unstructured.Unstructured)
		if !ok {
			return false, nil, nil
		}
		if beforeLeaseUpdate != nil && action.GetResource().Resource == "leases" && hookOnce.CompareAndSwap(false, true) {
			beforeLeaseUpdate(h)
		}

		h.mu.Lock()
		defer h.mu.Unlock()
		currentRaw, err := dynamicClient.Tracker().Get(action.GetResource(), action.GetNamespace(), obj.GetName())
		if err == nil {
			if currentObj, ok := currentRaw.(*unstructured.Unstructured); ok {
				currentRV := currentObj.GetResourceVersion()
				if currentRV != "" && obj.GetResourceVersion() != currentRV {
					return true, nil, apierrors.NewConflict(action.GetResource().GroupResource(), obj.GetName(), fmt.Errorf("resourceVersion mismatch: got %q, want %q", obj.GetResourceVersion(), currentRV))
				}
			}
		}
		obj.SetResourceVersion(h.nextRVLocked())
		return false, nil, nil
	})

	return h
}

func TestGetRestoreStatusMarksExpiredLeaseJobInterruptedWithoutSubsequentRestore(t *testing.T) {
	dynamicClient := newTestDynamicClient()
	installResourceVersionCAS(dynamicClient, nil)

	baseTime := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	currentTime := baseTime
	nowFn := func() time.Time { return currentTime }

	handlerA := newRestoreTestHandlerWithClock(dynamicClient, nowFn)
	handlerB := newRestoreTestHandlerWithClock(dynamicClient, nowFn)
	t.Cleanup(handlerA.Shutdown)
	t.Cleanup(handlerB.Shutdown)

	const abandonedJobID = "restore-abandoned-1"
	lease, _, err := handlerA.backupHandler.restoreCoordinator.Acquire(context.Background(), abandonedJobID)
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	// Cancel only the renew goroutine to simulate an operator replica crash leaving the Lease held.
	lease.cancel()
	<-lease.done

	if err := handlerA.backupHandler.jobTracker.Start(abandonedJobID, "restore"); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	leaseObj, err := dynamicClient.Resource(leaseResource).Namespace("default").Get(context.Background(), restoreLeaseName, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get(Lease) error = %v", err)
	}
	durSecs, _, _ := unstructured.NestedInt64(leaseObj.Object, "spec", "leaseDurationSeconds")
	if durSecs <= 0 {
		t.Fatalf("unexpected leaseDurationSeconds = %d", durSecs)
	}

	// Before expiry, polling status from another replica must leave the job in_progress.
	currentTime = baseTime.Add(5 * time.Second)
	statusBeforeExpiry := fetchRestoreStatus(t, handlerB, abandonedJobID)
	if statusBeforeExpiry.Status != "in_progress" {
		t.Fatalf("status before Lease expiry = %q, want %q", statusBeforeExpiry.Status, "in_progress")
	}

	// After Lease expiry (without any subsequent restore), polling must persist and return interrupted.
	currentTime = baseTime.Add(time.Duration(durSecs)*time.Second + time.Second)
	statusAfterExpiry := fetchRestoreStatus(t, handlerB, abandonedJobID)
	if statusAfterExpiry.Status != "interrupted" {
		t.Fatalf("status after Lease expiry = %q, want %q", statusAfterExpiry.Status, "interrupted")
	}
	if statusAfterExpiry.Message == "" {
		t.Fatalf("expected non-empty interruption message in restore status response")
	}

	persisted, ok, err := handlerB.backupHandler.jobTracker.GetPersistent(context.Background(), abandonedJobID)
	if err != nil || !ok {
		t.Fatalf("GetPersistent() ok=%v err=%v", ok, err)
	}
	if persisted.Status != "interrupted" {
		t.Fatalf("persisted status = %q, want %q", persisted.Status, "interrupted")
	}
	if persisted.CompletedAt == nil {
		t.Fatalf("expected persisted CompletedAt to be set on interrupted restore job")
	}

	fencedLease, err := dynamicClient.Resource(leaseResource).Namespace("default").Get(context.Background(), restoreLeaseName, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get(Lease after reconcile) error = %v", err)
	}
	holder, _, _ := unstructured.NestedString(fencedLease.Object, "spec", "holderIdentity")
	if holder != "" {
		t.Fatalf("expected expired Lease holderIdentity to be cleared, got %q", holder)
	}
}

func TestGetRestoreStatusMarksInterruptedWhenLeaseHeldByAnotherJob(t *testing.T) {
	dynamicClient := newTestDynamicClient()
	installResourceVersionCAS(dynamicClient, nil)

	baseTime := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	handler := newRestoreTestHandlerWithClock(dynamicClient, func() time.Time { return baseTime })
	t.Cleanup(handler.Shutdown)

	const abandonedJobID = "restore-old-job"
	const activeJobID = "restore-active-job"

	if err := handler.backupHandler.jobTracker.Start(abandonedJobID, "restore"); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	lease, _, err := handler.backupHandler.restoreCoordinator.Acquire(context.Background(), activeJobID)
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	t.Cleanup(func() { _ = lease.Release(context.Background()) })

	status := fetchRestoreStatus(t, handler, abandonedJobID)
	if status.Status != "interrupted" {
		t.Fatalf("status = %q, want %q", status.Status, "interrupted")
	}

	leaseObj, err := dynamicClient.Resource(leaseResource).Namespace("default").Get(context.Background(), restoreLeaseName, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get(Lease) error = %v", err)
	}
	holder, _, _ := unstructured.NestedString(leaseObj.Object, "spec", "holderIdentity")
	if holder != activeJobID {
		t.Fatalf("expected active Lease holder %q to be preserved, got %q", activeJobID, holder)
	}
}

func TestGetRestoreStatusMarksInterruptedWhenLeaseDeletedBeforeReconcile(t *testing.T) {
	dynamicClient := newTestDynamicClient()
	handler := newRestoreTestHandlerWithClock(dynamicClient, func() time.Time {
		return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	})
	t.Cleanup(handler.Shutdown)

	const jobID = "restore-deleted-lease-job"
	lease, _, err := handler.backupHandler.restoreCoordinator.Acquire(context.Background(), jobID)
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	lease.cancel()
	<-lease.done

	if err := handler.backupHandler.jobTracker.Start(jobID, "restore"); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := dynamicClient.Resource(leaseResource).Namespace("default").Delete(context.Background(), restoreLeaseName, metav1.DeleteOptions{}); err != nil {
		t.Fatalf("Delete(Lease) error = %v", err)
	}

	got := fetchRestoreStatus(t, handler, jobID)
	if got.Status != "interrupted" {
		t.Fatalf("GetRestoreStatus() = %q, want %q", got.Status, "interrupted")
	}
}

func TestGetRestoreStatusLeaseRaces(t *testing.T) {
	tests := []struct {
		name             string
		raceAction       func(t *testing.T, cas *casHarness, activeTime time.Time)
		wantStatus       string
		wantLeaseHolder  string
		wantLeaseMissing bool
	}{
		{
			name: "concurrent Lease renewal prevents false interruption",
			raceAction: func(t *testing.T, cas *casHarness, activeTime time.Time) {
				cas.updateTracked(t, leaseResource, restoreLeaseName, func(leaseObj *unstructured.Unstructured) {
					setLeaseRenewTime(leaseObj, activeTime)
				})
			},
			wantStatus:      "in_progress",
			wantLeaseHolder: "restore-race-job",
		},
		{
			name: "concurrent Complete and Release preserves completed status",
			raceAction: func(t *testing.T, cas *casHarness, activeTime time.Time) {
				cas.updateTracked(t, configMapResource, restoreJobConfigMapName("restore-race-job"), func(cmObj *unstructured.Unstructured) {
					job, err := decodeRestoreJob(cmObj)
					if err != nil {
						t.Fatalf("decodeRestoreJob() error = %v", err)
					}
					job.Status = "completed"
					job.CompletedAt = &activeTime
					data, err := json.Marshal(&job)
					if err != nil {
						t.Fatalf("json.Marshal() error = %v", err)
					}
					if err := unstructured.SetNestedField(cmObj.Object, map[string]interface{}{"status": string(data)}, "data"); err != nil {
						t.Fatalf("SetNestedField() error = %v", err)
					}
				})
				cas.updateTracked(t, leaseResource, restoreLeaseName, func(leaseObj *unstructured.Unstructured) {
					setLeaseHolder(leaseObj, "", activeTime)
				})
			},
			wantStatus:      "completed",
			wantLeaseHolder: "",
		},
		{
			name: "concurrent Lease takeover marks old job interrupted without clearing new holder",
			raceAction: func(t *testing.T, cas *casHarness, activeTime time.Time) {
				cas.updateTracked(t, leaseResource, restoreLeaseName, func(leaseObj *unstructured.Unstructured) {
					setLeaseHolder(leaseObj, "restore-new-job", activeTime)
				})
			},
			wantStatus:      "interrupted",
			wantLeaseHolder: "restore-new-job",
		},
		{
			name: "concurrent Lease deletion marks old job interrupted",
			raceAction: func(t *testing.T, cas *casHarness, activeTime time.Time) {
				cas.deleteTracked(t, leaseResource, restoreLeaseName)
			},
			wantStatus:       "interrupted",
			wantLeaseMissing: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dynamicClient := newTestDynamicClient()
			acquireTime := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
			currentTime := acquireTime

			installResourceVersionCAS(dynamicClient, func(cas *casHarness) {
				tc.raceAction(t, cas, currentTime)
			})

			handler := newRestoreTestHandlerWithClock(dynamicClient, func() time.Time { return currentTime })
			t.Cleanup(handler.Shutdown)

			const jobID = "restore-race-job"
			lease, _, err := handler.backupHandler.restoreCoordinator.Acquire(context.Background(), jobID)
			if err != nil {
				t.Fatalf("Acquire() error = %v", err)
			}
			lease.cancel()
			<-lease.done

			if err := handler.backupHandler.jobTracker.Start(jobID, "restore"); err != nil {
				t.Fatalf("Start() error = %v", err)
			}

			leaseObj, err := dynamicClient.Resource(leaseResource).Namespace("default").Get(context.Background(), restoreLeaseName, metav1.GetOptions{})
			if err != nil {
				t.Fatalf("Get(Lease) error = %v", err)
			}
			durSecs, _, _ := unstructured.NestedInt64(leaseObj.Object, "spec", "leaseDurationSeconds")
			currentTime = acquireTime.Add(time.Duration(durSecs)*time.Second + time.Second)

			got := fetchRestoreStatus(t, handler, jobID)
			if got.Status != tc.wantStatus {
				t.Fatalf("GetRestoreStatus() = %q, want %q", got.Status, tc.wantStatus)
			}

			updatedLease, err := dynamicClient.Resource(leaseResource).Namespace("default").Get(context.Background(), restoreLeaseName, metav1.GetOptions{})
			if tc.wantLeaseMissing {
				if !apierrors.IsNotFound(err) {
					t.Fatalf("expected Lease to stay deleted, got err=%v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Get(Lease after race) error = %v", err)
			}
			holder, _, _ := unstructured.NestedString(updatedLease.Object, "spec", "holderIdentity")
			if holder != tc.wantLeaseHolder {
				t.Fatalf("Lease holderIdentity = %q, want %q", holder, tc.wantLeaseHolder)
			}
		})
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
	return newHandler(fakeClient, nil, "default", "", &auth.SecretManager{}, KrknAIServiceConfig{Enabled: true}, dynamicClient, nil, nil)
}

func newTestDynamicClient() *dynamicfake.FakeDynamicClient {
	scheme := runtime.NewScheme()
	listKinds := map[schema.GroupVersionResource]string{
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krkncategories"}:              "KrknCategoryList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krkngraphruns"}:               "KrknGraphRunList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknscenarioruns"}:            "KrknScenarioRunList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknusers"}:                   "KrknUserList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknusergroups"}:              "KrknUserGroupList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknoperatortargets"}:         "KrknOperatorTargetList",
		{Group: "krkn.krkn-chaos.dev", Version: "v1alpha1", Resource: "krknoperatortargetproviders"}: "KrknOperatorTargetProviderList",
		{Group: "", Version: "v1", Resource: "secrets"}:                                              "SecretList",
		{Group: "", Version: "v1", Resource: "configmaps"}:                                           "ConfigMapList",
		{Group: "coordination.k8s.io", Version: "v1", Resource: "leases"}:                            "LeaseList",
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, listKinds)
}

type recordingBackupStore struct {
	mu           sync.Mutex
	location     backupstore.Location
	uploaded     []byte
	archive      []byte
	requestedKey string
	putErr       error
}

func (s *recordingBackupStore) Put(_ context.Context, _ string, source io.Reader, _ int64) (backupstore.Location, error) {
	if s.putErr != nil {
		return backupstore.Location{}, s.putErr
	}
	data, err := io.ReadAll(source)
	if err != nil {
		return backupstore.Location{}, err
	}
	s.uploaded = data
	return s.location, nil
}

func (s *recordingBackupStore) Get(_ context.Context, key string) (io.ReadCloser, int64, error) {
	s.mu.Lock()
	s.requestedKey = key
	s.mu.Unlock()
	return io.NopCloser(strings.NewReader(string(s.archive))), int64(len(s.archive)), nil
}

func (s *recordingBackupStore) getRequestedKey() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requestedKey
}
