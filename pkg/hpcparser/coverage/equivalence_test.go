package coverage

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildEquivalenceMatrix_SharedMapsTo(t *testing.T) {
	data := map[string][]DirectiveCoverage{
		"slurm": {
			{Directive: "--mem", Status: StatusSupported, MapsTo: "JobSpec.Resources.Memory"},
			{Directive: "--time", Status: StatusSupported, MapsTo: "JobSpec.Walltime"},
			{Directive: "--job-name", Status: StatusSupported, MapsTo: "JobSpec.Name"},
		},
		"pbs": {
			{Directive: "-l mem", Status: StatusSupported, MapsTo: "JobSpec.Resources.Memory"},
			{Directive: "-l walltime", Status: StatusSupported, MapsTo: "JobSpec.Walltime"},
			{Directive: "-N", Status: StatusSupported, MapsTo: "JobSpec.Name"},
		},
	}

	matrix := BuildEquivalenceMatrix(data)
	require.NotNil(t, matrix)

	// 3 shared concepts
	assert.Len(t, matrix.Concepts, 3)

	// Schedulers sorted
	assert.Equal(t, []string{"pbs", "slurm"}, matrix.Schedulers)

	// Concepts sorted alphabetically
	assert.Equal(t, "memory", matrix.Concepts[0].Concept)
	assert.Equal(t, "name", matrix.Concepts[1].Concept)
	assert.Equal(t, "walltime", matrix.Concepts[2].Concept)

	// Memory concept has both schedulers
	mem := matrix.Concepts[0]
	assert.Equal(t, "JobSpec.Resources.Memory", mem.MapsTo)
	assert.Equal(t, []string{"--mem"}, mem.Schedulers["slurm"])
	assert.Equal(t, []string{"-l mem"}, mem.Schedulers["pbs"])
}

func TestBuildEquivalenceMatrix_UniqueDirectives(t *testing.T) {
	data := map[string][]DirectiveCoverage{
		"slurm": {
			{Directive: "--mem", Status: StatusSupported, MapsTo: "JobSpec.Resources.Memory"},
		},
		"pbs": {
			{Directive: "-l mem", Status: StatusSupported, MapsTo: "JobSpec.Resources.Memory"},
			{Directive: "-W group_list", Status: StatusSupported, MapsTo: "JobSpec.Group"},
		},
	}

	matrix := BuildEquivalenceMatrix(data)
	require.NotNil(t, matrix)

	// Group concept only in PBS
	var groupConcept *ConceptEntry
	for i := range matrix.Concepts {
		if matrix.Concepts[i].Concept == "group" {
			groupConcept = &matrix.Concepts[i]
			break
		}
	}
	require.NotNil(t, groupConcept, "group concept should exist")
	assert.Equal(t, []string{"-W group_list"}, groupConcept.Schedulers["pbs"])
	assert.Nil(t, groupConcept.Schedulers["slurm"], "slurm should have empty cell for group")
}

func TestBuildEquivalenceMatrix_MultipleDirectivesPerCell(t *testing.T) {
	data := map[string][]DirectiveCoverage{
		"pbs": {
			{Directive: "-A", Status: StatusSupported, MapsTo: "JobSpec.Account"},
			{Directive: "-P", Status: StatusSupported, MapsTo: "JobSpec.Account"},
		},
		"slurm": {
			{Directive: "--account", Status: StatusSupported, MapsTo: "JobSpec.Account"},
		},
	}

	matrix := BuildEquivalenceMatrix(data)
	require.NotNil(t, matrix)
	require.Len(t, matrix.Concepts, 1)

	acct := matrix.Concepts[0]
	assert.Equal(t, "account", acct.Concept)
	assert.Equal(t, []string{"-A", "-P"}, acct.Schedulers["pbs"])
	assert.Equal(t, []string{"--account"}, acct.Schedulers["slurm"])
}

func TestBuildEquivalenceMatrix_UnsupportedExcluded(t *testing.T) {
	data := map[string][]DirectiveCoverage{
		"slurm": {
			{Directive: "--mem", Status: StatusSupported, MapsTo: "JobSpec.Resources.Memory"},
			{Directive: "--unknown", Status: StatusUnsupported, MapsTo: ""},
		},
	}

	matrix := BuildEquivalenceMatrix(data)
	require.NotNil(t, matrix)
	assert.Len(t, matrix.Concepts, 1, "unsupported with empty MapsTo should be excluded")
	assert.Equal(t, "memory", matrix.Concepts[0].Concept)
}

func TestBuildEquivalenceMatrix_Sorting(t *testing.T) {
	data := map[string][]DirectiveCoverage{
		"zebra": {
			{Directive: "-z", Status: StatusSupported, MapsTo: "JobSpec.Walltime"},
		},
		"alpha": {
			{Directive: "-a", Status: StatusSupported, MapsTo: "JobSpec.Queue"},
			{Directive: "-b", Status: StatusSupported, MapsTo: "JobSpec.Walltime"},
		},
		"mid": {
			{Directive: "-m", Status: StatusSupported, MapsTo: "JobSpec.Name"},
		},
	}

	matrix := BuildEquivalenceMatrix(data)
	require.NotNil(t, matrix)

	// Schedulers sorted alphabetically
	assert.Equal(t, []string{"alpha", "mid", "zebra"}, matrix.Schedulers)

	// Concepts sorted alphabetically
	assert.Equal(t, "name", matrix.Concepts[0].Concept)
	assert.Equal(t, "queue", matrix.Concepts[1].Concept)
	assert.Equal(t, "walltime", matrix.Concepts[2].Concept)
}

func TestBuildEquivalenceMatrix_EmptyInput(t *testing.T) {
	matrix := BuildEquivalenceMatrix(map[string][]DirectiveCoverage{})
	require.NotNil(t, matrix)
	assert.Empty(t, matrix.Concepts)
	assert.Empty(t, matrix.Schedulers)
}

func TestConceptFromMapsTo(t *testing.T) {
	tests := []struct {
		mapsTo string
		want   string
	}{
		{"JobSpec.Resources.Memory", "memory"},
		{"JobSpec.Queue", "queue"},
		{"JobSpec.Resources.NodeCount", "nodecount"},
		{"JobSpec.Name", "name"},
		{"Single", "single"},
	}

	for _, tt := range tests {
		got := conceptFromMapsTo(tt.mapsTo)
		assert.Equal(t, tt.want, got, "conceptFromMapsTo(%q)", tt.mapsTo)
	}
}
