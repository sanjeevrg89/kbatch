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

	"github.com/lifeiscrazy/quantumhpc/pkg/agent"
	"github.com/lifeiscrazy/quantumhpc/pkg/jobs"
	"github.com/lifeiscrazy/quantumhpc/pkg/router"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test ReportMetrics missing cluster_id
func TestReportMetrics_MissingClusterID(t *testing.T) {
	t.Run("report metrics without cluster ID", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		report := agent.MetricsReport{
			// Missing ClusterID
			Timestamp: time.Now(),
		}

		body, err := json.Marshal(report)
		require.NoError(t, err)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/clusters/metrics", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")

		handler.ReportMetrics(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "cluster_id is required")
	})
}

// Test CORS isOriginAllowed with different cases
func TestIsOriginAllowed_AdditionalCases(t *testing.T) {
	t.Run("allowed origin with port", func(t *testing.T) {
		config := DefaultCORSConfig()
		config.AllowOrigins = []string{"http://localhost:3000"}

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
		r.Header.Set("Origin", "http://localhost:3000")

		middleware := CORSMiddleware(config)
		middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "http://localhost:3000", w.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("exact domain match with subdomain", func(t *testing.T) {
		config := DefaultCORSConfig()
		config.AllowOrigins = []string{"https://api.example.com"}

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
		r.Header.Set("Origin", "https://api.example.com")

		middleware := CORSMiddleware(config)
		middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "https://api.example.com", w.Header().Get("Access-Control-Allow-Origin"))
	})
}

// Test ReadinessCheck with different component states
func TestReadinessCheck_ComponentStates(t *testing.T) {
	t.Run("readiness with only k8s client", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/readyz", nil)

		handler.ReadinessCheck(w, r)

		// Should return 503 since we don't have all required components
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Contains(t, w.Body.String(), "not ready")
	})

	t.Run("readiness with tracker but no k8s or scheduler", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, &mockTracker{}, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/readyz", nil)

		handler.ReadinessCheck(w, r)

		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Contains(t, w.Body.String(), "job_tracker")
		assert.Contains(t, w.Body.String(), "ready")
	})
}

// Test HealthCheck additional cases
func TestHealthCheck_AdditionalStates(t *testing.T) {
	t.Run("health check with tracker but no other components", func(t *testing.T) {
		handler := NewAPIHandler(nil, nil, &mockTracker{}, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/health", nil)

		handler.HealthCheck(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), "degraded")
	})

	t.Run("health check with k8s client but no tracker", func(t *testing.T) {
		handler := NewAPIHandler(&mockK8sClient{}, nil, nil, "1.0.0")

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/health", nil)

		handler.HealthCheck(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), "degraded")
	})
}

// Test jobRecordToResponse additional cases
func TestJobRecordToResponse_AdditionalCases(t *testing.T) {
	t.Run("job with zero start time", func(t *testing.T) {
		job := &jobs.JobRecord{
			JobID:      "job-123",
			JobName:    "test-job",
			State:      scheduler.JobStatePending,
			StartTime:  time.Time{},
			SubmitTime: time.Now(),
		}

		resp := jobRecordToResponse(job)

		assert.Equal(t, "job-123", resp.JobID)
		assert.Equal(t, "", resp.ElapsedTime)
	})

	t.Run("running job with memory", func(t *testing.T) {
		job := &jobs.JobRecord{
			JobID:      "job-456",
			JobName:    "running-job",
			State:      scheduler.JobStateRunning,
			StartTime:  time.Now().Add(-1 * time.Hour),
			Memory:     32.5,
			WorkloadType: slurm.WorkloadTypeTensorFlow,
		}

		resp := jobRecordToResponse(job)

		assert.Equal(t, "job-456", resp.JobID)
		assert.Equal(t, "32.5GB", resp.Memory)
		assert.NotEmpty(t, resp.ElapsedTime)
	})
}

// Test IdempotencyManager edge cases
func TestIdempotencyManager_EdgeCases(t *testing.T) {
	t.Run("store cleanup removes expired entries", func(t *testing.T) {
		store := NewInMemoryIdempotencyStore()

		// Create a key with a short TTL
		record := &IdempotencyRecord{
			Key:               "test-key-expired",
			RequestFingerprint: "test-fingerprint",
			Status:            IdempotencyStatusPending,
			CreatedAt:         time.Now(),
			ExpiresAt:         time.Now().Add(10 * time.Millisecond),
		}

		err := store.Create(context.Background(), record)
		require.NoError(t, err)

		// Wait for expiration
		time.Sleep(20 * time.Millisecond)

		// Run cleanup
		store.Cleanup(context.Background())

		// Check that the expired key is gone
		_, err = store.Get(context.Background(), "test-key-expired")
		assert.Error(t, err)
	})
}

// Mock K8sClient for tests
type mockK8sClient struct{}

func (m *mockK8sClient) CreateResource(ctx context.Context, resource interface{}) error {
	return nil
}

func (m *mockK8sClient) GetResource(ctx context.Context, namespace, name string, resource interface{}) error {
	return nil
}

func (m *mockK8sClient) DeleteResource(ctx context.Context, namespace, name string, resource interface{}) error {
	return nil
}

func (m *mockK8sClient) ListResources(ctx context.Context, namespace string, resource interface{}) error {
	return nil
}

func (m *mockK8sClient) WatchResources(ctx context.Context, namespace string, resource interface{}) (<-chan interface{}, error) {
	return nil, nil
}

func (m *mockK8sClient) GetPodLogs(ctx context.Context, namespace, podName, container string, opts interface{}) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("test log")), nil
}

func (m *mockK8sClient) GetPodsForJob(ctx context.Context, namespace, jobName string) ([]string, error) {
	return []string{"pod-1"}, nil
}
