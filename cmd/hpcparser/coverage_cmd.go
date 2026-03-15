package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
	"github.com/spf13/cobra"
)

// Flags for coverage command
var (
	covScheduler string
	covStatus    string
	covFormat    string
	covVerify    bool
	covConcept   string
)

// coverageCmd is the top-level coverage subcommand.
var coverageCmd = &cobra.Command{
	Use:   "coverage",
	Short: "Directive coverage reporting tools",
	Long: `Report directive coverage across HPC scheduler parsers.

Shows which directives are supported, partially supported, ignored,
or unsupported by each parser, along with test coverage status.

Examples:
  hpcparser coverage                         Show all schedulers (markdown)
  hpcparser coverage --scheduler slurm       Filter to Slurm only
  hpcparser coverage --format json           Output as JSON
  hpcparser coverage --status partial,unsupported  Filter by status
  hpcparser coverage --verify                CI gate: exit non-zero if untested
  hpcparser coverage matrix                  Cross-scheduler equivalence grid
  hpcparser coverage matrix --concept memory Filter matrix by concept`,
	RunE: runCoverage,
}

// coverageMatrixCmd shows the cross-scheduler equivalence matrix.
var coverageMatrixCmd = &cobra.Command{
	Use:   "matrix",
	Short: "Show cross-scheduler equivalence matrix",
	Long: `Display a cross-scheduler equivalence matrix showing which directives
map to the same JobSpec fields across all schedulers.

Examples:
  hpcparser coverage matrix                  Full matrix (markdown)
  hpcparser coverage matrix --format json    Full matrix (JSON)
  hpcparser coverage matrix --concept memory Filter by concept name`,
	RunE: runCoverageMatrix,
}

func init() {
	coverageCmd.PersistentFlags().StringVar(&covScheduler, "scheduler", "", "Filter to specific scheduler")
	coverageCmd.PersistentFlags().StringVar(&covStatus, "status", "", "Comma-separated status filter (supported,partial,ignored,unsupported)")
	coverageCmd.PersistentFlags().StringVar(&covFormat, "format", "markdown", "Output format: markdown or json")
	coverageCmd.Flags().BoolVar(&covVerify, "verify", false, "CI gate mode: exit non-zero if untested directives exist")

	coverageMatrixCmd.Flags().StringVar(&covConcept, "concept", "", "Filter by concept name (case-insensitive substring match)")

	coverageCmd.AddCommand(coverageMatrixCmd)
}

// runCoverage implements the default coverage command showing per-scheduler
// directive tables with optional filtering and verify mode.
func runCoverage(cmd *cobra.Command, args []string) error {
	reg := schedulers.NewDefaultCoverageRegistry()
	projectRoot := findProjectRoot()

	// Determine which schedulers to show
	var schedulerNames []string
	if covScheduler != "" {
		name := strings.ToLower(covScheduler)
		if _, ok := reg.Get(name); !ok {
			return fmt.Errorf("unknown scheduler: %q (available: %s)", covScheduler, strings.Join(reg.List(), ", "))
		}
		schedulerNames = []string{name}
	} else {
		schedulerNames = reg.List()
	}

	// Parse status filter
	var statusFilter map[coverage.CoverageStatus]bool
	if covStatus != "" {
		statusFilter = make(map[coverage.CoverageStatus]bool)
		for _, s := range strings.Split(covStatus, ",") {
			st := coverage.CoverageStatus(strings.TrimSpace(strings.ToLower(s)))
			switch st {
			case coverage.StatusSupported, coverage.StatusPartial,
				coverage.StatusIgnored, coverage.StatusUnsupported:
				statusFilter[st] = true
			default:
				return fmt.Errorf("unknown status: %q (valid: supported, partial, ignored, unsupported)", s)
			}
		}
	}

	// Collect per-scheduler entries
	type perScheduler struct {
		Name    string
		Entries []coverage.DirectiveCoverage
	}
	var all []perScheduler

	for _, name := range schedulerNames {
		reporter, _ := reg.Get(name)
		entries := reporter.Coverage()

		// Scan test coverage
		entries = coverage.ScanTestCoverage(projectRoot, entries, name)

		// Apply status filter
		if statusFilter != nil {
			var filtered []coverage.DirectiveCoverage
			for _, e := range entries {
				if statusFilter[e.Status] {
					filtered = append(filtered, e)
				}
			}
			entries = filtered
		}

		all = append(all, perScheduler{Name: name, Entries: entries})
	}

	// Format output
	switch strings.ToLower(covFormat) {
	case "json":
		type jsonOutput struct {
			Scheduler  string                       `json:"scheduler"`
			Directives []coverage.DirectiveCoverage `json:"directives"`
			Summary    coverageSummary              `json:"summary"`
		}

		var outputs []jsonOutput
		for _, s := range all {
			outputs = append(outputs, jsonOutput{
				Scheduler:  s.Name,
				Directives: s.Entries,
				Summary:    computeCoverageSummary(s.Entries),
			})
		}

		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if len(outputs) == 1 {
			if err := enc.Encode(outputs[0]); err != nil {
				return err
			}
		} else {
			if err := enc.Encode(outputs); err != nil {
				return err
			}
		}

	case "markdown", "md":
		for _, s := range all {
			fmt.Print(coverage.FormatMarkdown(s.Name, s.Entries))
			fmt.Println()
		}
		// Print summary
		summaryData := make(map[string][]coverage.DirectiveCoverage, len(all))
		for _, s := range all {
			summaryData[s.Name] = s.Entries
		}
		fmt.Print(coverage.FormatSummary(summaryData))

	default:
		return fmt.Errorf("unknown format: %q (valid: markdown, json)", covFormat)
	}

	// Verify mode: check for untested supported/partial directives
	if covVerify {
		var gaps []string
		for _, s := range all {
			for _, e := range s.Entries {
				if (e.Status == coverage.StatusSupported || e.Status == coverage.StatusPartial) && !e.Tested {
					gaps = append(gaps, fmt.Sprintf("  %s: %s (%s)", s.Name, e.Directive, e.Status))
				}
			}
		}
		if len(gaps) > 0 {
			fmt.Fprintf(os.Stderr, "\nVerification FAILED: %d untested directives:\n", len(gaps))
			for _, g := range gaps {
				fmt.Fprintln(os.Stderr, g)
			}
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "\nVerification PASSED: all supported/partial directives have tests")
	}

	return nil
}

// coverageSummary holds aggregate counts for JSON output.
type coverageSummary struct {
	Supported   int `json:"supported"`
	Partial     int `json:"partial"`
	Ignored     int `json:"ignored"`
	Unsupported int `json:"unsupported"`
	Total       int `json:"total"`
	Tested      int `json:"tested"`
	Testable    int `json:"testable"`
}

// computeCoverageSummary calculates aggregate statistics from directive entries.
func computeCoverageSummary(entries []coverage.DirectiveCoverage) coverageSummary {
	var s coverageSummary
	s.Total = len(entries)
	for _, e := range entries {
		switch e.Status {
		case coverage.StatusSupported:
			s.Supported++
		case coverage.StatusPartial:
			s.Partial++
		case coverage.StatusIgnored:
			s.Ignored++
		case coverage.StatusUnsupported:
			s.Unsupported++
		}
		if e.Status == coverage.StatusSupported || e.Status == coverage.StatusPartial {
			s.Testable++
			if e.Tested {
				s.Tested++
			}
		}
	}
	return s
}

// runCoverageMatrix implements the matrix subcommand showing cross-scheduler
// equivalence grid.
func runCoverageMatrix(cmd *cobra.Command, args []string) error {
	reg := schedulers.NewDefaultCoverageRegistry()
	data := reg.All()

	matrix := coverage.BuildEquivalenceMatrix(data)

	// Apply concept filter
	if covConcept != "" {
		filter := strings.ToLower(covConcept)
		var filtered []coverage.ConceptEntry
		for _, c := range matrix.Concepts {
			if strings.Contains(strings.ToLower(c.Concept), filter) {
				filtered = append(filtered, c)
			}
		}
		matrix.Concepts = filtered
	}

	switch strings.ToLower(covFormat) {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(matrix)
	case "markdown", "md":
		fmt.Print(coverage.FormatMatrixMarkdown(matrix))
		return nil
	default:
		return fmt.Errorf("unknown format: %q (valid: markdown, json)", covFormat)
	}
}

// findProjectRoot walks up from the current working directory looking for go.mod.
func findProjectRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "."
		}
		dir = parent
	}
}
