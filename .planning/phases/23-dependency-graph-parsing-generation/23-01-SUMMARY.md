---
phase: 23-dependency-graph-parsing-generation
plan: 01
subsystem: hpcparser
tags: [lsf, dependency-parsing, recursive-descent, tokenizer, ir, tdd]

# Dependency graph
requires:
  - phase: 21-ir-foundation-types
    provides: DependencyExpr, DependencyType, DependencyOp types and constants
  - phase: 22-array-job-parsing-generation
    provides: ArraySpec parsing pattern in LSF package (structural reference)
provides:
  - ParseLSFDependency function: tokenizes and recursively descends LSF -w boolean expressions into DependencyExpr AST
  - lsfDepParser: recursive descent parser with correct AND > OR > NOT precedence
  - tokenizeLSFDep: character-level tokenizer with array bracket absorption
affects:
  - 23-02 through 23-04: other scheduler dependency parsers can reference this pattern
  - Integration of DependencyExpr into LSF parser.go -w directive handling

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Recursive descent grammar: OR(lowest) -> AND -> NOT -> primary -> condition"
    - "Tokenizer absorbs bracket suffixes into idents (job[1-10] = single tokIdent)"
    - "Flat flattening: consecutive same-op chains collapsed into single AND/OR node"
    - "Exit code duality: plain int -> ExitCode field; relational op -> Raw field"

key-files:
  created:
    - pkg/hpcparser/schedulers/lsf/lsf_dep_parser.go
    - pkg/hpcparser/schedulers/lsf/lsf_dep_parser_test.go
  modified: []

key-decisions:
  - "AND has higher precedence than OR; NOT is highest — grammar enforces this structurally"
  - "Array bracket contents absorbed during tokenization (not a separate parsing concern)"
  - "Relational exit specs (!=, >=, etc.) stored in Raw on leaf node; integer exit codes in ExitCode field"
  - "Unknown condition names return hard errors (not best-effort) — caller emits SeverityWarning"
  - "Consecutive same-op chains flattened: done(A) && done(B) && done(C) -> AND with 3 children, not nested AND(AND, C)"

patterns-established:
  - "TDD red-green-refactor: failing test file committed first, then implementation, then refactor"
  - "Condition-to-DependencyType map: lsfConditionMap drives all 7 LSF condition keywords"
  - "parseJobRef handles both tokIdent and tokInt allowing numeric job IDs"

# Metrics
duration: 4min
completed: 2026-03-17
---

# Phase 23 Plan 01: LSF -w Recursive Descent Dependency Parser Summary

**Hand-rolled tokenizer and recursive descent parser for LSF `-w` boolean dependency expressions, producing typed DependencyExpr AST with correct AND>OR precedence, exit code parsing, and array target support**

## Performance

- **Duration:** 4 min
- **Started:** 2026-03-17T14:11:21Z
- **Completed:** 2026-03-17T14:14:53Z
- **Tasks:** 1 (TDD: RED -> GREEN -> REFACTOR)
- **Files modified:** 2

## Accomplishments

- Tokenizer handles 12 token types including multi-char operators (&&, ||, !=, >=, etc.) and absorbs array bracket suffixes into identifier tokens so `job[1-10]` is a single token
- Recursive descent parser implements grammar: or_expr -> and_expr ("||" and_expr)* ensuring AND binds tighter than OR without precedence tables
- All 7 LSF condition keywords mapped: done->afterok, exit->afterfail, ended->afterany, started->afterstart, post_done->afterok, post_err->afterfail, numexit->afterfail
- Exit code duality: plain integers stored in ExitCode field; relational operators (!=, >=, <=, etc.) stored in Raw field for round-trip fidelity
- 17 table-driven TDD test cases all pass covering simple conditions, precedence, nested parens, complex nesting, all condition types, array targets, quoted input, empty input, and error cases

## Task Commits

Each task was committed atomically:

1. **Task 1: LSF dependency tokenizer + recursive descent parser (TDD)** - `fec33cc` (feat)

**Plan metadata:** (docs commit follows)

_Note: TDD task produced a single combined commit after full red->green->refactor cycle_

## Files Created/Modified

- `pkg/hpcparser/schedulers/lsf/lsf_dep_parser.go` - Tokenizer (`tokenizeLSFDep`), parser struct (`lsfDepParser`), condition map (`lsfConditionMap`), and public API (`ParseLSFDependency`)
- `pkg/hpcparser/schedulers/lsf/lsf_dep_parser_test.go` - 17 test cases in `TestParseLSFDependency` covering all grammar rules and edge cases

## Decisions Made

- **Bracket absorption in tokenizer**: `job[1-10]` becomes a single `tokIdent` token during lexing. This avoids the parser needing to know about array index syntax and keeps `parseJobRef` simple.
- **Flat same-op flattening**: Consecutive AND or OR chains are collapsed into a single interior node with N children. This produces cleaner AST inspection (`len(Children) == 2` for `A && B`, not nested nodes) and matches how callers use the tree.
- **Hard error on unknown condition**: `bogus(job1)` returns an error rather than a best-effort DepAfterAny leaf. The LSF parser.go caller handles this with a SeverityWarning diagnostic and nil DependencyExpr.
- **Raw on root always set to original input**: Even when a leaf's Raw is set to a relop string, `ParseLSFDependency` overwrites it with the full original expression for root-level round-trip.

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

- `ParseLSFDependency` is ready for integration into `lsf/parser.go` `applyMappingDetailed` for the `Dependencies` case
- Pattern established for phases 23-02 through 23-04 (Slurm, PBS, SGE dependency parsing)
- No blockers

---
*Phase: 23-dependency-graph-parsing-generation*
*Completed: 2026-03-17*
