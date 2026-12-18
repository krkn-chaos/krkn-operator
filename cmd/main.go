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
*/

package main

import (
	"context"
	"crypto/tls"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/go-logr/logr"
	routev1 "github.com/openshift/api/route/v1"

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.)
	// to ensure that exec-entrypoint and run can make use of them.
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/certwatcher"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/metrics/filters"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	krknv1alpha1 "github.com/krkn-chaos/krkn-operator/api/v1alpha1"
	"github.com/krkn-chaos/krkn-operator/internal/api"
	v2ws "github.com/krkn-chaos/krkn-operator/internal/api/v2/websocket"
	"github.com/krkn-chaos/krkn-operator/internal/controller"
	"github.com/krkn-chaos/krkn-operator/internal/crdinstaller"
	olmbootstrap "github.com/krkn-chaos/krkn-operator/internal/olm"
	"github.com/krkn-chaos/krkn-operator/internal/rollbackinspector"
	"github.com/krkn-chaos/krkn-operator/pkg/auth"
	"github.com/krkn-chaos/krkn-operator/pkg/componentversion"
	"github.com/krkn-chaos/krkn-operator/pkg/configmap"
	kvstore "github.com/krkn-chaos/krkn-operator/pkg/configstore"
	"github.com/krkn-chaos/krkn-operator/pkg/provider"
	"github.com/krkn-chaos/krknctl/pkg/backupstore"
	// +kubebuilder:scaffold:imports
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
	//go:embed component.json
	componentManifestJSON []byte
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(routev1.AddToScheme(scheme))

	utilruntime.Must(krknv1alpha1.AddToScheme(scheme))
	// +kubebuilder:scaffold:scheme
}

// nolint:gocyclo
func main() {
	if len(os.Args) > 1 && os.Args[1] == "inspect-rollback" {
		if err := rollbackinspector.Run(os.Getenv("ROLLBACK_VERSIONS_DIRECTORY"), os.Getenv("UUID"), "/dev/termination-log"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	var metricsAddr string
	var metricsCertPath, metricsCertName, metricsCertKey string
	var webhookCertPath, webhookCertName, webhookCertKey string
	var enableLeaderElection bool
	var probeAddr string
	var secureMetrics bool
	var enableHTTP2 bool
	var apiPort int
	var grpcServerAddr string
	var bootstrapResources bool
	var syncCRDs bool
	var stageCRDMigration bool
	var crdDirectory string
	var enableKrknAI bool
	var tlsOpts []func(*tls.Config)
	flag.StringVar(&metricsAddr, "metrics-bind-address", "0", "The address the metrics endpoint binds to. "+
		"Use :8443 for HTTPS or :8080 for HTTP, or leave as 0 to disable the metrics service.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", true,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	flag.BoolVar(&secureMetrics, "metrics-secure", true,
		"If set, the metrics endpoint is served securely via HTTPS. Use --metrics-secure=false to use HTTP instead.")
	flag.StringVar(&webhookCertPath, "webhook-cert-path", "", "The directory that contains the webhook certificate.")
	flag.StringVar(&webhookCertName, "webhook-cert-name", "tls.crt", "The name of the webhook certificate file.")
	flag.StringVar(&webhookCertKey, "webhook-cert-key", "tls.key", "The name of the webhook key file.")
	flag.StringVar(&metricsCertPath, "metrics-cert-path", "",
		"The directory that contains the metrics server certificate.")
	flag.StringVar(&metricsCertName, "metrics-cert-name", "tls.crt", "The name of the metrics server certificate file.")
	flag.StringVar(&metricsCertKey, "metrics-cert-key", "tls.key", "The name of the metrics server key file.")
	flag.BoolVar(&enableHTTP2, "enable-http2", false,
		"If set, HTTP/2 will be enabled for the metrics and webhook servers")
	flag.IntVar(&apiPort, "api-port", 8080, "The port for the REST API server")
	flag.StringVar(&grpcServerAddr, "grpc-server-address", "localhost:50051", "The address of the gRPC data provider server")
	flag.BoolVar(&bootstrapResources, "bootstrap-resources", false, "Create resources required by OLM before starting the operator")
	flag.BoolVar(&stageCRDMigration, "stage-crd-migration", false, "Snapshot legacy custom-resource fields and install missing CRDs before an operator rollout")
	flag.BoolVar(&syncCRDs, "sync-crds", false, "Synchronize CRDs and complete staged custom-resource migrations after an operator rollout")
	flag.StringVar(&crdDirectory, "crd-dir", "/crds", "Directory containing CustomResourceDefinition manifests")
	flag.BoolVar(&enableKrknAI, "enable-krkn-ai", false, "Enable Krkn-AI controllers")
	opts := zap.Options{
		Development: true,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))
	enableKrknAIExplicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "enable-krkn-ai" {
			enableKrknAIExplicit = true
		}
	})
	var err error
	enableKrknAI, err = resolveKrknAIEnabled(enableKrknAI, enableKrknAIExplicit, os.Getenv("KRKNAI_ENABLED"))
	if err != nil {
		setupLog.Error(err, "invalid Krkn-AI enablement configuration")
		os.Exit(1)
	}
	cleanupOldTargetRequestsWhenKrknAIDisabled := false
	if raw := os.Getenv("KRKNAI_CLEANUP_OLD_TARGET_REQUESTS_WHEN_DISABLED"); raw != "" {
		cleanupOldTargetRequestsWhenKrknAIDisabled, err = strconv.ParseBool(raw)
		if err != nil {
			setupLog.Error(err, "invalid KRKNAI_CLEANUP_OLD_TARGET_REQUESTS_WHEN_DISABLED")
			os.Exit(1)
		}
	}
	componentManifest, err := componentversion.Load(componentManifestJSON)
	if err != nil {
		setupLog.Error(err, "invalid embedded component manifest")
		os.Exit(1)
	}

	if stageCRDMigration && syncCRDs {
		setupLog.Error(fmt.Errorf("--stage-crd-migration and --sync-crds cannot be used together"), "invalid CRD migration mode")
		os.Exit(2)
	}
	if stageCRDMigration || syncCRDs {
		migrationNamespace := resolveMigrationNamespace(os.Getenv)
		var names []string
		handled, err := runCRDMigrationMode(stageCRDMigration, syncCRDs, migrationNamespace, os.Getenv("OPERATOR_DEPLOYMENT_NAME"), crdDirectory,
			func(namespace string) error {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				defer cancel()
				return crdinstaller.Stage(ctx, ctrl.GetConfigOrDie(), crdDirectory, namespace, setupLog.WithName("crd-migration-stage"))
			},
			func(namespace, deployment, directory string) error {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				defer cancel()
				var syncErr error
				names, syncErr = crdinstaller.Sync(ctx, ctrl.GetConfigOrDie(), directory, namespace, deployment, setupLog.WithName("crd-sync"))
				return syncErr
			})
		if !handled {
			setupLog.Error(err, "invalid CRD migration mode")
			os.Exit(2)
		}
		if err != nil {
			if stageCRDMigration {
				setupLog.Error(err, "unable to stage custom-resource migration", "namespace", migrationNamespace)
			} else {
				setupLog.Error(err, "unable to synchronize CRDs", "directory", crdDirectory)
			}
			os.Exit(1)
		}
		if stageCRDMigration {
			setupLog.Info("custom-resource migration staged", "namespace", migrationNamespace)
			return
		}
		setupLog.Info("CRDs synchronized", "count", len(names), "directory", crdDirectory)
		return
	}

	// if the enable-http2 flag is false (the default), http/2 should be disabled
	// due to its vulnerabilities. More specifically, disabling http/2 will
	// prevent from being vulnerable to the HTTP/2 Stream Cancellation and
	// Rapid Reset CVEs. For more information see:
	// - https://github.com/advisories/GHSA-qppj-fm5r-hxr3
	// - https://github.com/advisories/GHSA-4374-p667-p6c8
	disableHTTP2 := func(c *tls.Config) {
		setupLog.Info("disabling http/2")
		c.NextProtos = []string{"http/1.1"}
	}

	if !enableHTTP2 {
		tlsOpts = append(tlsOpts, disableHTTP2)
	}

	// Create watchers for metrics and webhooks certificates
	var metricsCertWatcher, webhookCertWatcher *certwatcher.CertWatcher

	// Initial webhook TLS options
	webhookTLSOpts := tlsOpts

	if len(webhookCertPath) > 0 {
		setupLog.Info("Initializing webhook certificate watcher using provided certificates",
			"webhook-cert-path", webhookCertPath, "webhook-cert-name", webhookCertName, "webhook-cert-key", webhookCertKey)

		var err error
		webhookCertWatcher, err = certwatcher.New(
			filepath.Join(webhookCertPath, webhookCertName),
			filepath.Join(webhookCertPath, webhookCertKey),
		)
		if err != nil {
			setupLog.Error(err, "Failed to initialize webhook certificate watcher")
			os.Exit(1)
		}

		webhookTLSOpts = append(webhookTLSOpts, func(config *tls.Config) {
			config.GetCertificate = webhookCertWatcher.GetCertificate
		})
	}

	webhookServer := webhook.NewServer(webhook.Options{
		TLSOpts: webhookTLSOpts,
	})

	// Metrics endpoint is enabled in 'config/default/kustomization.yaml'. The Metrics options configure the server.
	// More info:
	// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.21.0/pkg/metrics/server
	// - https://book.kubebuilder.io/reference/metrics.html
	metricsServerOptions := metricsserver.Options{
		BindAddress:   metricsAddr,
		SecureServing: secureMetrics,
		TLSOpts:       tlsOpts,
	}

	if secureMetrics {
		// FilterProvider is used to protect the metrics endpoint with authn/authz.
		// These configurations ensure that only authorized users and service accounts
		// can access the metrics endpoint. The RBAC are configured in 'config/rbac/kustomization.yaml'. More info:
		// https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.21.0/pkg/metrics/filters#WithAuthenticationAndAuthorization
		metricsServerOptions.FilterProvider = filters.WithAuthenticationAndAuthorization
	}

	// If the certificate is not specified, controller-runtime will automatically
	// generate self-signed certificates for the metrics server. While convenient for development and testing,
	// this setup is not recommended for production.
	//
	// TODO(user): If you enable certManager, uncomment the following lines:
	// - [METRICS-WITH-CERTS] at config/default/kustomization.yaml to generate and use certificates
	// managed by cert-manager for the metrics server.
	// - [PROMETHEUS-WITH-CERTS] at config/prometheus/kustomization.yaml for TLS certification.
	if len(metricsCertPath) > 0 {
		setupLog.Info("Initializing metrics certificate watcher using provided certificates",
			"metrics-cert-path", metricsCertPath, "metrics-cert-name", metricsCertName, "metrics-cert-key", metricsCertKey)

		var err error
		metricsCertWatcher, err = certwatcher.New(
			filepath.Join(metricsCertPath, metricsCertName),
			filepath.Join(metricsCertPath, metricsCertKey),
		)
		if err != nil {
			setupLog.Error(err, "to initialize metrics certificate watcher", "error", err)
			os.Exit(1)
		}

		metricsServerOptions.TLSOpts = append(metricsServerOptions.TLSOpts, func(config *tls.Config) {
			config.GetCertificate = metricsCertWatcher.GetCertificate
		})
	}

	// Get the namespace where the operator pod is running
	// This is set via downward API in the deployment
	operatorNamespace := os.Getenv("POD_NAMESPACE")
	if operatorNamespace == "" {
		operatorNamespace = "krkn-operator-system" // fallback default
	}
	setupLog.Info("Operator namespace", "namespace", operatorNamespace)
	if bootstrapResources {
		if err := bootstrapOLMResources(operatorNamespace, os.Getenv("KRKN_OLM_OPENSHIFT") == "true"); err != nil {
			setupLog.Error(err, "unable to bootstrap OLM resources", "namespace", operatorNamespace)
			os.Exit(1)
		}
		setupLog.Info("OLM resources bootstrapped", "namespace", operatorNamespace)
		return
	}

	// Get the namespace for KrknTargetRequest CRs from environment variable
	// Defaults to operator namespace if not set
	krknNamespace := os.Getenv("KRKN_NAMESPACE")
	if krknNamespace == "" {
		krknNamespace = operatorNamespace
	}
	setupLog.Info("KrknTargetRequest namespace", "namespace", krknNamespace)

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                  scheme,
		Metrics:                 metricsServerOptions,
		WebhookServer:           webhookServer,
		HealthProbeBindAddress:  probeAddr,
		LeaderElection:          enableLeaderElection,
		LeaderElectionID:        "2d3c8dff.krkn-chaos.dev",
		LeaderElectionNamespace: operatorNamespace,
		// LeaderElectionReleaseOnCancel defines if the leader should step down voluntarily
		// when the Manager ends. This requires the binary to immediately end when the
		// Manager is stopped, otherwise, this setting is unsafe. Setting this significantly
		// speeds up voluntary leader transitions as the new leader don't have to wait
		// LeaseDuration time first.
		//
		// In the default scaffold provided, the program ends immediately after
		// the manager stops, so would be fine to enable this option. However,
		// if you are doing or is intended to do any operation such as perform cleanups
		// after the manager stops then its usage might be unsafe.
		// LeaderElectionReleaseOnCancel: true,
		Cache: cache.Options{
			DefaultNamespaces: map[string]cache.Config{
				operatorNamespace: {},
			},
		},
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}
	componentPublisher := &componentversion.Publisher{
		Client: mgr.GetClient(), Namespace: operatorNamespace,
		Name: "krkn-operator", Manifest: componentManifest,
	}
	if err := componentPublisher.SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create KrknComponent controller")
		os.Exit(1)
	}
	if err := mgr.Add(componentPublisher); err != nil {
		setupLog.Error(err, "unable to add KrknComponent publisher")
		os.Exit(1)
	}

	// Create Kubernetes clientset (needed by controller before API server creation)
	config := ctrl.GetConfigOrDie()
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		setupLog.Error(err, "unable to create Kubernetes clientset")
		os.Exit(1)
	}
	olmManagedAI := os.Getenv("KRKN_OLM_ENABLED") == "true"
	aiAPIConfig := api.KrknAIServiceConfig{
		Enabled: enableKrknAI,
		URL:     os.Getenv("KRKNAI_SERVICE_URL"),
		Token:   os.Getenv("KRKNAI_SERVICE_TOKEN"),
	}
	var olmAIConfig olmbootstrap.AIConfig
	if olmManagedAI {
		if enableKrknAI && krknNamespace != operatorNamespace {
			setupLog.Error(fmt.Errorf("OLM AI resources must use the operator namespace"), "invalid KRKN_NAMESPACE")
			os.Exit(1)
		}
		olmAIConfig, err = olmbootstrap.AIConfigFromEnv(operatorNamespace, func(key string) string {
			if key == "KRKNAI_ENABLED" {
				return strconv.FormatBool(enableKrknAI)
			}
			return os.Getenv(key)
		})
		if err != nil {
			setupLog.Error(err, "invalid OLM Krkn-AI configuration")
			os.Exit(1)
		}
		aiResources := &olmbootstrap.AIResources{Clientset: clientset, Config: olmAIConfig}
		startupCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
		installed, installErr := aiResources.Ensure(startupCtx)
		if installErr == nil && installed {
			var tokenSecret *corev1.Secret
			tokenSecret, installErr = clientset.CoreV1().Secrets(operatorNamespace).Get(
				startupCtx, olmbootstrap.AIServiceTokenSecretName, metav1.GetOptions{},
			)
			if installErr == nil {
				aiAPIConfig.URL = olmbootstrap.AIServiceURL
				aiAPIConfig.Token = string(tokenSecret.Data["token"])
				if aiAPIConfig.Token == "" {
					installErr = fmt.Errorf("Krkn-AI service Secret has no non-empty token key")
				}
			}
		}
		cancel()
		if installErr != nil {
			setupLog.Error(installErr, "unable to provision OLM Krkn-AI resources")
			os.Exit(1)
		}
		if err := mgr.Add(aiResources); err != nil {
			setupLog.Error(err, "unable to add OLM Krkn-AI resource reconciler")
			os.Exit(1)
		}
	}
	if err := api.RemoveElasticsearchGrafanaURLAnnotations(context.Background(), clientset, krknNamespace); err != nil {
		setupLog.Error(err, "unable to remove retired Grafana URL annotations")
	}
	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		setupLog.Error(err, "unable to create dynamic Kubernetes client")
		os.Exit(1)
	}

	if err = (&controller.KrknScenarioRunReconciler{
		Client:        mgr.GetClient(),
		APIReader:     mgr.GetAPIReader(),
		Scheme:        mgr.GetScheme(),
		Clientset:     clientset,
		Namespace:     krknNamespace,
		DisableKrknAI: !enableKrknAI,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "KrknScenarioRun")
		os.Exit(1)
	}
	if err = (&controller.KrknWorkspaceReconciler{
		Client: mgr.GetClient(), Namespace: krknNamespace,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "KrknWorkspace")
		os.Exit(1)
	}

	if err = (&controller.KrknGraphRunReconciler{
		Client:    mgr.GetClient(),
		Scheme:    mgr.GetScheme(),
		Clientset: clientset,
		Namespace: krknNamespace,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "KrknGraphRun")
		os.Exit(1)
	}

	if err = (&controller.KrknTargetRequestReconciler{
		Client:            mgr.GetClient(),
		APIReader:         mgr.GetAPIReader(),
		Scheme:            mgr.GetScheme(),
		OperatorName:      "krkn-operator",
		OperatorNamespace: krknNamespace,
		DisableKrknAI:     !enableKrknAI,
		CleanupOldTargetRequestsWhenKrknAIDisabled: cleanupOldTargetRequestsWhenKrknAIDisabled,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "KrknTargetRequest")
		os.Exit(1)
	}

	if err = (&controller.KrknOperatorTargetProviderConfigReconciler{
		Client:            mgr.GetClient(),
		Scheme:            mgr.GetScheme(),
		OperatorName:      "krkn-operator",
		OperatorNamespace: krknNamespace,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "KrknOperatorTargetProviderConfig")
		os.Exit(1)
	}
	if enableKrknAI {
		runPodConfig, err := controller.KrknAIRunPodConfigFromEnv(os.Getenv)
		if err != nil {
			setupLog.Error(err, "invalid Krkn-AI run configuration")
			os.Exit(1)
		}
		imagePullSecrets := olmAIConfig.ImagePullSecrets
		if raw := os.Getenv("KRKNAI_IMAGE_PULL_SECRETS"); !olmManagedAI && raw != "" {
			if err := json.Unmarshal([]byte(raw), &imagePullSecrets); err != nil {
				setupLog.Error(err, "invalid KRKNAI_IMAGE_PULL_SECRETS")
				os.Exit(1)
			}
		}
		aiRunReconciler := &controller.KrknAIRunReconciler{
			Client:                         mgr.GetClient(),
			APIReader:                      mgr.GetAPIReader(),
			Scheme:                         mgr.GetScheme(),
			Clientset:                      clientset,
			Namespace:                      krknNamespace,
			OrchestratorImage:              os.Getenv("KRKNAI_ORCHESTRATOR_IMAGE"),
			OrchestratorImagePullPolicy:    corev1.PullPolicy(os.Getenv("KRKNAI_ORCHESTRATOR_IMAGE_PULL_POLICY")),
			ServiceImage:                   os.Getenv("KRKNAI_SERVICE_IMAGE"),
			ServiceImagePullPolicy:         corev1.PullPolicy(os.Getenv("KRKNAI_SERVICE_IMAGE_PULL_POLICY")),
			ServiceURL:                     os.Getenv("KRKNAI_SERVICE_URL"),
			ServiceTokenSecretName:         os.Getenv("KRKNAI_SERVICE_TOKEN_SECRET_NAME"),
			OrchestratorServiceAccountName: os.Getenv("KRKNAI_ORCHESTRATOR_SERVICE_ACCOUNT_NAME"),
			ImagePullSecrets:               imagePullSecrets,
			RunPodConfig:                   runPodConfig,
		}
		if olmManagedAI {
			aiRunReconciler.OrchestratorImage = olmAIConfig.OrchestratorImage
			aiRunReconciler.OrchestratorImagePullPolicy = olmAIConfig.OrchestratorImagePullPolicy
			aiRunReconciler.ServiceImage = olmAIConfig.ServiceImage
			aiRunReconciler.ServiceImagePullPolicy = olmAIConfig.ServiceImagePullPolicy
			aiRunReconciler.ServiceURL = olmbootstrap.AIServiceURL
			aiRunReconciler.ServiceTokenSecretName = olmbootstrap.AIServiceTokenSecretName
			aiRunReconciler.OrchestratorServiceAccountName = olmbootstrap.AIOrchestratorServiceAccountName
			aiRunReconciler.ImagePullSecrets = olmAIConfig.ImagePullSecrets
		}
		if err = aiRunReconciler.SetupWithManager(mgr); err != nil {
			setupLog.Error(err, "unable to create controller", "controller", "KrknAIRun")
			os.Exit(1)
		}
	}

	// Setup VisualizeJobController to watch krkn-visualize deployment Jobs
	if err = (&controller.VisualizeJobController{
		Client:    mgr.GetClient(),
		Namespace: krknNamespace,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "VisualizeJobController")
		os.Exit(1)
	}
	// +kubebuilder:scaffold:builder

	// Setup JWT SecretManager (must start BEFORE API server)
	// This ensures all replicas load the same JWT secret from Kubernetes
	// preventing auth inconsistencies in multi-replica deployments
	jwtSecretManager := auth.NewSecretManager(
		mgr.GetClient(),
		krknNamespace,
		api.TokenDuration,
		"krkn-operator",
	)
	if err := mgr.Add(jwtSecretManager); err != nil {
		setupLog.Error(err, "unable to add JWT secret manager to manager")
		os.Exit(1)
	}
	setupLog.Info("JWT secret manager configured", "namespace", krknNamespace)

	// Initialize optional S3 backup store
	backupStore, backupStoreErr := backupstore.NewFromEnv(context.Background())
	if backupStoreErr != nil {
		setupLog.Error(backupStoreErr, "S3 backup store configuration is invalid; S3 backups will not be available until the configuration is corrected")
		backupStore = nil
	}
	if backupStore != nil {
		setupLog.Info("S3 backup store enabled")
	} else if backupStoreErr == nil {
		setupLog.Info("S3 backup store not configured; backups will use local download")
	}

	// Setup and add REST API server
	// SecretManager must be added to manager before API server
	apiServer := api.NewServerWithComponentNamespace(
		apiPort, mgr.GetClient(), clientset, krknNamespace, operatorNamespace,
		grpcServerAddr, jwtSecretManager, aiAPIConfig, dynamicClient, backupStore, backupStoreErr,
	)
	apiServer.SetIdentityAPIReader(mgr.GetAPIReader())
	apiServer.SetKrknAIRunAPIReader(mgr.GetAPIReader())
	setupLog.Info("gRPC server address", "address", grpcServerAddr)
	if err := mgr.Add(apiServer); err != nil {
		setupLog.Error(err, "unable to add REST API server to manager")
		os.Exit(1)
	}

	// Setup WebSocket v2 watchers (Informer-based real-time broadcasts)
	// This configures Kubernetes informers to automatically broadcast updates to WebSocket clients
	setupLog.Info("Setting up WebSocket v2 watchers")
	if err := v2ws.SetupWatchers(context.Background(), mgr.GetCache(), apiServer.GetV2Handler().GetBroadcaster(), mgr.GetClient(), krknNamespace); err != nil {
		setupLog.Error(err, "unable to setup WebSocket watchers")
		os.Exit(1)
	}
	setupLog.Info("WebSocket v2 watchers configured successfully")

	// Setup and add provider registration
	providerReg := provider.NewProviderRegistration(mgr.GetClient(), krknNamespace)
	if err := mgr.Add(providerReg); err != nil {
		setupLog.Error(err, "unable to add provider registration to manager")
		os.Exit(1)
	}
	setupLog.Info("Provider registration configured", "name", "krkn-operator", "namespace", krknNamespace)

	// Setup ConfigStore initializer (runs after manager cache is ready)
	configStoreInit := NewConfigStoreInitializer(mgr.GetClient(), krknNamespace)
	if err := mgr.Add(configStoreInit); err != nil {
		setupLog.Error(err, "unable to add configstore initializer to manager")
		os.Exit(1)
	}

	if metricsCertWatcher != nil {
		setupLog.Info("Adding metrics certificate watcher to manager")
		if err := mgr.Add(metricsCertWatcher); err != nil {
			setupLog.Error(err, "unable to add metrics certificate watcher to manager")
			os.Exit(1)
		}
	}

	if webhookCertWatcher != nil {
		setupLog.Info("Adding webhook certificate watcher to manager")
		if err := mgr.Add(webhookCertWatcher); err != nil {
			setupLog.Error(err, "unable to add webhook certificate watcher to manager")
			os.Exit(1)
		}
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}
	// Add JWT secret readiness check
	// Pod will not receive traffic until JWT secret is loaded
	if err := mgr.AddReadyzCheck("jwt-secret", func(req *http.Request) error {
		if !jwtSecretManager.IsReady() {
			return fmt.Errorf("JWT secret not yet loaded")
		}
		return nil
	}); err != nil {
		setupLog.Error(err, "unable to set up JWT secret ready check")
		os.Exit(1)
	}

	setupLog.Info("starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}

// resolveKrknAIEnabled keeps explicit CLI configuration authoritative over the
// Subscription environment setting. With neither setting, AI remains disabled.
func resolveKrknAIEnabled(flagValue, flagSet bool, environment string) (bool, error) {
	if flagSet || environment == "" {
		return flagValue, nil
	}
	enabled, err := strconv.ParseBool(environment)
	if err != nil {
		return false, fmt.Errorf("parse KRKNAI_ENABLED: %w", err)
	}
	return enabled, nil
}

func resolveMigrationNamespace(getenv func(string) string) string {
	if namespace := getenv("POD_NAMESPACE"); namespace != "" {
		return namespace
	}
	if namespace := getenv("KRKN_NAMESPACE"); namespace != "" {
		return namespace
	}
	return "krkn-operator-system"
}

func runCRDMigrationMode(stage, sync bool, namespace, deployment, directory string, stageFn func(string) error, syncFn func(string, string, string) error) (bool, error) {
	if stage && sync {
		return false, fmt.Errorf("--stage-crd-migration and --sync-crds cannot be used together")
	}
	if !stage && !sync {
		return false, nil
	}
	if stage {
		return true, stageFn(namespace)
	}
	if deployment == "" {
		return true, fmt.Errorf("OPERATOR_DEPLOYMENT_NAME is required when --sync-crds is set")
	}
	return true, syncFn(namespace, deployment, directory)
}

var (
	newOLMClientset = func() (kubernetes.Interface, error) {
		return kubernetes.NewForConfig(ctrl.GetConfigOrDie())
	}
	ensureOLMResources = olmbootstrap.EnsureResources
)

func bootstrapOLMResources(namespace string, openshift bool) error {
	clientset, err := newOLMClientset()
	if err != nil {
		return fmt.Errorf("create Kubernetes clientset for OLM bootstrap: %w", err)
	}
	if err := ensureOLMResources(context.Background(), clientset, namespace, openshift); err != nil {
		return fmt.Errorf("bootstrap OLM resources: %w", err)
	}
	return nil
}

// ConfigStoreInitializer is a Runnable that initializes the kvstore from ConfigMap
// after the manager cache is ready
type ConfigStoreInitializer struct {
	client    client.Client
	namespace string
}

// NewConfigStoreInitializer creates a new ConfigStoreInitializer
func NewConfigStoreInitializer(c client.Client, namespace string) *ConfigStoreInitializer {
	return &ConfigStoreInitializer{
		client:    c,
		namespace: namespace,
	}
}

// Start implements manager.Runnable
func (c *ConfigStoreInitializer) Start(ctx context.Context) error {
	logger := ctrl.Log.WithName("configstore-init")

	changed, err := provider.BackfillLegacyProviderConfigLabel(ctx, c.client, c.namespace)
	if err != nil {
		// A migration failure should be visible but must not prevent the
		// operator from starting; the next startup will retry it.
		logger.Error(err, "failed to backfill legacy provider ConfigMap label")
	} else if changed {
		logger.Info("backfilled legacy provider ConfigMap label",
			"name", provider.LegacyProviderConfigMapName,
			"namespace", c.namespace,
		)
	}

	// Get ConfigMap (cache is now ready)
	cm := &corev1.ConfigMap{}
	err = c.client.Get(ctx, types.NamespacedName{
		Name:      "krkn-operator-config",
		Namespace: c.namespace,
	}, cm)

	if err != nil {
		if apierrors.IsNotFound(err) {
			logger.Info("config configmap not found, kvstore will be initialized when ConfigMap is created")
			// Still apply env var overrides and defaults
			c.applyPaginationDefaults(kvstore.Get(), logger)
			return nil
		}
		logger.Error(err, "failed to get config configmap")
		// Don't fail manager startup if ConfigMap read fails
		return nil
	}

	// Sync to kvstore
	store := kvstore.Get()
	if err := configmap.SyncConfigMapToStore(cm, store); err != nil {
		logger.Error(err, "failed to sync configmap to store")
		// Don't fail manager startup
		return nil
	}

	// Apply env var overrides and defaults for pagination
	c.applyPaginationDefaults(store, logger)

	// Log what was loaded
	snapshot := store.Snapshot()
	logger.Info("kvstore initialized from configmap",
		"configMapName", cm.Name,
		"namespace", cm.Namespace,
		"keys", len(snapshot))

	return nil
}

// applyPaginationDefaults sets pagination configuration with env var override and defaults.
func (c *ConfigStoreInitializer) applyPaginationDefaults(store *kvstore.Store, logger logr.Logger) {
	const (
		key        = "jobs.defaultPageSize"
		envVar     = "KRKN_JOBS_DEFAULT_PAGE_SIZE"
		defaultVal = "20"
	)

	if envVal := os.Getenv(envVar); envVal != "" {
		store.SetValue(key, envVal)
		logger.Info("pagination default page size set from env var", "env", envVar, "value", envVal)
		return
	}

	if _, exists := store.GetValue(key); !exists {
		store.SetValue(key, defaultVal)
		logger.Info("pagination default page size set to default", "value", defaultVal)
	}
}

// NeedLeaderElection implements manager.LeaderElectionRunnable
// Returns false because kvstore initialization should happen on all replicas
func (c *ConfigStoreInitializer) NeedLeaderElection() bool {
	return false
}
