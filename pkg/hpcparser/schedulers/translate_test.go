package schedulers_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
)

// TestTranslateSlurmArrayToPBS verifies Phase 24 success criterion 1:
// Slurm array with throttle (%N) translates to PBS -J with a throttle
// diagnostic (PBS does not support array throttle natively).
func TestTranslateSlurmArrayToPBS(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=array-job
#SBATCH --array=1-10%4
#SBATCH --ntasks=1
echo "task $SLURM_ARRAY_TASK_ID"
`
	result, err := schedulers.Translate("slurm", "pbs", strings.NewReader(script))
	require.NoError(t, err, "Translate should succeed")
	require.NotNil(t, result)

	// Range should be preserved as #PBS -J 1-10
	assert.Contains(t, result.Script, "#PBS -J", "PBS output should contain -J array directive")
	assert.Contains(t, result.Script, "1-10", "PBS output should preserve array range 1-10")

	// Throttle diagnostic must be present
	var throttleDiag *ir.ParseDiagnostic
	for i := range result.Diagnostics {
		if strings.Contains(result.Diagnostics[i].Field, "Throttle") ||
			strings.Contains(result.Diagnostics[i].Message, "throttle") {
			throttleDiag = &result.Diagnostics[i]
			break
		}
	}
	require.NotNil(t, throttleDiag, "Expected a throttle diagnostic; got diagnostics: %v", result.Diagnostics)
	assert.Equal(t, ir.SeverityWarning, throttleDiag.Severity, "Throttle diagnostic should be a warning")
}

// TestTranslateLSFOrDepToSlurm verifies Phase 24 success criterion 2:
// An LSF script with an OR dependency expression translates to Slurm with
// a diagnostic warning that OR deps are not natively supported.
func TestTranslateLSFOrDepToSlurm(t *testing.T) {
	script := `#!/bin/bash
#BSUB -J or-dep-job
#BSUB -n 4
#BSUB -w "done(job1) || done(job2)"
echo "running after job1 OR job2"
`
	result, err := schedulers.Translate("lsf", "slurm", strings.NewReader(script))
	require.NoError(t, err, "Translate should succeed")
	require.NotNil(t, result)

	// OR-dep diagnostic must be present
	var orDiag *ir.ParseDiagnostic
	for i := range result.Diagnostics {
		if strings.Contains(strings.ToLower(result.Diagnostics[i].Message), "or") {
			orDiag = &result.Diagnostics[i]
			break
		}
	}
	require.NotNil(t, orDiag, "Expected an OR-dependency diagnostic; got diagnostics: %v", result.Diagnostics)
	assert.Equal(t, ir.SeverityWarning, orDiag.Severity, "OR-dep diagnostic should be a warning")
}

// TestTranslateLosslessSlurmToSGE verifies that a Slurm array with throttle
// translates to SGE (which supports -tc natively) with zero diagnostics.
func TestTranslateLosslessSlurmToSGE(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=lossless-job
#SBATCH --array=1-100:2%8
echo "task $SLURM_ARRAY_TASK_ID"
`
	result, err := schedulers.Translate("slurm", "gridengine", strings.NewReader(script))
	require.NoError(t, err, "Translate should succeed")
	require.NotNil(t, result)

	// SGE supports throttle via -tc; no diagnostics expected
	assert.Empty(t, result.Diagnostics, "Expected no lossy-translation diagnostics for Slurm→SGE with throttle")

	// SGE output should have -t for the array range and -tc for throttle
	assert.Contains(t, result.Script, "-t", "SGE output should contain -t array directive")
	assert.Contains(t, result.Script, "-tc", "SGE output should contain -tc throttle directive")
}

// TestTranslateInvalidSourceScheduler verifies that an unregistered source
// scheduler causes Translate to return an error.
func TestTranslateInvalidSourceScheduler(t *testing.T) {
	script := `#!/bin/bash
echo hello
`
	_, err := schedulers.Translate("unknown-scheduler", "slurm", strings.NewReader(script))
	require.Error(t, err, "Expected error for unknown source scheduler")
	assert.Contains(t, err.Error(), "parse unknown-scheduler", "Error should mention the source scheduler")
}

// TestTranslateInvalidTargetScheduler verifies that an unregistered target
// scheduler causes Translate to return an error.
func TestTranslateInvalidTargetScheduler(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=myjob
echo hello
`
	_, err := schedulers.Translate("slurm", "unknown-target", strings.NewReader(script))
	require.Error(t, err, "Expected error for unknown target scheduler")
	assert.Contains(t, err.Error(), "generate unknown-target", "Error should mention the target scheduler")
}

// TestTranslateStrictMode verifies that strict mode turns a lossy-translation
// diagnostic (throttle loss Slurm→PBS) into a hard error.
func TestTranslateStrictMode(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --array=1-10%4
echo hello
`
	_, err := schedulers.Translate("slurm", "pbs", strings.NewReader(script), generator.WithStrict())
	require.Error(t, err, "Expected error in strict mode when throttle cannot be translated")
	assert.Contains(t, err.Error(), "generate pbs", "Error should reference the generation step")
}
