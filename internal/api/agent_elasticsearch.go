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

// Typed agent facade handlers for Elasticsearch reads and active-run
// summaries.
//
// Three routes are served (all POST, mcpClient opaque Bearer tokens only):
//
//	POST /api/v1/agent/elasticsearch/configs/list (krkn_list_elasticsearch_configs)
//	POST /api/v1/agent/elasticsearch/query        (krkn_query_elasticsearch)
//	POST /api/v1/agent/active-runs                (krkn_get_active_runs)
//
// ES config CREATE is deliberately not implemented. The query
// route accepts an allowlisted typed shape only (configName reference, time
// window, bounded size/page, known facet filters): no raw query passthrough,
// no arbitrary endpoints, and the operator's ephemeral InlineConnection mode
// is not part of the facade schema. Known gap: the operator's telemetry
// saved-config path lacks the access check the alerts path has, so this
// facade enforces parity by applying canAccessElasticsearchConfig itself,
// BEFORE any dispatch, so a denied connection fails without backend contact.
//
// Known gap: the operator's GET /api/v1/dashboard/active-runs is global
// with no ownership filtering; the facade instead scopes the summary through
// the existing scenario-run list visibility filtering, aggregating only after scoping
// so hidden runs contribute nothing to totals.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
	"github.com/krkn-chaos/krkn-operator/pkg/elasticsearch"
)

// agentESQueryTimeout bounds a delegated Elasticsearch query. Package-level
// var so tests can shorten it.
var agentESQueryTimeout = 30 * time.Second

// agentESMaxWindowDays bounds the startDate/endDate span of a query.
const agentESMaxWindowDays = 366

// agentActiveRunsMaxNames caps the total number of run names returned in the
// clusterRuns map; totals are still computed over every visible active run.
const agentActiveRunsMaxNames = 500

// ---------------------------------------------------------------------------
// krkn_list_elasticsearch_configs — POST /api/v1/agent/elasticsearch/configs/list
// ---------------------------------------------------------------------------

// AgentElasticsearchConfigsListRequest is the empty input of the configs-list
// route (body is {}).
type AgentElasticsearchConfigsListRequest struct{}

// AgentElasticsearchConfigOutput is one saved Elasticsearch config visible to
// the caller. The password is never part of the projection (the operator
// response type omits it and this DTO re-projects an allowlist).
type AgentElasticsearchConfigOutput struct {
	Name                  string   `json:"name"`
	Host                  string   `json:"host"`
	Port                  int      `json:"port"`
	Username              string   `json:"username,omitempty"`
	TelemetryIndex        string   `json:"telemetryIndex,omitempty"`
	MetricsIndex          string   `json:"metricsIndex,omitempty"`
	AlertsIndex           string   `json:"alertsIndex,omitempty"`
	InsecureSkipTLSVerify bool     `json:"insecureSkipTlsVerify,omitempty"`
	Groups                []string `json:"groups,omitempty"`
	AvailableToAll        bool     `json:"availableToAll"`
}

// AgentElasticsearchConfigsListResponse lists accessible ES configs.
type AgentElasticsearchConfigsListResponse struct {
	Configs []AgentElasticsearchConfigOutput `json:"configs"`
	Total   int                              `json:"total"`
}

// AgentListElasticsearchConfigs serves POST
// /api/v1/agent/elasticsearch/configs/list. Dispatches in-process to
// the operator's ListElasticsearchConfigs with mcpClient claims: despite the
// server.go "admin only" comment the handler filters (does not gate) per
// principal via canAccessElasticsearchConfig, so the facade keeps that
// filtering and only re-projects the allowlisted fields.
func (h *Handler) AgentListElasticsearchConfigs(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentElasticsearchConfigsListRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	res, err := h.dispatchAsMCPClient(r.Context(), mcpClient.MCPClientName, http.MethodGet, ElasticsearchConfigsPath, nil, nil, nil, h.ListElasticsearchConfigs)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if err := backendErrorFromDispatch(res); err != nil {
		agentWriteBackendError(w, r, err)
		return
	}
	var resp elasticsearch.ListElasticsearchConfigsResponse
	if err := decodeJSON(res.Body, &resp); err != nil {
		agentWriteEnvelope(w, r, AgentUpstreamMalformedError())
		return
	}
	configs := make([]AgentElasticsearchConfigOutput, 0, len(resp.Configs))
	for _, c := range resp.Configs {
		configs = append(configs, AgentElasticsearchConfigOutput{
			Name:                  c.Name,
			Host:                  c.Host,
			Port:                  c.Port,
			Username:              c.Username,
			TelemetryIndex:        c.TelemetryIndex,
			MetricsIndex:          c.MetricsIndex,
			AlertsIndex:           c.AlertsIndex,
			InsecureSkipTLSVerify: c.InsecureSkipTLSVerify,
			Groups:                c.Groups,
			AvailableToAll:        c.AvailableToAll,
		})
	}
	writeJSON(w, http.StatusOK, AgentElasticsearchConfigsListResponse{
		Configs: configs,
		Total:   len(configs),
	})
}

// ---------------------------------------------------------------------------
// krkn_query_elasticsearch — POST /api/v1/agent/elasticsearch/query
// ---------------------------------------------------------------------------

// AgentElasticsearchQueryRequest is the allowlisted query shape. Only a
// saved config reference is accepted: the operator's InlineConnection mode
// (ephemeral credentials on the request) deliberately has no field here, and
// unknown JSON fields are dropped on decode. Requiredness of every field is
// UNVERIFIED-FROM-DECLARATIONS.
type AgentElasticsearchQueryRequest struct {
	// Kind selects the query surface: "telemetry" or "alerts".
	Kind string `json:"kind"`
	// ConfigName references a saved Elasticsearch config by name; credentials
	// are resolved server-side by the operator.
	ConfigName string `json:"configName"`
	// Size is the max documents to return; the operator clamps it to
	// MaxQuerySize (500).
	Size int `json:"size,omitempty"`
	// Page is the 1-based page number (telemetry only).
	Page int `json:"page,omitempty"`
	// StartDate and EndDate bound the search (yyyy-MM-dd). The facade
	// additionally enforces an ordered, bounded window.
	StartDate string `json:"startDate,omitempty"`
	EndDate   string `json:"endDate,omitempty"`
	// Filters narrows telemetry searches by known facet categories; unknown
	// keys are rejected by the operator's ValidateQueryRequest.
	Filters map[string][]string `json:"filters,omitempty"`
}

// AgentElasticsearchQueryResponse is the scoped query result. Documents are
// the operator's typed telemetry/alert projections passed through as JSON.
type AgentElasticsearchQueryResponse struct {
	Kind            string                                 `json:"kind"`
	Documents       json.RawMessage                        `json:"documents,omitempty"`
	Total           int                                    `json:"total"`
	Stats           *elasticsearch.TelemetryStats          `json:"stats,omitempty"`
	Facets          map[string][]elasticsearch.FacetOption `json:"facets,omitempty"`
	FacetsTruncated map[string]bool                        `json:"facetsTruncated,omitempty"`
}

// AgentQueryElasticsearch serves POST /api/v1/agent/elasticsearch/query
// (krkn_query_elasticsearch). Order of operations is load-bearing:
// resolve and AUTHORIZE the saved connection first (parity with the alerts
// path), and only then dispatch the query, so a denied connection fails with
// forbidden before any Elasticsearch backend contact. The delegated request
// carries only the typed allowlisted fields — never a raw query body or an
// arbitrary endpoint.
func (h *Handler) AgentQueryElasticsearch(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentElasticsearchQueryRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	if req.Kind != "telemetry" && req.Kind != "alerts" {
		agentWriteEnvelope(w, r, AgentInvalidArgumentError("kind must be \"telemetry\" or \"alerts\""))
		return
	}
	if req.ConfigName == "" {
		agentWriteEnvelope(w, r, AgentInvalidArgumentError("configName is required (inline connections are not supported)"))
		return
	}
	if err := agentValidateQueryWindow(req.StartDate, req.EndDate); err != nil {
		agentWriteEnvelope(w, r, AgentInvalidArgumentError(err.Error()))
		return
	}

	// Authorize the saved connection BEFORE any backend contact (parity:
	// the operator's telemetry path skips this check; the facade applies it
	// for both query kinds).
	claimsCtx := withMCPClientClaims(r.Context(), mcpClient.MCPClientName)
	secret, err := h.loadElasticsearchConfigSecret(claimsCtx, req.ConfigName)
	if err != nil {
		// Missing or non-config secret: hidden not_found, no name leak.
		agentWriteEnvelope(w, r, AgentHiddenNotFound())
		return
	}
	accessible, err := h.canAccessElasticsearchConfig(claimsCtx, secret)
	if err != nil {
		log.FromContext(r.Context()).Error(err, "agent facade failed to evaluate elasticsearch config access")
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if !accessible {
		agentWriteEnvelope(w, r, AgentForbiddenError())
		return
	}

	queryCtx, cancel := context.WithTimeout(r.Context(), agentESQueryTimeout)
	defer cancel()

	if req.Kind == "telemetry" {
		h.agentQueryESTelemetry(w, r, queryCtx, mcpClient.MCPClientName, req)
		return
	}
	h.agentQueryESAlerts(w, r, queryCtx, mcpClient.MCPClientName, req)
}

// agentQueryESTelemetry delegates the authorized telemetry query.
func (h *Handler) agentQueryESTelemetry(w http.ResponseWriter, r *http.Request, queryCtx context.Context, mcpClientName string, req AgentElasticsearchQueryRequest) {
	body := elasticsearch.QueryTelemetryRequest{
		ConfigName: req.ConfigName,
		Size:       req.Size,
		Page:       req.Page,
		StartDate:  req.StartDate,
		EndDate:    req.EndDate,
		Filters:    req.Filters,
	}
	res, err := h.dispatchAsMCPClient(queryCtx, mcpClientName, http.MethodPost, ElasticsearchQueryPath, nil, body, nil, h.QueryElasticsearchTelemetry)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if env, ok := agentESDispatchError(queryCtx, res); !ok {
		agentWriteEnvelope(w, r, env)
		return
	}
	var resp elasticsearch.QueryTelemetryResponse
	if err := decodeJSON(res.Body, &resp); err != nil {
		agentWriteEnvelope(w, r, AgentUpstreamMalformedError())
		return
	}
	documents, err := json.Marshal(resp.Documents)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	writeJSON(w, http.StatusOK, AgentElasticsearchQueryResponse{
		Kind:            "telemetry",
		Documents:       documents,
		Total:           resp.Total,
		Stats:           &resp.Stats,
		Facets:          resp.Facets,
		FacetsTruncated: resp.FacetsTruncated,
	})
}

// agentQueryESAlerts delegates the authorized alerts query.
func (h *Handler) agentQueryESAlerts(w http.ResponseWriter, r *http.Request, queryCtx context.Context, mcpClientName string, req AgentElasticsearchQueryRequest) {
	body := elasticsearch.QueryAlertsRequest{
		ConfigName: req.ConfigName,
		Size:       req.Size,
		StartDate:  req.StartDate,
		EndDate:    req.EndDate,
	}
	res, err := h.dispatchAsMCPClient(queryCtx, mcpClientName, http.MethodPost, ElasticsearchAlertsQueryPath, nil, body, nil, h.QueryElasticsearchAlerts)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	if env, ok := agentESDispatchError(queryCtx, res); !ok {
		agentWriteEnvelope(w, r, env)
		return
	}
	var resp elasticsearch.QueryAlertsResponse
	if err := decodeJSON(res.Body, &resp); err != nil {
		agentWriteEnvelope(w, r, AgentUpstreamMalformedError())
		return
	}
	documents, err := json.Marshal(resp.Documents)
	if err != nil {
		agentWriteEnvelope(w, r, AgentInternalError())
		return
	}
	writeJSON(w, http.StatusOK, AgentElasticsearchQueryResponse{
		Kind:      "alerts",
		Documents: documents,
		Total:     resp.Total,
	})
}

// agentESDispatchError maps a delegated ES query dispatch result to the safe
// facade envelope. ok is false when an error must be written. The operator
// sanitizes upstream failures to a bare 502: the facade maps that to
// upstream_malformed, except when the bounded query context expired first,
// which renders the deadline envelope.
func agentESDispatchError(queryCtx context.Context, res dispatchResult) (AgentErrorEnvelope, bool) {
	if res.Status >= 200 && res.Status < 300 {
		return AgentErrorEnvelope{}, true
	}
	switch res.Status {
	case http.StatusBadRequest:
		var errResp ErrorResponse
		if err := json.Unmarshal(res.Body, &errResp); err == nil && errResp.Message != "" {
			return AgentInvalidArgumentError(errResp.Message), false
		}
		return AgentInvalidArgumentError(""), false
	case http.StatusForbidden:
		return AgentForbiddenError(), false
	case http.StatusNotFound:
		return AgentHiddenNotFound(), false
	case http.StatusBadGateway:
		if errors.Is(queryCtx.Err(), context.DeadlineExceeded) {
			return AgentDeadlineError(), false
		}
		return AgentUpstreamMalformedError(), false
	case http.StatusServiceUnavailable:
		return AgentUnavailableError(), false
	default:
		return AgentInternalError(), false
	}
}

// agentValidateQueryWindow enforces an ordered, bounded yyyy-MM-dd window.
// Empty bounds are allowed (the operator applies a default trailing window).
func agentValidateQueryWindow(startDate, endDate string) error {
	const layout = "2006-01-02"
	var start, end time.Time
	var err error
	if startDate != "" {
		if start, err = time.Parse(layout, startDate); err != nil {
			return errors.New("startDate must be a yyyy-MM-dd date")
		}
	}
	if endDate != "" {
		if end, err = time.Parse(layout, endDate); err != nil {
			return errors.New("endDate must be a yyyy-MM-dd date")
		}
	}
	if !start.IsZero() && !end.IsZero() {
		if end.Before(start) {
			return errors.New("endDate must not be before startDate")
		}
		if end.Sub(start) > agentESMaxWindowDays*24*time.Hour {
			return errors.New("time window exceeds the maximum of 366 days")
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// krkn_get_active_runs — POST /api/v1/agent/active-runs
// ---------------------------------------------------------------------------

// AgentActiveRunsRequest is the empty input of the active-runs route.
type AgentActiveRunsRequest struct{}

// AgentActiveRunsResponse is the visibility-scoped active-run summary,
// computed over runs visible to the caller (NOT the operator's global
// dashboard endpoint). Data is scoped before totals/aggregation, so hidden
// runs contribute nothing. Truncated reports that the clusterRuns name lists
// were capped; totals always cover every visible active run.
type AgentActiveRunsResponse struct {
	TotalActiveRuns int                 `json:"totalActiveRuns"`
	TotalClusters   int                 `json:"totalClusters"`
	ClusterRuns     map[string][]string `json:"clusterRuns"`
	Truncated       bool                `json:"truncated,omitempty"`
}

// AgentGetActiveRuns serves POST /api/v1/agent/active-runs
// (krkn_get_active_runs). Facade-composed over the existing scenario-run list
// run-visibility filtering (mcpBackend visible-run listing with jobs) instead
// of delegating to the operator's global, unfiltered dashboard endpoint. A
// run counts as active when at least one of its visibility-filtered jobs is
// Running; only visible jobs contribute cluster names.
func (h *Handler) AgentGetActiveRuns(w http.ResponseWriter, r *http.Request) {
	if !agentRequirePost(w, r) {
		return
	}
	mcpClient, ok := h.agentAuthenticate(w, r)
	if !ok {
		return
	}
	var req AgentActiveRunsRequest
	if !agentDecodeBody(w, r, &req) {
		return
	}

	runs, err := (&mcpBackend{h: h}).listVisibleScenarioRunsWithJobs(r.Context(), mcpClient.Principal())
	if err != nil {
		agentWriteBackendError(w, r, err)
		return
	}

	// Scope first, aggregate second: only visibility-filtered jobs are
	// considered, so hidden runs and hidden clusters never reach the totals.
	clusterRuns := make(map[string][]string)
	totalActiveRuns := 0
	names := 0
	truncated := false
	for _, run := range runs {
		active := false
		seenClusters := make(map[string]bool)
		for _, job := range run.Jobs {
			if job.Phase != "Running" {
				continue
			}
			active = true
			if seenClusters[job.ClusterName] {
				continue
			}
			seenClusters[job.ClusterName] = true
			if names >= agentActiveRunsMaxNames {
				truncated = true
				continue
			}
			clusterRuns[job.ClusterName] = append(clusterRuns[job.ClusterName], run.Name)
			names++
		}
		if active {
			totalActiveRuns++
		}
	}

	writeJSON(w, http.StatusOK, AgentActiveRunsResponse{
		TotalActiveRuns: totalActiveRuns,
		TotalClusters:   len(clusterRuns),
		ClusterRuns:     clusterRuns,
		Truncated:       truncated,
	})
}

// listVisibleScenarioRunsWithJobs mirrors mcpBackend.ListScenarioRuns but
// returns every visible run including its visibility-filtered jobs (the scenario-run list
// list projection omits jobs). Visibility logic stays in filterScenarioRun;
// this method never recomputes it.
func (b *mcpBackend) listVisibleScenarioRunsWithJobs(ctx context.Context, p mcpserver.Principal) ([]mcpserver.ScenarioRunOutput, error) {
	h := b.h
	perms, err := h.mcpClientClusterPerms(ctx, p.MCPClientName)
	if err != nil {
		return nil, errMCPInternal()
	}

	list := &krknv1alpha1.KrknScenarioRunList{}
	if err := h.client.List(ctx, list, client.InNamespace(h.namespace)); err != nil {
		return nil, errMCPInternal()
	}

	runs := make([]mcpserver.ScenarioRunOutput, 0, len(list.Items))
	for i := range list.Items {
		run := &list.Items[i]
		urls := b.scenarioRunURLsOrEmpty(ctx, run)
		out, ok := filterScenarioRun(run, perms, true, urls)
		if !ok {
			continue
		}
		runs = append(runs, out)
	}
	return runs, nil
}
