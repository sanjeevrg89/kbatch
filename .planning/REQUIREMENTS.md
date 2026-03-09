# Requirements: HPC Script Parser v1.1

**Defined:** 2026-03-08
**Core Value:** Parse any HPC job script, deploy anywhere on any cloud, with zero friction.

## v1.1 Requirements

Requirements for open source release polish. Each maps to roadmap phases.

### Code Quality

- [x] **QUAL-07**: Remove dead code (parser/options.go applyOptions)
- [x] **QUAL-08**: Add gpu_type field to Python SDK models (fix data loss)
- [x] **QUAL-09**: Deduplicate parseJobScript between skyconfig.go and deploy.go
- [x] **QUAL-10**: Add benchmark tests for parser speed and memory
- [x] **QUAL-11**: Add dedicated unit tests for PBS, LSF, GridEngine, LoadLeveler parsers

### Documentation

- [x] **DOCS-01**: Add godoc comments on all exported types and functions in pkg/hpcparser/
- [x] **DOCS-02**: Polish README.md with before/after examples (Slurm script → parsed JSON)
- [x] **DOCS-03**: Add Python SDK docstrings and usage examples
- [x] **DOCS-04**: Create CITATION.cff for academic citation
- [x] **DOCS-05**: Add programmatic Go usage examples (examples/go/)

### Release Infrastructure

- [x] **REL-01**: Add .goreleaser.yml for automated cross-platform binary releases
- [x] **REL-02**: Add shell completion scripts (bash, zsh, fish) via cobra
- [x] **REL-03**: Create Homebrew tap formula for macOS installation
- [x] **REL-04**: Publish Python SDK to PyPI with automated workflow
- [x] **REL-05**: Create CHANGELOG.md with v1.0 and v1.1 entries

### Community Readiness

- [ ] **COMM-01**: Add LICENSE file (Apache 2.0)
- [ ] **COMM-02**: Add CODE_OF_CONDUCT.md (Contributor Covenant)
- [ ] **COMM-03**: Add SECURITY.md with vulnerability disclosure policy
- [ ] **COMM-04**: Add GitHub issue and PR templates
- [ ] **COMM-05**: Add semantic versioning policy and stability guarantees

## v2 Requirements

Deferred to future release. Tracked but not in current roadmap.

### Advanced Parser Features

- **ADV-01**: Array job parsing (Slurm --array, PBS -J, SGE -t)
- **ADV-02**: Dependency graph parsing (structured format)
- **ADV-03**: Resource constraint parsing (Slurm --constraint, PBS select)
- **ADV-04**: Round-trip preservation (parse and regenerate)
- **ADV-05**: Source location tracking for IDE integration
- **ADV-06**: WASM compilation for browser/edge deployment

## Out of Scope

Explicitly excluded. Documented to prevent scope creep.

| Feature | Reason |
|---------|--------|
| Web UI | CLI and library only |
| Scheduler clients | Use Sky Pilot for deployment instead |
| Interactive job support | Batch scripts only |
| Configuration file parsing | slurm.conf, lsf.conf are separate domain |
| Docker image publication | Not needed for CLI tool distribution |
| System packages (.deb/.rpm) | goreleaser + Homebrew covers primary users |
| Man pages | Help text and shell completion sufficient for v1.1 |

## Traceability

Which phases cover which requirements. Updated during roadmap creation.

| Requirement | Phase | Status |
|-------------|-------|--------|
| QUAL-07 | Phase 10 | Complete |
| QUAL-08 | Phase 10 | Complete |
| QUAL-09 | Phase 10 | Complete |
| QUAL-10 | Phase 10 | Complete |
| QUAL-11 | Phase 10 | Complete |
| DOCS-01 | Phase 11 | Complete |
| DOCS-02 | Phase 11 | Complete |
| DOCS-03 | Phase 11 | Complete |
| DOCS-04 | Phase 11 | Complete |
| DOCS-05 | Phase 11 | Complete |
| REL-01 | Phase 12 | Complete |
| REL-02 | Phase 12 | Complete |
| REL-03 | Phase 12 | Complete |
| REL-04 | Phase 12 | Complete |
| REL-05 | Phase 12 | Complete |
| COMM-01 | Phase 13 | Pending |
| COMM-02 | Phase 13 | Pending |
| COMM-03 | Phase 13 | Pending |
| COMM-04 | Phase 13 | Pending |
| COMM-05 | Phase 13 | Pending |

**Coverage:**
- v1.1 requirements: 20 total
- Mapped to phases: 20
- Unmapped: 0

---
*Requirements defined: 2026-03-08*
*Last updated: 2026-03-09 after Phase 12 completion*
