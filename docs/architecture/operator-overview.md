# Krkn Operator Architecture

Krkn Operator is a Kubernetes-native control plane for running Krkn chaos
scenarios. Its API and controllers use the Kubernetes API as the interface for
configuration and persisted control-plane state; a separate database is not
required for core operation.

## Components and data flow

```mermaid
flowchart LR
    Clients[Krkn Console, krknctl, API clients] --> API[Stateless REST API]
    API --> KubeAPI[Kubernetes API]
    KubeAPI --> Resources[CRDs, ConfigMaps, Secrets]
    KubeAPI --> Controllers[Leader-elected controllers]
    Controllers --> KubeAPI
    Controllers --> Jobs[Scenario Jobs and Pods]
    Jobs --> Targets[Kubernetes and OpenShift targets]
    ACMHub[ACM or OCM hub] <--> ACM[krkn-operator-acm]
    ACM --> KubeAPI
    API -. optional telemetry queries .-> ES[Elasticsearch or OpenSearch]
    Jobs -. optional shared workspace .-> PVC[Environment-provided PVC]
```

- **API and controllers:** The REST API and WebSocket services are stateless and
  can serve requests on every operator replica. Controllers use leader election
  to ensure a single active reconciler for their resources. The API and
  controllers coordinate through Kubernetes objects and resource versions.
- **Scenario execution:** Controllers reconcile run resources and create the
  Kubernetes Jobs and Pods used to execute scenario containers against
  registered Kubernetes/OpenShift targets.
- **ACM/OCM integration:** The optional `krkn-operator-acm` companion discovers
  and configures access to clusters managed by ACM or OCM, making them available
  for centralized Krkn orchestration. The integration uses the Kubernetes API
  and the operator's custom-resource model.

## Persistence model

The Kubernetes API is the primary persistence interface for core operator
configuration and state. Kubernetes stores these objects in the cluster's
backing datastore; Krkn Operator does not require an application-managed SQL or
NoSQL database.

- **Custom resources** hold run and workflow state, targets, users and groups,
  provider configuration, and workspace metadata. See the [API type
  definitions](https://github.com/krkn-chaos/krkn-operator/tree/main/api/v1alpha1)
  and [CRD manifests](https://github.com/krkn-chaos/krkn-operator/tree/main/config/crd/bases).
- **ConfigMaps** hold operator configuration and file payloads managed through
  the file API. See the [file API specification](../api-files-spec.md).
- **Secrets** hold credentials and sensitive connection details; custom
  resources reference the relevant Secrets instead of embedding credential
  values in ordinary configuration fields.

This design keeps core run orchestration and configuration within the
Kubernetes control plane. It also means durability, backup, access control, and
encryption-at-rest for these resources follow the policies of the Kubernetes or
OpenShift cluster.

## Optional integrations

External persistence services are optional extensions, not prerequisites for
the Operator's core control plane:

- **Elasticsearch/OpenSearch** can store and serve chaos-run telemetry queried
  through the Operator API. This is a separate telemetry integration; run
  orchestration and configuration remain represented by Kubernetes resources.
- **Shared PVC workspaces** provide file storage for scenarios that need a
  shared filesystem. The environment provisions the PVC; the Operator references
  it and does not create or replace the claim. See the [scenario workspace
  guide](../scenario-workspaces.md).

## Availability and concurrency

The stateless API can run on every replica, while leader election limits
reconciliation to one active controller replica. Kubernetes resource versions
provide optimistic concurrency for updates. The [leader-election and API
separation note](./leader-election-api-separation.md) documents this design.

## Related documentation

- [Krkn Operator API and installation documentation](https://krkn-chaos.dev/docs/krkn-operator/)
- [Krkn Operator ACM repository](https://github.com/krkn-chaos/krkn-operator-acm)
- [Kubernetes API type definitions](https://github.com/krkn-chaos/krkn-operator/tree/main/api/v1alpha1)
