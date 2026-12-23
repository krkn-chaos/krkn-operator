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
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/krkn-chaos/krknctl/pkg/config"
	"github.com/krkn-chaos/krknctl/pkg/provider"
	"github.com/krkn-chaos/krknctl/pkg/provider/factory"
	"github.com/krkn-chaos/krknctl/pkg/provider/models"
	"github.com/krkn-chaos/krknctl/pkg/typing"
	"github.com/krkn-chaos/krknctl/pkg/verify"
	routeclient "github.com/openshift/client-go/route/clientset/versioned/typed/route/v1"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/cloudcreds"
	"github.com/krkn-chaos/krkn-operator/pkg/elasticsearch"
	"github.com/krkn-chaos/krkn-operator/pkg/files"
	"github.com/krkn-chaos/krkn-operator/pkg/groupauth"
	"github.com/krkn-chaos/krkn-operator/pkg/identity"
	"github.com/krkn-chaos/krkn-operator/pkg/krknaiserver"
	"github.com/krkn-chaos/krkn-operator/pkg/registry"
	"github.com/krkn-chaos/krkn-operator/pkg/workspace"
	pb "github.com/krkn-chaos/krkn-operator/proto/dataprovider"
	"github.com/krkn-chaos/krknctl/pkg/backupstore"
)

// Package-level compiled regexes for sanitization functions.
var (
	resourceNameRegex = regexp.MustCompile(`[^a-z0-9-]`)
	runNameLabelRegex = regexp.MustCompile(`[^a-zA-Z0-9._-]`)
)

// sanitizeResourceName converts an email or identifier into a valid Kubernetes resource name.
// Kubernetes resource names must follow RFC 1123 subdomain rules:
// - Contain only lowercase alphanumeric characters, '-' or '.'
// - Start and end with an alphanumeric character
// - Maximum length of 253 characters
//
// This function:
// 1. Converts to lowercase
// 2. Replaces @ and . with -
// 3. Replaces any other invalid characters with -
// 4. Ensures it starts and ends with alphanumeric
//
// Example: "[email protected]" -> "admin-example-com"
func sanitizeResourceName(name string) string {
	// Convert to lowercase
	sanitized := strings.ToLower(name)

	// Replace @ and . with -
	sanitized = strings.ReplaceAll(sanitized, "@", "-")
	sanitized = strings.ReplaceAll(sanitized, ".", "-")

	// Replace any other invalid characters with -
	sanitized = resourceNameRegex.ReplaceAllString(sanitized, "-")

	// Remove leading/trailing dashes
	sanitized = strings.Trim(sanitized, "-")

	// Ensure maximum length (Kubernetes limit is 253, but we'll be conservative)
	if len(sanitized) > 63 {
		sanitized = sanitized[:63]
		sanitized = strings.TrimRight(sanitized, "-")
	}

	return sanitized
}

// sanitizeRunNameLabel converts a customRunName into a valid Kubernetes label value
// (max 63 chars, alphanumeric + dash/dot/underscore, must start and end with alphanumeric).
func sanitizeRunNameLabel(name string) string {
	sanitized := runNameLabelRegex.ReplaceAllString(name, "-")
	sanitized = strings.Trim(sanitized, "-_.")
	if len(sanitized) > 63 {
		sanitized = sanitized[:63]
		sanitized = strings.Trim(sanitized, "-_.")
	}
	if sanitized == "" {
		return "custom-run"
	}
	return sanitized
}

const (
	// Public catalog and definitive signature results can be stale for at most
	// one hour. Public scenario images change infrequently, so this bounds stale
	// signature state while avoiding registry and verification round-trips per request.
	publicScenarioCacheTTL = time.Hour
	// A catalog refresh runs independently of any one request, but remains bounded
	// so an upstream registry or verifier cannot hold the shared refresh indefinitely.
	publicScenarioRefreshTimeout = 5 * time.Minute
)

type publicScenarioCacheEntry struct {
	response  ScenariosResponse
	expiresAt time.Time
	valid     bool
}

type publicScenarioCache struct {
	mu    sync.Mutex
	entry publicScenarioCacheEntry
}

func (c *publicScenarioCache) get() (ScenariosResponse, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.entry.valid {
		return ScenariosResponse{}, false
	}
	if !time.Now().Before(c.entry.expiresAt) {
		c.entry = publicScenarioCacheEntry{}
		return ScenariosResponse{}, false
	}
	return cloneScenariosResponse(c.entry.response), true
}

func (c *publicScenarioCache) set(response ScenariosResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entry = publicScenarioCacheEntry{
		response:  cloneScenariosResponse(response),
		expiresAt: time.Now().Add(publicScenarioCacheTTL),
		valid:     true,
	}
}

type publicSignatureCacheEntry struct {
	status    verify.SignatureStatus
	expiresAt time.Time
}

type publicSignatureCache struct {
	mu      sync.Mutex
	entries map[string]publicSignatureCacheEntry
	flights singleflight.Group
}

func (c *publicSignatureCache) get(key string) (verify.SignatureStatus, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.entries[key]
	if !ok {
		return "", false
	}
	if !time.Now().Before(entry.expiresAt) {
		delete(c.entries, key)
		return "", false
	}
	return entry.status, true
}

func (c *publicSignatureCache) set(key string, status verify.SignatureStatus) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	for existingKey, entry := range c.entries {
		if !now.Before(entry.expiresAt) {
			delete(c.entries, existingKey)
		}
	}
	if c.entries == nil {
		c.entries = make(map[string]publicSignatureCacheEntry)
	}
	c.entries[key] = publicSignatureCacheEntry{
		status:    status,
		expiresAt: now.Add(publicScenarioCacheTTL),
	}
}

func (c *publicSignatureCache) getOrLoad(ctx context.Context, key string, load func(context.Context) (verify.SignatureStatus, error)) (verify.SignatureStatus, error) {
	if status, ok := c.get(key); ok {
		log.FromContext(ctx).Info("Public image signature cache hit", "image", key, "status", status)
		return status, nil
	}

	resultCh := c.flights.DoChan(key, func() (any, error) {
		if status, ok := c.get(key); ok {
			log.FromContext(ctx).Info("Public image signature cache hit", "image", key, "status", status)
			return status, nil
		}
		// Signature lookups are shared between requests. Detach the load from the
		// first waiter's cancellation, while keeping a fixed upper bound on it.
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publicScenarioRefreshTimeout)
		defer cancel()
		status, err := load(loadCtx)
		if err == nil && isDefinitiveSignatureStatus(status) && loadCtx.Err() == nil {
			c.set(key, status)
		}
		return status, err
	})

	var result singleflight.Result
	select {
	case <-ctx.Done():
		return verify.SignatureUnknown, ctx.Err()
	case result = <-resultCh:
	}
	if result.Err != nil {
		return verify.SignatureUnknown, result.Err
	}
	status, ok := result.Val.(verify.SignatureStatus)
	if !ok {
		return verify.SignatureUnknown, fmt.Errorf("unexpected image signature cache result type %T", result.Val)
	}
	return status, nil
}

func isDefinitiveSignatureStatus(status verify.SignatureStatus) bool {
	switch status {
	case verify.SignatureSigned, verify.SignatureUnsigned, verify.SignatureUntrusted:
		return true
	default:
		return false
	}
}

type publicSignatureCachingProvider struct {
	provider.ScenarioDataProvider
	cache *publicSignatureCache
}

func (p *publicSignatureCachingProvider) GetImageSignatureStatus(ctx context.Context, registry *models.RegistryV2, tag models.ScenarioTag) (verify.SignatureStatus, error) {
	if tag.Digest == nil || strings.TrimSpace(*tag.Digest) == "" {
		// A mutable tag can be retargeted without changing its name; do not reuse
		// trust state until the caller resolves it to an immutable digest.
		return p.ScenarioDataProvider.GetImageSignatureStatus(ctx, registry, tag)
	}
	key := "digest:" + strings.TrimSpace(*tag.Digest)
	return p.cache.getOrLoad(ctx, key, func(loadCtx context.Context) (verify.SignatureStatus, error) {
		return p.ScenarioDataProvider.GetImageSignatureStatus(loadCtx, registry, tag)
	})
}

func cloneScenariosResponse(response ScenariosResponse) ScenariosResponse {
	cloned := ScenariosResponse{Scenarios: append([]ScenarioTag(nil), response.Scenarios...)}
	for i := range cloned.Scenarios {
		if response.Scenarios[i].Digest != nil {
			digest := *response.Scenarios[i].Digest
			cloned.Scenarios[i].Digest = &digest
		}
		if response.Scenarios[i].Size != nil {
			size := *response.Scenarios[i].Size
			cloned.Scenarios[i].Size = &size
		}
		if response.Scenarios[i].LastModified != nil {
			lastModified := *response.Scenarios[i].LastModified
			cloned.Scenarios[i].LastModified = &lastModified
		}
	}
	return cloned
}

type scenarioCatalogError struct {
	operation string
	message   string
	err       error
}

func (e *scenarioCatalogError) Error() string {
	return fmt.Sprintf("%s: %v", e.operation, e.err)
}

func (e *scenarioCatalogError) Unwrap() error {
	return e.err
}

// Handler contains the dependencies for API handlers
type Handler struct {
	client                     client.Client
	krknAIRunReader            client.Reader
	identityReader             client.Reader
	providerStore              *identityProviderStore
	identityProviderMutationMu sync.Mutex
	clientset                  kubernetes.Interface
	namespace                  string
	componentNamespace         string
	grpcServerAddr             string
	secretManager              *auth.SecretManager
	groupDirectories           map[string]identity.GroupDirectory
	externalIdentityChecker    auth.ExternalIdentityChecker
	userStatusChecker          auth.UserStatusChecker
	artifactClient             *krknaiserver.Client
	krknAIEnabled              bool
	backupHandler              *backupHandler
	baseCtx                    context.Context
	baseCancel                 context.CancelFunc
	// scenarioProviderFactory is injectable for API tests; production handlers
	// use the krknctl-backed factory assigned by NewHandler.
	scenarioProviderFactory      func(provider.Mode) (provider.ScenarioDataProvider, error)
	publicScenarios              publicScenarioCache
	publicSignatures             publicSignatureCache
	publicScenarioFlights        singleflight.Group
	rollbackDigestResolver       func(context.Context, bool, *models.RegistryV2) (string, error)
	rollbackImages               rollbackImageCache
	visualizeRouteURL            func(context.Context, string, string, string) (string, error)
	visualizeTargetClientFactory func(context.Context, string) (client.Client, error)
	// visualizeRouteClientFactory is injectable for API tests; production
	// handlers build an OpenShift route client from the rest config.
	visualizeRouteClientFactory  func() (routeclient.RouteV1Interface, error)
	rollbackInspectorImage       string
	rollbackInspectorPullSecrets string
	// esClient is a long-lived, connection-pooling client shared across all
	// telemetry queries so transports are reused rather than allocated per
	// request.
	esClient *elasticsearch.Client
}

// KrknAIServiceConfig supplies installation-level feature state and artifact credentials.
// Disabled installations may retain service access for existing runs and results.
type KrknAIServiceConfig struct {
	Enabled bool
	URL     string
	Token   string
}

// NewHandler creates a new Handler.
// Call Shutdown() during server teardown to cancel in-flight background jobs.
func NewHandler(k8sClient client.Client, clientset kubernetes.Interface, namespace string, grpcServerAddr string, secretManager *auth.SecretManager, krknAI KrknAIServiceConfig, dynamicClient dynamic.Interface) *Handler {
	return newHandler(k8sClient, clientset, namespace, grpcServerAddr, secretManager, krknAI, dynamicClient, nil, nil)
}

func newHandler(k8sClient client.Client, clientset kubernetes.Interface, namespace string, grpcServerAddr string, secretManager *auth.SecretManager, krknAI KrknAIServiceConfig, dynamicClient dynamic.Interface, backupStore backupstore.Store, backupStoreErr error) *Handler {
	bgCtx, bgCancel := context.WithCancel(context.Background())
	return &Handler{
		client:                       k8sClient,
		krknAIRunReader:              k8sClient,
		identityReader:               k8sClient,
		providerStore:                newIdentityProviderStore(k8sClient, namespace),
		clientset:                    clientset,
		namespace:                    namespace,
		grpcServerAddr:               grpcServerAddr,
		secretManager:                secretManager,
		groupDirectories:             make(map[string]identity.GroupDirectory),
		artifactClient:               krknaiserver.New(krknAI.URL, krknAI.Token),
		krknAIEnabled:                krknAI.Enabled,
		backupHandler:                newBackupHandler(namespace, dynamicClient, backupStore, backupStoreErr),
		baseCtx:                      bgCtx,
		baseCancel:                   bgCancel,
		scenarioProviderFactory:      createScenarioProvider,
		rollbackInspectorImage:       os.Getenv("KRKN_ROLLBACK_INSPECTOR_IMAGE"),
		rollbackInspectorPullSecrets: os.Getenv("KRKN_ROLLBACK_INSPECTOR_PULL_SECRETS"),
		esClient:                     elasticsearch.NewClient(),
	}
}

// Shutdown cancels all in-flight background jobs.
func (h *Handler) Shutdown() {
	if h.baseCancel != nil {
		h.baseCancel()
	}
	if h.backupHandler != nil {
		h.backupHandler.Shutdown()
	}
}

// getTokenGenerator creates a TokenGenerator for JWT validation (used for WebSocket auth)
// It uses the same JWT secret as the HTTP middleware via SecretManager
func (h *Handler) getTokenGenerator() (*auth.TokenGenerator, error) {
	tokenGen, err := h.secretManager.GetTokenGenerator()
	if err != nil {
		return nil, fmt.Errorf("failed to get token generator from SecretManager: %w", err)
	}
	return tokenGen, nil
}

// GetClusters handles GET /api/v1/clusters endpoint
// It fetches the KrknTargetRequest CR by the provided ID and returns the target data
//
// @Summary List available clusters
// @Description Get the list of target clusters from a KrknTargetRequest by ID
// @Tags clusters
// @Produce json
// @Param id query string true "KrknTargetRequest ID"
// @Success 200 {object} ClustersResponse "List of clusters by provider"
// @Failure 400 {object} ErrorResponse "Missing or invalid ID parameter"
// @Failure 404 {object} ErrorResponse "Target request not found"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /clusters [get]
func (h *Handler) GetClusters(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "id parameter is required",
		})
		return
	}

	// Fetch the KrknTargetRequest CR
	var targetRequest krknv1alpha1.KrknTargetRequest
	err := h.client.Get(ctx, types.NamespacedName{
		Name:      id,
		Namespace: h.namespace,
	}, &targetRequest)

	if err != nil {
		if client.IgnoreNotFound(err) == nil {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: "KrknTargetRequest with id '" + id + "' not found",
			})
		} else {
			log.FromContext(ctx).Error(err, "Failed to fetch KrknTargetRequest", "id", id)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to fetch KrknTargetRequest",
			})
		}
		return
	}

	// Check if the request is completed
	if targetRequest.Status.Status != "Completed" {
		writeJSONError(w, http.StatusNotFound, ErrorResponse{
			Error:   "not_found",
			Message: "KrknTargetRequest with id '" + id + "' is not completed",
		})
		return
	}

	// Filter clusters based on user permissions
	// Admins see all clusters, regular users see only clusters they have 'run' permission for
	// (this endpoint is used to select clusters for running scenarios)
	targetData := targetRequest.Status.TargetData

	claims := auth.GetClaimsFromContext(ctx)
	if claims != nil && !auth.IsAdmin(ctx) {
		// Regular user: filter by group permissions (requires 'run' permission)
		filteredData, err := groupauth.FilterClustersByPermission(
			ctx,
			h.client,
			claims.UserID,
			h.namespace,
			targetData,
			groupauth.ActionRun,
		)
		if err != nil {
			log.FromContext(ctx).Error(err, "Failed to filter clusters by permission", "userID", claims.UserID)
			// Continue with empty result rather than failing
			filteredData = map[string][]krknv1alpha1.ClusterTarget{}
		}
		targetData = filteredData
	}

	// Return the target data (filtered for regular users, unfiltered for admins)
	response := ClustersResponse{
		TargetData: targetData,
		Status:     targetRequest.Status.Status,
	}

	writeJSON(w, http.StatusOK, response)
}

// GetNodes handles GET /api/v1/nodes endpoint
// Supports both new and legacy parameter formats:
// - New: ?targetUUID=<uuid>
// - Legacy: ?id=<targetRequestId>&cluster-name=<clusterName>
// GetNodes handles GET /api/v1/nodes
// Gets cluster nodes from a target
//
// @Summary Get cluster nodes
// @Description Get list of nodes from a cluster target (supports both KrknOperatorTarget UUID and legacy KrknTargetRequest ID)
// @Tags clusters
// @Produce json
// @Param targetUUID query string false "KrknOperatorTarget UUID (new API)"
// @Param id query string false "KrknTargetRequest ID (legacy)"
// @Param operator-name query string false "Target provider name, required when cluster names overlap"
// @Param cluster-name query string false "Cluster name (legacy, required with id)"
// @Success 200 {object} object "List of nodes"
// @Failure 400 {object} ErrorResponse "Missing or invalid parameters"
// @Failure 404 {object} ErrorResponse "Target not found"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /nodes [get]
func (h *Handler) GetNodes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// New parameter (KrknOperatorTarget)
	targetUUID := r.URL.Query().Get("targetUUID")

	// Legacy parameters (KrknTargetRequest)
	id := r.URL.Query().Get("id")
	clusterName := r.URL.Query().Get("cluster-name")
	operatorName := r.URL.Query().Get("operator-name")

	// Validate that at least one set of parameters is provided
	if targetUUID == "" && (id == "" || clusterName == "") {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Either targetUUID (new) or id+cluster-name (legacy) parameters are required",
		})
		return
	}

	// Check user permissions (group-based access control)
	// Admins bypass validation, regular users must have 'view' permission on the cluster
	claims := auth.GetClaimsFromContext(ctx)
	if claims != nil && !auth.IsAdmin(ctx) {
		// Get cluster API URL for permission check
		clusterAPIURL, err := h.getClusterAPIURL(ctx, targetUUID, id, operatorName, clusterName)
		if err != nil {
			if errors.Is(err, errAmbiguousClusterProvider) {
				writeJSONError(w, http.StatusBadRequest, ErrorResponse{
					Error:   "ambiguous_cluster",
					Message: err.Error(),
				})
				return
			}
			log.FromContext(ctx).Error(err, "Failed to get cluster API URL for permission check")
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to validate cluster permissions",
			})
			return
		}

		// Check if user has 'view' permission on this cluster
		hasPermission, err := groupauth.HasClusterPermission(
			ctx,
			h.client,
			claims.UserID,
			h.namespace,
			clusterAPIURL,
			groupauth.ActionView,
		)
		if err != nil {
			log.FromContext(ctx).Error(err, "Failed to check cluster permissions", "userID", claims.UserID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to validate access permissions",
			})
			return
		}

		if !hasPermission {
			log.FromContext(ctx).Info("User lacks permission to view nodes on cluster",
				"userID", claims.UserID,
				"clusterAPIURL", clusterAPIURL,
			)
			writeJSONError(w, http.StatusForbidden, ErrorResponse{
				Error:   "forbidden",
				Message: "You do not have permission to view nodes on this cluster",
			})
			return
		}
	}

	// Get kubeconfig using unified helper function
	kubeconfigBase64, err := h.getKubeconfig(ctx, targetUUID, id, operatorName, clusterName)
	if err != nil {
		if errors.Is(err, errAmbiguousClusterProvider) {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "ambiguous_cluster",
				Message: err.Error(),
			})
			return
		}
		if client.IgnoreNotFound(err) == nil || strings.Contains(err.Error(), "not found") {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: err.Error(),
			})
			return
		}
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: err.Error(),
		})
		return
	}

	// Call gRPC service to get nodes
	nodes, err := h.callGetNodesGRPC(kubeconfigBase64)
	if err != nil {
		log.FromContext(ctx).Error(err, "Failed to get nodes from gRPC service")
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to get nodes from gRPC service",
		})
		return
	}

	// Return the list of nodes
	response := NodesResponse{
		Nodes: nodes,
	}

	writeJSON(w, http.StatusOK, response)
}

// HealthCheck handles GET /api/v1/health endpoint
//
// @Summary Health check
// @Description Check if the operator API is healthy and responding
// @Tags health
// @Produce json
// @Success 200 {object} HealthResponse "API is healthy"
// @Security BearerAuth
// @Router /health [get]
func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, HealthResponse{
		Status:                       "healthy",
		ScenarioRunBaselineSupported: true,
	})
}

// GetTargetByUUID handles GET /api/v1/targets/{uuid} endpoint (legacy - checks KrknTargetRequest status)
// This endpoint checks the status of a KrknTargetRequest CR created by krkn-operator-acm
//
// @Summary Get target by UUID
// @Description Get target request status and cluster information by UUID (legacy KrknTargetRequest API)
// @Tags targets
// @Produce json
// @Param uuid path string true "Target UUID"
// @Success 200 {object} object "Target status and clusters"
// @Failure 400 {object} ErrorResponse "Invalid UUID"
// @Failure 404 {object} ErrorResponse "Target not found"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /targets/{uuid} [get]
func (h *Handler) GetTargetByUUID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uuid, err := extractPathSuffix(r.URL.Path, TargetsPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "UUID " + err.Error(),
		})
		return
	}

	var targetRequest krknv1alpha1.KrknTargetRequest
	if err := h.client.Get(ctx, types.NamespacedName{
		Name:      uuid,
		Namespace: h.namespace,
	}, &targetRequest); err != nil {
		if client.IgnoreNotFound(err) == nil {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: "Target not found",
			})
		} else {
			log.FromContext(ctx).Error(err, "Failed to fetch KrknTargetRequest", "uuid", uuid)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to fetch KrknTargetRequest",
			})
		}
		return
	}

	if targetRequest.Status.Status != "Completed" {
		w.WriteHeader(http.StatusAccepted)
	} else {
		w.WriteHeader(http.StatusOK)
	}
}

// PostTarget handles POST /api/v1/targets endpoint (legacy - creates KrknTargetRequest)
// This endpoint triggers the krkn-operator-acm to discover and return target clusters
//
// @Summary Create target request
// @Description Create a KrknTargetRequest to trigger cluster discovery by krkn-operator-acm (legacy API)
// @Tags targets
// @Accept json
// @Produce json
// @Success 201 {object} object "Target request created with UUID"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /targets [post]
func (h *Handler) PostTarget(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	// Generate a new UUID
	newUUID := uuid.New().String()

	// Extract user claims for ownership tracking
	claims := auth.GetClaimsFromContext(ctx)

	// Build labels with owner tracking
	labels := make(map[string]string)
	if claims != nil {
		ownerLabel, err := groupauth.SanitizeUserIDForLabel(claims.UserID)
		if err != nil {
			log.FromContext(ctx).Error(err, "Failed to sanitize user ID for owner label", "userID", claims.UserID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to process user identity",
			})
			return
		}
		labels["krkn.krkn-chaos.dev/owner-user"] = ownerLabel
	}

	// Create a new KrknTargetRequest CR
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      newUUID,
			Namespace: h.namespace,
			Labels:    labels,
		},
		Spec: krknv1alpha1.KrknTargetRequestSpec{
			UUID: newUUID,
		},
	}

	// Create the CR in the cluster
	err := h.client.Create(ctx, targetRequest)
	if err != nil {
		log.FromContext(ctx).Error(err, "Failed to create KrknTargetRequest", "uuid", newUUID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to create KrknTargetRequest",
		})
		return
	}

	// Return 202 Accepted with the UUID
	response := map[string]string{
		"uuid": newUUID,
	}
	writeJSON(w, http.StatusAccepted, response)
}

// DeleteTargetByUUID handles DELETE /api/v1/targets/{uuid} endpoint
// It deletes a KrknTargetRequest resource by UUID
// Authorization: Admin can delete any resource, owner can delete their own
//
// @Summary Delete target by UUID
// @Description Delete a KrknTargetRequest resource by UUID. Admins can delete any, users can delete their own.
// @Tags targets
// @Produce json
// @Param uuid path string true "Target UUID"
// @Success 200 {object} object "Target deleted successfully"
// @Failure 400 {object} ErrorResponse "Invalid UUID"
// @Failure 403 {object} ErrorResponse "Insufficient permissions"
// @Failure 409 {object} ErrorResponse "Target request is referenced by a Krkn-AI config or run"
// @Failure 404 {object} ErrorResponse "Target not found"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /targets/{uuid} [delete]
func (h *Handler) DeleteTargetByUUID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx).WithName("delete-target")

	// Extract UUID from path
	uuid, err := extractPathSuffix(r.URL.Path, TargetsPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "UUID " + err.Error(),
		})
		return
	}

	logger.Info("Deleting KrknTargetRequest", "uuid", uuid)

	// Fetch the KrknTargetRequest to verify it exists
	var targetRequest krknv1alpha1.KrknTargetRequest
	if err := h.client.Get(ctx, types.NamespacedName{
		Name:      uuid,
		Namespace: h.namespace,
	}, &targetRequest); err != nil {
		if client.IgnoreNotFound(err) == nil {
			logger.Info("KrknTargetRequest not found", "uuid", uuid)
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: "KrknTargetRequest with UUID '" + uuid + "' not found",
			})
		} else {
			logger.Error(err, "Failed to get KrknTargetRequest", "uuid", uuid)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to get KrknTargetRequest",
			})
		}
		return
	}

	// Non-admin users may delete only their own request.
	if !auth.IsAdmin(ctx) {
		claims := auth.GetClaimsFromContext(ctx)
		if claims == nil {
			writeJSONError(w, http.StatusUnauthorized, ErrorResponse{
				Error:   "unauthorized",
				Message: "No authentication claims found",
			})
			return
		}

		ownerLabel := targetRequest.Labels["krkn.krkn-chaos.dev/owner-user"]
		currentUserSanitized, err := groupauth.SanitizeUserIDForLabel(claims.UserID)
		if err != nil {
			logger.Error(err, "Failed to sanitize user ID for owner comparison", "userID", claims.UserID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to process user identity",
			})
			return
		}
		if ownerLabel != currentUserSanitized {
			logger.Info("Denying delete - user is not the owner", "uuid", uuid, "userID", claims.UserID, "owner", ownerLabel)
			writeJSONError(w, http.StatusForbidden, ErrorResponse{
				Error:   "forbidden",
				Message: "You can only delete resources you created",
			})
			return
		}
	}

	referenced, err := h.krknAITargetReferenced(ctx, uuid)
	if err != nil {
		logger.Error(err, "Failed to check Krkn-AI references", "uuid", uuid)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to check target references",
		})
		return
	}
	if referenced {
		writeJSONError(w, http.StatusConflict, ErrorResponse{
			Error:   "conflict",
			Message: "Target request is referenced by a Krkn-AI config or run, or its use cannot be verified while Krkn-AI is disabled",
		})
		return
	}

	if err := h.client.Delete(ctx, &targetRequest); err != nil {
		logger.Error(err, "Failed to delete KrknTargetRequest", "uuid", uuid)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to delete KrknTargetRequest",
		})
		return
	}
	logger.Info("Successfully deleted KrknTargetRequest", "uuid", uuid)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) krknAITargetReferenced(ctx context.Context, requestID string) (bool, error) {
	var configMaps corev1.ConfigMapList
	if err := h.client.List(ctx, &configMaps, client.InNamespace(h.namespace)); err != nil {
		return false, err
	}
	for i := range configMaps.Items {
		configMap := &configMaps.Items[i]
		if configMap.Labels[files.FilePurposeLabel] == files.FilePurposeKrknAIConfig &&
			configMap.Annotations[files.KrknAIConfigTargetRequestAnnotation] == requestID {
			return true, nil
		}
	}

	if !h.krknAIEnabled {
		// Without permission to list KrknAIRuns, usage cannot be proven absent.
		// Conservatively prevent target deletion while Krkn-AI is disabled,
		// unless the API server confirms the KrknAIRun kind is not served: then
		// no run can exist. Any other answer (served kind, discovery error)
		// keeps the target protected.
		return !h.krknAIRunKindNotServed(), nil
	}

	var runs krknv1alpha1.KrknAIRunList
	if err := h.client.List(ctx, &runs, client.InNamespace(h.namespace)); err != nil {
		return false, err
	}
	for i := range runs.Items {
		if runs.Items[i].Spec.TargetRequestID == requestID {
			return true, nil
		}
	}
	return false, nil
}

// krknAIRunKindNotServed reports whether the API server confirmed, through the
// client's RESTMapper, that the KrknAIRun kind is not served. This needs no list
// permission. Only a no-match error counts; every other error returns false.
func (h *Handler) krknAIRunKindNotServed() bool {
	_, err := h.client.RESTMapper().RESTMapping(
		schema.GroupKind{Group: krknv1alpha1.GroupVersion.Group, Kind: "KrknAIRun"},
		krknv1alpha1.GroupVersion.Version,
	)
	// ErrResourceDiscoveryFailed means discovery was incomplete. It can wrap a
	// no-match error, so it must be checked before IsNoMatchError.
	var discoveryErr *apiutil.ErrResourceDiscoveryFailed
	if errors.As(err, &discoveryErr) {
		return false
	}
	return meta.IsNoMatchError(err)
}

// TargetsHandler handles GET, POST, and DELETE for /api/v1/targets endpoints
// It routes to the appropriate handler based on the HTTP method
func (h *Handler) TargetsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		h.GetTargetByUUID(w, r)
	} else if r.Method == http.MethodPost {
		h.PostTarget(w, r)
	} else if r.Method == http.MethodDelete {
		h.DeleteTargetByUUID(w, r)
	} else {
		writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
			Error:   "method_not_allowed",
			Message: "Only GET, POST, and DELETE methods are allowed",
		})
	}
}

// convertInputFields converts krknctl InputField models to API InputFieldResponse format.
// This ensures Type fields are serialized as strings instead of int64 enums.
func convertInputFields(fields []typing.InputField) []InputFieldResponse {
	result := make([]InputFieldResponse, 0, len(fields))
	for _, field := range fields {
		variable := field.Variable
		if field.Type == typing.Group && variable == nil {
			variable = field.Name
		}
		result = append(result, InputFieldResponse{
			Name:              field.Name,
			ShortDescription:  field.ShortDescription,
			Description:       field.Description,
			Variable:          variable,
			TriggerType:       triggerTypeForField(variable),
			Requires:          field.Requires,
			Type:              field.Type.String(),
			Default:           field.Default,
			Validator:         field.Validator,
			ValidationMessage: field.ValidationMessage,
			Separator:         field.Separator,
			AllowedValues:     field.AllowedValues,
			Required:          field.Required,
			MountPath:         field.MountPath,
			MutuallyExcludes:  field.MutuallyExcludes,
			Secret:            field.Secret,
			Group:             field.Group,
			ClusterObject:     field.ClusterObject,
		})
	}
	return result
}

// triggerTypeForField supplies trigger field metadata while the operator's
// pinned krknctl version does not yet expose InputField.TriggerType.
func triggerTypeForField(variable *string) *string {
	if variable == nil {
		return nil
	}
	var triggerType string
	switch {
	case *variable == "TRIGGER_COMMAND", *variable == "TRIGGER_EXPECTED_RC":
		triggerType = "command"
	case strings.HasPrefix(*variable, "TRIGGER_HTTP_"):
		triggerType = "http"
	case strings.HasPrefix(*variable, "TRIGGER_K8S_"):
		triggerType = "k8s"
	case strings.HasPrefix(*variable, "TRIGGER_PROM_"):
		triggerType = "prometheus"
	default:
		return nil
	}
	return &triggerType
}

// maskToken redacts the middle of a sensitive token string for safe logging.
// It preserves the first 10 and last 10 characters, replacing the rest with "...".
// Tokens 20 characters or shorter are fully masked as "***".
func maskToken(token string) string {
	if len(token) <= 20 {
		return "***"
	}
	return token[:10] + "..." + token[len(token)-10:]
}

// sensitiveHeaders lists request headers that carry credentials and must never
// be logged in full. Values are redacted via maskToken by sanitizeHeaders.
var sensitiveHeaders = map[string]struct{}{
	"Sec-Websocket-Protocol": {}, // carries "access_token.<jwt>" for WebSocket auth
	"Authorization":          {}, // bearer/basic credentials
	"Cookie":                 {}, // session cookies
}

// sanitizeHeaders returns a copy of the given headers safe for logging, with the
// values of any credential-bearing headers (see sensitiveHeaders) masked. The
// original header map is never mutated. Header name matching is case-insensitive
// because http.Header canonicalizes keys (e.g. "Sec-WebSocket-Protocol").
func sanitizeHeaders(h http.Header) http.Header {
	sanitized := make(http.Header, len(h))
	for name, values := range h {
		if _, sensitive := sensitiveHeaders[http.CanonicalHeaderKey(name)]; sensitive {
			masked := make([]string, len(values))
			for i, v := range values {
				masked[i] = maskToken(v)
			}
			sanitized[name] = masked
			continue
		}
		sanitized[name] = values
	}
	return sanitized
}

// writeJSON writes a JSON response with the given status code
func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		logger := log.Log.WithName("api")
		logger.Error(err, "Failed to encode JSON response")
	}
}

// writeJSONError writes a JSON error response with the given status code.
//
// For 5xx statuses it emits a generic server-error log so failures are never
// silently swallowed. Callers that have already logged the underlying error
// (with the real error value and request context) must use writeJSON instead of
// writeJSONError to avoid duplicate log entries for the same failure.
func writeJSONError(w http.ResponseWriter, status int, err ErrorResponse) {
	// Log internal server errors for debugging
	if status >= 500 {
		logger := log.Log.WithName("api")
		logger.Error(fmt.Errorf("%s", err.Message), "Internal server error", "error_code", err.Error, "status", status)
	}
	writeJSON(w, status, err)
}

// callGetNodesGRPC calls the data provider gRPC service to get nodes
func (h *Handler) callGetNodesGRPC(kubeconfigBase64 string) ([]string, error) {
	// Create gRPC connection
	// NOTE: insecure.NewCredentials() is acceptable here because the gRPC data provider
	// runs as a sidecar container within the same pod, communicating over localhost.
	// For cross-node or external gRPC communication, TLS credentials must be used instead.
	conn, err := grpc.NewClient(
		h.grpcServerAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	// Create context with timeout for RPC call
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Create client
	grpcClient := pb.NewDataProviderServiceClient(conn)

	// Call GetNodes RPC
	req := &pb.GetNodesRequest{
		KubeconfigBase64: kubeconfigBase64,
	}

	resp, err := grpcClient.GetNodes(ctx, req)
	if err != nil {
		return nil, err
	}

	return resp.Nodes, nil
}

// parseRegistryRequest parses and validates the registry request from the HTTP body.
// Returns the registry configuration, provider mode, and any error.
func (h *Handler) parseRegistryRequest(r *http.Request) (*models.RegistryV2, provider.Mode, error) {
	ctx := r.Context()

	// Empty request body → use default quay.io
	if r.ContentLength == 0 {
		return nil, provider.Quay, nil
	}

	var req ScenariosRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, provider.Quay, fmt.Errorf("invalid request body: %w", err)
	}

	// Check for named registry
	if req.RegistryName != nil && *req.RegistryName != "" {
		// Load registry secret
		secret, err := h.loadRegistrySecret(ctx, *req.RegistryName)
		if err != nil {
			return nil, provider.Quay, fmt.Errorf("registry '%s' not found", *req.RegistryName)
		}

		// Check user access
		if !h.canAccessRegistry(ctx, secret) {
			return nil, provider.Quay, fmt.Errorf("access denied to registry '%s'", *req.RegistryName)
		}

		// Extract RegistryV2 from secret
		registryV2, err := registry.ExtractRegistryV2FromSecret(secret)
		if err != nil {
			return nil, provider.Quay, fmt.Errorf("invalid registry secret: %w", err)
		}

		return registryV2, provider.Private, nil
	}

	// No registry specified → use default quay.io
	return nil, provider.Quay, nil
}

// createScenarioProvider creates and returns a scenario provider instance.
// Returns an error if config loading or provider creation fails.
func createScenarioProvider(mode provider.Mode) (provider.ScenarioDataProvider, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to load krknctl config: %w", err)
	}

	providerFactory := factory.NewProviderFactory(&cfg)
	scenarioProvider := providerFactory.NewInstance(mode)
	if scenarioProvider == nil {
		return nil, fmt.Errorf("failed to create scenario provider")
	}

	return scenarioProvider, nil
}

// scenarioProviderOrDefault returns the injectable scenario provider factory,
// falling back to the production krknctl-backed factory when unset (e.g. in
// handlers built directly as struct literals in tests).
func (h *Handler) scenarioProviderOrDefault() func(provider.Mode) (provider.ScenarioDataProvider, error) {
	if h.scenarioProviderFactory == nil {
		return createScenarioProvider
	}
	return h.scenarioProviderFactory
}

// PostScenarios handles POST /api/v1/scenarios endpoint
// It returns the list of available krkn scenarios from quay.io or a private registry
//
// @Summary List available scenarios
// @Description Get list of available chaos scenarios from container registry (Quay.io or private registry)
// @Tags scenarios
// @Accept json
// @Produce json
// @Param registry body object false "Registry configuration (optional for private registries)"
// @Success 200 {object} ScenariosResponse "List of available scenarios"
// @Failure 400 {object} ErrorResponse "Invalid registry configuration"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /scenarios [post]
func (h *Handler) PostScenarios(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	registry, mode, err := h.parseRegistryRequest(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: err.Error(),
		})
		return
	}

	// For API calls: if Token is set (token auth), clear Username/Password to force Bearer auth
	// Username/Password are only for image pull, not for API calls
	apiRegistry := registry
	if registry != nil && registry.Token != nil {
		apiRegistry = &models.RegistryV2{
			RegistryURL:        registry.RegistryURL,
			ScenarioRepository: registry.ScenarioRepository,
			Token:              registry.Token,
			SkipTLS:            registry.SkipTLS,
			Insecure:           registry.Insecure,
			// Username and Password intentionally nil for token-based API auth
		}
	}

	providerFactory := h.scenarioProviderOrDefault()

	if mode == provider.Quay {
		if ctx.Err() != nil {
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to verify scenario image signatures",
			})
			return
		}
		response, err := h.loadPublicScenarioCatalog(ctx, providerFactory, mode, apiRegistry)
		if err != nil {
			if ctx.Err() == nil {
				writeScenarioCatalogError(w, ctx, err)
			}
			return
		}
		writeJSON(w, http.StatusOK, response)
		return
	}

	scenarioProvider, err := providerFactory(mode)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: err.Error(),
		})
		return
	}

	response, _, err := fetchScenarioCatalog(ctx, scenarioProvider, apiRegistry)
	if err != nil {
		writeScenarioCatalogError(w, ctx, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) loadPublicScenarioCatalog(ctx context.Context, providerFactory func(provider.Mode) (provider.ScenarioDataProvider, error), mode provider.Mode, registry *models.RegistryV2) (ScenariosResponse, error) {
	if response, ok := h.publicScenarios.get(); ok {
		log.FromContext(ctx).Info("Public scenario catalog cache hit", "scenarioCount", len(response.Scenarios))
		return response, nil
	}

	resultCh := h.publicScenarioFlights.DoChan("public-scenario-catalog", func() (any, error) {
		if response, ok := h.publicScenarios.get(); ok {
			log.FromContext(ctx).Info("Public scenario catalog cache hit", "scenarioCount", len(response.Scenarios))
			return response, nil
		}

		refreshBase := h.baseCtx
		if refreshBase == nil {
			refreshBase = context.Background()
		}
		// This refresh is shared by all waiters, so it must outlive any one
		// request disconnect; publicScenarioRefreshTimeout bounds its lifetime.
		refreshCtx, cancel := context.WithTimeout(refreshBase, publicScenarioRefreshTimeout)
		defer cancel()

		scenarioProvider, err := providerFactory(mode)
		if err != nil {
			return nil, &scenarioCatalogError{
				operation: "Failed to create scenario provider",
				message:   err.Error(),
				err:       err,
			}
		}

		signatureProvider := &publicSignatureCachingProvider{
			ScenarioDataProvider: scenarioProvider,
			cache:                &h.publicSignatures,
		}
		response, cacheable, err := fetchScenarioCatalog(refreshCtx, signatureProvider, registry)
		if err != nil {
			return nil, err
		}
		if cacheable {
			h.publicScenarios.set(response)
		}
		return response, nil
	})

	select {
	case <-ctx.Done():
		return ScenariosResponse{}, ctx.Err()
	case result := <-resultCh:
		if result.Err != nil {
			return ScenariosResponse{}, result.Err
		}
		response, ok := result.Val.(ScenariosResponse)
		if !ok {
			return ScenariosResponse{}, fmt.Errorf("unexpected public scenario cache result type %T", result.Val)
		}
		return response, nil
	}
}

func fetchScenarioCatalog(ctx context.Context, scenarioProvider provider.ScenarioDataProvider, registry *models.RegistryV2) (ScenariosResponse, bool, error) {
	scenarioTags, err := getRegistryImagesWithContext(ctx, scenarioProvider, registry)
	if err != nil {
		return ScenariosResponse{}, false, &scenarioCatalogError{
			operation: "Failed to get scenarios from registry",
			message:   "Failed to get scenarios from registry",
			err:       err,
		}
	}
	if err := ctx.Err(); err != nil {
		return ScenariosResponse{}, false, &scenarioCatalogError{
			operation: "Timed out while getting scenarios from registry",
			message:   "Failed to get scenarios from registry",
			err:       err,
		}
	}
	cacheable := true
	if scenarioTags != nil {
		statuses, err := provider.VerifyImageSignatures(ctx, scenarioProvider, registry, *scenarioTags)
		if err != nil {
			return ScenariosResponse{}, false, &scenarioCatalogError{
				operation: "Failed to verify scenario image signatures",
				message:   "Failed to verify scenario image signatures",
				err:       err,
			}
		}
		if len(statuses) != len(*scenarioTags) {
			return ScenariosResponse{}, false, &scenarioCatalogError{
				operation: "Signature verification returned an unexpected number of statuses",
				message:   "Failed to verify scenario image signatures",
				err:       fmt.Errorf("got %d signature statuses for %d scenario tags", len(statuses), len(*scenarioTags)),
			}
		}
		for i := range *scenarioTags {
			(*scenarioTags)[i].SignatureStatus = string(statuses[i])
			if !isDefinitiveSignatureStatus(statuses[i]) {
				cacheable = false
			}
			if (*scenarioTags)[i].Digest == nil || strings.TrimSpace(*(*scenarioTags)[i].Digest) == "" {
				cacheable = false
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return ScenariosResponse{}, false, &scenarioCatalogError{
			operation: "Timed out while verifying scenario image signatures",
			message:   "Failed to verify scenario image signatures",
			err:       err,
		}
	}

	scenarios, complete := filterScenariosByIsAScenarioComplete(ctx, scenarioProvider, scenarioTags, registry)
	if err := ctx.Err(); err != nil {
		return ScenariosResponse{}, false, &scenarioCatalogError{
			operation: "Timed out while getting scenario details",
			message:   "Failed to get scenarios from registry",
			err:       err,
		}
	}
	return ScenariosResponse{Scenarios: scenarios}, cacheable && complete, nil
}

type registryImagesResult struct {
	tags *[]models.ScenarioTag
	err  error
}

func getRegistryImagesWithContext(ctx context.Context, scenarioProvider provider.ScenarioDataProvider, registry *models.RegistryV2) (*[]models.ScenarioTag, error) {
	resultCh := make(chan registryImagesResult, 1)
	go func() {
		tags, err := scenarioProvider.GetRegistryImages(registry)
		resultCh <- registryImagesResult{tags: tags, err: err}
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-resultCh:
		return result.tags, result.err
	}
}

func writeScenarioCatalogError(w http.ResponseWriter, ctx context.Context, err error) {
	var catalogErr *scenarioCatalogError
	if errors.As(err, &catalogErr) {
		log.FromContext(ctx).Error(catalogErr.err, catalogErr.operation)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: catalogErr.message,
		})
		return
	}

	log.FromContext(ctx).Error(err, "Failed to load scenario catalog")
	writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
		Error:   "internal_error",
		Message: "Failed to get scenarios from registry",
	})
}

// maxConcurrentDetailFetches limits how many GetScenarioDetail calls run in parallel
// to avoid overwhelming the upstream registry.
const maxConcurrentDetailFetches = 10

func (h *Handler) getScenarioSignatureStatus(ctx context.Context, mode provider.Mode, scenarioProvider provider.ScenarioDataProvider, registry *models.RegistryV2, tag models.ScenarioTag, scenarioName string) string {
	if mode == provider.Quay {
		scenarioProvider = &publicSignatureCachingProvider{
			ScenarioDataProvider: scenarioProvider,
			cache:                &h.publicSignatures,
		}
	}
	return getScenarioSignatureStatus(ctx, scenarioProvider, registry, tag, scenarioName)
}

func getScenarioSignatureStatus(ctx context.Context, scenarioProvider provider.ScenarioDataProvider, registry *models.RegistryV2, tag models.ScenarioTag, scenarioName string) string {
	status, err := scenarioProvider.GetImageSignatureStatus(ctx, registry, tag)
	if err != nil || status == "" {
		if err != nil {
			log.FromContext(ctx).V(1).Info("Failed to verify scenario image signature", "scenarioName", scenarioName, "error", err)
		}
		return string(verify.SignatureUnknown)
	}
	return string(status)
}

// filterScenariosByIsAScenario concurrently fetches detail for each tag and returns
// only those with IsAScenario == true, preserving input order.
// Uses a fixed worker pool so goroutine count is bounded and context cancellation
// stops queued work immediately (ongoing GetScenarioDetail calls finish since the
// upstream interface does not accept a context).
func filterScenariosByIsAScenario(ctx context.Context, scenarioProvider provider.ScenarioDataProvider, scenarioTags *[]models.ScenarioTag, registry *models.RegistryV2) []ScenarioTag {
	scenarios, _ := filterScenariosByIsAScenarioComplete(ctx, scenarioProvider, scenarioTags, registry)
	return scenarios
}

// filterScenariosByIsAScenarioComplete reports whether every tag detail was
// classified. Missing scenario labels are an expected exclusion; other failures
// make the result incomplete, so it should not be cached.
func filterScenariosByIsAScenarioComplete(ctx context.Context, scenarioProvider provider.ScenarioDataProvider, scenarioTags *[]models.ScenarioTag, registry *models.RegistryV2) ([]ScenarioTag, bool) {
	if scenarioTags == nil || len(*scenarioTags) == 0 {
		return []ScenarioTag{}, ctx.Err() == nil
	}

	tags := *scenarioTags
	results := make([]*ScenarioTag, len(tags))
	processed := make([]bool, len(tags))
	detailClassified := make([]bool, len(tags))

	work := make(chan int, len(tags))
	for i := range tags {
		work <- i
	}
	close(work)

	workerCount := maxConcurrentDetailFetches
	if len(tags) < workerCount {
		workerCount = len(tags)
	}

	g, gCtx := errgroup.WithContext(ctx)
	for w := 0; w < workerCount; w++ {
		g.Go(func() error {
			for i := range work {
				if gCtx.Err() != nil {
					return nil
				}

				t := tags[i]
				detail, err := getScenarioDetailWithContext(gCtx, scenarioProvider, t.Name, registry)
				processed[i] = true
				if err != nil {
					log.FromContext(ctx).V(1).Info("Skipping scenario: failed to get detail", "scenario", t.Name, "error", err)
					if errors.Is(err, provider.ErrLabelNotFound) {
						detailClassified[i] = true
					}
					continue
				}
				if detail == nil {
					// A nil detail without ErrLabelNotFound can mean the tag vanished
					// from the provider's second listing; retry before caching it away.
					continue
				}
				detailClassified[i] = true
				if !detail.IsAScenario {
					continue
				}

				results[i] = &ScenarioTag{
					Name:            t.Name,
					Digest:          t.Digest,
					Size:            t.Size,
					SignatureStatus: t.SignatureStatus,
					LastModified:    t.LastModified,
				}
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		log.FromContext(ctx).Error(err, "error during scenario filtering")
	}

	scenarios := make([]ScenarioTag, 0, len(tags))
	for _, result := range results {
		if result != nil {
			scenarios = append(scenarios, *result)
		}
	}

	complete := ctx.Err() == nil
	for i := range tags {
		if !processed[i] || !detailClassified[i] {
			complete = false
			break
		}
	}
	return scenarios, complete
}

type scenarioDetailResult struct {
	detail *models.ScenarioDetail
	err    error
}

func getScenarioDetailWithContext(ctx context.Context, scenarioProvider provider.ScenarioDataProvider, scenario string, registry *models.RegistryV2) (*models.ScenarioDetail, error) {
	resultCh := make(chan scenarioDetailResult, 1)
	go func() {
		detail, err := scenarioProvider.GetScenarioDetail(scenario, registry)
		resultCh <- scenarioDetailResult{detail: detail, err: err}
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-resultCh:
		return result.detail, result.err
	}
}

// extractPathSuffix extracts a suffix from a URL path given a prefix.
// Returns the suffix and an error if the path is invalid.
func extractPathSuffix(path string, prefix string) (string, error) {
	if len(path) <= len(prefix) {
		return "", fmt.Errorf("path parameter is required")
	}

	suffix := path[len(prefix):]
	if suffix == "" {
		return "", fmt.Errorf("path parameter cannot be empty")
	}

	return suffix, nil
}

// TriggerScenarioName is the catalog name of the trigger utility image
// (quay.io/krkn-chaos/krkn-hub-multiarch:trigger). It is not a chaos
// scenario: on the published image the krknctl.input_fields label is an
// empty array and its inputs are the TRIGGER_* variables published in the
// shared global environment label (krknctl.input_fields.global).
const TriggerScenarioName = "trigger"

// resolveGlobalEnvironmentDetail resolves the global environment metadata for
// scenarioName. Trigger utility nodes are absent from the scenario catalog;
// their inputs are part of Krkn's shared global environment metadata. The
// trigger tag publishes that metadata itself, but resolution also falls back
// to any other available tag carrying it, so behavior does not depend on how
// the utility image was published. Both the scenario detail and scenario
// globals endpoints use this to serve identical trigger metadata.
func resolveGlobalEnvironmentDetail(scenarioProvider provider.ScenarioDataProvider, apiRegistry *models.RegistryV2, scenarioName string) (*models.ScenarioDetail, error) {
	if scenarioName != TriggerScenarioName {
		return scenarioProvider.GetGlobalEnvironment(apiRegistry, scenarioName)
	}

	// Prefer the trigger tag itself, which publishes its inputs in
	// krknctl.input_fields.global.
	detail, err := scenarioProvider.GetGlobalEnvironment(apiRegistry, scenarioName)
	if err == nil && detail != nil {
		return detail, nil
	}
	if err != nil && !errors.Is(err, provider.ErrLabelNotFound) {
		return nil, err
	}

	// The same shared global metadata is published on every regular scenario
	// tag; resolve it from any available tag when the trigger tag does not
	// carry the global labels.
	tags, listErr := scenarioProvider.GetRegistryImages(apiRegistry)
	if listErr != nil {
		return nil, listErr
	}
	if tags != nil {
		for _, tag := range *tags {
			if tag.Name == TriggerScenarioName {
				continue // already tried above
			}
			detail, err = scenarioProvider.GetGlobalEnvironment(apiRegistry, tag.Name)
			if err == nil && detail != nil {
				return detail, nil
			}
			if err != nil && !errors.Is(err, provider.ErrLabelNotFound) {
				return nil, err
			}
		}
	}
	return nil, provider.ErrLabelNotFound
}

// PostScenarioDetail handles POST /api/v1/scenarios/detail/{scenario_name} endpoint
// It returns detailed information about a specific scenario including input fields
//
// @Summary Get scenario details
// @Description Get detailed information about a specific chaos scenario including configuration fields
// @Tags scenarios
// @Accept json
// @Produce json
// @Param scenario_name path string true "Scenario name"
// @Param registry body object false "Registry configuration (optional for private registries)"
// @Success 200 {object} ScenarioDetailResponse "Scenario details with input fields"
// @Failure 400 {object} ErrorResponse "Invalid scenario name or registry"
// @Failure 404 {object} ErrorResponse "Scenario not found"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /scenarios/detail/{scenario_name} [post]
func (h *Handler) PostScenarioDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scenarioName, err := extractPathSuffix(r.URL.Path, ScenariosDetailPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "scenario_name " + err.Error(),
		})
		return
	}

	registry, mode, err := h.parseRegistryRequest(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: err.Error(),
		})
		return
	}

	scenarioProvider, err := h.scenarioProviderOrDefault()(mode)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: err.Error(),
		})
		return
	}

	// For API calls: if Token is set (token auth), clear Username/Password to force Bearer auth
	// Username/Password are only for image pull, not for API calls
	apiRegistry := registry
	if registry != nil && registry.Token != nil {
		apiRegistry = &models.RegistryV2{
			RegistryURL:        registry.RegistryURL,
			ScenarioRepository: registry.ScenarioRepository,
			Token:              registry.Token,
			SkipTLS:            registry.SkipTLS,
			Insecure:           registry.Insecure,
			// Username and Password intentionally nil for token-based API auth
		}
	}

	// Get scenario detail. Trigger is a utility image rather than a catalog
	// scenario: on the published trigger image krknctl.input_fields is empty
	// and the trigger inputs (TRIGGER_* fields) live in the shared global
	// environment label instead. Resolve trigger detail through the same
	// global-environment path used by the globals endpoint so both endpoints
	// serve identical trigger metadata.
	var scenarioDetail *models.ScenarioDetail
	if scenarioName == TriggerScenarioName {
		scenarioDetail, err = resolveGlobalEnvironmentDetail(scenarioProvider, apiRegistry, scenarioName)
		if errors.Is(err, provider.ErrLabelNotFound) {
			// No shared metadata published anywhere: report the scenario as
			// not found, matching a scenario absent from the catalog.
			scenarioDetail, err = nil, nil
		}
	} else {
		scenarioDetail, err = scenarioProvider.GetScenarioDetail(scenarioName, apiRegistry)
	}
	if err != nil {
		log.FromContext(ctx).Error(err, "Failed to get scenario detail", "scenarioName", scenarioName, "registry", registry)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to get scenario detail",
		})
		return
	}

	if scenarioDetail == nil {
		writeJSONError(w, http.StatusNotFound, ErrorResponse{
			Error:   "not_found",
			Message: "Scenario '" + scenarioName + "' not found",
		})
		return
	}
	signatureStatus := h.getScenarioSignatureStatus(ctx, mode, scenarioProvider, apiRegistry, scenarioDetail.ScenarioTag, scenarioName)

	response := ScenarioDetailResponse{
		Name:            scenarioDetail.Name,
		Digest:          scenarioDetail.Digest,
		Size:            scenarioDetail.Size,
		SignatureStatus: string(signatureStatus),
		LastModified:    scenarioDetail.LastModified,
		Title:           scenarioDetail.Title,
		Description:     scenarioDetail.Description,
		Fields:          convertInputFields(scenarioDetail.Fields),
	}

	writeJSON(w, http.StatusOK, response)
}

// PostScenarioGlobals handles POST /api/v1/scenarios/globals/{scenario_name} endpoint
// It returns global environment fields for a specific scenario
//
// @Summary Get scenario globals
// @Description Get global environment configuration fields for a specific scenario
// @Tags scenarios
// @Accept json
// @Produce json
// @Param scenario_name path string true "Scenario name"
// @Param registry body object false "Registry configuration (optional for private registries)"
// @Success 200 {object} object "Global fields for scenario"
// @Failure 400 {object} ErrorResponse "Invalid scenario name or registry"
// @Failure 404 {object} ErrorResponse "Scenario not found"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /scenarios/globals/{scenario_name} [post]
func (h *Handler) PostScenarioGlobals(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scenarioName, err := extractPathSuffix(r.URL.Path, ScenariosGlobalsPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "scenario_name " + err.Error(),
		})
		return
	}

	registry, mode, err := h.parseRegistryRequest(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: err.Error(),
		})
		return
	}

	scenarioProvider, err := h.scenarioProviderOrDefault()(mode)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: err.Error(),
		})
		return
	}

	// For API calls: if Token is set (token auth), clear Username/Password to force Bearer auth
	// Username/Password are only for image pull, not for API calls
	apiRegistry := registry
	if registry != nil && registry.Token != nil {
		apiRegistry = &models.RegistryV2{
			RegistryURL:        registry.RegistryURL,
			ScenarioRepository: registry.ScenarioRepository,
			Token:              registry.Token,
			SkipTLS:            registry.SkipTLS,
			Insecure:           registry.Insecure,
			// Username and Password intentionally nil for token-based API auth
		}
	}

	// Resolve the global environment; the trigger utility tag resolves its
	// inputs from the shared global metadata (see resolveGlobalEnvironmentDetail).
	globalDetail, err := resolveGlobalEnvironmentDetail(scenarioProvider, apiRegistry, scenarioName)
	if err != nil {
		if errors.Is(err, provider.ErrLabelNotFound) {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: "Global environment for scenario '" + scenarioName + "' not found",
			})
			return
		}
		log.FromContext(ctx).Error(err, "Failed to get global environment", "registry", registry, "scenarioName", scenarioName)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to get global environment",
		})
		return
	}

	if globalDetail == nil {
		writeJSONError(w, http.StatusNotFound, ErrorResponse{
			Error:   "not_found",
			Message: "Global environment for scenario '" + scenarioName + "' not found",
		})
		return
	}

	signatureStatus := h.getScenarioSignatureStatus(ctx, mode, scenarioProvider, apiRegistry, globalDetail.ScenarioTag, scenarioName)
	response := ScenarioDetailResponse{
		Name:            globalDetail.Name,
		Digest:          globalDetail.Digest,
		Size:            globalDetail.Size,
		SignatureStatus: signatureStatus,
		LastModified:    globalDetail.LastModified,
		Title:           globalDetail.Title,
		Description:     globalDetail.Description,
		Fields:          convertInputFields(globalDetail.Fields),
	}

	writeJSON(w, http.StatusOK, response)
}

// PostScenarioRun handles POST /api/v1/scenarios/run endpoint
// Executes a chaos scenario on target clusters
//
// @Summary Run chaos scenario
// @Description Execute a chaos scenario on target clusters with specified configuration
// @Tags scenarios
// @Accept json
// @Produce json
// @Param request body ScenarioRunRequest true "Scenario run configuration"
// @Success 202 {object} object "Scenario run created"
// @Failure 400 {object} ErrorResponse "Invalid request body or validation error"
// @Failure 403 {object} ErrorResponse "Insufficient permissions"
// @Failure 404 {object} ErrorResponse "Target or scenario not found"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Failure 503 {object} ErrorResponse "Run operations are temporarily unavailable during CRD migration"
// @Security BearerAuth
// @Router /scenarios/run [post]
func (h *Handler) PostScenarioRun(w http.ResponseWriter, r *http.Request) {
	if h.rejectRunWritesDuringCRDMigration(w, r) {
		return
	}
	ctx := r.Context()
	logger := log.FromContext(ctx)

	// Parse request body
	var req ScenarioRunRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		logger.Error(err, "Failed to decode scenario run request body")
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid request body",
		})
		return
	}
	normalizeLegacyScenarioRunRequest(&req)
	if req.ResiliencyScoreEnabled {
		if baseline := req.ResiliencyScoreBaseline; baseline != nil && (*baseline < 0 || math.IsNaN(*baseline) || math.IsInf(*baseline, 0)) {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "resiliencyScoreBaseline must be a finite non-negative number"})
			return
		}
	} else {
		req.ResiliencyScoreBaseline = nil
	}

	// Validate required fields
	if req.TargetRequestID == "" {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "targetRequestId is required",
		})
		return
	}

	if len(req.TargetClusters) == 0 {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "targetClusters is required and must contain at least one provider with clusters",
		})
		return
	}

	if err := req.Scenario.Validate(); err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: err.Error(),
		})
		return
	}

	// Validate cluster names across all providers (no duplicates or empty strings)
	seen := make(map[string]string) // map[clusterName]providerName
	for providerName, clusterNames := range req.TargetClusters {
		if providerName == "" {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: "provider names cannot be empty",
			})
			return
		}
		if len(clusterNames) == 0 {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: "provider '" + providerName + "' must have at least one cluster",
			})
			return
		}
		for _, clusterName := range clusterNames {
			if clusterName == "" {
				writeJSONError(w, http.StatusBadRequest, ErrorResponse{
					Error:   "bad_request",
					Message: "cluster names cannot be empty",
				})
				return
			}
			if existingProvider, exists := seen[clusterName]; exists {
				writeJSONError(w, http.StatusBadRequest, ErrorResponse{
					Error:   "bad_request",
					Message: "cluster '" + clusterName + "' appears in multiple providers: '" + existingProvider + "' and '" + providerName + "'",
				})
				return
			}
			seen[clusterName] = providerName
		}
	}

	// Fetch KrknTargetRequest to build cluster API URL mapping and validate permissions
	targetRequest := &krknv1alpha1.KrknTargetRequest{}
	if err := h.client.Get(ctx, types.NamespacedName{
		Name:      req.TargetRequestID,
		Namespace: h.namespace,
	}, targetRequest); err != nil {
		logger.Error(err, "Failed to fetch target request", "targetRequestId", req.TargetRequestID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to fetch target request",
		})
		return
	}

	// Check if target request is completed
	if targetRequest.Status.Status != "Completed" {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Target request is not completed yet",
		})
		return
	}

	// Validate user permissions (group-based access control)
	// Admins bypass validation, regular users must have 'run' permission on all target clusters
	userClaims := auth.GetClaimsFromContext(ctx)
	if userClaims != nil && !auth.IsAdmin(ctx) {
		// Validate user has 'run' permission on all target clusters
		if err := groupauth.ValidateScenarioRunAccess(
			ctx,
			h.client,
			userClaims.UserID,
			h.namespace,
			req.TargetClusters,
			targetRequest,
		); err != nil {
			writeScenarioRunAccessError(ctx, w, userClaims.UserID, err)
			return
		}

		logger.V(1).Info("User permission validated for scenario run",
			"userID", userClaims.UserID,
			"clusterCount", len(seen),
		)
	}

	// Process file references: validate access and translate to FileMount
	workspaceRef, ok := h.resolveWorkspaceSelection(w, r, req.Workspace.reference())
	if !ok {
		return
	}
	if req.RollbackEnabled && workspaceRef == nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "Rollback requires a workspace"})
		return
	}
	if workspaceRef != nil {
		for _, file := range req.Files {
			if workspace.ConflictsWithMount(file.MountPath) {
				writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "File mount overlaps the workspace path"})
				return
			}
		}
		for _, file := range req.FileReferences {
			if workspace.ConflictsWithMount(file.MountPath) {
				writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "File mount overlaps the workspace path"})
				return
			}
		}
	}

	translatedFiles := make([]krknv1alpha1.FileMount, 0, len(req.FileReferences))

	for _, fileRef := range req.FileReferences {
		// Validate mount path is absolute
		if !filepath.IsAbs(fileRef.MountPath) {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: fmt.Sprintf("mount path must be absolute: %s", fileRef.MountPath),
			})
			return
		}

		// Load file ConfigMap by UUID
		fileConfigMap, err := h.loadFileConfigMapByID(ctx, fileRef.FileID)
		if err != nil {
			if apierrors.IsNotFound(err) {
				writeJSONError(w, http.StatusBadRequest, ErrorResponse{
					Error:   "bad_request",
					Message: fmt.Sprintf("file with ID '%s' not found", fileRef.FileID),
				})
			} else {
				logger.Error(err, "Failed to load file ConfigMap", "fileID", fileRef.FileID)
				writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
					Error:   "internal_error",
					Message: "Failed to load file",
				})
			}
			return
		}

		// Validate user has access to this file
		hasAccess, err := h.canAccessFile(ctx, fileConfigMap)
		if err != nil {
			logger.Error(err, "Failed to check file access", "fileID", fileRef.FileID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to validate file access permissions",
			})

			return
		}
		if !hasAccess {
			writeJSONError(w, http.StatusForbidden, ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("You do not have access to file '%s'", fileRef.FileID),
			})
			return
		}

		// Extract file content from ConfigMap (first data key)
		var fileName, content string
		for k, v := range fileConfigMap.Data {
			fileName = k
			content = v
			break
		}

		// Base64 encode content for FileMount
		encodedContent := base64.StdEncoding.EncodeToString([]byte(content))

		// Translate to FileMount (preserve FileID for replay functionality)
		translatedFiles = append(translatedFiles, krknv1alpha1.FileMount{
			Name:      fileName,
			Content:   encodedContent,
			MountPath: fileRef.MountPath,
			FileID:    fileRef.FileID,
		})

		logger.V(1).Info("Translated file reference",
			"fileID", fileRef.FileID,
			"fileName", fileName,
			"mountPath", fileRef.MountPath,
		)
	}

	// Convert inline Files from API type to CRD type
	inlineFiles := make([]krknv1alpha1.FileMount, 0, len(req.Files))
	for _, f := range req.Files {
		inlineFiles = append(inlineFiles, krknv1alpha1.FileMount{
			Name:      f.Name,
			Content:   f.Content,
			MountPath: f.MountPath,
		})
	}

	// Merge inline Files with translated FileReferences
	allFiles := append(inlineFiles, translatedFiles...)

	// Load registry configuration if specified
	if req.Scenario.Private != nil && *req.Scenario.Private {
		secret, err := h.loadRegistrySecret(ctx, req.Scenario.RegistryName)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: fmt.Sprintf("Registry '%s' not found", req.Scenario.RegistryName),
			})
			return
		}

		// Check user access
		if !h.canAccessRegistry(ctx, secret) {
			writeJSONError(w, http.StatusForbidden, ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("Access denied to registry '%s'", req.Scenario.RegistryName),
			})
			return
		}

		// Extract registry configuration
		_, err = registry.ExtractRegistryV2FromSecret(secret)
		if err != nil {
			logger.Error(err, "Failed to extract registry config from secret", "registryName", req.Scenario.RegistryName)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to load registry configuration",
			})
			return
		}

		logger.V(1).Info("Loaded registry configuration", "registryName", req.Scenario.RegistryName)
	}

	// Generate scenario run name.
	// When a customRunName is provided, use its sanitized form as the CR name so that
	// Kubernetes enforces uniqueness atomically at create time — no TOCTOU window, and
	// resources created via kubectl are subject to the same constraint.
	var scenarioRunName string
	if req.CustomRunName != "" {
		scenarioRunName = sanitizeResourceName(req.CustomRunName)
	} else {
		scenarioRunName = fmt.Sprintf("%s-%s", req.Scenario.Name, uuid.New().String()[:8])
	}
	// Inject Elasticsearch credentials server-side so the password is never sent by the client.
	if req.ElasticsearchConfigName != "" {
		esSecret, err := h.loadElasticsearchConfigSecret(ctx, req.ElasticsearchConfigName)
		if err != nil {
			logger.Error(err, "Failed to load elasticsearch config for run", "name", req.ElasticsearchConfigName)
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: fmt.Sprintf("Elasticsearch config '%s' not found or inaccessible", req.ElasticsearchConfigName),
			})
			return
		}
		if err := h.migrateLegacyElasticsearchConfig(ctx, esSecret); err != nil {
			logger.Error(err, "Failed to migrate Elasticsearch config access settings", "name", req.ElasticsearchConfigName)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to validate Elasticsearch config access",
			})
			return
		}
		accessible, err := h.canAccessElasticsearchConfig(ctx, esSecret)
		if err != nil {
			logger.Error(err, "Failed to check Elasticsearch config access", "name", req.ElasticsearchConfigName)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to validate Elasticsearch config access",
			})
			return
		}
		if !accessible {
			writeJSONError(w, http.StatusForbidden, ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("Access denied to Elasticsearch config '%s'", req.ElasticsearchConfigName),
			})
			return
		}
		if req.Environment == nil {
			req.Environment = make(map[string]string)
		}
		// Always inject password; only inject other vars if not already provided by the client.
		if p, ok := esSecret.Data[elasticsearch.SecretKeyPassword]; ok {
			req.Environment["ES_PASSWORD"] = string(p)
		}
		if u, ok := esSecret.Data[elasticsearch.SecretKeyUsername]; ok {
			if _, set := req.Environment["ES_USERNAME"]; !set {
				req.Environment["ES_USERNAME"] = string(u)
			}
		}
	}

	// Validate cloud credential access if specified
	req.CloudCredentialRef = strings.TrimSpace(req.CloudCredentialRef)
	if req.CloudCredentialRef != "" {
		credSecret, err := h.loadCloudCredentialSecret(ctx, req.CloudCredentialRef)
		if err != nil {
			logger.Error(err, "Failed to load cloud credential for run", "name", req.CloudCredentialRef)
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: fmt.Sprintf("Cloud credential '%s' not found or inaccessible", req.CloudCredentialRef),
			})
			return
		}
		allowed, accessErr := h.canAccessCloudCredential(ctx, credSecret)
		if accessErr != nil {
			logger.Error(accessErr, "Failed to check cloud credential access", "name", req.CloudCredentialRef)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to verify cloud credential access",
			})
			return
		}
		if !allowed {
			writeJSONError(w, http.StatusForbidden, ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("Access denied to cloud credential '%s'", req.CloudCredentialRef),
			})
			return
		}
		// Enforce secrecy server-side: never persist plaintext cloud secrets in the CRD
		// when a saved credential will inject them via SecretKeyRef.
		req.Environment = cloudcreds.StripCloudEnvVars(req.Environment)
	}

	// Create KrknScenarioRun CR
	// Extract user claims for ownership tracking (defensive check for tests)
	claims := auth.GetClaimsFromContext(ctx)

	labels := make(map[string]string)
	ownerUserID := ""
	if claims != nil {
		ownerLabel, err := groupauth.SanitizeUserIDForLabel(claims.UserID)
		if err != nil {
			logger.Error(err, "Failed to sanitize user ID for owner label", "userID", claims.UserID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to process user identity",
			})
			return
		}
		labels["krkn.krkn-chaos.dev/owner-user"] = ownerLabel
		ownerUserID = claims.UserID
	}
	if req.CustomRunName != "" {
		labels["krkn.krkn-chaos.dev/custom-run-name"] = sanitizeRunNameLabel(req.CustomRunName)
	}
	maxRetries, err := resolveMaxRetries(req.MaxRetries)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: err.Error(),
		})
		return
	}
	if req.RollbackEnabled {
		maxRetries = 0
	}
	if !h.addRequestedCategoryLabels(w, r, req.Categories, labels) {
		return
	}

	scenarioRun := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scenarioRunName,
			Namespace: h.namespace,
			Labels:    labels,
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID:         req.TargetRequestID,
			OwnerUserID:             ownerUserID,
			TargetClusters:          req.TargetClusters,
			Scenario:                req.Scenario,
			KubeconfigPath:          req.KubeconfigPath,
			Environment:             req.Environment,
			CustomRunName:           req.CustomRunName,
			ResiliencyScoreEnabled:  req.ResiliencyScoreEnabled,
			ResiliencyScoreBaseline: req.ResiliencyScoreBaseline,
			MaxRetries:              maxRetries,
			Workspace:               workspaceRef,
			RollbackEnabled:         req.RollbackEnabled,
		},
	}

	// Set cloud credential reference on CRD spec (controller handles SecretKeyRef injection)
	if req.CloudCredentialRef != "" {
		scenarioRun.Spec.CloudCredentialRef = req.CloudCredentialRef
	}
	// Convert FileMount from API type to CRD type (merged from inline Files and translated FileReferences)
	if len(allFiles) > 0 {
		scenarioRun.Spec.Files = make([]krknv1alpha1.FileMount, len(allFiles))
		for i, f := range allFiles {
			scenarioRun.Spec.Files[i] = krknv1alpha1.FileMount{
				Name:      f.Name,
				Content:   f.Content,
				MountPath: f.MountPath,
				FileID:    f.FileID, // Preserve FileID for replay functionality
			}
		}
	}

	// Create the CR — if customRunName was provided, a name collision produces AlreadyExists.
	if err := h.client.Create(ctx, scenarioRun); err != nil {
		if apierrors.IsAlreadyExists(err) {
			writeJSONError(w, http.StatusConflict, ErrorResponse{
				Error:   "conflict",
				Message: fmt.Sprintf("A scenario run with the name '%s' already exists", req.CustomRunName),
			})
			return
		}
		logger.Error(err, "Failed to create scenario run", "scenarioRunName", scenarioRunName)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to create scenario run",
		})
		return
	}

	// Set owner reference: ScenarioRun owns KrknTargetRequest
	// This ensures KrknTargetRequest (and its Secret) are cleaned up when ScenarioRun is deleted
	// and remain available for job retries while ScenarioRun exists
	// targetRequest already fetched above for permission validation and cluster API URL mapping
	if err := ctrl.SetControllerReference(scenarioRun, targetRequest, h.client.Scheme()); err != nil {
		logger.Error(err, "failed to set owner reference on KrknTargetRequest",
			"scenarioRun", scenarioRun.Name,
			"targetRequestId", req.TargetRequestID)
		// Continue - not critical for scenario run creation
	} else {
		if err := h.client.Update(ctx, targetRequest); err != nil {
			logger.Error(err, "failed to update KrknTargetRequest with owner reference",
				"targetRequestId", req.TargetRequestID)
			// Continue - not critical
		} else {
			logger.Info("set owner reference on KrknTargetRequest",
				"scenarioRun", scenarioRun.Name,
				"targetRequestId", req.TargetRequestID)
		}
	}

	// Calculate total targets from all providers
	totalTargets := 0
	for _, clusters := range req.TargetClusters {
		totalTargets += len(clusters)
	}

	response := ScenarioRunCreateResponse{
		ScenarioRunName: scenarioRunName,
		TargetClusters:  req.TargetClusters,
		MaxRetries:      maxRetries,
		TotalTargets:    totalTargets,
		OwnerUserID:     ownerUserID,
		CustomRunName:   req.CustomRunName,
	}

	writeJSON(w, http.StatusCreated, response)
}

// normalizeLegacyScenarioRunRequest translates the pre-scenario-reference
// identity fields without ever trusting the legacy executable image field.
func normalizeLegacyScenarioRunRequest(req *ScenarioRunRequest) {
	if req.Scenario.Name != "" || req.ScenarioName == "" {
		return
	}
	registryName := ""
	if req.RegistryName != nil {
		registryName = *req.RegistryName
	}
	private := registryName != ""
	req.Scenario = krknv1alpha1.ScenarioReference{
		Name:         req.ScenarioName,
		Private:      &private,
		RegistryName: registryName,
	}
}

func scenarioReferenceForResponse(spec krknv1alpha1.KrknScenarioRunSpec) krknv1alpha1.ScenarioReference {
	reference, _, err := spec.ResolveScenarioReference()
	if err != nil {
		return spec.Scenario
	}
	return reference
}

// GetScenarioRunStatus handles GET /api/v1/scenarios/run/{scenarioRunName} endpoint
// It returns the current status of a scenario run
//
// @Summary Get scenario run status
// @Description Get current execution status and metrics for a running or completed scenario
// @Tags scenarios
// @Produce json
// @Param scenarioRunName path string true "Scenario run name"
// @Success 200 {object} object "Scenario run status"
// @Failure 400 {object} ErrorResponse "Invalid scenario run name"
// @Failure 403 {object} ErrorResponse "Insufficient permissions"
// @Failure 404 {object} ErrorResponse "Scenario run not found"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /scenarios/run/{scenarioRunName} [get]
func (h *Handler) GetScenarioRunStatus(w http.ResponseWriter, r *http.Request) {
	scenarioRunName, err := extractPathSuffix(r.URL.Path, ScenariosRunPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "scenarioRunName " + err.Error(),
		})
		return
	}

	ctx := r.Context()

	// Fetch the KrknScenarioRun CR
	var scenarioRun krknv1alpha1.KrknScenarioRun
	err = h.client.Get(ctx, client.ObjectKey{
		Name:      scenarioRunName,
		Namespace: h.namespace,
	}, &scenarioRun)

	if err != nil {
		status := http.StatusInternalServerError
		errMsg := "Failed to fetch scenario run: " + err.Error()
		errCode := "internal_error"

		if client.IgnoreNotFound(err) == nil {
			status = http.StatusNotFound
			errMsg = "Scenario run '" + scenarioRunName + "' not found"
			errCode = "not_found"
		}

		writeJSONError(w, status, ErrorResponse{Error: errCode, Message: errMsg})
		return
	}
	scenario := scenarioReferenceForResponse(scenarioRun.Spec)

	claims := auth.GetClaimsFromContext(ctx)

	// Filter jobs based on permissions (admins see all, users see only authorized jobs)
	filteredJobs := scenarioRun.Status.ClusterJobs
	if claims != nil && !auth.IsAdmin(ctx) {
		// Fetch user groups
		userGroups, err := groupauth.GetUserGroups(ctx, h.client, claims.UserID, h.namespace)
		if err != nil {
			log.FromContext(ctx).Error(err, "Failed to fetch user groups", "userID", claims.UserID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to fetch user groups",
			})
			return
		}

		// Count jobs with ClusterAPIURL populated (to detect newly created runs)
		jobsWithClusterURL := 0
		for _, job := range scenarioRun.Status.ClusterJobs {
			if job.ClusterAPIURL != "" {
				jobsWithClusterURL++
			}
		}

		// Filter jobs to only those user has view permission for
		filteredJobs = h.filterJobsByPermission(
			scenarioRun.Status.ClusterJobs,
			ctx,
			userGroups,
			groupauth.ActionView,
		)

		// Explicit authorization checks based on job state:
		if len(filteredJobs) == 0 {
			if jobsWithClusterURL == 0 {
				// Case 1: No jobs have ClusterAPIURL (run just created, controller hasn't processed yet)
				// Allow access and return 201 Created with empty jobs array
				response := ScenarioRunStatusResponse{
					ScenarioRunName:         scenarioRunName,
					ScenarioName:            scenario.Name,
					RollbackEnabled:         scenarioRun.Spec.RollbackEnabled,
					IsRollback:              scenarioRun.Spec.RollbackSource != nil,
					Phase:                   scenarioRun.Status.Phase,
					TotalTargets:            scenarioRun.Status.TotalTargets,
					SuccessfulJobs:          scenarioRun.Status.SuccessfulJobs,
					FailedJobs:              scenarioRun.Status.FailedJobs,
					CancelledJobs:           scenarioRun.Status.CancelledJobs,
					RunningJobs:             scenarioRun.Status.RunningJobs,
					ClusterJobs:             []ClusterJobStatusResponse{},
					OwnerUserID:             scenarioRun.Spec.OwnerUserID,
					RegistryName:            scenario.RegistryName,
					GraphRunName:            scenarioRun.Labels["krkn.dev/graph-run"],
					GraphNodeID:             scenarioRun.Labels["krkn.dev/graph-node"],
					ResiliencyScoreEnabled:  scenarioRun.Spec.ResiliencyScoreEnabled,
					ResiliencyScoreBaseline: scenarioRun.Spec.ResiliencyScoreBaseline,
					ResiliencyScores:        convertClusterResiliencyScores(scenarioRun.Status.ResiliencyScores),
				}
				writeJSON(w, http.StatusCreated, response)
				return
			} else {
				// Case 2: Jobs have ClusterAPIURL but user has no permission on any
				// Deny access with 403 Forbidden
				writeJSONError(w, http.StatusForbidden, ErrorResponse{
					Error:   "forbidden",
					Message: "Access denied. You do not have permission to view jobs in this scenario run",
				})
				return
			}
		}
		scenarioRun = *scenarioRunWithVisibleJobs(&scenarioRun, filteredJobs)
	}

	// Convert filtered ClusterJobStatus to response type
	clusterJobs := make([]ClusterJobStatusResponse, len(filteredJobs))
	for i, job := range filteredJobs {
		clusterJobs[i] = ClusterJobStatusResponse{
			ProviderName:    job.ProviderName,
			ClusterName:     job.ClusterName,
			JobID:           job.JobID,
			AttemptHistory:  job.AttemptHistory,
			PodName:         job.PodName,
			ScenarioImage:   job.ScenarioImage,
			Phase:           job.Phase,
			Message:         job.Message,
			StartTime:       convertMetaTime(job.StartTime),
			CompletionTime:  convertMetaTime(job.CompletionTime),
			RetryCount:      job.RetryCount,
			MaxRetries:      job.MaxRetries,
			CancelRequested: job.CancelRequested,
			FailureReason:   job.FailureReason,
		}
	}

	response := ScenarioRunStatusResponse{
		ScenarioRunName:         scenarioRunName,
		ScenarioName:            scenario.Name,
		RollbackEnabled:         scenarioRun.Spec.RollbackEnabled,
		IsRollback:              scenarioRun.Spec.RollbackSource != nil,
		Phase:                   scenarioRun.Status.Phase,
		TotalTargets:            scenarioRun.Status.TotalTargets,
		SuccessfulJobs:          scenarioRun.Status.SuccessfulJobs,
		FailedJobs:              scenarioRun.Status.FailedJobs,
		CancelledJobs:           scenarioRun.Status.CancelledJobs,
		RunningJobs:             scenarioRun.Status.RunningJobs,
		ClusterJobs:             clusterJobs,
		OwnerUserID:             scenarioRun.Spec.OwnerUserID,
		RegistryName:            scenario.RegistryName,
		GraphRunName:            scenarioRun.Labels["krkn.dev/graph-run"],
		GraphNodeID:             scenarioRun.Labels["krkn.dev/graph-node"],
		CustomRunName:           scenarioRun.Spec.CustomRunName,
		ResiliencyScoreEnabled:  scenarioRun.Spec.ResiliencyScoreEnabled,
		ResiliencyScoreBaseline: scenarioRun.Spec.ResiliencyScoreBaseline,
		ResiliencyScore:         averageResiliencyScore(scenarioRun.Status.ResiliencyScores),
		ResiliencyScores:        convertClusterResiliencyScores(scenarioRun.Status.ResiliencyScores),
	}

	writeJSON(w, http.StatusOK, response)
}

// WebSocket upgrader
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     checkWebSocketOrigin,
	// Support "access_token" subprotocol for JWT authentication
	Subprotocols: []string{"access_token"},
}

// isReportMarkerStart returns true for lines containing ===KRKN_REPORT_*_START===.
// Uses Contains so Kubernetes timestamp prefixes don't prevent matching.
func isReportMarkerStart(line string) bool {
	return strings.Contains(line, "===KRKN_REPORT_") && strings.HasSuffix(line, "_START===")
}

// isReportMarkerEnd returns true for lines containing ===KRKN_REPORT_*_END===.
func isReportMarkerEnd(line string) bool {
	return strings.Contains(line, "===KRKN_REPORT_") && strings.HasSuffix(line, "_END===")
}

// filterReportLines removes report marker lines and base64-encoded payload
// lines between them. Returns only the human-readable log lines.
func filterReportLines(lines []string) []string {
	var out []string
	inReportBlock := false
	for _, line := range lines {
		if isReportMarkerStart(line) {
			inReportBlock = true
			continue
		}
		if isReportMarkerEnd(line) {
			inReportBlock = false
			continue
		}
		if inReportBlock {
			continue
		}
		out = append(out, line)
	}
	return out
}

// isWebSocketDisconnectError checks if an error is a normal WebSocket client disconnection
func isWebSocketDisconnectError(err error) bool {
	if err == nil {
		return false
	}

	// Check for WebSocket close errors
	if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
		return true
	}

	// Check error message for common disconnection patterns
	errMsg := err.Error()
	disconnectPatterns := []string{
		"broken pipe",
		"connection reset by peer",
		"use of closed network connection",
		"i/o timeout",
		"EOF",
		"client disconnected",
	}

	for _, pattern := range disconnectPatterns {
		if strings.Contains(errMsg, pattern) {
			return true
		}
	}

	return false
}

// writeWSError sends a best-effort error notification to a WebSocket client.
//
// WebSocket error reporting is best-effort: the peer may already be gone, so a
// write failure is expected and non-fatal. We still capture the returned error
// (rather than discarding it with `_ =`) and log anything that is not a normal
// client disconnect, so genuine notification failures remain visible in the
// server logs instead of being silently swallowed.
func writeWSError(conn *websocket.Conn, logger logr.Logger, message string) {
	if err := conn.WriteMessage(websocket.TextMessage, []byte(message)); err != nil {
		if !isWebSocketDisconnectError(err) {
			logger.Error(err, "Failed to write WebSocket error message", "message", message)
		}
	}
}

// GetScenarioRunLogs handles GET /api/v1/scenarios/run/{scenarioRunName}/jobs/{jobID}/logs endpoint
// It streams the stdout/stderr logs of a running or completed job via WebSocket
func (h *Handler) GetScenarioRunLogs(w http.ResponseWriter, r *http.Request) {
	logger := log.Log.WithName("websocket-logs")

	logger.Info("WebSocket connection request received",
		"path", r.URL.Path,
		"client_ip", r.RemoteAddr,
		"user_agent", r.Header.Get("User-Agent"))

	claims, protocols, err := h.websocketPrincipal(r)
	if err != nil {
		http.Error(w, "Unauthorized: "+err.Error(), http.StatusUnauthorized)
		return
	}

	logger.Info("WebSocket authentication successful",
		"userId", claims.UserID,
		"role", claims.Role,
		"path", r.URL.Path,
		"client_ip", r.RemoteAddr)

	// Upgrade to WebSocket with the FULL subprotocol in response
	// WebSocket spec requires server to respond with one of the client's requested subprotocols
	// Client sent: "access_token.<jwt_token>"
	// Server must respond with the SAME value (not just "access_token")
	logger.Info("Upgrading connection to WebSocket",
		"response_protocol", maskToken(protocols))

	conn, err := upgrader.Upgrade(w, r, websocketResponseHeader(protocols))
	if err != nil {
		logger.Error(err, "WebSocket upgrade failed",
			"url", r.URL.String(),
			"headers", sanitizeHeaders(r.Header),
			"client_ip", r.RemoteAddr)
		return
	}
	defer conn.Close()
	stopIdentityWatch := h.watchExternalSocket(conn, claims)
	defer stopIdentityWatch()

	logger.Info("WebSocket connection established",
		"userId", claims.UserID,
		"client_ip", r.RemoteAddr)

	// Extract scenarioRunName and jobID from path
	// Path format v1: /api/v1/scenarios/run/{scenarioRunName}/jobs/{jobID}/logs
	// Path format v2: /api/v2/ws/scenarios/run/{scenarioRunName}/jobs/{jobID}/logs
	path := r.URL.Path

	// Try v2 path first, then v1
	var remainder string
	v2Prefix := "/api/v2/ws/scenarios/run/"
	v1Prefix := ScenariosRunPath + "/"

	if strings.HasPrefix(path, v2Prefix) {
		remainder = path[len(v2Prefix):]
	} else if strings.HasPrefix(path, v1Prefix) {
		remainder = path[len(v1Prefix):]
	} else {
		logger.Error(nil, "Invalid logs endpoint path", "path", path, "expected_v1", v1Prefix, "expected_v2", v2Prefix)
		writeWSError(conn, logger, "ERROR: Invalid logs endpoint path")
		return
	}

	// Split by "/jobs/" and "/logs"
	parts := strings.Split(remainder, "/jobs/")
	if len(parts) != 2 {
		logger.Error(nil, "Invalid logs endpoint path format", "path", path)
		writeWSError(conn, logger, fmt.Sprintf("ERROR: Invalid path format. Expected: %s/{scenarioRunName}/jobs/{jobID}/logs", ScenariosRunPath))
		return
	}

	scenarioRunName := parts[0]
	jobIDAndLogs := parts[1]

	// Extract jobID (remove "/logs" suffix)
	if !strings.HasSuffix(jobIDAndLogs, "/logs") {
		logger.Error(nil, "Invalid logs endpoint path format", "path", path)
		writeWSError(conn, logger, fmt.Sprintf("ERROR: Invalid path format. Expected: %s/{scenarioRunName}/jobs/{jobID}/logs", ScenariosRunPath))
		return
	}

	jobID := strings.TrimSuffix(jobIDAndLogs, "/logs")

	if scenarioRunName == "" || jobID == "" {
		logger.Error(nil, "Empty scenarioRunName or jobID in request path", "path", path)
		writeWSError(conn, logger, "ERROR: scenarioRunName and jobID cannot be empty")
		return
	}

	logger.Info("WebSocket connection established", "scenarioRunName", scenarioRunName, "jobID", jobID, "client_ip", r.RemoteAddr)

	// Create context with claims for permission checks
	ctx := context.WithValue(context.Background(), auth.UserClaimsKey, claims)

	// Fetch the scenario run to check permissions
	var scenarioRun krknv1alpha1.KrknScenarioRun
	if err := h.client.Get(ctx, client.ObjectKey{
		Name:      scenarioRunName,
		Namespace: h.namespace,
	}, &scenarioRun); err != nil {
		logger.Error(err, "Failed to fetch scenario run", "scenarioRunName", scenarioRunName)
		writeWSError(conn, logger, fmt.Sprintf("ERROR: Scenario run '%s' not found", scenarioRunName))
		return
	}

	// Find the specific job for this jobID
	var targetJob *krknv1alpha1.ClusterJobStatus
	for i := range scenarioRun.Status.ClusterJobs {
		if scenarioRun.Status.ClusterJobs[i].JobID == jobID {
			targetJob = &scenarioRun.Status.ClusterJobs[i]
			break
		}
	}

	if targetJob == nil {
		logger.Error(nil, "Job not found in scenario run",
			"scenarioRunName", scenarioRunName,
			"jobID", jobID)
		writeWSError(conn, logger, "ERROR: Job not found in scenario run")
		return
	}

	// Check if user has 'view' permission on this specific job's cluster
	if !auth.IsAdmin(ctx) {
		if targetJob.ClusterAPIURL == "" {
			logger.Error(nil, "Access denied: job has no cluster API URL",
				"scenarioRunName", scenarioRunName,
				"jobID", jobID,
				"userID", claims.UserID)
			writeWSError(conn, logger, "ERROR: Access denied. Job has no cluster API URL")
			return
		}

		hasAccess, err := groupauth.HasClusterPermission(
			ctx,
			h.client,
			claims.UserID,
			h.namespace,
			targetJob.ClusterAPIURL,
			groupauth.ActionView,
		)

		if err != nil {
			logger.Error(err, "Failed to check job access for logs",
				"scenarioRunName", scenarioRunName,
				"jobID", jobID,
				"userID", claims.UserID)
			writeWSError(conn, logger, "ERROR: Failed to validate access permissions")
			return
		}

		if !hasAccess {
			logger.Info("Access denied: user does not have view permission on job",
				"scenarioRunName", scenarioRunName,
				"jobID", jobID,
				"userID", claims.UserID,
				"clusterAPIURL", targetJob.ClusterAPIURL)
			writeWSError(conn, logger, "ERROR: Access denied. You do not have permission to view logs for this job")
			return
		}
	}

	logger.Info("Permission check passed for log access",
		"scenarioRunName", scenarioRunName,
		"jobID", jobID,
		"userID", claims.UserID,
		"clusterAPIURL", targetJob.ClusterAPIURL,
		"isAdmin", auth.IsAdmin(ctx))

	stopPings := startLogWebSocketPings(conn, logger, scenarioRunName, jobID)
	defer stopPings()

	// Use PodName directly from CR status (already fetched above for permissions)
	if targetJob.PodName == "" {
		logger.Error(nil, "Job has no associated pod", "jobID", jobID)
		writeWSError(conn, logger, "ERROR: Job has no associated pod — it may have failed before a pod was created")
		return
	}

	var pod corev1.Pod
	if err := h.client.Get(ctx, client.ObjectKey{Name: targetJob.PodName, Namespace: h.namespace}, &pod); err != nil {
		if client.IgnoreNotFound(err) == nil {
			logger.Error(nil, "Pod no longer exists", "jobID", jobID, "podName", targetJob.PodName)
			writeWSError(conn, logger, "ERROR: Pod no longer exists — logs may have been cleaned up")
		} else {
			logger.Error(err, "Failed to get pod", "jobID", jobID, "podName", targetJob.PodName)
			writeWSError(conn, logger, "ERROR: Failed to get pod")
		}
		return
	}

	logger.Info("Found pod for job", "scenarioRunName", scenarioRunName, "jobID", jobID, "podName", pod.Name, "podPhase", pod.Status.Phase)
	if reason := preStartFailureReason(&pod); reason != "" {
		logger.Error(errors.New(reason), "Skipping log stream for pod that failed before container startup",
			"scenarioRunName", scenarioRunName,
			"jobID", jobID,
			"podName", pod.Name,
			"failureReason", reason)
		writeWSError(conn, logger, fmt.Sprintf("ERROR: Logs unavailable because the pod failed before startup (%s)", reason))
		return
	}

	follow := r.URL.Query().Get("follow") == "true"
	timestamps := r.URL.Query().Get("timestamps") == "true"
	tailLinesStr := r.URL.Query().Get("tailLines")

	// Build pod logs options
	logOptions := &corev1.PodLogOptions{
		Container:  "scenario",
		Follow:     follow,
		Timestamps: timestamps,
	}

	// Parse tailLines. We apply the limit *after* filtering report blocks
	// so that a tail window that starts mid-block doesn't leak base64 lines.
	var requestedTail int64
	if tailLinesStr != "" {
		parsed, err := strconv.ParseInt(tailLinesStr, 10, 64)
		if err == nil && parsed > 0 {
			requestedTail = parsed
		}
	}
	// Do not pass TailLines to Kubernetes for followed streams. Kubernetes
	// applies that limit before this handler can see the report start marker,
	// which could expose a tail beginning in the middle of encoded content.
	// Followed streams are filtered from their beginning below. For completed
	// streams, requestedTail is applied after filtering instead.

	logger.Info("Opening log stream",
		"scenarioRunName", scenarioRunName,
		"jobID", jobID,
		"podName", pod.Name,
		"follow", follow,
		"timestamps", timestamps)

	// Get log stream from Kubernetes API
	req := h.clientset.CoreV1().Pods(h.namespace).GetLogs(pod.Name, logOptions)
	stream, err := req.Stream(ctx)
	if err != nil {
		logger.Error(err, "Failed to open log stream",
			"scenarioRunName", scenarioRunName,
			"jobID", jobID,
			"podName", pod.Name,
			"namespace", h.namespace)
		writeWSError(conn, logger, "ERROR: Failed to open log stream")
		return
	}
	defer stream.Close()

	logger.Info("Streaming logs started", "scenarioRunName", scenarioRunName, "jobID", jobID, "podName", pod.Name)
	// Lines between report markers (===KRKN_REPORT_*_START/END===) are
	// base64-encoded report payloads consumed by the controller; suppress
	// them so clients see only human-readable output.
	scanner := bufio.NewScanner(stream)
	lineCount := 0

	// For non-follow requests with tailLines, collect all lines, filter report
	// blocks, then apply the tail limit so a window cannot begin inside a block.
	// Followed streams are filtered inline from the beginning.
	if !follow && requestedTail > 0 {
		var allLines []string
		for scanner.Scan() {
			allLines = append(allLines, scanner.Text())
		}
		if err := scanner.Err(); err != nil {
			logger.Error(err, "Log stream scanner error",
				"scenarioRunName", scenarioRunName,
				"jobID", jobID,
				"podName", pod.Name)
			writeWSError(conn, logger, "ERROR: Log stream error")
			return
		}
		filtered := filterReportLines(allLines)
		if int64(len(filtered)) > requestedTail {
			filtered = filtered[len(filtered)-int(requestedTail):]
		}
		for _, line := range filtered {
			if err := conn.WriteMessage(websocket.TextMessage, []byte(line)); err != nil {
				if isWebSocketDisconnectError(err) {
					logger.Info("WebSocket client disconnected",
						"scenarioRunName", scenarioRunName,
						"jobID", jobID,
						"podName", pod.Name,
						"linesStreamed", lineCount)
				} else {
					logger.Error(err, "Unexpected WebSocket write error",
						"scenarioRunName", scenarioRunName,
						"jobID", jobID,
						"podName", pod.Name,
						"linesStreamed", lineCount)
				}
				return
			}
			lineCount++
		}
	} else {
		inReportBlock := false
		for scanner.Scan() {
			line := scanner.Text()
			if isReportMarkerStart(line) {
				inReportBlock = true
				continue
			}
			if isReportMarkerEnd(line) {
				inReportBlock = false
				continue
			}
			if inReportBlock {
				continue
			}
			if err := conn.WriteMessage(websocket.TextMessage, []byte(line)); err != nil {
				if isWebSocketDisconnectError(err) {
					logger.Info("WebSocket client disconnected",
						"scenarioRunName", scenarioRunName,
						"jobID", jobID,
						"podName", pod.Name,
						"linesStreamed", lineCount)
				} else {
					logger.Error(err, "Unexpected WebSocket write error",
						"scenarioRunName", scenarioRunName,
						"jobID", jobID,
						"podName", pod.Name,
						"linesStreamed", lineCount)
				}
				return
			}
			lineCount++
		}
		if err := scanner.Err(); err != nil {
			logger.Error(err, "Log stream scanner error",
				"scenarioRunName", scenarioRunName,
				"jobID", jobID,
				"podName", pod.Name,
				"linesStreamed", lineCount)
			writeWSError(conn, logger, "ERROR: Log stream error")
			return
		}
	}

	logger.Info("Log streaming completed",
		"scenarioRunName", scenarioRunName,
		"jobID", jobID,
		"podName", pod.Name,
		"totalLines", lineCount)

	// Send close message (ignore error if client already disconnected).
	if err := conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "")); err != nil {
		if !isWebSocketDisconnectError(err) {
			logger.V(1).Info("Failed to send close message, client may have already disconnected",
				"scenarioRunName", scenarioRunName,
				"jobID", jobID,
				"error", err.Error())
		}
	}
}

func podLogOptions(r *http.Request, container string) *corev1.PodLogOptions {
	logOptions := &corev1.PodLogOptions{
		Container:  container,
		Follow:     r.URL.Query().Get("follow") == "true",
		Timestamps: r.URL.Query().Get("timestamps") == "true",
	}
	if tailLines, err := strconv.ParseInt(r.URL.Query().Get("tailLines"), 10, 64); err == nil && tailLines > 0 {
		logOptions.TailLines = &tailLines
	}
	return logOptions
}

func streamPodLogs(conn *websocket.Conn, stream io.Reader, logger logr.Logger, runName, jobID, podName string) error {
	scanner := bufio.NewScanner(stream)
	lineCount := 0
	for scanner.Scan() {
		if err := conn.WriteMessage(websocket.TextMessage, []byte(scanner.Text())); err != nil {
			if isWebSocketDisconnectError(err) {
				logger.Info("WebSocket client disconnected", "runName", runName, "jobID", jobID, "podName", podName, "linesStreamed", lineCount)
			} else {
				logger.Error(err, "Unexpected WebSocket write error", "runName", runName, "jobID", jobID, "podName", podName, "linesStreamed", lineCount)
			}
			return err
		}
		lineCount++
	}
	if err := scanner.Err(); err != nil {
		logger.Error(err, "Log stream scanner error", "runName", runName, "jobID", jobID, "podName", podName, "linesStreamed", lineCount)
		return err
	}
	logger.Info("Log streaming completed", "runName", runName, "jobID", jobID, "podName", podName, "totalLines", lineCount)
	if err := conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "")); err != nil && !isWebSocketDisconnectError(err) {
		logger.V(1).Info("Failed to send close message", "runName", runName, "jobID", jobID, "error", err.Error())
	}
	return nil
}

func startLogWebSocketPings(conn *websocket.Conn, logger logr.Logger, runName, jobID string) func() {
	pongWait := 60 * time.Second
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	pingTicker := time.NewTicker(30 * time.Second)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-pingTicker.C:
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					logger.V(1).Info("Failed to send ping, client disconnected", "runName", runName, "jobID", jobID)
					return
				}
			case <-done:
				return
			}
		}
	}()
	return func() {
		pingTicker.Stop()
		close(done)
	}
}

func (h *Handler) GetKrknAIRunLogs(w http.ResponseWriter, r *http.Request) {
	const prefix = "/api/v2/ws/krkn-ai/runs/"
	const suffix = "/logs"
	if !strings.HasPrefix(r.URL.Path, prefix) || !strings.HasSuffix(r.URL.Path, suffix) {
		http.NotFound(w, r)
		return
	}
	runName := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, prefix), suffix)
	if runName == "" || strings.Contains(runName, "/") {
		http.NotFound(w, r)
		return
	}

	claims, protocol, err := h.websocketPrincipal(r)
	if err != nil {
		http.Error(w, "Unauthorized: "+err.Error(), http.StatusUnauthorized)
		return
	}

	r = r.WithContext(context.WithValue(r.Context(), auth.UserClaimsKey, claims))

	run, ok := h.authorizeKrknAIRun(w, r, runName, groupauth.ActionView)
	if !ok {
		return
	}
	waiting := func() {
		conn, err := upgrader.Upgrade(w, r, websocketResponseHeader(protocol))
		if err != nil {
			return
		}
		defer conn.Close()
		stopIdentityWatch := h.watchExternalSocket(conn, claims)
		defer stopIdentityWatch()
		writeWSError(conn, log.Log.WithName("websocket-krkn-ai-logs"), "WAITING: Krkn-AI orchestrator Pod is not available yet")
	}

	if run.Status.OrchestratorPodName == "" {
		waiting()
		return
	}
	var pod corev1.Pod
	if err := h.client.Get(r.Context(), client.ObjectKey{Name: run.Status.OrchestratorPodName, Namespace: h.namespace}, &pod); err != nil {
		if client.IgnoreNotFound(err) == nil {
			waiting()
		} else {
			http.Error(w, "Failed to resolve Krkn-AI orchestrator Pod", http.StatusInternalServerError)
		}
		return
	}
	ownedByRun := run.UID != ""
	if ownedByRun {
		ownedByRun = false
		for _, owner := range pod.OwnerReferences {
			if owner.Kind == "KrknAIRun" && owner.UID == run.UID {
				ownedByRun = true
				break
			}
		}
	}
	if !ownedByRun {
		http.Error(w, "Forbidden: orchestrator Pod is not owned by this run", http.StatusForbidden)
		return
	}
	if h.clientset == nil {
		http.Error(w, "Pod log client is unavailable", http.StatusServiceUnavailable)
		return
	}

	conn, err := upgrader.Upgrade(w, r, websocketResponseHeader(protocol))
	if err != nil {
		return
	}
	defer conn.Close()
	stopIdentityWatch := h.watchExternalSocket(conn, claims)
	defer stopIdentityWatch()
	logger := log.Log.WithName("websocket-krkn-ai-logs")
	stopPings := startLogWebSocketPings(conn, logger, run.Name, "")
	defer stopPings()
	logOptions := podLogOptions(r, "orchestrator")
	stream, err := h.clientset.CoreV1().Pods(h.namespace).GetLogs(pod.Name, logOptions).Stream(r.Context())
	if err != nil {
		logger.Error(err, "Failed to open Krkn-AI orchestrator log stream", "runName", run.Name, "podName", pod.Name)
		writeWSError(conn, logger, "ERROR: Failed to open orchestrator log stream")
		return
	}
	defer stream.Close()
	if err := streamPodLogs(conn, stream, logger, run.Name, "", pod.Name); err != nil && !isWebSocketDisconnectError(err) {
		writeWSError(conn, logger, "ERROR: Orchestrator log stream error")
	}
}

// preStartFailureReason returns the Kubernetes waiting reason when a pod
// cannot start its scenario container. This check is based on the pod itself
// because CR status may lag behind the pod status during reconciliation.
func preStartFailureReason(pod *corev1.Pod) string {
	statuses := append(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses...)
	for _, status := range statuses {
		if status.State.Waiting == nil {
			continue
		}
		switch status.State.Waiting.Reason {
		case "ErrImagePull", "ImagePullBackOff", "InvalidImageName",
			"CreateContainerConfigError", "CreateContainerError", "RunContainerError":
			return status.State.Waiting.Reason
		}
	}
	return ""
}

// ListScenarioRuns handles GET /api/v1/scenarios/run endpoint
// It returns a list of all scenario runs (KrknScenarioRun CRs)
//
// @Summary List scenario runs
// @Description Get list of all scenario runs with optional filtering by phase, scenario name, or Kubernetes labels
// @Tags scenarios
// @Produce json
// @Param phase query string false "Filter by phase (Running, Succeeded, Failed)"
// @Param scenarioName query string false "Filter by scenario name"
// @Param labelSelector query string false "Kubernetes label selector"
// @Param page query int false "Page number (1-based). Omit for all results."
// @Param limit query int false "Items per page (defaults to jobs.defaultPageSize config, fallback 20; max 500). Only used when page is set."
// @Success 200 {object} ScenarioRunListResponse "List of scenario runs with pagination"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /scenarios/run [get]
func (h *Handler) ListScenarioRuns(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse query parameters for filtering
	phaseFilter := r.URL.Query().Get("phase") // e.g., Running, Succeeded, Failed
	scenarioNameFilter := r.URL.Query().Get("scenarioName")
	labelSelector := r.URL.Query().Get("labelSelector")
	listOptions := []client.ListOption{client.InNamespace(h.namespace)}
	if labelSelector != "" {
		selector, err := labels.Parse(labelSelector)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, ErrorResponse{
				Error:   "bad_request",
				Message: "invalid labelSelector",
			})
			return
		}
		listOptions = append(listOptions, client.MatchingLabelsSelector{Selector: selector})
	}

	// List all KrknScenarioRun CRs in the namespace.
	var scenarioRunList krknv1alpha1.KrknScenarioRunList
	if err := h.client.List(ctx, &scenarioRunList, listOptions...); err != nil {
		log.FromContext(ctx).Error(err, "Failed to list scenario runs")
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to list scenario runs",
		})
		return
	}

	// Filter by group permissions (admins see all, users see runs with group view permission)
	scenarioRunList.Items = h.FilterScenarioRunsByGroupPermission(scenarioRunList.Items, ctx)

	// Convert to response format with optional filtering
	runs := make([]ScenarioRunListItem, 0)
	for _, sr := range scenarioRunList.Items {
		scenario := scenarioReferenceForResponse(sr.Spec)
		// Apply filters
		if phaseFilter != "" && sr.Status.Phase != phaseFilter {
			continue
		}
		if scenarioNameFilter != "" && scenario.Name != scenarioNameFilter {
			continue
		}

		run := ScenarioRunListItem{
			ScenarioRunName:         sr.Name,
			ScenarioName:            scenario.Name,
			RollbackEnabled:         sr.Spec.RollbackEnabled,
			IsRollback:              sr.Spec.RollbackSource != nil,
			ScenarioImage:           scenarioRunImage(sr.Status.ClusterJobs),
			Phase:                   sr.Status.Phase,
			TotalTargets:            sr.Status.TotalTargets,
			SuccessfulJobs:          sr.Status.SuccessfulJobs,
			FailedJobs:              sr.Status.FailedJobs,
			CancelledJobs:           sr.Status.CancelledJobs,
			RunningJobs:             sr.Status.RunningJobs,
			CreatedAt:               sr.CreationTimestamp.Time,
			OwnerUserID:             sr.Spec.OwnerUserID,
			GraphRunName:            sr.Labels["krkn.dev/graph-run"],
			GraphNodeID:             sr.Labels["krkn.dev/graph-node"],
			CustomRunName:           sr.Spec.CustomRunName,
			ResiliencyScoreEnabled:  sr.Spec.ResiliencyScoreEnabled,
			ResiliencyScoreBaseline: sr.Spec.ResiliencyScoreBaseline,
			ResiliencyScore:         averageResiliencyScore(sr.Status.ResiliencyScores),
			ResiliencyScores:        convertClusterResiliencyScores(sr.Status.ResiliencyScores),
		}

		runs = append(runs, run)
	}

	sort.Slice(runs, func(i, j int) bool {
		if runs[i].CreatedAt.Equal(runs[j].CreatedAt) {
			return runs[i].ScenarioRunName < runs[j].ScenarioRunName
		}
		return runs[i].CreatedAt.After(runs[j].CreatedAt)
	})

	page, limit := ParsePaginationParams(r, getDefaultPageSize())

	var response ScenarioRunListResponse
	if page == 0 {
		response = ScenarioRunListResponse{
			ScenarioRuns: runs,
			Pagination:   PaginationMeta{Total: len(runs)},
		}
	} else {
		paginated, meta := PaginateSlice(runs, page, limit)
		response = ScenarioRunListResponse{
			ScenarioRuns: paginated,
			Pagination:   meta,
		}
	}

	writeJSON(w, http.StatusOK, response)
}

// GetActiveRunsOverview handles GET /api/v1/dashboard/active-runs endpoint
// It returns an overview of currently running scenario runs
// Accessible to all authenticated users - all users see all active runs (global dashboard)
func (h *Handler) GetActiveRunsOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// List all KrknScenarioRun CRs in the namespace
	var scenarioRunList krknv1alpha1.KrknScenarioRunList
	if err := h.client.List(ctx, &scenarioRunList, client.InNamespace(h.namespace)); err != nil {
		log.FromContext(ctx).Error(err, "Failed to list scenario runs")
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to list scenario runs",
		})
		return
	}

	// NOTE: No ownership filtering - this is a global dashboard showing all active runs to all users

	// Track cluster to runs mapping and active runs count
	clusterRuns := make(map[string][]string)
	activeRunsCount := 0

	// Process each scenario run
	for _, sr := range scenarioRunList.Items {
		hasRunningJobs := false

		// Check each cluster job in this scenario run
		for _, job := range sr.Status.ClusterJobs {
			// Only count jobs that are currently running
			if job.Phase == "Running" {
				hasRunningJobs = true

				// Add this scenario run to the cluster's list
				clusterRuns[job.ClusterName] = append(clusterRuns[job.ClusterName], sr.Name)
			}
		}

		// Count this scenario run as active if it has any running jobs
		if hasRunningJobs {
			activeRunsCount++
		}
	}

	response := ActiveRunsOverviewResponse{
		TotalActiveRuns: activeRunsCount,
		TotalClusters:   len(clusterRuns),
		ClusterRuns:     clusterRuns,
	}

	writeJSON(w, http.StatusOK, response)
}

// DeleteScenarioRun handles DELETE /api/v1/scenarios/run/{jobID} endpoint
// It stops and deletes a running job
//
// @Summary Delete scenario run
// @Description Stop and delete a running or completed scenario run
// @Tags scenarios
// @Produce json
// @Param jobID path string true "Scenario run job ID"
// @Success 200 {object} object "Scenario run deleted"
// @Failure 400 {object} ErrorResponse "Invalid job ID"
// @Failure 403 {object} ErrorResponse "Insufficient permissions"
// @Failure 404 {object} ErrorResponse "Scenario run not found"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Failure 503 {object} ErrorResponse "Run operations are temporarily unavailable during CRD migration"
// @Security BearerAuth
// @Router /scenarios/run/{jobID} [delete]
func (h *Handler) DeleteScenarioRun(w http.ResponseWriter, r *http.Request) {
	if h.rejectRunWritesDuringCRDMigration(w, r) {
		return
	}
	jobID, err := extractPathSuffix(r.URL.Path, ScenariosRunPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "jobID " + err.Error(),
		})
		return
	}

	ctx := r.Context()

	var podList corev1.PodList
	if err := h.client.List(ctx, &podList, client.InNamespace(h.namespace), client.MatchingLabels{
		"krkn-job-id": jobID,
	}); err != nil {
		log.FromContext(ctx).Error(err, "Failed to list pods", "jobID", jobID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to list pods",
		})
		return
	}

	if len(podList.Items) == 0 {
		writeJSONError(w, http.StatusNotFound, ErrorResponse{
			Error:   "not_found",
			Message: "Job with ID '" + jobID + "' not found",
		})
		return
	}

	pod := podList.Items[0]

	// Find parent ScenarioRun and check access
	scenarioRunName := pod.Labels["krkn-scenario-run"]
	if scenarioRunName != "" {
		var scenarioRun krknv1alpha1.KrknScenarioRun
		if err := h.client.Get(ctx, client.ObjectKey{
			Name:      scenarioRunName,
			Namespace: h.namespace,
		}, &scenarioRun); err == nil {
			// Check access permissions on parent ScenarioRun
			if !h.checkScenarioRunAccess(w, r, &scenarioRun) {
				return
			}
		}
		// If ScenarioRun not found, continue anyway (might have been deleted)
	}

	gracePeriod := int64(5)
	deleteOptions := client.DeleteOptions{
		GracePeriodSeconds: &gracePeriod,
	}

	if err := h.client.Delete(ctx, &pod, &deleteOptions); err != nil {
		log.FromContext(ctx).Error(err, "Failed to delete pod", "podName", pod.Name, "jobID", jobID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to delete pod",
		})
		return
	}

	var configMapList corev1.ConfigMapList
	if err := h.client.List(ctx, &configMapList, client.InNamespace(h.namespace), client.MatchingLabels{
		"krkn-job-id": jobID,
	}); err == nil {
		for _, cm := range configMapList.Items {
			_ = h.client.Delete(ctx, &cm) // Best-effort cleanup
		}
	}

	var secretList corev1.SecretList
	if err := h.client.List(ctx, &secretList, client.InNamespace(h.namespace), client.MatchingLabels{
		"krkn-job-id": jobID,
	}); err == nil {
		for _, secret := range secretList.Items {
			_ = h.client.Delete(ctx, &secret) // Best-effort cleanup
		}
	}

	response := JobStatusResponse{
		JobID:   jobID,
		Status:  "Stopped",
		Message: "Job stopped and deleted successfully",
	}

	writeJSON(w, http.StatusOK, response)
}

// DeleteScenarioRunComplete handles DELETE /api/v1/scenarios/run/{scenarioRunName}
// It deletes the entire KrknScenarioRun CR (all jobs)
//
// @Failure 503 {object} ErrorResponse "Run operations are temporarily unavailable during CRD migration"
func (h *Handler) DeleteScenarioRunComplete(w http.ResponseWriter, r *http.Request) {
	if h.rejectRunWritesDuringCRDMigration(w, r) {
		return
	}
	scenarioRunName, err := extractPathSuffix(r.URL.Path, ScenariosRunPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "scenarioRunName " + err.Error(),
		})
		return
	}

	ctx := r.Context()

	// Fetch the KrknScenarioRun CR
	var scenarioRun krknv1alpha1.KrknScenarioRun
	if err := h.client.Get(ctx, client.ObjectKey{
		Name:      scenarioRunName,
		Namespace: h.namespace,
	}, &scenarioRun); err != nil {
		if client.IgnoreNotFound(err) == nil {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{
				Error:   "not_found",
				Message: "Scenario run '" + scenarioRunName + "' not found",
			})
		} else {
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
				Error:   "internal_error",
				Message: "Failed to get scenario run: " + err.Error(),
			})
		}
		return
	}

	// Check if user can cancel the entire scenario run
	// Admin can cancel anything, regular users must have 'cancel' permission on ALL jobs
	claims := auth.GetClaimsFromContext(ctx)
	if claims == nil {
		writeJSONError(w, http.StatusUnauthorized, ErrorResponse{
			Error:   "unauthorized",
			Message: "No authentication claims found",
		})
		return
	}

	hasAccess, err := h.checkScenarioRunCancelAccess(
		ctx,
		claims.UserID,
		&scenarioRun,
	)

	if err != nil {
		log.FromContext(ctx).Error(err, "Failed to validate cancel permissions", "scenarioRunName", scenarioRunName, "userID", claims.UserID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to validate cancel permissions",
		})
		return
	}

	if !hasAccess {
		writeJSONError(w, http.StatusForbidden, ErrorResponse{
			Error:   "forbidden",
			Message: "Access denied. You must have cancel permission on all jobs in this run to delete it",
		})
		return
	}

	log.Log.Info("deleting entire scenario run",
		"scenarioRunName", scenarioRunName,
		"totalJobs", len(scenarioRun.Status.ClusterJobs),
		"phase", scenarioRun.Status.Phase)

	// Delete the CR - owner references will cascade delete all pods/configmaps/secrets
	if err := h.client.Delete(ctx, &scenarioRun); err != nil {
		log.FromContext(ctx).Error(err, "Failed to delete scenario run", "scenarioRunName", scenarioRunName)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to delete scenario run",
		})
		return
	}

	log.Log.Info("scenario run deleted successfully",
		"scenarioRunName", scenarioRunName)

	w.WriteHeader(http.StatusNoContent)
}

// DeleteSingleJob handles DELETE /api/v1/scenarios/run/jobs/{jobID}
// It records cancellation intent; the controller stops execution while preserving logs.
//
// @Failure 503 {object} ErrorResponse "Run operations are temporarily unavailable during CRD migration"
func (h *Handler) DeleteSingleJob(w http.ResponseWriter, r *http.Request) {
	if h.rejectRunWritesDuringCRDMigration(w, r) {
		return
	}
	// Parse path: /api/v1/scenarios/run/jobs/{jobID}
	jobID, err := extractPathSuffix(r.URL.Path, ScenariosRunJobsPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "jobID " + err.Error(),
		})
		return
	}

	ctx := r.Context()

	// Find KrknScenarioRun containing this jobID
	var scenarioRunList krknv1alpha1.KrknScenarioRunList
	if err := h.client.List(ctx, &scenarioRunList, client.InNamespace(h.namespace)); err != nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to list scenario runs: " + err.Error(),
		})
		return
	}

	// Search for job across all scenario runs
	var foundScenarioRun *krknv1alpha1.KrknScenarioRun
	var foundJobIndex int = -1

	for i := range scenarioRunList.Items {
		sr := &scenarioRunList.Items[i]
		for j, job := range sr.Status.ClusterJobs {
			if job.JobID == jobID {
				foundScenarioRun = sr
				foundJobIndex = j
				break
			}
		}
		if foundScenarioRun != nil {
			break
		}
	}

	if foundScenarioRun == nil {
		writeJSONError(w, http.StatusNotFound, ErrorResponse{
			Error:   "not_found",
			Message: "Job '" + jobID + "' not found",
		})
		return
	}

	job := &foundScenarioRun.Status.ClusterJobs[foundJobIndex]

	// Check if user has 'cancel' permission on this specific job
	if !h.checkJobAccess(w, r, job, groupauth.ActionCancel, "cancel") {
		return
	}

	log.Log.Info("cancelling single job",
		"scenarioRunName", foundScenarioRun.Name,
		"jobID", jobID,
		"clusterName", job.ClusterName,
		"currentPhase", job.Phase)

	// Set CancelRequested flag
	job.CancelRequested = true

	// Update CR status
	if err := h.client.Status().Update(ctx, foundScenarioRun); err != nil {
		log.FromContext(ctx).Error(err, "Failed to update scenario run status", "scenarioRunName", foundScenarioRun.Name, "jobID", jobID)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to update scenario run status",
		})
		return
	}

	log.Log.Info("set CancelRequested flag",
		"scenarioRunName", foundScenarioRun.Name,
		"jobID", jobID)

	w.WriteHeader(http.StatusNoContent)
}

// GetSingleJob handles GET /api/v1/scenarios/run/jobs/{jobID}
// It returns the status of a single job by jobID (jobID is unique across all scenario runs)
func (h *Handler) GetSingleJob(w http.ResponseWriter, r *http.Request) {
	// Parse path: /api/v1/scenarios/run/jobs/{jobID}
	jobID, err := extractPathSuffix(r.URL.Path, ScenariosRunJobsPath+"/")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "jobID " + err.Error(),
		})
		return
	}

	ctx := r.Context()

	// Find KrknScenarioRun containing this jobID
	var scenarioRunList krknv1alpha1.KrknScenarioRunList
	if err := h.client.List(ctx, &scenarioRunList, client.InNamespace(h.namespace)); err != nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to list scenario runs: " + err.Error(),
		})
		return
	}

	// Search for job across all scenario runs
	var foundJob *krknv1alpha1.ClusterJobStatus

	for i := range scenarioRunList.Items {
		sr := &scenarioRunList.Items[i]
		for j := range sr.Status.ClusterJobs {
			if sr.Status.ClusterJobs[j].JobID == jobID {
				foundJob = &sr.Status.ClusterJobs[j]
				break
			}
		}
		if foundJob != nil {
			break
		}
	}

	if foundJob == nil {
		writeJSONError(w, http.StatusNotFound, ErrorResponse{
			Error:   "not_found",
			Message: "Job '" + jobID + "' not found",
		})
		return
	}

	// Check if user has permission to view this specific job
	if !h.checkJobAccess(w, r, foundJob, groupauth.ActionView, "view") {
		return
	}

	// Convert to response type
	response := ClusterJobStatusResponse{
		ProviderName:    foundJob.ProviderName,
		ClusterName:     foundJob.ClusterName,
		JobID:           foundJob.JobID,
		AttemptHistory:  foundJob.AttemptHistory,
		PodName:         foundJob.PodName,
		Phase:           foundJob.Phase,
		Message:         foundJob.Message,
		StartTime:       convertMetaTime(foundJob.StartTime),
		CompletionTime:  convertMetaTime(foundJob.CompletionTime),
		RetryCount:      foundJob.RetryCount,
		MaxRetries:      foundJob.MaxRetries,
		CancelRequested: foundJob.CancelRequested,
		FailureReason:   foundJob.FailureReason,
	}

	writeJSON(w, http.StatusOK, response)
}

// GetReportStatus handles GET /api/v1/scenarios/run/{runId}/reports/status.
//
// It returns 200 while report generation is pending or successful, 400 for a
// malformed path, 403 when the caller cannot view the run, 404 when the run is
// absent, and 500 when report generation failed or the Kubernetes API is
// unavailable. Multi-cluster runs return 200 with supported=false when no
// report is available, since report generation is not supported for them.
//
// @Summary Get scenario run report status
// @Description Get HTML/PDF report generation status for a scenario run.
// @Tags scenario-runs
// @Produce json
// @Param runId path string true "Scenario run name"
// @Success 200 {object} map[string]interface{} "Report status"
// @Failure 400 {object} ErrorResponse "Malformed report status path"
// @Failure 403 {object} ErrorResponse "Access denied"
// @Failure 404 {object} ErrorResponse "Scenario run not found"
// @Failure 500 {object} ErrorResponse "Report generation or Kubernetes API failure"
// @Security BearerAuth
// @Router /scenarios/run/{runId}/reports/status [get]
func (h *Handler) GetReportStatus(w http.ResponseWriter, r *http.Request) {
	path := strings.Replace(r.URL.Path, "/api/v2/", "/api/v1/", 1)

	// Extract runId from path: /api/v1/scenarios/run/{runId}/reports/status
	prefix := "/api/v1/scenarios/run/"
	if !strings.HasPrefix(path, prefix) {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid path format",
		})
		return
	}

	remaining := strings.TrimPrefix(path, prefix)
	parts := strings.Split(remaining, "/")
	if len(parts) != 3 || parts[1] != "reports" || parts[2] != "status" || parts[0] == "" {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{
			Error:   "bad_request",
			Message: "Invalid path format",
		})
		return
	}

	runID := parts[0]
	ctx := r.Context()

	// Find scenario run by name
	var scenarioRun krknv1alpha1.KrknScenarioRun
	if err := h.client.Get(ctx, types.NamespacedName{
		Name:      runID,
		Namespace: h.namespace,
	}, &scenarioRun); err != nil {
		if apierrors.IsNotFound(err) {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{Error: "not_found", Message: "Scenario run not found"})
		} else {
			log.FromContext(ctx).Error(err, "Failed to load scenario run for report status", "runID", runID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to load scenario run"})
		}
		return
	}

	// Check permission to view this run
	if !h.checkScenarioRunAccess(w, r, &scenarioRun) {
		return
	}

	// Build response from reportStatus
	response := map[string]interface{}{
		"generated":     false,
		"htmlAvailable": false,
		"pdfAvailable":  false,
		"fileSize":      int64(0),
	}

	// A multi-cluster run cannot generate a report. Return a normal status so
	// clients can show the limitation without treating it as a server failure.
	if scenarioRun.Status.ReportStatus == nil || !scenarioRun.Status.ReportStatus.Generated {
		clusterCount := 0
		for _, clusters := range scenarioRun.Spec.TargetClusters {
			clusterCount += len(clusters)
		}
		if clusterCount > 1 {
			response["supported"] = false
			response["message"] = "Reports are not supported for multi-cluster scenario runs"
			writeJSON(w, http.StatusOK, response)
			return
		}
	}

	if scenarioRun.Status.ReportStatus != nil {
		if scenarioRun.Status.ReportStatus.Message != "" && !scenarioRun.Status.ReportStatus.Generated {
			response["generated"] = false
			response["message"] = scenarioRun.Status.ReportStatus.Message
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "report_generation_failed", Message: scenarioRun.Status.ReportStatus.Message})
			return
		}
		response["generated"] = scenarioRun.Status.ReportStatus.Generated
		response["htmlAvailable"] = scenarioRun.Status.ReportStatus.HTMLAvailable
		response["pdfAvailable"] = scenarioRun.Status.ReportStatus.PDFAvailable
		response["fileSize"] = scenarioRun.Status.ReportStatus.FileSize
		if scenarioRun.Status.ReportStatus.GeneratedAt != nil {
			response["generatedAt"] = scenarioRun.Status.ReportStatus.GeneratedAt.Format(time.RFC3339)
		}
		if scenarioRun.Status.ReportStatus.Location != "" {
			response["location"] = scenarioRun.Status.ReportStatus.Location
		}
		if scenarioRun.Status.ReportStatus.Message != "" {
			response["message"] = scenarioRun.Status.ReportStatus.Message
		}
	}

	writeJSON(w, http.StatusOK, response)
}

// DownloadReport handles GET /api/v1/scenarios/run/{runId}/reports/summary.html
// or /api/v1/scenarios/run/{runId}/reports/summary.pdf.
//
// It returns 400 for malformed paths or formats, 403 when the caller cannot
// view the run, 404 when the run or requested report is absent, and 500 when
// the Kubernetes API or stored report data cannot be read.
//
// @Summary Download a scenario run report
// @Description Download the generated HTML or PDF report for a scenario run.
// @Tags scenario-runs
// @Produce text/html
// @Produce application/pdf
// @Param runId path string true "Scenario run name"
// @Param format path string true "Report format" Enums(html, pdf)
// @Success 200 {file} binary "Generated report"
// @Failure 400 {object} ErrorResponse "Malformed report path or format"
// @Failure 403 {object} ErrorResponse "Access denied"
// @Failure 404 {object} ErrorResponse "Scenario run or report not found"
// @Failure 500 {object} ErrorResponse "Report storage failure"
// @Security BearerAuth
// @Router /scenarios/run/{runId}/reports/summary.{format} [get]
func (h *Handler) DownloadReport(w http.ResponseWriter, r *http.Request) {
	path := strings.Replace(r.URL.Path, "/api/v2/", "/api/v1/", 1)

	// Extract runId and format from path: /api/v1/scenarios/run/{runId}/reports/summary.{html|pdf}
	prefix := "/api/v1/scenarios/run/"
	if !strings.HasPrefix(path, prefix) {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "Invalid path format"})
		return
	}

	remaining := strings.TrimPrefix(path, prefix)
	parts := strings.Split(remaining, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] != "reports" {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "Invalid path format"})
		return
	}

	runID := parts[0]
	filename := parts[len(parts)-1] // summary.html or summary.pdf

	// Validate filename format
	if !strings.HasPrefix(filename, "summary.") {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "Invalid filename"})
		return
	}

	format := strings.TrimPrefix(filename, "summary.")
	if format != "html" && format != "pdf" {
		writeJSONError(w, http.StatusBadRequest, ErrorResponse{Error: "bad_request", Message: "Invalid format"})
		return
	}

	ctx := r.Context()

	// Find scenario run by name
	var scenarioRun krknv1alpha1.KrknScenarioRun
	if err := h.client.Get(ctx, types.NamespacedName{
		Name:      runID,
		Namespace: h.namespace,
	}, &scenarioRun); err != nil {
		if apierrors.IsNotFound(err) {
			writeJSONError(w, http.StatusNotFound, ErrorResponse{Error: "not_found", Message: "Scenario run not found"})
		} else {
			log.FromContext(ctx).Error(err, "Failed to load scenario run for report download", "runID", runID)
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to load scenario run"})
		}
		return
	}

	// Check permission to view this run
	if !h.checkScenarioRunAccess(w, r, &scenarioRun) {
		return
	}

	// Check if reports are available
	if scenarioRun.Status.ReportStatus == nil || !scenarioRun.Status.ReportStatus.Generated {
		if scenarioRun.Status.ReportStatus != nil && scenarioRun.Status.ReportStatus.Message != "" {
			writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "report_generation_failed", Message: scenarioRun.Status.ReportStatus.Message})
			return
		}
		writeJSONError(w, http.StatusNotFound, ErrorResponse{Error: "not_found", Message: "Reports not yet generated"})
		return
	}

	if format == "html" && !scenarioRun.Status.ReportStatus.HTMLAvailable {
		writeJSONError(w, http.StatusNotFound, ErrorResponse{Error: "not_found", Message: "HTML report not available"})
		return
	}

	if format == "pdf" && !scenarioRun.Status.ReportStatus.PDFAvailable {
		writeJSONError(w, http.StatusNotFound, ErrorResponse{Error: "not_found", Message: "PDF report not available"})
		return
	}

	cmName := scenarioRun.Status.ReportStatus.Location

	// Read report from ConfigMap before authorizing the download. Reports are
	// generated by a specific cluster job, so a run-wide permission check is not
	// sufficient for the report contents.
	var configMap corev1.ConfigMap
	if err := h.client.Get(ctx, types.NamespacedName{Name: cmName, Namespace: h.namespace}, &configMap); err != nil {
		log.FromContext(ctx).Error(err, "Failed to get report ConfigMap", "configMapName", cmName)
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Failed to read report"})
		return
	}

	reportJobID := configMap.Annotations["krkn.krkn-chaos.dev/report-job-id"]
	if reportJobID != "" {
		var reportJob *krknv1alpha1.ClusterJobStatus
		for i := range scenarioRun.Status.ClusterJobs {
			if scenarioRun.Status.ClusterJobs[i].JobID == reportJobID {
				reportJob = &scenarioRun.Status.ClusterJobs[i]
				break
			}
		}
		if reportJob == nil {
			if !auth.IsAdmin(ctx) {
				writeJSONError(w, http.StatusForbidden, ErrorResponse{Error: "forbidden", Message: "Access denied. Report source job not found"})
				return
			}
		} else if !h.checkJobAccess(w, r, reportJob, groupauth.ActionView, "view") {
			return
		}
	} else if !auth.IsAdmin(ctx) {
		// Reports created before job attribution was added cannot be safely
		// authorized for a non-admin user because their source cluster is unknown.
		writeJSONError(w, http.StatusForbidden, ErrorResponse{Error: "forbidden", Message: "Access denied. Report source is unavailable"})
		return
	}

	var fileData []byte
	if format == "html" {
		if data, ok := configMap.Data["summary.html"]; ok {
			fileData = []byte(data)
		}
	} else if format == "pdf" {
		if data, ok := configMap.BinaryData["summary.pdf"]; ok {
			fileData = data
		}
	}

	if fileData == nil {
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{Error: "internal_error", Message: "Report data not found in ConfigMap"})
		return
	}

	// Set appropriate content type and headers
	if format == "html" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "application/pdf")
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s-%s.%s", runID, "summary", format))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(fileData)))

	if _, err := w.Write(fileData); err != nil {
		log.FromContext(ctx).Error(err, "Failed to write report data")
	}
}

func (h *Handler) ScenariosRunRouter(w http.ResponseWriter, r *http.Request) {
	path := strings.Replace(r.URL.Path, "/api/v2/", "/api/v1/", 1)

	// Normalize v2 paths to v1 so downstream handlers can parse with v1 prefixes
	if path != r.URL.Path {
		r.URL.Path = path
	}

	// Root endpoint: /api/v1/scenarios/run (or /api/v2/scenarios/run normalized)
	if path == ScenariosRunPath {
		switch r.Method {
		case http.MethodPost:
			h.PostScenarioRun(w, r)
		case http.MethodGet:
			h.ListScenarioRuns(w, r)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
				Error:   "method_not_allowed",
				Message: "Method not allowed",
			})
		}
		return
	}

	// Nested endpoints
	if strings.HasPrefix(path, ScenariosRunPath+"/") {
		// Note: WebSocket logs endpoint (/jobs/{jobID}/logs) is handled in server.go
		// before reaching this router, so no need to check for it here
		rollbackParts := strings.Split(strings.TrimPrefix(path, ScenariosRunPath+"/"), "/")
		if len(rollbackParts) == 3 && rollbackParts[1] == "rollback" {
			h.HandleScenarioRollback(w, r, rollbackParts[0], rollbackParts[2])
			return
		}

		// Check for /replay/{jobID} pattern (GET only - scenario replay)
		if strings.HasPrefix(path, ScenariosRunPath+"/replay/") {
			if r.Method == http.MethodGet {
				h.GetScenarioReplay(w, r)
			} else {
				writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
					Error:   "method_not_allowed",
					Message: "Method not allowed",
				})
			}
			return
		}

		// Check for /{scenarioRunName}/config pattern (GET only - scenario run config)
		if strings.HasSuffix(path, "/config") {
			if r.Method == http.MethodGet {
				h.GetScenarioRunConfig(w, r)
			} else {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}

		// Check for /jobs/{jobID} pattern (GET or DELETE single job)
		if strings.HasPrefix(path, ScenariosRunJobsPath+"/") {
			switch r.Method {
			case http.MethodGet:
				h.GetSingleJob(w, r)
			case http.MethodDelete:
				h.DeleteSingleJob(w, r)
			default:
				writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
					Error:   "method_not_allowed",
					Message: "Method not allowed",
				})
			}
			return
		}

		// Check for /reports/status pattern
		if strings.HasSuffix(path, "/reports/status") {
			if r.Method == http.MethodGet {
				h.GetReportStatus(w, r)
			} else {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}

		// Check for /reports/summary.html or /reports/summary.pdf pattern
		if strings.Contains(path, "/reports/summary.") {
			if r.Method == http.MethodGet {
				h.DownloadReport(w, r)
			} else {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}

		// Single scenario run: /api/v1/scenarios/run/{scenarioRunName}
		switch r.Method {
		case http.MethodGet:
			h.GetScenarioRunStatus(w, r)
		case http.MethodDelete:
			h.DeleteScenarioRunComplete(w, r)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, ErrorResponse{
				Error:   "method_not_allowed",
				Message: "Method not allowed",
			})
		}
		return
	}

	writeJSONError(w, http.StatusNotFound, ErrorResponse{
		Error:   "not_found",
		Message: "Not found",
	})
}

// convertMetaTime converts metav1.Time to *time.Time
func convertMetaTime(mt *metav1.Time) *time.Time {
	if mt == nil {
		return nil
	}
	t := mt.Time
	return &t
}

// averageResiliencyScore returns the average score from successfully calculated
// per-cluster resiliency scores, or nil if none have been calculated yet.
func averageResiliencyScore(scores []krknv1alpha1.ClusterResiliencyScore) *float64 {
	var sum float64
	var count int
	for _, s := range scores {
		if s.Status == "calculated" {
			sum += s.Score
			count++
		}
	}
	if count == 0 {
		return nil
	}
	avg := sum / float64(count)
	return &avg
}

// NOTE: deleteTargetRequest was removed - KrknTargetRequest is now owned by ScenarioRun
// and will be automatically deleted via Kubernetes garbage collection when ScenarioRun is deleted.
// This ensures the Secret (which is owned by KrknTargetRequest) remains available for job retries.
