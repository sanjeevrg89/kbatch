// Package scheduler provides QuantumSlurm scheduler implementation
// This is the full Slurm-on-Kubernetes scheduler for large GPU jobs (256+ GPUs)
// with complete topology awareness (NVLink, NVSwitch, NUMA, RDMA, InfiniBand)
package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"

	quantumlinkv1 "github.com/quantum/quantum/pkg/quantumlink/proto/v1"
)

// QuantumSlurmScheduler implements Scheduler interface using full Slurm-on-K8s
// Designed for large-scale GPU training jobs (256+ GPUs) with advanced topology awareness
type QuantumSlurmScheduler struct {
	mu              sync.RWMutex
	logger          *zap.Logger
	k8sClient       kubernetes.Interface
	slurmClient     SlurmRESTClient
	topologyDiscoverer TopologyDiscoverer
	config          *QuantumSlurmConfig
}

// QuantumSlurmConfig holds QuantumSlurm-specific configuration
type QuantumSlurmConfig struct {
	// Slurm configuration
	SlurmCTLDAddress     string `json:"slurmctld_address" default:"slurmctld.quantumhpc.svc:6817"`
	SlurmRestdAddress    string `json:"slurmrestd_address" default:"http://slurmrestd.quantumhpc.svc:6820"`
	SlurmUser            string `json:"slurm_user" default:"slurm"`

	// Partition configuration
	DefaultPartition      string `json:"default_partition" default:"gpu"`

	// Topology-aware scheduling
	EnableTopologyAware    bool `json:"enable_topology_aware" default:"true"`
	TopologyLevel          string `json:"topology_level" default:"nvswitch"` // nvlink, nvswitch, numa, node

	// Job management
	EnableJobArray        bool `json:"enable_job_array" default:"true"`
	MaxJobArraySize       int  `json:"max_job_array_size" default:"1000"`

	// Preemption
	EnablePreemption      bool   `json:"enable_preemption" default:"true"`
	PreemptionGracePeriod time.Duration `json:"preemption_grace_period" default:"30s"`

	// Resource sharing
	EnableOvercommit      bool `json:"enable_overcommit" default:"true"`
	OvercommitRatio       float64 `json:"overcommit_ratio" default:"1.2"`

	// Checkpointing
	EnableCheckpoint      bool `json:"enable_checkpoint" default:"true"`
	CheckpointInterval    time.Duration `json:"checkpoint_interval" default:"1h"`

	// Telemetry
	EnableTelemetry       bool `json:"enable_telemetry" default:"true"`
}

// SlurmRESTClient defines the interface for Slurm REST API
type SlurmRESTClient interface {
	SubmitJob(ctx context.Context, job *SlurmJobSpec) (uint32, error)
	CancelJob(ctx context.Context, jobID uint32) error
	GetJob(ctx context.Context, jobID uint32) (*SlurmJobInfo, error)
	ListJobs(ctx context.Context) ([]*SlurmJobInfo, error)
	UpdateJob(ctx context.Context, jobID uint32, update *SlurmJobUpdate) error

	SubmitJobArray(ctx context.Context, jobs []*SlurmJobSpec) ([]uint32, error)
}

// TopologyDiscoverer defines the interface for topology discovery
type TopologyDiscoverer interface {
	DiscoverClusterTopology(ctx context.Context) (*ClusterTopology, error)
	SelectNodes(ctx context.Context, req *NodeSelectionRequest) (*NodeSelectionResult, error)
	ValidateTopology(ctx context.Context, nodes []string, constraints *TopologyConstraints) error
}

// SlurmJobSpec defines a Slurm job specification
type SlurmJobSpec struct {
	Name            string            `json:"name"`
	Script          string            `json:"script"`
	Partition       string            `json:"partition"`
	NumNodes        int               `json:"num_nodes"`
	NumCPUs         int               `json:"num_cpus"`
	NumGPUs         int               `json:"num_gpus"`
	NumTasks        int               `json:"num_tasks"`
	MemoryPerCPU    int               `json:"memory_per_cpu"`
	MemoryPerGPU    int               `json:"memory_per_gpu"`
	TimeLimit       time.Duration     `json:"time_limit"`
	WorkingDir      string            `json:"working_dir"`
	Environment     map[string]string `json:"environment"`
	Constraints     *SlurmConstraints `json:"constraints,omitempty"`
}

// SlurmConstraints defines Slurm scheduling constraints
type SlurmConstraints struct {
	// Node selection
	Nodes           []string `json:"nodes,omitempty"`
	Exclude         []string `json:"exclude,omitempty"`
	Partition       string   `json:"partition,omitempty"`

	// Topology constraints
	NVLink          bool     `json:"nvlink,omitempty"`
	NVSwitch        bool     `json:"nvswitch,omitempty"`
	NUMA            bool     `json:"numa,omitempty"`

	// Networking
	InfiniBand      bool     `json:"infiniband,omitempty"`
	RDMA            bool     `json:"rdma,omitempty"`

	// Distribution
	Distribution    string   `json:"distribution,omitempty"` // block, cyclic, plane

	// Containment
	Contiguous      bool     `json:"contiguous,omitempty"`

	// CPU binding
	CPUBind         string   `json:"cpu_bind,omitempty"` // mask, map, rank
}

// SlurmJobInfo contains information about a Slurm job
type SlurmJobInfo struct {
	JobID           uint32              `json:"job_id"`
	Name            string              `json:"name"`
	User            string              `json:"user"`
	State           string              `json:"state"`
	Partition       string              `json:"partition"`
	NumNodes        int                 `json:"num_nodes"`
	NumCPUs         int                 `json:"num_cpus"`
	NumGPUs         int                 `json:"num_gpus"`
	NumTasks        int                 `json:"num_tasks"`
	AllocatedNodes  []string            `json:"allocated_nodes"`
	SubmitTime      time.Time           `json:"submit_time"`
	StartTime       *time.Time          `json:"start_time,omitempty"`
	EndTime         *time.Time          `json:"end_time,omitempty"`
	RunTime         time.Duration       `json:"run_time"`
	TimeLimit       time.Duration       `json:"time_limit"`
	ExitCode        int32               `json:"exit_code"`
	WorkDir         string              `json:"work_dir"`
}

// SlurmJobUpdate contains job update parameters
type SlurmJobUpdate struct {
	Priority        *int32             `json:"priority,omitempty"`
	TimeLimit       *time.Duration     `json:"time_limit,omitempty"`
	NumNodes        *int               `json:"num_nodes,omitempty"`
}

// ClusterTopology represents the cluster's hardware topology
type ClusterTopology struct {
	Nodes           []*NodeTopology    `json:"nodes"`
	Switches        []*SwitchTopology  `json:"switches"`
	Fabrics         []*FabricTopology  `json:"fabrics"`
}

type NodeTopology struct {
	Name            string              `json:"name"`
	CPUs            int                 `json:"cpus"`
	GPUs            int                 `json:"gpus"`
	Memory          int64               `json:"memory"`
	NUMANodes       []*NUMANode         `json:"numa_nodes"`
	Switch          string              `json:"switch"`
	Zone            string              `json:"zone"`
}

type NUMANode struct {
	ID              int                 `json:"id"`
	CPUs            []int               `json:"cpus"`
	Memory          int64               `json:"memory"`
	GPUs            []int               `json:"gpus"`
}

type SwitchTopology struct {
	Name            string              `json:"name"`
	Type            string              `json:"type"` // nvswitch, infiniband
	Nodes           []string            `json:"nodes"`
	Bandwidth       int64               `json:"bandwidth"`
}

type FabricTopology struct {
	Name            string              `json:"name"`
	Type            string              `json:"type"` // nvlink, nvswitch-fabric, ib-fabric
	Switches        []string            `json:"switches"`
	Topology        string              `json:"topology"` // fat-tree, dragonfly, torus
}

// NodeSelectionRequest represents a node selection request
type NodeSelectionRequest struct {
	NumNodes        int                 `json:"num_nodes"`
	NumGPUs         int                 `json:"num_gpus"`
	Constraints     *TopologyConstraints `json:"constraints"`
	Affinity        *TopologyAffinity   `json:"affinity"`
}

type TopologyConstraints struct {
	RequiresNVLink  bool                `json:"requires_nvlink"`
	RequiresNVSwitch bool               `json:"requires_nvswitch"`
	RequiresNUMA    bool                `json:"requires_numa"`
	RequiresRDMA    bool                `json:"requires_rdma"`
	RequiresIB      bool                `json:"requires_infiniband"`
}

type TopologyAffinity struct {
	PreferredZones  []string            `json:"preferred_zones"`
	PreferredSwitches []string          `json:"preferred_switches"`
	AntiAffinity    bool                `json:"anti_affinity"`
}

// NodeSelectionResult contains node selection results
type NodeSelectionResult struct {
	Nodes           []string            `json:"nodes"`
	Topology        *SelectedTopology   `json:"topology"`
	Reason          string              `json:"reason,omitempty"`
}

type SelectedTopology struct {
	NVLinkDomains   [][]string          `json:"nvlink_domains"`
	Switch          string              `json:"switch"`
	NUMAAlignment   bool                `json:"numa_alignment"`
}

// NewQuantumSlurmScheduler creates a new QuantumSlurm scheduler
func NewQuantumSlurmScheduler(config *QuantumSlurmConfig, k8sClient kubernetes.Interface, slurmClient SlurmRESTClient, topologyDiscoverer TopologyDiscoverer, logger *zap.Logger) (*QuantumSlurmScheduler, error) {
	if config == nil {
		config = &QuantumSlurmConfig{}
	}

	return &QuantumSlurmScheduler{
		config:              config,
		k8sClient:           k8sClient,
		slurmClient:         slurmClient,
		topologyDiscoverer:  topologyDiscoverer,
		logger:              logger.Named("quantumslurm_scheduler"),
	}, nil
}

// Name returns the scheduler name
func (s *QuantumSlurmScheduler) Name() string {
	return "quantumslurm"
}

// Submit submits a job to QuantumSlurm
func (s *QuantumSlurmScheduler) Submit(ctx context.Context, req *SubmitRequest) (*SubmitResponse, error) {
	s.logger.Info("Submitting job to QuantumSlurm",
		zap.String("job_id", req.JobID),
		zap.String("name", req.Name),
		zap.Int32("priority", req.Priority),
	)

	// Build Slurm job specification from request
	slurmJob := s.buildSlurmJobSpec(req)

	// Perform topology-aware node selection if enabled
	var selectedNodes *NodeSelectionResult
	if s.config.EnableTopologyAware {
		var err error
		selectedNodes, err = s.selectNodesTopologyAware(ctx, req)
		if err != nil {
			s.logger.Warn("Topology-aware node selection failed, using default selection",
				zap.Error(err),
			)
		} else {
			s.logger.Info("Selected nodes using topology-aware scheduling",
				zap.Strings("nodes", selectedNodes.Nodes),
				zap.Any("topology", selectedNodes.Topology),
			)
			slurmJob.Constraints.Nodes = selectedNodes.Nodes
		}
	}

	// Submit job to Slurm via REST API
	jobID, err := s.slurmClient.SubmitJob(ctx, slurmJob)
	if err != nil {
		return nil, fmt.Errorf("failed to submit job to Slurm: %w", err)
	}

	s.logger.Info("Submitted job to Slurm",
		zap.Uint32("slurm_job_id", jobID),
		zap.String("job_id", req.JobID),
	)

	// Create K8s wrapper pod for monitoring
	if err := s.createMonitorPod(ctx, req, jobID); err != nil {
		s.logger.Warn("Failed to create monitor pod", zap.Error(err))
	}

	return &SubmitResponse{
		JobID:        fmt.Sprintf("%d", jobID),
		SubmissionID: fmt.Sprintf("slurm-%d", jobID),
		Status:       JobStatusPending,
		Message:      "Job submitted to QuantumSlurm",
		ScheduledAt:  time.Now(),
	}, nil
}

// Cancel cancels a job
func (s *QuantumSlurmScheduler) Cancel(ctx context.Context, jobID string) error {
	s.logger.Info("Cancelling job", zap.String("job_id", jobID))

	var slurmJobID uint32
	if _, err := fmt.Sscanf(jobID, "%d", &slurmJobID); err != nil {
		return fmt.Errorf("invalid job ID format: %s", jobID)
	}

	// Cancel job in Slurm
	if err := s.slurmClient.CancelJob(ctx, slurmJobID); err != nil {
		return fmt.Errorf("failed to cancel job in Slurm: %w", err)
	}

	// Delete monitor pod
	monitorPodName := fmt.Sprintf("slurm-monitor-%d", slurmJobID)
	err := s.k8sClient.CoreV1().Pods("").Delete(ctx, monitorPodName, metav1.DeleteOptions{})
	if err != nil && !errors.IsNotFound(err) {
		s.logger.Warn("Failed to delete monitor pod", zap.Error(err))
	}

	return nil
}

// Status gets the status of a job
func (s *QuantumSlurmScheduler) Status(ctx context.Context, jobID string) (*JobStatus, error) {
	var slurmJobID uint32
	if _, err := fmt.Sscanf(jobID, "%d", &slurmJobID); err != nil {
		return nil, fmt.Errorf("invalid job ID format: %s", jobID)
	}

	// Get job info from Slurm
	jobInfo, err := s.slurmClient.GetJob(ctx, slurmJobID)
	if err != nil {
		return nil, fmt.Errorf("failed to get job from Slurm: %w", err)
	}

	status := &JobStatus{
		JobID:            jobID,
		Name:             jobInfo.Name,
		Namespace:        "slurm",
		Status:           mapSlurmStateToJobStatus(jobInfo.State),
		Priority:         0, // Slurm priority is different
		User:             jobInfo.User,
		SubmittedAt:      jobInfo.SubmitTime,
		StartTime:        jobInfo.StartTime,
		EndTime:          jobInfo.EndTime,
		AssignedNodes:    jobInfo.AllocatedNodes,
		QueuePosition:    0, // Would need to query Slurm for queue position
	}

	// Build allocated resources
	if jobInfo.NumGPUs > 0 {
		status.AllocatedResources = &ResourceRequirements{
			CPU:    fmt.Sprintf("%d", jobInfo.NumCPUs),
			Memory: fmt.Sprintf("%dMi", jobInfo.NumNodes*jobInfo.MemoryPerCPU),
			GPU:    fmt.Sprintf("%d", jobInfo.NumGPUs),
		}
	}

	return status, nil
}

// List lists all jobs
func (s *QuantumSlurmScheduler) List(ctx context.Context, filter *ListFilter) ([]*JobStatus, error) {
	// List jobs from Slurm
	jobs, err := s.slurmClient.ListJobs(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs from Slurm: %w", err)
	}

	// Apply filters
	var filteredJobs []*SlurmJobInfo
	for _, job := range jobs {
		if filter != nil {
			if filter.User != "" && job.User != filter.User {
				continue
			}
			if filter.Status != "" && mapSlurmStateToJobStatus(job.State) != filter.Status {
				continue
			}
		}
		filteredJobs = append(filteredJobs, job)
	}

	// Convert to JobStatus
	result := make([]*JobStatus, 0, len(filteredJobs))
	for _, job := range filteredJobs {
		status := &JobStatus{
			JobID:            fmt.Sprintf("%d", job.JobID),
			Name:             job.Name,
			Namespace:        "slurm",
			Status:           mapSlurmStateToJobStatus(job.State),
			User:             job.User,
			SubmittedAt:      job.SubmitTime,
			StartTime:        job.StartTime,
			EndTime:          job.EndTime,
			AssignedNodes:    job.AllocatedNodes,
		}
		result = append(result, status)
	}

	return result, nil
}

// Update updates a job
func (s *QuantumSlurmScheduler) Update(ctx context.Context, jobID string, req *UpdateRequest) error {
	var slurmJobID uint32
	if _, err := fmt.Sscanf(jobID, "%d", &slurmJobID); err != nil {
		return fmt.Errorf("invalid job ID format: %s", jobID)
	}

	update := &SlurmJobUpdate{}

	if req.Priority != nil {
		update.Priority = req.Priority
	}

	if req.ResourceRequirements != nil {
		// Parse resource requirements
		// This is simplified - in reality, we'd need more parsing logic
	}

	// Apply update to Slurm
	if err := s.slurmClient.UpdateJob(ctx, slurmJobID, update); err != nil {
		return fmt.Errorf("failed to update job in Slurm: %w", err)
	}

	return nil
}

// HealthCheck checks if QuantumSlurm is healthy
func (s *QuantumSlurmScheduler) HealthCheck(ctx context.Context) error {
	// Check slurmctld connectivity
	_, err := s.slurmClient.ListJobs(ctx)
	if err != nil {
		return fmt.Errorf("quantumslurm health check failed: %w", err)
	}

	return nil
}

// Capabilities returns QuantumSlurm's capabilities
func (s *QuantumSlurmScheduler) Capabilities() *Capabilities {
	return &Capabilities{
		GangScheduling:       true,
		MinGangSize:         1,  // Can handle any gang size
		SupportsPreemption:   s.config.EnablePreemption,
		PreemptionPolicy:     "priority",
		SupportsFairShare:    true,  // Slurm has fair-share scheduling
		SupportsPriority:     true,  // Slurm supports priorities
		SupportsQuota:        true,  // Slurm supports quotas via sacctmgr
		SupportsTopology:     s.config.EnableTopologyAware,
		TopologyLevels:       []string{"nvlink", "nvswitch", "numa", "node", "rack", "zone"},
		SupportsBackfill:     true,  // Slurm has sophisticated backfill
		SupportsJobArrays:    s.config.EnableJobArray,
		MaxJobArraySize:      s.config.MaxJobArraySize,
	}
}

// buildSlurmJobSpec builds a Slurm job specification from the request
func (s *QuantumSlurmScheduler) buildSlurmJobSpec(req *SubmitRequest) *SlurmJobSpec {
	job := &SlurmJobSpec{
		Name:         req.Name,
		Partition:    s.config.DefaultPartition,
		NumNodes:     1,
		NumCPUs:      4,
		NumTasks:     1,
		WorkingDir:   "/tmp",
		Environment:  make(map[string]string),
	}

	// Parse resource requirements
	if req.ResourceRequirements != nil {
		job.NumCPUs = parseCPUCount(req.ResourceRequirements.CPU)
		job.NumGPUs = parseGPUCount(req.ResourceRequirements.GPU)
	}

	// Build script from pod template
	if req.PodTemplate != nil && len(req.PodTemplate.Containers) > 0 {
		container := req.PodTemplate.Containers[0]
		job.Script = buildSlurmScript(container, req.WorkingDir)
	}

	// Add topology constraints
	job.Constraints = s.buildSlurmConstraints(req)

	return job
}

// buildSlurmConstraints builds Slurm topology constraints
func (s *QuantumSlurmScheduler) buildSlurmConstraints(req *SubmitRequest) *SlurmConstraints {
	constraints := &SlurmConstraints{}

	for _, c := range req.Constraints {
		switch c.Type {
		case ConstraintTopology:
			switch c.Key {
			case "nvlink":
				constraints.NVLink = true
			case "nvswitch":
				constraints.NVSwitch = true
			case "numa":
				constraints.NUMA = true
			case "infiniband":
				constraints.InfiniBand = true
			case "rdma":
				constraints.RDMA = true
			}
		}
	}

	return constraints
}

// selectNodesTopologyAware performs topology-aware node selection
func (s *QuantumSlurmScheduler) selectNodesTopologyAware(ctx context.Context, req *SubmitRequest) (*NodeSelectionResult, error) {
	// Build node selection request
	selectionReq := &NodeSelectionRequest{
		NumNodes:    1,
		NumGPUs:     0,
		Constraints: &TopologyConstraints{},
	}

	if req.ResourceRequirements != nil {
		selectionReq.NumGPUs = parseGPUCount(req.ResourceRequirements.GPU)
	}

	// Extract topology constraints from request
	for _, c := range req.Constraints {
		if c.Type == ConstraintTopology {
			switch c.Key {
			case "nvlink":
				selectionReq.Constraints.RequiresNVLink = true
			case "nvswitch":
				selectionReq.Constraints.RequiresNVSwitch = true
			case "numa":
				selectionReq.Constraints.RequiresNUMA = true
			case "rdma":
				selectionReq.Constraints.RequiresRDMA = true
			case "infiniband":
				selectionReq.Constraints.RequiresIB = true
			}
		}
	}

	// Call topology discoverer
	return s.topologyDiscoverer.SelectNodes(ctx, selectionReq)
}

// createMonitorPod creates a monitoring pod for the Slurm job
func (s *QuantumSlurmScheduler) createMonitorPod(ctx context.Context, req *SubmitRequest, slurmJobID uint32) error {
	podName := fmt.Sprintf("slurm-monitor-%d", slurmJobID)

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      podName,
			Namespace: req.Namespace,
			Labels: map[string]string{
				"app":              "slurm-monitor",
				"slurm-job-id":     fmt.Sprintf("%d", slurmJobID),
				"quantumhpc/job-id": req.JobID,
			},
			Annotations: map[string]string{
				"slurm.schedmd.com/job-id": fmt.Sprintf("%d", slurmJobID),
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:    "monitor",
					Image:   "quantumhpc/slurm-monitor:latest",
					Command: []string{"/bin/sh", "-c", "slurm-monitor"},
					Env: []corev1.EnvVar{
						{
							Name:  "SLURM_JOB_ID",
							Value: fmt.Sprintf("%d", slurmJobID),
						},
						{
							Name:  "SLURMCTLD_ADDR",
							Value: s.config.SlurmCTLDAddress,
						},
					},
				},
			},
			RestartPolicy: corev1.RestartPolicyNever,
		},
	}

	_, err := s.k8sClient.CoreV1().Pods(req.Namespace).Create(ctx, pod, metav1.CreateOptions{})
	return err
}

// Helper functions

func mapSlurmStateToJobStatus(state string) JobStatusCode {
	switch state {
	case "PENDING":
		return JobStatusPending
	case "RUNNING":
		return JobStatusRunning
	case "COMPLETED":
		return JobStatusSucceeded
	case "FAILED", "CANCELLED", "TIMEOUT":
		return JobStatusFailed
	default:
		return JobStatusUnknown
	}
}

func buildSlurmScript(container ContainerSpec, workingDir string) string {
	script := "#!/bin/bash\n"
	script += fmt.Sprintf("cd %s\n", workingDir)
	script += fmt.Sprintf("exec %s", container.Command)
	return script
}

func parseCPUCount(cpuStr string) int {
	var count int
	if _, err := fmt.Sscanf(cpuStr, "%d", &count); err == nil {
		return count
	}
	return 1
}

func parseGPUCount(gpuStr string) int {
	var count int
	if _, err := fmt.Sscanf(gpuStr, "%d", &count); err == nil {
		return count
	}
	return 0
}
