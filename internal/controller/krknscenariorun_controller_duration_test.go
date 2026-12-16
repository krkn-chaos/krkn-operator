package controller

import (
	"context"
	"errors"
	"testing"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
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

func ptrInt64(v int64) *int64 {
	return &v
}
