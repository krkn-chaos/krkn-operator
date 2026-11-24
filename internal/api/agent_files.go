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

// Typed agent facade handlers for file list, upload and delete.
//
// Three routes are served (all POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/files/list   (krkn_list_files)
//	POST /api/v1/agent/files/upload (krkn_upload_file)
//	POST /api/v1/agent/files/delete (krkn_delete_file)
//
// Every handler dispatches in-process to the existing file REST handlers
// (ListAvailableFiles / CreateFile / DeleteFile) with mcpClient claims via
// dispatchAsMCPClient, so the operator's own validation and authorization run
// unchanged:
//   - lists are METADATA ONLY (files.FileInfo carries no content);
//   - uploads must be structured JSON/YAML objects or lists
//     (files.ValidateFileContent rejects plain text, primitives and
//     credential-shaped blobs); filesystem paths and fetch URLs are never
//     interpreted; workflow-template purpose is rejected (use workflow
//     create); non-admin callers may assign only their own group or public;
//   - the facade request-body budget (1 MiB, below the operator's 10 MB body
//     cap) is the effective content cap and renders too_large;
//   - deletes are owner-or-admin only (group membership grants read only)
//     and a Krkn-AI config referenced by a nonterminal run renders conflict
//     (409) with the file left intact.
//
// Writes are never auto-retried by this facade, and a denied write mutates
// nothing.
package api

import (
	"net/http"
	"net/url"

	"github.com/krkn-chaos/krkn-operator/pkg/files"
)

// Facade list pagination and upload budgets.
const (
	agentFilesDefaultPageSize = 100
	agentFilesMaxPageSize     = 200
	// agentFileMaxContentBytes is the facade-side text budget. The decoded
	// request body is already capped at maxAgentRequestBody (1 MiB) by
	// agentDecodeBody; this explicit check keeps the contract true even if
	// the transport budget ever changes.
	agentFileMaxContentBytes = 1 << 20
)

// AgentListFiles serves POST /api/v1/agent/files/list
// (krkn_list_files). Only files accessible to the mcpClient are
// listed (own, own-group, public); inaccessible files are simply absent,
// never an error. Pagination is bounded at 200 entries per page.
func (h *Handler) AgentListFiles(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentListFilesRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize < 1 {
		pageSize = agentFilesDefaultPageSize
	}
	if pageSize > agentFilesMaxPageSize {
		pageSize = agentFilesMaxPageSize
	}

	query := url.Values{}
	if req.FilePurpose != "" {
		query.Set("filePurpose", req.FilePurpose)
	}
	res, err := h.dispatchAsMCPClient(r.Context(), mcpClient.Principal().MCPClientName,
		http.MethodGet, FilesAvailablePath, query, nil, nil, h.ListAvailableFiles)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if res.Status != http.StatusOK {
		agentWriteBackendError(w, r, backendErrorFromDispatch(res))
		return
	}
	var out files.AvailableFilesResponse
	if err := decodeJSON(res.Body, &out); err != nil {
		agentWriteEnvelope(w, r, AgentUpstreamMalformedError())
		return
	}

	total := len(out.Files)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	entries := make([]AgentFileInfoOutput, 0, end-start)
	for _, f := range out.Files[start:end] {
		entries = append(entries, AgentFileInfoOutput{
			FileID:         f.FileID,
			FileName:       f.FileName,
			Description:    f.Description,
			FilePurpose:    f.FilePurpose,
			Groups:         f.Groups,
			AvailableToAll: f.AvailableToAll,
			CreatedAt:      f.CreatedAt,
			UpdatedAt:      f.UpdatedAt,
		})
	}
	writeJSON(w, http.StatusOK, AgentListFilesResponse{
		Files:    entries,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// AgentUploadFile serves POST /api/v1/agent/files/upload
// (krkn_upload_file). Returns the fileId usable as a fileReference by
// the run tools. All content validation (structured JSON/YAML only) and
// group-permission validation run inside the operator's CreateFile.
func (h *Handler) AgentUploadFile(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentUploadFileRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if len(req.Content) > agentFileMaxContentBytes {
		agentWriteEnvelope(w, r, AgentTooLargeError())
		return
	}

	body := files.CreateFileRequest{
		FileName:       req.FileName,
		Content:        req.Content,
		Description:    req.Description,
		Groups:         req.Groups,
		AvailableToAll: req.AvailableToAll,
		FilePurpose:    req.FilePurpose,
	}
	res, err := h.dispatchAsMCPClient(r.Context(), mcpClient.Principal().MCPClientName,
		http.MethodPost, FilesPath, nil, body, nil, h.CreateFile)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if res.Status != http.StatusCreated && res.Status != http.StatusOK {
		agentWriteBackendError(w, r, backendErrorFromWriteDispatch(res))
		return
	}
	var out files.CreateFileResponse
	if err := decodeJSON(res.Body, &out); err != nil {
		agentWriteEnvelope(w, r, AgentUpstreamMalformedError())
		return
	}
	writeJSON(w, http.StatusOK, AgentUploadFileResponse{
		Message: out.Message,
		FileID:  out.FileID,
	})
}

// AgentDeleteFile serves POST /api/v1/agent/files/delete
// (krkn_delete_file). Owner-or-admin only; a Krkn-AI config in use by
// a nonterminal run renders conflict and is left intact.
func (h *Handler) AgentDeleteFile(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentDeleteFileRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}
	if !isValidConfigMapKey(req.FileID) {
		agentWriteEnvelope(w, r, AgentInvalidArgumentError("fileId must be a file UUID"))
		return
	}

	res, err := h.dispatchAsMCPClient(r.Context(), mcpClient.Principal().MCPClientName,
		http.MethodDelete, FilesPath+"/"+req.FileID, nil, nil, nil, h.DeleteFile)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if res.Status != http.StatusOK {
		agentWriteBackendError(w, r, backendErrorFromWriteDispatch(res))
		return
	}
	var out files.DeleteFileResponse
	if err := decodeJSON(res.Body, &out); err != nil {
		agentWriteEnvelope(w, r, AgentUpstreamMalformedError())
		return
	}
	writeJSON(w, http.StatusOK, AgentDeleteFileResponse{Message: out.Message})
}
