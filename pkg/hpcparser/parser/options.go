// Package parser provides the common parser interface and configuration options
// for HPC job script parsers.
package parser

import (
	"log/slog"
)

// ParserConfig holds the internal configuration for a parser.
// It is populated via functional options during parser construction.
type ParserConfig struct {
	// Strict enables strict parsing mode where unknown directives
	// and missing required fields cause errors instead of warnings.
	Strict bool

	// Logger is the structured logger for parser operations.
	// Defaults to slog.Default() if not specified.
	Logger *slog.Logger
}

// Option is a functional option for configuring a parser.
// Options are applied in order during parser construction.
type Option func(*ParserConfig)

// defaultConfig returns a ParserConfig with sensible defaults.
// Default: Strict=false, Logger=slog.Default()
func defaultConfig() *ParserConfig {
	return &ParserConfig{
		Strict: false,
		Logger: slog.Default(),
	}
}

// WithStrict enables strict parsing mode.
// In strict mode:
//   - Missing required fields return ValidationError
//   - Unknown/unsupported directives return KindError
//   - Invalid values (negative memory, zero nodes) return KindError
//
// This is equivalent to WithStrictMode(true).
func WithStrict() Option {
	return func(cfg *ParserConfig) {
		cfg.Strict = true
	}
}

// WithLogger sets a custom structured logger for the parser.
// The logger is used for debug-level logging of parse operations
// and warn-level logging of recoverable issues.
func WithLogger(l *slog.Logger) Option {
	return func(cfg *ParserConfig) {
		cfg.Logger = l
	}
}

// WithStrictMode enables or disables strict parsing mode.
// Use WithStrict() as a shorthand for enabling strict mode.
//
// When enabled (true):
//   - Missing required fields return ValidationError
//   - Unknown/unsupported directives return KindError
//   - Invalid values return KindError
//
// When disabled (false, default):
//   - Missing required fields get permissive defaults with Explicit=false
//   - Unknown directives return KindWarning, parsing continues
//   - Invalid values return KindWarning, zero value used
func WithStrictMode(enabled bool) Option {
	return func(cfg *ParserConfig) {
		cfg.Strict = enabled
	}
}

// ParseOptions holds per-call options for DetailedParser.ParseDetailed.
// These are separate from ParserConfig (construction-time) options.
type ParseOptions struct {
	// SourceTracking enables population of FieldOrigin in ParseResult.
	// When false (default), source tracking is skipped for zero overhead.
	SourceTracking bool
}

// ParseOption is a functional option for configuring a ParseDetailed call.
type ParseOption func(*ParseOptions)

// WithSourceTracking enables source location tracking for a ParseDetailed call.
// When enabled, ParseResult.FieldOrigin will map field paths to their source locations.
// This is opt-in to avoid overhead when source tracking is not needed.
func WithSourceTracking() ParseOption {
	return func(o *ParseOptions) {
		o.SourceTracking = true
	}
}

// ApplyParseOptions applies the given ParseOption functions and returns the resulting ParseOptions.
func ApplyParseOptions(opts ...ParseOption) *ParseOptions {
	o := &ParseOptions{}
	for _, opt := range opts {
		opt(o)
	}
	return o
}
