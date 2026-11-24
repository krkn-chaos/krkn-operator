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

Assisted-by: Claude Sonnet 4.5 (claude-sonnet-4-5@20250929)
*/

// Package api provides HTTP API handlers and server implementation for the krkn-operator.
// It includes endpoints for authentication, target management, scenario execution, and user management.
//
// @title Krkn Operator API
// @version 2.0
// @description REST and WebSocket API for Krkn chaos engineering operator.
// @description
// @description **API Versions:**
// @description - **v1** - REST API with polling (deprecated but maintained)
// @description - **v2** - REST API with v2-specific resources + WebSocket real-time updates
// @description
// @description **WebSocket Authentication (v2):**
// @description WebSocket endpoints use JWT via subprotocol header:
// @description - JavaScript: `new WebSocket(url, 'access_token.' + jwtToken)`
// @description - Header: `Sec-WebSocket-Protocol: access_token.<jwt_token>`
// @description
// @description **Migration Path:**
// @description 1. v1 REST → v2 REST (no changes, just update base path)
// @description 2. v2 REST → v2 WebSocket (replace polling with multiplexed WebSocket)
// @termsOfService https://krkn-chaos.dev/terms
//
// @contact.name Krkn Team
// @contact.url https://github.com/krkn-chaos/krkn-operator
// @contact.email krkn-chaos@googlegroups.com
//
// @license.name Apache 2.0
// @license.url http://www.apache.org/licenses/LICENSE-2.0.html
//
// @host localhost:8080
// @BasePath /api/v1
//
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description JWT token obtained from /api/v1/auth/login or /api/v2/auth/login. Format: "Bearer {token}"
package api

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	httpSwagger "github.com/swaggo/http-swagger"
	"golang.org/x/time/rate"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	_ "github.com/krkn-chaos/krkn-operator/internal/api/docs" // Import generated docs
	v2 "github.com/krkn-chaos/krkn-operator/internal/api/v2"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/krknaiserver"
	"github.com/krkn-chaos/krkn-operator/pkg/wsorigin"
)

// Server represents the REST API server
type Server struct {
	server          *http.Server
	handler         *Handler
	v2Handler       *v2.Handler
	authMiddleware  *auth.Middleware
	identityChecker *k8sUserStatusChecker
	secretManager   *auth.SecretManager
	// cancelCleanup stops background goroutines (e.g., rate limiter cleanup).
	// context.CancelFunc is idempotent, so Shutdown can be called multiple times
	// safely without panicking.
	cancelCleanup context.CancelFunc
}

// TrustedProxyCIDRsEnv is the environment variable used to configure the
// comma-separated CIDR ranges (or bare IPs) whose forwarding headers
// (X-Forwarded-For / X-Real-IP) are trusted when deriving the client IP for
// rate limiting. When unset, forwarding headers are ignored and RemoteAddr is
// always used, preventing clients from spoofing rate-limit keys.
const TrustedProxyCIDRsEnv = "TRUSTED_PROXY_CIDRS"

// WebSocketAllowedOriginsEnv is the environment variable used to enable and
// configure WebSocket Origin enforcement. It takes a comma-separated list of
// origins (e.g. "https://console.example.com") that are accepted in addition to
// same-origin requests.
//
// Enforcement is opt-in: when unset (the default), all origins are accepted.
// This is safe because WebSocket auth uses a JWT in the Sec-WebSocket-Protocol
// subprotocol (not ambient cookies), so cross-site WebSocket hijacking does not
// apply. Set this only to add same-origin + allow-list enforcement as optional
// defense-in-depth.
const WebSocketAllowedOriginsEnv = "WEBSOCKET_ALLOWED_ORIGINS"

// NewServer creates a new API server
//
// Parameters:
//   - port: HTTP port to listen on
//   - k8sClient: Kubernetes client
//   - clientset: Kubernetes clientset
//   - namespace: Namespace for Krkn resources and target providers
//   - grpcServerAddr: gRPC server address
//   - secretManager: JWT secret manager (must be started before API server receives traffic)
//   - krknAI: Krkn-AI creation state and installation-level artifact service credentials
//
// Returns a new Server instance
func NewServer(port int, k8sClient client.Client, clientset kubernetes.Interface, namespace, grpcServerAddr string, secretManager *auth.SecretManager, krknAI KrknAIServiceConfig) *Server {
	return NewServerWithComponentNamespace(port, k8sClient, clientset, namespace, namespace, grpcServerAddr, secretManager, krknAI)
}

// NewServerWithComponentNamespace creates a server whose component versions
// are read from componentNamespace, independently of the Krkn resource namespace.
func NewServerWithComponentNamespace(port int, k8sClient client.Client, clientset kubernetes.Interface, namespace, componentNamespace, grpcServerAddr string, secretManager *auth.SecretManager, krknAI KrknAIServiceConfig) *Server {
	handler := NewHandler(k8sClient, clientset, namespace, grpcServerAddr, secretManager, krknAI)
	handler.componentNamespace = componentNamespace

	// Create auth middleware using SecretManager
	// The SecretManager is started as a Runnable before the API server starts
	// so the JWT secret is guaranteed to be loaded when the first request arrives
	getTokenGen := func() *auth.TokenGenerator {
		tokenGen, err := secretManager.GetTokenGenerator()
		if err != nil {
			// This should never happen if SecretManager started successfully
			// Return nil and let middleware return 503 Service Unavailable
			log.Log.Error(err, "CRITICAL: Failed to get TokenGenerator from SecretManager")
			return nil
		}
		return tokenGen
	}
	authMw := auth.NewLazyMiddleware(getTokenGen)

	// Set up user active status check: after JWT validation, verify the user account
	// is still active by looking up the KrknUser CR. Uses a 1-minute TTL cache to
	// avoid hitting the API server on every request.
	userChecker := newK8sUserStatusChecker(k8sClient, namespace)
	userChecker.providerStore = handler.providerStore
	cachedChecker := auth.NewCachedUserStatusChecker(userChecker, 1*time.Minute)
	authMw.SetUserStatusChecker(cachedChecker)
	authMw.SetExternalIdentityChecker(userChecker)

	// Create v2 handler (WebSocket support only, REST reuses v1 handlers)
	getTokenGenCtx := func(ctx context.Context) (*auth.TokenGenerator, error) {
		return secretManager.GetTokenGenerator()
	}
	v2Handler := v2.NewHandler(k8sClient, namespace, handler, getTokenGenCtx)
	v2Handler.WsHandler.SetExternalIdentityChecker(userChecker)
	v2Handler.WsHandler.SetUserStatusChecker(cachedChecker)
	handler.externalIdentityChecker = userChecker // handler implements AuthorizationChecker
	handler.userStatusChecker = cachedChecker

	// Strict per-IP rate limiter for the login endpoint only: 5 requests per
	// minute, burst of 10. Login is the password brute-force surface, so it is
	// the one endpoint that warrants aggressive limiting.
	loginRateLimiter := newIPRateLimiter(rate.Every(12*time.Second), 10) // 5 per minute = 1 every 12s

	// Permissive per-IP rate limiter for the other public auth endpoints
	// (is-registered, register). These carry no password-guessing surface
	// (is-registered is a global boolean the console polls repeatedly; register
	// is gated elsewhere), so the limiter here only guards against outright abuse
	// without interfering with normal frontend use.
	publicAuthRateLimiter := newIPRateLimiter(rate.Every(time.Second), 30) // 60 per minute, burst 30

	// Trust forwarding headers only from explicitly configured proxies so
	// clients cannot spoof the rate-limit key. Unset means RemoteAddr is used.
	if raw := os.Getenv(TrustedProxyCIDRsEnv); raw != "" {
		cidrs, invalid := parseTrustedProxyCIDRs(raw)
		loginRateLimiter.setTrustedProxies(cidrs)
		publicAuthRateLimiter.setTrustedProxies(cidrs)
		if len(invalid) > 0 {
			log.Log.WithName("rate-limiter").Info("Ignoring invalid trusted proxy CIDRs",
				"invalid", invalid, "env", TrustedProxyCIDRsEnv)
		}
	}

	// Cookie-authenticated WebSockets always require same-origin or an explicit
	// allowed Origin. Legacy bearer-subprotocol sockets retain opt-in checks.
	if raw := os.Getenv(WebSocketAllowedOriginsEnv); raw != "" {
		origins := strings.Split(raw, ",")
		invalid := wsorigin.SetAllowedOrigins(origins)
		log.Log.WithName("websocket-origin").Info("WebSocket origin enforcement enabled",
			"allowedOrigins", origins, "env", WebSocketAllowedOriginsEnv)
		if len(invalid) > 0 {
			log.Log.WithName("websocket-origin").Info("Ignoring invalid allowed origins",
				"invalid", invalid, "env", WebSocketAllowedOriginsEnv)
		}
	} else {
		log.Log.WithName("websocket-origin").Info(
			"WebSocket extra origins unset; cookie sockets require same-origin, legacy JWT sockets accept all origins",
			"env", WebSocketAllowedOriginsEnv)
	}

	cleanupCtx, cancelCleanup := context.WithCancel(context.Background())
	loginRateLimiter.startCleanup(cleanupCtx, 10*time.Minute, 10*time.Minute)
	publicAuthRateLimiter.startCleanup(cleanupCtx, 10*time.Minute, 10*time.Minute)
	loginRateLimit := rateLimitMiddleware(loginRateLimiter)
	publicAuthRateLimit := rateLimitMiddleware(publicAuthRateLimiter)

	// Preserve legacy bearer-subprotocol WebSocket behavior. Cookie sockets
	// pass through the full session/identity middleware before upgrade.
	wsAuth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Sec-WebSocket-Protocol") != "" && r.Header.Get(auth.AuthorizationHeader) == "" {
				next.ServeHTTP(w, r)
				return
			}
			authMw.RequireAuth(next).ServeHTTP(w, r)
		})
	}
	mux := http.NewServeMux()

	// Public authentication endpoints (no auth required). Only login is strictly
	// limited (brute-force protection); the rest are loosely limited.
	mux.Handle(AuthIsRegistered, publicAuthRateLimit(http.HandlerFunc(handler.IsRegistered)))
	mux.Handle(AuthRegister, publicAuthRateLimit(http.HandlerFunc(handler.Register)))
	mux.Handle(AuthLogin, loginRateLimit(http.HandlerFunc(handler.Login)))
	mux.Handle(AuthSession, authMw.RequireAuth(http.HandlerFunc(handler.GetSession)))
	// A stale or revoked cookie must still be removable by the browser.
	mux.Handle(AuthLogout, publicAuthRateLimit(http.HandlerFunc(handler.LogoutSession)))
	mux.Handle(AuthProviders, publicAuthRateLimit(http.HandlerFunc(handler.PublicIdentityProviders)))
	mux.Handle(OIDCBasePath+"/", publicAuthRateLimit(http.HandlerFunc(handler.OIDCRouter)))

	// Authenticated endpoints - user and admin access
	mux.Handle(HealthPath, authMw.RequireAuth(http.HandlerFunc(handler.HealthCheck)))
	mux.Handle(ComponentsPath, authMw.RequireAuth(http.HandlerFunc(handler.ListComponents)))
	mux.Handle(ClustersPath, authMw.RequireAuth(http.HandlerFunc(handler.GetClusters)))
	mux.Handle(NodesPath, authMw.RequireAuth(http.HandlerFunc(handler.GetNodes)))
	mux.Handle(TerminalPath, authMw.RequireAuth(http.HandlerFunc(handler.ExecuteTerminal)))
	mux.Handle(TerminalAvailableCommandsPath, authMw.RequireAuth(http.HandlerFunc(handler.GetAvailableCommands)))
	mux.Handle(TargetsPath, authMw.RequireAuth(http.HandlerFunc(handler.TargetsHandler)))
	mux.Handle(TargetsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.TargetsHandler)))

	// Scenario endpoints - user and admin access
	mux.Handle(ScenariosPath, authMw.RequireAuth(http.HandlerFunc(handler.PostScenarios)))
	mux.Handle(ScenariosDetailPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.PostScenarioDetail)))
	mux.Handle(ScenariosGlobalsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.PostScenarioGlobals)))

	// WebSocket endpoint for log streaming - handles JWT auth internally via Sec-WebSocket-Protocol
	// MUST be registered BEFORE the catch-all ScenariosRunPath to match first
	mux.HandleFunc(ScenariosRunPath+"/", func(w http.ResponseWriter, r *http.Request) {
		// Check if this is a WebSocket logs request
		if strings.Contains(r.URL.Path, "/jobs/") && strings.HasSuffix(r.URL.Path, "/logs") {
			// WebSocket endpoint - auth handled internally via subprotocol
			wsAuth(http.HandlerFunc(handler.GetScenarioRunLogs)).ServeHTTP(w, r)
			return
		}
		// All other ScenariosRunPath endpoints require HTTP JWT auth
		authMw.RequireAuth(http.HandlerFunc(handler.ScenariosRunRouter)).ServeHTTP(w, r)
	})

	// Scenario run endpoints - user and admin access
	mux.Handle(ScenariosRunPath, authMw.RequireAuth(http.HandlerFunc(handler.ScenariosRunRouter)))

	// Dashboard endpoints - user and admin access
	mux.Handle(DashboardActiveRunsPath, authMw.RequireAuth(http.HandlerFunc(handler.GetActiveRunsOverview)))

	// User management endpoints - authenticated users
	mux.Handle(UsersPath, authMw.RequireAuth(http.HandlerFunc(handler.UsersRouter)))
	mux.Handle(UsersPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.UsersRouter)))

	// User group management endpoints - admin only
	mux.Handle(GroupsPath, authMw.RequireAuth(http.HandlerFunc(handler.GroupsRouter)))
	mux.Handle(IdentityProvidersPath, authMw.RequireAuth(http.HandlerFunc(handler.IdentityProviders)))
	mux.Handle(IdentityProvidersPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.IdentityProvidersRouter)))
	mux.Handle(IdentityBlocksPath, authMw.RequireAuth(http.HandlerFunc(handler.IdentityBlocks)))
	mux.Handle(IdentityBlocksPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.IdentityBlocks)))
	mux.Handle(GroupsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.GroupsRouter)))

	// MCPClient account management endpoints - admin only
	mux.Handle(MCPClientsPath, authMw.RequireAuth(http.HandlerFunc(handler.MCPClientsRouter)))
	mux.Handle(MCPClientsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.MCPClientsRouter)))

	// Typed agent facade endpoints - mcpClient bearer tokens only,
	// authenticated per-request inside the handlers; independent of the
	// MCP endpoint toggle above.
	mux.Handle(AgentWhoAmIPath, http.HandlerFunc(handler.AgentWhoAmI))
	mux.Handle(AgentClustersDiscoverPath, http.HandlerFunc(handler.AgentListClusters))
	mux.Handle(AgentScenarioRunStartPath, http.HandlerFunc(handler.AgentRunScenario))
	mux.Handle(AgentScenarioRunReplayPath, http.HandlerFunc(handler.AgentReplayScenarioRun))
	mux.Handle(AgentScenarioRunCancelJobPath, http.HandlerFunc(handler.AgentCancelJob))
	mux.Handle(AgentScenarioRunDeletePath, http.HandlerFunc(handler.AgentDeleteScenarioRun))
	mux.Handle(AgentGraphRunStartWorkflowPath, http.HandlerFunc(handler.AgentRunWorkflow))
	mux.Handle(AgentGraphRunReplayPath, http.HandlerFunc(handler.AgentReplayGraphRun))
	mux.Handle(AgentGraphRunDeletePath, http.HandlerFunc(handler.AgentDeleteGraphRun))

	// Scenario run reads and run detail reads.
	mux.Handle(AgentScenarioRunsListPath, http.HandlerFunc(handler.AgentListScenarioRuns))
	mux.Handle(AgentScenarioRunsGetPath, http.HandlerFunc(handler.AgentGetScenarioRun))
	mux.Handle(AgentScenarioRunJobLogsPath, http.HandlerFunc(handler.AgentGetJobLogs))
	mux.Handle(AgentScenarioRunConfigPath, http.HandlerFunc(handler.AgentGetScenarioRunConfig))
	mux.Handle(AgentScenarioRunReportStatusPath, http.HandlerFunc(handler.AgentGetReportStatus))

	// Catalog and available-resources reads.
	mux.Handle(AgentScenariosListPath, http.HandlerFunc(handler.AgentListScenarios))
	mux.Handle(AgentScenarioDetailPath, http.HandlerFunc(handler.AgentGetScenarioDetail))
	mux.Handle(AgentResourcesAvailablePath, http.HandlerFunc(handler.AgentListAvailableResources))

	// Graph run reads.
	mux.Handle(AgentGraphRunsListPath, http.HandlerFunc(handler.AgentListGraphRuns))
	mux.Handle(AgentGraphRunsGetPath, http.HandlerFunc(handler.AgentGetGraphRun))

	// Workflow reads.
	mux.Handle(AgentWorkflowsListPath, http.HandlerFunc(handler.AgentListWorkflows))
	mux.Handle(AgentWorkflowGetPath, http.HandlerFunc(handler.AgentGetWorkflow))

	// Platform resource reads: registries, registered targets and
	// provider config — read-only metadata, never credentials.
	mux.Handle(AgentRegistriesListPath, http.HandlerFunc(handler.AgentListRegistries))
	mux.Handle(AgentTargetsListPath, http.HandlerFunc(handler.AgentListRegisteredTargets))
	mux.Handle(AgentProvidersConfigPath, http.HandlerFunc(handler.AgentGetProviderConfig))

	// Elasticsearch reads and active-run summary: access-filtered
	// config list, scoped typed queries and a visibility-scoped (not
	// global) active-run overview.
	mux.Handle(AgentElasticsearchConfigsListPath, http.HandlerFunc(handler.AgentListElasticsearchConfigs))
	mux.Handle(AgentElasticsearchQueryPath, http.HandlerFunc(handler.AgentQueryElasticsearch))
	mux.Handle(AgentActiveRunsPath, http.HandlerFunc(handler.AgentGetActiveRuns))
	// Run-scoped rollback eligibility + trigger, both bound to a run
	// the mcpClient can view; the trigger rechecks eligibility at execution.
	mux.Handle(AgentScenarioRunRollbackAvailabilityPath, http.HandlerFunc(handler.AgentGetRollbackAvailability))
	mux.Handle(AgentScenarioRunRollbackPath, http.HandlerFunc(handler.AgentTriggerRollback))

	// Signature verification and scenario globals reads (reads only;
	// update directions are not routed).
	mux.Handle(AgentSignatureVerificationGetPath, http.HandlerFunc(handler.AgentGetSignatureVerification))
	mux.Handle(AgentScenarioGlobalsGetPath, http.HandlerFunc(handler.AgentGetScenarioGlobals))
	// File list/upload/delete.
	mux.Handle(AgentFilesListPath, http.HandlerFunc(handler.AgentListFiles))
	mux.Handle(AgentFilesUploadPath, http.HandlerFunc(handler.AgentUploadFile))
	mux.Handle(AgentFilesDeletePath, http.HandlerFunc(handler.AgentDeleteFile))

	// Report download and graph run config.
	mux.Handle(AgentScenarioRunReportPath, http.HandlerFunc(handler.AgentDownloadReport))
	mux.Handle(AgentGraphRunConfigPath, http.HandlerFunc(handler.AgentGetGraphRunConfig))
	// Workflow writes.
	// Workflow writes and direct graph runs.
	mux.Handle(AgentWorkflowCreatePath, http.HandlerFunc(handler.AgentCreateWorkflow))
	mux.Handle(AgentWorkflowUpdatePath, http.HandlerFunc(handler.AgentUpdateWorkflow))
	mux.Handle(AgentWorkflowDeletePath, http.HandlerFunc(handler.AgentDeleteWorkflow))
	mux.Handle(AgentGraphRunCreatePath, http.HandlerFunc(handler.AgentCreateGraphRun))
	mux.Handle(AgentGraphRunCancelPath, http.HandlerFunc(handler.AgentCancelGraphRun))

	// MCP endpoint - opt-in, mcpClient bearer tokens only
	if os.Getenv(MCPEnabledEnv) == "true" {
		mux.Handle(MCPPath, handler.newMCPHTTPHandler())
		log.Log.WithName("mcp").Info("MCP endpoint enabled", "path", MCPPath)
	} else {
		log.Log.WithName("mcp").Info("MCP endpoint disabled", "path", MCPPath)
	}

	// Registry management endpoints - CRUD: admin only, available: all users
	mux.Handle(RegistriesPath, authMw.RequireAuth(http.HandlerFunc(handler.RegistriesRouter)))
	mux.Handle(RegistriesPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.RegistriesRouter)))
	mux.Handle(RegistriesAvailablePath, authMw.RequireAuth(http.HandlerFunc(handler.ListAvailableRegistries)))

	// File management endpoints - CRUD: admin only, available: all users
	mux.Handle(FilesPath, authMw.RequireAuth(http.HandlerFunc(handler.FilesRouter)))
	mux.Handle(FilesPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.FilesRouter)))
	mux.Handle(WorkspacesPath, authMw.RequireAuth(http.HandlerFunc(handler.WorkspaceRouter)))
	mux.Handle(WorkspacesPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.WorkspaceRouter)))
	mux.Handle(FilesAvailablePath, authMw.RequireAuth(http.HandlerFunc(handler.ListAvailableFiles)))

	// Workflow management endpoints - CRUD: authenticated users, list all: admin only, available: all users
	// Register /available before generic /workflows to avoid path collision
	mux.Handle(WorkflowsAvailablePath, authMw.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handler.ListAvailableWorkflows(w, r)
	})))
	mux.Handle(WorkflowsPath, authMw.RequireAuth(http.HandlerFunc(handler.WorkflowsRouter)))
	mux.Handle(WorkflowsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.WorkflowsRouter)))

	// Provider config endpoints - admin only (POST), user and admin (GET)
	// Note: handler.ProviderConfigHandler internally handles method-based authorization
	mux.Handle(ProviderConfigPath, authMw.RequireAuth(http.HandlerFunc(handler.ProviderConfigHandler)))
	mux.Handle(ProviderConfigPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.ProviderConfigHandler)))

	// Provider endpoints - GET: user and admin, PATCH: admin only
	// Note: handler.ProvidersRouter internally handles method-based authorization
	mux.Handle(ProvidersPath, authMw.RequireAuth(http.HandlerFunc(handler.ProvidersRouter)))
	mux.Handle(ProvidersPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.ProvidersRouter)))

	// Image signature verification settings: GET for all authenticated users,
	// PATCH for administrators only.
	mux.Handle(SignatureVerificationSettingsPath, authMw.RequireAuth(http.HandlerFunc(handler.SignatureVerificationSettingsHandler)))

	// Target CRUD endpoints - GET: user and admin, POST/PUT/DELETE: admin only
	// Note: handler.TargetsCRUDRouter internally handles method-based authorization
	mux.Handle(OperatorTargetsPath, authMw.RequireAuth(http.HandlerFunc(handler.TargetsCRUDRouter)))
	mux.Handle(OperatorTargetsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.TargetsCRUDRouter)))

	// Graph Run endpoints - user and admin access (ownership-based authorization)
	mux.Handle(GraphRunsPath, authMw.RequireAuth(http.HandlerFunc(handler.GraphRunsRouter)))
	mux.Handle(GraphRunsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.GraphRunsRouter)))

	// Krkn-AI artifacts are accessed only through the authenticated operator API.
	mux.Handle(KrknAIPath, authMw.RequireAuth(http.HandlerFunc(handler.KrknAIRouter)))
	mux.Handle(KrknAIPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.KrknAIRouter)))
	// Krkn-AI orchestrator logs authenticate with the JWT access_token subprotocol.
	mux.Handle("/api/v2/ws/krkn-ai/runs/", wsAuth(http.HandlerFunc(handler.GetKrknAIRunLogs)))

	// Swagger UI - public endpoint for API documentation
	mux.Handle("/api/swagger/", httpSwagger.WrapHandler)
	// Elasticsearch config endpoints - admin only
	mux.Handle(ElasticsearchConfigsPath, authMw.RequireAuth(http.HandlerFunc(handler.ElasticsearchConfigsRouter)))
	mux.Handle(ElasticsearchConfigsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.ElasticsearchConfigsRouter)))
	// Elasticsearch telemetry query endpoint - any authenticated user
	mux.Handle(ElasticsearchQueryPath, authMw.RequireAuth(http.HandlerFunc(handler.QueryElasticsearchTelemetry)))
	mux.Handle(ElasticsearchAlertsQueryPath, authMw.RequireAuth(http.HandlerFunc(handler.QueryElasticsearchAlerts)))
	// Cloud credential endpoints
	mux.Handle(CloudCredentialsAvailablePath, authMw.RequireAuth(http.HandlerFunc(handler.ListAvailableCloudCredentials)))
	mux.Handle(CloudCredentialsAvailablePath+"/", authMw.RequireAuth(http.HandlerFunc(handler.ListAvailableCloudCredentials)))
	mux.Handle(CloudCredentialsPath, authMw.RequireAuth(http.HandlerFunc(handler.CloudCredentialsRouter)))
	mux.Handle(CloudCredentialsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.CloudCredentialsRouter)))

	// Backup and restore endpoints - admin only
	mux.Handle(BackupPath, authMw.RequireAuth(http.HandlerFunc(handler.PostBackup)))
	mux.Handle(RestorePath, authMw.RequireAuth(http.HandlerFunc(handler.PostRestore)))
	mux.Handle(RestorePath+"/", authMw.RequireAuth(http.HandlerFunc(handler.GetRestoreStatus)))

	// krkn-visualize endpoints - admin only for POST/DELETE, authenticated for GET
	mux.Handle(VisualizePath, authMw.RequireAuth(http.HandlerFunc(handler.VisualizeRouter)))
	mux.Handle(VisualizePath+"/", authMw.RequireAuth(http.HandlerFunc(handler.VisualizeRouter)))

	// ==================== API v2 Endpoints ====================
	// Existing v2 REST resources reuse v1 handlers; v2-specific resources use dedicated handlers.
	// v2 WebSocket endpoints provide real-time multiplexed updates

	// v2 REST endpoints for gradual migration and v2-specific resources.
	mux.HandleFunc(v2.ScenariosRunPath+"/", func(w http.ResponseWriter, r *http.Request) {
		// Check if this is a WebSocket logs request (same as v1)
		if strings.Contains(r.URL.Path, "/jobs/") && strings.HasSuffix(r.URL.Path, "/logs") {
			// WebSocket endpoint - auth handled internally via subprotocol
			wsAuth(http.HandlerFunc(handler.GetScenarioRunLogs)).ServeHTTP(w, r)
			return
		}
		// All other endpoints require HTTP JWT auth (reuse v1 router)
		authMw.RequireAuth(http.HandlerFunc(handler.ScenariosRunRouter)).ServeHTTP(w, r)
	})
	mux.Handle(v2.ScenariosRunPath, authMw.RequireAuth(http.HandlerFunc(handler.ScenariosRunRouter)))
	mux.Handle(v2.GraphRunsPath, authMw.RequireAuth(http.HandlerFunc(handler.GraphRunsRouter)))
	mux.Handle(v2.GraphRunsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.GraphRunsRouter)))
	mux.Handle(v2.DashboardActiveRunsPath, authMw.RequireAuth(http.HandlerFunc(handler.GetActiveRunsOverview)))
	mux.Handle(v2.JobsPath, authMw.RequireAuth(http.HandlerFunc(handler.ListJobs)))
	mux.Handle(v2.JobsPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.ListJobs)))
	mux.Handle(v2.ResiliencyHistoryPath, authMw.RequireAuth(http.HandlerFunc(handler.QueryResiliencyHistory)))
	mux.Handle(v2.CategoriesPath, authMw.RequireAuth(http.HandlerFunc(handler.CategoriesRouter)))
	mux.Handle(v2.CategoriesPath+"/", authMw.RequireAuth(http.HandlerFunc(handler.CategoriesRouter)))

	// v2 WebSocket endpoints (NEW - real-time multiplexed updates)
	// WebSocket authentication is handled internally via Sec-WebSocket-Protocol header
	mux.Handle(v2.WebSocketRunsPath, wsAuth(http.HandlerFunc(v2Handler.WsHandler.HandleWebSocket)))
	mux.Handle(v2.WebSocketGraphRunsPath, wsAuth(http.HandlerFunc(v2Handler.WsHandler.HandleWebSocket)))
	mux.Handle(v2.WebSocketJobsPath, wsAuth(http.HandlerFunc(v2Handler.WsHandler.HandleWebSocket)))
	mux.Handle(v2.WebSocketDashboardActiveRunsPath, wsAuth(http.HandlerFunc(v2Handler.WsHandler.HandleWebSocket)))

	// v2 WebSocket job logs streaming (reuse v1 handler, just different path)
	// Path pattern: /api/v2/ws/scenarios/run/{scenarioRunName}/jobs/{jobID}/logs
	mux.HandleFunc(v2.WebSocketJobLogsPath, func(w http.ResponseWriter, r *http.Request) {
		// Check if this is a logs request (ends with /logs)
		if strings.Contains(r.URL.Path, "/jobs/") && strings.HasSuffix(r.URL.Path, "/logs") {
			// Reuse v1 handler (it handles path parsing for both v1 and v2)
			wsAuth(http.HandlerFunc(handler.GetScenarioRunLogs)).ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})

	// Wrap mux with middleware chain: logging -> body size limit -> routes
	// maxBodySize is 10MB, applied only to POST/PUT/PATCH requests
	const maxBodySize int64 = 10 << 20 // 10 MB
	const discoveryResponseTimeout = krknaiserver.DefaultDiscoveryTimeout + 30*time.Second
	server := &http.Server{
		Addr: fmt.Sprintf(":%d", port),
		Handler: discoveryResponseDeadlineMiddleware(
			discoveryResponseTimeout,
			loggingMiddleware(maxBodySizeMiddleware(maxBodySize)(mux)),
		),
		ReadHeaderTimeout: 30 * time.Second,  // Prevent Slowloris attacks
		ReadTimeout:       60 * time.Second,  // Total request read timeout
		WriteTimeout:      60 * time.Second,  // Default response write timeout
		IdleTimeout:       120 * time.Second, // Keep-alive timeout
	}

	return &Server{
		server:          server,
		handler:         handler,
		v2Handler:       v2Handler,
		authMiddleware:  authMw,
		secretManager:   secretManager,
		identityChecker: userChecker,
		cancelCleanup:   cancelCleanup,
	}
}

// SetIdentityAPIReader installs an uncached reader for OIDC block and account
// checks. Call this with manager.GetAPIReader() before starting the server so
// a freshly written block is visible across operator replicas immediately.
func (s *Server) SetIdentityAPIReader(reader client.Reader) {
	if reader == nil {
		return
	}
	s.identityChecker.identityReader = reader
	s.handler.identityReader = reader
	s.handler.providerStore.reader = reader
}

// SetKrknAIRunAPIReader installs an uncached reader for individual KrknAIRun
// lookups. This keeps single-run artifact access available without starting a
// KrknAIRun informer when the optional feature is disabled.
func (s *Server) SetKrknAIRunAPIReader(reader client.Reader) {
	if reader != nil {
		s.handler.krknAIRunReader = reader
	}
}

// Start starts the API server
// It waits for the JWT SecretManager to be ready before accepting traffic
func (s *Server) Start(ctx context.Context) error {
	logger := log.FromContext(ctx)
	logger.Info("Starting REST API server (waiting for JWT secret to be ready)", "addr", s.server.Addr)

	// Wait for JWT SecretManager to be ready before starting HTTP server
	// This prevents the server from accepting requests before authentication is configured
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	timeout := time.After(2 * time.Minute) // Max wait time for JWT secret
	for {
		select {
		case <-ctx.Done():
			logger.Info("Context cancelled while waiting for JWT secret")
			return ctx.Err()

		case <-timeout:
			err := fmt.Errorf("timeout waiting for JWT secret to be ready after 2 minutes")
			logger.Error(err, "Timeout waiting for JWT secret to be ready")
			return err

		case <-ticker.C:
			if s.secretManager.IsReady() {
				logger.Info("JWT secret ready, starting HTTP server", "addr", s.server.Addr)
				goto startServer
			}
			logger.V(1).Info("Waiting for JWT secret to be ready...")
		}
	}

startServer:
	errChan := make(chan error, 1)
	go func() {
		// NOTE: The server listens on plain HTTP. TLS termination is expected to be
		// handled externally by the Kubernetes Ingress controller, service mesh
		// (e.g. Istio), or a reverse proxy in front of this service.
		if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	logger.Info("REST API server started and accepting connections", "addr", s.server.Addr)

	select {
	case err := <-errChan:
		return err
	case <-ctx.Done():
		return s.Shutdown()
	}
}

// discoveryResponseDeadlineMiddleware extends only the discovery endpoint's
// response write deadline. Request header and body read timeouts remain owned by
// the server's existing protections.
func discoveryResponseDeadlineMiddleware(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == KrknAIPath+"/discoveries" {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout))
		}
		next.ServeHTTP(w, r)
	})
}

// Shutdown gracefully shuts down the API server and cancels in-flight background jobs.
// It is safe to call multiple times: context.CancelFunc is idempotent, so
// repeated or concurrent invocations do not panic.
func (s *Server) Shutdown() error {
	// Stop background goroutines (rate limiter cleanup, etc.)
	if s.cancelCleanup != nil {
		s.cancelCleanup()
	}
	// Stop backup/restore jobs
	s.handler.Shutdown()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.server.Shutdown(ctx)
}

// maxBodySizeMiddleware returns middleware that limits request body size for
// POST, PUT, and PATCH methods. This prevents clients from sending excessively
// large payloads that could exhaust memory. GET, DELETE, and other methods are
// passed through without modification.
//
// Enforcement happens in two layers so that a payload-too-large is reported
// consistently as 413 Request Entity Too Large (with a JSON body) rather than
// being misclassified downstream as a generic 400 "invalid request body":
//
//  1. When the client advertises a Content-Length larger than the limit, the
//     request is rejected immediately with a 413 before the body is read. This
//     covers virtually all real clients, which send Content-Length for JSON
//     payloads.
//  2. For chunked / unknown-length requests (Content-Length <= 0) the body is
//     wrapped with http.MaxBytesReader, which caps memory usage. Reads past the
//     limit fail with *http.MaxBytesError; handlers surface that as a decode
//     error. Memory is always protected in this case.
func maxBodySizeMiddleware(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
				// Fast path: reject when the declared size already exceeds the
				// limit, returning a precise 413 without reading the body.
				if r.ContentLength > maxBytes {
					writeJSONError(w, http.StatusRequestEntityTooLarge, ErrorResponse{
						Error:   "request_entity_too_large",
						Message: "Request body too large",
					})
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// loggingMiddleware is a logging middleware for HTTP requests.
//
// PII notice: This middleware logs client IP addresses (RemoteAddr) and query
// parameters outside OIDC callbacks, which may contain personal information. Operators
// should ensure log retention and access policies comply with applicable data
// protection regulations (e.g. GDPR). Consider configuring log scrubbing in the
// log aggregation pipeline if query parameters may carry sensitive values.
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Create a response writer wrapper to capture status code
		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(rw, r)

		logger := log.Log.WithName("api")
		logger.Info("HTTP request",
			"method", r.Method,
			"path", r.URL.Path,
			"query", requestQueryForLog(r),
			"status", rw.statusCode,
			"duration", time.Since(start),
			"client_ip", r.RemoteAddr,
		)
	})
}

// requestQueryForLog never records OIDC authorization codes or state values.
func requestQueryForLog(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, OIDCBasePath+"/") && strings.HasSuffix(r.URL.Path, "/callback") {
		return "[redacted]"
	}
	return r.URL.RawQuery
}

// responseWriter wraps http.ResponseWriter to capture the status code
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

// WriteHeader captures the status code
func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// Hijack implements http.Hijacker interface for WebSocket support
func (rw *responseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := rw.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("ResponseWriter does not implement http.Hijacker")
	}
	return hijacker.Hijack()
}

// NeedLeaderElection implements manager.LeaderElectionRunnable
// Returns false because the API server is stateless and should run on all replicas
// to provide high availability. Kubernetes' optimistic concurrency control (resourceVersion)
// handles any potential race conditions when multiple replicas modify the same resources.
func (s *Server) NeedLeaderElection() bool {
	return false
}

// GetV2Handler returns the v2 handler for access to WebSocket broadcaster
// Controllers use this to send real-time updates to WebSocket clients
func (s *Server) GetV2Handler() *v2.Handler {
	return s.v2Handler
}

// HTTPHandler returns the server's fully configured HTTP handler (mux plus
// middleware). It exposes the same request pipeline the listener serves so
// tests can exercise route registration and authentication through the real
// server wiring instead of calling handlers directly.
func (s *Server) HTTPHandler() http.Handler {
	return s.server.Handler
}
