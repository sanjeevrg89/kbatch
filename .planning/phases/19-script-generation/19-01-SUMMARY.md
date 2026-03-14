---
phase: 19
plan: 01
subsystem: generator
tags: [generator, interface, registry, slurm, format, envsubst]
depends_on:
  requires: [18]
  provides: [generator-interface, generator-registry, format-helpers, envsubst, slurm-generator]
  affects: [19-02, 19-03, 19-04]
tech_stack:
  added: []
  patterns: [functional-options, registry-pattern, interface-driven-generation]
key_files:
  created:
    - pkg/hpcparser/generator/interface.go
    - pkg/hpcparser/generator/options.go
    - pkg/hpcparser/generator/registry.go
    - pkg/hpcparser/generator/format.go
    - pkg/hpcparser/generator/format_test.go
    - pkg/hpcparser/generator/envsubst.go
    - pkg/hpcparser/generator/envsubst_test.go
    - pkg/hpcparser/schedulers/slurm/generator.go
    - pkg/hpcparser/schedulers/slurm/generator_test.go
  modified: []
decisions:
  - Generator interface mirrors Parser with Name() + Generate() (not Parse)
  - GenerateConfig uses functional options matching parser.ParseOptions pattern
  - FormatTime dispatches per-scheduler; Slurm uses D-HH:MM:SS, LSF uses integer minutes
  - FormatMemory normalizes to MB internally then formats per target scheduler
  - SubstituteEnvVars uses longest-first replacement to prevent partial matches
  - Slurm generator uses canonical directive ordering for reproducible output
  - Environment exports sorted alphabetically for deterministic output
metrics:
  duration: ~5 min
  completed: 2026-03-14
---

# Phase 19 Plan 01: Generator Interface, Helpers, and Slurm Generator Summary

Generator architecture established with interface/registry/shared helpers, plus Slurm reference implementation producing valid #SBATCH scripts from JobSpec.

## What Was Done

### Task 1: Generator interface, registry, and options
- Created `generator.Generator` interface with `Name()` and `Generate(spec, ...opts)` methods (GEN-01)
- `GeneratorRegistry` with thread-safe `Register/Get/List/Generate` mirroring `parser.Registry`
- `GenerateConfig` with functional options: `WithStrict()`, `WithoutProvenance()`, `WithoutEnvVarTranslation()`, `WithSourceScheduler()`, `WithSourceFile()`
- `NoGeneratorError` for missing generator lookups

### Task 2: Shared format helpers and env var substitution
- `FormatTime(duration, scheduler)` for all 6 schedulers (GEN-06): Slurm D-HH:MM:SS, PBS/GE/HTCondor/LL HH:MM:SS, LSF integer minutes with ceiling
- `FormatMemory(mem, scheduler)` normalizes across formats (GEN-07): Slurm/GE use G/M, PBS uses gb/mb, LSF/HTCondor/LL use plain integers
- `FormatProvenance()` generates translation comment headers
- `SubstituteEnvVars(body, src, tgt)` translates variables via `envvar.GlobalTable` (GEN-09, ENV-05) with longest-first replacement
- 44 tests covering all schedulers and edge cases

### Task 3: Slurm generator implementation
- `SlurmGenerator` implementing `generator.Generator` (GEN-02)
- Produces: shebang, provenance header, #SBATCH directives in canonical order, environment exports, translated script body
- GPU directive: `--gres=gpu:TYPE:COUNT` or `--gres=gpu:COUNT`
- All long-form flags only
- 13 test functions covering basic, GPU, all-fields, empty-omitted, provenance, env-var-translation, directive ordering, registry integration

## Decisions Made

| Decision | Rationale |
|----------|-----------|
| Generator mirrors Parser architecture | Consistency across codebase, familiar patterns |
| Functional options on Generate() not constructor | Per-call flexibility (provenance, source scheduler vary per invocation) |
| FormatTime dispatches per scheduler string | Single entry point, scheduler logic encapsulated |
| FormatMemory prefers GB suffix when exact | Cleaner output, matches common convention |
| Longest-first env var replacement | Prevents $SLURM_JOB_NAME being partially matched by $SLURM_JOB_N |
| Canonical directive ordering | Reproducible output, easier to diff/review |

## Deviations from Plan

None - plan executed exactly as written.

## Verification

- `go build ./pkg/hpcparser/generator/...` -- compiles clean
- `go build ./pkg/hpcparser/schedulers/slurm/...` -- compiles clean
- `go test ./pkg/hpcparser/generator/... -count=1` -- 44 tests pass
- `go test ./pkg/hpcparser/schedulers/slurm/... -run Generator -count=1` -- 13 tests pass
- `go vet ./pkg/hpcparser/generator/... ./pkg/hpcparser/schedulers/slurm/...` -- clean

## Next Phase Readiness

Plans 19-02 through 19-04 can proceed. They will:
- Implement PBS, LSF, GridEngine, HTCondor, LoadLeveler generators using the same interface
- Use FormatTime, FormatMemory, SubstituteEnvVars shared helpers
- Register all generators in the GeneratorRegistry
