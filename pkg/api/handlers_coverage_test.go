package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/jobs"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Test NewAPIHandlerWithDB
func TestNewAPIHandlerWithDB_Coverage(t *testing.T) {
	t.Run("creates handler with DB health checker", func(t *testing.T) {
		handler := NewAPIHandlerWithDB(nil, nil, nil, nil, "1.0.0")

		assert.NotNil(t, handler)
		assert.Equal(t, "1.0.0", handler.version)
		assert.Nil(t, handler.k8sClient)
		assert.Nil(t, handler.scheduler)
		assert.Nil(t, handler.tracker)
		assert.Nil(t, handler.dbHealth)
	})
}

// Test HealthCheck edge cases
func TestHealthCheck_EdgeCases_Coverage(t *testing.T) {
	t.Run("health check with degraded components", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/health", nil)

		handler.HealthCheck(w, r)

		// Should return 200 with degraded status
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), "degraded")
	})
}

// Test JobRecordToResponse basic test
func TestJobRecordToResponse_Basic(t *testing.T) {
	job := &jobs.JobRecord{
		JobID:         "job-123",
		JobName:       "test-job",
		State:         scheduler.JobStatePending,
		SubmitTime:    time.Now(),
		WorkloadType:  slurm.WorkloadTypePyTorch,
		Namespace:     "default",
		WorkloadName:  "test-workload",
	}

	resp := jobRecordToResponse(job)

	assert.Equal(t, "job-123", resp.JobID)
	assert.Equal(t, "test-job", resp.JobName)
	assert.Equal(t, string(scheduler.JobStatePending), resp.State)
}

// Test SubmitJob validation edge cases
func TestSubmitJob_EdgeCases_Coverage(t *testing.T) {
	t.Run("submit with invalid JSON", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader("invalid json"))

		handler.SubmitJob(w, r)

		// Returns 503 since k8sClient check happens first
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Contains(t, w.Body.String(), "Kubernetes client is not configured")
	})

	t.Run("submit with empty script", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		body := strings.NewReader(`{"script":""}`)
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/jobs", body)

		handler.SubmitJob(w, r)

		// Returns 503 since k8sClient check happens first
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Contains(t, w.Body.String(), "Kubernetes client is not configured")
	})

	t.Run("submit without k8s client", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		body := strings.NewReader(`{"script":"echo test"}`)
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/jobs", body)

		handler.SubmitJob(w, r)

		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Contains(t, w.Body.String(), "Kubernetes client is not configured")
	})
}

// Test ListJobs edge cases
func TestListJobs_EdgeCases_Coverage(t *testing.T) {
	t.Run("list without tracker", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/jobs", nil)

		handler.ListJobs(w, r)

		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Contains(t, w.Body.String(), "Job tracker is not configured")
	})
}

// Test CancelJob edge cases
func TestCancelJob_EdgeCases_Coverage(t *testing.T) {
	t.Run("cancel without tracker", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodDelete, "/v1/jobs/test-job", nil)

		handler.CancelJob(w, r, "test-job")

		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Contains(t, w.Body.String(), "Job tracker is not configured")
	})
}

// Test GetJobLogs edge cases
func TestGetJobLogs_EdgeCases_Coverage(t *testing.T) {
	t.Run("logs without tracker", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/jobs/test-job/logs", nil)

		handler.GetJobLogs(w, r, "test-job")

		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Contains(t, w.Body.String(), "Job tracker is not configured")
	})
}

// Test GetJob edge cases
func TestGetJob_EdgeCases_Coverage(t *testing.T) {
	t.Run("get without tracker", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/jobs/test-job", nil)

		handler.GetJob(w, r, "test-job")

		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})
}

// Test selectPodForLogs additional cases
func TestSelectPodForLogs_AdditionalCases_Coverage(t *testing.T) {
	t.Run("selects from multiple running pods", func(t *testing.T) {
		pods := []corev1.Pod{
			{
				ObjectMeta: metav1.ObjectMeta{Name: "running-1"},
				Status:     corev1.PodStatus{Phase: corev1.PodRunning},
			},
			{
				ObjectMeta: metav1.ObjectMeta{Name: "running-2"},
				Status:     corev1.PodStatus{Phase: corev1.PodRunning},
			},
		}
		result := selectPodForLogs(pods)
		assert.Equal(t, "running-1", result)
	})

	t.Run("all pods are failed", func(t *testing.T) {
		pods := []corev1.Pod{
			{
				ObjectMeta: metav1.ObjectMeta{Name: "failed-1"},
				Status:     corev1.PodStatus{Phase: corev1.PodFailed},
			},
			{
				ObjectMeta: metav1.ObjectMeta{Name: "failed-2"},
				Status:     corev1.PodStatus{Phase: corev1.PodFailed},
			},
		}
		result := selectPodForLogs(pods)
		assert.Equal(t, "failed-1", result)
	})
}

// Mock tracker for tests
type mockTracker struct{}

func (m *mockTracker) TrackJob(ctx context.Context, job *jobs.JobRecord) (string, error) {
	return "test-job-id", nil
}

func (m *mockTracker) GetJob(jobID string) (*jobs.JobRecord, error) {
	return &jobs.JobRecord{
		JobID:        jobID,
		JobName:      "test-job",
		State:        scheduler.JobStatePending,
		WorkloadName: "test-workload",
		Namespace:    "default",
		WorkloadType:  slurm.WorkloadTypePyTorch,
	}, nil
}

func (m *mockTracker) GetJobByNumber(ctx context.Context, jobNumber int64) (*jobs.JobRecord, error) {
	return &jobs.JobRecord{
		JobID:        "test-job-id",
		JobName:      "test-job",
		State:        scheduler.JobStatePending,
		WorkloadName: "test-workload",
		Namespace:    "default",
		WorkloadType:  slurm.WorkloadTypePyTorch,
	}, nil
}

func (m *mockTracker) ListJobs(filter jobs.JobFilter) ([]*jobs.JobRecord, error) {
	return []*jobs.JobRecord{}, nil
}

func (m *mockTracker) UpdateJobState(jobID string, state scheduler.JobState, reason string) error {
	return nil
}

func (m *mockTracker) SyncWithKueue(ctx context.Context) error {
	return nil
}

func (m *mockTracker) DeleteJob(jobID string) error {
	return nil
}

func (m *mockTracker) GetActiveJobs(ctx context.Context) ([]*jobs.JobRecord, error) {
	return []*jobs.JobRecord{}, nil
}
