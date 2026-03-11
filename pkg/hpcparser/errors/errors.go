// Package errors provides structured error types for HPC job script parsing.
// All parsers use these types to report warnings, errors, and validation issues
// in a consistent, machine-readable format.
package errors

import (
	"fmt"
	"strings"
)

// Kind classifies the severity of a parse issue.
type Kind int

const (
	// KindWarning indicates a non-fatal issue that allows parsing to continue.
	// Warnings are used in permissive mode for unknown directives or invalid values.
	KindWarning Kind = iota

	// KindError indicates a fatal issue that prevents correct parsing.
	// Errors cause Parse to return an error.
	KindError

	// KindInfo indicates an informational note about parsing decisions.
	// Used for reporting defaults applied, implicit conversions, or suggestions.
	KindInfo

	// KindValidationError indicates a semantic validation issue.
	// Used by Validate methods to report constraint violations without
	// preventing parsing from completing.
	KindValidationError
)

// String returns the human-readable name of the error kind.
func (k Kind) String() string {
	switch k {
	case KindWarning:
		return "warning"
	case KindError:
		return "error"
	case KindInfo:
		return "info"
	case KindValidationError:
		return "validation"
	default:
		return "unknown"
	}
}

// ParseError represents a single issue found during parsing.
// It captures the location, severity, and context of the problem.
type ParseError struct {
	// Kind is the severity level (KindWarning or KindError).
	Kind Kind

	// Line is the 1-based line number where the issue was found.
	// Zero means the issue is not tied to a specific line.
	Line int

	// Column is the 1-based column number where the issue starts.
	// Zero means column information is not available.
	Column int

	// EndColumn is the 1-based column number where the issue ends.
	// Zero means column information is not available.
	EndColumn int

	// Field is the directive or field name involved.
	Field string

	// Message describes the issue in human-readable form.
	Message string

	// Raw is the original line text that caused the issue.
	Raw string

	// Err is the underlying error, if any.
	Err error

	// Suggestion provides a recommended fix for the issue.
	Suggestion string
}

// Error implements the error interface.
func (e ParseError) Error() string {
	parts := []string{}
	parts = append(parts, e.Kind.String())
	if e.Line > 0 {
		if e.Column > 0 {
			parts = append(parts, fmt.Sprintf("line %d:%d", e.Line, e.Column))
		} else {
			parts = append(parts, fmt.Sprintf("line %d", e.Line))
		}
	}
	if e.Field != "" {
		parts = append(parts, fmt.Sprintf("field %q", e.Field))
	}
	parts = append(parts, e.Message)
	if e.Err != nil {
		parts = append(parts, e.Err.Error())
	}
	if e.Suggestion != "" {
		parts = append(parts, fmt.Sprintf("suggestion: %s", e.Suggestion))
	}
	return strings.Join(parts, ": ")
}

// Unwrap returns the underlying error for use with errors.Is and errors.As.
func (e ParseError) Unwrap() error {
	return e.Err
}

// ValidationError represents a semantic validation issue found in a job script.
// Unlike ParseError, validation errors are returned from the Validate method
// and do not cause parsing to fail.
type ValidationError struct {
	// Line is the 1-based line number where the issue was found.
	Line int

	// Field is the directive or field name involved.
	Field string

	// Message describes the validation issue.
	Message string

	// Value is the problematic value that failed validation.
	Value string
}

// Error implements the error interface.
func (e ValidationError) Error() string {
	parts := []string{"validation"}
	if e.Line > 0 {
		parts = append(parts, fmt.Sprintf("line %d", e.Line))
	}
	if e.Field != "" {
		parts = append(parts, fmt.Sprintf("field %q", e.Field))
	}
	parts = append(parts, e.Message)
	return strings.Join(parts, ": ")
}

// ErrorList is a collection of ParseError values encountered during parsing.
// It implements the error interface so it can be returned directly.
type ErrorList []ParseError

// Add appends a ParseError to the list.
func (el *ErrorList) Add(e ParseError) {
	*el = append(*el, e)
}

// HasErrors returns true if the list contains any KindError entries.
func (el ErrorList) HasErrors() bool {
	for _, e := range el {
		if e.Kind == KindError {
			return true
		}
	}
	return false
}

// OnlyWarnings returns only the warning entries from the list.
func (el ErrorList) OnlyWarnings() []ParseError {
	var warnings []ParseError
	for _, e := range el {
		if e.Kind == KindWarning {
			warnings = append(warnings, e)
		}
	}
	return warnings
}

// OnlyInfo returns only the info entries from the list.
func (el ErrorList) OnlyInfo() []ParseError {
	var infos []ParseError
	for _, e := range el {
		if e.Kind == KindInfo {
			infos = append(infos, e)
		}
	}
	return infos
}

// OnlyErrors returns only the error entries from the list.
func (el ErrorList) OnlyErrors() []ParseError {
	var errs []ParseError
	for _, e := range el {
		if e.Kind == KindError {
			errs = append(errs, e)
		}
	}
	return errs
}

// Error implements the error interface for ErrorList.
// It returns a summary of all errors and warnings.
func (el ErrorList) Error() string {
	if len(el) == 0 {
		return "no errors"
	}
	var parts []string
	for _, e := range el {
		parts = append(parts, e.Error())
	}
	return strings.Join(parts, "; ")
}
