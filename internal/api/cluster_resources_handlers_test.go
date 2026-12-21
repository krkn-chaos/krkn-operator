/*
Copyright 2026.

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
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/groupauth"
	pb "github.com/krkn-chaos/krkn-operator/proto/dataprovider"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	fakekube "k8s.io/client-go/kubernetes/fake"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type resourceProviderStub struct {
	pb.UnimplementedDataProviderServiceServer
	requests  []*pb.ListClusterObjectsRequest
	responses []*pb.ListClusterObjectsResponse
	err       error
}

func (s *resourceProviderStub) ListClusterObjects(_ context.Context, request *pb.ListClusterObjectsRequest) (*pb.ListClusterObjectsResponse, error) {
	s.requests = append(s.requests, request)
	if s.err != nil {
		return nil, s.err
	}
	if len(s.responses) == 0 {
		return &pb.ListClusterObjectsResponse{}, nil
	}
	response := s.responses[0]
	s.responses = s.responses[1:]
	return response, nil
}

func newClusterResourceTestHandler(t *testing.T, stub *resourceProviderStub) *Handler {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	pb.RegisterDataProviderServiceServer(server, stub)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	handler := newKubeconfigHelperHandler(t, "target-1",
		map[string]map[string]map[string]string{
			"operator-a": {"shared": {"cluster-api": "https://a", "kubeconfig": "kubeconfig-a"}},
			"operator-b": {"shared": {"cluster-api": "https://b", "kubeconfig": "kubeconfig-b"}},
		},
		map[string][]krknv1alpha1.ClusterTarget{
			"operator-a": {{ClusterName: "shared", ClusterAPIURL: "https://a"}},
			"operator-b": {{ClusterName: "shared", ClusterAPIURL: "https://b"}},
		})
	handler.grpcServerAddr = listener.Addr().String()
	return handler
}

func TestGetClusterResourcesReturnsLimitedPodDataFromSelectedProvider(t *testing.T) {
	stub := &resourceProviderStub{responses: []*pb.ListClusterObjectsResponse{{Items: []*pb.ClusterObject{{Name: "web-0", Namespace: "team-a", Labels: map[string]string{"app": "web"}, ContainerNames: []string{"main"}}}}}}
	handler := newClusterResourceTestHandler(t, stub)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/cluster-resources?id=target-1&cluster-name=shared&operator-name=operator-b&resource=pods&namespace=team-a", nil)
	response := httptest.NewRecorder()

	handler.GetClusterResources(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", response.Header().Get("Cache-Control"))
	}
	if len(stub.requests) != 1 || stub.requests[0].KubeconfigBase64 != "kubeconfig-b" || stub.requests[0].Resource != "pods" || stub.requests[0].Namespace != "team-a" {
		t.Fatalf("unexpected provider request: %+v", stub.requests)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	items, ok := body["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items = %#v", body["items"])
	}
	if strings.Contains(response.Body.String(), "hidden") || strings.Contains(response.Body.String(), "private-image") || strings.Contains(response.Body.String(), "worker-0") {
		t.Fatalf("response exposed unrelated pod data: %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"name":"main"`) || !strings.Contains(response.Body.String(), `"app":"web"`) {
		t.Fatalf("response lost option data: %s", response.Body.String())
	}
}

func TestGetClusterResourcesRejectsInvalidInputBeforeProviderCall(t *testing.T) {
	stub := &resourceProviderStub{}
	handler := newClusterResourceTestHandler(t, stub)
	cases := []string{
		"id=target-1&cluster-name=shared&operator-name=operator-a&resource=secrets",
		"id=target-1&cluster-name=shared&operator-name=operator-a&resource=pods&namespace=team-a&all-namespaces=true",
		"id=target-1&cluster-name=shared&operator-name=operator-a&resource=pods&namespace=team-a&all-namespaces=garbage",
		"id=target-1&cluster-name=shared&operator-name=operator-a&resource=pods&namespace=--watch",
		"id=target-1&cluster-name=shared&operator-name=operator-a&resource=nodes&namespace=team-a",
		"id=target-1&cluster-name=shared&operator-name=operator-a&resource=pods",
	}
	for _, query := range cases {
		t.Run(query, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/v1/cluster-resources?"+query, nil)
			response := httptest.NewRecorder()
			handler.GetClusterResources(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
			}
		})
	}
	if len(stub.requests) != 0 {
		t.Fatalf("invalid input reached provider: %+v", stub.requests)
	}
}

func TestGetClusterResourcesAcceptsAdvertisedKinds(t *testing.T) {
	stub := &resourceProviderStub{}
	handler := newClusterResourceTestHandler(t, stub)
	for _, resource := range []string{"namespaces", "nodes", "pods", "services", "pvcs", "vmi", "serviceaccounts"} {
		t.Run(resource, func(t *testing.T) {
			query := "id=target-1&cluster-name=shared&operator-name=operator-a&resource=" + resource
			namespace := ""
			if resource != "namespaces" && resource != "nodes" {
				namespace = "team-a"
				query += "&namespace=" + namespace
			}
			request := httptest.NewRequest(http.MethodGet, "/api/v1/cluster-resources?"+query, nil)
			response := httptest.NewRecorder()

			handler.GetClusterResources(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
			}
			if len(stub.requests) == 0 {
				t.Fatal("provider was not called")
			}
			got := stub.requests[len(stub.requests)-1]
			if got.Resource != resource || got.Namespace != namespace {
				t.Fatalf("provider request = %+v, want resource %q in namespace %q", got, resource, namespace)
			}
		})
	}
}

func TestGetClusterResourcesMapsProviderFailure(t *testing.T) {
	stub := &resourceProviderStub{err: status.Error(codes.Unavailable, "private cluster detail")}
	handler := newClusterResourceTestHandler(t, stub)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/cluster-resources?id=target-1&cluster-name=shared&operator-name=operator-a&resource=nodes", nil)
	response := httptest.NewRecorder()

	handler.GetClusterResources(response, request)

	if response.Code != http.StatusBadGateway || strings.Contains(response.Body.String(), "private cluster detail") {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestGetClusterResourcesUsesAllNamespacesFlag(t *testing.T) {
	stub := &resourceProviderStub{}
	handler := newClusterResourceTestHandler(t, stub)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/cluster-resources?id=target-1&cluster-name=shared&operator-name=operator-a&resource=vmi&all-namespaces=true", nil)
	response := httptest.NewRecorder()

	handler.GetClusterResources(response, request)

	if response.Code != http.StatusOK || response.Body.String() != "{\"items\":[]}\n" {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if len(stub.requests) != 1 || !stub.requests[0].AllNamespaces || stub.requests[0].Namespace != "" {
		t.Fatalf("unexpected provider scope: %+v", stub.requests)
	}
}

func TestGetClusterResourcesRequiresRunPermission(t *testing.T) {
	stub := &resourceProviderStub{}
	handler := newClusterResourceTestHandler(t, stub)
	userName, err := groupauth.SanitizeUserIDForResourceName("viewer@example.com")
	if err != nil {
		t.Fatal(err)
	}
	user := &krknv1alpha1.KrknUser{ObjectMeta: metav1.ObjectMeta{
		Name: userName, Namespace: handler.namespace,
		Labels: map[string]string{groupauth.GroupLabelKey("viewers"): "true"},
	}}
	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "viewers", Namespace: handler.namespace},
		Spec: krknv1alpha1.KrknUserGroupSpec{ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
			"https://a": {Actions: []string{"view"}},
		}},
	}
	if err := handler.client.Create(context.Background(), user); err != nil {
		t.Fatal(err)
	}
	if err := handler.client.Create(context.Background(), group); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/cluster-resources?id=target-1&cluster-name=shared&operator-name=operator-a&resource=nodes", nil)
	request = request.WithContext(withTestClaims(request.Context(), "viewer@example.com", "user"))
	response := httptest.NewRecorder()

	handler.GetClusterResources(response, request)

	if response.Code != http.StatusForbidden || len(stub.requests) != 0 {
		t.Fatalf("status = %d, body = %s, provider request = %+v", response.Code, response.Body.String(), stub.requests)
	}
}

func TestGetClusterResourcesCollectsProviderPages(t *testing.T) {
	stub := &resourceProviderStub{responses: []*pb.ListClusterObjectsResponse{
		{Items: []*pb.ClusterObject{{Name: "one"}}, ContinueToken: "next"},
		{Items: []*pb.ClusterObject{{Name: "two"}}},
	}}
	handler := newClusterResourceTestHandler(t, stub)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/cluster-resources?id=target-1&cluster-name=shared&operator-name=operator-a&resource=nodes", nil)
	response := httptest.NewRecorder()
	handler.GetClusterResources(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"name":"one"`) || !strings.Contains(response.Body.String(), `"name":"two"`) {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if len(stub.requests) != 2 || stub.requests[1].ContinueToken != "next" {
		t.Fatalf("pagination requests = %+v", stub.requests)
	}
}

func TestGetClusterResourcesReturnsServiceSelectors(t *testing.T) {
	stub := &resourceProviderStub{responses: []*pb.ListClusterObjectsResponse{{Items: []*pb.ClusterObject{{Name: "frontend", ServiceSelector: map[string]string{"app": "web"}}}}}}
	handler := newClusterResourceTestHandler(t, stub)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/cluster-resources?id=target-1&cluster-name=shared&operator-name=operator-a&resource=services&namespace=team-a", nil)
	response := httptest.NewRecorder()
	handler.GetClusterResources(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"selector":{"app":"web"}`) {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestGetClusterResourcesMapsRPCFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
	}{
		{name: "deadline", err: status.Error(codes.DeadlineExceeded, "private deadline detail"), code: http.StatusGatewayTimeout},
		{name: "unavailable", err: status.Error(codes.Unavailable, "private provider detail"), code: http.StatusBadGateway},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &resourceProviderStub{err: tc.err}
			handler := newClusterResourceTestHandler(t, stub)
			request := httptest.NewRequest(http.MethodGet, "/api/v1/cluster-resources?id=target-1&cluster-name=shared&operator-name=operator-a&resource=nodes", nil)
			response := httptest.NewRecorder()
			handler.GetClusterResources(response, request)
			if response.Code != tc.code || strings.Contains(response.Body.String(), "private") {
				t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestGetClusterResourcesRejectsUnknownProvider(t *testing.T) {
	stub := &resourceProviderStub{}
	handler := newClusterResourceTestHandler(t, stub)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/cluster-resources?id=target-1&cluster-name=shared&operator-name=missing&resource=nodes", nil)
	response := httptest.NewRecorder()
	handler.GetClusterResources(response, request)
	if response.Code != http.StatusNotFound || len(stub.requests) != 0 {
		t.Fatalf("status = %d, body = %s, provider request = %+v", response.Code, response.Body.String(), stub.requests)
	}
}

// TestGetClusterResources_RouteAndAuth verifies the endpoint is registered on
// the server mux and that authenticated requests reach the handler. The route
// registration added with the endpoint was accidentally dropped from server.go
// by a later change while the handler, docs, and direct-handler tests stayed
// intact, so requests returned 404. Driving the request through the real
// server wiring (Server.HTTPHandler) instead of calling the handler directly
// catches a missing registration.
func TestGetClusterResources_RouteAndAuth(t *testing.T) {
	const namespace = "krkn-operator-system"
	const userID = "viewer@example.com"

	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := krknv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	activeUser := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{Name: sanitizeUsername(userID), Namespace: namespace},
		Spec:       krknv1alpha1.KrknUserSpec{UserID: userID, Role: "user"},
		Status:     krknv1alpha1.KrknUserStatus{Active: true},
	}
	k8sClient := fakeclient.NewClientBuilder().WithScheme(scheme).
		WithObjects(activeUser).Build()

	// Start a real SecretManager so the middleware can validate tokens against
	// the same JWT secret the server uses.
	secretManager := auth.NewSecretManager(k8sClient, namespace, TokenDuration, "krkn-operator")
	smCtx, smCancel := context.WithCancel(context.Background())
	defer smCancel()
	startResult := make(chan error, 1)
	go func() { startResult <- secretManager.Start(smCtx) }()
	deadline := time.Now().Add(5 * time.Second)
	for !secretManager.IsReady() {
		select {
		case err := <-startResult:
			t.Fatalf("secret manager exited before becoming ready: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("secret manager did not become ready in time")
		}
		time.Sleep(10 * time.Millisecond)
	}

	server := NewServer(0, k8sClient, fakekube.NewSimpleClientset(), namespace, "localhost:50051", secretManager, KrknAIServiceConfig{}, dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()))
	defer func() { _ = server.Shutdown() }()
	mux := server.HTTPHandler()

	t.Run("anonymous request is rejected by the registered route", func(t *testing.T) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, ClusterResourcesPath, nil))
		// 404 means the route is not registered; 401 means the auth middleware
		// owns the route and rejected the anonymous request.
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous status = %d, want 401 (404 means the route is not registered): %s", w.Code, w.Body.String())
		}
	})

	t.Run("authenticated request reaches the handler", func(t *testing.T) {
		tokenGen, err := secretManager.GetTokenGenerator()
		if err != nil {
			t.Fatal(err)
		}
		token, err := tokenGen.GenerateToken(userID, "user", "Regular", "User", "Org")
		if err != nil {
			t.Fatal(err)
		}
		// The required id/cluster-name/operator-name parameters are missing, so
		// a 400 proves the request was dispatched to GetClusterResources
		// instead of the mux 404 fallback.
		request := httptest.NewRequest(http.MethodGet, ClusterResourcesPath+"?resource=nodes", nil)
		request.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, request)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("authenticated status = %d, want 400 (404 means the route is not registered): %s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "id, cluster-name, and operator-name are required") {
			t.Fatalf("unexpected error body: %s", w.Body.String())
		}
	})
}
