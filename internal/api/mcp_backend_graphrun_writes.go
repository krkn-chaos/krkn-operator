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

// mcpBackend write methods for direct graph-run creation and facade-composed
// graph-run cancellation.
//
// CreateGraphRunDirect dispatches the existing POST /api/v1/graphruns handler
// in-process with mcpClient claims, so the operator authorizes every target
// before creating anything (a mixed-target denial writes nothing) and the
// X-Resiliency-* headers are never exposed.
//
// CancelGraphRun composes graph-run cancellation over the existing per-job
// cancellation (CancelJob -> DELETE /api/v1/scenarios/run/jobs/{jobID}); no
// graph-level cancellation endpoint exists. The per-job cancel permission
// check runs on each job's own cluster, each job cancel is a single explicit
// write with no auto-retry, partial failures return per-job results, and the
// run record remains available after cancellation. Cancellation, deletion and
// rollback stay separate operations.
package api

import (
	"context"
	"errors"
	"net/http"

	"sigs.k8s.io/controller-runtime/pkg/client"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
	"github.com/krkn-chaos/krkn-operator/pkg/groupauth"
)

// CreateGraphRunDirect dispatches POST /api/v1/graphruns as the mcpClient
// to perform a direct graph submission without a saved template. The
// operator authorizes every target before creating anything
// (groupauth.ValidateScenarioRunAccess on ALL target clusters plus per-node
// registry access), so a mixed-target denial creates no KrknGraphRun. The
// X-Resiliency-* headers are never exposed by this path (resiliency scoring
// stays console-only).
func (b *mcpBackend) CreateGraphRunDirect(ctx context.Context, p mcpserver.Principal, req GraphRunCreateRequest) (mcpserver.RunStartedOutput, error) {
	res, err := b.h.dispatchAsMCPClient(ctx, p.MCPClientName, http.MethodPost, GraphRunsPath, nil, req, nil, b.h.CreateGraphRun)
	if err != nil {
		return mcpserver.RunStartedOutput{}, errMCPInternal()
	}
	if err := backendErrorFromWriteDispatch(res); err != nil {
		return mcpserver.RunStartedOutput{}, err
	}
	return graphRunStarted(res)
}

// GraphJobCancelResult is the per-job outcome of the graph-run cancellation
// fan-out.
type GraphJobCancelResult struct {
	// NodeID is the graph node the cancelled job belongs to.
	NodeID string
	// ScenarioRunName is the child scenario run holding the job.
	ScenarioRunName string
	// JobID identifies the cancelled cluster job.
	JobID string
	// ClusterName is the job's target cluster.
	ClusterName string
	// Accepted reports whether the cancellation request was recorded.
	Accepted bool
	// ErrorCode is the mcpserver error code when Accepted is false.
	ErrorCode string
	// Message describes the per-job outcome (client-safe).
	Message string
}

// GraphRunCancelResult is the composed result of cancelling a graph run.
// Cancellation, deletion and rollback stay separate: this only records
// CancelRequested on jobs; it never deletes the run or triggers rollback, and
// the run record remains available after cancellation.
type GraphRunCancelResult struct {
	// GraphRunName is the cancelled graph run.
	GraphRunName string
	// Phase is the graph run's phase at request time.
	Phase string
	// Message summarizes the fan-out.
	Message string
	// Jobs holds one entry per active job cancellation attempt.
	Jobs []GraphJobCancelResult
	// Requested counts active jobs selected for cancellation.
	Requested int
	// Accepted counts jobs whose cancellation was recorded.
	Accepted int
	// Failed counts jobs whose cancellation request failed.
	Failed int
}

// requireGraphCancelPermission verifies the mcpClient holds cancel permission
// on every declared target cluster of the graph run. An unresolvable target
// denies (fail closed).
func (b *mcpBackend) requireGraphCancelPermission(ctx context.Context, gr *krknv1alpha1.KrknGraphRun, perms clusterPerms) error {
	urls, err := b.h.graphTargetURLs(ctx, gr)
	if err != nil {
		return &mcpserver.BackendError{Code: mcpserver.CodeForbidden, Message: "permission denied"}
	}
	for _, clusters := range gr.Spec.TargetClusters {
		for _, name := range clusters {
			if url, ok := urls[name]; !ok || !perms.can(url, groupauth.ActionCancel) {
				return &mcpserver.BackendError{
					Code:    mcpserver.CodeForbidden,
					Message: "cancel permission is required on every target cluster",
				}
			}
		}
	}
	return nil
}

// CancelGraphRun cancels a graph run by fanning out the existing per-job
// cancellation over every ACTIVE child scenario-run job. No
// graph-level cancellation endpoint exists (KrknGraphRun has no cancellation
// field), so the facade composes it:
//
//  1. the graph run must be visible to the mcpClient (graph-run get visibility rules),
//  2. every active child run must be visible,
//  3. cancel permission is prechecked on every active job's cluster BEFORE the
//     first write — a mixed-target denial aborts with forbidden and cancels
//     nothing,
//  4. each job is then cancelled through the existing per-job path
//     (CancelJob → DELETE /api/v1/scenarios/run/jobs/{jobID}), which rechecks
//     visibility, membership and cancel permission on that job's cluster.
//
// Each job cancel is a single explicit write with no auto-retry; a partial
// failure returns per-job results. Jobs that already reached a terminal phase
// are skipped, so repeat cancellation of a finished graph run is a benign
// no-op — but only for callers authorized to cancel it: when no job is
// active, cancel permission on every declared target cluster is still
// required before the no-op is reported.
func (b *mcpBackend) CancelGraphRun(ctx context.Context, p mcpserver.Principal, graphRunName string) (GraphRunCancelResult, error) {
	gr := &krknv1alpha1.KrknGraphRun{}
	if err := b.h.client.Get(ctx, client.ObjectKey{Name: graphRunName, Namespace: b.h.namespace}, gr); err != nil {
		return GraphRunCancelResult{}, errMCPNotFound("graph run %q not found", graphRunName)
	}
	if _, ok := b.graphRunVisible(ctx, p, gr); !ok {
		return GraphRunCancelResult{}, errMCPNotFound("graph run %q not found", graphRunName)
	}

	perms, err := b.h.mcpClientClusterPerms(ctx, p.MCPClientName)
	if err != nil {
		return GraphRunCancelResult{}, errMCPInternal()
	}

	// Precheck phase: collect every active job and verify cancel permission on
	// its cluster before any write. An unresolvable or unauthorized cluster
	// denies the whole request with no mutation.
	type cancelTarget struct {
		nodeID, scenarioRunName, jobID, clusterName string
	}
	targets := make([]cancelTarget, 0)
	for _, node := range gr.Status.NodeStatuses {
		if node.Phase != "Pending" && node.Phase != "Running" {
			continue
		}
		if node.ScenarioRunRef == "" {
			continue
		}
		run, err := b.getVisibleScenarioRun(ctx, p, node.ScenarioRunRef)
		if err != nil {
			return GraphRunCancelResult{}, err
		}
		for _, job := range run.Status.ClusterJobs {
			if job.Phase != "Pending" && job.Phase != "Running" {
				continue
			}
			if job.ClusterAPIURL != "" && !perms.can(job.ClusterAPIURL, groupauth.ActionCancel) {
				return GraphRunCancelResult{}, &mcpserver.BackendError{
					Code:    mcpserver.CodeForbidden,
					Message: "cancel permission is required on every active job's cluster",
				}
			}
			targets = append(targets, cancelTarget{
				nodeID:          node.NodeID,
				scenarioRunName: run.Name,
				jobID:           job.JobID,
				clusterName:     job.ClusterName,
			})
		}
	}

	// Authorization must not depend on run state: with no active job the
	// request would otherwise succeed as a no-op for any caller that merely
	// has view permission. Require cancel on every declared target cluster
	// (the same bar as graph-run deletion) before reporting the no-op.
	if len(targets) == 0 {
		if err := b.requireGraphCancelPermission(ctx, gr, perms); err != nil {
			return GraphRunCancelResult{}, err
		}
	}

	// Fan-out phase: one explicit per-job write each, no auto-retry.
	result := GraphRunCancelResult{
		GraphRunName: gr.Name,
		Phase:        gr.Status.Phase,
		Jobs:         make([]GraphJobCancelResult, 0, len(targets)),
	}
	for _, target := range targets {
		outcome := GraphJobCancelResult{
			NodeID:          target.nodeID,
			ScenarioRunName: target.scenarioRunName,
			JobID:           target.jobID,
			ClusterName:     target.clusterName,
			Accepted:        true,
		}
		result.Requested++
		if _, err := b.CancelJob(ctx, p, mcpserver.CancelJobInput{
			ScenarioRunName: target.scenarioRunName,
			JobID:           target.jobID,
		}); err != nil {
			outcome.Accepted = false
			outcome.Message = "cancellation request failed"
			var be *mcpserver.BackendError
			if errors.As(err, &be) {
				outcome.ErrorCode = string(be.Code)
				if be.Code != mcpserver.CodeInternal {
					// 4xx/409/503 messages are client-safe (fixed format
					// strings over caller input); internal detail never leaks.
					outcome.Message = be.Message
				}
			}
			result.Failed++
		} else {
			result.Accepted++
		}
		result.Jobs = append(result.Jobs, outcome)
	}

	switch {
	case result.Requested == 0:
		result.Message = "no active jobs to cancel"
	case result.Failed > 0:
		result.Message = "cancellation requested with per-job failures"
	default:
		result.Message = "cancellation requested for all active jobs"
	}
	return result, nil
}
