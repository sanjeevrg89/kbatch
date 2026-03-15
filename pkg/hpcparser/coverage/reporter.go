package coverage

// CoverageReporter is implemented by each scheduler parser to report
// which directives it supports and how they map to JobSpec fields.
type CoverageReporter interface {
	// Name returns the scheduler name (e.g. "slurm", "pbs").
	Name() string

	// Coverage returns the static coverage table for the scheduler,
	// listing every known directive and its support status.
	Coverage() []DirectiveCoverage
}
