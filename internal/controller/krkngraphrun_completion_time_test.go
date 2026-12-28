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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// TestCalculateGlobalStatus_CompletionTime verifies that every terminal phase,
// not only Completed, records when the graph run ended.
func TestCalculateGlobalStatus_CompletionTime(t *testing.T) {
	graph := map[string]krknv1alpha1.GraphScenarioNode{
		"scenario-a": {Scenario: publicScenarioReference("scenario-a")},
		"scenario-b": {Scenario: publicScenarioReference("scenario-b")},
		"trigger": {
			NodeType: krknv1alpha1.GraphNodeTypeTrigger,
			Scenario: publicScenarioReference(krknv1alpha1.GraphNodeTypeTrigger),
		},
	}

	tests := []struct {
		name         string
		nodeStatuses []krknv1alpha1.NodeStatus
		wantPhase    string
		wantSet      bool
	}{
		{
			name: "all nodes completed",
			nodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "scenario-a", Phase: "Completed"},
				{NodeID: "scenario-b", Phase: "Completed"},
			},
			wantPhase: "Completed",
			wantSet:   true,
		},
		{
			name: "scenario node failed",
			nodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "scenario-a", Phase: "Failed"},
				{NodeID: "scenario-b", Phase: "Blocked"},
			},
			wantPhase: "Failed",
			wantSet:   true,
		},
		{
			name: "scenario node failed after another completed",
			nodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "scenario-a", Phase: "Completed"},
				{NodeID: "scenario-b", Phase: "Failed"},
			},
			wantPhase: "PartiallyFailed",
			wantSet:   true,
		},
		{
			name: "trigger node failed and its dependents blocked",
			nodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "scenario-a", Phase: "Completed"},
				{NodeID: "trigger", Phase: "Failed"},
				{NodeID: "scenario-b", Phase: "Blocked"},
			},
			wantPhase: "PartiallyFailed",
			wantSet:   true,
		},
		{
			name: "trigger node failed while an independent branch runs",
			nodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "trigger", Phase: "Failed"},
				{NodeID: "scenario-a", Phase: "Running"},
			},
			wantPhase: "Running",
		},
		{
			name: "still running",
			nodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "scenario-a", Phase: "Completed"},
				{NodeID: "scenario-b", Phase: "Running"},
			},
			wantPhase: "Running",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			graphRun := &krknv1alpha1.KrknGraphRun{
				Spec:   krknv1alpha1.KrknGraphRunSpec{Graph: graph},
				Status: krknv1alpha1.KrknGraphRunStatus{NodeStatuses: tt.nodeStatuses},
			}

			(&KrknGraphRunReconciler{}).calculateGlobalStatus(graphRun)

			assert.Equal(t, tt.wantPhase, graphRun.Status.Phase)
			assert.Equal(t, tt.wantSet, graphRun.Status.CompletionTime != nil,
				"unexpected CompletionTime for phase %q: %v", graphRun.Status.Phase, graphRun.Status.CompletionTime)
		})
	}
}

// TestCalculateGlobalStatus_KeepsExistingCompletionTime verifies that
// recalculating a terminal status does not move the recorded end time.
func TestCalculateGlobalStatus_KeepsExistingCompletionTime(t *testing.T) {
	endedAt := metav1.NewTime(time.Now().Add(-time.Hour))
	graphRun := &krknv1alpha1.KrknGraphRun{
		Status: krknv1alpha1.KrknGraphRunStatus{
			CompletionTime: &endedAt,
			NodeStatuses:   []krknv1alpha1.NodeStatus{{NodeID: "scenario-a", Phase: "Failed"}},
		},
	}

	(&KrknGraphRunReconciler{}).calculateGlobalStatus(graphRun)

	assert.Equal(t, "Failed", graphRun.Status.Phase)
	assert.True(t, endedAt.Equal(graphRun.Status.CompletionTime))
}
