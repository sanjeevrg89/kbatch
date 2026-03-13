package slurm

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseDetailed_DetectedVars(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=2

echo "Job ID: $SLURM_JOB_ID"
echo "Job Name: $SLURM_JOB_NAME"
hostname
`

	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script))
	require.NoError(t, err)

	spec := result.Spec
	require.NotNil(t, spec)
	assert.GreaterOrEqual(t, len(spec.DetectedVars), 2, "should detect at least SLURM_JOB_ID and SLURM_JOB_NAME")

	// Find SLURM_JOB_ID
	var foundJobID, foundJobName bool
	for _, dv := range spec.DetectedVars {
		switch dv.Name {
		case "SLURM_JOB_ID":
			foundJobID = true
			assert.Equal(t, "job_id", dv.Canonical)
			assert.Equal(t, "runtime", dv.Class)
			assert.Equal(t, "slurm", dv.Scheduler)
			assert.Greater(t, dv.Line, 0, "line should be 1-based")
			assert.Greater(t, dv.Column, 0, "column should be 1-based")
		case "SLURM_JOB_NAME":
			foundJobName = true
			assert.Equal(t, "job_name", dv.Canonical)
			assert.Equal(t, "derivable", dv.Class)
			assert.Equal(t, "slurm", dv.Scheduler)
		}
	}

	assert.True(t, foundJobID, "should detect SLURM_JOB_ID")
	assert.True(t, foundJobName, "should detect SLURM_JOB_NAME")
}

func TestParseDetailed_DetectedVars_SingleQuoted(t *testing.T) {
	// Variables inside single quotes should NOT be detected.
	script := `#!/bin/bash
#SBATCH --job-name=test

echo '$SLURM_JOB_ID'
echo "$SLURM_JOB_NAME"
`

	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script))
	require.NoError(t, err)

	spec := result.Spec
	// SLURM_JOB_ID inside single quotes should be skipped.
	// Only SLURM_JOB_NAME in double quotes should be detected.
	assert.Len(t, spec.DetectedVars, 1)
	assert.Equal(t, "SLURM_JOB_NAME", spec.DetectedVars[0].Name)
}

func TestParseDetailed_DetectedVars_Empty(t *testing.T) {
	// A script with no scheduler variables should have nil DetectedVars (omitempty).
	script := `#!/bin/bash
#SBATCH --job-name=test

echo "Hello world"
`

	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script))
	require.NoError(t, err)

	spec := result.Spec
	assert.Empty(t, spec.DetectedVars, "no scheduler vars should result in empty DetectedVars")
}

func TestParse_DetectedVars_BackwardCompat(t *testing.T) {
	// Parse (not ParseDetailed) should also populate DetectedVars.
	script := `#!/bin/bash
#SBATCH --job-name=test

echo $SLURM_JOB_ID
`

	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	require.NoError(t, err)
	require.NotNil(t, spec)
	assert.Len(t, spec.DetectedVars, 1)
	assert.Equal(t, "SLURM_JOB_ID", spec.DetectedVars[0].Name)
}
