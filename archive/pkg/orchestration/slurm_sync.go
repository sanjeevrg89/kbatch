//go:build ignore

// Package orchestration provides Slurm state synchronization
package orchestration

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

var slurmLog = logrus.WithField("component", "slurm-sync")

// SlurmClient implements OrchestratorClient for Slurm
type SlurmClient struct {
	squeuePath string
	sacctPath  string
	scontrolPath string
	timeout    time.Duration
	clusterName string
}

// SlurmJobState represents the state of a Slurm job
type SlurmJobState struct {
	JobID       string            `json:"job_id"`
	JobName     string            `json:"job_name"`
	State       string            `json:"state"`
	ExitCode    int32             `json:"exit_code"`
	StartTime   *time.Time        `json:"start_time,omitempty"`
	EndTime     *time.Time        `json:"end_time,omitempty"`
	Nodes       []string          `json:"nodes"`
	NumCPUs     int32             `json:"num_cpus"`
	NumGPUs     int32             `json:"num_gpus"`
	MemoryMB    int64             `json:"memory_mb"`
	Partition   string            `json:"partition"`
	Priority    int32             `json:"priority"`
	WorkDir     string            `json:"work_dir"`
	SubmitTime  time.Time         `json:"submit_time"`
	Comment     string            `json:"comment"`
}

// NewSlurmClient creates a new Slurm client for state synchronization
func NewSlurmClient() *SlurmClient {
	return &SlurmClient{
		squeuePath:   "squeue",
		sacctPath:    "sacct",
		scontrolPath: "scontrol",
		timeout:      30 * time.Second,
	}
}

// NewSlurmClientWithPath creates a Slurm client with custom paths
func NewSlurmClientWithPath(squeue, sacct, scontrol string) *SlurmClient {
	return &SlurmClient{
		squeuePath:   squeue,
		sacctPath:    sacct,
		scontrolPath: scontrol,
		timeout:      30 * time.Second,
	}
}

// SetClusterName sets the cluster name for multi-cluster setups
func (s *SlurmClient) SetClusterName(name string) {
	s.clusterName = name
}

// PullState fetches current job state from Slurm
func (s *SlurmClient) PullState(ctx context.Context, jobID string) (*JobState, error) {
	// Try sacct first for historical data
	state, err := s.pullStateFromSacct(ctx, jobID)
	if err == nil {
		return state, nil
	}

	// Fall back to squeue for running/pending jobs
	return s.pullStateFromSqueue(ctx, jobID)
}

// pullStateFromSqueue pulls state from squeue for active jobs
func (s *SlurmClient) pullStateFromSqueue(ctx context.Context, jobID string) (*JobState, error) {
	// squeue format: JobID,State,ExitCode,StartTime, NodeList,NumCPUs,NumGPUs,Priority
	format := "%A|%T|%X|%S|%N|%C|%G|%P"
	args := []string{
		"-j", jobID,
		"-o", format,
		"--noheader",
	}

	cmd := exec.CommandContext(ctx, s.squeuePath, args...)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("squeue failed: %w", err)
	}

	return s.parseSqueueOutput(jobID, output)
}

// parseSqueueOutput parses squeue output
func (s *SlurmClient) parseSqueueOutput(jobID string, output []byte) (*JobState, error) {
	line := strings.TrimSpace(string(output))
	if line == "" {
		return nil, fmt.Errorf("job not found")
	}

	parts := strings.Split(line, "|")
	if len(parts) < 8 {
		return nil, fmt.Errorf("invalid squeue output format")
	}

	state := &JobState{
		JobID:        jobID,
		Orchestrator: OrchestratorSlurm,
		ExternalID:   jobID,
		Status:       s.mapSlurmState(parts[1]),
		Resources:    JobResources{},
	}

	// Parse exit code
	if parts[2] != "" {
		exitCode, err := strconv.ParseInt(parts[2], 10, 32)
		if err == nil {
			ec := int32(exitCode)
			state.ExitCode = &ec
		}
	}

	// Parse start time
	if parts[3] != "N/A" && parts[3] != "None" {
		if startTime, err := time.Parse("2006-01-02T15:04:05", parts[3]); err == nil {
			state.StartTime = &startTime
		}
	}

	// Parse nodes
	if parts[4] != "None" {
		state.Nodes = strings.Split(parts[4], ",")
	}

	// Parse CPUs
	if parts[5] != "" && parts[5] != "None" {
		cpus, _ := strconv.ParseInt(parts[5], 10, 32)
		state.Resources.CPU = int32(cpus)
	}

	// Parse GPUs
	if parts[6] != "" && parts[6] != "None" {
		gpus, _ := strconv.ParseInt(parts[6], 10, 32)
		state.Resources.GPUs = int32(gpus)
	}

	// Parse priority
	if len(parts) > 7 && parts[7] != "" && parts[7] != "None" {
		priority, _ := strconv.ParseInt(parts[7], 10, 32)
		state.Priority = int32(priority)
	}

	state.LastSyncTime = time.Now()
	state.LastSyncSource = "slurm"

	return state, nil
}

// pullStateFromSacct pulls state from sacct for historical data
func (s *SlurmClient) pullStateFromSacct(ctx context.Context, jobID string) (*JobState, error) {
	// sacct format: JobID,State,ExitCode,Start,End,Nodes,AllocCPUS,AllocGRES,SubmitTime
	format := "JobID,State,ExitCode,Start,End,NodeList,AllocCPUS,AllocGRES,SubmitTime"
	args := []string{
		"-j", jobID,
		"-o", format,
		"--noheader",
		"-n",
		"-P",
	}

	cmd := exec.CommandContext(ctx, s.sacctPath, args...)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("sacct failed: %w", err)
	}

	return s.parseSacctOutput(jobID, output)
}

// parseSacctOutput parses sacct output
func (s *SlurmClient) parseSacctOutput(jobID string, output []byte) (*JobState, error) {
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("job not found")
	}

	// Use the first line (job-level, not step-level)
	parts := strings.Split(lines[0], "|")
	if len(parts) < 8 {
		return nil, fmt.Errorf("invalid sacct output format")
	}

	state := &JobState{
		JobID:        jobID,
		Orchestrator: OrchestratorSlurm,
		ExternalID:   jobID,
		Status:       s.mapSlurmState(parts[1]),
		Resources:    JobResources{},
	}

	// Parse exit code
	if parts[2] != "" {
		exitCode, err := strconv.ParseInt(parts[2], 10, 32)
		if err == nil {
			ec := int32(exitCode)
			state.ExitCode = &ec
		}
	}

	// Parse start time
	if parts[3] != "N/A" && parts[3] != "None" && parts[3] != "" {
		if startTime, err := time.Parse("2006-01-02T15:04:05", parts[3]); err == nil {
			state.StartTime = &startTime
		}
	}

	// Parse end time
	if parts[4] != "N/A" && parts[4] != "None" && parts[4] != "" {
		if endTime, err := time.Parse("2006-01-02T15:04:05", parts[4]); err == nil {
			state.EndTime = &endTime
		}
	}

	// Parse nodes
	if parts[5] != "None" && parts[5] != "" {
		state.Nodes = strings.Split(parts[5], ",")
	}

	// Parse CPUs
	if parts[6] != "" {
		cpus, _ := strconv.ParseInt(parts[6], 10, 32)
		state.Resources.CPU = int32(cpus)
	}

	// Parse GPUs from AllocGRES (format: gpu:4)
	if parts[7] != "" && parts[7] != "None" {
		gresParts := strings.Split(parts[7], ":")
		if len(gresParts) >= 2 && strings.ToLower(gresParts[0]) == "gpu" {
			gpus, _ := strconv.ParseInt(gresParts[1], 10, 32)
			state.Resources.GPUs = int32(gpus)
		}
	}

	state.LastSyncTime = time.Now()
	state.LastSyncSource = "slurm"

	return state, nil
}

// PushState pushes state changes to Slurm
func (s *SlurmClient) PushState(ctx context.Context, jobID string, state *JobState) error {
	// Slurm doesn't support direct state pushes
	// We can only control jobs via scancel, scontrol, etc.

	// Check if we need to cancel the job
	if state.DesiredStatus == "cancelled" || state.DesiredStatus == "failed" {
		return s.cancelJob(ctx, jobID)
	}

	// Check if we need to hold/release the job
	if state.DesiredStatus == "held" {
		return s.holdJob(ctx, jobID)
	}
	if state.DesiredStatus == "queued" && state.Status == "held" {
		return s.releaseJob(ctx, jobID)
	}

	// Priority adjustment
	if state.Priority > 0 {
		return s.setPriority(ctx, jobID, state.Priority)
	}

	return fmt.Errorf("unsupported state change: %s -> %s", state.Status, state.DesiredStatus)
}

// cancelJob cancels a Slurm job
func (s *SlurmClient) cancelJob(ctx context.Context, jobID string) error {
	cmd := exec.CommandContext(ctx, "scancel", jobID)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("scancel failed: %w, output: %s", err, string(output))
	}
	slurmLog.Infof("Cancelled Slurm job %s", jobID)
	return nil
}

// holdJob holds a Slurm job (prevents it from starting)
func (s *SlurmClient) holdJob(ctx context.Context, jobID string) error {
	cmd := exec.CommandContext(ctx, s.scontrolPath, "hold", jobID)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("scontrol hold failed: %w, output: %s", err, string(output))
	}
	slurmLog.Infof("Held Slurm job %s", jobID)
	return nil
}

// releaseJob releases a held Slurm job
func (s *SlurmClient) releaseJob(ctx context.Context, jobID string) error {
	cmd := exec.CommandContext(ctx, s.scontrolPath, "release", jobID)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("scontrol release failed: %w, output: %s", err, string(output))
	}
	slurmLog.Infof("Released Slurm job %s", jobID)
	return nil
}

// setPriority sets the priority of a Slurm job
func (s *SlurmClient) setPriority(ctx context.Context, jobID string, priority int32) error {
	cmd := exec.CommandContext(ctx, s.scontrolPath,
		"update", "job", jobID,
		fmt.Sprintf("priority=%d", priority))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("scontrol update priority failed: %w, output: %s", err, string(output))
	}
	slurmLog.Infof("Set priority of Slurm job %s to %d", jobID, priority)
	return nil
}

// ListJobs returns all jobs managed by Slurm
func (s *SlurmClient) ListJobs(ctx context.Context) ([]string, error) {
	// Get all jobs (running, pending, etc.)
	format := "%A"
	args := []string{
		"-o", format,
		"--noheader",
		"-a", // all users
	}

	cmd := exec.CommandContext(ctx, s.squeuePath, args...)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("squeue list failed: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	jobIDs := make([]string, 0, len(lines))

	for _, line := range lines {
		jobID := strings.TrimSpace(line)
		if jobID != "" {
			jobIDs = append(jobIDs, jobID)
		}
	}

	return jobIDs, nil
}

// GetStatus returns the health status of Slurm
func (s *SlurmClient) GetStatus(ctx context.Context) error {
	// Check if squeue is accessible
	cmd := exec.CommandContext(ctx, s.squeuePath, "--version")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("slurm not accessible: %w", err)
	}
	return nil
}

// mapSlurmState maps Slurm job states to our unified state
func (s *SlurmClient) mapSlurmState(slurmState string) string {
	switch strings.ToUpper(slurmState) {
	case "PENDING", "PENDING_HOLD":
		return "queued"
	case "RUNNING", "CONFIGURING", "COMPLETING", "STOPPING":
		return "running"
	case "COMPLETED", "CD":
		return "completed"
	case "FAILED", "CANCELLED", "TIMEOUT", "PREEMPTED", "NODE_FAIL":
		return "failed"
	case "SUSPENDED":
		return "suspended"
	case "REVOKED", "SPECIAL_EXIT":
		return "failed"
	default:
		slurmLog.Warnf("Unknown Slurm state: %s, mapping to running", slurmState)
		return "running"
	}
}

// GetDetailedJobInfo returns detailed job information from Slurm
func (s *SlurmClient) GetDetailedJobInfo(ctx context.Context, jobID string) (*SlurmJobState, error) {
	// Use scontrol show job to get detailed info
	cmd := exec.CommandContext(ctx, s.scontrolPath, "show", "job", jobID)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("scontrol show job failed: %w", err)
	}

	return s.parseJobInfo(jobID, output)
}

// parseJobInfo parses the output of 'scontrol show job'
func (s *SlurmClient) parseJobInfo(jobID string, output []byte) (*SlurmJobState, error) {
	state := &SlurmJobState{
		JobID: jobID,
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Parse key=value pairs
		if strings.Contains(line, "=") {
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				value := strings.TrimSpace(parts[1])

				switch key {
				case "JobName":
					state.JobName = value
				case "JobState":
					state.State = value
				case "ExitCode":
					if ec, err := strconv.ParseInt(strings.Split(value, ":")[0], 10, 32); err == nil {
						state.ExitCode = int32(ec)
					}
				case "StartTime":
					if t, err := time.Parse("2006-01-02T15:04:05", value); err == nil {
						state.StartTime = &t
					}
				case "EndTime":
					if t, err := time.Parse("2006-01-02T15:04:05", value); err == nil {
						state.EndTime = &t
					}
				case "NodeList":
					if value != "(null)" {
						state.Nodes = strings.Split(value, ",")
					}
				case "NumCPUs":
					if cpus, err := strconv.ParseInt(value, 10, 32); err == nil {
						state.NumCPUs = int32(cpus)
					}
				case "Partition":
					state.Partition = value
				case "Priority":
					if priority, err := strconv.ParseInt(value, 10, 32); err == nil {
						state.Priority = int32(priority)
					}
				case "WorkDir":
					state.WorkDir = value
				case "Comment":
					state.Comment = value
				}
			}
		}
	}

	// Parse GPUs from AllocTRES
	state.NumGPUs = s.parseGPUsFromTRES(output)

	return state, nil
}

// parseGPUsFromTRES extracts GPU count from TRES string
func (s *SlurmClient) parseGPUsFromTRES(output []byte) int32 {
	outputStr := string(output)
	// Look for billing=TRES or AllocTRES pattern
	// Handle both "gres/gpu:1" and "gres/gpu=1" formats
	for _, prefix := range []string{"gres/gpu:", "gres/gpu="} {
		if strings.Contains(outputStr, prefix) {
			// Extract GPU count
			idx := strings.Index(outputStr, prefix)
			if idx >= 0 {
				remaining := outputStr[idx+len(prefix):]
				var countStr strings.Builder
				for i, c := range remaining {
					if c >= '0' && c <= '9' {
						countStr.WriteRune(c)
					} else if i > 0 {
						break
					}
				}
				if countStr.Len() > 0 {
					if count, err := strconv.ParseInt(countStr.String(), 10, 32); err == nil {
						return int32(count)
					}
				}
			}
		}
	}
	return 0
}

// GetClusterInfo returns information about the Slurm cluster
func (s *SlurmClient) GetClusterInfo(ctx context.Context) (*SlurmClusterInfo, error) {
	cmd := exec.CommandContext(ctx, s.scontrolPath, "show", "config")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("scontrol show config failed: %w", err)
	}

	info := &SlurmClusterInfo{}
	lines := strings.Split(string(output), "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ClusterName") {
			parts := strings.Split(line, "=")
			if len(parts) == 2 {
				info.ClusterName = strings.TrimSpace(parts[1])
			}
		}
		// Add more fields as needed
	}

	return info, nil
}

// SlurmClusterInfo contains Slurm cluster information
type SlurmClusterInfo struct {
	ClusterName string `json:"cluster_name"`
	// Add more fields as needed
}

// BatchGetJobs fetches state for multiple jobs efficiently
func (s *SlurmClient) BatchGetJobs(ctx context.Context, jobIDs []string) (map[string]*JobState, error) {
	if len(jobIDs) == 0 {
		return make(map[string]*JobState), nil
	}

	// Use sacct with multiple job IDs
	jobList := strings.Join(jobIDs, ",")
	format := "JobID,State,ExitCode,Start,End,NodeList,AllocCPUS,AllocGRES"
	args := []string{
		"-j", jobList,
		"-o", format,
		"--noheader",
		"-n",
		"-P",
	}

	cmd := exec.CommandContext(ctx, s.sacctPath, args...)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("batch sacct failed: %w", err)
	}

	result := make(map[string]*JobState)
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")

	for _, line := range lines {
		if line == "" {
			continue
		}

		parts := strings.Split(line, "|")
		if len(parts) < 2 {
			continue
		}

		jobID := strings.TrimSpace(parts[0])
		state, err := s.parseSacctOutput(jobID, []byte(line))
		if err == nil {
			result[jobID] = state
		}
	}

	return result, nil
}

// SubmitJob submits a job to Slurm and returns the job ID
func (s *SlurmClient) SubmitJob(ctx context.Context, scriptPath string, args ...string) (string, error) {
	cmdArgs := append([]string{scriptPath}, args...)
	cmd := exec.CommandContext(ctx, "sbatch", cmdArgs...)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("sbatch failed: %w", err)
	}

	// Parse job ID from output (format: "Submitted batch job 12345")
	parts := strings.Fields(string(output))
	if len(parts) >= 4 {
		jobID := parts[3]
		slurmLog.Infof("Submitted Slurm job %s", jobID)
		return jobID, nil
	}

	return "", fmt.Errorf("failed to parse job ID from sbatch output: %s", string(output))
}

// WaitForJob waits for a job to complete with timeout
func (s *SlurmClient) WaitForJob(ctx context.Context, jobID string, timeout time.Duration) (*JobState, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
			state, err := s.PullState(ctx, jobID)
			if err != nil {
				return nil, err
			}

			if state.Status == "completed" || state.Status == "failed" || state.Status == "cancelled" {
				return state, nil
			}
		}
	}
}
