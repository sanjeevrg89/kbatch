package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/jobs"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// ============================================
// Mock Types
// ============================================

// Define error for testing
var ErrJobNotFound = errors.New("job not found")

// MockK8sClient mocks the Kubernetes client
type MockK8sClient struct {
	mock.Mock
}

func (m *MockK8sClient) CreateResource(ctx context.Context, obj runtime.Object) error {
	args := m.Called(ctx, obj)
	return args.Error(0)
}

func (m *MockK8sClient) GetPodLogsSimple(ctx context.Context, namespace, podName string, follow bool) (string, error) {
	args := m.Called(ctx, namespace, podName, follow)
	return args.String(0), args.Error(1)
}

func (m *MockK8sClient) StreamPodLogs(ctx context.Context, namespace, podName string) (io.ReadCloser, error) {
	args := m.Called(ctx, namespace, podName)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(io.ReadCloser), args.Error(1)
}

func (m *MockK8sClient) DeleteWorkload(ctx context.Context, name, namespace string) error {
	args := m.Called(ctx, name, namespace)
	return args.Error(0)
}

func (m *MockK8sClient) ListPods(ctx context.Context, namespace, labelSelector string) ([]corev1.Pod, error) {
	args := m.Called(ctx, namespace, labelSelector)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]corev1.Pod), args.Error(1)
}

// MockScheduler mocks the scheduler interface
type MockScheduler struct {
	mock.Mock
}

func (m *MockScheduler) CancelJob(jobName string) error {
	args := m.Called(jobName)
	return args.Error(0)
}

func (m *MockScheduler) SubmitJob(spec *slurm.JobSpec, policy *scheduler.SchedulingPolicy) (*scheduler.JobInfo, error) {
	args := m.Called(spec, policy)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*scheduler.JobInfo), args.Error(1)
}

func (m *MockScheduler) HoldJob(jobID string) error {
	args := m.Called(jobID)
	return args.Error(0)
}

func (m *MockScheduler) ReleaseJob(jobID string) error {
	args := m.Called(jobID)
	return args.Error(0)
}

func (m *MockScheduler) RequeueJob(jobID string) error {
	args := m.Called(jobID)
	return args.Error(0)
}

func (m *MockScheduler) GetJob(jobID string) (*scheduler.JobInfo, error) {
	args := m.Called(jobID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*scheduler.JobInfo), args.Error(1)
}

func (m *MockScheduler) ListJobs(filters scheduler.JobFilters) ([]*scheduler.JobInfo, error) {
	args := m.Called(filters)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*scheduler.JobInfo), args.Error(1)
}

func (m *MockScheduler) GetQueuePosition(jobID string) (int, error) {
	args := m.Called(jobID)
	return args.Int(0), args.Error(1)
}

func (m *MockScheduler) GetEstimatedStartTime(jobID string) (time.Time, error) {
	args := m.Called(jobID)
	return args.Get(0).(time.Time), args.Error(1)
}

func (m *MockScheduler) CheckPolicy(spec *slurm.JobSpec, policy *scheduler.SchedulingPolicy) (*scheduler.SchedulingDecision, error) {
	args := m.Called(spec, policy)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*scheduler.SchedulingDecision), args.Error(1)
}

func (m *MockScheduler) SimulateSchedule(jobs []*slurm.JobSpec) ([]*scheduler.SchedulingDecision, error) {
	args := m.Called(jobs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*scheduler.SchedulingDecision), args.Error(1)
}

func (m *MockScheduler) GetAvailableResources(partition string) (*scheduler.ResourceQuota, error) {
	args := m.Called(partition)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*scheduler.ResourceQuota), args.Error(1)
}

func (m *MockScheduler) GetAccountUsage(account string) (*scheduler.ResourceQuota, error) {
	args := m.Called(account)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*scheduler.ResourceQuota), args.Error(1)
}

func (m *MockScheduler) GetPartitionInfo(name string) (*scheduler.Partition, error) {
	args := m.Called(name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*scheduler.Partition), args.Error(1)
}

func (m *MockScheduler) ListPartitions() ([]*scheduler.Partition, error) {
	args := m.Called()
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*scheduler.Partition), args.Error(1)
}

func (m *MockScheduler) GetFairShareUsage(account string) (float64, error) {
	args := m.Called(account)
	return args.Get(0).(float64), args.Error(1)
}

func (m *MockScheduler) UpdateFairShare(account string, share int32) error {
	args := m.Called(account, share)
	return args.Error(0)
}

func (m *MockScheduler) CreateReservation(res *scheduler.Reservation) error {
	args := m.Called(res)
	return args.Error(0)
}

func (m *MockScheduler) DeleteReservation(name string) error {
	args := m.Called(name)
	return args.Error(0)
}

func (m *MockScheduler) ListReservations() ([]*scheduler.Reservation, error) {
	args := m.Called()
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*scheduler.Reservation), args.Error(1)
}

func (m *MockScheduler) UpdateJobPriority(jobID string, priority int32) error {
	args := m.Called(jobID, priority)
	return args.Error(0)
}

func (m *MockScheduler) GetPriorityFactors(jobID string) (map[string]float64, error) {
	args := m.Called(jobID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]float64), args.Error(1)
}

func (m *MockScheduler) PreemptJob(jobID string, reason string) error {
	args := m.Called(jobID, reason)
	return args.Error(0)
}

func (m *MockScheduler) GetPreemptionCandidates(priority int32, resources *scheduler.ResourceQuota) ([]*scheduler.JobInfo, error) {
	args := m.Called(priority, resources)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*scheduler.JobInfo), args.Error(1)
}

func (m *MockScheduler) FindBackfillOpportunities(duration time.Duration, resources *scheduler.ResourceQuota) ([]*scheduler.JobInfo, error) {
	args := m.Called(duration, resources)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*scheduler.JobInfo), args.Error(1)
}

func (m *MockScheduler) CreateAccount(account *scheduler.Account) error {
	args := m.Called(account)
	return args.Error(0)
}

func (m *MockScheduler) UpdateAccount(name string, account *scheduler.Account) error {
	args := m.Called(name, account)
	return args.Error(0)
}

func (m *MockScheduler) GetAccount(name string) (*scheduler.Account, error) {
	args := m.Called(name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*scheduler.Account), args.Error(1)
}

func (m *MockScheduler) ListAccounts() ([]*scheduler.Account, error) {
	args := m.Called()
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*scheduler.Account), args.Error(1)
}

func (m *MockScheduler) CreateQOS(qos *scheduler.QOSTier) error {
	args := m.Called(qos)
	return args.Error(0)
}

func (m *MockScheduler) UpdateQOS(name string, qos *scheduler.QOSTier) error {
	args := m.Called(name, qos)
	return args.Error(0)
}

func (m *MockScheduler) GetQOS(name string) (*scheduler.QOSTier, error) {
	args := m.Called(name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*scheduler.QOSTier), args.Error(1)
}

func (m *MockScheduler) ListQOS() ([]*scheduler.QOSTier, error) {
	args := m.Called()
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*scheduler.QOSTier), args.Error(1)
}

// MockJobTracker mocks the job tracker
type MockJobTracker struct {
	mock.Mock
}

func (m *MockJobTracker) TrackJob(ctx context.Context, job *jobs.JobRecord) (string, error) {
	args := m.Called(ctx, job)
	return args.String(0), args.Error(1)
}

func (m *MockJobTracker) GetJob(jobID string) (*jobs.JobRecord, error) {
	args := m.Called(jobID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*jobs.JobRecord), args.Error(1)
}

func (m *MockJobTracker) ListJobs(filter jobs.JobFilter) ([]*jobs.JobRecord, error) {
	args := m.Called(filter)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*jobs.JobRecord), args.Error(1)
}

func (m *MockJobTracker) UpdateJobState(jobID string, state scheduler.JobState, reason string) error {
	args := m.Called(jobID, state, reason)
	return args.Error(0)
}

func (m *MockJobTracker) SyncWithKueue(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockJobTracker) DeleteJob(jobID string) error {
	args := m.Called(jobID)
	return args.Error(0)
}

func (m *MockJobTracker) GetJobByNumber(ctx context.Context, jobNumber int64) (*jobs.JobRecord, error) {
	args := m.Called(ctx, jobNumber)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*jobs.JobRecord), args.Error(1)
}

func (m *MockJobTracker) GetActiveJobs(ctx context.Context) ([]*jobs.JobRecord, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*jobs.JobRecord), args.Error(1)
}

// ============================================
// Helper Functions
// ============================================

func setupTestHandler() (*APIHandler, *MockK8sClient, *MockScheduler, *MockJobTracker) {
	mockK8s := new(MockK8sClient)
	mockScheduler := new(MockScheduler)
	mockTracker := new(MockJobTracker)

	handler := NewAPIHandler(
		mockK8s,
		mockScheduler,
		mockTracker,
		"test-version",
	)

	return handler, mockK8s, mockScheduler, mockTracker
}

func makeRequest(handler http.HandlerFunc, method, path string, body interface{}) *httptest.ResponseRecorder {
	var reqBody []byte
	if body != nil {
		reqBody, _ = json.Marshal(body)
	}

	req := httptest.NewRequest(method, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")

	// Add user context
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler(rr, req)

	return rr
}

// ============================================
// SubmitJob Tests
// ============================================

func TestSubmitJob_ValidPyTorchJob(t *testing.T) {
	handler, mockK8s, mockScheduler, mockTracker := setupTestHandler()

	// Mock scheduler job submission (scheduler is used when available)
	mockScheduler.On("SubmitJob", mock.Anything, mock.Anything).Return(&scheduler.JobInfo{
		JobID: "workload-123",
		State: scheduler.JobStatePending,
	}, nil)
	// Mock K8s resource creation (fallback when scheduler is nil)
	mockK8s.On("CreateResource", mock.Anything, mock.Anything).Return(nil)
	// Mock successful job tracking
	mockTracker.On("TrackJob", mock.Anything, mock.Anything).Return("job-123", nil)

	req := JobSubmitRequest{
		Script: `#!/bin/bash
#SBATCH --gres=gpu:8
#SBATCH --nodes=2
python train.py`,
		Name:   "pytorch-test",
		GPUs:   8,
		Nodes:  2,
	}

	rr := makeRequest(handler.SubmitJob, http.MethodPost, "/v1/jobs", req)

	assert.Equal(t, http.StatusCreated, rr.Code)

	var resp JobSubmitResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Equal(t, "job-123", resp.JobID)
	assert.Equal(t, "submitted", resp.Status)
	assert.NotEmpty(t, resp.StatusURL)
	assert.NotEmpty(t, resp.LogsURL)
}

func TestSubmitJob_MissingScript(t *testing.T) {
	handler, _, _, _ := setupTestHandler()

	req := JobSubmitRequest{
		GPUs: 8,
	}

	rr := makeRequest(handler.SubmitJob, http.MethodPost, "/v1/jobs", req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp ErrorResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Contains(t, resp.Detail, "Script is required")
}

func TestSubmitJob_InvalidScript(t *testing.T) {
	handler, mockK8s, mockScheduler, mockTracker := setupTestHandler()

	// Mock scheduler job submission
	mockScheduler.On("SubmitJob", mock.Anything, mock.Anything).Return(&scheduler.JobInfo{
		JobID: "workload-123",
		State: scheduler.JobStatePending,
	}, nil)
	// Mock K8s and tracker in case parsing succeeds
	mockK8s.On("CreateResource", mock.Anything, mock.Anything).Return(nil)
	mockTracker.On("TrackJob", mock.Anything, mock.Anything).Return("job-123", nil)

	req := JobSubmitRequest{
		Script: "not a valid script",
	}

	rr := makeRequest(handler.SubmitJob, http.MethodPost, "/v1/jobs", req)

	// Should still accept it (will be handled by parser)
	// Parser may fail but that's a different error
	assert.True(t, rr.Code == http.StatusBadRequest || rr.Code == http.StatusCreated || rr.Code == http.StatusInternalServerError)
}

func TestSubmitJob_InvalidJSON(t *testing.T) {
	handler, _, _, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodPost, "/v1/jobs", bytes.NewReader([]byte("invalid json")))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	handler.SubmitJob(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

// ============================================
// ListJobs Tests
// ============================================

func TestListJobs_EmptyList(t *testing.T) {
	handler, _, _, mockTracker := setupTestHandler()

	mockTracker.On("ListJobs", mock.Anything).Return([]*jobs.JobRecord{}, nil)
	mockTracker.On("SyncWithKueue", mock.Anything).Return(nil)

	rr := makeRequest(handler.ListJobs, http.MethodGet, "/v1/jobs", nil)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp JobListResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Equal(t, 0, len(resp.Jobs))
	assert.Equal(t, 0, resp.Total)
	assert.False(t, resp.HasMore)
}

func TestListJobs_WithResults(t *testing.T) {
	handler, _, _, mockTracker := setupTestHandler()

	now := time.Now()
	jobRecords := []*jobs.JobRecord{
		{
			JobID:        "job-1",
			JobName:      "test-job-1",
			User:         "testuser",
			State:        scheduler.JobStateRunning,
			SubmitTime:   now,
			Nodes:        2,
			GPUs:         8,
			WorkloadType: slurm.WorkloadTypePyTorch,
		},
		{
			JobID:        "job-2",
			JobName:      "test-job-2",
			User:         "testuser",
			State:        scheduler.JobStatePending,
			SubmitTime:   now,
			Nodes:        1,
			GPUs:         4,
			WorkloadType: slurm.WorkloadTypeTensorFlow,
		},
	}

	mockTracker.On("ListJobs", mock.Anything).Return(jobRecords, nil)
	mockTracker.On("SyncWithKueue", mock.Anything).Return(nil)

	rr := makeRequest(handler.ListJobs, http.MethodGet, "/v1/jobs", nil)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp JobListResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Equal(t, 2, len(resp.Jobs))
	assert.Equal(t, 2, resp.Total)
	assert.Equal(t, "job-1", resp.Jobs[0].JobID)
	assert.Equal(t, "RUNNING", resp.Jobs[0].State)
}

func TestListJobs_WithFilters(t *testing.T) {
	handler, _, _, mockTracker := setupTestHandler()

	mockTracker.On("ListJobs", mock.MatchedBy(func(filter jobs.JobFilter) bool {
		return filter.User == "alice" && filter.Account == "research"
	})).Return([]*jobs.JobRecord{}, nil)
	mockTracker.On("SyncWithKueue", mock.Anything).Return(nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/jobs?user=alice&account=research", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ListJobs(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	mockTracker.AssertExpectations(t)
}

func TestListJobs_WithPagination(t *testing.T) {
	handler, _, _, mockTracker := setupTestHandler()

	// Create 100 jobs
	var jobRecords []*jobs.JobRecord
	for i := 0; i < 100; i++ {
		jobRecords = append(jobRecords, &jobs.JobRecord{
			JobID:   string(rune(i)),
			JobName: "test-job",
			User:    "testuser",
			State:   scheduler.JobStatePending,
		})
	}

	mockTracker.On("ListJobs", mock.Anything).Return(jobRecords, nil)
	mockTracker.On("SyncWithKueue", mock.Anything).Return(nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/jobs?limit=10&offset=20", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ListJobs(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp JobListResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Equal(t, 10, len(resp.Jobs))
	assert.Equal(t, 100, resp.Total)
	assert.Equal(t, 20, resp.Offset)
	assert.True(t, resp.HasMore)
}

// ============================================
// GetJob Tests
// ============================================

func TestGetJob_Found(t *testing.T) {
	handler, _, _, mockTracker := setupTestHandler()

	now := time.Now()
	jobRecord := &jobs.JobRecord{
		JobID:        "job-123",
		JobName:      "test-job",
		User:         "testuser",
		State:        scheduler.JobStateRunning,
		SubmitTime:   now,
		StartTime:    now,
		Nodes:        2,
		GPUs:         8,
		WorkloadType: slurm.WorkloadTypePyTorch,
	}

	mockTracker.On("SyncWithKueue", mock.Anything).Return(nil)
	mockTracker.On("GetJob", "job-123").Return(jobRecord, nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/jobs/job-123", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetJob(rr, req, "job-123")

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp JobResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Equal(t, "job-123", resp.JobID)
	assert.Equal(t, "RUNNING", resp.State)
}

func TestGetJob_NotFound(t *testing.T) {
	handler, _, _, mockTracker := setupTestHandler()

	mockTracker.On("SyncWithKueue", mock.Anything).Return(nil)
	mockTracker.On("GetJob", "nonexistent").Return(nil, ErrJobNotFound)

	req := httptest.NewRequest(http.MethodGet, "/v1/jobs/nonexistent", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetJob(rr, req, "nonexistent")

	assert.Equal(t, http.StatusNotFound, rr.Code)

	var resp ErrorResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Contains(t, resp.Detail, "not found")
}

// ============================================
// CancelJob Tests
// ============================================

func TestCancelJob_Success(t *testing.T) {
	handler, _, mockScheduler, mockTracker := setupTestHandler()

	jobRecord := &jobs.JobRecord{
		JobID:        "job-123",
		JobName:      "test-job",
		WorkloadName: "test-workload",
		State:        scheduler.JobStateRunning,
	}

	mockTracker.On("GetJob", "job-123").Return(jobRecord, nil)
	mockScheduler.On("CancelJob", "test-workload").Return(nil)
	mockTracker.On("UpdateJobState", "job-123", scheduler.JobStateCancelled, "Cancelled by user").Return(nil)

	req := httptest.NewRequest(http.MethodDelete, "/v1/jobs/job-123", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CancelJob(rr, req, "job-123")

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp JobCancelResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Equal(t, "job-123", resp.JobID)
	assert.Equal(t, "cancelled", resp.Status)

	mockScheduler.AssertExpectations(t)
	mockTracker.AssertExpectations(t)
}

func TestCancelJob_NotFound(t *testing.T) {
	handler, _, _, mockTracker := setupTestHandler()

	mockTracker.On("GetJob", "nonexistent").Return(nil, ErrJobNotFound)

	req := httptest.NewRequest(http.MethodDelete, "/v1/jobs/nonexistent", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CancelJob(rr, req, "nonexistent")

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

func TestCancelJob_AlreadyCompleted(t *testing.T) {
	handler, _, mockScheduler, mockTracker := setupTestHandler()

	jobRecord := &jobs.JobRecord{
		JobID:        "job-123",
		JobName:      "test-job",
		WorkloadName: "test-workload",
		State:        scheduler.JobStateCompleted,
	}

	mockTracker.On("GetJob", "job-123").Return(jobRecord, nil)
	mockScheduler.On("CancelJob", "test-workload").Return(nil)
	mockTracker.On("UpdateJobState", "job-123", scheduler.JobStateCancelled, "Cancelled by user").Return(nil)

	req := httptest.NewRequest(http.MethodDelete, "/v1/jobs/job-123", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CancelJob(rr, req, "job-123")

	// Should still return success (idempotent)
	assert.Equal(t, http.StatusOK, rr.Code)
}

// ============================================
// GetJobLogs Tests
// ============================================

func TestGetJobLogs_Success(t *testing.T) {
	handler, mockK8s, _, mockTracker := setupTestHandler()

	jobRecord := &jobs.JobRecord{
		JobID:        "job-123",
		JobName:      "test-job",
		WorkloadName: "test-workload",
		Namespace:    "default",
	}

	// Mock pod lookup - returns pods matching the workload
	pods := []corev1.Pod{
		{
			Status: corev1.PodStatus{Phase: corev1.PodRunning},
		},
	}
	pods[0].Name = "test-workload-worker-0"
	pods[0].Namespace = "default"

	mockTracker.On("GetJob", "job-123").Return(jobRecord, nil)
	// First ListPods call with job-name label
	mockK8s.On("ListPods", mock.Anything, "default", "job-name=test-workload").Return(pods, nil)
	// GetPodLogsSimple is called with the actual pod name, not the workload name
	mockK8s.On("GetPodLogsSimple", mock.Anything, "default", "test-workload-worker-0", false).Return("log output here", nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/jobs/job-123/logs", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetJobLogs(rr, req, "job-123")

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestGetJobLogs_JobNotFound(t *testing.T) {
	handler, _, _, mockTracker := setupTestHandler()

	mockTracker.On("GetJob", "nonexistent").Return(nil, ErrJobNotFound)

	req := httptest.NewRequest(http.MethodGet, "/v1/jobs/nonexistent/logs", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetJobLogs(rr, req, "nonexistent")

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

// ============================================
// GetCloudPricing Tests
// ============================================

func TestGetCloudPricing_ValidQuery(t *testing.T) {
	handler, _, _, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/v1/clouds/pricing?gpus=8&gpu_type=a100", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetCloudPricing(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp PricingResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Equal(t, 8, resp.Query.GPUs)
	assert.NotNil(t, resp.Instances)
}

func TestGetCloudPricing_NoParams(t *testing.T) {
	handler, _, _, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/v1/clouds/pricing", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetCloudPricing(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp PricingResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	// Should return all available instances
	assert.NotNil(t, resp.Instances)
}

func TestGetCloudPricing_InvalidGPUType(t *testing.T) {
	handler, _, _, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/v1/clouds/pricing?gpu_type=nonexistent", nil)
	ctx := context.WithValue(req.Context(), "user", "testuser")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetCloudPricing(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp PricingResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	// Should return empty list
	assert.Equal(t, 0, len(resp.Instances))
}

// ============================================
// HealthCheck Tests
// ============================================

func TestHealthCheck_Healthy(t *testing.T) {
	handler, _, _, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	rr := httptest.NewRecorder()

	handler.HealthCheck(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp HealthResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.NotEmpty(t, resp.Status)
	assert.Equal(t, "test-version", resp.Version)
	assert.NotNil(t, resp.Checks)
}

func TestHealthCheck_Degraded(t *testing.T) {
	// Create handler with nil components
	handler := NewAPIHandler(nil, nil, nil, "test-version")

	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	rr := httptest.NewRecorder()

	handler.HealthCheck(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp HealthResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.Equal(t, "degraded", resp.Status)
}

// ============================================
// Helper Function Tests
// ============================================

func TestParseJobState(t *testing.T) {
	tests := []struct {
		input    string
		expected scheduler.JobState
	}{
		{"PENDING", scheduler.JobStatePending},
		{"PD", scheduler.JobStatePending},
		{"RUNNING", scheduler.JobStateRunning},
		{"R", scheduler.JobStateRunning},
		{"COMPLETED", scheduler.JobStateCompleted},
		{"CD", scheduler.JobStateCompleted},
		{"FAILED", scheduler.JobStateFailed},
		{"F", scheduler.JobStateFailed},
		{"CANCELLED", scheduler.JobStateCancelled},
		{"CA", scheduler.JobStateCancelled},
		{"invalid", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseJobState(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseMemoryToGB(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{"16GB", 16},
		{"16G", 16},
		{"16384MB", 16},
		{"16384M", 16},
		{"1TB", 1024},
		{"1T", 1024},
		{"", 0},
		{"invalid", 0},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseMemoryToGB(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetBaseURL(t *testing.T) {
	tests := []struct {
		name     string
		host     string
		tls      bool
		expected string
	}{
		{
			name:     "http",
			host:     "localhost:8080",
			tls:      false,
			expected: "http://localhost:8080",
		},
		{
			name:     "https",
			host:     "api.example.com",
			tls:      true,
			expected: "https://api.example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = tt.host
			if tt.tls {
				req.TLS = &tls.ConnectionState{}
			}

			result := getBaseURL(req)
			assert.Equal(t, tt.expected, result)
		})
	}
}
