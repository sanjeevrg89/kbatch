---
phase: 17-resource-constraint-parsing
plan: 02
subsystem: parser
tags: [slurm, constraint, participle, ast, grammar]

# Dependency graph
requires:
  - phase: 17-01
    provides: "ConstraintExpr IR type with FlatFeatures() and String()"
provides:
  - "ParseSlurmConstraint() function for --constraint expressions"
  - "Left-to-right precedence parser (no implicit AND>OR)"
  - "Support for feature counts, matching OR brackets, grouping"
affects: [17-04, 17-05]

# Tech tracking
tech-stack:
  added: ["github.com/alecthomas/participle/v2@v2.1.4"]
  patterns: ["participle grammar DSL for constraint parsing", "left-associative folding of flat operator chains"]

key-files:
  created:
    - "pkg/hpcparser/constraint/slurm.go"
    - "pkg/hpcparser/constraint/slurm_grammar.go"
    - "pkg/hpcparser/constraint/slurm_test.go"
  modified:
    - "go.mod"
    - "go.sum"

key-decisions:
  - "Grammar types in separate slurm_grammar.go file (participle struct tags trigger go vet -structtag warnings)"
  - "Left-to-right folding with same-op flattening: chains of same operator produce flat n-ary nodes"
  - "participle v2.1.4 with custom lexer.MustSimple for Slurm token set"

patterns-established:
  - "Constraint parser pattern: lexer + participle grammar -> fold to IR left-associative"
  - "Grammar types isolated in *_grammar.go to document go vet structtag expectations"

# Metrics
duration: 3min
completed: 2026-03-11
---

# Phase 17 Plan 02: Slurm Constraint Parser Summary

**Slurm --constraint parser with participle/v2 supporting left-to-right precedence, feature counts, matching OR brackets, and round-trip fidelity**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-11T18:50:39Z
- **Completed:** 2026-03-11T18:54:00Z
- **Tasks:** 2
- **Files modified:** 5

## Accomplishments
- Slurm constraint expression parser handling &, |, (), [], *N syntax
- Left-to-right precedence correctly implemented (foo&bar|baz -> Or(And(foo,bar),baz))
- 29 test cases covering features, precedence, grouping, brackets, round-trip, errors
- FlatFeatures() backward-compatible flat feature extraction verified

## Task Commits

Each task was committed atomically:

1. **Task 1: Add participle/v2 and implement parser** - `b917c77` (feat)
2. **Task 2: Comprehensive tests** - `1d3bf2d` (test)

**Plan metadata:** TBD (docs: complete plan)

## Files Created/Modified
- `pkg/hpcparser/constraint/slurm.go` - ParseSlurmConstraint() public API, IR conversion, left-associative folding
- `pkg/hpcparser/constraint/slurm_grammar.go` - Participle grammar types (lexer, expression, term, feature, matchOr)
- `pkg/hpcparser/constraint/slurm_test.go` - 29 table-driven tests + 7 FlatFeatures tests (391 lines)
- `go.mod` - Added participle/v2 dependency
- `go.sum` - Updated checksums

## Decisions Made
- Grammar types extracted to separate `slurm_grammar.go` file to isolate participle's non-standard struct tags from main parser logic and document the `go vet -structtag` expectation
- Left-to-right folding flattens chains of the same operator into n-ary nodes (e.g., a&b&c -> And(a,b,c) with 3 children, not nested binary And nodes)
- MatchOr grammar simplified to `"[" @Ident ( "|" @Ident )* "]"` since bracket contents are always simple identifiers in Slurm

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
- `go vet` reports struct tag format warnings on participle grammar types (expected, documented in slurm_grammar.go). `go vet -structtag=false` is clean. No other vet issues.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- ParseSlurmConstraint() ready for integration into Slurm parser directive handling (17-04)
- IR ConstraintExpr types verified working with FlatFeatures() and String() round-trip
- Python SDK constraint models (17-05) can deserialize the JSON output

---
*Phase: 17-resource-constraint-parsing*
*Completed: 2026-03-11*
