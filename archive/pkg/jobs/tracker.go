package jobs

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"
)

// JobRecord represents a tracked job
type JobRecord struct {
	JobID            string                 // Slurm-style job ID (e.g., "123456")
	JobName          string                 // User-provided job name
	User             string                 // Username
	Account          string                 // Account/project
	Partition        string                 // Partition/queue
	QOS              string                 // Quality of Service
	State            scheduler.JobState     // Current state (PENDING, RUNNING, etc.)
	Reason           string                 // State reason (if applicable)
	SubmitTime       time.Time              // Time job was submitted
	StartTime        time.Time              // Time job started (zero if not started)
	EndTime          time.Time              // Time job ended (zero if not ended)
	TimeLimit        time.Duration          // Time limit
	Nodes            int                    // Number of nodes requested
	CPUs             int                    // Number of CPUs requested
	GPUs             int                    // Number of GPUs requested
	Memory           int                    // Memory in GB
	WorkloadType     slurm.WorkloadType     // Detected workload type
	KubernetesObject runtime.Object         // Original Kubernetes object (PyTorchJob, etc.)
	WorkloadName     string                 // Kueue Workload name
	Namespace        string                 // Kubernetes namespace
	ScriptPath       string                 // Path to original script
	ExitCode         int                    // Exit code (if completed)
	NodeList         []string               // Allocated nodes (if running)
}

// JobTracker manages job state tracking
type JobTracker struct {
	mu           sync.RWMutex
	jobs         map[string]*JobRecord // jobID -> JobRecord
	jobIDCounter uint64                // Auto-incrementing job ID
	scheduler    scheduler.Scheduler   // Kueue scheduler interface
}

// NewJobTracker creates a new job tracker
func NewJobTracker(scheduler scheduler.Scheduler) *JobTracker {
	return &JobTracker{
		jobs:         make(map[string]*JobRecord),
		jobIDCounter: 1,
		scheduler:    scheduler,
	}
}

// TrackJob registers a new job and returns a job ID
func (jt *JobTracker) TrackJob(ctx context.Context, record *JobRecord) (string, error) {
	jt.mu.Lock()
	defer jt.mu.Unlock()

	// Generate Slurm-style job ID
	jobID := fmt.Sprintf("%d", jt.jobIDCounter)
	jt.jobIDCounter++

	record.JobID = jobID
	record.SubmitTime = time.Now()
	record.State = scheduler.JobStatePending

	jt.jobs[jobID] = record

	return jobID, nil
}

// GetJob retrieves a job by ID
func (jt *JobTracker) GetJob(jobID string) (*JobRecord, error) {
	jt.mu.RLock()
	defer jt.mu.RUnlock()

	job, exists := jt.jobs[jobID]
	if !exists {
		return nil, fmt.Errorf("job %s not found", jobID)
	}

	return job, nil
}

// ListJobs returns all jobs matching the filter
func (jt *JobTracker) ListJobs(filter JobFilter) ([]*JobRecord, error) {
	jt.mu.RLock()
	defer jt.mu.RUnlock()

	var result []*JobRecord
	for _, job := range jt.jobs {
		if filter.Matches(job) {
			result = append(result, job)
		}
	}

	return result, nil
}

// UpdateJobState updates the state of a job
func (jt *JobTracker) UpdateJobState(jobID string, state scheduler.JobState, reason string) error {
	jt.mu.Lock()
	defer jt.mu.Unlock()

	job, exists := jt.jobs[jobID]
	if !exists {
		return fmt.Errorf("job %s not found", jobID)
	}

	job.State = state
	job.Reason = reason

	switch state {
	case scheduler.JobStateRunning:
		if job.StartTime.IsZero() {
			job.StartTime = time.Now()
		}
	case scheduler.JobStateCompleted, scheduler.JobStateFailed, scheduler.JobStateCancelled, scheduler.JobStateTimeout:
		if job.EndTime.IsZero() {
			job.EndTime = time.Now()
		}
	}

	return nil
}

// SyncWithKueue synchronizes job states with Kueue Workloads
func (jt *JobTracker) SyncWithKueue(ctx context.Context) error {
	jt.mu.Lock()
	defer jt.mu.Unlock()

	for jobID, job := range jt.jobs {
		// Skip jobs in terminal states
		if isTerminalState(job.State) {
			continue
		}

		// Get latest state from Kueue
		kueueJob, err := jt.scheduler.GetJob(job.WorkloadName)
		if err != nil {
			// Job might have been deleted
			continue
		}

		// Update state
		if kueueJob.State != job.State {
			job.State = kueueJob.State
			job.Reason = kueueJob.Reason

			if kueueJob.State == scheduler.JobStateRunning && job.StartTime.IsZero() {
				job.StartTime = kueueJob.StartTime
				job.NodeList = kueueJob.NodeList
			}

			if isTerminalState(kueueJob.State) && job.EndTime.IsZero() {
				job.EndTime = kueueJob.EndTime
				job.ExitCode = kueueJob.ExitCode
			}
		}

		jt.jobs[jobID] = job
	}

	return nil
}

// DeleteJob removes a job from tracking
func (jt *JobTracker) DeleteJob(jobID string) error {
	jt.mu.Lock()
	defer jt.mu.Unlock()

	if _, exists := jt.jobs[jobID]; !exists {
		return fmt.Errorf("job %s not found", jobID)
	}

	delete(jt.jobs, jobID)
	return nil
}

// GetJobByNumber retrieves a job by its sequential job number
func (jt *JobTracker) GetJobByNumber(ctx context.Context, jobNumber int64) (*JobRecord, error) {
	return jt.GetJob(fmt.Sprintf("%d", jobNumber))
}

// GetActiveJobs returns jobs that are currently running or queued
func (jt *JobTracker) GetActiveJobs(ctx context.Context) ([]*JobRecord, error) {
	jt.mu.RLock()
	defer jt.mu.RUnlock()

	var active []*JobRecord
	for _, job := range jt.jobs {
		if job.State == scheduler.JobStatePending || job.State == scheduler.JobStateRunning {
			active = append(active, job)
		}
	}
	return active, nil
}

// JobFilter filters jobs
type JobFilter struct {
	User      string               // Filter by user
	Account   string               // Filter by account
	Partition string               // Filter by partition
	States    []scheduler.JobState // Filter by states (nil = all)
}

// Matches checks if a job matches the filter
func (f *JobFilter) Matches(job *JobRecord) bool {
	if f.User != "" && job.User != f.User {
		return false
	}
	if f.Account != "" && job.Account != f.Account {
		return false
	}
	if f.Partition != "" && job.Partition != f.Partition {
		return false
	}
	if len(f.States) > 0 {
		matched := false
		for _, state := range f.States {
			if job.State == state {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// isTerminalState checks if a job state is terminal
func isTerminalState(state scheduler.JobState) bool {
	return state == scheduler.JobStateCompleted ||
		state == scheduler.JobStateFailed ||
		state == scheduler.JobStateCancelled ||
		state == scheduler.JobStateTimeout ||
		state == scheduler.JobStateNodeFail
}

// TranslateKueueWorkloadState translates Kueue Workload conditions to Slurm job state
func TranslateKueueWorkloadState(workload *kueuev1beta1.Workload) (scheduler.JobState, string) {
	// Check conditions
	for _, condition := range workload.Status.Conditions {
		switch condition.Type {
		case kueuev1beta1.WorkloadFinished:
			if condition.Status == metav1.ConditionTrue {
				return scheduler.JobStateCompleted, condition.Message
			}
		case kueuev1beta1.WorkloadAdmitted:
			if condition.Status == metav1.ConditionTrue {
				// Admitted means scheduled, check if actually running
				if workload.Status.Admission != nil {
					return scheduler.JobStateRunning, "Job is running"
				}
				return scheduler.JobStatePending, "Admitted, waiting for resources"
			}
		case kueuev1beta1.WorkloadQuotaReserved:
			if condition.Status == metav1.ConditionFalse {
				return scheduler.JobStatePending, condition.Message
			}
		}
	}

	// Default to pending
	return scheduler.JobStatePending, "Waiting for admission"
}

// FormatJobTable formats jobs as a Slurm-style table
func FormatJobTable(jobs []*JobRecord) string {
	if len(jobs) == 0 {
		return ""
	}

	// Header
	result := fmt.Sprintf("%-10s %-12s %-20s %-10s %-2s %-10s %-6s\n",
		"JOBID", "PARTITION", "NAME", "USER", "ST", "TIME", "NODES")

	// Rows
	for _, job := range jobs {
		elapsed := formatElapsedTime(job)
		state := formatJobState(job.State)
		name := truncateString(job.JobName, 20)

		result += fmt.Sprintf("%-10s %-12s %-20s %-10s %-2s %-10s %-6d\n",
			job.JobID,
			job.Partition,
			name,
			job.User,
			state,
			elapsed,
			job.Nodes)
	}

	return result
}

// formatJobState converts scheduler.JobState to Slurm 2-letter code
func formatJobState(state scheduler.JobState) string {
	switch state {
	case scheduler.JobStatePending:
		return "PD"
	case scheduler.JobStateRunning:
		return "R"
	case scheduler.JobStateCompleted:
		return "CD"
	case scheduler.JobStateFailed:
		return "F"
	case scheduler.JobStateCancelled:
		return "CA"
	case scheduler.JobStatePreempted:
		return "PR"
	case scheduler.JobStateTimeout:
		return "TO"
	case scheduler.JobStateSuspended:
		return "S"
	case scheduler.JobStateNodeFail:
		return "NF"
	case scheduler.JobStateRequeued:
		return "RQ"
	default:
		return "U" // Unknown
	}
}

// formatElapsedTime formats elapsed time as HH:MM:SS or D-HH:MM:SS
func formatElapsedTime(job *JobRecord) string {
	var elapsed time.Duration

	switch job.State {
	case scheduler.JobStatePending:
		return "0:00"
	case scheduler.JobStateRunning:
		if !job.StartTime.IsZero() {
			elapsed = time.Since(job.StartTime)
		}
	default:
		// Terminal state
		if !job.StartTime.IsZero() && !job.EndTime.IsZero() {
			elapsed = job.EndTime.Sub(job.StartTime)
		}
	}

	if elapsed == 0 {
		return "0:00"
	}

	days := int(elapsed.Hours() / 24)
	hours := int(elapsed.Hours()) % 24
	minutes := int(elapsed.Minutes()) % 60

	if days > 0 {
		return fmt.Sprintf("%d-%02d:%02d", days, hours, minutes)
	}
	return fmt.Sprintf("%d:%02d", hours, minutes)
}

// truncateString truncates a string to maxLen
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}
