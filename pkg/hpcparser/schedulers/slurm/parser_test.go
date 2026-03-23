package slurm

import (
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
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

func TestParseDetailedErrorRecovery(t *testing.T) {
	f, err := os.Open("../../../../testdata/slurm/011-broken-values.sh")
	require.NoError(t, err)
	defer f.Close()

	p := NewParser()
	result, err := p.ParseDetailed(f)
	require.NoError(t, err, "ParseDetailed should not return an error; errors go in diagnostics")
	require.NotNil(t, result)
	require.NotNil(t, result.Spec, "partial spec must be non-nil")

	// Successfully parsed fields
	assert.Equal(t, "test-broken", result.Spec.JobName)
	assert.Equal(t, "gpu", result.Spec.Queue)
	assert.True(t, result.Spec.Resources.Walltime > 0, "walltime should be parsed")
	assert.Equal(t, "4G", result.Spec.Resources.Memory)

	// Failed fields get defaults applied in non-strict mode.
	// parse abc fails -> NodeCount stays 0 -> setDefaultsDetailed sets it to 1
	assert.Equal(t, 1, result.Spec.Resources.NodeCount, "nodes defaults to 1 after parse failure")

	// Should have errors for invalid integer fields
	assert.True(t, result.HasErrors(), "should have parse errors")
	errors := result.Errors()
	assert.GreaterOrEqual(t, len(errors), 2, "at least 2 errors: nodes=abc, cpus-per-task=xyz")

	// Find the NodeCount error
	var nodeErr *ir.ParseDiagnostic
	var cpuErr *ir.ParseDiagnostic
	for i := range errors {
		if errors[i].Field == "Resources.NodeCount" {
			nodeErr = &errors[i]
		}
		if errors[i].Field == "Resources.CpuCount" {
			cpuErr = &errors[i]
		}
	}

	require.NotNil(t, nodeErr, "should have NodeCount error")
	assert.Equal(t, 3, nodeErr.Location.Line, "nodes=abc is on line 3")
	assert.Equal(t, "abc", nodeErr.RawValue)
	assert.Contains(t, nodeErr.Message, "invalid integer")

	require.NotNil(t, cpuErr, "should have CpuCount error")
	assert.Equal(t, 4, cpuErr.Location.Line, "cpus-per-task=xyz is on line 4")
	assert.Equal(t, "xyz", cpuErr.RawValue)
}

func TestParseDetailedSourceTracking(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=tracking-test
#SBATCH --nodes=4
#SBATCH --partition=gpu
`
	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script), parser.WithSourceTracking())
	require.NoError(t, err)
	require.NotNil(t, result)

	// FieldOrigin should be populated
	require.NotNil(t, result.FieldOrigin, "FieldOrigin must be non-nil with WithSourceTracking")

	// Check JobName origin
	jobNameLoc, ok := result.FieldOrigin["JobName"]
	require.True(t, ok, "JobName should have a source location")
	assert.Equal(t, 2, jobNameLoc.Line, "JobName is on line 2")
	assert.True(t, jobNameLoc.Column > 0, "column should be set")

	// Check NodeCount origin
	nodeLoc, ok := result.FieldOrigin["Resources.NodeCount"]
	require.True(t, ok, "NodeCount should have a source location")
	assert.Equal(t, 3, nodeLoc.Line, "NodeCount is on line 3")
	assert.True(t, nodeLoc.Column > 0, "column should be set")

	// Check Queue origin
	queueLoc, ok := result.FieldOrigin["Queue"]
	require.True(t, ok, "Queue should have a source location")
	assert.Equal(t, 4, queueLoc.Line, "Queue is on line 4")
}

func TestParseDetailedNoSourceTrackingOverhead(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=no-tracking
#SBATCH --nodes=2
`
	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script))
	require.NoError(t, err)
	require.NotNil(t, result)

	// FieldOrigin must be nil when source tracking is not enabled
	assert.Nil(t, result.FieldOrigin, "FieldOrigin must be nil without WithSourceTracking")
}

func TestParseDetailedCoverage(t *testing.T) {
	f, err := os.Open("../../../../testdata/slurm/011-broken-values.sh")
	require.NoError(t, err)
	defer f.Close()

	p := NewParser()
	result, err := p.ParseDetailed(f)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Coverage)
	require.NotNil(t, result.Coverage.Fields)

	// NodeCount: parse failed (abc), then default applied -> FieldDefault
	assert.Equal(t, ir.FieldDefault, result.Coverage.Fields["Resources.NodeCount"],
		"NodeCount should be FieldDefault (failed parse, then default applied)")

	// CpuCount: parse failed (xyz), then default applied -> FieldDefault
	assert.Equal(t, ir.FieldDefault, result.Coverage.Fields["Resources.CpuCount"],
		"CpuCount should be FieldDefault (failed parse, then default applied)")

	// Queue: successfully parsed
	assert.Equal(t, ir.FieldSuccess, result.Coverage.Fields["Queue"],
		"Queue should be FieldSuccess")

	// JobName: successfully parsed
	assert.Equal(t, ir.FieldSuccess, result.Coverage.Fields["JobName"],
		"JobName should be FieldSuccess")

	// Memory: successfully parsed
	assert.Equal(t, ir.FieldSuccess, result.Coverage.Fields["Resources.Memory"],
		"Memory should be FieldSuccess")

	// Walltime: successfully parsed
	assert.Equal(t, ir.FieldSuccess, result.Coverage.Fields["Resources.Walltime"],
		"Walltime should be FieldSuccess")
}

func TestParseDetailedCrossScheduler(t *testing.T) {
	f, err := os.Open("../../../../testdata/slurm/012-mixed-schedulers.sh")
	require.NoError(t, err)
	defer f.Close()

	p := NewParser()
	result, err := p.ParseDetailed(f)
	require.NoError(t, err)
	require.NotNil(t, result)

	// Slurm directives should still be parsed correctly
	assert.Equal(t, "mixed-test", result.Spec.JobName)
	assert.Equal(t, 2, result.Spec.Resources.NodeCount)

	// Should have Info diagnostics for cross-scheduler directives
	infos := result.Info()
	require.GreaterOrEqual(t, len(infos), 2, "should have info diagnostics for #PBS and #BSUB")

	var hasPBS, hasLSF bool
	for _, info := range infos {
		if strings.Contains(info.Message, "PBS") {
			hasPBS = true
		}
		if strings.Contains(info.Message, "LSF") {
			hasLSF = true
		}
	}
	assert.True(t, hasPBS, "should detect PBS directive")
	assert.True(t, hasLSF, "should detect LSF directive")
}

func TestParseDetailedPreservesParseContract(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=contract-test
#SBATCH --nodes=4
#SBATCH --cpus-per-task=8
#SBATCH --partition=gpu
#SBATCH --time=2:00:00
#SBATCH --mem=16G

python train.py
`
	p := NewParser()

	// Parse via Parse()
	spec1, err1 := p.Parse(strings.NewReader(script))
	require.NoError(t, err1)
	require.NotNil(t, spec1)

	// Parse via ParseDetailed()
	result, err2 := p.ParseDetailed(strings.NewReader(script))
	require.NoError(t, err2)
	require.NotNil(t, result)
	spec2 := result.Spec

	// Both should produce identical JobSpec content
	assert.Equal(t, spec1.JobName, spec2.JobName, "JobName mismatch")
	assert.Equal(t, spec1.Queue, spec2.Queue, "Queue mismatch")
	assert.Equal(t, spec1.Resources.NodeCount, spec2.Resources.NodeCount, "NodeCount mismatch")
	assert.Equal(t, spec1.Resources.CpuCount, spec2.Resources.CpuCount, "CpuCount mismatch")
	assert.Equal(t, spec1.Resources.Memory, spec2.Resources.Memory, "Memory mismatch")
	assert.Equal(t, spec1.Resources.Walltime, spec2.Resources.Walltime, "Walltime mismatch")
	assert.Equal(t, spec1.ScriptBody, spec2.ScriptBody, "ScriptBody mismatch")
	assert.Equal(t, len(spec1.Directives), len(spec2.Directives), "Directives count mismatch")
}

func TestParseDetailedColumnTracking(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=col-test
`
	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script), parser.WithSourceTracking())
	require.NoError(t, err)
	require.NotNil(t, result)

	// The directive on line 2: "#SBATCH --job-name=col-test"
	// The args portion "--job-name=col-test" starts after "#SBATCH "
	// Directives include 2 defaults (nodes, cpus-per-task), so 3 total.
	require.GreaterOrEqual(t, len(result.Spec.Directives), 1, "should have at least 1 directive")
	d := result.Spec.Directives[0]
	assert.Equal(t, 2, d.Line)
	assert.True(t, d.Column > 0, "column should be set on directive")
	assert.True(t, d.EndColumn > d.Column, "endColumn should be greater than column")

	// FieldOrigin should also have column info
	loc, ok := result.FieldOrigin["JobName"]
	require.True(t, ok)
	assert.Equal(t, 2, loc.Line)
	assert.True(t, loc.Column > 0)
	assert.True(t, loc.EndColumn > loc.Column)
}

func TestConstraintExprIntegration(t *testing.T) {
	t.Run("testdata 009 constraints populates ConstraintExpr", func(t *testing.T) {
		f, err := os.Open("../../../../testdata/slurm/009-constraints.sh")
		require.NoError(t, err)
		defer f.Close()

		p := NewParser()
		result, err := p.ParseDetailed(f)
		require.NoError(t, err)
		require.NotNil(t, result.Spec.ConstraintExpr, "ConstraintExpr must be populated")

		// 009-constraints.sh has --constraint=haswell&avx2 -> AND with two leaves
		expr := result.Spec.ConstraintExpr
		assert.Equal(t, ir.ConstraintAnd, expr.Op)
		require.Len(t, expr.Children, 2)
		assert.Equal(t, "haswell", expr.Children[0].Feature)
		assert.Equal(t, "avx2", expr.Children[1].Feature)

		// Backward compat: Constraints string still set
		assert.Equal(t, "haswell&avx2", result.Spec.Constraints)

		// FlatFeatures works end-to-end
		features, ok := expr.FlatFeatures()
		assert.True(t, ok)
		assert.Equal(t, []string{"haswell", "avx2"}, features)
	})

	t.Run("complex OR expression", func(t *testing.T) {
		script := `#!/bin/bash
#SBATCH --job-name=or-test
#SBATCH --constraint=(gpu&a100)|(gpu&v100)

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		require.NotNil(t, result.Spec.ConstraintExpr)

		expr := result.Spec.ConstraintExpr
		assert.Equal(t, ir.ConstraintOr, expr.Op)
		require.Len(t, expr.Children, 2)

		// First child: gpu&a100
		left := expr.Children[0]
		assert.Equal(t, ir.ConstraintAnd, left.Op)
		require.Len(t, left.Children, 2)
		assert.Equal(t, "gpu", left.Children[0].Feature)
		assert.Equal(t, "a100", left.Children[1].Feature)

		// Second child: gpu&v100
		right := expr.Children[1]
		assert.Equal(t, ir.ConstraintAnd, right.Op)
		require.Len(t, right.Children, 2)
		assert.Equal(t, "gpu", right.Children[0].Feature)
		assert.Equal(t, "v100", right.Children[1].Feature)

		// FlatFeatures returns false for OR expressions
		_, ok := expr.FlatFeatures()
		assert.False(t, ok)
	})

	t.Run("invalid constraint produces warning not error", func(t *testing.T) {
		script := `#!/bin/bash
#SBATCH --job-name=bad-constraint
#SBATCH --constraint=!!!invalid!!!

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)

		// ConstraintExpr should be nil on parse failure
		assert.Nil(t, result.Spec.ConstraintExpr)

		// Constraints string should still be set (backward compat)
		assert.Equal(t, "!!!invalid!!!", result.Spec.Constraints)

		// Should have a warning, not an error
		warnings := result.Warnings()
		require.GreaterOrEqual(t, len(warnings), 1)
		found := false
		for _, w := range warnings {
			if w.Field == "ConstraintExpr" {
				found = true
				assert.Contains(t, w.Message, "constraint expression parse failed")
			}
		}
		assert.True(t, found, "should have ConstraintExpr warning")
		assert.False(t, result.HasErrors(), "constraint parse failure should not produce errors")
	})

	t.Run("single feature constraint", func(t *testing.T) {
		script := `#!/bin/bash
#SBATCH --constraint=gpu

echo hello
`
		p := NewParser()
		result, err := p.ParseDetailed(strings.NewReader(script))
		require.NoError(t, err)
		require.NotNil(t, result.Spec.ConstraintExpr)

		expr := result.Spec.ConstraintExpr
		assert.Equal(t, "gpu", expr.Feature)
		assert.Empty(t, string(expr.Op))
	})
}

// ---------------------------------------------------------------------------
// Detect tests
// ---------------------------------------------------------------------------

func TestSlurmDetect(t *testing.T) {
	t.Run("correct scheduler returns high confidence", func(t *testing.T) {
		script := `#!/bin/bash
#SBATCH --job-name=detect-test
#SBATCH --nodes=2
#SBATCH --partition=gpu

echo hello
`
		p := NewParser()
		name, confidence, reasons, err := p.Detect(strings.NewReader(script))
		require.NoError(t, err)
		assert.Equal(t, "slurm", name)
		assert.GreaterOrEqual(t, confidence, 0.5)
		assert.NotEmpty(t, reasons)
	})

	t.Run("wrong scheduler returns zero confidence", func(t *testing.T) {
		script := `#!/bin/bash
#PBS -N pbs-job
#PBS -q batch
#PBS -l walltime=1:00:00

echo hello
`
		p := NewParser()
		name, confidence, reasons, err := p.Detect(strings.NewReader(script))
		require.NoError(t, err)
		assert.Equal(t, "slurm", name)
		assert.Equal(t, 0.0, confidence)
		assert.Contains(t, reasons[0], "no #SBATCH directives found")
	})

	t.Run("empty input returns zero confidence", func(t *testing.T) {
		p := NewParser()
		name, confidence, reasons, err := p.Detect(strings.NewReader(""))
		require.NoError(t, err)
		assert.Equal(t, "slurm", name)
		assert.Equal(t, 0.0, confidence)
		assert.NotEmpty(t, reasons)
	})
}

// ---------------------------------------------------------------------------
// Validate tests
// ---------------------------------------------------------------------------

func TestSlurmValidate(t *testing.T) {
	t.Run("valid script has no validation errors", func(t *testing.T) {
		script := `#!/bin/bash
#SBATCH --job-name=valid-test
#SBATCH --nodes=2
#SBATCH --time=1:00:00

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
		assert.Contains(t, errs[0].Message, "no #SBATCH directives found")
	})

	t.Run("strict mode flags unknown directive", func(t *testing.T) {
		script := `#!/bin/bash
#SBATCH --job-name=strict-test
#SBATCH --bogus-flag=xyz

echo hello
`
		p := NewParser(WithStrict())
		errs, err := p.Validate(strings.NewReader(script))
		require.NoError(t, err)
		found := false
		for _, ve := range errs {
			if strings.Contains(ve.Message, "unknown SBATCH directive") {
				found = true
			}
		}
		assert.True(t, found, "strict mode should flag unknown directives")
	})
}

// ---------------------------------------------------------------------------
// Option constructor tests
// ---------------------------------------------------------------------------

func TestSlurmOptions(t *testing.T) {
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

func TestSlurmName(t *testing.T) {
	p := NewParser()
	assert.Equal(t, "slurm", p.Name())
}

// ---------------------------------------------------------------------------
// Error path tests
// ---------------------------------------------------------------------------

func TestSlurmErrorPaths(t *testing.T) {
	t.Run("malformed time value produces error diagnostic", func(t *testing.T) {
		script := `#!/bin/bash
#SBATCH --job-name=bad-time
#SBATCH --time=not-a-time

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
#SBATCH --job-name=bad-nodes
#SBATCH --nodes=three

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
				assert.Contains(t, e.Message, "invalid integer")
			}
		}
		assert.True(t, found, "should have NodeCount error diagnostic")
	})
}

// ---------------------------------------------------------------------------
// setDefaults (legacy compat) test
// ---------------------------------------------------------------------------

func TestSlurmSetDefaultsLegacy(t *testing.T) {
	p := NewParser()
	spec := &ir.JobSpec{
		Directives: []ir.Directive{},
	}
	p.setDefaults(spec)
	assert.Equal(t, 1, spec.Resources.NodeCount, "NodeCount should default to 1")
	assert.Equal(t, 1, spec.Resources.CpuCount, "CpuCount should default to 1")
}

// ---------------------------------------------------------------------------
// parseTimeLimit edge cases
// ---------------------------------------------------------------------------

func TestSlurmParseTimeLimitFormats(t *testing.T) {
	tests := []struct {
		input string
		want  time.Duration
		ok    bool
	}{
		{"", 0, false},
		{"30", 30 * time.Minute, true},
		{"10:30", 10*time.Minute + 30*time.Second, true},
		{"2:30:00", 2*time.Hour + 30*time.Minute, true},
		{"1-12:00:00", 36 * time.Hour, true},
		{"abc", 0, false},
		{"1:2:3:4:5", 0, false},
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

// Compile-time interface check: slurmParser implements DetailedParser.
var _ parser.DetailedParser = (*slurmParser)(nil)
