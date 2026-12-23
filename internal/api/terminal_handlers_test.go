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
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	pb "github.com/krkn-chaos/krkn-operator/proto/dataprovider"
)

func TestExecuteTerminal_ValidationErrors(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	k8sClient := fakeclient.NewClientBuilder().WithScheme(scheme).Build()
	clientset := fake.NewSimpleClientset()

	handler := NewTestHandler(k8sClient, clientset, "test-namespace", "localhost:50051")

	tests := []struct {
		name           string
		body           interface{}
		wantStatusCode int
		wantError      string
	}{
		{
			name:           "invalid JSON",
			body:           "invalid json",
			wantStatusCode: http.StatusBadRequest,
			wantError:      "invalid_request",
		},
		{
			name: "missing cluster_id",
			body: TerminalRequest{
				UUID:    "test-uuid",
				Command: "kubectl get pods",
			},
			wantStatusCode: http.StatusBadRequest,
			wantError:      "invalid_request",
		},
		{
			name: "missing uuid",
			body: TerminalRequest{
				ClusterID: "test-cluster",
				Command:   "kubectl get pods",
			},
			wantStatusCode: http.StatusBadRequest,
			wantError:      "invalid_request",
		},
		{
			name: "missing command",
			body: TerminalRequest{
				ClusterID: "test-cluster",
				UUID:      "test-uuid",
			},
			wantStatusCode: http.StatusBadRequest,
			wantError:      "invalid_request",
		},
		{
			name: "command not kubectl or oc",
			body: TerminalRequest{
				ClusterID: "test-cluster",
				UUID:      "test-uuid",
				Command:   "ls -al",
			},
			wantStatusCode: http.StatusNotFound,
			wantError:      "not_found",
		},
		{
			name: "command not kubectl or oc - bash",
			body: TerminalRequest{
				ClusterID: "test-cluster",
				UUID:      "test-uuid",
				Command:   "bash -c 'echo test'",
			},
			wantStatusCode: http.StatusNotFound,
			wantError:      "not_found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var body []byte
			var err error
			if strBody, ok := tt.body.(string); ok {
				body = []byte(strBody)
			} else {
				body, err = json.Marshal(tt.body)
				if err != nil {
					t.Fatalf("Failed to marshal request body: %v", err)
				}
			}

			req := httptest.NewRequest(http.MethodPost, "/api/v1/terminal", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			handler.ExecuteTerminal(w, req)

			if w.Code != tt.wantStatusCode {
				t.Errorf("ExecuteTerminal() status = %v, want %v", w.Code, tt.wantStatusCode)
			}

			var errResp ErrorResponse
			if err := json.NewDecoder(w.Body).Decode(&errResp); err != nil {
				t.Fatalf("Failed to decode error response: %v", err)
			}

			if errResp.Error != tt.wantError {
				t.Errorf("ExecuteTerminal() error = %v, want %v", errResp.Error, tt.wantError)
			}
		})
	}
}

func TestExecuteTerminal_CommandValidation(t *testing.T) {
	// Test command validation logic using the terminal package directly
	// These tests verify that validation catches forbidden commands
	// Integration tests with full handler require mocking getKubeconfig

	t.Skip("Requires mocking getKubeconfig - validation logic tested in pkg/terminal/whitelist_test.go")

	// Note: The validation logic is thoroughly tested in pkg/terminal/whitelist_test.go
	// These test cases verify:
	// - Blocked subcommands (delete, apply, create, etc.)
	// - Blocked flags (--watch, --follow, -w, -f)
	// - Allowed subcommands (get, describe, logs, etc.)
	//
	// To test the full ExecuteTerminal handler flow with validation:
	// 1. Mock getKubeconfig to return valid kubeconfig
	// 2. Mock gRPC ExecuteKubectl call
	// 3. Verify HTTP status codes match expected errors
}

func TestExecuteTerminal_ExitCodeHandling(t *testing.T) {
	// Test that when kubectl returns exit code > 0, we get 400 with stdout/stderr in body
	// This requires mocking the gRPC call
	t.Skip("Requires gRPC mock - testing behavior is documented in TERMINAL_API.md")

	// Expected behavior:
	// - Request: kubectl get pod nonexistent-pod
	// - gRPC returns: exit_code=1, stderr="Error: pods 'nonexistent-pod' not found"
	// - HTTP response: 400 Bad Request with TerminalResponse body containing stderr
}

func TestExecuteTerminal_HelpCommand(t *testing.T) {
	// Test that bare "kubectl" and "oc" commands bypass validation and return help
	t.Skip("Requires gRPC mock - testing behavior is documented")

	// Expected behavior:
	// - Request: "kubectl" (no subcommand)
	// - Should bypass validation
	// - Should send to gRPC with empty subcommand
	// - Should return help output in stdout
}

// TestExecuteTerminal_PermissionCheck documents permission enforcement behavior
func TestExecuteTerminal_PermissionCheck(t *testing.T) {
	t.Skip("Requires mocking getClusterAPIURL and HasClusterPermission")

	// Expected behavior:
	// 1. Admin users bypass permission checks
	// 2. Regular users must have 'run' permission on cluster
	// 3. Users without 'run' permission get 403 Forbidden
	// 4. Permission check happens BEFORE command validation
	// 5. Permission check happens BEFORE kubeconfig retrieval
	//
	// This ensures:
	// - Users can only execute terminal commands on clusters they can run scenarios on
	// - Consistent with group-based access control model
	// - Early rejection prevents wasted processing
}

// TestExecuteTerminal_IntegrationCases documents integration test cases
// These require a real gRPC server and are typically run in e2e tests
func TestExecuteTerminal_IntegrationCases(t *testing.T) {
	t.Skip("Integration tests require real gRPC server")

	// Integration test cases to cover:
	// 1. Valid kubectl get pods command returns 200 with stdout
	// 2. kubectl get nonexistent-pod returns 400 with error in stderr
	// 3. Invalid kubeconfig returns 404
	// 4. Command timeout returns 408
	// 5. Short flags (-n namespace) work correctly
	// 6. Long flags (--namespace=default) work correctly
	// 7. Mixed flags work correctly
	// 8. User with run permission can execute commands (200 OK)
	// 9. User without run permission gets 403 Forbidden
	// 10. Admin can execute commands on any cluster
}

type mockTerminalDataProviderServer struct {
	pb.UnimplementedDataProviderServiceServer
	mu       sync.Mutex
	requests []*pb.ExecuteKubectlRequest
	fn       func(context.Context, *pb.ExecuteKubectlRequest) (*pb.ExecuteKubectlResponse, error)
}

func (m *mockTerminalDataProviderServer) ExecuteKubectl(
	ctx context.Context,
	req *pb.ExecuteKubectlRequest,
) (*pb.ExecuteKubectlResponse, error) {
	m.mu.Lock()
	m.requests = append(m.requests, req)
	m.mu.Unlock()
	return m.fn(ctx, req)
}

func newTerminalTestHandlerWithTarget(
	t *testing.T,
	grpcServer *mockTerminalDataProviderServer,
) *Handler {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock gRPC server: %v", err)
	}
	srv := grpc.NewServer()
	pb.RegisterDataProviderServiceServer(srv, grpcServer)
	go func() {
		_ = srv.Serve(lis)
	}()
	t.Cleanup(srv.Stop)

	scheme := runtime.NewScheme()
	if err := krknv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("register krkn scheme: %v", err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("register core scheme: %v", err)
	}

	const (
		namespace   = "test-namespace"
		targetID    = "target-1"
		provider    = "krkn-operator"
		clusterName = "cluster-1"
	)
	managedClusters, err := json.Marshal(map[string]map[string]map[string]string{
		provider: {
			clusterName: {
				"cluster-api": "https://api.example.invalid:6443",
				"kubeconfig":  base64.StdEncoding.EncodeToString([]byte("apiVersion: v1\nkind: Config\n")),
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal managed-clusters: %v", err)
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: targetID, Namespace: namespace},
		Data:       map[string][]byte{"managed-clusters": managedClusters},
	}
	targetRequest := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{Name: targetID, Namespace: namespace},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			Status: "Completed",
			TargetData: map[string][]krknv1alpha1.ClusterTarget{
				provider: {{ClusterName: clusterName, ClusterAPIURL: "https://api.example.invalid:6443"}},
			},
		},
	}

	k8sClient := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(secret, targetRequest).
		Build()
	clientset := fake.NewSimpleClientset()
	return NewTestHandler(k8sClient, clientset, namespace, lis.Addr().String())
}

func TestExecuteTerminal_FlagAllowlistReturnsForbiddenBeforeGRPC(t *testing.T) {
	mockSrv := &mockTerminalDataProviderServer{
		fn: func(_ context.Context, _ *pb.ExecuteKubectlRequest) (*pb.ExecuteKubectlResponse, error) {
			t.Fatal("gRPC data provider should not be called for disallowed commands")
			return nil, nil
		},
	}
	handler := newTerminalTestHandlerWithTarget(t, mockSrv)

	blockedCommands := []string{
		"kubectl get secrets --as=system:admin",
		"kubectl get pods -o go-template-file=/etc/passwd",
		"kubectl get pods --request-timeout=10s",
		"kubectl get pods -A --all-namespaces=false",
		"kubectl get --raw=/api/v1/secrets",
	}

	for _, cmd := range blockedCommands {
		t.Run(cmd, func(t *testing.T) {
			body, err := json.Marshal(TerminalRequest{
				ClusterID:    "cluster-1",
				OperatorName: "krkn-operator",
				UUID:         "target-1",
				Command:      cmd,
			})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/terminal", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			handler.ExecuteTerminal(w, req)

			if w.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d (%s)", w.Code, http.StatusForbidden, w.Body.String())
			}
			var errResp ErrorResponse
			if err := json.NewDecoder(w.Body).Decode(&errResp); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if errResp.Error != "not_permitted" {
				t.Fatalf("error = %q, want %q", errResp.Error, "not_permitted")
			}
		})
	}
}

func TestExecuteTerminal_GRPCInvalidArgumentAndValidNegativeTail(t *testing.T) {
	mockSrv := &mockTerminalDataProviderServer{
		fn: func(_ context.Context, req *pb.ExecuteKubectlRequest) (*pb.ExecuteKubectlResponse, error) {
			if req.Subcommand == "describe" {
				return nil, status.Error(codes.InvalidArgument, "flag is not permitted")
			}
			return &pb.ExecuteKubectlResponse{
				StdoutBase64: base64.StdEncoding.EncodeToString([]byte("line-1\n")),
				ExitCode:     0,
			}, nil
		},
	}
	handler := newTerminalTestHandlerWithTarget(t, mockSrv)

	t.Run("gRPC InvalidArgument maps to 403 not_permitted", func(t *testing.T) {
		body, _ := json.Marshal(TerminalRequest{
			ClusterID:    "cluster-1",
			OperatorName: "krkn-operator",
			UUID:         "target-1",
			Command:      "kubectl describe pod nginx",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/terminal", bytes.NewReader(body))
		w := httptest.NewRecorder()

		handler.ExecuteTerminal(w, req)

		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d (%s)", w.Code, http.StatusForbidden, w.Body.String())
		}
		var errResp ErrorResponse
		if err := json.NewDecoder(w.Body).Decode(&errResp); err != nil {
			t.Fatalf("decode error response: %v", err)
		}
		if errResp.Error != "not_permitted" {
			t.Fatalf("error = %q, want %q", errResp.Error, "not_permitted")
		}
	})

	t.Run("space-separated tail -1 forwards cleanly to gRPC", func(t *testing.T) {
		body, _ := json.Marshal(TerminalRequest{
			ClusterID:    "cluster-1",
			OperatorName: "krkn-operator",
			UUID:         "target-1",
			Command:      "kubectl logs nginx --tail -1",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/terminal", bytes.NewReader(body))
		w := httptest.NewRecorder()

		handler.ExecuteTerminal(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d (%s)", w.Code, http.StatusOK, w.Body.String())
		}
		mockSrv.mu.Lock()
		last := mockSrv.requests[len(mockSrv.requests)-1]
		mockSrv.mu.Unlock()
		if last.Flags["tail"] != "-1" {
			t.Fatalf("forwarded tail flag = %q, want %q", last.Flags["tail"], "-1")
		}
	})
}
