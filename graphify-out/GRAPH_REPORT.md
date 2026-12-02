# Graph Report - krkn-operator  (2026-11-30)

## Corpus Check
- 438 files · ~558,211 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 20 file(s) not represented in the graph (top: (none) 13, .jsonl 2, .toml 1)

## Summary
- 6563 nodes · 22567 edges · 280 communities (238 shown, 42 thin omitted)
- Extraction: 92% EXTRACTED · 8% INFERRED · 0% AMBIGUOUS · INFERRED: 1783 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `ab1694c9`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- main.go
- testing.T
- Handler
- InjectCredentials
- .createKrknAIRun
- rollbackTestHandler
- ResolveGraph
- github.com/krkn-chaos/krknctl/pkg/verify.SignatureStatus
- utils.go
- TestKeycloakOIDCIntegration
- handlers_test.go
- Broadcaster
- .checkRollbackImage
- addAdminContext
- k8s.io/api/core/v1.Secret
- GetClaimsFromContext
- render-bundle.sh
- server.py
- category_run_configuration.go
- ai.go
- .DeepCopyInto
- user_handlers_test.go
- elasticsearch/client_test.go
- scenarioRunConfigurationFixture
- elasticsearch/types.go
- installer.go
- Middleware
- k8s.io/apimachinery/pkg/apis/meta/v1.Time
- GraphClusterScore
- client.go
- backup_restore_handlers_test.go
- ScenarioReference
- Server
- .QueryTelemetryPage
- KrknOperatorTargetProviderConfig
- github.com/krkn-chaos/krknctl/pkg/provider/models.RegistryV2
- .DeepCopy
- k8s.io/apimachinery/pkg/apis/meta/v1.TypeMeta
- TokenGenerator
- watcher_test.go
- PROGRESS-MVP.md
- rate_limiter_test.go
- github.com/krkn-chaos/krknctl/pkg/provider/models.RegistryV2
- wsorigin.go
- WSUnifiedJobItem
- migration_test.go
- notify-operator-docs.test.js
- converter_test.go
- ssrf.go
- KrknScenarioRunSpec
- Hub
- ScenarioRunRequest
- POST methods
- captureLogSink
- providerConfigTestScheme
- newReportTestHandler
- cloudcreds/types.go
- .CreateWorkflow
- dataprovider_grpc.pb.go
- net/http.Handler
- KrknScenarioRunSpec
- k8s.io/apimachinery/pkg/apis/meta/v1.Time
- identity_provider_store.go
- scenario_catalog_cache_test.go
- Publisher
- installer_test.go
- buildClusterAPIURLMap
- buildContainerImageFromReference
- context.Context
- Handler
- encoding/json.RawMessage
- category_run_configuration.go
- files/validation_test.go
- KrknUser
- PROGRESS-MVP.md
- Server
- KrknOperatorTargetProvider
- KrknScenarioRun
- BuildUnifiedJobList
- HashPassword
- ExecuteKubectlRequest
- migration_test.go
- aiLabels
- .extractAndStoreReports
- category_parameter_profile.go
- GraphClusterScore
- GenerateFromToken
- InjectCredentials
- ScenariosResponse
- metadata_presence_test.go
- ExternalGroupMapping
- KrknOperatorTargetProviderConfig
- sortKrknAIScenarios
- k8s.io/apimachinery/pkg/apis/meta/v1.Time
- Moving from direct scenario creation to CRD approach
- ProviderRegistration
- Provider Configuration API Specification
- .PostScenarioDetail
- dataprovider.pb.go
- TestKrknGraphRun_ValidateGraph
- Scenario workspaces on a shared PVC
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
- test-open-kubernetes-operators-pr.sh
- k8s.io/apimachinery/pkg/apis/meta/v1/unstructured.Unstructured
- post-install.sh
- newReportTestHandler
- Hub
- rate_limiter.go
- test-chart-exposure.sh
- test-select-compatible-release.sh
- .authorizeKrknAIRun
- debug-cluster-permissions.sh
- notify-operator-docs.sh
- github.com/krkn-chaos/krkn-operator
- Setup
- newAIRunFixture
- ProviderRegistration
- krkn-operator
- cloudcreds/types.go
- Quick Start - Terminal API Local Testing
- Resiliency Score Feature - Frontend Implementation Guide
- AGENTS.md
- POST methods
- krkn-operator-data-provider
- time.Duration
- API Workflow Test
- response_helpers.go
- sync_test.go
- rate_limiter_test.go
- SyncConfigMapToStore
- 🔧 TODO: Pod Recreation and Retry Logic
- Frontend Implementation Flow
- .executeKubectlViaGRPC
- install-yq.sh
- test-release-workflow-gates.sh
- Deployment
- Available Make Targets
- Building Images
- Troubleshooting
- KrknUserGroup
- ScenariosResponse
- Troubleshooting
- .GetScenarioRunLogs
- assets/README.md
- GenerateFromToken
- ValidateQueryRequest
- NewSecretManager
- KrknUserGroupSpec
- Building Images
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
- k8s.io/client-go/kubernetes.Interface
- NewServerWithComponentNamespace
- e2e_test.go
- manager.yaml
- labels
- workspace_role.yaml
- newProvidersHandler
- Troubleshooting
- gateway
- containers
- labels
- metrics_auth_role.yaml
- role.yaml
- Troubleshooting
- publish-olm-bundles
- entries
- ai_test.go
- manager/kustomization.yaml
- spec
- metrics_reader_role.yaml
- config.yaml
- submit-operatorhub-catalog
- Pushing Images
- job.go
- dataProviderServiceClient
- Optional Krkn-AI with OLM on OpenShift
- volumes
- sync_test.go
- entries
- KrknCategory
- Krkn-Operator Roadmap
- TestKrknGraphRun_ValidateGraph
- GrafanaDeployer
- submit-community-catalog
- Compute
- KrknAIRun
- setup-ocm-and-operator.sh
- updateStrategy
- countClustersFromTargetData
- TestValidateValueAgainstSchema
- .UpdateUserGroup
- steps
- steps
- grafana_test.go
- buildClusterAPIURLMap
- livenessProbe
- readinessProbe
- olm/kustomization.yaml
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
- installer_test.go
- validateInlineDestination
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
- wsorigin.go
- generate_proto.sh
- debug-cluster-permissions.sh
- notify-operator-docs.sh
- github.com/krkn-chaos/krkn-operator
- TelemetryDocument
- GetUserGroups
- krknairun_config_test.go
- README.md
- inspect.go
- contains
- JobTracker
- Available Make Targets
- probeAITags
- CategoryResponse
- DataProviderServiceServer
- OIDCState
- scenarioImageResolutionError

## God Nodes (most connected - your core abstractions)
1. `Handler` - 306 edges
2. `writeJSONError()` - 170 edges
3. `NewTestHandler()` - 170 edges
4. `writeJSON()` - 126 edges
5. `createAdminContext()` - 105 edges
6. `KrknScenarioRun` - 80 edges
7. `GetClaimsFromContext()` - 75 edges
8. `newEsScheme()` - 57 edges
9. `setupUserTestHandler()` - 52 edges
10. `KrknGraphRun` - 43 edges

## Surprising Connections (you probably didn't know these)
- `4. Verify a run` --references--> `KrknAIRun`  [INFERRED]
  docs/olm-openshift-krkn-ai.md → api/v1alpha1/krknairun_types.go
- `2. Run the operator` --references--> `KrknComponent`  [INFERRED]
  README.md → api/v1alpha1/krkncomponent_types.go
- `BREAKING CHANGES` --references--> `KrknOperatorTarget`  [INFERRED]
  spec.orig/REQUIREMENTS.md → api/v1alpha1/krknoperatortarget_types.go
- `Overview` --references--> `KrknOperatorTarget`  [INFERRED]
  spec.orig/REQUIREMENTS.md → api/v1alpha1/krknoperatortarget_types.go
- `3. Create Provider Config Request` --references--> `KrknOperatorTargetProviderConfig`  [INFERRED]
  docs/api-provider-config-spec.md → api/v1alpha1/krknoperatortargetproviderconfig_types.go

## Import Cycles
- None detected.

## Communities (280 total, 42 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.07
Nodes (33): availableWorkspacePVC, CategoryEntityAssociationResponse, CreateCategoryRequest, createIdentityProviderRequest, krknAIScenarioKey, OIDCBlock, patchIdentityProviderRequest, ResiliencyHistoryQueryRequest (+25 more)

### Community 1 - "testing.T"
Cohesion: 0.01
Nodes (272): cancellationValidationObject(), TestRunCancellationValidation(), TestKrknUserCreation(), TestKrknUserList(), TestKrknUserRoles(), TestKrknUserStatus(), TestKrknUserValidation(), TestScenarioReferenceValidate() (+264 more)

### Community 2 - "Handler"
Cohesion: 0.06
Nodes (24): Handler, buildCategoryResponse(), buildCategoryVisibilityLabels(), categoryErrorCode(), replaceCategoryVisibilityLabels(), validateCategoryColor(), validateCategoryName(), validateCategoryRequest() (+16 more)

### Community 3 - "InjectCredentials"
Cohesion: 0.05
Nodes (145): countingGetClient, esDoerFunc, TestCloudCredentialContract_ConsolePayloadToCRDToSecretKeyRef(), TestCloudCredentialContract_GraphRunStripsNodeEnv(), newAWSTestSecret(), newCloudCredScheme(), newGCPTestSecret(), newGroupedAWSSecret() (+137 more)

### Community 4 - ".createKrknAIRun"
Cohesion: 0.11
Nodes (15): deriveLogicalName(), decodeKrknAIRequest(), TestKrknAIConfigOwnerCanListAndReadSavedConfig(), validateKrknAIRegistrySelection(), validateKrknAIRunName(), validateKubernetesResourceName(), BuildFileAnnotations(), BuildFileLabels() (+7 more)

### Community 5 - "rollbackTestHandler"
Cohesion: 0.18
Nodes (31): RollbackAvailability, RollbackState, rollbackProbeName(), rollbackRunAttemptName(), rollbackRunName(), decodeRollbackResponse(), rollbackAvailableProbe(), rollbackRegistrySecret() (+23 more)

### Community 6 - "ResolveGraph"
Cohesion: 0.15
Nodes (13): FromKrknctlScenarioSet(), publicScenarioReference(), publicScenario(), TestFromKrknctlScenarioSetCreatesPublicReferences(), TestToKrknctlScenarioSetUsesScenarioReference(), ToKrknctlScenarioSet(), MapScenarioNodeToScenarioRunSpec(), ResolveGraph() (+5 more)

### Community 7 - "github.com/krkn-chaos/krknctl/pkg/verify.SignatureStatus"
Cohesion: 0.27
Nodes (5): publicSignatureCache, publicSignatureCacheEntry, publicSignatureCachingProvider, InvalidImageSignatureError, isDefinitiveSignatureStatus()

### Community 8 - "utils.go"
Cohesion: 0.24
Nodes (12): GetNonEmptyLines(), GetProjectDir(), InstallCertManager(), InstallPrometheusOperator(), IsCertManagerCRDsInstalled(), IsPrometheusCRDsInstalled(), LoadImageToKindClusterWithName(), Run() (+4 more)

### Community 9 - "TestKeycloakOIDCIntegration"
Cohesion: 0.07
Nodes (20): integrationKeycloakAdmin, pagedTestDirectory, KeycloakDirectory, OIDCClient, PagedGroupDirectory, newIntegrationKeycloakAdmin(), startIntegrationKeycloak(), TestKeycloakOIDCIntegration() (+12 more)

### Community 10 - "handlers_test.go"
Cohesion: 0.04
Nodes (100): failingWorkspaceGetClient, newCategoryRequest(), newCategoryRequestAs(), newCategoryTestGroup(), newCategoryTestHandler(), newCategoryTestUser(), TestCategoriesRouterCRUD(), TestCategoriesRouterGroupCreationRequiresMembership() (+92 more)

### Community 11 - "Broadcaster"
Cohesion: 0.05
Nodes (40): ActiveRunsOverviewResponse, AddGroupMemberRequest, AddGroupMemberResponse, ChangePasswordRequest, ChangePasswordResponse, ClusterResiliencyScoreResponse, CreateTargetResponse, CreateUserGroupResponse (+32 more)

### Community 12 - ".checkRollbackImage"
Cohesion: 0.12
Nodes (21): workspaceInfo, Reuse from another operator, workspaceInfoFromCR(), migrationPending(), resolveManagedClusterKubeconfig(), Available(), Mount(), Resolve() (+13 more)

### Community 13 - "addAdminContext"
Cohesion: 0.08
Nodes (46): krknAIArchiveTestFile, krknAIRunReadHookClient, krknAIScenarioIndexFixture, krknAIArchiveManifestJSON(), krknAIArchiveTestEntry(), newKrknAIArchiveTestHandler(), TestKrknAIRunArchiveDownloadContainsCommittedTextAndBinaryFiles(), TestKrknAIRunArchiveDownloadPropagatesMissingManifest() (+38 more)

### Community 14 - "k8s.io/api/core/v1.Secret"
Cohesion: 0.05
Nodes (50): cloudCredentialAccessContext, updateCloudCredentialSecretData(), buildConnectionParams(), buildConnectionParamsForIndex(), buildElasticsearchConfigResponse(), canAccessElasticsearchConfig(), buildRegistryInfo(), buildRegistryResponse() (+42 more)

### Community 15 - "GetClaimsFromContext"
Cohesion: 0.04
Nodes (45): required, GH_TOKEN, INPUT_OPERATOR_TAG, OPERATOR_REPO_ROOT, PUSHED_TAG, SOURCE_RELEASE_CHART, WORKFLOW_RUN_HEAD_SHA, operator_tag (+37 more)

### Community 16 - "render-bundle.sh"
Cohesion: 0.06
Nodes (37): channel_has_entries(), ensure_catalog_channel(), catalog-channel.sh script, update_default_channel(), write_release_config(), catalog_submit_checkout(), catalog_submit_open_pr(), catalog-submit.sh script (+29 more)

### Community 17 - "server.py"
Cohesion: 0.06
Nodes (6): add_DataProviderServiceServicer_to_server(), DataProviderService, DataProviderServiceServicer, DataProviderServiceStub, DataProviderServicer, serve()

### Community 18 - "category_run_configuration.go"
Cohesion: 0.07
Nodes (56): addAdminContext(), addUserContext(), createTestAdminUser(), setupFilesTestHandler(), TestCanAccessFile(), TestCreateFile(), TestCreateFile_DefaultFilePurpose(), TestCreateFile_DuplicateName() (+48 more)

### Community 19 - "ai.go"
Cohesion: 0.09
Nodes (33): krknAIPodOptions, KrknAIRunPodConfig, AIConfigFromEnv(), aiContainerMatches(), aiDeployment(), aiDeploymentFieldsMatch(), containsAccessMode(), decodeStrictJSON() (+25 more)

### Community 20 - ".DeepCopyInto"
Cohesion: 0.03
Nodes (29): ClustersResponse, KrknTargetRequestReconciler, CanAccess(), TestCanAccess(), ClusterHealthStatus, ClusterTarget, GraphScenario, KrknAIRunList (+21 more)

### Community 21 - "user_handlers_test.go"
Cohesion: 0.10
Nodes (17): imageResolver, imageSignatureVerifier, KrknGraphRunReconciler, TestGraphRunReconcileSkipsPendingMigration(), TestGraphRunCancelledChildDoesNotLeaveGraphRunning(), TestLoadFileConfigMapByID(), TestTranslateVolumesToFileMounts(), isAlphanumeric() (+9 more)

### Community 22 - "elasticsearch/client_test.go"
Cohesion: 0.06
Nodes (45): doerFunc, rawTelemetrySource, roundTripperFunc, NewClient(), intPtr(), scenarioParametersSchema(), TestBaseURL(), TestBuildSearchSortMappingsAndDefaults() (+37 more)

### Community 23 - "scenarioRunConfigurationFixture"
Cohesion: 0.09
Nodes (37): CategoryConfigurationGroup, categoryEnvironmentParameter, categoryHistoryRun, CategoryResiliencyDataPoint, CategoryResiliencyHistoryResponse, ResiliencyHistoryQueryResponse, categoryParameterProfileFingerprint(), categoryParameterProfileName() (+29 more)

### Community 24 - "elasticsearch/types.go"
Cohesion: 0.05
Nodes (38): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+30 more)

### Community 25 - "installer.go"
Cohesion: 0.05
Nodes (38): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+30 more)

### Community 26 - "Middleware"
Cohesion: 0.14
Nodes (37): clusterJobImage, clusterJobProvider, clusterJobRetries, graphScenarioReferences, migrationBlockedError, migrationPlan, migrationStats, resiliencyScoreStatus (+29 more)

### Community 27 - "k8s.io/apimachinery/pkg/apis/meta/v1.Time"
Cohesion: 0.05
Nodes (38): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+30 more)

### Community 28 - "GraphClusterScore"
Cohesion: 0.05
Nodes (38): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, app.kubernetes.io/name, metadata (+30 more)

### Community 29 - "client.go"
Cohesion: 0.18
Nodes (19): facetField, Option, sortField, StatusError, buildAlertsSearchBodyWithSort(), buildFacetAggs(), buildFilterClauses(), buildSearchBody() (+11 more)

### Community 30 - "backup_restore_handlers_test.go"
Cohesion: 0.15
Nodes (22): NewJobTracker(), createMultipartBody(), createTestHandler(), TestGetRestoreStatusAdminOnly(), TestGetRestoreStatusTrackedJob(), TestGetRestoreStatusUnknownJob(), TestHandlerShutdownCancelsContext(), TestJobTrackerEviction() (+14 more)

### Community 31 - "ScenarioReference"
Cohesion: 0.14
Nodes (17): TestLegacyScenarioIdentityRemainsDecodable(), TestResolveScenarioReferenceMigratesOnlyLegacyIdentity(), publicScenarioReference(), TestCreateScenarioRun_ResiliencyScore(), buildContainerImage(), buildContainerImageFromReference(), getTestConfig(), privateReference() (+9 more)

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
Cohesion: 0.14
Nodes (14): mockScenarioProvider, registryImagesResult, scenarioDetailResult, ScenarioTag, createScenarioProvider(), fetchScenarioCatalog(), filterScenariosByIsAScenario(), filterScenariosByIsAScenarioComplete() (+6 more)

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

### Community 41 - "rate_limiter_test.go"
Cohesion: 0.25
Nodes (11): newIPRateLimiter(), rateLimitMiddleware(), TestIPRateLimiter_AllowsUnderLimit(), TestIPRateLimiter_BlocksOverLimit(), TestIPRateLimiter_Cleanup(), TestIPRateLimiter_CleanupPreservesFresh(), TestIPRateLimiter_EvictsOldestWhenAtCapacity(), TestIPRateLimiter_SeparateLimitersPerIP() (+3 more)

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
Cohesion: 0.09
Nodes (27): bootstrapOLMResources(), main(), resolveKrknAIEnabled(), resolveMigrationNamespace(), runCRDMigrationMode(), TestResolveKrknAIEnabledPrecedence(), TestResolveMigrationNamespacePrefersHookNamespace(), TestRunCRDMigrationMode() (+19 more)

### Community 49 - "KrknScenarioRunSpec"
Cohesion: 0.05
Nodes (36): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, metadata, annotations (+28 more)

### Community 50 - "Hub"
Cohesion: 0.05
Nodes (36): jsonPath, name, type, controller-gen.kubebuilder.io/version, apiVersion, kind, metadata, annotations (+28 more)

### Community 51 - "ScenarioRunRequest"
Cohesion: 0.18
Nodes (12): Phase 12: Scenario Job Management - /scenarios/run Endpoints ✅, Phase 9: POST /scenarios Endpoint ✅, FileMount, GlobalsRequest, JobsListResponse, JobStatusResponse, ScenarioRunRequest, ScenariosRequest (+4 more)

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
Nodes (64): clearLegacyKeycloakEnvironment(), createTestGroup(), createTestIdentityProvider(), deleteIdentityProviderRequest(), getTestGroup(), postTestIdentityProviderRequest(), TestDeleteIdentityProviderIsRecoverableAfterGroupCleanupFailure(), TestDeleteIdentityProviderIsRecoverableAfterTombstoneUpdateFailure() (+56 more)

### Community 57 - ".CreateWorkflow"
Cohesion: 0.08
Nodes (30): AvailableFilesResponse, ListFilesResponse, buildFileInfo(), buildFileResponse(), extractLogicalName(), convertConfigMapToWorkflowInfo(), convertFileResponseToWorkflow(), extractIDFromPath() (+22 more)

### Community 58 - "dataprovider_grpc.pb.go"
Cohesion: 0.16
Nodes (5): UnimplementedDataProviderServiceServer, UnsafeDataProviderServiceServer, _DataProviderService_ExecuteKubectl_Handler(), _DataProviderService_GetNodes_Handler(), RegisterDataProviderServiceServer()

### Community 59 - "net/http.Handler"
Cohesion: 0.14
Nodes (11): Role, discoveryResponseDeadlineMiddleware(), loggingMiddleware(), maxBodySizeMiddleware(), requestQueryForLog(), TestDiscoveryResponseDeadlineIsRouteSpecific(), TestMaxBodySizeMiddleware(), TestRequestQueryForLogRedactsOIDCCallback() (+3 more)

### Community 60 - "KrknScenarioRunSpec"
Cohesion: 0.18
Nodes (8): KrknScenarioRunSpec, compareScenarioRunConfigurations(), compareStringMaps(), optionalBoolValue(), sameScenarioFiles(), sameScenarioReference(), FileMount, RollbackSource

### Community 61 - "k8s.io/apimachinery/pkg/apis/meta/v1.Time"
Cohesion: 0.06
Nodes (34): capabilities, categories, containerImage, description, repository, support, apiVersion, supported (+26 more)

### Community 62 - "identity_provider_store.go"
Cohesion: 0.06
Nodes (32): identityProviderConfig, IdentityProviderResponse, identityProviderStore, invalidIdentityProvider, k8sUserStatusChecker, Adding another OIDC provider, decodeProviderJSON(), providerResponse() (+24 more)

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
Cohesion: 0.02
Nodes (77): assigningUIDClient, blockingGroupUpdateClient, completeAIRunOnCancelClient, ErrorResponse, failOnceGroupUpdateClient, failOnceTombstoneUpdateClient, historyQueryCountingClient, logSocketChecker (+69 more)

### Community 69 - "Handler"
Cohesion: 0.07
Nodes (29): env, CHART_REPO, GH_TOKEN, IMAGE_REGISTRY, REGISTRY, jobs, notify-website, release-chart (+21 more)

### Community 70 - "encoding/json.RawMessage"
Cohesion: 0.18
Nodes (10): esAlertSearchResponse, filterAggregation, termsAggregation, findNamespace(), isSensitiveKey(), namespaceFromParameters(), redactSensitiveParameters(), redactValueWithTracking() (+2 more)

### Community 71 - "category_run_configuration.go"
Cohesion: 0.12
Nodes (22): GraphRunCreateRequest, GraphScenarioNode, appendGraphSignaturePart(), compareGraphConfigurations(), compareGraphConfigurationsWithStableNodeIDs(), compareGraphNodeConfigurations(), compareGraphRunConfigurations(), graphConfigurationSignature() (+14 more)

### Community 72 - "files/validation_test.go"
Cohesion: 0.07
Nodes (28): MIN_KUBE_VERSION, VERSION, version, jobs, render-and-validate, profile, name, on (+20 more)

### Community 73 - "KrknUser"
Cohesion: 0.11
Nodes (14): Configuration, Containerized integration test, Current POC limits, Groups and permissions, Identity provider management, Login and sessions, Optional Keycloak OIDC authentication (operator POC), Per-user controls and blacklist (+6 more)

### Community 74 - "PROGRESS-MVP.md"
Cohesion: 0.04
Nodes (41): Architecture Decisions, Data Provider Architecture, Environment Variables, Future Work (Not in Current Scope), GET /clusters, GET /nodes, GET /targets/{UUID}, Implementation Files (+33 more)

### Community 76 - "KrknOperatorTargetProvider"
Cohesion: 0.16
Nodes (6): hashBytes(), AuthorizationCheckFunc, Broadcaster, BroadcastViewFunc, graphRunEventHandler, scenarioRunEventHandler

### Community 77 - "KrknScenarioRun"
Cohesion: 0.05
Nodes (44): KrknScenarioRunReconciler, TestScenarioRunReconcileSkipsPendingMigration(), containerStatusHasStarted(), podHasStartedContainer(), backfillLegacyMaxRetries(), countJobPhaseChanges(), decodeReportPayloads(), effectiveScenarioMaxRetries() (+36 more)

### Community 78 - "BuildUnifiedJobList"
Cohesion: 0.13
Nodes (13): convertClusterResiliencyScores(), convertGraphClusterScores(), averageResiliencyScore(), convertMetaTime(), scenarioReferenceForResponse(), BuildUnifiedJobList(), getDefaultPageSize(), runCategoryNames() (+5 more)

### Community 79 - "HashPassword"
Cohesion: 0.24
Nodes (10): TestLogin_InactiveUser(), TestLogin_InvalidCredentials(), TestLogin_Success(), HashPassword(), TestHashAndVerify_Integration(), TestHashPassword(), TestHashPassword_Uniqueness(), TestVerifyPassword() (+2 more)

### Community 80 - "ExecuteKubectlRequest"
Cohesion: 0.08
Nodes (25): description, required, type, BUNDLE_IMAGE, OLM_NAMESPACE, UPGRADE_BUNDLE_IMAGE, bundle_image, upgrade_bundle_image (+17 more)

### Community 81 - "migration_test.go"
Cohesion: 0.18
Nodes (28): migrationResult, Complete(), forEachResource(), patchMigrationResourceWithRetry(), Stage(), containsSubstring(), countPatchActions(), jsonMarshal() (+20 more)

### Community 82 - "aiLabels"
Cohesion: 0.31
Nodes (16): RemoveElasticsearchGrafanaURLAnnotations(), TestRemoveElasticsearchGrafanaURLAnnotations(), aiCreateRace(), aiLabels(), aiPodLabels(), applyLabels(), ensureAINetworkPolicy(), ensureAIOrchestratorRole() (+8 more)

### Community 83 - ".extractAndStoreReports"
Cohesion: 0.08
Nodes (24): auth, jwtExpiryHours, jwtSecret, trustedProxyCIDRs, websocketAllowedOrigins, commonAnnotations, commonLabels, crds (+16 more)

### Community 84 - "category_parameter_profile.go"
Cohesion: 0.08
Nodes (24): 1. List Available Providers (Optional), 2. Create Config Request, 3. Poll for Completion, 4. Parse Schemas and Build UI, 5. Submit Configuration, Base URL, Change Log, Common Error Patterns (+16 more)

### Community 85 - "GraphClusterScore"
Cohesion: 0.14
Nodes (6): convertNodeStatusesWithScores(), convertNodeStatusesWithScores(), GraphClusterScore, GraphRunSummary, KrknGraphRunStatus, NodeStatus

### Community 86 - "GenerateFromToken"
Cohesion: 0.18
Nodes (16): CreateTargetRequest, UpdateTargetRequest, generateKubeconfigFromCredentialsType(), generateKubeconfigFromKubeconfigType(), generateKubeconfigFromRequest(), generateKubeconfigFromTokenType(), TestCreateTarget_DuplicateClusterName(), TestCreateTarget_WithKubeconfig() (+8 more)

### Community 87 - "InjectCredentials"
Cohesion: 0.20
Nodes (21): preparedJobResources, TestAppendCloudCredentialInjection_EmptyRefNoop(), injectAWS(), injectAzure(), injectBaremetal(), InjectCredentials(), injectGCP(), injectIBMCloud() (+13 more)

### Community 88 - "ScenariosResponse"
Cohesion: 0.09
Nodes (24): console, affinity, enabled, extraEnv, ingress, nodeSelector, replicaCount, route (+16 more)

### Community 89 - "metadata_presence_test.go"
Cohesion: 0.08
Nodes (23): concurrency, cancel-in-progress, group, COLOR, jobs, test, name, on (+15 more)

### Community 90 - "ExternalGroupMapping"
Cohesion: 0.28
Nodes (7): ClusterPermissionSet, CreateUserGroupRequest, ListUserGroupsResponse, UpdateUserGroupRequest, UpdateUserGroupResponse, UserGroupResponse, ExternalGroupMapping

### Community 91 - "KrknOperatorTargetProviderConfig"
Cohesion: 0.09
Nodes (14): KrknOperatorTargetProviderConfigReconciler, getProviderNames(), isConflictError(), countActiveProviders(), UpdateProviderConfig(), Configuration Workflow, Provider Configuration, Usage in Controllers (+6 more)

### Community 92 - "sortKrknAIScenarios"
Cohesion: 0.36
Nodes (9): KrknAIScenarioIndexItem, compareInt(), compareKrknAIScenarioIdentity(), compareKrknAIScenarioIDs(), compareKrknAIScenarioMeasurements(), compareKrknAIScenarioStrings(), isKrknAIScenarioNumericID(), krknAIScenarioStatus() (+1 more)

### Community 93 - "k8s.io/apimachinery/pkg/apis/meta/v1.Time"
Cohesion: 0.10
Nodes (18): GraphRunDetailResponse, GraphRunListItem, GraphRunListResponse, GraphRunSpecResponse, GraphRunStatusResponse, 1.1 Resiliency weight per graph node, 1. Request - Create GraphRun (POST /api/v1/graphruns), 2. Response - List GraphRuns (GET /api/v1/graphruns) (+10 more)

### Community 94 - "Moving from direct scenario creation to CRD approach"
Cohesion: 0.10
Nodes (21): API and operator refactoring to support multiple clusters, API Endpoints Structure (Nested Approach), BREAKING CHANGES, Configuration, Current Behavior, Implementation Details, Implementation Plan (TODO), ✅ Implemented (+13 more)

### Community 95 - "ProviderRegistration"
Cohesion: 0.12
Nodes (15): 1. Check Admin Registration, 2. Register User, 3. Login, Admin-Only Operations, Authenticated Endpoints (User + Admin), Authentication API Specification, Authorization Rules, Endpoints (+7 more)

### Community 96 - "Provider Configuration API Specification"
Cohesion: 0.09
Nodes (22): Access Control, API Endpoints, ConfigMap Structure, Content Validation, Create a Public Configuration File, Create File, Delete File, Error Responses (+14 more)

### Community 97 - ".PostScenarioDetail"
Cohesion: 0.09
Nodes (21): Access Rules, Cluster Segregation Troubleshooting, Common Issues, Debugging Steps, Example 1: Proper Segregation, Example 2: Multiple Groups, Example 3: Admin User, Expected Behavior Examples (+13 more)

### Community 98 - "dataprovider.pb.go"
Cohesion: 0.20
Nodes (3): file_proto_dataprovider_proto_init(), file_proto_dataprovider_proto_rawDescGZIP(), init()

### Community 99 - "TestKrknGraphRun_ValidateGraph"
Cohesion: 0.09
Nodes (22): name, runs-on, steps, timeout-minutes, concurrency, cancel-in-progress, group, jobs (+14 more)

### Community 100 - "Scenario workspaces on a shared PVC"
Cohesion: 0.22
Nodes (6): Publish and select a workspace, Replay and unavailable storage, Rollback artifact persistence, Rollback history in Jobs, Scenario workspaces on a shared PVC, Storage validation

### Community 101 - "Authentication API Specification"
Cohesion: 0.09
Nodes (21): apiVersion, namespaceSelector, from, ports, kind, app.kubernetes.io/managed-by, app.kubernetes.io/name, app.kubernetes.io/name (+13 more)

### Community 102 - ".ListAvailableCloudCredentials"
Cohesion: 0.09
Nodes (21): apiVersion, bearerTokenFile, path, port, scheme, tlsConfig, kind, app.kubernetes.io/managed-by (+13 more)

### Community 103 - "Publisher"
Cohesion: 0.06
Nodes (27): Completed, Current Status, In Progress, Pending, 1. List Providers, 2. Get Provider Config Status, 2. Update Provider Status, 3. Create Provider Config Request (+19 more)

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
Cohesion: 0.08
Nodes (16): ClusterJobStatusResponse, NodeStatusResponse, PaginationMeta, RestoreResponse, RollbackRunSummary, ScenarioRunListItem, ScenarioRunListResponse, ScenarioRunStatusResponse (+8 more)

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

### Community 116 - "test-open-kubernetes-operators-pr.sh"
Cohesion: 0.14
Nodes (22): AffectedPods, AlertFieldFilter, ClusterMetadata, CreateElasticsearchConfigResponse, DeleteElasticsearchConfigResponse, ListElasticsearchConfigsResponse, NodeSummaryInfo, QueryAlertsRequest (+14 more)

### Community 117 - "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured.Unstructured"
Cohesion: 0.29
Nodes (6): resourceDefinition, checkAnnotationSize(), writeMigrationAnnotation(), TestRestoreRejectsUnrelatedSecretWithOIDCLabel(), isKrknCRD(), isOperatorManagedSecret()

### Community 118 - "post-install.sh"
Cohesion: 0.08
Nodes (26): 1. Start the gRPC data provider, 2. Run the operator, 3. Create an admin user and log in, 4. (Optional) Run the web console, Alerts Query API, API compatibility notes, Architecture overview, Backup and Restore (+18 more)

### Community 119 - "newReportTestHandler"
Cohesion: 0.27
Nodes (11): newReportTestHandler(), reportRequest(), TestDownloadReportDeniesUserWithoutReportClusterAccess(), TestDownloadReportHTMLThroughV2Router(), TestDownloadReportPDF(), TestDownloadReportRejectsMalformedPath(), TestDownloadReportUnavailable(), TestGetReportStatusMultiClusterUnsupported() (+3 more)

### Community 120 - "Hub"
Cohesion: 0.20
Nodes (7): validateJobsSubscriptionFilters(), BroadcastMessage, Client, ClientMessage, Hub, JobsSubscriptionFilters, PaginationClientState

### Community 121 - "rate_limiter.go"
Cohesion: 0.23
Nodes (9): ipRateLimiter, rateLimiterEntry, clientIPFromHeaders(), extractClientIP(), hostFromRemoteAddr(), isTrustedProxy(), parseTrustedProxyCIDRs(), TestExtractClientIP() (+1 more)

### Community 122 - "test-chart-exposure.sh"
Cohesion: 0.11
Nodes (17): concurrency, cancel-in-progress, group, jobs, security-and-quality, name, on, pull_request (+9 more)

### Community 123 - "test-select-compatible-release.sh"
Cohesion: 0.11
Nodes (17): concurrency, cancel-in-progress, group, jobs, test-e2e, name, on, pull_request (+9 more)

### Community 124 - ".authorizeKrknAIRun"
Cohesion: 0.08
Nodes (16): krknAIArchiveManifest, krknAIArchiveManifestFile, krknAIArchiveServiceError, copyKrknAIArchiveServiceError(), safeKrknAIArchivePath(), writeKrknAIArchiveCorrupt(), copyKrknAIResponse(), hasKrknAIRunOwnerUID() (+8 more)

### Community 125 - "debug-cluster-permissions.sh"
Cohesion: 0.17
Nodes (16): KrknAIArtifactSummary, KrknAIConfigRequest, KrknAIConfigValidationError, KrknAIConfigValidationRequest, KrknAIConfigValidationResponse, KrknAIDiscoveryRequest, KrknAIFitnessProgression, KrknAIRunRequest (+8 more)

### Community 126 - "notify-operator-docs.sh"
Cohesion: 0.09
Nodes (23): Architecture, Build Installer Bundle, Complete Workflow Examples, Custom Images, Custom Namespace, Custom Registry, Deployment, Deployment Guide (+15 more)

### Community 127 - "github.com/krkn-chaos/krkn-operator"
Cohesion: 0.12
Nodes (17): 1. Setup gRPC Server, 2. Run Operator (new terminal), 3. Test the API (new terminal), "401 Unauthorized", 🧪 Automated Testing, "Command not found: kubectl", 🔥 Common Issues, Debugging (+9 more)

### Community 128 - "Setup"
Cohesion: 0.14
Nodes (16): Code Refactoring: getKubeconfigFromTarget() Helper ✅, Implementation Details, Phase 10: POST /scenarios/detail/{scenario_name} Endpoint ✅, Phase 11: POST /scenarios/globals/{scenario_name} Endpoint ✅, Phase 1: REST API Setup ✅, Phase 2: GET /clusters Endpoint ✅, Phase 3: Integration ✅, Phase 4: Testing ✅ (+8 more)

### Community 129 - "newAIRunFixture"
Cohesion: 0.09
Nodes (42): cancellationScenario(), clientContainsFinalizer(), newCancellationScenarioReconciler(), setAIRunPodOwner(), setScenarioPodOwner(), TestCancellationCleanupReceiptParsesCoreDecision(), TestCancellationCleanupReceiptRecognizesForcedStop(), TestKrknAIRunCancellationBeforeProvisioningRetainsRun() (+34 more)

### Community 130 - "ProviderRegistration"
Cohesion: 0.19
Nodes (10): AlertDocument, Doer, QueryAlertsResponse, decodeAlerts(), executeSearch(), Client, ConnectionParams, newSearchRequest() (+2 more)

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
Cohesion: 0.15
Nodes (3): DataProviderServiceClient, GetNodesRequest, GetNodesResponse

### Community 136 - "POST methods"
Cohesion: 0.29
Nodes (7): POST methods, refactoring, /scenarios ✅ COMPLETED, /scenarios/detail/{scenario_name} ✅ COMPLETED, /scenarios/globals/{scenario_name} ✅ COMPLETED, /scenarios/run/{UUID}, /targets ✅ COMPLETED

### Community 137 - "krkn-operator-data-provider"
Cohesion: 0.12
Nodes (15): Backend Implementation Details, Backend Status: ✅ Completato, Example: Resiliency Score Badge Component, Expected Behavior, Frontend Implementation Guidelines, Manual Testing Steps, Overview, Phase 1: Display Score in List View (+7 more)

### Community 138 - "time.Duration"
Cohesion: 0.07
Nodes (31): addKnownTypes(), Architecture Decision, Components Requiring Leader Election (Leader-Only), Components Running on All Replicas (Multi-Active), getTokenDuration(), TestGetTokenDuration(), newTargetRequest(), newTestScheme() (+23 more)

### Community 139 - "API Workflow Test"
Cohesion: 0.12
Nodes (15): concurrency, cancel-in-progress, group, jobs, stale, name, on, schedule (+7 more)

### Community 140 - "response_helpers.go"
Cohesion: 0.06
Nodes (39): TestBuildUnifiedJobList_SkipsGraphRunChildren(), TestFilterJobsByCategoriesMatchesAnySelectedCategory(), TestFilterJobsBySubscriptionFiltersMatchesRunNamesCaseInsensitively(), TestPaginateJobItems(), averageResiliencyScore(), buildGraphRunResponse(), buildScenarioRunDetailResponse(), buildScenarioRunResponse() (+31 more)

### Community 141 - "sync_test.go"
Cohesion: 0.10
Nodes (21): 1. Create Virtual Environment (Python 3.11), 1. Login and Get JWT Token, 2. Create KrknTargetRequest (or use existing UUID), 2. Install Dependencies, 3. Test Terminal Command, 3. Verify Generated Stubs, 4. Start gRPC Server, Cleanup (+13 more)

### Community 142 - "rate_limiter_test.go"
Cohesion: 0.13
Nodes (13): Beads Task Tracking, Database and project identity, Exports and Git, Go Operators â€” Only for `project.type = "go-operator"`, graphify, Handoff, Issue lifecycle, Project Configuration (+5 more)

### Community 143 - "SyncConfigMapToStore"
Cohesion: 0.36
Nodes (6): SyncConfigMapToStore(), TestRoundTrip(), TestSyncConfigMapToStore(), TestSyncConfigMapToStore_NilStore(), TestWriteConfigMapData(), WriteConfigMapData()

### Community 144 - "🔧 TODO: Pod Recreation and Retry Logic"
Cohesion: 0.15
Nodes (15): securityContext, securityContext, operator, affinity, enabled, extraEnv, nodeSelector, olmBootstrap (+7 more)

### Community 145 - "Frontend Implementation Flow"
Cohesion: 0.29
Nodes (7): 1. Initial Load, 2. First Admin Registration, 3. Login, 4. Authenticated Requests, 5. Role-Based UI, 6. Logout, Frontend Implementation Flow

### Community 146 - ".executeKubectlViaGRPC"
Cohesion: 0.33
Nodes (3): TerminalRequest, TerminalResponse, NewDataProviderServiceClient()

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

### Community 153 - "KrknUserGroup"
Cohesion: 0.13
Nodes (14): categoryHistoryScore, containsString(), filterCategoryHistoryScoresByCluster(), filterGraphHistoryScoresByPermission(), filterScenarioHistoryScoresByPermission(), graphHistoryScores(), runHasAnyCategory(), scenarioHistoryScores() (+6 more)

### Community 154 - "ScenariosResponse"
Cohesion: 0.60
Nodes (4): publicScenarioCache, publicScenarioCacheEntry, ScenariosResponse, cloneScenariosResponse()

### Community 155 - "Troubleshooting"
Cohesion: 0.15
Nodes (12): apiVersion, appVersion, description, home, keywords, maintainers, name, url (+4 more)

### Community 156 - ".GetScenarioRunLogs"
Cohesion: 0.23
Nodes (4): visibleCategoryNames(), AuthorizationChecker, categoryVisibilityChecker, Handler

### Community 157 - "assets/README.md"
Cohesion: 0.15
Nodes (12): apiVersion, kind, metadata, name, roleRef, apiGroup, kind, name (+4 more)

### Community 158 - "GenerateFromToken"
Cohesion: 0.24
Nodes (13): makeGraphRun(), makeScenarioRun(), TestListJobs_GroupedRollbacksBeforePagination(), TestListJobs_IncludesStats(), TestListJobs_LimitOnlyReturnsAll(), TestListJobs_NoPagination(), TestListJobs_Paginated(), TestListJobs_SkipsGraphRunChildren() (+5 more)

### Community 159 - "ValidateQueryRequest"
Cohesion: 0.25
Nodes (9): CreateElasticsearchConfigRequest, UpdateElasticsearchConfigRequest, strPtr(), TestValidateUpdateRequest(), validateAccess(), ValidateCreateRequest(), ValidateMergedConnection(), validateTLSSettings() (+1 more)

### Community 160 - "NewSecretManager"
Cohesion: 0.41
Nodes (12): build_operator(), check_prerequisites(), cleanup(), create_service_account(), install_crds(), main(), print_error(), print_info() (+4 more)

### Community 161 - "KrknUserGroupSpec"
Cohesion: 0.13
Nodes (19): AvailableCommandsResponse, TestExecuteTerminal_CommandParsing(), TestExecuteTerminal_ValidationLogic(), GetAllowedCommands(), GetBlockedFlags(), CommandSpec, IsCommandAllowed(), IsSubcommandAllowed() (+11 more)

### Community 162 - "Building Images"
Cohesion: 0.40
Nodes (5): Build Both Images, Build Individual Images, Building Images, Custom Registry/Images, Using Podman

### Community 163 - "krkngraphrun_controller_sanitization_test.go"
Cohesion: 0.17
Nodes (12): aiService, networkPolicy, resources, serviceToken, storage, networkPolicy, egress, enabled (+4 more)

### Community 164 - "BuildUnifiedJobList"
Cohesion: 0.17
Nodes (11): apiVersion, kind, app.kubernetes.io/managed-by, app.kubernetes.io/name, metadata, labels, name, rules (+3 more)

### Community 165 - "WorkflowResponse"
Cohesion: 0.17
Nodes (12): Configuration Options, Custom namespace, Disable console (operator only), Install on Kubernetes with Ingress, Install on OpenShift with Route, Install with ACM integration (OpenShift), Install with defaults (console enabled, ACM disabled), Installation Methods (+4 more)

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
Cohesion: 0.07
Nodes (28): API Requirements, /clusters, DELETE methods, GET methods, GET methods, get nodes, get pods, Grpc python service requirement (+20 more)

### Community 170 - "ComponentManifest"
Cohesion: 0.15
Nodes (7): ListComponentsResponse, Load(), TestLoad(), TestLoadRejectsInvalidManifest(), ComponentDescription, ComponentManifest, KrknComponentStatus

### Community 171 - "target"
Cohesion: 0.18
Nodes (10): apiVersion, kind, patches, path, target, resources, group, kind (+2 more)

### Community 173 - "Middleware"
Cohesion: 0.09
Nodes (16): CachedUserStatusChecker, countingUserStatusChecker, userStatusCacheEntry, mockTokenGen(), mockTokenGenInvalid(), TokenGenerator, ExternalIdentityChecker, Middleware (+8 more)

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
Cohesion: 0.18
Nodes (18): resolveRollbackDigest(), resolveImmutableImage(), resolvePrivateImageDigest(), ResolvePrivateTagDigest(), ResolvePublicTagDigest(), serverURL(), testManifestDigest(), testPrivateRegistry() (+10 more)

### Community 178 - "API Workflow Test"
Cohesion: 0.18
Nodes (10): API Workflow Test, Configuration, Error Handling, krkn-operator Test Scripts, Output, Overview, Prerequisites, Testing Against Production (+2 more)

### Community 181 - "k8s.io/client-go/kubernetes.Interface"
Cohesion: 0.21
Nodes (11): ensureJWTSecret(), EnsureResources(), ensureSCCBinding(), ensureScenarioRunnerRBAC(), ensureServiceAccount(), ensureServices(), intstrFromInt(), namespaceHash() (+3 more)

### Community 182 - "NewServerWithComponentNamespace"
Cohesion: 0.19
Nodes (8): KrknAIServiceConfig, NewHandler(), NewServer(), NewServerWithComponentNamespace(), generateRandomSecret(), getSecretKeys(), SecretManager, TestGenerateRandomSecret()

### Community 183 - "e2e_test.go"
Cohesion: 0.17
Nodes (7): tokenRequest, CleanupKrknVisualize(), DeployKrknVisualize(), detectGrafanaURL(), TestE2E(), getMetricsOutput(), TestUninstallCertManagerCommandDoesNotWaitForResources()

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
Cohesion: 0.40
Nodes (5): newProvider(), newProvidersHandler(), TestListProviders_Empty(), TestListProviders_ScopedToNamespace(), TestUpdateProviderStatus()

### Community 188 - "Troubleshooting"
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

### Community 194 - "Troubleshooting"
Cohesion: 0.40
Nodes (5): Error: "Command not found: kubectl", Error: "failed to connect to gRPC server", Error: "Failed to get kubeconfig", Error: "no module named 'krkn_lib'", Troubleshooting

### Community 195 - "publish-olm-bundles"
Cohesion: 0.22
Nodes (9): IMAGE_NAMESPACE, REGISTRY, USE_IMAGE_DIGESTS, publish-olm-bundles, env, name, needs, permissions (+1 more)

### Community 196 - "entries"
Cohesion: 0.25
Nodes (8): entries, defaultChannel, entries, name, package, replaces, schema, schema

### Community 197 - "ai_test.go"
Cohesion: 0.18
Nodes (12): aiOrchestratorSCCBindingName(), newAITokenSecret(), requireOwnedLabels(), testAIConfig(), TestAIResourcesLeavesUserPVCUnchanged(), TestAIResourcesPreservesDefaultedDeploymentFields(), TestAIResourcesReconcilesNetworkPolicyDrift(), TestAIResourcesRefusesForeignObjectsAndPropagatesAPIErrors() (+4 more)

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

### Community 203 - "Pushing Images"
Cohesion: 0.50
Nodes (4): Custom Push, Push Both Images, Push Individual Images, Pushing Images

### Community 204 - "job.go"
Cohesion: 0.22
Nodes (8): BuildCleanupJob(), BuildDeployImageJob(), BuildDeploymentJob(), joinArgs(), secretKeyRef(), TestBuildCleanupJobQuotesTargetNamespace(), TestBuildDeployImageJobSetsGrafanaImage(), TestJoinArgsShellQuotesEveryArgument()

### Community 206 - "Optional Krkn-AI with OLM on OpenShift"
Cohesion: 0.22
Nodes (9): 1. Build a development bundle, 2. Install with AI disabled, 3. Enable AI, 4. Verify a run, Disable, upgrade, and remove, Optional Krkn-AI with OLM on OpenShift, Prerequisites, Reset a disposable test installation (+1 more)

### Community 207 - "volumes"
Cohesion: 0.29
Nodes (7): volumes, sizeLimit, sizeLimit, sizeLimit, output, tmp, uploadState

### Community 208 - "sync_test.go"
Cohesion: 0.14
Nodes (10): ConfigStoreInitializer, NewConfigStoreInitializer(), TestConfigStoreInitializer_NeedLeaderElection(), TestConfigStoreInitializer_Start_ConfigMapNotFound(), TestConfigStoreInitializer_Start_Success(), Store, Get(), BackfillLegacyProviderConfigLabel() (+2 more)

### Community 209 - "entries"
Cohesion: 0.33
Nodes (6): entries, entries, name, package, schema, schema

### Community 210 - "KrknCategory"
Cohesion: 0.21
Nodes (8): categoryGroups(), categoryIsPublic(), categoryVisibleToUser(), publicHistoryCategory(), ExtractGroupNamesFromLabels(), TestExtractGroupNamesFromLabels(), KrknCategory, KrknCategorySpec

### Community 211 - "Krkn-Operator Roadmap"
Cohesion: 0.29
Nodes (6): Krkn-Operator Roadmap, Ongoing (not release-blocked), Release 1 — 2026-08-18, Release 2 — 2026-10-18, Release 3 — 2026-12-22, Release 4 — 2027-02-23

### Community 212 - "TestKrknGraphRun_ValidateGraph"
Cohesion: 0.33
Nodes (5): SanitizeNodeIDForKubernetes(), stringPtr(), TestCollisionDetection(), TestKrknGraphRun_ValidateGraph(), TestSanitizeNodeIDForKubernetes()

### Community 213 - "GrafanaDeployer"
Cohesion: 0.27
Nodes (7): TestGetVisualizeInstanceLogs(), DeploymentConfig, ResourceName(), CreateGrafanaRoute(), TestCreateGrafanaRoute(), TestGetRouteURL(), GrafanaDeployer

### Community 214 - "submit-community-catalog"
Cohesion: 0.33
Nodes (6): submit-community-catalog, if, name, needs, runs-on, steps

### Community 215 - "Compute"
Cohesion: 0.12
Nodes (5): Compute(), TestCompute(), JobCounter, mockJob, Summary

### Community 216 - "KrknAIRun"
Cohesion: 0.07
Nodes (41): aiRunRegistryImages, holdChildPodDeleteClient, KrknAIRunReconciler, indexChildRun(), aiOrchestratorPodName(), aiResourceName(), aiRunLabelValue(), artifactsFinalizationPending() (+33 more)

### Community 217 - "setup-ocm-and-operator.sh"
Cohesion: 0.67
Nodes (5): log_error(), log_info(), log_warn(), setup-ocm-and-operator.sh script, wait_for_condition()

### Community 218 - "updateStrategy"
Cohesion: 0.40
Nodes (5): maxSurge, maxUnavailable, updateStrategy, rollingUpdate, type

### Community 219 - "countClustersFromTargetData"
Cohesion: 0.67
Nodes (3): countClustersFromTargetData(), TestCountClustersFromTargetData(), TestFilterClustersByPermission()

### Community 221 - ".UpdateUserGroup"
Cohesion: 0.36
Nodes (3): validateClusterPermissions(), validateExternalGroups(), IsValidAction()

### Community 222 - "steps"
Cohesion: 0.40
Nodes (5): name, permissions, runs-on, steps, build-data-provider-arm64

### Community 223 - "steps"
Cohesion: 0.40
Nodes (5): name, permissions, runs-on, steps, build-operator-arm64

### Community 224 - "grafana_test.go"
Cohesion: 0.22
Nodes (11): NewGrafanaDeployer(), routeWithHost(), TestCreateDatasourcesSecret(), TestCreateGrafanaDeploymentIncludesDashboardSyncer(), TestCreateGrafanaRenderer(), TestCreateGrafanaSecretAddsRendererTokenToExistingSecret(), TestDeleteGrafana(), TestDeleteNamespace() (+3 more)

### Community 225 - "buildClusterAPIURLMap"
Cohesion: 0.25
Nodes (8): buildClusterAPIURLMap(), contains(), containsInMiddle(), TestBuildClusterAPIURLMap(), TestBuildClusterAPIURLMap_Collision(), TestBuildClusterAPIURLMap_SameNameSameURL(), TestValidateScenarioRunAccess(), TestValidateScenarioRunAccess_NoGroups()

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

### Community 244 - "installer_test.go"
Cohesion: 0.29
Nodes (10): applyCRDs(), TestApplyCRDsCreatesMissingAndUpdatesChangedSpecs(), TestApplyCRDsDoesNotPatchUnchangedSpecs(), TestApplyCRDsLabelsExistingCRDsWithoutChangingOtherLabels(), TestApplyCRDsRejectsNonCRDManifest(), testCRD(), TestCreateMissingCRDsBeforeRolloutLeavesExistingSpecsUntouched(), TestWaitForEstablished() (+2 more)

### Community 245 - "validateInlineDestination"
Cohesion: 0.25
Nodes (4): responseWriter, guardedDialContext(), TestValidateDestinationIP(), validateDestinationIP()

### Community 261 - "wsorigin.go"
Cohesion: 0.05
Nodes (49): krknAIScenarioQuery, resiliencyHistoryQuerySelections, dexLoginForm(), parseDexHTMLAttributes(), filterReportLines(), isReportMarkerEnd(), isReportMarkerStart(), isWebSocketDisconnectError() (+41 more)

### Community 266 - "TelemetryDocument"
Cohesion: 0.40
Nodes (8): esSearchResponse, FacetOption, QueryTelemetryResponse, TelemetryDocument, TelemetryStats, decodeTelemetry(), facetsFromBuckets(), statsFromBuckets()

### Community 268 - "GetUserGroups"
Cohesion: 0.09
Nodes (25): Code References, scenarioRunWithVisibleJobs(), writeScenarioRunAccessError(), integrationContainsString(), TestDexOIDCIntegration(), parseBoolHeader(), TestParseBoolHeader(), sanitizeResourceName() (+17 more)

### Community 270 - "krknairun_config_test.go"
Cohesion: 0.47
Nodes (4): KrknAIRunPodConfigFromEnv(), TestKrknAIRunPodConfigPreservesBoundsWithPartialOverrides(), TestKrknAIRunPodConfigRejectsInvalidResources(), TestKrknAIRunPodConfigRejectsInvalidVolumeBounds()

### Community 272 - "README.md"
Cohesion: 0.14
Nodes (8): Configure the operator, Run Dex locally for an operator login test, Sign in and map a group, Start and stop, Dex, Group mapping methods, Keycloak, OIDC identity providers

### Community 273 - "inspect.go"
Cohesion: 0.47
Nodes (5): attemptDirectory(), Inspect(), Run(), TestInspectRequiresReadableDirectory(), TestInspectRetainedRollbackFiles()

### Community 274 - "contains"
Cohesion: 0.33
Nodes (6): contains(), findSubstring(), TestValidateFileGroups(), TestValidateUserFilePermissions(), ValidateFileGroups(), ValidateUserFilePermissions()

### Community 277 - "Available Make Targets"
Cohesion: 0.40
Nodes (5): Available Make Targets, Build Targets, Deployment Targets, Other Targets, Push Targets

### Community 278 - "probeAITags"
Cohesion: 0.40
Nodes (3): classifyImageProbeError(), probeAITags(), imageProbeResult

## Knowledge Gaps
- **21 isolated node(s):** `github.com/krkn-chaos/krkn-operator`, `OLM_PACKAGE_NAME`, `OLM_CHANNEL_NAME`, `ICON_BASE64`, `ICON_MEDIATYPE` (+16 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 2039 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **42 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Handler` connect `Handler` to `main.go`, `ProviderRegistration`, `.createKrknAIRun`, `wsorigin.go`, `github.com/krkn-chaos/krknctl/pkg/verify.SignatureStatus`, `TestKeycloakOIDCIntegration`, `GetUserGroups`, `.checkRollbackImage`, `k8s.io/api/core/v1.Secret`, `.executeKubectlViaGRPC`, `JobTracker`, `KrknUserGroup`, `ScenariosResponse`, `github.com/krkn-chaos/krknctl/pkg/provider/models.RegistryV2`, `Middleware`, `NewServerWithComponentNamespace`, `.CreateWorkflow`, `identity_provider_store.go`, `context.Context`, `Server`, `BuildUnifiedJobList`, `aiLabels`, `.UpdateUserGroup`, `.authorizeKrknAIRun`?**
  _High betweenness centrality (0.035) - this node is a cross-community bridge._
- **What connects `github.com/krkn-chaos/krkn-operator`, `OLM_PACKAGE_NAME`, `OLM_CHANNEL_NAME` to the rest of the system?**
  _21 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.06858101176617515 - nodes in this community are weakly interconnected._
- **Why does `KrknScenarioRun` connect `KrknScenarioRun` to `main.go`, `testing.T`, `Handler`, `newAIRunFixture`, `time.Duration`, `.checkRollbackImage`, `GetUserGroups`, `response_helpers.go`, `.DeepCopyInto`, `user_handlers_test.go`, `scenarioRunConfigurationFixture`, `KrknUserGroup`, `.GetScenarioRunLogs`, `GenerateFromToken`, `.DeepCopy`, `KrknScenarioRunSpec`, `context.Context`, `KrknOperatorTargetProvider`, `BuildUnifiedJobList`, `KrknAIRun`, `Moving from direct scenario creation to CRD approach`, `Scenario workspaces on a shared PVC`, `time.Time`?**
  _High betweenness centrality (0.014) - this node is a cross-community bridge._
- **Should `testing.T` be split into smaller, more focused modules?**
  _Cohesion score 0.01095378713308599 - nodes in this community are weakly interconnected._
- **Why does `Components Requiring Leader Election (Leader-Only)` connect `time.Duration` to `KrknOperatorTargetProviderConfig`, `.DeepCopyInto`, `KrknScenarioRun`?**
  _High betweenness centrality (0.009) - this node is a cross-community bridge._
- **Should `Handler` be split into smaller, more focused modules?**
  _Cohesion score 0.055876685934489405 - nodes in this community are weakly interconnected._