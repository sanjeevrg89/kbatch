// Package schedulers_test provides integration tests for the scheduler registry and auto-detection.
package schedulers_test

import (
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
)

func TestNewDefaultRegistry(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()
	require.NotNil(t, registry, "NewDefaultRegistry should return non-nil registry")

	// Verify all 7 parsers are registered
	names := registry.List()
	assert.Len(t, names, 8, "Expected 8 parsers registered")

	// Sort for consistent comparison
	sort.Strings(names)
	expected := []string{"flux", "gridengine", "htcondor", "loadleveler", "lsf", "pbs", "slurm", "symphony"}
	assert.Equal(t, expected, names, "Expected all 8 scheduler parsers")
}

func TestRegisterAll(t *testing.T) {
	registry := parser.NewRegistry()
	schedulers.RegisterAll(registry)

	// Verify all 7 parsers are registered
	names := registry.List()
	assert.Len(t, names, 8, "Expected 8 parsers after RegisterAll")

	// Verify each parser can be retrieved
	for _, name := range []string{"slurm", "pbs", "lsf", "gridengine", "htcondor", "loadleveler", "symphony", "flux"} {
		p, exists := registry.Get(name)
		assert.True(t, exists, "Parser %s should exist", name)
		assert.NotNil(t, p, "Parser %s should not be nil", name)
	}
}

func TestHTCondorDetection(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()

	tests := []struct {
		name          string
		input         string
		wantScheduler string
		wantConfMin   float64
	}{
		{
			name: "submit file with universe and queue",
			input: `universe = vanilla
executable = /usr/bin/python
arguments = script.py
output = output.txt
error = error.txt
log = job.log
queue
`,
			wantScheduler: "htcondor",
			wantConfMin:   0.8,
		},
		{
			name: "submit file with executable and queue",
			input: `executable = myprogram
queue 10
`,
			wantScheduler: "htcondor",
			wantConfMin:   0.6,
		},
		{
			name: "submit file with request_cpus",
			input: `universe = vanilla
executable = test
request_cpus = 4
request_memory = 8GB
queue
`,
			wantScheduler: "htcondor",
			wantConfMin:   0.8,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.DetectScheduler(tt.input, registry)
			assert.NoError(t, result.Error, "Detection should not error")
			assert.Equal(t, tt.wantScheduler, result.Scheduler, "Scheduler mismatch")
			assert.GreaterOrEqual(t, result.Confidence, tt.wantConfMin, "Confidence too low")
		})
	}
}

func TestLoadLevelerDetection(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()

	tests := []struct {
		name          string
		input         string
		wantScheduler string
		wantConfMin   float64
	}{
		{
			name: "basic LoadLeveler script",
			input: `#@ job_type = parallel
#@ class = normal
#@ wall_clock_limit = 01:00:00
#@ total_tasks = 4
#@ queue
`,
			wantScheduler: "loadleveler",
			wantConfMin:   0.5,
		},
		{
			name: "LoadLeveler with space in directive",
			input: `# @ job_type = serial
# @ class = test
# @ wall_clock_limit = 00:30:00
# @ queue
`,
			wantScheduler: "loadleveler",
			wantConfMin:   0.5,
		},
		{
			name: "LoadLeveler with MPI settings",
			input: `#@ job_type = parallel
#@ total_tasks = 16
#@ tasks_per_node = 4
#@ wall_clock_limit = 02:00:00
#@ account_no = project123
#@ queue
`,
			wantScheduler: "loadleveler",
			wantConfMin:   0.6,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.DetectScheduler(tt.input, registry)
			assert.NoError(t, result.Error, "Detection should not error")
			assert.Equal(t, tt.wantScheduler, result.Scheduler, "Scheduler mismatch")
			assert.GreaterOrEqual(t, result.Confidence, tt.wantConfMin, "Confidence too low")
		})
	}
}

func TestDAGManDetection(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()

	tests := []struct {
		name          string
		input         string
		wantScheduler string
		wantConfMin   float64
	}{
		{
			name: "DAGMan workflow file",
			input: `JOB preprocess preprocess.sub
JOB compute compute.sub
JOB postprocess postprocess.sub
PARENT preprocess CHILD compute
PARENT compute CHILD postprocess
`,
			wantScheduler: "htcondor",
			wantConfMin:   0.9,
		},
		{
			name: "DAGMan with retry",
			input: `JOB job1 job1.sub
JOB job2 job2.sub
PARENT job1 CHILD job2
RETRY job2 3
`,
			wantScheduler: "htcondor",
			wantConfMin:   0.9,
		},
		{
			name: "DAGMan with VARS",
			input: `JOB analysis analysis.sub
VARS analysis input="data.txt"
`,
			wantScheduler: "htcondor",
			wantConfMin:   0.9,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.DetectScheduler(tt.input, registry)
			assert.NoError(t, result.Error, "Detection should not error")
			assert.Equal(t, tt.wantScheduler, result.Scheduler, "Scheduler mismatch")
			assert.GreaterOrEqual(t, result.Confidence, tt.wantConfMin, "Confidence too low")
		})
	}
}

func TestParseWithDetectionHTCondor(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()

	input := `universe = vanilla
executable = /usr/bin/python
arguments = myscript.py
output = output.txt
error = error.txt
log = job.log
request_cpus = 4
request_memory = 8GB
queue
`

	jobspec, err := registry.ParseWithDetection(strings.NewReader(input))
	require.NoError(t, err, "ParseWithDetection should not error")
	require.NotNil(t, jobspec, "JobSpec should not be nil")

	// Verify detection metadata
	assert.Equal(t, "htcondor", jobspec.DetectedScheduler, "DetectedScheduler should be htcondor")
	assert.GreaterOrEqual(t, jobspec.ConfidenceScore, 0.8, "ConfidenceScore should be >= 0.8")
	assert.NotEmpty(t, jobspec.DetectionReasons, "DetectionReasons should not be empty")

	// Verify parsed content
	assert.Equal(t, "htcondor", jobspec.Spec.SourceScheduler, "SourceScheduler should be htcondor")
	assert.Equal(t, "output.txt", jobspec.Spec.OutputFile, "OutputFile mismatch")
	assert.Equal(t, "error.txt", jobspec.Spec.ErrorFile, "ErrorFile mismatch")
	assert.Equal(t, 4, jobspec.Spec.Resources.CpuCount, "CpuCount mismatch")
	assert.Equal(t, "8GB", jobspec.Spec.Resources.Memory, "Memory mismatch")
}

func TestParseWithDetectionLoadLeveler(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()

	input := `#@ job_type = parallel
#@ class = normal
#@ wall_clock_limit = 01:00:00
#@ total_tasks = 4
#@ tasks_per_node = 2
#@ initialdir = /home/user/work
#@ output = job.out
#@ error = job.err
#@ queue
`

	jobspec, err := registry.ParseWithDetection(strings.NewReader(input))
	require.NoError(t, err, "ParseWithDetection should not error")
	require.NotNil(t, jobspec, "JobSpec should not be nil")

	// Verify detection metadata
	assert.Equal(t, "loadleveler", jobspec.DetectedScheduler, "DetectedScheduler should be loadleveler")
	assert.GreaterOrEqual(t, jobspec.ConfidenceScore, 0.5, "ConfidenceScore should be >= 0.5")
	assert.NotEmpty(t, jobspec.DetectionReasons, "DetectionReasons should not be empty")

	// Verify parsed content
	assert.Equal(t, "loadleveler", jobspec.Spec.SourceScheduler, "SourceScheduler should be loadleveler")
}

func TestDetectionConfidenceThreshold(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()

	// Plain shell script should have low confidence
	input := `#!/bin/bash
echo "Hello, World!"
`

	result := parser.DetectScheduler(input, registry)
	assert.Less(t, result.Confidence, 0.3, "Plain shell script should have low confidence")
}

func TestAllSchedulersDetectable(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()

	tests := []struct {
		name          string
		input         string
		wantScheduler string
	}{
		{
			name: "Slurm script",
			input: `#!/bin/bash
#SBATCH --nodes=2
#SBATCH --ntasks-per-node=4
#SBATCH --time=01:00:00
srun myprogram
`,
			wantScheduler: "slurm",
		},
		{
			name: "PBS script",
			input: `#!/bin/bash
#PBS -N myjob
#PBS -l nodes=2:ppn=4
#PBS -l walltime=01:00:00
mpirun myprogram
`,
			wantScheduler: "pbs",
		},
		{
			name: "LSF script",
			input: `#!/bin/bash
#BSUB -J myjob
#BSUB -n 8
#BSUB -W 01:00
#BSUB -o output.txt
mpirun myprogram
`,
			wantScheduler: "lsf",
		},
		{
			name: "Grid Engine script",
			input: `#!/bin/bash
#$ -N myjob
#$ -pe mpi 8
#$ -l h_rt=01:00:00
#$ -o output.txt
mpirun myprogram
`,
			wantScheduler: "gridengine",
		},
		{
			name: "HTCondor submit file",
			input: `universe = vanilla
executable = myprogram
queue
`,
			wantScheduler: "htcondor",
		},
		{
			name: "LoadLeveler script",
			input: `#@ job_type = parallel
#@ total_tasks = 8
#@ queue
`,
			wantScheduler: "loadleveler",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.DetectScheduler(tt.input, registry)
			assert.NoError(t, result.Error, "Detection should not error")
			assert.Equal(t, tt.wantScheduler, result.Scheduler, "Scheduler mismatch for %s", tt.name)
			assert.GreaterOrEqual(t, result.Confidence, 0.3, "Confidence should be >= 0.3 for %s", tt.name)
		})
	}
}
