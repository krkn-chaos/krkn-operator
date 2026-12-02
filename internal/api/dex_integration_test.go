//go:build integration

package api

import (
	"context"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr"
	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/groupauth"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	dexIntegrationImage  = "ghcr.io/dexidp/dex:v2.46.1"
	ldapIntegrationImage = "osixia/openldap:1.4.0"
	dexIntegrationClient = "krkn-login-integration"
	dexIntegrationSecret = "integration-dex-secret"
)

// TestDexOIDCIntegration exercises a real Dex LDAP login, the operator's
// authorization-code/PKCE callback, operator session issuance, and the groups
// claim used by local Krkn group mappings.
// Run with: KRKN_AUTH_TEST_RUNTIME=docker go test -tags=integration ./internal/api -run '^TestDexOIDCIntegration$' -count=1
func TestDexOIDCIntegration(t *testing.T) {
	log.SetLogger(logr.Discard())
	runtimeName := os.Getenv("KRKN_AUTH_TEST_RUNTIME")
	if runtimeName == "" {
		runtimeName = "podman"
	}
	if runtimeName != "podman" && runtimeName != "docker" {
		t.Fatalf("unsupported Dex test container runtime %q", runtimeName)
	}
	if _, err := exec.LookPath(runtimeName); err != nil {
		t.Fatalf("%s is required for the Dex integration test: %v", runtimeName, err)
	}

	const providerID = "integration-dex"
	const username = "alice@example.org"
	const password = "alice-password"
	loginPath := OIDCBasePath + "/" + providerID + "/login"
	callbackPath := OIDCBasePath + "/" + providerID + "/callback"

	var handler *Handler
	apiServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.OIDCRouter(w, r)
	}))
	defer apiServer.Close()

	issuer := startIntegrationDex(t, runtimeName, apiServer.URL+callbackPath)
	provider := identityProviderConfig{
		ID: providerID, Type: "dex", DisplayName: "Integration Dex",
		Issuer: issuer, ClientID: dexIntegrationClient, ClientSecret: dexIntegrationSecret,
		RedirectURL: apiServer.URL + callbackPath, Enabled: true, SessionEpoch: "integration-epoch",
	}

	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := krknv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	mappedGroup := &krknv1alpha1.KrknUserGroup{
		ObjectMeta: metav1.ObjectMeta{Name: "mapped-ops", Namespace: "default"},
		Spec: krknv1alpha1.KrknUserGroupSpec{
			ExternalGroups: []krknv1alpha1.ExternalGroupMapping{{Provider: providerID, Group: "krkn-ops"}},
			ClusterPermissions: map[string]krknv1alpha1.ClusterPermissionSet{
				"https://cluster.example": {Actions: []string{"view", "run"}},
			},
		},
	}
	k8s := fakeclient.NewClientBuilder().WithScheme(scheme).
		WithObjects(TestJWTSecret("default"), provider.secret("default"), mappedGroup).
		WithStatusSubresource(&krknv1alpha1.KrknUser{}).Build()
	manager, err := auth.NewTestSecretManager(k8s, "default")
	if err != nil {
		t.Fatal(err)
	}
	handler = NewHandler(assigningUIDClient{k8s}, nil, "default", "", manager, KrknAIServiceConfig{})
	defer handler.Shutdown()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := apiServer.Client()
	browser.Timeout = 30 * time.Second
	browser.Jar = jar
	browser.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if req.URL.String() == apiServer.URL+"/" {
			return http.ErrUseLastResponse
		}
		return nil
	}
	loginPage, err := browser.Get(apiServer.URL + loginPath)
	if err != nil {
		t.Fatal(err)
	}
	if loginPage.StatusCode != http.StatusOK {
		_ = loginPage.Body.Close()
		t.Fatalf("Dex login page returned HTTP %d", loginPage.StatusCode)
	}
	action, form := dexLoginForm(t, loginPage.Body, loginPage.Request.URL, username, password)
	_ = loginPage.Body.Close()
	callback, err := browser.PostForm(action, form)
	if err != nil {
		t.Fatal(err)
	}
	defer callback.Body.Close()
	if callback.Request.URL.Path != callbackPath || callback.StatusCode != http.StatusFound {
		body, _ := io.ReadAll(io.LimitReader(callback.Body, 512))
		t.Fatalf("Dex OIDC callback: path=%s status=%d body=%q", callback.Request.URL.Path, callback.StatusCode, body)
	}
	var session *http.Cookie
	for _, cookie := range callback.Cookies() {
		if cookie.Name == auth.SessionCookieName {
			session = cookie
		}
	}
	if session == nil || !session.Secure || !session.HttpOnly {
		t.Fatal("operator did not issue a secure browser session for Dex")
	}
	generator, err := manager.GetTokenGenerator()
	if err != nil {
		t.Fatal(err)
	}
	claims, err := generator.ValidateToken(session.Value)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Provider != providerID {
		t.Fatalf("session provider = %q, want %q", claims.Provider, providerID)
	}
	if len(claims.Groups) != 2 || !integrationContainsString(claims.Groups, "krkn-ops") ||
		!integrationContainsString(claims.Groups, "krkn-observability") {
		t.Fatalf("Dex groups scope was not reflected in the operator session: %v", claims.Groups)
	}
	ctx := context.WithValue(context.Background(), auth.UserClaimsKey, claims)
	localGroups, err := groupauth.GetUserGroups(ctx, k8s, claims.UserID, "default")
	if err != nil || len(localGroups) != 1 || localGroups[0].Name != "mapped-ops" ||
		!groupauth.CanPerformAction(localGroups, "https://cluster.example", groupauth.ActionRun) {
		t.Fatalf("Dex external group mapping failed: groups=%v err=%v", len(localGroups), err)
	}
	var provisioned krknv1alpha1.KrknUser
	if err := k8s.Get(ctx, client.ObjectKey{Name: sanitizeUsername(claims.UserID), Namespace: "default"}, &provisioned); err != nil {
		t.Fatal(err)
	}
	if provisioned.Spec.ExternalUsername != username || provisioned.Spec.ExternalEmail != username || !provisioned.Status.Active {
		t.Fatalf("Dex user was not provisioned as an active external account: username=%q email=%q active=%t",
			provisioned.Spec.ExternalUsername, provisioned.Spec.ExternalEmail, provisioned.Status.Active)
	}
}

func startIntegrationDex(t *testing.T, containerRuntime, callbackURL string) string {
	t.Helper()
	nameSuffix, err := randomURLValue()
	if err != nil {
		t.Fatal(err)
	}
	nameSuffix = nameSuffix[:12]
	networkName := "krkn-dex-it-" + nameSuffix
	networkOutput, err := exec.Command(containerRuntime, "network", "create", networkName).CombinedOutput()
	if err != nil {
		t.Fatalf("create Dex integration network: %v: %s", err, networkOutput)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if output, err := exec.CommandContext(ctx, containerRuntime, "network", "rm", networkName).CombinedOutput(); err != nil {
			t.Errorf("remove Dex integration network: %v: %s", err, output)
		}
	})

	tempDir := t.TempDir()
	seedPath := tempDir + "/seed.ldif"
	seed := `dn: ou=People,dc=example,dc=org
objectClass: top
objectClass: organizationalUnit
ou: People

dn: ou=Groups,dc=example,dc=org
objectClass: top
objectClass: organizationalUnit
ou: Groups

dn: uid=alice,ou=People,dc=example,dc=org
objectClass: top
objectClass: person
objectClass: organizationalPerson
objectClass: inetOrgPerson
cn: Alice Operator
sn: Operator
uid: alice
mail: alice@example.org
userPassword: alice-password

dn: cn=krkn-ops,ou=Groups,dc=example,dc=org
objectClass: top
objectClass: groupOfNames
cn: krkn-ops
member: uid=alice,ou=People,dc=example,dc=org

dn: cn=krkn-observability,ou=Groups,dc=example,dc=org
objectClass: top
objectClass: groupOfNames
cn: krkn-observability
member: uid=alice,ou=People,dc=example,dc=org
`
	if err := os.WriteFile(seedPath, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	ldapName := "krkn-dex-ldap-it-" + nameSuffix
	ldapImage := os.Getenv("KRKN_LDAP_TEST_IMAGE")
	if ldapImage == "" {
		ldapImage = ldapIntegrationImage
	}
	ldapArgs := []string{"run", "-d", "--name", ldapName, "--network", networkName, "--network-alias", "ldap",
		"-e", "LDAP_BASE_DN=dc=example,dc=org", "-e", "LDAP_ORGANISATION=Krkn integration test",
		"-e", "LDAP_DOMAIN=example.org", "-e", "LDAP_ADMIN_PASSWORD=admin", "-e", "LDAP_TLS_VERIFY_CLIENT=try",
		"-v", seedPath + ":/container/service/slapd/assets/config/bootstrap/ldif/custom/krkn.ldif:ro",
		ldapImage, "--copy-service"}
	if output, err := exec.Command(containerRuntime, ldapArgs...).CombinedOutput(); err != nil {
		t.Fatalf("start isolated OpenLDAP: %v: %s", err, output)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if output, err := exec.CommandContext(ctx, containerRuntime, "rm", "--force", ldapName).CombinedOutput(); err != nil {
			t.Errorf("remove isolated OpenLDAP: %v: %s", err, output)
		}
	})
	waitForIntegrationLDAP(t, containerRuntime, ldapName)

	port, err := reserveIntegrationPort()
	if err != nil {
		t.Fatal(err)
	}
	issuer := fmt.Sprintf("http://127.0.0.1:%d/dex", port)
	dexConfig := fmt.Sprintf(`issuer: %q

storage:
  type: memory

web:
  http: 0.0.0.0:5556

oauth2:
  skipApprovalScreen: true

connectors:
  - type: ldap
    id: ldap
    name: Integration LDAP
    config:
      host: ldap:389
      insecureNoSSL: true
      bindDN: cn=admin,dc=example,dc=org
      bindPW: admin
      usernamePrompt: Email address
      userSearch:
        baseDN: ou=People,dc=example,dc=org
        filter: "(objectClass=inetOrgPerson)"
        username: mail
        idAttr: DN
        emailAttr: mail
        nameAttr: cn
      groupSearch:
        baseDN: ou=Groups,dc=example,dc=org
        filter: "(objectClass=groupOfNames)"
        userMatchers:
          - userAttr: DN
            groupAttr: member
        nameAttr: cn

staticClients:
  - id: %q
    name: Krkn Operator integration test
    secret: %q
    redirectURIs:
      - %q
`, issuer, dexIntegrationClient, dexIntegrationSecret, callbackURL)
	dexConfigPath := tempDir + "/dex.yaml"
	if err := os.WriteFile(dexConfigPath, []byte(dexConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	dexName := "krkn-dex-it-" + nameSuffix
	dexImage := os.Getenv("KRKN_DEX_TEST_IMAGE")
	if dexImage == "" {
		dexImage = dexIntegrationImage
	}
	dexArgs := []string{"run", "-d", "--name", dexName, "--network", networkName,
		"-p", fmt.Sprintf("127.0.0.1:%d:5556", port),
		"-v", dexConfigPath + ":/etc/dex/config.yaml:ro", "--entrypoint", "/usr/local/bin/dex",
		dexImage, "serve", "/etc/dex/config.yaml"}
	if output, err := exec.Command(containerRuntime, dexArgs...).CombinedOutput(); err != nil {
		t.Fatalf("start isolated Dex: %v: %s", err, output)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if output, err := exec.CommandContext(ctx, containerRuntime, "rm", "--force", dexName).CombinedOutput(); err != nil {
			t.Errorf("remove isolated Dex: %v: %s", err, output)
		}
	})
	waitForIntegrationDex(t, containerRuntime, dexName, issuer)
	return issuer
}

func reserveIntegrationPort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("reserve Dex integration port: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		return 0, fmt.Errorf("release Dex integration port: %w", err)
	}
	return port, nil
}

func waitForIntegrationLDAP(t *testing.T, containerRuntime, containerName string) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	var lastOutput []byte
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		cmd := exec.CommandContext(ctx, containerRuntime, "exec", containerName, "ldapsearch", "-x",
			"-H", "ldap://localhost:389", "-D", "cn=admin,dc=example,dc=org", "-w", "admin",
			"-b", "uid=alice,ou=People,dc=example,dc=org", "-s", "base", "(objectClass=inetOrgPerson)")
		lastOutput, _ = cmd.CombinedOutput()
		cancel()
		if strings.Contains(string(lastOutput), "dn: uid=alice,ou=People,dc=example,dc=org") {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	logs, _ := exec.Command(containerRuntime, "logs", containerName).CombinedOutput()
	t.Fatalf("isolated OpenLDAP did not seed the integration user within 60 seconds: %s\ncontainer logs:\n%s", lastOutput, logs)
}

func waitForIntegrationDex(t *testing.T, containerRuntime, containerName, issuer string) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	client := &http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) {
		resp, err := client.Get(issuer + "/.well-known/openid-configuration")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	logs, _ := exec.Command(containerRuntime, "logs", containerName).CombinedOutput()
	t.Fatalf("isolated Dex did not become ready within 90 seconds at %s\ncontainer logs:\n%s", issuer, logs)
}

var (
	dexFormPattern   = regexp.MustCompile(`(?is)<form\b([^>]*)>(.*?)</form\s*>`)
	dexInputPattern  = regexp.MustCompile(`(?is)<input\b[^>]*>`)
	dexHTMLAttribute = regexp.MustCompile(`(?i)([a-z_:][a-z0-9_:.-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
)

func dexLoginForm(t *testing.T, body io.Reader, pageURL *url.URL, username, password string) (string, url.Values) {
	t.Helper()
	page, err := io.ReadAll(io.LimitReader(body, 1<<20))
	if err != nil {
		t.Fatal(err)
	}
	for _, formMatch := range dexFormPattern.FindAllSubmatch(page, -1) {
		attributes := parseDexHTMLAttributes(string(formMatch[1]))
		if method := strings.ToLower(attributes["method"]); method != "post" {
			continue
		}
		values := make(url.Values)
		hasUsername, hasPassword := false, false
		for _, input := range dexInputPattern.FindAllString(string(formMatch[2]), -1) {
			inputAttributes := parseDexHTMLAttributes(input)
			name := inputAttributes["name"]
			if name == "" {
				continue
			}
			switch strings.ToLower(inputAttributes["type"]) {
			case "hidden":
				values.Add(name, html.UnescapeString(inputAttributes["value"]))
			case "password":
				values.Set(name, password)
				hasPassword = true
			case "", "text", "email":
				values.Set(name, username)
				hasUsername = true
			}
		}
		if !hasUsername || !hasPassword || attributes["action"] == "" {
			continue
		}
		action, err := pageURL.Parse(html.UnescapeString(attributes["action"]))
		if err != nil {
			t.Fatal(err)
		}
		return action.String(), values
	}
	t.Fatalf("Dex username/password form not found in login page: %s", page)
	return "", nil
}

func parseDexHTMLAttributes(fragment string) map[string]string {
	attributes := make(map[string]string)
	for _, match := range dexHTMLAttribute.FindAllStringSubmatch(fragment, -1) {
		value := match[2]
		if value == "" {
			value = match[3]
		}
		if value == "" {
			value = match[4]
		}
		attributes[strings.ToLower(match[1])] = html.UnescapeString(value)
	}
	return attributes
}

func integrationContainsString(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}
