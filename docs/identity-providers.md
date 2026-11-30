# OIDC identity providers

The operator supports multiple OIDC identity providers through one login and
session flow. Provider instances are configured independently with an issuer,
client credentials, a callback URL, and optional TLS settings. The operator
validates the issuer metadata and ID token, then issues its own browser session
cookie. Provider access tokens are not used as operator API credentials. The
operator uses `given_name` and `family_name` when supplied; if the provider only
returns the OIDC `name` claim, it treats the last word as the surname for display.
The stable OIDC subject-derived user ID remains the authorization identifier.

After successful login, the callback redirects to the operator root by default,
which is appropriate when the console is served from the same origin. If the
console is served separately, set `KRKN_CONSOLE_URL` to its HTTPS base URL. In a
local VS Code run, the launch configuration points this to `http://localhost:3000`.
The Helm chart exposes the setting as `auth.consoleURL`.

Each provider has an immutable operator ID. External group mappings use this ID
alongside the exact value of the OIDC `groups` claim, so groups with the same
name from different providers remain separate. Mapping a remote claim value to
a local group grants that local group's permissions to users whose verified
OIDC token contains the value.

## Group mapping methods

All supported providers can use manual mapping. Enter the exact string present
in the provider's `groups` claim, including any path prefix or connector-specific
format, and map it to a local Krkn group.

Keycloak also supports the optional native group explorer. It uses a separate
Keycloak service client to list realm groups. The explorer's `claimValue` must
match the value emitted in the user's token. Existing Keycloak configurations
with service-client credentials retain the explorer behavior. New providers
default to manual mapping.

## Dex

Dex is an OIDC identity provider and connector broker. Configure the operator
with the issuer URL published by Dex, the client ID and secret registered in
Dex, and this exact callback URL:

```text
https://<operator-host>/api/v1/auth/oidc/<provider-id>/callback
```

The Dex client must allow that callback URI. During login the operator requests
the OIDC `groups` scope in addition to `openid`, `profile`, and `email`; Dex
returns the authenticated user's group values in the ID token when the selected
connector can supply them. The operator uses those claim values for access
mapping.

The equivalent provider configuration uses `type: "dex"` and
`groupDiscoveryMode: "manual"`; provide `issuer`, `clientId`, `clientSecret`,
and `redirectUrl` using the values above. Do not configure Keycloak admin-client
credentials for Dex.

Dex does not expose a connector-neutral API for listing every group in its
backing directory. Its management API does not provide a universal group
catalog, and connector group support varies. Therefore Dex uses manual group
mapping: an administrator obtains the exact claim value from the connector or
a user's ID token and enters it in Identity management. There are no Dex
service-account fields or remote group explorer in the operator UI.

If a connector does not return groups for an authenticated user, the operator
has no group value to map for that user. Configure group claims in the
underlying connector and verify the resulting `groups` claim before relying on
group-based grants.

## Keycloak

Keycloak can use manual mapping without a separate group-reader client. Select
**Manual entry** and enter the exact group path emitted in the `groups` claim.
This is the simplest configuration and uses the same operator OIDC client as
login.

To browse realm groups in the console, select **Native group explorer** and
configure a separate confidential Keycloak client with service-account roles
that allow reading users and groups. These credentials are used only by the
operator's Keycloak directory adapter; they are not sent to the browser. Keep
the login client and group-reader client separate and grant the reader only the
permissions needed for group listing.

## Adding another OIDC provider

Provider-specific behavior should be limited to configuration and claim/scope
adaptation. Implementations should reuse the shared Authorization Code + PKCE
flow, ID-token verification, operator cookie session, provider-scoped group
mapping, and the public `identity.OIDCAuthenticator` contract. Add a group
directory only when that provider offers a stable API that can list the same
values its tokens emit; otherwise use manual mapping.
