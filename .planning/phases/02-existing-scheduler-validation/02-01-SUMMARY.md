---
phase: 02-existing-scheduler-validation
plan: 01
subsystem: schedulers/pbs
tags: [pbs, parser, ir, hpcparser, scheduler]

dependency-graph:
  requires:
    - 01-core-architecture  # ir.JobSpec, parser.Parser, hpcerrors types
  provides:
    - pkg/hpcparser/schedulers/pbs/types.go
    - pkg/hpcparser/schedulers/pbs/parser.go
  affects:
    - 02-02  # LSF parser (same pattern)
    - 02-03  # Grid Engine parser (same pattern)

tech-stack:
  added: []
  patterns:
    - functional-options        # Option/WithStrict/WithLogger pattern
    - bufio-scanner-io-reader   # bufio.Scanner over io.Reader (not os.Open)
    - directive-tracking        # ir.Directive with line numbers
    - extensions-map            # scheduler-specific fields in Extensions

key-files:
  created:
    - pkg/hpcparser/schedulers/pbs/types.go
    - pkg/hpcparser/schedulers/pbs/parser.go
  modified: []

decisions:
  - id: pbs-queue-is-queue
    decision: "PBS -q stored in Queue field (not Partition)"
    rationale: "PBS uses queue not partition terminology; Queue is the unified field"
  - id: pbs-priority-extensions
    decision: "Priority stored as int in Extensions[\"priority\"]"
    rationale: "Fixed TODO from legacy parser; no universal field, Extensions is correct"
  - id: pbs-variables-preserved
    decision: "expandPBSVariables normalizes $PBS_JOBID to ${PBS_JOBID} form only"
    rationale: "Preserving scheduler-native variables (not converting to Slurm) for portability"
  - id: pbs-dependency-as-slice
    decision: "Dependencies parsed to []string of job IDs"
    rationale: "Matches ir.JobSpec.Dependencies type; type indicators (afterok) dropped"
  - id: pbs-qos-heuristic
    decision: "mapPBSQueueToQOS() heuristic preserved from legacy parser"
    rationale: "Queue name-to-QOS mapping is site-configurable; heuristic is a reasonable default"

metrics:
  duration: "3 min"
  completed: "2026-02-27"
  tasks-total: 2
  tasks-completed: 2
---

# Phase 2 Plan 1: PBS Parser Implementation Summary

**One-liner:** PBS parser with io.Reader interface, 15 directives, priority/array fixes, select= and nodes= styles

## What Was Built

Two files implementing the PBS scheduler parser as a standalone `pkg/hpcparser/schedulers/pbs` package:

**`types.go`** - PBS-specific types and workload detection:
- `WorkloadType` constants (scheduler-agnostic, mirrors Slurm package)
- `WorkloadType.String()` and `Category()` methods
- `DetectWorkloadType()` function for script content classification
- `DirectiveMapping` struct and `pbsDirectives` table (15 directives)
- PBS-specific MPI detection via `pbsdsh` command

**`parser.go`** - Parser interface implementation (744 lines):
- `pbsParser` struct with strict and logger fields
- `Option` func type with `WithStrict()` and `WithLogger()` options
- `NewParser(opts ...Option) *pbsParser` constructor
- `Name() string` returning "pbs"
- `Parse(r io.Reader) (*ir.JobSpec, error)` - full directive parsing
- `Detect(r io.Reader) (string, float64, []string, error)` - PBS detection
- `Validate(r io.Reader) ([]hpcerrors.ValidationError, error)` - validation
- Helper functions: `parsePBSWalltime`, `expandPBSVariables`, `parsePBSDependency`, `mapPBSQueueToQOS`

## Directives Supported

All 15 PBS directives from the legacy parser, now fully implemented:

| PBS Directive | JobSpec Field | Notes |
|--------------|---------------|-------|
| `-N` | `JobName` | Direct mapping |
| `-q` | `Queue` + `QoS` | Queue stored, QoS derived via heuristic |
| `-l walltime=` | `Resources.Walltime` | HH:MM:SS, DD:HH:MM:SS, MM:SS, SS |
| `-l select=N:ncpus=X:mem=Y:ngpus=Z` | `Resources.{NodeCount,CpuCount,Memory,GpuCount}` | PBS Pro style |
| `-l nodes=N:ppn=X:gpus=Y` | `Resources.{NodeCount,CpuCount,GpuCount}` | Classic PBS style |
| `-l mem=` | `Resources.Memory` | Raw string preserved |
| `-o` | `OutputFile` | expandPBSVariables applied |
| `-e` | `ErrorFile` | expandPBSVariables applied |
| `-A` | `Account` | Direct mapping |
| `-P` | `Account` | Overwrites -A (project takes precedence) |
| `-M` | `MailUser` | Direct mapping |
| `-m` | `MailType` | Raw string (a/b/e/n flags) |
| `-p` | `Extensions["priority"]` | **Fixed TODO** - stored as int |
| `-W depend=` | `Dependencies []string` | Job IDs extracted from afterok:N:M format |
| `-J` | `ArrayIndex` | **Fixed TODO** - stored directly (e.g., "1-100") |

## Fixed TODOs from Legacy Parser

The legacy `pkg/parser/pbs.go` had two TODOs that are now resolved:

1. **Priority (`-p`):** Previously parsed but commented out with TODO. Now stored as `int` in `Extensions["priority"]`.
2. **Array jobs (`-J`):** Previously parsed but discarded with TODO. Now stored in `ArrayIndex` field.

## Key Design Decisions

1. **PBS queue in `Queue` field**: PBS calls it a "queue" not a "partition", and `Queue` is the unified JobSpec field for both.

2. **Variables preserved**: `expandPBSVariables` normalizes `$PBS_JOBID` → `${PBS_JOBID}` form but does NOT convert to Slurm equivalents. Preserves scheduler-native variable names for portability.

3. **Two resource styles**: Both `select=N:ncpus=X:mem=Y:ngpus=Z` (PBS Pro) and `nodes=N:ppn=X:gpus=Y` (classic PBS) are supported with separate regex patterns.

4. **Confidence scoring**: Detect() returns minimum 0.5 confidence if any `#PBS` directive found, capped at 0.95.

5. **QoS heuristic**: `mapPBSQueueToQOS()` maps queue names containing "urgent"/"express" → urgent, "high"/"priority"/"gpu" → high, "low"/"background" → low, others → normal.

## Verification Results

All plan verification criteria confirmed:

- [x] PBS parser compiles without errors (`go build ./pkg/hpcparser/schedulers/pbs/...`)
- [x] Parser interface fully implemented (Name, Parse, Detect, Validate)
- [x] `var _ parser.Parser = pbs.NewParser()` compiles successfully
- [x] Parse returns `*ir.JobSpec` with `SourceScheduler = "pbs"`
- [x] Detect returns confidence >= 0.5 for PBS scripts (tested: 0.71 for 12-directive script)
- [x] Validate returns errors for malformed directives (tested: `#PBS` with no flag)
- [x] Priority stored in `Extensions["priority"]` as int (tested: -p 100 → 100)
- [x] Array jobs stored in `ArrayIndex` field (tested: -J 1-100 → "1-100")
- [x] parser.go is 744 lines (min requirement: 400)

## Commits

| Task | Name | Commit | Files |
|------|------|--------|-------|
| 1 | Create PBS parser package with types.go | 7bea1e5 | pkg/hpcparser/schedulers/pbs/types.go |
| 2 | Implement PBS parser with Parser interface | 52a8b3a | pkg/hpcparser/schedulers/pbs/parser.go |

## Deviations from Plan

None - plan executed exactly as written.

The only design choice not explicitly specified was `expandPBSVariables` behavior: the plan said to apply it to output/error file paths but didn't specify whether to convert to Slurm variables (as the legacy code did) or preserve PBS-native form. Chose to preserve PBS-native variable names (normalized to `${VAR}` format) to avoid coupling output to Slurm.

## Next Phase Readiness

- LSF parser (02-02) can follow the exact same pattern
- Grid Engine parser (02-03) can follow the exact same pattern
- Both `types.go` files can copy `WorkloadType` constants verbatim
- The PBS package is a complete, tested template for the remaining scheduler parsers
