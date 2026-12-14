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
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/files"
	"github.com/krkn-chaos/krkn-operator/pkg/groupauth"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// CreateFile handles POST /api/v1/files
// @Summary Create file
// @Description Create a new file ConfigMap. Users can create files for their own groups or public files. Admins can create files for any group. Cannot create workflow-template files (use POST /api/v1/workflows instead). Optional `categories` associate the file with existing categories the caller can see.
// @Tags files
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param file body files.CreateFileRequest true "File data"
// @Success 201 {object} files.CreateFileResponse "File created"
// @Failure 400 {object} ErrorResponse "Invalid request or validation error"
// @Failure 401 {object} ErrorResponse "Unauthorized"
// @Failure 409 {object} ErrorResponse "File name already exists"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Router /files [post]
func (h *Handler) CreateFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx).WithName("create-file")

	// Parse request body
	var req files.CreateFileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid request body: " + err.Error(),
		})
		return
	}

	// Get current user info
	claims := auth.GetClaimsFromContext(ctx)
	if claims == nil {
		writeJSONError(w, http.StatusUnauthorized, ErrorResponse{
			Error:   "unauthorized",
			Message: "Authentication required",
		})
		return
	}
	isAdmin := auth.IsAdmin(ctx)

	// Validate request
	if err := validateCreateFileRequest(ctx, h.client, &req, h.namespace, isAdmin, claims.UserID); err != nil {
		logger.Info("File validation failed",
			"fileName", req.FileName,
			"groups", req.Groups,
			"availableToAll", req.AvailableToAll,
			"error", err.Error())
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: err.Error(),
		})
		return
	}

	if err := files.ValidateFileType(req.FileType); err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: err.Error(),
		})
		return
	}

	// Default filePurpose to "file" if not specified
	if req.FilePurpose == "" {
		req.FilePurpose = files.FilePurposeFile
	}

	// Validate filePurpose - only workflow API can create workflow-template files
	if req.FilePurpose == files.FilePurposeWorkflow {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Use POST /api/v1/workflows to create workflow templates",
		})
		return
	}

	// Validate filePurpose is a known value
	if !files.IsValidFilePurpose(req.FilePurpose) {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: fmt.Sprintf("Invalid filePurpose '%s'. Valid values: %s", req.FilePurpose, strings.Join(files.ValidFilePurposes(), ", ")),
		})
		return
	}

	// For non-workflow files, store fileName as the logical name in the same annotation
	if req.FilePurpose != files.FilePurposeWorkflow {
		req.WorkflowName = req.FileName
	}

	// Generate unique file ID (UUID)
	fileID := uuid.New().String()
	logicalName := deriveLogicalName(req.FileName, req.WorkflowName)

	// Build labels up front so category visibility is validated before the
	// logical name is reserved; a rejected category must not leave a dangling
	// reservation behind.
	labels := files.BuildFileLabelsWithType(fileID, req.FileType, req.Groups, req.AvailableToAll, req.FilePurpose, logicalName)
	if !h.addRequestedCategoryLabels(w, r, req.Categories, labels) {
		return
	}

	// Atomically reserve the logical name (prevents concurrent duplicates)
	if err := h.reserveLogicalName(ctx, logicalName, fileID); err != nil {
		if apierrors.IsAlreadyExists(err) {
			writeJSONError(w, http.StatusConflict, ErrorResponse{
				Error:   "conflict",
				Message: fmt.Sprintf("A file with name '%s' already exists", logicalName),
			})
			return
		}
		logger.Error(err, "Failed to reserve logical name", "logicalName", logicalName)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to validate file name uniqueness",
		})
		return
	}

	// Get current user for audit trail
	createdBy := claims.UserID

	// Build annotations
	annotations := files.BuildFileAnnotations(
		req.Description,
		createdBy,
		req.WorkflowName,
	)

	configMapName := fmt.Sprintf("file-%s", fileID)
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:        configMapName,
			Namespace:   h.namespace,
			Labels:      labels,
			Annotations: annotations,
		},
		Data: map[string]string{
			req.FileName: req.Content,
		},
	}

	if err := h.client.Create(ctx, configMap); err != nil {
		logger.Error(err, "Failed to create file ConfigMap", "fileID", fileID)
		// Rollback reservation
		if releaseErr := h.releaseLogicalName(ctx, logicalName); releaseErr != nil {
			logger.Error(releaseErr, "Failed to release reservation after file creation failure", "logicalName", logicalName)
		}
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to create file",
		})
		return
	}

	logger.Info("Created file", "fileID", fileID, "fileName", req.FileName, "createdBy", createdBy)

	writeJSON(w, http.StatusCreated, files.CreateFileResponse{
		Message: "File created successfully",
		FileID:  fileID,
	})
}

// ListFiles handles GET /api/v1/files
// Lists all files (admin only)
// @Summary List files (admin only)
// @Description Get list of all file ConfigMaps (admin only). Supports filtering by filePurpose query parameter.
// @Tags files
// @Produce json
// @Security BearerAuth
// @Param filePurpose query string false "Filter by file purpose (file, workflow-template, resiliency-score)"
// @Success 200 {object} files.ListFilesResponse "List of files"
// @Failure 401 {object} ErrorResponse "Unauthorized"
// @Failure 403 {object} ErrorResponse "Forbidden (admin only)"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Router /files [get]
func (h *Handler) ListFiles(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx).WithName("list-files")

	// Check admin privileges
	if !auth.IsAdmin(ctx) {
		writeJSONError(w, http.StatusForbidden, ErrorResponse{
			Error:   "forbidden",
			Message: "This operation requires admin privileges",
		})
		return
	}

	// Build label filters
	matchingLabels := map[string]string{
		files.AppNameLabel:      files.AppName,
		files.AppComponentLabel: files.ComponentFile,
	}

	// Add optional filePurpose filter from query parameter
	filePurpose := r.URL.Query().Get("filePurpose")
	if filePurpose != "" {
		matchingLabels[files.FilePurposeLabel] = filePurpose
	}

	// List all file ConfigMaps
	var configMapList corev1.ConfigMapList
	err := h.client.List(ctx, &configMapList,
		client.InNamespace(h.namespace),
		client.MatchingLabels(matchingLabels),
	)
	if err != nil {
		logger.Error(err, "Failed to list file ConfigMaps")
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to list files",
		})
		return
	}

	// Category names are filtered to what the caller can see so a private
	// category assigned to an accessible file is not disclosed.
	visibleCategories := h.visibleCategoryNamesForFileResponse(ctx)

	// Convert to response format
	fileList := make([]files.FileResponse, len(configMapList.Items))
	for i, cm := range configMapList.Items {
		fileList[i] = buildFileResponse(&cm)
		fileList[i].Categories = filterVisibleCategories(fileList[i].Categories, visibleCategories)
	}

	logger.Info("Listed files", "total", len(fileList))

	writeJSON(w, http.StatusOK, files.ListFilesResponse{
		Files: fileList,
		Total: len(fileList),
	})
}

// GetFile handles GET /api/v1/files/{fileId}
// Gets a single file by UUID (authenticated users with access)
func (h *Handler) GetFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx).WithName("get-file")

	// Extract file ID from path
	fileID, err := extractPathSuffix(r.URL.Path, FilesPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid file ID in path",
		})
		return
	}

	// Load ConfigMap by file ID
	configMap, err := h.loadFileConfigMapByID(ctx, fileID)
	if err != nil {
		if apierrors.IsNotFound(err) {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: fmt.Sprintf("File with ID '%s' not found", fileID),
			})
		} else {
			logger.Error(err, "Failed to get file", "fileID", fileID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to get file",
			})
		}
		return
	}

	// Check access permissions
	// Admin can read any file, users can only read files they have access to
	if !auth.IsAdmin(ctx) {
		hasAccess, err := h.canAccessFile(ctx, configMap)
		if err != nil {
			logger.Error(err, "Failed to check file access", "fileID", fileID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to validate file access permissions",
			})
			return
		}
		if !hasAccess {
			writeJSONError(w, http.StatusForbidden, ErrorResponse{
				Error:   "forbidden",
				Message: "You do not have access to this file",
			})
			return
		}
	}

	response := buildFileResponse(configMap)
	response.Categories = filterVisibleCategories(
		response.Categories,
		h.visibleCategoryNamesForFileResponse(ctx),
	)

	logger.Info("Retrieved file", "fileID", fileID)
	writeJSON(w, http.StatusOK, response)
}

// UpdateFile handles PUT /api/v1/files/{fileId}
// Updates a file by UUID (authenticated users with access)
// Users can update files from their own groups
// Admins can update any file
// Omitting `categories` preserves the file's category associations; sending an
// empty list clears them.
func (h *Handler) UpdateFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx).WithName("update-file")

	// Extract file ID from path
	fileID, err := extractPathSuffix(r.URL.Path, FilesPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid file ID in path",
		})
		return
	}

	// Parse request body
	var req files.UpdateFileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid request body: " + err.Error(),
		})
		return
	}

	// Get current user info
	claims := auth.GetClaimsFromContext(ctx)
	if claims == nil {
		writeJSONError(w, http.StatusUnauthorized, ErrorResponse{
			Error:   "unauthorized",
			Message: "Authentication required",
		})
		return
	}
	isAdmin := auth.IsAdmin(ctx)

	// Validate request
	if err := validateUpdateFileRequest(ctx, h.client, &req, h.namespace, isAdmin, claims.UserID); err != nil {
		logger.Info("File update validation failed",
			"fileID", fileID,
			"fileName", req.FileName,
			"groups", req.Groups,
			"availableToAll", req.AvailableToAll,
			"error", err.Error())
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: err.Error(),
		})
		return
	}

	// Block workflow-template reclassification via /files
	if req.FilePurpose == files.FilePurposeWorkflow {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Use POST /api/v1/workflows to manage workflow templates",
		})
		return
	}

	// Load existing ConfigMap by file ID
	configMap, err := h.loadFileConfigMapByID(ctx, fileID)
	if err != nil {
		if apierrors.IsNotFound(err) {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: fmt.Sprintf("File with ID '%s' not found", fileID),
			})
		} else {
			logger.Error(err, "Failed to get file", "fileID", fileID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to get file",
			})
		}
		return
	}

	// Preserve existing filePurpose — /files cannot reclassify resources
	existingPurpose := files.ExtractFilePurposeFromLabels(configMap.Labels)
	if existingPurpose != "" {
		req.FilePurpose = existingPurpose
	}

	// Check ownership - only owner or admin can update files
	isOwner, err := h.isFileOwnerOrAdmin(ctx, configMap)
	if err != nil {
		logger.Error(err, "Failed to check file ownership", "fileID", fileID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to validate file ownership",
		})
		return
	}
	if !isOwner {
		writeJSONError(w, http.StatusForbidden, ErrorResponse{
			Error:   "forbidden",
			Message: "Only the file owner or an admin can update this file",
		})
		return
	}

	inUse, err := h.krknAIConfigInUse(ctx, configMap)
	if err != nil {
		logger.Error(err, "Failed to check Krkn-AI config usage", "fileID", fileID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to check whether file is in use",
		})
		return
	}
	if inUse {
		writeJSONError(w, http.StatusConflict, ErrorResponse{
			Error:   "conflict",
			Message: "Krkn-AI configuration cannot be changed while a run may reference it; enable Krkn-AI to verify usage",
		})
		return
	}

	// Validate requested categories before mutating the ConfigMap. Nil means the
	// caller did not send the field, so existing associations are preserved; an
	// empty list clears them.
	existingCategories := files.ExtractCategoriesFromLabels(configMap.Labels)
	nextCategories := existingCategories
	if req.Categories != nil {
		// Only newly added categories are validated: an association the caller
		// cannot see (assigned by an admin) must survive the replacement
		// instead of rejecting the whole update, and preserving it grants no
		// new access. The visibility map is loaded only when categories are
		// actually being replaced — the omitted-field path above never uses
		// it, so a category-listing failure cannot reject an unrelated edit.
		visibleCategories, err := h.VisibleCategoryNames(ctx)
		if err != nil {
			logger.Error(err, "Failed to determine visible file categories", "fileID", fileID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to update file",
			})
			return
		}
		addedCategories := categoriesNotIn(*req.Categories, existingCategories)
		categoryLabels := make(map[string]string, len(addedCategories))
		if !h.addRequestedCategoryLabels(w, r, addedCategories, categoryLabels) {
			return
		}
		nextCategories = mergePreservedCategories(*req.Categories, existingCategories, visibleCategories)
	}

	// Derive the logical name and annotation pointer.
	// For workflows: nil req.WorkflowName means preserve existing (pointer semantics).
	// For regular files: always sync annotation to fileName.
	var workflowNamePtr *string
	var newLogicalName string
	if req.FilePurpose == files.FilePurposeWorkflow {
		if req.WorkflowName != nil {
			newLogicalName = deriveLogicalName(req.FileName, *req.WorkflowName)
			workflowNamePtr = req.WorkflowName
		} else {
			newLogicalName = extractLogicalName(configMap)
			workflowNamePtr = nil
		}
	} else {
		newLogicalName = req.FileName
		workflowNamePtr = &req.FileName
	}
	oldLogicalName := extractLogicalName(configMap)
	renamed := newLogicalName != oldLogicalName

	// Resolve the file type before rebuilding labels — and before reserving the
	// new name, so a rejected request cannot leave a reservation behind: nil
	// preserves the existing type, an empty string clears it.
	nextFileType := files.ExtractFileTypeFromLabels(configMap.Labels)
	if req.FileType != nil {
		if err := files.ValidateFileType(*req.FileType); err != nil {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: err.Error(),
			})
			return
		}
		nextFileType = *req.FileType
	}

	// On rename, atomically reserve the new name
	if renamed {
		if err := h.reserveLogicalName(ctx, newLogicalName, fileID); err != nil {
			if apierrors.IsAlreadyExists(err) {
				writeJSONError(w, http.StatusConflict, ErrorResponse{
					Error:   "conflict",
					Message: fmt.Sprintf("A file with name '%s' already exists", newLogicalName),
				})
				return
			}
			logger.Error(err, "Failed to reserve new logical name", "logicalName", newLogicalName)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to validate file name uniqueness",
			})
			return
		}
	}

	// Get current user for audit trail
	updatedBy := claims.UserID

	// Update labels and annotations (preserve existing file ID)
	configMap.Labels = files.BuildFileLabelsWithType(fileID, nextFileType, req.Groups, req.AvailableToAll, req.FilePurpose, newLogicalName)
	files.ApplyCategories(configMap.Labels, nextCategories)
	configMap.Annotations = files.UpdateFileAnnotations(
		configMap.Annotations,
		req.Description,
		updatedBy,
		workflowNamePtr,
	)

	// Krkn-AI configurations always keep their fixed mount key.
	dataKey := req.FileName
	if req.FilePurpose == files.FilePurposeKrknAIConfig {
		dataKey = files.KrknAIConfigFileName
	}
	configMap.Data = map[string]string{dataKey: req.Content}

	if err := h.client.Update(ctx, configMap); err != nil {
		logger.Error(err, "Failed to update file", "fileID", fileID)
		// Rollback new reservation on failure
		if renamed {
			if releaseErr := h.releaseLogicalName(ctx, newLogicalName); releaseErr != nil {
				logger.Error(releaseErr, "Failed to release new reservation after update failure", "logicalName", newLogicalName)
			}
		}
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to update file",
		})
		return
	}

	// Release old reservation on successful rename
	if renamed && oldLogicalName != "" {
		if err := h.releaseLogicalName(ctx, oldLogicalName); err != nil {
			logger.Error(err, "Failed to release old name reservation", "logicalName", oldLogicalName)
		}
	}

	logger.Info("Updated file", "fileID", fileID, "updatedBy", updatedBy)

	writeJSON(w, http.StatusOK, files.UpdateFileResponse{
		Message: "File updated successfully",
		FileID:  fileID,
	})
}

// DeleteFile handles DELETE /api/v1/files/{fileId}
// Deletes a file by UUID (authenticated users with access)
// Users can delete files from their own groups
// Admins can delete any file
func (h *Handler) DeleteFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx).WithName("delete-file")

	// Extract file ID from path
	fileID, err := extractPathSuffix(r.URL.Path, FilesPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid file ID in path",
		})
		return
	}

	// Load ConfigMap by file ID (to verify it exists and is a file)
	configMap, err := h.loadFileConfigMapByID(ctx, fileID)
	if err != nil {
		if apierrors.IsNotFound(err) {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: fmt.Sprintf("File with ID '%s' not found", fileID),
			})
		} else {
			logger.Error(err, "Failed to get file", "fileID", fileID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to get file",
			})
		}
		return
	}

	// Check ownership - only owner or admin can delete files
	isOwner, err := h.isFileOwnerOrAdmin(ctx, configMap)
	if err != nil {
		logger.Error(err, "Failed to check file ownership", "fileID", fileID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to validate file ownership",
		})
		return
	}
	if !isOwner {
		writeJSONError(w, http.StatusForbidden, ErrorResponse{
			Error:   "forbidden",
			Message: "Only the file owner or an admin can delete this file",
		})
		return
	}

	inUse, err := h.krknAIConfigInUse(ctx, configMap)
	if err != nil {
		logger.Error(err, "Failed to check Krkn-AI config usage", "fileID", fileID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to check whether file is in use",
		})
		return
	}
	if inUse {
		writeJSONError(w, http.StatusConflict, ErrorResponse{
			Error:   "conflict",
			Message: "Krkn-AI configuration cannot be deleted while a run may reference it; enable Krkn-AI to verify usage",
		})
		return
	}

	// Delete ConfigMap
	if err := h.client.Delete(ctx, configMap); err != nil {
		logger.Error(err, "Failed to delete file", "fileID", fileID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to delete file",
		})
		return
	}

	// Release the logical name reservation
	logicalName := extractLogicalName(configMap)
	if logicalName != "" {
		if err := h.releaseLogicalName(ctx, logicalName); err != nil {
			logger.Error(err, "Failed to release name reservation", "logicalName", logicalName, "fileID", fileID)
		}
	}

	logger.Info("Deleted file", "fileID", fileID)

	writeJSON(w, http.StatusOK, files.DeleteFileResponse{
		Message: "File deleted successfully",
	})
}

// ListAvailableFiles handles GET /api/v1/files/available
// Lists files available to the current user
// @Summary List available files
// @Description Get files accessible to current user (own files, group files, public files). Supports filtering by filePurpose query parameter.
// @Tags files
// @Produce json
// @Security BearerAuth
// @Param filePurpose query string false "Filter by file purpose (file, workflow-template, resiliency-score)"
// @Success 200 {object} files.AvailableFilesResponse "List of accessible files"
// @Failure 401 {object} ErrorResponse "Unauthorized"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Router /files/available [get]
func (h *Handler) ListAvailableFiles(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx).WithName("list-available-files")

	// Get user claims
	claims := auth.GetClaimsFromContext(ctx)
	if claims == nil {
		writeJSONError(w, http.StatusUnauthorized, ErrorResponse{
			Error:   "unauthorized",
			Message: "Authentication required",
		})
		return
	}

	// Build label filters
	matchingLabels := map[string]string{
		files.AppNameLabel:      files.AppName,
		files.AppComponentLabel: files.ComponentFile,
	}

	// Add optional filePurpose filter from query parameter
	filePurpose := r.URL.Query().Get("filePurpose")
	if filePurpose != "" {
		matchingLabels[files.FilePurposeLabel] = filePurpose
	}

	// Admins see all files
	if auth.IsAdmin(ctx) {
		var configMapList corev1.ConfigMapList
		err := h.client.List(ctx, &configMapList,
			client.InNamespace(h.namespace),
			client.MatchingLabels(matchingLabels),
		)
		if err != nil {
			logger.Error(err, "Failed to list file ConfigMaps")
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to list files",
			})
			return
		}

		visibleCategories := h.visibleCategoryNamesForFileResponse(ctx)

		fileList := make([]files.FileInfo, len(configMapList.Items))
		for i, cm := range configMapList.Items {
			fileList[i] = buildFileInfo(&cm)
			fileList[i].Categories = filterVisibleCategories(fileList[i].Categories, visibleCategories)
		}

		writeJSON(w, http.StatusOK, files.AvailableFilesResponse{
			Files: fileList,
		})
		return
	}

	// List all file ConfigMaps (reuse label filters from above)
	var configMapList corev1.ConfigMapList
	err := h.client.List(ctx, &configMapList,
		client.InNamespace(h.namespace),
		client.MatchingLabels(matchingLabels),
	)
	if err != nil {
		logger.Error(err, "Failed to list file ConfigMaps")
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to list files",
		})
		return
	}

	visibleCategories := h.visibleCategoryNamesForFileResponse(ctx)

	// Filter files by access
	available := []files.FileInfo{}
	for _, cm := range configMapList.Items {
		hasAccess, err := h.canAccessFile(ctx, &cm)
		if err != nil {
			logger.Error(err, "Failed to check file access", "fileID", files.ExtractFileIDFromLabels(cm.Labels))
			// Skip files we can't validate access for
			continue
		}
		if hasAccess {
			info := buildFileInfo(&cm)
			info.Categories = filterVisibleCategories(info.Categories, visibleCategories)
			available = append(available, info)
		}
	}

	logger.Info("Listed available files", "userID", claims.UserID, "total", len(available))

	writeJSON(w, http.StatusOK, files.AvailableFilesResponse{
		Files: available,
	})
}

// FilesRouter routes requests to /api/v1/files endpoints
func (h *Handler) FilesRouter(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// Normalize path
	normalizedPath := strings.TrimSuffix(path, "/")

	// Special endpoint: /api/v1/files/available
	if normalizedPath == FilesPath+"/available" {
		if r.Method == http.MethodGet {
			h.ListAvailableFiles(w, r)
			return
		}

		writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
			Error:   "method_not_allowed",
			Message: "Only GET is allowed on " + FilesPath + "/available",
		})
		return
	}

	// Root endpoint: /api/v1/files
	if normalizedPath == FilesPath {
		if r.Method == http.MethodGet {
			h.ListFiles(w, r)
			return
		}

		if r.Method == http.MethodPost {
			h.CreateFile(w, r)
			return
		}

		writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
			Error:   "method_not_allowed",
			Message: "Only GET and POST are allowed on " + FilesPath,
		})
		return
	}

	// File-specific endpoints: /api/v1/files/{fileId}
	if strings.HasPrefix(path, FilesPath+"/") {
		if r.Method == http.MethodGet {
			h.GetFile(w, r)
			return
		}

		if r.Method == http.MethodPut {
			h.UpdateFile(w, r)
			return
		}

		if r.Method == http.MethodDelete {
			h.DeleteFile(w, r)
			return
		}

		writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
			Error:   "method_not_allowed",
			Message: "Invalid method for file endpoint",
		})
		return
	}

	writeJSONError(w, http.StatusNotFound, ErrorResponse{
		Error:   "not_found",
		Message: "Endpoint not found",
	})
}

// Helper functions

// loadFileConfigMapByID loads a file ConfigMap by file ID (UUID)
func (h *Handler) loadFileConfigMapByID(ctx context.Context, fileID string) (*corev1.ConfigMap, error) {
	// List ConfigMaps with the file ID label
	var configMapList corev1.ConfigMapList
	err := h.client.List(ctx, &configMapList,
		client.InNamespace(h.namespace),
		client.MatchingLabels{
			files.AppNameLabel:      files.AppName,
			files.AppComponentLabel: files.ComponentFile,
			files.FileIDLabel:       fileID,
		},
	)

	if err != nil {
		return nil, err
	}

	if len(configMapList.Items) == 0 {
		return nil, apierrors.NewNotFound(corev1.Resource("configmap"), fileID)
	}

	if len(configMapList.Items) > 1 {
		return nil, fmt.Errorf("multiple ConfigMaps found with file ID '%s'", fileID)
	}

	return &configMapList.Items[0], nil
}

// krknAIConfigInUse reports whether a Krkn-AI configuration may still be used by a run.
func (h *Handler) krknAIConfigInUse(ctx context.Context, configMap *corev1.ConfigMap) (bool, error) {
	if files.ExtractFilePurposeFromLabels(configMap.Labels) != files.FilePurposeKrknAIConfig {
		return false, nil
	}
	if !h.krknAIEnabled {
		// Existing runs may still reference this config, but listing them is not
		// permitted while Krkn-AI is disabled. Treat it as in use until enabled.
		return true, nil
	}

	var runs krknv1alpha1.KrknAIRunList
	if err := h.client.List(ctx, &runs, client.InNamespace(h.namespace)); err != nil {
		return false, err
	}
	for _, run := range runs.Items {
		if run.Spec.ConfigMapName != configMap.Name {
			continue
		}
		switch run.Status.Phase {
		case "Succeeded", "Failed", "Cancelled":
			continue
		default:
			return true, nil
		}
	}
	return false, nil
}

// canAccessFile checks if the current user can access a file.
func (h *Handler) canAccessFile(ctx context.Context, configMap *corev1.ConfigMap) (bool, error) {
	claims := auth.GetClaimsFromContext(ctx)
	if claims == nil {
		return false, nil
	}

	// Admins can access all files
	if auth.IsAdmin(ctx) {
		return true, nil
	}

	// Krkn-AI configs are private by default. Their creator is the owner and
	// needs access to discover/review the saved config; the annotation is
	// written only by the authenticated config-creation path.
	if files.ExtractFilePurposeFromLabels(configMap.Labels) == files.FilePurposeKrknAIConfig &&
		configMap.Annotations[files.CreatedByAnnotation] == claims.UserID {
		return true, nil
	}

	if configMap.Labels[files.AvailableToAllLabel] == "true" {
		return true, nil
	}

	// Check group membership
	userGroups, err := groupauth.GetUserGroups(ctx, h.client, claims.UserID, h.namespace)
	if err != nil {
		return false, fmt.Errorf("failed to get user groups: %w", err)
	}

	configMapGroups := files.ExtractGroupsFromLabels(configMap.Labels)

	// Check if user belongs to any of the file's groups
	userGroupNames := make(map[string]bool)
	for _, ug := range userGroups {
		userGroupNames[ug.Name] = true
	}

	for _, sg := range configMapGroups {
		if userGroupNames[sg] {
			return true, nil
		}
	}

	return false, nil
}

// isFileOwnerOrAdmin checks if the current user is the owner of a file or an admin
// This is used for mutation operations (update/delete) where only owner or admin should have access
// For files: ownership is determined by group membership + created-by annotation
func (h *Handler) isFileOwnerOrAdmin(ctx context.Context, configMap *corev1.ConfigMap) (bool, error) {
	claims := auth.GetClaimsFromContext(ctx)
	if claims == nil {
		return false, nil
	}

	// Admins can modify all files
	if auth.IsAdmin(ctx) {
		return true, nil
	}

	// Check if user is the creator via created-by annotation
	createdBy := configMap.Annotations[files.CreatedByAnnotation]
	if createdBy != "" && createdBy == claims.UserID {
		return true, nil
	}

	// If file has no groups and is not available-to-all, deny access
	configMapGroups := files.ExtractGroupsFromLabels(configMap.Labels)
	if len(configMapGroups) == 0 && configMap.Labels[files.AvailableToAllLabel] != "true" {
		return false, nil
	}

	// For all files (public and group), only creator or admin can modify
	// Group membership grants READ access only, not write/delete
	return false, nil
}

// mergePreservedCategories merges a caller's requested categories with the
// existing associations the caller cannot see. Callers cannot manage categories
// hidden from them, and responses no longer reveal those names, so an update
// must not drop them.
func mergePreservedCategories(requested, existing []string, visible map[string]struct{}) []string {
	merged := make([]string, 0, len(requested)+len(existing))
	seen := make(map[string]struct{}, len(requested)+len(existing))

	appendUnique := func(name string) {
		if name == "" {
			return
		}
		if _, duplicate := seen[name]; duplicate {
			return
		}
		seen[name] = struct{}{}
		merged = append(merged, name)
	}

	for _, name := range requested {
		appendUnique(name)
	}
	for _, name := range existing {
		if _, ok := visible[name]; ok {
			continue
		}
		appendUnique(name)
	}

	return merged
}

// categoriesNotIn returns the names of wanted that are not already present in
// existing. Order follows wanted and duplicates are dropped.
func categoriesNotIn(wanted, existing []string) []string {
	exists := make(map[string]struct{}, len(existing))
	for _, name := range existing {
		exists[name] = struct{}{}
	}

	added := make([]string, 0, len(wanted))
	seen := make(map[string]struct{}, len(wanted))
	for _, name := range wanted {
		if _, alreadyAssigned := exists[name]; alreadyAssigned {
			continue
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		seen[name] = struct{}{}
		added = append(added, name)
	}
	return added
}

// visibleCategoryNamesForFileResponse resolves the categories a caller can see
// for a file read. When visibility cannot be determined the file is still
// returned, without category names: hiding associations is safe, while failing
// the read would break every consumer of the file API.
func (h *Handler) visibleCategoryNamesForFileResponse(ctx context.Context) map[string]struct{} {
	visible, err := h.VisibleCategoryNames(ctx)
	if err != nil {
		log.FromContext(ctx).Error(err, "Failed to determine visible file categories; omitting category labels")
		return map[string]struct{}{}
	}
	return visible
}

// buildFileResponse builds a FileResponse from a ConfigMap
func buildFileResponse(configMap *corev1.ConfigMap) files.FileResponse {
	logicalName := configMap.Annotations[files.WorkflowNameAnnotation]

	// Access studioLayout by its well-known key.
	studioLayout := configMap.Data[files.StudioLayoutFileName]

	// Determine the Data key that holds the file content. Workflow templates always
	// store content under the fixed WorkflowFileName key (the annotation holds the
	// user-facing name, not a Data key). Regular files store content under their
	// logical file name.
	contentKey := logicalName
	switch files.ExtractFilePurposeFromLabels(configMap.Labels) {
	case files.FilePurposeWorkflow:
		contentKey = files.WorkflowFileName
	case files.FilePurposeKrknAIConfig:
		contentKey = files.KrknAIConfigFileName
	}

	// Look up the content by the resolved key. If the key is missing or empty (e.g.
	// legacy ConfigMaps), fall back to the first Data key that is not studioLayout.json.
	content, ok := configMap.Data[contentKey]
	if !ok || contentKey == "" {
		for k, v := range configMap.Data {
			if k != files.StudioLayoutFileName {
				content = v
				break
			}
		}
	}

	return files.FileResponse{
		FileID:                 files.ExtractFileIDFromLabels(configMap.Labels),
		FileName:               logicalName,
		Content:                content,
		StudioLayout:           studioLayout,
		WorkflowCategoriesJSON: configMap.Annotations[files.WorkflowCategoriesAnnotation],
		WorkflowName:           logicalName,
		Description:            configMap.Annotations[files.DescriptionAnnotation],
		FilePurpose:            files.ExtractFilePurposeFromLabels(configMap.Labels),
		Categories:             files.ExtractCategoriesFromLabels(configMap.Labels),
		FileType:               files.ExtractFileTypeFromLabels(configMap.Labels),
		Groups:                 files.ExtractGroupsFromLabels(configMap.Labels),
		AvailableToAll:         configMap.Labels[files.AvailableToAllLabel] == "true",
		CreatedAt:              configMap.Annotations[files.CreatedAtAnnotation],
		CreatedBy:              configMap.Annotations[files.CreatedByAnnotation],
		UpdatedAt:              configMap.Annotations[files.UpdatedAtAnnotation],
		UpdatedBy:              configMap.Annotations[files.UpdatedByAnnotation],
	}
}

// buildFileInfo builds a FileInfo from a ConfigMap (minimal user-facing info)
func buildFileInfo(configMap *corev1.ConfigMap) files.FileInfo {
	return files.FileInfo{
		FileID:         files.ExtractFileIDFromLabels(configMap.Labels),
		FileName:       configMap.Annotations[files.WorkflowNameAnnotation],
		Description:    configMap.Annotations[files.DescriptionAnnotation],
		FilePurpose:    files.ExtractFilePurposeFromLabels(configMap.Labels),
		Categories:     files.ExtractCategoriesFromLabels(configMap.Labels),
		FileType:       files.ExtractFileTypeFromLabels(configMap.Labels),
		Groups:         files.ExtractGroupsFromLabels(configMap.Labels),
		AvailableToAll: configMap.Labels[files.AvailableToAllLabel] == "true",
		CreatedAt:      configMap.Annotations[files.CreatedAtAnnotation],
		UpdatedAt:      configMap.Annotations[files.UpdatedAtAnnotation],
	}
}

// extractLogicalName derives the logical name from an existing file ConfigMap.
// For workflows, the logical name is the workflowName annotation.
// For regular files, it is the primary Data key (excluding studioLayout.json).
func extractLogicalName(cm *corev1.ConfigMap) string {
	return cm.Annotations[files.WorkflowNameAnnotation]
}

// deriveLogicalName derives the logical name from request fields.
// If workflowName is set, it takes precedence (workflow identity).
// Otherwise, fileName is used (regular file identity).
func deriveLogicalName(fileName, workflowName string) string {
	if workflowName != "" {
		return workflowName
	}
	return fileName
}

// reserveLogicalName atomically reserves a logical name by creating a deterministic
// ConfigMap. Kubernetes rejects the Create with AlreadyExists if the name is taken,
// preventing concurrent requests from creating duplicates.
func (h *Handler) reserveLogicalName(ctx context.Context, logicalName, fileID string) error {
	reservation := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      files.ReservationName(logicalName),
			Namespace: h.namespace,
			Labels: map[string]string{
				files.AppNameLabel:      files.AppName,
				files.AppComponentLabel: files.ComponentFileReservation,
			},
		},
		Data: map[string]string{
			"logicalName": logicalName,
			"fileID":      fileID,
		},
	}
	return h.client.Create(ctx, reservation)
}

// releaseLogicalName deletes the reservation ConfigMap for a logical name.
// Ignores NotFound errors (idempotent).
func (h *Handler) releaseLogicalName(ctx context.Context, logicalName string) error {
	reservation := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      files.ReservationName(logicalName),
			Namespace: h.namespace,
		},
	}
	err := h.client.Delete(ctx, reservation)
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}

// validateCreateFileRequest validates a CreateFileRequest
// isValidConfigMapKey checks if a string is a valid ConfigMap data key
// ConfigMap keys must consist of alphanumeric characters, '-', '_' or '.'
func isValidConfigMapKey(key string) bool {
	if key == "" {
		return false
	}
	for _, ch := range key {
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.') {
			return false
		}
	}
	return true
}

// validateFileFields validates the common fields shared by create and update file requests:
// fileName, content, groups, availableToAll, and group existence.
func validateFileFields(ctx context.Context, k8sClient client.Client, fileName, content string, groups []string, availableToAll bool, namespace string, isAdmin bool, userID string) error {
	// Validate file name
	if fileName == "" {
		return fmt.Errorf("fileName is required")
	}

	// Validate fileName is a valid ConfigMap key (alphanumeric, -, _, .)
	// ConfigMap keys must match: [a-zA-Z0-9._-]+
	if !isValidConfigMapKey(fileName) {
		return fmt.Errorf("fileName contains invalid characters (allowed: alphanumeric, -, _, .)")
	}

	// Validate content is not empty
	if content == "" {
		return fmt.Errorf("content is required")
	}

	// Validate content is valid JSON or YAML
	if err := files.ValidateFileContent(content); err != nil {
		return err
	}

	// Validate file groups (max 1, mutually exclusive with availableToAll)
	if err := files.ValidateFileGroups(groups, availableToAll); err != nil {
		return err
	}

	// Get user's groups for permission validation
	userGroupsObjs, err := groupauth.GetUserGroups(ctx, k8sClient, userID, namespace)
	if err != nil {
		return fmt.Errorf("failed to get user groups: %w", err)
	}

	// Extract group names
	userGroups := make([]string, len(userGroupsObjs))
	for i, ug := range userGroupsObjs {
		userGroups[i] = ug.Name
	}

	// Validate user permissions (non-admin can assign to their own group or make public)
	if err := files.ValidateUserFilePermissions(isAdmin, groups, availableToAll, userGroups); err != nil {
		return err
	}

	// Validate groups exist
	for _, groupName := range groups {
		var group krknv1alpha1.KrknUserGroup
		err := k8sClient.Get(ctx, types.NamespacedName{
			Name:      groupName,
			Namespace: namespace,
		}, &group)
		if err != nil {
			if apierrors.IsNotFound(err) {
				return fmt.Errorf("group '%s' does not exist", groupName)
			}
			return fmt.Errorf("failed to validate group '%s': %w", groupName, err)
		}
	}

	return nil
}

func validateCreateFileRequest(ctx context.Context, k8sClient client.Client, req *files.CreateFileRequest, namespace string, isAdmin bool, userID string) error {
	return validateFileFields(ctx, k8sClient, req.FileName, req.Content, req.Groups, req.AvailableToAll, namespace, isAdmin, userID)
}

// validateUpdateFileRequest validates an UpdateFileRequest
func validateUpdateFileRequest(ctx context.Context, k8sClient client.Client, req *files.UpdateFileRequest, namespace string, isAdmin bool, userID string) error {
	return validateFileFields(ctx, k8sClient, req.FileName, req.Content, req.Groups, req.AvailableToAll, namespace, isAdmin, userID)
}
