# Phase 12: Release Infrastructure - Context

**Gathered:** 2026-03-08
**Status:** Ready for planning

<domain>
## Phase Boundary

Automate binary releases, package distribution, and changelogs so users can install hpcparser via Homebrew, pip, or download pre-built binaries with zero build steps. Shell completion is built into the CLI (not separate files).

</domain>

<decisions>
## Implementation Decisions

### Binary distribution
- Linux only: linux/amd64 and linux/arm64 (no macOS or Windows binaries)
- Archive format: tar.gz
- Include a minimal Docker image (scratch-based, published to GHCR)
- Shell completion scripts generated at runtime via `hpcparser completion bash/zsh/fish`, not bundled in archives

### Homebrew tap
- Tap repo: sanjeevrg89/homebrew-tap (personal tap)
- Users install via: `brew install sanjeevrg89/tap/hpcparser`
- Both pre-built binary formula AND source formula available
- goreleaser auto-updates the tap formula on git tag push

### PyPI publishing
- Package name: `hpcparser` on PyPI
- Bundle pre-built Go binary for linux/amd64 in the package — `pip install hpcparser` just works
- Version sync: Python SDK version always matches Go binary version (1.1.0 = 1.1.0)
- Triggered by same git tag as Go release (single tag triggers both goreleaser and PyPI publish)

### Changelog
- Keep a Changelog format (keepachangelog.com) with Added/Changed/Fixed/Removed sections
- Document v1.0 (summary) and v1.1 (detailed)
- goreleaser extracts current version's section from CHANGELOG.md for GitHub Release notes

### Claude's Discretion
- goreleaser.yml internal structure and hook configuration
- Docker image base and labels
- PyPI workflow CI specifics (trusted publishing vs API token)
- Exact changelog wording for v1.0 summary

</decisions>

<specifics>
## Specific Ideas

No specific requirements — open to standard approaches for goreleaser, Homebrew taps, and PyPI publishing.

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope.

</deferred>

---

*Phase: 12-release-infrastructure*
*Context gathered: 2026-03-08*
