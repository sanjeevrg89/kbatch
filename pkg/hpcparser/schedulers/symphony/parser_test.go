package symphony

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSymphonyBasic(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantName     string
		wantNodes    int
		wantCpus     int
		wantGpus     int
		wantWalltime time.Duration
		wantQueue    string
		wantErr      bool
	}{
		{
			name: "basic job",
			input: `#!/bin/bash
#SYM app_name = test-job
#SYM slots = 16
#SYM wall_clock_limit = 01:00:00
echo "run my job"`,
			wantName:     "test-job",
			wantCpus:     16,
			wantWalltime: time.Hour,
		},
		{
			name: "gpu job",
			input: `#!/bin/bash
#SYM app_name = gpu-training
#SYM slots = 8
#SYM gpu = 4
#SYM wall_clock_limit = 02:00:00
nvidia-smi`,
			wantName:     "gpu-training",
			wantCpus:     8,
			wantGpus:     4,
			wantWalltime: 2 * time.Hour,
		},
		{
			name: "multi-host job",
			input: `#!/bin/bash
#SYM app_name = distributed-job
#SYM hosts = 4
#SYM slots = 32
#SYM consumer = gpu-queue
#SYM wall_clock_limit = 12:00:00
mpirun ./my_app`,
			wantName:     "distributed-job",
			wantNodes:    4,
			wantCpus:     32,
			wantQueue:    "gpu-queue",
			wantWalltime: 12 * time.Hour,
		},
		{
			name: "memory and output",
			input: `#!/bin/bash
#SYM app_name = mem-job
#SYM mem_limit = 64G
#SYM stdout = /logs/output.txt
#SYM stderr = /logs/error.txt
echo "memory job"`,
			wantName: "mem-job",
		},
		{
			name: "day-hour walltime",
			input: `#!/bin/bash
#SYM app_name = long-job
#SYM wall_clock_limit = 2-12:30:45
echo "long job"`,
			wantName:     "long-job",
			wantWalltime: 2*24*time.Hour + 12*time.Hour + 30*time.Minute + 45*time.Second,
		},
		{
			name: "space-separated directives",
			input: `#!/bin/bash
#SYM app_name test-spaces
#SYM slots 8
#SYM wall_clock_limit 00:30:00
echo "space format"`,
			wantName:     "test-spaces",
			wantCpus:     8,
			wantWalltime: 30 * time.Minute,
		},
		{
			name: "email notification",
			input: `#!/bin/bash
#SYM app_name = notify-job
#SYM notify_user = user@example.com
#SYM notification = complete
#SYM wall_clock_limit = 01:00:00
echo "notify"`,
			wantName:     "notify-job",
			wantWalltime: time.Hour,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewParser()
			spec, err := p.Parse(strings.NewReader(tt.input))

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, spec)

			assert.Equal(t, "symphony", spec.SourceScheduler)
			assert.Equal(t, tt.wantName, spec.JobName)

			if tt.wantNodes > 0 {
				assert.Equal(t, tt.wantNodes, spec.Resources.NodeCount)
			}
			if tt.wantCpus > 0 {
				assert.Equal(t, tt.wantCpus, spec.Resources.CpuCount)
			}
			if tt.wantGpus > 0 {
				assert.Equal(t, tt.wantGpus, spec.Resources.GpuCount)
			}
			if tt.wantWalltime > 0 {
				assert.Equal(t, tt.wantWalltime, spec.Resources.Walltime)
			}
			if tt.wantQueue != "" {
				assert.Equal(t, tt.wantQueue, spec.Queue)
			}
		})
	}
}

func TestSymphonyDetection(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantConfMin float64
	}{
		{
			name: "clear symphony script",
			input: `#!/bin/bash
#SYM app_name = test
#SYM slots = 4
#SYM wall_clock_limit = 01:00:00
echo "test"`,
			wantConfMin: 0.5,
		},
		{
			name: "soamsub command only",
			input: `#!/bin/bash
soamsub -app MyApp -slots 8
soamview
echo "done"`,
			wantConfMin: 0.3,
		},
		{
			name: "no symphony directives",
			input: `#!/bin/bash
echo "Hello, World!"`,
			wantConfMin: 0.0,
		},
	}

	p := NewParser()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, conf, _, err := p.Detect(strings.NewReader(tt.input))
			require.NoError(t, err)
			assert.GreaterOrEqual(t, conf, tt.wantConfMin)
		})
	}
}

func TestSymphonyDetailedParser(t *testing.T) {
	input := `#!/bin/bash
#SYM app_name = detailed-test
#SYM slots = 16
#SYM gpu = 2
#SYM wall_clock_limit = 04:00:00
#SYM consumer = ml-queue
#SYM exclusive
echo "detailed test"`

	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(input))
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Spec)

	assert.Equal(t, "symphony", result.Spec.SourceScheduler)
	assert.Equal(t, "detailed-test", result.Spec.JobName)
	assert.Equal(t, 16, result.Spec.Resources.CpuCount)
	assert.Equal(t, 2, result.Spec.Resources.GpuCount)
	assert.Equal(t, 4*time.Hour, result.Spec.Resources.Walltime)
	assert.Equal(t, "ml-queue", result.Spec.Queue)

	// Coverage should have entries
	assert.NotEmpty(t, result.Coverage.Fields)

	// No errors for valid input
	assert.Empty(t, result.Errors())
}

func TestSymphonyCrossSchedulerDetection(t *testing.T) {
	input := `#!/bin/bash
#SYM app_name = test
#SBATCH --nodes=2
#SYM slots = 8
echo "mixed"` 

	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(input))
	require.NoError(t, err)
	require.NotNil(t, result)

	// Should detect cross-scheduler directive
	infos := result.Info()
	assert.NotEmpty(t, infos)

	found := false
	for _, info := range infos {
		if strings.Contains(info.Message, "Slurm") {
			found = true
			break
		}
	}
	assert.True(t, found, "should detect Slurm directive")
}

func TestSymphonyErrorRecovery(t *testing.T) {
	input := `#!/bin/bash
#SYM app_name = test
#SYM slots = not_a_number
#SYM wall_clock_limit = 01:00:00
echo "malformed"`

	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(input))
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Spec)

	// Should have error for invalid slot count
	assert.NotEmpty(t, result.Errors())

	// But job name should still be parsed
	assert.Equal(t, "test", result.Spec.JobName)
}

func TestSymphonyGenerator(t *testing.T) {
	// Parse a Symphony script
	input := `#!/bin/bash
#SYM app_name = roundtrip-test
#SYM slots = 8
#SYM gpu = 2
#SYM consumer = ml-queue
#SYM wall_clock_limit = 02:00:00
echo "test job"`

	p := NewParser()
	spec, err := p.Parse(strings.NewReader(input))
	require.NoError(t, err)

	// Generate back to Symphony
	g := NewGenerator()
	script, err := g.Generate(spec)
	require.NoError(t, err)

	// Verify key directives are present
	assert.Contains(t, script, "#SYM app_name = roundtrip-test")
	assert.Contains(t, script, "#SYM slots = 8")
	assert.Contains(t, script, "#SYM gpu = 2")
	assert.Contains(t, script, "#SYM consumer = ml-queue")
	assert.Contains(t, script, "echo \"test job\"")
}
