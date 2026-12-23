package controller

import (
	"context"
	"errors"
	"strings"
	"testing"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	krknctlconfig "github.com/krkn-chaos/krknctl/pkg/config"
	krknctlmodels "github.com/krkn-chaos/krknctl/pkg/provider/models"
	"github.com/krkn-chaos/krknctl/pkg/verify"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func newDurationTestScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("add corev1 scheme: %v", err)
	}
	if err := krknv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("add krknv1alpha1 scheme: %v", err)
	}
	return scheme
}

func TestSubmitScenarioPodSetsActiveDeadlineSeconds(t *testing.T) {
	tests := []struct {
		name     string
		duration string
		want     *int64
	}{
		{name: "empty keeps pod unbounded", duration: "", want: nil},
		{name: "seconds", duration: "30s", want: ptrInt64(30)},
		{name: "minutes", duration: "5m", want: ptrInt64(300)},
		{name: "hours and minutes", duration: "1h30m", want: ptrInt64(5400)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheme := newDurationTestScheme(t)
			reconciler := &KrknScenarioRunReconciler{
				Client:    fake.NewClientBuilder().WithScheme(scheme).Build(),
				Scheme:    scheme,
				Namespace: "operator",
			}
			run := &krknv1alpha1.KrknScenarioRun{
				ObjectMeta: metav1.ObjectMeta{Name: "run-duration", Namespace: "operator"},
				Spec: krknv1alpha1.KrknScenarioRunSpec{
					Scenario: krknv1alpha1.ScenarioReference{Name: "pod-delete"},
					Duration: tt.duration,
				},
			}
			resources := &preparedJobResources{jobID: "job-1", clusterName: "cluster-1"}
			podName, err := reconciler.submitScenarioPod(context.Background(), run, resources)
			if err != nil {
				t.Fatalf("submitScenarioPod() error = %v", err)
			}

			var pod corev1.Pod
			if err := reconciler.Get(context.Background(), client.ObjectKey{Name: podName, Namespace: "operator"}, &pod); err != nil {
				t.Fatalf("get created pod: %v", err)
			}
			if tt.want == nil {
				if pod.Spec.ActiveDeadlineSeconds != nil {
					t.Fatalf("ActiveDeadlineSeconds = %d, want nil", *pod.Spec.ActiveDeadlineSeconds)
				}
				return
			}
			if pod.Spec.ActiveDeadlineSeconds == nil || *pod.Spec.ActiveDeadlineSeconds != *tt.want {
				t.Fatalf("ActiveDeadlineSeconds = %v, want %d", pod.Spec.ActiveDeadlineSeconds, *tt.want)
			}
		})
	}
}

func TestSubmitScenarioPodInvalidDurationCleansUpResources(t *testing.T) {
	scheme := newDurationTestScheme(t)
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "prep-cm", Namespace: "operator"}}
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "prep-sec", Namespace: "operator"}}
	reconciler := &KrknScenarioRunReconciler{
		Client:    fake.NewClientBuilder().WithScheme(scheme).WithObjects(cm, sec).Build(),
		Scheme:    scheme,
		Namespace: "operator",
	}
	run := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{Name: "run-invalid", Namespace: "operator"},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario: krknv1alpha1.ScenarioReference{Name: "pod-delete"},
			Duration: "0s",
		},
	}
	resources := &preparedJobResources{
		jobID:             "job-invalid",
		clusterName:       "cluster-1",
		createdConfigMaps: []string{cm.Name},
		createdSecrets:    []string{sec.Name},
	}

	_, err := reconciler.submitScenarioPod(context.Background(), run, resources)
	if !errors.Is(err, errInvalidScenarioDuration) {
		t.Fatalf("submitScenarioPod() error = %v, want errInvalidScenarioDuration", err)
	}

	var pods corev1.PodList
	if err := reconciler.List(context.Background(), &pods, client.InNamespace("operator")); err != nil {
		t.Fatal(err)
	}
	if len(pods.Items) != 0 {
		t.Fatalf("expected no pods created for invalid duration, got %d", len(pods.Items))
	}

	var configMaps corev1.ConfigMapList
	if err := reconciler.List(context.Background(), &configMaps, client.InNamespace("operator")); err != nil {
		t.Fatal(err)
	}
	if len(configMaps.Items) != 0 {
		t.Fatalf("expected prepared ConfigMaps to be cleaned up, got %d", len(configMaps.Items))
	}

	var secrets corev1.SecretList
	if err := reconciler.List(context.Background(), &secrets, client.InNamespace("operator")); err != nil {
		t.Fatal(err)
	}
	if len(secrets.Items) != 0 {
		t.Fatalf("expected prepared Secrets to be cleaned up, got %d", len(secrets.Items))
	}
}

func TestExtractFailureReasonDeadlineExceeded(t *testing.T) {
	reconciler := &KrknScenarioRunReconciler{}
	tests := []struct {
		name string
		pod  corev1.Pod
	}{
		{
			name: "without container statuses",
			pod: corev1.Pod{
				Status: corev1.PodStatus{
					Phase:  corev1.PodFailed,
					Reason: "DeadlineExceeded",
				},
			},
		},
		{
			name: "with terminated container",
			pod: corev1.Pod{
				Status: corev1.PodStatus{
					Phase:  corev1.PodFailed,
					Reason: "DeadlineExceeded",
					ContainerStatuses: []corev1.ContainerStatus{{
						State: corev1.ContainerState{
							Terminated: &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "Error"},
						},
					}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reconciler.extractFailureReason(&tt.pod); got != "DeadlineExceeded" {
				t.Fatalf("extractFailureReason() = %q, want DeadlineExceeded", got)
			}
		})
	}
}

func TestExtractPodErrorMessageDeadlineExceeded(t *testing.T) {
	reconciler := &KrknScenarioRunReconciler{}
	tests := []struct {
		name string
		pod  corev1.Pod
		want string
	}{
		{
			name: "kubelet message preserved even when container terminated",
			pod: corev1.Pod{
				Status: corev1.PodStatus{
					Phase:   corev1.PodFailed,
					Reason:  "DeadlineExceeded",
					Message: "Pod was active on the node longer than the specified deadline",
					ContainerStatuses: []corev1.ContainerStatus{{
						State: corev1.ContainerState{
							Terminated: &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "Error"},
						},
					}},
				},
			},
			want: "DeadlineExceeded: Pod was active on the node longer than the specified deadline",
		},
		{
			name: "fallback message when pod message is empty",
			pod: corev1.Pod{
				Status: corev1.PodStatus{
					Phase:  corev1.PodFailed,
					Reason: "DeadlineExceeded",
				},
			},
			want: "DeadlineExceeded: scenario pod exceeded execution deadline",
		},
		{
			name: "non-deadline uses container termination",
			pod: corev1.Pod{
				Status: corev1.PodStatus{
					Phase: corev1.PodFailed,
					ContainerStatuses: []corev1.ContainerStatus{{
						State: corev1.ContainerState{
							Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, Reason: "Error", Message: "boom"},
						},
					}},
				},
			},
			want: "Error: boom",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reconciler.extractPodErrorMessage(&tt.pod); got != tt.want {
				t.Fatalf("extractPodErrorMessage() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestShouldRetryJobRejectsDurationAndDeadlineFailures(t *testing.T) {
	reconciler := &KrknScenarioRunReconciler{}
	for _, reason := range []string{"InvalidDuration", "DeadlineExceeded"} {
		job := &krknv1alpha1.ClusterJobStatus{
			Phase:                "Failed",
			FailureReason:        reason,
			RetryCount:           0,
			MaxRetries:           3,
			MaxRetriesConfigured: true,
		}
		if reconciler.shouldRetryJob(job, 3) {
			t.Fatalf("expected failureReason %q not to be retried", reason)
		}
	}
}

func TestDeadlineExceededDoesNotRetryAcrossReconciles(t *testing.T) {
	scheme := newDurationTestScheme(t)
	now := metav1.Now()
	timedOutPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "pod-timeout", Namespace: "operator"},
		Status: corev1.PodStatus{
			Phase:   corev1.PodFailed,
			Reason:  "DeadlineExceeded",
			Message: "Pod was active on the node longer than the specified deadline",
			ContainerStatuses: []corev1.ContainerStatus{{
				State: corev1.ContainerState{
					Terminated: &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "Error"},
				},
			}},
		},
	}
	run := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{Name: "run-timeout", Namespace: "operator"},
		Spec:       krknv1alpha1.KrknScenarioRunSpec{MaxRetries: 3, Duration: "30s"},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			ClusterJobs: []krknv1alpha1.ClusterJobStatus{{
				ProviderName:         "provider",
				ClusterName:          "cluster-1",
				JobID:                "job-timeout",
				PodName:              timedOutPod.Name,
				Phase:                "Running",
				StartTime:            &now,
				MaxRetries:           3,
				MaxRetriesConfigured: true,
			}},
		},
	}

	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(run, timedOutPod).Build()
	reconciler := &KrknScenarioRunReconciler{Client: k8sClient, Scheme: scheme, Namespace: "operator"}

	if err := reconciler.updateClusterJobStatuses(context.Background(), run); err != nil {
		t.Fatalf("first updateClusterJobStatuses() error = %v", err)
	}
	job := run.Status.ClusterJobs[0]
	if job.Phase != "Failed" {
		t.Fatalf("job.Phase = %q, want Failed (must not retry or become MaxRetriesExceeded)", job.Phase)
	}
	if job.FailureReason != "DeadlineExceeded" {
		t.Fatalf("job.FailureReason = %q, want DeadlineExceeded", job.FailureReason)
	}
	if !strings.Contains(job.Message, "longer than the specified deadline") {
		t.Fatalf("job.Message = %q, expected kubelet deadline message", job.Message)
	}
	if job.RetryCount != 0 {
		t.Fatalf("job.RetryCount = %d, want 0", job.RetryCount)
	}

	// Simulate pod garbage collection followed by another status pass.
	if err := k8sClient.Delete(context.Background(), timedOutPod); err != nil {
		t.Fatal(err)
	}
	if err := reconciler.updateClusterJobStatuses(context.Background(), run); err != nil {
		t.Fatalf("second updateClusterJobStatuses() error = %v", err)
	}
	if run.Status.ClusterJobs[0].FailureReason != "DeadlineExceeded" {
		t.Fatalf("FailureReason after second pass = %q, want DeadlineExceeded", run.Status.ClusterJobs[0].FailureReason)
	}
}

func TestReconcile_InvalidDurationPreservesFailureReason(t *testing.T) {
	scheme := newDurationTestScheme(t)
	private := false
	run := &krknv1alpha1.KrknScenarioRun{
		ObjectMeta: metav1.ObjectMeta{Name: "invalid-duration-run", Namespace: "operator", UID: "run-uid"},
		Spec: krknv1alpha1.KrknScenarioRunSpec{
			Scenario:        krknv1alpha1.ScenarioReference{Name: "pod-delete", Private: &private},
			TargetRequestID: "target-req",
			TargetClusters:  map[string][]string{"provider": {"cluster-1"}},
			MaxRetries:      3,
			Duration:        "0s",
		},
		Status: krknv1alpha1.KrknScenarioRunStatus{
			Phase:       "Pending",
			ClusterJobs: []krknv1alpha1.ClusterJobStatus{},
		},
	}
	target := &krknv1alpha1.KrknTargetRequest{
		ObjectMeta: metav1.ObjectMeta{Name: "target-req", Namespace: "operator"},
		Status: krknv1alpha1.KrknTargetRequestStatus{
			TargetData: map[string][]krknv1alpha1.ClusterTarget{
				"provider": {{ClusterName: "cluster-1", ClusterAPIURL: "https://cluster.example.com"}},
			},
		},
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "target-req", Namespace: "operator"},
		Data:       map[string][]byte{"managed-clusters": []byte(`{"provider":{"cluster-1":{"kubeconfig":"Y29uZmln"}}}`)},
	}

	k8sClient := fake.NewClientBuilder().WithScheme(scheme).
		WithStatusSubresource(&krknv1alpha1.KrknScenarioRun{}, &krknv1alpha1.KrknTargetRequest{}).
		WithObjects(run, target, secret).
		Build()
	reconciler := &KrknScenarioRunReconciler{
		Client:    k8sClient,
		Scheme:    scheme,
		Namespace: "operator",
		imageResolver: func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2) (string, error) {
			return "quay.io/krkn-chaos/krkn-hub:pod-delete@sha256:abc", nil
		},
		signatureVerifier: func(context.Context, *krknctlconfig.Config, krknv1alpha1.ScenarioReference, *krknctlmodels.RegistryV2, string) (verify.SignatureStatus, error) {
			return verify.SignatureSigned, nil
		},
	}

	key := types.NamespacedName{Name: run.Name, Namespace: "operator"}
	for pass := 1; pass <= 2; pass++ {
		if _, err := reconciler.Reconcile(t.Context(), ctrl.Request{NamespacedName: key}); err != nil {
			t.Fatalf("Reconcile pass %d error = %v", pass, err)
		}
		var updated krknv1alpha1.KrknScenarioRun
		if err := k8sClient.Get(t.Context(), key, &updated); err != nil {
			t.Fatal(err)
		}
		if updated.Status.Phase != "Failed" || len(updated.Status.ClusterJobs) != 1 {
			t.Fatalf("pass %d: unexpected status %+v", pass, updated.Status)
		}
		job := updated.Status.ClusterJobs[0]
		if job.FailureReason != "InvalidDuration" {
			t.Fatalf("pass %d: job.FailureReason = %q, want InvalidDuration (message=%q)", pass, job.FailureReason, job.Message)
		}
		if !strings.Contains(job.Message, "must be positive") {
			t.Fatalf("pass %d: job.Message = %q, expected duration validation detail", pass, job.Message)
		}
		if job.MaxRetries != 0 {
			t.Fatalf("pass %d: job.MaxRetries = %d, want 0", pass, job.MaxRetries)
		}
	}
}

func ptrInt64(v int64) *int64 {
	return &v
}
