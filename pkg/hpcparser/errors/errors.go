// Package hpcerrors provides error types for HPC job script parsing.
//
// This package supports structured error reporting with line numbers,
// field context, and error kinds for distinguishing between blocking
// errors, warnings, and syntax issues.
package hpcerrors

import (
	"fmt"
	"strings"
)

// ErrorKind represents the type of parse error.
type ErrorKind string

const (
	// KindError is a blocking error that prevents successful parsing.
	KindError ErrorKind = "error"
	// KindWarning is a non-blocking issue; parsing continues.
	KindWarning ErrorKind = "warning"
	// KindSyntaxError indicates malformed directive syntax.
	KindSyntaxError ErrorKind = "syntax_error"
	// KindValidationError indicates an invalid value (strict mode).
	KindValidationError ErrorKind = "validation_error"
)

// ParseError represents a structured error from parsing an HPC job script.
// It includes line number and field context for precise error reporting.
type ParseError struct {
	// Kind classifies the error type.
	Kind ErrorKind
	// Line is the 1-based line number where the error occurred.
	Line int
	// Field is the directive or field name being parsed.
	Field string
	// Message is a short, descriptive error message.
	Message string
	// Raw is the original text that caused the error.
	Raw string
	// Suggestion is an optional hint for fixing the error.
	Suggestion string
	// Err is the underlying error for wrapping support.
	Err error
}

// Error implements the error interface.
// Returns a formatted error string with context.
func (e *ParseError) Error() string {
	var sb strings.Builder

	// Format: kind: line X: field: message
	sb.WriteString(string(e.Kind))
	sb.WriteString(": ")

	if e.Line > 0 {
		sb.WriteString(fmt.Sprintf("line %d: ", e.Line))
	}

	if e.Field != "" {
		sb.WriteString(e.Field)
		sb.WriteString(": ")
	}

	sb.WriteString(e.Message)

	if e.Raw != "" {
		sb.WriteString(" (")
		sb.WriteString(e.Raw)
		sb.WriteString(")")
	}

	if e.Err != nil {
		sb.WriteString(": ")
		sb.WriteString(e.Err.Error())
	}

	return sb.String()
}

// Unwrap returns the underlying error for errors.Is/As support.
func (e *ParseError) Unwrap() error {
	return e.Err
}

// LineNumber returns the line number where the error occurred.
// Returns 0 if no line information is available.
func (e *ParseError) LineNumber() int {
	return e.Line
}

// FieldName returns the directive or field name associated with the error.
// Returns an empty string if no field information is available.
func (e *ParseError) FieldName() string {
	return e.Field
}

// ValidationError represents an error from the Validate() method.
// It captures issues found during validation without producing a JobSpec.
type ValidationError struct {
	// Line is the 1-based line number where the validation issue occurred.
	Line int
	// Field is the directive or field name that failed validation.
	Field string
	// Message describes the validation failure.
	Message string
	// Value is the invalid value that was provided.
	Value string
}

// Error implements the error interface for ValidationError.
func (v *ValidationError) Error() string {
	if v.Line > 0 && v.Field != "" {
		return fmt.Sprintf("line %d: %s: %s (value: %s)", v.Line, v.Field, v.Message, v.Value)
	}
	if v.Field != "" {
		return fmt.Sprintf("%s: %s (value: %s)", v.Field, v.Message, v.Value)
	}
	return fmt.Sprintf("%s (value: %s)", v.Message, v.Value)
}

// ErrorList is a collection of ParseErrors that implements the error interface.
// It enables collecting all errors during parsing for comprehensive error reporting.
type ErrorList []ParseError

// Error implements the error interface.
// Returns a joined string of all errors, or "no errors" if empty.
func (el ErrorList) Error() string {
	if len(el) == 0 {
		return "no errors"
	}

	var sb strings.Builder
	for i, err := range el {
		if i > 0 {
			sb.WriteString("; ")
		}
		sb.WriteString(err.Error())
	}
	return sb.String()
}

// Add appends a ParseError to the list.
func (el *ErrorList) Add(err ParseError) {
	*el = append(*el, err)
}

// AddError creates and appends a ParseError with KindError.
func (el *ErrorList) AddError(line int, field, message, raw string) {
	el.Add(ParseError{
		Kind:    KindError,
		Line:    line,
		Field:   field,
		Message: message,
		Raw:     raw,
	})
}

// AddWarning creates and appends a ParseError with KindWarning.
func (el *ErrorList) AddWarning(line int, field, message, raw string) {
	el.Add(ParseError{
		Kind:    KindWarning,
		Line:    line,
		Field:   field,
		Message: message,
		Raw:     raw,
	})
}

// AddSyntaxError creates and appends a ParseError with KindSyntaxError.
func (el *ErrorList) AddSyntaxError(line int, field, message, raw string) {
	el.Add(ParseError{
		Kind:    KindSyntaxError,
		Line:    line,
		Field:   field,
		Message: message,
		Raw:     raw,
	})
}

// HasErrors returns true if the list contains any errors (not warnings).
func (el ErrorList) HasErrors() bool {
	for _, err := range el {
		if err.Kind == KindError || err.Kind == KindSyntaxError || err.Kind == KindValidationError {
			return true
		}
	}
	return false
}

// HasWarnings returns true if the list contains any warnings.
func (el ErrorList) HasWarnings() bool {
	for _, err := range el {
		if err.Kind == KindWarning {
			return true
		}
	}
	return false
}

// OnlyErrors returns a new ErrorList containing only errors (excluding warnings).
func (el ErrorList) OnlyErrors() ErrorList {
	var result ErrorList
	for _, err := range el {
		if err.Kind != KindWarning {
			result.Add(err)
		}
	}
	return result
}

// OnlyWarnings returns a new ErrorList containing only warnings.
func (el ErrorList) OnlyWarnings() ErrorList {
	var result ErrorList
	for _, err := range el {
		if err.Kind == KindWarning {
			result.Add(err)
		}
	}
	return result
}
