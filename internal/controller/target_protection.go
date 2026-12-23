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

// Package controller implements Krkn-AI target lifecycle protection alongside
// controller reconcilers.
//
// Overview of the target protection model (#195):
//   - Active KrknAIRun resources (non-terminal phases) and active
//     KrknAIRun-owned child KrknScenarioRun resources hold
//     krkn.krkn-chaos.dev/ai-target-protection on their referenced
//     KrknTargetRequest and its owned kubeconfig Secret so neither manual/age-based
//     cleanup nor foreground cascading garbage collection removes credentials mid-run.
//   - Once deleting runs finish stopping all owned workloads (recorded via
//     WorkloadsStopped=True) and reach terminal state or have no active children,
//     reconcileDeletion releases the Secret and KrknTargetRequest finalizers.
//   - Entry points: ensureTargetRequestProtectionFinalizer,
//     releaseTargetSecretProtectionFinalizer, activeKrknAITargetRequests, and
//     isActiveKrknAIRunConsumer.
package controller

import (
	"context"
	"errors"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/provider"
)

const (
	krknTargetRequestProtectionFinalizer = provider.KrknTargetRequestProtectionFinalizer
	krknAIRunWorkloadsStoppedCondition   = "WorkloadsStopped"
)

// isActiveKrknAIRunConsumer reports whether a KrknAIRun still relies on its target
// request or owned kubeconfig secret. Terminal runs and deleting runs whose owned
// workloads have already stopped no longer retain target credentials even if
// artifact purging retries due to transient service outages.
func isActiveKrknAIRunConsumer(run *krknv1alpha1.KrknAIRun) bool {
	if run == nil || run.Spec.TargetRequestID == "" {
		return false
	}
	if !run.DeletionTimestamp.IsZero() && meta.IsStatusConditionTrue(run.Status.Conditions, krknAIRunWorkloadsStoppedCondition) {
		return false
	}
	switch run.Status.Phase {
	case aiRunPhaseSucceeded, aiRunPhaseFailed, aiRunPhaseCancelled:
		return false
	default:
		return true
	}
}

// isActiveKrknAIScenarioConsumer reports whether a child KrknScenarioRun spawned by
// KrknAIRun still depends on its referenced KrknTargetRequest.
func isActiveKrknAIScenarioConsumer(run *krknv1alpha1.KrknScenarioRun) bool {
	if run == nil || run.Spec.TargetRequestID == "" || !hasKrknAIRunOwner(run) {
		return false
	}
	if !run.DeletionTimestamp.IsZero() {
		return true
	}
	switch run.Status.Phase {
	case "Succeeded", "Failed", "PartiallyFailed", "Cancelled":
		return false
	default:
		return true
	}
}

func krknAIRunOwnerRef(obj metav1.Object) (metav1.OwnerReference, bool) {
	for _, ref := range obj.GetOwnerReferences() {
		if ref.Kind != "KrknAIRun" {
			continue
		}
		gv, err := schema.ParseGroupVersion(ref.APIVersion)
		if err != nil || gv.Group != krknv1alpha1.GroupVersion.Group {
			continue
		}
		return ref, true
	}
	return metav1.OwnerReference{}, false
}

func hasKrknAIRunOwner(obj metav1.Object) bool {
	_, ok := krknAIRunOwnerRef(obj)
	return ok
}

func targetSecretName(target *krknv1alpha1.KrknTargetRequest) string {
	return provider.TargetSecretName(target)
}

// activeKrknAITargetRequests returns the set of KrknTargetRequest names currently held
// by active KrknAIRun resources or active KrknAIRun-owned KrknScenarioRun children.
// Callers should pass an uncached API reader when available so deletion checks do not
// miss newly admitted runs during informer cache lag.
// When disableKrknAI is true, it returns an empty set without listing or watching KrknAIRun.
func activeKrknAITargetRequests(
	ctx context.Context,
	reader client.Reader,
	namespace string,
	disableKrknAI bool,
) (map[string]struct{}, error) {
	active := make(map[string]struct{})
	if disableKrknAI {
		return active, nil
	}

	var aiRuns krknv1alpha1.KrknAIRunList
	if err := reader.List(ctx, &aiRuns, client.InNamespace(namespace)); err != nil {
		return nil, fmt.Errorf("failed to list KrknAIRuns before target lifecycle check: %w", err)
	}
	runsByName := make(map[string]*krknv1alpha1.KrknAIRun, len(aiRuns.Items))
	for i := range aiRuns.Items {
		run := &aiRuns.Items[i]
		runsByName[run.Name] = run
		if isActiveKrknAIRunConsumer(run) {
			active[run.Spec.TargetRequestID] = struct{}{}
		}
	}

	var scenarioRuns krknv1alpha1.KrknScenarioRunList
	if err := reader.List(ctx, &scenarioRuns, client.InNamespace(namespace)); err != nil {
		return nil, fmt.Errorf("failed to list child KrknScenarioRuns before target lifecycle check: %w", err)
	}
	for i := range scenarioRuns.Items {
		sr := &scenarioRuns.Items[i]
		if !isActiveKrknAIScenarioConsumer(sr) {
			continue
		}
		ownerRef, ok := krknAIRunOwnerRef(sr)
		if !ok {
			continue
		}
		parent, exists := runsByName[ownerRef.Name]
		if !exists || ownerRef.UID == "" || parent.UID != ownerRef.UID {
			continue
		}
		if parent.Spec.TargetRequestID != sr.Spec.TargetRequestID {
			continue
		}
		active[sr.Spec.TargetRequestID] = struct{}{}
	}

	return active, nil
}

// ensureTargetRequestProtectionFinalizer attaches the Krkn-AI consumer protection
// finalizer to targetRequestName and its owned kubeconfig Secret when present and
// not already terminating. Missing or terminating resources are ignored so caller
// provisioning reports permanent errors normally.
func ensureTargetRequestProtectionFinalizer(
	ctx context.Context,
	c client.Client,
	namespace, targetRequestName string,
) error {
	err := provider.EnsureTargetRequestProtectionFinalizer(ctx, c, nil, namespace, targetRequestName)
	if err == nil || apierrors.IsNotFound(err) || errors.Is(err, provider.ErrTargetRequestDeleting) {
		return nil
	}
	return err
}

func ensureTargetSecretProtectionFinalizer(
	ctx context.Context,
	c client.Client,
	namespace, secretName string,
) error {
	err := provider.EnsureTargetSecretProtectionFinalizer(ctx, c, namespace, secretName)
	if err == nil || errors.Is(err, provider.ErrTargetRequestDeleting) {
		return nil
	}
	return err
}

// releaseTargetSecretProtectionFinalizer removes the target protection finalizer
// from the managed-clusters Secret once no active Krkn-AI consumer retains it.
func releaseTargetSecretProtectionFinalizer(
	ctx context.Context,
	c client.Client,
	namespace, secretName string,
) error {
	return provider.ReleaseTargetSecretProtectionFinalizer(ctx, c, namespace, secretName)
}
