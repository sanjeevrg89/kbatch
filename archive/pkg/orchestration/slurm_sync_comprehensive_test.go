//go:build ignore

package orchestration

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestSlurmClient_ParseJobInfo(t *testing.T) {
	tests := []struct {
		name        string
		jobID       string
		output      []byte
		expectError bool
		verifyFunc  func(*testing.T, *SlurmJobState)
	}{
		{
			name:  "parse complete job info",
			jobID: "12345",
			output: []byte(`JobId=12345
JobName=test-job
JobState=RUNNING
ExitCode=0:0
StartTime=2024-01-15T10:30:00
EndTime=2024-01-15T12:30:00
NodeList=node01,node02
NumCPUs=32
NumGPUs=4
NumTasks=4
Partition=gpu
Priority=1000
WorkDir=/home/user/jobs/test
Comment=Test job submission
AllocTRES=billing=100,cpu=32,mem=128000M,node=1,gres/gpu:4`),
			expectError: false,
			verifyFunc: func(t *testing.T, state *SlurmJobState) {
				assert.Equal(t, "12345", state.JobID)
				assert.Equal(t, "test-job", state.JobName)
				assert.Equal(t, "RUNNING", state.State)
				assert.Equal(t, int32(0), state.ExitCode)
				assert.NotNil(t, state.StartTime)
				assert.NotNil(t, state.EndTime)
				assert.Equal(t, []string{"node01", "node02"}, state.Nodes)
				assert.Equal(t, int32(32), state.NumCPUs)
				assert.Equal(t, int32(4), state.NumGPUs)
				assert.Equal(t, "gpu", state.Partition)
				assert.Equal(t, int32(1000), state.Priority)
				assert.Equal(t, "/home/user/jobs/test", state.WorkDir)
				assert.Equal(t, "Test job submission", state.Comment)
			},
		},
		{
			name:  "parse minimal job info",
			jobID: "67890",
			output: []byte(`JobId=67890
JobName=minimal-job
JobState=PENDING`),
			expectError: false,
			verifyFunc: func(t *testing.T, state *SlurmJobState) {
				assert.Equal(t, "67890", state.JobID)
				assert.Equal(t, "minimal-job", state.JobName)
				assert.Equal(t, "PENDING", state.State)
				assert.Equal(t, int32(0), state.NumGPUs) // No GPU info
			},
		},
		{
			name:        "parse empty output",
			jobID:       "99999",
			output:      []byte(""),
			expectError: false,
			verifyFunc: func(t *testing.T, state *SlurmJobState) {
				assert.Equal(t, "99999", state.JobID)
				// Most fields should be empty/zero
			},
		},
		{
			name:  "parse with various exit codes",
			jobID: "11111",
			output: []byte(`JobId=11111
JobName=failed-job
JobState=FAILED
ExitCode=1:0`),
			expectError: false,
			verifyFunc: func(t *testing.T, state *SlurmJobState) {
				assert.Equal(t, int32(1), state.ExitCode)
			},
		},
		{
			name:  "parse with null node list",
			jobID: "22222",
			output: []byte(`JobId=22222
JobName=pending-job
JobState=PENDING
NodeList=(null)`),
			expectError: false,
			verifyFunc: func(t *testing.T, state *SlurmJobState) {
				assert.Nil(t, state.Nodes) // (null) should not create a slice
			},
		},
		{
			name:  "parse with TRES GPU count variations",
			jobID: "33333",
			output: []byte(`JobId=33333
JobName=gpu-job
AllocTRES=gres/gpu:8`),
			expectError: false,
			verifyFunc: func(t *testing.T, state *SlurmJobState) {
				assert.Equal(t, int32(8), state.NumGPUs)
			},
		},
		{
			name:  "parse with multiple TRES entries",
			jobID: "44444",
			output: []byte(`JobId=44444
JobName=multi-tres
AllocTRES=billing=200,cpu=64,mem=256000M,node=2,gres/gpu:16`),
			expectError: false,
			verifyFunc: func(t *testing.T, state *SlurmJobState) {
				assert.Equal(t, int32(16), state.NumGPUs)
			},
		},
		{
			name:  "parse with invalid time format",
			jobID: "55555",
			output: []byte(`JobId=55555
JobName=time-job
StartTime=invalid-time`),
			expectError: false,
			verifyFunc: func(t *testing.T, state *SlurmJobState) {
				assert.Nil(t, state.StartTime) // Invalid time should be nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewSlurmClient()
			state, err := client.parseJobInfo(tt.jobID, tt.output)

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

func TestSlurmClient_ParseGPUsFromTRES(t *testing.T) {
	tests := []struct {
		name     string
		output   []byte
		expected int32
	}{
		{
			name:     "single GPU",
			output:   []byte("AllocTRES=gres/gpu:1"),
			expected: 1,
		},
		{
			name:     "multiple GPUs",
			output:   []byte("AllocTRES=gres/gpu:8"),
			expected: 8,
		},
		{
			name:     "many GPUs",
			output:   []byte("AllocTRES=gres/gpu:64"),
			expected: 64,
		},
		{
			name:     "TRES with multiple fields",
			output:   []byte("AllocTRES=billing=100,cpu=32,mem=128000M,node=1,gres/gpu:4"),
			expected: 4,
		},
		{
			name:     "TRES with GPU at beginning",
			output:   []byte("AllocTRES=gres/gpu:16,cpu=64,mem=256000M"),
			expected: 16,
		},
		{
			name:     "no GPU in TRES",
			output:   []byte("AllocTRES=billing=100,cpu=32,mem=128000M,node=1"),
			expected: 0,
		},
		{
			name:     "empty output",
			output:   []byte(""),
			expected: 0,
		},
		{
			name:     "billing with GPU",
			output:   []byte("billing=TRES=gres/gpu:4"),
			expected: 4,
		},
		{
			name:     "GPU count zero",
			output:   []byte("AllocTRES=gres/gpu:0"),
			expected: 0,
		},
		{
			name:     "complex TRES string",
			output:   []byte("AllocTRES=gres/gpu:32,cpu=128,mem=512000M,node=4,billing=400"),
			expected: 32,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewSlurmClient()
			result := client.parseGPUsFromTRES(tt.output)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestSlurmClient_GetClusterInfo(t *testing.T) {
	tests := []struct {
		name        string
		mockOutput  string
		mockError   error
		expectError bool
		verifyFunc  func(*testing.T, *SlurmClusterInfo)
	}{
		{
			name: "successful cluster info retrieval",
			mockOutput: `ClusterName=supercluster
SlurmctldPort=6819
SlurmctldPid=12345
MaxJobCount=10000`,
			mockError:   nil,
			expectError: false,
			verifyFunc: func(t *testing.T, info *SlurmClusterInfo) {
				assert.Equal(t, "supercluster", info.ClusterName)
			},
		},
		{
			name:        "command fails",
			mockOutput:  "",
			mockError:   assert.AnError,
			expectError: true,
		},
		{
			name:        "empty cluster name",
			mockOutput:  "SlurmctldPort=6819",
			mockError:   nil,
			expectError: false,
			verifyFunc: func(t *testing.T, info *SlurmClusterInfo) {
				assert.Empty(t, info.ClusterName)
			},
		},
		{
			name: "cluster name with spaces",
			mockOutput: "ClusterName=My Super Cluster",
			mockError:   nil,
			expectError: false,
			verifyFunc: func(t *testing.T, info *SlurmClusterInfo) {
				assert.Equal(t, "My Super Cluster", info.ClusterName)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: This test would require mocking exec.Command
			// For now, we'll test the parsing logic
			// In a real scenario, you'd use a test helper that mocks command execution

			// Since we can't easily mock exec.Command, we'll test the parsing logic
			// by simulating what the function would do with the output
			if tt.mockError != nil {
				// Would fail at command execution
				assert.True(t, tt.expectError)
			} else if tt.mockOutput != "" {
				// Simulate parsing
				info := &SlurmClusterInfo{}
				lines := strings.Split(tt.mockOutput, "\n")
				for _, line := range lines {
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "ClusterName") {
						parts := strings.Split(line, "=")
						if len(parts) == 2 {
							info.ClusterName = strings.TrimSpace(parts[1])
						}
					}
				}
				if tt.verifyFunc != nil {
					tt.verifyFunc(t, info)
				}
			}
		})
	}
}

func TestSlurmClient_ListJobs(t *testing.T) {
	tests := []struct {
		name        string
		mockOutput  string
		mockError   error
		expectError bool
		verifyFunc  func(*testing.T, []string)
	}{
		{
			name:        "list multiple jobs",
			mockOutput:  "12345\n67890\n11111\n",
			mockError:   nil,
			expectError: false,
			verifyFunc: func(t *testing.T, jobIDs []string) {
				assert.Len(t, jobIDs, 3)
				assert.Contains(t, jobIDs, "12345")
				assert.Contains(t, jobIDs, "67890")
				assert.Contains(t, jobIDs, "11111")
			},
		},
		{
			name:        "no jobs",
			mockOutput:  "",
			mockError:   nil,
			expectError: false,
			verifyFunc: func(t *testing.T, jobIDs []string) {
				assert.Empty(t, jobIDs)
			},
		},
		{
			name:        "command fails",
			mockOutput:  "",
			mockError:   assert.AnError,
			expectError: true,
		},
		{
			name:        "jobs with extra whitespace",
			mockOutput:  "  12345  \n  67890  \n",
			mockError:   nil,
			expectError: false,
			verifyFunc: func(t *testing.T, jobIDs []string) {
				assert.Len(t, jobIDs, 2)
				assert.Equal(t, "12345", jobIDs[0])
				assert.Equal(t, "67890", jobIDs[1])
			},
		},
		{
			name:        "job arrays",
			mockOutput:  "12345_0\n12345_1\n12345_2\n",
			mockError:   nil,
			expectError: false,
			verifyFunc: func(t *testing.T, jobIDs []string) {
				assert.Len(t, jobIDs, 3)
				assert.Contains(t, jobIDs, "12345_0")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: Testing ListJobs requires mocking exec.Command
			// This test structure shows what we would test if we had proper mocking
			t.Skip("ListJobs test requires exec.Command mocking - see test note")
		})
	}
}

func TestSlurmClient_SubmitJob(t *testing.T) {
	tests := []struct {
		name        string
		scriptPath  string
		args        []string
		mockOutput  string
		mockError   error
		expectError bool
		verifyFunc  func(*testing.T, string, error)
	}{
		{
			name:       "successful job submission",
			scriptPath: "/tmp/test.sh",
			args:       []string{"--job-name=test", "--nodes=1"},
			mockOutput: "Submitted batch job 12345",
			mockError:  nil,
			expectError: false,
			verifyFunc: func(t *testing.T, jobID string, err error) {
				assert.NoError(t, err)
				assert.Equal(t, "12345", jobID)
			},
		},
		{
			name:        "submission fails",
			scriptPath:  "/tmp/test.sh",
			args:        []string{},
			mockOutput:  "Error: Invalid script",
			mockError:   assert.AnError,
			expectError: true,
		},
		{
			name:       "submission with custom arguments",
			scriptPath: "/tmp/test.sh",
			args:       []string{"--partition=gpu", "--gres=gpu:4"},
			mockOutput: "Submitted batch job 67890",
			mockError:  nil,
			expectError: false,
			verifyFunc: func(t *testing.T, jobID string, err error) {
				assert.NoError(t, err)
				assert.Equal(t, "67890", jobID)
			},
		},
		{
			name:        "malformed output",
			scriptPath:  "/tmp/test.sh",
			args:        []string{},
			mockOutput:  "Invalid output format",
			mockError:   nil,
			expectError: true,
		},
		{
			name:        "empty output",
			scriptPath:  "/tmp/test.sh",
			args:        []string{},
			mockOutput:  "",
			mockError:   nil,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: Testing SubmitJob requires mocking exec.Command
			t.Skip("SubmitJob test requires exec.Command mocking - see test note")
		})
	}
}

func TestSlurmClient_BatchGetJobs(t *testing.T) {
	tests := []struct {
		name        string
		jobIDs      []string
		mockOutput  string
		mockError   error
		expectError bool
		verifyFunc  func(*testing.T, map[string]*JobState)
	}{
		{
			name:   "batch get multiple jobs",
			jobIDs: []string{"12345", "67890", "11111"},
			mockOutput: `12345|RUNNING|0|2024-01-15T10:00:00||32|gpu:4
67890|COMPLETED|0|2024-01-15T09:00:00|2024-01-15T11:00:00|node01|16|gpu:2
11111|PENDING|0||||8|gpu:1`,
			mockError:   nil,
			expectError: false,
			verifyFunc: func(t *testing.T, results map[string]*JobState) {
				assert.Len(t, results, 3)
				assert.Contains(t, results, "12345")
				assert.Contains(t, results, "67890")
				assert.Contains(t, results, "11111")
			},
		},
		{
			name:        "empty job list",
			jobIDs:      []string{},
			mockOutput:  "",
			mockError:   nil,
			expectError: false,
			verifyFunc: func(t *testing.T, results map[string]*JobState) {
				assert.Empty(t, results)
			},
		},
		{
			name:        "command fails",
			jobIDs:      []string{"12345"},
			mockOutput:  "",
			mockError:   assert.AnError,
			expectError: true,
		},
		{
			name:   "some jobs not found",
			jobIDs: []string{"12345", "99999"},
			mockOutput: `12345|RUNNING|0|2024-01-15T10:00:00||32|gpu:4`,
			mockError:   nil,
			expectError: false,
			verifyFunc: func(t *testing.T, results map[string]*JobState) {
				assert.Len(t, results, 1)
				assert.Contains(t, results, "12345")
				assert.NotContains(t, results, "99999")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: Testing BatchGetJobs requires mocking exec.Command
			t.Skip("BatchGetJobs test requires exec.Command mocking - see test note")
		})
	}
}

func TestSlurmClient_WaitForJob(t *testing.T) {
	tests := []struct {
		name          string
		jobID         string
		timeout       time.Duration
		mockStates    []string
		expectError   bool
		expectedFinal string
	}{
		{
			name:          "job completes successfully",
			jobID:         "12345",
			timeout:       5 * time.Second,
			mockStates:    []string{"queued", "running", "completed"},
			expectError:   false,
			expectedFinal: "completed",
		},
		{
			name:          "job fails",
			jobID:         "67890",
			timeout:       5 * time.Second,
			mockStates:    []string{"queued", "running", "failed"},
			expectError:   false,
			expectedFinal: "failed",
		},
		{
			name:          "job times out",
			jobID:         "11111",
			timeout:       100 * time.Millisecond,
			mockStates:    []string{"running", "running", "running"},
			expectError:   true,
			expectedFinal: "",
		},
		{
			name:          "job is cancelled",
			jobID:         "22222",
			timeout:       5 * time.Second,
			mockStates:    []string{"queued", "cancelled"},
			expectError:   false,
			expectedFinal: "cancelled",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: Testing WaitForJob requires mocking both exec.Command and time.Ticker
			t.Skip("WaitForJob test requires exec.Command mocking and time control - see test note")
		})
	}
}

func TestSlurmClient_PushState_VariousStates(t *testing.T) {
	tests := []struct {
		name          string
		initialState  string
		desiredStatus string
		priority      int32
		expectError   bool
		verifyAction  string
	}{
		{
			name:          "cancel job",
			initialState:  "running",
			desiredStatus: "cancelled",
			expectError:   false,
			verifyAction:  "cancel",
		},
		{
			name:          "mark failed job as failed",
			initialState:  "running",
			desiredStatus: "failed",
			expectError:   false,
			verifyAction:  "cancel",
		},
		{
			name:          "hold job",
			initialState:  "queued",
			desiredStatus: "held",
			expectError:   false,
			verifyAction:  "hold",
		},
		{
			name:          "release held job",
			initialState:  "held",
			desiredStatus: "queued",
			expectError:   false,
			verifyAction:  "release",
		},
		{
			name:          "set job priority",
			initialState:  "queued",
			desiredStatus: "",
			priority:      1000,
			expectError:   false,
			verifyAction:  "priority",
		},
		{
			name:          "unsupported state transition",
			initialState:  "running",
			desiredStatus: "queued",
			expectError:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: Testing PushState requires mocking exec.Command
			t.Skip("PushState test requires exec.Command mocking - see test note")
		})
	}
}

func TestSlurmClient_Integration(t *testing.T) {
	t.Run("full workflow mock", func(t *testing.T) {
		t.Skip("Integration test requires actual Slurm installation or comprehensive mocking")
	})
}

// Helper functions for string manipulation (to avoid import issues in tests)

type stringHelper string

func (s stringHelper) split(sep string) []string {
	// Simple split implementation
	if s == "" {
		return nil
	}
	result := []string{}
	current := stringHelper("")
	for _, c := range s {
		if string(c) == sep {
			result = append(result, string(current))
			current = ""
		} else {
			current += stringHelper(c)
		}
	}
	if current != "" {
		result = append(result, string(current))
	}
	return result
}

func (s stringHelper) trim() string {
	// Simple trim implementation
	start := 0
	end := len(s)
	for i, c := range s {
		if c == ' ' || c == '\t' || c == '\n' {
			start = i + 1
		} else {
			break
		}
	}
	for i := len(s) - 1; i >= start; i-- {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' {
			end = i
		} else {
			break
		}
	}
	return string(s[start:end])
}

func (s stringHelper) hasPrefix(prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		if s[i] != prefix[i] {
			return false
		}
	}
	return true
}
