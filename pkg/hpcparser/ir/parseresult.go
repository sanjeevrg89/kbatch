package ir

// Severity represents the severity level of a parse diagnostic.
// Error is the zero value so uninitialized diagnostics default to the most serious level.
type Severity int

const (
	// SeverityError indicates a fatal issue that prevents correct parsing.
	SeverityError Severity = iota

	// SeverityWarning indicates a non-fatal issue that allows parsing to continue.
	SeverityWarning

	// SeverityInfo indicates an informational message (e.g., defaults applied).
	SeverityInfo
)

// String returns the human-readable name of the severity level.
func (s Severity) String() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	case SeverityInfo:
		return "info"
	default:
		return "unknown"
	}
}

// ParseDiagnostic represents a single issue or note found during detailed parsing.
// Diagnostics are collected in ParseResult and can be filtered by severity.
type ParseDiagnostic struct {
	// Severity is the severity level of this diagnostic.
	Severity Severity `json:"severity,omitempty"`

	// Location is the source location where the issue was found.
	Location SourceLoc `json:"location,omitempty"`

	// Field is the JobSpec field path involved (e.g., "Resources.Memory").
	Field string `json:"field,omitempty"`

	// RawValue is the original value text that caused the issue.
	RawValue string `json:"raw_value,omitempty"`

	// Message describes the issue in human-readable form.
	Message string `json:"message,omitempty"`

	// Suggestion provides a recommended fix for the issue.
	Suggestion string `json:"suggestion,omitempty"`
}

// FieldStatus represents the parsing outcome for a specific field.
type FieldStatus int

const (
	// FieldSuccess indicates the field was successfully parsed from the source.
	FieldSuccess FieldStatus = iota

	// FieldDefault indicates the field was set to a default value (not in source).
	FieldDefault

	// FieldFailed indicates the field was found but could not be parsed.
	FieldFailed
)

// String returns the human-readable name of the field status.
func (f FieldStatus) String() string {
	switch f {
	case FieldSuccess:
		return "success"
	case FieldDefault:
		return "default"
	case FieldFailed:
		return "failed"
	default:
		return "unknown"
	}
}

// ParseCoverage tracks which fields were parsed, defaulted, or failed.
// This enables coverage reporting (e.g., "80% of directives parsed successfully").
type ParseCoverage struct {
	// Fields maps field paths to their parse status.
	Fields map[string]FieldStatus `json:"fields,omitempty"`
}

// ParseResult wraps a partial JobSpec with diagnostics, coverage, and source tracking.
// It is returned by DetailedParser.ParseDetailed for rich error recovery and reporting.
type ParseResult struct {
	// Spec is the (possibly partial) parsed job specification.
	Spec *JobSpec `json:"spec"`

	// Diagnostics is the full list of issues found during parsing.
	// Filter by severity using Errors(), Warnings(), and Info() methods.
	Diagnostics []ParseDiagnostic `json:"diagnostics,omitempty"`

	// Coverage tracks which fields were parsed, defaulted, or failed.
	Coverage *ParseCoverage `json:"coverage,omitempty"`

	// FieldOrigin maps field paths to their source locations.
	// Only populated when WithSourceTracking() option is used.
	FieldOrigin FieldOrigin `json:"field_origin,omitempty"`
}

// Errors returns only the error-severity diagnostics.
func (pr *ParseResult) Errors() []ParseDiagnostic {
	return pr.filterBySeverity(SeverityError)
}

// Warnings returns only the warning-severity diagnostics.
func (pr *ParseResult) Warnings() []ParseDiagnostic {
	return pr.filterBySeverity(SeverityWarning)
}

// Info returns only the info-severity diagnostics.
func (pr *ParseResult) Info() []ParseDiagnostic {
	return pr.filterBySeverity(SeverityInfo)
}

// HasErrors returns true if any error-severity diagnostics exist.
func (pr *ParseResult) HasErrors() bool {
	for _, d := range pr.Diagnostics {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}

// AddDiagnostic appends a diagnostic to the result.
func (pr *ParseResult) AddDiagnostic(d ParseDiagnostic) {
	pr.Diagnostics = append(pr.Diagnostics, d)
}

// RecordSuccess records a successfully parsed field with its source location.
// The FieldOrigin is only populated if source tracking is enabled (FieldOrigin map is non-nil).
func (pr *ParseResult) RecordSuccess(field string, loc SourceLoc) {
	pr.ensureCoverage()
	pr.Coverage.Fields[field] = FieldSuccess
	if pr.FieldOrigin != nil {
		pr.FieldOrigin[field] = loc
	}
}

// RecordDefault records a field that was set to a default value.
func (pr *ParseResult) RecordDefault(field string) {
	pr.ensureCoverage()
	pr.Coverage.Fields[field] = FieldDefault
}

// RecordError records a field that failed to parse, adding both a diagnostic and coverage entry.
func (pr *ParseResult) RecordError(loc SourceLoc, field, rawValue, message string) {
	pr.ensureCoverage()
	pr.Coverage.Fields[field] = FieldFailed
	pr.AddDiagnostic(ParseDiagnostic{
		Severity: SeverityError,
		Location: loc,
		Field:    field,
		RawValue: rawValue,
		Message:  message,
	})
}

// filterBySeverity returns diagnostics matching the given severity.
func (pr *ParseResult) filterBySeverity(sev Severity) []ParseDiagnostic {
	var result []ParseDiagnostic
	for _, d := range pr.Diagnostics {
		if d.Severity == sev {
			result = append(result, d)
		}
	}
	return result
}

// ensureCoverage initializes the Coverage field if nil.
func (pr *ParseResult) ensureCoverage() {
	if pr.Coverage == nil {
		pr.Coverage = &ParseCoverage{
			Fields: make(map[string]FieldStatus),
		}
	}
	if pr.Coverage.Fields == nil {
		pr.Coverage.Fields = make(map[string]FieldStatus)
	}
}
