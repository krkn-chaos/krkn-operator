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

package controller

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	krknctlconfig "github.com/krkn-chaos/krknctl/pkg/config"
	krknctlmodels "github.com/krkn-chaos/krknctl/pkg/provider/models"
	"github.com/krkn-chaos/krknctl/pkg/verify"
)

// dependsOnNode builds the *string DependsOn field the CRD uses for graph
// dependencies.
func dependsOnNode(id string) *string { return &id }

// sentinelResiliencyScores mirrors the sentinel entries initializeStatus
// creates for every target cluster when resiliency scoring is enabled.
func sentinelResiliencyScores(baseline *float64) []krknv1alpha1.GraphClusterScore {
	return []krknv1alpha1.GraphClusterScore{
		{
			ProviderName: "local",
			ClusterName:  "cluster1",
			Calculated:   -1,
			Baseline:     baseline,
			Status:       "calculating",
			Message:      "Score calculation in progress",
		},
	}
}

// TestCalculateResiliencyScore_TriggerOnlyGraphIsNotApplicable verifies that a
// graph containing only trigger nodes is marked as not applicable instead of
// failing score calculation with a missing-report error (which would flip the
// pending sentinel scores to 0 with status "error").
func TestCalculateResiliencyScore_TriggerOnlyGraphIsNotApplicable(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	baseline := 8.0
	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "trigger-only-graphrun",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"wait-for-trigger": {
					NodeType:  krknv1alpha1.GraphNodeTypeTrigger,
					Scenario:  publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
					DependsOn: nil,
				},
			},
			TargetRequestID:         "test-target",
			TargetClusters:          map[string][]string{"local": {"cluster1"}},
			ResiliencyScoreEnabled:  true,
			ResiliencyScoreBaseline: &baseline,
		},
		Status: krknv1alpha1.KrknGraphRunStatus{
			Phase: "Completed",
			NodeStatuses: []krknv1alpha1.NodeStatus{
				{
					NodeID:   "wait-for-trigger",
					NodeName: krknv1alpha1.GraphNodeTypeTrigger,
					Phase:    "Completed",
				},
			},
			ResiliencyScores: sentinelResiliencyScores(&baseline),
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(graphRun).
		WithStatusSubresource(graphRun).
		Build()

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeClient,
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(),
		Namespace: "default",
	}

	err := reconciler.calculateResiliencyScore(ctx, graphRun, map[string]*krknv1alpha1.KrknScenarioRun{})
	assert.NoError(t, err, "trigger-only graphs must not fail score calculation")

	assert.Len(t, graphRun.Status.ResiliencyScores, 1)
	score := graphRun.Status.ResiliencyScores[0]
	assert.Equal(t, 0.0, score.Calculated)
	assert.Equal(t, "not-applicable", score.Status)
	assert.Equal(t, graphNodesNotApplicableMessage, score.Message)
	assert.Equal(t, "local", score.ProviderName)
	assert.Equal(t, "cluster1", score.ClusterName)
	assert.False(t, reconciler.hasOnlySentinelScores(graphRun.Status.ResiliencyScores),
		"not-applicable scores must not be treated as pending sentinels")
}

// TestCalculateResiliencyScore_TriggerOnlyGraphWithoutSentinels verifies that
// trigger-only graph runs predating sentinel score initialization still get
// not-applicable entries populated from the target clusters.
func TestCalculateResiliencyScore_TriggerOnlyGraphWithoutSentinels(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	baseline := 9.0
	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "legacy-trigger-only-graphrun",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"wait-for-trigger": {
					NodeType: krknv1alpha1.GraphNodeTypeTrigger,
					Scenario: publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
				},
			},
			TargetRequestID:         "test-target",
			TargetClusters:          map[string][]string{"local": {"cluster1", "cluster2"}},
			ResiliencyScoreEnabled:  true,
			ResiliencyScoreBaseline: &baseline,
		},
		Status: krknv1alpha1.KrknGraphRunStatus{
			Phase: "Completed",
			NodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "wait-for-trigger", Phase: "Completed"},
			},
			ResiliencyScores: nil,
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(graphRun).
		WithStatusSubresource(graphRun).
		Build()

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeClient,
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(),
		Namespace: "default",
	}

	err := reconciler.calculateResiliencyScore(ctx, graphRun, map[string]*krknv1alpha1.KrknScenarioRun{})
	assert.NoError(t, err)

	assert.Len(t, graphRun.Status.ResiliencyScores, 2)
	for _, score := range graphRun.Status.ResiliencyScores {
		assert.Equal(t, "not-applicable", score.Status)
		assert.Equal(t, 0.0, score.Calculated)
	}
	assert.ElementsMatch(t,
		[]string{"cluster1", "cluster2"},
		[]string{graphRun.Status.ResiliencyScores[0].ClusterName, graphRun.Status.ResiliencyScores[1].ClusterName},
	)
}

// TestCalculateResiliencyScore_MixedGraphKeepsMissingReportError verifies the
// missing-report error is preserved when the graph contains a scenario node:
// trigger nodes are skipped, but the scenario node is still expected to have
// produced resiliency reports.
func TestCalculateResiliencyScore_MixedGraphKeepsMissingReportError(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	baseline := 8.0
	scenarioRun := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-scenario-run-node-1",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			TargetRequestID: "test-target",
			TargetClusters:  map[string][]string{"local": {"cluster1"}},
			ScenarioName:    "test-scenario",
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase: "Succeeded",
			ClusterJobs: []krknv1alpha1.ClusterJobStatus{
				{
					ProviderName: "local",
					ClusterName:  "cluster1",
					PodName:      "test-pod-1",
					Phase:        "Succeeded",
				},
			},
		},
	}
	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mixed-graphrun",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"node-1": {
					Scenario: publicScenarioReference("test-scenario"),
				},
				"wait-for-trigger": {
					NodeType: krknv1alpha1.GraphNodeTypeTrigger,
					Scenario: publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
				},
			},
			TargetRequestID:         "test-target",
			TargetClusters:          map[string][]string{"local": {"cluster1"}},
			ResiliencyScoreEnabled:  true,
			ResiliencyScoreBaseline: &baseline,
		},
		Status: krknv1alpha1.KrknGraphRunStatus{
			Phase: "Completed",
			NodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "node-1", Phase: "Completed", ScenarioRunRef: "test-scenario-run-node-1"},
				{NodeID: "wait-for-trigger", Phase: "Completed"},
			},
			ResiliencyScores: sentinelResiliencyScores(&baseline),
		},
	}

	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(graphRun, scenarioRun).
		WithStatusSubresource(graphRun, scenarioRun).
		Build()

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeClient,
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(), // no pod logs available
		Namespace: "default",
	}

	err := reconciler.calculateResiliencyScore(ctx, graphRun, map[string]*krknv1alpha1.KrknScenarioRun{
		"node-1": scenarioRun,
	})

	// The scenario node was expected to produce reports; the trigger node alone
	// must not downgrade this to not-applicable.
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no resiliency reports found")
}

// TestCreateScenarioRun_InvalidSignatureMarksNodeFailed verifies that when a
// node's scenario run cannot be created because the image signature does not
// verify, the node itself is marked Failed with the reason instead of staying
// Pending while the whole graph run fails.
func TestCreateScenarioRun_InvalidSignatureMarksNodeFailed(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "unsigned-image-graphrun",
			Namespace: "default",
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"node-1": {
					Scenario: publicScenarioReference("test-scenario"),
				},
			},
			TargetRequestID: "test-target",
			TargetClusters:  map[string][]string{"local": {"cluster1"}},
		},
		Status: krknv1alpha1.KrknGraphRunStatus{
			Phase: "Running",
			NodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "node-1", Phase: "Pending"},
			},
		},
	}

	// No signature-verification ConfigMap: verification is enabled by default.
	fakeClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(graphRun).
		WithStatusSubresource(graphRun).
		Build()

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeClient,
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(),
		Namespace: "default",
		imageResolver: func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2) (string, error) {
			return "quay.io/krkn-chaos/krkn-hub-multiarch:test-scenario@sha256:abc123", nil
		},
		signatureVerifier: func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2, string) (verify.SignatureStatus, error) {
			return verify.SignatureUnsigned, nil
		},
	}

	_, err := reconciler.createScenarioRun(ctx, graphRun, "node-1")

	var invalidSignatureErr *InvalidImageSignatureError
	if !errors.As(err, &invalidSignatureErr) {
		t.Fatalf("expected InvalidImageSignatureError, got %v", err)
	}

	nodeStatus := reconciler.findNodeStatus(graphRun, "node-1")
	if nodeStatus == nil {
		t.Fatal("node status not found")
	}
	if nodeStatus.Phase != "Failed" {
		t.Errorf("expected node phase Failed, got %q", nodeStatus.Phase)
	}
	if nodeStatus.Message == "" {
		t.Error("expected node failure message to explain the invalid signature")
	}
	if !strings.Contains(nodeStatus.Message, "does not have a valid signature") {
		t.Errorf("node message does not mention the signature failure: %q", nodeStatus.Message)
	}
}

// TestFinalizeResiliencyScore_FailedTriggerGraph verifies that a failed graph
// whose scenario nodes never ran still resolves the sentinel "calculating"
// scores once the run is terminal. Regression: fail-fast persists the status
// before the resiliency block ran, so the scores stayed at calculated == -1
// and the console displayed "Calculating..." forever.
func TestFinalizeResiliencyScore_FailedTriggerGraph(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	baseline := 8.0
	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{Name: "failed-trigger-graphrun", Namespace: "default"},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"wait-for-trigger": {
					NodeType: krknv1alpha1.GraphNodeTypeTrigger,
					Scenario: publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
				},
				"node-1": {
					Scenario:  publicScenarioReference("pod-scenarios"),
					DependsOn: dependsOnNode("wait-for-trigger"),
				},
			},
			TargetRequestID:         "test-target",
			TargetClusters:          map[string][]string{"local": {"cluster1"}},
			ResiliencyScoreEnabled:  true,
			ResiliencyScoreBaseline: &baseline,
		},
		Status: krknv1alpha1.KrknGraphRunStatus{
			Phase: "Failed",
			NodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "wait-for-trigger", Phase: "Failed"},
				{NodeID: "node-1", Phase: "Blocked"},
			},
			ResiliencyScores: sentinelResiliencyScores(&baseline),
		},
	}

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeclient.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(graphRun).WithStatusSubresource(graphRun).Build(),
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(),
		Namespace: "default",
	}

	changed := reconciler.finalizeResiliencyScore(ctx, graphRun, map[string]*krknv1alpha1.KrknScenarioRun{})

	assert.True(t, changed, "terminal runs with sentinel scores must be finalized")
	assert.Len(t, graphRun.Status.ResiliencyScores, 1)
	score := graphRun.Status.ResiliencyScores[0]
	assert.Equal(t, 0.0, score.Calculated, "sentinel score must resolve to a zero score")
	assert.Equal(t, "fail", score.Status, "a configured baseline turns the zero score into a failure")
	assert.Contains(t, score.Message, "Resiliency score is 0")
}

// TestFinalizeResiliencyScore_TriggerOnlyFailureIsNotApplicable verifies a
// failed trigger-only graph is marked not applicable instead of error.
func TestFinalizeResiliencyScore_TriggerOnlyFailureIsNotApplicable(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{Name: "failed-trigger-only-graphrun", Namespace: "default"},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"wait-for-trigger": {
					NodeType: krknv1alpha1.GraphNodeTypeTrigger,
					Scenario: publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
				},
			},
			TargetRequestID:        "test-target",
			TargetClusters:         map[string][]string{"local": {"cluster1"}},
			ResiliencyScoreEnabled: true,
		},
		Status: krknv1alpha1.KrknGraphRunStatus{
			Phase: "Failed",
			NodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "wait-for-trigger", Phase: "Failed"},
			},
			ResiliencyScores: sentinelResiliencyScores(nil),
		},
	}

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeclient.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(graphRun).WithStatusSubresource(graphRun).Build(),
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(),
		Namespace: "default",
	}

	changed := reconciler.finalizeResiliencyScore(ctx, graphRun, map[string]*krknv1alpha1.KrknScenarioRun{})

	assert.True(t, changed)
	assert.Equal(t, "not-applicable", graphRun.Status.ResiliencyScores[0].Status)
	assert.Equal(t, graphNodesNotApplicableMessage, graphRun.Status.ResiliencyScores[0].Message)
}

// TestFinalizeResiliencyScore_LeavesNonTerminalAndFinalizedRunsAlone pins the
// idempotence of the hook: running graphs keep their sentinels, and scores that
// already have a real value are never recalculated.
func TestFinalizeResiliencyScore_LeavesNonTerminalAndFinalizedRunsAlone(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	tests := []struct {
		name   string
		phase  string
		scores []krknv1alpha1.GraphClusterScore
	}{
		{name: "running graph keeps sentinels", phase: "Running", scores: sentinelResiliencyScores(nil)},
		{
			name:  "finalized scores are not recalculated",
			phase: "Failed",
			scores: []krknv1alpha1.GraphClusterScore{{
				ProviderName: "local", ClusterName: "cluster1", Calculated: 0, Status: "error",
			}},
		},
		{
			name:  "resiliency disabled",
			phase: "Failed",
			scores: sentinelResiliencyScores(nil),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enabled := tt.name != "resiliency disabled"
			graphRun := &krknv1alpha1.KrknGraphRun{
				ObjectMeta: metav1.ObjectMeta{Name: "graphrun", Namespace: "default"},
				Spec: krknv1alpha1.KrknGraphRunSpec{
					Graph: map[string]krknv1alpha1.GraphScenarioNode{
						"node-1": {Scenario: publicScenarioReference("pod-scenarios")},
					},
					TargetRequestID:        "test-target",
					TargetClusters:         map[string][]string{"local": {"cluster1"}},
					ResiliencyScoreEnabled: enabled,
				},
				Status: krknv1alpha1.KrknGraphRunStatus{
					Phase:            tt.phase,
					ResiliencyScores: append([]krknv1alpha1.GraphClusterScore(nil), tt.scores...),
				},
			}

			reconciler := &KrknGraphRunReconciler{
				Client:    fakeclient.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(graphRun).WithStatusSubresource(graphRun).Build(),
				Scheme:    scheme,
				Clientset: fake.NewSimpleClientset(),
				Namespace: "default",
			}

			before := append([]krknv1alpha1.GraphClusterScore(nil), graphRun.Status.ResiliencyScores...)
			changed := reconciler.finalizeResiliencyScore(ctx, graphRun, map[string]*krknv1alpha1.KrknScenarioRun{})

			assert.False(t, changed)
			assert.Equal(t, before, graphRun.Status.ResiliencyScores)
		})
	}
}

// TestFinalizeResiliencyScore_NoBaselineUsesNoBaselineStatus verifies a failed
// workflow without a baseline records a zero score as "no-baseline" rather
// than an error.
func TestFinalizeResiliencyScore_NoBaselineUsesNoBaselineStatus(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{Name: "failed-no-baseline-graphrun", Namespace: "default"},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"wait-for-trigger": {
					NodeType: krknv1alpha1.GraphNodeTypeTrigger,
					Scenario: publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
				},
				"node-1": {
					Scenario:  publicScenarioReference("pod-scenarios"),
					DependsOn: dependsOnNode("wait-for-trigger"),
				},
			},
			TargetRequestID:        "test-target",
			TargetClusters:         map[string][]string{"local": {"cluster1"}},
			ResiliencyScoreEnabled: true,
		},
		Status: krknv1alpha1.KrknGraphRunStatus{
			Phase: "Failed",
			NodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "wait-for-trigger", Phase: "Failed"},
				{NodeID: "node-1", Phase: "Blocked"},
			},
			ResiliencyScores: sentinelResiliencyScores(nil),
		},
	}

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeclient.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(graphRun).WithStatusSubresource(graphRun).Build(),
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(),
		Namespace: "default",
	}

	assert.True(t, reconciler.finalizeResiliencyScore(ctx, graphRun, map[string]*krknv1alpha1.KrknScenarioRun{}))
	score := graphRun.Status.ResiliencyScores[0]
	assert.Equal(t, 0.0, score.Calculated)
	assert.Equal(t, "no-baseline", score.Status)
	assert.Contains(t, score.Message, "Resiliency score is 0")
}

// TestFinalizeResiliencyScore_ScenarioFailureKeepsErrorStatus verifies the
// zero-score behavior is scoped to trigger failures: a failed scenario node
// still marks the scores as errors, as before.
func TestFinalizeResiliencyScore_ScenarioFailureKeepsErrorStatus(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	baseline := 8.0
	graphRun := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{Name: "failed-scenario-graphrun", Namespace: "default"},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			Graph: map[string]krknv1alpha1.GraphScenarioNode{
				"node-1": {Scenario: publicScenarioReference("pod-scenarios")},
			},
			TargetRequestID:         "test-target",
			TargetClusters:          map[string][]string{"local": {"cluster1"}},
			ResiliencyScoreEnabled:  true,
			ResiliencyScoreBaseline: &baseline,
		},
		Status: krknv1alpha1.KrknGraphRunStatus{
			Phase: "Failed",
			NodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "node-1", Phase: "Failed"},
			},
			ResiliencyScores: sentinelResiliencyScores(&baseline),
		},
	}

	reconciler := &KrknGraphRunReconciler{
		Client:    fakeclient.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(graphRun).WithStatusSubresource(graphRun).Build(),
		Scheme:    scheme,
		Clientset: fake.NewSimpleClientset(),
		Namespace: "default",
	}

	assert.True(t, reconciler.finalizeResiliencyScore(ctx, graphRun, map[string]*krknv1alpha1.KrknScenarioRun{}))
	score := graphRun.Status.ResiliencyScores[0]
	assert.Equal(t, 0.0, score.Calculated)
	assert.Equal(t, "error", score.Status)
	assert.Contains(t, score.Message, "Failed to calculate resiliency score")
}

// TestBlockNodeIfDependencyFailed covers the dependency-scoped replacement for
// fail-fast: only nodes downstream of a failure are blocked; independent
// branches (including other trigger nodes) keep running.
func TestBlockNodeIfDependencyFailed(t *testing.T) {
	newGraphRun := func(nodeStatuses ...krknv1alpha1.NodeStatus) *krknv1alpha1.KrknGraphRun {
		return &krknv1alpha1.KrknGraphRun{
			Spec: krknv1alpha1.KrknGraphRunSpec{
				Graph: map[string]krknv1alpha1.GraphScenarioNode{
					"failed-trigger": {
						NodeType: krknv1alpha1.GraphNodeTypeTrigger,
						Scenario: publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
					},
					"blocked-trigger": {
						NodeType:  krknv1alpha1.GraphNodeTypeTrigger,
						Scenario:  publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
						DependsOn: dependsOnNode("failed-trigger"),
					},
					"running-trigger": {
						NodeType: krknv1alpha1.GraphNodeTypeTrigger,
						Scenario: publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
					},
					"independent-node": {Scenario: publicScenarioReference("pod-scenarios")},
					"dependent-node": {
						Scenario:  publicScenarioReference("pod-scenarios"),
						DependsOn: dependsOnNode("failed-trigger"),
					},
					"grandchild-node": {
						Scenario:  publicScenarioReference("pod-scenarios"),
						DependsOn: dependsOnNode("blocked-trigger"),
					},
				},
			},
			Status: krknv1alpha1.KrknGraphRunStatus{NodeStatuses: nodeStatuses},
		}
	}

	reconciler := &KrknGraphRunReconciler{}

	tests := []struct {
		name      string
		nodeID    string
		nodes     []krknv1alpha1.NodeStatus
		wantSkip  bool
		wantPhase string
	}{
		{
			name:      "failed dependency blocks the dependent",
			nodeID:    "dependent-node",
			nodes:     []krknv1alpha1.NodeStatus{{NodeID: "failed-trigger", Phase: "Failed"}, {NodeID: "dependent-node", Phase: "Pending"}},
			wantSkip:  true,
			wantPhase: "Blocked",
		},
		{
			name:      "blocked dependency blocks its child",
			nodeID:    "grandchild-node",
			nodes:     []krknv1alpha1.NodeStatus{{NodeID: "blocked-trigger", Phase: "Blocked"}, {NodeID: "grandchild-node", Phase: "Pending"}},
			wantSkip:  true,
			wantPhase: "Blocked",
		},
		{
			name:      "running dependency defers without changing the node",
			nodeID:    "blocked-trigger",
			nodes:     []krknv1alpha1.NodeStatus{{NodeID: "failed-trigger", Phase: "Running"}, {NodeID: "blocked-trigger", Phase: "Pending"}},
			wantSkip:  true,
			wantPhase: "Pending",
		},
		{
			name:      "completed dependency leaves the node runnable",
			nodeID:    "blocked-trigger",
			nodes:     []krknv1alpha1.NodeStatus{{NodeID: "failed-trigger", Phase: "Completed"}, {NodeID: "blocked-trigger", Phase: "Pending"}},
			wantSkip:  false,
			wantPhase: "Pending",
		},
		{
			name:      "independent node is not affected by a sibling failure",
			nodeID:    "independent-node",
			nodes:     []krknv1alpha1.NodeStatus{{NodeID: "failed-trigger", Phase: "Failed"}, {NodeID: "independent-node", Phase: "Pending"}},
			wantSkip:  false,
			wantPhase: "Pending",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			graphRun := newGraphRun(tt.nodes...)
			skip := reconciler.blockNodeIfDependencyFailed(graphRun, tt.nodeID)
			assert.Equal(t, tt.wantSkip, skip)

			status := reconciler.findNodeStatus(graphRun, tt.nodeID)
			if status != nil {
				assert.Equal(t, tt.wantPhase, status.Phase)
			}
		})
	}
}

// TestCalculateGlobalStatus_PartialFailureKeepsRunning pins the phase rules for
// dependency-scoped fails: a failed trigger keeps the run Running while
// independent work executes, while a failed scenario node settles the run
// immediately (the original behavior).
func TestCalculateGlobalStatus_PartialFailureKeepsRunning(t *testing.T) {
	trigger := func() krknv1alpha1.GraphScenarioNode {
		return krknv1alpha1.GraphScenarioNode{
			NodeType: krknv1alpha1.GraphNodeTypeTrigger,
			Scenario: publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
		}
	}
	scenario := func() krknv1alpha1.GraphScenarioNode {
		return krknv1alpha1.GraphScenarioNode{Scenario: publicScenarioReference("pod-scenarios")}
	}

	tests := []struct {
		name   string
		phases []string
		graph  map[string]krknv1alpha1.GraphScenarioNode
		want   string
	}{
		{name: "all pending", phases: []string{"Pending", "Pending"}, graph: map[string]krknv1alpha1.GraphScenarioNode{"node-0": trigger(), "node-1": trigger()}, want: "Pending"},
		{name: "failed trigger with a running sibling", phases: []string{"Failed", "Running"}, graph: map[string]krknv1alpha1.GraphScenarioNode{"node-0": trigger(), "node-1": trigger()}, want: "Running"},
		{name: "failed trigger with pending independent work", phases: []string{"Failed", "Pending"}, graph: map[string]krknv1alpha1.GraphScenarioNode{"node-0": trigger(), "node-1": trigger()}, want: "Running"},
		{name: "failed trigger with completion settles", phases: []string{"Failed", "Completed"}, graph: map[string]krknv1alpha1.GraphScenarioNode{"node-0": trigger(), "node-1": trigger()}, want: "PartiallyFailed"},
		{name: "failed trigger with all blocked settles", phases: []string{"Failed", "Blocked"}, graph: map[string]krknv1alpha1.GraphScenarioNode{"node-0": trigger(), "node-1": trigger()}, want: "Failed"},
		{name: "all completed", phases: []string{"Completed", "Completed"}, graph: map[string]krknv1alpha1.GraphScenarioNode{"node-0": trigger(), "node-1": trigger()}, want: "Completed"},
		{
			name:   "failed scenario settles even with a running sibling",
			phases: []string{"Failed", "Running"},
			graph:  map[string]krknv1alpha1.GraphScenarioNode{"node-0": scenario(), "node-1": trigger()},
			want:   "Failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nodes := make([]krknv1alpha1.NodeStatus, 0, len(tt.phases))
			for i, phase := range tt.phases {
				nodes = append(nodes, krknv1alpha1.NodeStatus{NodeID: fmt.Sprintf("node-%d", i), Phase: phase})
			}
			graphRun := &krknv1alpha1.KrknGraphRun{
				Spec:   krknv1alpha1.KrknGraphRunSpec{Graph: tt.graph},
				Status: krknv1alpha1.KrknGraphRunStatus{NodeStatuses: nodes},
			}

			(&KrknGraphRunReconciler{}).calculateGlobalStatus(graphRun)

			assert.Equal(t, tt.want, graphRun.Status.Phase)
			// Blocked nodes remain part of the pending bucket for consumers.
			assert.Equal(t, graphRun.Status.Summary.TotalNodes,
				graphRun.Status.Summary.CompletedNodes+graphRun.Status.Summary.RunningNodes+
					graphRun.Status.Summary.FailedNodes+graphRun.Status.Summary.PendingNodes)
		})
	}
}

// TestHasScorableNodes covers the scorable-node detection used to decide
// whether resiliency scoring applies to a graph.
func TestHasScorableNodes(t *testing.T) {
	triggerNode := krknv1alpha1.GraphScenarioNode{
		NodeType: krknv1alpha1.GraphNodeTypeTrigger,
		Scenario: publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
	}
	scenarioNode := krknv1alpha1.GraphScenarioNode{
		Scenario: publicScenarioReference("pod-scenarios"),
	}

	tests := []struct {
		name  string
		graph map[string]krknv1alpha1.GraphScenarioNode
		want  bool
	}{
		{
			name:  "scenario nodes are scorable",
			graph: map[string]krknv1alpha1.GraphScenarioNode{"node-1": scenarioNode},
			want:  true,
		},
		{
			name:  "trigger nodes alone are not scorable",
			graph: map[string]krknv1alpha1.GraphScenarioNode{"wait-1": triggerNode, "wait-2": triggerNode},
			want:  false,
		},
		{
			name: "mixed graphs are scorable",
			graph: map[string]krknv1alpha1.GraphScenarioNode{
				"wait-1": triggerNode,
				"node-1": scenarioNode,
			},
			want: true,
		},
		{
			name: "metadata-only nodes are ignored",
			graph: map[string]krknv1alpha1.GraphScenarioNode{
				"_entry": {Comment: "metadata"},
				"wait-1": triggerNode,
			},
			want: false,
		},
		{
			name:  "legacy nodes without nodeType are scorable",
			graph: map[string]krknv1alpha1.GraphScenarioNode{"node-1": {Name: "pod-scenarios"}},
			want:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			graphRun := &krknv1alpha1.KrknGraphRun{Spec: krknv1alpha1.KrknGraphRunSpec{Graph: tt.graph}}
			assert.Equal(t, tt.want, hasScorableNodes(graphRun))
		})
	}
}
