package parser

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// Registry is the central registry for HPC job script parsers.
// It provides thread-safe registration, lookup, and automatic detection
// of scheduler types. Use NewRegistry to create an instance.
type Registry struct {
	mu      sync.RWMutex
	parsers map[string]Parser
}

// NewRegistry creates an empty Registry ready for parser registration.
func NewRegistry() *Registry {
	return &Registry{
		parsers: make(map[string]Parser),
	}
}

// Register adds a parser to the registry under the given scheduler name.
// If a parser is already registered for that name, it is replaced.
// The name is normalized to lowercase for case-insensitive lookups.
func (r *Registry) Register(name string, p Parser) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.parsers[strings.ToLower(name)] = p
}

// Get retrieves the parser registered for the given scheduler name.
// Returns the parser and true if found, or nil and false if not registered.
// The lookup is case-insensitive.
func (r *Registry) Get(name string) (Parser, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.parsers[strings.ToLower(name)]
	return p, ok
}

// List returns the names of all registered parsers in sorted order.
func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.parsers))
	for name := range r.parsers {
		names = append(names, name)
	}
	return names
}

// ParseWithDetection reads the input, auto-detects the scheduler type by
// running all registered parsers' Detect methods, selects the highest-confidence
// match, and parses the input with that parser.
//
// Returns the parsed JobSpec and any error. Returns a NoParserError if no
// parser achieves a confidence above the detection threshold (0.3).
// DetectionResult wraps the result of scheduler auto-detection with parsing.
type DetectionResult struct {
	// Spec is the parsed JobSpec.
	Spec *ir.JobSpec
	// DetectedScheduler is the name of the detected scheduler.
	DetectedScheduler string
	// ConfidenceScore is the detection confidence score.
	ConfidenceScore float64
	// DetectionReasons contains the reasons for the detection.
	DetectionReasons []string
}

func (r *Registry) ParseWithDetection(input io.Reader) (*DetectionResult, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	content, err := io.ReadAll(input)
	if err != nil {
		return nil, fmt.Errorf("failed to read input: %w", err)
	}
	text := string(content)

	var bestParser Parser
	var bestConfidence float64
	var bestReasons []string
	var bestName string

	for name, p := range r.parsers {
		reader := strings.NewReader(text)
		_, confidence, reasons, err := p.Detect(reader)
		if err != nil {
			continue
		}
		if confidence > bestConfidence {
			bestConfidence = confidence
			bestParser = p
			bestReasons = reasons
			bestName = name
		}
	}

	const detectionThreshold = 0.3
	if bestParser == nil || bestConfidence < detectionThreshold {
		return nil, &NoParserError{Scheduler: fmt.Sprintf("auto-detect (best confidence: %.2f, reasons: %v)", bestConfidence, bestReasons)}
	}

	reader := strings.NewReader(text)
	spec, parseErr := bestParser.Parse(reader)
	if parseErr != nil {
		return nil, parseErr
	}

	return &DetectionResult{
		Spec:              spec,
		DetectedScheduler: bestName,
		ConfidenceScore:   bestConfidence,
		DetectionReasons:  bestReasons,
	}, nil
}

// Parse looks up the parser for the given scheduler name and parses the input.
// Returns a NoParserError if no parser is registered for the scheduler.
func (r *Registry) Parse(scheduler string, input io.Reader) (*ir.JobSpec, error) {
	p, ok := r.Get(scheduler)
	if !ok {
		return nil, &NoParserError{Scheduler: scheduler}
	}
	return p.Parse(input)
}

// ParseDetailedWithDetection auto-detects the scheduler type and returns a rich ParseResult.
// If the best-matching parser implements DetailedParser, ParseDetailed is called.
// Otherwise, falls back to Parse() and wraps the result in a minimal ParseResult.
func (r *Registry) ParseDetailedWithDetection(input io.Reader, opts ...ParseOption) (*ir.ParseResult, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	content, err := io.ReadAll(input)
	if err != nil {
		return nil, fmt.Errorf("failed to read input: %w", err)
	}
	text := string(content)

	var bestParser Parser
	var bestConfidence float64
	var bestReasons []string

	for _, p := range r.parsers {
		reader := strings.NewReader(text)
		_, confidence, reasons, err := p.Detect(reader)
		if err != nil {
			continue
		}
		if confidence > bestConfidence {
			bestConfidence = confidence
			bestParser = p
			bestReasons = reasons
		}
	}

	const detectionThreshold = 0.3
	if bestParser == nil || bestConfidence < detectionThreshold {
		return nil, &NoParserError{Scheduler: fmt.Sprintf("auto-detect (best confidence: %.2f, reasons: %v)", bestConfidence, bestReasons)}
	}

	// Try DetailedParser first, fall back to basic Parse.
	if dp, ok := bestParser.(DetailedParser); ok {
		reader := strings.NewReader(text)
		return dp.ParseDetailed(reader, opts...)
	}

	reader := strings.NewReader(text)
	spec, parseErr := bestParser.Parse(reader)
	if parseErr != nil {
		return nil, parseErr
	}
	return &ir.ParseResult{Spec: spec}, nil
}

// ParseDetailed looks up the parser for the given scheduler name and returns a rich ParseResult.
// If the parser implements DetailedParser, ParseDetailed is called.
// Otherwise, falls back to Parse() and wraps the result in a minimal ParseResult.
func (r *Registry) ParseDetailed(scheduler string, input io.Reader, opts ...ParseOption) (*ir.ParseResult, error) {
	p, ok := r.Get(scheduler)
	if !ok {
		return nil, &NoParserError{Scheduler: scheduler}
	}

	if dp, ok := p.(DetailedParser); ok {
		return dp.ParseDetailed(input, opts...)
	}

	spec, err := p.Parse(input)
	if err != nil {
		return nil, err
	}
	return &ir.ParseResult{Spec: spec}, nil
}
