# krkn-operator

![test](https://github.com/krkn-chaos/krkn-operator/actions/workflows/test.yml/badge.svg)
![pr-checks](https://github.com/krkn-chaos/krkn-operator/actions/workflows/pr-checks.yml/badge.svg)
![coverage](https://krkn-chaos.github.io/krkn-lib-docs/coverage_badge_krkn-operator.svg)

Kubernetes operator for chaos engineering built on the [krkn](https://github.com/krkn-chaos/krkn) framework. Orchestrates chaos scenarios across Kubernetes clusters through custom resource definitions (CRDs) and provides a REST API for programmatic access.

## Documentation

📖 **[Official Documentation](https://krkn-chaos.dev/docs/krkn-operator)**

Optional Keycloak OIDC login, provider configuration, group mapping, and the containerized integration test are described in the [Keycloak integration guide](docs/oidc-keycloak-poc.md).

### Operator release documentation snapshots

The Website repository keeps editable Operator docs in
`content/en/docs/krkn-operator/` and published snapshots in
`content/en/docs/krkn-operator/versions/<tag>/`. Production serves the snapshots;
the editable source is not published by itself.

We handle one Operator documentation release at a time. Finish that release's
docs and merge its Website snapshot PR before starting the next release's docs.

1. **Prepare the docs.** Authors update pages, images, videos, and navigation
   under `content/en/docs/krkn-operator/` in normal Website PRs. Use any branch
   names; the automation does not use source branch names or individual PR
   identities. Merge all docs PRs for this release before publishing the
   Operator release. Do not create a `versions/<tag>/` directory or a per-release
   metadata file. There is no Operator metadata PR or manual SHA/chart entry.
2. **Publish the Operator release and chart.** Create the stable Operator tag
   `vX.Y.Z` and publish its Helm chart through the normal Operator release
   process. After chart publication succeeds, the Operator workflow sends the
   Website an `operator-docs-release-ready` notification containing only
   `operator_tag: vX.Y.Z`. Only stable `vMAJOR.MINOR.PATCH` releases are
   captured; prereleases are skipped.
3. **Let the Website bot prepare the snapshot.** The Website receiver verifies
   the published stable release and chart, checks that chart version is
   `X.Y.Z` and its `appVersion` is `vX.Y.Z`, then pins current Website `main`.
   It captures the complete editable docs and supported assets from that exact
   commit into `content/en/docs/krkn-operator/versions/vX.Y.Z/`, records their
   integrity, pins installation instructions to chart `X.Y.Z`, and opens or
   updates a Website PR on `docs/operator-release/vX.Y.Z`. No one supplies a
   Website commit SHA or chart version manually. Duplicate notices for the
   same tag safely reuse the same snapshot and PR.
4. **Review and merge the Website snapshot PR.** Check its preview, pages,
   navigation, images/videos, install instructions, links, search, and print
   output. Auto-merge is disabled. Merging and deploying this PR publishes the
   version in the selector; existing unversioned links then forward to the
   newest published stable version. Versioned links stay pinned to their tag.
5. **Start the next release.** After this snapshot PR is merged, update the
   same editable source tree for the next Operator release.

If preparation fails because the release or chart is not available yet, fix
the reported prerequisite and rerun the Website's `Prepare Operator
documentation release PR` workflow with only the tag. The receiver retries
temporary publication delays. A failed preparation does not change the live
site.

To enable automation, first merge and deploy the Website receiver. Then
configure `DOC_SYNC_BOT_APP_ID` as a repository variable and
`DOC_SYNC_BOT_APP_PRIVATE_KEY` as a repository secret in both repositories.
Install the GitHub App on `krkn-chaos/website` with Contents and Pull requests
write permissions. The Operator notifier dispatches the tag; the Website
receiver uses the App to create its review PR. Never commit the private key or
use a personal access token fallback.

To correct an already published version, open a Website PR that edits that
version's archived files and updates its snapshot integrity record with a dated
correction and reason while preserving the original source provenance. If the
fix should also apply to future versions, make the same change in the editable
source tree.

## Quick Start

**Install:**
```bash
helm install krkn-operator oci://quay.io/krkn-chaos/charts/krkn-operator --version <version> \
  -n krkn-operator-system --create-namespace
```

**Upgrade:**
```bash
helm upgrade krkn-operator oci://quay.io/krkn-chaos/charts/krkn-operator --version <version> \
  -n krkn-operator-system
```

Helm installs CRDs from the chart on a fresh install but does not upgrade files
under `crds/`. During `helm upgrade`, a pre-upgrade hook snapshots legacy run
fields and creates a migration guard in the chart release namespace. While the
guard exists, run reconciliation pauses and the scenario and graph run creation
and mutation API endpoints return HTTP 503. Helm then rolls out the new operator. A
post-upgrade hook waits for that Deployment, synchronizes CRDs from `/crds`,
completes the saved migrations, and removes the guard.

The hook jobs use `POD_NAMESPACE` set from the chart namespace and the chart's
operator Deployment name. They run `/manager --stage-crd-migration` before the
rollout and `/manager --sync-crds --crd-dir=/crds` afterward. Their hook Role and
ClusterRole grant access to the namespace's run resources and migration
ConfigMap, plus the cluster-scoped CRDs. These hooks have a six-minute deadline;
both commands can be retried safely.

If the post-upgrade hook fails, the guard remains active so old controllers do
not reconcile resources against partially updated schemas. Fix the reported
cause and retry the same `helm upgrade`; the hooks resume from the saved
annotations. If the operator reports an individual run as blocked, inspect the
hook logs, restore the missing current-API scenario or graph identity (and a
registry name for private scenarios), then retry the upgrade. A blocked run
keeps its migration annotation until completion succeeds.

### OLM / OperatorHub bundles

Release automation publishes separate bundle images for generic Kubernetes and
OpenShift:

- `quay.io/krkn-chaos/krkn-operator-bundle:<version>` — Kubernetes bundle;
- `quay.io/krkn-chaos/krkn-operator-bundle-ocp:<version>` — OpenShift bundle.

The `1.0.x` bundles use the `stable-kubernetes` and `stable-ocp` channels
respectively. Later release lines use versioned channels, such as
`stable-kubernetes-1.1` and `stable-ocp-1.1`, so maintenance releases on one
line do not replace bundles from another line. A prerelease does not change the
package default channel; the first stable release of a newer line promotes its
versioned channel as the default, while maintenance releases on older lines do
not change it back.
Prerelease tags publish bundle images for testing but do not submit bundles to
the public Kubernetes or OpenShift catalogs.
The OLM bundle declares Kubernetes `1.19.0` as its minimum version, matching the
published compatibility matrix.

Local bundle rendering with `hack/olm/render-bundle.sh` requires Helm, Operator SDK,
yq, and Python 3. The renderer preserves scalar values, including CEL validation
expressions, while wrapping generated YAML to meet the catalog's 180-character
line limit.

For a disposable cluster with OLM installed, a published bundle can be tested
with:

```bash
operator-sdk run bundle \
  quay.io/krkn-chaos/krkn-operator-bundle:<version>
```

On OpenShift, use the `-ocp` repository. Route, Ingress, and Gateway resources
are intentionally not created by the bundle; expose the console using the
cluster administrator's preferred TLS and networking configuration.

When a release tag is pushed, the release workflow also prepares the OpenShift
Community Operators catalog submission and opens the catalog pull request. It
requires the `COMMUNITY_OPERATORS_FORK` repository variable (for example,
`<team-or-user>/community-operators-prod`) and a
`COMMUNITY_OPERATORS_TOKEN` secret with permission to push to that fork and
open pull requests against `redhat-openshift-ecosystem/community-operators-prod`.
OperatorHub remains responsible for validating and merging the catalog pull
request.

The same release workflow also prepares a Kubernetes bundle and opens a PR
against `k8s-operatorhub/community-operators` when the
`KUBERNETES_OPERATORS_FORK` repository variable and
`KUBERNETES_OPERATORS_TOKEN` secret are configured. Stable release submission
fails visibly when the fork is not configured.

📖 For configuration, usage, compatibility, and advanced installation options, see the official documentation.📖 For configuration, usage, compatibility, and advanced installation options, see the **[official documentation](https://krkn-chaos.gateway.scarf.sh/krkn-operator/docs?source=github)**.

**Uninstall:**
```bash
helm uninstall krkn-operator -n krkn-operator-system
```

CRDs remain after uninstall to protect custom resources. After removing any
custom resources you still need, remove the operator CRDs with:

```bash
kubectl delete crds -l app.kubernetes.io/name=krkn-operator
```

Upgrading an existing release applies this label to its CRDs so the selector
also matches CRDs created by earlier releases.

## Resiliency History API

The history API returns calculated resiliency scores for runs labeled with the
selected categories. Both endpoints require a bearer token. Users must be able
to view each category and each scored cluster; inaccessible cluster scores are
omitted.

### Query several categories and clusters

`POST /api/v2/resiliency-history` accepts non-empty `categories` and `clusters`
arrays. If cluster names are shared by multiple providers, optionally pass
`clusterProviders` to select the providers for each name. Omitting that field
includes every provider for each selected cluster name.

```bash
curl -sS -X POST https://<operator-host>/api/v2/resiliency-history \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
        "categories": ["resilience"],
        "clusters": ["cluster-a"],
        "clusterProviders": {"cluster-a": ["krkn-operator"]}
      }'
```

The response nests points under `clusters[clusterName][categoryName]` and
configuration groups under `configurationGroups[categoryName][groupId]`.
Each point includes `providerName`, `runId`, `runType`, `date`, `score`, and
`configurationGroupId`; the group entry describes the equivalent run
configuration. `baseline` is present when configured.

```json
{
  "clusters": {
    "cluster-a": {
      "resilience": [
        {
          "date": "2026-09-29T10:00:00Z",
          "providerName": "krkn-operator",
          "runId": "scenario-run-123",
          "runType": "scenario-runs",
          "score": 91.5,
          "configurationGroupId": "scenario-runs/scenario-run-123"
        }
      ]
    }
  },
  "configurationGroups": {
    "resilience": {
      "scenario-runs/scenario-run-123": {
        "runType": "scenario-runs",
        "representativeRunId": "scenario-run-123",
        "parameterProfileFingerprint": "…",
        "parameterProfileName": "default"
      }
    }
  }
}
```

### Query one category

`GET /api/v2/categories/{category}/resiliency-history` returns the same score
points for one category, grouped as `clusters[clusterName]`; each point's
`providerName` distinguishes same-named clusters owned by different providers.

Invalid filters return `400`, missing authentication returns `401`, category
access failures return `403`, a missing category returns `404`, and unexpected
server errors return `500`. See the
[official API documentation](https://krkn-chaos.dev/docs/krkn-operator) for
the full operator API reference.

## Telemetry Query API

Query chaos-run telemetry stored in Elasticsearch/OpenSearch through the operator's REST API. The request supplies the connection in one of two mutually exclusive ways:

- **Saved config (recommended):** the request references a previously saved Elasticsearch config by name (`configName`), and the operator resolves the credentials server-side from the backing Kubernetes Secret. No credentials are sent by the client.
- **Inline connection:** the request supplies the connection details, including `username` and `password`, directly in the request body (`inline`). These credentials are used only to service that single request and are **never persisted** — no Secret is created or updated. Inline destinations are subject to the destination policy (loopback, private, and metadata addresses are rejected) to guard against server-side request forgery, and always use default TLS verification against the system trust store (custom CA certificates and insecure-skip-TLS remain admin-only, saved-config settings).

In both modes credentials never leave the backend beyond the connection to the target cluster, and they are never returned in any API response.

**Endpoint:** `POST /api/v1/elasticsearch-query`

**Authentication:** Required. Send a valid bearer token: `Authorization: Bearer <token>`. Available to any authenticated user (no admin role required). Unauthenticated requests receive `401`.

**Prerequisite:** A saved Elasticsearch config must already exist (created via `POST /api/v1/elasticsearch-configs`, admin only) and must have a telemetry index configured. The query targets that config's telemetry index.

**Request body:**

| Field        | Type   | Required | Description |
|--------------|--------|----------|-------------|
| `configName` | string | yes      | Name of the saved Elasticsearch config to query. |
| `size`       | int    | no       | Max documents per page. Defaults to `50`; clamped to `500`. Negative values are rejected. |
| `page`       | int    | no       | 1-based page number. Values below `1` default to `1`. The offset is `(page-1)*size`; a page whose offset plus size exceeds the `10000` result window is rejected. |
| `startDate`  | string | no       | Inclusive lower bound on the run timestamp, `yyyy-MM-dd`. Defaults to 30 days ago. |
| `endDate`    | string | no       | Upper bound on the run timestamp, `yyyy-MM-dd`. Includes only the selected calendar day. Defaults to the current instant. |
| `filters`    | object | no       | Map of facet category to selected values. Keys must be known facet categories (`scenario_type`, `job_status`, `cloud_infrastructure`, `cloud_type`, `major_version`, `network_plugins`); unknown keys are rejected. Values within a category are OR-ed; categories are AND-ed. `job_status` values must be `"true"` or `"false"`. |
| `sortBy`     | string | no       | Table column to sort by. Must be one of `scenario_type`, `start_timestamp`, `end_timestamp`, `status`. Must be supplied together with `sortOrder`. |
| `sortOrder`  | string | no       | Sort direction: `asc` or `desc`. Must be supplied together with `sortBy`. |

When `sortBy`/`sortOrder` are omitted, results are sorted newest-first by timestamp. When supplied, results are sorted by the chosen mapped field before pagination. Scenario fields are multi-valued: Elasticsearch uses the minimum value for ascending order and maximum for descending order. `status` sorts on top-level `job_status`, which can differ from displayed status derived from scenario exit status. Supplying only one of `sortBy`/`sortOrder`, an unknown `sortBy`, or a `sortOrder` other than `asc`/`desc` returns `400`.

**Response `200` shape:**

```json
{
  "documents": [
    {
      "run_uuid": "…",
      "scenario_type": "pod_disruption_scenarios",
      "start_timestamp": 1735689600,
      "end_timestamp": 1735689900,
      "namespace": "openshift-kube-apiserver",
      "status": true,
      "metadata": {
        "kubernetes_objects_count": {"Pod": 701, "ConfigMap": 1064},
        "network_plugins": ["OVNKubernetes"],
        "total_node_count": 9,
        "cloud_infrastructure": "AWS",
        "cloud_type": "self-managed",
        "cluster_version": "4.19.0",
        "major_version": "4.19",
        "build_url": "https://example/1",
        "fips_enabled": false,
        "tag": "cr",
        "etcd_encryption_enabled": false,
        "ipsec_enabled": false,
        "node_summary_infos": [
          {
            "count": 3,
            "nodes_type": "master",
            "architecture": "amd64",
            "instance_type": "m5.2xlarge",
            "kernel_version": "5.14.0-570.51.1.el9_6.x86_64",
            "kubelet_version": "v1.33.5",
            "os_version": "Red Hat Enterprise Linux CoreOS 9.6.20250930-0 (Plow)"
          }
        ]
      },
      "scenarios": [
        {
          "scenario_type": "pod_disruption_scenarios",
          "start_timestamp": 1735689600,
          "end_timestamp": 1735689900,
          "exit_status": 0,
          "parameters": {"kill_count": 1},
          "affected_pods": [
            {
              "pod_name": "kube-apiserver-master-0",
              "namespace": "openshift-kube-apiserver",
              "total_recovery_time": 45.2,
              "pod_readiness_time": 42.1,
              "pod_rescheduling_time": 3.1
            }
          ]
        }
      ]
    }
  ],
  "total": 50,
  "stats": {
    "pass": 42,
    "fail": 8,
    "pass_percent": 84.0
  },
  "facets": {
    "job_status": [
      {"value": "true", "count": 42},
      {"value": "false", "count": 8}
    ],
    "cloud_infrastructure": [
      {"value": "AWS", "count": 30},
      {"value": "GCP", "count": 20}
    ]
  }
}
```

Each document includes run-level cluster/infrastructure metadata (`metadata`) and complete scenario details (`scenarios`). Optional fields are omitted when absent in source data.

**Document fields:**

| Field | Type | Description |
|-------|------|-------------|
| `run_uuid` | string | Unique identifier for this telemetry run. |
| `scenario_type` | string | Scenario type from run's first scenario (for table view compatibility). |
| `start_timestamp` | int64 | Start time from run's first scenario (Unix seconds, UTC). |
| `end_timestamp` | int64 | End time from run's first scenario (Unix seconds, UTC). |
| `namespace` | string | Namespace from run's first scenario. |
| `status` | bool | Run-level pass/fail status. |
| `metadata` | object | Run-level cluster/infrastructure details: object counts, network plugins, node summaries, cloud type, versions, security settings. Omitted when source document had no metadata. |
| `scenarios` | array | All scenarios executed in run. Each includes type, timestamps, exit status, raw parameters, and optional affected pod recovery timings. |

`total` is the count of documents matching the query across the whole matched window (all documents in range), not just the returned `page`. The client uses it to compute the page count; it equals `stats.pass` + `stats.fail` only when every matching document has `job_status` set (documents missing it count toward `total` but neither `pass` nor `fail`).

`stats` summarizes run-level pass/fail across the entire matched time window (all documents in range), not just the returned `size`-capped page. Fields:

| Field          | Type   | Description |
|----------------|--------|-------------|
| `pass`         | int    | Runs with `job_status` true in the matched window. |
| `fail`         | int    | Runs with `job_status` false in the matched window. |
| `pass_percent` | float  | `pass` / (`pass` + `fail`) as a percentage, `0`-`100`, rounded to 2 decimals; `0` when no runs matched. |

`facets` maps each filter category to the available values in the matched window (from a per-category terms aggregation), each with its document count. The UI populates the value multi-select from it. Because filters are applied in the query, facet counts narrow as filters are selected.

| Field   | Type   | Description |
|---------|--------|-------------|
| `value` | string | A selectable facet value. |
| `count` | int    | Documents in the matched window carrying that value. |

Each string category returns up to 100 values; `job_status` returns its two. When a category has more distinct values than were returned, its `facets` list is a prefix and the category is flagged in `facetsTruncated` (a map of category to `true`); the UI should fetch the remaining values rather than treat the dropdown as complete. `facetsTruncated` is omitted when every category's values fit.

**Errors:**

| Status | Meaning |
|--------|---------|
| `400`  | Invalid request body or validation failure: missing `configName`, negative `size`, a `page` whose offset exceeds the result window, an unknown `filters` category, an invalid `job_status` value, a malformed date, `startDate` after `endDate`, or an `endDate` in the future. |
| `401`  | Missing or invalid authentication token. |
| `404`  | The named Elasticsearch config does not exist. |
| `502`  | The upstream Elasticsearch cluster could not be reached or returned an error. The response carries a stable, sanitized message; detailed upstream diagnostics are logged server-side only. |

**Example request:**

```bash
curl -sS -X POST https://<operator-host>/api/v1/elasticsearch-query \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
        "configName": "prod-es",
        "size": 25,
        "startDate": "2026-08-01",
        "endDate": "2026-08-26",
        "sortBy": "start_timestamp",
        "sortOrder": "desc"
      }'
```

## Alerts Query API

Query alert documents from the `alertsIndex` configured on a saved Elasticsearch config. The operator resolves the config's credentials and alerts index server-side; alert sources are redacted before they are returned.

**Endpoint:** `POST /api/v1/elasticsearch-alerts-query`

**Authentication:** Required. Send `Authorization: Bearer <token>`. The named config must be public, accessible through the user's group, or queried by an administrator.

**Request body:**

```json
{
  "configName": "prod-es",
  "size": 50,
  "startDate": "2026-08-01",
  "endDate": "2026-08-26",
  "filters": [
    {"key": "phase", "value": "during"},
    {"key": "alertname", "value": "APIDown"}
  ],
  "sortBy": "severity",
  "sortOrder": "desc"
}
```

`size` defaults to `50` and is capped at `500`. Date bounds use `yyyy-MM-dd` and filter the alert index's `created_at` field.

Optional `filters` is an AND-ed list of case-insensitive substring matches. Allowed keys are `run_uuid`, `severity`, `phase`, and `alertname`; an empty value matches documents where that field exists. Filters apply before sorting and the `size` limit, so sorting with active filters returns the top matching alerts rather than the top unfiltered alerts.

Optional `sortBy`/`sortOrder` sort the results. `sortBy` must be one of `uuid`, `phase`, `created_at`, `severity`; `sortOrder` must be `asc` or `desc`. The two must be supplied together. When omitted, results are sorted newest-first by `created_at`. Supplying only one, an unknown `sortBy`, or an invalid `sortOrder` returns `400`.

If the selected saved config does not define an `alertsIndex`, the endpoint returns `400` with `error: "configuration_error"`; no Elasticsearch request is made. Elasticsearch connectivity or query failures return `502` with `error: "upstream_error"`.

**Example:**

```bash
curl -sS -X POST https://<operator-host>/api/v1/elasticsearch-alerts-query \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"configName":"prod-es","size":50,"startDate":"2026-08-01","endDate":"2026-08-26","sortBy":"severity","sortOrder":"desc"}'
```

The complete request and response schema is available through the generated Swagger documentation at `/api/swagger/index.html`.

### Scenario File Parameter Mount Paths

Scenario detail and global-parameter responses include `mount_path` for file-type parameters. It
identifies the absolute path where the uploaded file must be mounted in the scenario container.
Clients should preserve this value as `mountPath` when submitting the file in a scenario run request.

For example, the `resiliency-file` global parameter is described as:

```json
{
  "name": "resiliency-file",
  "variable": "RESILIENCY_FILE",
  "type": "file",
  "mount_path": "/home/krkn/resiliency-file.yaml"
}
```

## Krkn-AI Operator API

Krkn-AI supports discovery, configuration validation, optimization runs,
results, and live logs. It is optional and disabled by default:

- **Helm:** set `krknAI.enabled=true`.
- **OLM:** set `KRKNAI_ENABLED=true` in the Subscription's `spec.config.env`.

REST endpoints are under `/api/v1/krkn-ai` and require authentication and
appropriate target permissions. The status endpoint reports enablement, not
readiness. Disabling Krkn-AI pauses reconciliation; existing runs and artifacts
are retained until AI is enabled again. REST run creation is rejected while AI
is disabled. Where the `KrknAIRun` CRD is installed, direct Kubernetes
submissions remain stored without reconciliation and may start when AI is
enabled again, so remove pending runs before re-enabling if they should not
execute. Run finalizers cannot complete while the feature is disabled, so delete
runs before disabling or re-enable AI before deleting them. Old completed target
requests are retained by default while AI is disabled. Set
`krknAI.cleanupOldTargetRequestsWhenDisabled=true` only when you have confirmed
no retained run depends on those requests.

See [OpenShift OLM quickstart](docs/olm-openshift-krkn-ai.md) for installation
and `/api/swagger/index.html` on the operator for REST endpoint schemas.

## Ecosystem

See [DEPLOYMENT.md](DEPLOYMENT.md) for full installation options and configuration.
## Running Locally

The operator requires three components running concurrently: the Python gRPC data provider, the Go operator, and (optionally) the React console.

### Prerequisites

- Go 1.21+
- Python 3.11+
- `kubectl` connected to a Kubernetes cluster
- `helm` (used by `start_operator.sh` to render RBAC resources from the Helm chart)
- Node.js 18+ (only if running the console)

### 1. Start the gRPC data provider

```bash
cd krkn-operator-data-provider

# First-time setup
python3.11 -m venv venv-dev
source venv-dev/bin/activate
pip install --upgrade pip
pip install grpcio>=1.60.0 grpcio-tools>=1.60.0
pip install git+https://github.com/krkn-chaos/krkn-lib.git@init_from_string

# Start the server (listens on :50051)
python server.py
```

Keep this terminal open. See [krkn-operator-data-provider/RUN_LOCALLY.md](krkn-operator-data-provider/RUN_LOCALLY.md) for more detail.

### 2. Run the operator

In a new terminal:

```bash
cd krkn-operator

export GRPC_SERVER_ADDR=localhost:50051
make run
```

The REST API is available at `http://localhost:8080`.

Authenticated users can read installed component versions at
`GET /api/v1/components`. The response contains a `components` map keyed by
component name. Each entry provides a `version` and a list of named components
with descriptions. For example:

```json
{
  "components": {
    "krkn-operator": {
      "version": "v1.1.0-rc4",
      "components": [
        {"component": "rest-api", "description": "REST API used by the Krkn operator console and integrations"}
      ]
    }
  }
}
```

Each operator publishes its own namespaced `KrknComponent` resource. Builds
from a Git tag write that tag unchanged into the embedded `cmd/component.json`
before compilation. The Docker builder and local `make build`/`make run` use
`jq` on a build-only copy, leaving the tracked development manifest at `0.0.0`.
The runtime reads its version only from the embedded JSON.



Alternatively, use the helper script which also installs CRDs, service account and builds the binary:

```bash
./start_operator.sh
```

This script automatically:
- Checks cluster connectivity
- Creates or uses the target namespace (defaults to `krkn-operator-system`, override with `KRKN_NAMESPACE=my-ns`)
- Installs CRDs
- Provisions a `ServiceAccount` and least-privilege `ClusterRole` for scenario execution (pod chaos, node operations, discovery)
- On OpenShift, grants the `anyuid` Security Context Constraint (required for UID 1001)
- Builds and starts the operator

**Requirements:** Your kubeconfig user must have permission to create RBAC bindings and CRDs.

### 3. Create an admin user and log in

```bash
# Register the first user (must use role "admin")
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"userId":"admin@local.dev","password":"Admin1234!","name":"Admin","surname":"User","role":"admin"}'

# Log in
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"userId":"admin@local.dev","password":"Admin1234!"}'

export TOKEN="<paste-token-here>"
```

### 4. (Optional) Run the web console

See the [krkn-operator-console README](https://github.com/krkn-chaos/krkn-operator-console#running-locally) for setup. The console proxies `/api` to `http://localhost:8080` automatically.

### Architecture overview

```
krkn-operator-data-provider  (Python, :50051)
  ↑ gRPC
krkn-operator                (Go,     :8080 REST API)
  ↑ HTTP
krkn-operator-console        (React,  :3000)
```

For terminal API details and troubleshooting see [QUICKSTART_TERMINAL_API.md](QUICKSTART_TERMINAL_API.md).

## API compatibility notes

### Retry limits

Scenario and graph creation requests accept an optional `maxRetries` integer. It
is the number of retries after the initial attempt and defaults to `3` when the
field is omitted. Set it to `0` to disable retries. Negative values are invalid
and return HTTP `400` with an error code of `bad_request`.

For scenario runs, `POST /api/v1/scenarios/run` returns the applied limit as
`maxRetries`. For graph runs, `POST /api/v1/graphruns` returns it in the run
specification as `spec.maxRetries`; job status responses also expose the limit
as `maxRetries` alongside `retryCount`.

The replay endpoints preserve the configured retry value, including `0`:

- `GET /api/v1/scenarios/run/{scenarioRunName}/config`
- `GET /api/v1/graphruns/{graphRunName}/config`

Example scenario request:

```json
{
  "targetRequestId": "target-request-id",
  "targetClusters": {"provider": ["cluster"]},
  "scenario": {"name": "pod-delete", "private": false},
  "maxRetries": 0,
  "duration": "30m"
}
```

### Scenario execution deadline (`duration`)

`POST /api/v1/scenarios/run` (and `KrknScenarioRunSpec.duration`) accepts an
optional `duration` Go duration string (such as `"30s"`, `"5m"`, or `"1h30m"`).
When omitted or empty, scenario pods run without an execution deadline. When
specified, it is converted to `PodSpec.ActiveDeadlineSeconds`. Invalid syntax,
non-positive values (`<= 0`), sub-second values (`< 1s`), and fractional-second
values (such as `"1.5s"` or `"1500ms"`) are rejected with HTTP `400` (`bad_request`)
on `POST /api/v1/scenarios/run` (or `FailureReason: "InvalidDuration"` on direct
CRs). Pods terminated by Kubernetes for exceeding `activeDeadlineSeconds` fail
with `FailureReason: "DeadlineExceeded"` without retry.

Scenario run requests identify the scenario rather than supplying an executable
image. The operator resolves the image from the scenario name and selected
registry:

```json
{
  "targetRequestId": "target-request-id",
  "targetClusters": {"provider": ["cluster"]},
  "scenario": {
    "name": "pod-delete",
    "private": false
  }
}
```

For a saved private registry, set `private` to `true` and include its
`registryName`. Direct image references are not accepted.

### Graph node resiliency weights

Graph runs accept an optional `resiliencyWeight` on each node in the `graph`
object. It is a positive multiplier for that scenario's contribution to the
cluster resiliency score; omitted or legacy nodes use `1`.

```json
{
  "graph": {
    "pod-delete": {
      "scenario": {"name": "pod-delete", "private": false},
      "resiliencyWeight": 2.0
    },
    "pod-disruption": {
      "scenario": {"name": "pod-disruption", "private": false},
      "depends_on": "pod-delete"
    }
  }
}
```

When resiliency scoring is enabled, the final score for a cluster is the
weighted average of the completed node scores:
`sum(node score * resiliencyWeight) / sum(resiliencyWeight)`.

### Log streaming

The WebSocket log endpoint
(`/api/v1/scenarios/run/{name}/jobs/{jobID}/logs`) filters out base64-encoded
report payloads (HTML and PDF) that are embedded in pod output between
`===KRKN_REPORT_*_START===` / `===KRKN_REPORT_*_END===` markers. Clients
receive only human-readable log lines. The operator controller still reads
the full unfiltered logs to extract and store reports.

Authenticated users can read the image-signature verification setting at
`GET /api/v1/operator/signature-verification`. Administrators can update it
with `PATCH` and a required boolean body, for example
`{"enabled":false}`. Image verification remains observable when enforcement
is disabled; only the enforcement result is ignored.

## Backup and Restore

Administrators can back up and restore operator-managed configuration from the
Backup & Restore tab for disaster recovery and cross-cluster migration.

Programmatic clients use the admin-only `/api/v1/backup`, `/api/v1/restore`,
and `/api/v1/restore/url` endpoints. Send the passphrase as a Base64-encoded
`X-Backup-Passphrase` header and use HTTPS; Base64 only encodes the value and
does not encrypt it. Plaintext backup or restore requires the explicit
`X-Backup-Allow-Unencrypted: true` header.

For example, start an encrypted restore from a remote HTTPS archive with:

```bash
curl -X POST https://operator.example.com/api/v1/restore/url \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "X-Backup-Passphrase: <base64-passphrase>" \
  --data '{"url":"https://storage.example.com/krkn-backup.tar.gz.enc"}'
```

Remote restore accepts HTTPS URLs or configured-bucket `s3://` references;
embedded URL credentials and fragments are rejected. Treat presigned URLs and
backup archives as sensitive bearer data.

Backups include users, groups, categories, targets, completed/failed/partially
failed scenario and graph run history (with preserved status), selected Secrets,
cloud credentials, Elasticsearch configurations, private registries, workflow
templates, generated reports, and provider registrations. Active runs and
unrelated runtime state are excluded. The JWT signing Secret is excluded.
Provider registrations are backed up for inventory but are not restored to the
destination; standalone krknctl warns and skips provider settings, while the
operator integration can migrate compatible provider settings. Backup archives
contain sensitive data and must be stored securely.

**To download a backup:** Click **Download Backup**. Encryption is enabled by
default. Enter a passphrase of 15–1024 characters to download an encrypted
`.tar.gz.enc` archive. Spaces and Unicode are allowed. To intentionally create
a plaintext `.tar.gz` archive, uncheck encryption and acknowledge the warning;
only use this for an approved, trusted destination.

To store a backup directly on an HTTPS file-server or presigned PUT URL, enter
the optional **Remote backup upload URL**. The operator uploads the archive with
HTTPS `PUT` and does not send it through the browser. For safety, the URL host
must be listed exactly in the operator's comma-separated
`KRKN_BACKUP_UPLOAD_ALLOWED_HOSTS` environment variable; embedded URL
credentials, fragments, and plaintext HTTP URLs are rejected. A destination
intended for later remote restore must also allow `GET` for the stored object.
Treat a signed URL as a secret; query parameters are accepted for presigned
uploads but are redacted from the API response and logs.

To use operator-managed S3 storage, set `KRKN_BACKUP_S3_BUCKET` and provide
credentials through the AWS SDK default credential chain (for example, a
workload identity or IAM role). Optional settings are
`KRKN_BACKUP_S3_PREFIX`, `KRKN_BACKUP_S3_REGION`, `KRKN_BACKUP_S3_ENDPOINT`,
`KRKN_BACKUP_S3_FORCE_PATH_STYLE`, `KRKN_BACKUP_S3_PRESIGN_TTL`, and
`KRKN_BACKUP_S3_KMS_KEY_ID`. Custom S3 endpoints must use HTTPS so AWS
credentials are not sent over plaintext transport. S3 uploads use server-side encryption; the
presigned download URL is short-lived (15 minutes by default). The console can also restore from an
HTTPS URL or an `s3://` object reference; S3 restore uses the configured
bucket and operator credentials.

The console enables local fallback by default: if an S3 upload fails after the
archive is created, the encrypted archive is streamed to the administrator and
the console shows a persistent warning. Administrators can disable this option
in **Advanced: remote backup upload**, or choose **Download locally (ignore
remote storage)** for a single backup. Programmatic clients can request the
same behavior with `X-Backup-Allow-Local-Fallback: true`, or bypass remote
storage with `X-Backup-Prefer-Local: true`.

**To restore a backup:** Click **Upload & Restore**, select a `.tar.gz` or
`.tar.gz.enc` archive, and confirm. Encrypted archives require the matching
passphrase. Plaintext archives are rejected by default; enable **Allow
unencrypted restore (unsafe)** only for a trusted plaintext archive. Restore
updates resources represented in the archive and creates missing resources. It
does not delete unrelated destination resources. Verify the archive and
destination namespace before proceeding.

Restore runs asynchronously. The console polls the restore job until it
completes or fails. Refresh the page after a successful restore if the restored
settings are not immediately visible.

**Limits:**

- Maximum archive size: 100 MiB; the restore HTTP request limit is 128 MiB,
  including multipart overhead
- Maximum active restore operations: 1
- Maximum tracked restore job records: 1000
- Restore job status is stored in memory and is lost when the operator restarts
- Without S3, backup archives are streamed directly to the administrator. With
  S3 enabled, archives are stored in the configured bucket
- A remote HTTPS upload URL is a per-request opt-in and takes precedence over
  configured S3 storage for that request

## License

Copyright 2025 krkn-chaos

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE) for details.
