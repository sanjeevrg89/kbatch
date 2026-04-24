// Package coverage_test provides integration tests for the coverage package
// using the full set of registered schedulers.
package coverage_test

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEquivalenceMatrixArrayDepConsistency verifies that the EquivalenceMatrix
// correctly groups array and dependency entries as single concepts across all 6
// schedulers. This catches the split-concept scenario caused by inconsistent
// MapsTo values (e.g. mixing "JobSpec.ArrayIndex" with "JobSpec.ArraySpec").
func TestEquivalenceMatrixArrayDepConsistency(t *testing.T) {
	registry := schedulers.NewDefaultCoverageRegistry()
	require.NotNil(t, registry)

	matrix := coverage.BuildEquivalenceMatrix(registry.All())
	require.NotNil(t, matrix)

	// Index concepts by name for easy lookup.
	conceptIndex := make(map[string]coverage.ConceptEntry)
	for _, c := range matrix.Concepts {
		conceptIndex[c.Concept] = c
	}

	allSchedulers := []string{"slurm", "pbs", "lsf", "gridengine", "htcondor", "loadleveler", "symphony", "flux"}

	t.Run("arrayspec concept present exactly once", func(t *testing.T) {
		var count int
		for _, c := range matrix.Concepts {
			if c.Concept == "arrayspec" {
				count++
			}
		}
		assert.Equal(t, 1, count, "arrayspec concept must appear exactly once in the matrix")
	})

	t.Run("dependencyexpr concept present exactly once", func(t *testing.T) {
		var count int
		for _, c := range matrix.Concepts {
			if c.Concept == "dependencyexpr" {
				count++
			}
		}
		assert.Equal(t, 1, count, "dependencyexpr concept must appear exactly once in the matrix")
	})

	t.Run("arrayspec has entries for all 6 schedulers", func(t *testing.T) {
		entry, ok := conceptIndex["arrayspec"]
		require.True(t, ok, "arrayspec concept must exist in matrix")
		for _, sched := range allSchedulers {
			assert.NotEmpty(t, entry.Schedulers[sched],
				"arrayspec concept missing entry for scheduler %q", sched)
		}
	})

	t.Run("dependencyexpr has entries for all 6 schedulers", func(t *testing.T) {
		entry, ok := conceptIndex["dependencyexpr"]
		require.True(t, ok, "dependencyexpr concept must exist in matrix")
		for _, sched := range allSchedulers {
			assert.NotEmpty(t, entry.Schedulers[sched],
				"dependencyexpr concept missing entry for scheduler %q", sched)
		}
	})

	t.Run("no stale arrayindex concept", func(t *testing.T) {
		_, found := conceptIndex["arrayindex"]
		assert.False(t, found, "stale 'arrayindex' concept must not appear in matrix")
	})

	t.Run("no stale dependencies concept", func(t *testing.T) {
		_, found := conceptIndex["dependencies"]
		assert.False(t, found, "stale 'dependencies' concept must not appear in matrix")
	})
}
