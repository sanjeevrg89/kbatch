package coverage

import (
	"encoding/json"
	"fmt"
	"strings"
)

// summaryStats holds aggregate counts for a scheduler's directive coverage.
type summaryStats struct {
	Supported   int `json:"supported"`
	Partial     int `json:"partial"`
	Ignored     int `json:"ignored"`
	Unsupported int `json:"unsupported"`
	Total       int `json:"total"`
	Tested      int `json:"tested"`
	Testable    int `json:"testable"`
}

// coverageOutput is the JSON wrapper for scheduler coverage data.
type coverageOutput struct {
	Scheduler  string              `json:"scheduler"`
	Directives []DirectiveCoverage `json:"directives"`
	Summary    summaryStats        `json:"summary"`
}

// computeSummary calculates aggregate coverage statistics from a list of
// directive coverage entries.
func computeSummary(entries []DirectiveCoverage) summaryStats {
	var s summaryStats
	s.Total = len(entries)
	for _, e := range entries {
		switch e.Status {
		case StatusSupported:
			s.Supported++
		case StatusPartial:
			s.Partial++
		case StatusIgnored:
			s.Ignored++
		case StatusUnsupported:
			s.Unsupported++
		}
		if e.Status == StatusSupported || e.Status == StatusPartial {
			s.Testable++
			if e.Tested {
				s.Tested++
			}
		}
	}
	return s
}

// FormatMarkdown renders a per-scheduler directive coverage table in markdown.
// The table includes columns for Directive, Aliases, Status, Maps To, Tested,
// and Notes.
func FormatMarkdown(scheduler string, entries []DirectiveCoverage) string {
	var b strings.Builder

	b.WriteString(fmt.Sprintf("## %s Directive Coverage\n\n", scheduler))
	b.WriteString("| Directive | Aliases | Status | Maps To | Tested | Notes |\n")
	b.WriteString("|-----------|---------|--------|---------|--------|-------|\n")

	for _, e := range entries {
		aliases := "-"
		if len(e.Aliases) > 0 {
			aliases = strings.Join(e.Aliases, ", ")
		}

		tested := "no"
		if e.Tested {
			tested = "yes"
		}

		notes := "-"
		if e.Notes != "" {
			notes = e.Notes
		}

		mapsTo := e.MapsTo
		if mapsTo == "" {
			mapsTo = "-"
		}

		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n",
			e.Directive, aliases, string(e.Status), mapsTo, tested, notes))
	}

	return b.String()
}

// FormatJSON returns a pretty-printed JSON representation of the scheduler's
// coverage data, including computed summary statistics.
func FormatJSON(scheduler string, entries []DirectiveCoverage) (string, error) {
	output := coverageOutput{
		Scheduler:  scheduler,
		Directives: entries,
		Summary:    computeSummary(entries),
	}

	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal coverage JSON: %w", err)
	}

	return string(data), nil
}

// FormatMatrixMarkdown renders a cross-scheduler equivalence matrix as a
// markdown table. Each row represents a concept (derived from the MapsTo
// field), and each column shows which directive(s) that scheduler uses.
func FormatMatrixMarkdown(matrix *EquivalenceMatrix) string {
	var b strings.Builder

	b.WriteString("## Cross-Scheduler Equivalence Matrix\n\n")

	// Header row
	b.WriteString("| Concept")
	for _, s := range matrix.Schedulers {
		b.WriteString(" | ")
		b.WriteString(s)
	}
	b.WriteString(" |\n")

	// Separator row
	b.WriteString("|--------")
	for range matrix.Schedulers {
		b.WriteString("|--------")
	}
	b.WriteString("|\n")

	// Data rows
	for _, concept := range matrix.Concepts {
		b.WriteString(fmt.Sprintf("| %s", concept.Concept))
		for _, s := range matrix.Schedulers {
			dirs := concept.Schedulers[s]
			cell := "-"
			if len(dirs) > 0 {
				cell = strings.Join(dirs, ", ")
			}
			b.WriteString(fmt.Sprintf(" | %s", cell))
		}
		b.WriteString(" |\n")
	}

	return b.String()
}

// FormatSummary produces a multi-line text summary of coverage across all
// schedulers. Each line shows supported/total counts with percentages,
// partial and unsupported counts, and test coverage.
func FormatSummary(data map[string][]DirectiveCoverage) string {
	// Collect and sort scheduler names for deterministic output
	schedulers := make([]string, 0, len(data))
	for s := range data {
		schedulers = append(schedulers, s)
	}
	sortStrings(schedulers)

	var b strings.Builder
	for _, scheduler := range schedulers {
		entries := data[scheduler]
		stats := computeSummary(entries)

		pct := 0
		if stats.Total > 0 {
			pct = stats.Supported * 100 / stats.Total
		}

		b.WriteString(fmt.Sprintf("%s: %d/%d supported (%d%%), %d partial, %d unsupported, %d/%d tested\n",
			scheduler, stats.Supported, stats.Total, pct,
			stats.Partial, stats.Unsupported,
			stats.Tested, stats.Testable))
	}

	return b.String()
}

// sortStrings sorts a string slice in place. Extracted to avoid importing sort
// in this file since equivalence.go already handles sorted output.
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
