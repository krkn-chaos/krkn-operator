package controller

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

func TestReconcile_HistoryOnlyGraphRunIsNotReprocessed(t *testing.T) {
	scheme := newTestScheme(t)
	const (
		ns      = "default"
		runName = "restored-graph-run"
	)
	run := &krknv1alpha1.KrknGraphRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:        runName,
			Namespace:   ns,
			Annotations: map[string]string{historyOnlyAnnotation: "true"},
		},
		Spec: krknv1alpha1.KrknGraphRunSpec{
			TargetClusters: map[string][]string{"provider": {"cluster"}},
		},
	}
	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&krknv1alpha1.KrknGraphRun{}).
		WithObjects(run).
		Build()

	reconciler := &KrknGraphRunReconciler{Client: fakeClient, Scheme: scheme, Namespace: ns}
	_, err := reconciler.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: runName, Namespace: ns},
	})
	if err != nil {
		t.Fatalf("history-only reconcile returned error: %v", err)
	}

	var restored krknv1alpha1.KrknGraphRun
	if err := fakeClient.Get(context.Background(), types.NamespacedName{Name: runName, Namespace: ns}, &restored); err != nil {
		t.Fatalf("failed to fetch history-only graph run: %v", err)
	}
	if restored.Status.Phase != "" {
		t.Fatalf("history-only graph run phase = %q, want unchanged empty phase", restored.Status.Phase)
	}
	if len(restored.Finalizers) != 0 {
		t.Fatalf("history-only graph run finalizers = %v, want none", restored.Finalizers)
	}
}
