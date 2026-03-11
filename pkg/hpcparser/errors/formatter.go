package errors

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// ANSI color constants for terminal output.
const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
	colorCyan   = "\033[36m"
	colorBold   = "\033[1m"
	colorGray   = "\033[90m"
)

// SeverityColor returns the ANSI color prefix for a severity level.
// Returns empty string when useColor is false.
func SeverityColor(s ir.Severity, useColor bool) string {
	if !useColor {
		return ""
	}
	switch s {
	case ir.SeverityError:
		return colorBold + colorRed
	case ir.SeverityWarning:
		return colorBold + colorYellow
	case ir.SeverityInfo:
		return colorBold + colorCyan
	default:
		return ""
	}
}

// FormatRich produces compiler-style diagnostic output with source lines and caret underlines.
// Each diagnostic shows: location, severity, message, source line, caret markers, and suggestion.
// When useColor is true, severity labels and carets are colorized with ANSI escapes.
func FormatRich(result *ir.ParseResult, sourceLines []string, filename string, useColor bool) string {
	if result == nil || len(result.Diagnostics) == 0 {
		return ""
	}

	// Sort diagnostics by line number for stable output.
	diags := make([]ir.ParseDiagnostic, len(result.Diagnostics))
	copy(diags, result.Diagnostics)
	sort.Slice(diags, func(i, j int) bool {
		return diags[i].Location.Line < diags[j].Location.Line
	})

	var b strings.Builder
	reset := ""
	if useColor {
		reset = colorReset
	}

	for i, d := range diags {
		if i > 0 {
			b.WriteString("\n")
		}

		// Line 1: location: severity: message
		sevColor := SeverityColor(d.Severity, useColor)
		line := d.Location.Line
		col := d.Location.Column
		if col == 0 {
			col = 1
		}
		fmt.Fprintf(&b, "%s:%d:%d: %s%s%s: %s\n",
			filename, line, col, sevColor, d.Severity.String(), reset, d.Message)

		// Line 2: source line (if available)
		if sourceLines != nil && line > 0 && line <= len(sourceLines) {
			lineNum := fmt.Sprintf("%d", line)
			padding := strings.Repeat(" ", len(lineNum))
			fmt.Fprintf(&b, " %s | %s\n", lineNum, sourceLines[line-1])

			// Line 3: caret underline
			startCol := d.Location.Column
			endCol := d.Location.EndColumn
			if startCol <= 0 {
				startCol = 1
			}
			if endCol <= startCol {
				endCol = startCol + 1
			}
			caretPad := strings.Repeat(" ", startCol-1)
			carets := strings.Repeat("^", endCol-startCol)
			fmt.Fprintf(&b, " %s | %s%s%s%s\n", padding, caretPad, sevColor, carets, reset)
		}

		// Line 4: suggestion (if present)
		if d.Suggestion != "" {
			lineNum := fmt.Sprintf("%d", line)
			padding := strings.Repeat(" ", len(lineNum))
			gray := ""
			grayReset := ""
			if useColor {
				gray = colorGray
				grayReset = colorReset
			}
			fmt.Fprintf(&b, " %s = %shelp:%s %s\n", padding, gray, grayReset, d.Suggestion)
		}
	}

	// Summary line.
	errCount, warnCount, infoCount := 0, 0, 0
	for _, d := range diags {
		switch d.Severity {
		case ir.SeverityError:
			errCount++
		case ir.SeverityWarning:
			warnCount++
		case ir.SeverityInfo:
			infoCount++
		}
	}
	fmt.Fprintf(&b, "\n%d error(s), %d warning(s), %d info(s)\n", errCount, warnCount, infoCount)

	return b.String()
}

// FormatCompact produces one-line-per-diagnostic output in file:line:col: severity: message format.
// This format is parseable by editors (VS Code, vim quickfix, emacs compile mode).
func FormatCompact(result *ir.ParseResult, filename string) string {
	if result == nil || len(result.Diagnostics) == 0 {
		return ""
	}

	var b strings.Builder
	for _, d := range result.Diagnostics {
		col := d.Location.Column
		if col == 0 {
			col = 1
		}
		fmt.Fprintf(&b, "%s:%d:%d: %s: %s\n",
			filename, d.Location.Line, col, d.Severity.String(), d.Message)
	}
	return b.String()
}

// FormatJSON produces a JSON array of diagnostics for machine consumption.
// Returns the indented JSON string and any marshaling error.
func FormatJSON(result *ir.ParseResult) (string, error) {
	if result == nil {
		return "[]", nil
	}
	diags := result.Diagnostics
	if diags == nil {
		diags = []ir.ParseDiagnostic{}
	}
	data, err := json.MarshalIndent(diags, "", "  ")
	if err != nil {
		return "", fmt.Errorf("formatting diagnostics as JSON: %w", err)
	}
	return string(data), nil
}
