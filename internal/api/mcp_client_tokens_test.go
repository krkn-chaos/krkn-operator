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
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

// newMCPClientTokenTestService builds a mcpClientTokenService over a fake client with
// deterministic now/random for testing.
func newMCPClientTokenTestService(t *testing.T, mcpClients ...runtime.Object) (*mcpClientTokenService, client.Client, *time.Time) {
	t.Helper()
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	c := fakeclient.NewClientBuilder().
		WithScheme(scheme).
		WithRuntimeObjects(mcpClients...).
		WithStatusSubresource(&krknv1alpha1.KrknMCPClient{}).
		Build()

	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	svc := newMCPClientTokenService(c, "default")
	svc.now = func() time.Time { return now }
	svc.random = rand.Reader
	return svc, c, &now
}

func mcpClientFixture(name string, disabled bool) *krknv1alpha1.KrknMCPClient {
	return mcpClientFixtureWithUID(name, "uid-"+name, disabled)
}

// mcpClientFixtureWithUID builds a mcpClient with an explicit UID, for tests that
// exercise UID binding across mcpClient recreation.
func mcpClientFixtureWithUID(name, uid string, disabled bool) *krknv1alpha1.KrknMCPClient {
	return &krknv1alpha1.KrknMCPClient{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", UID: types.UID(uid)},
		Spec:       krknv1alpha1.KrknMCPClientSpec{Disabled: disabled},
	}
}

func TestIssue_ReturnsTokenOnceAndStoresOnlyHash(t *testing.T) {
	svc, c, now := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))

	issued, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	if !strings.HasPrefix(issued.Token, "krkn_mcpclient_ci-bot.") {
		t.Errorf("token %q lacks expected prefix", issued.Token)
	}
	if len(issued.TokenID) != 8 {
		t.Errorf("tokenId %q is not 4 bytes hex", issued.TokenID)
	}
	if !issued.ExpiresAt.Equal(now.Add(90 * 24 * time.Hour)) {
		t.Errorf("ExpiresAt = %v, want %v", issued.ExpiresAt, now.Add(90*24*time.Hour))
	}

	secret := &corev1.Secret{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "krknmcpclient-ci-bot-token", Namespace: "default"}, secret); err != nil {
		t.Fatalf("token Secret not created: %v", err)
	}
	for key := range secret.Data {
		if strings.Contains(string(secret.Data[key]), issued.Token) {
			t.Errorf("Secret key %q contains the raw token", key)
		}
	}
	sum := sha256.Sum256([]byte(issued.Token))
	if string(secret.Data["tokenHash"]) != hex.EncodeToString(sum[:]) {
		t.Errorf("tokenHash != hex(sha256(token))")
	}
}

func TestIssue_DisabledMCPClient(t *testing.T) {
	svc, _, _ := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", true))
	_, err := svc.Issue(context.Background(), "ci-bot")
	if !errors.Is(err, errMCPClientDisabled) {
		t.Errorf("err = %v, want errMCPClientDisabled", err)
	}
}

func TestIssue_MissingMCPClient(t *testing.T) {
	svc, _, _ := newMCPClientTokenTestService(t)
	_, err := svc.Issue(context.Background(), "ci-bot")
	if err == nil || !apierrors.IsNotFound(errors.Unwrap(err)) {
		t.Errorf("err = %v, want wrapped NotFound", err)
	}
}

func TestVerify_Valid(t *testing.T) {
	svc, _, _ := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	issued, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	id, err := svc.Verify(context.Background(), issued.Token)
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if id.Name != "ci-bot" {
		t.Errorf("name = %q, want ci-bot", id.Name)
	}
	if !id.ExpiresAt.Equal(issued.ExpiresAt) {
		t.Errorf("ExpiresAt = %v, want %v", id.ExpiresAt, issued.ExpiresAt)
	}
}

func TestVerify_RotatedTokenInvalidatesOld(t *testing.T) {
	svc, _, _ := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	first, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	second, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue (rotate) failed: %v", err)
	}
	if _, err := svc.Verify(context.Background(), first.Token); !errors.Is(err, errMCPClientTokenInvalid) {
		t.Errorf("old token err = %v, want errMCPClientTokenInvalid", err)
	}
	if _, err := svc.Verify(context.Background(), second.Token); err != nil {
		t.Errorf("new token err = %v, want nil", err)
	}
}

func TestVerify_Revoked(t *testing.T) {
	svc, _, _ := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	issued, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	if err := svc.Revoke(context.Background(), "ci-bot"); err != nil {
		t.Fatalf("Revoke failed: %v", err)
	}
	if _, err := svc.Verify(context.Background(), issued.Token); !errors.Is(err, errMCPClientTokenInvalid) {
		t.Errorf("err = %v, want errMCPClientTokenInvalid", err)
	}
}

func TestVerify_Expired(t *testing.T) {
	svc, _, now := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	issued, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	*now = now.Add(91 * 24 * time.Hour)
	if _, err := svc.Verify(context.Background(), issued.Token); !errors.Is(err, errMCPClientTokenInvalid) {
		t.Errorf("err = %v, want errMCPClientTokenInvalid", err)
	}
}

func TestVerify_Disabled(t *testing.T) {
	svc, c, _ := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	issued, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, mcpClient); err != nil {
		t.Fatal(err)
	}
	mcpClient.Spec.Disabled = true
	if err := c.Update(context.Background(), mcpClient); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Verify(context.Background(), issued.Token); !errors.Is(err, errMCPClientTokenInvalid) {
		t.Errorf("err = %v, want errMCPClientTokenInvalid", err)
	}
}

func TestVerify_MCPClientDeleted(t *testing.T) {
	svc, c, _ := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	issued, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	if err := c.Delete(context.Background(), &krknv1alpha1.KrknMCPClient{ObjectMeta: metav1.ObjectMeta{Name: "ci-bot", Namespace: "default"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Verify(context.Background(), issued.Token); !errors.Is(err, errMCPClientTokenInvalid) {
		t.Errorf("err = %v, want errMCPClientTokenInvalid", err)
	}
}

// TestVerify_MCPClientRecreatedSameName covers the UID-binding guarantee: a mcpClient
// deleted and recreated with the same name gets a new UID, and tokens issued
// to the old incarnation must fail verification even if the old token Secret
// still exists (e.g. before garbage collection).
func TestVerify_MCPClientRecreatedSameName(t *testing.T) {
	svc, c, _ := newMCPClientTokenTestService(t, mcpClientFixtureWithUID("ci-bot", "uid-old", false))
	issued, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}

	// Delete the mcpClient but keep the stale token Secret (as if GC has not run
	// yet or the Secret was recreated with the old hash).
	if err := c.Delete(context.Background(), &krknv1alpha1.KrknMCPClient{ObjectMeta: metav1.ObjectMeta{Name: "ci-bot", Namespace: "default"}}); err != nil {
		t.Fatal(err)
	}
	recreated := mcpClientFixtureWithUID("ci-bot", "uid-new", false)
	recreated.ResourceVersion = ""
	if err := c.Create(context.Background(), recreated); err != nil {
		t.Fatalf("recreating mcpClient failed: %v", err)
	}

	// The old token must not authenticate the new incarnation.
	if _, err := svc.Verify(context.Background(), issued.Token); !errors.Is(err, errMCPClientTokenInvalid) {
		t.Errorf("old token err = %v, want errMCPClientTokenInvalid", err)
	}

	// A freshly issued token for the new incarnation must work.
	fresh, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("re-issue failed: %v", err)
	}
	if _, err := svc.Verify(context.Background(), fresh.Token); err != nil {
		t.Errorf("fresh token Verify err = %v, want nil", err)
	}
}

func TestVerify_Malformed(t *testing.T) {
	svc, _, _ := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	for _, token := range []string{
		"",
		"krkn_mcpclient_",
		"krkn_mcpclient_ci-bot",
		"krkn_mcpclient_BAD.x",
		"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ4In0.sig",
	} {
		if _, err := svc.Verify(context.Background(), token); !errors.Is(err, errMCPClientTokenInvalid) {
			t.Errorf("Verify(%q) err = %v, want errMCPClientTokenInvalid", token, err)
		}
	}
}

func TestVerify_WrongMCPClientInToken(t *testing.T) {
	svc, _, _ := newMCPClientTokenTestService(t, mcpClientFixture("a-bot", false), mcpClientFixture("b-bot", false))
	issued, err := svc.Issue(context.Background(), "a-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	// Swap the name segment so the secret no longer matches mcpClient b-bot.
	forged := "krkn_mcpclient_b-bot." + strings.SplitN(issued.Token, ".", 2)[1]
	if _, err := svc.Verify(context.Background(), forged); !errors.Is(err, errMCPClientTokenInvalid) {
		t.Errorf("err = %v, want errMCPClientTokenInvalid", err)
	}
}

func TestVerify_UpdatesLastUsedThrottled(t *testing.T) {
	svc, c, now := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	issued, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	if _, err := svc.Verify(context.Background(), issued.Token); err != nil {
		t.Fatalf("first Verify failed: %v", err)
	}
	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, mcpClient); err != nil {
		t.Fatal(err)
	}
	first := mcpClient.Status.LastUsedAt
	if first == nil || !first.Time.Equal(*now) {
		t.Fatalf("LastUsedAt = %v, want %v", first, *now)
	}
	*now = now.Add(time.Minute)
	if _, err := svc.Verify(context.Background(), issued.Token); err != nil {
		t.Fatalf("second Verify failed: %v", err)
	}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, mcpClient); err != nil {
		t.Fatal(err)
	}
	if !mcpClient.Status.LastUsedAt.Time.Equal(first.Time) {
		t.Errorf("LastUsedAt changed within throttle window: %v vs %v", mcpClient.Status.LastUsedAt, first)
	}
}

func TestRevoke_Idempotent(t *testing.T) {
	svc, _, _ := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	if err := svc.Revoke(context.Background(), "ci-bot"); err != nil {
		t.Fatalf("first Revoke failed: %v", err)
	}
	if err := svc.Revoke(context.Background(), "ci-bot"); err != nil {
		t.Fatalf("second Revoke failed: %v", err)
	}
}

// TestIssue_ConcurrentStatusWriteStillSucceeds reproduces the rotation race:
// a Verify-triggered LastUsedAt status write lands between Issue's initial
// mcpClient Get and its status update. The stale resourceVersion used to make the
// status update conflict, so the admin got an error while the old token was
// already dead. Issue must re-read and retry instead.
func TestIssue_ConcurrentStatusWriteStillSucceeds(t *testing.T) {
	svc, c, _ := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	old, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("initial Issue failed: %v", err)
	}

	// Wrap the client so the next token Secret update (Issue's rotation) is
	// preceded by a concurrent LastUsedAt status patch, as an in-flight
	// Verify would do between Issue's Get and its status write.
	bumped := false
	svc.client = interceptor.NewClient(c.(client.WithWatch), interceptor.Funcs{
		Update: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if _, ok := obj.(*corev1.Secret); ok && !bumped {
				bumped = true
				mcpClient := &krknv1alpha1.KrknMCPClient{}
				if err := cl.Get(ctx, client.ObjectKey{Name: "ci-bot", Namespace: "default"}, mcpClient); err != nil {
					return err
				}
				patch := client.MergeFrom(mcpClient.DeepCopy())
				mcpClient.Status.LastUsedAt = &metav1.Time{Time: time.Now().UTC()}
				if err := cl.Status().Patch(ctx, mcpClient, patch); err != nil {
					return err
				}
			}
			return cl.Update(ctx, obj, opts...)
		},
	})

	issued, err := svc.Issue(context.Background(), "ci-bot")
	if err != nil {
		t.Fatalf("Issue under concurrent status write failed: %v", err)
	}
	if _, err := svc.Verify(context.Background(), old.Token); !errors.Is(err, errMCPClientTokenInvalid) {
		t.Errorf("old token err = %v, want errMCPClientTokenInvalid", err)
	}
	if _, err := svc.Verify(context.Background(), issued.Token); err != nil {
		t.Errorf("new token err = %v, want nil", err)
	}

	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, mcpClient); err != nil {
		t.Fatal(err)
	}
	secret := &corev1.Secret{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "krknmcpclient-ci-bot-token", Namespace: "default"}, secret); err != nil {
		t.Fatal(err)
	}
	if mcpClient.Status.TokenID != issued.TokenID {
		t.Errorf("status tokenId = %q, want %q", mcpClient.Status.TokenID, issued.TokenID)
	}
	if string(secret.Data["tokenId"]) != issued.TokenID {
		t.Errorf("secret tokenId = %q, want %q", string(secret.Data["tokenId"]), issued.TokenID)
	}
}

// TestRevoke_ConcurrentStatusWriteStillSucceeds reproduces the revoke race: a
// concurrent status write (LastUsedAt refresh) lands between Revoke's mcpClient
// read and its status clear, conflicting the stale status update. Revoke must
// re-read and retry instead of failing.
func TestRevoke_ConcurrentStatusWriteStillSucceeds(t *testing.T) {
	svc, c, _ := newMCPClientTokenTestService(t, mcpClientFixture("ci-bot", false))
	if _, err := svc.Issue(context.Background(), "ci-bot"); err != nil {
		t.Fatalf("Issue failed: %v", err)
	}

	// Wrap the client so the first mcpClient status update goes through with a
	// concurrently bumped resourceVersion: the interceptor patches LastUsedAt
	// right before delegating the (now stale) status update, forcing a
	// conflict the revoke path must survive.
	bumped := false
	svc.client = interceptor.NewClient(c.(client.WithWatch), interceptor.Funcs{
		SubResourceUpdate: func(ctx context.Context, cl client.Client, subResourceName string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
			if _, ok := obj.(*krknv1alpha1.KrknMCPClient); ok && subResourceName == "status" && !bumped {
				bumped = true
				fresh := &krknv1alpha1.KrknMCPClient{}
				if err := cl.Get(ctx, client.ObjectKey{Name: "ci-bot", Namespace: "default"}, fresh); err != nil {
					return err
				}
				patch := client.MergeFrom(fresh.DeepCopy())
				fresh.Status.LastUsedAt = &metav1.Time{Time: time.Now().UTC()}
				if err := cl.Status().Patch(ctx, fresh, patch); err != nil {
					return err
				}
			}
			return cl.Status().Update(ctx, obj, opts...)
		},
	})

	if err := svc.Revoke(context.Background(), "ci-bot"); err != nil {
		t.Fatalf("Revoke under concurrent status write failed: %v", err)
	}
	mcpClient := &krknv1alpha1.KrknMCPClient{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "ci-bot", Namespace: "default"}, mcpClient); err != nil {
		t.Fatal(err)
	}
	if mcpClient.Status.TokenID != "" || mcpClient.Status.TokenIssuedAt != nil || mcpClient.Status.TokenExpiresAt != nil {
		t.Errorf("token status not cleared: %+v", mcpClient.Status)
	}
	secret := &corev1.Secret{}
	if err := c.Get(context.Background(), client.ObjectKey{Name: "krknmcpclient-ci-bot-token", Namespace: "default"}, secret); err == nil {
		t.Error("token Secret still exists after revoke")
	}
}
