package generator

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// GeneratorRegistry is the central registry for HPC job script generators.
// It provides thread-safe registration, lookup, and generation dispatch.
// Use NewGeneratorRegistry to create an instance.
type GeneratorRegistry struct {
	mu         sync.RWMutex
	generators map[string]Generator
}

// NewGeneratorRegistry creates an empty GeneratorRegistry ready for
// generator registration.
func NewGeneratorRegistry() *GeneratorRegistry {
	return &GeneratorRegistry{
		generators: make(map[string]Generator),
	}
}

// Register adds a generator to the registry under the given scheduler name.
// If a generator is already registered for that name, it is replaced.
// The name is normalized to lowercase for case-insensitive lookups.
func (r *GeneratorRegistry) Register(name string, g Generator) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.generators[strings.ToLower(name)] = g
}

// Get retrieves the generator registered for the given scheduler name.
// Returns the generator and true if found, or nil and false if not registered.
// The lookup is case-insensitive.
func (r *GeneratorRegistry) Get(name string) (Generator, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	g, ok := r.generators[strings.ToLower(name)]
	return g, ok
}

// List returns the names of all registered generators in sorted order.
func (r *GeneratorRegistry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.generators))
	for name := range r.generators {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Generate is a convenience method that looks up the generator for the given
// scheduler name and generates a script from the provided JobSpec.
// Returns a NoGeneratorError if no generator is registered for the scheduler.
func (r *GeneratorRegistry) Generate(scheduler string, spec *ir.JobSpec, opts ...GenerateOption) (string, error) {
	g, ok := r.Get(scheduler)
	if !ok {
		return "", &NoGeneratorError{Scheduler: scheduler}
	}
	return g.Generate(spec, opts...)
}

// GenerateDetailed looks up the generator for the given scheduler name and
// calls GenerateDetailed if the generator implements DetailedGenerator.
// If the generator only implements Generator, the result wraps the plain
// Generate output with an empty Diagnostics slice.
// Returns a NoGeneratorError if no generator is registered for the scheduler.
func (r *GeneratorRegistry) GenerateDetailed(scheduler string, spec *ir.JobSpec, opts ...GenerateOption) (*GenerateResult, error) {
	g, ok := r.Get(scheduler)
	if !ok {
		return nil, &NoGeneratorError{Scheduler: scheduler}
	}
	if dg, ok := g.(DetailedGenerator); ok {
		return dg.GenerateDetailed(spec, opts...)
	}
	// Fallback: wrap plain Generate result with no diagnostics.
	script, err := g.Generate(spec, opts...)
	if err != nil {
		return nil, err
	}
	return &GenerateResult{Script: script}, nil
}

// NoGeneratorError is returned when no generator is registered for a given
// scheduler name. It contains the scheduler name that was requested so callers
// can provide helpful error messages.
type NoGeneratorError struct {
	// Scheduler is the name that was looked up but not found in the registry.
	Scheduler string
}

// Error implements the error interface for NoGeneratorError.
func (e *NoGeneratorError) Error() string {
	return fmt.Sprintf("no generator registered for scheduler %q", e.Scheduler)
}
