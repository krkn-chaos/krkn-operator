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
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/internal/api/jobstats"
	kvstore "github.com/krkn-chaos/krkn-operator/pkg/configstore"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

const defaultPageSize = 20

// getDefaultPageSize reads the default page size from the configstore.
func getDefaultPageSize() int {
	if val, ok := kvstore.Get().GetValue("jobs.defaultPageSize"); ok {
		if n, err := strconv.Atoi(val); err == nil && n > 0 {
			return n
		}
	}
	return defaultPageSize
}

// ListJobs handles GET /api/v2/jobs
// Returns a unified, paginated list of standalone ScenarioRuns and GraphRuns sorted by creation time (newest first).
//
// @Summary List all jobs (unified view)
// @Description Returns a merged list of standalone ScenarioRuns and GraphRuns, sorted by creation time descending. Each item includes category names visible to the caller.
// @Tags jobs
// @Produce json
// @Param page query int false "Page number (1-based). Omit for all results."
// @Param limit query int false "Items per page. Defaults to jobs.defaultPageSize from ConfigMap."
// @Param groupRollbacks query bool false "Nest rollback runs under their source run before pagination. Defaults to false."
// @Success 200 {object} UnifiedJobsResponse "Paginated list of jobs"
// @Failure 500 {object} ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /v2/jobs [get]
func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := log.FromContext(ctx).WithName("list-jobs")

	// List ScenarioRuns
	var scenarioRuns krknv1alpha1.KrknScenarioRunList
	if err := h.client.List(ctx, &scenarioRuns, client.InNamespace(h.namespace)); err != nil {
		logger.Error(err, "Failed to list scenario runs")
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to list scenario runs",
		})
		return
	}

	// List GraphRuns
	var graphRuns krknv1alpha1.KrknGraphRunList
	if err := h.client.List(ctx, &graphRuns, client.InNamespace(h.namespace)); err != nil {
		logger.Error(err, "Failed to list graph runs")
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to list graph runs",
		})
		return
	}

	// Apply group permission filters
	filteredScenarioRuns := h.FilterScenarioRunsByGroupPermission(scenarioRuns.Items, ctx)
	filteredGraphRuns := h.FilterGraphRunsByGroupPermission(graphRuns.Items, ctx)

	// Build unified list
	jobs := BuildUnifiedJobList(filteredScenarioRuns, filteredGraphRuns)
	if r.URL.Query().Get("groupRollbacks") == "true" {
		jobs = GroupRollbackJobs(jobs, filteredScenarioRuns)
	}
	if err := h.filterJobCategoriesByVisibility(ctx, jobs); err != nil {
		logger.Error(err, "Failed to determine category visibility for jobs")
		writeJSONError(w, http.StatusInternalServerError, ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to determine category visibility",
		})
		return
	}

	// Compute aggregate stats from the full list before pagination
	stats := ComputeJobStats(jobs)

	// Parse pagination params
	page, limit := ParsePaginationParams(r, getDefaultPageSize())

	var response UnifiedJobsResponse
	if page == 0 {
		// No pagination requested — return all items
		response = UnifiedJobsResponse{
			Jobs: jobs,
			Pagination: PaginationMeta{
				Total: len(jobs),
			},
			Stats: stats,
		}
	} else {
		paginated, meta := PaginateSlice(jobs, page, limit)
		response = UnifiedJobsResponse{
			Jobs:       paginated,
			Pagination: meta,
			Stats:      stats,
		}
	}

	logger.Info("Listed jobs", "total", response.Pagination.Total, "page", response.Pagination.Page, "returned", len(response.Jobs))
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) filterJobCategoriesByVisibility(ctx context.Context, jobs []UnifiedJobItem) error {
	visibleCategories, err := h.VisibleCategoryNames(ctx)
	if err != nil {
		return err
	}

	for i := range jobs {
		visibleNames := jobs[i].Categories[:0]
		for _, name := range jobs[i].Categories {
			if _, ok := visibleCategories[name]; ok {
				visibleNames = append(visibleNames, name)
			}
		}
		if len(visibleNames) == 0 {
			jobs[i].Categories = nil
		} else {
			sort.Strings(visibleNames)
			jobs[i].Categories = visibleNames
		}
	}

	return nil
}

func runCategoryNames(labels map[string]string) []string {
	var names []string
	for key, value := range labels {
		if value != "true" || !strings.HasPrefix(key, krknv1alpha1.CategoryEntityLabelPrefix) {
			continue
		}
		names = append(names, strings.TrimPrefix(key, krknv1alpha1.CategoryEntityLabelPrefix))
	}
	sort.Strings(names)
	return names
}

// ComputeJobStats computes aggregate job statistics from the full unified job list.
func ComputeJobStats(jobs []UnifiedJobItem) JobStatsSummary {
	return jobstats.Compute(jobs)
}

// BuildUnifiedJobList merges standalone ScenarioRuns and GraphRuns into a single
// sorted list of UnifiedJobItems (newest first).
func BuildUnifiedJobList(scenarioRuns []krknv1alpha1.KrknScenarioRun, graphRuns []krknv1alpha1.KrknGraphRun) []UnifiedJobItem {
	jobs := make([]UnifiedJobItem, 0, len(scenarioRuns)+len(graphRuns))

	for i := range scenarioRuns {
		sr := &scenarioRuns[i]
		scenario := scenarioReferenceForResponse(sr.Spec)
		// Skip ScenarioRuns that are part of a GraphRun
		if sr.Labels["krkn.dev/graph-run"] != "" {
			continue
		}

		item := ScenarioRunListItem{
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
			Duration:                sr.Spec.Duration,
			ResiliencyScoreEnabled:  sr.Spec.ResiliencyScoreEnabled,
			ResiliencyScoreBaseline: sr.Spec.ResiliencyScoreBaseline,
			ResiliencyScore:         averageResiliencyScore(sr.Status.ResiliencyScores),
			ResiliencyScores:        convertClusterResiliencyScores(sr.Status.ResiliencyScores),
		}
		jobs = append(jobs, UnifiedJobItem{
			Type:        "scenarioRun",
			Name:        sr.Name,
			CreatedAt:   sr.CreationTimestamp.Time,
			Categories:  runCategoryNames(sr.Labels),
			ScenarioRun: &item,
		})
	}

	for i := range graphRuns {
		gr := &graphRuns[i]
		item := GraphRunListItem{
			Name:              gr.Name,
			Namespace:         gr.Namespace,
			CreationTimestamp: gr.CreationTimestamp.Time,
			Phase:             gr.Status.Phase,
			OwnerUserID:       gr.Spec.OwnerUserID,
			TargetRequestID:   gr.Spec.TargetRequestID,
			Summary: GraphRunSummaryResponse{
				TotalNodes:     gr.Status.Summary.TotalNodes,
				CompletedNodes: gr.Status.Summary.CompletedNodes,
				RunningNodes:   gr.Status.Summary.RunningNodes,
				FailedNodes:    gr.Status.Summary.FailedNodes,
				PendingNodes:   gr.Status.Summary.PendingNodes,
			},
			StartTime:               gr.Status.StartTime,
			CompletionTime:          gr.Status.CompletionTime,
			ResiliencyScoreEnabled:  gr.Spec.ResiliencyScoreEnabled,
			ResiliencyScoreBaseline: gr.Spec.ResiliencyScoreBaseline,
			ResiliencyScores:        convertGraphClusterScores(gr.Status.ResiliencyScores),
		}
		jobs = append(jobs, UnifiedJobItem{
			Type:       "graphRun",
			Name:       gr.Name,
			CreatedAt:  gr.CreationTimestamp.Time,
			Categories: runCategoryNames(gr.Labels),
			GraphRun:   &item,
		})
	}

	// Sort by creation time descending (newest first)
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].CreatedAt.After(jobs[j].CreatedAt)
	})

	return jobs
}

// GroupRollbackJobs attaches visible rollback runs to their visible source run.
// Unmatched, orphaned, and graph-node rollback runs remain top-level history.
// The caller must apply authorization before invoking this function.
func GroupRollbackJobs(jobs []UnifiedJobItem, scenarioRuns []krknv1alpha1.KrknScenarioRun) []UnifiedJobItem {
	jobs = append([]UnifiedJobItem(nil), jobs...)
	byName := make(map[string]*krknv1alpha1.KrknScenarioRun, len(scenarioRuns))
	for i := range scenarioRuns {
		byName[scenarioRuns[i].Name] = &scenarioRuns[i]
	}
	parents := make(map[string]int)
	for i := range jobs {
		if run := byName[jobs[i].Name]; run != nil && run.UID != "" && run.Spec.RollbackSource == nil && run.Labels["krkn.dev/graph-run"] == "" {
			parents[run.Name+"/"+string(run.UID)] = i
		}
	}
	grouped := make([]bool, len(jobs))
	for i := range jobs {
		run := byName[jobs[i].Name]
		if run == nil || run.Spec.RollbackSource == nil || run.Spec.RollbackSource.RunUID == "" {
			continue
		}
		source := run.Spec.RollbackSource
		parentIndex, ok := parents[source.RunName+"/"+source.RunUID]
		if !ok {
			continue
		}
		summary := RollbackRunSummary{
			ScenarioRunName: run.Name,
			SourceJobID:     source.JobID,
			Phase:           run.Status.Phase,
			OwnerUserID:     run.Spec.OwnerUserID,
			CreatedAt:       run.CreationTimestamp.Time,
		}
		summary.Iteration, _ = strconv.Atoi(run.Labels["krkn-rollback-iteration"])
		if len(run.Status.ClusterJobs) > 0 {
			job := run.Status.ClusterJobs[0]
			summary.JobID, summary.PodName, summary.JobPhase = job.JobID, job.PodName, job.Phase
		}
		jobs[parentIndex].RollbackRuns = append(jobs[parentIndex].RollbackRuns, summary)
		grouped[i] = true
	}
	result := make([]UnifiedJobItem, 0, len(jobs))
	for i := range jobs {
		if !grouped[i] {
			result = append(result, jobs[i])
		}
	}
	return result
}

// scenarioRunImage returns the resolved image from the first cluster job that
// has one. The image is stored on each job after server-side resolution.
func scenarioRunImage(jobs []krknv1alpha1.ClusterJobStatus) string {
	for _, job := range jobs {
		if job.ScenarioImage != "" {
			return job.ScenarioImage
		}
	}
	return ""
}
