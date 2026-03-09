# Phase 13: Community Readiness - Context

**Gathered:** 2026-03-09
**Status:** Ready for planning

<domain>
## Phase Boundary

Add governance files and contribution infrastructure so the repository meets expectations of a professional open source project. This includes LICENSE, CODE_OF_CONDUCT, SECURITY.md, issue/PR templates, and versioning policy. No new features or code changes.

</domain>

<decisions>
## Implementation Decisions

### License
- Apache 2.0 (full text at repo root)
- Copyright holder: Sanjeev Ganjihal
- Copyright year: 2026 (single year, not range)

### Governance tone
- Professional and warm — welcoming but with clear expectations
- CODE_OF_CONDUCT enforcement: use GitHub's built-in private reporting (not email)
- Contributor Covenant as the base

### Security disclosure
- SECURITY.md with private vulnerability reporting via GitHub
- No public issue filing for security bugs
- Response timeline: Claude's discretion (appropriate for solo-maintained project)

### Bug report template
- Required fields: scheduler type, script content, expected vs actual output, version info (hpcparser version, OS, Go/Python version)
- All 4 fields required for a complete bug report

### Feature request template
- Structure: "What problem does this solve?" + "Describe your proposed solution"
- Problem-first framing

### PR template
- Checklist items: tests added/updated, docs updated, `go build` passes
- Free-text section for description of changes (what and why)

### Versioning policy
- Breaking changes defined as: JobSpec field removal/rename, CLI flag/subcommand removal/rename, Go API signature changes (pkg/hpcparser exports), Python SDK public class/method changes
- All of these trigger a major version bump
- Deprecation approach: Claude's discretion

### Claude's Discretion
- Versioning policy file location (VERSIONING.md vs README section)
- Deprecation window length (1 vs 2 minor versions)
- SECURITY.md response timeline specifics
- Exact Contributor Covenant version
- Issue template YAML config (labels, assignees)

</decisions>

<specifics>
## Specific Ideas

No specific requirements — open to standard approaches for open source governance files.

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope.

</deferred>

---

*Phase: 13-community-readiness*
*Context gathered: 2026-03-09*
