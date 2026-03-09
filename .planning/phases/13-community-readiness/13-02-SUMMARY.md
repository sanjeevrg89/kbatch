---
phase: 13-community-readiness
plan: 02
subsystem: community
tags: [github-templates, issue-templates, pr-template, versioning, semver]
depends_on:
  requires: []
  provides: ["issue-templates", "pr-template", "versioning-policy"]
  affects: []
tech-stack:
  added: []
  patterns: ["github-issue-forms-yaml", "semver-policy"]
key-files:
  created:
    - .github/ISSUE_TEMPLATE/bug_report.yml
    - .github/ISSUE_TEMPLATE/feature_request.yml
    - .github/ISSUE_TEMPLATE/config.yml
    - .github/PULL_REQUEST_TEMPLATE.md
    - VERSIONING.md
  modified: []
decisions:
  - id: "problem-first-feature-requests"
    choice: "Feature request template leads with problem statement"
    rationale: "Forces contributors to articulate the need before jumping to solutions"
  - id: "1-minor-deprecation-window"
    choice: "Deprecated features kept for at least 1 minor release"
    rationale: "Practical for a solo-maintained project; removal only in next major"
metrics:
  duration: "2 min"
  completed: "2026-03-09"
---

# Phase 13 Plan 02: Issue/PR Templates and Versioning Policy Summary

GitHub issue forms, PR template, and semantic versioning policy for contributor guidance.

## Tasks Completed

| Task | Name | Commit | Key Files |
|------|------|--------|-----------|
| 1 | Create GitHub issue and PR templates | da7dbd2 | bug_report.yml, feature_request.yml, config.yml, PULL_REQUEST_TEMPLATE.md |
| 2 | Create VERSIONING.md | a9764f7 | VERSIONING.md |

## What Was Built

### GitHub Issue Templates (YAML Forms)

**Bug report** (`bug_report.yml`): Collects scheduler type (dropdown with 7 options), job script content, expected vs actual output, and version info. All 4 fields are required. Auto-labels with "bug".

**Feature request** (`feature_request.yml`): Problem-first framing with required "What problem does this solve?" and "Describe your proposed solution" fields plus optional alternatives. Auto-labels with "enhancement".

**Config** (`config.yml`): Blank issues enabled for anything that does not fit templates.

### PR Template

Provides a "What does this PR do?" description section and a checklist: tests added/updated, documentation updated, `go build ./...` passes, `go test ./...` passes.

### Versioning Policy

VERSIONING.md defines:
- Semantic Versioning 2.0 adherence
- Breaking changes: JobSpec field removal/rename, CLI flag/subcommand changes, Go API signature changes in `pkg/hpcparser`, Python SDK public API changes
- Non-breaking: new fields, new schedulers, bug fixes, performance improvements
- Deprecation: at least 1 minor release warning, removal only in next major
- Stability guarantees table covering `pkg/hpcparser`, internals, CLI, and Python SDK

## Deviations from Plan

None - plan executed exactly as written.

## Decisions Made

1. **Problem-first feature requests** - Template leads with "What problem does this solve?" to encourage need-driven requests over solution-driven ones.
2. **1-minor deprecation window** - Deprecated features remain for at least 1 minor release; removal only in next major version. Practical for solo-maintained project.

## Next Phase Readiness

This is the final plan in the final phase. All community readiness artifacts are now in place:
- Plan 13-01: LICENSE, CODE_OF_CONDUCT, SECURITY.md, CONTRIBUTING.md
- Plan 13-02: Issue/PR templates, VERSIONING.md

The repository is ready for public open source release.
