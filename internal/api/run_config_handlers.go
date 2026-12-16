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
	"fmt"
	"net/http"
	"strings"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/groupauth"
)

// GetScenarioRunConfig handles GET /api/v1/scenarios/run/{scenarioRunName}/config
// Returns full configuration to admins and callers authorized for every target.
// Partial viewers receive only shared scenario metadata and visible target names.
// intent=replay additionally checks run permission on every original target.
//
// @Summary Get scenario run configuration
// @Description Retrieve full configuration with view on every target, or a redacted shared view with access to one job; intent=replay requires run on every original target
// @Tags scenarios
// @Produce json
// @Param scenarioRunName path string true "KrknScenarioRun CR name"
// @Param intent query string false "Set to replay to authorize an atomic replay of all original targets"
// @Success 200 {object} ScenarioRunRequest "Scenario configuration"
// @Failure 400 {object} ErrorResponse "Missing scenario run name"
// @Failure 401 {object} ErrorResponse "User authentication required"
// @Failure 403 {object} ErrorResponse "Insufficient permissions"
// @Failure 404 {object} ErrorResponse "ScenarioRun not found"
// @Failure 409 {object} ErrorResponse "Original workspace is no longer available"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /scenarios/run/{scenarioRunName}/config [get]
func (h *Handler) GetScenarioRunConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx)

	// Extract scenarioRunName from URL path
	// Path format: /api/v1/scenarios/run/{scenarioRunName}/config
	trimmed := strings.TrimPrefix(r.URL.Path, ScenariosRunPath+"/")
	scenarioRunName := strings.TrimSuffix(trimmed, "/config")
	if scenarioRunName == "" {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Scenario run name is required",
		})
		return
	}

	logger.V(1).Info("Scenario run config request received", "scenarioRunName", scenarioRunName)

	// Fetch KrknScenarioRun CR
	scenarioRun, err := h.getScenarioRun(ctx, scenarioRunName)
	if err != nil {
		if client.IgnoreNotFound(err) == nil {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: fmt.Sprintf("ScenarioRun '%s' not found", scenarioRunName),
			})
		} else {
			logger.Error(err, "Failed to get ScenarioRun", "scenarioRunName", scenarioRunName)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to retrieve ScenarioRun",
			})
		}
		return
	}

	// Validate RBAC permissions
	claims := auth.GetClaimsFromContext(ctx)
	if claims == nil {
		writeJSONError(w, http.StatusUnauthorized, ErrorResponse{
			Error:   "unauthorized",
			Message: "User authentication required",
		})
		return
	}

	fullView := auth.IsAdmin(ctx)
	var visibleTargets map[string][]string
	if !fullView {
		// Reading saved configuration always requires view on a cluster job.
		hasAccess, err := h.checkScenarioRunGroupAccess(ctx, claims.UserID, scenarioRun, groupauth.ActionView)
		if err != nil {
			logger.Error(err, "Failed to validate scenario run config access", "scenarioRunName", scenarioRunName)
			writeJSON(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to validate permissions"})
			return
		}
		if !hasAccess {
			writeJSONError(w, http.StatusForbidden, ErrorResponse{Error: "forbidden", Message: "You do not have permission to view this scenario run"})
			return
		}
		visible, visibleCount, total, err := h.visibleScenarioRunTargets(ctx, claims.UserID, scenarioRun)
		if err != nil {
			logger.Error(err, "Failed to resolve visible scenario targets", "scenarioRunName", scenarioRunName)
			writeJSON(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to validate permissions"})
			return
		}
		visibleTargets = visible
		fullView = total > 0 && visibleCount == total
		if r.URL.Query().Get("intent") == "replay" {
			allowed, err := h.checkScenarioRunReplayAccess(ctx, claims.UserID, scenarioRun)
			if err != nil {
				logger.Error(err, "Failed to validate scenario replay access", "scenarioRunName", scenarioRunName)
				writeJSON(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to validate replay permissions"})
				return
			}
			if !allowed {
				writeJSONError(w, http.StatusForbidden, ErrorResponse{Error: "forbidden", Message: "Replay requires run permission on every cluster in the original run"})
				return
			}
			// Run permission on every target authorizes the complete replay payload.
			fullView = true
		}
	}

	if !fullView {
		// Build the partial view from explicitly safe fields. Do not reconstruct
		// saved files, environment values, or credential references for a caller
		// who cannot view every target.
		scenario, _, err := scenarioRun.Spec.ResolveScenarioReference()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to retrieve scenario run configuration"})
			return
		}
		visibleJobs := make([]krknv1alpha1.ClusterJobStatus, 0)
		for _, job := range scenarioRun.Status.ClusterJobs {
			for _, cluster := range visibleTargets[job.ProviderName] {
				if job.ClusterName == cluster {
					visibleJobs = append(visibleJobs, job)
					break
				}
			}
		}
		writeJSON(w, http.StatusOK, struct {
			PartialView     bool                           `json:"partialView"`
			TargetRequestID string                         `json:"targetRequestId"`
			TargetClusters  map[string][]string            `json:"targetClusters"`
			Scenario        krknv1alpha1.ScenarioReference `json:"scenario"`
			ScenarioImage   string                         `json:"scenarioImage"`
			KubeconfigPath  string                         `json:"kubeconfigPath"`
			Duration        string                         `json:"duration,omitempty"`
			Environment     map[string]string              `json:"environment"`
		}{true, "", visibleTargets, scenario, scenarioRunImage(visibleJobs), "", scenarioRun.Spec.Duration, map[string]string{}})
		return
	}

	// Reconstruct payload (same as replay)
	payload, err := h.reconstructScenarioRunPayload(ctx, scenarioRun)
	if err != nil {
		logger.Error(err, "Failed to reconstruct scenario payload", "scenarioRunName", scenarioRunName)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to reconstruct scenario configuration",
		})
		return
	}

	originalWorkspace := payload.Workspace
	visibleWorkspace, err := h.visibleWorkspaceReference(ctx, payload.Workspace.reference())
	payload.Workspace = workspaceSelectionFromReference(visibleWorkspace)
	if err != nil {
		logger.Error(err, "Failed to check workspace for scenario configuration", "scenarioRunName", scenarioRunName)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to retrieve scenario run configuration"})
		return
	}
	if originalWorkspace != nil && payload.Workspace == nil {
		writeJSONError(w, http.StatusConflict, ErrorResponse{Error: "workspace_unavailable", Message: "Original workspace is no longer available for replay"})
		return
	}
	logger.Info("Scenario run config retrieved successfully",
		"scenarioRunName", scenarioRunName,
		"userID", claims.UserID)
	writeJSON(w, http.StatusOK, payload)
}

// GetGraphRunConfig handles GET /api/v1/graphruns/{graphRunName}/config
// Returns the configuration payload for a graph run, ready for replay via POST /graphruns
//
// @Summary Get graph run configuration
// @Description Retrieve graph run configuration directly by KrknGraphRun CR name
// @Tags graphruns
// @Produce json
// @Param graphRunName path string true "KrknGraphRun CR name"
// @Success 200 {object} GraphRunCreateRequest "Graph run configuration"
// @Failure 400 {object} ErrorResponse "Missing graph run name"
// @Failure 401 {object} ErrorResponse "User authentication required"
// @Failure 403 {object} ErrorResponse "Insufficient permissions"
// @Failure 404 {object} ErrorResponse "GraphRun not found"
// @Failure 409 {object} ErrorResponse "Original workspace is no longer available"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /graphruns/{graphRunName}/config [get]
func (h *Handler) GetGraphRunConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx)

	// Extract graphRunName from URL path
	// Path format: /api/v1/graphruns/{graphRunName}/config
	trimmed := strings.TrimPrefix(r.URL.Path, GraphRunsPath+"/")
	graphRunName := strings.TrimSuffix(trimmed, "/config")
	if graphRunName == "" {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Graph run name is required",
		})
		return
	}

	logger.V(1).Info("Graph run config request received", "graphRunName", graphRunName)

	// Fetch KrknGraphRun CR
	var graphRun krknv1alpha1.KrknGraphRun
	if err := h.client.Get(ctx, types.NamespacedName{
		Name:      graphRunName,
		Namespace: h.namespace,
	}, &graphRun); err != nil {
		if client.IgnoreNotFound(err) == nil {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: fmt.Sprintf("GraphRun '%s' not found", graphRunName),
			})
		} else {
			logger.Error(err, "Failed to get GraphRun", "graphRunName", graphRunName)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to retrieve GraphRun",
			})
		}
		return
	}

	// Validate RBAC permissions
	claims := auth.GetClaimsFromContext(ctx)
	if claims == nil {
		writeJSONError(w, http.StatusUnauthorized, ErrorResponse{
			Error:   "unauthorized",
			Message: "User authentication required",
		})
		return
	}

	if !auth.IsAdmin(ctx) {
		hasAccess, err := h.checkGraphRunGroupAccess(ctx, claims.UserID, &graphRun, groupauth.ActionView)
		if err != nil {
			logger.Error(err, "Failed to check graph run access", "userID", claims.UserID, "graphRunName", graphRunName)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to validate access permissions",
			})
			return
		}
		if !hasAccess {
			logger.Info("User lacks permission to view graph run config",
				"userID", claims.UserID,
				"graphRunName", graphRunName)
			writeJSONError(w, http.StatusForbidden, ErrorResponse{
				Error:   "forbidden",
				Message: "You do not have permission to view this graph run",
			})
			return
		}
	}

	// Reconstruct the creation payload from the spec
	categories, err := h.visibleRunCategoryNames(ctx, graphRun.Labels)
	if err != nil {
		logger.Error(err, "Failed to retrieve visible categories for graph replay", "graphRunName", graphRunName)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to retrieve graph run configuration",
		})
		return
	}
	visibleGraph, err := h.publicGraphWorkspaces(ctx, graphRun.Spec.Graph)
	if err != nil {
		logger.Error(err, "Failed to check workspaces for graph configuration", "graphRunName", graphRunName)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to retrieve graph run configuration"})
		return
	}
	for id, node := range graphRun.Spec.Graph {
		if node.Workspace != nil && visibleGraph[id].Workspace == nil {
			writeJSONError(w, http.StatusConflict, ErrorResponse{Error: "workspace_unavailable", Message: "Original workspace is no longer available for replay"})
			return
		}
	}
	payload := GraphRunCreateRequest{
		Graph:           visibleGraph,
		TargetRequestID: graphRun.Spec.TargetRequestID,
		TargetClusters:  graphRun.Spec.TargetClusters,
		MaxRetries:      intPtr(graphRun.Spec.MaxRetries),
		Categories:      categories,
	}
	if ref := h.replayableCloudCredentialRef(ctx, graphRun.Spec.CloudCredentialRef); ref != "" {
		payload.CloudCredentialRef = ref
	}

	logger.Info("Graph run config retrieved successfully",
		"graphRunName", graphRunName,
		"userID", claims.UserID)

	writeJSON(w, http.StatusOK, payload)
}
