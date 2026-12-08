# Optional Keycloak OIDC authentication (operator POC)

This implementation adds Keycloak login to the **krkn-operator backend**. The companion `krkn-operator-console` implements provider discovery and OIDC login buttons. Neither component configures the Keycloak server or LDAP federation. Local password login and existing API Bearer JWTs remain available.

## Rollout order

Deploy a console release with OIDC login choices before enabling an external provider in the operator. The updated console keeps local password login available when an older operator returns 404 for `GET /api/v1/auth/providers`. Then deploy the operator, create the provider with `enabled: false`, and enable it only after both services are serving the same origin. Do not activate an environment-configured Keycloak provider before the console is updated. This sequence ensures external users see a working login choice when the provider becomes available.

## Identity provider management

An operator admin can create and manage multiple Keycloak instances without a new persistence service. Each configuration is an opaque Kubernetes Secret in the operator namespace. The immutable `id` identifies the instance in login URLs, user records, blocks, and group mappings; `type` is currently `keycloak`. The issuer is immutable after creation. To move to another realm, choose a new ID and create new mappings.

Admin API (requires an operator admin session or Bearer token):

```text
GET   /api/v1/identity-providers
POST  /api/v1/identity-providers
GET   /api/v1/identity-providers/{id}
PATCH /api/v1/identity-providers/{id}
DELETE /api/v1/identity-providers/{id}
GET   /api/v1/identity-providers/{id}/groups?search=ops&first=0&max=50
```

Create body example:

```json
{
  "id": "corp-keycloak",
  "type": "keycloak",
  "displayName": "Corporate Keycloak",
  "issuer": "https://id.example/realms/production",
  "clientId": "krkn-operator-login",
  "clientSecret": "<login-client-secret>",
  "redirectUrl": "https://operator.example/api/v1/auth/oidc/corp-keycloak/callback",
  "adminClientId": "krkn-operator-groups",
  "adminClientSecret": "<group-reader-secret>",
  "caCert": "-----BEGIN CERTIFICATE-----\n...\n-----END CERTIFICATE-----",
  "skipTLSVerify": false,
  "enabled": false,
  "agentTokensEnabled": false,
  "agentAudience": "krkn-operator"
}
```

`PATCH` accepts `displayName`, client IDs/secrets, `redirectUrl`, `caCert`, `skipTLSVerify`, `enabled`, `agentTokensEnabled`, and `agentAudience`; omitted secrets and CA certificates retain their existing values. Send an empty `caCert` to remove a configured CA. The additional PEM CA is added to the operator's system trust roots for OIDC discovery, token exchange, and group discovery. `skipTLSVerify` disables certificate and hostname verification for that provider; prefer a trusted CA and use this option only on a network you trust. Admin responses expose `hasCACert` and `skipTLSVerify`, but never return certificate or secret contents. Group discovery credentials are optional until group import is needed. A disabled provider disappears from the public login list, rejects new login/callback requests, and causes existing HTTP and WebSocket sessions from that provider to fail the live identity check. Every enable/disable transition rotates a private session epoch, so old sessions stay invalid after re-enabling; users must log in again.

`DELETE /api/v1/identity-providers/{id}` disables a Secret-backed provider, rotates its session epoch, clears its remote group mappings, then replaces its credentials with a hidden, credential-free tombstone. This ordering revokes sessions before cleanup, prevents new API group mappings while deletion is in progress, and makes retries safe after partial failures. `POST` may reuse the ID once cleanup has completed. User records and blacklist entries are retained. Deleting the `keycloak` Secret override is rejected with `409 environment_provider` when environment credentials would become active again.

Deletion returns `204` when complete, including when retrying a completed deletion; `404 not_found` when no provider exists; `409 environment_provider` when the configured provider is environment-backed or deleting an override would reactivate one; and `500 internal_error` if mapping cleanup or tombstone persistence fails. On a `500`, the provider remains disabled and marked for deletion; mappings may already have been removed, so retry the same DELETE request. The API serializes group mapping writes with provider deletion and verifies that no mappings remain before leaving the tombstone.

### Agent tokens

A provider can additionally issue tokens that the agent facade
(`/api/v1/agent/*`) accepts. Set `agentTokensEnabled` to `true` and
`agentAudience` to the audience those tokens must carry (for example
`krkn-operator`); enabling without an audience is rejected. Tokens are
verified against the provider's published JWKS with the same issuer, CA and
TLS settings as console login, so a token minted for another consumer of the
same provider is never accepted. The verified identity maps to the operator
user account exactly as console sign-in does, and the caller's krkn groups
come from the same external group mappings. The identity provider must
include the audience and a groups claim in the issued access tokens (in
Keycloak: an audience mapper and a group membership mapper on a client scope
requested by, or exchanged through, the relying party). Machine callers
without an identity provider continue to use opaque MCP client tokens; both
credential types are accepted side by side.

The public login-choice endpoint is `GET /api/v1/auth/providers`; it returns only enabled providers with `id`, `type`, `displayName`, and `loginUrl`. The companion console renders its "Log in with …" links from this response.

If a labelled provider Secret is malformed, the public list continues to return valid providers. The admin list includes its Secret name and validation reason in `invalidProviders` so the administrator can repair it without exposing credentials.

## Configuration

The previous environment-variable setup remains available as a read-only provider with ID `keycloak` when no Secret-backed provider with that ID exists. Supply client secrets through Kubernetes Secret references, for example using Helm `operator.extraEnv`. A Secret-backed `keycloak` configuration with the same issuer overrides it. New installations should use the admin API above.

| Variable | Purpose |
| --- | --- |
| `KEYCLOAK_ISSUER_URL` | Exact issuer, e.g. `https://id.example/realms/production` |
| `KEYCLOAK_OIDC_CLIENT_ID` | OIDC client for human login |
| `KEYCLOAK_OIDC_CLIENT_SECRET` | Secret for the confidential login client (required in this POC) |
| `KEYCLOAK_OIDC_REDIRECT_URL` | Exact callback URL ending in `/api/v1/auth/oidc/keycloak/callback` |
| `KEYCLOAK_ADMIN_CLIENT_ID` | Separate service client for group discovery |
| `KEYCLOAK_ADMIN_CLIENT_SECRET` | Service client secret with group read access |
| `WEBSOCKET_ALLOWED_ORIGINS` | Additional trusted console origins if different from the API host |

Example Helm values fragment (the Secret must already exist):

```yaml
operator:
  extraEnv:
    - name: KEYCLOAK_ISSUER_URL
      value: https://id.example/realms/production
    - name: KEYCLOAK_OIDC_CLIENT_ID
      value: krkn-operator-login
    - name: KEYCLOAK_OIDC_CLIENT_SECRET
      valueFrom:
        secretKeyRef:
          name: krkn-keycloak-clients
          key: oidc-client-secret
    - name: KEYCLOAK_OIDC_REDIRECT_URL
      value: https://operator.example/api/v1/auth/oidc/keycloak/callback
    - name: KEYCLOAK_ADMIN_CLIENT_ID
      value: krkn-operator-groups
    - name: KEYCLOAK_ADMIN_CLIENT_SECRET
      valueFrom:
        secretKeyRef:
          name: krkn-keycloak-clients
          key: admin-client-secret
```

The Keycloak login client must emit the user's groups in the ID token's `groups` claim as **full paths**, such as `/Engineering/Ops`. The Admin API must expose the same paths. The separate service client needs read access to realm groups. The operator does not need access to any LDAP server behind Keycloak.

The authorization endpoint returned by OIDC discovery must use the same scheme, host, and port as the configured issuer. The operator rejects cross-origin login redirects before sending browser state or PKCE parameters.

Operator Settings backups include identity-provider and OIDC-block Secrets. Restoring an archive preserves provider credentials and blocked identities; protect the archive as credential-bearing data.

## Containerized integration test

With Podman running, execute this from the operator repository root:

```sh
go test -tags=integration ./internal/api -run '^TestKeycloakOIDCIntegration$' -count=1 -v
```

The test uses a disposable `quay.io/keycloak/keycloak:26.8.2` container on an automatically assigned loopback port. It creates its own realm, confidential login client, read-only group client, groups mapper, group and user. It then completes the real Authorization Code + PKCE flow against the operator OIDC handlers, checks the operator session and external group mapping, and queries the Keycloak Admin API for the group. The container is removed when the test ends. The normal `go test ./internal/api` suite does not start Keycloak. The PR workflow runs this integration test with Docker; locally it defaults to Podman. Set `KRKN_KEYCLOAK_TEST_RUNTIME=docker` to use Docker locally or `KRKN_KEYCLOAK_TEST_IMAGE` to use another compatible image.

## Login and sessions

- `GET /api/v1/auth/oidc/{id}/login` starts Authorization Code + PKCE, state, and nonce for the configured instance. The login state is bound to that provider ID.
- `GET /api/v1/auth/oidc/{id}/callback` exchanges the code, verifies the ID token, creates a local `KrknUser` record on first login, records `lastLogin`, and issues an operator session cookie. The browser does not receive Keycloak tokens.
- `POST /api/v1/auth/login` still returns the existing Bearer JWT and now also sets a browser session cookie.
- `GET /api/v1/auth/session` returns the current principal, local `mappedGroups` IDs, and a CSRF token. An external user with an empty `mappedGroups` array has no mapped group grants; the console can show its empty state. Browser requests using the cookie must send `X-CSRF-Token` with that value for methods other than GET, HEAD, and OPTIONS. Bearer requests are unchanged.
- `POST /api/v1/auth/logout` clears the browser cookie; this is not a server-side revocation of a copied token.

The cookie is `HttpOnly`, `Secure`, `SameSite=Lax`, signed with the existing operator JWT key, and valid for eight hours. HTTPS is required for browser use. There is no new session database. External sessions include the account's Kubernetes UID so deleting and recreating the account invalidates old sessions.

An OIDC `KrknUser` has `spec.authProvider`, `spec.externalIssuer`, `spec.externalSubject`, and display-only username/email snapshots. It has no password Secret and receives only the `user` role. Its `userId` is a deterministic hash of provider, issuer, and subject; matching by email is forbidden.

## Groups and permissions

`KrknUserGroup.spec.externalGroups` accepts multiple `{provider, group, groupId}` entries. `provider` is the immutable configuration ID, not the product type; `group` is an exact groups-claim value (a full Keycloak path); `groupId` is optional remote metadata for display and rename diagnostics. Authorization compares provider ID and claim value together. For example, `/Ops` from `corp-keycloak` cannot satisfy a mapping for `partner-keycloak`. A matching external group grants that local group's cluster permissions. Unmapped groups grant nothing. Local users continue to obtain group memberships from their `KrknUser` labels. A mapping edit is evaluated on the next request; a Keycloak membership change requires a fresh login because group claims are in the session.

For a multi-cluster scenario run, `view` on one cluster exposes the shared run configuration and only that cluster's job details. Replay is atomic across the original targets: `GET /api/v1/scenarios/run/{name}/config?intent=replay` returns the configuration only when the caller can view the run and has `run` on every original target. A missing target URL or permission returns `403`. The console checks this when opening the run actions menu and checks again before entering the replay wizard. `POST /api/v1/scenarios/run` independently validates `run` on every selected cluster.

The group API's `memberCount` still counts local KrknUser label assignments only; remote membership is not persisted in the operator.

Admin-only discovery endpoint:

```text
GET /api/v1/identity-providers/corp-keycloak/groups?search=ops&first=0&max=50
```

It returns `groups[]` with provider ID, Keycloak group ID, path, and `claimValue` (the path to save as `group`). `nextFirst` is the next Keycloak root-group offset, and `hasMore` indicates whether another root page may exist; clients must not use the flattened `groups[]` length as an offset because it includes subgroups. It uses separate service-account credentials and propagates provider failures as `502`. `pkg/identity.GroupDirectory` is the public provider adapter contract, with optional `pkg/identity.PagedGroupDirectory` for provider-native cursors; `pkg/identity.OIDCAuthenticator` is the public login contract. A Dex implementation can use the generic OIDC client for login and provide its own group directory adapter.

## Per-user controls and blacklist

An admin can set `active=false` through the existing user PATCH endpoint. The operator checks the active state on every external HTTP request; an inactive account cannot use an existing cookie.

`GET /api/v1/users?authProvider={id}` lists current accounts for one provider, including username/email snapshots, active state and last login. Deleted accounts are absent; no historical login database is maintained.

- `DELETE /api/v1/users/{userId}` removes the account. A later valid OIDC login may create a new record. The old session remains invalid because the Kubernetes UID changes.
- `DELETE /api/v1/users/{userId}?blacklist=true` first writes a per-identity Kubernetes Secret, then deletes the account. If writing the block fails, deletion does not start. A block also prevents first-login provisioning and invalidates existing sessions.
- `GET /api/v1/identity-blocks?authProvider={id}` lists blocked identities for admins, optionally filtered by provider ID, including the saved username/email snapshot.
- `DELETE /api/v1/identity-blocks/{id}` removes a block. Only an admin can do this.

The block key is the exact `{provider, issuer, sub}` tuple. Username and email are display metadata and never participate in authorization. A Keycloak account recreated with a different `sub` is a different identity and is not covered by the old block.

Cookie WebSockets require a trusted `Origin` and use the same account/block check at handshake. Active v2 sockets recheck before messages and pings; log sockets recheck every five seconds and close when blocked. Existing Bearer-subprotocol WebSocket clients retain their previous behavior.

## Current POC limits

The Keycloak login buttons, group explorer, blacklist view, and unmapped-groups empty state are implemented in [console PR #200](https://github.com/krkn-chaos/krkn-operator-console/pull/200). Deploy that console change with this operator change before enabling an OIDC provider: an older password-only console cannot sign in external accounts. Local password login remains available during the transition. The integration test uses a disposable Keycloak container; a production Keycloak deployment has not been exercised.
