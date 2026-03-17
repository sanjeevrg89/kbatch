// Package schedulers provides convenience functions to register all built-in
// HPC scheduler parsers and generators with their respective registries.
package schedulers

import (
	"fmt"
	"io"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// TranslateResult holds the generated script and any lossy-translation
// diagnostics produced when converting a job script between schedulers.
type TranslateResult struct {
	// Script is the generated job script text in the target scheduler's syntax.
	Script string

	// Diagnostics contains structured warnings for every lossy translation.
	// Each entry describes what was lost and provides actionable advice.
	Diagnostics []ir.ParseDiagnostic
}

// Translate parses a job script from the source scheduler and generates an
// equivalent script for the target scheduler. The returned TranslateResult
// contains both the translated script and any lossy-translation diagnostics.
//
// Optional generator.GenerateOption values are forwarded to the underlying
// generator (e.g. generator.WithStrict() to turn lossy-translation warnings
// into hard errors, generator.WithoutProvenance() to omit the header comment).
//
// Parse errors are returned as "parse <source>: <cause>" and generation errors
// as "generate <target>: <cause>". In strict mode, lossy translations that
// would produce diagnostics are returned as generation errors instead.
func Translate(sourceScheduler, targetScheduler string, r io.Reader, opts ...generator.GenerateOption) (*TranslateResult, error) {
	parserReg := NewDefaultRegistry()
	genReg := NewDefaultGeneratorRegistry()

	spec, err := parserReg.Parse(sourceScheduler, r)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", sourceScheduler, err)
	}
	spec.SourceScheduler = sourceScheduler

	allOpts := append([]generator.GenerateOption{generator.WithSourceScheduler(sourceScheduler)}, opts...)
	result, err := genReg.GenerateDetailed(targetScheduler, spec, allOpts...)
	if err != nil {
		return nil, fmt.Errorf("generate %s: %w", targetScheduler, err)
	}

	return &TranslateResult{
		Script:      result.Script,
		Diagnostics: result.Diagnostics,
	}, nil
}
