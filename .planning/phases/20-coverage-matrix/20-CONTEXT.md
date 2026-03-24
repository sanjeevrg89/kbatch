# Phase 20 Context: Coverage Matrix

## Coverage Data Structure

**Status categories (4 levels):**
- `supported` — directive parsed and mapped to JobSpec field
- `partial` — directive recognized, only some values/modes handled
- `ignored` — directive recognized, intentionally not mapped (site-specific)
- `unsupported` — directive exists in scheduler, parser doesn't handle it

**Per-directive entry includes:**
- Canonical directive form (long form preferred)
- Aliases list (short forms, alternate spellings)
- Status (one of 4 categories above)
- Mapped JobSpec field path (e.g., `JobSpec.JobName`, `JobSpec.Memory`)
- Notes (for partial/ignored — what's missing or why)

**Source of truth:** Static `[]DirectiveCoverage` table declared alongside each parser. Not reflection, not code analysis — explicit tables that satisfy COV-02 "auto-generated from directive mapping tables."

## Cross-Scheduler Equivalence

**Concept granularity:** Fine-grained. `--mem` and `--mem-per-cpu` are separate concepts. Expect 40-50 concepts total.

**Derivation method:** Equivalence derived from shared JobSpec field paths. If Slurm `--mem` and PBS `mem=` both map to `JobSpec.Memory`, they're equivalent. Zero duplication — the per-parser DirectiveCoverage tables are the single source.

**Matrix cells:** Allow multiple directives per cell (some concepts have multiple directives in one scheduler).

**Unique directives:** Appear in matrix with empty cells for other schedulers. No separate "scheduler-specific" section — everything in one view.

## CLI Output Format

**Commands:**
- `hpcparser coverage` — per-scheduler directive table (default: markdown, `--format json` available)
- `hpcparser coverage matrix` — cross-scheduler equivalence view

**Filtering (all composable):**
- `--scheduler slurm` — filter to one scheduler
- `--status partial,unsupported` — filter by status
- `--concept memory` — filter by concept/field

**Summary stats:** Per-scheduler counts + percentages (e.g., "Slurm: 45/52 supported (86%), 3 partial, 4 unsupported").

## Test Coverage Verification

**Mode:** Report by default, `--verify` flag for CI gate (exits non-zero if gaps).

**Detection method:** Grep-based auto-detection. Scan `*_test.go` files for directive strings. Automatic, no manual `Tested` field maintenance.

**"Tested" means:** Directive string appears in test AND the mapped JobSpec field is asserted (not just parsed — the field value is checked).

**Display:** Test coverage appears as a column in the main `hpcparser coverage` output, not hidden behind a flag.

## Deferred Ideas

None identified during discussion.
