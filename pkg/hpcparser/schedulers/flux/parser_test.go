package flux

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFluxBasic(t *testing.T) {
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
#flux: --job-name=test-job
#flux: --ntasks=32
#flux: --time=01:00:00
echo "run my job"`,
			wantName:     "test-job",
			wantCpus:     32,
			wantWalltime: time.Hour,
		},
		{
			name: "gpu job",
			input: `#!/bin/bash
#flux: --job-name=gpu-training
#flux: --ntasks=8
#flux: --gpus-per-task=4
#flux: --time=02:00:00
nvidia-smi`,
			wantName:     "gpu-training",
			wantCpus:     8,
			wantGpus:     4,
			wantWalltime: 2 * time.Hour,
		},
		{
			name: "multi-node job",
			input: `#!/bin/bash
#flux: --job-name=distributed-job
#flux: --nodes=4
#flux: --ntasks=32
#flux: --queue=batch
#flux: --time=12:00:00
flux run ./my_app`,
			wantName:     "distributed-job",
			wantNodes:    4,
			wantCpus:     32,
			wantQueue:    "batch",
			wantWalltime: 12 * time.Hour,
		},
		{
			name: "memory and output",
			input: `#!/bin/bash
#flux: --job-name=mem-job
#flux: --mem=64G
#flux: --output=/logs/output.txt
#flux: --error=/logs/error.txt
echo "memory job"`,
			wantName: "mem-job",
		},
		{
			name: "day-hour walltime",
			input: `#!/bin/bash
#flux: --job-name=long-job
#flux: --time=2-12:30:45
echo "long job"`,
			wantName:     "long-job",
			wantWalltime: 2*24*time.Hour + 12*time.Hour + 30*time.Minute + 45*time.Second,
		},
		{
			name: "short flag format",
			input: `#!/bin/bash
#flux: -J short-job
#flux: -n 16
#flux: -N 2
#flux: -t 00:30:00
echo "short flags"`,
			wantName:     "short-job",
			wantCpus:     16,
			wantNodes:    2,
			wantWalltime: 30 * time.Minute,
		},
		{
			name: "flux duration shorthand",
			input: `#!/bin/bash
#flux: --job-name=shorthand-job
#flux: --time=1h30m
echo "shorthand"`,
			wantName:     "shorthand-job",
			wantWalltime: time.Hour + 30*time.Minute,
		},
		{
			name: "working directory and bank",
			input: `#!/bin/bash
#flux: --job-name=bank-job
#flux: --bank=research-acct
#flux: --cwd=/scratch/user/workdir
#flux: --time=01:00:00
echo "bank job"`,
			wantName:     "bank-job",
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

			assert.Equal(t, "flux", spec.SourceScheduler)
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

func TestFluxDetection(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantConfMin float64
	}{
		{
			name: "clear flux script",
			input: `#!/bin/bash
#flux: --job-name=test
#flux: --nodes=4
#flux: --time=01:00:00
echo "test"`,
			wantConfMin: 0.5,
		},
		{
			name: "flux command only",
			input: `#!/bin/bash
flux submit --nodes=2 ./my_app
flux run ./check_results
echo "done"`,
			wantConfMin: 0.3,
		},
		{
			name: "no flux directives",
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

func TestFluxDetailedParser(t *testing.T) {
	input := `#!/bin/bash
#flux: --job-name=detailed-test
#flux: --ntasks=16
#flux: --gpus-per-task=2
#flux: --time=04:00:00
#flux: --queue=ml-queue
#flux: --exclusive
echo "detailed test"`

	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(input))
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Spec)

	assert.Equal(t, "flux", result.Spec.SourceScheduler)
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

func TestFluxCrossSchedulerDetection(t *testing.T) {
	input := `#!/bin/bash
#flux: --job-name=test
#SBATCH --nodes=2
#flux: --ntasks=8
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

func TestFluxErrorRecovery(t *testing.T) {
	input := `#!/bin/bash
#flux: --job-name=test
#flux: --ntasks=not_a_number
#flux: --time=01:00:00
echo "malformed"`

	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(input))
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Spec)

	// Should have error for invalid task count
	assert.NotEmpty(t, result.Errors())

	// But job name should still be parsed
	assert.Equal(t, "test", result.Spec.JobName)
}

func TestFluxGenerator(t *testing.T) {
	// Parse a Flux script
	input := `#!/bin/bash
#flux: --job-name=roundtrip-test
#flux: --ntasks=8
#flux: --gpus-per-task=2
#flux: --queue=ml-queue
#flux: --time=02:00:00
echo "test job"`

	p := NewParser()
	spec, err := p.Parse(strings.NewReader(input))
	require.NoError(t, err)

	// Generate back to Flux
	g := NewGenerator()
	script, err := g.Generate(spec)
	require.NoError(t, err)

	// Verify key directives are present
	assert.Contains(t, script, "#flux: --job-name=roundtrip-test")
	assert.Contains(t, script, "#flux: --ntasks=8")
	assert.Contains(t, script, "#flux: --gpus-per-task=2")
	assert.Contains(t, script, "#flux: --queue=ml-queue")
	assert.Contains(t, script, "echo \"test job\"")
}

func TestFluxDurationParsing(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected time.Duration
		ok       bool
	}{
		{"seconds integer", "3600", 3600 * time.Second, true},
		{"hours shorthand", "2h", 2 * time.Hour, true},
		{"minutes shorthand", "30m", 30 * time.Minute, true},
		{"seconds shorthand", "90s", 90 * time.Second, true},
		{"days shorthand", "1d", 24 * time.Hour, true},
		{"compound 1h30m", "1h30m", time.Hour + 30*time.Minute, true},
		{"compound 1d2h", "1d2h", 26 * time.Hour, true},
		{"HH:MM:SS", "01:30:00", time.Hour + 30*time.Minute, true},
		{"HH:MM", "02:00", 2 * time.Hour, true},
		{"D-HH:MM:SS", "1-12:00:00", 36 * time.Hour, true},
		{"empty string", "", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dur, ok := parseTimeLimitDetailed(tt.input)
			assert.Equal(t, tt.ok, ok)
			if ok {
				assert.Equal(t, tt.expected, dur)
			}
		})
	}
}

func TestFluxOutputAndErrorFiles(t *testing.T) {
	input := `#!/bin/bash
#flux: --job-name=io-test
#flux: --output=/logs/output.log
#flux: --error=/logs/error.log
echo "io test"`

	p := NewParser()
	spec, err := p.Parse(strings.NewReader(input))
	require.NoError(t, err)
	require.NotNil(t, spec)

	assert.Equal(t, "/logs/output.log", spec.OutputFile)
	assert.Equal(t, "/logs/error.log", spec.ErrorFile)
}

func TestFluxBankAccount(t *testing.T) {
	input := `#!/bin/bash
#flux: --job-name=bank-test
#flux: --bank=my-project
echo "bank test"`

	p := NewParser()
	spec, err := p.Parse(strings.NewReader(input))
	require.NoError(t, err)
	require.NotNil(t, spec)

	assert.Equal(t, "my-project", spec.Account)
}

func TestFluxStrictMode(t *testing.T) {
	input := `#!/bin/bash
#flux: --job-name=test
#flux: --unknown-flag=value
#flux: --time=01:00:00
echo "strict test"`

	p := NewParser(WithStrict())
	result, err := p.ParseDetailed(strings.NewReader(input))
	require.NoError(t, err)
	require.NotNil(t, result)

	// Should have error for unknown directive in strict mode
	assert.NotEmpty(t, result.Errors())
}
