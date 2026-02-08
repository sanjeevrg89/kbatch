package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/agent"
	"github.com/lifeiscrazy/quantumhpc/pkg/router"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Test GetCluster
func TestClusterHandler_GetCluster(t *testing.T) {
	t.Run("get existing cluster", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine()
		handler := NewClusterHandler(routingEngine)

		// Register a cluster first
		clusterStatus := &agent.ClusterStatus{
			ClusterID:     "cluster-1",
			ClusterName:   "Test Cluster",
			CloudProvider: "aws",
			Region:        "us-east-1",
			Status:        "online",
			LastHeartbeat: time.Now(),
			GPUCapacity: &agent.GPUCapacity{
				TotalGPUs:     10,
				AvailableGPUs: 5,
				GPUsByType:    map[string]int{"V100": 5, "A100": 5},
			},
			JobStats: &agent.JobStats{
				RunningJobs: 3,
				PendingJobs: 2,
			},
		}
		routingEngine.UpdateClusterStatus(clusterStatus)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/clusters/cluster-1", nil)

		handler.GetCluster(w, r, "cluster-1")

		assert.Equal(t, http.StatusOK, w.Code)

		var resp ClusterResponse
		err := json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)

		assert.Equal(t, "cluster-1", resp.ClusterID)
		assert.Equal(t, "Test Cluster", resp.ClusterName)
		assert.Equal(t, "aws", resp.CloudProvider)
		assert.Equal(t, "us-east-1", resp.Region)
		assert.Equal(t, "online", resp.Status)
		assert.Equal(t, 10, resp.TotalGPUs)
		assert.Equal(t, 5, resp.AvailableGPUs)
		assert.Equal(t, 3, resp.RunningJobs)
		assert.Equal(t, 2, resp.PendingJobs)
	})

	t.Run("get non-existent cluster", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine()
		handler := NewClusterHandler(routingEngine)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/clusters/nonexistent", nil)

		handler.GetCluster(w, r, "nonexistent")

		assert.Equal(t, http.StatusNotFound, w.Code)

		var errResp ErrorResponse
		err := json.NewDecoder(w.Body).Decode(&errResp)
		require.NoError(t, err)
		assert.Equal(t, "Cluster Not Found", errResp.Title)
	})
}

// Test GetCapacity
func TestClusterHandler_GetCapacity(t *testing.T) {
	t.Run("get total capacity", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine()
		handler := NewClusterHandler(routingEngine)

		// Register multiple clusters
		cluster1 := &agent.ClusterStatus{
			ClusterID:     "cluster-1",
			CloudProvider: "aws",
			Region:        "us-east-1",
			Status:        "online",
			LastHeartbeat: time.Now(),
			GPUCapacity: &agent.GPUCapacity{
				TotalGPUs:     10,
				AvailableGPUs: 5,
				AllocatedGPUs: 5,
				GPUsByType:    map[string]int{"V100": 10},
			},
		}
		cluster2 := &agent.ClusterStatus{
			ClusterID:     "cluster-2",
			CloudProvider: "gcp",
			Region:        "us-central1",
			Status:        "online",
			LastHeartbeat: time.Now(),
			GPUCapacity: &agent.GPUCapacity{
				TotalGPUs:     8,
				AvailableGPUs: 4,
				AllocatedGPUs: 4,
				GPUsByType:    map[string]int{"T4": 8},
			},
		}
		routingEngine.UpdateClusterStatus(cluster1)
		routingEngine.UpdateClusterStatus(cluster2)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/capacity", nil)

		handler.GetCapacity(w, r)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string]interface{}
		err := json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)

		assert.Equal(t, float64(18), resp["total_gpus"])
		assert.Equal(t, float64(9), resp["available_gpus"])
		assert.Equal(t, float64(9), resp["allocated_gpus"])
		assert.Equal(t, float64(2), resp["cluster_count"])
		assert.NotNil(t, resp["timestamp"])
	})

	t.Run("get capacity with no clusters", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine()
		handler := NewClusterHandler(routingEngine)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/capacity", nil)

		handler.GetCapacity(w, r)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string]interface{}
		err := json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)

		assert.Equal(t, float64(0), resp["total_gpus"])
		assert.Equal(t, float64(0), resp["available_gpus"])
		assert.Equal(t, float64(0), resp["allocated_gpus"])
	})
}

// Test AssignJob
func TestClusterHandler_AssignJob(t *testing.T) {
	t.Run("assign job to cluster", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine()
		handler := NewClusterHandler(routingEngine)

		assignment := &agent.JobAssignment{
			JobID:      "job-123",
			JobName:    "test-job",
			ScriptPath: "/path/to/script.sh",
			WorkDir:    "/workspace",
			Nodes:      2,
			GPUs:       4,
		}

		handler.AssignJob("cluster-1", assignment)

		// Verify job is in pending list
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/clusters/cluster-1/jobs/pending", nil)

		handler.GetPendingJobs(w, r, "cluster-1")

		assert.Equal(t, http.StatusOK, w.Code)

		var jobs []*agent.JobAssignment
		err := json.NewDecoder(w.Body).Decode(&jobs)
		require.NoError(t, err)

		assert.Len(t, jobs, 1)
		assert.Equal(t, "job-123", jobs[0].JobID)
		assert.Equal(t, "test-job", jobs[0].JobName)
	})

	t.Run("assign multiple jobs to same cluster", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine()
		handler := NewClusterHandler(routingEngine)

		job1 := &agent.JobAssignment{
			JobID:   "job-1",
			JobName: "job-1",
		}
		job2 := &agent.JobAssignment{
			JobID:   "job-2",
			JobName: "job-2",
		}

		handler.AssignJob("cluster-multi", job1)
		handler.AssignJob("cluster-multi", job2)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/clusters/cluster-multi/jobs/pending", nil)

		handler.GetPendingJobs(w, r, "cluster-multi")

		assert.Equal(t, http.StatusOK, w.Code)

		var jobs []*agent.JobAssignment
		err := json.NewDecoder(w.Body).Decode(&jobs)
		require.NoError(t, err)

		assert.Len(t, jobs, 2)
	})
}

// Test AddClusterRoutes
func TestAddClusterRoutes(t *testing.T) {
	t.Run("register cluster routes", func(t *testing.T) {
		config := DefaultServerConfig()
		handler := &APIHandler{}
		server := NewServer(config, handler)

		routingEngine := router.NewRoutingEngine()
		clusterHandler := NewClusterHandler(routingEngine)

		mux := http.NewServeMux()
		server.AddClusterRoutes(mux, clusterHandler)

		// Verify routes are registered by making test requests
		t.Run("GET /v1/clusters", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/clusters", nil)
			mux.ServeHTTP(w, r)
			// Should get 200 with empty cluster list
			assert.Equal(t, http.StatusOK, w.Code)
		})

		t.Run("GET /v1/capacity", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/capacity", nil)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusOK, w.Code)
		})

		t.Run("POST /v1/clusters/register", func(t *testing.T) {
			w := httptest.NewRecorder()
			body := jsonReader(map[string]interface{}{
				"cluster_id": "test-cluster",
				"status":     "online",
			})
			r := httptest.NewRequest(http.MethodPost, "/v1/clusters/register", body)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusOK, w.Code)
		})

		t.Run("POST /v1/clusters/heartbeat", func(t *testing.T) {
			w := httptest.NewRecorder()
			body := jsonReader(map[string]interface{}{
				"cluster_id": "test-cluster",
				"status":     "online",
			})
			r := httptest.NewRequest(http.MethodPost, "/v1/clusters/heartbeat", body)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusOK, w.Code)
		})

		t.Run("GET /v1/clusters/{id}/jobs/pending", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/clusters/test-cluster/jobs/pending", nil)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusOK, w.Code)
		})

		t.Run("GET /v1/clusters/{id}", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/clusters/test-cluster", nil)
			mux.ServeHTTP(w, r)
			// Will be 404 since cluster doesn't exist
			assert.Equal(t, http.StatusNotFound, w.Code)
		})

		t.Run("POST /v1/jobs/status", func(t *testing.T) {
			w := httptest.NewRecorder()
			body := jsonReader(map[string]interface{}{
				"job_id": "job-123",
				"status": "completed",
			})
			r := httptest.NewRequest(http.MethodPost, "/v1/jobs/status", body)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusOK, w.Code)
		})

		t.Run("POST /v1/clusters/metrics", func(t *testing.T) {
			w := httptest.NewRecorder()
			body := jsonReader(map[string]interface{}{
				"cluster_id": "test-cluster",
			})
			r := httptest.NewRequest(http.MethodPost, "/v1/clusters/metrics", body)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusOK, w.Code)
		})
	})

	t.Run("method not allowed", func(t *testing.T) {
		config := DefaultServerConfig()
		handler := &APIHandler{}
		server := NewServer(config, handler)

		routingEngine := router.NewRoutingEngine()
		clusterHandler := NewClusterHandler(routingEngine)

		mux := http.NewServeMux()
		server.AddClusterRoutes(mux, clusterHandler)

		t.Run("POST /v1/clusters should return 405", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/v1/clusters", nil)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
		})

		t.Run("POST /v1/capacity should return 405", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/v1/capacity", nil)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
		})

		t.Run("POST /v1/clusters/{id} should return 405", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/v1/clusters/test-cluster", nil)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
		})

		t.Run("POST /v1/clusters/{id}/jobs/pending should return 405", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/v1/clusters/test-cluster/jobs/pending", nil)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
		})
	})

	t.Run("not found for invalid paths", func(t *testing.T) {
		config := DefaultServerConfig()
		handler := &APIHandler{}
		server := NewServer(config, handler)

		routingEngine := router.NewRoutingEngine()
		clusterHandler := NewClusterHandler(routingEngine)

		mux := http.NewServeMux()
		server.AddClusterRoutes(mux, clusterHandler)

		t.Run("GET /v1/clusters/{id}/invalid should return 404", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/clusters/test-cluster/invalid", nil)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusNotFound, w.Code)
		})

		t.Run("GET /v1/clusters/{id}/jobs/invalid should return 404", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/clusters/test-cluster/jobs/invalid", nil)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusNotFound, w.Code)
		})
	})
}

// Test ClusterResponse struct
func TestClusterResponse(t *testing.T) {
	resp := ClusterResponse{
		ClusterID:     "cluster-1",
		ClusterName:   "Test Cluster",
		CloudProvider: "aws",
		Region:        "us-east-1",
		Status:        "online",
		LastHeartbeat: time.Now(),
		TotalGPUs:     10,
		AvailableGPUs: 5,
		GPUTypes:      []string{"V100", "A100"},
		RunningJobs:   3,
		PendingJobs:   2,
	}

	// Verify JSON serialization
	data, err := json.Marshal(resp)
	require.NoError(t, err)

	var decoded ClusterResponse
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)

	assert.Equal(t, resp.ClusterID, decoded.ClusterID)
	assert.Equal(t, resp.ClusterName, decoded.ClusterName)
	assert.Equal(t, resp.CloudProvider, decoded.CloudProvider)
	assert.Equal(t, resp.Region, decoded.Region)
	assert.Equal(t, resp.Status, decoded.Status)
	assert.Equal(t, resp.TotalGPUs, decoded.TotalGPUs)
	assert.Equal(t, resp.AvailableGPUs, decoded.AvailableGPUs)
	assert.Equal(t, resp.RunningJobs, decoded.RunningJobs)
	assert.Equal(t, resp.PendingJobs, decoded.PendingJobs)
}

// Test ReportMetrics with detailed metrics
func TestClusterHandler_ReportMetrics_Detailed(t *testing.T) {
	t.Run("report with GPU and job metrics", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine()
		handler := NewClusterHandler(routingEngine)

		report := agent.MetricsReport{
			ClusterID: "cluster-1",
			Timestamp: time.Now(),
			GPUMetrics: []agent.GPUMetric{
				{
					GPUIndex:    0,
					Utilization: 0.95,
					MemoryUsed:  15,
					MemoryTotal: 16,
					Temperature: 75,
				},
				{
					GPUIndex:    1,
					Utilization: 0.80,
					MemoryUsed:  12,
					MemoryTotal: 16,
					Temperature: 70,
				},
			},
			JobMetrics: []agent.JobMetric{
				{
					JobID:       "job-1",
					JobName:     "test-job-1",
					Status:      "running",
					GPUUtilization: 0.9,
					CPUUtilization: 0.7,
					MemoryUsed:     1024,
				},
			},
		}

		body, err := json.Marshal(report)
		require.NoError(t, err)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/clusters/metrics", jsonReader(string(body)))
		r.Header.Set("Content-Type", "application/json")

		handler.ReportMetrics(w, r)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string]interface{}
		err = json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)

		assert.Equal(t, "acknowledged", resp["status"])
		assert.Equal(t, "cluster-1", resp["cluster_id"])
		assert.Equal(t, float64(2), resp["gpu_metrics"])
		assert.Equal(t, float64(1), resp["job_metrics"])
	})
}

// Test Heartbeat with detailed status
func TestClusterHandler_Heartbeat_Detailed(t *testing.T) {
	t.Run("heartbeat with GPU capacity", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine()
		handler := NewClusterHandler(routingEngine)

		status := agent.ClusterStatus{
			ClusterID:     "cluster-detailed",
			ClusterName:   "Detailed Cluster",
			CloudProvider: "gcp",
			Region:        "us-central1",
			Status:        "online",
			LastHeartbeat: time.Now(),
			GPUCapacity: &agent.GPUCapacity{
				TotalGPUs:     16,
				AvailableGPUs: 8,
				AllocatedGPUs: 8,
				GPUsByType: map[string]int{
					"A100": 8,
					"V100": 8,
				},
			},
			JobStats: &agent.JobStats{
				RunningJobs: 5,
				PendingJobs: 3,
			},
		}

		body, err := json.Marshal(status)
		require.NoError(t, err)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/clusters/heartbeat", jsonReader(string(body)))
		r.Header.Set("Content-Type", "application/json")

		handler.Heartbeat(w, r)

		assert.Equal(t, http.StatusOK, w.Code)

		// Verify cluster was updated in routing engine
		cluster, exists := routingEngine.GetClusterStatus("cluster-detailed")
		assert.True(t, exists)
		assert.Equal(t, "Detailed Cluster", cluster.ClusterName)
		assert.Equal(t, 16, cluster.GPUCapacity.TotalGPUs)
	})
}
