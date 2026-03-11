package slurm

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGresGPUTypeExtraction(t *testing.T) {
	tests := []struct {
		name         string
		script       string
		wantGpuCount int
		wantGpuType  string
	}{
		{
			name:         "gpu count only",
			script:       "#!/bin/bash\n#SBATCH --gres=gpu:2\n\necho hello",
			wantGpuCount: 2,
			wantGpuType:  "",
		},
		{
			name:         "gpu type a100 with count",
			script:       "#!/bin/bash\n#SBATCH --gres=gpu:a100:2\n\necho hello",
			wantGpuCount: 2,
			wantGpuType:  "a100",
		},
		{
			name:         "gpu type nvidia_a100 vendor prefix",
			script:       "#!/bin/bash\n#SBATCH --gres=gpu:nvidia_a100:4\n\necho hello",
			wantGpuCount: 4,
			wantGpuType:  "nvidia_a100",
		},
		{
			name:         "gpu type v100-32g with variant suffix",
			script:       "#!/bin/bash\n#SBATCH --gres=gpu:v100-32g:1\n\necho hello",
			wantGpuCount: 1,
			wantGpuType:  "v100-32g",
		},
		{
			name:         "gpu type h100 with 8 count",
			script:       "#!/bin/bash\n#SBATCH --gres=gpu:h100:8\n\necho hello",
			wantGpuCount: 8,
			wantGpuType:  "h100",
		},
		{
			name:         "gpu type t4 single",
			script:       "#!/bin/bash\n#SBATCH --gres=gpu:t4:1\n\necho hello",
			wantGpuCount: 1,
			wantGpuType:  "t4",
		},
		{
			name:         "gpu type a100-80gb",
			script:       "#!/bin/bash\n#SBATCH --gres=gpu:a100-80gb:2\n\necho hello",
			wantGpuCount: 2,
			wantGpuType:  "a100-80gb",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewParser()
			spec, err := p.Parse(strings.NewReader(tt.script))
			require.NoError(t, err)
			assert.Equal(t, tt.wantGpuCount, spec.Resources.GpuCount, "GpuCount mismatch")
			assert.Equal(t, tt.wantGpuType, spec.Resources.GpuType, "GpuType mismatch")
		})
	}
}
