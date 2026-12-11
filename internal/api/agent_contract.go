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

// Package api contains the typed agent facade contracts.
//
// This file defines the typed request and response DTOs for the 21
// POST /api/v1/agent/<operation> routes of the agent facade contract
// (see docs/agent-facade-routes.md for the route table). Every
// struct mirrors the MCP DTOs in internal/mcpserver/types.go field for
// field, including JSON tags; maps and nested objects are never flattened.
//
// Design rules applied:
//   - The mcpClientBinding selector is not exposed: there is no such facade field.
//   - mcpClient Bearer token auth: no identity, token, mcpClient name, principal
//     or tenant field appears in any request or response body.
//   - There is no approvalReference field anywhere.
//   - All 21 operations are preserved with their native names.
//
// Requiredness: every input field marked UNVERIFIED-FROM-DECLARATIONS has
// requiredness unproven by the source declarations — `omitempty` governs Go
// JSON serialization only and says nothing about handler validation. No
// jsonschema validation is enforced here (declaration + JSON round-trip only);
// the native tool schemas are captured separately for acceptance.
//
// Encoding behavior (asserted by agent_contract_test.go): encoding/json
// tolerates unknown fields on decode (they are silently ignored) and pointer
// fields accept their scalar value or null; absent and explicit null are
// indistinguishable after decoding.
package api

import "time"

// ---------------------------------------------------------------------------
// Shared nested output types (mirrored from mcpserver/types.go).
// ---------------------------------------------------------------------------

// AgentClusterPermissionOutput describes the actions a mcpClient may take on a cluster.
type AgentClusterPermissionOutput struct {
	ClusterAPIURL string   `json:"clusterApiUrl"`
	Actions       []string `json:"actions"`
}

// AgentJobOutput is a single cluster job of a scenario run, as visible to a mcpClient.
type AgentJobOutput struct {
	JobID           string     `json:"jobId"`
	ProviderName    string     `json:"providerName"`
	ClusterName     string     `json:"clusterName"`
	Phase           string     `json:"phase"`
	PodName         string     `json:"podName"`
	StartTime       *time.Time `json:"startTime,omitempty"`
	CompletionTime  *time.Time `json:"completionTime,omitempty"`
	RetryCount      int        `json:"retryCount"`
	MaxRetries      int        `json:"maxRetries"`
	CancelRequested bool       `json:"cancelRequested"`
	FailureReason   string     `json:"failureReason,omitempty"`
	Message         string     `json:"message,omitempty"`
}

// AgentClusterScoreOutput is a per-cluster resiliency score.
type AgentClusterScoreOutput struct {
	ClusterName string  `json:"clusterName"`
	Score       float64 `json:"score"`
	Status      string  `json:"status,omitempty"`
	Message     string  `json:"message,omitempty"`
}

// AgentScenarioRunOutput is a scenario run as visible to a mcpClient (scenario-run get full
// projection; the scenario-run list projection reuses it with jobs omitted).
type AgentScenarioRunOutput struct {
	Name             string                    `json:"name"`
	ScenarioName     string                    `json:"scenarioName"`
	Phase            string                    `json:"phase"`
	CustomRunName    string                    `json:"customRunName,omitempty"`
	OwnerID          string                    `json:"ownerId"`
	GraphRunName     string                    `json:"graphRunName,omitempty"`
	GraphNodeID      string                    `json:"graphNodeId,omitempty"`
	CreatedAt        time.Time                 `json:"createdAt"`
	PartialView      bool                      `json:"partialView"`
	VisibleJobs      int                       `json:"visibleJobs"`
	SucceededJobs    int                       `json:"succeededJobs"`
	FailedJobs       int                       `json:"failedJobs"`
	RunningJobs      int                       `json:"runningJobs"`
	Jobs             []AgentJobOutput          `json:"jobs,omitempty"`
	ResiliencyScore  *float64                  `json:"resiliencyScore,omitempty"`
	ResiliencyScores []AgentClusterScoreOutput `json:"resiliencyScores,omitempty"`
	TargetClusters   map[string][]string       `json:"targetClusters,omitempty"`
}

// AgentGraphSummaryOutput aggregates node counts of a graph run.
type AgentGraphSummaryOutput struct {
	TotalNodes     int `json:"totalNodes"`
	CompletedNodes int `json:"completedNodes"`
	RunningNodes   int `json:"runningNodes"`
	FailedNodes    int `json:"failedNodes"`
	PendingNodes   int `json:"pendingNodes"`
}

// AgentGraphNodeStatusOutput is a node's execution status within a graph run.
type AgentGraphNodeStatusOutput struct {
	NodeID         string   `json:"nodeId"`
	NodeName       string   `json:"nodeName"`
	Phase          string   `json:"phase"`
	ScenarioRunRef string   `json:"scenarioRunRef,omitempty"`
	DependsOn      []string `json:"dependsOn,omitempty"`
	Message        string   `json:"message,omitempty"`
}

// AgentGraphScoreOutput is a per-cluster graph run resiliency score.
type AgentGraphScoreOutput struct {
	ProviderName string   `json:"providerName,omitempty"`
	ClusterName  string   `json:"clusterName"`
	Calculated   float64  `json:"calculated"`
	Baseline     *float64 `json:"baseline,omitempty"`
	Status       string   `json:"status,omitempty"`
}

// AgentGraphNodeDefinitionOutput is a redacted graph node definition
// (environment values and file contents never included; only their keys).
type AgentGraphNodeDefinitionOutput struct {
	NodeID             string            `json:"nodeId"`
	Name               string            `json:"name,omitempty"`
	ScenarioName       string            `json:"scenarioName,omitempty"`
	RegistryName       string            `json:"registryName,omitempty"`
	Private            *bool             `json:"private,omitempty"`
	EnvKeys            []string          `json:"envKeys,omitempty"`
	Volumes            map[string]string `json:"volumes,omitempty"`
	DependsOn          *string           `json:"dependsOn,omitempty"`
	CloudCredentialRef string            `json:"cloudCredentialRef,omitempty"`
	ResiliencyWeight   float64           `json:"resiliencyWeight,omitempty"`
}

// AgentGraphRunOutput is a graph run as visible to a mcpClient (graph-run get full
// projection; the graph-run list projection clears Nodes/Definition/ResiliencyScores).
type AgentGraphRunOutput struct {
	Name             string                           `json:"name"`
	Phase            string                           `json:"phase"`
	OwnerID          string                           `json:"ownerId"`
	TargetRequestID  string                           `json:"targetRequestId"`
	CreatedAt        time.Time                        `json:"createdAt"`
	StartTime        *time.Time                       `json:"startTime,omitempty"`
	CompletionTime   *time.Time                       `json:"completionTime,omitempty"`
	PartialView      bool                             `json:"partialView"`
	TargetClusters   map[string][]string              `json:"targetClusters,omitempty"`
	Summary          AgentGraphSummaryOutput          `json:"summary"`
	Nodes            []AgentGraphNodeStatusOutput     `json:"nodes,omitempty"`
	Definition       []AgentGraphNodeDefinitionOutput `json:"definition,omitempty"`
	ResiliencyScores []AgentGraphScoreOutput          `json:"resiliencyScores,omitempty"`
}

// AgentFileRefOutput references a mounted file without its content.
type AgentFileRefOutput struct {
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	FileID    string `json:"fileId,omitempty"`
}

// AgentScenarioRefOutput references the scenario of a run.
type AgentScenarioRefOutput struct {
	Name         string `json:"name"`
	RegistryName string `json:"registryName,omitempty"`
	Private      *bool  `json:"private,omitempty"`
}

// AgentScenarioRunConfigOutput is a redacted view of a scenario run
// configuration (environment values and file contents never included).
type AgentScenarioRunConfigOutput struct {
	Name                   string                 `json:"name"`
	TargetRequestID        string                 `json:"targetRequestId"`
	TargetClusters         map[string][]string    `json:"targetClusters,omitempty"`
	Scenario               AgentScenarioRefOutput `json:"scenario"`
	EnvKeys                []string               `json:"envKeys,omitempty"`
	Files                  []AgentFileRefOutput   `json:"files,omitempty"`
	CloudCredentialRef     string                 `json:"cloudCredentialRef,omitempty"`
	MaxRetries             int                    `json:"maxRetries"`
	RetryBackoff           string                 `json:"retryBackoff,omitempty"`
	RetryDelay             string                 `json:"retryDelay,omitempty"`
	KubeconfigPath         string                 `json:"kubeconfigPath,omitempty"`
	CustomRunName          string                 `json:"customRunName,omitempty"`
	ResiliencyScoreEnabled bool                   `json:"resiliencyScoreEnabled,omitempty"`
	PartialView            bool                   `json:"partialView"`
}

// AgentClusterOutput describes one target cluster and the MCP client's actions on it.
type AgentClusterOutput struct {
	ProviderName  string   `json:"providerName"`
	ClusterName   string   `json:"clusterName"`
	ClusterAPIURL string   `json:"clusterApiUrl"`
	Online        *bool    `json:"online,omitempty"`
	Actions       []string `json:"actions"`
}

// AgentScenarioSummaryOutput is one scenario catalog entry.
type AgentScenarioSummaryOutput struct {
	Name            string     `json:"name"`
	SignatureStatus string     `json:"signatureStatus,omitempty"`
	LastModified    *time.Time `json:"lastModified,omitempty"`
}

// AgentScenarioInputFieldOutput describes one scenario input field
// (metadata copied exactly; this is not secret-value redaction).
type AgentScenarioInputFieldOutput struct {
	Name              *string `json:"name,omitempty"`
	ShortDescription  *string `json:"short_description,omitempty"`
	Description       *string `json:"description,omitempty"`
	Variable          *string `json:"variable,omitempty"`
	Type              string  `json:"type"`
	Default           *string `json:"default,omitempty"`
	Validator         *string `json:"validator,omitempty"`
	ValidationMessage *string `json:"validation_message,omitempty"`
	Separator         *string `json:"separator,omitempty"`
	AllowedValues     *string `json:"allowed_values,omitempty"`
	Required          bool    `json:"required,omitempty"`
	MountPath         *string `json:"mount_path,omitempty"`
	Requires          *string `json:"requires,omitempty"`
	MutuallyExcludes  *string `json:"mutually_excludes,omitempty"`
	Secret            bool    `json:"secret,omitempty"`
	Group             *string `json:"group,omitempty"`
}

// AgentScenarioDetailOutput mirrors the REST scenario detail response.
type AgentScenarioDetailOutput struct {
	Name            string                          `json:"name"`
	Digest          *string                         `json:"digest,omitempty"`
	Size            *int64                          `json:"size,omitempty"`
	SignatureStatus string                          `json:"signature_status,omitempty"`
	LastModified    *time.Time                      `json:"last_modified,omitempty"`
	Title           string                          `json:"title"`
	Description     string                          `json:"description"`
	Fields          []AgentScenarioInputFieldOutput `json:"fields"`
}

// AgentNamedResourceOutput is a name/description pair.
type AgentNamedResourceOutput struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// AgentFileResourceOutput is an available file resource.
type AgentFileResourceOutput struct {
	FileID  string `json:"fileId"`
	Name    string `json:"name"`
	Purpose string `json:"purpose,omitempty"`
}

// AgentWorkflowSummaryOutput is one entry of the workflow catalog.
type AgentWorkflowSummaryOutput struct {
	WorkflowID   string   `json:"workflowId"`
	WorkflowName string   `json:"workflowName"`
	Description  string   `json:"description,omitempty"`
	NodeCount    int      `json:"nodeCount"`
	Categories   []string `json:"categories,omitempty"`
}

// AgentWorkflowOutput is a redacted saved workflow.
type AgentWorkflowOutput struct {
	WorkflowID   string                           `json:"workflowId"`
	WorkflowName string                           `json:"workflowName"`
	Description  string                           `json:"description,omitempty"`
	Categories   []string                         `json:"categories,omitempty"`
	Nodes        []AgentGraphNodeDefinitionOutput `json:"nodes"`
}

// AgentFileReferenceInput references a centrally-managed file to mount.
// All field requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentFileReferenceInput struct {
	FileID    string `json:"fileId"`
	MountPath string `json:"mountPath"`
}

// AgentStartedJobOutput is the per-target result of starting a run.
type AgentStartedJobOutput struct {
	ClusterName string `json:"clusterName"`
	JobID       string `json:"jobId"`
	Status      string `json:"status"`
	Success     bool   `json:"success"`
	Error       string `json:"error,omitempty"`
}

// AgentRunStartedOutput is the result of starting a scenario or graph run.
// A start response acknowledges acceptance, not terminal completion.
type AgentRunStartedOutput struct {
	Kind string                  `json:"kind"`
	Name string                  `json:"name"`
	Jobs []AgentStartedJobOutput `json:"jobs,omitempty"`
}

// AgentActionOutput is the result of a cancel or delete.
type AgentActionOutput struct {
	Message string `json:"message"`
}

// ---------------------------------------------------------------------------
// krkn_whoami — POST /api/v1/agent/whoami
// ---------------------------------------------------------------------------

// AgentWhoAmIRequest is the empty input of the whoami route (source
// mcpserver.WhoAmIInput is struct{}; body is {}).
type AgentWhoAmIRequest struct{}

// AgentWhoAmIResponse is the whoami output: the bound mcpClient, never caller input.
type AgentWhoAmIResponse struct {
	MCPClientName  string                         `json:"mcpClientName"`
	Groups         []string                       `json:"groups"`
	TokenExpiresAt time.Time                      `json:"tokenExpiresAt"`
	Permissions    []AgentClusterPermissionOutput `json:"permissions"`
	// PrincipalKind is "mcpClient" or "user"; UserID and Username identify a
	// human caller and are empty for mcpClients.
	PrincipalKind string `json:"principalKind"`
	UserID        string `json:"userId,omitempty"`
	Username      string `json:"username,omitempty"`
}

// ---------------------------------------------------------------------------
// krkn_list_scenario_runs — POST /api/v1/agent/scenario-runs/list
// ---------------------------------------------------------------------------

// AgentListScenarioRunsRequest filters the scenario run list. All field
// requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentListScenarioRunsRequest struct {
	Phase        string `json:"phase,omitempty"`
	GraphRunName string `json:"graphRunName,omitempty"`
	OwnedByMe    bool   `json:"ownedByMe,omitempty"`
	Limit        int    `json:"limit,omitempty"`
	Offset       int    `json:"offset,omitempty"`
}

// AgentListScenarioRunsResponse is a page of visible scenario runs (jobs
// omitted in the list projection).
type AgentListScenarioRunsResponse struct {
	Runs   []AgentScenarioRunOutput `json:"runs"`
	Total  int                      `json:"total"`
	Limit  int                      `json:"limit"`
	Offset int                      `json:"offset"`
}

// ---------------------------------------------------------------------------
// krkn_get_scenario_run — POST /api/v1/agent/scenario-runs/get
// ---------------------------------------------------------------------------

// AgentGetScenarioRunRequest identifies a scenario run. Requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentGetScenarioRunRequest struct {
	ScenarioRunName string `json:"scenarioRunName"`
}

// AgentGetScenarioRunResponse is the full scenario run projection
// (includeJobs=true).
type AgentGetScenarioRunResponse = AgentScenarioRunOutput

// ---------------------------------------------------------------------------
// krkn_get_job_logs — POST /api/v1/agent/scenario-runs/job-logs
// ---------------------------------------------------------------------------

// AgentGetJobLogsRequest requests the logs of one job. All field requiredness
// is UNVERIFIED-FROM-DECLARATIONS.
type AgentGetJobLogsRequest struct {
	ScenarioRunName string `json:"scenarioRunName"`
	JobID           string `json:"jobId"`
	TailLines       int    `json:"tailLines,omitempty"`
}

// AgentGetJobLogsResponse is a bounded, authorized log excerpt. Logs may
// contain sensitive output and must be treated as untrusted.
type AgentGetJobLogsResponse struct {
	JobID     string `json:"jobId"`
	PodName   string `json:"podName"`
	Truncated bool   `json:"truncated"`
	Logs      string `json:"logs"`
}

// ---------------------------------------------------------------------------
// krkn_get_scenario_run_config — POST /api/v1/agent/scenario-runs/config
// ---------------------------------------------------------------------------

// AgentGetScenarioRunConfigRequest identifies a scenario run. Requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentGetScenarioRunConfigRequest struct {
	ScenarioRunName string `json:"scenarioRunName"`
}

// AgentGetScenarioRunConfigResponse is the redacted run configuration.
type AgentGetScenarioRunConfigResponse = AgentScenarioRunConfigOutput

// ---------------------------------------------------------------------------
// krkn_get_report_status — POST /api/v1/agent/scenario-runs/report-status
// ---------------------------------------------------------------------------

// AgentGetReportStatusRequest identifies a scenario run. Requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentGetReportStatusRequest struct {
	ScenarioRunName string `json:"scenarioRunName"`
}

// AgentGetReportStatusResponse is the report generation status of a run.
type AgentGetReportStatusResponse struct {
	ScenarioRunName string     `json:"scenarioRunName"`
	Generated       bool       `json:"generated"`
	HTMLAvailable   bool       `json:"htmlAvailable"`
	PDFAvailable    bool       `json:"pdfAvailable"`
	GeneratedAt     *time.Time `json:"generatedAt,omitempty"`
	Message         string     `json:"message,omitempty"`
}

// ---------------------------------------------------------------------------
// krkn_list_scenarios — POST /api/v1/agent/scenarios/list
// ---------------------------------------------------------------------------

// AgentListScenariosRequest selects a registry for the scenario catalog.
// Requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentListScenariosRequest struct {
	RegistryName string `json:"registryName,omitempty"`
}

// AgentListScenariosResponse is the scenario catalog.
type AgentListScenariosResponse struct {
	Scenarios []AgentScenarioSummaryOutput `json:"scenarios"`
}

// ---------------------------------------------------------------------------
// krkn_get_scenario_detail — POST /api/v1/agent/scenarios/detail
// ---------------------------------------------------------------------------

// AgentGetScenarioDetailRequest selects a scenario for detail inspection.
// All field requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentGetScenarioDetailRequest struct {
	ScenarioName string `json:"scenarioName"`
	RegistryName string `json:"registryName,omitempty"`
}

// AgentGetScenarioDetailResponse is the scenario detail projection.
type AgentGetScenarioDetailResponse = AgentScenarioDetailOutput

// ---------------------------------------------------------------------------
// krkn_list_available_resources — POST /api/v1/agent/resources/available
// ---------------------------------------------------------------------------

// AgentListAvailableResourcesRequest is the empty input of the
// available-resources route (source backend takes struct{}; body is {}).
type AgentListAvailableResourcesRequest struct{}

// AgentListAvailableResourcesResponse lists resources usable in runs. Never
// includes secret values or file bodies.
type AgentListAvailableResourcesResponse struct {
	Registries       []AgentNamedResourceOutput `json:"registries"`
	CloudCredentials []AgentNamedResourceOutput `json:"cloudCredentials"`
	Files            []AgentFileResourceOutput  `json:"files"`
}

// ---------------------------------------------------------------------------
// krkn_list_graph_runs — POST /api/v1/agent/graph-runs/list
// ---------------------------------------------------------------------------

// AgentListGraphRunsRequest filters the graph run list. All field requiredness
// is UNVERIFIED-FROM-DECLARATIONS.
type AgentListGraphRunsRequest struct {
	Phase     string `json:"phase,omitempty"`
	OwnedByMe bool   `json:"ownedByMe,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Offset    int    `json:"offset,omitempty"`
}

// AgentListGraphRunsResponse is a page of visible graph runs (lightweight
// projection: Nodes/Definition/ResiliencyScores cleared).
type AgentListGraphRunsResponse struct {
	GraphRuns []AgentGraphRunOutput `json:"graphRuns"`
	Total     int                   `json:"total"`
	Limit     int                   `json:"limit"`
	Offset    int                   `json:"offset"`
}

// ---------------------------------------------------------------------------
// krkn_get_graph_run — POST /api/v1/agent/graph-runs/get
// ---------------------------------------------------------------------------

// AgentGetGraphRunRequest identifies a graph run. Requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentGetGraphRunRequest struct {
	GraphRunName string `json:"graphRunName"`
}

// AgentGetGraphRunResponse is the full graph run projection.
type AgentGetGraphRunResponse = AgentGraphRunOutput

// ---------------------------------------------------------------------------
// krkn_list_workflows — POST /api/v1/agent/workflows/list
// ---------------------------------------------------------------------------

// AgentListWorkflowsRequest is the empty input of the workflow-list route
// (source backend takes struct{}; body is {}).
type AgentListWorkflowsRequest struct{}

// AgentListWorkflowsResponse is the accessible workflow catalog.
type AgentListWorkflowsResponse struct {
	Workflows []AgentWorkflowSummaryOutput `json:"workflows"`
}

// ---------------------------------------------------------------------------
// krkn_get_workflow — POST /api/v1/agent/workflows/get
// ---------------------------------------------------------------------------

// AgentGetWorkflowRequest identifies a workflow. Requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentGetWorkflowRequest struct {
	WorkflowID string `json:"workflowId"`
}

// AgentGetWorkflowResponse is the redacted saved workflow.
type AgentGetWorkflowResponse = AgentWorkflowOutput

// ---------------------------------------------------------------------------
// krkn_list_clusters — POST /api/v1/agent/clusters/discover
// (mutating discovery: may create a KrknTargetRequest CR and poll it)
// ---------------------------------------------------------------------------

// AgentListClustersRequest selects the target request to list clusters from.
// Requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentListClustersRequest struct {
	TargetRequestID string `json:"targetRequestId,omitempty"`
}

// AgentListClustersResponse is the cluster discovery result (Pending is a
// valid 200 outcome — acknowledgement, not completion).
type AgentListClustersResponse struct {
	TargetRequestID string               `json:"targetRequestId"`
	Status          string               `json:"status"`
	Clusters        []AgentClusterOutput `json:"clusters,omitempty"`
}

// ---------------------------------------------------------------------------
// krkn_run_scenario — POST /api/v1/agent/scenario-runs/start
// ---------------------------------------------------------------------------

// AgentRunScenarioRequest starts a new scenario run. All 14 source fields are
// preserved exactly (maps and nested objects never flattened); all field
// requiredness is UNVERIFIED-FROM-DECLARATIONS. There is no
// approvalReference field. Only saved files (by UUID) and saved registries
// (by name) can be referenced.
type AgentRunScenarioRequest struct {
	TargetRequestID         string                    `json:"targetRequestId"`
	TargetClusters          map[string][]string       `json:"targetClusters"`
	ScenarioName            string                    `json:"scenarioName"`
	RegistryName            string                    `json:"registryName,omitempty"`
	PrivateRegistry         bool                      `json:"privateRegistry,omitempty"`
	Environment             map[string]string         `json:"environment,omitempty"`
	FileReferences          []AgentFileReferenceInput `json:"fileReferences,omitempty"`
	CustomRunName           string                    `json:"customRunName,omitempty"`
	Categories              []string                  `json:"categories,omitempty"`
	MaxRetries              *int                      `json:"maxRetries,omitempty"`
	CloudCredentialRef      string                    `json:"cloudCredentialRef,omitempty"`
	ElasticsearchConfigName string                    `json:"elasticsearchConfigName,omitempty"`
	ResiliencyScoreEnabled  bool                      `json:"resiliencyScoreEnabled,omitempty"`
	IdempotencyKey          string                    `json:"idempotencyKey,omitempty"`
}

// AgentRunScenarioResponse acknowledges acceptance of the run (Pending job
// placeholders; jobId may be empty on creation).
type AgentRunScenarioResponse = AgentRunStartedOutput

// ---------------------------------------------------------------------------
// krkn_replay_scenario_run — POST /api/v1/agent/scenario-runs/replay
// ---------------------------------------------------------------------------

// AgentReplayScenarioRunRequest re-runs an existing scenario run. All field
// requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentReplayScenarioRunRequest struct {
	ScenarioRunName string `json:"scenarioRunName"`
	TargetRequestID string `json:"targetRequestId,omitempty"`
	CustomRunName   string `json:"customRunName,omitempty"`
}

// AgentReplayScenarioRunResponse acknowledges acceptance of the new run.
type AgentReplayScenarioRunResponse = AgentRunStartedOutput

// ---------------------------------------------------------------------------
// krkn_cancel_job — POST /api/v1/agent/scenario-runs/cancel-job
// ---------------------------------------------------------------------------

// AgentCancelJobRequest cancels one job of a run. All field requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentCancelJobRequest struct {
	ScenarioRunName string `json:"scenarioRunName"`
	JobID           string `json:"jobId"`
}

// AgentCancelJobResponse acknowledges the cancellation request (acceptance is
// not completed cancellation).
type AgentCancelJobResponse = AgentActionOutput

// ---------------------------------------------------------------------------
// krkn_delete_scenario_run — POST /api/v1/agent/scenario-runs/delete
// ---------------------------------------------------------------------------

// AgentDeleteCompleteScenarioRunRequest identifies the scenario run to delete
// (DeleteScenarioRunComplete, not legacy DeleteScenarioRun). Requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentDeleteCompleteScenarioRunRequest struct {
	ScenarioRunName string `json:"scenarioRunName"`
}

// AgentDeleteCompleteScenarioRunResponse reports the delete result.
type AgentDeleteCompleteScenarioRunResponse = AgentActionOutput

// ---------------------------------------------------------------------------
// krkn_run_workflow — POST /api/v1/agent/graph-runs/start-workflow
// ---------------------------------------------------------------------------

// AgentRunWorkflowRequest starts a graph run from a saved workflow. All 10
// source fields are preserved exactly (including the targetClusters map and
// pointer fields); all field requiredness is UNVERIFIED-FROM-DECLARATIONS.
// There is no approvalReference field. Scoring headers are built
// internally from typed fields — arbitrary headers are never accepted.
type AgentRunWorkflowRequest struct {
	WorkflowID             string              `json:"workflowId"`
	TargetRequestID        string              `json:"targetRequestId"`
	TargetClusters         map[string][]string `json:"targetClusters"`
	Categories             []string            `json:"categories,omitempty"`
	CloudCredentialRef     string              `json:"cloudCredentialRef,omitempty"`
	MaxRetries             *int                `json:"maxRetries,omitempty"`
	ResiliencyScoreEnabled bool                `json:"resiliencyScoreEnabled,omitempty"`
	ResiliencyBaseline     *float64            `json:"resiliencyBaseline,omitempty"`
	ResiliencyMountPath    string              `json:"resiliencyMountPath,omitempty"`
	IdempotencyKey         string              `json:"idempotencyKey,omitempty"`
}

// AgentRunWorkflowResponse acknowledges acceptance of the graph run.
type AgentRunWorkflowResponse = AgentRunStartedOutput

// ---------------------------------------------------------------------------
// krkn_replay_graph_run — POST /api/v1/agent/graph-runs/replay
// ---------------------------------------------------------------------------

// AgentReplayGraphRunRequest re-runs an existing graph run. All field
// requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentReplayGraphRunRequest struct {
	GraphRunName    string `json:"graphRunName"`
	TargetRequestID string `json:"targetRequestId,omitempty"`
}

// AgentReplayGraphRunResponse acknowledges acceptance of the new graph run.
type AgentReplayGraphRunResponse = AgentRunStartedOutput

// ---------------------------------------------------------------------------
// krkn_delete_graph_run — POST /api/v1/agent/graph-runs/delete
// ---------------------------------------------------------------------------

// AgentDeleteGraphRunRequest identifies the graph run to delete. Requiredness
// is UNVERIFIED-FROM-DECLARATIONS.
type AgentDeleteGraphRunRequest struct {
	GraphRunName string `json:"graphRunName"`
}

// AgentDeleteGraphRunResponse reports the delete result.
type AgentDeleteGraphRunResponse = AgentActionOutput

// ---------------------------------------------------------------------------
// krkn_get_rollback_eligibility — POST /api/v1/agent/scenario-runs/rollback-availability
// ---------------------------------------------------------------------------

// AgentRollbackAvailabilityRequest identifies one job attempt of a scenario
// run the caller can view. All field requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentRollbackAvailabilityRequest struct {
	ScenarioRunName string `json:"scenarioRunName"`
	JobID           string `json:"jobId"`
}

// AgentRollbackAvailabilityResponse mirrors the operator's
// RollbackAvailability projection (allowlisted fields only: jobId, state,
// canExecute, rollbackRunName, message). State is one of checking, available,
// absent, unavailable, running, succeeded, failed, error.
type AgentRollbackAvailabilityResponse struct {
	JobID           string `json:"jobId"`
	State           string `json:"state"`
	CanExecute      bool   `json:"canExecute"`
	RollbackRunName string `json:"rollbackRunName,omitempty"`
	Message         string `json:"message,omitempty"`
}

// ---------------------------------------------------------------------------
// krkn_trigger_rollback — POST /api/v1/agent/scenario-runs/rollback
// ---------------------------------------------------------------------------

// AgentTriggerRollbackRequest triggers a job-scoped rollback attempt for one
// attempt of a run the caller can view. Eligibility is rechecked at
// execution. All field requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentTriggerRollbackRequest struct {
	ScenarioRunName string `json:"scenarioRunName"`
	JobID           string `json:"jobId"`
}

// AgentTriggerRollbackResponse is the trackable outcome of the trigger: the
// rollbackRunName of the created (or already active) rollback run, usable by
// the existing run get/list tools.
type AgentTriggerRollbackResponse = AgentRollbackAvailabilityResponse

// ---------------------------------------------------------------------------
// krkn_get_signature_verification — POST /api/v1/agent/signature-verification/get
// ---------------------------------------------------------------------------

// AgentGetSignatureVerificationRequest is the empty input of the
// signature-verification read (body is {}).
type AgentGetSignatureVerificationRequest struct{}

// AgentGetSignatureVerificationResponse is the effective operator-wide image
// signature verification setting. It is a single boolean with no secrets; the
// operator cannot distinguish an unset default from an explicit value, so
// only the effective value is reported.
type AgentGetSignatureVerificationResponse struct {
	Enabled bool `json:"enabled"`
}

// ---------------------------------------------------------------------------
// krkn_get_scenario_globals — POST /api/v1/agent/scenario-globals/get
// ---------------------------------------------------------------------------

// AgentGetScenarioGlobalsRequest selects a scenario for the read-only globals
// read. All field requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentGetScenarioGlobalsRequest struct {
	ScenarioName string `json:"scenarioName"`
	RegistryName string `json:"registryName,omitempty"`
}

// AgentGetScenarioGlobalsResponse mirrors the operator's ScenarioDetailResponse
// for PostScenarioGlobals (read-only despite the POST verb of the backing
// route): the typed per-run global input fields this scenario accepts.
type AgentGetScenarioGlobalsResponse = AgentScenarioDetailOutput

// krkn_list_files — POST /api/v1/agent/files/list
// ---------------------------------------------------------------------------

// AgentListFilesRequest filters and pages the accessible-file list. The list
// is METADATA ONLY: file bodies are never part of any list response.
type AgentListFilesRequest struct {
	FilePurpose string `json:"filePurpose,omitempty"`
	Page        int    `json:"page,omitempty"`
	PageSize    int    `json:"pageSize,omitempty"`
}

// AgentFileInfoOutput is one metadata-only file entry (no content).
type AgentFileInfoOutput struct {
	FileID         string   `json:"fileId"`
	FileName       string   `json:"fileName"`
	Description    string   `json:"description,omitempty"`
	FilePurpose    string   `json:"filePurpose,omitempty"`
	Groups         []string `json:"groups,omitempty"`
	AvailableToAll bool     `json:"availableToAll"`
	CreatedAt      string   `json:"createdAt,omitempty"`
	UpdatedAt      string   `json:"updatedAt,omitempty"`
}

// AgentListFilesResponse is the bounded accessible-file list. Total counts
// all accessible files after the filePurpose filter, before paging.
type AgentListFilesResponse struct {
	Files    []AgentFileInfoOutput `json:"files"`
	Total    int                   `json:"total"`
	Page     int                   `json:"page"`
	PageSize int                   `json:"pageSize"`
}

// ---------------------------------------------------------------------------
// krkn_upload_file — POST /api/v1/agent/files/upload
// ---------------------------------------------------------------------------

// AgentUploadFileRequest uploads a bounded structured-text file. Content must
// parse as a JSON or YAML object/list (the operator's ValidateFileContent —
// plain text, primitives and unstructured credential blobs are rejected
// 400); filesystem paths and fetch URLs are never interpreted. The facade
// body budget (1 MiB) is the effective content cap, below the operator's
// 10 MB body cap. workflow-template purpose is rejected (use workflow
// create). Non-admin callers may assign only their own group or public.
type AgentUploadFileRequest struct {
	FileName       string   `json:"fileName"`
	Content        string   `json:"content"`
	Description    string   `json:"description,omitempty"`
	Groups         []string `json:"groups,omitempty"`
	AvailableToAll bool     `json:"availableToAll,omitempty"`
	FilePurpose    string   `json:"filePurpose,omitempty"`
}

// AgentUploadFileResponse returns the fileId usable as a fileReference by
// the run tools.
type AgentUploadFileResponse struct {
	Message string `json:"message"`
	FileID  string `json:"fileId"`
}

// ---------------------------------------------------------------------------
// krkn_delete_file — POST /api/v1/agent/files/delete
// ---------------------------------------------------------------------------

// AgentDeleteFileRequest identifies the file to delete by UUID.
type AgentDeleteFileRequest struct {
	FileID string `json:"fileId"`
}

// AgentDeleteFileResponse reports the delete result.
type AgentDeleteFileResponse struct {
	Message string `json:"message"`
}

// ---------------------------------------------------------------------------
// krkn_download_report — POST /api/v1/agent/scenario-runs/report
// ---------------------------------------------------------------------------

// AgentDownloadReportRequest downloads the actual report artifact of a
// scenario run. Format is "html" (default when omitted) or "pdf". NOT-ready
// reports render not_found; failed generation renders unavailable (typed,
// never the operator's raw 500); unauthorized sources render forbidden.
type AgentDownloadReportRequest struct {
	ScenarioRunName string `json:"scenarioRunName"`
	Format          string `json:"format,omitempty"`
}

// AgentDownloadReportResponse carries the authenticated artifact inline.
// Supported formats and limits:
//   - format "html": contentType "text/html; charset=utf-8", the UTF-8 HTML
//     document delivered as ContentBase64;
//   - format "pdf": contentType "application/pdf", the raw PDF bytes
//     delivered as ContentBase64;
//   - ContentBase64 is ALWAYS standard (padding-preserving) base64 of the
//     exact artifact bytes; no public or bearer-bearing links are ever
//     returned;
//   - the delivered artifact is capped at 8 MiB (prechecked against
//     ReportStatus.FileSize, then against the delivered byte count);
//     larger reports render budget_exceeded and are never truncated.
type AgentDownloadReportResponse struct {
	ScenarioRunName string `json:"scenarioRunName"`
	Format          string `json:"format"`
	ContentType     string `json:"contentType"`
	SizeBytes       int    `json:"sizeBytes"`
	ContentBase64   string `json:"contentBase64"`
}

// ---------------------------------------------------------------------------
// krkn_get_graph_run_config — POST /api/v1/agent/graph-runs/config
// ---------------------------------------------------------------------------

// AgentGraphRunConfigRequest identifies the graph run whose replay-safe
// creation payload is requested.
type AgentGraphRunConfigRequest struct {
	GraphRunName string `json:"graphRunName"`
}

// AgentGraphConfigScenarioRef mirrors the scenario identity of a node
// (allowlisted field-for-field; the executable image is resolved by the
// operator from this identity and is never part of the payload).
type AgentGraphConfigScenarioRef struct {
	Name         string `json:"name"`
	Private      *bool  `json:"private"`
	RegistryName string `json:"registryName,omitempty"`
}

// AgentGraphConfigWorkspaceRef mirrors a node's published-PVC workspace
// reference (nil when the workspace is no longer available — that case
// renders conflict before a response is built).
type AgentGraphConfigWorkspaceRef struct {
	Name         string `json:"name"`
	WorkspaceUID string `json:"workspaceUid"`
	ClaimName    string `json:"claimName,omitempty"`
	ClaimUID     string `json:"claimUid"`
}

// AgentGraphConfigNodeOutput is the allowlisted projection of one graph
// node. The legacy ignored Image field is deliberately absent. Environment
// VALUES are never returned: like the scenario run config, a node exposes the
// sorted environment variable NAMES only (envKeys), because values may hold
// secrets. Every other GraphScenarioNode field keeps its JSON tag.
type AgentGraphConfigNodeOutput struct {
	Comment            string                        `json:"_comment,omitempty"`
	Scenario           AgentGraphConfigScenarioRef   `json:"scenario"`
	Name               string                        `json:"name,omitempty"`
	RegistryName       string                        `json:"registryName,omitempty"`
	EnvKeys            []string                      `json:"envKeys,omitempty"`
	Volumes            map[string]string             `json:"volumes,omitempty"`
	Workspace          *AgentGraphConfigWorkspaceRef `json:"workspace,omitempty"`
	RollbackEnabled    bool                          `json:"rollbackEnabled,omitempty"`
	ResiliencyWeight   float64                       `json:"resiliencyWeight,omitempty"`
	DependsOn          *string                       `json:"depends_on,omitempty"`
	CloudCredentialRef string                        `json:"cloudCredentialRef,omitempty"`
}

// AgentGraphRunConfigResponse is the redacted run configuration rebuilt from
// an explicit field allowlist (never a raw object dump of the stored run):
// graph (environment names only), target request and clusters,
// caller-visible categories, the cloud credential reference and maxRetries.
// Owner, status, environment values and other stored fields are absent. To
// re-run a graph use replay, which reconstructs the stored values server-side.
type AgentGraphRunConfigResponse struct {
	Graph              map[string]AgentGraphConfigNodeOutput `json:"graph"`
	TargetRequestID    string                                `json:"targetRequestId"`
	TargetClusters     map[string][]string                   `json:"targetClusters"`
	Categories         []string                              `json:"categories,omitempty"`
	CloudCredentialRef string                                `json:"cloudCredentialRef,omitempty"`
	MaxRetries         *int                                  `json:"maxRetries,omitempty"`
}

// ---------------------------------------------------------------------------
// krkn_create_workflow — POST /api/v1/agent/workflows/create
// ---------------------------------------------------------------------------

// AgentGraphScenarioNodeInput is one node of a workflow or graph definition
// (mirror of krknv1alpha1.GraphScenarioNode, identical JSON tags). All field
// requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentGraphScenarioNodeInput struct {
	Comment            string                        `json:"_comment,omitempty"`
	Scenario           AgentScenarioReferenceInput   `json:"scenario"`
	Image              string                        `json:"image,omitempty"`
	Name               string                        `json:"name,omitempty"`
	RegistryName       string                        `json:"registryName,omitempty"`
	Env                map[string]string             `json:"env,omitempty"`
	Volumes            map[string]string             `json:"volumes,omitempty"`
	Workspace          *AgentWorkspaceReferenceInput `json:"workspace,omitempty"`
	RollbackEnabled    bool                          `json:"rollbackEnabled,omitempty"`
	ResiliencyWeight   float64                       `json:"resiliencyWeight,omitempty"`
	DependsOn          *string                       `json:"depends_on,omitempty"`
	CloudCredentialRef string                        `json:"cloudCredentialRef,omitempty"`
}

// AgentScenarioReferenceInput identifies a scenario for a graph node (mirror
// of krknv1alpha1.ScenarioReference). All field requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentScenarioReferenceInput struct {
	Name         string `json:"name"`
	Private      *bool  `json:"private"`
	RegistryName string `json:"registryName,omitempty"`
}

// AgentWorkspaceReferenceInput pins a node to a published PVC workspace
// (mirror of krknv1alpha1.WorkspaceReference). All field requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentWorkspaceReferenceInput struct {
	Name         string `json:"name"`
	WorkspaceUID string `json:"workspaceUid"`
	ClaimName    string `json:"claimName,omitempty"`
	ClaimUID     string `json:"claimUid"`
}

// AgentCreateWorkflowRequest saves a new workflow template. It mirrors
// workflows.CreateWorkflowRequest field for field; all field requiredness is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentCreateWorkflowRequest struct {
	WorkflowName   string                                 `json:"workflowName"`
	Description    string                                 `json:"description,omitempty"`
	Graph          map[string]AgentGraphScenarioNodeInput `json:"graph"`
	StudioLayout   map[string]interface{}                 `json:"studioLayout,omitempty"`
	Groups         []string                               `json:"groups,omitempty"`
	AvailableToAll bool                                   `json:"availableToAll,omitempty"`
	Categories     []string                               `json:"categories,omitempty"`
}

// AgentCreateWorkflowResponse reports the created workflow ID (usable by the
// existing get/run workflow tools).
type AgentCreateWorkflowResponse struct {
	Message    string `json:"message"`
	WorkflowID string `json:"workflowId"`
}

// ---------------------------------------------------------------------------
// krkn_update_workflow — POST /api/v1/agent/workflows/update
// ---------------------------------------------------------------------------

// AgentUpdateWorkflowRequest updates an existing workflow template. It
// mirrors workflows.UpdateWorkflowRequest field for field; Categories is a
// pointer so nil preserves the existing assignment while an explicit empty
// list clears it. All field requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentUpdateWorkflowRequest struct {
	WorkflowID     string                                 `json:"workflowId"`
	WorkflowName   string                                 `json:"workflowName"`
	Description    string                                 `json:"description,omitempty"`
	Graph          map[string]AgentGraphScenarioNodeInput `json:"graph"`
	StudioLayout   map[string]interface{}                 `json:"studioLayout,omitempty"`
	Groups         []string                               `json:"groups,omitempty"`
	AvailableToAll bool                                   `json:"availableToAll,omitempty"`
	Categories     *[]string                              `json:"categories,omitempty"`
}

// AgentUpdateWorkflowResponse reports the updated workflow ID.
type AgentUpdateWorkflowResponse struct {
	Message    string `json:"message"`
	WorkflowID string `json:"workflowId"`
}

// ---------------------------------------------------------------------------
// krkn_delete_workflow — POST /api/v1/agent/workflows/delete
// ---------------------------------------------------------------------------

// AgentDeleteWorkflowRequest identifies the workflow template to delete.
// Requiredness is UNVERIFIED-FROM-DECLARATIONS.
type AgentDeleteWorkflowRequest struct {
	WorkflowID string `json:"workflowId"`
}

// AgentDeleteWorkflowResponse reports the delete result. Existing runs are
// unaffected (runs copy the graph at creation).
type AgentDeleteWorkflowResponse struct {
	Message string `json:"message"`
}

// ---------------------------------------------------------------------------
// krkn_run_graph (direct) — POST /api/v1/agent/graph-runs/create
// ---------------------------------------------------------------------------

// AgentCreateGraphRunRequest submits a graph directly, without a saved
// template. It mirrors GraphRunCreateRequest field for field; all field
// requiredness is UNVERIFIED-FROM-DECLARATIONS. Every target is authorized
// before anything is created; the X-Resiliency-* headers are never accepted
// (resiliency scoring stays console-only).
type AgentCreateGraphRunRequest struct {
	Graph              map[string]AgentGraphScenarioNodeInput `json:"graph"`
	TargetRequestID    string                                 `json:"targetRequestId"`
	TargetClusters     map[string][]string                    `json:"targetClusters"`
	Categories         []string                               `json:"categories,omitempty"`
	CloudCredentialRef string                                 `json:"cloudCredentialRef,omitempty"`
	MaxRetries         *int                                   `json:"maxRetries,omitempty"`
}

// AgentCreateGraphRunResponse acknowledges acceptance of the graph run.
type AgentCreateGraphRunResponse = AgentRunStartedOutput

// ---------------------------------------------------------------------------
// krkn_cancel_graph_run — POST /api/v1/agent/graph-runs/cancel
// ---------------------------------------------------------------------------

// AgentCancelGraphRunRequest identifies the graph run to cancel. Requiredness
// is UNVERIFIED-FROM-DECLARATIONS.
type AgentCancelGraphRunRequest struct {
	GraphRunName string `json:"graphRunName"`
}

// AgentJobCancelResultOutput is the per-job outcome of the cancellation
// fan-out (acceptance is not completed cancellation).
type AgentJobCancelResultOutput struct {
	NodeID          string `json:"nodeId"`
	ScenarioRunName string `json:"scenarioRunName"`
	JobID           string `json:"jobId"`
	ClusterName     string `json:"clusterName,omitempty"`
	Accepted        bool   `json:"accepted"`
	ErrorCode       string `json:"errorCode,omitempty"`
	Message         string `json:"message,omitempty"`
}

// AgentCancelGraphRunResponse reports the composed per-job cancellation
// result. The run record remains available after cancellation; cancellation,
// deletion and rollback stay separate operations.
type AgentCancelGraphRunResponse struct {
	GraphRunName string                       `json:"graphRunName"`
	Phase        string                       `json:"phase,omitempty"`
	Message      string                       `json:"message"`
	Jobs         []AgentJobCancelResultOutput `json:"jobs"`
	Requested    int                          `json:"requested"`
	Accepted     int                          `json:"accepted"`
	Failed       int                          `json:"failed"`
}
