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
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

var targetRequestGR = schema.GroupResource{Group: "krkn.krkn-chaos.dev", Resource: "krkntargetrequests"}

func discoverClusters(t *testing.T, h *Handler, token, body string) (*httptest.ResponseRecorder, AgentListClustersResponse) {
	t.Helper()
	w := httptest.NewRecorder()
	h.AgentListClusters(w, agentDiscoveryPost(AgentClustersDiscoverPath, token, body))
	var resp AgentListClustersResponse
	if w.Code == 200 {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	}
	return w, resp
}

func shortPoll(t *testing.T) {
	t.Helper()
	old := mcpTargetPollTimeout
	mcpTargetPollTimeout = 50 * time.Millisecond
	t.Cleanup(func() { mcpTargetPollTimeout = old })
}

// A reuse candidate that disappears between listing and re-reading (for
// example garbage-collected with the scenario run that owned it) must fall
// through to a fresh request, never a not_found.
func TestAgentListClustersImplicitReuseStaleCandidateCreatesFresh(t *testing.T) {
	shortPoll(t)
	h, c, _ := newMCPRunsTestHandler(t, completedTRForMCPClient("tr-stale", time.Minute))
	token := issueCIBotToken(t, h)
	h.client = interceptor.NewClient(c.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if key.Name == "tr-stale" {
				return apierrors.NewNotFound(targetRequestGR, key.Name)
			}
			return cl.Get(ctx, key, obj, opts...)
		},
	})

	before := countTargetRequests(t, c)
	w, resp := discoverClusters(t, h, token, "{}")

	require.Equal(t, 200, w.Code, w.Body.String())
	assert.NotEqual(t, "tr-stale", resp.TargetRequestID)
	assert.NotEmpty(t, resp.TargetRequestID)
	assert.Equal(t, before+1, countTargetRequests(t, c), "a fresh request must be created")
}

// A terminating candidate is never reused.
func TestAgentListClustersImplicitReuseSkipsTerminatingCandidate(t *testing.T) {
	shortPoll(t)
	tr := completedTRForMCPClient("tr-dying", time.Minute)
	now := metav1.Now()
	tr.DeletionTimestamp = &now
	tr.Finalizers = []string{"test/hold"}
	h, c, _ := newMCPRunsTestHandler(t, tr)
	token := issueCIBotToken(t, h)

	w, resp := discoverClusters(t, h, token, "{}")

	require.Equal(t, 200, w.Code, w.Body.String())
	assert.NotEqual(t, "tr-dying", resp.TargetRequestID)
	assert.Equal(t, 2, countTargetRequests(t, c))
}

// A just-created request that the cached client cannot see yet is Pending,
// not not_found.
func TestAgentListClustersFreshRequestNotYetVisibleIsPending(t *testing.T) {
	shortPoll(t)
	h, c, _ := newMCPRunsTestHandler(t)
	token := issueCIBotToken(t, h)
	h.client = interceptor.NewClient(c.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, isTR := obj.(*krknv1alpha1.KrknTargetRequest); isTR {
				return apierrors.NewNotFound(targetRequestGR, key.Name)
			}
			return cl.Get(ctx, key, obj, opts...)
		},
	})

	w, resp := discoverClusters(t, h, token, "{}")

	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Equal(t, "Pending", resp.Status)
	assert.NotEmpty(t, resp.TargetRequestID)
}

func TestAgentListClustersExplicitUnknownIDStaysNotFound(t *testing.T) {
	h, _, _ := newMCPRunsTestHandler(t)
	token := issueCIBotToken(t, h)

	w, _ := discoverClusters(t, h, token, `{"targetRequestId":"tr-ghost"}`)

	assert.Equal(t, 404, w.Code)
	assert.Equal(t, AgentHiddenNotFound(), decodeAgentEnvelope(t, w))
}

func TestAgentListClustersValidImplicitReuseStillReuses(t *testing.T) {
	h, c, _ := newMCPRunsTestHandler(t, completedTRForMCPClient("tr-ok", time.Minute))
	token := issueCIBotToken(t, h)

	before := countTargetRequests(t, c)
	w, resp := discoverClusters(t, h, token, "{}")

	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Equal(t, "tr-ok", resp.TargetRequestID)
	assert.Equal(t, "Completed", resp.Status)
	assert.Equal(t, before, countTargetRequests(t, c))
}

// Another caller's completed request is never reused (owner label scoping).
func TestAgentListClustersImplicitNeverReusesOtherCallersRequest(t *testing.T) {
	shortPoll(t)
	other := completedTRForMCPClient("tr-other", time.Minute)
	other.Labels = map[string]string{"krkn.krkn-chaos.dev/owner-user": "mcpclient.someone-else"}
	h, c, _ := newMCPRunsTestHandler(t, other)
	token := issueCIBotToken(t, h)

	w, resp := discoverClusters(t, h, token, "{}")

	require.Equal(t, 200, w.Code, w.Body.String())
	assert.NotEqual(t, "tr-other", resp.TargetRequestID)
	assert.Empty(t, resp.Clusters, "another caller's data must not leak")
	assert.Equal(t, 2, countTargetRequests(t, c))
}
