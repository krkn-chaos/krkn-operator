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

package controller

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/log"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krknctl/pkg/resiliency"
)

// calculateResiliencyScore collects logs from all completed scenario runs,
// parses resiliency reports, and calculates the final aggregated score.
//
// This function:
// 1. Iterates through all scenario runs in the graph
// 2. For each completed run, fetches the pod logs
// 3. Parses the KRKN_RESILIENCY_REPORT_JSON marker from logs using krknctl
// 4. Aggregates all reports into a single final score using krknctl
// 5. Compares the calculated score against the baseline
// 6. Populates GraphRun.Status.ResiliencyScores (immutable once set)
func (r *KrknGraphRunReconciler) calculateResiliencyScore(
	ctx context.Context,
	graphRun *krknv1alpha1.KrknGraphRun,
	existingRuns map[string]*krknv1alpha1.KrknScenarioRun,
) error {
	logger := log.FromContext(ctx).WithName("calculate-resiliency-score")

	logger.Info("calculating resiliency score for graph run",
		"graphRun", graphRun.Name,
		"totalNodes", len(graphRun.Status.NodeStatuses))

	// Trigger nodes execute fixed wait/condition workloads and never produce
	// resiliency reports. A graph containing only trigger nodes therefore has
	// nothing to score: mark every target cluster's score as not applicable
	// instead of failing with a missing-report error, which would otherwise
	// flip the pending sentinel scores to 0 with status "error" during
	// terminal reconciliation.
	if !hasScorableNodes(graphRun) {
		markScoresNotApplicable(graphRun)
		logger.Info("graph contains only trigger nodes; resiliency scoring is not applicable",
			"graphRun", graphRun.Name,
			"clusterCount", len(graphRun.Status.ResiliencyScores))
		return nil
	}

	// Collect resiliency reports from all completed scenario runs.
	// clusterNodeScores is built in this single pass to avoid re-reading from
	// ScenarioRun objects after Status().Update() (which overwrites the local
	// object with the server response and may strip unrecognized fields).
	type clusterAggregation struct {
		providerName string
		clusterName  string
		nodeScores   map[string]float64
		nodeWeights  map[string]float64
	}
	foundReports := false
	// Key: "providerName/clusterName" to avoid collisions across providers
	clusterAggs := make(map[string]*clusterAggregation)

	for _, nodeStatus := range graphRun.Status.NodeStatuses {
		if graphRun.Spec.Graph[nodeStatus.NodeID].NodeType == "trigger" {
			continue
		}
		if nodeStatus.Phase != "Completed" {
			logger.V(1).Info("skipping node - not completed",
				"nodeID", nodeStatus.NodeID,
				"phase", nodeStatus.Phase)
			continue
		}

		sanitizedNodeID := sanitizeNodeID(nodeStatus.NodeID)
		scenarioRun, found := existingRuns[sanitizedNodeID]
		if !found {
			logger.Info("scenario run not found for node",
				"nodeID", nodeStatus.NodeID,
				"sanitizedNodeID", sanitizedNodeID)
			continue
		}

		var clusterScores []krknv1alpha1.ClusterResiliencyScore

		for _, jobStatus := range scenarioRun.Status.ClusterJobs {
			if jobStatus.PodName == "" {
				logger.V(1).Info("pod name not set for cluster job",
					"nodeID", nodeStatus.NodeID,
					"clusterName", jobStatus.ClusterName)
				continue
			}

			podLogs, err := r.fetchPodLogs(ctx, scenarioRun.Namespace, jobStatus.PodName)
			if err != nil {
				logger.Error(err, "failed to fetch pod logs",
					"nodeID", nodeStatus.NodeID,
					"podName", jobStatus.PodName,
					"clusterName", jobStatus.ClusterName)
				continue
			}

			report, err := resiliency.ParseResiliencyReport(podLogs)
			if err != nil {
				logger.V(1).Info("no resiliency report found in pod logs",
					"nodeID", nodeStatus.NodeID,
					"podName", jobStatus.PodName,
					"clusterName", jobStatus.ClusterName,
					"error", err.Error())
				continue
			}

			logger.V(1).Info("parsed resiliency report from pod",
				"nodeID", nodeStatus.NodeID,
				"podName", jobStatus.PodName,
				"clusterName", jobStatus.ClusterName,
				"score", report.OverallReport.ResiliencyScore)

			foundReports = true

			clusterScore := krknv1alpha1.ClusterResiliencyScore{
				ClusterName: jobStatus.ClusterName,
				Score:       report.OverallReport.ResiliencyScore,
				Status:      "calculated",
			}
			clusterScores = append(clusterScores, clusterScore)

			// Build aggregation map in-place, keyed by provider/cluster to
			// avoid collisions when different providers share a cluster name
			aggKey := jobStatus.ProviderName + "/" + jobStatus.ClusterName
			agg, exists := clusterAggs[aggKey]
			if !exists {
				agg = &clusterAggregation{
					providerName: jobStatus.ProviderName,
					clusterName:  jobStatus.ClusterName,
					nodeScores:   make(map[string]float64),
					nodeWeights:  make(map[string]float64),
				}
				clusterAggs[aggKey] = agg
			}
			agg.nodeScores[nodeStatus.NodeID] = report.OverallReport.ResiliencyScore
			if weight := graphRun.Spec.Graph[nodeStatus.NodeID].ResiliencyWeight; weight != 0 {
				agg.nodeWeights[nodeStatus.NodeID] = weight
			}
		}

		// Persist per-cluster scores on the ScenarioRun (best-effort)
		if len(clusterScores) > 0 && len(scenarioRun.Status.ResiliencyScores) == 0 {
			scenarioRun.Status.ResiliencyScores = clusterScores
			if err := r.Status().Update(ctx, scenarioRun); err != nil {
				logger.Error(err, "failed to update scenario run with resiliency scores",
					"nodeID", nodeStatus.NodeID,
					"scenarioRun", scenarioRun.Name,
					"clusterCount", len(clusterScores))
			} else {
				logger.Info("updated scenario run with per-cluster resiliency scores",
					"nodeID", nodeStatus.NodeID,
					"scenarioRun", scenarioRun.Name,
					"clusterCount", len(clusterScores))
			}
		}
	}

	if !foundReports {
		return fmt.Errorf("no resiliency reports found in any scenario run logs")
	}

	// Calculate final GraphClusterScores
	var graphClusterScores []krknv1alpha1.GraphClusterScore

	for _, agg := range clusterAggs {
		avgScore, err := weightedScoreAverage(agg.nodeScores, agg.nodeWeights)
		if err != nil {
			return err
		}

		status := "no-baseline"
		var message string

		if graphRun.Spec.ResiliencyScoreBaseline != nil {
			baseline := *graphRun.Spec.ResiliencyScoreBaseline
			if avgScore >= baseline {
				status = "pass"
				message = fmt.Sprintf("Score %.2f meets baseline %.2f", avgScore, baseline)
			} else {
				status = "fail"
				message = fmt.Sprintf("Score %.2f is below baseline %.2f", avgScore, baseline)
			}
		} else {
			message = fmt.Sprintf("Score %.2f calculated (no baseline specified)", avgScore)
		}

		graphClusterScores = append(graphClusterScores, krknv1alpha1.GraphClusterScore{
			ProviderName:      agg.providerName,
			ClusterName:       agg.clusterName,
			Calculated:        avgScore,
			Baseline:          graphRun.Spec.ResiliencyScoreBaseline,
			Status:            status,
			Message:           message,
			NodeContributions: agg.nodeScores,
		})

		logger.Info("calculated cluster resiliency score",
			"graphRun", graphRun.Name,
			"providerName", agg.providerName,
			"clusterName", agg.clusterName,
			"avgScore", avgScore,
			"nodeCount", len(agg.nodeScores),
			"status", status)
	}

	// Ensure every target cluster has a score entry (even if no reports were parsed)
	scoredKeys := make(map[string]bool)
	for _, gs := range graphClusterScores {
		scoredKeys[gs.ProviderName+"/"+gs.ClusterName] = true
	}
	for providerName, clusters := range graphRun.Spec.TargetClusters {
		for _, clusterName := range clusters {
			if !scoredKeys[providerName+"/"+clusterName] {
				graphClusterScores = append(graphClusterScores, krknv1alpha1.GraphClusterScore{
					ProviderName: providerName,
					ClusterName:  clusterName,
					Calculated:   0,
					Baseline:     graphRun.Spec.ResiliencyScoreBaseline,
					Status:       "error",
					Message:      "No resiliency reports found for this cluster",
				})
				logger.Info("no resiliency reports for cluster, adding error entry",
					"graphRun", graphRun.Name,
					"providerName", providerName,
					"clusterName", clusterName)
			}
		}
	}

	// Populate immutable resiliency score results
	graphRun.Status.ResiliencyScores = graphClusterScores

	logger.Info("resiliency scores calculated for all clusters",
		"graphRun", graphRun.Name,
		"clusterCount", len(graphClusterScores))

	return nil
}

// weightedScoreAverage returns the weighted average of node resiliency scores.
// Nodes omitted from weights preserve the default used by legacy graph nodes.
func weightedScoreAverage(scores, weights map[string]float64) (float64, error) {
	var weightedSum, weightTotal float64
	for nodeID, score := range scores {
		weight, ok := weights[nodeID]
		if !ok {
			weight = 1
		} else if weight <= 0 {
			return 0, fmt.Errorf("invalid resiliency weight for node %q: must be greater than zero", nodeID)
		}
		weightedSum += score * weight
		weightTotal += weight
	}
	if weightTotal == 0 {
		return 0, nil
	}
	return weightedSum / weightTotal, nil
}

// graphNodesNotApplicableMessage is set on every cluster score when the graph
// contains no scorable nodes. It is a const so tests can pin the exact text
// the user sees in the console.
const graphNodesNotApplicableMessage = "Resiliency scoring is not applicable: the graph contains only trigger nodes"

// hasScorableNodes reports whether the graph contains at least one node that
// can produce a resiliency report. Trigger utility nodes never emit reports,
// so only scenario nodes count; metadata-only nodes (IDs beginning with "_")
// are skipped to match the node counting used for the run summary.
func hasScorableNodes(graphRun *krknv1alpha1.KrknGraphRun) bool {
	for nodeID, node := range graphRun.Spec.Graph {
		if strings.HasPrefix(nodeID, "_") {
			continue
		}
		if node.NodeType != krknv1alpha1.GraphNodeTypeTrigger {
			return true
		}
	}
	return false
}

// markScoresNotApplicable marks every target cluster's score as not
// applicable. Entries are populated from TargetClusters when none exist yet
// (e.g. runs created before sentinel score initialization was introduced).
func markScoresNotApplicable(graphRun *krknv1alpha1.KrknGraphRun) {
	if len(graphRun.Status.ResiliencyScores) == 0 {
		for providerName, clusters := range graphRun.Spec.TargetClusters {
			for _, clusterName := range clusters {
				graphRun.Status.ResiliencyScores = append(graphRun.Status.ResiliencyScores, krknv1alpha1.GraphClusterScore{
					ProviderName: providerName,
					ClusterName:  clusterName,
					Baseline:     graphRun.Spec.ResiliencyScoreBaseline,
				})
			}
		}
	}
	for i := range graphRun.Status.ResiliencyScores {
		graphRun.Status.ResiliencyScores[i].Calculated = 0
		graphRun.Status.ResiliencyScores[i].Status = "not-applicable"
		graphRun.Status.ResiliencyScores[i].Message = graphNodesNotApplicableMessage
	}
}

// fetchPodLogs fetches logs from a specific pod with exponential backoff retry.
// Returns the full log content as bytes for parsing by krknctl.
//
// Retry strategy:
// - 3 attempts with exponential backoff (1s, 2s, 4s)
// - Total max wait time: ~7 seconds
// - Handles transient API failures (e.g., pod logs not yet available)
func (r *KrknGraphRunReconciler) fetchPodLogs(ctx context.Context, namespace, podName string) ([]byte, error) {
	logger := log.FromContext(ctx).WithName("fetch-pod-logs")

	logger.V(1).Info("fetching logs from pod",
		"pod", podName,
		"namespace", namespace)

	var logBytes []byte

	// Retry with exponential backoff
	retryErr := wait.ExponentialBackoff(wait.Backoff{
		Duration: 1 * time.Second,
		Factor:   2.0,
		Steps:    3,
		Cap:      10 * time.Second,
	}, func() (bool, error) {
		// Get pod logs request
		req := r.Clientset.CoreV1().Pods(namespace).GetLogs(podName, &corev1.PodLogOptions{
			Container: "scenario", // krkn scenario container name
		})

		podLogs, err := req.Stream(ctx)
		if err != nil {
			logger.V(1).Info("pod logs not yet available, will retry",
				"pod", podName,
				"error", err.Error())
			return false, nil // Retry on stream error
		}
		defer podLogs.Close()

		// Read all logs into memory
		logBytes, err = io.ReadAll(podLogs)
		if err != nil {
			// Terminal error on read failure
			return false, fmt.Errorf("failed to read logs: %w", err)
		}

		logger.V(1).Info("successfully fetched pod logs",
			"pod", podName,
			"logSize", len(logBytes))

		return true, nil // Success
	})

	if retryErr != nil {
		return nil, fmt.Errorf("failed to fetch logs for pod %s after retries: %w", podName, retryErr)
	}

	return logBytes, nil
}
