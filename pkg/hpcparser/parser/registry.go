package parser

import (
	"bytes"
	"io"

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
// It iterates through all registered parsers, calls Detect() on each,
// and uses the parser with the highest confidence score > 0.5.
// If no parser has confidence > 0.5, it falls back to "slurm" as the default.
//
// Returns the parsed JobSpec or an error if parsing fails.
//
// Example:
//
//	jobspec, err := registry.ParseWithDetection(reader)
//	if err != nil {
//	    // handle error
//	}
func (r *Registry) ParseWithDetection(reader io.Reader) (*ir.JobSpec, error) {
	// Read all content so we can try multiple parsers
	content, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}

	var bestParser Parser
	var bestConfidence float64
	var bestScheduler string

	// Try each registered parser's Detect method
	for _, p := range r.parsers {
		// Create a new reader for each Detect call
		rdr := bytes.NewReader(content)

		scheduler, confidence, _, err := p.Detect(rdr)
		if err != nil {
			// Detection error for this parser, try next
			continue
		}

		// Track the parser with highest confidence
		if confidence > bestConfidence {
			bestConfidence = confidence
			bestParser = p
			bestScheduler = scheduler
		}

		// Early exit if we have definitive match
		if confidence == 1.0 {
			break
		}
	}

	// If no high-confidence match, fall back to "slurm"
	if bestConfidence <= 0.5 {
		if slurmParser, exists := r.Get("slurm"); exists {
			bestParser = slurmParser
			bestScheduler = "slurm"
		} else if len(r.parsers) > 0 {
			// If no slurm parser, use first available
			for parserName, p := range r.parsers {
				bestParser = p
				bestScheduler = parserName
				break
			}
		}
	}

	// No parsers registered
	if bestParser == nil {
		return nil, &NoParserError{Message: "no parsers registered"}
	}

	// Parse with the selected parser
	rdr := bytes.NewReader(content)
	jobspec, err := bestParser.Parse(rdr)
	if err != nil {
		return nil, err
	}

	// Populate detection metadata in JobSpec
	if jobspec != nil {
		jobspec.DetectedScheduler = bestScheduler
		jobspec.ConfidenceScore = bestConfidence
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
