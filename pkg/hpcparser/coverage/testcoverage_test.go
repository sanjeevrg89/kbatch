package coverage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScanTestCoverage_DirectiveAndFieldFound(t *testing.T) {
	dir := t.TempDir()

	// Create a test file containing both directive string and field assertion
	testContent := `package slurm_test

func TestParseMemory(t *testing.T) {
	input := "#SBATCH --mem=4G"
	job, err := Parse(input)
	require.NoError(t, err)
	assert.Equal(t, "4G", job.Resources.Memory)
}
`
	err := os.WriteFile(filepath.Join(dir, "parser_test.go"), []byte(testContent), 0644)
	require.NoError(t, err)

	entries := []DirectiveCoverage{
		{
			Directive: "--mem",
			Aliases:   []string{"--mem-per-cpu"},
			Status:    StatusSupported,
			MapsTo:    "JobSpec.Resources.Memory",
		},
	}

	result := ScanTestCoverage(dir, entries, "slurm")
	require.Len(t, result, 1)
	assert.True(t, result[0].Tested, "should be tested when both directive and field assertion found")
}

func TestScanTestCoverage_DirectiveOnlyNoFieldAssertion(t *testing.T) {
	dir := t.TempDir()

	// Test file has directive but no field assertion for Memory
	testContent := `package slurm_test

func TestParseSomething(t *testing.T) {
	input := "#SBATCH --mem=4G"
	_, err := Parse(input)
	require.NoError(t, err)
	// no assertion on Memory field
}
`
	err := os.WriteFile(filepath.Join(dir, "parser_test.go"), []byte(testContent), 0644)
	require.NoError(t, err)

	entries := []DirectiveCoverage{
		{
			Directive: "--mem",
			Status:    StatusSupported,
			MapsTo:    "JobSpec.Resources.Memory",
		},
	}

	result := ScanTestCoverage(dir, entries, "slurm")
	require.Len(t, result, 1)
	assert.False(t, result[0].Tested, "should not be tested when field assertion missing")
}

func TestScanTestCoverage_NoDirectiveFound(t *testing.T) {
	dir := t.TempDir()

	// Test file has no reference to the directive
	testContent := `package slurm_test

func TestParseOther(t *testing.T) {
	input := "#SBATCH --nodes=2"
	job, err := Parse(input)
	require.NoError(t, err)
	assert.Equal(t, 2, job.Resources.NodeCount)
}
`
	err := os.WriteFile(filepath.Join(dir, "parser_test.go"), []byte(testContent), 0644)
	require.NoError(t, err)

	entries := []DirectiveCoverage{
		{
			Directive: "--mem",
			Status:    StatusSupported,
			MapsTo:    "JobSpec.Resources.Memory",
		},
	}

	result := ScanTestCoverage(dir, entries, "slurm")
	require.Len(t, result, 1)
	assert.False(t, result[0].Tested, "should not be tested when directive not found")
}

func TestScanTestCoverage_UnsupportedSkipped(t *testing.T) {
	dir := t.TempDir()

	// Even if content matches, unsupported entries should be skipped
	testContent := `package slurm_test

func TestUnsupported(t *testing.T) {
	input := "#SBATCH --unknown-flag"
	// references unknown-flag and some field
}
`
	err := os.WriteFile(filepath.Join(dir, "parser_test.go"), []byte(testContent), 0644)
	require.NoError(t, err)

	entries := []DirectiveCoverage{
		{
			Directive: "--unknown-flag",
			Status:    StatusUnsupported,
			MapsTo:    "",
		},
	}

	result := ScanTestCoverage(dir, entries, "slurm")
	require.Len(t, result, 1)
	assert.False(t, result[0].Tested, "unsupported entries should not be marked tested")
}

func TestScanTestCoverage_AliasMatch(t *testing.T) {
	dir := t.TempDir()

	// Test file uses alias -N instead of --nodes
	testContent := `package slurm_test

func TestNodeCount(t *testing.T) {
	input := "#SBATCH -N 4"
	job, err := Parse(input)
	require.NoError(t, err)
	assert.Equal(t, 4, job.Resources.NodeCount)
}
`
	err := os.WriteFile(filepath.Join(dir, "parser_test.go"), []byte(testContent), 0644)
	require.NoError(t, err)

	entries := []DirectiveCoverage{
		{
			Directive: "--nodes",
			Aliases:   []string{"-N"},
			Status:    StatusSupported,
			MapsTo:    "JobSpec.Resources.NodeCount",
		},
	}

	result := ScanTestCoverage(dir, entries, "slurm")
	require.Len(t, result, 1)
	assert.True(t, result[0].Tested, "should be tested when alias matches")
}

func TestScanTestCoverage_TestdataFiles(t *testing.T) {
	dir := t.TempDir()

	// Create testdata subdirectory with a script file
	testdataDir := filepath.Join(dir, "testdata")
	require.NoError(t, os.MkdirAll(testdataDir, 0755))

	scriptContent := `#!/bin/bash
#SBATCH --mem=8G
echo "test job"
`
	err := os.WriteFile(filepath.Join(testdataDir, "basic.sh"), []byte(scriptContent), 0644)
	require.NoError(t, err)

	// Also need a test file with field assertion
	testContent := `package slurm_test

func TestMemoryParsing(t *testing.T) {
	assert.Equal(t, "8G", job.Resources.Memory)
}
`
	err = os.WriteFile(filepath.Join(dir, "parser_test.go"), []byte(testContent), 0644)
	require.NoError(t, err)

	entries := []DirectiveCoverage{
		{
			Directive: "--mem",
			Status:    StatusSupported,
			MapsTo:    "JobSpec.Resources.Memory",
		},
	}

	result := ScanTestCoverage(dir, entries, "slurm")
	require.Len(t, result, 1)
	assert.True(t, result[0].Tested, "should detect directive in testdata .sh files")
}

func TestScanTestCoverage_CaseInsensitive(t *testing.T) {
	dir := t.TempDir()

	testContent := `package test

func TestJob(t *testing.T) {
	input := "#SBATCH --MEM=4G"
	assert.Equal(t, "4G", job.Resources.Memory)
}
`
	err := os.WriteFile(filepath.Join(dir, "test_test.go"), []byte(testContent), 0644)
	require.NoError(t, err)

	entries := []DirectiveCoverage{
		{
			Directive: "--mem",
			Status:    StatusSupported,
			MapsTo:    "JobSpec.Resources.Memory",
		},
	}

	result := ScanTestCoverage(dir, entries, "slurm")
	require.Len(t, result, 1)
	assert.True(t, result[0].Tested, "case-insensitive directive matching should work")
}

func TestScanTestCoverage_PreservesOriginal(t *testing.T) {
	dir := t.TempDir()

	entries := []DirectiveCoverage{
		{
			Directive: "--mem",
			Status:    StatusSupported,
			MapsTo:    "JobSpec.Resources.Memory",
			Tested:    false,
		},
	}

	result := ScanTestCoverage(dir, entries, "slurm")

	// Original should not be modified
	assert.False(t, entries[0].Tested, "original entries should not be modified")
	// Result is a copy
	assert.False(t, result[0].Tested, "no test files means not tested")
}

func TestDirectiveInContent(t *testing.T) {
	content := `some text with --mem=4G and other things`

	assert.True(t, directiveInContent("--mem", nil, content))
	assert.False(t, directiveInContent("--nodes", nil, content))
	assert.True(t, directiveInContent("--nodes", []string{"-N", "--mem"}, content))
}

func TestFieldAssertedInContent(t *testing.T) {
	content := `.Memory = "4G"
NodeCount: 2
"queue" is set`

	assert.True(t, fieldAssertedInContent("JobSpec.Resources.Memory", content))
	assert.True(t, fieldAssertedInContent("JobSpec.Resources.NodeCount", content))
	assert.True(t, fieldAssertedInContent("JobSpec.Queue", content))
	assert.False(t, fieldAssertedInContent("JobSpec.Walltime", content))
}
