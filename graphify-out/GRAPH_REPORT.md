# Graph Report - krkn-operator  (2026-12-16)

## Corpus Check
- 451 files · ~587,239 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 18 file(s) not represented in the graph (top: (none) 12, .jsonl 2, .toml 1)

## Summary
- 6844 nodes · 24010 edges · 286 communities (237 shown, 49 thin omitted)
- Extraction: 92% EXTRACTED · 8% INFERRED · 0% AMBIGUOUS · INFERRED: 1935 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `2e6e80c7`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- main.go
- testing.T
- net/http.Request
- InjectCredentials
- .createKrknAIRun
- rollback_handlers_test.go
- wsorigin.go
- ClusterJobStatus
- utils.go
- k8s.io/apimachinery/pkg/apis/meta/v1.Time
- handlers_test.go
- Broadcaster
- .checkRollbackImage
- addAdminContext
- k8s.io/api/core/v1.Secret
- GetClaimsFromContext
- render-bundle.sh
- dataprovider_pb2_grpc.py
- setupFilesTestHandler
- ai.go
- k8s.io/apimachinery/pkg/apis/meta/v1.TypeMeta
- user_handlers_test.go
- elasticsearch/client_test.go
- newAIRunFixture
- elasticsearch/types.go
- installer.go
- Middleware
- k8s.io/apimachinery/pkg/apis/meta/v1.Time
- GraphClusterScore
- client.go
- backup_restore_handlers_test.go
- KrknScenarioRunReconciler
- Server
- .QueryTelemetryPage
- KrknOperatorTargetProviderConfig
- github.com/krkn-chaos/krknctl/pkg/provider/models.RegistryV2
- .DeepCopy
- k8s.io/apimachinery/pkg/apis/meta/v1.TypeMeta
- TokenGenerator
- watcher_test.go
- PROGRESS-MVP.md
- cloudcreds_handlers_test.go
- github.com/krkn-chaos/krknctl/pkg/provider/models.RegistryV2
- wsorigin.go
- WSUnifiedJobItem
- migration_test.go
- notify-operator-docs.test.js
- converter_test.go
- ssrf.go
- KrknScenarioRunSpec
- Hub
- preparedJobResources
- POST methods
- captureLogSink
- providerConfigTestScheme
- newReportTestHandler
- cloudcreds/types.go
- .CreateWorkflow
- dataprovider_grpc.pb.go
- TokenGenerator
- scenario_catalog_cache_test.go
- k8s.io/apimachinery/pkg/apis/meta/v1.Time
- .PostScenarioRun
- scenario_catalog_cache_test.go
- Publisher
- installer_test.go
- buildClusterAPIURLMap
- buildContainerImageFromReference
- context.Context
- Handler
- KrknTargetRequest
- category_run_configuration.go
- files/validation_test.go
- KrknUser
- PROGRESS-MVP.md
- BuildUnifiedJobList
- KrknOperatorTargetProvider
- newTestScheme
- legacy_restore_test.go
- buildUnifiedJobList
- ExecuteKubectlRequest
- migration_test.go
- .CreateVisualizeInstance
- .extractAndStoreReports
- category_parameter_profile.go
- .UpdateCategory
- setupTestHandler
- InjectCredentials
- ScenariosResponse
- metadata_presence_test.go
- k8s.io/apimachinery/pkg/apis/meta/v1.Time
- KrknOperatorTargetProviderConfig
- mockJob
- TestKeycloakOIDCIntegration
- Moving from direct scenario creation to CRD approach
- ProviderRegistration
- Provider Configuration API Specification
- .PostScenarioDetail
- dataprovider.pb.go
- TestKrknGraphRun_ValidateGraph
- backup.go
- Authentication API Specification
- .ListAvailableCloudCredentials
- Publisher
- setup-ocm-and-operator.sh
- File Management API Specification
- google.golang.org/protobuf/reflect/protoreflect.Message
- time.Time
- commands.go
- Cluster Segregation Troubleshooting
- channel-head.sh
- Running gRPC Data Provider Locally for Development
- docs.go
- api_workflow_test.sh
- select-compatible-release.sh
- elasticsearch/types.go
- k8s.io/apimachinery/pkg/apis/meta/v1/unstructured.Unstructured
- post-install.sh
- newReportTestHandler
- Hub
- rate_limiter.go
- test-chart-exposure.sh
- test-select-compatible-release.sh
- UserStatusChecker
- krkn_ai_types.go
- Deployment Guide
- github.com/krkn-chaos/krkn-operator
- Setup
- KrknScenarioRun
- ProviderRegistration
- krkn-operator
- cloudcreds/types.go
- Quick Start - Terminal API Local Testing
- Resiliency Score Feature - Frontend Implementation Guide
- AGENTS.md
- GetEnabled
- .PostScenarioRun
- trigger_contract_test.go
- API Workflow Test
- WSUnifiedJobItem
- sync_test.go
- rate_limiter_test.go
- scenarioRunConfigurationFixture
- 🔧 TODO: Pod Recreation and Retry Logic
- ListClusterObjectsResponse
- grafana_test.go
- install-yq.sh
- test-release-workflow-gates.sh
- Deployment
- Available Make Targets
- Building Images
- Troubleshooting
- .PostRestoreFromURL
- TestKeycloakOIDCIntegration
- Troubleshooting
- .GetScenarioRunLogs
- assets/README.md
- GenerateFromToken
- list_object_page
- NewSecretManager
- KrknUserGroupSpec
- metadata_presence_test.go
- krkngraphrun_controller_sanitization_test.go
- BuildUnifiedJobList
- WorkflowResponse
- contents
- Pushing Images
- TestValidateValueAgainstSchema
- GET methods
- ComponentManifest
- target
- ExecuteKubectlRequest
- Middleware
- DataProviderServiceServer
- name
- slash-to-add-label.yml
- ResolvePrivateTagDigest
- API Workflow Test
- .DeepCopy
- captureLogSink
- Handler
- NewServerWithComponentNamespace
- e2e_test.go
- manager.yaml
- labels
- workspace_role.yaml
- newProvidersHandler
- ProviderRegistration
- gateway
- containers
- labels
- metrics_auth_role.yaml
- role.yaml
- Deployment
- publish-olm-bundles
- entries
- elasticsearch/validate.go
- manager/kustomization.yaml
- spec
- metrics_reader_role.yaml
- config.yaml
- submit-operatorhub-catalog
- newTestScheme
- test_cluster_objects.py
- KrknWorkspace
- ListClusterObjectsRequest
- volumes
- sync_test.go
- entries
- GenerateFromToken
- TestKrknGraphRun_ValidateGraph
- Optional Krkn-AI with OLM on OpenShift
- submit-community-catalog
- Compute
- file_dataprovider_proto_rawDescGZIP
- setup-ocm-and-operator.sh
- updateStrategy
- ScenarioRunRequest
- DataProviderServiceServicer
- DataProviderServicer
- steps
- steps
- Frontend Implementation Flow
- contains
- livenessProbe
- readinessProbe
- olm/kustomization.yaml
- DataProviderService
- .gosec.yaml
- channel-head.sh
- select-ai-release.sh
- decodeTelemetry
- ConfigValidationError
- api_workflow_test.sh
- scenarioCatalogError
- resources
- securityContext
- configurationError
- select-compatible-release.sh
- test-open-kubernetes-operators-pr.sh
- test-select-ai-release.sh
- imageProbeError
- Setup
- ssrf.go
- krknAIArchiveUpstreamError
- crd/kustomization.yaml
- manifests/kustomization.yaml
- network-policy/kustomization.yaml
- assets/README.md
- prometheus/kustomization.yaml
- rbac/kustomization.yaml
- post-install.sh
- generate_proto_go.sh
- ClusterNameCollisionError
- install-yq.sh
- test-channel-head.sh
- test-chart-exposure.sh
- test-release-workflow-gates.sh
- test-select-compatible-release.sh
- .GetScenarioRunLogs
- generate_proto.sh
- debug-cluster-permissions.sh
- notify-operator-docs.sh
- github.com/krkn-chaos/krkn-operator
- mockAuthzChecker
- Available Make Targets
- krkngraphrun_controller_sanitization_test.go
- KrknGraphRunStatus
- GraphClusterScore
- inspect.go
- restore_state.go
- 🔧 TODO: Pod Recreation and Retry Logic
- KrknOperatorTargetProviderConfigStatus
- KrknUserGroup
- ScenariosResponse
- parseKrknAIScenarioQuery
- DataProviderServiceServer
- OIDCState
- RouteURL
- scenarioImageResolutionError
- StripCloudEnvVars

## God Nodes (most connected - your core abstractions)
1. `Handler` - 315 edges
2. `writeJSONError()` - 174 edges
3. `NewTestHandler()` - 172 edges
4. `writeJSON()` - 129 edges
5. `createAdminContext()` - 106 edges
6. `KrknScenarioRun` - 80 edges
7. `GetClaimsFromContext()` - 76 edges
8. `newEsScheme()` - 57 edges
9. `setupUserTestHandler()` - 52 edges
10. `setupFilesTestHandler()` - 51 edges

## Surprising Connections (you probably didn't know these)
- `4. Verify a run` --references--> `KrknAIRun`  [INFERRED]
  docs/olm-openshift-krkn-ai.md → api/v1alpha1/krknairun_types.go
- `Disable, upgrade, and remove` --references--> `KrknAIRun`  [INFERRED]
  docs/olm-openshift-krkn-ai.md → api/v1alpha1/krknairun_types.go
- `Krkn-AI Operator API` --references--> `KrknAIRun`  [INFERRED]
  README.md → api/v1alpha1/krknairun_types.go
- `2. Run the operator` --references--> `KrknComponent`  [INFERRED]
  README.md → api/v1alpha1/krkncomponent_types.go
- `BREAKING CHANGES` --references--> `KrknOperatorTarget`  [INFERRED]
  spec.orig/REQUIREMENTS.md → api/v1alpha1/krknoperatortarget_types.go

## Import Cycles
- None detected.

## Communities (286 total, 49 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.07
Nodes (35): availableWorkspacePVC, BackupDownloadResponse, CategoryEntityAssociationResponse, CreateCategoryRequest, createIdentityProviderRequest, krknAIScenarioKey, OIDCBlock, patchIdentityProviderRequest (+27 more)

### Community 1 - "testing.T"
Cohesion: 0.01
Nodes (293): cancellationValidationObject(), TestRunCancellationValidation(), TestKrknUserCreation(), TestKrknUserList(), TestKrknUserRoles(), TestKrknUserStatus(), TestKrknUserValidation(), TestScenarioReferenceValidate() (+285 more)

### Community 2 - "net/http.Request"
Cohesion: 0.05
Nodes (34): ErrorResponse, workspaceInfo, writeCategoryRunNotFoundOrInternalError(), buildCloudCredentialResponse(), updateCloudCredentialSecretData(), buildConnectionParams(), buildConnectionParamsForIndex(), convertGraphClusterScores() (+26 more)

### Community 3 - "InjectCredentials"
Cohesion: 0.07
Nodes (98): countingGetClient, esDoerFunc, TestCloudCredentialContract_ConsolePayloadToCRDToSecretKeyRef(), TestCloudCredentialContract_GraphRunStripsNodeEnv(), boolPtr(), newEsAlertsTestSecretWithHost(), newEsScheme(), newEsTestSecret() (+90 more)

### Community 4 - ".createKrknAIRun"
Cohesion: 0.17
Nodes (12): aiOrchestratorSCCBindingName(), newAITokenSecret(), requireOwnedLabels(), testAIConfig(), TestAIResourcesLeavesUserPVCUnchanged(), TestAIResourcesPreservesDefaultedDeploymentFields(), TestAIResourcesReconcilesNetworkPolicyDrift(), TestAIResourcesRefusesForeignObjectsAndPropagatesAPIErrors() (+4 more)

### Community 5 - "rollback_handlers_test.go"
Cohesion: 0.18
Nodes (31): RollbackAvailability, RollbackState, rollbackProbeName(), rollbackRunAttemptName(), rollbackRunName(), decodeRollbackResponse(), rollbackAvailableProbe(), rollbackRegistrySecret() (+23 more)

### Community 6 - "wsorigin.go"
Cohesion: 0.07
Nodes (12): GraphScenario, KrknAIRunList, KrknCategoryList, KrknComponentList, KrknGraphRunList, KrknOperatorTargetList, KrknOperatorTargetProviderConfigList, KrknScenarioRunList (+4 more)

### Community 7 - "ClusterJobStatus"
Cohesion: 0.16
Nodes (15): krknAIPodOptions, KrknAIRunPodConfig, AIConfigFromEnv(), decodeStrictJSON(), defaultAIServiceResources(), localObjectReferencesEqual(), parseImagePullSecrets(), parsePullPolicy() (+7 more)

### Community 8 - "utils.go"
Cohesion: 0.11
Nodes (21): tokenRequest, attemptDirectory(), Inspect(), Run(), TestInspectRequiresReadableDirectory(), TestInspectRetainedRollbackFiles(), TestE2E(), getMetricsOutput() (+13 more)

### Community 9 - "k8s.io/apimachinery/pkg/apis/meta/v1.Time"
Cohesion: 0.11
Nodes (9): GraphRunListItem, GraphRunListResponse, GraphRunStatusResponse, timeEqual(), KrknOperatorTargetProviderConfigStatus, KrknOperatorTargetStatus, ReportStatus, NodeStatusResponse (+1 more)

### Community 10 - "handlers_test.go"
Cohesion: 0.05
Nodes (18): krknAIArchiveServiceError, pagedTestDirectory, KeycloakDirectory, OIDCClient, PagedGroupDirectory, ImageRequirements, Group, GroupDirectory (+10 more)

### Community 11 - "Broadcaster"
Cohesion: 0.05
Nodes (48): ActiveRunsOverviewResponse, AddGroupMemberRequest, AddGroupMemberResponse, ChangePasswordRequest, ChangePasswordResponse, ClusterPermissionSet, ClusterResiliencyScoreResponse, CreateTargetResponse (+40 more)

### Community 12 - ".checkRollbackImage"
Cohesion: 0.06
Nodes (34): krknAIRunAPIReaderTracker, Publish and select a workspace, Replay and unavailable storage, Reuse from another operator, Rollback artifact persistence, Rollback history in Jobs, Scenario workspaces on a shared PVC, Storage validation (+26 more)

### Community 13 - "addAdminContext"
Cohesion: 0.07
Nodes (48): krknAIArchiveTestFile, krknAIRunCacheAccessCountingClient, krknAIScenarioIndexFixture, krknAIArchiveManifestJSON(), krknAIArchiveTestEntry(), newKrknAIArchiveTestHandler(), TestKrknAIRunArchiveDownloadContainsCommittedTextAndBinaryFiles(), TestKrknAIRunArchiveDownloadPropagatesMissingManifest() (+40 more)

### Community 14 - "k8s.io/api/core/v1.Secret"
Cohesion: 0.05
Nodes (46): cloudCredentialAccessContext, graphRunRegistrySecret(), buildRegistryInfo(), buildRegistryResponse(), validateCreateRegistryRequest(), validateUpdateRegistryRequest(), addAIRegistrySecret(), resolvePrivateRegistry() (+38 more)

### Community 15 - "GetClaimsFromContext"
Cohesion: 0.04
Nodes (45): required, GH_TOKEN, INPUT_OPERATOR_TAG, OPERATOR_REPO_ROOT, PUSHED_TAG, SOURCE_RELEASE_CHART, WORKFLOW_RUN_HEAD_SHA, operator_tag (+37 more)

### Community 16 - "render-bundle.sh"
Cohesion: 0.06
Nodes (37): channel_has_entries(), ensure_catalog_channel(), catalog-channel.sh script, update_default_channel(), write_release_config(), catalog_submit_checkout(), catalog_submit_open_pr(), catalog-submit.sh script (+29 more)

### Community 17 - "dataprovider_pb2_grpc.py"
Cohesion: 0.22
Nodes (3): add_DataProviderServiceServicer_to_server(), DataProviderServiceStub, serve()

### Community 18 - "setupFilesTestHandler"
Cohesion: 0.06
Nodes (99): createFileThroughAPI(), createPrivateFileCategory(), createTestFileCategory(), createTestUserAccount(), decodeCreatedFileID(), failCategoryLists(), fileCategoryLabels(), loadFileConfigMap() (+91 more)

### Community 19 - "ai.go"
Cohesion: 0.34
Nodes (16): aiCreateRace(), aiDeployment(), aiLabels(), aiPodLabels(), applyLabels(), ensureAIDeployment(), ensureAINetworkPolicy(), ensureAIOrchestratorRole() (+8 more)

### Community 20 - "k8s.io/apimachinery/pkg/apis/meta/v1.TypeMeta"
Cohesion: 0.13
Nodes (15): setupTestHandler(), TestCreateTarget_MissingRequiredFields(), TestCreateTarget_WithCredentials(), TestCreateTarget_WithToken(), TestDeleteQuietly_MissingObjectIsNoOp(), TestDeleteQuietly_RunsWithCanceledContext(), TestDeleteTarget(), TestGetTarget() (+7 more)

### Community 21 - "user_handlers_test.go"
Cohesion: 0.09
Nodes (28): imageResolver, imageSignatureVerifier, KrknGraphRunReconciler, TestGraphRunReconcileSkipsPendingMigration(), TestGraphRunCancelledChildDoesNotLeaveGraphRunning(), TestLoadFileConfigMapByID(), TestTranslateVolumesToFileMounts(), markNodeFailedWithMessage() (+20 more)

### Community 22 - "elasticsearch/client_test.go"
Cohesion: 0.11
Nodes (25): doerFunc, roundTripperFunc, NewClient(), scenarioParametersSchema(), TestBaseURL(), TestClientTransportDefaultNotHTTPTransport(), TestClientTransportPooling(), TestConnectionParamsTLSConfig() (+17 more)

### Community 23 - "newAIRunFixture"
Cohesion: 0.09
Nodes (31): holdChildPodDeleteClient, setAIRunPodOwner(), TestKrknAIRunCancellationDeletesNeverStartedPendingPod(), TestKrknAIRunCancellationSettlesLostUploaderAttempt(), TestKrknAIRunCancellationWaitsForUploaderAfterExecutionStops(), TestKrknAIRunCancellationWithMissingOrchestratorRemainsUnknown(), aiOrchestratorPodName(), oneTarget() (+23 more)

### Community 24 - "elasticsearch/types.go"
Cohesion: 0.05
Nodes (38): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+30 more)

### Community 25 - "installer.go"
Cohesion: 0.05
Nodes (38): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+30 more)

### Community 26 - "Middleware"
Cohesion: 0.12
Nodes (43): clusterJobImage, clusterJobProvider, clusterJobRetries, graphScenarioReferences, migrationBlockedError, migrationPlan, migrationResult, migrationStats (+35 more)

### Community 27 - "k8s.io/apimachinery/pkg/apis/meta/v1.Time"
Cohesion: 0.05
Nodes (38): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+30 more)

### Community 28 - "GraphClusterScore"
Cohesion: 0.05
Nodes (38): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+30 more)

### Community 29 - "client.go"
Cohesion: 0.10
Nodes (29): esAlertSearchResponse, esSearchResponse, facetField, filterAggregation, Option, StatusError, termsAggregation, buildFacetAggs() (+21 more)

### Community 30 - "backup_restore_handlers_test.go"
Cohesion: 0.07
Nodes (51): recordingBackupStore, isRequestBodyTooLarge(), createMultipartBody(), createTestHandler(), newTestDynamicClient(), TestGetRestoreStatusAdminOnly(), TestGetRestoreStatusTrackedJob(), TestGetRestoreStatusUnknownJob() (+43 more)

### Community 31 - "KrknScenarioRunReconciler"
Cohesion: 0.07
Nodes (29): KrknScenarioRunReconciler, containerStatusHasStarted(), podHasStartedContainer(), backfillLegacyMaxRetries(), countJobPhaseChanges(), extractDelimitedContent(), TestExtractAndStoreReportsMissingPodRecordsUnavailableReport(), TestExtractAndStoreReportsRejectsMultiClusterRun() (+21 more)

### Community 32 - "Server"
Cohesion: 0.08
Nodes (41): NewHandler(), NewBroadcaster(), TestBroadcastDashboardUpdate(), TestBroadcastGraphRunDeleted(), TestBroadcastGraphRunUpdate(), TestBroadcastOnlyToSubscribedClients(), TestBroadcastScenarioRunDeleted(), TestBroadcastScenarioRunUpdate() (+33 more)

### Community 33 - ".QueryTelemetryPage"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 34 - "KrknOperatorTargetProviderConfig"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 35 - "github.com/krkn-chaos/krknctl/pkg/provider/models.RegistryV2"
Cohesion: 0.06
Nodes (41): mockScenarioProvider, publicSignatureCache, publicSignatureCacheEntry, publicSignatureCachingProvider, registryImagesResult, scenarioDetailResult, ScenarioTag, InvalidImageSignatureError (+33 more)

### Community 36 - ".DeepCopy"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 37 - "k8s.io/apimachinery/pkg/apis/meta/v1.TypeMeta"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 38 - "TokenGenerator"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 39 - "watcher_test.go"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 40 - "PROGRESS-MVP.md"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 41 - "cloudcreds_handlers_test.go"
Cohesion: 0.14
Nodes (14): TestBuildUnifiedJobList_SkipsGraphRunChildren(), averageResiliencyScore(), buildGraphRunResponse(), buildScenarioRunDetailResponse(), buildScenarioRunResponse(), buildUnifiedJobList(), convertClusterResiliencyScoresWS(), convertGraphClusterScoresForSnapshot() (+6 more)

### Community 42 - "github.com/krkn-chaos/krknctl/pkg/provider/models.RegistryV2"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 43 - "wsorigin.go"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 44 - "WSUnifiedJobItem"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 45 - "migration_test.go"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 46 - "notify-operator-docs.test.js"
Cohesion: 0.10
Nodes (11): assert, chartWorkflow, { execFileSync, spawnSync }, fs, notifier, notifyWorkflow, os, path (+3 more)

### Community 47 - "converter_test.go"
Cohesion: 0.05
Nodes (37): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+29 more)

### Community 48 - "ssrf.go"
Cohesion: 0.10
Nodes (28): configMapClient, crdClient, crdManifest, deploymentClient, applyCRD(), applyCRDs(), createMissingCRDs(), ensureMigrationGuard() (+20 more)

### Community 49 - "KrknScenarioRunSpec"
Cohesion: 0.05
Nodes (36): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, metadata, annotations (+28 more)

### Community 50 - "Hub"
Cohesion: 0.05
Nodes (36): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, metadata, annotations (+28 more)

### Community 51 - "preparedJobResources"
Cohesion: 0.36
Nodes (3): validateClusterPermissions(), validateExternalGroups(), IsValidAction()

### Community 52 - "POST methods"
Cohesion: 0.06
Nodes (35): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+27 more)

### Community 53 - "captureLogSink"
Cohesion: 0.06
Nodes (35): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+27 more)

### Community 54 - "providerConfigTestScheme"
Cohesion: 0.06
Nodes (35): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+27 more)

### Community 55 - "newReportTestHandler"
Cohesion: 0.06
Nodes (35): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+27 more)

### Community 56 - "cloudcreds/types.go"
Cohesion: 0.07
Nodes (66): clearLegacyKeycloakEnvironment(), createTestGroup(), createTestIdentityProvider(), deleteIdentityProviderRequest(), getTestGroup(), postTestIdentityProviderRequest(), TestDeleteIdentityProviderIsRecoverableAfterGroupCleanupFailure(), TestDeleteIdentityProviderIsRecoverableAfterTombstoneUpdateFailure() (+58 more)

### Community 57 - ".CreateWorkflow"
Cohesion: 0.05
Nodes (50): AvailableFilesResponse, ListFilesResponse, buildFileInfo(), buildFileResponse(), categoriesNotIn(), deriveLogicalName(), extractLogicalName(), mergePreservedCategories() (+42 more)

### Community 58 - "dataprovider_grpc.pb.go"
Cohesion: 0.16
Nodes (6): UnimplementedDataProviderServiceServer, UnsafeDataProviderServiceServer, _DataProviderService_ExecuteKubectl_Handler(), _DataProviderService_GetNodes_Handler(), _DataProviderService_ListClusterObjects_Handler(), RegisterDataProviderServiceServer()

### Community 59 - "TokenGenerator"
Cohesion: 0.10
Nodes (15): Role, loggingMiddleware(), maxBodySizeForRequest(), maxBodySizeMiddleware(), requestQueryForLog(), TestMaxBodySizeForRequest(), TestMaxBodySizeMiddleware(), TestMaxBodySizeMiddlewareUsesRestoreUploadLimit() (+7 more)

### Community 60 - "scenario_catalog_cache_test.go"
Cohesion: 0.17
Nodes (12): API and operator refactoring to support multiple clusters, API Endpoints Structure (Nested Approach), BREAKING CHANGES, Implementation Details, ✅ Implemented, KrknTargetRequest controller in operator, Moving from direct scenario creation to CRD approach, Overview (+4 more)

### Community 61 - "k8s.io/apimachinery/pkg/apis/meta/v1.Time"
Cohesion: 0.06
Nodes (34): capabilities, categories, containerImage, description, repository, support, apiVersion, supported (+26 more)

### Community 62 - ".PostScenarioRun"
Cohesion: 0.09
Nodes (25): identityProviderConfig, IdentityProviderResponse, identityProviderStore, invalidIdentityProvider, k8sUserStatusChecker, Code References, writeScenarioRunAccessError(), sanitizeResourceName() (+17 more)

### Community 63 - "scenario_catalog_cache_test.go"
Cohesion: 0.06
Nodes (30): controller-gen.kubebuilder.io/version, apiVersion, kind, metadata, annotations, name, kind, listKind (+22 more)

### Community 64 - "Publisher"
Cohesion: 0.08
Nodes (10): Publisher, KrknWorkspaceReconciler, NewNamespaceFilter(), TestWorkspaceReconcilerMapsPVCWithoutOwningIt(), TestWorkspaceReconcilerTracksPVCState(), TestPublisherReconcile(), TestPublisherReconcileReturnsTransientErrors(), TestPublisherRecoversFromConcurrentCreateAndDelete() (+2 more)

### Community 65 - "installer_test.go"
Cohesion: 0.06
Nodes (30): controller-gen.kubebuilder.io/version, apiVersion, kind, metadata, annotations, name, kind, listKind (+22 more)

### Community 66 - "buildClusterAPIURLMap"
Cohesion: 0.06
Nodes (30): 1. Read the API Documentation, 1. Start the Operator, 2. Check Available Work, 2. Test Registration (First Admin), 3. Start with Foundation Task, 3. Test Login, 401 on Protected Routes, 4. Claim a Task (+22 more)

### Community 67 - "buildContainerImageFromReference"
Cohesion: 0.07
Nodes (29): apiVersion, image, imagePullPolicy, livenessProbe, name, ports, readinessProbe, resources (+21 more)

### Community 68 - "context.Context"
Cohesion: 0.03
Nodes (54): assigningUIDClient, blockingGroupUpdateClient, clusterResourceItem, clusterResourceSpec, clusterResourcesResponse, completeAIRunOnCancelClient, failOnceGroupUpdateClient, failOnceTombstoneUpdateClient (+46 more)

### Community 69 - "Handler"
Cohesion: 0.07
Nodes (29): env, CHART_REPO, GH_TOKEN, IMAGE_REGISTRY, REGISTRY, jobs, notify-website, release-chart (+21 more)

### Community 70 - "KrknTargetRequest"
Cohesion: 0.15
Nodes (23): failingWorkspaceGetClient, newCategoryRequestAs(), setupScenarioRunTestHandler(), graphRunCategoryTestHandler(), runCategoryFixture(), TestCreateGraphRun_CategoriesArePersistedOnCreatedCR(), TestCreateGraphRun_RejectsMissingCategoryBeforeCreatingCR(), TestPostScenarioRun_CategoriesArePersistedOnCreatedCR() (+15 more)

### Community 71 - "category_run_configuration.go"
Cohesion: 0.07
Nodes (37): GraphRunCreateRequest, FromKrknctlScenarioSet(), publicScenarioReference(), publicScenario(), TestFromKrknctlScenarioSetCreatesPublicReferences(), TestToKrknctlScenarioSetUsesScenarioReference(), ToKrknctlScenarioSet(), GraphScenarioNode (+29 more)

### Community 72 - "files/validation_test.go"
Cohesion: 0.07
Nodes (28): MIN_KUBE_VERSION, VERSION, version, jobs, render-and-validate, profile, name, on (+20 more)

### Community 73 - "KrknUser"
Cohesion: 0.11
Nodes (13): Configuration, Containerized integration test, Current POC limits, Groups and permissions, Login and sessions, Optional Keycloak OIDC authentication (operator POC), Per-user controls and blacklist, Rollout order (+5 more)

### Community 74 - "PROGRESS-MVP.md"
Cohesion: 0.04
Nodes (41): Architecture Decisions, Data Provider Architecture, Environment Variables, Future Work (Not in Current Scope), GET /clusters, GET /nodes, GET /targets/{UUID}, Implementation Files (+33 more)

### Community 75 - "BuildUnifiedJobList"
Cohesion: 0.10
Nodes (9): ClustersResponse, KrknTargetRequestReconciler, ClusterHealthStatus, ClusterTarget, KrknOperatorTarget, KrknOperatorTargetSpec, KrknTargetRequest, KrknTargetRequestSpec (+1 more)

### Community 76 - "KrknOperatorTargetProvider"
Cohesion: 0.11
Nodes (9): hashBytes(), AuthorizationCheckFunc, Broadcaster, BroadcastMessage, BroadcastViewFunc, Client, graphRunEventHandler, Hub (+1 more)

### Community 77 - "newTestScheme"
Cohesion: 0.14
Nodes (17): TestReconcile_HistoryOnlyGraphRunIsNotReprocessed(), newTargetRequest(), newTestScheme(), TestGetClusterAPIURL_ClusterNotFound(), TestGetClusterAPIURL_Found(), TestGetClusterAPIURL_ProviderNotFound(), TestGetClusterAPIURL_TargetRequestNotFound(), TestReconcile_FailedJobStatus_IncludesClusterAPIURL() (+9 more)

### Community 78 - "legacy_restore_test.go"
Cohesion: 0.13
Nodes (19): assertTargetStatus(), newTargetStatusObject(), getProviderNames(), applyLegacyDestinationConfigMap(), discoverLegacyProviderConfigData(), legacyProviderConfigDataFromObject(), RestoreLegacyProviderConfigs(), stringMapToInterface() (+11 more)

### Community 79 - "buildUnifiedJobList"
Cohesion: 0.21
Nodes (11): ensureJWTSecret(), EnsureResources(), ensureSCCBinding(), ensureScenarioRunnerRBAC(), ensureServiceAccount(), ensureServices(), intstrFromInt(), namespaceHash() (+3 more)

### Community 80 - "ExecuteKubectlRequest"
Cohesion: 0.08
Nodes (25): description, required, type, BUNDLE_IMAGE, OLM_NAMESPACE, UPGRADE_BUNDLE_IMAGE, bundle_image, upgrade_bundle_image (+17 more)

### Community 81 - "migration_test.go"
Cohesion: 0.24
Nodes (25): Complete(), Stage(), containsSubstring(), countPatchActions(), jsonMarshal(), migrationTestLogger(), newMigrationClient(), scenarioRunFixture() (+17 more)

### Community 82 - ".CreateVisualizeInstance"
Cohesion: 0.14
Nodes (7): VisualizeJobController, EnableGrafanaEmbedding(), BuildAnnotations(), BuildLabels(), ParseInstanceResponse(), UpdateAnnotations(), GetRouteURL()

### Community 83 - ".extractAndStoreReports"
Cohesion: 0.08
Nodes (24): auth, jwtExpiryHours, jwtSecret, trustedProxyCIDRs, websocketAllowedOrigins, commonAnnotations, commonLabels, crds (+16 more)

### Community 84 - "category_parameter_profile.go"
Cohesion: 0.08
Nodes (24): 1. List Available Providers (Optional), 2. Create Config Request, 3. Poll for Completion, 4. Parse Schemas and Build UI, 5. Submit Configuration, Base URL, Change Log, Common Error Patterns (+16 more)

### Community 85 - ".UpdateCategory"
Cohesion: 0.15
Nodes (13): CategoryListResponse, CategoryResponse, resiliencyHistoryQuerySelections, buildCategoryResponse(), buildCategoryVisibilityLabels(), categoryErrorCode(), replaceCategoryVisibilityLabels(), validateCategoryColor() (+5 more)

### Community 86 - "setupTestHandler"
Cohesion: 0.08
Nodes (25): ValidateNodeType(), KrknScenarioRunSpec, TestLegacyScenarioIdentityRemainsDecodable(), TestResolveScenarioReferenceMigratesOnlyLegacyIdentity(), compareScenarioRunConfigurations(), compareStringMaps(), optionalBoolValue(), sameScenarioFiles() (+17 more)

### Community 87 - "InjectCredentials"
Cohesion: 0.20
Nodes (21): preparedJobResources, TestAppendCloudCredentialInjection_EmptyRefNoop(), injectAWS(), injectAzure(), injectBaremetal(), InjectCredentials(), injectGCP(), injectIBMCloud() (+13 more)

### Community 88 - "ScenariosResponse"
Cohesion: 0.09
Nodes (24): console, affinity, enabled, extraEnv, ingress, nodeSelector, replicaCount, route (+16 more)

### Community 89 - "metadata_presence_test.go"
Cohesion: 0.08
Nodes (23): concurrency, cancel-in-progress, group, COLOR, jobs, test, name, on (+15 more)

### Community 90 - "k8s.io/apimachinery/pkg/apis/meta/v1.Time"
Cohesion: 0.16
Nodes (26): newCategoryRequest(), newCategoryTestGroup(), newCategoryTestHandler(), newCategoryTestUser(), TestCategoriesRouterCRUD(), TestCategoriesRouterGroupCreationRequiresMembership(), TestCategoriesRouterGroupVisibility(), TestCategoriesRouterNameMaximumLength() (+18 more)

### Community 91 - "KrknOperatorTargetProviderConfig"
Cohesion: 0.10
Nodes (15): KrknOperatorTargetProviderConfigReconciler, Architecture Decision, Components Requiring Leader Election (Leader-Only), Components Running on All Replicas (Multi-Active), isConflictError(), countActiveProviders(), Configuration Functions, CreateProviderConfigRequest (+7 more)

### Community 92 - "mockJob"
Cohesion: 0.08
Nodes (18): ClusterJobStatusResponse, NodeStatusResponse, PaginationMeta, RestoreResponse, RollbackRunSummary, ScenarioRunListItem, ScenarioRunListResponse, ScenarioRunStatusResponse (+10 more)

### Community 93 - "TestKeycloakOIDCIntegration"
Cohesion: 0.25
Nodes (8): buildClusterAPIURLMap(), contains(), containsInMiddle(), TestBuildClusterAPIURLMap(), TestBuildClusterAPIURLMap_Collision(), TestBuildClusterAPIURLMap_SameNameSameURL(), TestValidateScenarioRunAccess(), TestValidateScenarioRunAccess_NoGroups()

### Community 94 - "Moving from direct scenario creation to CRD approach"
Cohesion: 0.22
Nodes (9): Configuration, Current Behavior, Implementation Plan (TODO), Option A: Cancellation Field in Status (Recommended), Option B: Finalizers for Cancellation Tracking, Option C: Separate CancellationRequest CR, Proposed Solution Options, Requirements (+1 more)

### Community 95 - "ProviderRegistration"
Cohesion: 0.13
Nodes (15): 1. Check Admin Registration, 2. Register User, 3. Login, Admin-Only Operations, Authenticated Endpoints (User + Admin), Authentication API Specification, Authorization Rules, Endpoints (+7 more)

### Community 96 - "Provider Configuration API Specification"
Cohesion: 0.09
Nodes (22): Access Control, API Endpoints, ConfigMap Structure, Content Validation, Create a Public Configuration File, Create File, Delete File, Error Responses (+14 more)

### Community 97 - ".PostScenarioDetail"
Cohesion: 0.09
Nodes (21): Access Rules, Cluster Segregation Troubleshooting, Common Issues, Debugging Steps, Example 1: Proper Segregation, Example 2: Multiple Groups, Example 3: Admin User, Expected Behavior Examples (+13 more)

### Community 99 - "TestKrknGraphRun_ValidateGraph"
Cohesion: 0.09
Nodes (22): name, runs-on, steps, timeout-minutes, concurrency, cancel-in-progress, group, jobs (+14 more)

### Community 100 - "backup.go"
Cohesion: 0.29
Nodes (7): 1. Start the gRPC data provider, 2. Run the operator, 3. Create an admin user and log in, 4. (Optional) Run the web console, Architecture overview, Prerequisites, Running Locally

### Community 101 - "Authentication API Specification"
Cohesion: 0.09
Nodes (21): apiVersion, namespaceSelector, from, ports, kind, app.kubernetes.io/managed-by, app.kubernetes.io/name, app.kubernetes.io/name (+13 more)

### Community 102 - ".ListAvailableCloudCredentials"
Cohesion: 0.09
Nodes (21): apiVersion, bearerTokenFile, path, port, scheme, tlsConfig, kind, app.kubernetes.io/managed-by (+13 more)

### Community 103 - "Publisher"
Cohesion: 0.06
Nodes (31): Completed, Current Status, In Progress, Pending, 1. List Providers, 2. Get Provider Config Status, 2. Update Provider Status, 3. Create Provider Config Request (+23 more)

### Community 104 - "setup-ocm-and-operator.sh"
Cohesion: 0.10
Nodes (21): image, pullPolicy, image, pullPolicy, image, pullPolicy, image, pullPolicy (+13 more)

### Community 105 - "File Management API Specification"
Cohesion: 0.10
Nodes (20): acm, enabled, console, enabled, gateway, ingress, route, enabled (+12 more)

### Community 106 - "google.golang.org/protobuf/reflect/protoreflect.Message"
Cohesion: 0.10
Nodes (20): apiVersion, kind, app.kubernetes.io/component, app.kubernetes.io/managed-by, app.kubernetes.io/name, control-plane, metadata, labels (+12 more)

### Community 107 - "time.Time"
Cohesion: 0.27
Nodes (11): newReportTestHandler(), reportRequest(), TestDownloadReportDeniesUserWithoutReportClusterAccess(), TestDownloadReportHTMLThroughV2Router(), TestDownloadReportPDF(), TestDownloadReportRejectsMalformedPath(), TestDownloadReportUnavailable(), TestGetReportStatusMultiClusterUnsupported() (+3 more)

### Community 108 - "commands.go"
Cohesion: 0.10
Nodes (19): Architecture Principles, Before Committing, Before Writing Code, CLAUDE.md - Project Instructions, Code Organization & Reusability, Code Quality Standards, Communication, Critical Rules (+11 more)

### Community 109 - "Cluster Segregation Troubleshooting"
Cohesion: 0.10
Nodes (19): managed-serviceaccount-version, ocm-version, jobs, ocm-setup, include, name, name, runs-on (+11 more)

### Community 110 - "channel-head.sh"
Cohesion: 0.11
Nodes (19): generated, paths, rules, formatters, enable, exclusions, linters, default (+11 more)

### Community 111 - "Running gRPC Data Provider Locally for Development"
Cohesion: 0.14
Nodes (19): resources, resources, resources, krknAI, enabled, orchestrator, resultUploader, cpu (+11 more)

### Community 112 - "docs.go"
Cohesion: 0.11
Nodes (18): acm, enabled, console, enabled, gateway, ingress, route, enabled (+10 more)

### Community 113 - "api_workflow_test.sh"
Cohesion: 0.11
Nodes (18): apiVersion, kind, app.kubernetes.io/managed-by, app.kubernetes.io/name, control-plane, metadata, labels, name (+10 more)

### Community 115 - "select-compatible-release.sh"
Cohesion: 0.11
Nodes (18): After (Multi-Active API), API Server Concurrent Operations, API Server Startup Wait, Before (Single Leader), Concurrency Safety, Controller Safety with Leader Election, Deployment Considerations, Expected Startup Logs (+10 more)

### Community 116 - "elasticsearch/types.go"
Cohesion: 0.11
Nodes (28): AffectedPods, AlertFieldFilter, CreateElasticsearchConfigResponse, DeleteElasticsearchConfigResponse, ListElasticsearchConfigsResponse, QueryAlertsRequest, QueryTelemetryRequest, RawJSON (+20 more)

### Community 117 - "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured.Unstructured"
Cohesion: 0.15
Nodes (16): Phase 12: Scenario Job Management - /scenarios/run Endpoints ✅, Phase 9: POST /scenarios Endpoint ✅, FileMount, GlobalsRequest, JobsListResponse, JobStatusResponse, publicScenarioCache, publicScenarioCacheEntry (+8 more)

### Community 118 - "post-install.sh"
Cohesion: 0.11
Nodes (19): Alerts Query API, API compatibility notes, Backup and Restore, Documentation, Ecosystem, Graph node resiliency weights, Krkn-AI Operator API, krkn-operator (+11 more)

### Community 119 - "newReportTestHandler"
Cohesion: 0.47
Nodes (7): FacetOption, QueryTelemetryResponse, TelemetryDocument, TelemetryStats, decodeTelemetry(), facetsFromBuckets(), statsFromBuckets()

### Community 120 - "Hub"
Cohesion: 0.04
Nodes (67): TestLogin_InactiveUser(), TestLogin_InvalidCredentials(), TestLogin_Success(), contains(), containsMiddle(), publicScenarioReference(), TestCreateGraphRun_TriggerPrivateRegistry(), TestCreateGraphRun_WithFileReferences() (+59 more)

### Community 121 - "rate_limiter.go"
Cohesion: 0.14
Nodes (20): ipRateLimiter, rateLimiterEntry, clientIPFromHeaders(), extractClientIP(), hostFromRemoteAddr(), isTrustedProxy(), newIPRateLimiter(), parseTrustedProxyCIDRs() (+12 more)

### Community 122 - "test-chart-exposure.sh"
Cohesion: 0.11
Nodes (17): concurrency, cancel-in-progress, group, jobs, security-and-quality, name, on, pull_request (+9 more)

### Community 123 - "test-select-compatible-release.sh"
Cohesion: 0.11
Nodes (17): concurrency, cancel-in-progress, group, jobs, test-e2e, name, on, pull_request (+9 more)

### Community 124 - "UserStatusChecker"
Cohesion: 0.17
Nodes (10): CachedUserStatusChecker, countingUserStatusChecker, userStatusCacheEntry, UserStatusChecker, NewCachedUserStatusChecker(), TestCachedUserStatusChecker(), TestCachedUserStatusChecker_EvictsExpiredEntries(), TestCachedUserStatusChecker_Invalidation() (+2 more)

### Community 125 - "krkn_ai_types.go"
Cohesion: 0.12
Nodes (25): KrknAIArtifactSummary, KrknAIConfigRequest, KrknAIConfigValidationError, KrknAIConfigValidationRequest, KrknAIConfigValidationResponse, KrknAIDiscoveryRequest, KrknAIFitnessProgression, KrknAIRunRequest (+17 more)

### Community 126 - "Deployment Guide"
Cohesion: 0.10
Nodes (21): Architecture, Build Installer Bundle, Complete Workflow Examples, Custom Push, Custom Registry, Deployment Guide, Development (Local), Environment Variables (+13 more)

### Community 127 - "github.com/krkn-chaos/krkn-operator"
Cohesion: 0.12
Nodes (17): 1. Setup gRPC Server, 2. Run Operator (new terminal), 3. Test the API (new terminal), "401 Unauthorized", 🧪 Automated Testing, "Command not found: kubectl", 🔥 Common Issues, Debugging (+9 more)

### Community 128 - "Setup"
Cohesion: 0.11
Nodes (18): Code Refactoring: getKubeconfigFromTarget() Helper ✅, Implementation Details, Phase 10: POST /scenarios/detail/{scenario_name} Endpoint ✅, Phase 11: POST /scenarios/globals/{scenario_name} Endpoint ✅, Phase 1: REST API Setup ✅, Phase 2: GET /clusters Endpoint ✅, Phase 3: Integration ✅, Phase 4: Testing ✅ (+10 more)

### Community 129 - "KrknScenarioRun"
Cohesion: 0.11
Nodes (31): krknAIRunGetCountingClient, scenarioRunWithVisibleJobs(), TestScenarioRunReconcileSkipsPendingMigration(), cancellationScenario(), clientContainsFinalizer(), newCancellationScenarioReconciler(), setScenarioPodOwner(), TestCancellationCleanupReceiptParsesCoreDecision() (+23 more)

### Community 130 - "ProviderRegistration"
Cohesion: 0.18
Nodes (9): AlertDocument, Doer, QueryAlertsResponse, executeSearch(), Client, ConnectionParams, newSearchRequest(), TestTransportKey() (+1 more)

### Community 131 - "krkn-operator"
Cohesion: 0.15
Nodes (16): service, service, monitoring, enabled, service, serviceMonitor, service, annotations (+8 more)

### Community 132 - "cloudcreds/types.go"
Cohesion: 0.14
Nodes (15): CreateCloudCredentialResponse, DeleteCloudCredentialResponse, ListCloudCredentialsResponse, UpdateCloudCredentialResponse, buildCloudCredentialSecretData(), CloudCredentialResponse, CreateCloudCredentialRequest, UpdateCloudCredentialRequest (+7 more)

### Community 133 - "Quick Start - Terminal API Local Testing"
Cohesion: 0.12
Nodes (15): apiVersion, kind, app.kubernetes.io/managed-by, app.kubernetes.io/name, metadata, labels, name, roleRef (+7 more)

### Community 134 - "Resiliency Score Feature - Frontend Implementation Guide"
Cohesion: 0.12
Nodes (15): apiVersion, kind, app.kubernetes.io/managed-by, app.kubernetes.io/name, metadata, labels, name, roleRef (+7 more)

### Community 135 - "AGENTS.md"
Cohesion: 0.14
Nodes (3): DataProviderServiceClient, GetNodesRequest, GetNodesResponse

### Community 136 - "GetEnabled"
Cohesion: 0.27
Nodes (8): rollbackImageCache, rollbackImageCheck, GetEnabled(), SetEnabled(), fakeClient(), TestGetEnabledDefaultsToTrue(), TestGetEnabledRejectsInvalidValue(), TestSetEnabledPersistsAndReadsValue()

### Community 137 - ".PostScenarioRun"
Cohesion: 0.09
Nodes (22): GraphRunDetailResponse, GraphRunSpecResponse, 1.1 Resiliency weight per graph node, 1. Request - Create GraphRun (POST /api/v1/graphruns), 2. Response - List GraphRuns (GET /api/v1/graphruns), 3. Response - Get GraphRun Detail (GET /api/v1/graphruns/:name), API Changes, Backend Implementation Details (+14 more)

### Community 138 - "trigger_contract_test.go"
Cohesion: 0.21
Nodes (12): TestFilterScenariosByIsAScenario(), TestFilterScenariosByIsAScenario_CancelledContext(), TestFilterScenariosByIsAScenario_PreservesTagMetadata(), findResponseField(), TestPostScenarioDetailTriggerFallsBackToSharedMetadata(), TestPostScenarioDetailTriggerImageContract(), TestPostScenarioDetailTriggerNotFound(), TestPostScenarioGlobalsTriggerImageContract() (+4 more)

### Community 139 - "API Workflow Test"
Cohesion: 0.12
Nodes (15): concurrency, cancel-in-progress, group, jobs, stale, name, on, schedule (+7 more)

### Community 140 - "WSUnifiedJobItem"
Cohesion: 0.07
Nodes (25): TestFilterJobsByCategoriesMatchesAnySelectedCategory(), TestFilterJobsBySubscriptionFiltersMatchesRunNamesCaseInsensitively(), TestPaginateJobItems(), compareJobsByField(), compareNaturalStrings(), computeWSJobStats(), filterJobCategoriesByVisibility(), filterJobsByCategories() (+17 more)

### Community 141 - "sync_test.go"
Cohesion: 0.10
Nodes (21): 1. Login and Get JWT Token, 2. Create KrknTargetRequest (or use existing UUID), 3. Test Terminal Command, Cleanup, Configure Operator to Use Local gRPC Server, Debug gRPC Server in PyCharm, Development Workflow, Error: "Command not found: kubectl" (+13 more)

### Community 142 - "rate_limiter_test.go"
Cohesion: 0.13
Nodes (13): Beads Task Tracking, Database and project identity, Exports and Git, Go Operators â€” Only for `project.type = "go-operator"`, graphify, Handoff, Issue lifecycle, Project Configuration (+5 more)

### Community 143 - "scenarioRunConfigurationFixture"
Cohesion: 0.09
Nodes (38): CategoryConfigurationGroup, categoryEnvironmentParameter, categoryHistoryRun, CategoryResiliencyDataPoint, CategoryResiliencyHistoryResponse, ResiliencyHistoryQueryResponse, categoryParameterProfileFingerprint(), categoryParameterProfileName() (+30 more)

### Community 144 - "🔧 TODO: Pod Recreation and Retry Logic"
Cohesion: 0.15
Nodes (15): securityContext, securityContext, operator, affinity, enabled, extraEnv, nodeSelector, olmBootstrap (+7 more)

### Community 146 - "grafana_test.go"
Cohesion: 0.10
Nodes (26): TestGetVisualizeInstanceLogs(), DeploymentConfig, NewGrafanaDeployer(), routeWithHost(), TestCreateDatasourcesSecret(), TestCreateGrafanaDeploymentIncludesDashboardSyncer(), TestCreateGrafanaRenderer(), TestCreateGrafanaSecretAddsRendererTokenToExistingSecret() (+18 more)

### Community 147 - "install-yq.sh"
Cohesion: 0.16
Nodes (14): acm, affinity, config, enabled, extraEnv, logging, nodeSelector, replicaCount (+6 more)

### Community 148 - "test-release-workflow-gates.sh"
Cohesion: 0.14
Nodes (13): apiVersion, images, name, newName, newTag, kind, namePrefix, namespace (+5 more)

### Community 149 - "Deployment"
Cohesion: 0.14
Nodes (13): apiVersion, kind, metadata, name, namespace, roleRef, apiGroup, kind (+5 more)

### Community 151 - "Building Images"
Cohesion: 0.14
Nodes (13): jobs, rebase, name, on, pull_request_target, push, permissions, contents (+5 more)

### Community 152 - "Troubleshooting"
Cohesion: 0.14
Nodes (14): with, build-args, cache-from, cache-to, context, if-no-files-found, name, password (+6 more)

### Community 153 - ".PostRestoreFromURL"
Cohesion: 0.18
Nodes (6): backupHandler, restoreEncryptionError, isAllowedUploadHost(), parseBackupPassphrase(), redactURL(), validateRestoreEncryption()

### Community 154 - "TestKeycloakOIDCIntegration"
Cohesion: 0.24
Nodes (8): integrationKeycloakAdmin, keycloakLoginAction(), newIntegrationKeycloakAdmin(), startIntegrationKeycloak(), TestKeycloakOIDCIntegration(), NewKeycloakDirectory(), TestKeycloakDirectoryListsGroupsWithClaimPaths(), TestKeycloakDirectoryPagesByRootGroups()

### Community 155 - "Troubleshooting"
Cohesion: 0.15
Nodes (12): apiVersion, appVersion, description, home, keywords, maintainers, name, url (+4 more)

### Community 156 - ".GetScenarioRunLogs"
Cohesion: 0.18
Nodes (8): validateJobsSubscriptionFilters(), visibleCategoryNames(), AuthorizationChecker, categoryVisibilityChecker, ClientMessage, Handler, JobsSubscriptionFilters, PaginationClientState

### Community 157 - "assets/README.md"
Cohesion: 0.15
Nodes (12): apiVersion, kind, metadata, name, roleRef, apiGroup, kind, name (+4 more)

### Community 158 - "GenerateFromToken"
Cohesion: 0.22
Nodes (14): makeGraphRun(), makeScenarioRun(), TestGroupRollbackJobs_UsesSourceUIDAndKeepsOrphans(), TestListJobs_GroupedRollbacksBeforePagination(), TestListJobs_IncludesStats(), TestListJobs_LimitOnlyReturnsAll(), TestListJobs_NoPagination(), TestListJobs_Paginated() (+6 more)

### Community 159 - "list_object_page"
Cohesion: 0.20
Nodes (4): list_object_page(), ClusterObjectPageTests, FakeCore, FakeCustom

### Community 160 - "NewSecretManager"
Cohesion: 0.41
Nodes (12): build_operator(), check_prerequisites(), cleanup(), create_service_account(), install_crds(), main(), print_error(), print_info() (+4 more)

### Community 161 - "KrknUserGroupSpec"
Cohesion: 0.13
Nodes (19): AvailableCommandsResponse, TestExecuteTerminal_CommandParsing(), TestExecuteTerminal_ValidationLogic(), GetAllowedCommands(), GetBlockedFlags(), CommandSpec, IsCommandAllowed(), IsSubcommandAllowed() (+11 more)

### Community 162 - "metadata_presence_test.go"
Cohesion: 0.20
Nodes (12): ClusterMetadata, NodeSummaryInfo, rawTelemetrySource, intPtr(), TestFlattenRepresentativeScenario(), TestFlattenRepresentativeScenarioDeterminesDisplayedStatusAndTimes(), TestRawTelemetrySourceFlatten(), contains() (+4 more)

### Community 163 - "krkngraphrun_controller_sanitization_test.go"
Cohesion: 0.17
Nodes (12): aiService, networkPolicy, resources, serviceToken, storage, networkPolicy, egress, enabled (+4 more)

### Community 164 - "BuildUnifiedJobList"
Cohesion: 0.17
Nodes (11): apiVersion, kind, app.kubernetes.io/managed-by, app.kubernetes.io/name, metadata, labels, name, rules (+3 more)

### Community 165 - "WorkflowResponse"
Cohesion: 0.15
Nodes (13): Configuration Options, Custom namespace, Disable console (operator only), Install on Kubernetes with Ingress, Install on OpenShift with Route, Install with ACM integration (OpenShift), Install with defaults (console enabled, ACM disabled), Installation Methods (+5 more)

### Community 166 - "contents"
Cohesion: 0.25
Nodes (8): permissions, name, needs, permissions, runs-on, create-manifests, contents, permissions

### Community 167 - "Pushing Images"
Cohesion: 0.17
Nodes (11): API, Dependencies, Development, GetNodes, Installation, krkn-operator-data-provider, Overview, Prerequisites (+3 more)

### Community 168 - "TestValidateValueAgainstSchema"
Cohesion: 0.39
Nodes (11): api_call(), cleanup(), extract_body(), extract_http_code(), log_error(), log_info(), log_step(), log_success() (+3 more)

### Community 169 - "GET methods"
Cohesion: 0.06
Nodes (35): API Requirements, /clusters, DELETE methods, GET methods, GET methods, get nodes, get pods, Grpc python service requirement (+27 more)

### Community 170 - "ComponentManifest"
Cohesion: 0.15
Nodes (7): ListComponentsResponse, Load(), TestLoad(), TestLoadRejectsInvalidManifest(), ComponentDescription, ComponentManifest, KrknComponentStatus

### Community 171 - "target"
Cohesion: 0.18
Nodes (10): apiVersion, kind, patches, path, target, resources, group, kind (+2 more)

### Community 173 - "Middleware"
Cohesion: 0.21
Nodes (8): categoryGroups(), categoryIsPublic(), categoryVisibleToUser(), publicHistoryCategory(), ExtractGroupNamesFromLabels(), TestExtractGroupNamesFromLabels(), KrknCategory, KrknCategorySpec

### Community 174 - "DataProviderServiceServer"
Cohesion: 0.18
Nodes (10): name, permissions, runs-on, steps, jobs, build-operator-amd64, name, on (+2 more)

### Community 175 - "name"
Cohesion: 0.23
Nodes (14): name, runs-on, steps, steps, COMMUNITY_OPERATORS_FORK, GH_TOKEN, KUBERNETES_OPERATORS_FORK, build-data-provider-amd64 (+6 more)

### Community 176 - "slash-to-add-label.yml"
Cohesion: 0.18
Nodes (10): permissions, uses, types, jobs, add-label, name, on, issue_comment (+2 more)

### Community 177 - "ResolvePrivateTagDigest"
Cohesion: 0.15
Nodes (12): API Reference, CreateProviderConfigRequest, Interfaces, NewProviderRegistration, NewProviderRegistrationWithConfig, Provider Configuration Functions, Provider Registration Functions, UpdateProviderConfig (+4 more)

### Community 178 - "API Workflow Test"
Cohesion: 0.18
Nodes (10): API Workflow Test, Configuration, Error Handling, krkn-operator Test Scripts, Output, Overview, Prerequisites, Testing Against Production (+2 more)

### Community 181 - "Handler"
Cohesion: 0.06
Nodes (17): Handler, convertClusterResiliencyScores(), averageResiliencyScore(), convertMetaTime(), scenarioReferenceForResponse(), BuildUnifiedJobList(), getDefaultPageSize(), runCategoryNames() (+9 more)

### Community 182 - "NewServerWithComponentNamespace"
Cohesion: 0.08
Nodes (15): KrknAIServiceConfig, Server, getTokenDuration(), TestGetTokenDuration(), TestListComponentsRouteAndAuth(), NewHandler(), discoveryResponseDeadlineMiddleware(), NewServer() (+7 more)

### Community 183 - "e2e_test.go"
Cohesion: 0.18
Nodes (13): addKnownTypes(), decodeErrorResponse(), providerConfigTestScheme(), TestGetProviderConfigByUUID_CompletedReturnsConfigData(), TestGetProviderConfigByUUID_InternalErrorReturnsSanitized500(), TestGetProviderConfigByUUID_NotFoundReturns404(), TestGetProviderConfigByUUID_PendingReturnsAccepted(), TestPostProviderConfig_FailureReturnsSanitizedError() (+5 more)

### Community 184 - "manager.yaml"
Cohesion: 0.20
Nodes (9): apiVersion, kind, app.kubernetes.io/name, control-plane, matchLabels, spec, replicas, selector (+1 more)

### Community 185 - "labels"
Cohesion: 0.20
Nodes (10): kubectl.kubernetes.io/default-container, app.kubernetes.io/managed-by, app.kubernetes.io/name, control-plane, metadata, annotations, labels, name (+2 more)

### Community 186 - "workspace_role.yaml"
Cohesion: 0.20
Nodes (9): apiVersion, kind, metadata, name, namespace, rules, apiGroups, resources (+1 more)

### Community 187 - "newProvidersHandler"
Cohesion: 0.15
Nodes (16): filterReportLines(), isReportMarkerEnd(), isReportMarkerStart(), isWebSocketDisconnectError(), maskToken(), podLogOptions(), preStartFailureReason(), sanitizeHeaders() (+8 more)

### Community 188 - "ProviderRegistration"
Cohesion: 0.40
Nodes (5): gRPC Connection Issues, Image Pull Errors, Namespace Issues, Pod Not Starting, Troubleshooting

### Community 189 - "gateway"
Cohesion: 0.22
Nodes (9): gateway, annotations, enabled, gatewayName, gatewayNamespace, hostname, path, pathType (+1 more)

### Community 190 - "containers"
Cohesion: 0.22
Nodes (9): args, command, env, image, imagePullPolicy, name, ports, volumeMounts (+1 more)

### Community 191 - "labels"
Cohesion: 0.22
Nodes (8): apiVersion, kind, app.kubernetes.io/managed-by, app.kubernetes.io/name, control-plane, metadata, labels, name

### Community 192 - "metrics_auth_role.yaml"
Cohesion: 0.22
Nodes (8): apiVersion, kind, metadata, name, rules, apiGroups, resources, verbs

### Community 193 - "role.yaml"
Cohesion: 0.22
Nodes (8): apiVersion, kind, metadata, name, rules, apiGroups, resources, verbs

### Community 194 - "Deployment"
Cohesion: 0.22
Nodes (9): bootstrapOLMResources(), main(), resolveKrknAIEnabled(), resolveMigrationNamespace(), runCRDMigrationMode(), TestResolveKrknAIEnabledPrecedence(), TestResolveMigrationNamespacePrefersHookNamespace(), TestRunCRDMigrationMode() (+1 more)

### Community 195 - "publish-olm-bundles"
Cohesion: 0.22
Nodes (9): IMAGE_NAMESPACE, REGISTRY, USE_IMAGE_DIGESTS, publish-olm-bundles, env, name, needs, permissions (+1 more)

### Community 196 - "entries"
Cohesion: 0.25
Nodes (8): entries, defaultChannel, entries, name, package, replaces, schema, schema

### Community 197 - "elasticsearch/validate.go"
Cohesion: 0.16
Nodes (13): CreateElasticsearchConfigRequest, UpdateElasticsearchConfigRequest, RemoveElasticsearchGrafanaURLAnnotations(), TestRemoveElasticsearchGrafanaURLAnnotations(), TestFlattenRedactsParameters(), strPtr(), TestValidateCreateRequest(), TestValidateUpdateRequest() (+5 more)

### Community 198 - "manager/kustomization.yaml"
Cohesion: 0.25
Nodes (7): apiVersion, images, name, newName, newTag, kind, resources

### Community 199 - "spec"
Cohesion: 0.25
Nodes (8): type, runAsNonRoot, seccompProfile, securityContext, serviceAccountName, terminationGracePeriodSeconds, volumes, spec

### Community 200 - "metrics_reader_role.yaml"
Cohesion: 0.25
Nodes (7): apiVersion, kind, metadata, name, rules, nonResourceURLs, verbs

### Community 201 - "config.yaml"
Cohesion: 0.25
Nodes (7): apiVersion, kind, metadata, name, stages, parallel, tests

### Community 202 - "submit-operatorhub-catalog"
Cohesion: 0.22
Nodes (9): RELEASE_TAG, submit-operatorhub-catalog, env, env, if, name, needs, permissions (+1 more)

### Community 205 - "KrknWorkspace"
Cohesion: 0.17
Nodes (5): CanAccess(), TestCanAccess(), KrknComponent, KrknWorkspace, KrknWorkspaceSpec

### Community 207 - "volumes"
Cohesion: 0.29
Nodes (7): volumes, sizeLimit, sizeLimit, sizeLimit, output, tmp, uploadState

### Community 208 - "sync_test.go"
Cohesion: 0.10
Nodes (16): ConfigStoreInitializer, NewConfigStoreInitializer(), TestConfigStoreInitializer_NeedLeaderElection(), TestConfigStoreInitializer_Start_ConfigMapNotFound(), TestConfigStoreInitializer_Start_Success(), Store, SyncConfigMapToStore(), TestRoundTrip() (+8 more)

### Community 209 - "entries"
Cohesion: 0.33
Nodes (6): entries, entries, name, package, schema, schema

### Community 210 - "GenerateFromToken"
Cohesion: 0.18
Nodes (16): CreateTargetRequest, UpdateTargetRequest, generateKubeconfigFromCredentialsType(), generateKubeconfigFromKubeconfigType(), generateKubeconfigFromRequest(), generateKubeconfigFromTokenType(), TestCreateTarget_DuplicateClusterName(), TestCreateTarget_WithKubeconfig() (+8 more)

### Community 212 - "TestKrknGraphRun_ValidateGraph"
Cohesion: 0.33
Nodes (5): SanitizeNodeIDForKubernetes(), stringPtr(), TestCollisionDetection(), TestKrknGraphRun_ValidateGraph(), TestSanitizeNodeIDForKubernetes()

### Community 213 - "Optional Krkn-AI with OLM on OpenShift"
Cohesion: 0.22
Nodes (9): 1. Build a development bundle, 2. Install with AI disabled, 3. Enable AI, 4. Verify a run, Disable, upgrade, and remove, Optional Krkn-AI with OLM on OpenShift, Prerequisites, Reset a disposable test installation (+1 more)

### Community 214 - "submit-community-catalog"
Cohesion: 0.33
Nodes (6): submit-community-catalog, if, name, needs, runs-on, steps

### Community 215 - "Compute"
Cohesion: 0.22
Nodes (5): ComputeJobStats(), TestComputeJobStats(), Compute(), JobCounter, Summary

### Community 217 - "setup-ocm-and-operator.sh"
Cohesion: 0.67
Nodes (5): log_error(), log_info(), log_warn(), setup-ocm-and-operator.sh script, wait_for_condition()

### Community 218 - "updateStrategy"
Cohesion: 0.40
Nodes (5): maxSurge, maxUnavailable, updateStrategy, rollingUpdate, type

### Community 219 - "ScenarioRunRequest"
Cohesion: 0.40
Nodes (5): Available Make Targets, Build Targets, Deployment Targets, Other Targets, Push Targets

### Community 222 - "steps"
Cohesion: 0.40
Nodes (5): name, permissions, runs-on, steps, build-data-provider-arm64

### Community 223 - "steps"
Cohesion: 0.40
Nodes (5): name, permissions, runs-on, steps, build-operator-arm64

### Community 224 - "Frontend Implementation Flow"
Cohesion: 0.29
Nodes (7): 1. Initial Load, 2. First Admin Registration, 3. Login, 4. Authenticated Requests, 5. Role-Based UI, 6. Logout, Frontend Implementation Flow

### Community 225 - "contains"
Cohesion: 0.33
Nodes (6): contains(), findSubstring(), TestValidateFileGroups(), TestValidateUserFilePermissions(), ValidateFileGroups(), ValidateUserFilePermissions()

### Community 226 - "livenessProbe"
Cohesion: 0.50
Nodes (4): livenessProbe, httpGet, initialDelaySeconds, periodSeconds

### Community 227 - "readinessProbe"
Cohesion: 0.50
Nodes (4): readinessProbe, httpGet, initialDelaySeconds, periodSeconds

### Community 228 - "olm/kustomization.yaml"
Cohesion: 0.50
Nodes (3): apiVersion, kind, resources

### Community 230 - ".gosec.yaml"
Cohesion: 0.50
Nodes (3): exclude-dirs, exclude-generated, excludes

### Community 231 - "channel-head.sh"
Cohesion: 0.50
Nodes (3): OLM_CHANNEL_NAME, OLM_PACKAGE_NAME, channel-head.sh script

### Community 232 - "select-ai-release.sh"
Cohesion: 0.83
Nodes (3): inspect_image(), select-ai-release.sh script, usage()

### Community 233 - "decodeTelemetry"
Cohesion: 0.20
Nodes (11): GrafanaDashboard, TestValidateCreateRequest(), ValidateCreateRequest(), CreateVisualizeRequest, CreateVisualizeResponse, DashboardsResponse, DeleteVisualizeResponse, ListVisualizeInstancesResponse (+3 more)

### Community 237 - "resources"
Cohesion: 0.67
Nodes (3): resources, limits, requests

### Community 238 - "securityContext"
Cohesion: 0.67
Nodes (3): securityContext, allowPrivilegeEscalation, capabilities

### Community 244 - "Setup"
Cohesion: 0.40
Nodes (5): 1. Create Virtual Environment (Python 3.11), 2. Install Dependencies, 3. Verify Generated Stubs, 4. Start gRPC Server, Setup

### Community 245 - "ssrf.go"
Cohesion: 0.16
Nodes (10): responseWriter, guardedCheckRedirect(), guardedDialContext(), TestGuardedCheckRedirect(), TestQueryTelemetryAllowsUnrestrictedLoopback(), TestValidateDestinationIP(), TestValidateDestinationURL(), validateDestinationIP() (+2 more)

### Community 261 - ".GetScenarioRunLogs"
Cohesion: 0.23
Nodes (16): checkWebSocketOriginV2(), TestCheckWebSocketOriginV2(), checkWebSocketOrigin(), TestCheckWebSocketOrigin(), canonicalOrigin(), defaultPort(), IsAllowedCookieOrigin(), IsAllowedOrigin() (+8 more)

### Community 267 - "Available Make Targets"
Cohesion: 0.08
Nodes (32): aiRunRegistryImages, KrknAIRunReconciler, indexChildRun(), aiResourceName(), aiRunLabelValue(), artifactsFinalizationPending(), buildOrchestratorPod(), completionTime() (+24 more)

### Community 268 - "krkngraphrun_controller_sanitization_test.go"
Cohesion: 0.83
Nodes (3): isAlphanumeric(), isValidLabelChar(), TestSanitizeNodeID()

### Community 270 - "KrknGraphRunStatus"
Cohesion: 0.15
Nodes (4): GraphRunSummary, KrknAIRunStatus, KrknGraphRunStatus, KrknWorkspaceStatus

### Community 271 - "GraphClusterScore"
Cohesion: 0.10
Nodes (40): newAWSTestSecret(), newCloudCredScheme(), newGCPTestSecret(), newGroupedAWSSecret(), TestCloudCredentialsRouter_MethodNotAllowed(), TestCloudCredentialsRouter_SubpathMethodNotAllowed(), TestCreateCloudCredential_AWS_Success(), TestCreateCloudCredential_DuplicateName() (+32 more)

### Community 273 - "inspect.go"
Cohesion: 0.47
Nodes (4): KrknAIRunPodConfigFromEnv(), TestKrknAIRunPodConfigPreservesBoundsWithPartialOverrides(), TestKrknAIRunPodConfigRejectsInvalidResources(), TestKrknAIRunPodConfigRejectsInvalidVolumeBounds()

### Community 275 - "restore_state.go"
Cohesion: 0.15
Nodes (15): JobStatus, JobTracker, restoreCoordinator, restoreLease, newBackupHandler(), parseAllowedUploadHosts(), decodeRestoreJob(), NewKubernetesJobTracker() (+7 more)

### Community 276 - "🔧 TODO: Pod Recreation and Retry Logic"
Cohesion: 0.40
Nodes (5): newProvider(), newProvidersHandler(), TestListProviders_Empty(), TestListProviders_ScopedToNamespace(), TestUpdateProviderStatus()

### Community 278 - "KrknOperatorTargetProviderConfigStatus"
Cohesion: 0.40
Nodes (5): Build Both Images, Build Individual Images, Building Images, Custom Registry/Images, Using Podman

### Community 280 - "KrknUserGroup"
Cohesion: 0.08
Nodes (18): categoryHistoryScore, containsString(), filterCategoryHistoryScoresByCluster(), filterGraphHistoryScoresByPermission(), filterScenarioHistoryScoresByPermission(), graphHistoryScores(), runHasAnyCategory(), scenarioHistoryScores() (+10 more)

### Community 281 - "ScenariosResponse"
Cohesion: 0.33
Nodes (6): Custom Images, Custom Namespace, Deployment, Install CRDs Only, OpenShift Deployment, Quick Deploy

### Community 285 - "parseKrknAIScenarioQuery"
Cohesion: 0.18
Nodes (7): krknAIArchiveManifest, krknAIArchiveManifestFile, krknAIScenarioQuery, Identity provider management, matchesKrknAIScenarioFilter(), parseKrknAIScenarioQuery(), enabled()

### Community 290 - "RouteURL"
Cohesion: 0.14
Nodes (16): aiContainerMatches(), aiDeploymentFieldsMatch(), containsAccessMode(), hasExactlyOneAIContainer(), hasExactlyOneAIVolume(), hasExactlyOneNamedValue(), podSecurityContextMatches(), reconcileAIContainer() (+8 more)

### Community 296 - "StripCloudEnvVars"
Cohesion: 0.50
Nodes (4): IsCloudEnvVar(), StripCloudEnvVars(), TestIsCloudEnvVar(), TestStripCloudEnvVars()

## Knowledge Gaps
- **21 isolated node(s):** `github.com/krkn-chaos/krkn-operator`, `OLM_PACKAGE_NAME`, `OLM_CHANNEL_NAME`, `ICON_BASE64`, `ICON_MEDIATYPE` (+16 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 2072 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **49 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Handler` connect `Handler` to `main.go`, `net/http.Request`, `ProviderRegistration`, `GetEnabled`, `handlers_test.go`, `.checkRollbackImage`, `k8s.io/api/core/v1.Secret`, `ai.go`, `KrknUserGroup`, `.PostRestoreFromURL`, `backup_restore_handlers_test.go`, `github.com/krkn-chaos/krknctl/pkg/provider/models.RegistryV2`, `preparedJobResources`, `NewServerWithComponentNamespace`, `.CreateWorkflow`, `TokenGenerator`, `newProvidersHandler`, `.PostScenarioRun`, `context.Context`, `.CreateVisualizeInstance`, `.UpdateCategory`, `k8s.io/apimachinery/pkg/apis/meta/v1/unstructured.Unstructured`, `UserStatusChecker`?**
  _High betweenness centrality (0.030) - this node is a cross-community bridge._
- **What connects `github.com/krkn-chaos/krkn-operator`, `OLM_PACKAGE_NAME`, `OLM_CHANNEL_NAME` to the rest of the system?**
  _21 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.07015133097264063 - nodes in this community are weakly interconnected._
- **Why does `KrknWorkspace` connect `KrknWorkspace` to `main.go`, `net/http.Request`, `context.Context`, `KrknTargetRequest`, `wsorigin.go`, `.checkRollbackImage`, `KrknGraphRunStatus`, `.DeepCopy`, `ScenariosResponse`?**
  _High betweenness centrality (0.018) - this node is a cross-community bridge._
- **Should `testing.T` be split into smaller, more focused modules?**
  _Cohesion score 0.009745293466223699 - nodes in this community are weakly interconnected._
- **Why does `KrknOperatorTargetProviderConfig` connect `KrknOperatorTargetProviderConfig` to `main.go`, `context.Context`, `wsorigin.go`, `Publisher`, `k8s.io/apimachinery/pkg/apis/meta/v1.Time`, `KrknWorkspace`, `.DeepCopy`, `category_parameter_profile.go`?**
  _High betweenness centrality (0.014) - this node is a cross-community bridge._
- **Should `net/http.Request` be split into smaller, more focused modules?**
  _Cohesion score 0.04782608695652174 - nodes in this community are weakly interconnected._