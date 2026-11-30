# Run Dex locally for an operator login test

This disposable Podman/Docker Compose setup runs Dex with an OpenLDAP
connector. It seeds one test account in two groups so you can exercise Dex's
OIDC `groups` claim and the operator's manual group mapping.

The LDAP connection uses plain LDAP inside the Compose network and the sample
credentials below are intentionally simple. Keep this setup local; do not use
these settings for a shared or production environment. Dex's LDAP connector
documentation recommends TLS for real directories because it binds with the
user's password.

## Start and stop

From the operator checkout, run:

```sh
podman compose -f compose.dex.yaml up -d
podman compose -f compose.dex.yaml ps
podman compose -f compose.dex.yaml logs -f dex
```

Docker users can replace `podman compose` with `docker compose`. Dex is
published only on `127.0.0.1:5556`; LDAP is reachable only inside the Compose
network.

To stop while retaining Dex's SQLite data and the LDAP directory:

```sh
podman compose -f compose.dex.yaml down
```

To remove the test data and re-seed LDAP from scratch:

```sh
podman compose -f compose.dex.yaml down -v
```

## Configure the operator

In **Admin → Users & Groups → Identity management → Add provider**, enter:

| Setting | Value |
| --- | --- |
| Provider type | Dex |
| Provider ID | `dex-local` |
| Display name | `Dex local test` |
| Issuer URL | `http://127.0.0.1:5556/dex` |
| Client ID | `krkn-operator-dex` |
| Client secret | `krkn-operator-dex-local-secret` |
| Callback URL | `http://localhost:3000/api/v1/auth/oidc/dex-local/callback` |
| Group mapping method | Manual entry |
| Enabled | On |

Before starting the operator, set `KRKN_CONSOLE_URL=http://localhost:3000` in
its environment. The callback uses the browser-facing Vite development server,
which proxies `/api/` to the operator at `http://localhost:8080`. It is already
registered in the Dex client configuration. If the console uses another port
or hostname, use that same origin for `KRKN_CONSOLE_URL`, the callback in
`dex-local-test/config.yaml`, and the provider form. Keep the issuer hostname as
`127.0.0.1` so the browser and the local operator resolve the same issuer URL.

This sample assumes the operator backend runs on the same host as Podman. If
the operator runs inside a Kubernetes cluster, `localhost` will refer to the
operator pod; use a Dex URL reachable by both the browser and the operator,
then update the issuer and client callback accordingly.

## Sign in and map a group

1. Start the console on `http://localhost:3000`, then open its login page and
   choose **Dex local test**.
2. On the Dex login page, use `alice@example.org` / `alice-password`.
3. In **Identity management → Group mapping**, select `dex-local`.
4. Enter `krkn-ops` as the exact OIDC `groups` claim value, click **Map**, and
   choose the local Krkn group whose permissions Alice should receive.
5. Sign in as Alice again. The mapped local group's grants should now apply.

The seeded user is also in `krkn-observability`; you can map that claim value
to a second local group. Dex obtains these values from LDAP when the operator
requests the `groups` scope. Dex does not expose a connector-neutral API for
listing the LDAP groups, so the console intentionally uses manual entry.

If login fails, check `podman compose -f compose.dex.yaml logs dex ldap` and
confirm the issuer and callback URLs match exactly.
