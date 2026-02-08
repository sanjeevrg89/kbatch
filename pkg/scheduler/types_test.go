// Package scheduler provides tests for scheduler types
package scheduler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPreemptionPolicyValues(t *testing.T) {
	tests := []struct {
		policy   PreemptionPolicy
		expected string
	}{
		{PreemptionNever, "Never"},
		{PreemptionLowerPriority, "LowerPriority"},
		{PreemptionAny, "Any"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.policy))
		})
	}
}

func TestRestartPolicyValues(t *testing.T) {
	tests := []struct {
		policy   RestartPolicy
		expected string
	}{
		{RestartNever, "Never"},
		{RestartOnFailure, "OnFailure"},
		{RestartAlways, "Always"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.policy))
		})
	}
}

func TestDependencyTypeValues(t *testing.T) {
	tests := []struct {
		depType  DependencyType
		expected string
	}{
		{DependencyAfter, "after"},
		{DependencyAfterOK, "afterok"},
		{DependencyAfterNotOK, "afternotok"},
		{DependencyAfterAny, "afterany"},
		{DependencyExpand, "expand"},
		{DependencySingleton, "singleton"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.depType))
		})
	}
}

func TestJobResources(t *testing.T) {
	resources := JobResources{
		GPUs:      8,
		CPU:       32,
		MemoryMB:  64000,
		StorageMB: 100000,
	}

	assert.Equal(t, int32(8), resources.GPUs)
	assert.Equal(t, int32(32), resources.CPU)
	assert.Equal(t, int64(64000), resources.MemoryMB)
	assert.Equal(t, int64(100000), resources.StorageMB)
}

func TestSchedulingPolicyDefaults(t *testing.T) {
	policy := SchedulingPolicy{}

	// Check defaults
	assert.False(t, policy.GangScheduling)
	assert.Equal(t, int32(0), policy.Priority)
	assert.False(t, policy.AllowPreemption)
	assert.False(t, policy.CanBePreempted)
	assert.Empty(t, policy.Account)
	assert.Empty(t, policy.Partition)
	assert.Empty(t, policy.QOS)
	assert.Equal(t, 0, policy.MaxRetries)
}

func TestSchedulingPolicyWithValues(t *testing.T) {
	policy := SchedulingPolicy{
		GangScheduling:   true,
		MinAvailable:     4,
		Priority:         500,
		PreemptionPolicy: PreemptionLowerPriority,
		AllowPreemption:  true,
		CanBePreempted:   false,
		Account:          "research-team",
		Partition:        "gpu-queue",
		QOS:              "high",
		TimeLimit:        4 * time.Hour,
		MaxRetries:       3,
		RestartPolicy:    RestartOnFailure,
	}

	assert.True(t, policy.GangScheduling)
	assert.Equal(t, 4, policy.MinAvailable)
	assert.Equal(t, int32(500), policy.Priority)
	assert.Equal(t, PreemptionLowerPriority, policy.PreemptionPolicy)
	assert.True(t, policy.AllowPreemption)
	assert.False(t, policy.CanBePreempted)
	assert.Equal(t, "research-team", policy.Account)
	assert.Equal(t, "gpu-queue", policy.Partition)
	assert.Equal(t, "high", policy.QOS)
	assert.Equal(t, 4*time.Hour, policy.TimeLimit)
	assert.Equal(t, 3, policy.MaxRetries)
	assert.Equal(t, RestartOnFailure, policy.RestartPolicy)
}

func TestResourceQuota(t *testing.T) {
	quota := ResourceQuota{
		MaxCPU:       1000,
		MaxMemory:    4000,
		MaxGPUs:      160,
		MaxNodes:     50,
		MaxRunningJobs: 100,
		MaxTotalJobs: 500,
		MaxWallTime:  "24h",
	}

	assert.Equal(t, 1000, quota.MaxCPU)
	assert.Equal(t, 4000, quota.MaxMemory)
	assert.Equal(t, 160, quota.MaxGPUs)
	assert.Equal(t, 50, quota.MaxNodes)
	assert.Equal(t, 100, quota.MaxRunningJobs)
	assert.Equal(t, 500, quota.MaxTotalJobs)
	assert.Equal(t, "24h", quota.MaxWallTime)
}

func TestJobDependency(t *testing.T) {
	tests := []struct {
		name string
		dep  JobDependency
	}{
		{
			name: "afterok dependency",
			dep: JobDependency{
				Type:  DependencyAfterOK,
				JobID: "job-123",
			},
		},
		{
			name: "singleton dependency",
			dep: JobDependency{
				Type:  DependencySingleton,
				JobID: "job-456",
			},
		},
		{
			name: "afterok with state",
			dep: JobDependency{
				Type:  DependencyAfterOK,
				JobID: "job-789",
				State: "COMPLETED",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotEmpty(t, tt.dep.Type)
			assert.NotEmpty(t, tt.dep.JobID)
		})
	}
}

func TestSchedulingPolicyWithDependencies(t *testing.T) {
	policy := SchedulingPolicy{
		DependsOn: []JobDependency{
			{
				Type:  DependencyAfterOK,
				JobID: "job-1",
			},
			{
				Type:  DependencyAfterAny,
				JobID: "job-2",
			},
		},
	}

	assert.Len(t, policy.DependsOn, 2)
	assert.Equal(t, DependencyAfterOK, policy.DependsOn[0].Type)
	assert.Equal(t, "job-1", policy.DependsOn[0].JobID)
	assert.Equal(t, DependencyAfterAny, policy.DependsOn[1].Type)
	assert.Equal(t, "job-2", policy.DependsOn[1].JobID)
}

func TestSchedulingPolicyWithTimeConstraints(t *testing.T) {
	now := time.Now()
	policy := SchedulingPolicy{
		BeginTime: now.Add(1 * time.Hour),
		Deadline:  now.Add(24 * time.Hour),
		TimeLimit: 8 * time.Hour,
	}

	assert.False(t, policy.BeginTime.IsZero())
	assert.False(t, policy.Deadline.IsZero())
	assert.Greater(t, policy.Deadline.Sub(policy.BeginTime), time.Duration(0))
	assert.Equal(t, 8*time.Hour, policy.TimeLimit)
}

func TestSchedulingPolicyWithReservation(t *testing.T) {
	reservation := &Reservation{
		Name:     "res-1",
		StartTime: time.Now().Add(2 * time.Hour),
		EndTime:   time.Now().Add(6 * time.Hour),
		Nodes:     10,
		NodeList:  []string{"node-1", "node-2"},
		Features: map[string]string{
			"gpu": "a100",
		},
	}

	policy := SchedulingPolicy{
		Reservation: reservation,
	}

	assert.NotNil(t, policy.Reservation)
	assert.Equal(t, "res-1", policy.Reservation.Name)
	assert.Len(t, policy.Reservation.NodeList, 2)
	assert.Len(t, policy.Reservation.Features, 1)
}

func TestSchedulingPolicyBackfill(t *testing.T) {
	policy := SchedulingPolicy{
		BackfillEligible: true,
		ExclusiveNodes:   true,
	}

	assert.True(t, policy.BackfillEligible)
	assert.True(t, policy.ExclusiveNodes)
}

func TestSchedulingPolicyWithResourceQuota(t *testing.T) {
	quota := &ResourceQuota{
		MaxCPU:    100,
		MaxMemory: 400,
		MaxGPUs:   8,
	}

	policy := SchedulingPolicy{
		ResourceQuota: quota,
	}

	assert.NotNil(t, policy.ResourceQuota)
	assert.Equal(t, 100, policy.ResourceQuota.MaxCPU)
	assert.Equal(t, 400, policy.ResourceQuota.MaxMemory)
	assert.Equal(t, 8, policy.ResourceQuota.MaxGPUs)
}
