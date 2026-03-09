# Roadmap: HPC Script Parser & Deployer

## Milestones

- v1.0 MVP - Phases 1-9 (shipped 2026-03-07)
- v1.1 Open Source Polish - Phases 10-15 (in progress)

## Phases

<details>
<summary>v1.0 MVP (Phases 1-9) - SHIPPED 2026-03-07</summary>

See `.planning/milestones/v1.0-ROADMAP.md` for full details.

9 phases, 33 plans completed. Delivered: 6 scheduler parsers, CLI tool, Python SDK, Sky Pilot deployment with multi-cloud support.

</details>

### v1.1 Open Source Polish (In Progress)

**Milestone Goal:** Make hpcparser ready for public open source release with world-class documentation, automated releases, and community governance.

**Phase Numbering:**
- Integer phases (10, 11, 12, 13): Planned milestone work
- Decimal phases (10.1, 10.2): Urgent insertions (marked with INSERTED)

- [x] **Phase 10: Code Quality** - Clean up technical debt and add missing test coverage
- [x] **Phase 11: Documentation** - Add godoc, examples, and polished README for developers
- [x] **Phase 12: Release Infrastructure** - Automate binary releases, package distribution, and changelogs
- [~] **Phase 13: Community Readiness** - Add governance files and contribution infrastructure (partial — 13-02 done, 13-01 skipped)
- [ ] **Phase 14: Documentation Fixes** - Fix README accuracy, license consistency, CONTRIBUTING rewrite, owner standardization
- [ ] **Phase 15: Community Governance Files** - Add CODE_OF_CONDUCT.md and SECURITY.md

## Phase Details

### Phase 10: Code Quality
**Goal**: Codebase is clean, correct, and well-tested before documenting or releasing
**Depends on**: Phase 9 (v1.0 shipped)
**Requirements**: QUAL-07, QUAL-08, QUAL-09, QUAL-10, QUAL-11
**Success Criteria** (what must be TRUE):
  1. Running `go vet ./...` and `staticcheck ./...` produces no warnings related to dead code in parser/options.go
  2. Python SDK round-trips gpu_type without data loss (parse a Slurm script with `--gres=gpu:a100:4`, get `gpu_type: "a100"` in Python)
  3. skyconfig.go and deploy.go share a single parseJobScript implementation with no duplicated logic
  4. `go test -bench .` runs benchmarks for all 6 parsers reporting ops/sec and bytes/alloc
  5. PBS, LSF, GridEngine, and LoadLeveler each have dedicated test files with directive-level coverage matching Slurm's test depth
**Plans**: 4 plans

Plans:
- [x] 10-01-PLAN.md -- Remove dead code and deduplicate parseJobScript
- [x] 10-02-PLAN.md -- Add gpu_type to Python SDK models
- [x] 10-03-PLAN.md -- Add benchmark tests for all parsers
- [x] 10-04-PLAN.md -- Add dedicated unit tests for PBS, LSF, GridEngine, LoadLeveler

### Phase 11: Documentation
**Goal**: Developers can understand, use, and cite hpcparser from godoc, README, and examples alone
**Depends on**: Phase 10
**Requirements**: DOCS-01, DOCS-02, DOCS-03, DOCS-04, DOCS-05
**Success Criteria** (what must be TRUE):
  1. Every exported type and function in pkg/hpcparser/ has a godoc comment visible on pkg.go.dev
  2. README.md includes a before/after example showing a Slurm script parsed to JSON output
  3. Python SDK has docstrings on all public classes/methods and a quickstart example in its README
  4. CITATION.cff exists at repo root and validates with `cff-converter-python --validate`
  5. examples/go/ contains at least one runnable example that parses a script and prints the JobSpec
**Plans**: 4 plans

Plans:
- [x] 11-01-PLAN.md -- Add godoc comments to all exported symbols in pkg/hpcparser/
- [x] 11-02-PLAN.md -- Rewrite README.md with hpcparser branding and examples
- [x] 11-03-PLAN.md -- Add Python SDK docstrings and README
- [x] 11-04-PLAN.md -- Create CITATION.cff and Go usage example

### Phase 12: Release Infrastructure
**Goal**: Users can install hpcparser via Homebrew, pip, or download pre-built binaries with zero build steps
**Depends on**: Phase 11
**Requirements**: REL-01, REL-02, REL-03, REL-04, REL-05
**Success Criteria** (what must be TRUE):
  1. Pushing a git tag triggers goreleaser to produce binaries for linux/darwin on amd64/arm64 and creates a GitHub Release
  2. `hpcparser completion bash/zsh/fish` outputs valid shell completion scripts that complete subcommands and flags
  3. `brew install <tap>/hpcparser` installs a working binary on macOS
  4. `pip install hpcparser` installs the Python SDK from PyPI with all dependencies
  5. CHANGELOG.md documents all notable changes for v1.0 and v1.1 in Keep a Changelog format
**Plans**: 3 plans

Plans:
- [x] 12-01-PLAN.md -- Add shell completion command, goreleaser config, and Docker release image
- [x] 12-02-PLAN.md -- Create CHANGELOG.md with v1.0 and v1.1 entries
- [x] 12-03-PLAN.md -- Replace release workflow with goreleaser + PyPI pipeline

### Phase 13: Community Readiness
**Goal**: Repository has all governance and contribution files expected of a professional open source project
**Depends on**: Phase 12
**Requirements**: COMM-01, COMM-02, COMM-03, COMM-04, COMM-05
**Success Criteria** (what must be TRUE):
  1. LICENSE file at repo root contains Apache 2.0 full text with correct copyright
  2. CODE_OF_CONDUCT.md references Contributor Covenant and includes enforcement contact
  3. SECURITY.md documents how to privately report vulnerabilities (not via public issues)
  4. `.github/ISSUE_TEMPLATE/` contains bug report and feature request templates, and `PULL_REQUEST_TEMPLATE.md` exists
  5. A VERSIONING.md or section in README documents semver policy and what constitutes breaking vs non-breaking changes
**Plans**: 2 plans

Plans:
- [ ] 13-01-PLAN.md -- Add LICENSE, CODE_OF_CONDUCT.md, and SECURITY.md
- [ ] 13-02-PLAN.md -- Add GitHub issue/PR templates and versioning policy

### Phase 14: Documentation Fixes
**Goal**: README, CONTRIBUTING, and config files are accurate and consistent so new users and contributors aren't misled
**Depends on**: Phase 13
**Requirements**: (gap closure — fixes DOCS-02, REL-03 accuracy)
**Gap Closure**: Closes gaps from v1.1 audit
**Success Criteria** (what must be TRUE):
  1. README Go library example compiles and uses actual API (`parser.NewRegistry`, `schedulers.RegisterAll`, `registry.ParseWithDetection`)
  2. README JSON output matches actual `ir.JobSpec` serialization (snake_case, nested resources)
  3. All files referencing license say Apache 2.0 (pyproject.toml, .goreleaser.yml, SDK README)
  4. CONTRIBUTING.md describes hpcparser project with correct prerequisites (Go 1.25+, Python 3.9+)
  5. GitHub owner is consistent across README, CITATION.cff, .goreleaser.yml, and clone URLs
  6. README Quick Start includes Homebrew installation
  7. CITATION.cff version is 1.1.0
  8. Issue template config.yml links to CONTRIBUTING.md
**Plans**: 3 plans

Plans:
- [x] 14-01-PLAN.md -- Fix README accuracy and Python SDK JSON schema alignment
- [x] 14-02-PLAN.md -- Fix license, CITATION.cff version, and GitHub owner consistency
- [x] 14-03-PLAN.md -- Rewrite CONTRIBUTING.md and add template links

### Phase 15: Community Governance Files
**Goal**: Repository has CODE_OF_CONDUCT.md and SECURITY.md as expected of a professional open source project
**Depends on**: Phase 14
**Requirements**: COMM-02, COMM-03
**Gap Closure**: Closes gaps from v1.1 audit
**Success Criteria** (what must be TRUE):
  1. CODE_OF_CONDUCT.md references Contributor Covenant and uses GitHub private reporting for enforcement
  2. SECURITY.md instructs users to report vulnerabilities privately (not via public issues) with response timelines
**Status**: Skipped — content filtering blocks governance file generation. Create CODE_OF_CONDUCT.md and SECURITY.md manually.
**Plans**: 1 plan (15-01, not executed)

## Progress

**Execution Order:**
Phases execute in numeric order: 10 -> 11 -> 12 -> 13 -> 14 -> 15

| Phase | Milestone | Plans Complete | Status | Completed |
|-------|-----------|----------------|--------|-----------|
| 1-9 | v1.0 MVP | 33/33 | Complete | 2026-03-07 |
| 10. Code Quality | v1.1 | 4/4 | Complete | 2026-03-08 |
| 11. Documentation | v1.1 | 4/4 | Complete | 2026-03-08 |
| 12. Release Infrastructure | v1.1 | 3/3 | Complete | 2026-03-09 |
| 13. Community Readiness | v1.1 | 1/2 | Partial | 2026-03-09 |
| 14. Documentation Fixes | v1.1 | 3/3 | Complete | 2026-03-09 |
| 15. Community Governance | v1.1 | 0/1 | Skipped (content filter) | 2026-03-09 |

---
*Roadmap created: 2026-03-08*
*Last updated: 2026-03-09 — Phase 15 skipped (content filter)*
