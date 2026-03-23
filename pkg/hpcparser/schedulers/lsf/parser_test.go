package lsf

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

func TestLSFDirectiveParsing(t *testing.T) {
	tests := []struct {
		name  string
		script string
		check func(t *testing.T, p *lsfParser)
	}{
		{
			name:   "job name",
			script: "#!/bin/bash\n#BSUB -J myjob\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -J myjob\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "myjob", spec.JobName)
			},
		},
		{
			name:   "core count",
			script: "#!/bin/bash\n#BSUB -n 16\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -n 16\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 16, spec.Resources.CpuCount)
			},
		},
		{
			name:   "walltime HH:MM",
			script: "#!/bin/bash\n#BSUB -W 24:00\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -W 24:00\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 24*time.Hour, spec.Resources.Walltime)
			},
		},
		{
			name:   "memory MB",
			script: "#!/bin/bash\n#BSUB -M 16384\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -M 16384\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "16384M", spec.Resources.Memory)
			},
		},
		{
			name:   "queue",
			script: "#!/bin/bash\n#BSUB -q normal\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -q normal\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "normal", spec.Queue)
			},
		},
		{
			name:   "output file",
			script: "#!/bin/bash\n#BSUB -o output.log\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -o output.log\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "output.log", spec.OutputFile)
			},
		},
		{
			name:   "error file",
			script: "#!/bin/bash\n#BSUB -e error.log\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -e error.log\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "error.log", spec.ErrorFile)
			},
		},
		{
			name:   "project account",
			script: "#!/bin/bash\n#BSUB -P myproject\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -P myproject\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "myproject", spec.Account)
			},
		},
		{
			name:   "working directory",
			script: "#!/bin/bash\n#BSUB -cwd /scratch/work\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -cwd /scratch/work\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, "/scratch/work", spec.WorkingDirectory)
			},
		},
		{
			name:   "exclusive mode",
			script: "#!/bin/bash\n#BSUB -x\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -x\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, true, spec.Extensions["exclusive"])
			},
		},
		{
			name:   "gpu request",
			script: "#!/bin/bash\n#BSUB -gpu \"num=4:mode=shared\"\n\necho hello",
			check: func(t *testing.T, p *lsfParser) {
				spec, err := p.Parse(strings.NewReader("#!/bin/bash\n#BSUB -gpu \"num=4:mode=shared\"\n\necho hello"))
				require.NoError(t, err)
				assert.Equal(t, 4, spec.Resources.GpuCount)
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

func TestLSFResourceReqIntegration(t *testing.T) {
	t.Run("single -R with select and span", func(t *testing.T) {
		script := `#!/bin/bash
#BSUB -J resreq-test
#BSUB -R "select[mem>4000] span[hosts=1]"

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		require.NotNil(t, result.Spec.ResourceReq)

		assert.Equal(t, "mem>4000", result.Spec.ResourceReq.Select)
		assert.Equal(t, "hosts=1", result.Spec.ResourceReq.Span)
	})

	t.Run("multiple -R lines merged", func(t *testing.T) {
		script := `#!/bin/bash
#BSUB -J merge-test
#BSUB -R "select[mem>4000]"
#BSUB -R "rusage[mem=4000:duration=1]"
#BSUB -R "span[hosts=1]"

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		require.NotNil(t, result.Spec.ResourceReq)

		req := result.Spec.ResourceReq
		assert.Equal(t, "mem>4000", req.Select)
		assert.Equal(t, "hosts=1", req.Span)
		require.Len(t, req.Rusage, 1)
		assert.Equal(t, "mem", req.Rusage[0].Resource)
		assert.Equal(t, "4000", req.Rusage[0].Value)
		assert.Equal(t, 1, req.Rusage[0].Duration)
	})

	t.Run("-R with rusage entry", func(t *testing.T) {
		script := `#!/bin/bash
#BSUB -R "rusage[mem=8000:tmp=2000]"

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		require.NotNil(t, result.Spec.ResourceReq)

		req := result.Spec.ResourceReq
		require.Len(t, req.Rusage, 2)
		assert.Equal(t, "mem", req.Rusage[0].Resource)
		assert.Equal(t, "8000", req.Rusage[0].Value)
		assert.Equal(t, "tmp", req.Rusage[1].Resource)
		assert.Equal(t, "2000", req.Rusage[1].Value)
	})

	t.Run("backward compat Constraints still set", func(t *testing.T) {
		script := `#!/bin/bash
#BSUB -R "select[mem>4000] span[hosts=1]"

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)

		// Constraints string is still set via the directive mapping
		assert.Contains(t, result.Spec.Constraints, "select[mem>4000]")

		// ResourceReq is also populated
		require.NotNil(t, result.Spec.ResourceReq)
		assert.Equal(t, "mem>4000", result.Spec.ResourceReq.Select)
	})
}

func TestLSFCombinedScript(t *testing.T) {
	script := `#!/bin/bash
#BSUB -J ml_training
#BSUB -q gpu_queue
#BSUB -W 48:00
#BSUB -n 32
#BSUB -M 65536
#BSUB -o /results/train_%J.out
#BSUB -e /results/train_%J.err
#BSUB -P deep_learning
#BSUB -gpu "num=4"
#BSUB -x

python train.py --epochs 100
`

	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	require.NoError(t, err)

	assert.Equal(t, "lsf", spec.SourceScheduler)
	assert.Equal(t, "ml_training", spec.JobName)
	assert.Equal(t, "gpu_queue", spec.Queue)
	assert.Equal(t, 48*time.Hour, spec.Resources.Walltime)
	assert.Equal(t, 32, spec.Resources.CpuCount)
	assert.Equal(t, "65536M", spec.Resources.Memory)
	assert.Equal(t, "/results/train_${LSF_JOBID}.out", spec.OutputFile)
	assert.Equal(t, "/results/train_${LSF_JOBID}.err", spec.ErrorFile)
	assert.Equal(t, "deep_learning", spec.Account)
	assert.Equal(t, 4, spec.Resources.GpuCount)
	assert.Equal(t, true, spec.Extensions["exclusive"])
}

// ---------------------------------------------------------------------------
// Detect tests
// ---------------------------------------------------------------------------

func TestLSFDetect(t *testing.T) {
	t.Run("correct scheduler returns high confidence", func(t *testing.T) {
		script := `#!/bin/bash
#BSUB -J detect-test
#BSUB -q normal
#BSUB -W 1:00

echo hello
`
		p := NewParser()
		name, confidence, reasons, err := p.Detect(strings.NewReader(script))
		require.NoError(t, err)
		assert.Equal(t, "lsf", name)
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
		assert.Equal(t, "lsf", name)
		assert.Equal(t, 0.0, confidence)
		assert.Contains(t, reasons[0], "no #BSUB directives found")
	})

	t.Run("empty input returns zero confidence", func(t *testing.T) {
		p := NewParser()
		name, confidence, reasons, err := p.Detect(strings.NewReader(""))
		require.NoError(t, err)
		assert.Equal(t, "lsf", name)
		assert.Equal(t, 0.0, confidence)
		assert.NotEmpty(t, reasons)
	})
}

// ---------------------------------------------------------------------------
// Validate tests
// ---------------------------------------------------------------------------

func TestLSFValidate(t *testing.T) {
	t.Run("valid script has no validation errors", func(t *testing.T) {
		script := `#!/bin/bash
#BSUB -J valid-test
#BSUB -W 1:00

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
		assert.Contains(t, errs[0].Message, "no #BSUB directives found")
	})

	t.Run("empty input reports missing directives", func(t *testing.T) {
		p := NewParser()
		errs, err := p.Validate(strings.NewReader(""))
		require.NoError(t, err)
		require.NotEmpty(t, errs)
		assert.Contains(t, errs[0].Message, "no #BSUB directives found")
	})
}

// ---------------------------------------------------------------------------
// Option constructor tests
// ---------------------------------------------------------------------------

func TestLSFOptions(t *testing.T) {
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

func TestLSFName(t *testing.T) {
	p := NewParser()
	assert.Equal(t, "lsf", p.Name())
}

// ---------------------------------------------------------------------------
// Error path tests
// ---------------------------------------------------------------------------

func TestLSFErrorPaths(t *testing.T) {
	t.Run("malformed walltime produces error diagnostic", func(t *testing.T) {
		script := `#!/bin/bash
#BSUB -J bad-time
#BSUB -W not-a-time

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

	t.Run("invalid cpu count produces error diagnostic", func(t *testing.T) {
		script := `#!/bin/bash
#BSUB -J bad-cpus
#BSUB -n abc

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		assert.True(t, result.HasErrors())
		found := false
		for _, e := range result.Errors() {
			if e.Field == "Resources.CpuCount" {
				found = true
				assert.Contains(t, e.Message, "invalid integer")
			}
		}
		assert.True(t, found, "should have CpuCount error diagnostic")
	})
}

// ---------------------------------------------------------------------------
// setDefaults (legacy compat) test
// ---------------------------------------------------------------------------

func TestLSFSetDefaultsLegacy(t *testing.T) {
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

func TestLSFParseTimeLimitFormats(t *testing.T) {
	tests := []struct {
		input string
		want  time.Duration
		ok    bool
	}{
		{"", 0, false},
		{"30", 30 * time.Minute, true},
		{"24:00", 24 * time.Hour, true},
		{"1:30:00", 1*time.Hour + 30*time.Minute, true},
		{"abc", 0, false},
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

// Compile-time interface checks.
var _ parser.DetailedParser = (*lsfParser)(nil)
