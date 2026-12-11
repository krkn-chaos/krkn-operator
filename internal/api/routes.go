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

package api

// API version constants
// When bumping API version, only change APIVersion constant
const (
	// APIVersion is the current API version
	APIVersion = "v1"

	// APIBasePath is the base path for all API endpoints
	APIBasePath = "/api/" + APIVersion
)

// Authentication endpoints
const (
	AuthBasePath     = APIBasePath + "/auth"
	AuthIsRegistered = AuthBasePath + "/is-registered"
	AuthRegister     = AuthBasePath + "/register"
	AuthLogin        = AuthBasePath + "/login"
	AuthRefresh      = AuthBasePath + "/refresh"
	AuthLogout       = AuthBasePath + "/logout"
	AuthSession      = AuthBasePath + "/session"
	AuthProviders    = AuthBasePath + "/providers"
	OIDCBasePath     = AuthBasePath + "/oidc"
	KeycloakStart    = OIDCBasePath + "/keycloak/login"
	KeycloakCallback = OIDCBasePath + "/keycloak/callback"
)

// Core resource endpoints
const (
	HealthPath                    = APIBasePath + "/health"
	ComponentsPath                = APIBasePath + "/components"
	ClustersPath                  = APIBasePath + "/clusters"
	NodesPath                     = APIBasePath + "/nodes"
	TerminalPath                  = APIBasePath + "/terminal"
	TerminalAvailableCommandsPath = TerminalPath + "/available-commands"
)

// Legacy targets endpoints (deprecated, use OperatorTargetsPath)
const (
	TargetsPath = APIBasePath + "/targets"
)

// Scenarios endpoints
const (
	ScenariosPath        = APIBasePath + "/scenarios"
	ScenariosDetailPath  = ScenariosPath + "/detail"
	ScenariosGlobalsPath = ScenariosPath + "/globals"
	ScenariosRunPath     = ScenariosPath + "/run"
	ScenariosRunJobsPath = ScenariosRunPath + "/jobs"
)

// Dashboard endpoints
const (
	DashboardPath           = APIBasePath + "/dashboard"
	DashboardActiveRunsPath = DashboardPath + "/active-runs"
)

// User management endpoints
const (
	UsersPath             = APIBasePath + "/users"
	GroupsPath            = APIBasePath + "/groups"
	IdentityProvidersPath = APIBasePath + "/identity-providers"
	IdentityBlocksPath    = APIBasePath + "/identity-blocks"
	MCPClientsPath        = APIBasePath + "/mcp-clients"

	// MCPPath is the Streamable HTTP MCP endpoint. It lives outside /api/v1
	// because it is not a versioned REST resource, but under /api/ so the
	// console nginx proxy reaches it without configuration changes.
	MCPPath = "/api/mcp"
	// MCPEnabledEnv enables the MCP endpoint when set to "true".
	MCPEnabledEnv = "KRKN_MCP_ENABLED"
)

// Typed agent facade endpoints (mcpClient opaque Bearer tokens only,
// authenticated per-request via Handler.AuthenticateAgent)
const (
	// AgentBasePath is the base path for the typed mcpClient agent facade.
	AgentBasePath = APIBasePath + "/agent"
	// AgentWhoAmIPath serves krkn_whoami.
	AgentWhoAmIPath = AgentBasePath + "/whoami"
	// AgentClustersDiscoverPath serves krkn_list_clusters. MUTATING
	// discovery (may create/reuse a mcpClient-owned KrknTargetRequest); never
	// advertised as read-only.
	AgentClustersDiscoverPath = AgentBasePath + "/clusters/discover"
	// AgentScenarioRunStartPath serves krkn_run_scenario.
	AgentScenarioRunStartPath = AgentBasePath + "/scenario-runs/start"
	// AgentScenarioRunReplayPath serves krkn_replay_scenario_run.
	AgentScenarioRunReplayPath = AgentBasePath + "/scenario-runs/replay"
	// AgentScenarioRunCancelJobPath serves krkn_cancel_job.
	AgentScenarioRunCancelJobPath = AgentBasePath + "/scenario-runs/cancel-job"
	// AgentScenarioRunDeletePath serves krkn_delete_scenario_run
	// (complete deletion including jobs).
	AgentScenarioRunDeletePath = AgentBasePath + "/scenario-runs/delete"
	// AgentGraphRunStartWorkflowPath serves krkn_run_workflow.
	AgentGraphRunStartWorkflowPath = AgentBasePath + "/graph-runs/start-workflow"
	// AgentGraphRunReplayPath serves krkn_replay_graph_run.
	AgentGraphRunReplayPath = AgentBasePath + "/graph-runs/replay"
	// AgentGraphRunDeletePath serves krkn_delete_graph_run.
	AgentGraphRunDeletePath = AgentBasePath + "/graph-runs/delete"
	// AgentScenarioRunsListPath serves krkn_list_scenario_runs.
	AgentScenarioRunsListPath = AgentBasePath + "/scenario-runs/list"
	// AgentScenarioRunsGetPath serves krkn_get_scenario_run.
	AgentScenarioRunsGetPath = AgentBasePath + "/scenario-runs/get"
	// AgentScenarioRunJobLogsPath serves krkn_get_job_logs.
	AgentScenarioRunJobLogsPath = AgentBasePath + "/scenario-runs/job-logs"
	// AgentScenarioRunConfigPath serves krkn_get_scenario_run_config.
	AgentScenarioRunConfigPath = AgentBasePath + "/scenario-runs/config"
	// AgentScenarioRunReportStatusPath serves krkn_get_report_status.
	AgentScenarioRunReportStatusPath = AgentBasePath + "/scenario-runs/report-status"
	// AgentScenariosListPath serves krkn_list_scenarios.
	AgentScenariosListPath = AgentBasePath + "/scenarios/list"
	// AgentScenarioDetailPath serves krkn_get_scenario_detail.
	AgentScenarioDetailPath = AgentBasePath + "/scenarios/detail"
	// AgentResourcesAvailablePath serves krkn_list_available_resources.
	AgentResourcesAvailablePath = AgentBasePath + "/resources/available"
	// AgentGraphRunsListPath serves krkn_list_graph_runs.
	AgentGraphRunsListPath = AgentBasePath + "/graph-runs/list"
	// AgentGraphRunsGetPath serves krkn_get_graph_run.
	AgentGraphRunsGetPath = AgentBasePath + "/graph-runs/get"
	// AgentWorkflowsListPath serves krkn_list_workflows.
	AgentWorkflowsListPath = AgentBasePath + "/workflows/list"
	// AgentWorkflowGetPath serves krkn_get_workflow.
	AgentWorkflowGetPath = AgentBasePath + "/workflows/get"
	// AgentRegistriesListPath serves krkn_list_registries (read-only
	// registry listing; registry CREATE is deliberately not exposed).
	AgentRegistriesListPath = AgentBasePath + "/registries/list"
	// AgentTargetsListPath serves krkn_list_registered_targets
	// (metadata-only; distinct from the mutating cluster discovery route).
	AgentTargetsListPath = AgentBasePath + "/targets/list"
	// AgentProvidersConfigPath serves krkn_get_provider_config.
	AgentProvidersConfigPath = AgentBasePath + "/providers/config"
	// AgentElasticsearchConfigsListPath serves
	// krkn_list_elasticsearch_configs (access-filtered; config CREATE is
	// deliberately not exposed).
	AgentElasticsearchConfigsListPath = AgentBasePath + "/elasticsearch/configs/list"
	// AgentElasticsearchQueryPath serves krkn_query_elasticsearch
	// (allowlisted typed query shape; enforces access parity).
	AgentElasticsearchQueryPath = AgentBasePath + "/elasticsearch/query"
	// AgentActiveRunsPath serves krkn_get_active_runs
	// (visibility-scoped, not the operator's global dashboard endpoint).
	AgentActiveRunsPath = AgentBasePath + "/active-runs"
	// AgentScenarioRunRollbackAvailabilityPath serves
	// krkn_get_rollback_eligibility (read-only eligibility probe bound to a
	// run the caller can view).
	AgentScenarioRunRollbackAvailabilityPath = AgentBasePath + "/scenario-runs/rollback-availability"
	// AgentScenarioRunRollbackPath serves krkn_trigger_rollback
	// (job-scoped rollback attempt; never an admin-wide restore).
	AgentScenarioRunRollbackPath = AgentBasePath + "/scenario-runs/rollback"
	// AgentSignatureVerificationGetPath serves
	// krkn_get_signature_verification. READ ONLY: the update direction is
	// admin-only hard gate and is not exposed.
	AgentSignatureVerificationGetPath = AgentBasePath + "/signature-verification/get"
	// AgentScenarioGlobalsGetPath serves krkn_get_scenario_globals.
	// READ ONLY: the update direction is not exposed (no persistent globals
	// store) and is not exposed.
	AgentScenarioGlobalsGetPath = AgentBasePath + "/scenario-globals/get"
	// AgentFilesListPath serves krkn_list_files (metadata only).
	AgentFilesListPath = AgentBasePath + "/files/list"
	// AgentFilesUploadPath serves krkn_upload_file.
	AgentFilesUploadPath = AgentBasePath + "/files/upload"
	// AgentFilesDeletePath serves krkn_delete_file.
	AgentFilesDeletePath = AgentBasePath + "/files/delete"
	// AgentScenarioRunReportPath serves krkn_download_report.
	AgentScenarioRunReportPath = AgentBasePath + "/scenario-runs/report"
	// AgentGraphRunConfigPath serves krkn_get_graph_run_config.
	AgentGraphRunConfigPath = AgentBasePath + "/graph-runs/config"
	// AgentWorkflowCreatePath serves krkn_create_workflow.
	AgentWorkflowCreatePath = AgentBasePath + "/workflows/create"
	// AgentWorkflowUpdatePath serves krkn_update_workflow.
	AgentWorkflowUpdatePath = AgentBasePath + "/workflows/update"
	// AgentWorkflowDeletePath serves krkn_delete_workflow.
	AgentWorkflowDeletePath = AgentBasePath + "/workflows/delete"
	// AgentGraphRunCreatePath serves krkn_run_graph (direct submission,
	// no saved template).
	AgentGraphRunCreatePath = AgentBasePath + "/graph-runs/create"
	// AgentGraphRunCancelPath serves krkn_cancel_graph_run (facade
	// composed per-job cancellation fan-out).
	AgentGraphRunCancelPath = AgentBasePath + "/graph-runs/cancel"
)

// Registry management endpoints
const (
	RegistriesPath          = APIBasePath + "/registries"
	RegistriesAvailablePath = RegistriesPath + "/available"
)

// File management endpoints
const (
	FilesPath          = APIBasePath + "/files"
	FilesAvailablePath = FilesPath + "/available"
)

// WorkspacesPath is the base path for published PVC workspace endpoints.
const WorkspacesPath = APIBasePath + "/workspaces"
const WorkspacePVCsPath = WorkspacesPath + "/pvcs/available"

// Workflow management endpoints
const (
	WorkflowsPath          = APIBasePath + "/workflows"
	WorkflowsAvailablePath = WorkflowsPath + "/available"
)

// Provider endpoints
const (
	ProvidersPath      = APIBasePath + "/providers"
	ProviderConfigPath = APIBasePath + "/provider-config"
)

// Operator configuration endpoints
const (
	OperatorPath                      = APIBasePath + "/operator"
	OperatorTargetsPath               = OperatorPath + "/targets"
	SignatureVerificationSettingsPath = OperatorPath + "/signature-verification"
)

// Graph Run endpoints
const (
	GraphRunsPath = APIBasePath + "/graphruns"
)

// Elasticsearch config endpoints
const (
	ElasticsearchConfigsPath = APIBasePath + "/elasticsearch-configs"
	// ElasticsearchQueryPath runs a telemetry search against a saved config
	ElasticsearchQueryPath = APIBasePath + "/elasticsearch-query"
	// ElasticsearchAlertsQueryPath runs an alerts search against a saved config.
	ElasticsearchAlertsQueryPath = APIBasePath + "/elasticsearch-alerts-query"
)

// Krkn-AI configuration, run, and artifact endpoints.
const (
	KrknAIPath = APIBasePath + "/krkn-ai"
)

// Backup and restore endpoints
const (
	// BackupPath is the endpoint for downloading operator configuration backups.
	BackupPath = APIBasePath + "/backup"
	// RestorePath is the endpoint for uploading backups to restore and querying restore job status.
	RestorePath = APIBasePath + "/restore"
)

// Cloud credential endpoints
const (
	CloudCredentialsPath          = APIBasePath + "/cloud-credentials"
	CloudCredentialsAvailablePath = CloudCredentialsPath + "/available"
)

// krkn-visualize endpoints
const (
	VisualizePath = APIBasePath + "/visualize"
)
