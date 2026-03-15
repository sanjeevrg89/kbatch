package coverage

import (
	"encoding/json"
	"strings"
	"testing"
)

func sampleEntries() []DirectiveCoverage {
	return []DirectiveCoverage{
		{
			Directive: "--nodes",
			Aliases:   []string{"-N"},
			Status:    StatusSupported,
			MapsTo:    "JobSpec.Resources.NodeCount",
			Tested:    true,
		},
		{
			Directive: "--mem",
			Aliases:   nil,
			Status:    StatusPartial,
			MapsTo:    "JobSpec.Resources.Memory",
			Notes:     "per-node only",
			Tested:    true,
		},
		{
			Directive: "--nice",
			Status:    StatusIgnored,
			MapsTo:    "",
		},
		{
			Directive: "--bb",
			Status:    StatusUnsupported,
			MapsTo:    "",
			Notes:     "burst buffer not mapped",
		},
	}
}

func TestComputeSummary(t *testing.T) {
	stats := computeSummary(sampleEntries())

	if stats.Total != 4 {
		t.Errorf("Total = %d, want 4", stats.Total)
	}
	if stats.Supported != 1 {
		t.Errorf("Supported = %d, want 1", stats.Supported)
	}
	if stats.Partial != 1 {
		t.Errorf("Partial = %d, want 1", stats.Partial)
	}
	if stats.Ignored != 1 {
		t.Errorf("Ignored = %d, want 1", stats.Ignored)
	}
	if stats.Unsupported != 1 {
		t.Errorf("Unsupported = %d, want 1", stats.Unsupported)
	}
	if stats.Testable != 2 {
		t.Errorf("Testable = %d, want 2", stats.Testable)
	}
	if stats.Tested != 2 {
		t.Errorf("Tested = %d, want 2", stats.Tested)
	}
}

func TestComputeSummaryEmpty(t *testing.T) {
	stats := computeSummary(nil)
	if stats.Total != 0 {
		t.Errorf("Total = %d, want 0", stats.Total)
	}
}

func TestFormatMarkdown(t *testing.T) {
	entries := sampleEntries()
	result := FormatMarkdown("Slurm", entries)

	// Check title
	if !strings.Contains(result, "## Slurm Directive Coverage") {
		t.Error("missing title")
	}

	// Check header row
	if !strings.Contains(result, "| Directive | Aliases | Status | Maps To | Tested | Notes |") {
		t.Error("missing header row")
	}

	// Check separator
	if !strings.Contains(result, "|-----------|---------|--------|---------|--------|-------|") {
		t.Error("missing separator row")
	}

	// Check row count (header + separator + 4 data rows = 4 data lines with |)
	lines := strings.Split(strings.TrimSpace(result), "\n")
	// Title + blank + header + separator + 4 rows = 8
	if len(lines) != 8 {
		t.Errorf("got %d lines, want 8", len(lines))
	}

	// Check specific content
	if !strings.Contains(result, "| --nodes | -N | supported |") {
		t.Error("missing --nodes row with alias")
	}
	if !strings.Contains(result, "| --mem | - | partial |") {
		t.Error("missing --mem row with dash for empty aliases")
	}
	if !strings.Contains(result, "| yes |") {
		t.Error("missing 'yes' for tested directive")
	}
	if !strings.Contains(result, "| no |") {
		t.Error("missing 'no' for untested directive")
	}
	if !strings.Contains(result, "| per-node only |") {
		t.Error("missing notes content")
	}
	// Dash for empty notes
	if !strings.Contains(result, "| --nice | - | ignored | - | no | - |") {
		t.Error("missing --nice row with dashes for empty fields")
	}
}

func TestFormatJSON(t *testing.T) {
	entries := sampleEntries()
	result, err := FormatJSON("slurm", entries)
	if err != nil {
		t.Fatalf("FormatJSON error: %v", err)
	}

	// Verify it's valid JSON by unmarshalling
	var output coverageOutput
	if err := json.Unmarshal([]byte(result), &output); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if output.Scheduler != "slurm" {
		t.Errorf("Scheduler = %q, want %q", output.Scheduler, "slurm")
	}
	if len(output.Directives) != 4 {
		t.Errorf("Directives count = %d, want 4", len(output.Directives))
	}
	if output.Summary.Supported != 1 {
		t.Errorf("Summary.Supported = %d, want 1", output.Summary.Supported)
	}
	if output.Summary.Total != 4 {
		t.Errorf("Summary.Total = %d, want 4", output.Summary.Total)
	}
	if output.Summary.Testable != 2 {
		t.Errorf("Summary.Testable = %d, want 2", output.Summary.Testable)
	}

	// Verify pretty-printed (contains indentation)
	if !strings.Contains(result, "  ") {
		t.Error("JSON not pretty-printed")
	}
}

func TestFormatMatrixMarkdown(t *testing.T) {
	matrix := &EquivalenceMatrix{
		Schedulers: []string{"LSF", "PBS", "Slurm"},
		Concepts: []ConceptEntry{
			{
				Concept: "memory",
				MapsTo:  "JobSpec.Resources.Memory",
				Schedulers: map[string][]string{
					"Slurm": {"--mem"},
					"PBS":   {"-l mem"},
					"LSF":   {"-M"},
				},
			},
			{
				Concept: "nodecount",
				MapsTo:  "JobSpec.Resources.NodeCount",
				Schedulers: map[string][]string{
					"Slurm": {"--nodes"},
					"PBS":   {"-l nodes"},
				},
			},
		},
	}

	result := FormatMatrixMarkdown(matrix)

	// Check title
	if !strings.Contains(result, "## Cross-Scheduler Equivalence Matrix") {
		t.Error("missing title")
	}

	// Check all scheduler columns present
	for _, s := range matrix.Schedulers {
		if !strings.Contains(result, "| "+s) {
			t.Errorf("missing scheduler column: %s", s)
		}
	}

	// Check concept rows
	if !strings.Contains(result, "| memory") {
		t.Error("missing memory concept row")
	}
	if !strings.Contains(result, "| nodecount") {
		t.Error("missing nodecount concept row")
	}

	// Check dash for missing scheduler entry (LSF has no nodecount)
	lines := strings.Split(strings.TrimSpace(result), "\n")
	for _, line := range lines {
		if strings.Contains(line, "| nodecount") {
			// LSF column should show "-"
			parts := strings.Split(line, "|")
			// parts: ["", " nodecount ", " --nodes ", " -l nodes ", " - ", ""]
			// LSF is first scheduler column (index 2 in parts after concept)
			found := false
			for _, p := range parts {
				if strings.TrimSpace(p) == "-" {
					found = true
					break
				}
			}
			if !found {
				t.Error("missing dash for empty LSF nodecount cell")
			}
		}
	}

	// Check directive values present
	if !strings.Contains(result, "--mem") {
		t.Error("missing --mem directive in matrix")
	}
	if !strings.Contains(result, "-M") {
		t.Error("missing -M directive in matrix")
	}
}

func TestFormatSummary(t *testing.T) {
	data := map[string][]DirectiveCoverage{
		"Slurm": {
			{Directive: "--nodes", Status: StatusSupported, Tested: true},
			{Directive: "--mem", Status: StatusPartial, Tested: false},
			{Directive: "--nice", Status: StatusIgnored},
			{Directive: "--bb", Status: StatusUnsupported},
		},
		"PBS": {
			{Directive: "-l nodes", Status: StatusSupported, Tested: true},
			{Directive: "-q", Status: StatusSupported, Tested: true},
		},
	}

	result := FormatSummary(data)

	// Check both schedulers present (sorted alphabetically)
	if !strings.Contains(result, "PBS:") {
		t.Error("missing PBS line")
	}
	if !strings.Contains(result, "Slurm:") {
		t.Error("missing Slurm line")
	}

	// PBS should come before Slurm (alphabetical)
	pbsIdx := strings.Index(result, "PBS:")
	slurmIdx := strings.Index(result, "Slurm:")
	if pbsIdx > slurmIdx {
		t.Error("PBS should appear before Slurm (alphabetical order)")
	}

	// Check Slurm stats: 1/4 supported (25%), 1 partial, 1 unsupported, 1/2 tested
	if !strings.Contains(result, "Slurm: 1/4 supported (25%), 1 partial, 1 unsupported, 1/2 tested") {
		t.Errorf("unexpected Slurm summary line in:\n%s", result)
	}

	// Check PBS stats: 2/2 supported (100%), 0 partial, 0 unsupported, 2/2 tested
	if !strings.Contains(result, "PBS: 2/2 supported (100%), 0 partial, 0 unsupported, 2/2 tested") {
		t.Errorf("unexpected PBS summary line in:\n%s", result)
	}
}

func TestFormatSummaryEmpty(t *testing.T) {
	result := FormatSummary(map[string][]DirectiveCoverage{})
	if result != "" {
		t.Errorf("expected empty string for empty data, got %q", result)
	}
}
