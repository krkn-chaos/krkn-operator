# Agent Facade Route Table

Authoritative route table for the typed MCP-client agent facade (`/api/v1/agent/*`),
kept in lockstep with the route constants and server registrations
(21 operations). Verified 2026-11-19: 21/21
exact path match between `internal/api/routes.go` constants, the
`mux.Handle` registrations in `internal/api/server.go`, and this table.

## Routes

All routes are HTTP `POST` (enforced per-handler via `agentRequirePost`; a
wrong method renders the `invalid_argument` envelope). All are registered as
exact-path patterns on the server mux — no agent route is a subtree and no
agent path is covered by any pre-existing subtree registration.

| Tool name | Method | Path | Handler | Backend method | Class |
|-----------|--------|------|---------|----------------|-------|
| `krkn_whoami` | POST | `/api/v1/agent/whoami` | `Handler.AgentWhoAmI` (agent_discovery.go) | `mcpBackend.WhoAmI` | query |
| `krkn_list_scenario_runs` | POST | `/api/v1/agent/scenario-runs/list` | `Handler.AgentListScenarioRuns` (agent_scenario_reads.go) | `mcpBackend.ListScenarioRuns` | query |
| `krkn_get_scenario_run` | POST | `/api/v1/agent/scenario-runs/get` | `Handler.AgentGetScenarioRun` (agent_scenario_reads.go) | `mcpBackend.GetScenarioRun` | query |
| `krkn_get_job_logs` | POST | `/api/v1/agent/scenario-runs/job-logs` | `Handler.AgentGetJobLogs` (agent_run_detail.go) | `mcpBackend.GetJobLogs` | query |
| `krkn_get_scenario_run_config` | POST | `/api/v1/agent/scenario-runs/config` | `Handler.AgentGetScenarioRunConfig` (agent_run_detail.go) | `mcpBackend.GetScenarioRunConfig` | query |
| `krkn_get_report_status` | POST | `/api/v1/agent/scenario-runs/report-status` | `Handler.AgentGetReportStatus` (agent_run_detail.go) | `mcpBackend.GetReportStatus` | query |
| `krkn_list_scenarios` | POST | `/api/v1/agent/scenarios/list` | `Handler.AgentListScenarios` (agent_catalog.go) | `mcpBackend.ListScenarios` | query |
| `krkn_get_scenario_detail` | POST | `/api/v1/agent/scenarios/detail` | `Handler.AgentGetScenarioDetail` (agent_catalog.go) | `mcpBackend.GetScenarioDetail` | query |
| `krkn_list_available_resources` | POST | `/api/v1/agent/resources/available` | `Handler.AgentListAvailableResources` (agent_catalog.go) | `mcpBackend.ListAvailableResources` | query |
| `krkn_list_graph_runs` | POST | `/api/v1/agent/graph-runs/list` | `Handler.AgentListGraphRuns` (agent_graph_reads.go) | `mcpBackend.ListGraphRuns` | query |
| `krkn_get_graph_run` | POST | `/api/v1/agent/graph-runs/get` | `Handler.AgentGetGraphRun` (agent_graph_reads.go) | `mcpBackend.GetGraphRun` | query |
| `krkn_list_workflows` | POST | `/api/v1/agent/workflows/list` | `Handler.AgentListWorkflows` (agent_workflows.go) | `mcpBackend.ListWorkflows` | query |
| `krkn_get_workflow` | POST | `/api/v1/agent/workflows/get` | `Handler.AgentGetWorkflow` (agent_workflows.go) | `mcpBackend.GetWorkflow` | query |
| `krkn_list_clusters` | POST | `/api/v1/agent/clusters/discover` | `Handler.AgentListClusters` (agent_discovery.go) | `mcpBackend.ListClusters` | mutating-discovery |
| `krkn_run_scenario` | POST | `/api/v1/agent/scenario-runs/start` | `Handler.AgentRunScenario` (agent_scenario_writes.go) | `mcpBackend.RunScenario` | write-chaos |
| `krkn_replay_scenario_run` | POST | `/api/v1/agent/scenario-runs/replay` | `Handler.AgentReplayScenarioRun` (agent_scenario_writes.go) | `mcpBackend.ReplayScenarioRun` | write-chaos |
| `krkn_cancel_job` | POST | `/api/v1/agent/scenario-runs/cancel-job` | `Handler.AgentCancelJob` (agent_run_writes.go) | `mcpBackend.CancelJob` | write-destructive |
| `krkn_delete_scenario_run` | POST | `/api/v1/agent/scenario-runs/delete` | `Handler.AgentDeleteScenarioRun` (agent_run_writes.go) | `mcpBackend.DeleteCompleteScenarioRun` | write-destructive |
| `krkn_run_workflow` | POST | `/api/v1/agent/graph-runs/start-workflow` | `Handler.AgentRunWorkflow` (agent_graph_writes.go) | `mcpBackend.RunWorkflow` | write-chaos |
| `krkn_replay_graph_run` | POST | `/api/v1/agent/graph-runs/replay` | `Handler.AgentReplayGraphRun` (agent_graph_writes.go) | `mcpBackend.ReplayGraphRun` | write-chaos |
| `krkn_delete_graph_run` | POST | `/api/v1/agent/graph-runs/delete` | `Handler.AgentDeleteGraphRun` (agent_graph_writes.go) | `mcpBackend.DeleteGraphRun` | write-destructive |

Path constants live in `internal/api/routes.go` (`AgentWhoAmIPath` …
`AgentWorkflowGetPath`); `AgentBasePath` (`/api/v1/agent`) is a prefix
constant, not a registered route. Handlers are wired in
`internal/api/server.go` as `mux.Handle(<constant>, http.HandlerFunc(...))`.

## Authentication model (uniform across all 21 routes)

Every handler authenticates before any other work:

1. `agentRequirePost` enforces the POST method contract.
2. `agentAuthenticate` (agent_discovery.go) calls `Handler.AuthenticateAgent`
   (agent_auth.go), which resolves the MCP client exclusively from a single
   well-formed `Authorization: Bearer <opaque-token>` header
   (`mcpClientTokens.Verify`, re-verified on every call, never cached).
3. No handler reads identity from the request body or any other header.
   `mcpClientName` appears only in response DTOs (whoami output), never as request
   input. Failures are closed and mapped to 401/403/500 envelopes that never
   echo token material.

Authorization (group grants, object ownership, hidden-resource
indistinguishability) is enforced inside the shared `mcpBackend` methods —
the same in-process path used by the MCP mount, never the MCP wire protocol.

## Standalone MCP endpoint preservation

The standalone mcp-client-token MCP server is untouched by the facade:

- `MCPPath` (`/api/mcp`) is registered unchanged in `internal/api/server.go`,
  gated by `KRKN_MCP_ENABLED` (see `internal/api/mcp_mount.go`).
- `git diff 4a00e131 -- internal/api/mcp_mount.go internal/mcpserver/` is
  empty.
- All agent paths live under the `/api/v1/agent/` prefix; `/api/mcp` is an
  exact registration outside `/api/v1`, so no shadowing is possible in either
  direction. No agent path collides with any pre-existing route (pre-existing
  "duplicate-looking" registrations are exact + `"/"` subtree pairs on
  non-agent routers such as `/api/v1/users`).
