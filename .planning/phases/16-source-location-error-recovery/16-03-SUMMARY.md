---
phase: 16
plan: 03
subsystem: error-diagnostics
tags: [levenshtein, suggestion-engine, formatter, diagnostics, ansi]
depends_on:
  requires: ["16-01"]
  provides: ["suggestion-engine", "error-formatters"]
  affects: ["16-04", "16-05"]
tech-stack:
  added: []
  patterns: ["fuzzy-matching", "compiler-style-diagnostics", "multi-format-output"]
key-files:
  created:
    - pkg/hpcparser/errors/suggestion.go
    - pkg/hpcparser/errors/suggestion_test.go
    - pkg/hpcparser/errors/formatter.go
    - pkg/hpcparser/errors/formatter_test.go
  modified: []
decisions:
  - id: "16-03-01"
    decision: "Levenshtein threshold: max distance 2 for short flags, 3 for flags >8 chars"
    rationale: "Prevents false-positive suggestions on very different strings"
  - id: "16-03-02"
    decision: "Single-char flags never get suggestions"
    rationale: "Too many false positives when edit distance between -N/-l/-q is always 1"
  - id: "16-03-03"
    decision: "Typo patterns use compiled regexps initialized at package init"
    rationale: "Avoid recompilation per call; patterns are static"
metrics:
  duration: "~3 min"
  completed: "2026-03-10"
  tasks: 2/2
  tests: 13
---

# Phase 16 Plan 03: Suggestion Engine & Error Formatters Summary

**One-liner:** Levenshtein fuzzy matching for directive typos plus three-format diagnostic output (rich/compact/JSON)

## Tasks Completed

| Task | Name | Commit | Key Files |
|------|------|--------|-----------|
| 1 | Suggestion engine | ab956c7 | suggestion.go, suggestion_test.go |
| 2 | Error formatters | 8cdd493 | formatter.go, formatter_test.go |

## What Was Built

### Suggestion Engine (suggestion.go)
- **LevenshteinDistance**: Standard DP edit distance, Unicode-safe via rune conversion
- **KnownDirectives**: Per-scheduler directive tables for all 6 schedulers (slurm, pbs, lsf, gridengine, htcondor, loadleveler)
- **SuggestDirective**: Finds closest match within edit distance threshold; tie-breaks alphabetically
- **DetectTypo**: Regex-based detection of common patterns (--mem 4G vs --mem=4G, --time space, --gres space)
- **DetectCrossScheduler**: Identifies foreign scheduler directive prefixes in scripts

### Error Formatters (formatter.go)
- **FormatRich**: Compiler-style output with source lines, caret underlines (^^^), colored severity labels, help suggestions, summary counts
- **FormatCompact**: file:line:col: severity: message format (parseable by VS Code, vim quickfix, emacs)
- **FormatJSON**: json.MarshalIndent of diagnostics array for machine consumption
- **SeverityColor**: ANSI color mapping helper (red=error, yellow=warning, cyan=info)

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] ANSI color leak in no-color mode**
- **Found during:** Task 2 test run
- **Issue:** The "help:" prefix used colorGray unconditionally, even when useColor=false
- **Fix:** Gated gray/reset strings on useColor flag
- **Files modified:** formatter.go
- **Commit:** 8cdd493

## Decisions Made

1. **Levenshtein threshold scaling** -- max distance 2 for flags <= 8 chars, max distance 3 for longer flags. Prevents false suggestions.
2. **Single-char flag exclusion** -- Never suggest for flags with len <= 2 (-N, -l, etc.) since all are distance 1 from each other.
3. **Compiled regex for typo detection** -- Patterns compiled once at init() to avoid per-call overhead.

## Next Phase Readiness

Plan 16-04 (remaining parsers) can use SuggestDirective and DetectTypo directly.
Plan 16-05 (CLI) can use FormatRich/FormatCompact/FormatJSON for output formatting.
No blockers identified.
