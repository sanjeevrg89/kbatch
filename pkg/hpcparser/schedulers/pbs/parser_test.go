package pbs

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
)

func TestPBSDirectiveParsing(t *testing.T) {
	tests := []struct {
		name   string
		script string
		check  func(t *testing.T, p *pbsParser)
	}{
		{
			name:   "job name",
			script: "#!/bin/bash\n#PBS -N myjob\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -N myjob\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "myjob", spec.JobName)
			},
		},
		{
			name:   "queue",
			script: "#!/bin/bash\n#PBS -q batch\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -q batch\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "batch", spec.Queue)
			},
		},
		{
			name:   "walltime",
			script: "#!/bin/bash\n#PBS -l walltime=12:00:00\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -l walltime=12:00:00\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 12*time.Hour, spec.Resources.Walltime)
			},
		},
		{
			name:   "nodes classic syntax",
			script: "#!/bin/bash\n#PBS -l nodes=4\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -l nodes=4\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 4, spec.Resources.NodeCount)
			},
		},
		{
			name:   "nodes with ppn",
			script: "#!/bin/bash\n#PBS -l nodes=2:ppn=8\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -l nodes=2:ppn=8\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 2, spec.Resources.NodeCount)
				assert.Equal(t, 8, spec.Resources.CpuCount)
			},
		},
		{
			name:   "memory",
			script: "#!/bin/bash\n#PBS -l mem=16gb\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -l mem=16gb\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "16gb", spec.Resources.Memory)
			},
		},
		{
			name:   "output file",
			script: "#!/bin/bash\n#PBS -o output.log\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -o output.log\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "output.log", spec.OutputFile)
			},
		},
		{
			name:   "error file",
			script: "#!/bin/bash\n#PBS -e error.log\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -e error.log\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "error.log", spec.ErrorFile)
			},
		},
		{
			name:   "account",
			script: "#!/bin/bash\n#PBS -A myaccount\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -A myaccount\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "myaccount", spec.Account)
			},
		},
		{
			name:   "select PBS Pro syntax",
			script: "#!/bin/bash\n#PBS -l select=4:ncpus=8:mem=16gb:ngpus=2\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -l select=4:ncpus=8:mem=16gb:ngpus=2\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 4, spec.Resources.NodeCount)
				assert.Equal(t, 8, spec.Resources.CpuCount)
				assert.Equal(t, "16gb", spec.Resources.Memory)
				assert.Equal(t, 2, spec.Resources.GpuCount)
			},
		},
		{
			name:   "array job",
			script: "#!/bin/bash\n#PBS -J 1-100\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -J 1-100\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "1-100", spec.ArrayIndex)
			},
		},
		{
			name:   "mail user and type",
			script: "#!/bin/bash\n#PBS -M user@example.com\n#PBS -m abe\n\necho hello",
			check: func(t *testing.T, p *pbsParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#PBS -M user@example.com\n#PBS -m abe\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "user@example.com", spec.MailUser)
				assert.Equal(t, "abe", spec.MailType)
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

func TestPBSChunksIntegration(t *testing.T) {
	t.Run("heterogeneous select with plus produces two chunks", func(t *testing.T) {
		script := `#!/bin/bash
#PBS -N hetero-job
#PBS -l select=6:ncpus=2:mem=4gb+3:ncpus=8:ngpus=2

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		require.NotNil(t, result.Spec.Chunks)
		require.Len(t, result.Spec.Chunks, 2)

		// First chunk: 6:ncpus=2:mem=4gb
		assert.Equal(t, 6, result.Spec.Chunks[0].Count)
		assert.Equal(t, 2, result.Spec.Chunks[0].NCpus)
		assert.Equal(t, "4gb", result.Spec.Chunks[0].Mem)

		// Second chunk: 3:ncpus=8:ngpus=2
		assert.Equal(t, 3, result.Spec.Chunks[1].Count)
		assert.Equal(t, 8, result.Spec.Chunks[1].NCpus)
		assert.Equal(t, 2, result.Spec.Chunks[1].NGpus)

		// Backward compat: Resources still populated from first chunk's count
		assert.Equal(t, 6, result.Spec.Resources.NodeCount)
	})

	t.Run("single chunk select produces one chunk", func(t *testing.T) {
		script := `#!/bin/bash
#PBS -l select=4:ncpus=8:mem=16gb:ngpus=2

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		require.NotNil(t, result.Spec.Chunks)
		require.Len(t, result.Spec.Chunks, 1)

		assert.Equal(t, 4, result.Spec.Chunks[0].Count)
		assert.Equal(t, 8, result.Spec.Chunks[0].NCpus)
		assert.Equal(t, "16gb", result.Spec.Chunks[0].Mem)
		assert.Equal(t, 2, result.Spec.Chunks[0].NGpus)
	})
}

func TestPBSPlacementIntegration(t *testing.T) {
	t.Run("scatter excl placement", func(t *testing.T) {
		script := `#!/bin/bash
#PBS -l select=4:ncpus=8
#PBS -l place=scatter:excl

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		require.NotNil(t, result.Spec.Placement)

		assert.Equal(t, ir.PlacementScatter, result.Spec.Placement.Arrangement)
		assert.Equal(t, "excl", result.Spec.Placement.Sharing)
	})

	t.Run("pack with group by", func(t *testing.T) {
		script := `#!/bin/bash
#PBS -l place=pack:group=switch

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		require.NotNil(t, result.Spec.Placement)

		assert.Equal(t, ir.PlacementPack, result.Spec.Placement.Arrangement)
		assert.Equal(t, "switch", result.Spec.Placement.GroupBy)
	})
}

func TestPBSCombinedScript(t *testing.T) {
	script := `#!/bin/bash
#PBS -N simulation_job
#PBS -q gpu_queue
#PBS -l walltime=24:00:00
#PBS -l nodes=4:ppn=16:gpus=2
#PBS -l mem=64gb
#PBS -o /scratch/output.log
#PBS -e /scratch/error.log
#PBS -A research_project
#PBS -M scientist@university.edu
#PBS -m abe

module load cuda
mpirun ./simulation
`

	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	require.NoError(t, err)

	assert.Equal(t, "pbs", spec.SourceScheduler)
	assert.Equal(t, "simulation_job", spec.JobName)
	assert.Equal(t, "gpu_queue", spec.Queue)
	assert.Equal(t, 24*time.Hour, spec.Resources.Walltime)
	assert.Equal(t, 4, spec.Resources.NodeCount)
	assert.Equal(t, 16, spec.Resources.CpuCount)
	assert.Equal(t, 2, spec.Resources.GpuCount)
	assert.Equal(t, "64gb", spec.Resources.Memory)
	assert.Equal(t, "/scratch/output.log", spec.OutputFile)
	assert.Equal(t, "/scratch/error.log", spec.ErrorFile)
	assert.Equal(t, "research_project", spec.Account)
	assert.Equal(t, "scientist@university.edu", spec.MailUser)
	assert.Equal(t, "abe", spec.MailType)
}

// ---------------------------------------------------------------------------
// Detect tests
// ---------------------------------------------------------------------------

func TestPBSDetect(t *testing.T) {
	t.Run("correct scheduler returns high confidence", func(t *testing.T) {
		script := `#!/bin/bash
#PBS -N detect-test
#PBS -q batch
#PBS -l walltime=1:00:00

echo hello
`
		p := NewParser()
		name, confidence, reasons, err := p.Detect(strings.NewReader(script))
		require.NoError(t, err)
		assert.Equal(t, "pbs", name)
		assert.GreaterOrEqual(t, confidence, 0.5)
		assert.NotEmpty(t, reasons)
	})

	t.Run("wrong scheduler returns zero confidence", func(t *testing.T) {
		script := `#!/bin/bash
#SBATCH --job-name=slurm-job
#SBATCH --nodes=2

echo hello
`
		p := NewParser()
		name, confidence, reasons, err := p.Detect(strings.NewReader(script))
		require.NoError(t, err)
		assert.Equal(t, "pbs", name)
		assert.Equal(t, 0.0, confidence)
		assert.Contains(t, reasons[0], "no #PBS directives found")
	})

	t.Run("empty input returns zero confidence", func(t *testing.T) {
		p := NewParser()
		name, confidence, reasons, err := p.Detect(strings.NewReader(""))
		require.NoError(t, err)
		assert.Equal(t, "pbs", name)
		assert.Equal(t, 0.0, confidence)
		assert.NotEmpty(t, reasons)
	})
}

// ---------------------------------------------------------------------------
// Validate tests
// ---------------------------------------------------------------------------

func TestPBSValidate(t *testing.T) {
	t.Run("valid script has no validation errors", func(t *testing.T) {
		script := `#!/bin/bash
#PBS -N valid-test
#PBS -l walltime=1:00:00

echo hello
`
		p := NewParser()
		errs, err := p.Validate(strings.NewReader(script))
		require.NoError(t, err)
		assert.Empty(t, errs)
	})

	t.Run("missing all directives reports error", func(t *testing.T) {
		script := `#!/bin/bash

echo hello
`
		p := NewParser()
		errs, err := p.Validate(strings.NewReader(script))
		require.NoError(t, err)
		require.NotEmpty(t, errs)
		assert.Contains(t, errs[0].Message, "no #PBS directives found")
	})

	t.Run("empty input reports missing directives", func(t *testing.T) {
		p := NewParser()
		errs, err := p.Validate(strings.NewReader(""))
		require.NoError(t, err)
		require.NotEmpty(t, errs)
		assert.Contains(t, errs[0].Message, "no #PBS directives found")
	})
}

// ---------------------------------------------------------------------------
// Option constructor tests
// ---------------------------------------------------------------------------

func TestPBSOptions(t *testing.T) {
	t.Run("WithStrict enables strict mode", func(t *testing.T) {
		p := NewParser(WithStrict())
		assert.True(t, p.strict)
	})

	t.Run("WithLogger sets logger", func(t *testing.T) {
		l := slog.Default()
		p := NewParser(WithLogger(l))
		assert.Equal(t, l, p.logger)
	})

	t.Run("default parser is not strict", func(t *testing.T) {
		p := NewParser()
		assert.False(t, p.strict)
	})
}

// ---------------------------------------------------------------------------
// Name test
// ---------------------------------------------------------------------------

func TestPBSName(t *testing.T) {
	p := NewParser()
	assert.Equal(t, "pbs", p.Name())
}

// ---------------------------------------------------------------------------
// Error path tests
// ---------------------------------------------------------------------------

func TestPBSErrorPaths(t *testing.T) {
	t.Run("malformed walltime produces error diagnostic", func(t *testing.T) {
		script := `#!/bin/bash
#PBS -N bad-time
#PBS -l walltime=not-a-time

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		assert.True(t, result.HasErrors(), "should have error for invalid time")
		found := false
		for _, e := range result.Errors() {
			if e.Field == "Resources.Walltime" {
				found = true
				assert.Contains(t, e.Message, "invalid time format")
			}
		}
		assert.True(t, found, "should have Walltime error diagnostic")
	})

	t.Run("invalid node count produces error diagnostic", func(t *testing.T) {
		script := `#!/bin/bash
#PBS -N bad-nodes
#PBS -l nodes=abc

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		assert.True(t, result.HasErrors())
		found := false
		for _, e := range result.Errors() {
			if e.Field == "Resources.NodeCount" {
				found = true
				assert.Contains(t, e.Message, "invalid node count")
			}
		}
		assert.True(t, found, "should have NodeCount error diagnostic")
	})
}

// ---------------------------------------------------------------------------
// setDefaults (legacy compat) test
// ---------------------------------------------------------------------------

func TestPBSSetDefaultsLegacy(t *testing.T) {
	p := NewParser()
	spec := &ir.JobSpec{}
	p.setDefaults(spec)
	assert.Equal(t, 1, spec.Resources.NodeCount, "NodeCount should default to 1")
	assert.Equal(t, 1, spec.Resources.CpuCount, "CpuCount should default to 1")
	assert.Equal(t, "default", spec.Queue, "Queue should default to 'default'")
}

// ---------------------------------------------------------------------------
// parseTimeLimit edge cases
// ---------------------------------------------------------------------------

func TestPBSParseTimeLimitFormats(t *testing.T) {
	tests := []struct {
		input string
		want  time.Duration
		ok    bool
	}{
		{"", 0, false},
		{"30:00", 30 * time.Minute, true},
		{"1:30:00", 1*time.Hour + 30*time.Minute, true},
		{"abc:00:00", 0, false},
		{"1:2:3:4", 1*24*time.Hour + 2*time.Hour + 3*time.Minute + 4*time.Second, true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, ok := parseTimeLimitDetailed(tt.input)
			assert.Equal(t, tt.ok, ok)
			if tt.ok {
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

// Compile-time interface check: pbsParser implements DetailedParser.
var _ parser.DetailedParser = (*pbsParser)(nil)
