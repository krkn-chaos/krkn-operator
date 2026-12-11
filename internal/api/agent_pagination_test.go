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
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// sameSecondScenarioRuns builds n visible runs sharing one identical timestamp.
func sameSecondScenarioRuns(n int, ts time.Time) []runtime.Object {
	objs := make([]runtime.Object, 0, n)
	for i := 1; i <= n; i++ {
		objs = append(objs, &krknv1alpha1.KrknScenarioRun{
			ObjectMeta: metav1.ObjectMeta{
				Name:              fmt.Sprintf("pg%d", i),
				Namespace:         "default",
				CreationTimestamp: metav1.NewTime(ts),
			},
			Spec: krknv1alpha1.KrknScenarioRunSpec{
				TargetRequestID: "tr1",
				TargetClusters:  map[string][]string{"krkn-operator": {"cluster-a"}},
				OwnerUserID:     "mcpclient:ci-bot",
			},
			Status: krknv1alpha1.KrknScenarioRunStatus{
				Phase: "Running",
				ClusterJobs: []krknv1alpha1.ClusterJobStatus{
					{ProviderName: "krkn-operator", ClusterName: "cluster-a", ClusterAPIURL: urlA, JobID: "j", Phase: "Running"},
				},
			},
		})
	}
	return objs
}

func sameSecondGraphRuns(n int, ts time.Time) []runtime.Object {
	objs := make([]runtime.Object, 0, 2*n)
	for i := 1; i <= n; i++ {
		g := graphFixture(fmt.Sprintf("pg%d", i), map[string][]string{"krkn-operator": {"cluster-a"}})
		g.CreationTimestamp = metav1.NewTime(ts)
		objs = append(objs, g, graphTargetRequest("tr-"+g.Name))
	}
	return objs
}

// listPage returns the run names of one list call.
type listPage func(t *testing.T, body string) []string

func assertStableDisjointPages(t *testing.T, list listPage, want []string) {
	t.Helper()
	full := list(t, `{"limit":100}`)
	require.Equal(t, want, full, "tiebreaker is name descending")
	total := len(want)
	for i := 0; i < 5; i++ {
		assert.Equal(t, full, list(t, `{"limit":100}`), "full list order must be stable across calls")
	}

	var union []string
	for offset := 0; offset < total; offset += 2 {
		page := list(t, fmt.Sprintf(`{"limit":2,"offset":%d}`, offset))
		union = append(union, page...)
	}
	assert.Equal(t, full, union, "consecutive pages must equal the full list with no duplicates or gaps")
}

func TestAgentScenarioRunsListStablePaginationSameTimestamp(t *testing.T) {
	ts := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	h, _, _ := newMCPRunsTestHandler(t, sameSecondScenarioRuns(6, ts)...)
	token := issueCIBotToken(t, h)

	list := func(t *testing.T, body string) []string {
		t.Helper()
		w := httptest.NewRecorder()
		h.AgentListScenarioRuns(w, agentDiscoveryPost(AgentScenarioRunsListPath, token, body))
		require.Equal(t, 200, w.Code, w.Body.String())
		var resp AgentListScenarioRunsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		names := []string{}
		for _, r := range resp.Runs {
			names = append(names, r.Name)
		}
		return names
	}
	assertStableDisjointPages(t, list, []string{"pg6", "pg5", "pg4", "pg3", "pg2", "pg1", "r1"})
}

func TestAgentGraphRunsListStablePaginationSameTimestamp(t *testing.T) {
	ts := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	h := newMCPGraphsTestHandler(t, sameSecondGraphRuns(6, ts)...)
	token := issueCIBotToken(t, h)

	list := func(t *testing.T, body string) []string {
		t.Helper()
		w := httptest.NewRecorder()
		h.AgentListGraphRuns(w, agentDiscoveryPost(AgentGraphRunsListPath, token, body))
		require.Equal(t, 200, w.Code, w.Body.String())
		var resp AgentListGraphRunsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		names := []string{}
		for _, g := range resp.GraphRuns {
			names = append(names, g.Name)
		}
		return names
	}
	assertStableDisjointPages(t, list, []string{"pg6", "pg5", "pg4", "pg3", "pg2", "pg1"})
}

func TestRunOrderBefore(t *testing.T) {
	now := time.Now()
	assert.True(t, runOrderBefore(now.Add(time.Second), "a", now, "z"), "newer first regardless of name")
	assert.True(t, runOrderBefore(now, "b", now, "a"), "equal time: name descending")
	assert.False(t, runOrderBefore(now, "a", now, "a"), "irreflexive")
}
