package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
	"github.com/lifeiscrazy/quantumhpc/pkg/jobs"
	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	"github.com/lifeiscrazy/quantumhpc/pkg/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/translate"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// ============================================
// API Handler
// ============================================

// DatabaseHealthChecker interface for checking database health
type DatabaseHealthChecker interface {
	HealthCheck(ctx context.Context) error
}

// K8sClient interface defines the K8s operations used by the API handler
type K8sClient interface {
	CreateResource(ctx context.Context, obj runtime.Object) error
	DeleteWorkload(ctx context.Context, name, namespace string) error
	GetPodLogsSimple(ctx context.Context, namespace, podName string, follow bool) (string, error)
	StreamPodLogs(ctx context.Context, namespace, podName string) (io.ReadCloser, error)
	ListPods(ctx context.Context, namespace, labelSelector string) ([]corev1.Pod, error)
}

// APIHandler handles HTTP requests
type APIHandler struct {
	k8sClient K8sClient
	scheduler scheduler.Scheduler
	tracker   jobs.TrackerInterface
	dbHealth  DatabaseHealthChecker
	version   string
}

// NewAPIHandler creates a new API handler
func NewAPIHandler(k8sClient K8sClient, scheduler scheduler.Scheduler, tracker jobs.TrackerInterface, version string) *APIHandler {
	return &APIHandler{
		k8sClient: k8sClient,
		scheduler: scheduler,
		tracker:   tracker,
		version:   version,
	}
}

// NewAPIHandlerWithDB creates a new API handler with database health checking
func NewAPIHandlerWithDB(k8sClient *k8s.Client, scheduler scheduler.Scheduler, tracker jobs.TrackerInterface, dbHealth DatabaseHealthChecker, version string) *APIHandler {
	return &APIHandler{
		k8sClient: k8sClient,
		scheduler: scheduler,
		tracker:   tracker,
		dbHealth:  dbHealth,
		version:   version,
	}
}

// ============================================
// Job Endpoints
// ============================================

// SubmitJob handles POST /v1/jobs
func (h *APIHandler) SubmitJob(w http.ResponseWriter, r *http.Request) {
	// Check required dependencies
	if h.k8sClient == nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: "Kubernetes client is not configured",
		})
		return
	}
	if h.tracker == nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: "Job tracker is not configured",
		})
		return
	}

	start := time.Now()

	var req JobSubmitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RecordAPIError("POST", "/v1/jobs", "parse_error")
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/invalid-request",
			Title:  "Invalid Request",
			Status: http.StatusBadRequest,
			Detail: fmt.Sprintf("Failed to parse request body: %v", err),
		})
		return
	}

	// Validate request
	if req.Script == "" {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/validation-error",
			Title:  "Validation Error",
			Status: http.StatusBadRequest,
			Detail: "Script is required",
		})
		return
	}

	// Parse the script
	parseStart := time.Now()
	universalParser := parser.NewUniversalParser()
	result, err := universalParser.ParseString(req.Script)
	if err != nil {
		RecordAPIError("POST", "/v1/jobs", "parse_error")
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/parse-error",
			Title:  "Script Parse Error",
			Status: http.StatusBadRequest,
			Detail: fmt.Sprintf("Failed to parse script: %v", err),
		})
		return
	}
	_ = time.Since(parseStart) // parseDuration - reserved for detailed metrics

	spec := result.Spec

	// Apply overrides from request
	if req.Name != "" {
		spec.Name = req.Name
	}
	if req.Nodes > 0 {
		spec.Nodes = req.Nodes
	}
	if req.GPUs > 0 {
		spec.GPUsPerNode = req.GPUs
	}
	if req.CPUsPerTask > 0 {
		spec.CPUsPerTask = req.CPUsPerTask
	}
	if req.Memory != "" {
		spec.Memory = req.Memory
	}
	if req.Partition != "" {
		spec.Partition = req.Partition
	}
	if req.Account != "" {
		spec.Account = req.Account
	}

	// Translate to Kubernetes resource
	translateStart := time.Now()
	k8sResource, err := translate.TranslateJob(spec, result.WorkloadType)
	if err != nil {
		RecordAPIError("POST", "/v1/jobs", "translation_error")
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/translation-error",
			Title:  "Translation Error",
			Status: http.StatusInternalServerError,
			Detail: fmt.Sprintf("Failed to translate job: %v", err),
		})
		return
	}
	_ = time.Since(translateStart) // translateDuration - reserved for detailed metrics

	// Determine namespace (from request or default)
	namespace := req.Namespace
	if namespace == "" {
		namespace = "default"
	}

	// Submit via scheduler if available (creates Kueue Workload for scheduling)
	// Otherwise fall back to direct K8s resource creation
	ctx := r.Context()
	submitStart := time.Now()
	var workloadName string

	if h.scheduler != nil {
		// Use scheduler for proper Kueue integration
		jobInfo, err := h.scheduler.SubmitJob(spec, nil)
		if err != nil {
			RecordAPIError("POST", "/v1/jobs", "scheduler_error")
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/submission-error",
				Title:  "Job Submission Failed",
				Status: http.StatusInternalServerError,
				Detail: fmt.Sprintf("Failed to submit job via scheduler: %v", err),
			})
			return
		}
		workloadName = jobInfo.JobID
	} else {
		// Direct K8s resource creation (bypasses Kueue scheduling)
		if err := h.k8sClient.CreateResource(ctx, k8sResource); err != nil {
			RecordAPIError("POST", "/v1/jobs", "submission_error")
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/submission-error",
				Title:  "Job Submission Failed",
				Status: http.StatusInternalServerError,
				Detail: fmt.Sprintf("Failed to submit job: %v", err),
			})
			return
		}
		workloadName = spec.Name
	}
	_ = time.Since(submitStart) // submitDuration - reserved for detailed metrics

	// Track the job
	user, _ := GetUserFromContext(ctx)
	jobRecord := &jobs.JobRecord{
		JobName:          spec.Name,
		User:             user,
		Account:          spec.Account,
		Partition:        spec.Partition,
		QOS:              "normal",
		Nodes:            spec.Nodes,
		CPUs:             spec.CPUsPerTask,
		GPUs:             spec.Nodes * spec.GPUsPerNode,
		Memory:           parseMemoryToGB(spec.Memory),
		TimeLimit:        spec.TimeLimit,
		WorkloadType:     result.WorkloadType,
		KubernetesObject: k8sResource,
		WorkloadName:     workloadName,
		Namespace:        namespace,
		ScriptPath:       "",
	}

	jobID, err := h.tracker.TrackJob(ctx, jobRecord)
	if err != nil {
		// Log error but don't fail the request
		fmt.Printf("Warning: Failed to track job: %v\n", err)
	}

	// Build response
	baseURL := getBaseURL(r)
	resp := JobSubmitResponse{
		JobID:      jobID,
		JobName:    spec.Name,
		Status:     "submitted",
		SubmitTime: time.Now(),
		Message:    fmt.Sprintf("Job submitted successfully. Type: %s", result.WorkloadType),
		StatusURL:  fmt.Sprintf("%s/v1/jobs/%s", baseURL, jobID),
		LogsURL:    fmt.Sprintf("%s/v1/jobs/%s/logs", baseURL, jobID),
		CancelURL:  fmt.Sprintf("%s/v1/jobs/%s", baseURL, jobID),
	}

	// Record metrics
	totalDuration := time.Since(start)
	RecordAPILatency("POST", "/v1/jobs", "201", totalDuration)
	RecordJobSubmission(result.WorkloadType.String(), "unknown", "submitted", user)

	respondJSON(w, http.StatusCreated, resp)
}

// ListJobs handles GET /v1/jobs
func (h *APIHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	// Check required dependencies
	if h.tracker == nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: "Job tracker is not configured",
		})
		return
	}

	// Parse query parameters
	query := r.URL.Query()
	user := query.Get("user")
	account := query.Get("account")
	partition := query.Get("partition")
	statusFilter := query.Get("status")

	limit := 50
	if limitStr := query.Get("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	offset := 0
	if offsetStr := query.Get("offset"); offsetStr != "" {
		if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
			offset = o
		}
	}

	// Build filter
	filter := jobs.JobFilter{
		User:      user,
		Account:   account,
		Partition: partition,
	}

	// Parse status filter
	if statusFilter != "" {
		states := strings.Split(statusFilter, ",")
		for _, s := range states {
			state := parseJobState(strings.TrimSpace(s))
			if state != "" {
				filter.States = append(filter.States, state)
			}
		}
	}

	// Get jobs from tracker
	allJobs, err := h.tracker.ListJobs(filter)
	if err != nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/internal-error",
			Title:  "Internal Server Error",
			Status: http.StatusInternalServerError,
			Detail: fmt.Sprintf("Failed to list jobs: %v", err),
		})
		return
	}

	// Sync with Kueue to get latest states
	_ = h.tracker.SyncWithKueue(r.Context())

	// Apply pagination
	total := len(allJobs)
	start := offset
	end := offset + limit
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}

	pagedJobs := allJobs[start:end]

	// Convert to response format
	jobResponses := make([]JobResponse, len(pagedJobs))
	for i, job := range pagedJobs {
		jobResponses[i] = *jobRecordToResponse(job)
	}

	resp := JobListResponse{
		Jobs:    jobResponses,
		Total:   total,
		Offset:  offset,
		Limit:   limit,
		HasMore: end < total,
	}

	respondJSON(w, http.StatusOK, resp)
}

// GetJob handles GET /v1/jobs/{id}
func (h *APIHandler) GetJob(w http.ResponseWriter, r *http.Request, jobID string) {
	// Check required dependencies
	if h.tracker == nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: "Job tracker is not configured",
		})
		return
	}

	// Sync with Kueue
	_ = h.tracker.SyncWithKueue(r.Context())

	job, err := h.tracker.GetJob(jobID)
	if err != nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/not-found",
			Title:  "Job Not Found",
			Status: http.StatusNotFound,
			Detail: fmt.Sprintf("Job %s not found", jobID),
		})
		return
	}

	resp := jobRecordToResponse(job)
	respondJSON(w, http.StatusOK, resp)
}

// CancelJob handles DELETE /v1/jobs/{id}
func (h *APIHandler) CancelJob(w http.ResponseWriter, r *http.Request, jobID string) {
	// Check required dependencies
	if h.tracker == nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: "Job tracker is not configured",
		})
		return
	}
	// Either scheduler or k8sClient is required for cancellation
	if h.scheduler == nil && h.k8sClient == nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: "Neither scheduler nor Kubernetes client is configured",
		})
		return
	}

	job, err := h.tracker.GetJob(jobID)
	if err != nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/not-found",
			Title:  "Job Not Found",
			Status: http.StatusNotFound,
			Detail: fmt.Sprintf("Job %s not found", jobID),
		})
		return
	}

	// Cancel via scheduler if available, otherwise delete directly via K8s
	if h.scheduler != nil {
		if err := h.scheduler.CancelJob(job.WorkloadName); err != nil {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/cancel-error",
				Title:  "Job Cancellation Failed",
				Status: http.StatusInternalServerError,
				Detail: fmt.Sprintf("Failed to cancel job: %v", err),
			})
			return
		}
	} else {
		// Fall back to direct K8s deletion
		ctx := r.Context()
		if err := h.k8sClient.DeleteWorkload(ctx, job.WorkloadName, job.Namespace); err != nil {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/cancel-error",
				Title:  "Job Cancellation Failed",
				Status: http.StatusInternalServerError,
				Detail: fmt.Sprintf("Failed to delete job resource: %v", err),
			})
			return
		}
	}

	// Update tracker
	_ = h.tracker.UpdateJobState(jobID, scheduler.JobStateCancelled, "Cancelled by user")

	resp := JobCancelResponse{
		JobID:   jobID,
		Status:  "cancelled",
		Message: "Job cancelled successfully",
	}

	respondJSON(w, http.StatusOK, resp)
}

// GetJobLogs handles GET /v1/jobs/{id}/logs
func (h *APIHandler) GetJobLogs(w http.ResponseWriter, r *http.Request, jobID string) {
	// Check required dependencies
	if h.tracker == nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: "Job tracker is not configured",
		})
		return
	}
	if h.k8sClient == nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/service-unavailable",
			Title:  "Service Unavailable",
			Status: http.StatusServiceUnavailable,
			Detail: "Kubernetes client is not configured",
		})
		return
	}

	ctx := r.Context()

	job, err := h.tracker.GetJob(jobID)
	if err != nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/not-found",
			Title:  "Job Not Found",
			Status: http.StatusNotFound,
			Detail: fmt.Sprintf("Job %s not found", jobID),
		})
		return
	}

	// Look up actual pod name using labels (WorkloadName is the CR name, not pod name)
	labelSelector := fmt.Sprintf("job-name=%s", job.WorkloadName)
	pods, err := h.k8sClient.ListPods(ctx, job.Namespace, labelSelector)
	if err != nil {
		// Try alternative label selectors used by different operators
		labelSelector = fmt.Sprintf("training.kubeflow.org/job-name=%s", job.WorkloadName)
		pods, err = h.k8sClient.ListPods(ctx, job.Namespace, labelSelector)
	}
	if err != nil || len(pods) == 0 {
		// Try workload name directly as fallback
		labelSelector = fmt.Sprintf("app=%s", job.WorkloadName)
		pods, err = h.k8sClient.ListPods(ctx, job.Namespace, labelSelector)
	}

	if err != nil {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/logs-error",
			Title:  "Failed to Find Pods",
			Status: http.StatusInternalServerError,
			Detail: fmt.Sprintf("Failed to find pods for job: %v", err),
		})
		return
	}

	if len(pods) == 0 {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/not-found",
			Title:  "No Pods Found",
			Status: http.StatusNotFound,
			Detail: fmt.Sprintf("No pods found for job %s", jobID),
		})
		return
	}

	// Use the first running or most recent pod
	podName := selectPodForLogs(pods)

	// Check if follow mode is requested
	follow := r.URL.Query().Get("follow") == "true"

	if follow {
		// Stream logs via WebSocket
		h.streamLogsWebSocketPod(w, r, job.Namespace, podName)
	} else {
		// Return logs as JSON
		logs, err := h.k8sClient.GetPodLogsSimple(ctx, job.Namespace, podName, false)
		if err != nil {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/logs-error",
				Title:  "Failed to Get Logs",
				Status: http.StatusInternalServerError,
				Detail: fmt.Sprintf("Failed to get logs: %v", err),
			})
			return
		}

		// Parse logs
		logEntries := parseLogLines(logs)

		resp := JobLogsResponse{
			JobID:  jobID,
			Logs:   logEntries,
			Follow: false,
		}

		respondJSON(w, http.StatusOK, resp)
	}
}

// selectPodForLogs selects the best pod for log retrieval
// Prefers Running pods, then most recent
func selectPodForLogs(pods []corev1.Pod) string {
	// First try to find a running pod
	for _, pod := range pods {
		if pod.Status.Phase == corev1.PodRunning {
			return pod.Name
		}
	}
	// Fall back to first pod
	return pods[0].Name
}

// streamLogsWebSocketPod streams logs via WebSocket using actual pod name
func (h *APIHandler) streamLogsWebSocketPod(w http.ResponseWriter, r *http.Request, namespace, podName string) {
	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true // TODO: Add proper origin checking
		},
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	ctx := r.Context()

	// Stream logs using actual pod name
	logStream, err := h.k8sClient.StreamPodLogs(ctx, namespace, podName)
	if err != nil {
		conn.WriteJSON(map[string]string{"error": err.Error()})
		return
	}
	defer logStream.Close()

	// Read and send logs
	buf := make([]byte, 4096)
	for {
		n, err := logStream.Read(buf)
		if err != nil {
			if err != io.EOF {
				conn.WriteJSON(map[string]string{"error": err.Error()})
			}
			break
		}

		// Send log chunk
		if err := conn.WriteMessage(websocket.TextMessage, buf[:n]); err != nil {
			break
		}
	}
}

// ============================================
// Pricing Endpoints
// ============================================

// GetCloudPricing handles GET /v1/clouds/pricing
func (h *APIHandler) GetCloudPricing(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	// Parse request
	req := PricingRequest{
		GPUs:    parseIntQuery(query, "gpus", 0),
		GPUType: query.Get("gpu_type"),
		Nodes:   parseIntQuery(query, "nodes", 1),
		Region:  query.Get("region"),
		UseCase: query.Get("use_case"),
	}

	// Get pricing from AWS instances (using existing cloud package)
	var instances []InstancePricing

	// Convert from cloud.InstanceType to InstancePricing
	for name, inst := range cloud.AWSInstanceTypes {
		if len(inst.GPUs) > 0 {
			gpu := inst.GPUs[0]

			// Filter by GPU count if specified
			if req.GPUs > 0 && gpu.Count != req.GPUs {
				continue
			}

			// Filter by GPU type if specified
			if req.GPUType != "" && !strings.Contains(strings.ToLower(string(gpu.Type)), strings.ToLower(req.GPUType)) {
				continue
			}

			instances = append(instances, InstancePricing{
				Provider:      "aws",
				InstanceType:  name,
				DisplayName:   inst.Name,
				GPUType:       string(gpu.Type),
				GPUCount:      gpu.Count,
				GPUMemoryGB:   parseGPUMemory(gpu.Memory),
				OnDemandPrice: gpu.Price,
				BestFor:       []string{"training", "inference"},
			})
		}
	}

	// Sort by price
	sort.Slice(instances, func(i, j int) bool {
		return instances[i].OnDemandPrice < instances[j].OnDemandPrice
	})

	// Find cheapest and recommended
	var cheapest, recommended *InstancePricing
	if len(instances) > 0 {
		cheapest = &instances[0]
		recommended = cheapest
	}

	resp := PricingResponse{
		Query:       req,
		Instances:   instances,
		Cheapest:    cheapest,
		Recommended: recommended,
		Timestamp:   time.Now(),
	}

	respondJSON(w, http.StatusOK, resp)
}

// ============================================
// Health Endpoints
// ============================================

// HealthCheck handles GET /v1/health
func (h *APIHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	checks := make(map[string]string)

	// Check K8s connectivity
	if h.k8sClient != nil {
		checks["kubernetes"] = "ok"
	} else {
		checks["kubernetes"] = "disconnected"
	}

	// Check scheduler
	if h.scheduler != nil {
		checks["scheduler"] = "ok"
	} else {
		checks["scheduler"] = "unavailable"
	}

	// Check database
	if h.dbHealth != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := h.dbHealth.HealthCheck(ctx); err != nil {
			checks["database"] = fmt.Sprintf("error: %v", err)
		} else {
			checks["database"] = "ok"
		}
	} else {
		checks["database"] = "not configured"
	}

	// Check job tracker
	if h.tracker != nil {
		checks["job_tracker"] = "ok"
	} else {
		checks["job_tracker"] = "unavailable"
	}

	// Determine overall status
	status := "ok"
	criticalChecks := []string{"kubernetes", "scheduler", "job_tracker"}
	for _, checkName := range criticalChecks {
		if check, ok := checks[checkName]; ok && check != "ok" {
			status = "degraded"
			break
		}
	}

	// Database failure is warning, not critical
	if dbCheck, ok := checks["database"]; ok && dbCheck != "ok" && dbCheck != "not configured" {
		if status == "ok" {
			status = "warning"
		}
	}

	resp := HealthResponse{
		Status:    status,
		Version:   h.version,
		Timestamp: time.Now(),
		Checks:    checks,
	}

	respondJSON(w, http.StatusOK, resp)
}

// ReadinessCheck handles GET /readyz - indicates if the service is ready to accept traffic
func (h *APIHandler) ReadinessCheck(w http.ResponseWriter, r *http.Request) {
	// For readiness, we need all critical components
	ready := true
	checks := make(map[string]string)

	// K8s is required for job submission
	if h.k8sClient != nil {
		checks["kubernetes"] = "ready"
	} else {
		checks["kubernetes"] = "not ready"
		ready = false
	}

	// Scheduler is required
	if h.scheduler != nil {
		checks["scheduler"] = "ready"
	} else {
		checks["scheduler"] = "not ready"
		ready = false
	}

	// Job tracker is required
	if h.tracker != nil {
		checks["job_tracker"] = "ready"
	} else {
		checks["job_tracker"] = "not ready"
		ready = false
	}

	// Database is optional but check if configured
	if h.dbHealth != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := h.dbHealth.HealthCheck(ctx); err != nil {
			checks["database"] = "not ready"
			// Database failure doesn't block readiness if we have fallback
		} else {
			checks["database"] = "ready"
		}
	}

	resp := map[string]interface{}{
		"ready":     ready,
		"checks":    checks,
		"timestamp": time.Now(),
	}

	if ready {
		respondJSON(w, http.StatusOK, resp)
	} else {
		respondJSON(w, http.StatusServiceUnavailable, resp)
	}
}

// LivenessCheck handles GET /livez - indicates if the service is alive
func (h *APIHandler) LivenessCheck(w http.ResponseWriter, r *http.Request) {
	// Liveness is simple - if we can respond, we're alive
	resp := map[string]interface{}{
		"alive":     true,
		"timestamp": time.Now(),
	}
	respondJSON(w, http.StatusOK, resp)
}

// ============================================
// Helper Functions
// ============================================

func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func respondError(w http.ResponseWriter, err ErrorResponse) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(err.Status)
	json.NewEncoder(w).Encode(err)
}

func getBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s", scheme, r.Host)
}

func parseJobState(s string) scheduler.JobState {
	switch strings.ToUpper(s) {
	case "PENDING", "PD":
		return scheduler.JobStatePending
	case "RUNNING", "R":
		return scheduler.JobStateRunning
	case "COMPLETED", "CD":
		return scheduler.JobStateCompleted
	case "FAILED", "F":
		return scheduler.JobStateFailed
	case "CANCELLED", "CA":
		return scheduler.JobStateCancelled
	default:
		return ""
	}
}

func parseIntQuery(query map[string][]string, key string, defaultVal int) int {
	if vals, ok := query[key]; ok && len(vals) > 0 {
		if val, err := strconv.Atoi(vals[0]); err == nil {
			return val
		}
	}
	return defaultVal
}

func parseMemoryToGB(memStr string) int {
	if memStr == "" {
		return 0
	}
	var value int
	var unit string
	fmt.Sscanf(memStr, "%d%s", &value, &unit)
	switch unit {
	case "G", "GB", "Gi", "GiB":
		return value
	case "M", "MB", "Mi", "MiB":
		return value / 1024
	case "T", "TB", "Ti", "TiB":
		return value * 1024
	default:
		return 0
	}
}

func jobRecordToResponse(job *jobs.JobRecord) *JobResponse {
	resp := &JobResponse{
		JobID:        job.JobID,
		JobName:      job.JobName,
		User:         job.User,
		Account:      job.Account,
		Partition:    job.Partition,
		QOS:          job.QOS,
		State:        string(job.State),
		Reason:       job.Reason,
		SubmitTime:   job.SubmitTime,
		Nodes:        job.Nodes,
		CPUs:         job.CPUs,
		GPUs:         job.GPUs,
		Memory:       job.Memory,
		WorkloadType: job.WorkloadType.String(),
		NodeList:     job.NodeList,
		ExitCode:     job.ExitCode,
		Namespace:    job.Namespace,
		WorkloadName: job.WorkloadName,
	}

	if !job.StartTime.IsZero() {
		resp.StartTime = &job.StartTime
	}
	if !job.EndTime.IsZero() {
		resp.EndTime = &job.EndTime
	}
	if job.TimeLimit > 0 {
		resp.TimeLimit = job.TimeLimit.String()
	}

	return resp
}

func parseLogLines(logs string) []LogEntry {
	lines := strings.Split(logs, "\n")
	entries := make([]LogEntry, 0, len(lines))

	for _, line := range lines {
		if line == "" {
			continue
		}
		entries = append(entries, LogEntry{
			Timestamp: time.Now(),
			Source:    "stdout",
			Line:      line,
		})
	}

	return entries
}

func parseGPUMemory(memStr string) int {
	// Parse strings like "16GB", "40GB", "80GB"
	if memStr == "" {
		return 0
	}
	var value int
	fmt.Sscanf(memStr, "%d", &value)
	return value
}
