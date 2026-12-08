# Agent Facade Route Table

Authoritative route table for the typed agent facade (`/api/v1/agent/*`),
kept in lockstep with the route constants (`internal/api/routes.go`) and the
`mux.Handle` registrations (`internal/api/server.go`): 41 operations, exact
path match across all three.

## Routes

All routes are HTTP `POST` (enforced per-handler via `agentRequirePost`; a
wrong method renders the `invalid_argument` envelope). All are registered as
exact-path patterns on the server mux — no agent route is a subtree and no
agent path is covered by any pre-existing subtree registration.

| Operation | Method | Path | Handler | Class |
|-----------|--------|------|---------|-------|
| `active-runs` | POST | `/api/v1/agent/active-runs` | `Handler.AgentGetActiveRuns` (agent_elasticsearch.go) | query |
| `clusters/discover` | POST | `/api/v1/agent/clusters/discover` | `Handler.AgentListClusters` (agent_discovery.go) | mutating-discovery |
| `elasticsearch/configs/list` | POST | `/api/v1/agent/elasticsearch/configs/list` | `Handler.AgentListElasticsearchConfigs` (agent_elasticsearch.go) | query |
| `elasticsearch/query` | POST | `/api/v1/agent/elasticsearch/query` | `Handler.AgentQueryElasticsearch` (agent_elasticsearch.go) | query |
| `files/delete` | POST | `/api/v1/agent/files/delete` | `Handler.AgentDeleteFile` (agent_files.go) | write-destructive |
| `files/list` | POST | `/api/v1/agent/files/list` | `Handler.AgentListFiles` (agent_files.go) | query |
| `files/upload` | POST | `/api/v1/agent/files/upload` | `Handler.AgentUploadFile` (agent_files.go) | write |
| `graph-runs/cancel` | POST | `/api/v1/agent/graph-runs/cancel` | `Handler.AgentCancelGraphRun` (agent_graphrun_writes.go) | write-destructive |
| `graph-runs/config` | POST | `/api/v1/agent/graph-runs/config` | `Handler.AgentGetGraphRunConfig` (agent_reports.go) | query |
| `graph-runs/create` | POST | `/api/v1/agent/graph-runs/create` | `Handler.AgentCreateGraphRun` (agent_graphrun_writes.go) | write |
| `graph-runs/delete` | POST | `/api/v1/agent/graph-runs/delete` | `Handler.AgentDeleteGraphRun` (agent_graph_writes.go) | write-destructive |
| `graph-runs/get` | POST | `/api/v1/agent/graph-runs/get` | `Handler.AgentGetGraphRun` (agent_graph_reads.go) | query |
| `graph-runs/list` | POST | `/api/v1/agent/graph-runs/list` | `Handler.AgentListGraphRuns` (agent_graph_reads.go) | query |
| `graph-runs/replay` | POST | `/api/v1/agent/graph-runs/replay` | `Handler.AgentReplayGraphRun` (agent_graph_writes.go) | write |
| `graph-runs/start-workflow` | POST | `/api/v1/agent/graph-runs/start-workflow` | `Handler.AgentRunWorkflow` (agent_graph_writes.go) | write |
| `providers/config` | POST | `/api/v1/agent/providers/config` | `Handler.AgentGetProviderConfig` (agent_platform_reads.go) | query |
| `registries/list` | POST | `/api/v1/agent/registries/list` | `Handler.AgentListRegistries` (agent_platform_reads.go) | query |
| `resources/available` | POST | `/api/v1/agent/resources/available` | `Handler.AgentListAvailableResources` (agent_catalog.go) | query |
| `scenario-globals/get` | POST | `/api/v1/agent/scenario-globals/get` | `Handler.AgentGetScenarioGlobals` (agent_settings.go) | query |
| `scenario-runs/cancel-job` | POST | `/api/v1/agent/scenario-runs/cancel-job` | `Handler.AgentCancelJob` (agent_run_writes.go) | write-destructive |
| `scenario-runs/config` | POST | `/api/v1/agent/scenario-runs/config` | `Handler.AgentGetScenarioRunConfig` (agent_run_detail.go) | query |
| `scenario-runs/delete` | POST | `/api/v1/agent/scenario-runs/delete` | `Handler.AgentDeleteScenarioRun` (agent_run_writes.go) | write-destructive |
| `scenario-runs/get` | POST | `/api/v1/agent/scenario-runs/get` | `Handler.AgentGetScenarioRun` (agent_scenario_reads.go) | query |
| `scenario-runs/job-logs` | POST | `/api/v1/agent/scenario-runs/job-logs` | `Handler.AgentGetJobLogs` (agent_run_detail.go) | query |
| `scenario-runs/list` | POST | `/api/v1/agent/scenario-runs/list` | `Handler.AgentListScenarioRuns` (agent_scenario_reads.go) | query |
| `scenario-runs/replay` | POST | `/api/v1/agent/scenario-runs/replay` | `Handler.AgentReplayScenarioRun` (agent_scenario_writes.go) | write |
| `scenario-runs/report` | POST | `/api/v1/agent/scenario-runs/report` | `Handler.AgentDownloadReport` (agent_reports.go) | query |
| `scenario-runs/report-status` | POST | `/api/v1/agent/scenario-runs/report-status` | `Handler.AgentGetReportStatus` (agent_run_detail.go) | query |
| `scenario-runs/rollback` | POST | `/api/v1/agent/scenario-runs/rollback` | `Handler.AgentTriggerRollback` (agent_rollback.go) | write |
| `scenario-runs/rollback-availability` | POST | `/api/v1/agent/scenario-runs/rollback-availability` | `Handler.AgentGetRollbackAvailability` (agent_rollback.go) | write |
| `scenario-runs/start` | POST | `/api/v1/agent/scenario-runs/start` | `Handler.AgentRunScenario` (agent_scenario_writes.go) | write |
| `scenarios/detail` | POST | `/api/v1/agent/scenarios/detail` | `Handler.AgentGetScenarioDetail` (agent_catalog.go) | query |
| `scenarios/list` | POST | `/api/v1/agent/scenarios/list` | `Handler.AgentListScenarios` (agent_catalog.go) | query |
| `signature-verification/get` | POST | `/api/v1/agent/signature-verification/get` | `Handler.AgentGetSignatureVerification` (agent_settings.go) | query |
| `targets/list` | POST | `/api/v1/agent/targets/list` | `Handler.AgentListRegisteredTargets` (agent_platform_reads.go) | query |
| `whoami` | POST | `/api/v1/agent/whoami` | `Handler.AgentWhoAmI` (agent_discovery.go) | query |
| `workflows/create` | POST | `/api/v1/agent/workflows/create` | `Handler.AgentCreateWorkflow` (agent_workflow_writes.go) | write |
| `workflows/delete` | POST | `/api/v1/agent/workflows/delete` | `Handler.AgentDeleteWorkflow` (agent_workflow_writes.go) | write-destructive |
| `workflows/get` | POST | `/api/v1/agent/workflows/get` | `Handler.AgentGetWorkflow` (agent_workflows.go) | query |
| `workflows/list` | POST | `/api/v1/agent/workflows/list` | `Handler.AgentListWorkflows` (agent_workflows.go) | query |
| `workflows/update` | POST | `/api/v1/agent/workflows/update` | `Handler.AgentUpdateWorkflow` (agent_workflow_writes.go) | write |

Path constants live in `internal/api/routes.go`; `AgentBasePath`
(`/api/v1/agent`) is a prefix constant, not a registered route. Handlers are
wired in `internal/api/server.go` as `mux.Handle(<constant>,
http.HandlerFunc(...))`.

## Authentication model (uniform across all 41 routes)

Every handler authenticates before any other work:

1. `agentRequirePost` enforces the POST method contract.
2. `agentAuthenticate` (agent_discovery.go) calls `Handler.AuthenticateAgent`
   (agent_auth.go), which accepts two credential types, both read exclusively
   from a single well-formed `Authorization: Bearer <token>` header and
   re-verified on every call:
   - **MCP client tokens** (opaque, prefix `krkn_mcpclient_`): resolved
     through `mcpClientTokens.Verify` (UID-bound hash comparison, expiry,
     revocation). The MCP client is resolved from the token, never from a
     name header.
   - **Identity provider tokens** (JWTs issued by a configured provider):
     the unverified issuer claim only selects the provider; the verifier then
     checks the signature (provider JWKS), the issuer, the configured agent
     audience and the expiry. The verified external identity is mapped to the
     operator user account exactly as console sign-in does, and the caller's
     krkn groups come from the same `KrknUserGroup` external mappings.
     Providers opt in per instance with the `agentTokensEnabled` and
     `agentAudience` settings on the identity provider.
3. No handler reads identity from the request body or any other header.
   Identity fields appear only in response DTOs (whoami output), never as
   request input. Failures are closed and mapped to 401/403/500 envelopes
   that never echo token material: every token-level failure is the same
   generic 401, so callers cannot probe provider configuration; 403 is
   reachable only for account-level denials (blocked or disabled accounts)
   after the credential itself verified.

Authorization (group grants, object ownership, hidden-resource
indistinguishability) is enforced inside the shared `mcpBackend` methods for
both caller kinds — the same in-process path used by the MCP mount, never the
MCP wire protocol. Agent callers never hold admin powers: a human caller is
authorized as a plain user even when their console account has the admin
role, and machine callers are always non-admin.

## Standalone MCP endpoint preservation

The standalone mcp-client-token MCP server is untouched by the facade:

- `MCPPath` (`/api/mcp`) is registered unchanged in `internal/api/server.go`,
  gated by `KRKN_MCP_ENABLED` (see `internal/api/mcp_mount.go`).
- All agent paths live under the `/api/v1/agent/` prefix; `/api/mcp` is an
  exact registration outside `/api/v1`, so no shadowing is possible in either
  direction. No agent path collides with any pre-existing route (pre-existing
  "duplicate-looking" registrations are exact + `"/"` subtree pairs on
  non-agent routers such as `/api/v1/users`).
