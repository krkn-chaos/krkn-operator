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
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	operatorprovider "github.com/krkn-chaos/krkn-operator/pkg/provider"
	"github.com/krkn-chaos/krknctl/pkg/backup"
	"github.com/krkn-chaos/krknctl/pkg/backupstore"
	"k8s.io/client-go/dynamic"
)

const (
	maxTrackedJobs           = 1000
	maxActiveRestores        = 1
	maxUploadSize            = 128 << 20 // 128MiB, including multipart overhead
	backupCreateTimeout      = 5 * time.Minute
	allowUnencryptedHeader   = "X-Backup-Allow-Unencrypted"
	backupEncryptedHeader    = "X-Backup-Encrypted"
	preferLocalHeader        = "X-Backup-Prefer-Local"
	allowLocalFallbackHeader = "X-Backup-Allow-Local-Fallback"
	backupStorageHeader      = "X-Backup-Storage"
	remoteUploadURLHeader    = "X-Backup-Upload-URL"
	remoteUploadHostsEnv     = "KRKN_BACKUP_UPLOAD_ALLOWED_HOSTS"
	remoteRestoreHostsEnv    = "KRKN_BACKUP_RESTORE_ALLOWED_HOSTS"
)

// backupHandler owns the dependencies and lifecycle state for backup and
// restore endpoints. Keeping these fields here prevents backup-specific
// Kubernetes access from expanding the shared API Handler.
type backupHandler struct {
	dynamicClient       dynamic.Interface
	namespace           string
	backupStore         backupstore.Store // nil when S3 is disabled or misconfigured
	backupStoreErr      error             // non-nil when S3 config was present but invalid
	jobTracker          *JobTracker
	restoreCoordinator  *restoreCoordinator
	restoreSlots        chan struct{}
	baseCtx             context.Context
	baseCancel          context.CancelFunc
	allowedUploadHosts  map[string]struct{}
	allowedRestoreHosts map[string]struct{}
}

func newBackupHandler(namespace string, dynamicClient dynamic.Interface, store backupstore.Store, storeErr error) *backupHandler {
	baseCtx, baseCancel := context.WithCancel(context.Background())
	jobTracker := NewKubernetesJobTracker(dynamicClient, namespace)
	return &backupHandler{
		dynamicClient:       dynamicClient,
		namespace:           namespace,
		backupStore:         store,
		backupStoreErr:      storeErr,
		jobTracker:          jobTracker,
		restoreCoordinator:  newRestoreCoordinator(dynamicClient, namespace, jobTracker),
		restoreSlots:        make(chan struct{}, maxActiveRestores),
		baseCtx:             baseCtx,
		baseCancel:          baseCancel,
		allowedUploadHosts:  parseAllowedUploadHosts(os.Getenv(remoteUploadHostsEnv)),
		allowedRestoreHosts: parseAllowedUploadHosts(os.Getenv(remoteRestoreHostsEnv)),
	}
}

// Shutdown cancels any in-progress background restore jobs.
func (h *backupHandler) Shutdown() {
	h.baseCancel()
}

// PostBackup keeps the existing API Handler method while delegating backup
// work to the backup-specific handler.
func (h *Handler) PostBackup(w http.ResponseWriter, r *http.Request) {
	h.backupHandler.PostBackup(w, r)
}

// PostRestore keeps the existing API Handler method while delegating restore
// work to the backup-specific handler.
func (h *Handler) PostRestore(w http.ResponseWriter, r *http.Request) {
	h.backupHandler.PostRestore(w, r)
}

// PostRestoreFromURL keeps the existing API Handler method while delegating
// URL-based restore to the backup-specific handler.
func (h *Handler) PostRestoreFromURL(w http.ResponseWriter, r *http.Request) {
	h.backupHandler.PostRestoreFromURL(w, r)
}

// GetRestoreStatus keeps the existing API Handler method while delegating
// restore status queries to the backup-specific handler.
func (h *Handler) GetRestoreStatus(w http.ResponseWriter, r *http.Request) {
	h.backupHandler.GetRestoreStatus(w, r)
}

// GetBackupStorage reports whether remote backup storage is configured.
func (h *Handler) GetBackupStorage(w http.ResponseWriter, r *http.Request) {
	h.backupHandler.GetBackupStorage(w, r)
}

func (h *backupHandler) GetBackupStorage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	resp := map[string]interface{}{"configured": false}
	if h.backupStore != nil {
		resp["configured"] = true
		resp["type"] = "s3"
		if bucket := os.Getenv("KRKN_BACKUP_S3_BUCKET"); bucket != "" {
			resp["bucket"] = bucket
		}
		if region := os.Getenv("KRKN_BACKUP_S3_REGION"); region != "" {
			resp["region"] = region
		}
	} else if h.backupStoreErr != nil {
		resp["configured"] = false
		resp["error"] = "S3 storage is configured but invalid"
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		log.FromContext(r.Context()).Error(err, "Failed to encode backup storage response")
	}
}

// RestoreResponse represents a successful restore response.
type RestoreResponse struct {
	JobID     string    `json:"jobId"`
	Status    string    `json:"status"`
	StartedAt time.Time `json:"startedAt"`
	Message   string    `json:"message"`
}

// BackupDownloadResponse describes an externally stored backup archive.
// DownloadURL is a short-lived, presigned URL and must be treated as a
// bearer capability by clients. RemoteURL is a redacted stable reference;
// it is omitted when the archive is streamed directly.
type BackupDownloadResponse struct {
	DownloadURL string `json:"downloadUrl"`
	Filename    string `json:"filename"`
	RemoteURL   string `json:"remoteUrl,omitempty"`
	Storage     string `json:"storage,omitempty"`
}

// PostBackup handles POST /api/v1/backup endpoint.
// Creates a backup archive for download (admin-only). When S3 storage is
// configured, the response contains a short-lived presigned download URL;
// otherwise the archive is streamed directly in the response.
//
// @Summary Download operator configuration backup
// @Description Create and download an encrypted backup archive of all operator configuration (admin-only). Pass the Base64-encoded X-Backup-Passphrase header to encrypt it. Plaintext output requires X-Backup-Allow-Unencrypted: true. Set X-Backup-Prefer-Local: true to bypass configured remote storage for this request. Set X-Backup-Allow-Local-Fallback: true to stream the archive locally if a configured S3 upload fails. Set X-Backup-Upload-URL to an HTTPS endpoint explicitly allowed by KRKN_BACKUP_UPLOAD_ALLOWED_HOSTS to store the archive remotely; otherwise configured S3 storage is used, or the archive is streamed directly.
// @Tags backup
// @Produce application/octet-stream
// @Produce application/json
// @Param X-Backup-Passphrase header string false "Base64-encoded passphrase to encrypt the archive"
// @Param X-Backup-Allow-Unencrypted header bool false "Explicitly allow a plaintext archive"
// @Param X-Backup-Prefer-Local header bool false "Bypass configured remote backup storage"
// @Param X-Backup-Allow-Local-Fallback header bool false "Allow local download when configured S3 upload fails"
// @Param X-Backup-Upload-URL header string false "HTTPS destination for remote archive upload"
// @Header 200 {string} X-Backup-Encrypted "Whether the generated archive is encrypted"
// @Success 200 {object} BackupDownloadResponse "Remote storage reference, presigned download URL, or streamed archive"
// @Failure 400 {object} ErrorResponse "Passphrase required unless plaintext is explicitly allowed"
// @Failure 403 {object} ErrorResponse "Forbidden - admin access required"
// @Failure 405 {object} ErrorResponse "Method not allowed"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /backup [post]
func (h *backupHandler) PostBackup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx)

	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
			Error:   "method_not_allowed",
			Message: "Only POST is allowed",
		})
		return
	}

	if !auth.IsAdmin(ctx) {
		writeJSONError(w, http.StatusForbidden, ErrorResponse{
			Error:   "forbidden",
			Message: "Backup is admin-only. Please contact your administrator.",
		})
		return
	}
	if h.dynamicClient == nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Backup Kubernetes client is not configured",
		})
		return
	}

	passphrase, ok := parseBackupPassphrase(w, r.Header.Get("X-Backup-Passphrase"), "backup")
	if !ok {
		return
	}
	allowUnencrypted := strings.EqualFold(strings.TrimSpace(r.Header.Get(allowUnencryptedHeader)), "true")
	if passphrase == "" && !allowUnencrypted {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "passphrase_required",
			Message: "Backup encryption passphrase is required unless plaintext backup is explicitly allowed",
		})
		return
	}

	preferLocal := strings.EqualFold(strings.TrimSpace(r.Header.Get(preferLocalHeader)), "true")
	allowLocalFallback := strings.EqualFold(strings.TrimSpace(r.Header.Get(allowLocalFallbackHeader)), "true")
	store := h.backupStore
	if store == nil && h.backupStoreErr != nil && !preferLocal && !allowLocalFallback {
		writeJSONError(w, http.StatusServiceUnavailable, ErrorResponse{
			Error:   "s3_misconfigured",
			Message: "S3 backup storage is configured but invalid: " + h.backupStoreErr.Error(),
		})
		return
	}
	remoteUploadURL := strings.TrimSpace(r.Header.Get(remoteUploadURLHeader))
	if remoteUploadURL != "" {
		if preferLocal {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "conflicting_storage_options",
				Message: "Local-only backup cannot be combined with a remote upload URL",
			})
			return
		}
		parsed, err := url.Parse(remoteUploadURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "invalid_upload_url",
				Message: "Backup upload URL must be an HTTPS URL without embedded credentials or fragments",
			})
			return
		}
		if !isAllowedUploadHost(parsed, h.allowedUploadHosts) {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "upload_url_not_allowed",
				Message: "Backup upload URL host is not allowlisted by the operator",
			})
			return
		}
		store, err = backupstore.NewHTTPStore(remoteUploadURL)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "invalid_upload_url",
				Message: err.Error(),
			})
			return
		}
	}
	if preferLocal {
		store = nil
	}

	tempDir, err := os.MkdirTemp("", "krkn-backup-download-*")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to create temporary directory",
		})
		return
	}
	defer func() {
		if cleanupErr := os.RemoveAll(tempDir); cleanupErr != nil {
			logger.Error(cleanupErr, "Failed to remove temporary backup directory", "path", tempDir)
		}
	}()

	backupName := fmt.Sprintf("krkn-backup-%s", time.Now().Format("2006-01-02-150405.000000000"))

	config := backup.BackupConfig{
		Namespace:        h.namespace,
		OutputDir:        tempDir,
		BackupName:       backupName,
		Passphrase:       passphrase,
		AllowUnencrypted: allowUnencrypted,
	}

	logger.Info("Creating backup for download", "backupName", backupName)

	backupCtx, backupCancel := context.WithTimeout(ctx, backupCreateTimeout)
	defer backupCancel()
	result, err := backup.CreateBackupAndStore(backupCtx, h.dynamicClient, config, store)
	localFallback := false
	if err != nil {
		// CreateBackupAndStore preserves ArchivePath when archive creation
		// succeeds but remote persistence fails. Only use that path for the
		// configured S3 store; an explicitly supplied upload URL must fail
		// rather than silently changing its destination.
		if allowLocalFallback && !preferLocal && remoteUploadURL == "" && h.backupStore != nil && result.ArchivePath != "" {
			localFallback = true
			logger.Error(err, "Remote backup storage failed; falling back to local download", "backupName", backupName)
		} else {
			logger.Error(err, "Backup failed")
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Backup failed: " + err.Error(),
			})
			return
		}
	}

	if result.Location != nil && !localFallback {
		logger.Info("Backup uploaded to remote storage", "backupName", backupName, "key", result.Location.Key)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, BackupDownloadResponse{
			DownloadURL: result.Location.DownloadURL,
			Filename:    filepath.Base(result.ArchivePath),
			RemoteURL:   redactURL(result.Location.Reference),
			Storage:     "remote",
		})
		return
	}
	if localFallback {
		w.Header().Set(backupStorageHeader, "local-fallback")
	} else {
		w.Header().Set(backupStorageHeader, "local")
	}

	archiveFile, err := os.Open(result.ArchivePath) // #nosec G304 -- path from CreateBackupAndStore in operator-created temporary directory
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to read backup archive",
		})
		return
	}
	defer archiveFile.Close()

	fi, err := archiveFile.Stat()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to stat backup archive",
		})
		return
	}

	archiveFilename := filepath.Base(result.ArchivePath)
	encrypted := strings.HasSuffix(archiveFilename, ".tar.gz.enc")
	if !encrypted && !strings.HasSuffix(archiveFilename, ".tar.gz") {
		logger.Error(fmt.Errorf("unsupported archive format"), "Backup produced an unsupported archive filename", "archivePath", result.ArchivePath)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Backup produced an unsupported archive format",
		})
		return
	}
	w.Header().Set(backupEncryptedHeader, strconv.FormatBool(encrypted))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, archiveFilename))
	w.Header().Set("Content-Length", strconv.FormatInt(fi.Size(), 10))
	w.WriteHeader(http.StatusOK)

	written, err := io.Copy(w, archiveFile)
	if err != nil {
		logger.Error(err, "Download interrupted", "backupName", backupName, "bytesWritten", written, "totalSize", fi.Size())
		return
	}

	if written != fi.Size() {
		logger.Error(fmt.Errorf("incomplete transfer"), "Download incomplete", "backupName", backupName, "bytesWritten", written, "totalSize", fi.Size())
		return
	}

	logger.Info("Backup downloaded successfully", "backupName", backupName, "size", fi.Size())
}

// PostRestore handles POST /api/v1/restore endpoint.
// Accepts a backup archive upload and starts async restore (admin-only).
//
// @Summary Restore operator configuration from uploaded backup
// @Description Upload a backup archive and restore all operator configuration (admin-only). Restore runs asynchronously and rechecks restored target connectivity when complete. Encrypted archives require the Base64-encoded X-Backup-Passphrase header; plaintext archives require X-Backup-Allow-Unencrypted: true.
// @Tags backup
// @Accept multipart/form-data
// @Produce json
// @Param backup formData file true "Backup archive (tar.gz or tar.gz.enc)"
// @Param X-Backup-Passphrase header string false "Base64-encoded passphrase to decrypt an encrypted archive"
// @Param X-Backup-Allow-Unencrypted header bool false "Explicitly allow a plaintext archive"
// @Success 202 {object} RestoreResponse "Restore started"
// @Failure 400 {object} ErrorResponse "Invalid request or missing file"
// @Failure 403 {object} ErrorResponse "Forbidden - admin access required"
// @Failure 405 {object} ErrorResponse "Method not allowed"
// @Failure 413 {object} ErrorResponse "Request entity too large"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /restore [post]
func (h *backupHandler) PostRestore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx)

	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
			Error:   "method_not_allowed",
			Message: "Only POST is allowed",
		})
		return
	}

	if !auth.IsAdmin(ctx) {
		writeJSONError(w, http.StatusForbidden, ErrorResponse{
			Error:   "forbidden",
			Message: "Restore is admin-only. Please contact your administrator.",
		})
		return
	}
	if h.dynamicClient == nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Restore Kubernetes client is not configured",
		})
		return
	}

	select {
	case h.restoreSlots <- struct{}{}:
		// Reserve the restore slot before parsing or storing the upload so that
		// concurrent requests cannot consume unbounded temporary disk space.
	default:
		writeJSONError(w, http.StatusTooManyRequests, ErrorResponse{
			Error:   "restore_in_progress",
			Message: "Another restore is already in progress. Try again later.",
		})
		return
	}

	slotTransferred := false
	defer func() {
		if !slotTransferred {
			<-h.restoreSlots
		}
	}()

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)

	cleanupMultipartForm := func() {
		if r.MultipartForm != nil {
			if cleanupErr := r.MultipartForm.RemoveAll(); cleanupErr != nil {
				logger.Error(cleanupErr, "Failed to remove multipart upload files")
			}
		}
	}
	defer cleanupMultipartForm()

	// The request body is capped by http.MaxBytesReader above.
	if err := r.ParseMultipartForm(32 << 20); err != nil { // #nosec G120 -- request body is limited to maxUploadSize
		status := http.StatusBadRequest
		errorCode := "bad_request"
		message := "Failed to parse upload: " + err.Error()
		if isRequestBodyTooLarge(err) {
			status = http.StatusRequestEntityTooLarge
			errorCode = "request_entity_too_large"
			message = "Request body too large"
		}
		writeJSONError(w, status, ErrorResponse{
			Error:   errorCode,
			Message: message,
		})
		return
	}
	file, header, err := r.FormFile("backup")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Missing required file field 'backup'",
		})
		return
	}
	defer file.Close()

	lowerName := strings.ToLower(header.Filename)
	if !strings.HasSuffix(lowerName, ".tar.gz") && !strings.HasSuffix(lowerName, ".tar.gz.enc") {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Backup file must be a .tar.gz or .tar.gz.enc archive",
		})
		return
	}

	tempFile, err := os.CreateTemp("", "krkn-restore-*.tar.gz")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to create temporary file",
		})
		return
	}
	tempPath := tempFile.Name()
	removeTempFile := func() {
		if removeErr := os.Remove(tempPath); removeErr != nil && !os.IsNotExist(removeErr) {
			logger.Error(removeErr, "Failed to remove temporary restore file", "path", tempPath)
		}
	}

	if _, err := io.Copy(tempFile, file); err != nil {
		if closeErr := tempFile.Close(); closeErr != nil {
			logger.Error(closeErr, "Failed to close temporary restore file", "path", tempFile.Name())
		}
		removeTempFile()
		status := http.StatusInternalServerError
		errorCode := "internal_error"
		message := "Failed to save uploaded file"
		if isRequestBodyTooLarge(err) {
			status = http.StatusRequestEntityTooLarge
			errorCode = "request_entity_too_large"
			message = "Request body too large"
		}
		writeJSONError(w, status, ErrorResponse{
			Error:   errorCode,
			Message: message,
		})
		return
	}
	if err := tempFile.Close(); err != nil {
		removeTempFile()

		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to finalize uploaded file",
		})
		return
	}

	passphrase, ok := parseBackupPassphrase(w, r.Header.Get("X-Backup-Passphrase"), "restore")
	if !ok {
		removeTempFile()
		return
	}
	allowUnencrypted := strings.EqualFold(strings.TrimSpace(r.Header.Get(allowUnencryptedHeader)), "true")
	if encErr := validateRestoreEncryption(tempPath, passphrase, allowUnencrypted); encErr != nil {
		removeTempFile()
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   encErr.errorCode,
			Message: encErr.message,
		})
		return
	}

	jobID := uuid.New().String()

	logger.Info("Restore requested", "jobID", jobID, "filename", header.Filename, "encrypted", backup.IsEncryptedArchive(tempPath))

	resp, err := h.startRestore(jobID, tempPath, passphrase, allowUnencrypted)
	if err != nil {
		removeTempFile()
		if errors.Is(err, errRestoreInProgress) {
			writeJSONError(w, http.StatusTooManyRequests, ErrorResponse{
				Error:   "restore_in_progress",
				Message: "Another restore is already in progress. Try again later.",
			})
		} else {
			writeJSONError(w, http.StatusServiceUnavailable, ErrorResponse{
				Error:   "service_unavailable",
				Message: err.Error(),
			})
		}
		return
	}
	slotTransferred = true

	writeJSON(w, http.StatusAccepted, resp)
}

func isRequestBodyTooLarge(err error) bool {
	var maxBytesErr *http.MaxBytesError
	return errors.Is(err, multipart.ErrMessageTooLarge) || errors.As(err, &maxBytesErr)
}

// startRestore registers a restore job and launches the async restore
// goroutine. The caller must have already acquired a restore slot; ownership
// of the slot and tempPath cleanup are transferred to the goroutine on
// success. Returns the HTTP response payload or an error if the job tracker
// is at capacity.
func (h *backupHandler) startRestore(jobID, tempPath, passphrase string, allowUnencrypted bool) (RestoreResponse, error) {
	lease, jobCtx, err := h.restoreCoordinator.Acquire(h.baseCtx, jobID)
	if err != nil {
		return RestoreResponse{}, err
	}
	if err := h.jobTracker.StartWithLease(jobID, "restore"); err != nil {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(h.baseCtx), restoreContextTimeout)
		defer cancel()
		_ = lease.Release(releaseCtx)
		return RestoreResponse{}, err
	}

	go func() {
		jobLogger := log.FromContext(jobCtx)
		defer func() { <-h.restoreSlots }()
		defer func() {
			releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(jobCtx), restoreContextTimeout)
			defer cancel()
			if err := lease.Release(releaseCtx); err != nil {
				jobLogger.Error(err, "Failed to release restore Lease", "jobID", jobID)
			}
		}()
		defer func() {
			if removeErr := os.Remove(tempPath); removeErr != nil && !os.IsNotExist(removeErr) {
				jobLogger.Error(removeErr, "Failed to remove temporary restore file", "path", tempPath, "jobID", jobID)
			}
		}()
		jobLogger.Info("Starting restore", "jobID", jobID)

		restoreConfig := backup.RestoreConfig{
			Namespace:        h.namespace,
			BackupPath:       tempPath,
			Passphrase:       passphrase,
			AllowUnencrypted: allowUnencrypted,
			LegacyProviderConfigHandler: func(ctx context.Context, configs []backup.LegacyProviderConfig) error {
				return operatorprovider.RestoreLegacyProviderConfigs(ctx, h.dynamicClient, h.namespace, configs)
			},
			RefreshTargetReadiness: true,
			WarningHandler: func(message string) {
				jobLogger.Info("Restore warning", "jobID", jobID, "message", message)
			},
		}

		if err := backup.RestoreBackup(jobCtx, h.dynamicClient, restoreConfig); err != nil {
			jobLogger.Error(err, "Restore failed", "jobID", jobID)
			if jobCtx.Err() != nil {
				statusCtx, statusCancel := context.WithTimeout(context.WithoutCancel(jobCtx), restoreContextTimeout)
				statusErr := h.jobTracker.MarkInterrupted(statusCtx, jobID)
				statusCancel()
				if statusErr != nil {
					jobLogger.Error(statusErr, "Failed to persist interrupted restore", "jobID", jobID)
				}
			} else if statusErr := h.jobTracker.Fail(jobID, err.Error()); statusErr != nil {
				jobLogger.Error(statusErr, "Failed to persist restore failure", "jobID", jobID)
			}
			return
		}
		if jobCtx.Err() != nil {
			statusCtx, statusCancel := context.WithTimeout(context.WithoutCancel(jobCtx), restoreContextTimeout)
			statusErr := h.jobTracker.MarkInterrupted(statusCtx, jobID)
			statusCancel()
			if statusErr != nil {
				jobLogger.Error(statusErr, "Failed to persist interrupted restore", "jobID", jobID)
			}
			return
		}
		jobLogger.Info("Restore completed successfully", "jobID", jobID)
		if statusErr := h.jobTracker.Complete(jobID); statusErr != nil {
			jobLogger.Error(statusErr, "Failed to persist restore completion", "jobID", jobID)
		}
	}()

	return RestoreResponse{
		JobID:     jobID,
		Status:    "in_progress",
		StartedAt: time.Now(),
		Message:   "Restore started. Check the restore status, then refresh the page if the restored settings are not visible.",
	}, nil
}

// RestoreFromURLRequest is the JSON request body for POST /api/v1/restore/url.
type RestoreFromURLRequest struct {
	URL string `json:"url"`
}

// redactURL strips query parameters from a URL for safe logging.
// Presigned S3 URLs carry credentials in query params (X-Amz-Signature, etc.)
// that must not appear in logs.
func redactURL(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "<invalid-url>"
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

func parseAllowedUploadHosts(raw string) map[string]struct{} {
	allowed := make(map[string]struct{})
	for _, value := range strings.Split(raw, ",") {
		host := strings.ToLower(strings.TrimSpace(value))
		if host != "" {
			allowed[host] = struct{}{}
		}
	}
	return allowed
}

func isAllowedUploadHost(parsed *url.URL, allowed map[string]struct{}) bool {
	if parsed == nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Host, "."))
	_, ok := allowed[host]
	return ok
}

// PostRestoreFromURL handles POST /api/v1/restore/url endpoint.
// Accepts a remote backup URL or S3 URI and starts async download + restore (admin-only).
//
// @Summary Restore from a remote backup URL or S3 object
// @Description Accept a remote HTTPS backup URL or S3 URI and start an async download and restore of operator configuration (admin-only). Embedded URL credentials and fragments are rejected. The download runs asynchronously as part of the restore job. S3 objects must use the configured backup bucket. Pass the X-Backup-Passphrase header (Base64-encoded) to decrypt encrypted archives.
// @Tags backup
// @Accept json
// @Produce json
// @Param body body RestoreFromURLRequest true "Remote backup URL or S3 object"
// @Param X-Backup-Passphrase header string false "Base64-encoded passphrase to decrypt an encrypted archive"
// @Param X-Backup-Allow-Unencrypted header bool false "Explicitly allow a plaintext archive"
// @Success 202 {object} RestoreResponse "Restore started"
// @Failure 400 {object} ErrorResponse "Invalid request or URL"
// @Failure 403 {object} ErrorResponse "Forbidden - admin access required"
// @Failure 405 {object} ErrorResponse "Method not allowed"
// @Failure 429 {object} ErrorResponse "Another restore in progress"
// @Failure 422 {object} ErrorResponse "S3 restore is not configured or unavailable"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /restore/url [post]
func (h *backupHandler) PostRestoreFromURL(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx)

	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
			Error:   "method_not_allowed",
			Message: "Only POST is allowed",
		})
		return
	}

	if !auth.IsAdmin(ctx) {
		writeJSONError(w, http.StatusForbidden, ErrorResponse{
			Error:   "forbidden",
			Message: "Restore is admin-only. Please contact your administrator.",
		})
		return
	}
	if h.dynamicClient == nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Restore Kubernetes client is not configured",
		})
		return
	}

	var reqBody RestoreFromURLRequest
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid JSON body",
		})
		return
	}

	remoteSource := strings.TrimSpace(reqBody.URL)
	if remoteSource == "" {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "A backup URL or S3 URI is required",
		})
		return
	}

	var (
		sourceDescription string
		downloadArchive   func(ctx context.Context) (string, func(), error)
	)
	if strings.HasPrefix(strings.ToLower(remoteSource), "s3://") {
		object, err := backupstore.ParseS3URI(remoteSource)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: "Invalid S3 backup URI",
			})
			return
		}
		configuredBucket := strings.TrimSpace(os.Getenv(backupstore.BucketEnv))
		if h.backupStore == nil || configuredBucket == "" {
			msg := "S3 restore is not configured"
			if h.backupStoreErr != nil {
				msg = "S3 backup storage is configured but invalid: " + h.backupStoreErr.Error()
			}
			writeJSONError(w, http.StatusUnprocessableEntity, ErrorResponse{
				Error:   "s3_restore_unavailable",
				Message: msg,
			})
			return
		}
		if object.Bucket != configuredBucket {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: "S3 backup URI must use the configured backup bucket",
			})
			return
		}
		reader, ok := h.backupStore.(backupstore.Reader)
		if !ok {
			writeJSONError(w, http.StatusUnprocessableEntity, ErrorResponse{
				Error:   "s3_restore_unavailable",
				Message: "Configured backup store does not support restore downloads",
			})
			return
		}
		sourceDescription = "s3://" + object.Bucket + "/" + object.Key
		downloadArchive = func(dlCtx context.Context) (string, func(), error) {
			return backup.DownloadArchiveFromStore(dlCtx, reader, object.Key, backup.DefaultMaxDownloadSize, backup.DefaultDownloadTimeout)
		}
	} else {
		parsed, err := url.Parse(remoteSource)
		if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: "Remote restore URL must be an HTTPS URL without embedded credentials or fragments",
			})
			return
		}
		if parsed.Scheme != "https" {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: "Only HTTPS URLs or S3 URIs are allowed",
			})
			return
		}
		hostname := parsed.Hostname()
		if ip := net.ParseIP(hostname); ip != nil {
			if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				writeJSONError(w, http.StatusBadRequest, ErrorResponse{
					Error:   "bad_request",
					Message: "Restore URLs must not target loopback, private, or link-local addresses",
				})
				return
			}
		}
		if hostname == "localhost" {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: "Restore URLs must not target localhost",
			})
			return
		}
		if len(h.allowedRestoreHosts) > 0 && !isAllowedUploadHost(parsed, h.allowedRestoreHosts) {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "restore_url_not_allowed",
				Message: "Restore URL host is not allowlisted by the operator",
			})
			return
		}
		sourceDescription = redactURL(remoteSource)
		downloadArchive = func(dlCtx context.Context) (string, func(), error) {
			return backup.DownloadArchive(dlCtx, remoteSource, backup.DefaultMaxDownloadSize, backup.DefaultDownloadTimeout)
		}
	}

	passphrase, ok := parseBackupPassphrase(w, r.Header.Get("X-Backup-Passphrase"), "restore")
	if !ok {
		return
	}
	allowUnencrypted := strings.EqualFold(strings.TrimSpace(r.Header.Get(allowUnencryptedHeader)), "true")

	select {
	case h.restoreSlots <- struct{}{}:
	default:
		writeJSONError(w, http.StatusTooManyRequests, ErrorResponse{
			Error:   "restore_in_progress",
			Message: "Another restore is already in progress. Try again later.",
		})
		return
	}

	jobID := uuid.New().String()
	lease, jobCtx, err := h.restoreCoordinator.Acquire(h.baseCtx, jobID)
	if err != nil {
		<-h.restoreSlots
		if errors.Is(err, errRestoreInProgress) {
			writeJSONError(w, http.StatusTooManyRequests, ErrorResponse{
				Error:   "restore_in_progress",
				Message: "Another restore is already in progress. Try again later.",
			})
		} else {
			writeJSONError(w, http.StatusServiceUnavailable, ErrorResponse{
				Error:   "service_unavailable",
				Message: err.Error(),
			})
		}
		return
	}
	if err := h.jobTracker.StartWithLease(jobID, "restore"); err != nil {
		<-h.restoreSlots
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(h.baseCtx), restoreContextTimeout)
		defer cancel()
		_ = lease.Release(releaseCtx)
		writeJSONError(w, http.StatusServiceUnavailable, ErrorResponse{
			Error:   "service_unavailable",
			Message: err.Error(),
		})
		return
	}

	logger.Info("Remote restore accepted", "jobID", jobID, "source", sourceDescription)

	go func() {
		jobLogger := log.FromContext(jobCtx)
		defer func() { <-h.restoreSlots }()
		defer func() {
			releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(jobCtx), restoreContextTimeout)
			defer cancel()
			if err := lease.Release(releaseCtx); err != nil {
				jobLogger.Error(err, "Failed to release restore Lease", "jobID", jobID)
			}
		}()

		jobLogger.Info("Downloading backup archive", "jobID", jobID, "source", sourceDescription)

		tempPath, cleanup, dlErr := downloadArchive(jobCtx)
		if dlErr != nil {
			jobLogger.Error(dlErr, "Failed to download backup archive", "jobID", jobID, "source", sourceDescription)
			if jobCtx.Err() != nil {
				statusCtx, statusCancel := context.WithTimeout(context.WithoutCancel(jobCtx), restoreContextTimeout)
				statusErr := h.jobTracker.MarkInterrupted(statusCtx, jobID)
				statusCancel()
				if statusErr != nil {
					jobLogger.Error(statusErr, "Failed to persist interrupted restore", "jobID", jobID)
				}
			} else if statusErr := h.jobTracker.Fail(jobID, "Failed to download backup archive"); statusErr != nil {
				jobLogger.Error(statusErr, "Failed to persist restore failure", "jobID", jobID)
			}
			return
		}
		defer func() {
			if cleanup != nil {
				cleanup()
			}
		}()

		jobLogger.Info("Download complete, starting restore", "jobID", jobID)
		if encErr := validateRestoreEncryption(tempPath, passphrase, allowUnencrypted); encErr != nil {
			if jobCtx.Err() != nil {
				statusCtx, statusCancel := context.WithTimeout(context.WithoutCancel(jobCtx), restoreContextTimeout)
				statusErr := h.jobTracker.MarkInterrupted(statusCtx, jobID)
				statusCancel()
				if statusErr != nil {
					jobLogger.Error(statusErr, "Failed to persist interrupted restore", "jobID", jobID)
				}
			} else if statusErr := h.jobTracker.Fail(jobID, encErr.message); statusErr != nil {
				jobLogger.Error(statusErr, "Failed to persist restore failure", "jobID", jobID)
			}
			return
		}

		restoreConfig := backup.RestoreConfig{
			Namespace:        h.namespace,
			BackupPath:       tempPath,
			Passphrase:       passphrase,
			AllowUnencrypted: allowUnencrypted,
			LegacyProviderConfigHandler: func(ctx context.Context, configs []backup.LegacyProviderConfig) error {
				return operatorprovider.RestoreLegacyProviderConfigs(ctx, h.dynamicClient, h.namespace, configs)
			},
			RefreshTargetReadiness: true,
			WarningHandler: func(message string) {
				jobLogger.Info("Restore warning", "jobID", jobID, "message", message)
			},
		}

		if err := backup.RestoreBackup(jobCtx, h.dynamicClient, restoreConfig); err != nil {
			jobLogger.Error(err, "Restore failed", "jobID", jobID)
			if jobCtx.Err() != nil {
				statusCtx, statusCancel := context.WithTimeout(context.WithoutCancel(jobCtx), restoreContextTimeout)
				statusErr := h.jobTracker.MarkInterrupted(statusCtx, jobID)
				statusCancel()
				if statusErr != nil {
					jobLogger.Error(statusErr, "Failed to persist interrupted restore", "jobID", jobID)
				}
			} else if statusErr := h.jobTracker.Fail(jobID, err.Error()); statusErr != nil {
				jobLogger.Error(statusErr, "Failed to persist restore failure", "jobID", jobID)
			}
			return
		}
		if jobCtx.Err() != nil {
			statusCtx, statusCancel := context.WithTimeout(context.WithoutCancel(jobCtx), restoreContextTimeout)
			statusErr := h.jobTracker.MarkInterrupted(statusCtx, jobID)
			statusCancel()
			if statusErr != nil {
				jobLogger.Error(statusErr, "Failed to persist interrupted restore", "jobID", jobID)
			}
			return
		}
		jobLogger.Info("Restore completed successfully", "jobID", jobID)
		if statusErr := h.jobTracker.Complete(jobID); statusErr != nil {
			jobLogger.Error(statusErr, "Failed to persist restore completion", "jobID", jobID)
		}
	}()

	writeJSON(w, http.StatusAccepted, RestoreResponse{
		JobID:     jobID,
		Status:    "in_progress",
		StartedAt: time.Now(),
		Message:   "Restore started. Download and restore run in the background. Check the restore status, then refresh the page if the restored settings are not visible.",
	})
}

// parseBackupPassphrase decodes and validates the shared passphrase header for
// both backup and restore requests. It writes the same client-facing errors as
// the original handlers and returns ok=false after writing an error response.
func parseBackupPassphrase(w http.ResponseWriter, encoded, operation string) (passphrase string, ok bool) {
	passphrase = encoded
	if passphrase != "" {
		decoded, err := base64.StdEncoding.DecodeString(passphrase)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "invalid_passphrase",
				Message: "X-Backup-Passphrase header must be Base64-encoded",
			})
			return "", false
		}
		passphrase = strings.TrimSpace(string(decoded))
	}
	if passphrase != "" {
		if err := backup.ValidatePassphrase(passphrase); err != nil {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "invalid_passphrase",
				Message: fmt.Sprintf("Invalid %s passphrase: %v", operation, err),
			})
			return "", false
		}
	}
	return passphrase, true
}

type restoreEncryptionError struct {
	errorCode string
	message   string
}

func validateRestoreEncryption(archivePath, passphrase string, allowUnencrypted bool) *restoreEncryptionError {
	encrypted := backup.IsEncryptedArchive(archivePath)
	hasPassphrase := passphrase != ""
	if encrypted && !hasPassphrase {
		return &restoreEncryptionError{"passphrase_required", "Encrypted backup requires X-Backup-Passphrase"}
	}
	if !encrypted && !allowUnencrypted {
		return &restoreEncryptionError{"unencrypted_not_allowed", "Unencrypted restore is disabled unless explicitly allowed"}
	}
	if !encrypted && hasPassphrase {
		return &restoreEncryptionError{"invalid_passphrase", "Passphrase supplied for an unencrypted archive"}
	}
	return nil
}

// GetRestoreStatus handles GET /api/v1/restore/{jobID} endpoint.
// Returns the status of a restore job (admin-only).
//
// @Summary Get restore job status
// @Description Get the status of a restore operation by job ID (admin-only)
// @Tags backup
// @Produce json
// @Param jobID path string true "Restore job ID"
// @Success 200 {object} RestoreResponse "Restore status"
// @Failure 401 {object} ErrorResponse "Unauthorized"
// @Failure 403 {object} ErrorResponse "Forbidden - admin access required"
// @Failure 404 {object} ErrorResponse "Job not found"
// @Security BearerAuth
// @Router /restore/{jobID} [get]
func (h *backupHandler) GetRestoreStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
			Error:   "method_not_allowed",
			Message: "Only GET is allowed",
		})
		return
	}

	if !auth.IsAdmin(ctx) {
		writeJSONError(w, http.StatusForbidden, ErrorResponse{
			Error:   "forbidden",
			Message: "Restore status query is admin-only.",
		})
		return
	}

	jobID, err := extractPathSuffix(r.URL.Path, RestorePath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "jobID " + err.Error(),
		})
		return
	}

	job, ok, err := h.jobTracker.GetPersistent(ctx, jobID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to retrieve restore job status",
		})
		return
	}
	if !ok || job.Type != "restore" {
		writeJSONError(w, http.StatusNotFound, ErrorResponse{
			Error:   "not_found",
			Message: fmt.Sprintf("No restore job found with ID: %s", jobID),
		})
		return
	}

	if h.restoreCoordinator != nil {
		reconciledJob, err := h.restoreCoordinator.ReconcileStatus(ctx, job)
		if err != nil {
			log.FromContext(ctx).Error(err, "Failed to reconcile restore job status", "jobID", job.ID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to retrieve restore job status",
			})
			return
		}
		job = reconciledJob
	}

	response := RestoreResponse{
		JobID:     job.ID,
		Status:    job.Status,
		StartedAt: job.StartedAt,
		Message:   job.Error,
	}

	writeJSON(w, http.StatusOK, response)
}
