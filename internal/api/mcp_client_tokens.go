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
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
)

const (
	// mcpClientTokenPrefix is the prefix of every mcpClient bearer token.
	mcpClientTokenPrefix = "krkn_mcpclient_" // #nosec G101 -- Token prefix (format marker), not a credential value; the secret is 32 random bytes
	// mcpClientTokenTTL is how long an issued mcpClient token remains valid.
	mcpClientTokenTTL = 90 * 24 * time.Hour
	// mcpClientLastUsedRefresh throttles LastUsedAt status updates.
	mcpClientLastUsedRefresh = 5 * time.Minute
	// maxTokenStatusAttempts bounds retries when concurrent status writers
	// (LastUsedAt refreshes from in-flight verifications, or a competing
	// rotation) conflict with a token status write.
	maxTokenStatusAttempts = 3
)

var (
	errMCPClientTokenInvalid = errors.New("invalid mcpClient token")
	errMCPClientDisabled     = errors.New("mcpClient is disabled")
	// errMCPClientTokenSuperseded signals that a concurrent rotation replaced the
	// token this attempt issued; the caller retries with a fresh token.
	errMCPClientTokenSuperseded = errors.New("mcpClient token superseded by concurrent rotation")
)

// MCPClientIdentity identifies an authenticated mcpClient principal.
type MCPClientIdentity struct {
	Name      string
	ExpiresAt time.Time
}

// IssuedMCPClientToken is the one-time result of issuing a mcpClient token.
type IssuedMCPClientToken struct {
	Token     string
	TokenID   string
	ExpiresAt time.Time
}

// mcpClientTokenService issues, verifies and revokes mcpClient bearer tokens.
// Only the SHA-256 hash of a token is persisted; the raw value is returned
// exactly once, at issuance.
type mcpClientTokenService struct {
	client    client.Client
	namespace string
	now       func() time.Time
	random    io.Reader
}

func newMCPClientTokenService(c client.Client, ns string) *mcpClientTokenService {
	return &mcpClientTokenService{
		client:    c,
		namespace: ns,
		now:       time.Now,
		random:    rand.Reader,
	}
}

// mcpClientTokenSecretName returns the name of an MCP client's token Secret.
func mcpClientTokenSecretName(mcpClientName string) string {
	return "krknmcpclient-" + mcpClientName + "-token"
}

// Issue creates a new token for the mcpClient, replacing any previous one.
// Rotation invalidates the old token immediately (the Secret is replaced
// first), so Issue must not fail after that point merely because a concurrent
// status writer (e.g. an in-flight Verify refreshing LastUsedAt, or a
// competing rotation) bumped the MCP client's resourceVersion: the admin would get
// an error while the old token is already dead. Status writes therefore
// re-read and retry on conflict, and Issue verifies the final state is
// consistent (status.tokenId matches the Secret's tokenId) before returning
// success, retrying the whole rotation if it was superseded.
func (s *mcpClientTokenService) Issue(ctx context.Context, mcpClientName string) (IssuedMCPClientToken, error) {
	for attempt := 0; attempt < maxTokenStatusAttempts; attempt++ {
		issued, err := s.issueAttempt(ctx, mcpClientName)
		if err == nil {
			return issued, nil
		}
		if !errors.Is(err, errMCPClientTokenSuperseded) {
			return IssuedMCPClientToken{}, err
		}
	}
	return IssuedMCPClientToken{}, fmt.Errorf("mcpClient %q: token rotation kept being superseded by concurrent rotations: %w", mcpClientName, errMCPClientTokenSuperseded)
}

// issueAttempt performs one rotation attempt: generate a fresh token, replace
// the Secret, record it on the mcpClient status, and verify the result is still
// the active token. It returns an error wrapping errMCPClientTokenSuperseded when
// a concurrent rotation won the race.
func (s *mcpClientTokenService) issueAttempt(ctx context.Context, mcpClientName string) (IssuedMCPClientToken, error) {
	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := s.client.Get(ctx, client.ObjectKey{Name: mcpClientName, Namespace: s.namespace}, mcpClient); err != nil {
		if apierrors.IsNotFound(err) {
			return IssuedMCPClientToken{}, fmt.Errorf("mcpClient %q: %w", mcpClientName, err)
		}
		return IssuedMCPClientToken{}, fmt.Errorf("failed to get mcpClient %q: %w", mcpClientName, err)
	}
	if mcpClient.Spec.Disabled {
		return IssuedMCPClientToken{}, errMCPClientDisabled
	}

	secret32 := make([]byte, 32)
	if _, err := io.ReadFull(s.random, secret32); err != nil {
		return IssuedMCPClientToken{}, fmt.Errorf("failed to generate token secret: %w", err)
	}
	tokenIDBytes := make([]byte, 4)
	if _, err := io.ReadFull(s.random, tokenIDBytes); err != nil {
		return IssuedMCPClientToken{}, fmt.Errorf("failed to generate token id: %w", err)
	}

	now := s.now()
	token := mcpClientTokenPrefix + mcpClientName + "." + base64.RawURLEncoding.EncodeToString(secret32)
	tokenID := hex.EncodeToString(tokenIDBytes)
	expiresAt := now.Add(mcpClientTokenTTL)

	if err := s.upsertTokenSecret(ctx, mcpClient, token, tokenID, expiresAt); err != nil {
		return IssuedMCPClientToken{}, err
	}
	if err := s.updateMCPClientTokenStatus(ctx, mcpClientName, tokenID, now, expiresAt); err != nil {
		return IssuedMCPClientToken{}, err
	}

	active, err := s.tokenIsActive(ctx, mcpClientName, tokenID)
	if err != nil {
		return IssuedMCPClientToken{}, err
	}
	if !active {
		return IssuedMCPClientToken{}, fmt.Errorf("mcpClient %q: %w", mcpClientName, errMCPClientTokenSuperseded)
	}

	return IssuedMCPClientToken{Token: token, TokenID: tokenID, ExpiresAt: expiresAt}, nil
}

// Revoke deletes the MCP client's token Secret and clears its token status.
// It is idempotent, and robust to concurrent status writers: the status clear
// re-reads and retries on conflict.
func (s *mcpClientTokenService) Revoke(ctx context.Context, mcpClientName string) error {
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: mcpClientTokenSecretName(mcpClientName), Namespace: s.namespace}}
	if err := s.client.Delete(ctx, secret); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("failed to delete token secret: %w", err)
	}

	if err := s.updateMCPClientStatusWithRetry(ctx, mcpClientName, func(status *krknv1alpha1.KrknMCPClientStatus) {
		status.TokenID = ""
		status.TokenIssuedAt = nil
		status.TokenExpiresAt = nil
	}); err != nil {
		// The mcpClient may have been deleted concurrently; revoke stays
		// idempotent.
		if apierrors.IsNotFound(err) {
			return nil
		}
		return err
	}
	return nil
}

// tokenIsActive reports whether tokenID is still the MCP client's active token:
// both the mcpClient status and the token Secret must point at it.
func (s *mcpClientTokenService) tokenIsActive(ctx context.Context, mcpClientName, tokenID string) (bool, error) {
	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := s.client.Get(ctx, client.ObjectKey{Name: mcpClientName, Namespace: s.namespace}, mcpClient); err != nil {
		return false, fmt.Errorf("failed to get mcpClient %q: %w", mcpClientName, err)
	}
	if mcpClient.Status.TokenID != tokenID {
		return false, nil
	}
	secretObj := &corev1.Secret{}
	if err := s.client.Get(ctx, client.ObjectKey{Name: mcpClientTokenSecretName(mcpClientName), Namespace: s.namespace}, secretObj); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("failed to get token secret: %w", err)
	}
	return string(secretObj.Data["tokenId"]) == tokenID, nil
}

// Verify validates a bearer token and returns the mcpClient identity. Every
// authentication failure returns errMCPClientTokenInvalid; infrastructure errors
// return a wrapped non-sentinel error.
func (s *mcpClientTokenService) Verify(ctx context.Context, token string) (MCPClientIdentity, error) {
	mcpClientName, err := parseMCPClientToken(token)
	if err != nil {
		return MCPClientIdentity{}, err
	}

	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := s.client.Get(ctx, client.ObjectKey{Name: mcpClientName, Namespace: s.namespace}, mcpClient); err != nil {
		if apierrors.IsNotFound(err) {
			return MCPClientIdentity{}, errMCPClientTokenInvalid
		}
		return MCPClientIdentity{}, fmt.Errorf("failed to get mcpClient %q: %w", mcpClientName, err)
	}
	if mcpClient.Spec.Disabled {
		return MCPClientIdentity{}, errMCPClientTokenInvalid
	}

	identity, err := s.verifyTokenSecret(ctx, mcpClient, token)
	if err != nil {
		return MCPClientIdentity{}, err
	}

	s.maybeUpdateLastUsed(ctx, mcpClient)
	return identity, nil
}

// verifyTokenSecret loads the token Secret and compares the hash. The token
// is bound to the MCP client's immutable UID as well as its name: if a mcpClient is
// deleted and recreated with the same name, tokens issued to the old
// incarnation keep failing verification even before Kubernetes garbage-collects
// the old Secret.
func (s *mcpClientTokenService) verifyTokenSecret(ctx context.Context, mcpClient *krknv1alpha1.KrknMCPClient, token string) (MCPClientIdentity, error) {
	mcpClientName := mcpClient.Name
	secretObj := &corev1.Secret{}
	if err := s.client.Get(ctx, client.ObjectKey{Name: mcpClientTokenSecretName(mcpClientName), Namespace: s.namespace}, secretObj); err != nil {
		if apierrors.IsNotFound(err) {
			return MCPClientIdentity{}, errMCPClientTokenInvalid
		}
		return MCPClientIdentity{}, fmt.Errorf("failed to get token secret: %w", err)
	}
	if secretObj.Labels[krknv1alpha1.MCPClientNameLabel] != mcpClientName {
		return MCPClientIdentity{}, errMCPClientTokenInvalid
	}
	if subtle.ConstantTimeCompare(secretObj.Data["mcpClientUID"], []byte(mcpClient.UID)) != 1 {
		return MCPClientIdentity{}, errMCPClientTokenInvalid
	}

	expiresAt, err := time.Parse(time.RFC3339, string(secretObj.Data["expiresAt"]))
	if err != nil {
		return MCPClientIdentity{}, errMCPClientTokenInvalid
	}
	if !s.now().Before(expiresAt) {
		return MCPClientIdentity{}, errMCPClientTokenInvalid
	}

	sum := sha256.Sum256([]byte(token))
	expectedHash := hex.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(expectedHash), secretObj.Data["tokenHash"]) != 1 {
		return MCPClientIdentity{}, errMCPClientTokenInvalid
	}

	return MCPClientIdentity{Name: mcpClientName, ExpiresAt: expiresAt}, nil
}

// maybeUpdateLastUsed refreshes Status.LastUsedAt at most once per window.
// A failure here is logged and does not fail verification.
func (s *mcpClientTokenService) maybeUpdateLastUsed(ctx context.Context, mcpClient *krknv1alpha1.KrknMCPClient) {
	now := s.now()
	if mcpClient.Status.LastUsedAt != nil && now.Sub(mcpClient.Status.LastUsedAt.Time) < mcpClientLastUsedRefresh {
		return
	}
	updated := mcpClient.DeepCopy()
	updated.Status.LastUsedAt = &metav1.Time{Time: now.UTC()}
	if err := s.client.Status().Patch(ctx, updated, client.MergeFrom(mcpClient.DeepCopy())); err != nil {
		log.FromContext(ctx).V(1).Info("Failed to update mcpClient LastUsedAt", "mcpClient", mcpClient.Name, "error", err.Error())
	}
}

// upsertTokenSecret creates or replaces the MCP client's token Secret.
func (s *mcpClientTokenService) upsertTokenSecret(ctx context.Context, mcpClient *krknv1alpha1.KrknMCPClient, token, tokenID string, expiresAt time.Time) error {
	sum := sha256.Sum256([]byte(token))
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      mcpClientTokenSecretName(mcpClient.Name),
			Namespace: s.namespace,
			Labels: map[string]string{
				krknv1alpha1.MCPClientTokenLabel: "true",
				krknv1alpha1.MCPClientNameLabel:  mcpClient.Name,
			},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			"tokenHash": []byte(hex.EncodeToString(sum[:])),
			"tokenId":   []byte(tokenID),
			"expiresAt": []byte(expiresAt.UTC().Format(time.RFC3339)),
			// mcpClientUID binds the token to this specific mcpClient incarnation, so
			// a recreated mcpClient with the same name never inherits credentials.
			"mcpClientUID": []byte(mcpClient.UID),
		},
	}
	if err := controllerutil.SetOwnerReference(mcpClient, secret, s.client.Scheme()); err != nil {
		return fmt.Errorf("failed to set owner reference: %w", err)
	}

	existing := &corev1.Secret{}
	err := s.client.Get(ctx, types.NamespacedName{Name: secret.Name, Namespace: secret.Namespace}, existing)
	switch {
	case apierrors.IsNotFound(err):
		if err := s.client.Create(ctx, secret); err != nil {
			return fmt.Errorf("failed to create token secret: %w", err)
		}
	case err != nil:
		return fmt.Errorf("failed to get token secret: %w", err)
	default:
		updated := existing.DeepCopy()
		updated.Labels = secret.Labels
		updated.Data = secret.Data
		updated.OwnerReferences = secret.OwnerReferences
		if err := s.client.Update(ctx, updated); err != nil {
			return fmt.Errorf("failed to update token secret: %w", err)
		}
	}
	return nil
}

// updateMCPClientTokenStatus records the active token metadata on the MCP client's
// status via the conflict-retrying status writer.
func (s *mcpClientTokenService) updateMCPClientTokenStatus(ctx context.Context, mcpClientName, tokenID string, issuedAt, expiresAt time.Time) error {
	return s.updateMCPClientStatusWithRetry(ctx, mcpClientName, func(status *krknv1alpha1.KrknMCPClientStatus) {
		status.TokenID = tokenID
		status.TokenIssuedAt = &metav1.Time{Time: issuedAt.UTC()}
		status.TokenExpiresAt = &metav1.Time{Time: expiresAt.UTC()}
	})
}

// updateMCPClientStatusWithRetry applies mutate to a fresh copy of the MCP client's
// status and persists it. Concurrent status writers (Verify's LastUsedAt
// refresh, other rotations) can conflict with the write; on conflict the mcpClient
// is re-read and the write retried, up to maxTokenStatusAttempts times.
func (s *mcpClientTokenService) updateMCPClientStatusWithRetry(ctx context.Context, mcpClientName string, mutate func(status *krknv1alpha1.KrknMCPClientStatus)) error {
	var lastErr error
	for attempt := 0; attempt < maxTokenStatusAttempts; attempt++ {
		mcpClient := &krknv1alpha1.KrknMCPClient{}
		if err := s.client.Get(ctx, client.ObjectKey{Name: mcpClientName, Namespace: s.namespace}, mcpClient); err != nil {
			return fmt.Errorf("failed to get mcpClient %q: %w", mcpClientName, err)
		}
		updated := mcpClient.DeepCopy()
		mutate(&updated.Status)
		if err := s.client.Status().Update(ctx, updated); err != nil {
			if !apierrors.IsConflict(err) {
				return fmt.Errorf("failed to update mcpClient status: %w", err)
			}
			lastErr = fmt.Errorf("failed to update mcpClient status (conflict): %w", err)
			continue
		}
		return nil
	}
	return lastErr
}

// parseMCPClientToken splits "krkn_mcpclient_<name>.<secret>" and validates the name
// and secret presence.
func parseMCPClientToken(token string) (name string, err error) {
	if !strings.HasPrefix(token, mcpClientTokenPrefix) {
		return "", errMCPClientTokenInvalid
	}
	rest := token[len(mcpClientTokenPrefix):]
	idx := strings.Index(rest, ".")
	if idx < 0 {
		return "", errMCPClientTokenInvalid
	}
	name, secret := rest[:idx], rest[idx+1:]
	if !auth.IsValidMCPClientName(name) || secret == "" {
		return "", errMCPClientTokenInvalid
	}
	return name, nil
}
