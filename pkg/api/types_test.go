package api

import (
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewJobResponse(t *testing.T) {
	tests := []struct {
		name string
		job  *JobRecord
	}{
		{
			name: "job with all fields",
			job: &JobRecord{
				JobID:         "job-123",
				JobName:       "test-job",
				User:          "testuser",
				Account:       "test-account",
				Partition:     "gpu",
				QOS:           "normal",
				State:         scheduler.JobStateRunning,
				Reason:        "Running",
				SubmitTime:    time.Now().Add(-1 * time.Hour),
				StartTime:     time.Now().Add(-30 * time.Minute),
				EndTime:       time.Time{},
				TimeLimit:     2 * time.Hour,
				Nodes:         2,
				CPUs:          8,
				GPUs:          4,
				Memory:        32,
				WorkloadType:  slurm.WorkloadTypePyTorch,
				NodeList:      []string{"node-1", "node-2"},
				ExitCode:      0,
				Namespace:     "default",
				WorkloadName:  "test-workload",
			},
		},
		{
			name: "completed job",
			job: &JobRecord{
				JobID:         "job-456",
				JobName:       "completed-job",
				User:          "testuser",
				Account:       "test-account",
				Partition:     "gpu",
				QOS:           "normal",
				State:         scheduler.JobStateCompleted,
				Reason:        "Completed successfully",
				SubmitTime:    time.Now().Add(-2 * time.Hour),
				StartTime:     time.Now().Add(-110 * time.Minute),
				EndTime:       time.Now().Add(-10 * time.Minute),
				TimeLimit:     2 * time.Hour,
				Nodes:         1,
				CPUs:          4,
				GPUs:          2,
				Memory:        16,
				WorkloadType:  slurm.WorkloadTypeTensorFlow,
				ExitCode:      0,
				Namespace:     "default",
				WorkloadName:  "completed-workload",
			},
		},
		{
			name: "pending job",
			job: &JobRecord{
				JobID:         "job-789",
				JobName:       "pending-job",
				User:          "testuser",
				Account:       "test-account",
				Partition:     "gpu",
				QOS:           "normal",
				State:         scheduler.JobStatePending,
				SubmitTime:    time.Now(),
				TimeLimit:     1 * time.Hour,
				Nodes:         1,
				CPUs:          2,
				GPUs:          1,
				Memory:        8,
				WorkloadType:  slurm.WorkloadTypeMPI,
				Namespace:     "default",
				WorkloadName:  "pending-workload",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := NewJobResponse(tt.job)

			assert.Equal(t, tt.job.JobID, resp.JobID)
			assert.Equal(t, tt.job.JobName, resp.JobName)
			assert.Equal(t, tt.job.User, resp.User)
			assert.Equal(t, tt.job.Account, resp.Account)
			assert.Equal(t, tt.job.Partition, resp.Partition)
			assert.Equal(t, tt.job.QOS, resp.QOS)
			assert.Equal(t, string(tt.job.State), resp.State)
			assert.Equal(t, tt.job.Reason, resp.Reason)
			assert.Equal(t, tt.job.SubmitTime, resp.SubmitTime)
			assert.Equal(t, tt.job.Nodes, resp.Nodes)
			assert.Equal(t, tt.job.CPUs, resp.CPUs)
			assert.Equal(t, tt.job.GPUs, resp.GPUs)
			assert.Equal(t, tt.job.Memory, resp.Memory)
			assert.Equal(t, tt.job.WorkloadType.String(), resp.WorkloadType)
			assert.Equal(t, tt.job.Namespace, resp.Namespace)
			assert.Equal(t, tt.job.WorkloadName, resp.WorkloadName)

			// Check optional fields
			if !tt.job.StartTime.IsZero() {
				require.NotNil(t, resp.StartTime)
				assert.Equal(t, tt.job.StartTime, *resp.StartTime)
			}
			if !tt.job.EndTime.IsZero() {
				require.NotNil(t, resp.EndTime)
				assert.Equal(t, tt.job.EndTime, *resp.EndTime)
			}
			if tt.job.TimeLimit > 0 {
				assert.NotEmpty(t, resp.TimeLimit)
			}

			// Check elapsed time is calculated
			assert.NotEmpty(t, resp.ElapsedTime)
		})
	}
}

func TestCalculateElapsedTime(t *testing.T) {
	now := time.Now()
	baseJob := &JobRecord{
		SubmitTime: now.Add(-2 * time.Hour),
		StartTime:  now.Add(-1 * time.Hour),
		EndTime:    now,
	}

	tests := []struct {
		name  string
		state scheduler.JobState
		start time.Time
		end   time.Time
		want  string
	}{
		{
			name:  "pending job",
			state: scheduler.JobStatePending,
			start: time.Time{},
			end:   time.Time{},
			want:  "0:00",
		},
		{
			name:  "running job less than hour",
			state: scheduler.JobStateRunning,
			start: now.Add(-30 * time.Minute),
			end:   time.Time{},
			want:  "0h30m0s",
		},
		{
			name:  "running job with hours",
			state: scheduler.JobStateRunning,
			start: now.Add(-2*time.Hour - 30*time.Minute),
			end:   time.Time{},
			want:  "2h30m0s",
		},
		{
			name:  "running job with seconds",
			state: scheduler.JobStateRunning,
			start: now.Add(-1*time.Hour - 45*time.Minute - 30*time.Second),
			end:   time.Time{},
			want:  "1h45m30s",
		},
		{
			name:  "completed job short duration",
			state: scheduler.JobStateCompleted,
			start: now.Add(-30 * time.Minute),
			end:   now,
			want:  "0h30m0s",
		},
		{
			name:  "completed job with hours",
			state: scheduler.JobStateCompleted,
			start: now.Add(-5 * time.Hour),
			end:   now,
			want:  "5h0m0s",
		},
		{
			name:  "completed job more than day",
			state: scheduler.JobStateCompleted,
			start: now.Add(-26*time.Hour - 30*time.Minute),
			end:   now,
			want:  "1d2h30m",
		},
		{
			name:  "failed job",
			state: scheduler.JobStateFailed,
			start: now.Add(-3 * time.Hour),
			end:   now.Add(-1 * time.Hour),
			want:  "2h0m0s",
		},
		{
			name:  "cancelled job",
			state: scheduler.JobStateCancelled,
			start: now.Add(-1 * time.Hour),
			end:   now,
			want:  "1h0m0s",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := &JobRecord{
				State:      tt.state,
				StartTime:  tt.start,
				EndTime:    tt.end,
				SubmitTime: baseJob.SubmitTime,
			}
			got := calculateElapsedTime(job)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCalculateElapsedTime_ZeroStartTime(t *testing.T) {
	job := &JobRecord{
		State:      scheduler.JobStateRunning,
		StartTime:  time.Time{},
		EndTime:    time.Now(),
		SubmitTime: time.Now().Add(-1 * time.Hour),
	}
	got := calculateElapsedTime(job)
	assert.Equal(t, "0:00", got)
}
