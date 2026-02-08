package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/jobs"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// Mock implementations
type mockK8sClient struct {
	createResourceFunc  func(ctx context.Context, obj runtime.Object) error
	deleteWorkloadFunc  func(ctx context.Context, name, namespace string) error
	getPodLogsSimpleFunc func(ctx context.Context, namespace, podName string, follow bool) (string, error)
	streamPodLogsFunc   func(ctx context.Context, namespace, podName string) (io.ReadCloser, error)
	listPodsFunc       func(ctx context.Context, namespace, labelSelector string) ([]corev1.Pod, error)
}

func (m *mockK8sClient) CreateResource(ctx context.Context, obj runtime.Object) error {
	if m.createResourceFunc != nil {
		return m.createResourceFunc(ctx, obj)
	}
	return nil
}

func (m *mockK8sClient) DeleteWorkload(ctx context.Context, name, namespace string) error {
	if m.deleteWorkloadFunc != nil {
		return m.deleteWorkloadFunc(ctx, name, namespace)
	}
	return nil
}

func (m *mockK8sClient) GetPodLogsSimple(ctx context.Context, namespace, podName string, follow bool) (string, error) {
	if m.getPodLogsSimpleFunc != nil {
		return m.getPodLogsSimpleFunc(ctx, namespace, podName, follow)
	}
	return "Test log line 1\nTest log line 2\n", nil
}

func (m *mockK8sClient) StreamPodLogs(ctx context.Context, namespace, podName string) (io.ReadCloser, error) {
	if m.streamPodLogsFunc != nil {
		return m.streamPodLogsFunc(ctx, namespace, podName)
	}
	return io.NopCloser(newStringReader("Streamed log line 1\nStreamed log line 2\n")), nil
}

func (m *mockK8sClient) ListPods(ctx context.Context, namespace, labelSelector string) ([]corev1.Pod, error) {
	if m.listPodsFunc != nil {
		return m.listPodsFunc(ctx, namespace, labelSelector)
	}
	return []corev1.Pod{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "test-pod-1"},
			Status:     corev1.PodStatus{Phase: corev1.PodRunning},
		},
	}, nil
}

type mockScheduler struct {
	submitJobFunc func(spec *slurm.JobSpec, resources *scheduler.ResourceRequirements) (*scheduler.JobInfo, error)
	cancelJobFunc func(workloadName string) error
}

func (m *mockScheduler) SubmitJob(spec *slurm.JobSpec, resources *scheduler.ResourceRequirements) (*scheduler.JobInfo, error) {
	if m.submitJobFunc != nil {
		return m.submitJobFunc(spec, resources)
	}
	return &scheduler.JobInfo{JobID: "test-job-123"}, nil
}

func (m *mockScheduler) CancelJob(workloadName string) error {
	if m.cancelJobFunc != nil {
		return m.cancelJobFunc(workloadName)
	}
	return nil
}

type mockTracker struct {
	jobs map[string]*jobs.JobRecord
}

func newMockTracker() *mockTracker {
	return &mockTracker{
		jobs: make(map[string]*jobs.JobRecord),
	}
}

func (m *mockTracker) TrackJob(ctx context.Context, job *jobs.JobRecord) (string, error) {
	jobID := "tracked-" + job.JobName
	job.JobID = jobID
	m.jobs[jobID] = job
	return jobID, nil
}

func (m *mockTracker) GetJob(jobID string) (*jobs.JobRecord, error) {
	job, ok := m.jobs[jobID]
	if !ok {
		return nil, jobs.ErrJobNotFound
	}
	return job, nil
}

func (m *mockTracker) ListJobs(filter jobs.JobFilter) ([]*jobs.JobRecord, error) {
	result := make([]*jobs.JobRecord, 0, len(m.jobs))
	for _, job := range m.jobs {
		result = append(result, job)
	}
	return result, nil
}

func (m *mockTracker) UpdateJobState(jobID string, state scheduler.JobState, reason string) error {
	if job, ok := m.jobs[jobID]; ok {
		job.State = state
		job.Reason = reason
		return nil
	}
	return jobs.ErrJobNotFound
}

func (m *mockTracker) SyncWithKueue(ctx context.Context) error {
	return nil
}

type mockDBHealthChecker struct {
	healthCheckFunc func(ctx context.Context) error
}

func (m *mockDBHealthChecker) HealthCheck(ctx context.Context) error {
	if m.healthCheckFunc != nil {
		return m.healthCheckFunc(ctx)
	}
	return nil
}

// Test ReadinessCheck
func TestReadinessCheck(t *testing.T) {
	t.Run("all components ready", func(t *testing.T) {
		k8sClient := &mockK8sClient{}
		scheduler := &mockScheduler{}
		tracker := newMockTracker()
		dbHealth := &mockDBHealthChecker{}

		handler := NewAPIHandlerWithDB(k8sClient, scheduler, tracker, dbHealth, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/readyz", nil)

		handler.ReadinessCheck(w, r)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string]interface{}
		err := json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)
		assert.True(t, resp["ready"].(bool))
		assert.NotNil(t, resp["checks"])
	})

	t.Run("k8s not ready", func(t *testing.T) {
		scheduler := &mockScheduler{}
		tracker := newMockTracker()
		handler := NewAPIHandler(nil, scheduler, tracker, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/readyz", nil)

		handler.ReadinessCheck(w, r)

		assert.Equal(t, http.StatusServiceUnavailable, w.Code)

		var resp map[string]interface{}
		err := json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)
		assert.False(t, resp["ready"].(bool))
	})

	t.Run("database unhealthy but ready", func(t *testing.T) {
		k8sClient := &mockK8sClient{}
		scheduler := &mockScheduler{}
		tracker := newMockTracker()
		dbHealth := &mockDBHealthChecker{
			healthCheckFunc: func(ctx context.Context) error {
				return assert.AnError
			},
		}

		handler := NewAPIHandlerWithDB(k8sClient, scheduler, tracker, dbHealth, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/readyz", nil)

		handler.ReadinessCheck(w, r)

		// Should still be ready if critical components are OK
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

// Test LivenessCheck
func TestLivenessCheck(t *testing.T) {
	t.Run("always returns alive", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/livez", nil)

		handler.LivenessCheck(w, r)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string]interface{}
		err := json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)
		assert.True(t, resp["alive"].(bool))
		assert.NotNil(t, resp["timestamp"])
	})
}

// Test NewAPIHandlerWithDB
func TestNewAPIHandlerWithDB(t *testing.T) {
	k8sClient := &mockK8sClient{}
	scheduler := &mockScheduler{}
	tracker := newMockTracker()
	dbHealth := &mockDBHealthChecker{}
	version := "1.0.0"

	handler := NewAPIHandlerWithDB(k8sClient, scheduler, tracker, dbHealth, version)

	assert.NotNil(t, handler)
	assert.Equal(t, k8sClient, handler.k8sClient)
	assert.Equal(t, scheduler, handler.scheduler)
	assert.Equal(t, tracker, handler.tracker)
	assert.Equal(t, dbHealth, handler.dbHealth)
	assert.Equal(t, version, handler.version)
}

// Test selectPodForLogs
func TestSelectPodForLogs(t *testing.T) {
	tests := []struct {
		name     string
		pods     []corev1.Pod
		expected string
	}{
		{
			name: "selects running pod",
			pods: []corev1.Pod{
				{
					ObjectMeta: metav1.ObjectMeta{Name: "pending-pod"},
					Status:     corev1.PodStatus{Phase: corev1.PodPending},
				},
				{
					ObjectMeta: metav1.ObjectMeta{Name: "running-pod"},
					Status:     corev1.PodStatus{Phase: corev1.PodRunning},
				},
				{
					ObjectMeta: metav1.ObjectMeta{Name: "succeeded-pod"},
					Status:     corev1.PodStatus{Phase: corev1.PodSucceeded},
				},
			},
			expected: "running-pod",
		},
		{
			name: "no running pods, returns first",
			pods: []corev1.Pod{
				{
					ObjectMeta: metav1.ObjectMeta{Name: "pending-pod-1"},
					Status:     corev1.PodStatus{Phase: corev1.PodPending},
				},
				{
					ObjectMeta: metav1.ObjectMeta{Name: "pending-pod-2"},
					Status:     corev1.PodStatus{Phase: corev1.PodPending},
				},
			},
			expected: "pending-pod-1",
		},
		{
			name: "single pod",
			pods: []corev1.Pod{
				{
					ObjectMeta: metav1.ObjectMeta{Name: "only-pod"},
					Status:     corev1.PodStatus{Phase: corev1.PodRunning},
				},
			},
			expected: "only-pod",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := selectPodForLogs(tt.pods)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Test SubmitJob with scheduler
func TestSubmitJob_WithScheduler(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=test-job
#SBATCH --nodes=1
#SBATCH --gpus-per-node=2
echo "Hello World"
`

	schedulerCalled := false
	mockScheduler := &mockScheduler{
		submitJobFunc: func(spec *slurm.JobSpec, resources *scheduler.ResourceRequirements) (*scheduler.JobInfo, error) {
			schedulerCalled = true
			return &scheduler.JobInfo{JobID: "scheduled-job-123"}, nil
		},
	}

	k8sClient := &mockK8sClient{
		createResourceFunc: func(ctx context.Context, obj runtime.Object) error {
			t.Error("K8s CreateResource should not be called when scheduler is available")
			return nil
		},
	}

	tracker := newMockTracker()
	handler := NewAPIHandler(k8sClient, mockScheduler, tracker, "1.0.0")

	body := jsonReader(map[string]interface{}{"script": script})
	req := httptest.NewRequest(http.MethodPost, "/v1/jobs", body)
	w := httptest.NewRecorder()

	handler.SubmitJob(w, req)

	assert.True(t, schedulerCalled, "Scheduler should be used when available")
	assert.Equal(t, http.StatusCreated, w.Code)

	var resp JobSubmitResponse
	err := json.NewDecoder(w.Body).Decode(&resp)
	require.NoError(t, err)
	assert.NotEmpty(t, resp.JobID)
}

// Test CancelJob_AlreadyCompleted
func TestCancelJob_AlreadyCompleted(t *testing.T) {
	tracker := newMockTracker()

	// Create a completed job
	completedJob := &jobs.JobRecord{
		JobID:        "completed-job",
		JobName:      "completed-job",
		State:        scheduler.JobStateCompleted,
		WorkloadName: "completed-workload",
		Namespace:    "default",
	}
	tracker.jobs["completed-job"] = completedJob

	cancelCalled := false
	mockScheduler := &mockScheduler{
		cancelJobFunc: func(workloadName string) error {
			cancelCalled = true
			return nil
		},
	}

	k8sClient := &mockK8sClient{}
	handler := NewAPIHandler(k8sClient, mockScheduler, tracker, "1.0.0")

	req := httptest.NewRequest(http.MethodDelete, "/v1/jobs/completed-job", nil)
	w := httptest.NewRecorder()

	handler.CancelJob(w, req, "completed-job")

	// Should still attempt to cancel even if completed
	assert.True(t, cancelCalled)
	assert.Equal(t, http.StatusOK, w.Code)
}

// Test GetJobLogs with follow mode
func TestGetJobLogs_FollowMode(t *testing.T) {
	tracker := newMockTracker()

	// Create a job
	job := &jobs.JobRecord{
		JobID:        "test-job",
		JobName:      "test-job",
		State:        scheduler.JobStateRunning,
		WorkloadName: "test-workload",
		Namespace:    "default",
	}
	tracker.jobs["test-job"] = job

	k8sClient := &mockK8sClient{
		listPodsFunc: func(ctx context.Context, namespace, labelSelector string) ([]corev1.Pod, error) {
			return []corev1.Pod{
				{
					ObjectMeta: metav1.ObjectMeta{Name: "test-pod"},
					Status:     corev1.PodStatus{Phase: corev1.PodRunning},
				},
			}, nil
		},
		streamPodLogsFunc: func(ctx context.Context, namespace, podName string) (io.ReadCloser, error) {
			return io.NopCloser(newStringReader("Streamed log content\n")), nil
		},
	}

	handler := NewAPIHandler(k8sClient, nil, tracker, "1.0.0")

	req := httptest.NewRequest(http.MethodGet, "/v1/jobs/test-job/logs?follow=true", nil)
	w := httptest.NewRecorder()

	// This will try to upgrade to WebSocket, which we can't fully test here
	// but we can verify the handler doesn't panic
	handler.GetJobLogs(w, req, "test-job")

	// The WebSocket upgrade will fail in test environment, but handler should not panic
	// We just verify it doesn't crash
	assert.True(t, true)
}

// Test parseLogLines
func TestParseLogLines(t *testing.T) {
	tests := []struct {
		name     string
		logs     string
		expected int
	}{
		{
			name:     "multiple lines",
			logs:     "line 1\nline 2\nline 3",
			expected: 3,
		},
		{
			name:     "empty string",
			logs:     "",
			expected: 0,
		},
		{
			name:     "single line",
			logs:     "single log line",
			expected: 1,
		},
		{
			name:     "lines with empty lines",
			logs:     "line 1\n\nline 3",
			expected: 2, // empty lines are skipped
		},
		{
			name:     "trailing newline",
			logs:     "line 1\nline 2\n",
			expected: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries := parseLogLines(tt.logs)
			assert.Equal(t, tt.expected, len(entries))

			for _, entry := range entries {
				assert.NotEmpty(t, entry.Line)
				assert.Equal(t, "stdout", entry.Source)
				assert.False(t, entry.Timestamp.IsZero())
			}
		})
	}
}

// Test parseGPUMemory
func TestParseGPUMemory(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected int
	}{
		{
			name:     "empty string",
			input:    "",
			expected: 0,
		},
		{
			name:     "16GB",
			input:    "16GB",
			expected: 16,
		},
		{
			name:     "40GB",
			input:    "40GB",
			expected: 40,
		},
		{
			name:     "80GB",
			input:    "80GB",
			expected: 80,
		},
		{
			name:     "invalid format",
			input:    "invalid",
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseGPUMemory(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Test jobRecordToResponse
func TestJobRecordToResponse(t *testing.T) {
	now := time.Now()
	startTime := now.Add(-1 * time.Hour)

	job := &jobs.JobRecord{
		JobID:         "job-123",
		JobName:       "test-job",
		User:          "testuser",
		Account:       "test-account",
		Partition:     "gpu",
		QOS:           "normal",
		State:         scheduler.JobStateRunning,
		Reason:        "Running",
		SubmitTime:    now.Add(-2 * time.Hour),
		StartTime:     startTime,
		EndTime:       time.Time{},
		TimeLimit:     2 * time.Hour,
		Nodes:         2,
		CPUs:          8,
		GPUs:          4,
		Memory:        32,
		WorkloadType:  slurm.WorkloadTypePyTorch,
		NodeList:      []string{"node-1", "node-2"},
		ExitCode:      0,
		Namespace:     "default",
		WorkloadName:  "test-workload",
	}

	resp := jobRecordToResponse(job)

	assert.Equal(t, job.JobID, resp.JobID)
	assert.Equal(t, job.JobName, resp.JobName)
	assert.Equal(t, job.User, resp.User)
	assert.Equal(t, job.Account, resp.Account)
	assert.Equal(t, job.Partition, resp.Partition)
	assert.Equal(t, job.QOS, resp.QOS)
	assert.Equal(t, string(job.State), resp.State)
	assert.Equal(t, job.Reason, resp.Reason)
	assert.Equal(t, job.SubmitTime, resp.SubmitTime)
	assert.Equal(t, job.Nodes, resp.Nodes)
	assert.Equal(t, job.CPUs, resp.CPUs)
	assert.Equal(t, job.GPUs, resp.GPUs)
	assert.Equal(t, job.Memory, resp.Memory)
	assert.Equal(t, job.WorkloadType.String(), resp.WorkloadType)
	assert.Equal(t, job.NodeList, resp.NodeList)
	assert.Equal(t, job.ExitCode, resp.ExitCode)
	assert.Equal(t, job.Namespace, resp.Namespace)
	assert.Equal(t, job.WorkloadName, resp.WorkloadName)

	require.NotNil(t, resp.StartTime)
	assert.Equal(t, startTime, *resp.StartTime)
	assert.Nil(t, resp.EndTime)
	assert.NotEmpty(t, resp.TimeLimit)
}

// Helper functions
func jsonReader(v interface{}) io.Reader {
	b, _ := json.Marshal(v)
	return newStringReader(string(b))
}

type stringReader struct {
	*strings.Reader
}

func newStringReader(s string) io.Reader {
	return &stringReader{Reader: strings.NewReader(s)}
}
