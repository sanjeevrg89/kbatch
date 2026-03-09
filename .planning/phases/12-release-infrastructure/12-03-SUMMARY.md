---
phase: 12
plan: 03
subsystem: release-infrastructure
tags: [github-actions, goreleaser, pypi, trusted-publishing, release-workflow]
depends_on: [12-01, 12-02]
provides:
  - Unified release workflow triggered by git tag push
  - GoReleaser job for binaries, Docker images, Homebrew formula
  - PyPI publish job with trusted publishing (id-token)
  - CHANGELOG.md release notes extraction via awk
affects:
  - 12-04 (install script references release artifacts from this workflow)
tech_stack:
  added: [goreleaser-action-v7, gh-action-pypi-publish]
  patterns: [trusted-publishing, tag-triggered-pipeline, changelog-extraction]
key_files:
  created: []
  modified:
    - .github/workflows/release.yml
  deleted:
    - .github/workflows/build-wheels.yml
decisions:
  - Trusted publishing (id-token write) instead of PyPI API token for zero-secret PyPI deploys
  - PyPI job builds linux/amd64 binary only (matching SDK design from Phase 5)
  - Version synced to pyproject.toml via sed from git tag at publish time
metrics:
  duration: 1 min
  completed: 2026-03-09
---

# Phase 12 Plan 03: Unified Release Workflow Summary

Replaced outdated release.yml (manual binary builds + softprops release) and build-wheels.yml (cibuildwheel multi-OS) with a single tag-triggered workflow: goreleaser for Go binaries/Docker/Homebrew, then PyPI publish with trusted publishing.

## What Was Done

### Task 1: Replace release.yml with goreleaser + PyPI workflow
- Replaced entire release.yml with two-job workflow triggered on `v*` tag push
- **goreleaser job:** full git history checkout, Go setup from go.mod, awk-based CHANGELOG.md extraction for release notes, GHCR Docker login, goreleaser-action v7 with `release --clean --release-notes`
- **pypi-publish job:** runs after goreleaser succeeds, builds linux/amd64 Go binary, syncs version from git tag to pyproject.toml via sed, builds sdist+wheel, publishes via pypa/gh-action-pypi-publish with trusted publishing
- Top-level permissions: contents write, packages write, id-token write
- PyPI job uses `environment: pypi` for trusted publisher verification

### Task 2: Delete outdated build-wheels.yml
- Removed `.github/workflows/build-wheels.yml` from disk
- File was untracked (never committed), so no git deletion needed
- Superseded by the pypi-publish job in the unified release.yml

## Deviations from Plan

None - plan executed exactly as written.

## Verification Results

1. YAML syntax valid (python3 yaml.safe_load passes)
2. Key patterns confirmed: goreleaser-action, pypi-publish, CHANGELOG.md, fetch-depth: 0
3. build-wheels.yml no longer exists on disk

## Commits

| Commit | Type | Description |
|--------|------|-------------|
| df0087b | feat | Replace release.yml with goreleaser + PyPI workflow |
