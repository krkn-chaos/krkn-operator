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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// TestReconcile_FinalizesResiliencyScoreOnScenarioFailure verifies that a
// failed scenario node resolves the pending scores whether or not the failure
// takes the fail-fast path, since terminal runs are never reconciled again.
func TestReconcile_FinalizesResiliencyScoreOnScenarioFailure(t *testing.T) {
	failingNode := krknv1alpha1.GraphScenarioNode{Scenario: publicScenarioReference("failing")}
	dependentNode := krknv1alpha1.GraphScenarioNode{
		Scenario:  publicScenarioReference("dependent"),
		DependsOn: dependsOnNode("failing"),
	}

	tests := []struct {
		name         string
		graph        map[string]krknv1alpha1.GraphScenarioNode
		levels       [][]string
		nodeStatuses []krknv1alpha1.NodeStatus
	}{
		{
			name:         "failed node is the last level",
			graph:        map[string]krknv1alpha1.GraphScenarioNode{"failing": failingNode},
			levels:       [][]string{{"failing"}},
			nodeStatuses: []krknv1alpha1.NodeStatus{{NodeID: "failing", Phase: "Running"}},
		},
		{
			name: "failed node has dependents (fail-fast)",
			graph: map[string]krknv1alpha1.GraphScenarioNode{
				"failing":   failingNode,
				"dependent": dependentNode,
			},
			levels: [][]string{{"failing"}, {"dependent"}},
			nodeStatuses: []krknv1alpha1.NodeStatus{
				{NodeID: "failing", Phase: "Running"},
				{NodeID: "dependent", Phase: "Pending"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			scheme := runtime.NewScheme()
			require.NoError(t, krknv1alpha1.AddToScheme(scheme))
			require.NoError(t, corev1.AddToScheme(scheme))

			graphRun := &krknv1alpha1.KrknGraphRun{
				ObjectMeta: metav1.ObjectMeta{
					Name:       "graphrun",
					Namespace:  "default",
					Finalizers: []string{FinalizerName},
				},
				Spec: krknv1alpha1.KrknGraphRunSpec{
					Graph:                  tt.graph,
					TargetClusters:         map[string][]string{"local": {"cluster1"}},
					ResiliencyScoreEnabled: true,
				},
				Status: krknv1alpha1.KrknGraphRunStatus{
					Phase:            "Running",
					ResolvedLevels:   tt.levels,
					NodeStatuses:     tt.nodeStatuses,
					ResiliencyScores: sentinelResiliencyScores(nil),
				},
			}
			failedRun := &krknv1alpha1.KrknScenarioRun{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "graphrun-failing",
					Namespace: "default",
					Labels: map[string]string{
						GraphRunLabelKey:  "graphrun",
						GraphNodeLabelKey: "failing",
					},
				},
				Status: krknv1alpha1.KrknScenarioRunStatus{Phase: "Failed"},
			}
			fakeClient := fakeclient.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(graphRun, failedRun).
				WithStatusSubresource(graphRun, failedRun).
				Build()
			reconciler := &KrknGraphRunReconciler{
				Client:    fakeClient,
				Scheme:    scheme,
				Clientset: fake.NewSimpleClientset(),
				Namespace: "default",
			}

			key := client.ObjectKeyFromObject(graphRun)
			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
			require.NoError(t, err)

			var persisted krknv1alpha1.KrknGraphRun
			require.NoError(t, fakeClient.Get(ctx, key, &persisted))
			assert.Equal(t, "Failed", persisted.Status.Phase)
			require.Len(t, persisted.Status.ResiliencyScores, 1)
			assert.Equal(t, 0.0, persisted.Status.ResiliencyScores[0].Calculated)
			assert.Equal(t, "error", persisted.Status.ResiliencyScores[0].Status)
		})
	}
}
