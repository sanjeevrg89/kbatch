# Project State

## Project Reference

See: .planning/PROJECT.md (updated 2026-03-10)

**Core value:** Parse any HPC job script, deploy anywhere on any cloud, with zero friction.
**Current focus:** v2.0 Phase 20 -- Coverage Matrix

## Current Position

Phase: 20 of 20 (Coverage Matrix)
Plan: 5 of 5
Status: Phase complete
Last activity: 2026-03-14 -- Completed 20-05-PLAN.md (Coverage CLI)

Progress: v1.0 [########################################] 100%
Progress: v1.1 [########################################] 100% (shipped)
Progress: v2.0 [########################################] 100%

## Performance Metrics

**v1.0 Velocity:**
- Total plans completed: 33
- Average duration: 3 min
- Total execution time: 1.47 hours
- Timeline: 11 days (2026-02-25 to 2026-03-07)

**v1.1 Velocity:**
- Total plans completed: 15 (2 skipped)
- Average duration: 4 min
- Total execution time: ~1 hour
- Timeline: 2 days (2026-03-08 to 2026-03-09)

**v2.0 Velocity:**
- Plans completed: 24 (Phase 16: 6, Phase 17: 5, Phase 18: 4, Phase 19: 4, Phase 20: 5)
- Timeline: 2026-03-10 to 2026-03-14

## Accumulated Context

### Decisions

See PROJECT.md Key Decisions table for full list.

v2.0 Phase 20 decisions:
- CoverageStatus uses string constants for JSON readability (consistent with ConstraintOp)
- CoverageReporter interface mirrors Generator pattern: Name() + Coverage()
- Registry uses sync.RWMutex, Register replaces on name collision (last-wins)
- MapsTo uses JobSpec. prefix consistently across all schedulers
- LSF -B and -N both map to JobSpec.MailType with disambiguating notes
- Grid Engine -pe and -l map to JobSpec.Resources (compound resource directives)
- Unsupported directives include notes explaining rationale or suggesting alternatives
- Concept names derived from last MapsTo path segment (lowercase, automatic)
- Test coverage requires BOTH directive string AND field assertion (prevents false positives)
- Equivalence matrix sorts by concept then MapsTo for deterministic output
- Formatter Tested column uses yes/no strings (not unicode checkmarks) for terminal compatibility
- Empty formatter fields render as dash (-) in markdown tables
- FormatSummary uses integer division for percentage (no floating point)
- coverageOutput wrapper struct keeps scheduler/directives/summary together for JSON
- Single scheduler JSON returns object, all schedulers returns array
- Verify mode prints gaps to stderr and uses os.Exit(1) for CI integration
- Concept filter uses case-insensitive substring match for ergonomics

v2.0 Phase 19 decisions:
- Generator interface mirrors Parser with Name() + Generate() (functional options on Generate, not constructor)
- FormatTime dispatches per-scheduler string; Slurm D-HH:MM:SS, LSF integer minutes
- FormatMemory normalizes to MB internally, formats per target (Slurm G/M, PBS gb/mb, LSF plain int)
- SubstituteEnvVars uses longest-first replacement to prevent partial matches
- Slurm generator uses canonical directive ordering for reproducible output
- Environment exports sorted alphabetically for deterministic output
- PBS select= defaults NodeCount to 1 when only CpuCount/Memory/GpuCount present
- PBS multi-chunk uses + separator with per-chunk count:resource pairs
- LSF NodeCount maps to span[hosts=N] via -R directive
- LSF exclusive mode uses Extensions["exclusive"] bool/string check
- LSF ResourceReq prefers Raw field for round-trip fidelity, reconstructs from sections as fallback
- Grid Engine defaults to -cwd when no WorkingDirectory set, uses -wd when explicit
- HTCondor uses +JobName custom ClassAd attribute for job naming
- HTCondor outputs script body as commented block (submit files aren't shell scripts)
- HTCondor uses +MaxWallTimeMins for walltime limits (custom attribute convention)
- LoadLeveler uses ConsumableMemory() resource syntax for memory
- LoadLeveler notification values are lowercase (always, complete, error, never)
- RegisterAllGenerators registers all 6 generators in a single call
- Convert command uses lazy-initialized genRegistry separate from parser registry
- stdin convert requires --from flag (auto-detection needs file context)
- Round-trip tests use external test package (generator_test) to avoid circular deps
- Memory normalization to MB for semantic equivalence in round-trip tests

v2.0-specific constraints:
- All new IR types must use `omitempty` JSON tags (semver / SDK compat)
- New capabilities use new interfaces (Generator, CoverageReporter), not Parser modifications
- Only new dependency: `alecthomas/participle/v2` for constraint grammars
- Source tracking is opt-in (`WithSourceTracking()`) for zero overhead by default

v2.0 Phase 18 decisions:
- VarTable uses dual-index maps (byCanonical + bySchedulerVar) for O(1) bidirectional lookup
- VarClass uses iota with String() method returning "derivable"/"runtime"
- Filename pattern translation uses single-pass regex with longest-match-first
- DetectedVar uses flat Line/Column ints rather than embedded SourceLoc
- Python DetectedVar uses class_ with alias='class' and populate_by_name=True for reserved word handling
- Python VARIABLE_TABLE mirrors Go GlobalTable exactly (34 entries); _CONDOR_MACHINE_AD last-wins in index
- Grid Engine generic vars (JOB_ID, JOB_NAME, etc.) only matched when sourceScheduler=GridEngine
- Single-quote masking replaces with spaces to preserve byte offsets for column accuracy
- Scanner-based parsers use read-all-then-scan for envvar.Detect (full content needed)
- Detection always-on (no opt-in flag) since lightweight regex scan

v2.0 Phase 17 decisions:
- ConstraintOp uses string constants ("&", "|", "match_or") not iota for JSON readability
- FlatFeatures() returns ([]string, bool) for backward-compat flat feature detection
- Pointer fields for optional single structs, nil slices for optional lists on JobSpec
- Python flat_features() returns tuple(list, bool) matching Go convention
- All new Python models use extra="ignore" for forward compat
- Slurm grammar types isolated in slurm_grammar.go (participle struct tags cause go vet -structtag warnings)
- Left-to-right folding flattens same-op chains into n-ary nodes (a&b&c -> And with 3 children)
- PBS excl is context-sensitive: arrangement when first, sharing when after another arrangement
- LSF rusage duration/decay associate with preceding resource entry via streaming parse
- LSF merge: select joined with &&, span/order/same use last-wins semantics
- Constraint parse failures produce warnings not errors (graceful degradation)
- LSF -R values accumulated during scan, parsed/merged post-loop; quotes stripped before parsing

v2.0 Phase 16 decisions:
- Severity iota: Error=0, Warning=1, Info=2 (zero-value = most serious)
- Single Diagnostics list with filter methods, not separate lists
- RecordSuccess uses nil FieldOrigin map as opt-in gate
- ParseOption (per-call) separate from Option (construction-time)
- Levenshtein threshold: max distance 2 for short flags, 3 for flags >8 chars
- Single-char flags excluded from suggestion matching (too many false positives)
- CLI default format changed from json to rich (compiler-style diagnostics)
- TTY detection via golang.org/x/term (Go 1.25 lacks os.File.IsTerminal)
- DetectScheduler returns DetectionInfo struct (not tuple)
- ParseWithDetection takes io.Reader, returns *DetectionResult (not *ir.JobSpec)

### Pending Todos

- [ ] Manually create LICENSE file (Apache 2.0 full text)
- [ ] Manually create CODE_OF_CONDUCT.md (Contributor Covenant v2.1)
- [ ] Manually create SECURITY.md (private vulnerability reporting)

### Blockers/Concerns

None.

## Session Continuity

Last session: 2026-03-14
Stopped at: Completed 20-05-PLAN.md (Coverage CLI) -- v2.0 complete
Resume file: None
