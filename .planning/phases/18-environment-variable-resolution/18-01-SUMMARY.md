---
phase: 18
plan: 01
subsystem: envvar-data-layer
tags: [environment-variables, cross-reference, classification, filename-patterns]
depends_on:
  requires: []
  provides: [envvar-tables, envvar-classification, filename-pattern-translation, detected-var-ir]
  affects: [18-02, 18-03, 18-04, 19]
tech_stack:
  added: []
  patterns: [bidirectional-indexed-table, single-pass-regex-replacement]
key_files:
  created:
    - pkg/hpcparser/envvar/doc.go
    - pkg/hpcparser/envvar/tables.go
    - pkg/hpcparser/envvar/tables_test.go
    - pkg/hpcparser/envvar/classify.go
    - pkg/hpcparser/envvar/classify_test.go
    - pkg/hpcparser/envvar/patterns.go
    - pkg/hpcparser/envvar/patterns_test.go
  modified:
    - pkg/hpcparser/ir/types.go
    - pkg/hpcparser/ir/types_test.go
decisions:
  - id: env-table-structure
    choice: "VarTable with dual-index maps (byCanonical + bySchedulerVar)"
    rationale: "O(1) lookup in both directions from single source of truth"
  - id: env-var-class-type
    choice: "VarClass iota with String() returning derivable/runtime"
    rationale: "Matches existing pattern (ConstraintOp), String() for JSON/display"
  - id: filename-pattern-replacement
    choice: "Single-pass regex replacement with longest-match-first"
    rationale: "Prevents compound pattern corruption (e.g., %A_%a)"
  - id: detected-var-location
    choice: "Line/Column ints on DetectedVar instead of embedded SourceLoc"
    rationale: "Simpler flat struct matching plan spec; avoids nested omitempty issues"
metrics:
  duration: "3 min 37 sec"
  completed: 2026-03-12
---

# Phase 18 Plan 01: Cross-Reference Tables and Classification Summary

**One-liner:** Exhaustive 34-entry env var cross-reference table across 6 schedulers with O(1) bidirectional lookup, classification, and filename pattern translation.

## What Was Done

### Task 1: IR types and envvar package foundation
- Added `DetectedVar` struct to `ir.JobSpec` with `omitempty` JSON tags (Name, Scheduler, Canonical, Class, Line, Column)
- Created `pkg/hpcparser/envvar/` package with doc.go, tables.go, tables_test.go
- Built `VarTable` with 34 entries covering all 6 schedulers (Slurm, PBS, LSF, Grid Engine, HTCondor, LoadLeveler)
- Dual-indexed: `byCanonical` map for canonical name lookup, `bySchedulerVar` nested map for scheduler:varname lookup
- Each entry classified as `Derivable` (with DerivableFrom field path) or `RuntimeOnly`
- Covers: job_id, job_name, queue, account, qos, node_count, ntasks, cpus_per_task, cpus_on_node, mem_per_node, mem_per_cpu, tasks_per_node, gpus, gpus_per_node, gpus_per_task, gpus_on_node, array_job_id, array_task_id, submit_dir, tmpdir, nodelist, node_id, proc_id, local_id, output_file, error_file, and scheduler-specific extras

### Task 2: Classification functions and filename pattern translation
- `Classify(sid, varName)` returns (canonical, class, found) from GlobalTable
- `Translate(varName, from, to)` converts variable names between schedulers
- `LookupBySchedulerVar` and `LookupByCanonical` return full entries
- `AllCanonicals()` returns sorted list of all canonical names
- `FilenameTokenTable` with 7 token types: job_id, array_job_id, array_index, job_name, user_name, hostname, task_id
- `TranslateFilenamePattern` handles percent-tokens (Slurm %j, LSF %J), env vars (PBS $PBS_JOBID), and macros (HTCondor $(ClusterId)) with single-pass replacement

## Deviations from Plan

None -- plan executed exactly as written.

## Decisions Made

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Table structure | VarTable with dual-index maps | O(1) both directions, single source of truth |
| VarClass representation | iota with String() method | Consistent with existing ConstraintOp pattern |
| Filename replacement | Single-pass regex, longest-match-first | Prevents compound pattern corruption |
| DetectedVar fields | Flat Line/Column ints | Simpler than embedding SourceLoc; matches plan spec |

## Test Results

35 tests passing:
- 8 table tests (size, canonical lookup, scheduler lookup, duplicates, completeness)
- 12 classify/translate tests (runtime, derivable, unknown, cross-scheduler)
- 13 filename pattern tests (all scheduler combinations, compounds, identity)
- 2 utility tests (VarClass.String, AllCanonicals sorted)

## Next Phase Readiness

Plan 18-02 (variable detection scanner) can proceed -- it depends on:
- GlobalTable for variable lookup during scanning (provided)
- SchedulerID constants for regex pattern selection (provided)
- DetectedVar on JobSpec for storing results (provided)
