// Package parser_test provides comprehensive table-driven unit tests for the hpcparser package.
// These tests cover all 6 supported HPC schedulers: Slurm, PBS, LSF, Grid Engine, HTCondor, and LoadLeveler.
package parser_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/gridengine"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/htcondor"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/loadleveler"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/lsf"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/pbs"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/slurm"
)

// ============================================================================
// Slurm Parser Tests
// ============================================================================

func TestParseSlurmBasic(t *testing.T) {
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
#SBATCH --job-name=test-job
#SBATCH --nodes=2
#SBATCH --cpus-per-task=4
#SBATCH --time=01:00:00
echo "run my job"`,
			wantName:     "test-job",
			wantNodes:    2,
			wantCpus:     4,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "array job",
			input: `#!/bin/bash
#SBATCH --job-name=array-job
#SBATCH --array=1-100
echo "array task"`,
			wantName: "array-job",
			wantErr:  false,
		},
		{
			name: "gpu job with gres",
			input: `#!/bin/bash
#SBATCH --job-name=gpu-job
#SBATCH --gres=gpu:4
#SBATCH --time=02:00:00
echo "gpu task"`,
			wantName:     "gpu-job",
			wantGpus:     4,
			wantWalltime: 2 * time.Hour,
			wantErr:      false,
		},
		{
			name: "partition and account",
			input: `#!/bin/bash
#SBATCH --job-name=partitioned-job
#SBATCH --partition=gpu
#SBATCH --account=research
#SBATCH --time=30:00
echo "partitioned task"`,
			wantName:     "partitioned-job",
			wantQueue:    "gpu",
			wantWalltime: 30 * time.Minute,
			wantErr:      false,
		},
		{
			name: "short flag format",
			input: `#!/bin/bash
#SBATCH -J short-job
#SBATCH -N 4
#SBATCH -p debug
#SBATCH -t 15:00
echo "short flags"`,
			wantName:     "short-job",
			wantNodes:    4,
			wantQueue:    "debug",
			wantWalltime: 15 * time.Minute,
			wantErr:      false,
		},
		{
			name: "memory specification",
			input: `#!/bin/bash
#SBATCH --job-name=memory-job
#SBATCH --mem=16G
#SBATCH --time=01:00:00
echo "memory job"`,
			wantName:     "memory-job",
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "output and error files",
			input: `#!/bin/bash
#SBATCH --job-name=io-job
#SBATCH --output=/path/to/output.%j.out
#SBATCH --error=/path/to/error.%j.err
#SBATCH --time=01:00:00
echo "io job"`,
			wantName:     "io-job",
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "exclusive and requeue flags",
			input: `#!/bin/bash
#SBATCH --job-name=exclusive-job
#SBATCH --exclusive
#SBATCH --requeue
#SBATCH --time=01:00:00
echo "exclusive job"`,
			wantName:     "exclusive-job",
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "dependency specification",
			input: `#!/bin/bash
#SBATCH --job-name=dependent-job
#SBATCH --dependency=afterok:12345:67890
#SBATCH --time=01:00:00
echo "dependent job"`,
			wantName:     "dependent-job",
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "constraint specification",
			input: `#!/bin/bash
#SBATCH --job-name=constrained-job
#SBATCH --constraint=has_gpu
#SBATCH --time=01:00:00
echo "constrained job"`,
			wantName:     "constrained-job",
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "day-hour time format",
			input: `#!/bin/bash
#SBATCH --job-name=long-job
#SBATCH --time=2-12:30:45
echo "long job"`,
			wantName:     "long-job",
			wantWalltime: 2*24*time.Hour + 12*time.Hour + 30*time.Minute + 45*time.Second,
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := slurm.NewParser()
			spec, err := p.Parse(strings.NewReader(tt.input))

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, spec)

			assert.Equal(t, "slurm", spec.SourceScheduler)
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

func TestSlurmDetection(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantConfMin float64
		wantSched   string
	}{
		{
			name: "clear slurm script",
			input: `#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=2
#SBATCH --time=01:00:00
echo "test"`,
			wantConfMin: 0.5,
			wantSched:   "slurm",
		},
		{
			name: "multiple sbatch directives",
			input: `#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=2
#SBATCH --ntasks-per-node=4
#SBATCH --mem=16G
#SBATCH --time=01:00:00
#SBATCH --output=out.txt
#SBATCH --error=err.txt
echo "test"`,
			wantConfMin: 0.5,
			wantSched:   "slurm",
		},
		{
			name: "no sbatch directives",
			input: `#!/bin/bash
echo "Hello, World!"`,
			wantConfMin: 0.0,
			wantSched:   "slurm",
		},
	}

	p := slurm.NewParser()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sched, conf, _, err := p.Detect(strings.NewReader(tt.input))
			require.NoError(t, err)
			assert.Equal(t, tt.wantSched, sched)
			assert.GreaterOrEqual(t, conf, tt.wantConfMin)
		})
	}
}

// ============================================================================
// PBS Parser Tests
// ============================================================================

func TestParsePBSBasic(t *testing.T) {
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
			name: "basic job with nodes syntax",
			input: `#!/bin/bash
#PBS -N test-job
#PBS -l nodes=4:ppn=16
#PBS -l walltime=01:00:00
echo "run my job"`,
			wantName:     "test-job",
			wantNodes:    4,
			wantCpus:     16,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "select syntax",
			input: `#!/bin/bash
#PBS -N select-job
#PBS -l select=1:ncpus=32:mem=128gb:ngpus=2
#PBS -l walltime=02:00:00
echo "select job"`,
			wantName:     "select-job",
			wantNodes:    1,
			wantCpus:     32,
			wantGpus:     2,
			wantWalltime: 2 * time.Hour,
			wantErr:      false,
		},
		{
			name: "queue and account",
			input: `#!/bin/bash
#PBS -N queue-job
#PBS -q gpu
#PBS -A research
#PBS -l nodes=1:ppn=8
#PBS -l walltime=30:00
echo "queue job"`,
			wantName:     "queue-job",
			wantQueue:    "gpu",
			wantNodes:    1,
			wantCpus:     8,
			wantWalltime: 30 * time.Minute,
			wantErr:      false,
		},
		{
			name: "array job",
			input: `#!/bin/bash
#PBS -N array-job
#PBS -J 1-100
#PBS -l nodes=1:ppn=1
#PBS -l walltime=10:00
echo "array task"`,
			wantName:     "array-job",
			wantNodes:    1,
			wantCpus:     1,
			wantWalltime: 10 * time.Minute,
			wantErr:      false,
		},
		{
			name: "output and error files",
			input: `#!/bin/bash
#PBS -N io-job
#PBS -o /path/to/output.txt
#PBS -e /path/to/error.txt
#PBS -l nodes=1:ppn=1
#PBS -l walltime=01:00:00
echo "io job"`,
			wantName:     "io-job",
			wantNodes:    1,
			wantCpus:     1,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "dependency specification",
			input: `#!/bin/bash
#PBS -N dependent-job
#PBS -l nodes=1:ppn=1
#PBS -l walltime=01:00:00
#PBS -W depend=afterok:123456:789012
echo "dependent job"`,
			wantName:     "dependent-job",
			wantNodes:    1,
			wantCpus:     1,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "day-hour walltime format",
			input: `#!/bin/bash
#PBS -N long-job
#PBS -l nodes=1:ppn=1
#PBS -l walltime=2:12:30:45
echo "long job"`,
			wantName:     "long-job",
			wantNodes:    1,
			wantCpus:     1,
			wantWalltime: 2*24*time.Hour + 12*time.Hour + 30*time.Minute + 45*time.Second,
			wantErr:      false,
		},
		{
			name: "email notification",
			input: `#!/bin/bash
#PBS -N notify-job
#PBS -M user@example.com
#PBS -m abe
#PBS -l nodes=1:ppn=1
#PBS -l walltime=01:00:00
echo "notify job"`,
			wantName:     "notify-job",
			wantNodes:    1,
			wantCpus:     1,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := pbs.NewParser()
			spec, err := p.Parse(strings.NewReader(tt.input))

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, spec)

			assert.Equal(t, "pbs", spec.SourceScheduler)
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

func TestPBSDetection(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantConfMin float64
		wantSched   string
	}{
		{
			name: "clear pbs script",
			input: `#!/bin/bash
#PBS -N test
#PBS -l nodes=2
#PBS -l walltime=01:00:00
echo "test"`,
			wantConfMin: 0.5,
			wantSched:   "pbs",
		},
		{
			name: "no pbs directives",
			input: `#!/bin/bash
echo "Hello, World!"`,
			wantConfMin: 0.0,
			wantSched:   "pbs",
		},
	}

	p := pbs.NewParser()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sched, conf, _, err := p.Detect(strings.NewReader(tt.input))
			require.NoError(t, err)
			assert.Equal(t, tt.wantSched, sched)
			assert.GreaterOrEqual(t, conf, tt.wantConfMin)
		})
	}
}

// ============================================================================
// LSF Parser Tests
// ============================================================================

func TestParseLSFBasic(t *testing.T) {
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
#BSUB -J test-job
#BSUB -n 16
#BSUB -W 1:00
echo "run my job"`,
			wantName:     "test-job",
			wantCpus:     16,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "span directive for nodes",
			input: `#!/bin/bash
#BSUB -J span-job
#BSUB -n 32
#BSUB -R "span[ptile=8]"
#BSUB -W 2:00
echo "span job"`,
			wantName:     "span-job",
			wantNodes:    4,
			wantCpus:     8,
			wantWalltime: 2 * time.Hour,
			wantErr:      false,
		},
		{
			name: "gpu job",
			input: `#!/bin/bash
#BSUB -J gpu-job
#BSUB -n 8
#BSUB -gpu "num=4:mode=exclusive_process"
#BSUB -W 4:00
echo "gpu job"`,
			wantName:     "gpu-job",
			wantCpus:     8,
			wantGpus:     4,
			wantWalltime: 4 * time.Hour,
			wantErr:      false,
		},
		{
			name: "queue and project",
			input: `#!/bin/bash
#BSUB -J queue-job
#BSUB -q gpu
#BSUB -P research
#BSUB -n 8
#BSUB -W 1:00
echo "queue job"`,
			wantName:     "queue-job",
			wantQueue:    "gpu",
			wantCpus:     8,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "memory specification",
			input: `#!/bin/bash
#BSUB -J memory-job
#BSUB -n 8
#BSUB -M 16384
#BSUB -W 1:00
echo "memory job"`,
			wantName:     "memory-job",
			wantCpus:     8,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "output and error files",
			input: `#!/bin/bash
#BSUB -J io-job
#BSUB -o /path/to/output.%J.out
#BSUB -e /path/to/error.%J.err
#BSUB -n 8
#BSUB -W 1:00
echo "io job"`,
			wantName:     "io-job",
			wantCpus:     8,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "exclusive flag",
			input: `#!/bin/bash
#BSUB -J exclusive-job
#BSUB -n 8
#BSUB -x
#BSUB -W 1:00
echo "exclusive job"`,
			wantName:     "exclusive-job",
			wantCpus:     8,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "dependency specification",
			input: `#!/bin/bash
#BSUB -J dependent-job
#BSUB -n 8
#BSUB -w 'done(12345) && done(67890)'
#BSUB -W 1:00
echo "dependent job"`,
			wantName:     "dependent-job",
			wantCpus:     8,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := lsf.NewParser()
			spec, err := p.Parse(strings.NewReader(tt.input))

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, spec)

			assert.Equal(t, "lsf", spec.SourceScheduler)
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

func TestLSFDetection(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantConfMin float64
		wantSched   string
	}{
		{
			name: "clear lsf script",
			input: `#!/bin/bash
#BSUB -J test
#BSUB -n 8
#BSUB -W 1:00
echo "test"`,
			wantConfMin: 0.5,
			wantSched:   "lsf",
		},
		{
			name: "no bsub directives",
			input: `#!/bin/bash
echo "Hello, World!"`,
			wantConfMin: 0.0,
			wantSched:   "lsf",
		},
	}

	p := lsf.NewParser()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sched, conf, _, err := p.Detect(strings.NewReader(tt.input))
			require.NoError(t, err)
			assert.Equal(t, tt.wantSched, sched)
			assert.GreaterOrEqual(t, conf, tt.wantConfMin)
		})
	}
}

// ============================================================================
// Grid Engine Parser Tests
// ============================================================================

func TestParseGridEngineBasic(t *testing.T) {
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
			name: "basic job with smp pe",
			input: `#!/bin/bash
#$ -N test-job
#$ -pe smp 16
#$ -l h_rt=01:00:00
echo "run my job"`,
			wantName:     "test-job",
			wantNodes:    1,
			wantCpus:     16,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "mpi parallel job",
			input: `#!/bin/bash
#$ -N mpi-job
#$ -pe mpi 32
#$ -l h_rt=02:00:00
echo "mpi job"`,
			wantName:     "mpi-job",
			wantNodes:    32,
			wantCpus:     1,
			wantWalltime: 2 * time.Hour,
			wantErr:      false,
		},
		{
			name: "queue specification",
			input: `#!/bin/bash
#$ -N queue-job
#$ -q gpu.q
#$ -pe smp 8
#$ -l h_rt=01:00:00
echo "queue job"`,
			wantName:     "queue-job",
			wantQueue:    "gpu.q",
			wantNodes:    1,
			wantCpus:     8,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "gpu request",
			input: `#!/bin/bash
#$ -N gpu-job
#$ -pe smp 8
#$ -l gpu=4
#$ -l h_rt=04:00:00
echo "gpu job"`,
			wantName:     "gpu-job",
			wantNodes:    1,
			wantCpus:     8,
			wantGpus:     4,
			wantWalltime: 4 * time.Hour,
			wantErr:      false,
		},
		{
			name: "output and error files",
			input: `#!/bin/bash
#$ -N io-job
#$ -o /path/to/output.txt
#$ -e /path/to/error.txt
#$ -pe smp 1
#$ -l h_rt=01:00:00
echo "io job"`,
			wantName:     "io-job",
			wantNodes:    1,
			wantCpus:     1,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "merge stderr to stdout",
			input: `#!/bin/bash
#$ -N merge-job
#$ -o /path/to/output.txt
#$ -j y
#$ -pe smp 1
#$ -l h_rt=01:00:00
echo "merge job"`,
			wantName:     "merge-job",
			wantNodes:    1,
			wantCpus:     1,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "array job",
			input: `#!/bin/bash
#$ -N array-job
#$ -t 1-100
#$ -pe smp 1
#$ -l h_rt=00:10:00
echo "array task"`,
			wantName:     "array-job",
			wantNodes:    1,
			wantCpus:     1,
			wantWalltime: 10 * time.Minute,
			wantErr:      false,
		},
		{
			name: "email notification",
			input: `#!/bin/bash
#$ -N notify-job
#$ -M user@example.com
#$ -m bea
#$ -pe smp 1
#$ -l h_rt=01:00:00
echo "notify job"`,
			wantName:     "notify-job",
			wantNodes:    1,
			wantCpus:     1,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "project and account",
			input: `#!/bin/bash
#$ -N project-job
#$ -P research
#$ -pe smp 8
#$ -l h_rt=01:00:00
echo "project job"`,
			wantName:     "project-job",
			wantNodes:    1,
			wantCpus:     8,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := gridengine.NewParser()
			spec, err := p.Parse(strings.NewReader(tt.input))

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, spec)

			assert.Equal(t, "gridengine", spec.SourceScheduler)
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

func TestGridEngineDetection(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantConfMin float64
		wantSched   string
	}{
		{
			name: "clear sge script",
			input: `#!/bin/bash
#$ -N test
#$ -pe smp 8
#$ -l h_rt=01:00:00
echo "test"`,
			wantConfMin: 0.5,
			wantSched:   "gridengine",
		},
		{
			name: "no sge directives",
			input: `#!/bin/bash
echo "Hello, World!"`,
			wantConfMin: 0.0,
			wantSched:   "gridengine",
		},
		{
			name: "shell comment starting with hash-dollar",
			input: `#!/bin/bash
# $variable is a shell variable
echo "test"`,
			wantConfMin: 0.0,
			wantSched:   "gridengine",
		},
	}

	p := gridengine.NewParser()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sched, conf, _, err := p.Detect(strings.NewReader(tt.input))
			require.NoError(t, err)
			assert.Equal(t, tt.wantSched, sched)
			assert.GreaterOrEqual(t, conf, tt.wantConfMin)
		})
	}
}

// ============================================================================
// HTCondor Parser Tests
// ============================================================================

func TestParseHTCondorBasic(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantCpus   int
		wantMemory string
		wantOutput string
		wantError  string
		wantErr    bool
	}{
		{
			name: "basic submit file",
			input: `universe = vanilla
executable = /usr/bin/python
arguments = myscript.py
output = output.txt
error = error.txt
log = job.log
request_cpus = 4
request_memory = 8GB
queue`,
			wantCpus:   4,
			wantMemory: "8GB",
			wantOutput: "output.txt",
			wantError:  "error.txt",
			wantErr:    false,
		},
		{
			name: "queue N variant",
			input: `executable = test
queue 10`,
			wantErr: false,
		},
		{
			name: "queue with list",
			input: `executable = process
queue input in (a.txt b.txt c.txt)`,
			wantErr: false,
		},
		{
			name: "requirements expression",
			input: `executable = test
requirements = (Memory > 4000) && (Cpus >= 2)
queue`,
			wantErr: false,
		},
		{
			name: "universe variants",
			input: `universe = docker
executable = test
docker_image = ubuntu:latest
queue`,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := htcondor.NewParser()
			spec, err := p.Parse(strings.NewReader(tt.input))

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, spec)

			assert.Equal(t, "htcondor", spec.SourceScheduler)
			assert.Empty(t, spec.ScriptBody, "HTCondor submit files should have empty ScriptBody")

			if tt.wantCpus > 0 {
				assert.Equal(t, tt.wantCpus, spec.Resources.CpuCount)
			}
			if tt.wantMemory != "" {
				assert.Equal(t, tt.wantMemory, spec.Resources.Memory)
			}
			if tt.wantOutput != "" {
				assert.Equal(t, tt.wantOutput, spec.OutputFile)
			}
			if tt.wantError != "" {
				assert.Equal(t, tt.wantError, spec.ErrorFile)
			}
		})
	}
}

func TestHTCondorDAGManParsing(t *testing.T) {
	input := `# DAGMan workflow file
JOB preprocess preprocess.sub
JOB compute compute.sub
JOB postprocess postprocess.sub
PARENT preprocess CHILD compute
PARENT compute CHILD postprocess
RETRY compute 3`

	p := htcondor.NewParser()
	spec, err := p.Parse(strings.NewReader(input))

	require.NoError(t, err)
	require.NotNil(t, spec)

	assert.Equal(t, "htcondor-dagman", spec.SourceScheduler)
	assert.Empty(t, spec.ScriptBody)

	// Verify dagman flag
	dagman, ok := spec.Extensions["dagman"].(bool)
	assert.True(t, ok)
	assert.True(t, dagman)
}

func TestHTCondorDetection(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantConfMin float64
		wantSched   string
	}{
		{
			name: "submit file with universe and queue",
			input: `universe = vanilla
executable = test
queue`,
			wantConfMin: 0.7,
			wantSched:   "htcondor",
		},
		{
			name: "dagman file",
			input: `JOB job1 job1.sub
PARENT job1 CHILD job2`,
			wantConfMin: 0.9,
			wantSched:   "htcondor",
		},
		{
			name: "shell script with shebang",
			input: `#!/bin/bash
echo "Hello"`,
			wantConfMin: 0.0,
			wantSched:   "htcondor",
		},
	}

	p := htcondor.NewParser()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sched, conf, _, err := p.Detect(strings.NewReader(tt.input))
			require.NoError(t, err)
			assert.Equal(t, tt.wantSched, sched)
			assert.GreaterOrEqual(t, conf, tt.wantConfMin)
		})
	}
}

// ============================================================================
// LoadLeveler Parser Tests
// ============================================================================

func TestParseLoadLevelerBasic(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantName     string
		wantNodes    int
		wantCpus     int
		wantWalltime time.Duration
		wantQueue    string
		wantErr      bool
	}{
		{
			name: "basic job",
			input: `#!/bin/bash
# @ job_name = test-job
# @ node = 4
# @ total_tasks = 16
# @ wall_clock_limit = 01:00:00
# @ queue
echo "run my job"`,
			wantName:     "test-job",
			wantNodes:    4,
			wantCpus:     16,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "compact directive format",
			input: `#!/bin/bash
#@ job_name = compact-job
#@ total_tasks = 32
#@ wall_clock_limit = 02:00:00
#@ class = normal
#@ queue
echo "compact job"`,
			wantName:     "compact-job",
			wantCpus:     32,
			wantWalltime: 2 * time.Hour,
			wantQueue:    "normal",
			wantErr:      false,
		},
		{
			name: "output and error files",
			input: `#!/bin/bash
#@ job_name = io-job
#@ output = /path/to/output.txt
#@ error = /path/to/error.txt
#@ total_tasks = 8
#@ wall_clock_limit = 01:00:00
#@ queue
echo "io job"`,
			wantName:     "io-job",
			wantCpus:     8,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
		{
			name: "account specification",
			input: `#!/bin/bash
#@ job_name = account-job
#@ account_no = research-project
#@ total_tasks = 8
#@ wall_clock_limit = 01:00:00
#@ class = gpu
#@ queue
echo "account job"`,
			wantName:     "account-job",
			wantCpus:     8,
			wantWalltime: time.Hour,
			wantQueue:    "gpu",
			wantErr:      false,
		},
		{
			name: "job type parallel",
			input: `#!/bin/bash
#@ job_name = parallel-job
#@ job_type = parallel
#@ total_tasks = 64
#@ tasks_per_node = 16
#@ wall_clock_limit = 04:00:00
#@ queue
echo "parallel job"`,
			wantName:     "parallel-job",
			wantCpus:     64,
			wantWalltime: 4 * time.Hour,
			wantErr:      false,
		},
		{
			name: "email notification",
			input: `#!/bin/bash
#@ job_name = notify-job
#@ notification = complete
#@ notify_user = user@example.com
#@ total_tasks = 8
#@ wall_clock_limit = 01:00:00
#@ queue
echo "notify job"`,
			wantName:     "notify-job",
			wantCpus:     8,
			wantWalltime: time.Hour,
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := loadleveler.NewParser()
			spec, err := p.Parse(strings.NewReader(tt.input))

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, spec)

			assert.Equal(t, "loadleveler", spec.SourceScheduler)
			assert.Equal(t, tt.wantName, spec.JobName)

			if tt.wantNodes > 0 {
				assert.Equal(t, tt.wantNodes, spec.Resources.NodeCount)
			}
			if tt.wantCpus > 0 {
				assert.Equal(t, tt.wantCpus, spec.Resources.CpuCount)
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

func TestLoadLevelerDetection(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantConfMin float64
		wantSched   string
	}{
		{
			name: "clear loadleveler script",
			input: `#@ job_type = parallel
#@ class = normal
#@ wall_clock_limit = 01:00:00
#@ total_tasks = 4
#@ queue`,
			wantConfMin: 0.5,
			wantSched:   "loadleveler",
		},
		{
			name: "space in directive format",
			input: `# @ job_type = serial
# @ class = test
# @ queue`,
			wantConfMin: 0.5,
			wantSched:   "loadleveler",
		},
		{
			name: "no loadleveler directives",
			input: `#!/bin/bash
echo "Hello, World!"`,
			wantConfMin: 0.0,
			wantSched:   "loadleveler",
		},
	}

	p := loadleveler.NewParser()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sched, conf, _, err := p.Detect(strings.NewReader(tt.input))
			require.NoError(t, err)
			assert.Equal(t, tt.wantSched, sched)
			assert.GreaterOrEqual(t, conf, tt.wantConfMin)
		})
	}
}

// ============================================================================
// Registry Tests
// ============================================================================

func TestRegistryNewDefaultRegistry(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()
	require.NotNil(t, registry)

	// Verify all 7 parsers are registered
	names := registry.List()
	assert.Len(t, names, 8)

	// Verify each parser can be retrieved
	expectedSchedulers := []string{"slurm", "pbs", "lsf", "gridengine", "htcondor", "loadleveler", "symphony", "flux"}
	for _, name := range expectedSchedulers {
		p, exists := registry.Get(name)
		assert.True(t, exists, "Parser %s should exist", name)
		assert.NotNil(t, p, "Parser %s should not be nil", name)
	}
}

func TestRegistryParseWithDetection(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()

	tests := []struct {
		name          string
		input         string
		wantScheduler string
		wantConfMin   float64
	}{
		{
			name: "slurm script",
			input: `#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=2
#SBATCH --time=01:00:00
echo "test"`,
			wantScheduler: "slurm",
			wantConfMin:   0.3,
		},
		{
			name: "pbs script",
			input: `#!/bin/bash
#PBS -N test
#PBS -l nodes=2:ppn=4
#PBS -l walltime=01:00:00
echo "test"`,
			wantScheduler: "pbs",
			wantConfMin:   0.3,
		},
		{
			name: "lsf script",
			input: `#!/bin/bash
#BSUB -J test
#BSUB -n 8
#BSUB -W 1:00
echo "test"`,
			wantScheduler: "lsf",
			wantConfMin:   0.3,
		},
		{
			name: "grid engine script",
			input: `#!/bin/bash
#$ -N test
#$ -pe smp 8
#$ -l h_rt=01:00:00
echo "test"`,
			wantScheduler: "gridengine",
			wantConfMin:   0.3,
		},
		{
			name: "htcondor submit file",
			input: `universe = vanilla
executable = test
queue`,
			wantScheduler: "htcondor",
			wantConfMin:   0.3,
		},
		{
			name: "loadleveler script",
			input: `#@ job_type = parallel
#@ total_tasks = 8
#@ wall_clock_limit = 01:00:00
#@ queue`,
			wantScheduler: "loadleveler",
			wantConfMin:   0.3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec, err := registry.ParseWithDetection(strings.NewReader(tt.input))
			require.NoError(t, err)
			require.NotNil(t, spec)

			assert.Equal(t, tt.wantScheduler, spec.DetectedScheduler)
			assert.GreaterOrEqual(t, spec.ConfidenceScore, tt.wantConfMin)
			assert.NotEmpty(t, spec.DetectionReasons)
		})
	}
}

func TestDetectSchedulerFunction(t *testing.T) {
	registry := schedulers.NewDefaultRegistry()

	tests := []struct {
		name          string
		input         string
		wantScheduler string
		wantConfMin   float64
	}{
		{
			name: "slurm with multiple directives",
			input: `#!/bin/bash
#SBATCH --job-name=multi
#SBATCH --nodes=4
#SBATCH --ntasks-per-node=8
#SBATCH --mem=32G
#SBATCH --time=02:00:00
#SBATCH --partition=gpu
#SBATCH --output=out.txt
echo "multi"`,
			wantScheduler: "slurm",
			wantConfMin:   0.5,
		},
		{
			name: "ambiguous plain script",
			input: `#!/bin/bash
echo "Just a plain script"`,
			wantScheduler: "unknown",
			wantConfMin:   0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.DetectScheduler(tt.input, registry)
			require.NoError(t, result.Error)
			assert.Equal(t, tt.wantScheduler, result.Scheduler)
			assert.GreaterOrEqual(t, result.Confidence, tt.wantConfMin)
		})
	}
}

// ============================================================================
// Edge Cases and Error Handling Tests
// ============================================================================

func TestEmptyInput(t *testing.T) {
	parsers := []struct {
		name   string
		parser parser.Parser
	}{
		{"slurm", slurm.NewParser()},
		{"pbs", pbs.NewParser()},
		{"lsf", lsf.NewParser()},
		{"gridengine", gridengine.NewParser()},
		{"htcondor", htcondor.NewParser()},
		{"loadleveler", loadleveler.NewParser()},
	}

	for _, tc := range parsers {
		t.Run(tc.name, func(t *testing.T) {
			spec, err := tc.parser.Parse(strings.NewReader(""))
			require.NoError(t, err)
			require.NotNil(t, spec)
			assert.NotEmpty(t, spec.SourceScheduler)
		})
	}
}

func TestUnknownDirectiveHandling(t *testing.T) {
	t.Run("permissive mode ignores unknown directives", func(t *testing.T) {
		p := slurm.NewParser() // default is permissive
		input := `#!/bin/bash
#SBATCH --job-name=test
#SBATCH --unknown-directive=value
#SBATCH --time=01:00:00
echo "test"`
		spec, err := p.Parse(strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, "test", spec.JobName)
	})

	t.Run("strict mode errors on unknown directives", func(t *testing.T) {
		p := slurm.NewParser(slurm.WithStrict())
		input := `#!/bin/bash
#SBATCH --job-name=test
#SBATCH --unknown-directive=value
#SBATCH --time=01:00:00
#SBATCH --output=out.txt
echo "test"`
		_, err := p.Parse(strings.NewReader(input))
		assert.Error(t, err)
	})
}

func TestDefaultValues(t *testing.T) {
	t.Run("slurm defaults", func(t *testing.T) {
		p := slurm.NewParser()
		input := `#!/bin/bash
#SBATCH --job-name=test
#SBATCH --time=01:00:00
echo "test"`
		spec, err := p.Parse(strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, 1, spec.Resources.NodeCount)
		assert.Equal(t, 1, spec.Resources.CpuCount)
		assert.Equal(t, "default", spec.Queue)
	})

	t.Run("pbs defaults", func(t *testing.T) {
		p := pbs.NewParser()
		input := `#!/bin/bash
#PBS -N test
#PBS -l walltime=01:00:00
echo "test"`
		spec, err := p.Parse(strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, 1, spec.Resources.NodeCount)
		assert.Equal(t, 1, spec.Resources.CpuCount)
		assert.Equal(t, "default", spec.Queue)
	})

	t.Run("lsf defaults", func(t *testing.T) {
		p := lsf.NewParser()
		input := `#!/bin/bash
#BSUB -J test
#BSUB -W 1:00
echo "test"`
		spec, err := p.Parse(strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, 1, spec.Resources.NodeCount)
		assert.Equal(t, 1, spec.Resources.CpuCount)
		assert.Equal(t, "default", spec.Queue)
	})
}

func TestWorkloadDetection(t *testing.T) {
	tests := []struct {
		name              string
		input             string
		wantWorkloadType  string
	}{
		{
			name: "pytorch workload",
			input: `#!/bin/bash
#SBATCH --job-name=pytorch
#SBATCH --time=01:00:00
python -c "import torch; print(torch.__version__)"`,
			wantWorkloadType: "PyTorch",
		},
		{
			name: "tensorflow workload",
			input: `#!/bin/bash
#SBATCH --job-name=tensorflow
#SBATCH --time=01:00:00
python -c "import tensorflow as tf; print(tf.__version__)"`,
			wantWorkloadType: "TensorFlow",
		},
		{
			name: "mpi workload",
			input: `#!/bin/bash
#SBATCH --job-name=mpi
#SBATCH --time=01:00:00
mpirun -np 4 myprogram`,
			wantWorkloadType: "MPI",
		},
		{
			name: "generic batch workload",
			input: `#!/bin/bash
#SBATCH --job-name=generic
#SBATCH --time=01:00:00
./myprogram`,
			wantWorkloadType: "GenericBatch",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := slurm.NewParser()
			spec, err := p.Parse(strings.NewReader(tt.input))
			require.NoError(t, err)

			workloadType, ok := spec.Extensions["workloadType"].(string)
			require.True(t, ok)
			assert.Equal(t, tt.wantWorkloadType, workloadType)
		})
	}
}

func TestDirectiveTracking(t *testing.T) {
	p := slurm.NewParser()
	input := `#!/bin/bash
#SBATCH --job-name=test-job
#SBATCH --nodes=4
#SBATCH --time=01:00:00
echo "test"`

	spec, err := p.Parse(strings.NewReader(input))
	require.NoError(t, err)

	// Verify directives are tracked
	assert.Len(t, spec.Directives, 5) // 3 explicit + 2 defaults

	// Find the job-name directive
	var foundJobName bool
	for _, d := range spec.Directives {
		if d.Key == "job-name" {
			foundJobName = true
			assert.True(t, d.Explicit)
			assert.Equal(t, "test-job", d.Value)
			assert.Contains(t, d.Raw, "--job-name")
			break
		}
	}
	assert.True(t, foundJobName)
}

// ============================================================================
// Input Size Limit Tests
// ============================================================================

// TestOversizedInputRejected verifies that all 6 scheduler parsers reject input
// exceeding ir.MaxScriptSize, preventing denial-of-service via memory exhaustion.
func TestOversizedInputRejected(t *testing.T) {
	// Build an input that is exactly 1 byte over the limit.
	oversized := strings.Repeat("x", ir.MaxScriptSize+1)

	tests := []struct {
		name   string
		parser parser.Parser
	}{
		{"slurm", slurm.NewParser()},
		{"pbs", pbs.NewParser()},
		{"lsf", lsf.NewParser()},
		{"gridengine", gridengine.NewParser()},
		{"htcondor", htcondor.NewParser()},
		{"loadleveler", loadleveler.NewParser()},
	}

	for _, tt := range tests {
		t.Run(tt.name+"/Parse", func(t *testing.T) {
			_, err := tt.parser.Parse(strings.NewReader(oversized))
			require.Error(t, err)
			assert.ErrorIs(t, err, ir.ErrScriptTooLarge)
		})

		t.Run(tt.name+"/Detect", func(t *testing.T) {
			_, _, _, err := tt.parser.Detect(strings.NewReader(oversized))
			require.Error(t, err)
			assert.ErrorIs(t, err, ir.ErrScriptTooLarge)
		})

		t.Run(tt.name+"/Validate", func(t *testing.T) {
			_, err := tt.parser.Validate(strings.NewReader(oversized))
			require.Error(t, err)
			assert.ErrorIs(t, err, ir.ErrScriptTooLarge)
		})
	}
}

// TestAtLimitInputAccepted verifies that input exactly at MaxScriptSize is accepted.
func TestAtLimitInputAccepted(t *testing.T) {
	// Build valid Slurm input padded to exactly MaxScriptSize.
	header := "#!/bin/bash\n#SBATCH --job-name=limit-test\n"
	padding := strings.Repeat("#\n", (ir.MaxScriptSize-len(header))/2)
	atLimit := header + padding
	if len(atLimit) > ir.MaxScriptSize {
		atLimit = atLimit[:ir.MaxScriptSize]
	}

	p := slurm.NewParser()
	spec, err := p.Parse(strings.NewReader(atLimit))
	require.NoError(t, err)
	assert.Equal(t, "limit-test", spec.JobName)
}
