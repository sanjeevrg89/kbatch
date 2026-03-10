# Phase 6: Testing Infrastructure - Context

**Gathered:** 2026-03-03
**Status:** Ready for planning

## Phase Boundary

Production-ready testing infrastructure with comprehensive coverage, fuzzing for robustness, fixture library of real-world scripts, and CI/CD pipeline. This phase builds quality infrastructure — it does not add new parsing capabilities.

## Implementation Decisions

### Coverage Targets
- **95% coverage for parsers** (pkg/hpcparser/*) — parsers are critical
- **80% coverage overall** for the rest of the codebase
- **Block PRs** that drop coverage below target
- **Full report** with per-parser, per-package, and overall metrics
- **Public badge** in README showing coverage percentage

### Fuzzing Scope
- **Fuzz everything**: parsers, CLI commands, Python SDK subprocess calls
- **CI duration**: 30 seconds per target
- **Nightly duration**: 10 minutes per target (more thorough)
- **Crash handling**: Auto-create GitHub issues with reproduction details
- **Corpus**: Reuse fixture library as fuzzing seed corpus

### Fixture Sources
- **Hybrid approach**: handcrafted edge cases + public real-world examples
- **5-10 fixtures per scheduler** (30-60 total across 6 schedulers)
- **Organization**: By scheduler subdirectory with feature tags in filenames
  - Example: `testdata/slurm/array-jobs-basic.sh`, `testdata/pbs/gpu-request.sh`
- **Validation**: All fixtures validated for correctness, exclude invalid ones

### CI/CD Scope
- **Full release pipeline**: tests, coverage, linting, binary builds, wheel building, release automation
- **OS matrix**: Linux + macOS + Windows (all platforms)
- **Required checks**: All PRs must pass CI before merge
- **Triggers**: Run on all branches (not just PRs and main)

## Claude's Discretion

- Exact fuzzing framework (go native fuzzing vs external)
- Coverage tool selection (go tool cover integration)
- CI provider specifics (GitHub Actions assumed)
- Fixture file naming conventions beyond scheduler + feature tag

## Specific Ideas

- "Parsers are critical infrastructure — they should have near-complete coverage"
- "Reuse fixtures as fuzzing corpus — no need to maintain two sets of test data"
- "CI on all branches helps catch issues early in feature development"

## Deferred Ideas

- Performance benchmarking in CI — future phase if needed
- Security scanning (static analysis, dependency auditing) — add to backlog
- Integration tests against real scheduler commands — out of scope for now

---

*Phase: 06-testing-infrastructure*
*Context gathered: 2026-03-03*
