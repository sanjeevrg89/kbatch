---
phase: 20-coverage-matrix
plan: 01
subsystem: coverage
tags: [coverage, types, registry, interface]
depends_on: []
provides: [CoverageStatus, DirectiveCoverage, CoverageReporter, Registry]
affects: [20-02, 20-03, 20-04, 20-05]
tech-stack:
  added: []
  patterns: [interface-registry, sync.RWMutex]
key-files:
  created:
    - pkg/hpcparser/coverage/types.go
    - pkg/hpcparser/coverage/reporter.go
    - pkg/hpcparser/coverage/registry.go
    - pkg/hpcparser/coverage/registry_test.go
  modified: []
decisions:
  - CoverageStatus uses string constants for JSON readability (not iota)
  - CoverageReporter interface mirrors Generator pattern with Name() + Coverage()
  - Registry uses sync.RWMutex for thread-safe concurrent access
  - Register replaces existing reporter on name collision (last-wins)
metrics:
  duration: 1m 27s
  completed: 2026-03-14
---

# Phase 20 Plan 01: Coverage Types, Interface, and Registry Summary

**One-liner:** Coverage package foundation with CoverageStatus/DirectiveCoverage types, CoverageReporter interface, and thread-safe Registry

## What Was Done

### Task 1: Coverage types and CoverageReporter interface
- Created `types.go` with `CoverageStatus` string type (4 constants: supported, partial, ignored, unsupported)
- Created `DirectiveCoverage` struct with 6 fields: Directive, Aliases, Status, MapsTo, Notes, Tested
- All fields have JSON tags; Notes, Aliases, Tested use `omitempty`
- Created `reporter.go` with `CoverageReporter` interface: `Name() string` and `Coverage() []DirectiveCoverage`

### Task 2: Thread-safe coverage registry with tests
- Created `registry.go` with `Registry` struct using `sync.RWMutex`
- Methods: `Register` (case-normalized), `Get` (case-insensitive), `List` (sorted), `All` (full coverage map)
- `NoCoverageError` type for missing scheduler lookup
- Created comprehensive tests: table-driven Register/Get, replacement, List sorting, All aggregation, concurrent access with race detector

## Verification

- `go build ./pkg/hpcparser/coverage/...` -- compiles clean
- `go test ./pkg/hpcparser/coverage/... -v -race` -- 8 tests pass, race-clean
- `go vet ./pkg/hpcparser/coverage/...` -- no issues

## Deviations from Plan

None -- plan executed exactly as written.

## Decisions Made

| Decision | Rationale |
|----------|-----------|
| CoverageStatus as string constants | JSON readability, consistent with ConstraintOp pattern from Phase 17 |
| CoverageReporter mirrors Generator interface | Name() + main method pattern established in Phase 19 |
| Registry uses sync.RWMutex | Matches generator/registry.go pattern for thread safety |
| Register replaces on collision | Same semantics as generator registry, allows override |

## Next Phase Readiness

This plan provides the foundation types that all subsequent Phase 20 plans depend on:
- Plans 02-03: Per-scheduler coverage tables implement CoverageReporter and register with Registry
- Plan 04: Equivalence matrix builder consumes Registry.All()
- Plan 05: CLI coverage command uses Registry.Get/List
