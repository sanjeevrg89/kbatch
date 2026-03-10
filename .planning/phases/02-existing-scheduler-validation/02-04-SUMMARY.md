---
phase: 02-existing-scheduler-validation
plan: 04
subsystem: documentation
tags: [docs, pbs, lsf, gridengine, slurm, directive-coverage]

dependency-graph:
  requires:
    - 02-01: PBS parser implementation
    - 02-02: LSF parser implementation
    - 02-03: Grid Engine parser implementation
  provides:
    - Scheduler package README.md files with directive coverage tables
    - Unified directive-coverage.md with cross-scheduler comparison
  affects:
    - Future phases: Any contributor working on new schedulers can reference the pattern
    - Phase 3 (HTCondor): Can follow the same documentation structure

tech-stack:
  added: []
  patterns:
    - Scheduler README.md with directive table + usage examples + known limitations
    - Unified cross-scheduler comparison in docs/directive-coverage.md

key-files:
  created:
    - pkg/hpcparser/schedulers/pbs/README.md
    - pkg/hpcparser/schedulers/lsf/README.md
    - pkg/hpcparser/schedulers/gridengine/README.md
    - docs/directive-coverage.md
  modified: []

decisions:
  - key: docs-verified-against-code
    value: All directive tables were derived from actual parser.go regex patterns, not research estimates
  - key: extension-fields-documented
    value: priority, exclusive, hold, cwd, workloadType, beginTime, requeue all documented with source directives
  - key: directive-maps-to-table
    value: Added explicit "| Directive | Maps To |" table at top of directive-coverage.md for quick lookup

metrics:
  duration: 6min
  completed: 2026-02-27
---

# Phase 2 Plan 4: Directive Coverage Documentation Summary

**One-liner:** Per-scheduler README.md files and unified `docs/directive-coverage.md` documenting all parser directive mappings verified against actual parser.go implementations.

## Tasks Completed

| # | Task | Commit | Files |
|---|------|--------|-------|
| 1 | Create README.md for each scheduler package | `87080f6` | pbs/README.md, lsf/README.md, gridengine/README.md |
| 2 | Create unified directive coverage document | `a63a6c7` | docs/directive-coverage.md |

## What Was Built

### Task 1: Scheduler Package README.md Files

Three README.md files created, one per scheduler package. Each README contains:

1. **Package overview** - scheduler name, directive prefix, brief description
2. **Installation** - module path reference
3. **Usage examples** - NewParser(), Parse(), Detect(), Validate() with code samples
4. **Supported Directives table** - verified against actual regex patterns in parser.go
5. **Detailed behavioral sections** - variable expansion, PE handling, node calculation, QoS heuristic
6. **Multiple script examples** - serial, MPI, GPU, array job scripts per scheduler
7. **Known Limitations** - documented gaps and edge cases
8. **Extension Fields** - what goes into spec.Extensions and why
9. **WorkloadType detection** - framework detection keywords

**PBS-specific content:**
- Both `-l select=` (PBS Pro) and `-l nodes=` (classic) syntaxes documented
- Variable expansion: `$PBS_JOBID` → `${PBS_JOBID}` (native form, not Slurm)
- Dual memory syntax: `-l mem=` per-job vs `select=N:mem=X` per-chunk

**LSF-specific content:**
- Node count calculation: `NodeCount = floor(totalCores / ptile)` explained
- `-R "span[ptile=]"` and `-R "span[hosts=]"` both documented
- `-G` (group) as account fallback when `-P` not present
- `%J` → `${LSF_JOBID}`, `%I` → `${LSF_JOBINDEX}` expansion

**Grid Engine-specific content:**
- False positive prevention: why `isSGEDirective()` exists
- PE mapping table: `smp`/`shared` → 1 node, `mpi`/`openmpi`/`mpich` → distributed
- Runtime priority: `h_rt` preferred over `s_rt`
- Memory priority: `h_vmem` preferred over `mem_free`
- SGE variables mapped to Slurm equivalents (documented as intentional)
- `-j y` merge deferred until after `-o` is seen

### Task 2: Unified Directive Coverage Document

`docs/directive-coverage.md` provides:

1. **Directive-to-JobSpec lookup table** (`| Directive | Maps To |`) - 30 rows, all four schedulers
2. **Quick reference cross-scheduler comparison** - feature × scheduler matrix
3. **JobSpec field mapping** - which directive sets which field for each scheduler
4. **Per-scheduler detailed reference** - format examples with notes
5. **Common patterns** - MPI, GPU, array, dependency, email examples across schedulers
6. **Extension fields reference** - all Extensions keys with types and sources
7. **QoS heuristic table** - queue name patterns to QoS values
8. **Confidence scoring** - how Detect() scores work
9. **Known gaps table** - feature support matrix
10. **Memory unit assumptions** - how each scheduler stores memory strings
11. **WorkloadType detection** - full keyword list

## Verification Checklist

- [x] PBS README.md exists with `## Supported Directives` section
- [x] LSF README.md exists with `## Supported Directives` section
- [x] Grid Engine README.md exists with `## Supported Directives` section
- [x] docs/directive-coverage.md exists with `| Directive | Maps To |` table
- [x] All directive tables match actual parser.go regex patterns (verified line-by-line)
- [x] Usage examples use correct import path and API
- [x] Known limitations documented per scheduler

## Deviations from Plan

None - plan executed exactly as written. All directive tables were verified against actual parser code rather than research estimates.

The research document (02-RESEARCH.md) noted several items as "TODO in code" (priority, array, hold for Grid Engine). These were all already implemented in the completed parsers from plans 02-01 through 02-03 and are documented accurately.

## Next Phase Readiness

Phase 2 plan 04 completes documentation of the three scheduler parsers. The phase has plans 01-04 complete:

- 02-01: PBS parser (complete)
- 02-02: LSF parser (complete)
- 02-03: Grid Engine parser (complete)
- 02-04: Documentation (complete)

Next work: Phase 3 (HTCondor) or further schedulers as defined in the roadmap. The HTCondor parser presents a challenge noted in STATE.md: it uses submit file format rather than directive-based comments.
