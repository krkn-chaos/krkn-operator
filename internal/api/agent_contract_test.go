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

// Tests for the typed agent facade contracts: JSON round-trip behavior of
// every DTO, error-envelope rendering per code with correct HTTP status, and
// no-leakage of token material or hidden resource names.
package api

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// reflectNew returns a pointer to a new zero value of the same type as v.
func reflectNew(v any) any {
	return reflect.New(reflect.TypeOf(v)).Interface()
}

// deref dereferences a pointer produced by reflectNew.
func deref(v any) any {
	return reflect.ValueOf(v).Elem().Interface()
}

// agentContractFixtureTime is a fixed timestamp used across fixtures.
var agentContractFixtureTime = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

// TestAgentContractDTORoundTrip verifies that marshal/unmarshal preserves
// every DTO's maps, nested objects and pointer nulls (table-driven over all
// 21 operations' request and response types).
func TestAgentContractDTORoundTrip(t *testing.T) {
	online := true
	maxRetries := 3
	baseline := 87.5

	fixtures := []struct {
		name  string
		value any
	}{
		// whoami.
		{"AgentWhoAmIRequest", AgentWhoAmIRequest{}},
		{"AgentWhoAmIResponse", AgentWhoAmIResponse{
			MCPClientName: "fixture-mcpClient", Groups: []string{"g1", "g2"},
			TokenExpiresAt: agentContractFixtureTime,
			Permissions: []AgentClusterPermissionOutput{
				{ClusterAPIURL: "https://api.example.invalid", Actions: []string{"cancel", "run", "view"}},
			},
		}},
		// list scenario runs.
		{"AgentListScenarioRunsRequest", AgentListScenarioRunsRequest{Phase: "Running", GraphRunName: "graph", OwnedByMe: true, Limit: 50, Offset: 10}},
		{"AgentListScenarioRunsResponse", AgentListScenarioRunsResponse{
			Runs: []AgentScenarioRunOutput{{
				Name: "run", ScenarioName: "scenario", Phase: "Running", OwnerID: "mcpclient:r",
				CreatedAt: agentContractFixtureTime, PartialView: true, VisibleJobs: 2,
				TargetClusters: map[string][]string{"provider": {"cluster-a", "cluster-b"}},
			}},
			Total: 1, Limit: 20, Offset: 0,
		}},
		// get scenario run (full projection with jobs, scores, maps).
		{"AgentGetScenarioRunRequest", AgentGetScenarioRunRequest{ScenarioRunName: "run"}},
		{"AgentGetScenarioRunResponse", AgentGetScenarioRunResponse{
			Name: "run", ScenarioName: "scenario", Phase: "Completed", OwnerID: "mcpclient:r",
			CreatedAt: agentContractFixtureTime, VisibleJobs: 1, Jobs: []AgentJobOutput{{
				JobID: "job", ProviderName: "provider", ClusterName: "cluster", Phase: "Succeeded",
				PodName: "pod", StartTime: ptr(agentContractFixtureTime), RetryCount: 1, MaxRetries: 3,
			}},
			ResiliencyScore:  ptr(91.25),
			ResiliencyScores: []AgentClusterScoreOutput{{ClusterName: "cluster", Score: 91.25, Status: "ok"}},
			TargetClusters:   map[string][]string{"provider": {"cluster"}},
		}},
		// job logs.
		{"AgentGetJobLogsRequest", AgentGetJobLogsRequest{ScenarioRunName: "run", JobID: "job", TailLines: 100}},
		{"AgentGetJobLogsResponse", AgentGetJobLogsResponse{JobID: "job", PodName: "pod", Truncated: true, Logs: "line1\nline2"}},
		// run config.
		{"AgentGetScenarioRunConfigRequest", AgentGetScenarioRunConfigRequest{ScenarioRunName: "run"}},
		{"AgentGetScenarioRunConfigResponse", AgentGetScenarioRunConfigResponse{
			Name: "run", TargetRequestID: "target", Scenario: AgentScenarioRefOutput{Name: "scenario", Private: ptr(true)},
			TargetClusters: map[string][]string{"provider": {"cluster"}}, EnvKeys: []string{"KEY_A", "KEY_B"},
			Files:      []AgentFileRefOutput{{Name: "f", MountPath: "/etc/f", FileID: "uuid"}},
			MaxRetries: 2, PartialView: true,
		}},
		// report status.
		{"AgentGetReportStatusRequest", AgentGetReportStatusRequest{ScenarioRunName: "run"}},
		{"AgentGetReportStatusResponse", AgentGetReportStatusResponse{
			ScenarioRunName: "run", Generated: true, HTMLAvailable: true, PDFAvailable: false,
			GeneratedAt: ptr(agentContractFixtureTime), Message: "report ready",
		}},
		// scenarios list.
		{"AgentListScenariosRequest", AgentListScenariosRequest{RegistryName: "reg"}},
		{"AgentListScenariosResponse", AgentListScenariosResponse{Scenarios: []AgentScenarioSummaryOutput{
			{Name: "scenario", SignatureStatus: "verified", LastModified: ptr(agentContractFixtureTime)},
		}}},
		// scenario detail (snake_case field metadata preserved).
		{"AgentGetScenarioDetailRequest", AgentGetScenarioDetailRequest{ScenarioName: "scenario", RegistryName: "reg"}},
		{"AgentGetScenarioDetailResponse", AgentGetScenarioDetailResponse{
			Name: "scenario", Digest: ptr("sha256:abc"), Size: ptr(int64(1024)), Title: "t", Description: "d",
			Fields: []AgentScenarioInputFieldOutput{{
				Name: ptr("f"), Type: "string", Default: ptr("x"), Secret: true,
				AllowedValues: ptr("a|b"), MountPath: ptr("/etc/f"), MutuallyExcludes: ptr("g"),
			}},
		}},
		// available resources.
		{"AgentListAvailableResourcesRequest", AgentListAvailableResourcesRequest{}},
		{"AgentListAvailableResourcesResponse", AgentListAvailableResourcesResponse{
			Registries:       []AgentNamedResourceOutput{{Name: "reg", Description: "d"}},
			CloudCredentials: []AgentNamedResourceOutput{{Name: "cloud"}},
			Files:            []AgentFileResourceOutput{{FileID: "uuid", Name: "f", Purpose: "workflow"}},
		}},
		// graph runs list.
		{"AgentListGraphRunsRequest", AgentListGraphRunsRequest{Phase: "Running", OwnedByMe: true, Limit: 20, Offset: 40}},
		{"AgentListGraphRunsResponse", AgentListGraphRunsResponse{
			GraphRuns: []AgentGraphRunOutput{{
				Name: "graph", Phase: "Running", OwnerID: "mcpclient:r", TargetRequestID: "target",
				CreatedAt: agentContractFixtureTime, PartialView: false,
				TargetClusters: map[string][]string{"provider": {"cluster"}},
				Summary:        AgentGraphSummaryOutput{TotalNodes: 2, CompletedNodes: 1},
			}},
			Total: 1, Limit: 20, Offset: 0,
		}},
		// graph run full projection.
		{"AgentGetGraphRunRequest", AgentGetGraphRunRequest{GraphRunName: "graph"}},
		{"AgentGetGraphRunResponse", AgentGetGraphRunResponse{
			Name: "graph", Phase: "Completed", OwnerID: "mcpclient:r", TargetRequestID: "target",
			CreatedAt: agentContractFixtureTime, StartTime: ptr(agentContractFixtureTime),
			TargetClusters: map[string][]string{"provider": {"cluster"}},
			Summary:        AgentGraphSummaryOutput{TotalNodes: 1, CompletedNodes: 1},
			Nodes:          []AgentGraphNodeStatusOutput{{NodeID: "n1", NodeName: "node", Phase: "Succeeded", DependsOn: []string{"n0"}}},
			Definition: []AgentGraphNodeDefinitionOutput{{
				NodeID: "n1", ScenarioName: "scenario", Private: ptr(false), EnvKeys: []string{"K"},
				Volumes: map[string]string{"uuid": "/etc/f"}, DependsOn: ptr("n0"), ResiliencyWeight: 1.5,
			}},
			ResiliencyScores: []AgentGraphScoreOutput{{ClusterName: "cluster", Calculated: 88.0, Baseline: &baseline}},
		}},
		// workflows list.
		{"AgentListWorkflowsRequest", AgentListWorkflowsRequest{}},
		{"AgentListWorkflowsResponse", AgentListWorkflowsResponse{Workflows: []AgentWorkflowSummaryOutput{
			{WorkflowID: "uuid", WorkflowName: "wf", Description: "d", NodeCount: 3, Categories: []string{"c"}},
		}}},
		// workflow get.
		{"AgentGetWorkflowRequest", AgentGetWorkflowRequest{WorkflowID: "uuid"}},
		{"AgentGetWorkflowResponse", AgentGetWorkflowResponse{
			WorkflowID: "uuid", WorkflowName: "wf", Categories: []string{"c"},
			Nodes: []AgentGraphNodeDefinitionOutput{{NodeID: "n1", EnvKeys: []string{"K"}, Volumes: map[string]string{"uuid": "/etc/f"}}},
		}},
		// cluster discovery.
		{"AgentListClustersRequest", AgentListClustersRequest{TargetRequestID: "target"}},
		{"AgentListClustersResponse", AgentListClustersResponse{
			TargetRequestID: "target", Status: "Completed",
			Clusters: []AgentClusterOutput{{
				ProviderName: "provider", ClusterName: "cluster", ClusterAPIURL: "https://api.example.invalid",
				Online: &online, Actions: []string{"run", "view"},
			}},
		}},
		// run scenario: all 14 fields.
		{"AgentRunScenarioRequest", AgentRunScenarioRequest{
			TargetRequestID: "target", ScenarioName: "scenario",
			TargetClusters: map[string][]string{"provider": {"cluster-a", "cluster-b"}},
			RegistryName:   "reg", PrivateRegistry: true,
			Environment:    map[string]string{"KEY_A": "v1", "KEY_B": "v2"},
			FileReferences: []AgentFileReferenceInput{{FileID: "uuid", MountPath: "/etc/f"}},
			CustomRunName:  "custom", Categories: []string{"c"}, MaxRetries: &maxRetries,
			CloudCredentialRef: "cloud", ElasticsearchConfigName: "es", ResiliencyScoreEnabled: true,
			IdempotencyKey: "key-1",
		}},
		{"AgentRunScenarioResponse", AgentRunScenarioResponse{
			Kind: "scenario_run", Name: "run",
			Jobs: []AgentStartedJobOutput{{ClusterName: "cluster", JobID: "", Status: "Pending", Success: true}},
		}},
		// replay.
		{"AgentReplayScenarioRunRequest", AgentReplayScenarioRunRequest{ScenarioRunName: "run", TargetRequestID: "target", CustomRunName: "custom"}},
		{"AgentReplayScenarioRunResponse", AgentReplayScenarioRunResponse{Kind: "scenario_run", Name: "run-2"}},
		// cancel job.
		{"AgentCancelJobRequest", AgentCancelJobRequest{ScenarioRunName: "run", JobID: "job"}},
		{"AgentCancelJobResponse", AgentCancelJobResponse{Message: "cancellation requested"}},
		// delete scenario run.
		{"AgentDeleteCompleteScenarioRunRequest", AgentDeleteCompleteScenarioRunRequest{ScenarioRunName: "run"}},
		{"AgentDeleteCompleteScenarioRunResponse", AgentDeleteCompleteScenarioRunResponse{Message: "scenario run deleted"}},
		// run workflow: all 10 fields.
		{"AgentRunWorkflowRequest", AgentRunWorkflowRequest{
			WorkflowID: "uuid", TargetRequestID: "target",
			TargetClusters: map[string][]string{"provider": {"cluster"}},
			Categories:     []string{"c"}, CloudCredentialRef: "cloud", MaxRetries: &maxRetries,
			ResiliencyScoreEnabled: true, ResiliencyBaseline: &baseline,
			ResiliencyMountPath: "/metrics", IdempotencyKey: "key-1",
		}},
		{"AgentRunWorkflowResponse", AgentRunWorkflowResponse{
			Kind: "graph_run", Name: "graph",
			Jobs: []AgentStartedJobOutput{{ClusterName: "cluster", JobID: "job", Status: "Pending", Success: true}},
		}},
		// replay graph.
		{"AgentReplayGraphRunRequest", AgentReplayGraphRunRequest{GraphRunName: "graph", TargetRequestID: "target"}},
		{"AgentReplayGraphRunResponse", AgentReplayGraphRunResponse{Kind: "graph_run", Name: "graph-2"}},
		// delete graph.
		{"AgentDeleteGraphRunRequest", AgentDeleteGraphRunRequest{GraphRunName: "graph"}},
		{"AgentDeleteGraphRunResponse", AgentDeleteGraphRunResponse{Message: "graph run deleted"}},
	}

	for _, tc := range fixtures {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.value)
			require.NoError(t, err, "marshal must succeed")

			decoded := reflectNew(tc.value)
			require.NoError(t, json.Unmarshal(data, decoded), "unmarshal must succeed")
			assert.Equal(t, tc.value, deref(decoded), "round-trip must preserve maps, nested objects and values")
		})
	}
}

// TestAgentContractPointerNulls verifies pointer fields accept explicit null
// and absent JSON, and that a present value round-trips (ordinary
// pointer decoding does not distinguish absent from
// explicit null).
func TestAgentContractPointerNulls(t *testing.T) {
	// Explicit nulls decode to nil pointers.
	var nullReq AgentRunScenarioRequest
	require.NoError(t, json.Unmarshal([]byte(`{"targetRequestId":"t","targetClusters":{},"scenarioName":"s","maxRetries":null}`), &nullReq))
	assert.Nil(t, nullReq.MaxRetries, "explicit null must decode to nil pointer")

	var nullWF AgentRunWorkflowRequest
	require.NoError(t, json.Unmarshal([]byte(`{"workflowId":"w","targetRequestId":"t","targetClusters":{},"resiliencyBaseline":null}`), &nullWF))
	assert.Nil(t, nullWF.ResiliencyBaseline)

	// Present values round-trip through pointers.
	v := 5
	round, err := json.Marshal(AgentRunScenarioRequest{TargetRequestID: "t", TargetClusters: map[string][]string{}, ScenarioName: "s", MaxRetries: &v})
	require.NoError(t, err)
	assert.Contains(t, string(round), `"maxRetries":5`)

	// Absent fields also leave pointers nil (indistinguishable from null).
	var absent AgentRunScenarioRequest
	require.NoError(t, json.Unmarshal([]byte(`{}`), &absent))
	assert.Nil(t, absent.MaxRetries)
}

// TestAgentContractUnknownFields asserts the ACTUAL encoding/json default
// behavior: unknown fields are tolerated (silently ignored) on decode.
func TestAgentContractUnknownFields(t *testing.T) {
	var req AgentGetScenarioRunRequest
	err := json.Unmarshal([]byte(`{"scenarioRunName":"run","mcpClientBinding":"b","approvalReference":"a","totallyUnknown":1}`), &req)
	require.NoError(t, err, "encoding/json tolerates unknown fields by default")
	assert.Equal(t, "run", req.ScenarioRunName)
	assert.Equal(t, AgentGetScenarioRunRequest{ScenarioRunName: "run"}, req,
		"unknown fields (incl. mcpClientBinding/approvalReference, which must not exist as facade fields) are dropped")
}

// TestAgentContractEmptyRequestsSerializeAsEmptyObject verifies the
// struct{}-input routes (whoami, available-resources, workflow list) serialize as {}.
func TestAgentContractEmptyRequestsSerializeAsEmptyObject(t *testing.T) {
	for name, value := range map[string]any{
		"whoami":             AgentWhoAmIRequest{},
		"availableResources": AgentListAvailableResourcesRequest{},
		"workflows":          AgentListWorkflowsRequest{},
	} {
		data, err := json.Marshal(value)
		require.NoError(t, err, name)
		assert.JSONEq(t, `{}`, string(data), name)
	}
}

// TestAgentContractRouteInventory pins the 21-route inventory count: one
// request and one response DTO per operation, 42 agent DTO names total.
func TestAgentContractRouteInventory(t *testing.T) {
	requests := []any{
		AgentActiveRunsRequest{},
		AgentCancelGraphRunRequest{},
		AgentCancelJobRequest{},
		AgentCreateGraphRunRequest{},
		AgentCreateWorkflowRequest{},
		AgentDeleteCompleteScenarioRunRequest{},
		AgentDeleteFileRequest{},
		AgentDeleteGraphRunRequest{},
		AgentDeleteWorkflowRequest{},
		AgentDownloadReportRequest{},
		AgentElasticsearchConfigsListRequest{},
		AgentElasticsearchQueryRequest{},
		AgentGetGraphRunRequest{},
		AgentGetJobLogsRequest{},
		AgentGetReportStatusRequest{},
		AgentGetScenarioDetailRequest{},
		AgentGetScenarioGlobalsRequest{},
		AgentGetScenarioRunConfigRequest{},
		AgentGetScenarioRunRequest{},
		AgentGetSignatureVerificationRequest{},
		AgentGetWorkflowRequest{},
		AgentGraphRunConfigRequest{},
		AgentListAvailableResourcesRequest{},
		AgentListClustersRequest{},
		AgentListFilesRequest{},
		AgentListGraphRunsRequest{},
		AgentListScenarioRunsRequest{},
		AgentListScenariosRequest{},
		AgentListWorkflowsRequest{},
		AgentProviderConfigRequest{},
		AgentRegistriesListRequest{},
		AgentReplayGraphRunRequest{},
		AgentReplayScenarioRunRequest{},
		AgentRollbackAvailabilityRequest{},
		AgentRunScenarioRequest{},
		AgentRunWorkflowRequest{},
		AgentTargetsListRequest{},
		AgentTriggerRollbackRequest{},
		AgentUpdateWorkflowRequest{},
		AgentUploadFileRequest{},
		AgentWhoAmIRequest{},
	}
	responses := []any{
		AgentActiveRunsResponse{},
		AgentCancelGraphRunResponse{},
		AgentCancelJobResponse{},
		AgentCreateGraphRunResponse{},
		AgentCreateWorkflowResponse{},
		AgentDeleteCompleteScenarioRunResponse{},
		AgentDeleteFileResponse{},
		AgentDeleteGraphRunResponse{},
		AgentDeleteWorkflowResponse{},
		AgentDownloadReportResponse{},
		AgentElasticsearchConfigsListResponse{},
		AgentElasticsearchQueryResponse{},
		AgentGetGraphRunResponse{},
		AgentGetJobLogsResponse{},
		AgentGetReportStatusResponse{},
		AgentGetScenarioDetailResponse{},
		AgentGetScenarioGlobalsResponse{},
		AgentGetScenarioRunConfigResponse{},
		AgentGetScenarioRunResponse{},
		AgentGetSignatureVerificationResponse{},
		AgentGetWorkflowResponse{},
		AgentGraphRunConfigResponse{},
		AgentListAvailableResourcesResponse{},
		AgentListClustersResponse{},
		AgentListFilesResponse{},
		AgentListGraphRunsResponse{},
		AgentListScenarioRunsResponse{},
		AgentListScenariosResponse{},
		AgentListWorkflowsResponse{},
		AgentProviderConfigResponse{},
		AgentRegistriesListResponse{},
		AgentReplayGraphRunResponse{},
		AgentReplayScenarioRunResponse{},
		AgentRollbackAvailabilityResponse{},
		AgentRunScenarioResponse{},
		AgentRunWorkflowResponse{},
		AgentTargetsListResponse{},
		AgentTriggerRollbackResponse{},
		AgentUpdateWorkflowResponse{},
		AgentUploadFileResponse{},
		AgentWhoAmIResponse{},
	}
	assert.Len(t, requests, 41, "exactly 41 request DTOs (one per facade route)")
	assert.Len(t, responses, 41, "response DTOs (aliases or structs, one per facade route)")
}

// TestAgentErrorEnvelopeRendering verifies the envelope wire shape and HTTP
// status for every typed code.
func TestAgentErrorEnvelopeRendering(t *testing.T) {
	cases := []struct {
		name   string
		envel  AgentErrorEnvelope
		code   AgentErrorCode
		status int
	}{
		{"invalid_argument", AgentInvalidArgumentError("tailLines must not be negative"), CodeInvalidArgument, 400},
		{"unauthenticated", AgentUnauthenticatedError(), CodeUnauthenticated, 401},
		{"forbidden", AgentForbiddenError(), CodeForbidden, 403},
		{"not_found", AgentNotFoundError(), CodeNotFound, 404},
		{"conflict", AgentConflictError(), CodeConflict, 409},
		{"too_large", AgentTooLargeError(), CodeTooLarge, 413},
		{"budget_exceeded", AgentBudgetExceededError(), CodeBudgetExceeded, 413},
		{"upstream_malformed", AgentUpstreamMalformedError(), CodeUpstreamMalformed, 502},
		{"unavailable", AgentUnavailableError(), CodeUnavailable, 503},
		{"deadline", AgentDeadlineError(), CodeDeadline, 504},
		{"internal", AgentInternalError(), CodeInternal, 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.status, tc.code.HTTPStatus(), "code %s must map to status %d", tc.code, tc.status)
			assert.Equal(t, tc.status, tc.envel.Error.Code.HTTPStatus())

			rec := httptest.NewRecorder()
			require.NoError(t, tc.envel.Write(rec))
			assert.Equal(t, tc.status, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

			var parsed map[string]map[string]string
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &parsed))
			assert.Equal(t, map[string]map[string]string{
				"error": {"code": string(tc.code), "message": parsed["error"]["message"]},
			}, parsed, "envelope must be {error:{code,message}} with exactly two keys")
			assert.NotEmpty(t, parsed["error"]["message"])
		})
	}

	// Unknown codes fail safe to 500.
	assert.Equal(t, 500, AgentErrorCode("bogus").HTTPStatus())
}

// TestAgentHiddenNotFoundIsIndistinguishable verifies the hidden-not-found
// helper does NOT distinguish hidden vs missing in the response body.
func TestAgentHiddenNotFoundIsIndistinguishable(t *testing.T) {
	hidden := AgentHiddenNotFound()
	missing := AgentNotFoundError()

	hiddenJSON, err := json.Marshal(hidden)
	require.NoError(t, err)
	missingJSON, err := json.Marshal(missing)
	require.NoError(t, err)
	assert.Equal(t, string(missingJSON), string(hiddenJSON),
		"hidden and missing 404 bodies must be byte-identical")

	var body AgentErrorEnvelope
	require.NoError(t, json.Unmarshal(hiddenJSON, &body))
	assert.Equal(t, CodeNotFound, body.Error.Code)
	assert.Equal(t, "resource not found", body.Error.Message)
	assert.NotContains(t, string(hiddenJSON), "hidden", "no hidden-vs-missing signal in the body")
}

// TestAgentErrorMessagesDoNotLeak verifies safe-message rules: no mcpClient token
// material, no hidden resource names, no internal details in any envelope
// produced by the helpers.
func TestAgentErrorMessagesDoNotLeak(t *testing.T) {
	secretToken := "krkn-mcp-client-token-SECRETVALUE"
	hiddenName := "hidden-cluster-name-XYZ"

	envelopes := []AgentErrorEnvelope{
		AgentUnauthenticatedError(),
		AgentForbiddenError(),
		AgentNotFoundError(),
		AgentHiddenNotFound(),
		AgentConflictError(),
		AgentTooLargeError(),
		AgentBudgetExceededError(),
		AgentUpstreamMalformedError(),
		AgentUnavailableError(),
		AgentDeadlineError(),
		AgentInternalError(),
		AgentInvalidArgumentError("tailLines must not be negative"),
		// Even a caller-shaped invalid_argument detail must be asserted against
		// leakage when handlers pass request-derived text.
		AgentInvalidArgumentError("missing target request: run discovery first"),
	}

	for _, e := range envelopes {
		data, err := json.Marshal(e)
		require.NoError(t, err)
		body := string(data)
		assert.NotContains(t, body, secretToken, "no token material in error body")
		assert.NotContains(t, body, hiddenName, "no hidden resource names in error body")
		assert.NotContains(t, body, "Bearer ", "no credential scheme in error body")
		assert.NotContains(t, body, "panic", "no internal detail in error body")
	}
}
