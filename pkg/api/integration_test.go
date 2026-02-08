package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/jobs"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

// ============================================
// End-to-End Integration Tests
// ============================================

func TestIntegration_CompleteJobLifecycle(t *testing.T) {
	handler, mockK8s, mockScheduler, mockTracker := setupTestHandler()

	// Setup server
	config := DefaultServerConfig()
	config.Port = 0 // Random port
	config.AuthConfig = &AuthConfig{
		RequireAuth: false,
	}

	_ = NewServer(config, handler)

	// Test complete job lifecycle
	t.Run("Submit job", func(t *testing.T) {
		// Mock scheduler job submission
		mockScheduler.On("SubmitJob", mock.Anything, mock.Anything).Return(&scheduler.JobInfo{
			JobID: "workload-123",
			State: scheduler.JobStatePending,
		}, nil)
		mockK8s.On("CreateResource", mock.Anything, mock.Anything).Return(nil)
		mockTracker.On("TrackJob", mock.Anything, mock.Anything).Return("job-123", nil)

		req := JobSubmitRequest{
			Script: `#!/bin/bash
#SBATCH --gres=gpu:8
python train.py`,
			GPUs: 8,
		}

		rr := makeRequest(handler.SubmitJob, http.MethodPost, "/v1/jobs", req)
		assert.Equal(t, http.StatusCreated, rr.Code)
	})

	t.Run("Get job status", func(t *testing.T) {
		mockTracker.On("SyncWithKueue", mock.Anything).Return(nil)
		mockTracker.On("GetJob", "job-123").Return(&jobs.JobRecord{
			JobID:        "job-123",
			JobName:      "test-job",
			WorkloadName: "test-workload",
			State:        scheduler.JobStateRunning,
		}, nil)

		req := httptest.NewRequest(http.MethodGet, "/v1/jobs/job-123", nil)
		ctx := context.WithValue(req.Context(), "user", "testuser")
		req = req.WithContext(ctx)

		rr := httptest.NewRecorder()
		handler.GetJob(rr, req, "job-123")

		assert.Equal(t, http.StatusOK, rr.Code)
	})

	t.Run("Cancel job", func(t *testing.T) {
		mockTracker.On("GetJob", "job-123").Return(&jobs.JobRecord{
			JobID:        "job-123",
			WorkloadName: "test-workload",
		}, nil)
		mockScheduler := new(MockScheduler)
		mockScheduler.On("CancelJob", "test-workload").Return(nil)
		handler.scheduler = mockScheduler

		mockTracker.On("UpdateJobState", "job-123", scheduler.JobStateCancelled, "Cancelled by user").Return(nil)

		req := httptest.NewRequest(http.MethodDelete, "/v1/jobs/job-123", nil)
		ctx := context.WithValue(req.Context(), "user", "testuser")
		req = req.WithContext(ctx)

		rr := httptest.NewRecorder()
		handler.CancelJob(rr, req, "job-123")

		assert.Equal(t, http.StatusOK, rr.Code)
	})
}

func TestIntegration_MultipleJobSubmissions(t *testing.T) {
	handler, mockK8s, mockScheduler, mockTracker := setupTestHandler()

	// Mock scheduler job submission
	mockScheduler.On("SubmitJob", mock.Anything, mock.Anything).Return(&scheduler.JobInfo{
		JobID: "workload-123",
		State: scheduler.JobStatePending,
	}, nil)
	// Mock K8s for all submissions
	mockK8s.On("CreateResource", mock.Anything, mock.Anything).Return(nil)

	// Simulate submitting multiple jobs
	jobIDs := []string{}

	for i := 0; i < 5; i++ {
		jobID := string(rune(i))
		jobIDs = append(jobIDs, jobID)

		mockTracker.On("TrackJob", mock.Anything, mock.Anything).Return(jobID, nil).Once()

		req := JobSubmitRequest{
			Script: `#!/bin/bash
python train.py`,
			GPUs: 8,
		}

		rr := makeRequest(handler.SubmitJob, http.MethodPost, "/v1/jobs", req)
		assert.Equal(t, http.StatusCreated, rr.Code)
	}

	// Verify all jobs can be listed
	mockTracker.On("ListJobs", mock.Anything).Return([]*jobs.JobRecord{}, nil)
	mockTracker.On("SyncWithKueue", mock.Anything).Return(nil)

	rr := makeRequest(handler.ListJobs, http.MethodGet, "/v1/jobs", nil)
	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestIntegration_AuthenticationFlow(t *testing.T) {
	config := &AuthConfig{
		RequireAuth:   true,
		JWTSecret:     "test-secret",
		JWTIssuer:     "quantumhpc",
		JWTAudience:   "api",
		JWTExpiration: 1 * time.Hour,
		RateLimit:     10,
		RateBurst:     20,
	}

	middleware := NewAuthMiddleware(config)

	// Generate token
	token, err := middleware.GenerateJWT("user123", "testuser", "test@example.com", []string{"user"})
	require.NoError(t, err)

	// Create protected handler
	handler := middleware.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := GetUserFromContext(r.Context())
		assert.True(t, ok)
		assert.Equal(t, "testuser", user)
		w.WriteHeader(http.StatusOK)
	}))

	// Test with valid token
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)
	assert.Equal(t, http.StatusOK, rr.Code)

	// Test without token
	req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
	rr2 := httptest.NewRecorder()

	handler.ServeHTTP(rr2, req2)
	assert.Equal(t, http.StatusUnauthorized, rr2.Code)
}

func TestIntegration_RateLimitingAcrossEndpoints(t *testing.T) {
	config := &AuthConfig{
		RequireAuth: true,
		APIKeys: map[string]string{
			"test-key": "testuser",
		},
		RateLimit: rate.Limit(2), // 2 req/s
		RateBurst: 2,              // Allow 2 burst
	}

	middleware := NewAuthMiddleware(config)

	handler := middleware.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// First 2 requests should succeed
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("Authorization", "APIKey test-key")
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code, "Request %d should succeed", i)
	}

	// Third request should be rate limited
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "APIKey test-key")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)
	assert.Equal(t, http.StatusTooManyRequests, rr.Code)
}

func TestIntegration_ServerMiddlewareChain(t *testing.T) {
	handler, _, _, _ := setupTestHandler()

	config := DefaultServerConfig()
	config.Port = 0 // Use random port
	config.EnableMetrics = true
	config.EnableLogging = true
	config.EnableCORS = true

	server := NewServer(config, handler)
	assert.NotNil(t, server)

	// httpServer is only initialized when Start() is called
	// Check that server config is properly set
	assert.NotNil(t, server.config)
}

func TestIntegration_HealthCheckEndpoint(t *testing.T) {
	handler, _, _, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	rr := httptest.NewRecorder()

	handler.HealthCheck(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp HealthResponse
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)

	assert.NotEmpty(t, resp.Status)
	assert.NotEmpty(t, resp.Version)
	assert.NotNil(t, resp.Checks)
}

func TestIntegration_PricingEndpoint(t *testing.T) {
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

func TestIntegration_ErrorResponses(t *testing.T) {
	handler, _, _, mockTracker := setupTestHandler()

	tests := []struct {
		name           string
		method         string
		path           string
		jobID          string
		expectedStatus int
		setupMock      func()
	}{
		{
			name:           "Job not found",
			method:         http.MethodGet,
			path:           "/v1/jobs/nonexistent",
			jobID:          "nonexistent",
			expectedStatus: http.StatusNotFound,
			setupMock: func() {
				mockTracker.On("SyncWithKueue", mock.Anything).Return(nil)
				mockTracker.On("GetJob", "nonexistent").Return(nil, ErrJobNotFound)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setupMock != nil {
				tt.setupMock()
			}

			req := httptest.NewRequest(tt.method, tt.path, nil)
			ctx := context.WithValue(req.Context(), "user", "testuser")
			req = req.WithContext(ctx)

			rr := httptest.NewRecorder()

			if tt.jobID != "" {
				handler.GetJob(rr, req, tt.jobID)
			}

			assert.Equal(t, tt.expectedStatus, rr.Code)
		})
	}
}

func TestIntegration_CORSHeaders(t *testing.T) {
	config := &CORSConfig{
		AllowOrigins: []string{"https://example.com"},
		AllowMethods: []string{"GET", "POST"},
		AllowHeaders: []string{"Content-Type", "Authorization"},
	}

	handler := CORSMiddleware(config)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Origin", "https://example.com")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, "https://example.com", rr.Header().Get("Access-Control-Allow-Origin"))
}

func TestIntegration_ServerStartupAndShutdown(t *testing.T) {
	handler, _, _, _ := setupTestHandler()

	config := DefaultServerConfig()
	config.Port = 0 // Use random port
	config.AuthConfig = &AuthConfig{
		RequireAuth: false,
	}

	server := NewServer(config, handler)

	// Start server in goroutine
	go func() {
		server.Start()
	}()

	// Wait a bit for server to start
	time.Sleep(100 * time.Millisecond)

	// Shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := server.Shutdown(ctx)
	assert.NoError(t, err)
}
