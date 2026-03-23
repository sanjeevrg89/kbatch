//go:build ignore

package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/agent"
	"github.com/lifeiscrazy/quantumhpc/pkg/router"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClusterHandler(t *testing.T) {
	routingEngine := router.NewRoutingEngine(nil)
	handler := NewClusterHandler(routingEngine)

	assert.NotNil(t, handler)
	assert.Equal(t, routingEngine, handler.routingEngine)
	assert.NotNil(t, handler.pendingJobs)
}

func TestClusterHandler_RegisterCluster(t *testing.T) {
	routingEngine := router.NewRoutingEngine(nil)
	handler := NewClusterHandler(routingEngine)

	tests := []struct {
		name           string
		body           interface{}
		expectedStatus int
		expectError     bool
		verifyResponse func(*testing.T, map[string]interface{})
	}{
		{
			name: "successful registration",
			body: agent.ClusterStatus{
				ClusterID: "cluster-1",
				Status:    "online",
				GPUCapacity: agent.GPUCapacity{
					TotalGPUs:     32,
					AvailableGPUs: 32,
				},
				NodeStats: agent.NodeStats{
					TotalNodes: 4,
					ReadyNodes: 4,
				},
			},
			expectedStatus: http.StatusOK,
			expectError:     false,
			verifyResponse: func(t *testing.T, response map[string]interface{}) {
				assert.Equal(t, "registered", response["status"])
				assert.Equal(t, "cluster-1", response["cluster_id"])
				assert.NotNil(t, response["timestamp"])
			},
		},
		{
			name: "missing cluster_id",
			body: agent.ClusterStatus{
				Status: "online",
				GPUCapacity: agent.GPUCapacity{
					TotalGPUs:     32,
					AvailableGPUs: 32,
				},
			},
			expectedStatus: http.StatusBadRequest,
			expectError:     true,
			verifyResponse: func(t *testing.T, response map[string]interface{}) {
				assert.Equal(t, "https://quantumhpc.io/errors/validation-error", response["type"])
				assert.Equal(t, "Validation Error", response["title"])
			},
		},
		{
			name:           "invalid JSON",
			body:           "invalid json",
			expectedStatus: http.StatusBadRequest,
			expectError:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var bodyReader *bytes.Reader
			if bodyStr, ok := tt.body.(string); ok {
				bodyReader = bytes.NewReader([]byte(bodyStr))
			} else {
				bodyBytes, err := json.Marshal(tt.body)
				require.NoError(t, err)
				bodyReader = bytes.NewReader(bodyBytes)
			}

			req := httptest.NewRequest("POST", "/v1/clusters/register", bodyReader)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			handler.RegisterCluster(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)

			var response map[string]interface{}
			if w.Code < 400 {
				err := json.Unmarshal(w.Body.Bytes(), &response)
				require.NoError(t, err)
				if tt.verifyResponse != nil {
					tt.verifyResponse(t, response)
				}
			} else if tt.expectError {
				err := json.Unmarshal(w.Body.Bytes(), &response)
				require.NoError(t, err)
				assert.NotEmpty(t, response["type"])
				assert.NotEmpty(t, response["title"])
			}
		})
	}
}

func TestClusterHandler_Heartbeat(t *testing.T) {
	routingEngine := router.NewRoutingEngine(nil)
	handler := NewClusterHandler(routingEngine)

	tests := []struct {
		name           string
		body           agent.ClusterStatus
		expectedStatus int
		verifyResponse func(*testing.T, map[string]interface{})
	}{
		{
			name: "successful heartbeat",
			body: agent.ClusterStatus{
				ClusterID: "cluster-1",
				Status:    "online",
			},
			expectedStatus: http.StatusOK,
			verifyResponse: func(t *testing.T, response map[string]interface{}) {
				assert.Equal(t, "ok", response["status"])
				assert.NotNil(t, response["timestamp"])
			},
		},
		{
			name: "missing cluster_id",
			body: agent.ClusterStatus{
				Status: "online",
			},
			expectedStatus: http.StatusBadRequest,
			verifyResponse: func(t *testing.T, response map[string]interface{}) {
				assert.Contains(t, response["detail"], "cluster_id is required")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bodyBytes, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req := httptest.NewRequest("POST", "/v1/clusters/heartbeat", bytes.NewReader(bodyBytes))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			handler.Heartbeat(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)

			var response map[string]interface{}
			err = json.Unmarshal(w.Body.Bytes(), &response)
			require.NoError(t, err)

			if tt.verifyResponse != nil {
				tt.verifyResponse(t, response)
			}
		})
	}
}

func TestClusterHandler_GetPendingJobs(t *testing.T) {
	routingEngine := router.NewRoutingEngine(nil)
	handler := NewClusterHandler(routingEngine)

	// Add some pending jobs
	handler.pendingJobs["cluster-1"] = []*agent.JobAssignment{
		{JobID: "job-1"},
		{JobID: "job-2"},
	}

	tests := []struct {
		name           string
		clusterID      string
		expectedStatus int
		expectEmpty    bool
	}{
		{
			name:           "get jobs for existing cluster",
			clusterID:      "cluster-1",
			expectedStatus: http.StatusOK,
			expectEmpty:    false,
		},
		{
			name:           "no jobs for cluster",
			clusterID:      "cluster-2",
			expectedStatus: http.StatusOK,
			expectEmpty:    true,
		},
		{
			name:           "empty cluster ID",
			clusterID:      "",
			expectedStatus: http.StatusBadRequest,
			expectEmpty:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/v1/clusters/"+tt.clusterID+"/jobs/pending", nil)
			w := httptest.NewRecorder()

			handler.GetPendingJobs(w, req, tt.clusterID)

			assert.Equal(t, tt.expectedStatus, w.Code)

			if tt.expectedStatus == http.StatusOK {
				var jobs []agent.JobAssignment
				err := json.Unmarshal(w.Body.Bytes(), &jobs)
				require.NoError(t, err)

				if tt.expectEmpty {
					assert.Empty(t, jobs)
				} else {
					assert.Len(t, jobs, 2)
				}
			}
		})
	}
}

func TestClusterHandler_UpdateJobStatus(t *testing.T) {
	routingEngine := router.NewRoutingEngine(nil)
	handler := NewClusterHandler(routingEngine)

	tests := []struct {
		name           string
		body           interface{}
		expectedStatus int
	}{
		{
			name: "successful status update",
			body: agent.JobStatusUpdate{
				JobID:     "job-123",
				ClusterID: "cluster-1",
				Status:    "running",
			},
			expectedStatus: http.StatusOK,
		},
		{
			name:           "missing job_id in body",
			body:           agent.JobStatusUpdate{Status: "running"},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "invalid JSON",
			body:           "invalid",
			expectedStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var bodyReader *bytes.Reader
			if bodyStr, ok := tt.body.(string); ok {
				bodyReader = bytes.NewReader([]byte(bodyStr))
			} else {
				bodyBytes, err := json.Marshal(tt.body)
				require.NoError(t, err)
				bodyReader = bytes.NewReader(bodyBytes)
			}

			req := httptest.NewRequest("POST", "/v1/jobs/status", bodyReader)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			handler.UpdateJobStatus(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)
		})
	}
}

func TestClusterHandler_ReportMetrics(t *testing.T) {
	routingEngine := router.NewRoutingEngine(nil)
	handler := NewClusterHandler(routingEngine)

	tests := []struct {
		name           string
		body           interface{}
		expectedStatus int
	}{
		{
			name: "successful metrics report",
			body: map[string]interface{}{
				"cluster_id": "cluster-1",
				"metrics": map[string]interface{}{
					"jobs_completed": 100,
					"jobs_failed":    5,
					"avg_latency_ms": 150,
				},
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "empty metrics accepted",
			body: agent.MetricsReport{
				ClusterID:  "cluster-1",
				GPUMetrics: []agent.GPUMetrics{},
				JobMetrics: map[string]agent.JobMetrics{},
			},
			expectedStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bodyBytes, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req := httptest.NewRequest("POST", "/v1/clusters/metrics", bytes.NewReader(bodyBytes))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			handler.ReportMetrics(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)
		})
	}
}

func TestClusterHandler_ListClusters(t *testing.T) {
	routingEngine := router.NewRoutingEngine(nil)
	handler := NewClusterHandler(routingEngine)

	// Register some clusters
	routingEngine.UpdateClusterStatus(&agent.ClusterStatus{
		ClusterID: "cluster-1",
		Status:    "online",
	})
	routingEngine.UpdateClusterStatus(&agent.ClusterStatus{
		ClusterID: "cluster-2",
		Status:    "online",
	})

	req := httptest.NewRequest("GET", "/v1/clusters", nil)
	w := httptest.NewRecorder()

	handler.ListClusters(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	require.NoError(t, err)

	clusters, ok := response["clusters"].([]interface{})
	assert.True(t, ok)
	assert.Len(t, clusters, 2)
}

func TestRespondJSON(t *testing.T) {
	w := httptest.NewRecorder()

	respondJSON(w, http.StatusOK, map[string]string{"message": "test"})

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))

	var response map[string]string
	err := json.Unmarshal(w.Body.Bytes(), &response)
	require.NoError(t, err)
	assert.Equal(t, "test", response["message"])
}

func TestRespondError(t *testing.T) {
	tests := []struct {
		name   string
		err    ErrorResponse
		status int
	}{
		{
			name: "validation error",
			err: ErrorResponse{
				Type:   "https://quantumhpc.io/errors/validation-error",
				Title:  "Validation Error",
				Status: http.StatusBadRequest,
				Detail: "Invalid input",
			},
			status: http.StatusBadRequest,
		},
		{
			name: "not found error",
			err: ErrorResponse{
				Type:   "https://quantumhpc.io/errors/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "Resource not found",
			},
			status: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()

			respondError(w, tt.err)

			assert.Equal(t, tt.status, w.Code)
			assert.Equal(t, "application/problem+json", w.Header().Get("Content-Type"))

			var response ErrorResponse
			err := json.Unmarshal(w.Body.Bytes(), &response)
			require.NoError(t, err)
			assert.Equal(t, tt.err.Type, response.Type)
			assert.Equal(t, tt.err.Title, response.Title)
		})
	}
}

// Benchmark cluster registration performance
func BenchmarkRegisterCluster(b *testing.B) {
	routingEngine := router.NewRoutingEngine(nil)
	handler := NewClusterHandler(routingEngine)

	status := agent.ClusterStatus{
		ClusterID: "cluster-1",
		Status:    "online",
		GPUCapacity: agent.GPUCapacity{
			TotalGPUs:     32,
			AvailableGPUs: 32,
		},
		NodeStats: agent.NodeStats{
			TotalNodes: 4,
			ReadyNodes: 4,
		},
	}
	bodyBytes, _ := json.Marshal(status)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bodyReader := bytes.NewReader(bodyBytes)
		req := httptest.NewRequest("POST", "/v1/clusters/register", bodyReader)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		handler.RegisterCluster(w, req)
	}
}
