//go:build ignore

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/agent"
	"github.com/lifeiscrazy/quantumhpc/pkg/router"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test GetCluster
func TestClusterHandler_GetCluster_Full(t *testing.T) {
	t.Run("get existing cluster", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		// Register a cluster first
		clusterStatus := &agent.ClusterStatus{
			ClusterID:     "cluster-1",
			ClusterName:   "Test Cluster",
			CloudProvider: "aws",
			Region:        "us-east-1",
			Status:        "online",
			LastHeartbeat: time.Now(),
			GPUCapacity: agent.GPUCapacity{
				TotalGPUs:     10,
				AvailableGPUs: 5,
				GPUsByType:    map[string]int{"V100": 5, "A100": 5},
			},
			JobStats: agent.JobStats{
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
		assert.Equal(t, 10, resp.TotalGPUs)
	})

	t.Run("get non-existent cluster", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/clusters/nonexistent", nil)

		handler.GetCluster(w, r, "nonexistent")

		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

// Test GetCapacity
func TestClusterHandler_GetCapacity_Full(t *testing.T) {
	t.Run("get total capacity", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		// Register multiple clusters
		cluster1 := &agent.ClusterStatus{
			ClusterID:     "cluster-1",
			CloudProvider: "aws",
			Region:        "us-east-1",
			Status:        "online",
			LastHeartbeat: time.Now(),
			GPUCapacity: agent.GPUCapacity{
				TotalGPUs:     10,
				AvailableGPUs: 5,
				GPUsByType:    map[string]int{"V100": 10},
			},
		}
		routingEngine.UpdateClusterStatus(cluster1)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/capacity", nil)

		handler.GetCapacity(w, r)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string]interface{}
		err := json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)

		assert.Equal(t, float64(10), resp["total_gpus"])
		assert.Equal(t, float64(1), resp["cluster_count"])
	})
}

// Test AssignJob
func TestClusterHandler_AssignJob_Full(t *testing.T) {
	t.Run("assign job to cluster", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		assignment := &agent.JobAssignment{
			JobID:     "job-123",
			JobNumber: 1,
			Script:    "test script",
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
	})
}

// Test AddClusterRoutes
func TestAddClusterRoutes_Full(t *testing.T) {
	t.Run("registers cluster routes", func(t *testing.T) {
		config := DefaultServerConfig()
		handler := &APIHandler{}
		server := NewServer(config, handler)

		routingEngine := router.NewRoutingEngine(nil)
		clusterHandler := NewClusterHandler(routingEngine)

		mux := http.NewServeMux()
		server.AddClusterRoutes(mux, clusterHandler)

		// Test GET /v1/clusters
		t.Run("GET /v1/clusters returns empty list", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/clusters", nil)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusOK, w.Code)
		})

		// Test GET /v1/capacity
		t.Run("GET /v1/capacity returns 0 GPUs", func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/v1/capacity", nil)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusOK, w.Code)
		})

		// Test POST /v1/clusters/register
		t.Run("POST /v1/clusters/register accepts valid request", func(t *testing.T) {
			w := httptest.NewRecorder()
			body := strings.NewReader(`{"cluster_id":"test-cluster-2","status":"online"}`)
			r := httptest.NewRequest(http.MethodPost, "/v1/clusters/register", body)
			mux.ServeHTTP(w, r)
			assert.Equal(t, http.StatusOK, w.Code)
		})
	})
}
