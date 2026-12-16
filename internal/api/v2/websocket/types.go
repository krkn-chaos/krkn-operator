package websocket

import (
	"time"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ScenarioRunStatusResponse - copy of internal/api type to avoid import cycle
type ScenarioRunStatusResponse struct {
	ScenarioRunName         string                           `json:"scenarioRunName"`
	RollbackEnabled         bool                             `json:"rollbackEnabled,omitempty"`
	IsRollback              bool                             `json:"isRollback,omitempty"`
	ScenarioName            string                           `json:"scenarioName,omitempty"`
	Phase                   string                           `json:"phase"`
	TotalTargets            int                              `json:"totalTargets"`
	SuccessfulJobs          int                              `json:"successfulJobs"`
	FailedJobs              int                              `json:"failedJobs"`
	CancelledJobs           int                              `json:"cancelledJobs"`
	RunningJobs             int                              `json:"runningJobs"`
	ClusterJobs             interface{}                      `json:"clusterJobs,omitempty"`
	OwnerUserID             string                           `json:"ownerUserId,omitempty"`
	RegistryName            string                           `json:"registryName,omitempty"`
	GraphRunName            string                           `json:"graphRunName,omitempty"`
	GraphNodeID             string                           `json:"graphNodeId,omitempty"`
	CustomRunName           string                           `json:"customRunName,omitempty"`
	Duration                string                           `json:"duration,omitempty"`
	CreationTimestamp       string                           `json:"creationTimestamp,omitempty"`
	ResiliencyScoreEnabled  bool                             `json:"resiliencyScoreEnabled,omitempty"`
	ResiliencyScoreBaseline *float64                         `json:"resiliencyScoreBaseline,omitempty"`
	ResiliencyScore         *float64                         `json:"resiliencyScore,omitempty"`
	ResiliencyScores        []ClusterResiliencyScoreResponse `json:"resiliencyScores,omitempty"`
}

// GraphRunResponse - WebSocket response for GraphRun (same fields as REST API)
type GraphRunResponse struct {
	GraphRunName            string                      `json:"graphRunName"`
	Name                    string                      `json:"name,omitempty"`
	Phase                   string                      `json:"phase"`
	Summary                 GraphRunSummaryResponse     `json:"summary"`
	NodeStatuses            []NodeStatusResponse        `json:"nodeStatuses,omitempty"`
	ResolvedLevels          [][]string                  `json:"resolvedLevels"`
	StartTime               *metav1.Time                `json:"startTime,omitempty"`
	CompletionTime          *metav1.Time                `json:"completionTime,omitempty"`
	OwnerUserID             string                      `json:"ownerUserId,omitempty"`
	CreationTimestamp       string                      `json:"creationTimestamp,omitempty"`
	ResiliencyScores        []GraphClusterScoreResponse `json:"resiliencyScores,omitempty"`
	ResiliencyScoreEnabled  bool                        `json:"resiliencyScoreEnabled,omitempty"`
	ResiliencyScoreBaseline *float64                    `json:"resiliencyScoreBaseline,omitempty"`
}

// NodeStatusResponse represents a node in the graph run
type NodeStatusResponse struct {
	NodeID             string                           `json:"nodeId"`
	NodeName           string                           `json:"nodeName"`
	Phase              string                           `json:"phase"`
	ScenarioRunRef     string                           `json:"scenarioRunRef,omitempty"`
	StartTime          *metav1.Time                     `json:"startTime,omitempty"`
	CompletionTime     *metav1.Time                     `json:"completionTime,omitempty"`
	DependsOn          []string                         `json:"dependsOn,omitempty"`
	Message            string                           `json:"message,omitempty"`
	ResiliencyScores   []ClusterResiliencyScoreResponse `json:"resiliencyScores,omitempty"`
	ResiliencyScoreAvg *float64                         `json:"resiliencyScoreAvg,omitempty"`
}

// ClusterResiliencyScoreResponse represents the resiliency score for a specific cluster
type ClusterResiliencyScoreResponse struct {
	ClusterName string  `json:"clusterName"`
	Score       float64 `json:"score"`
	Status      string  `json:"status"`
	Message     string  `json:"message,omitempty"`
}

// GraphClusterScoreResponse represents the aggregated resiliency score for a cluster in a graph run
type GraphClusterScoreResponse struct {
	ProviderName      string             `json:"providerName,omitempty"`
	ClusterName       string             `json:"clusterName"`
	Calculated        float64            `json:"calculated"`
	Baseline          *float64           `json:"baseline,omitempty"`
	Status            string             `json:"status"`
	Message           string             `json:"message,omitempty"`
	NodeContributions map[string]float64 `json:"nodeContributions,omitempty"`
}

// GraphRunSummaryResponse - copy
type GraphRunSummaryResponse struct {
	TotalNodes     int `json:"totalNodes"`
	CompletedNodes int `json:"completedNodes"`
	RunningNodes   int `json:"runningNodes"`
	FailedNodes    int `json:"failedNodes"`
	PendingNodes   int `json:"pendingNodes"`
}

// ClusterJobResponse is the sanitized WebSocket response for a cluster job.
// Mirrors internal/api.ClusterJobStatusResponse — omits ClusterAPIURL for security.
type ClusterJobResponse struct {
	ProviderName    string                               `json:"providerName"`
	ClusterName     string                               `json:"clusterName"`
	JobID           string                               `json:"jobId"`
	PodName         string                               `json:"podName,omitempty"`
	ScenarioImage   string                               `json:"scenarioImage,omitempty"`
	AttemptHistory  []krknv1alpha1.ScenarioAttemptStatus `json:"attemptHistory,omitempty"`
	Phase           string                               `json:"phase"`
	StartTime       *time.Time                           `json:"startTime,omitempty"`
	CompletionTime  *time.Time                           `json:"completionTime,omitempty"`
	Message         string                               `json:"message,omitempty"`
	RetryCount      int                                  `json:"retryCount,omitempty"`
	MaxRetries      int                                  `json:"maxRetries,omitempty"`
	CancelRequested bool                                 `json:"cancelRequested,omitempty"`
	FailureReason   string                               `json:"failureReason,omitempty"`
}

// WSJobStatsSummary contains aggregate job statistics for WebSocket responses.
// Duplicated from internal/api to avoid import cycles.
type WSJobStatsSummary struct {
	TotalJobs     int `json:"totalJobs"`
	SucceededJobs int `json:"succeededJobs"`
	FailedJobs    int `json:"failedJobs"`
}

// WSPaginationMeta contains pagination metadata for paginated WebSocket responses.
// Duplicated from internal/api to avoid import cycles.
type WSPaginationMeta struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

// ServerMessage is sent from server to client
type ServerMessage struct {
	Resource       string             `json:"resource"`                 // "run", "graphrun", "dashboard", "jobs"
	ID             string             `json:"id,omitempty"`             // resource ID (empty for dashboard/jobs)
	SubscriptionID string             `json:"subscriptionId,omitempty"` // request correlation for jobs snapshots
	Event          string             `json:"event"`                    // "updated", "deleted", "snapshot"
	Data           interface{}        `json:"data"`                     // payload
	Pagination     *WSPaginationMeta  `json:"pagination,omitempty"`     // pagination metadata (for "jobs" resource)
	Stats          *WSJobStatsSummary `json:"stats,omitempty"`          // aggregate job stats (for "jobs" resource)
}

// ClientMessage is sent from client to server
type ClientMessage struct {
	Action         string                   `json:"action"`                   // "subscribe", "unsubscribe"
	Resource       string                   `json:"resource"`                 // "run", "graphrun", "dashboard", "jobs"
	IDs            []string                 `json:"ids,omitempty"`            // specific resource IDs (empty = wildcard)
	Page           *int                     `json:"page,omitempty"`           // page number for paginated subscriptions (1-based)
	Limit          *int                     `json:"limit,omitempty"`          // items per page for paginated subscriptions
	Categories     []string                 `json:"categories,omitempty"`     // any matching category for jobs subscriptions
	GroupRollbacks bool                     `json:"groupRollbacks,omitempty"` // nest rollback runs under their visible source run
	Filters        *JobsSubscriptionFilters `json:"filters,omitempty"`        // owner, creation time, and run-name filters for jobs
	SortBy         string                   `json:"sortBy,omitempty"`         // jobs sort field: createdAt, status, name, or owner
	SortOrder      string                   `json:"sortOrder,omitempty"`      // jobs sort direction: asc or desc
	SubscriptionID string                   `json:"subscriptionId,omitempty"` // request correlation for jobs snapshots
}

// JobsSubscriptionFilters narrows the full jobs list before sorting and pagination.
type JobsSubscriptionFilters struct {
	Owner         string `json:"owner,omitempty"`
	CreatedAtFrom string `json:"createdAtFrom,omitempty"`
	CreatedAtTo   string `json:"createdAtTo,omitempty"`
	RunName       string `json:"runName,omitempty"`
}

// ErrorMessage is sent when an error occurs
type ErrorMessage struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}
