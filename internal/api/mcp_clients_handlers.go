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
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/groupauth"
)

// mcpClientTokenPathSegment is the sub-resource segment of the mcpClient token route.
const mcpClientTokenPathSegment = "token"

// maxMCPClientDescriptionLength mirrors the KrknMCPClientSpec.Description CRD
// validation (MaxLength=256). The CRD limit counts characters, not bytes, so
// the handlers must measure with utf8.RuneCountInString to stay consistent.
const maxMCPClientDescriptionLength = 256

// errGroupLookup marks a group lookup failure that is not simply a missing
// group (API failure, RBAC denial); it maps to a 500 rather than a 400.
var errGroupLookup = errors.New("failed to look up group")

// +kubebuilder:rbac:groups=krkn.krkn-chaos.dev,resources=krknmcpclients,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=krkn.krkn-chaos.dev,resources=krknmcpclients/status,verbs=get;update;patch

// MCPClientsRouter routes /api/v1/mcp-clients admin endpoints. Every method requires
// admin privileges; non-admin callers receive 403 before any decode.
func (h *Handler) MCPClientsRouter(w http.ResponseWriter, r *http.Request) {
	if !auth.IsAdmin(r.Context()) {
		writeJSONError(w, http.StatusForbidden, ErrorResponse{
			Error:   "forbidden",
			Message: "This operation requires admin privileges",
		})
		return
	}

	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == MCPClientsPath:
		h.mcpClientsRoot(w, r)
	case strings.HasPrefix(path, MCPClientsPath+"/"):
		h.mcpClientsItem(w, r, strings.TrimPrefix(path, MCPClientsPath+"/"))
	default:
		writeJSONError(w, http.StatusNotFound, ErrorResponse{Error: "not_found", Message: "Not found"})
	}
}

// mcpClientsRoot handles GET/POST on /api/v1/mcp-clients.
func (h *Handler) mcpClientsRoot(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.ListMCPClients(w, r)
	case http.MethodPost:
		h.CreateMCPClient(w, r)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
			Error:   "method_not_allowed",
			Message: "Only GET and POST are allowed on " + MCPClientsPath,
		})
	}
}

// mcpClientsItem routes /api/v1/mcp-clients/{name}[/token].
func (h *Handler) mcpClientsItem(w http.ResponseWriter, r *http.Request, rest string) {
	segments := strings.Split(rest, "/")
	name := segments[0]

	if len(segments) == 2 && segments[1] == mcpClientTokenPathSegment {
		switch r.Method {
		case http.MethodPost:
			h.IssueMCPClientToken(w, r, name)
		case http.MethodDelete:
			h.RevokeMCPClientToken(w, r, name)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
				Error:   "method_not_allowed",
				Message: "Only POST and DELETE are allowed on mcpClient token endpoints",
			})
		}
		return
	}

	if len(segments) != 1 {
		writeJSONError(w, http.StatusNotFound, ErrorResponse{Error: "not_found", Message: "Not found"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.GetMCPClient(w, r, name)
	case http.MethodPatch:
		h.UpdateMCPClient(w, r, name)
	case http.MethodDelete:
		h.DeleteMCPClient(w, r, name)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
			Error:   "method_not_allowed",
			Message: "Only GET, PATCH and DELETE are allowed on mcpClient resources",
		})
	}
}

// ListMCPClients handles GET /api/v1/mcp-clients
//
// @Summary List mcpClient accounts
// @Description List all mcpClient accounts (admin only)
// @Tags mcpClients
// @Produce json
// @Success 200 {object} MCPClientListResponse "List of mcpClients"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /mcp-clients [get]
func (h *Handler) ListMCPClients(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx).WithName("list-mcpClients")

	list := &krknv1alpha1.KrknMCPClientList{}
	if err := h.client.List(ctx, list, client.InNamespace(h.namespace)); err != nil {
		logger.Error(err, "Failed to list mcpClients")
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to list mcpClients"})
		return
	}

	sort.Slice(list.Items, func(i, j int) bool { return list.Items[i].Name < list.Items[j].Name })
	mcpClients := make([]MCPClientResponse, 0, len(list.Items))
	for i := range list.Items {
		mcpClients = append(mcpClients, mcpClientToResponse(&list.Items[i]))
	}
	writeJSON(w, http.StatusOK, MCPClientListResponse{
		MCPClients: mcpClients,
		Total:      len(mcpClients),
		MCPEnabled: os.Getenv(MCPEnabledEnv) == "true",
	})
}

// CreateMCPClient handles POST /api/v1/mcp-clients
//
// @Summary Create a mcpClient account
// @Description Create a mcpClient account with optional group memberships (admin only)
// @Tags mcpClients
// @Accept json
// @Produce json
// @Success 201 {object} MCPClientResponse "Created mcpClient"
// @Failure 400 {object} ErrorResponse "Invalid request"
// @Failure 409 {object} ErrorResponse "MCPClient already exists"
// @Security BearerAuth
// @Router /mcp-clients [post]
func (h *Handler) CreateMCPClient(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req CreateMCPClientRequest
	if err := decodeMCPClientsBody(w, r, &req); err != nil {
		return
	}
	if !auth.IsValidMCPClientName(req.Name) {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "Invalid mcpClient name"})
		return
	}
	if mcpClientDescriptionTooLong(req.Description) {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: fmt.Sprintf("Description exceeds %d characters", maxMCPClientDescriptionLength)})
		return
	}

	labels, err := h.resolveGroupLabels(ctx, req.Groups)
	if err != nil {
		writeGroupLabelsError(w, err)
		return
	}
	labels[krknv1alpha1.MCPClientAccountLabel] = "true"

	mcpClient := &krknv1alpha1.KrknMCPClient{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: h.namespace, Labels: labels},
		Spec:       krknv1alpha1.KrknMCPClientSpec{Description: req.Description},
	}
	if err := h.client.Create(ctx, mcpClient); err != nil {
		if apierrors.IsAlreadyExists(err) {
			writeJSONError(w, http.StatusConflict, ErrorResponse{Error: "conflict", Message: "MCPClient already exists"})
			return
		}
		log.FromContext(ctx).Error(err, "Failed to create mcpClient", "mcpClient", req.Name)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to create mcpClient"})
		return
	}

	h.auditMCPClientAction(ctx, "create", req.Name)
	writeJSON(w, http.StatusCreated, mcpClientToResponse(mcpClient))
}

// GetMCPClient handles GET /api/v1/mcp-clients/{name}
//
// @Summary Get a mcpClient account
// @Description Get a mcpClient account by name (admin only)
// @Tags mcpClients
// @Produce json
// @Success 200 {object} MCPClientResponse "MCPClient details"
// @Failure 404 {object} ErrorResponse "MCPClient not found"
// @Security BearerAuth
// @Router /mcp-clients/{name} [get]
func (h *Handler) GetMCPClient(w http.ResponseWriter, r *http.Request, name string) {
	mcpClient, ok := h.getMCPClientOr404(w, r, name)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, mcpClientToResponse(mcpClient))
}

// UpdateMCPClient handles PATCH /api/v1/mcp-clients/{name}
//
// @Summary Update a mcpClient account
// @Description Update description, disabled flag or group memberships (admin only). Groups replaces all group labels.
// @Tags mcpClients
// @Accept json
// @Produce json
// @Success 200 {object} MCPClientResponse "Updated mcpClient"
// @Failure 400 {object} ErrorResponse "Invalid request"
// @Failure 404 {object} ErrorResponse "MCPClient not found"
// @Failure 409 {object} ErrorResponse "MCPClient was modified concurrently"
// @Security BearerAuth
// @Router /mcp-clients/{name} [patch]
func (h *Handler) UpdateMCPClient(w http.ResponseWriter, r *http.Request, name string) {
	ctx := r.Context()

	var req UpdateMCPClientRequest
	if err := decodeMCPClientsBody(w, r, &req); err != nil {
		return
	}

	mcpClient, ok := h.getMCPClientOr404(w, r, name)
	if !ok {
		return
	}

	updated := mcpClient.DeepCopy()
	labels := make(map[string]string, len(updated.Labels))
	for k, v := range updated.Labels {
		labels[k] = v
	}
	if req.Description != nil {
		if mcpClientDescriptionTooLong(*req.Description) {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: fmt.Sprintf("Description exceeds %d characters", maxMCPClientDescriptionLength)})
			return
		}
		updated.Spec.Description = *req.Description
	}
	if req.Disabled != nil {
		updated.Spec.Disabled = *req.Disabled
	}
	if req.Groups != nil {
		groupLabels, err := h.resolveGroupLabels(ctx, *req.Groups)
		if err != nil {
			writeGroupLabelsError(w, err)
			return
		}
		for key := range labels {
			if strings.HasPrefix(key, groupauth.GroupLabelPrefix) {
				delete(labels, key)
			}
		}
		for key, value := range groupLabels {
			labels[key] = value
		}
	}
	updated.Labels = labels

	if err := h.client.Update(ctx, updated); err != nil {
		if apierrors.IsConflict(err) {
			writeJSONError(w, http.StatusConflict, ErrorResponse{Error: "conflict", Message: "MCPClient was modified concurrently; fetch it again and retry"})
			return
		}
		log.FromContext(ctx).Error(err, "Failed to update mcpClient", "mcpClient", name)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to update mcpClient"})
		return
	}

	h.auditMCPClientAction(ctx, "update", name)
	writeJSON(w, http.StatusOK, mcpClientToResponse(updated))
}

// DeleteMCPClient handles DELETE /api/v1/mcp-clients/{name}
//
// @Summary Delete a mcpClient account
// @Description Delete a mcpClient account and its token secret (admin only)
// @Tags mcpClients
// @Success 204 "No content"
// @Failure 404 {object} ErrorResponse "MCPClient not found"
// @Security BearerAuth
// @Router /mcp-clients/{name} [delete]
func (h *Handler) DeleteMCPClient(w http.ResponseWriter, r *http.Request, name string) {
	ctx := r.Context()

	mcpClient, ok := h.getMCPClientOr404(w, r, name)
	if !ok {
		return
	}
	if err := h.client.Delete(ctx, mcpClient); err != nil {
		log.FromContext(ctx).Error(err, "Failed to delete mcpClient", "mcpClient", name)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to delete mcpClient"})
		return
	}
	// Best-effort token secret cleanup; the owner reference also garbage
	// collects it in a live cluster.
	if err := h.mcpClientTokens.Revoke(ctx, name); err != nil {
		log.FromContext(ctx).Error(err, "Failed to delete token secret for mcpClient", "mcpClient", name)
	}

	h.auditMCPClientAction(ctx, "delete", name)
	w.WriteHeader(http.StatusNoContent)
}

// IssueMCPClientToken handles POST /api/v1/mcp-clients/{name}/token
//
// @Summary Issue a mcpClient token
// @Description Issue a new bearer token for a mcpClient, replacing any previous one (admin only). The token is shown exactly once.
// @Tags mcpClients
// @Produce json
// @Success 201 {object} IssueMCPClientTokenResponse "Issued token"
// @Failure 404 {object} ErrorResponse "MCPClient not found"
// @Failure 409 {object} ErrorResponse "MCPClient is disabled"
// @Security BearerAuth
// @Router /mcp-clients/{name}/token [post]
func (h *Handler) IssueMCPClientToken(w http.ResponseWriter, r *http.Request, name string) {
	ctx := r.Context()

	if _, ok := h.getMCPClientOr404(w, r, name); !ok {
		return
	}
	issued, err := h.mcpClientTokens.Issue(ctx, name)
	if err != nil {
		writeMCPClientsServiceError(ctx, w, name, err)
		return
	}

	h.auditMCPClientAction(ctx, "issue-token", name)
	writeJSON(w, http.StatusCreated, IssueMCPClientTokenResponse{
		Token:     issued.Token,
		TokenID:   issued.TokenID,
		ExpiresAt: issued.ExpiresAt,
		Message:   "Store this token now; it will not be shown again.",
	})
}

// RevokeMCPClientToken handles DELETE /api/v1/mcp-clients/{name}/token
//
// @Summary Revoke a mcpClient token
// @Description Revoke the active token of a mcpClient (admin only)
// @Tags mcpClients
// @Success 204 "No content"
// @Failure 404 {object} ErrorResponse "MCPClient not found"
// @Security BearerAuth
// @Router /mcp-clients/{name}/token [delete]
func (h *Handler) RevokeMCPClientToken(w http.ResponseWriter, r *http.Request, name string) {
	ctx := r.Context()

	if _, ok := h.getMCPClientOr404(w, r, name); !ok {
		return
	}
	if err := h.mcpClientTokens.Revoke(ctx, name); err != nil {
		log.FromContext(ctx).Error(err, "Failed to revoke mcpClient token", "mcpClient", name)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to revoke token"})
		return
	}

	h.auditMCPClientAction(ctx, "revoke-token", name)
	w.WriteHeader(http.StatusNoContent)
}

// getMCPClientOr404 loads a mcpClient or writes a 404 response.
func (h *Handler) getMCPClientOr404(w http.ResponseWriter, r *http.Request, name string) (*krknv1alpha1.KrknMCPClient, bool) {
	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := h.client.Get(r.Context(), client.ObjectKey{Name: name, Namespace: h.namespace}, mcpClient); err != nil {
		if apierrors.IsNotFound(err) {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{Error: "not_found", Message: fmt.Sprintf("MCPClient '%s' not found", name)})
		} else {
			log.FromContext(r.Context()).Error(err, "Failed to get mcpClient", "mcpClient", name)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to get mcpClient"})
		}
		return nil, false
	}
	return mcpClient, true
}

// resolveGroupLabels validates that each group exists and returns its labels.
// A missing group yields a client error; any other lookup failure (API
// failure, RBAC denial) is logged and wrapped with errGroupLookup so callers
// can map it to a 500 instead of blaming the request.
func (h *Handler) resolveGroupLabels(ctx context.Context, groups []string) (map[string]string, error) {
	labels := make(map[string]string, len(groups))
	for _, g := range groups {
		if strings.TrimSpace(g) == "" {
			return nil, fmt.Errorf("group name must not be empty")
		}
		name := groupauth.SanitizeGroupName(g)
		group := &krknv1alpha1.KrknUserGroup{}
		if err := h.client.Get(ctx, client.ObjectKey{Name: name, Namespace: h.namespace}, group); err != nil {
			if apierrors.IsNotFound(err) {
				return nil, fmt.Errorf("group %q not found", g)
			}
			log.FromContext(ctx).Error(err, "Failed to get group", "group", name)
			return nil, fmt.Errorf("failed to look up group %q: %w", g, errGroupLookup)
		}
		labels[groupauth.GroupLabelKey(name)] = "true"
	}
	return labels, nil
}

// writeGroupLabelsError maps resolveGroupLabels errors: unknown or empty
// group names are client errors (400); lookup failures are already logged in
// resolveGroupLabels and map to a generic 500 that leaks no internals.
func writeGroupLabelsError(w http.ResponseWriter, err error) {
	if errors.Is(err, errGroupLookup) {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to resolve groups"})
		return
	}
	writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: err.Error()})
}

// mcpClientDescriptionTooLong reports whether a mcpClient description exceeds the
// CRD's MaxLength limit. The limit counts characters (not bytes), matching
// Kubernetes string validation, so multibyte descriptions are measured with
// utf8.RuneCountInString.
func mcpClientDescriptionTooLong(description string) bool {
	return utf8.RuneCountInString(description) > maxMCPClientDescriptionLength
}

// decodeMCPClientsBody decodes a strict JSON body, writing the error response.
func decodeMCPClientsBody(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "Invalid request body"})
		return err
	}
	return nil
}

// writeMCPClientsServiceError maps token service errors to HTTP responses. The
// cause of unexpected failures is logged (structured, without token
// material) so operators can diagnose them.
func writeMCPClientsServiceError(ctx context.Context, w http.ResponseWriter, mcpClientName string, err error) {
	switch {
	case isErrMCPClientDisabled(err):
		writeJSONError(w, http.StatusConflict, ErrorResponse{Error: "conflict", Message: "MCPClient is disabled"})
	case apierrors.IsNotFound(err):
		writeJSONError(w, http.StatusNotFound, ErrorResponse{Error: "not_found", Message: "MCPClient not found"})
	default:
		log.FromContext(ctx).Error(err, "Failed to issue mcpClient token", "mcpClient", mcpClientName)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to issue token"})
	}
}

// isErrMCPClientDisabled reports whether err wraps errMCPClientDisabled.
func isErrMCPClientDisabled(err error) bool {
	return errors.Is(err, errMCPClientDisabled)
}

// auditMCPClientAction logs an admin mutation on a mcpClient. Never logs tokens.
func (h *Handler) auditMCPClientAction(ctx context.Context, action, mcpClient string) {
	claims := auth.GetClaimsFromContext(ctx)
	admin := ""
	if claims != nil {
		admin = claims.UserID
	}
	log.FromContext(ctx).WithName("mcpClient-audit").Info("mcpClient admin action", "admin", admin, "action", action, "mcpClient", mcpClient)
}

// mcpClientToResponse maps a KrknMCPClient CR to its admin API response. It copies
// data out of the CR so the caller can never mutate the cached object.
func mcpClientToResponse(mcpClient *krknv1alpha1.KrknMCPClient) MCPClientResponse {
	groups := make([]string, 0)
	for key, value := range mcpClient.Labels {
		if value == "true" && strings.HasPrefix(key, groupauth.GroupLabelPrefix) {
			groups = append(groups, strings.TrimPrefix(key, groupauth.GroupLabelPrefix))
		}
	}
	sort.Strings(groups)

	resp := MCPClientResponse{
		Name:        mcpClient.Name,
		Description: mcpClient.Spec.Description,
		Disabled:    mcpClient.Spec.Disabled,
		Groups:      groups,
		TokenID:     mcpClient.Status.TokenID,
		CreatedAt:   mcpClient.CreationTimestamp.Time,
	}
	if mcpClient.Status.TokenIssuedAt != nil {
		t := mcpClient.Status.TokenIssuedAt.Time
		resp.TokenIssuedAt = &t
	}
	if mcpClient.Status.TokenExpiresAt != nil {
		t := mcpClient.Status.TokenExpiresAt.Time
		resp.TokenExpiresAt = &t
	}
	if mcpClient.Status.LastUsedAt != nil {
		t := mcpClient.Status.LastUsedAt.Time
		resp.LastUsedAt = &t
	}
	return resp
}
