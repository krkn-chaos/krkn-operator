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

package provider

import (
	"context"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

const (
	// KrknTargetRequestProtectionFinalizer prevents active Krkn-AI target requests
	// and their owned kubeconfig Secrets from being deleted mid-run.
	KrknTargetRequestProtectionFinalizer = "krkn.krkn-chaos.dev/ai-target-protection"
)

// ErrTargetRequestDeleting indicates that the target request (or its kubeconfig Secret)
// already has a DeletionTimestamp set.
var ErrTargetRequestDeleting = errors.New("target request is being deleted")

// TargetSecretName returns the kubeconfig Secret name associated with target.
func TargetSecretName(target *krknv1alpha1.KrknTargetRequest) string {
	if target != nil && target.Spec.UUID != "" {
		return target.Spec.UUID
	}
	if target == nil {
		return ""
	}
	return target.Name
}

// EnsureTargetRequestProtectionFinalizer attaches KrknTargetRequestProtectionFinalizer
// to targetRequestName and its owned kubeconfig Secret when non-terminating.
func EnsureTargetRequestProtectionFinalizer(
	ctx context.Context,
	c client.Client,
	liveReader client.Reader,
	namespace, targetRequestName string,
) error {
	if targetRequestName == "" {
		return nil
	}
	reader := liveReader
	if reader == nil {
		reader = c
	}

	var target krknv1alpha1.KrknTargetRequest
	key := client.ObjectKey{Name: targetRequestName, Namespace: namespace}
	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := reader.Get(ctx, key, &target); err != nil {
			if apierrors.IsNotFound(err) {
				return fmt.Errorf("KrknTargetRequest %q not found: %w", targetRequestName, err)
			}
			return fmt.Errorf("failed to load KrknTargetRequest %q for protection: %w", targetRequestName, err)
		}
		if !target.DeletionTimestamp.IsZero() {
			return ErrTargetRequestDeleting
		}
		if controllerutil.ContainsFinalizer(&target, KrknTargetRequestProtectionFinalizer) {
			break
		}
		controllerutil.AddFinalizer(&target, KrknTargetRequestProtectionFinalizer)
		if err := c.Update(ctx, &target); err != nil {
			if apierrors.IsNotFound(err) {
				return fmt.Errorf("KrknTargetRequest %q not found: %w", targetRequestName, err)
			}
			if apierrors.IsConflict(err) && attempt+1 < maxAttempts {
				continue
			}
			return fmt.Errorf("failed to add protection finalizer to KrknTargetRequest %q: %w", targetRequestName, err)
		}
		break
	}

	return EnsureTargetSecretProtectionFinalizer(ctx, c, namespace, TargetSecretName(&target))
}

// EnsureTargetSecretProtectionFinalizer attaches KrknTargetRequestProtectionFinalizer
// to secretName when present and non-terminating. Missing Secrets are ignored so
// API unit tests without provisioned Secrets and permanent error reporting work cleanly.
func EnsureTargetSecretProtectionFinalizer(
	ctx context.Context,
	c client.Client,
	namespace, secretName string,
) error {
	if secretName == "" {
		return nil
	}
	key := client.ObjectKey{Name: secretName, Namespace: namespace}
	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		var secret corev1.Secret
		if err := c.Get(ctx, key, &secret); err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			return fmt.Errorf("failed to load target Secret %q for protection: %w", secretName, err)
		}
		if !secret.DeletionTimestamp.IsZero() {
			return ErrTargetRequestDeleting
		}
		if controllerutil.ContainsFinalizer(&secret, KrknTargetRequestProtectionFinalizer) {
			return nil
		}
		controllerutil.AddFinalizer(&secret, KrknTargetRequestProtectionFinalizer)
		if err := c.Update(ctx, &secret); err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			if apierrors.IsConflict(err) && attempt+1 < maxAttempts {
				continue
			}
			return fmt.Errorf("failed to add protection finalizer to target Secret %q: %w", secretName, err)
		}
		return nil
	}
	return nil
}

// ReleaseTargetSecretProtectionFinalizer removes KrknTargetRequestProtectionFinalizer
// from the managed-clusters Secret when no active Krkn-AI consumer retains it.
func ReleaseTargetSecretProtectionFinalizer(
	ctx context.Context,
	c client.Client,
	namespace, secretName string,
) error {
	if secretName == "" {
		return nil
	}
	var secret corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Name: secretName, Namespace: namespace}, &secret); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("failed to load target Secret %q for finalizer release: %w", secretName, err)
	}
	if !controllerutil.ContainsFinalizer(&secret, KrknTargetRequestProtectionFinalizer) {
		return nil
	}
	controllerutil.RemoveFinalizer(&secret, KrknTargetRequestProtectionFinalizer)
	if err := c.Update(ctx, &secret); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("failed to release protection finalizer from target Secret %q: %w", secretName, err)
	}
	return nil
}
