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
	"testing"

	krknctlconfig "github.com/krkn-chaos/krknctl/pkg/config"
	krknctlmodels "github.com/krkn-chaos/krknctl/pkg/provider/models"
	"github.com/krkn-chaos/krknctl/pkg/verify"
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

// TestReconcile_FinalizesResiliencyScoreOnReconcileError verifies that a run
// failed by a reconcile error resolves its pending scores to "error", even with
// a baseline configured, since terminal runs are never reconciled again.
func TestReconcile_FinalizesResiliencyScoreOnReconcileError(t *testing.T) {
	resolved := func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2) (string, error) {
		return "quay.io/krkn-chaos/krkn-hub:node-a@sha256:abc123", nil
	}
	unresolved := func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2) (string, error) {
		return "", errors.New("manifest unknown")
	}
	singleNode := map[string]krknv1alpha1.GraphScenarioNode{
		"node-a": {Scenario: publicScenarioReference("node-a")},
	}

	tests := []struct {
		name     string
		graph    map[string]krknv1alpha1.GraphScenarioNode
		levels   [][]string
		resolver func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2) (string, error)
		wantErr  string
	}{
		{
			name: "dependency cycle",
			graph: map[string]krknv1alpha1.GraphScenarioNode{
				"node-a": {Scenario: publicScenarioReference("node-a"), DependsOn: dependsOnNode("node-b")},
				"node-b": {Scenario: publicScenarioReference("node-b"), DependsOn: dependsOnNode("node-a")},
			},
			resolver: resolved,
			wantErr:  "failed to resolve graph",
		},
		{
			name:     "scenario image cannot be resolved",
			graph:    singleNode,
			levels:   [][]string{{"node-a"}},
			resolver: unresolved,
			wantErr:  "failed to resolve scenario image",
		},
		{
			// Not returned as an error: signature failures are not retried.
			name:     "scenario image is unsigned",
			graph:    singleNode,
			levels:   [][]string{{"node-a"}},
			resolver: resolved,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			scheme := runtime.NewScheme()
			require.NoError(t, krknv1alpha1.AddToScheme(scheme))
			require.NoError(t, corev1.AddToScheme(scheme))

			baseline := 8.0
			graphRun := &krknv1alpha1.KrknGraphRun{
				ObjectMeta: metav1.ObjectMeta{
					Name:       "graphrun",
					Namespace:  "default",
					Finalizers: []string{FinalizerName},
				},
				Spec: krknv1alpha1.KrknGraphRunSpec{
					Graph:                   tt.graph,
					TargetClusters:          map[string][]string{"local": {"cluster1"}},
					ResiliencyScoreEnabled:  true,
					ResiliencyScoreBaseline: &baseline,
				},
				Status: krknv1alpha1.KrknGraphRunStatus{
					Phase:            "Pending",
					ResolvedLevels:   tt.levels,
					ResiliencyScores: sentinelResiliencyScores(&baseline),
				},
			}
			for _, level := range tt.levels {
				for _, nodeID := range level {
					graphRun.Status.NodeStatuses = append(graphRun.Status.NodeStatuses,
						krknv1alpha1.NodeStatus{NodeID: nodeID, Phase: "Pending"})
				}
			}
			fakeClient := fakeclient.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(graphRun).
				WithStatusSubresource(graphRun).
				Build()
			reconciler := &KrknGraphRunReconciler{
				Client:        fakeClient,
				Scheme:        scheme,
				Clientset:     fake.NewSimpleClientset(),
				Namespace:     "default",
				imageResolver: tt.resolver,
				signatureVerifier: func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2, string) (verify.SignatureStatus, error) {
					return verify.SignatureUnsigned, nil
				},
			}

			key := client.ObjectKeyFromObject(graphRun)
			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.wantErr)
			}

			var persisted krknv1alpha1.KrknGraphRun
			require.NoError(t, fakeClient.Get(ctx, key, &persisted))
			assert.Equal(t, "Failed", persisted.Status.Phase)
			require.Len(t, persisted.Status.ResiliencyScores, 1)
			assert.Equal(t, 0.0, persisted.Status.ResiliencyScores[0].Calculated)
			assert.Equal(t, "error", persisted.Status.ResiliencyScores[0].Status)
		})
	}
}
