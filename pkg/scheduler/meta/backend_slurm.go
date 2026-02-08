// Slurm backend driver for meta-scheduler
// Supports: Native Slurm, SUNK (Slurm on Kubernetes), Slinky
// Connection modes:
// - RELAY (recommended): Agent-based, outbound connection, minimal egress
// - REST: Direct to slurmrestd API
// - SSH: Legacy SSH-based connection
// - LOCAL: For testing or co-located deployments
package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/relay"
	"github.com/lifeiscrazy/quantumhpc/pkg/relay/server"
)

// SlurmDriver implements BackendDriver for Slurm
// Works with:
// - Quantum Agent (relay mode - RECOMMENDED)
// - Native Slurm clusters (via slurmctld REST API or CLI)
// - SUNK (CoreWeave's Slurm on Kubernetes)
// - Slinky (SchedMD's Slurm-K8s integration)
type SlurmDriver struct {
	// Connection mode
	mode SlurmConnectionMode

	// RELAY connection (RECOMMENDED - world-class architecture)
	// Agent connects OUTBOUND, no inbound firewall rules needed
	// Jobs submitted locally on Slurm cluster, minimal egress
	relayServer *server.RelayServer

	// REST API connection (for SUNK/Slinky - legacy)
	apiEndpoint string
	apiToken    string
	httpClient  *http.Client

	// SSH connection (for native Slurm - legacy, not recommended)
	sshHost    string
	sshUser    string
	sshKeyPath string

	// Cluster info
	clusterName string
	clusterID   string
	partition   string

	// Resilience settings
	retryAttempts   int
	retryBackoff    time.Duration
	retryMaxBackoff time.Duration
	requestTimeout  time.Duration
}

// SlurmConnectionMode defines how to connect to Slurm
type SlurmConnectionMode string

const (
	// SlurmModeRelay uses Quantum Agent relay (RECOMMENDED)
	// - Agent connects OUTBOUND (no inbound firewall rules on Slurm cluster)
	// - Jobs submitted locally via sbatch (zero network latency)
	// - Only metadata flows over wire (minimal egress cost)
	// - Automatic reconnection and caching
	SlurmModeRelay SlurmConnectionMode = "relay"

	// SlurmModeREST uses Slurm REST API (legacy, for SUNK/Slinky)
	// - Requires inbound firewall rules
	// - Full scripts sent over network
	// - Higher egress costs
	SlurmModeREST SlurmConnectionMode = "rest"

	// SlurmModeSSH uses SSH to run sbatch/squeue commands (legacy, not recommended)
	// - Security concerns
	// - Connection management overhead
	// - Not scalable
	SlurmModeSSH SlurmConnectionMode = "ssh"

	// SlurmModeLocal runs commands locally (for testing or co-located)
	SlurmModeLocal SlurmConnectionMode = "local"
)

// SlurmConfig configures the Slurm driver
type SlurmConfig struct {
	Mode SlurmConnectionMode

	// For Relay mode (RECOMMENDED)
	RelayServer *server.RelayServer // Shared relay server instance
	ClusterID   string              // Target cluster ID (agent must be connected)

	// For REST mode (legacy)
	APIEndpoint string
	APIToken    string

	// For SSH mode (legacy, not recommended)
	SSHHost    string
	SSHUser    string
	SSHKeyPath string

	// Common
	ClusterName string
	Partition   string

	// Resilience settings
	RetryAttempts     int           // Number of retry attempts (default: 3)
	RetryBackoff      time.Duration // Initial backoff duration (default: 1s)
	RetryMaxBackoff   time.Duration // Maximum backoff duration (default: 30s)
	ConnectionTimeout time.Duration // Connection timeout (default: 30s)
	RequestTimeout    time.Duration // Per-request timeout (default: 60s)
}

// NewSlurmDriver creates a new Slurm backend driver
func NewSlurmDriver(config *SlurmConfig) *SlurmDriver {
	// Default to relay mode (world-class architecture)
	if config.Mode == "" {
		config.Mode = SlurmModeRelay
	}

	// Apply defaults
	retryAttempts := config.RetryAttempts
	if retryAttempts <= 0 {
		retryAttempts = 3
	}

	retryBackoff := config.RetryBackoff
	if retryBackoff <= 0 {
		retryBackoff = 1 * time.Second
	}

	retryMaxBackoff := config.RetryMaxBackoff
	if retryMaxBackoff <= 0 {
		retryMaxBackoff = 30 * time.Second
	}

	connectionTimeout := config.ConnectionTimeout
	if connectionTimeout <= 0 {
		connectionTimeout = 30 * time.Second
	}

	requestTimeout := config.RequestTimeout
	if requestTimeout <= 0 {
		requestTimeout = 60 * time.Second
	}

	return &SlurmDriver{
		mode:            config.Mode,
		relayServer:     config.RelayServer,
		clusterID:       config.ClusterID,
		apiEndpoint:     config.APIEndpoint,
		apiToken:        config.APIToken,
		sshHost:         config.SSHHost,
		sshUser:         config.SSHUser,
		sshKeyPath:      config.SSHKeyPath,
		clusterName:     config.ClusterName,
		partition:       config.Partition,
		retryAttempts:   retryAttempts,
		retryBackoff:    retryBackoff,
		retryMaxBackoff: retryMaxBackoff,
		requestTimeout:  requestTimeout,
		httpClient: &http.Client{
			Timeout: connectionTimeout,
		},
	}
}

// withRetry executes an operation with exponential backoff retry
func (d *SlurmDriver) withRetry(ctx context.Context, operation string, fn func() error) error {
	var lastErr error
	backoff := d.retryBackoff

	for attempt := 1; attempt <= d.retryAttempts; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}

		lastErr = err

		// Don't retry on context cancellation
		if ctx.Err() != nil {
			return fmt.Errorf("%s failed (attempt %d/%d): %w (context cancelled)", operation, attempt, d.retryAttempts, lastErr)
		}

		// Don't retry on certain errors
		if isNonRetryableError(err) {
			return fmt.Errorf("%s failed: %w", operation, err)
		}

		// Log retry (in production, use structured logging)
		if attempt < d.retryAttempts {
			select {
			case <-time.After(backoff):
				// Exponential backoff with cap
				backoff *= 2
				if backoff > d.retryMaxBackoff {
					backoff = d.retryMaxBackoff
				}
			case <-ctx.Done():
				return fmt.Errorf("%s failed (attempt %d/%d): %w (context cancelled)", operation, attempt, d.retryAttempts, lastErr)
			}
		}
	}

	return fmt.Errorf("%s failed after %d attempts: %w", operation, d.retryAttempts, lastErr)
}

// isNonRetryableError returns true if the error should not be retried
func isNonRetryableError(err error) bool {
	errStr := err.Error()
	// Don't retry on auth errors or not found
	return strings.Contains(errStr, "401") ||
		strings.Contains(errStr, "403") ||
		strings.Contains(errStr, "not found") ||
		strings.Contains(errStr, "invalid")
}

// Name returns the backend name
func (d *SlurmDriver) Name() SchedulerBackend {
	return BackendSlurm
}

// Capabilities returns Slurm's capabilities
func (d *SlurmDriver) Capabilities() *BackendCapabilities {
	return &BackendCapabilities{
		Backend:                BackendSlurm,
		SupportsGangScheduling: true,  // Native, battle-tested
		SupportsTopologyAware:  true,  // Native, excellent (tree, dragonfly, etc.)
		SupportsPreemption:     true,  // Native
		SupportsCheckpointing:  true,  // Native DMTCP/BLCR integration
		SupportsFairShare:      true,  // Decades of optimization (multifactor priority)
		SupportsBackfill:       true,  // Best backfill algorithm in industry
		SupportsMultiCluster:   true,  // Federation
		SupportsDRA:            false, // K8s-native feature
		SupportsMIG:            true,  // Via GRES (Generic Resource Scheduling)
		SupportsTimeSlicing:    true,  // Via GRES + MPS
		SupportsKarpenter:      false, // Not applicable
		MaxNodesPerJob:         100000,
		MaxGPUsPerJob:          100000,
		SchedulingLatencyP99:   100 * time.Millisecond,
		OptimalWorkloadClasses: []WorkloadClass{
			ClassLargeTraining,  // 256+ GPUs
			ClassMediumTraining, // 8-256 GPUs with topology needs
		},
	}
}

// Health checks Slurm's health
func (d *SlurmDriver) Health(ctx context.Context) (*BackendHealth, error) {
	switch d.mode {
	case SlurmModeRelay:
		return d.healthRelay(ctx)
	case SlurmModeREST:
		return d.healthREST(ctx)
	case SlurmModeSSH:
		return d.healthSSH(ctx)
	case SlurmModeLocal:
		return d.healthLocal(ctx)
	default:
		return nil, fmt.Errorf("unknown Slurm connection mode: %s", d.mode)
	}
}

// healthRelay checks health via Quantum Agent relay
func (d *SlurmDriver) healthRelay(ctx context.Context) (*BackendHealth, error) {
	if d.relayServer == nil {
		return &BackendHealth{
			Backend: BackendSlurm,
			Cluster: d.clusterName,
			Healthy: false,
		}, fmt.Errorf("relay server not configured")
	}

	// Get agent for this cluster
	agent := d.relayServer.GetAgent(d.clusterID)
	if agent == nil {
		return &BackendHealth{
			Backend: BackendSlurm,
			Cluster: d.clusterName,
			Healthy: false,
		}, fmt.Errorf("no agent connected for cluster %s", d.clusterID)
	}

	// Check agent state
	healthy := agent.State == relay.AgentStateHealthy || agent.State == relay.AgentStateDegraded

	return &BackendHealth{
		Backend:       BackendSlurm,
		Cluster:       d.clusterName,
		Healthy:       healthy,
		QueueDepth:    agent.ActiveJobs + agent.PendingJobs,
		PendingJobs:   agent.PendingJobs,
		LastHeartbeat: agent.LastHeartbeat,
	}, nil
}

// healthREST checks health via REST API
func (d *SlurmDriver) healthREST(ctx context.Context) (*BackendHealth, error) {
	url := fmt.Sprintf("%s/slurm/v0.0.39/diag", d.apiEndpoint)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("X-SLURM-USER-NAME", "quantum")
	req.Header.Set("X-SLURM-USER-TOKEN", d.apiToken)

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return &BackendHealth{
			Backend: BackendSlurm,
			Cluster: d.clusterName,
			Healthy: false,
		}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return &BackendHealth{
			Backend: BackendSlurm,
			Cluster: d.clusterName,
			Healthy: false,
		}, fmt.Errorf("slurm API returned %d", resp.StatusCode)
	}

	// Parse response to get queue info
	var diagResp struct {
		Statistics struct {
			JobsPending  int `json:"jobs_pending"`
			JobsRunning  int `json:"jobs_running"`
		} `json:"statistics"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&diagResp); err != nil {
		return nil, err
	}

	return &BackendHealth{
		Backend:       BackendSlurm,
		Cluster:       d.clusterName,
		Healthy:       true,
		QueueDepth:    diagResp.Statistics.JobsPending + diagResp.Statistics.JobsRunning,
		PendingJobs:   diagResp.Statistics.JobsPending,
		LastHeartbeat: time.Now(),
	}, nil
}

// healthSSH checks health via SSH
func (d *SlurmDriver) healthSSH(ctx context.Context) (*BackendHealth, error) {
	output, err := d.runSSHCommand(ctx, "squeue -h | wc -l")
	if err != nil {
		return &BackendHealth{
			Backend: BackendSlurm,
			Cluster: d.clusterName,
			Healthy: false,
		}, err
	}

	queueDepth := 0
	fmt.Sscanf(strings.TrimSpace(output), "%d", &queueDepth)

	return &BackendHealth{
		Backend:       BackendSlurm,
		Cluster:       d.clusterName,
		Healthy:       true,
		QueueDepth:    queueDepth,
		LastHeartbeat: time.Now(),
	}, nil
}

// healthLocal checks health via local commands
func (d *SlurmDriver) healthLocal(ctx context.Context) (*BackendHealth, error) {
	cmd := exec.CommandContext(ctx, "squeue", "-h")
	output, err := cmd.Output()
	if err != nil {
		return &BackendHealth{
			Backend: BackendSlurm,
			Cluster: d.clusterName,
			Healthy: false,
		}, err
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	queueDepth := len(lines)
	if queueDepth == 1 && lines[0] == "" {
		queueDepth = 0
	}

	return &BackendHealth{
		Backend:       BackendSlurm,
		Cluster:       d.clusterName,
		Healthy:       true,
		QueueDepth:    queueDepth,
		LastHeartbeat: time.Now(),
	}, nil
}

// Submit submits a job to Slurm
func (d *SlurmDriver) Submit(ctx context.Context, workload interface{}, config map[string]interface{}) (string, error) {
	// Workload should be a Slurm script (string) or SlurmJobSpec
	var script string

	switch w := workload.(type) {
	case string:
		script = w
	case *SlurmJobSpec:
		script = w.ToScript()
	default:
		return "", fmt.Errorf("unsupported workload type for Slurm: %T", workload)
	}

	// Apply config overrides
	if partition, ok := config["partition"].(string); ok {
		script = addSlurmDirective(script, "partition", partition)
	}
	if account, ok := config["account"].(string); ok {
		script = addSlurmDirective(script, "account", account)
	}
	if qos, ok := config["qos"].(string); ok {
		script = addSlurmDirective(script, "qos", qos)
	}

	var jobID string
	var submitErr error

	err := d.withRetry(ctx, "slurm submit", func() error {
		switch d.mode {
		case SlurmModeRelay:
			jobID, submitErr = d.submitRelay(ctx, script, config)
		case SlurmModeREST:
			jobID, submitErr = d.submitREST(ctx, script)
		case SlurmModeSSH:
			jobID, submitErr = d.submitSSH(ctx, script)
		case SlurmModeLocal:
			jobID, submitErr = d.submitLocal(ctx, script)
		default:
			submitErr = fmt.Errorf("unknown Slurm connection mode: %s", d.mode)
		}
		return submitErr
	})

	if err != nil {
		return "", err
	}
	return jobID, nil
}

// submitRelay submits via Quantum Agent relay (RECOMMENDED)
// - Agent connects OUTBOUND (no inbound firewall rules)
// - Job submitted locally on Slurm cluster via sbatch
// - Only metadata flows over wire (minimal egress)
func (d *SlurmDriver) submitRelay(ctx context.Context, script string, config map[string]interface{}) (string, error) {
	if d.relayServer == nil {
		return "", fmt.Errorf("relay server not configured")
	}

	// Generate quantum job ID
	quantumJobID := fmt.Sprintf("qj-%d", time.Now().UnixNano())

	// Build submit request
	req := &relay.SubmitJobRequest{
		QuantumJobID:  quantumJobID,
		ScriptContent: script,
		Environment:   make(map[string]string),
		Overrides:     &relay.SlurmOverrides{},
	}

	// Apply config overrides
	if partition, ok := config["partition"].(string); ok {
		req.Overrides.Partition = partition
	}
	if account, ok := config["account"].(string); ok {
		req.Overrides.Account = account
	}
	if qos, ok := config["qos"].(string); ok {
		req.Overrides.QOS = qos
	}
	if userID, ok := config["user_id"].(string); ok {
		req.UserID = userID
	}
	if namespace, ok := config["namespace"].(string); ok {
		req.Namespace = namespace
	}

	// Submit via relay server
	result, err := d.relayServer.SubmitJob(ctx, d.clusterID, req)
	if err != nil {
		return "", err
	}

	if !result.Success {
		return "", fmt.Errorf("submit failed: %s (code: %s)", result.ErrorMessage, result.ErrorCode)
	}

	return fmt.Sprintf("slurm/%s", result.SlurmJobID), nil
}

// submitREST submits via REST API
func (d *SlurmDriver) submitREST(ctx context.Context, script string) (string, error) {
	url := fmt.Sprintf("%s/slurm/v0.0.39/job/submit", d.apiEndpoint)

	payload := map[string]interface{}{
		"script": script,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-SLURM-USER-NAME", "quantum")
	req.Header.Set("X-SLURM-USER-TOKEN", d.apiToken)

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("slurm submit failed: %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var submitResp struct {
		JobID int `json:"job_id"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&submitResp); err != nil {
		return "", err
	}

	return fmt.Sprintf("slurm/%d", submitResp.JobID), nil
}

// submitSSH submits via SSH
func (d *SlurmDriver) submitSSH(ctx context.Context, script string) (string, error) {
	// Write script to temp file and submit
	output, err := d.runSSHCommand(ctx, fmt.Sprintf("echo '%s' | sbatch", script))
	if err != nil {
		return "", err
	}

	// Parse job ID from output: "Submitted batch job 12345"
	var jobID int
	if _, err := fmt.Sscanf(output, "Submitted batch job %d", &jobID); err != nil {
		return "", fmt.Errorf("failed to parse job ID from: %s", output)
	}

	return fmt.Sprintf("slurm/%d", jobID), nil
}

// submitLocal submits via local sbatch
func (d *SlurmDriver) submitLocal(ctx context.Context, script string) (string, error) {
	cmd := exec.CommandContext(ctx, "sbatch")
	cmd.Stdin = strings.NewReader(script)

	output, err := cmd.Output()
	if err != nil {
		return "", err
	}

	var jobID int
	if _, err := fmt.Sscanf(string(output), "Submitted batch job %d", &jobID); err != nil {
		return "", fmt.Errorf("failed to parse job ID from: %s", output)
	}

	return fmt.Sprintf("slurm/%d", jobID), nil
}

// GetStatus gets job status
func (d *SlurmDriver) GetStatus(ctx context.Context, jobID string) (*JobStatus, error) {
	// Parse job ID
	slurmJobID, err := d.parseSlurmJobID(jobID)
	if err != nil {
		return nil, err
	}

	switch d.mode {
	case SlurmModeREST:
		return d.getStatusREST(ctx, slurmJobID)
	case SlurmModeSSH:
		return d.getStatusSSH(ctx, slurmJobID)
	case SlurmModeLocal:
		return d.getStatusLocal(ctx, slurmJobID)
	default:
		return nil, fmt.Errorf("unknown Slurm connection mode: %s", d.mode)
	}
}

// getStatusREST gets status via REST
func (d *SlurmDriver) getStatusREST(ctx context.Context, jobID int) (*JobStatus, error) {
	url := fmt.Sprintf("%s/slurm/v0.0.39/job/%d", d.apiEndpoint, jobID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("X-SLURM-USER-NAME", "quantum")
	req.Header.Set("X-SLURM-USER-TOKEN", d.apiToken)

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("slurm job status failed: %d", resp.StatusCode)
	}

	var jobResp struct {
		Jobs []struct {
			JobID    int    `json:"job_id"`
			Name     string `json:"name"`
			JobState string `json:"job_state"`
			NumNodes int    `json:"num_nodes"`
			NumCPUs  int    `json:"num_cpus"`
		} `json:"jobs"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&jobResp); err != nil {
		return nil, err
	}

	if len(jobResp.Jobs) == 0 {
		return nil, fmt.Errorf("job %d not found", jobID)
	}

	job := jobResp.Jobs[0]
	return &JobStatus{
		JobID:          fmt.Sprintf("slurm/%d", jobID),
		Name:           job.Name,
		Backend:        BackendSlurm,
		Cluster:        d.clusterName,
		Status:         d.mapSlurmState(job.JobState),
		NodesAllocated: job.NumNodes,
	}, nil
}

// getStatusSSH gets status via SSH
func (d *SlurmDriver) getStatusSSH(ctx context.Context, jobID int) (*JobStatus, error) {
	output, err := d.runSSHCommand(ctx, fmt.Sprintf("squeue -j %d -h -o '%%i|%%j|%%T|%%D'", jobID))
	if err != nil {
		return nil, err
	}

	return d.parseSqueueLine(jobID, output)
}

// getStatusLocal gets status via local squeue
func (d *SlurmDriver) getStatusLocal(ctx context.Context, jobID int) (*JobStatus, error) {
	cmd := exec.CommandContext(ctx, "squeue", "-j", fmt.Sprintf("%d", jobID), "-h", "-o", "%i|%j|%T|%D")
	output, err := cmd.Output()
	if err != nil {
		// Job might have completed - check sacct
		return d.getStatusFromSacct(ctx, jobID)
	}

	return d.parseSqueueLine(jobID, string(output))
}

// parseSqueueLine parses squeue output
func (d *SlurmDriver) parseSqueueLine(jobID int, line string) (*JobStatus, error) {
	parts := strings.Split(strings.TrimSpace(line), "|")
	if len(parts) < 4 {
		return nil, fmt.Errorf("invalid squeue output: %s", line)
	}

	nodes := 0
	fmt.Sscanf(parts[3], "%d", &nodes)

	return &JobStatus{
		JobID:          fmt.Sprintf("slurm/%d", jobID),
		Name:           parts[1],
		Backend:        BackendSlurm,
		Cluster:        d.clusterName,
		Status:         d.mapSlurmState(parts[2]),
		NodesAllocated: nodes,
	}, nil
}

// getStatusFromSacct gets completed job status from sacct
func (d *SlurmDriver) getStatusFromSacct(ctx context.Context, jobID int) (*JobStatus, error) {
	cmd := exec.CommandContext(ctx, "sacct", "-j", fmt.Sprintf("%d", jobID), "-n", "-o", "JobID,JobName,State,NNodes", "--parsable2")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("job %d not found", jobID)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("job %d not found", jobID)
	}

	// Take first line (main job, not steps)
	parts := strings.Split(lines[0], "|")
	if len(parts) < 4 {
		return nil, fmt.Errorf("invalid sacct output")
	}

	nodes := 0
	fmt.Sscanf(parts[3], "%d", &nodes)

	return &JobStatus{
		JobID:          fmt.Sprintf("slurm/%d", jobID),
		Name:           parts[1],
		Backend:        BackendSlurm,
		Cluster:        d.clusterName,
		Status:         d.mapSlurmState(parts[2]),
		NodesAllocated: nodes,
	}, nil
}

// mapSlurmState maps Slurm job states to our standard states
func (d *SlurmDriver) mapSlurmState(state string) string {
	switch strings.ToUpper(state) {
	case "PENDING", "PD":
		return "pending"
	case "RUNNING", "R":
		return "running"
	case "COMPLETING", "CG":
		return "completing"
	case "COMPLETED", "CD":
		return "completed"
	case "FAILED", "F":
		return "failed"
	case "CANCELLED", "CA":
		return "cancelled"
	case "TIMEOUT", "TO":
		return "timeout"
	case "NODE_FAIL", "NF":
		return "node_fail"
	case "PREEMPTED", "PR":
		return "preempted"
	case "SUSPENDED", "S":
		return "suspended"
	default:
		return strings.ToLower(state)
	}
}

// Cancel cancels a Slurm job
func (d *SlurmDriver) Cancel(ctx context.Context, jobID string) error {
	slurmJobID, err := d.parseSlurmJobID(jobID)
	if err != nil {
		return err
	}

	switch d.mode {
	case SlurmModeREST:
		return d.cancelREST(ctx, slurmJobID)
	case SlurmModeSSH:
		_, err = d.runSSHCommand(ctx, fmt.Sprintf("scancel %d", slurmJobID))
		return err
	case SlurmModeLocal:
		cmd := exec.CommandContext(ctx, "scancel", fmt.Sprintf("%d", slurmJobID))
		return cmd.Run()
	default:
		return fmt.Errorf("unknown Slurm connection mode: %s", d.mode)
	}
}

// cancelREST cancels via REST API
func (d *SlurmDriver) cancelREST(ctx context.Context, jobID int) error {
	url := fmt.Sprintf("%s/slurm/v0.0.39/job/%d", d.apiEndpoint, jobID)

	req, err := http.NewRequestWithContext(ctx, "DELETE", url, nil)
	if err != nil {
		return err
	}

	req.Header.Set("X-SLURM-USER-NAME", "quantum")
	req.Header.Set("X-SLURM-USER-TOKEN", d.apiToken)

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("slurm cancel failed: %d", resp.StatusCode)
	}

	return nil
}

// ListJobs lists Slurm jobs
func (d *SlurmDriver) ListJobs(ctx context.Context, filter JobFilter) ([]*JobStatus, error) {
	switch d.mode {
	case SlurmModeREST:
		return d.listJobsREST(ctx, filter)
	case SlurmModeSSH, SlurmModeLocal:
		return d.listJobsCLI(ctx, filter)
	default:
		return nil, fmt.Errorf("unknown Slurm connection mode: %s", d.mode)
	}
}

// listJobsREST lists jobs via REST
func (d *SlurmDriver) listJobsREST(ctx context.Context, filter JobFilter) ([]*JobStatus, error) {
	url := fmt.Sprintf("%s/slurm/v0.0.39/jobs", d.apiEndpoint)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("X-SLURM-USER-NAME", "quantum")
	req.Header.Set("X-SLURM-USER-TOKEN", d.apiToken)

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var jobsResp struct {
		Jobs []struct {
			JobID    int    `json:"job_id"`
			Name     string `json:"name"`
			JobState string `json:"job_state"`
			NumNodes int    `json:"num_nodes"`
			UserName string `json:"user_name"`
		} `json:"jobs"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&jobsResp); err != nil {
		return nil, err
	}

	var jobs []*JobStatus
	for _, j := range jobsResp.Jobs {
		status := &JobStatus{
			JobID:          fmt.Sprintf("slurm/%d", j.JobID),
			Name:           j.Name,
			Backend:        BackendSlurm,
			Cluster:        d.clusterName,
			Status:         d.mapSlurmState(j.JobState),
			NodesAllocated: j.NumNodes,
		}

		// Apply filters
		if filter.Status != nil && status.Status != *filter.Status {
			continue
		}
		if filter.UserID != nil && j.UserName != *filter.UserID {
			continue
		}

		jobs = append(jobs, status)
	}

	return jobs, nil
}

// listJobsCLI lists jobs via CLI
func (d *SlurmDriver) listJobsCLI(ctx context.Context, filter JobFilter) ([]*JobStatus, error) {
	var output string
	var err error

	if d.mode == SlurmModeSSH {
		output, err = d.runSSHCommand(ctx, "squeue -h -o '%i|%j|%T|%D|%u'")
	} else {
		cmd := exec.CommandContext(ctx, "squeue", "-h", "-o", "%i|%j|%T|%D|%u")
		out, e := cmd.Output()
		output, err = string(out), e
	}

	if err != nil {
		return nil, err
	}

	var jobs []*JobStatus
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}

		parts := strings.Split(line, "|")
		if len(parts) < 5 {
			continue
		}

		jobID := 0
		fmt.Sscanf(parts[0], "%d", &jobID)

		nodes := 0
		fmt.Sscanf(parts[3], "%d", &nodes)

		status := &JobStatus{
			JobID:          fmt.Sprintf("slurm/%d", jobID),
			Name:           parts[1],
			Backend:        BackendSlurm,
			Cluster:        d.clusterName,
			Status:         d.mapSlurmState(parts[2]),
			NodesAllocated: nodes,
		}

		// Apply filters
		if filter.Status != nil && status.Status != *filter.Status {
			continue
		}
		if filter.UserID != nil && parts[4] != *filter.UserID {
			continue
		}

		jobs = append(jobs, status)
	}

	return jobs, nil
}

// parseSlurmJobID parses "slurm/12345" to int
func (d *SlurmDriver) parseSlurmJobID(jobID string) (int, error) {
	if strings.HasPrefix(jobID, "slurm/") {
		jobID = jobID[6:]
	}

	var id int
	if _, err := fmt.Sscanf(jobID, "%d", &id); err != nil {
		return 0, fmt.Errorf("invalid Slurm job ID: %s", jobID)
	}

	return id, nil
}

// runSSHCommand runs a command via SSH
func (d *SlurmDriver) runSSHCommand(ctx context.Context, command string) (string, error) {
	args := []string{}
	if d.sshKeyPath != "" {
		args = append(args, "-i", d.sshKeyPath)
	}
	args = append(args, fmt.Sprintf("%s@%s", d.sshUser, d.sshHost), command)

	cmd := exec.CommandContext(ctx, "ssh", args...)
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}

	return string(output), nil
}

// addSlurmDirective adds or replaces a SBATCH directive in a script
func addSlurmDirective(script, key, value string) string {
	directive := fmt.Sprintf("#SBATCH --%s=%s", key, value)
	existingPattern := fmt.Sprintf("#SBATCH --%s=", key)

	// Check if directive already exists
	if strings.Contains(script, existingPattern) {
		// Replace existing
		lines := strings.Split(script, "\n")
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), existingPattern) {
				lines[i] = directive
				break
			}
		}
		return strings.Join(lines, "\n")
	}

	// Add after shebang or first #SBATCH
	lines := strings.Split(script, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#SBATCH") {
			// Insert before first SBATCH
			return strings.Join(append(lines[:i], append([]string{directive}, lines[i:]...)...), "\n")
		}
		if strings.HasPrefix(trimmed, "#!/") {
			// Insert after shebang
			return strings.Join(append(lines[:i+1], append([]string{directive}, lines[i+1:]...)...), "\n")
		}
	}

	// No shebang found, add at beginning
	return directive + "\n" + script
}

// SlurmJobSpec represents a Slurm job specification
type SlurmJobSpec struct {
	Name        string
	Partition   string
	Account     string
	Nodes       int
	Tasks       int
	GPUs        int
	GPUType     string
	CPUsPerTask int
	Memory      string
	Time        string // "DD-HH:MM:SS" format
	Output      string
	Error       string
	Script      string

	// Advanced options
	Exclusive     bool
	Constraint    string // e.g., "gpu80gb" or "ib"
	GresOptions   string // e.g., "gpu:a100:8"
	Reservation   string
	QOS           string
	Dependency    string
	Array         string // e.g., "1-10" or "1-100%5"

	// Topology hints (critical for large-scale training)
	SwitchCount   int    // --switches=N (prefer N switches)
	SwitchWait    string // --switches=N@HH:MM:SS
	NTasksPerNode int
}

// ToScript converts SlurmJobSpec to a Slurm script
func (s *SlurmJobSpec) ToScript() string {
	var sb strings.Builder

	sb.WriteString("#!/bin/bash\n")

	if s.Name != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --job-name=%s\n", s.Name))
	}
	if s.Partition != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --partition=%s\n", s.Partition))
	}
	if s.Account != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --account=%s\n", s.Account))
	}
	if s.Nodes > 0 {
		sb.WriteString(fmt.Sprintf("#SBATCH --nodes=%d\n", s.Nodes))
	}
	if s.Tasks > 0 {
		sb.WriteString(fmt.Sprintf("#SBATCH --ntasks=%d\n", s.Tasks))
	}
	if s.NTasksPerNode > 0 {
		sb.WriteString(fmt.Sprintf("#SBATCH --ntasks-per-node=%d\n", s.NTasksPerNode))
	}
	if s.GPUs > 0 {
		if s.GPUType != "" {
			sb.WriteString(fmt.Sprintf("#SBATCH --gres=gpu:%s:%d\n", s.GPUType, s.GPUs))
		} else {
			sb.WriteString(fmt.Sprintf("#SBATCH --gpus=%d\n", s.GPUs))
		}
	}
	if s.GresOptions != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --gres=%s\n", s.GresOptions))
	}
	if s.CPUsPerTask > 0 {
		sb.WriteString(fmt.Sprintf("#SBATCH --cpus-per-task=%d\n", s.CPUsPerTask))
	}
	if s.Memory != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --mem=%s\n", s.Memory))
	}
	if s.Time != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --time=%s\n", s.Time))
	}
	if s.Output != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --output=%s\n", s.Output))
	}
	if s.Error != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --error=%s\n", s.Error))
	}
	if s.Exclusive {
		sb.WriteString("#SBATCH --exclusive\n")
	}
	if s.Constraint != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --constraint=%s\n", s.Constraint))
	}
	if s.Reservation != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --reservation=%s\n", s.Reservation))
	}
	if s.QOS != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --qos=%s\n", s.QOS))
	}
	if s.Dependency != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --dependency=%s\n", s.Dependency))
	}
	if s.Array != "" {
		sb.WriteString(fmt.Sprintf("#SBATCH --array=%s\n", s.Array))
	}
	if s.SwitchCount > 0 {
		if s.SwitchWait != "" {
			sb.WriteString(fmt.Sprintf("#SBATCH --switches=%d@%s\n", s.SwitchCount, s.SwitchWait))
		} else {
			sb.WriteString(fmt.Sprintf("#SBATCH --switches=%d\n", s.SwitchCount))
		}
	}

	sb.WriteString("\n")
	sb.WriteString(s.Script)

	return sb.String()
}
