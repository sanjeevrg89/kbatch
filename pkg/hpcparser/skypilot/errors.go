// Package skypilot provides SkyPilot YAML generation and job deployment
// for translated HPC job scripts. It converts scheduler-agnostic JobSpec
// structures into SkyPilot task YAML and manages cloud job lifecycle.
package skypilot

import "fmt"

// ConversionError is returned when a JobSpec cannot be converted to SkyPilot format.
// It wraps the underlying cause and provides context about which field
// or conversion step failed.
type ConversionError struct {
	// Field is the JobSpec field that caused the conversion failure.
	Field string

	// Message describes what went wrong during conversion.
	Message string

	// Err is the underlying error, if any.
	Err error
}

// Error implements the error interface for ConversionError.
func (e *ConversionError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("skypilot conversion error (field %q): %s: %v", e.Field, e.Message, e.Err)
	}
	return fmt.Sprintf("skypilot conversion error (field %q): %s", e.Field, e.Message)
}

// Unwrap returns the underlying error for use with errors.Is and errors.As.
func (e *ConversionError) Unwrap() error {
	return e.Err
}

// LaunchError is returned when a SkyPilot launch or deployment operation fails.
// It captures the cluster name and command output for debugging.
type LaunchError struct {
	// Cluster is the name of the SkyPilot cluster that failed.
	Cluster string

	// Message describes the launch failure.
	Message string

	// Output is the captured stdout/stderr from the failed command.
	Output string

	// Err is the underlying error, if any.
	Err error
}

// Error implements the error interface for LaunchError.
func (e *LaunchError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("skypilot launch error (cluster %q): %s: %v", e.Cluster, e.Message, e.Err)
	}
	return fmt.Sprintf("skypilot launch error (cluster %q): %s", e.Cluster, e.Message)
}

// Unwrap returns the underlying error for use with errors.Is and errors.As.
func (e *LaunchError) Unwrap() error {
	return e.Err
}
