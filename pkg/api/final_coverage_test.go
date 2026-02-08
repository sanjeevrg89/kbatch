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

// Test ReportMetrics additional coverage
func TestReportMetrics_Additional(t *testing.T) {
	t.Run("report metrics with empty metrics", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		report := agent.MetricsReport{
			ClusterID: "cluster-1",
			Timestamp: time.Now(),
			// Empty metrics slices
		}

		body, err := json.Marshal(report)
		require.NoError(t, err)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/clusters/metrics", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")

		handler.ReportMetrics(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
	})
}

// Test AddClusterRoutes additional coverage
func TestAddClusterRoutes_Additional(t *testing.T) {
	t.Run("method not allowed on /v1/clusters", func(t *testing.T) {
		config := DefaultServerConfig()
		handler := &APIHandler{}
		server := NewServer(config, handler)

		routingEngine := router.NewRoutingEngine(nil)
		clusterHandler := NewClusterHandler(routingEngine)

		mux := http.NewServeMux()
		server.AddClusterRoutes(mux, clusterHandler)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/clusters", nil)

		mux.ServeHTTP(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("method not allowed on /v1/capacity", func(t *testing.T) {
		config := DefaultServerConfig()
		handler := &APIHandler{}
		server := NewServer(config, handler)

		routingEngine := router.NewRoutingEngine(nil)
		clusterHandler := NewClusterHandler(routingEngine)

		mux := http.NewServeMux()
		server.AddClusterRoutes(mux, clusterHandler)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/capacity", nil)

		mux.ServeHTTP(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("GET /v1/clusters/{id} method not allowed", func(t *testing.T) {
		config := DefaultServerConfig()
		handler := &APIHandler{}
		server := NewServer(config, handler)

		routingEngine := router.NewRoutingEngine(nil)
		clusterHandler := NewClusterHandler(routingEngine)

		mux := http.NewServeMux()
		server.AddClusterRoutes(mux, clusterHandler)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/clusters/test-cluster", nil)

		mux.ServeHTTP(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("GET /v1/clusters/{id}/jobs/pending method not allowed", func(t *testing.T) {
		config := DefaultServerConfig()
		handler := &APIHandler{}
		server := NewServer(config, handler)

		routingEngine := router.NewRoutingEngine(nil)
		clusterHandler := NewClusterHandler(routingEngine)

		mux := http.NewServeMux()
		server.AddClusterRoutes(mux, clusterHandler)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/clusters/test-cluster/jobs/pending", nil)

		mux.ServeHTTP(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("invalid endpoint returns 404", func(t *testing.T) {
		config := DefaultServerConfig()
		handler := &APIHandler{}
		server := NewServer(config, handler)

		routingEngine := router.NewRoutingEngine(nil)
		clusterHandler := NewClusterHandler(routingEngine)

		mux := http.NewServeMux()
		server.AddClusterRoutes(mux, clusterHandler)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/clusters/test-cluster/invalid", nil)

		mux.ServeHTTP(w, r)

		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

// Test Heartbeat additional coverage
func TestHeartbeat_Additional(t *testing.T) {
	t.Run("heartbeat with invalid JSON", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/clusters/heartbeat", strings.NewReader("invalid json"))

		handler.Heartbeat(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("heartbeat without cluster ID", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		status := agent.ClusterStatus{
			Status: "online",
		}
		body, _ := json.Marshal(status)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/clusters/heartbeat", strings.NewReader(string(body)))

		handler.Heartbeat(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

// Test UpdateJobStatus additional coverage
func TestUpdateJobStatus_Additional(t *testing.T) {
	t.Run("update job status without job ID", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		update := agent.JobStatusUpdate{
			Status: "completed",
		}
		body, _ := json.Marshal(update)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/jobs/status", strings.NewReader(string(body)))

		handler.UpdateJobStatus(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("update job status with invalid JSON", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/jobs/status", strings.NewReader("invalid json"))

		handler.UpdateJobStatus(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

// Test GetPendingJobs additional coverage
func TestGetPendingJobs_Additional(t *testing.T) {
	t.Run("get pending jobs without cluster ID", func(t *testing.T) {
		routingEngine := router.NewRoutingEngine(nil)
		handler := NewClusterHandler(routingEngine)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/clusters//jobs/pending", nil)

		handler.GetPendingJobs(w, r, "")

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

// Test routeJobs additional coverage
func TestRouteJobs_Additional(t *testing.T) {
	config := DefaultServerConfig()
	handler := &APIHandler{}
	server := NewServer(config, handler)

	t.Run("PUT request returns 405", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPut, "/v1/jobs", nil)

		server.routeJobs(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("DELETE request returns 405", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodDelete, "/v1/jobs", nil)

		server.routeJobs(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("PATCH request returns 405", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPatch, "/v1/jobs", nil)

		server.routeJobs(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})
}

// Test routeJobByID additional coverage
func TestRouteJobByID_Additional(t *testing.T) {
	config := DefaultServerConfig()
	handler := &APIHandler{}
	server := NewServer(config, handler)

	t.Run("PUT request on job returns 405", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPut, "/v1/jobs/test-job", nil)

		server.routeJobByID(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("PATCH request on job returns 405", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPatch, "/v1/jobs/test-job", nil)

		server.routeJobByID(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("HEAD request on job returns 405", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodHead, "/v1/jobs/test-job", nil)

		server.routeJobByID(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("GET /logs with wrong method returns 405", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/jobs/test-job/logs", nil)

		server.routeJobByID(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})
}
