# Krkn-Operator Roadmap

**Updated:** 2026-12-21
**Cadence:** Release 1 on 2026-08-18, then 9-week cycles

---

## Release 1 — 2026-08-18
**Theme: Elasticsearch, Rerun, Workflow Templates**

| Issue | Summary | GitHub |
|-------|---------|--------|
| ✅ Save Elasticsearch details in admin view | Store ES connection config in the admin panel | [krkn-operator-console#45](https://github.com/krkn-chaos/krkn-operator-console/issues/45) |
| ✅ Replay scenario (rerunning) | Re-trigger a completed or failed scenario run | [krkn-operator-console#46](https://github.com/krkn-chaos/krkn-operator-console/issues/46) |
| Duplicate a failed run for re-run with edits | Clone a run's config and allow edits before re-submitting | [krkn-operator-console#9](https://github.com/krkn-chaos/krkn-operator-console/issues/9) |
|  ✅ Create savable workflow templates | Save a workflow configuration as a reusable template | [krkn-operator-console#47](https://github.com/krkn-chaos/krkn-operator-console/issues/47) |
| ✅ Allow custom name/tag on Scenario Runs | Let users label runs for easier identification | [krkn-operator-console#7](https://github.com/krkn-chaos/krkn-operator-console/issues/7) |
| ✅ Download logs as HTML/PDF/JSON | Export run logs in multiple formats | [krkn-operator-console#48](https://github.com/krkn-chaos/krkn-operator-console/issues/48) |
| ✅ Cluster proxy support in ACM/OCM | Support HTTP/HTTPS proxy for ACM-managed clusters | [krkn-operator#34](https://github.com/krkn-chaos/krkn-operator/issues/34) |
| ✅ Per-node resiliency score in graph scenario summary | Break down resiliency scores at the node level | [krkn-operator-console#49](https://github.com/krkn-chaos/krkn-operator-console/issues/49) |
| **Bug:** Fix cluster terminal error | Terminal crashes on certain cluster states | [krkn-operator-console#50](https://github.com/krkn-chaos/krkn-operator-console/issues/50) |
| **Bug:** Scenario runs page flickering every 3-4 seconds | Page refreshes cause disruptive UI flicker | [krkn-operator-console#10](https://github.com/krkn-chaos/krkn-operator-console/issues/10) |
| **Bug:** Scenario logs not persisted for failed runs | Logs disappear when a scenario run fails | [krkn-operator-console#11](https://github.com/krkn-chaos/krkn-operator-console/issues/11) |
| ✅ Add summary view to top of job list | Show aggregate status counts above the runs table | [krkn-operator-console#54](https://github.com/krkn-chaos/krkn-operator-console/issues/54) |
| ✅ Harden email & password validation in auth layer | Stricter validation on login and registration forms | [krkn-operator-console#29](https://github.com/krkn-chaos/krkn-operator-console/issues/29) |
| ✅ **Bug:** Terminal does not recognize `oc` command | `oc` is missing from PATH in the operator terminal | [krkn-operator-console#57](https://github.com/krkn-chaos/krkn-operator-console/issues/57) |
|  ✅ Remove the duplicate Pod label field in pod scenarios | Remove the duplicate field from pod scenario configuration | [krkn-operator-console#8](https://github.com/krkn-chaos/krkn-operator-console/issues/8) |

---

## Release 2 — 2026-10-18
**Theme: UX Hardening, Observability, Docs**

| Issue | Summary | GitHub |
|-------|---------|--------|
| ✅ Elastic runs summary chart view | Visualize run history from Elasticsearch as a chart | [krkn-operator-console#51](https://github.com/krkn-chaos/krkn-operator-console/issues/51) |
| ✅ ES runs and key metrics tab | Dedicated tab for Elasticsearch-sourced run data and metrics | [krkn-operator-console#52](https://github.com/krkn-chaos/krkn-operator-console/issues/52) |
| ✅ Add alerts view into new tab | Surface Prometheus/alerting data in a dedicated tab | [krkn-operator-console#53](https://github.com/krkn-chaos/krkn-operator-console/issues/53) |
| ✅ Toggle switches for enable/disable fields | Replace checkboxes with toggles; collapse disabled subsections | [krkn-operator-console#4](https://github.com/krkn-chaos/krkn-operator-console/issues/4) |
| ✅ Save/modify/delete scenario templates | Full CRUD for scenario templates | [krkn-operator#35](https://github.com/krkn-chaos/krkn-operator/issues/35) |
| ✅ Add resilience score per single run | Show a resiliency score for each individual scenario run | [krkn-operator-console#55](https://github.com/krkn-chaos/krkn-operator-console/issues/55) |
| ✅ Upload cloud provider credentials | Store AWS/GCP/Azure credentials for cloud-targeted scenarios | [krkn-operator#43](https://github.com/krkn-chaos/krkn-operator/issues/43) |
| ✅ Ability to save a backup of runs and restore in new cluster | Save a backup of current configurations and runs for migration to a new cluster | [krkn-operator#63](https://github.com/krkn-chaos/krkn-operator/issues/63) |
| ✅ REST API documentation via Swagger | Auto-generate and expose API docs at `/swagger` | [krkn-operator#37](https://github.com/krkn-chaos/krkn-operator/issues/37) |
| ✅ Add paging to users and groups view | Paginate users and groups tables for better performance with many entries | [krkn-operator-console#89](https://github.com/krkn-chaos/krkn-operator-console/issues/89) |
| ✅ Improve run scenario UX by displaying all execution options | Make Run Scenario and Chaos Studio clearly visible as separate execution options | [krkn-operator#81](https://github.com/krkn-chaos/krkn-operator/issues/81) |
| ✅ Add cluster liveness check to frontend | Surface cluster health status in the UI | [krkn-operator-console#58](https://github.com/krkn-chaos/krkn-operator-console/issues/58) |
|✅  Weighted per-node resilience score in Chaos Studio | Assign weights to workflow nodes and calculate weighted overall resilience score | [krkn-operator#80](https://github.com/krkn-chaos/krkn-operator/issues/80) |
| ✅ Add workflow run history and resilience score trends | View past runs of saved workflows with resilience scores to identify regressions | [krkn-operator#82](https://github.com/krkn-chaos/krkn-operator/issues/82) |
| ✅ Add cancel/back navigation when rerunning a scenario | Let users cancel or return to the jobs list during reruns | [krkn-operator-console#95](https://github.com/krkn-chaos/krkn-operator-console/issues/95) |
| ✅ Upload a workflow | Upload workflow definitions for execution | [krkn-operator#118](https://github.com/krkn-chaos/krkn-operator/issues/118) |
|✅ Support ability to see the node configuration using Chaos Studio | Display node configuration details in Chaos Studio | [krkn-operator#79](https://github.com/krkn-chaos/krkn-operator/issues/79) |
---

## Release 3 — 2026-12-22
**Theme: Multi-cluster, Advanced Features, Test Coverage**

| Issue | Summary | GitHub |
|-------|---------|--------|
| ✅ Ability to rollback failed scenario | Rollback cluster state after a scenario fails | [krkn-operator#36](https://github.com/krkn-chaos/krkn-operator/issues/36) |
| ✅ Add opt-in Krkn-AI installation through OLM | Make Krkn-AI installation available as an opt-in OLM component | [krkn-operator#115](https://github.com/krkn-chaos/krkn-operator/issues/115) |
| ✅ Add event triggers to Chaos Studio | Trigger workflows from configured events | [krkn-operator-console#94](https://github.com/krkn-chaos/krkn-operator-console/issues/94) |
| ✅ Auto-populate pod/node names and labels from cluster | Pull live cluster data into scenario config fields | [krkn-operator-console#2](https://github.com/krkn-chaos/krkn-operator-console/issues/2) |
| ✅ Cache scenario images | Reuse pulled scenario images to reduce repeated image work | [krkn-operator#141](https://github.com/krkn-chaos/krkn-operator/issues/141) |
| ✅ Clarify how to use the files mount path | Make files mount path behavior clear in the UI | [krkn-operator-console#126](https://github.com/krkn-chaos/krkn-operator-console/issues/126) |
| ✅ Increase test coverage | Expand unit and integration test suite | [krkn-operator#42](https://github.com/krkn-chaos/krkn-operator/issues/42) |
| Improve developer READMEs | Better onboarding docs for contributors | [krkn-operator#38](https://github.com/krkn-chaos/krkn-operator/issues/38) |
| ✅ Automatically create the workflow file type | Create the workflow file type automatically when needed | [krkn-operator#110](https://github.com/krkn-chaos/krkn-operator/issues/110) |
| ✅ Add a baseline for a single run | Allow a single run to be compared against a baseline | [krkn-operator-console#158](https://github.com/krkn-chaos/krkn-operator-console/issues/158) |
| ✅ Add category selection to file definition | Allow users to select a category when defining files | [krkn-operator-console#154](https://github.com/krkn-chaos/krkn-operator-console/issues/154) |
|✅  Replay a single run without the cluster details | Simplify replay configuration for a single run | [krkn-operator-console#153](https://github.com/krkn-chaos/krkn-operator-console/issues/153) |
|✅  Login limited to single browser tab session | Support authentication across browser tabs | [krkn-operator-console#83](https://github.com/krkn-chaos/krkn-operator-console/issues/83) |
| ✅ Text box on finding file type is small and text unreadable | Improve the file type input sizing and readability | [krkn-operator-console#67](https://github.com/krkn-chaos/krkn-operator-console/issues/67) |
| ✅ Generate and maintain an API reference from CRD definitions | Keep the API reference synchronized with generated CRDs | [krkn-operator#91](https://github.com/krkn-chaos/krkn-operator/issues/91) |
| ✅ Implement cluster explorer via gRPC server | Browse cluster resources through a gRPC-backed explorer | [krkn-operator#1](https://github.com/krkn-chaos/krkn-operator/issues/1) |
| ✅ Add categories to files | Let users categorize files by what they're used for (common workflow) | [krkn-operator-console#179](https://github.com/krkn-chaos/krkn-operator-console/issues/179) |
|✅ **Bug:** Cluster status doesn't match actual readiness | Settings status for cluster targets doesn't reflect whether scenarios can actually run on the cluster | [krkn-operator-console#182](https://github.com/krkn-chaos/krkn-operator-console/issues/182) |


---

## Release 4 — 2027-02-23
**Theme: Scale, Security, Community/Ecosystem**

| Issue | Summary | GitHub |
|-------|---------|--------|
| Marketplace for Chaos Studio workflows | Share and discover workflow templates based on real-world outages | [krkn-operator-console#87](https://github.com/krkn-chaos/krkn-operator-console/issues/87) |
| Add health check and global parameter options as a separate Chaos Studio icon | Group health and global configuration options in Chaos Studio | [krkn-operator-console#104](https://github.com/krkn-chaos/krkn-operator-console/issues/104) |
| Allow external tools to trigger chaos experiments via webhook | Provide a webhook trigger for external automation | [krkn-operator#114](https://github.com/krkn-chaos/krkn-operator/issues/114) |
| Schedule jobs | Allow users to schedule scenario jobs | [krkn-operator-console#101](https://github.com/krkn-chaos/krkn-operator-console/issues/101) | - going to combine with webhook instead, going to be hard with timezones 
| Allowed scenarios per group configuration | Restrict which scenarios each user group can run | [krkn-operator#41](https://github.com/krkn-chaos/krkn-operator/issues/41) |
| Bound how long scenario pods can run | Add a maximum duration for scenario runs | [krkn-operator#22](https://github.com/krkn-chaos/krkn-operator/issues/22) |
| Set status conditions so users can `kubectl wait` on a KrknScenarioRun | Publish lifecycle conditions on scenario runs | [krkn-operator#20](https://github.com/krkn-chaos/krkn-operator/issues/20) |
| Restore the service selector after service-hijacking completes | Ensure service-hijacking cleanup restores the original selector | [krkn-operator#8](https://github.com/krkn-chaos/krkn-operator/issues/8) |
| Add context timeouts to Kubernetes API calls in handlers | Bound handler calls to the Kubernetes API | [krkn-operator#3](https://github.com/krkn-chaos/krkn-operator/issues/3) |
| Remove kubeconfig path from environment variables | Avoid exposing the kubeconfig path through environment variables | [krkn-operator-console#165](https://github.com/krkn-chaos/krkn-operator-console/issues/165) |
| Harden API error handling for 500 responses and permission checks | Handle server errors and status-based authorization consistently | [krkn-operator-console#100](https://github.com/krkn-chaos/krkn-operator-console/issues/100) |
| Metrics and alert capturing/visualization on scenario details | Embed Prometheus metrics and alerts into scenario detail view | [krkn-operator-console#59](https://github.com/krkn-chaos/krkn-operator-console/issues/59) |
| Install krkn-visualize and save details in dashboard | Integrate krkn-visualize setup and config into the operator | [krkn-operator-console#60](https://github.com/krkn-chaos/krkn-operator-console/issues/60) |
| Improve table sorting across views | Consistent, multi-column sorting on all data tables | [krkn-operator-console#61](https://github.com/krkn-chaos/krkn-operator-console/issues/61) |
| Cancel scenario permissions: toast → modal | Show a modal (not a toast) when user lacks cancel permission | [krkn-operator#9](https://github.com/krkn-chaos/krkn-operator/issues/9) |
| KrknOperatorTargetProviderConfig parameters grouping | Group target provider config params for better discoverability | [krkn-operator#45](https://github.com/krkn-chaos/krkn-operator/issues/45) |
| Explore OperatorHub distribution channel | Evaluate packaging and publishing via OperatorHub | [krkn-operator#47](https://github.com/krkn-chaos/krkn-operator/issues/47) |
| Release to Community OperatorHub.io | Publish operator to the community catalog | [krkn-operator#48](https://github.com/krkn-chaos/krkn-operator/issues/48) |
| Import/export Scenario Runs with optional logs | Portability for run configs and results across environments | [krkn-operator-console#6](https://github.com/krkn-chaos/krkn-operator-console/issues/6) |
| Pluggable health checks in Chaos Studio | Onboard custom health checks (GPU health, Prometheus alerts, KubeVirt, etc.) per workflow node, enable/disable from the UI | [krkn-operator#162](https://github.com/krkn-chaos/krkn-operator/issues/162) |
| Add additional authentication types | Support auth beyond standard user/password, including OIDC SSO, LDAP, Keycloak, etc. | [krkn-operator#170](https://github.com/krkn-chaos/krkn-operator/issues/170) |
| krkn-operator MCP server | Robot account type with MCP-only access plus MCP APIs exposing scenario/job execution data to agents | [krkn-operator#171](https://github.com/krkn-chaos/krkn-operator/issues/171) |
| Introduce conditional router in Chaos Studio | Node that conditionally executes one or many branches (AND/OR logic) and skips the others | [krkn-operator#177](https://github.com/krkn-chaos/krkn-operator/issues/177) |
| Image mirroring tool | Mirror images and signatures from the public registry to a private one configured in the platform | [krkn-operator#182](https://github.com/krkn-chaos/krkn-operator/issues/182) |
| Protect KrknTargetRequest lifecycle for active Krkn-AI consumers | Defined cleanup contract so target requests aren't removed while Krkn-AI runs still consume them | [krkn-operator#195](https://github.com/krkn-chaos/krkn-operator/issues/195) |
| Improve Local Terminal API setup documentation | Consolidate and fix terminal API local setup instructions spread across docs | [krkn-operator#201](https://github.com/krkn-chaos/krkn-operator/issues/201) |
| Mark abandoned restore jobs interrupted after Lease expiry | Don't leave restore job ConfigMaps stuck `in_progress` when the replica holding the Lease dies | [krkn-operator#205](https://github.com/krkn-chaos/krkn-operator/issues/205) |
| **Bug:** Log panel can stay empty after a job finishes | One-shot log connection after job completion can show an empty panel or duplicate lines after reconnect | [krkn-operator-console#194](https://github.com/krkn-chaos/krkn-operator-console/issues/194) |
| **Bug:** Re-running a run saved without environment variables blanks the console | Operator omits `environment` from the run config response, breaking re-run of runs without env vars | [krkn-operator-console#191](https://github.com/krkn-chaos/krkn-operator-console/issues/191) |
| **Bug:** Generated metrics not viewable without Elasticsearch | No way to view run metrics in the dashboard when Elasticsearch isn't configured, though logs report them saved | [krkn-operator-console#214](https://github.com/krkn-chaos/krkn-operator-console/issues/214) |
| Add drop down options for trigger k8s variables | Suggest/select valid `TRIGGER_K8S_API_VERSION` and `TRIGGER_K8S_KIND` values in trigger node config | [krkn-operator-console#218](https://github.com/krkn-chaos/krkn-operator-console/issues/218) |
| Add view all objects in category | Click into a category to see all objects and runs that belong to it | [krkn-operator-console#180](https://github.com/krkn-chaos/krkn-operator-console/issues/180) |
| Be sure secrets are hidden in scenario overviews | Hide cloud credentials and Elasticsearch variables in the scenario global parameter overview | [krkn-operator-console#168](https://github.com/krkn-chaos/krkn-operator-console/issues/168) |
| Add global parameters to scenario overview | Show global parameters alongside scenario details in job details (e.g., as a dropdown) | [krkn-operator-console#169](https://github.com/krkn-chaos/krkn-operator-console/issues/169) |
---

## Ongoing (not release-blocked)

| Issue | Summary | GitHub |
|-------|---------|--------|
| Test matrix for ACM releases | Coverage tracking across ACM versions | |
| Test matrix for OCM releases | Coverage tracking across OCM versions | |
| Scale testing / validate operator at scale | Stress test operator with many concurrent runs and clusters | [krkn-operator#46](https://github.com/krkn-chaos/krkn-operator/issues/46) |
| Upgrade testing | Checklist and validation so upgrades preserve users' existing runs and settings | [krkn-operator#123](https://github.com/krkn-chaos/krkn-operator/issues/123) |
| Blog post for Developer Preview | Announce the Developer Preview milestone publicly | |
| Graph-based scenarios + resiliency score | Support for graph scenario types with scoring | |
| Engage upstream ACM/OCM community | Build relationships and contributions in the OCM upstream | [krkn-operator#49](https://github.com/krkn-chaos/krkn-operator/issues/49) |

