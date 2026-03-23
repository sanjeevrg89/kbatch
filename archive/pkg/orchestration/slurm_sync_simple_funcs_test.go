//go:build ignore

package orchestration

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewSlurmClient(t *testing.T) {
	client := NewSlurmClient()
	assert.NotNil(t, client)
	assert.Equal(t, "squeue", client.squeuePath)
	assert.Equal(t, "sacct", client.sacctPath)
	assert.Equal(t, "scontrol", client.scontrolPath)
}

func TestNewSlurmClientWithPath(t *testing.T) {
	client := NewSlurmClientWithPath("/custom/squeue", "/custom/sacct", "/custom/scontrol")
	assert.NotNil(t, client)
	assert.Equal(t, "/custom/squeue", client.squeuePath)
	assert.Equal(t, "/custom/sacct", client.sacctPath)
	assert.Equal(t, "/custom/scontrol", client.scontrolPath)
}

func TestSlurmClient_SetClusterName(t *testing.T) {
	client := NewSlurmClient()
	assert.Empty(t, client.clusterName)

	client.SetClusterName("test-cluster")
	assert.Equal(t, "test-cluster", client.clusterName)
}

func TestMapSlurmState_Comprehensive(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"PENDING", "queued"},
		{"PENDING_HOLD", "queued"},
		{"RUNNING", "running"},
		{"CONFIGURING", "running"},
		{"COMPLETING", "running"},
		{"STOPPING", "running"},
		{"COMPLETED", "completed"},
		{"CD", "completed"},
		{"FAILED", "failed"},
		{"CANCELLED", "failed"},
		{"TIMEOUT", "failed"},
		{"PREEMPTED", "failed"},
		{"NODE_FAIL", "failed"},
		{"SUSPENDED", "suspended"},
		{"REVOKED", "failed"},
		{"SPECIAL_EXIT", "failed"},
		{"UNKNOWN_STATE", "running"},
		{"", "running"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			client := NewSlurmClient()
			result := client.mapSlurmState(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestSlurmClient_ParseSqueueOutput(t *testing.T) {
	tests := []struct {
		name        string
		jobID       string
		output      []byte
		expectError bool
		verifyFunc  func(*testing.T, *JobState)
	}{
		{
			name:  "valid output",
			jobID: "12345",
			output: []byte("12345|RUNNING|0|2024-01-15T10:30:00|node01,node02|32|4|100"),
			expectError: false,
			verifyFunc: func(t *testing.T, state *JobState) {
				assert.Equal(t, "12345", state.JobID)
				assert.Equal(t, "running", state.Status)
				assert.Equal(t, int32(0), *state.ExitCode)
				assert.NotNil(t, state.StartTime)
				assert.Equal(t, []string{"node01", "node02"}, state.Nodes)
				assert.Equal(t, int32(32), state.Resources.CPU)
				assert.Equal(t, int32(4), state.Resources.GPUs)
				assert.Equal(t, int32(100), state.Priority)
			},
		},
		{
			name:        "empty output",
			jobID:       "12345",
			output:      []byte(""),
			expectError: true,
		},
		{
			name:        "invalid format",
			jobID:       "12345",
			output:      []byte("invalid"),
			expectError: true,
		},
		{
			name:  "with None values",
			jobID: "67890",
			output: []byte("67890|PENDING||N/A|None|None|None|"),
			expectError: false,
			verifyFunc: func(t *testing.T, state *JobState) {
				assert.Equal(t, "67890", state.JobID)
				assert.Equal(t, "queued", state.Status)
				assert.Nil(t, state.ExitCode)
				assert.Nil(t, state.StartTime)
				assert.Nil(t, state.Nodes)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewSlurmClient()
			state, err := client.parseSqueueOutput(tt.jobID, tt.output)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, state)
				if tt.verifyFunc != nil {
					tt.verifyFunc(t, state)
				}
			}
		})
	}
}

func TestSlurmClient_ParseSacctOutput(t *testing.T) {
	tests := []struct {
		name        string
		jobID       string
		output      []byte
		expectError bool
		verifyFunc  func(*testing.T, *JobState)
	}{
		{
			name:  "valid output",
			jobID: "12345",
			output: []byte("12345|COMPLETED|0|2024-01-15T10:00:00|2024-01-15T12:00:00|node01|32|gpu:4|2024-01-15T09:00:00"),
			expectError: false,
			verifyFunc: func(t *testing.T, state *JobState) {
				assert.Equal(t, "12345", state.JobID)
				assert.Equal(t, "completed", state.Status)
				assert.Equal(t, int32(0), *state.ExitCode)
				assert.NotNil(t, state.StartTime)
				assert.NotNil(t, state.EndTime)
				assert.Equal(t, []string{"node01"}, state.Nodes)
				assert.Equal(t, int32(32), state.Resources.CPU)
				assert.Equal(t, int32(4), state.Resources.GPUs)
			},
		},
		{
			name:        "empty output",
			jobID:       "12345",
			output:      []byte(""),
			expectError: true,
		},
		{
			name:  "with N/A values",
			jobID: "67890",
			output: []byte("67890|PENDING|0|N/A|N/A|None|None|None|2024-01-15T09:00:00"),
			expectError: false,
			verifyFunc: func(t *testing.T, state *JobState) {
				assert.Equal(t, "67890", state.JobID)
				assert.Equal(t, "queued", state.Status)
				assert.Nil(t, state.StartTime)
				assert.Nil(t, state.EndTime)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewSlurmClient()
			state, err := client.parseSacctOutput(tt.jobID, tt.output)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, state)
				if tt.verifyFunc != nil {
					tt.verifyFunc(t, state)
				}
			}
		})
	}
}
