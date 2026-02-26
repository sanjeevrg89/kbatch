package parser

import (
	"fmt"
	"io"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// Registry manages a collection of Parser implementations.
// It provides methods for registration, lookup, and auto-detection.
//
// Registry has NO global state and NO init() side effects.
// All registration is explicit.
//
// Usage pattern:
//
//	registry := parser.NewRegistry()
//	registry.Register("slurm", slurm.NewParser())
//	registry.Register("pbs", pbs.NewParser())
//	jobspec, err := registry.ParseWithDetection(reader)
type Registry struct {
	parsers map[string]Parser
}

// NewRegistry creates a new empty registry.
func NewRegistry() *Registry {
	return &Registry{
		parsers: make(map[string]Parser),
	}
}

// Register adds a parser to the registry with the given name.
// If a parser with the same name already exists, it will be overwritten.
//
// Example:
//
//	registry.Register("slurm", slurm.NewParser())
func (r *Registry) Register(name string, p Parser) {
	r.parsers[name] = p
}

// Get retrieves a parser by name.
// Returns the parser and true if found, nil and false otherwise.
//
// Example:
//
//	parser, exists := registry.Get("slurm")
//	if !exists {
//	    // handle missing parser
//	}
func (r *Registry) Get(name string) (Parser, bool) {
	p, exists := r.parsers[name]
	return p, exists
}

// ParseWithDetection automatically detects the scheduler type and parses the input.
// It uses DetectScheduler to find the best matching parser based on confidence scoring.
//
// Detection behavior:
//   - Calls DetectScheduler to analyze content and find best parser
//   - Returns error if confidence < 0.3 (unable to detect scheduler type)
//   - Returns error if scheduler is "unknown"
//   - Populates JobSpec detection metadata (DetectedScheduler, ConfidenceScore, DetectionReasons)
//
// Returns the parsed JobSpec or an error if detection or parsing fails.
//
// Example:
//
//	jobspec, err := registry.ParseWithDetection(reader)
//	if err != nil {
//	    // handle error
//	}
func (r *Registry) ParseWithDetection(reader io.Reader) (*ir.JobSpec, error) {
	// Read all content so we can use it for both detection and parsing
	content, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}

	// Use DetectScheduler for confidence-based detection
	result := DetectScheduler(string(content), r)
	if result.Error != nil {
		return nil, result.Error
	}

	// Handle low confidence or unknown scheduler
	if result.Confidence < ConfidenceLow {
		return nil, &DetectionError{
			Scheduler:  result.Scheduler,
			Confidence: result.Confidence,
			Reasons:    result.Reasons,
		}
	}

	if result.Scheduler == "unknown" {
		return nil, &DetectionError{
			Scheduler:  result.Scheduler,
			Confidence: result.Confidence,
			Reasons:    result.Reasons,
		}
	}

	// Get the parser for detected scheduler
	parser, exists := r.Get(result.Scheduler)
	if !exists {
		return nil, &NoParserError{Message: "no parser registered for detected scheduler: " + result.Scheduler}
	}

	// Parse with the detected parser
	rdr := strings.NewReader(string(content))
	jobspec, err := parser.Parse(rdr)
	if err != nil {
		return nil, err
	}

	// Populate detection metadata in JobSpec
	if jobspec != nil {
		jobspec.DetectedScheduler = result.Scheduler
		jobspec.ConfidenceScore = result.Confidence
		jobspec.DetectionReasons = result.Reasons
	}

	return jobspec, nil
}

// List returns the names of all registered parsers.
//
// Example:
//
//	names := registry.List()
//	// ["slurm", "pbs", "lsf"]
func (r *Registry) List() []string {
	names := make([]string, 0, len(r.parsers))
	for name := range r.parsers {
		names = append(names, name)
	}
	return names
}

// NoParserError is returned when no parsers are registered.
type NoParserError struct {
	Message string
}

// Error implements the error interface.
func (e *NoParserError) Error() string {
	return e.Message
}

// DetectionError is returned when scheduler detection fails or has low confidence.
type DetectionError struct {
	Scheduler  string
	Confidence float64
	Reasons    []string
}

// Error implements the error interface.
func (e *DetectionError) Error() string {
	return fmt.Sprintf("unable to detect scheduler type (confidence: %.2f, reasons: %v)", e.Confidence, e.Reasons)
}
