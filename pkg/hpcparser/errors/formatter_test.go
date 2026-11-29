package errors

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
)

func makeTestResult() *ir.ParseResult {
	return &ir.ParseResult{
		Diagnostics: []ir.ParseDiagnostic{
			{
				Severity:   ir.SeverityError,
				Location:   ir.SourceLoc{Line: 5, Column: 10, EndColumn: 15},
				Field:      "Resources.Memory",
				RawValue:   "--mem 4G",
				Message:    "invalid memory format",
				Suggestion: "use --mem=4G",
			},
			{
				Severity: ir.SeverityWarning,
				Location: ir.SourceLoc{Line: 8, Column: 1, EndColumn: 8},
				Field:    "Unknown",
				Message:  "unknown directive --foobar",
			},
		},
	}
}

var testSourceLines = []string{
	"#!/bin/bash",
	"#SBATCH --job-name=test",
	"#SBATCH --nodes=2",
	"#SBATCH --ntasks=4",
	"#SBATCH --mem 4G",
	"#SBATCH --time=01:00:00",
	"#SBATCH --partition=gpu",
	"#SBATCH --foobar",
	"",
	"echo hello",
}

func TestFormatRich(t *testing.T) {
	result := makeTestResult()
	output := FormatRich(result, testSourceLines, "job.sh", true)

	// Should contain file:line:col header.
	if !strings.Contains(output, "job.sh:5:10:") {
		t.Errorf("FormatRich missing location header, got:\n%s", output)
	}
	// Should contain source line.
	if !strings.Contains(output, "#SBATCH --mem 4G") {
		t.Errorf("FormatRich missing source line, got:\n%s", output)
	}
	// Should contain carets.
	if !strings.Contains(output, "^^^^^") {
		t.Errorf("FormatRich missing caret underline, got:\n%s", output)
	}
	// Should contain suggestion.
	if !strings.Contains(output, "use --mem=4G") {
		t.Errorf("FormatRich missing suggestion, got:\n%s", output)
	}
	// Should contain summary.
	if !strings.Contains(output, "1 error(s), 1 warning(s), 0 info(s)") {
		t.Errorf("FormatRich missing summary, got:\n%s", output)
	}
	// Should contain ANSI colors.
	if !strings.Contains(output, "\033[") {
		t.Errorf("FormatRich missing ANSI color codes when useColor=true")
	}
}

func TestFormatRichNoColor(t *testing.T) {
	result := makeTestResult()
	output := FormatRich(result, testSourceLines, "job.sh", false)

	// Should NOT contain ANSI escape codes.
	if strings.Contains(output, "\033[") {
		t.Errorf("FormatRich should not contain ANSI codes with useColor=false, got:\n%s", output)
	}
	// Should still contain content.
	if !strings.Contains(output, "job.sh:5:10:") {
		t.Errorf("FormatRich missing location header in no-color mode")
	}
	if !strings.Contains(output, "error:") {
		t.Errorf("FormatRich missing severity label in no-color mode")
	}
}

func TestFormatRichNoSourceLines(t *testing.T) {
	result := makeTestResult()
	output := FormatRich(result, nil, "job.sh", false)

	// Should still produce output with location and message.
	if !strings.Contains(output, "job.sh:5:10:") {
		t.Errorf("FormatRich missing location header with nil sourceLines")
	}
	if !strings.Contains(output, "invalid memory format") {
		t.Errorf("FormatRich missing message with nil sourceLines")
	}
	// Should NOT contain source line or carets (no source available).
	if strings.Contains(output, "#SBATCH --mem 4G") {
		t.Errorf("FormatRich should not contain source line when sourceLines is nil")
	}
}

func TestFormatCompact(t *testing.T) {
	result := makeTestResult()
	output := FormatCompact(result, "job.sh")

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 2 {
		t.Fatalf("FormatCompact expected 2 lines, got %d: %q", len(lines), output)
	}

	// First line should be error.
	if !strings.HasPrefix(lines[0], "job.sh:5:10: error:") {
		t.Errorf("FormatCompact line 1 = %q, want prefix job.sh:5:10: error:", lines[0])
	}
	// Second line should be warning.
	if !strings.HasPrefix(lines[1], "job.sh:8:1: warning:") {
		t.Errorf("FormatCompact line 2 = %q, want prefix job.sh:8:1: warning:", lines[1])
	}
}

func TestFormatJSON(t *testing.T) {
	result := makeTestResult()
	output, err := FormatJSON(result)
	if err != nil {
		t.Fatalf("FormatJSON returned error: %v", err)
	}

	// Should be valid JSON.
	var diags []map[string]interface{}
	if err := json.Unmarshal([]byte(output), &diags); err != nil {
		t.Fatalf("FormatJSON output is not valid JSON: %v\nOutput: %s", err, output)
	}

	// Should have 2 diagnostics.
	if len(diags) != 2 {
		t.Errorf("FormatJSON expected 2 diagnostics, got %d", len(diags))
	}

	// First diagnostic should have message.
	if msg, ok := diags[0]["message"].(string); !ok || msg != "invalid memory format" {
		t.Errorf("FormatJSON diag[0].message = %v, want %q", diags[0]["message"], "invalid memory format")
	}
}

func TestFormatJSONNilResult(t *testing.T) {
	output, err := FormatJSON(nil)
	if err != nil {
		t.Fatalf("FormatJSON(nil) returned error: %v", err)
	}
	if output != "[]" {
		t.Errorf("FormatJSON(nil) = %q, want %q", output, "[]")
	}
}

func TestFormatRichEmpty(t *testing.T) {
	result := &ir.ParseResult{}
	output := FormatRich(result, testSourceLines, "job.sh", true)
	if output != "" {
		t.Errorf("FormatRich with no diagnostics should return empty, got: %q", output)
	}
}

func TestFormatCompactEmpty(t *testing.T) {
	result := &ir.ParseResult{}
	output := FormatCompact(result, "job.sh")
	if output != "" {
		t.Errorf("FormatCompact with no diagnostics should return empty, got: %q", output)
	}
}
