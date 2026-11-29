package parser_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/parser"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/schedulers/gridengine"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/schedulers/htcondor"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/schedulers/loadleveler"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/schedulers/lsf"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/schedulers/pbs"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/schedulers/slurm"
)

// allParsers returns all 6 parsers as DetailedParser with their names and minimal valid scripts.
type parserTestCase struct {
	name   string
	parser parser.DetailedParser
	script string
}

func allDetailedParsers() []parserTestCase {
	return []parserTestCase{
		{
			name:   "slurm",
			parser: slurm.NewParser(),
			script: "#!/bin/bash\n#SBATCH --job-name=test\n#SBATCH --time=01:00:00\necho hello",
		},
		{
			name:   "pbs",
			parser: pbs.NewParser(),
			script: "#!/bin/bash\n#PBS -N test\n#PBS -l walltime=01:00:00\necho hello",
		},
		{
			name:   "lsf",
			parser: lsf.NewParser(),
			script: "#!/bin/bash\n#BSUB -J test\n#BSUB -W 1:00\necho hello",
		},
		{
			name:   "gridengine",
			parser: gridengine.NewParser(),
			script: "#!/bin/bash\n#$ -N test\n#$ -l h_rt=01:00:00\necho hello",
		},
		{
			name:   "htcondor",
			parser: htcondor.NewParser(),
			script: "executable = /bin/echo\narguments = hello\nqueue",
		},
		{
			name:   "loadleveler",
			parser: loadleveler.NewParser(),
			script: "#!/bin/bash\n# @ job_name = test\n# @ wall_clock_limit = 01:00:00\n# @ queue\necho hello",
		},
	}
}

// TestAllParsersDetailedInterface verifies that all 6 parsers implement the
// DetailedParser interface and can successfully parse minimal valid input.
func TestAllParsersDetailedInterface(t *testing.T) {
	for _, tc := range allDetailedParsers() {
		t.Run(tc.name, func(t *testing.T) {
			// Type-assert to DetailedParser interface
			dp, ok := tc.parser.(parser.DetailedParser)
			require.True(t, ok, "%s parser should implement DetailedParser", tc.name)

			// Call ParseDetailed with minimal valid script
			result, err := dp.ParseDetailed(strings.NewReader(tc.script))
			require.NoError(t, err, "%s ParseDetailed should not return error", tc.name)
			require.NotNil(t, result, "%s ParseDetailed should return non-nil result", tc.name)
			require.NotNil(t, result.Spec, "%s result.Spec should be non-nil", tc.name)
			require.NotNil(t, result.Coverage, "%s result.Coverage should be non-nil", tc.name)

			// No error-severity diagnostics for valid input
			assert.Empty(t, result.Errors(), "%s should have no errors for valid input", tc.name)

			// FieldOrigin should be nil when source tracking is not enabled
			assert.Nil(t, result.FieldOrigin, "%s FieldOrigin should be nil without WithSourceTracking", tc.name)

			// Verify source scheduler is set correctly
			assert.Equal(t, tc.name, result.Spec.SourceScheduler,
				"%s SourceScheduler should match parser name", tc.name)
		})
	}
}

// TestAllParsersSourceTrackingOptIn verifies that source tracking is truly opt-in:
// - Without WithSourceTracking: FieldOrigin is nil
// - With WithSourceTracking: FieldOrigin is non-nil and populated
func TestAllParsersSourceTrackingOptIn(t *testing.T) {
	for _, tc := range allDetailedParsers() {
		t.Run(tc.name+"_without_tracking", func(t *testing.T) {
			result, err := tc.parser.ParseDetailed(strings.NewReader(tc.script))
			require.NoError(t, err)
			require.NotNil(t, result)

			// FieldOrigin should be nil without WithSourceTracking
			assert.Nil(t, result.FieldOrigin,
				"%s: FieldOrigin should be nil without WithSourceTracking", tc.name)
		})

		t.Run(tc.name+"_with_tracking", func(t *testing.T) {
			result, err := tc.parser.ParseDetailed(
				strings.NewReader(tc.script),
				parser.WithSourceTracking(),
			)
			require.NoError(t, err)
			require.NotNil(t, result)

			// FieldOrigin should be non-nil with WithSourceTracking
			assert.NotNil(t, result.FieldOrigin,
				"%s: FieldOrigin should be non-nil with WithSourceTracking", tc.name)

			// FieldOrigin should have at least one entry (the job name or similar field)
			assert.NotEmpty(t, result.FieldOrigin,
				"%s: FieldOrigin should have entries when source tracking is enabled", tc.name)
		})
	}
}

// TestAllParsersCoverageTracking verifies that all parsers populate coverage data.
func TestAllParsersCoverageTracking(t *testing.T) {
	for _, tc := range allDetailedParsers() {
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.parser.ParseDetailed(strings.NewReader(tc.script))
			require.NoError(t, err)
			require.NotNil(t, result)
			require.NotNil(t, result.Coverage)

			// Coverage.Fields should have entries
			assert.NotEmpty(t, result.Coverage.Fields,
				"%s: Coverage.Fields should track parsed fields", tc.name)

			// Check that at least some fields are FieldSuccess
			hasSuccess := false
			for _, status := range result.Coverage.Fields {
				if status == ir.FieldSuccess {
					hasSuccess = true
					break
				}
			}
			assert.True(t, hasSuccess,
				"%s: should have at least one successfully parsed field", tc.name)
		})
	}
}

// TestAllParsersErrorRecovery verifies that all parsers produce partial results
// on malformed input rather than failing completely.
func TestAllParsersErrorRecovery(t *testing.T) {
	malformedScripts := map[string]string{
		"slurm":       "#!/bin/bash\n#SBATCH --job-name=test\n#SBATCH --nodes=not_a_number\n#SBATCH --time=01:00:00\necho hello",
		"pbs":         "#!/bin/bash\n#PBS -N test\n#PBS -l nodes=not_a_number\n#PBS -l walltime=01:00:00\necho hello",
		"lsf":         "#!/bin/bash\n#BSUB -J test\n#BSUB -n not_a_number\n#BSUB -W 1:00\necho hello",
		"gridengine":  "#!/bin/bash\n#$ -N test\n#$ -pe smp not_a_number\n#$ -l h_rt=01:00:00\necho hello",
		"htcondor":    "executable = /bin/echo\nrequest_cpus = not_a_number\nqueue",
		"loadleveler": "#!/bin/bash\n# @ job_name = test\n# @ node = not_a_number\n# @ wall_clock_limit = 01:00:00\n# @ queue\necho hello",
	}

	for _, tc := range allDetailedParsers() {
		t.Run(tc.name, func(t *testing.T) {
			malformed, ok := malformedScripts[tc.name]
			require.True(t, ok, "missing malformed script for %s", tc.name)

			result, err := tc.parser.ParseDetailed(strings.NewReader(malformed))
			require.NoError(t, err, "%s: ParseDetailed should not return fatal error on malformed input", tc.name)
			require.NotNil(t, result, "%s: should return partial result", tc.name)
			require.NotNil(t, result.Spec, "%s: partial Spec should be non-nil", tc.name)

			// Should have error diagnostics for the malformed value
			assert.NotEmpty(t, result.Errors(),
				"%s: should have error diagnostics for malformed value", tc.name)

			// But the job name should still be parsed (partial result)
			if tc.name != "htcondor" {
				assert.Equal(t, "test", result.Spec.JobName,
					"%s: job name should be parsed despite other errors", tc.name)
			}
		})
	}
}

// TestAllParsersParseBackwardCompat verifies that Parse() still works correctly
// for all parsers after the refactor to delegate to ParseDetailed.
func TestAllParsersParseBackwardCompat(t *testing.T) {
	for _, tc := range allDetailedParsers() {
		t.Run(tc.name, func(t *testing.T) {
			// Use the Parser interface (not DetailedParser)
			p := tc.parser.(parser.Parser)
			spec, err := p.Parse(strings.NewReader(tc.script))
			require.NoError(t, err, "%s: Parse() should not error on valid input", tc.name)
			require.NotNil(t, spec, "%s: Parse() should return non-nil spec", tc.name)
			assert.Equal(t, tc.name, spec.SourceScheduler)
		})
	}
}

// TestAllParsersCrossSchedulerDetection verifies that comment-prefix parsers
// detect directives from other schedulers and emit Info diagnostics.
func TestAllParsersCrossSchedulerDetection(t *testing.T) {
	// Only test parsers that use comment-prefix directives (not HTCondor)
	crossScripts := map[string]struct {
		script         string
		otherScheduler string
	}{
		"slurm": {
			script:         "#!/bin/bash\n#SBATCH --job-name=test\n#PBS -N other\n#SBATCH --time=01:00:00\necho hello",
			otherScheduler: "PBS",
		},
		"pbs": {
			script:         "#!/bin/bash\n#PBS -N test\n#SBATCH --job-name=other\n#PBS -l walltime=01:00:00\necho hello",
			otherScheduler: "Slurm",
		},
		"lsf": {
			script:         "#!/bin/bash\n#BSUB -J test\n#PBS -N other\n#BSUB -W 1:00\necho hello",
			otherScheduler: "PBS",
		},
		"gridengine": {
			script:         "#!/bin/bash\n#$ -N test\n#SBATCH --job-name=other\n#$ -l h_rt=01:00:00\necho hello",
			otherScheduler: "Slurm",
		},
		"loadleveler": {
			script:         "#!/bin/bash\n# @ job_name = test\n#SBATCH --job-name=other\n# @ wall_clock_limit = 01:00:00\n# @ queue\necho hello",
			otherScheduler: "Slurm",
		},
	}

	for _, tc := range allDetailedParsers() {
		cs, ok := crossScripts[tc.name]
		if !ok {
			continue // Skip HTCondor (no comment-prefix detection)
		}
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.parser.ParseDetailed(strings.NewReader(cs.script))
			require.NoError(t, err)
			require.NotNil(t, result)

			// Should have at least one Info diagnostic about cross-scheduler detection
			infos := result.Info()
			assert.NotEmpty(t, infos,
				"%s: should detect cross-scheduler directives", tc.name)

			// Check that the info message mentions the other scheduler
			found := false
			for _, info := range infos {
				if strings.Contains(info.Message, cs.otherScheduler) {
					found = true
					break
				}
			}
			assert.True(t, found,
				"%s: should mention %s in cross-scheduler diagnostic", tc.name, cs.otherScheduler)
		})
	}
}
