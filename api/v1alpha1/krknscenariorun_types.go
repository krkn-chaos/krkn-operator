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

Assisted-by: Claude Sonnet 4.5 (claude-sonnet-4-5@20250929)
*/

package v1alpha1

import (
	"fmt"
	"regexp"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

var scenarioNamePattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

// ClusterResiliencyScore represents the resiliency score for a specific cluster.
type ClusterResiliencyScore struct {
	// ProviderName is the provider that owns this cluster.
	// +optional
	ProviderName string `json:"providerName,omitempty"`

	// ClusterName is the name of the cluster this score applies to
	ClusterName string `json:"clusterName"`
	// Score is the calculated resiliency score for this cluster (0-100)
	Score float64 `json:"score"`
	// Status indicates the state of this cluster's score calculation.
	//
	// Values:
	//   - "calculated": score was successfully extracted from pod logs
	//   - "error":      score extraction failed (see Message for details)
	//
	// +kubebuilder:validation:Enum=calculated;error
	Status string `json:"status"`
	// Message provides human-readable context about the score or error
	// +optional
	Message string `json:"message,omitempty"`
}

// FileMount represents a file to be mounted in the scenario pod
type FileMount struct {
	// Name is the name of the file
	Name string `json:"name"`
	// Content is the base64-encoded content of the file
	Content string `json:"content"`
	// MountPath is the absolute path where the file should be mounted
	MountPath string `json:"mountPath"`
	// FileID is the UUID of the source ConfigMap (optional, preserved for replay functionality)
	// +optional
	FileID string `json:"fileId,omitempty"`
}

// WorkspaceReference pins a scenario run to a published PVC. The controller
// assigns a separate subdirectory for each target and execution attempt.
type WorkspaceReference struct {
	// Name is the platform workspace name.
	Name string `json:"name"`
	// WorkspaceUID pins the run to this workspace CR instance.
	WorkspaceUID string `json:"workspaceUid"`
	// ClaimName is the PVC name in the operator namespace.
	// +kubebuilder:validation:Required
	ClaimName string `json:"claimName,omitempty"`
	// ClaimUID prevents a recreated PVC with the same name from replacing the data.
	ClaimUID string `json:"claimUid"`
}

// ClusterJobStatus represents the status of a scenario job for a specific cluster
type ClusterJobStatus struct {
	// ProviderName is the name of the provider that owns this cluster
	ProviderName string `json:"providerName"`
	// ClusterName is the name of the target cluster
	ClusterName string `json:"clusterName"`
	// ClusterAPIURL is the API URL of the cluster for permission checks
	// +optional
	ClusterAPIURL string `json:"clusterApiUrl,omitempty"`
	// JobID is the unique identifier for this job
	JobID string `json:"jobId"`
	// AttemptHistory retains earlier attempt IDs so their rollback files remain discoverable after retries.
	// +optional
	AttemptHistory []ScenarioAttemptStatus `json:"attemptHistory,omitempty"`
	// PodName is the name of the pod running the scenario
	PodName string `json:"podName,omitempty"`
	// ScenarioImage is the resolved container image path (registry/repository:tag) being run
	// +optional
	ScenarioImage string `json:"scenarioImage,omitempty"`
	// Phase is the current execution phase; cancellation is distinct from failure.
	// +kubebuilder:validation:Enum=Pending;Creating;Running;Retrying;Cancelling;Succeeded;Failed;Cancelled;MaxRetriesExceeded
	Phase string `json:"phase"`
	// StartTime is when the job started
	StartTime *metav1.Time `json:"startTime,omitempty"`
	// CompletionTime is when the job completed
	CompletionTime *metav1.Time `json:"completionTime,omitempty"`
	// Message contains additional information about the job status
	Message string `json:"message,omitempty"`

	// RetryCount is the number of times this job has been retried
	// +optional
	RetryCount int `json:"retryCount,omitempty"`
	// MaxRetries is the maximum number of retries allowed for this job
	// +optional
	MaxRetries int `json:"maxRetries"`
	// MaxRetriesConfigured indicates that MaxRetries was initialized by the current controller.
	// +optional
	MaxRetriesConfigured bool `json:"maxRetriesConfigured,omitempty"`
	// CancelRequested indicates if the user has requested cancellation
	// +optional
	CancelRequested bool `json:"cancelRequested,omitempty"`
	// LastRetryTime is when the last retry was initiated
	// +optional
	LastRetryTime *metav1.Time `json:"lastRetryTime,omitempty"`
	// FailureReason contains a categorized failure reason (OOMKilled, ContainerError, etc.)
	// +optional
	FailureReason string `json:"failureReason,omitempty"`
}

// ScenarioAttemptStatus identifies an earlier execution attempt for a target.
type ScenarioAttemptStatus struct {
	JobID         string `json:"jobId"`
	ScenarioImage string `json:"scenarioImage,omitempty"`
}

// RollbackSource pins a rollback run to one original execution attempt.
type RollbackSource struct {
	RunName       string `json:"runName"`
	RunUID        string `json:"runUid"`
	JobID         string `json:"jobId"`
	ClusterAPIURL string `json:"clusterApiUrl"`
}

// ScenarioReference identifies a scenario without allowing the caller to
// provide an executable image reference. The operator resolves the image
// through krknctl using this identity and the selected registry Secret.
type ScenarioReference struct {
	// Name is the scenario tag/name to resolve.
	Name string `json:"name"`
	// Private selects a saved private registry when true, or krknctl's public
	// Quay provider when false. A pointer makes omission distinguishable from an
	// explicit false value.
	Private *bool `json:"private"`
	// RegistryName identifies the saved private registry when Private is true.
	// +optional
	RegistryName string `json:"registryName,omitempty"`
}

// Validate checks that a scenario reference is complete and unambiguous.
// It rejects empty or malformed tag names, missing Private values, private
// scenarios without RegistryName, and public scenarios with RegistryName.
// Names must be valid container tags: they may contain letters, digits,
// underscores, dots, and hyphens, must start with a letter, digit, or
// underscore, and must be at most 128 characters. Registry paths, digests,
// whitespace, and additional tag separators are not accepted.
func (r ScenarioReference) Validate() error {
	if r.Name == "" {
		return fmt.Errorf("scenario.name is required")
	}
	if !scenarioNamePattern.MatchString(r.Name) {
		return fmt.Errorf("scenario.name must be a valid container tag")
	}
	if r.Private == nil {
		return fmt.Errorf("scenario.private is required")
	}
	if *r.Private {
		if r.RegistryName == "" {
			return fmt.Errorf("scenario.registryName is required for private scenarios")
		}
		return nil
	}
	if r.RegistryName != "" {
		return fmt.Errorf("scenario.registryName must be omitted for public scenarios")
	}
	return nil
}

// ResolveScenarioReference returns the validated scenario identity for this
// specification. Legacy persisted resources are translated only from their
// scenario name and managed registry name; legacy executable image and
// credential fields are never trusted.
func (s KrknScenarioRunSpec) ResolveScenarioReference() (ScenarioReference, bool, error) {
	if s.Scenario.Name != "" || s.Scenario.Private != nil || s.Scenario.RegistryName != "" {
		return s.Scenario, false, s.Scenario.Validate()
	}
	if s.ScenarioName == "" {
		return ScenarioReference{}, false, fmt.Errorf("scenario.name is required")
	}
	private := s.RegistryName != ""
	reference := ScenarioReference{
		Name:         s.ScenarioName,
		Private:      &private,
		RegistryName: s.RegistryName,
	}
	return reference, true, reference.Validate()
}

// KrknScenarioRunSpec defines the desired state of KrknScenarioRun
type KrknScenarioRunSpec struct {
	// NodeType selects a built-in non-scenario execution image when set.
	// +optional
	// +kubebuilder:validation:Enum=scenario;trigger
	NodeType string `json:"nodeType,omitempty"`

	// TargetRequestID is the reference to the KrknTargetRequest CR
	TargetRequestID string `json:"targetRequestId"`

	// CancelRequested stops active execution without deleting its status or results.
	// +optional
	CancelRequested bool `json:"cancelRequested,omitempty"`

	// OwnerUserID is the email address of the user who created this scenario run
	// +optional
	OwnerUserID string `json:"ownerUserId,omitempty"`

	// CustomRunName is a user-provided label for the run, displayed in the console
	// +optional
	CustomRunName string `json:"customRunName,omitempty"`

	// TargetClusters is a map of provider-name to list of cluster names
	// Example: {"krkn-operator": ["cluster1", "cluster2"], "krkn-operator-acm": ["cluster3"]}
	// +kubebuilder:validation:MinProperties=1
	TargetClusters map[string][]string `json:"targetClusters"`

	// Scenario identifies the scenario and registry to resolve. New resources
	// must set this field. It remains optional in storage while legacy resources
	// are migrated from ScenarioName and RegistryName.
	// +optional
	Scenario ScenarioReference `json:"scenario,omitempty"`

	// ScenarioName is the legacy persisted scenario identity. It is retained
	// temporarily for safe upgrade migration and is never treated as an image.
	// +optional
	ScenarioName string `json:"scenarioName,omitempty"`
	// RegistryName is the legacy persisted managed-registry identity.
	// +optional
	RegistryName string `json:"registryName,omitempty"`

	// Legacy executable image and credential fields remain only as in-memory
	// compatibility shims. They are neither serialized nor trusted.
	ScenarioImage      string `json:"-"`
	RegistryURL        string `json:"-"`
	ScenarioRepository string `json:"-"`
	Token              string `json:"-"`
	Username           string `json:"-"`
	Password           string `json:"-"`

	// KubeconfigPath is the path where kubeconfig will be mounted in the pod
	// +optional
	// +kubebuilder:default="/home/krkn/.kube/config"
	KubeconfigPath string `json:"kubeconfigPath,omitempty"`

	// Files is a list of files to mount in the scenario pod
	// +optional
	Files []FileMount `json:"files,omitempty"`

	// Workspace is the published PVC selected for this run.
	// +optional
	Workspace *WorkspaceReference `json:"workspace,omitempty"`

	// RollbackEnabled persists rollback version files in the selected workspace.
	// It does not trigger automatic rollback execution.
	// +optional
	RollbackEnabled bool `json:"rollbackEnabled,omitempty"`

	// RollbackSource identifies the attempt whose workspace is mounted by a rollback run.
	// +optional
	RollbackSource *RollbackSource `json:"rollbackSource,omitempty"`

	// Environment is a map of environment variables to set in the scenario pod
	// +optional
	Environment map[string]string `json:"environment,omitempty"`

	// CloudCredentialRef is the name of the cloud credential Secret to inject into the scenario pod
	// +optional
	CloudCredentialRef string `json:"cloudCredentialRef,omitempty"`
	// MaxRetries is the maximum number of times to retry failed jobs
	// +optional
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:default=3
	MaxRetries int `json:"maxRetries"`

	// RetryBackoff determines the backoff strategy for retries (exponential or fixed)
	// +optional
	// +kubebuilder:validation:Enum=exponential;fixed
	// +kubebuilder:default="exponential"
	RetryBackoff string `json:"retryBackoff,omitempty"`

	// RetryDelay is the initial delay before retrying (e.g., "10s")
	// +optional
	// +kubebuilder:default="10s"
	RetryDelay string `json:"retryDelay,omitempty"`

	// Duration limits how long each scenario pod may run (e.g., "30s", "5m", "1h30m").
	// When specified, it is parsed with time.ParseDuration as a positive whole-second duration
	// (>= 1s) and applied to PodSpec.ActiveDeadlineSeconds; invalid, non-positive, sub-second,
	// or fractional-second values fail validation (HTTP 400 bad_request on POST /api/v1/scenarios/run,
	// or FailureReason "InvalidDuration" on direct CR submission).
	// Pods exceeding the deadline fail with FailureReason "DeadlineExceeded" without retry.
	// When empty, scenario pods run without an execution deadline.
	// +optional
	Duration string `json:"duration,omitempty"`

	// ResiliencyScoreEnabled enables resiliency score calculation for this scenario run.
	// When enabled:
	// 1. RESILIENCY_SCORE=true environment variable is set in all scenario pods
	// 2. Upon completion, the controller parses pod logs for KRKN_RESILIENCY_REPORT_JSON markers
	//    and populates Status.ResiliencyScores
	//
	// For standalone runs (not part of a GraphRun), this field controls scoring directly.
	// For GraphRun-created ScenarioRuns, the GraphRun reconciler handles scoring regardless of this field.
	// +optional
	ResiliencyScoreEnabled bool `json:"resiliencyScoreEnabled,omitempty"`

	// ResiliencyScoreBaseline is the optional threshold for standalone score comparison.
	// +optional
	// +kubebuilder:validation:Minimum=0
	ResiliencyScoreBaseline *float64 `json:"resiliencyScoreBaseline,omitempty"`
}

// ParseScenarioDuration parses an optional scenario duration string (such as "30s",
// "5m", or "1h30m") into Kubernetes PodSpec.ActiveDeadlineSeconds.
//
// An empty string returns nil, nil so pods run without a deadline.
// Unparseable inputs return a wrapped time.ParseDuration error; non-positive (<= 0),
// sub-second (< 1s), and fractional-second (not divisible by 1s) durations are rejected.
func ParseScenarioDuration(raw string) (*int64, error) {
	if raw == "" {
		return nil, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid duration %q: %w", raw, err)
	}
	if d <= 0 {
		return nil, fmt.Errorf("duration %q must be positive", raw)
	}
	if d < time.Second {
		return nil, fmt.Errorf("duration %q must be at least 1s", raw)
	}
	if d%time.Second != 0 {
		return nil, fmt.Errorf("duration %q must be a whole number of seconds", raw)
	}
	seconds := int64(d / time.Second)
	return &seconds, nil
}

// ReportStatus tracks the status of report generation for a scenario run
type ReportStatus struct {
	// Generated indicates if reports have been successfully generated
	Generated bool `json:"generated"`

	// HTMLAvailable indicates if HTML report exists
	HTMLAvailable bool `json:"htmlAvailable"`

	// PDFAvailable indicates if PDF report exists
	PDFAvailable bool `json:"pdfAvailable"`

	// GeneratedAt is when reports were created
	// +optional
	GeneratedAt *metav1.Time `json:"generatedAt,omitempty"`

	// Location is the name of the ConfigMap where reports are stored (e.g., krkn-report-{scenarioRunName})
	// +optional
	Location string `json:"location,omitempty"`

	// FileSize is total size of generated reports in bytes
	// +optional
	FileSize int64 `json:"fileSize,omitempty"`

	// Message contains error details if generation failed
	// +optional
	Message string `json:"message,omitempty"`
}

// KrknScenarioRunStatus defines the observed state of KrknScenarioRun
type KrknScenarioRunStatus struct {
	// Phase is the overall phase of the scenario run
	// +kubebuilder:validation:Enum=Pending;Running;Cancelling;Succeeded;PartiallyFailed;Failed;Cancelled
	Phase string `json:"phase,omitempty"`

	// Message contains human-readable context for the current phase.
	// +optional
	Message string `json:"message,omitempty"`

	// TotalTargets is the total number of target clusters
	TotalTargets int `json:"totalTargets,omitempty"`

	// SuccessfulJobs is the number of successfully completed jobs
	SuccessfulJobs int `json:"successfulJobs,omitempty"`

	// FailedJobs is the number of failed jobs
	FailedJobs int `json:"failedJobs,omitempty"`

	// CancelledJobs is the number of jobs stopped by cancellation rather than failure.
	CancelledJobs int `json:"cancelledJobs,omitempty"`

	// RunningJobs is the number of currently running jobs
	RunningJobs int `json:"runningJobs,omitempty"`

	// ClusterJobs contains the status of each cluster job
	// +optional
	ClusterJobs []ClusterJobStatus `json:"clusterJobs,omitempty"`

	// ResiliencyScores contains per-cluster resiliency scores for this scenario run.
	// Each entry represents the score calculated from the pod logs of a specific cluster.
	// When a scenario runs on multiple clusters, this array will contain one entry per cluster.
	// Populated when Spec.ResiliencyScoreEnabled is true (standalone runs) or when the
	// parent KrknGraphRun has Spec.ResiliencyScoreEnabled set to true (graph runs).
	// +optional
	ResiliencyScores []ClusterResiliencyScore `json:"resiliencyScores,omitempty"`

	// ReportStatus tracks report generation status
	// +optional
	ReportStatus *ReportStatus `json:"reportStatus,omitempty"`

	// Conditions represent the latest available observations of the scenario run's state
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Targets",type=integer,JSONPath=`.status.totalTargets`
// +kubebuilder:printcolumn:name="Succeeded",type=integer,JSONPath=`.status.successfulJobs`
// +kubebuilder:printcolumn:name="Failed",type=integer,JSONPath=`.status.failedJobs`
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:shortName=ksr
// +kubebuilder:metadata:labels=app.kubernetes.io/name=krkn-operator
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.spec) || !has(oldSelf.spec.cancelRequested) || !oldSelf.spec.cancelRequested || (has(self.spec) && has(self.spec.cancelRequested) && self.spec.cancelRequested)",message="spec.cancelRequested cannot be cleared once cancellation is requested"

// KrknScenarioRun is the Schema for the krknscenarioruns API.
type KrknScenarioRun struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   KrknScenarioRunSpec   `json:"spec,omitempty"`
	Status KrknScenarioRunStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// KrknScenarioRunList contains a list of KrknScenarioRun
type KrknScenarioRunList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []KrknScenarioRun `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(GroupVersion, &KrknScenarioRun{}, &KrknScenarioRunList{})
		return nil
	})
}
