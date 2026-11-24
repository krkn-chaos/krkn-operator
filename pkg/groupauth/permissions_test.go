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

Assisted-by: Claude Sonnet 4.5 (claude-sonnet-4-5@20250929)
*/

package groupauth

import (
	"context"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
)

func TestGetUserGroups(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	tests := []struct {
		name      string
		userID    string
		user      *krknv1alpha1.KrknUser
		groups    []krknv1alpha1.KrknUserGroup
		wantCount int
		wantErr   bool
	}{
		{
			name:   "user with single group",
			userID: "user@example.com",
			user: &krknv1alpha1.KrknUser{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "krknuser-user-example-com",
					Namespace: "default",
					Labels: map[string]string{
						"group.krkn.krkn-chaos.dev/dev-team": "true",
					},
				},
			},
			groups: []krknv1alpha1.KrknUserGroup{
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "dev-team",
						Namespace: "default",
					},
					Spec: krknv1alpha1.KrknUserGroupSpec{
						Name: "dev-team",
					},
				},
			},
			wantCount: 1,
			wantErr:   false,
		},
		{
			name:   "user with multiple groups",
			userID: "user@example.com",
			user: &krknv1alpha1.KrknUser{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "krknuser-user-example-com",
					Namespace: "default",
					Labels: map[string]string{
						"group.krkn.krkn-chaos.dev/dev-team":  "true",
						"group.krkn.krkn-chaos.dev/ops-team":  "true",
						"group.krkn.krkn-chaos.dev/prod-team": "true",
					},
				},
			},
			groups: []krknv1alpha1.KrknUserGroup{
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "dev-team",
						Namespace: "default",
					},
					Spec: krknv1alpha1.KrknUserGroupSpec{
						Name: "dev-team",
					},
				},
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "ops-team",
						Namespace: "default",
					},
					Spec: krknv1alpha1.KrknUserGroupSpec{
						Name: "ops-team",
					},
				},
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "prod-team",
						Namespace: "default",
					},
					Spec: krknv1alpha1.KrknUserGroupSpec{
						Name: "prod-team",
					},
				},
			},
			wantCount: 3,
			wantErr:   false,
		},
		{
			name:   "user with no groups",
			userID: "user@example.com",
			user: &krknv1alpha1.KrknUser{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "krknuser-user-example-com",
					Namespace: "default",
					Labels:    map[string]string{},
				},
			},
			groups:    []krknv1alpha1.KrknUserGroup{},
			wantCount: 0,
			wantErr:   false,
		},
		{
			name:      "user not found",
			userID:    "nonexistent@example.com",
			user:      nil,
			groups:    []krknv1alpha1.KrknUserGroup{},
			wantCount: 0,
			wantErr:   true,
		},
		{
			name:   "user with deleted group",
			userID: "user@example.com",
			user: &krknv1alpha1.KrknUser{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "krknuser-user-example-com",
					Namespace: "default",
					Labels: map[string]string{
						"group.krkn.krkn-chaos.dev/dev-team":     "true",
						"group.krkn.krkn-chaos.dev/deleted-team": "true",
					},
				},
			},
			groups: []krknv1alpha1.KrknUserGroup{
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "dev-team",
						Namespace: "default",
					},
					Spec: krknv1alpha1.KrknUserGroupSpec{
						Name: "dev-team",
					},
				},
				// deleted-team is not in the groups list
			},
			wantCount: 1, // Only dev-team should be returned
			wantErr:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objects := []runtime.Object{}
			if tt.user != nil {
				objects = append(objects, tt.user)
			}
			for i := range tt.groups {
				objects = append(objects, &tt.groups[i])
			}

			fakeClient := fakeclient.NewClientBuilder().
				WithScheme(scheme).
				WithRuntimeObjects(objects...).
				Build()

			got, err := GetUserGroups(context.Background(), fakeClient, tt.userID, "default")

			if (err != nil) != tt.wantErr {
				t.Errorf("GetUserGroups() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if len(got) != tt.wantCount {
				t.Errorf("GetUserGroups() returned %d groups, want %d", len(got), tt.wantCount)
			}
		})
	}
}

func TestAggregateClusterPermissions(t *testing.T) {
	tests := []struct {
		name       string
		userGroups []krknv1alpha1.KrknUserGroup
		want       map[string][]Action
	}{
		{
			name: "single group with single cluster",
			userGroups: []krknv1alpha1.KrknUserGroup{
				{
					Spec: krknv1alpha1.KrknUserGroupSpec{
						ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
							"https://api.cluster1.com": {
								Actions: []string{"view", "run"},
							},
						},
					},
				},
			},
			want: map[string][]Action{
				"https://api.cluster1.com": {ActionView, ActionRun},
			},
		},
		{
			name: "multiple groups with same cluster (union)",
			userGroups: []krknv1alpha1.KrknUserGroup{
				{
					Spec: krknv1alpha1.KrknUserGroupSpec{
						ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
							"https://api.cluster1.com": {
								Actions: []string{"view"},
							},
						},
					},
				},
				{
					Spec: krknv1alpha1.KrknUserGroupSpec{
						ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
							"https://api.cluster1.com": {
								Actions: []string{"run", "cancel"},
							},
						},
					},
				},
			},
			want: map[string][]Action{
				"https://api.cluster1.com": {ActionView, ActionRun, ActionCancel},
			},
		},
		{
			name: "multiple groups with different clusters",
			userGroups: []krknv1alpha1.KrknUserGroup{
				{
					Spec: krknv1alpha1.KrknUserGroupSpec{
						ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
							"https://api.cluster1.com": {
								Actions: []string{"view", "run"},
							},
						},
					},
				},
				{
					Spec: krknv1alpha1.KrknUserGroupSpec{
						ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
							"https://api.cluster2.com": {
								Actions: []string{"view"},
							},
						},
					},
				},
			},
			want: map[string][]Action{
				"https://api.cluster1.com": {ActionView, ActionRun},
				"https://api.cluster2.com": {ActionView},
			},
		},
		{
			name:       "no groups",
			userGroups: []krknv1alpha1.KrknUserGroup{},
			want:       map[string][]Action{},
		},
		{
			name: "group with no permissions",
			userGroups: []krknv1alpha1.KrknUserGroup{
				{
					Spec: krknv1alpha1.KrknUserGroupSpec{
						ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{},
					},
				},
			},
			want: map[string][]Action{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := AggregateClusterPermissions(tt.userGroups)

			// Check if all expected clusters are present
			if len(got) != len(tt.want) {
				t.Errorf("AggregateClusterPermissions() returned %d clusters, want %d", len(got), len(tt.want))
			}

			for clusterURL, wantActions := range tt.want {
				gotActions, ok := got[clusterURL]
				if !ok {
					t.Errorf("AggregateClusterPermissions() missing cluster %s", clusterURL)
					continue
				}

				// Convert to maps for comparison (order doesn't matter)
				gotMap := make(map[Action]bool)
				for _, a := range gotActions {
					gotMap[a] = true
				}
				wantMap := make(map[Action]bool)
				for _, a := range wantActions {
					wantMap[a] = true
				}

				if len(gotMap) != len(wantMap) {
					t.Errorf("AggregateClusterPermissions() cluster %s has %d actions, want %d", clusterURL, len(gotActions), len(wantActions))
					continue
				}

				for action := range wantMap {
					if !gotMap[action] {
						t.Errorf("AggregateClusterPermissions() cluster %s missing action %s", clusterURL, action)
					}
				}
			}
		})
	}
}

func TestCanPerformAction(t *testing.T) {
	userGroups := []krknv1alpha1.KrknUserGroup{
		{
			Spec: krknv1alpha1.KrknUserGroupSpec{
				ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
					"https://api.cluster1.com": {
						Actions: []string{"view", "run"},
					},
					"https://api.cluster2.com": {
						Actions: []string{"view"},
					},
				},
			},
		},
	}

	tests := []struct {
		name          string
		clusterAPIURL string
		action        Action
		want          bool
	}{
		{
			name:          "allowed view on cluster1",
			clusterAPIURL: "https://api.cluster1.com",
			action:        ActionView,
			want:          true,
		},
		{
			name:          "allowed run on cluster1",
			clusterAPIURL: "https://api.cluster1.com",
			action:        ActionRun,
			want:          true,
		},
		{
			name:          "denied cancel on cluster1",
			clusterAPIURL: "https://api.cluster1.com",
			action:        ActionCancel,
			want:          false,
		},
		{
			name:          "allowed view on cluster2",
			clusterAPIURL: "https://api.cluster2.com",
			action:        ActionView,
			want:          true,
		},
		{
			name:          "denied run on cluster2",
			clusterAPIURL: "https://api.cluster2.com",
			action:        ActionRun,
			want:          false,
		},
		{
			name:          "denied on unknown cluster",
			clusterAPIURL: "https://api.cluster3.com",
			action:        ActionView,
			want:          false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CanPerformAction(userGroups, tt.clusterAPIURL, tt.action)
			if got != tt.want {
				t.Errorf("CanPerformAction() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCountGroupMembers(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	tests := []struct {
		name      string
		groupName string
		users     []krknv1alpha1.KrknUser
		want      int
		wantErr   bool
	}{
		{
			name:      "group with 2 members",
			groupName: "dev-team",
			users: []krknv1alpha1.KrknUser{
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "krknuser-user1-example-com",
						Namespace: "default",
						Labels: map[string]string{
							"group.krkn.krkn-chaos.dev/dev-team": "true",
						},
					},
				},
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "krknuser-user2-example-com",
						Namespace: "default",
						Labels: map[string]string{
							"group.krkn.krkn-chaos.dev/dev-team": "true",
						},
					},
				},
			},
			want:    2,
			wantErr: false,
		},
		{
			name:      "group with no members",
			groupName: "empty-team",
			users:     []krknv1alpha1.KrknUser{},
			want:      0,
			wantErr:   false,
		},
		{
			name:      "group with members in different groups",
			groupName: "dev-team",
			users: []krknv1alpha1.KrknUser{
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "krknuser-user1-example-com",
						Namespace: "default",
						Labels: map[string]string{
							"group.krkn.krkn-chaos.dev/dev-team": "true",
						},
					},
				},
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "krknuser-user2-example-com",
						Namespace: "default",
						Labels: map[string]string{
							"group.krkn.krkn-chaos.dev/ops-team": "true",
						},
					},
				},
			},
			want:    1,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objects := make([]runtime.Object, len(tt.users))
			for i := range tt.users {
				objects[i] = &tt.users[i]
			}

			fakeClient := fakeclient.NewClientBuilder().
				WithScheme(scheme).
				WithRuntimeObjects(objects...).
				Build()

			got, err := CountGroupMembers(context.Background(), fakeClient, tt.groupName, "default")

			if (err != nil) != tt.wantErr {
				t.Errorf("CountGroupMembers() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if got != tt.want {
				t.Errorf("CountGroupMembers() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSanitizeUserIDForResourceName(t *testing.T) {
	tests := []struct {
		name    string
		email   string
		want    string
		wantErr bool
	}{
		{
			name:  "standard email",
			email: "user@example.com",
			want:  "krknuser-user-example-com",
		},
		{
			name:  "email with subdomain",
			email: "user@mail.example.com",
			want:  "krknuser-user-mail-example-com",
		},
		{
			name:  "uppercase email",
			email: "User@Example.Com",
			want:  "krknuser-user-example-com",
		},
		{
			name:  "email with dots in username",
			email: "john.doe@company.org",
			want:  "krknuser-john-doe-company-org",
		},
		{
			name:    "empty input",
			email:   "",
			wantErr: true,
		},
		{
			name:    "whitespace only input",
			email:   "   ",
			wantErr: true,
		},
		{
			name:    "input with invalid characters",
			email:   "user+tag@example.com",
			wantErr: true,
		},
		{
			name:    "input exceeding max resource name length",
			email:   strings.Repeat("a", 260) + "@example.com",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SanitizeUserIDForResourceName(tt.email)
			if (err != nil) != tt.wantErr {
				t.Fatalf("SanitizeUserIDForResourceName() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got != tt.want {
				t.Errorf("SanitizeUserIDForResourceName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSanitizeUserIDForLabel(t *testing.T) {
	tests := []struct {
		name    string
		email   string
		want    string
		wantErr bool
	}{
		{
			name:  "standard email",
			email: "user@example.com",
			want:  "user-example-com",
		},
		{
			name:  "email with subdomain",
			email: "user@mail.example.com",
			want:  "user-mail-example-com",
		},
		{
			name:  "uppercase email",
			email: "User@Example.Com",
			want:  "user-example-com",
		},
		{
			name:  "email with dots in username",
			email: "john.doe@company.org",
			want:  "john-doe-company-org",
		},
		{
			name:  "complex email",
			email: "test.user.dev@example.co.uk",
			want:  "test-user-dev-example-co-uk",
		},
		{
			name:    "empty input",
			email:   "",
			wantErr: true,
		},
		{
			name:    "whitespace only input",
			email:   "  ",
			wantErr: true,
		},
		{
			name:    "input with invalid characters",
			email:   "user name@example.com",
			wantErr: true,
		},
		{
			name:    "input exceeding max label length",
			email:   strings.Repeat("a", 70) + "@x.co",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SanitizeUserIDForLabel(tt.email)
			if (err != nil) != tt.wantErr {
				t.Fatalf("SanitizeUserIDForLabel() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got != tt.want {
				t.Errorf("SanitizeUserIDForLabel() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSanitizeUserIDConsistency(t *testing.T) {
	// Verify that SanitizeUserIDForResourceName is composed of
	// "krknuser-" + SanitizeUserIDForLabel for any valid input
	emails := []string{
		"user@example.com",
		"Admin@Test.COM",
		"john.doe@mail.example.co.uk",
	}

	for _, email := range emails {
		resourceName, err := SanitizeUserIDForResourceName(email)
		if err != nil {
			t.Fatalf("SanitizeUserIDForResourceName(%q) unexpected error: %v", email, err)
		}
		labelValue, err := SanitizeUserIDForLabel(email)
		if err != nil {
			t.Fatalf("SanitizeUserIDForLabel(%q) unexpected error: %v", email, err)
		}
		expected := "krknuser-" + labelValue
		if resourceName != expected {
			t.Errorf("SanitizeUserIDForResourceName(%q) = %q, but expected krknuser- + SanitizeUserIDForLabel = %q",
				email, resourceName, expected)
		}
	}
}

func TestGetUserGroups_MCPClient(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	mcpClient := &krknv1alpha1.KrknMCPClient{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ci-bot",
			Namespace: "default",
			Labels: map[string]string{
				"group.krkn.krkn-chaos.dev/sre": "true",
			},
		},
	}
	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "sre", Namespace: "default"},
		Spec:       krknv1alpha1.KrknUserGroupSpec{Name: "sre"},
	}

	c := fakeclient.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(mcpClient, group).Build()
	groups, err := GetUserGroups(context.Background(), c, "mcpclient:ci-bot", "default")
	if err != nil {
		t.Fatalf("GetUserGroups(mcpClient) failed: %v", err)
	}
	if len(groups) != 1 || groups[0].Name != "sre" {
		t.Errorf("got groups %v, want [sre]", groups)
	}
}

func TestGetUserGroups_MCPClientDisabled(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	mcpClient := &krknv1alpha1.KrknMCPClient{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ci-bot",
			Namespace: "default",
			Labels:    map[string]string{"group.krkn.krkn-chaos.dev/sre": "true"},
		},
		Spec: krknv1alpha1.KrknMCPClientSpec{Disabled: true},
	}

	c := fakeclient.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(mcpClient).Build()
	groups, err := GetUserGroups(context.Background(), c, "mcpclient:ci-bot", "default")
	if err != nil {
		t.Fatalf("GetUserGroups(disabled mcpClient) failed: %v", err)
	}
	if len(groups) != 0 {
		t.Errorf("got %d groups for disabled mcpClient, want 0", len(groups))
	}
}

func TestGetUserGroups_MCPClientMissing(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	c := fakeclient.NewClientBuilder().WithScheme(scheme).Build()
	_, err := GetUserGroups(context.Background(), c, "mcpclient:ci-bot", "default")
	if err == nil {
		t.Fatal("GetUserGroups(missing mcpClient) returned nil error, want error")
	}
}

func TestGetUserGroups_MCPClientDoesNotMatchUserCR(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	// A human user whose sanitized name would be krknuser-ci-bot exists,
	// but no KrknMCPClient named ci-bot does. The mcpClient principal must NOT
	// resolve to the human user's groups.
	user := &krknv1alpha1.KrknUser{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "krknuser-ci-bot",
			Namespace: "default",
			Labels:    map[string]string{"group.krkn.krkn-chaos.dev/sre": "true"},
		},
	}
	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "sre", Namespace: "default"},
		Spec:       krknv1alpha1.KrknUserGroupSpec{Name: "sre"},
	}

	c := fakeclient.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(user, group).Build()
	_, err := GetUserGroups(context.Background(), c, "mcpclient:ci-bot", "default")
	if err == nil {
		t.Fatal("GetUserGroups(mcpClient with no mcpClient CR) returned nil error, want error")
	}
}

func TestSanitizeUserIDForLabel_MCPClient(t *testing.T) {
	got, err := SanitizeUserIDForLabel("mcpclient:ci-bot")
	if err != nil {
		t.Fatalf("SanitizeUserIDForLabel(mcpclient:ci-bot) failed: %v", err)
	}
	if got != "mcpclient.ci-bot" {
		t.Errorf("got %q, want mcpclient.ci-bot", got)
	}

	got, err = SanitizeUserIDForLabel("ci@bot")
	if err != nil {
		t.Fatalf("SanitizeUserIDForLabel(ci@bot) failed: %v", err)
	}
	if got != "ci-bot" {
		t.Errorf("got %q, want ci-bot (email behavior unchanged)", got)
	}

	if _, err := SanitizeUserIDForLabel("mcpclient:BAD"); err == nil {
		t.Error("SanitizeUserIDForLabel(mcpclient:BAD) returned nil error, want error")
	}
}

func TestHasClusterPermission_MCPClient(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = krknv1alpha1.AddToScheme(scheme)

	mcpClient := &krknv1alpha1.KrknMCPClient{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ci-bot",
			Namespace: "default",
			Labels:    map[string]string{"group.krkn.krkn-chaos.dev/sre": "true"},
		},
	}
	group := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "sre", Namespace: "default"},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			Name: "sre",
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://api.a:6443": {Actions: []string{"view", "run"}},
			},
		},
	}

	c := fakeclient.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(mcpClient, group).Build()

	view, err := HasClusterPermission(context.Background(), c, "mcpclient:ci-bot", "default", "https://api.a:6443", ActionView)
	if err != nil {
		t.Fatalf("HasClusterPermission(view) failed: %v", err)
	}
	if !view {
		t.Error("view = false, want true")
	}
	cancel, err := HasClusterPermission(
		context.Background(), c, "mcpclient:ci-bot", "default", "https://api.a:6443", ActionCancel)
	if err != nil {
		t.Fatalf("HasClusterPermission(cancel) failed: %v", err)
	}
	if cancel {
		t.Error("cancel = true, want false")
	}
}
