package coverage

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// NoCoverageError is returned when no coverage reporter is registered
// for the requested scheduler.
type NoCoverageError struct {
	Scheduler string
}

func (e *NoCoverageError) Error() string {
	return fmt.Sprintf("no coverage reporter registered for scheduler %q", e.Scheduler)
}

// Registry holds registered CoverageReporter implementations.
// It is safe for concurrent use.
type Registry struct {
	mu        sync.RWMutex
	reporters map[string]CoverageReporter
}

// NewRegistry creates a new empty coverage registry.
func NewRegistry() *Registry {
	return &Registry{
		reporters: make(map[string]CoverageReporter),
	}
}

// Register adds a CoverageReporter under the given name (lowercased).
// If a reporter with the same name already exists, it is replaced.
func (r *Registry) Register(name string, reporter CoverageReporter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reporters[strings.ToLower(name)] = reporter
}

// Get returns the CoverageReporter registered under the given name.
// Lookup is case-insensitive. Returns false if not found.
func (r *Registry) Get(name string) (CoverageReporter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rep, ok := r.reporters[strings.ToLower(name)]
	return rep, ok
}

// List returns a sorted list of registered scheduler names.
func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.reporters))
	for name := range r.reporters {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// All returns the coverage data from all registered reporters,
// keyed by scheduler name. Used by the equivalence matrix builder.
func (r *Registry) All() map[string][]DirectiveCoverage {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make(map[string][]DirectiveCoverage, len(r.reporters))
	for name, rep := range r.reporters {
		result[name] = rep.Coverage()
	}
	return result
}
