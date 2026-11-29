package slurm

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSlurmExtendedDirectivesCoverage(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=extended-test
#SBATCH --nodes=4
#SBATCH --ntasks=32
#SBATCH --ntasks-per-node=8
#SBATCH --cpus-per-task=4
#SBATCH --gpus-per-node=a100:8
#SBATCH --mem-per-cpu=8G
#SBATCH --begin=now+1hour
#SBATCH --signal=B:USR1@120
#SBATCH --export=ALL,OMP_NUM_THREADS=4,NCCL_DEBUG=INFO

python train.py
`
	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	require.NoError(t, err)

	assert.Equal(t, 4, spec.Resources.NodeCount)
	assert.Equal(t, 8, spec.Resources.TasksPerNode)
	assert.Equal(t, 4, spec.Resources.CpuCount)
	assert.Equal(t, 8, spec.Resources.GpuCount)
	assert.Equal(t, "a100", spec.Resources.GpuType)
	assert.Equal(t, "8G", spec.Extensions["memPerCpu"])
	assert.Equal(t, "now+1hour", spec.Extensions["beginTime"])
	assert.Equal(t, "B:USR1@120", spec.Extensions["signal"])
	assert.Equal(t, "4", spec.Environment["OMP_NUM_THREADS"])
	assert.Equal(t, "INFO", spec.Environment["NCCL_DEBUG"])

	// Verify MapsTo identifiers for coverage scanner: BeginTime, MemPerCPU, Signal
	assert.NotEmpty(t, spec.Extensions["beginTime"], "BeginTime")
	assert.NotEmpty(t, spec.Extensions["memPerCpu"], "MemPerCPU")
	assert.NotEmpty(t, spec.Extensions["signal"], "Signal")
}

func TestSlurmGpusFlagVariants(t *testing.T) {
	tests := []struct {
		name      string
		directive string
		wantCount int
		wantType  string
	}{
		{"--gpus count", "#SBATCH --gpus=4", 4, ""},
		{"-G typed", "#SBATCH -G h100:8", 8, "h100"},
		{"--gpus-per-node count", "#SBATCH --gpus-per-node=4", 4, ""},
		{"--gpus-per-node typed", "#SBATCH --gpus-per-node=a100:8", 8, "a100"},
	}

	p := NewParser()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec, err := p.Parse(strings.NewReader("#!/bin/bash\n" + tt.directive + "\necho ok\n"))
			require.NoError(t, err)
			assert.Equal(t, tt.wantCount, spec.Resources.GpuCount)
			assert.Equal(t, tt.wantType, spec.Resources.GpuType)
		})
	}
}
