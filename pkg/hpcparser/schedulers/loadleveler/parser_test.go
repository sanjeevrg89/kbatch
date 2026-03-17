package loadleveler

import (
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadLevelerDirectiveParsing(t *testing.T) {
	tests := []struct {
		name   string
		script string
		check  func(t *testing.T, p *loadlevelerParser)
	}{
		{
			name:   "job name",
			script: "#!/bin/bash\n# @ job_name = myjob\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ job_name = myjob\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "myjob", spec.JobName)
			},
		},
		{
			name:   "node count",
			script: "#!/bin/bash\n# @ node = 4\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ node = 4\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 4, spec.Resources.NodeCount)
			},
		},
		{
			name:   "total tasks as cpu count",
			script: "#!/bin/bash\n# @ total_tasks = 32\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ total_tasks = 32\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 32, spec.Resources.CpuCount)
			},
		},
		{
			name:   "tasks per node",
			script: "#!/bin/bash\n# @ tasks_per_node = 8\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ tasks_per_node = 8\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 8, spec.Extensions["tasksPerNode"])
			},
		},
		{
			name:   "wall clock limit HH:MM:SS",
			script: "#!/bin/bash\n# @ wall_clock_limit = 12:00:00\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ wall_clock_limit = 12:00:00\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 12*time.Hour, spec.Resources.Walltime)
			},
		},
		{
			name:   "output file",
			script: "#!/bin/bash\n# @ output = output.log\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ output = output.log\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "output.log", spec.OutputFile)
			},
		},
		{
			name:   "error file",
			script: "#!/bin/bash\n# @ error = error.log\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ error = error.log\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "error.log", spec.ErrorFile)
			},
		},
		{
			name:   "class as queue",
			script: "#!/bin/bash\n# @ class = normal\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ class = normal\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "normal", spec.Queue)
			},
		},
		{
			name:   "account number",
			script: "#!/bin/bash\n# @ account_no = proj123\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ account_no = proj123\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "proj123", spec.Account)
			},
		},
		{
			name:   "notification always",
			script: "#!/bin/bash\n# @ notification = always\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ notification = always\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "BEGIN,END,FAIL", spec.MailType)
			},
		},
		{
			name:   "notify user",
			script: "#!/bin/bash\n# @ notify_user = admin@hpc.org\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ notify_user = admin@hpc.org\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "admin@hpc.org", spec.MailUser)
			},
		},
		{
			name:   "job type parallel",
			script: "#!/bin/bash\n# @ job_type = parallel\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ job_type = parallel\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "parallel", spec.Extensions["jobType"])
			},
		},
		{
			name:   "working directory",
			script: "#!/bin/bash\n# @ initialdir = /scratch/work\n# @ queue\n\necho hello",
			check: func(t *testing.T, p *loadlevelerParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n# @ initialdir = /scratch/work\n# @ queue\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "/scratch/work", spec.WorkingDirectory)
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

func TestLoadLevelerMultiStepDiagnostic(t *testing.T) {
	// Multi-step job: two queue directives should produce a diagnostic
	script := `#!/bin/bash
# @ job_name = step1
# @ queue
# @ job_name = step2
# @ queue

echo done
`
	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script))
	require.NoError(t, err)

	// Should have queueDirectiveCount = 2
	qCount, ok := result.Spec.Extensions["queueDirectiveCount"].(int)
	require.True(t, ok, "expected queueDirectiveCount in Extensions")
	assert.Equal(t, 2, qCount)

	// Should have a diagnostic about multi-step
	foundDiag := false
	for _, d := range result.Diagnostics {
		if d.Field == "ArraySpec" && strings.Contains(d.Message, "multi-step") {
			foundDiag = true
			assert.Equal(t, ir.SeverityInfo, d.Severity)
			break
		}
	}
	assert.True(t, foundDiag, "expected ArraySpec multi-step diagnostic, got diagnostics: %+v", result.Diagnostics)

	// ArraySpec should NOT be set
	assert.Nil(t, result.Spec.ArraySpec)
}

func TestLoadLevelerSingleQueueNoDiagnostic(t *testing.T) {
	// Single queue directive should NOT produce an ArraySpec diagnostic
	script := `#!/bin/bash
# @ job_name = myjob
# @ queue

echo hello
`
	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script))
	require.NoError(t, err)

	// Should have queueDirectiveCount = 1
	qCount, ok := result.Spec.Extensions["queueDirectiveCount"].(int)
	require.True(t, ok, "expected queueDirectiveCount in Extensions")
	assert.Equal(t, 1, qCount)

	// No ArraySpec diagnostic for single queue
	for _, d := range result.Diagnostics {
		if d.Field == "ArraySpec" && strings.Contains(d.Message, "multi-step") {
			t.Errorf("unexpected ArraySpec multi-step diagnostic for single queue job")
		}
	}

	assert.Nil(t, result.Spec.ArraySpec)
}

func TestLoadLevelerCombinedScript(t *testing.T) {
	script := `#!/bin/bash
# @ job_name = climate_sim
# @ class = large
# @ node = 8
# @ total_tasks = 256
# @ tasks_per_node = 32
# @ wall_clock_limit = 24:00:00
# @ output = /results/climate_$(LOADL_STEP_ID).out
# @ error = /results/climate_$(LOADL_STEP_ID).err
# @ account_no = earth_science
# @ notification = always
# @ notify_user = scientist@lab.gov
# @ job_type = parallel
# @ queue

mpirun ./climate_model
`

	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	require.NoError(t, err)

	assert.Equal(t, "loadleveler", spec.SourceScheduler)
	assert.Equal(t, "climate_sim", spec.JobName)
	assert.Equal(t, "large", spec.Queue)
	assert.Equal(t, 8, spec.Resources.NodeCount)
	assert.Equal(t, 256, spec.Resources.CpuCount)
	assert.Equal(t, 32, spec.Extensions["tasksPerNode"])
	assert.Equal(t, 24*time.Hour, spec.Resources.Walltime)
	assert.Equal(t, "/results/climate_${LOADL_STEP_ID}.out", spec.OutputFile)
	assert.Equal(t, "/results/climate_${LOADL_STEP_ID}.err", spec.ErrorFile)
	assert.Equal(t, "earth_science", spec.Account)
	assert.Equal(t, "BEGIN,END,FAIL", spec.MailType)
	assert.Equal(t, "scientist@lab.gov", spec.MailUser)
	assert.Equal(t, "parallel", spec.Extensions["jobType"])
}
