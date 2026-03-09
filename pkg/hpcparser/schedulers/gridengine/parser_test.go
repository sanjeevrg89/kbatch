package gridengine

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGridEngineDirectiveParsing(t *testing.T) {
	tests := []struct {
		name   string
		script string
		check  func(t *testing.T, p *gridengineParser)
	}{
		{
			name:   "job name",
			script: "#!/bin/bash\n#$ -N myjob\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -N myjob\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "myjob", spec.JobName)
			},
		},
		{
			name:   "queue",
			script: "#!/bin/bash\n#$ -q all.q\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -q all.q\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "all.q", spec.Queue)
			},
		},
		{
			name:   "parallel environment smp",
			script: "#!/bin/bash\n#$ -pe smp 8\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -pe smp 8\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 1, spec.Resources.NodeCount)
				assert.Equal(t, 8, spec.Resources.CpuCount)
			},
		},
		{
			name:   "parallel environment mpi",
			script: "#!/bin/bash\n#$ -pe mpi 16\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -pe mpi 16\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 16, spec.Resources.NodeCount)
				assert.Equal(t, 1, spec.Resources.CpuCount)
			},
		},
		{
			name:   "hard runtime limit",
			script: "#!/bin/bash\n#$ -l h_rt=12:00:00\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -l h_rt=12:00:00\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 12*time.Hour, spec.Resources.Walltime)
			},
		},
		{
			name:   "memory h_vmem",
			script: "#!/bin/bash\n#$ -l h_vmem=4G\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -l h_vmem=4G\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "4G", spec.Resources.Memory)
			},
		},
		{
			name:   "output file",
			script: "#!/bin/bash\n#$ -o output.log\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -o output.log\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "output.log", spec.OutputFile)
			},
		},
		{
			name:   "error file",
			script: "#!/bin/bash\n#$ -e error.log\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -e error.log\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "error.log", spec.ErrorFile)
			},
		},
		{
			name:   "current working directory",
			script: "#!/bin/bash\n#$ -cwd\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -cwd\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, true, spec.Extensions["cwd"])
			},
		},
		{
			name:   "GPU request",
			script: "#!/bin/bash\n#$ -l gpu=2\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -l gpu=2\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 2, spec.Resources.GpuCount)
			},
		},
		{
			name:   "mail user and type",
			script: "#!/bin/bash\n#$ -M user@example.com\n#$ -m bea\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -M user@example.com\n#$ -m bea\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "user@example.com", spec.MailUser)
				assert.Equal(t, "BEGIN,END,FAIL", spec.MailType)
			},
		},
		{
			name:   "array job",
			script: "#!/bin/bash\n#$ -t 1-100\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -t 1-100\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "1-100", spec.ArrayIndex)
			},
		},
		{
			name:   "project account",
			script: "#!/bin/bash\n#$ -P myproject\n\necho hello",
			check: func(t *testing.T, p *gridengineParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#$ -P myproject\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "myproject", spec.Account)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewParser()
			tt.check(t, p)
		})
	}
}

func TestGridEngineCombinedScript(t *testing.T) {
	script := `#!/bin/bash
#$ -N cfd_simulation
#$ -q gpu.q
#$ -pe smp 16
#$ -l h_rt=48:00:00
#$ -l h_vmem=8G
#$ -l gpu=4
#$ -o /results/cfd_output.log
#$ -e /results/cfd_error.log
#$ -cwd
#$ -P engineering
#$ -M engineer@company.com
#$ -m bea

module load openfoam
simpleFoam -case /scratch/case1
`

	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	require.NoError(t, err)

	assert.Equal(t, "gridengine", spec.SourceScheduler)
	assert.Equal(t, "cfd_simulation", spec.JobName)
	assert.Equal(t, "gpu.q", spec.Queue)
	assert.Equal(t, 1, spec.Resources.NodeCount)
	assert.Equal(t, 16, spec.Resources.CpuCount)
	assert.Equal(t, 48*time.Hour, spec.Resources.Walltime)
	assert.Equal(t, "8G", spec.Resources.Memory)
	assert.Equal(t, 4, spec.Resources.GpuCount)
	assert.Equal(t, "/results/cfd_output.log", spec.OutputFile)
	assert.Equal(t, "/results/cfd_error.log", spec.ErrorFile)
	assert.Equal(t, true, spec.Extensions["cwd"])
	assert.Equal(t, "engineering", spec.Account)
	assert.Equal(t, "engineer@company.com", spec.MailUser)
	assert.Equal(t, "BEGIN,END,FAIL", spec.MailType)
}
