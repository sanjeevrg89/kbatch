---
phase: 12
plan: 02
subsystem: release
tags: [changelog, release-notes, keepachangelog]
dependency-graph:
  requires: []
  provides: [changelog, release-notes-extraction]
  affects: [12-03]
tech-stack:
  added: []
  patterns: [keep-a-changelog, awk-extraction]
key-files:
  created: [CHANGELOG.md]
  modified: []
decisions:
  - id: changelog-format
    choice: "Keep a Changelog 1.1.0"
    reason: "Standard format, awk-extractable for goreleaser"
metrics:
  duration: "33s"
  completed: "2026-03-09"
---

# Phase 12 Plan 02: CHANGELOG.md Summary

**One-liner:** Keep a Changelog format with v1.0 and v1.1 sections, awk-extractable for goreleaser release notes.

## What Was Done

### Task 1: Create CHANGELOG.md with v1.0 and v1.1 entries
Created `CHANGELOG.md` at repo root with three sections:
- **Unreleased** - empty placeholder for future changes
- **v1.1.0** - 16 Added items, 3 Changed items, 2 Fixed items covering multi-scheduler support, Python SDK, Sky Pilot integration, and more
- **v1.0.0** - 5 Added items covering initial Slurm parser release

Footer includes comparison links for GitHub.

**Commit:** `51c3456`

## Verification Results

- awk extraction for v1.1.0: produces valid release notes (Added, Changed, Fixed sections)
- awk extraction for v1.0.0: produces valid release notes (Added section)
- Version header count: 3 (Unreleased, 1.1.0, 1.0.0)

## Deviations from Plan

None - plan executed exactly as written.

## Decisions Made

| Decision | Rationale |
|----------|-----------|
| Keep a Changelog 1.1.0 format | Industry standard, awk-extractable for goreleaser |

## Next Phase Readiness

CHANGELOG.md is ready for goreleaser to extract per-version release notes using the awk one-liner pattern.
