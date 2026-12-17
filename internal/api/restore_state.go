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

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

const (
	restoreJobConfigMapPrefix = "krkn-restore-job-"
	restoreJobLabelKey        = "krkn.krkn-chaos.dev/restore-job"
	restoreJobLabelValue      = "true"
	restoreLeaseName          = "krkn-restore-lock"
	restoreLeaseDuration      = 60 * time.Second
	restoreLeaseRetryCount    = 5
	restoreContextTimeout     = 10 * time.Second
)

var (
	errRestoreInProgress = errors.New("another restore is already in progress")

	configMapResource = schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}
	leaseResource     = schema.GroupVersionResource{Group: "coordination.k8s.io", Version: "v1", Resource: "leases"}
)

// JobStatus tracks the status of an async restore operation.
type JobStatus struct {
	ID          string     `json:"id"`
	Type        string     `json:"type"`
	Status      string     `json:"status"`
	Error       string     `json:"error,omitempty"`
	StartedAt   time.Time  `json:"startedAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

// JobTracker provides thread-safe tracking of async job status. When a
// dynamic client is configured, status is persisted in Kubernetes so every
// operator replica can answer status requests.
type JobTracker struct {
	mu            sync.RWMutex
	jobs          map[string]*JobStatus
	dynamicClient dynamic.Interface
	namespace     string
}

// NewJobTracker creates an in-memory tracker for callers that do not have a
// Kubernetes client, including unit tests.
func NewJobTracker() *JobTracker {
	return &JobTracker{jobs: make(map[string]*JobStatus)}
}

// NewKubernetesJobTracker creates a tracker backed by ConfigMaps in namespace.
func NewKubernetesJobTracker(dynamicClient dynamic.Interface, namespace string) *JobTracker {
	tracker := NewJobTracker()
	tracker.dynamicClient = dynamicClient
	tracker.namespace = namespace
	return tracker
}

// Start registers a new in-progress job with the given ID and type.
func (jt *JobTracker) Start(id, jobType string) error {
	started := time.Now().UTC()
	job := &JobStatus{ID: id, Type: jobType, Status: "in_progress", StartedAt: started}

	if jt.dynamicClient != nil {
		if err := jt.evictOldestPersistent(context.Background()); err != nil {
			return fmt.Errorf("failed to prepare restore job storage: %w", err)
		}
	}

	jt.mu.Lock()
	jt.evictOldestCompleted()
	if len(jt.jobs) >= maxTrackedJobs {
		jt.mu.Unlock()
		return fmt.Errorf("restore queue is at capacity (%d jobs); try again later", maxTrackedJobs)
	}
	jt.jobs[id] = job
	jt.mu.Unlock()

	if jt.dynamicClient != nil {
		if err := jt.createPersistent(context.Background(), job); err != nil {
			jt.mu.Lock()
			delete(jt.jobs, id)
			jt.mu.Unlock()
			return fmt.Errorf("failed to persist restore job: %w", err)
		}
	}
	return nil
}

// evictOldestCompleted removes the oldest completed/failed jobs when local
// capacity is exceeded. Must be called with jt.mu held.
func (jt *JobTracker) evictOldestCompleted() {
	if len(jt.jobs) < maxTrackedJobs {
		return
	}
	completed := make([]*JobStatus, 0, len(jt.jobs))
	for _, job := range jt.jobs {
		if job.CompletedAt != nil {
			completed = append(completed, job)
		}
	}
	sort.Slice(completed, func(i, j int) bool {
		return completed[i].CompletedAt.Before(*completed[j].CompletedAt)
	})
	toRemove := len(jt.jobs) - maxTrackedJobs + 1
	for i := 0; i < toRemove && i < len(completed); i++ {
		delete(jt.jobs, completed[i].ID)
	}
}

// Complete marks a tracked job as completed.
func (jt *JobTracker) Complete(id string) error {
	now := time.Now().UTC()
	if jt.dynamicClient != nil {
		if err := jt.updatePersistent(context.Background(), id, func(job *JobStatus) {
			job.Status = "completed"
			job.CompletedAt = &now
		}); err != nil {
			return err
		}
	}

	jt.mu.Lock()
	defer jt.mu.Unlock()
	if job, ok := jt.jobs[id]; ok {
		job.Status = "completed"
		job.CompletedAt = &now
	}
	return nil
}

// Fail marks a tracked job as failed with the given error message.
func (jt *JobTracker) Fail(id, errMsg string) error {
	now := time.Now().UTC()
	if jt.dynamicClient != nil {
		if err := jt.updatePersistent(context.Background(), id, func(job *JobStatus) {
			job.Status = "failed"
			job.Error = errMsg
			job.CompletedAt = &now
		}); err != nil {
			return err
		}
	}

	jt.mu.Lock()
	defer jt.mu.Unlock()
	if job, ok := jt.jobs[id]; ok {
		job.Status = "failed"
		job.Error = errMsg
		job.CompletedAt = &now
	}
	return nil
}

// MarkInterrupted marks a previous holder's in-progress job as interrupted
// after its Lease expires and another restore takes ownership.
func (jt *JobTracker) MarkInterrupted(ctx context.Context, id string) error {
	now := time.Now().UTC()
	if jt.dynamicClient != nil {
		if err := jt.updatePersistent(ctx, id, func(job *JobStatus) {
			if job.Status == "in_progress" {
				job.Status = "interrupted"
				job.Error = "Restore interrupted after the previous operator instance stopped renewing its lease"
				job.CompletedAt = &now
			}
		}); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}

	jt.mu.Lock()
	defer jt.mu.Unlock()
	if job, ok := jt.jobs[id]; ok && job.Status == "in_progress" {
		job.Status = "interrupted"
		job.Error = "Restore interrupted after the previous operator instance stopped renewing its lease"
		job.CompletedAt = &now
	}
	return nil
}

// Get returns a copy of the local job status. API handlers should use
// GetPersistent so a different operator replica can serve the request.
func (jt *JobTracker) Get(id string) (JobStatus, bool) {
	jt.mu.RLock()
	defer jt.mu.RUnlock()
	job, ok := jt.jobs[id]
	if !ok {
		return JobStatus{}, false
	}
	return *job, true
}

// GetPersistent reads a job from Kubernetes. The bool is false only when the
// job does not exist; other Kubernetes errors are returned to the caller.
func (jt *JobTracker) GetPersistent(ctx context.Context, id string) (JobStatus, bool, error) {
	if jt.dynamicClient == nil {
		job, ok := jt.Get(id)
		return job, ok, nil
	}
	obj, err := jt.configMaps().Get(ctx, restoreJobConfigMapName(id), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return JobStatus{}, false, nil
	}
	if err != nil {
		return JobStatus{}, false, err
	}
	job, err := decodeRestoreJob(obj)
	if err != nil {
		return JobStatus{}, false, err
	}
	return job, true, nil
}

func (jt *JobTracker) configMaps() dynamic.ResourceInterface {
	return jt.dynamicClient.Resource(configMapResource).Namespace(jt.namespace)
}

func (jt *JobTracker) createPersistent(ctx context.Context, job *JobStatus) error {
	data, err := json.Marshal(job)
	if err != nil {
		return err
	}
	obj := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]interface{}{
			"name":      restoreJobConfigMapName(job.ID),
			"namespace": jt.namespace,
			"labels": map[string]interface{}{
				restoreJobLabelKey: restoreJobLabelValue,
			},
		},
		"data": map[string]interface{}{"status": string(data)},
	}}
	_, err = jt.configMaps().Create(ctx, obj, metav1.CreateOptions{})
	return err
}

func (jt *JobTracker) updatePersistent(ctx context.Context, id string, mutate func(*JobStatus)) error {
	var lastErr error
	for attempt := 0; attempt < restoreLeaseRetryCount; attempt++ {
		obj, err := jt.configMaps().Get(ctx, restoreJobConfigMapName(id), metav1.GetOptions{})
		if err != nil {
			return err
		}
		job, err := decodeRestoreJob(obj)
		if err != nil {
			return err
		}
		mutate(&job)
		data, err := json.Marshal(&job)
		if err != nil {
			return err
		}
		if err := unstructured.SetNestedField(obj.Object, map[string]interface{}{"status": string(data)}, "data"); err != nil {
			return err
		}
		if _, err = jt.configMaps().Update(ctx, obj, metav1.UpdateOptions{}); err == nil {
			return nil
		} else if !apierrors.IsConflict(err) {
			return err
		} else {
			lastErr = err
		}
	}
	return lastErr
}

func (jt *JobTracker) evictOldestPersistent(ctx context.Context) error {
	list, err := jt.configMaps().List(ctx, metav1.ListOptions{LabelSelector: restoreJobLabelKey + "=" + restoreJobLabelValue})
	if err != nil {
		return err
	}
	if len(list.Items) < maxTrackedJobs {
		return nil
	}

	type completedJob struct {
		name string
		at   time.Time
	}
	completed := make([]completedJob, 0, len(list.Items))
	for i := range list.Items {
		job, err := decodeRestoreJob(&list.Items[i])
		if err != nil || job.CompletedAt == nil {
			continue
		}
		completed = append(completed, completedJob{name: list.Items[i].GetName(), at: *job.CompletedAt})
	}
	sort.Slice(completed, func(i, j int) bool { return completed[i].at.Before(completed[j].at) })
	removeCount := len(list.Items) - maxTrackedJobs + 1
	for i := 0; i < removeCount && i < len(completed); i++ {
		if err := jt.configMaps().Delete(ctx, completed[i].name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func decodeRestoreJob(obj *unstructured.Unstructured) (JobStatus, error) {
	status, found, err := unstructured.NestedString(obj.Object, "data", "status")
	if err != nil {
		return JobStatus{}, err
	}
	if !found || status == "" {
		return JobStatus{}, fmt.Errorf("restore job ConfigMap %q has no status", obj.GetName())
	}
	var job JobStatus
	if err := json.Unmarshal([]byte(status), &job); err != nil {
		return JobStatus{}, fmt.Errorf("decode restore job %q: %w", obj.GetName(), err)
	}
	return job, nil
}

func restoreJobConfigMapName(id string) string {
	return restoreJobConfigMapPrefix + id
}

// restoreCoordinator uses a Kubernetes Lease to serialize restores across
// operator replicas. The lease expires if its holder stops renewing it.
type restoreCoordinator struct {
	dynamicClient dynamic.Interface
	namespace     string
	jobTracker    *JobTracker
}

func newRestoreCoordinator(dynamicClient dynamic.Interface, namespace string, jobTracker *JobTracker) *restoreCoordinator {
	return &restoreCoordinator{dynamicClient: dynamicClient, namespace: namespace, jobTracker: jobTracker}
}

type restoreLease struct {
	dynamicClient dynamic.Interface
	namespace     string
	holder        string
	cancel        context.CancelFunc
	done          chan struct{}
}

func (c *restoreCoordinator) Acquire(ctx context.Context, holder string) (*restoreLease, context.Context, error) {
	if c.dynamicClient == nil {
		return nil, nil, fmt.Errorf("restore coordination client is not configured")
	}
	resource := c.dynamicClient.Resource(leaseResource).Namespace(c.namespace)
	for attempt := 0; attempt < restoreLeaseRetryCount; attempt++ {
		obj, err := resource.Get(ctx, restoreLeaseName, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			now := time.Now().UTC()
			lease := newRestoreLeaseObject(holder, c.namespace, now)
			if _, err := resource.Create(ctx, lease, metav1.CreateOptions{}); err == nil {
				leaseHandle, jobCtx := c.startLease(ctx, holder)
				return leaseHandle, jobCtx, nil
			} else if apierrors.IsAlreadyExists(err) {
				continue
			} else {
				return nil, nil, err
			}
		}
		if err != nil && !apierrors.IsNotFound(err) {
			return nil, nil, err
		}

		existingHolder, _, _ := unstructured.NestedString(obj.Object, "spec", "holderIdentity")
		if existingHolder != "" && existingHolder != holder && restoreLeaseIsActive(obj, time.Now().UTC()) {
			return nil, nil, errRestoreInProgress
		}

		previousHolder := existingHolder
		setLeaseHolder(obj, holder, time.Now().UTC())
		if _, err := resource.Update(ctx, obj, metav1.UpdateOptions{}); err == nil {
			if previousHolder != "" && previousHolder != holder && c.jobTracker != nil {
				_ = c.jobTracker.MarkInterrupted(ctx, previousHolder)
			}
			leaseHandle, jobCtx := c.startLease(ctx, holder)
			return leaseHandle, jobCtx, nil
		} else if !apierrors.IsConflict(err) {
			return nil, nil, err
		}
	}
	return nil, nil, fmt.Errorf("failed to acquire restore Lease after concurrent updates")
}

func (c *restoreCoordinator) startLease(parent context.Context, holder string) (*restoreLease, context.Context) {
	jobCtx, cancel := context.WithCancel(parent)
	lease := &restoreLease{
		dynamicClient: c.dynamicClient,
		namespace:     c.namespace,
		holder:        holder,
		cancel:        cancel,
		done:          make(chan struct{}),
	}
	go lease.renewLoop(jobCtx)
	return lease, jobCtx
}

func (l *restoreLease) renewLoop(ctx context.Context) {
	ticker := time.NewTicker(restoreLeaseDuration / 3)
	defer ticker.Stop()
	defer close(l.done)
	for {
		select {
		case <-ticker.C:
			renewCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreContextTimeout)
			err := l.renew(renewCtx)
			cancel()
			if err != nil {
				l.cancel()
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func (l *restoreLease) renew(ctx context.Context) error {
	resource := l.dynamicClient.Resource(leaseResource).Namespace(l.namespace)
	for attempt := 0; attempt < restoreLeaseRetryCount; attempt++ {
		obj, err := resource.Get(ctx, restoreLeaseName, metav1.GetOptions{})
		if err != nil {
			return err
		}
		holder, _, _ := unstructured.NestedString(obj.Object, "spec", "holderIdentity")
		if holder != l.holder {
			return fmt.Errorf("restore Lease is held by another job")
		}
		setLeaseRenewTime(obj, time.Now().UTC())
		if _, err := resource.Update(ctx, obj, metav1.UpdateOptions{}); err == nil {
			return nil
		} else if !apierrors.IsConflict(err) {
			return err
		}
	}
	return fmt.Errorf("failed to renew restore Lease after concurrent updates")
}

func (l *restoreLease) Release(ctx context.Context) error {
	l.cancel()
	<-l.done
	resource := l.dynamicClient.Resource(leaseResource).Namespace(l.namespace)
	for attempt := 0; attempt < restoreLeaseRetryCount; attempt++ {
		obj, err := resource.Get(ctx, restoreLeaseName, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		holder, _, _ := unstructured.NestedString(obj.Object, "spec", "holderIdentity")
		if holder != l.holder {
			return nil
		}
		setLeaseHolder(obj, "", time.Now().UTC())
		if _, err := resource.Update(ctx, obj, metav1.UpdateOptions{}); err == nil {
			return nil
		} else if !apierrors.IsConflict(err) {
			return err
		}
	}
	return fmt.Errorf("failed to release restore Lease after concurrent updates")
}

func newRestoreLeaseObject(holder, namespace string, now time.Time) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "coordination.k8s.io/v1",
		"kind":       "Lease",
		"metadata": map[string]interface{}{
			"name":      restoreLeaseName,
			"namespace": namespace,
		},
		"spec": map[string]interface{}{
			"holderIdentity":       holder,
			"leaseDurationSeconds": int64(restoreLeaseDuration / time.Second),
			"acquireTime":          formatRestoreLeaseTime(now),
			"renewTime":            formatRestoreLeaseTime(now),
			"leaseTransitions":     int64(1),
		},
	}}
}

func formatRestoreLeaseTime(now time.Time) string {
	return now.UTC().Format(metav1.RFC3339Micro)
}

func restoreLeaseIsActive(obj *unstructured.Unstructured, now time.Time) bool {
	value, found, _ := unstructured.NestedFieldNoCopy(obj.Object, "spec", "leaseDurationSeconds")
	duration := restoreLeaseDuration
	if found {
		switch v := value.(type) {
		case int64:
			duration = time.Duration(v) * time.Second
		case int32:
			duration = time.Duration(v) * time.Second
		case int:
			duration = time.Duration(v) * time.Second
		case float64:
			duration = time.Duration(v) * time.Second
		}
	}
	renewText, _, _ := unstructured.NestedString(obj.Object, "spec", "renewTime")
	if renewText == "" {
		renewText, _, _ = unstructured.NestedString(obj.Object, "spec", "acquireTime")
	}
	renewTime, err := time.Parse(time.RFC3339Nano, renewText)
	if err != nil {
		return true
	}
	return now.Before(renewTime.Add(duration))
}

func setLeaseHolder(obj *unstructured.Unstructured, holder string, now time.Time) {
	_ = unstructured.SetNestedField(obj.Object, holder, "spec", "holderIdentity")
	setLeaseRenewTime(obj, now)
}

func setLeaseRenewTime(obj *unstructured.Unstructured, now time.Time) {
	_ = unstructured.SetNestedField(obj.Object, formatRestoreLeaseTime(now), "spec", "renewTime")
}
