//go:build ignore

// Package api provides HTTP API handlers
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/agent"
	"github.com/lifeiscrazy/quantumhpc/pkg/router"
)

// ClusterHandler handles cluster-related API requests
type ClusterHandler struct {
	routingEngine *router.RoutingEngine
	pendingJobs   map[string][]*agent.JobAssignment // clusterID -> pending jobs
}

// NewClusterHandler creates a new cluster handler
func NewClusterHandler(routingEngine *router.RoutingEngine) *ClusterHandler {
	return &ClusterHandler{
		routingEngine: routingEngine,
		pendingJobs:   make(map[string][]*agent.JobAssignment),
	}
}

// RegisterCluster handles POST /v1/clusters/register
func (h *ClusterHandler) RegisterCluster(w http.ResponseWriter, r *http.Request) {
	var status agent.ClusterStatus
	if err := json.NewDecoder(r.Body).Decode(&status); err != nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/invalid-request",
			Title:  "Invalid Request",
			Status: http.StatusBadRequest,
			Detail: fmt.Sprintf("Failed to parse request body: %v", err),
		})
		return
	}

	if status.ClusterID == "" {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/validation-error",
			Title:  "Validation Error",
			Status: http.StatusBadRequest,
			Detail: "cluster_id is required",
		})
		return
	}

	// Register cluster with routing engine
	h.routingEngine.UpdateClusterStatus(&status)

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"status":     "registered",
		"cluster_id": status.ClusterID,
		"timestamp":  time.Now(),
	})
}

// Heartbeat handles POST /v1/clusters/heartbeat
func (h *ClusterHandler) Heartbeat(w http.ResponseWriter, r *http.Request) {
	var status agent.ClusterStatus
	if err := json.NewDecoder(r.Body).Decode(&status); err != nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/invalid-request",
			Title:  "Invalid Request",
			Status: http.StatusBadRequest,
			Detail: fmt.Sprintf("Failed to parse request body: %v", err),
		})
		return
	}

	if status.ClusterID == "" {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/validation-error",
			Title:  "Validation Error",
			Status: http.StatusBadRequest,
			Detail: "cluster_id is required",
		})
		return
	}

	// Update cluster status
	h.routingEngine.UpdateClusterStatus(&status)

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "ok",
		"timestamp": time.Now(),
	})
}

// GetPendingJobs handles GET /v1/clusters/{id}/jobs/pending
func (h *ClusterHandler) GetPendingJobs(w http.ResponseWriter, r *http.Request, clusterID string) {
	if clusterID == "" {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/validation-error",
			Title:  "Validation Error",
			Status: http.StatusBadRequest,
			Detail: "cluster_id is required",
		})
		return
	}

	// Get pending jobs for this cluster
	jobs, exists := h.pendingJobs[clusterID]
	if !exists {
		jobs = []*agent.JobAssignment{}
	}

	respondJSON(w, http.StatusOK, jobs)
}

// UpdateJobStatus handles POST /v1/jobs/status
func (h *ClusterHandler) UpdateJobStatus(w http.ResponseWriter, r *http.Request) {
	var update agent.JobStatusUpdate
	if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/invalid-request",
			Title:  "Invalid Request",
			Status: http.StatusBadRequest,
			Detail: fmt.Sprintf("Failed to parse request body: %v", err),
		})
		return
	}

	if update.JobID == "" {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/validation-error",
			Title:  "Validation Error",
			Status: http.StatusBadRequest,
			Detail: "job_id is required",
		})
		return
	}

	// TODO: Update job status in database and job tracker
	// For now, just acknowledge receipt

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "acknowledged",
		"job_id":    update.JobID,
		"timestamp": time.Now(),
	})
}

// ReportMetrics handles POST /v1/clusters/metrics
func (h *ClusterHandler) ReportMetrics(w http.ResponseWriter, r *http.Request) {
	var report agent.MetricsReport
	if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/invalid-request",
			Title:  "Invalid Request",
			Status: http.StatusBadRequest,
			Detail: fmt.Sprintf("Failed to parse request body: %v", err),
		})
		return
	}

	if report.ClusterID == "" {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/validation-error",
			Title:  "Validation Error",
			Status: http.StatusBadRequest,
			Detail: "cluster_id is required",
		})
		return
	}

	// TODO: Store metrics in time-series database (TimescaleDB)
	// For now, just acknowledge receipt

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"status":       "acknowledged",
		"cluster_id":   report.ClusterID,
		"gpu_metrics":  len(report.GPUMetrics),
		"job_metrics":  len(report.JobMetrics),
		"timestamp":    time.Now(),
	})
}

// ListClusters handles GET /v1/clusters
func (h *ClusterHandler) ListClusters(w http.ResponseWriter, r *http.Request) {
	clusters := h.routingEngine.ListClusters()

	// Convert to response format
	clusterResponses := make([]ClusterResponse, 0, len(clusters))
	for _, cluster := range clusters {
		resp := ClusterResponse{
			ClusterID:     cluster.ClusterID,
			ClusterName:   cluster.ClusterName,
			CloudProvider: cluster.CloudProvider,
			Region:        cluster.Region,
			Status:        cluster.Status,
			LastHeartbeat: cluster.LastHeartbeat,
		}
		if cluster.GPUCapacity != nil {
			resp.TotalGPUs = cluster.GPUCapacity.TotalGPUs
			resp.AvailableGPUs = cluster.GPUCapacity.AvailableGPUs
			resp.GPUTypes = make([]string, 0)
			for gpuType := range cluster.GPUCapacity.GPUsByType {
				resp.GPUTypes = append(resp.GPUTypes, gpuType)
			}
		}
		if cluster.JobStats != nil {
			resp.RunningJobs = cluster.JobStats.RunningJobs
			resp.PendingJobs = cluster.JobStats.PendingJobs
		}
		clusterResponses = append(clusterResponses, resp)
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"clusters": clusterResponses,
		"total":    len(clusterResponses),
	})
}

// GetCluster handles GET /v1/clusters/{id}
func (h *ClusterHandler) GetCluster(w http.ResponseWriter, r *http.Request, clusterID string) {
	cluster, exists := h.routingEngine.GetClusterStatus(clusterID)
	if !exists {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/not-found",
			Title:  "Cluster Not Found",
			Status: http.StatusNotFound,
			Detail: fmt.Sprintf("Cluster %s not found", clusterID),
		})
		return
	}

	resp := ClusterResponse{
		ClusterID:     cluster.ClusterID,
		ClusterName:   cluster.ClusterName,
		CloudProvider: cluster.CloudProvider,
		Region:        cluster.Region,
		Status:        cluster.Status,
		LastHeartbeat: cluster.LastHeartbeat,
	}
	if cluster.GPUCapacity != nil {
		resp.TotalGPUs = cluster.GPUCapacity.TotalGPUs
		resp.AvailableGPUs = cluster.GPUCapacity.AvailableGPUs
		resp.GPUTypes = make([]string, 0)
		for gpuType := range cluster.GPUCapacity.GPUsByType {
			resp.GPUTypes = append(resp.GPUTypes, gpuType)
		}
	}
	if cluster.JobStats != nil {
		resp.RunningJobs = cluster.JobStats.RunningJobs
		resp.PendingJobs = cluster.JobStats.PendingJobs
	}

	respondJSON(w, http.StatusOK, resp)
}

// GetCapacity handles GET /v1/capacity
func (h *ClusterHandler) GetCapacity(w http.ResponseWriter, r *http.Request) {
	capacity := h.routingEngine.GetTotalCapacity()

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"total_gpus":     capacity.TotalGPUs,
		"available_gpus": capacity.AvailableGPUs,
		"allocated_gpus": capacity.AllocatedGPUs,
		"gpus_by_type":   capacity.GPUsByType,
		"cluster_count":  h.routingEngine.GetClusterCount(),
		"timestamp":      time.Now(),
	})
}

// AssignJob assigns a job to a cluster and queues it for the agent
func (h *ClusterHandler) AssignJob(clusterID string, assignment *agent.JobAssignment) {
	if h.pendingJobs[clusterID] == nil {
		h.pendingJobs[clusterID] = make([]*agent.JobAssignment, 0)
	}
	h.pendingJobs[clusterID] = append(h.pendingJobs[clusterID], assignment)
}

// ClusterResponse represents a cluster in API responses
type ClusterResponse struct {
	ClusterID     string    `json:"cluster_id"`
	ClusterName   string    `json:"cluster_name"`
	CloudProvider string    `json:"cloud_provider"`
	Region        string    `json:"region"`
	Status        string    `json:"status"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	TotalGPUs     int       `json:"total_gpus"`
	AvailableGPUs int       `json:"available_gpus"`
	GPUTypes      []string  `json:"gpu_types,omitempty"`
	RunningJobs   int       `json:"running_jobs"`
	PendingJobs   int       `json:"pending_jobs"`
}

// AddClusterRoutes adds cluster-related routes to the server
func (s *Server) AddClusterRoutes(mux *http.ServeMux, clusterHandler *ClusterHandler) {
	// Agent communication endpoints
	mux.HandleFunc("/v1/clusters/register", clusterHandler.RegisterCluster)
	mux.HandleFunc("/v1/clusters/heartbeat", clusterHandler.Heartbeat)
	mux.HandleFunc("/v1/clusters/metrics", clusterHandler.ReportMetrics)
	mux.HandleFunc("/v1/jobs/status", clusterHandler.UpdateJobStatus)

	// Cluster management endpoints
	mux.HandleFunc("/v1/clusters", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			clusterHandler.ListClusters(w, r)
		} else {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/method-not-allowed",
				Title:  "Method Not Allowed",
				Status: http.StatusMethodNotAllowed,
				Detail: fmt.Sprintf("Method %s not allowed", r.Method),
			})
		}
	})

	mux.HandleFunc("/v1/clusters/", func(w http.ResponseWriter, r *http.Request) {
		// Extract cluster ID from path
		path := strings.TrimPrefix(r.URL.Path, "/v1/clusters/")
		parts := strings.Split(path, "/")
		clusterID := parts[0]

		if len(parts) == 1 {
			// /v1/clusters/{id}
			if r.Method == http.MethodGet {
				clusterHandler.GetCluster(w, r, clusterID)
			} else {
				respondError(w, ErrorResponse{
					Type:   "https://quantumhpc.io/errors/method-not-allowed",
					Title:  "Method Not Allowed",
					Status: http.StatusMethodNotAllowed,
					Detail: fmt.Sprintf("Method %s not allowed", r.Method),
				})
			}
		} else if len(parts) == 3 && parts[1] == "jobs" && parts[2] == "pending" {
			// /v1/clusters/{id}/jobs/pending
			if r.Method == http.MethodGet {
				clusterHandler.GetPendingJobs(w, r, clusterID)
			} else {
				respondError(w, ErrorResponse{
					Type:   "https://quantumhpc.io/errors/method-not-allowed",
					Title:  "Method Not Allowed",
					Status: http.StatusMethodNotAllowed,
					Detail: fmt.Sprintf("Method %s not allowed", r.Method),
				})
			}
		} else {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "Endpoint not found",
			})
		}
	})

	// Capacity endpoint
	mux.HandleFunc("/v1/capacity", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			clusterHandler.GetCapacity(w, r)
		} else {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/method-not-allowed",
				Title:  "Method Not Allowed",
				Status: http.StatusMethodNotAllowed,
				Detail: fmt.Sprintf("Method %s not allowed", r.Method),
			})
		}
	})
}
