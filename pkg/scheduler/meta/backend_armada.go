// Armada backend driver for meta-scheduler
// Armada is a multi-cluster batch scheduling system
// Best for: Multi-cluster batch workloads, large-scale ETL, fair-share scheduling
package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// ArmadaDriver implements BackendDriver for Armada
// Armada (github.com/armadaproject/armada) is a multi-cluster batch scheduler
type ArmadaDriver struct {
	// API connection
	apiEndpoint string
	httpClient  *http.Client

	// Queue and job set configuration
	defaultQueue  string
	defaultJobSet string
}

// ArmadaConfig configures the Armada driver
type ArmadaConfig struct {
	APIEndpoint   string
	DefaultQueue  string
	DefaultJobSet string
}

// NewArmadaDriver creates a new Armada backend driver
func NewArmadaDriver(config *ArmadaConfig) *ArmadaDriver {
	return &ArmadaDriver{
		apiEndpoint:   config.APIEndpoint,
		defaultQueue:  config.DefaultQueue,
		defaultJobSet: config.DefaultJobSet,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Name returns the backend name
func (d *ArmadaDriver) Name() SchedulerBackend {
	return BackendArmada
}

// Capabilities returns Armada's capabilities
func (d *ArmadaDriver) Capabilities() *BackendCapabilities {
	return &BackendCapabilities{
		Backend:                BackendArmada,
		SupportsGangScheduling: true,  // Via pod groups
		SupportsTopologyAware:  false, // Armada focuses on multi-cluster, not topology
		SupportsPreemption:     true,  // Priority-based preemption
		SupportsCheckpointing:  false, // Application-level
		SupportsFairShare:      true,  // Excellent fair-share across queues
		SupportsBackfill:       true,  // Queue-based backfill
		SupportsMultiCluster:   true,  // Primary strength - multi-cluster orchestration
		SupportsDRA:            false, // K8s-native feature
		SupportsMIG:            false,
		SupportsTimeSlicing:    false,
		SupportsKarpenter:      false,
		MaxNodesPerJob:         1000,  // Per job across clusters
		MaxGPUsPerJob:          8192,  // Distributed across clusters
		SchedulingLatencyP99:   1 * time.Second, // Higher latency due to multi-cluster
		OptimalWorkloadClasses: []WorkloadClass{
			ClassGenericBatch,  // Batch jobs
			ClassETL,           // ETL pipelines
			ClassLargeTraining, // Large distributed training
		},
	}
}

// Health checks Armada's health
func (d *ArmadaDriver) Health(ctx context.Context) (*BackendHealth, error) {
	url := fmt.Sprintf("%s/health", d.apiEndpoint)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return &BackendHealth{
			Backend: BackendArmada,
			Healthy: false,
		}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return &BackendHealth{
			Backend: BackendArmada,
			Healthy: false,
		}, fmt.Errorf("armada health check failed: %d", resp.StatusCode)
	}

	// Get queue depth from queue info
	queueDepth, pendingJobs := d.getQueueStats(ctx)

	return &BackendHealth{
		Backend:       BackendArmada,
		Healthy:       true,
		QueueDepth:    queueDepth,
		PendingJobs:   pendingJobs,
		LastHeartbeat: time.Now(),
	}, nil
}

// getQueueStats fetches queue statistics
func (d *ArmadaDriver) getQueueStats(ctx context.Context) (int, int) {
	url := fmt.Sprintf("%s/api/v1/queue/%s", d.apiEndpoint, d.defaultQueue)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return 0, 0
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return 0, 0
	}
	defer resp.Body.Close()

	var queueInfo struct {
		Name           string `json:"name"`
		JobsPending    int    `json:"jobsPending"`
		JobsRunning    int    `json:"jobsRunning"`
		JobsQueued     int    `json:"jobsQueued"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&queueInfo); err != nil {
		return 0, 0
	}

	return queueInfo.JobsQueued + queueInfo.JobsRunning, queueInfo.JobsPending
}

// ArmadaJobSpec represents an Armada job specification
type ArmadaJobSpec struct {
	Queue         string
	JobSetID      string
	Priority      float64
	Namespace     string
	ClientID      string

	// Pod spec
	PodSpec       *corev1.PodSpec

	// Resource requirements
	CPURequest    string
	MemoryRequest string
	GPURequest    int
	GPUType       string

	// Scheduling preferences
	Annotations   map[string]string
	Labels        map[string]string
	NodeSelectors map[string]string
	Tolerations   []corev1.Toleration

	// Gang scheduling
	GangCardinality int // Number of pods that must be scheduled together
	GangID          string
}

// Submit submits a job to Armada
func (d *ArmadaDriver) Submit(ctx context.Context, workload interface{}, config map[string]interface{}) (string, error) {
	var jobSpec *ArmadaJobSpec

	switch w := workload.(type) {
	case *ArmadaJobSpec:
		jobSpec = w
	case *corev1.PodSpec:
		jobSpec = d.podSpecToArmadaJob(w, config)
	default:
		return "", fmt.Errorf("unsupported workload type for Armada: %T", workload)
	}

	// Apply config overrides
	if queue, ok := config["queue"].(string); ok {
		jobSpec.Queue = queue
	}
	if jobSet, ok := config["job_set"].(string); ok {
		jobSpec.JobSetID = jobSet
	}
	if priority, ok := config["priority"].(float64); ok {
		jobSpec.Priority = priority
	}
	if gangSize, ok := config["gang_size"].(int); ok {
		jobSpec.GangCardinality = gangSize
	}

	// Set defaults
	if jobSpec.Queue == "" {
		jobSpec.Queue = d.defaultQueue
	}
	if jobSpec.JobSetID == "" {
		jobSpec.JobSetID = d.defaultJobSet
	}
	if jobSpec.Priority == 0 {
		jobSpec.Priority = 50 // Default medium priority
	}

	// Build Armada submit request
	submitReq := d.buildSubmitRequest(jobSpec)

	return d.submitToArmada(ctx, submitReq)
}

// podSpecToArmadaJob converts a PodSpec to ArmadaJobSpec
func (d *ArmadaDriver) podSpecToArmadaJob(podSpec *corev1.PodSpec, config map[string]interface{}) *ArmadaJobSpec {
	job := &ArmadaJobSpec{
		PodSpec:       podSpec,
		Namespace:     "default",
		Annotations:   make(map[string]string),
		Labels:        make(map[string]string),
		NodeSelectors: make(map[string]string),
	}

	// Extract resource requests from first container
	if len(podSpec.Containers) > 0 {
		container := podSpec.Containers[0]
		if cpu := container.Resources.Requests.Cpu(); cpu != nil {
			job.CPURequest = cpu.String()
		}
		if mem := container.Resources.Requests.Memory(); mem != nil {
			job.MemoryRequest = mem.String()
		}
		if gpu := container.Resources.Requests[corev1.ResourceName("nvidia.com/gpu")]; !gpu.IsZero() {
			job.GPURequest = int(gpu.Value())
		}
	}

	return job
}

// buildSubmitRequest builds the Armada API request
func (d *ArmadaDriver) buildSubmitRequest(spec *ArmadaJobSpec) map[string]interface{} {
	// Build pod spec for Armada
	podSpec := spec.PodSpec
	if podSpec == nil {
		podSpec = &corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:    "main",
					Image:   "alpine:latest",
					Command: []string{"sleep", "infinity"},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{},
						Limits:   corev1.ResourceList{},
					},
				},
			},
			RestartPolicy: corev1.RestartPolicyNever,
		}
	}

	// Add GPU resources if specified
	if spec.GPURequest > 0 {
		gpuQuantity := resource.MustParse(fmt.Sprintf("%d", spec.GPURequest))
		if len(podSpec.Containers) > 0 {
			if podSpec.Containers[0].Resources.Requests == nil {
				podSpec.Containers[0].Resources.Requests = corev1.ResourceList{}
			}
			if podSpec.Containers[0].Resources.Limits == nil {
				podSpec.Containers[0].Resources.Limits = corev1.ResourceList{}
			}
			podSpec.Containers[0].Resources.Requests[corev1.ResourceName("nvidia.com/gpu")] = gpuQuantity
			podSpec.Containers[0].Resources.Limits[corev1.ResourceName("nvidia.com/gpu")] = gpuQuantity
		}
	}

	// Build the submit request
	request := map[string]interface{}{
		"queue":    spec.Queue,
		"jobSetId": spec.JobSetID,
		"jobs": []map[string]interface{}{
			{
				"priority":  spec.Priority,
				"namespace": spec.Namespace,
				"clientId":  spec.ClientID,
				"podSpec":   podSpec,
				"annotations": spec.Annotations,
				"labels":      spec.Labels,
			},
		},
	}

	// Add gang scheduling if specified
	if spec.GangCardinality > 1 {
		for i := range request["jobs"].([]map[string]interface{}) {
			request["jobs"].([]map[string]interface{})[i]["annotations"] = map[string]string{
				"armadaproject.io/gangCardinality": fmt.Sprintf("%d", spec.GangCardinality),
				"armadaproject.io/gangId":          spec.GangID,
			}
		}
	}

	return request
}

// submitToArmada submits the request to Armada API
func (d *ArmadaDriver) submitToArmada(ctx context.Context, request map[string]interface{}) (string, error) {
	url := fmt.Sprintf("%s/api/v1/job/submit", d.apiEndpoint)

	body, err := json.Marshal(request)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("armada submit failed: %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var submitResp struct {
		JobResponseItems []struct {
			JobID string `json:"jobId"`
			Error string `json:"error"`
		} `json:"jobResponseItems"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&submitResp); err != nil {
		return "", err
	}

	if len(submitResp.JobResponseItems) == 0 {
		return "", fmt.Errorf("no job response from Armada")
	}

	if submitResp.JobResponseItems[0].Error != "" {
		return "", fmt.Errorf("armada error: %s", submitResp.JobResponseItems[0].Error)
	}

	return fmt.Sprintf("armada/%s", submitResp.JobResponseItems[0].JobID), nil
}

// GetStatus gets job status from Armada
func (d *ArmadaDriver) GetStatus(ctx context.Context, jobID string) (*JobStatus, error) {
	armadaJobID, err := d.parseArmadaJobID(jobID)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/api/v1/job/%s/status", d.apiEndpoint, armadaJobID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("armada job status failed: %d", resp.StatusCode)
	}

	var statusResp struct {
		JobID    string `json:"jobId"`
		State    string `json:"state"`
		Queue    string `json:"queue"`
		JobSetID string `json:"jobSetId"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&statusResp); err != nil {
		return nil, err
	}

	return &JobStatus{
		JobID:   jobID,
		Name:    statusResp.JobID,
		Backend: BackendArmada,
		Cluster: statusResp.Queue, // Use queue as cluster identifier
		Status:  d.mapArmadaState(statusResp.State),
	}, nil
}

// mapArmadaState maps Armada job states to our standard states
func (d *ArmadaDriver) mapArmadaState(state string) string {
	switch state {
	case "QUEUED":
		return "pending"
	case "PENDING":
		return "pending"
	case "RUNNING":
		return "running"
	case "SUCCEEDED":
		return "completed"
	case "FAILED":
		return "failed"
	case "CANCELLED":
		return "cancelled"
	case "PREEMPTED":
		return "preempted"
	default:
		return state
	}
}

// Cancel cancels an Armada job
func (d *ArmadaDriver) Cancel(ctx context.Context, jobID string) error {
	armadaJobID, err := d.parseArmadaJobID(jobID)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/api/v1/job/%s/cancel", d.apiEndpoint, armadaJobID)

	req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
	if err != nil {
		return err
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("armada cancel failed: %d", resp.StatusCode)
	}

	return nil
}

// ListJobs lists jobs in Armada
func (d *ArmadaDriver) ListJobs(ctx context.Context, filter JobFilter) ([]*JobStatus, error) {
	// Build query parameters
	queue := d.defaultQueue
	if filter.Cluster != nil {
		queue = *filter.Cluster
	}

	url := fmt.Sprintf("%s/api/v1/queue/%s/jobs", d.apiEndpoint, queue)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var jobsResp struct {
		Jobs []struct {
			JobID string `json:"jobId"`
			State string `json:"state"`
			Queue string `json:"queue"`
		} `json:"jobs"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&jobsResp); err != nil {
		return nil, err
	}

	var jobs []*JobStatus
	for _, j := range jobsResp.Jobs {
		status := &JobStatus{
			JobID:   fmt.Sprintf("armada/%s", j.JobID),
			Name:    j.JobID,
			Backend: BackendArmada,
			Cluster: j.Queue,
			Status:  d.mapArmadaState(j.State),
		}

		// Apply filters
		if filter.Status != nil && status.Status != *filter.Status {
			continue
		}

		jobs = append(jobs, status)
	}

	return jobs, nil
}

// parseArmadaJobID parses "armada/xxx" to the actual job ID
func (d *ArmadaDriver) parseArmadaJobID(jobID string) (string, error) {
	if len(jobID) > 7 && jobID[:7] == "armada/" {
		return jobID[7:], nil
	}
	return jobID, nil
}
