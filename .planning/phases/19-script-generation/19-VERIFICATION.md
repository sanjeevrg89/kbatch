---
phase: 19-script-generation
verified: 2026-03-14T17:00:00Z
status: passed
score: 12/12 must-haves verified
---

# Phase 19: Script Generation Verification Report

**Phase Goal:** Reverse direction: JobSpec to Slurm/PBS/LSF/SGE scripts with CLI convert command. Generate valid HPC job scripts from a parsed JobSpec for all 6 target schedulers (Slurm, PBS, LSF, Grid Engine, HTCondor, LoadLeveler). Includes CLI convert command for one-step migration. Generators handle directive synthesis, time/memory format conversion, environment variable substitution, and filename pattern translation. Round-trip correctness verified.
**Verified:** 2026-03-14
**Status:** passed
**Re-verification:** No -- initial verification

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|-------|--------|----------|
| 1 | Generator interface defined with Name()+Generate() | VERIFIED | `pkg/hpcparser/generator/interface.go` (24 lines): Generator interface with `Name() string` and `Generate(*ir.JobSpec, ...GenerateOption) (string, error)` |
| 2 | Slurm generator produces valid #SBATCH scripts | VERIFIED | `pkg/hpcparser/schedulers/slurm/generator.go` (152 lines): Full directive synthesis, GPU gres, env exports, body translation. 13 tests pass. |
| 3 | PBS generator produces valid #PBS scripts | VERIFIED | `pkg/hpcparser/schedulers/pbs/generator.go` (266 lines): select= syntax, multi-chunk, placement, mail translation. 20 tests pass. |
| 4 | LSF generator produces valid #BSUB scripts | VERIFIED | `pkg/hpcparser/schedulers/lsf/generator.go` (299 lines): -R reconstruction, span, GPU, exclusive mode, rusage. 22 tests pass. |
| 5 | Grid Engine generator produces valid #$ scripts | VERIFIED | `pkg/hpcparser/schedulers/gridengine/generator.go` (167 lines): -pe smp, h_rt, h_vmem, -cwd default, mail translation. 14 tests pass. |
| 6 | HTCondor generator produces ClassAd submit files | VERIFIED | `pkg/hpcparser/schedulers/htcondor/generator.go` (166 lines): ClassAd key=value, request_cpus/memory/gpus, +MaxWallTimeMins, queue terminator. 12 tests pass. |
| 7 | LoadLeveler generator produces # @ job command files | VERIFIED | `pkg/hpcparser/schedulers/loadleveler/generator.go` (148 lines): # @ directives, ConsumableMemory(), queue terminator, lowercase notifications. 13 tests pass. |
| 8 | Time format conversion across all schedulers | VERIFIED | `pkg/hpcparser/generator/format.go`: FormatTime() handles Slurm D-HH:MM:SS, LSF integer minutes, PBS/GE/HTCondor/LL HH:MM:SS. Round-trip time tests pass for 1h, 30m, 2h30m, 48h. |
| 9 | Memory unit normalization across all schedulers | VERIFIED | `pkg/hpcparser/generator/format.go`: FormatMemory() normalizes G/GB/M/MB/T/K to per-scheduler formats. Round-trip memory tests pass for 8G, 16G, 4096M. |
| 10 | Env var substitution in script body | VERIFIED | `pkg/hpcparser/generator/envsubst.go` (70 lines): SubstituteEnvVars() uses envvar.GlobalTable, longest-first replacement, $VAR and ${VAR} forms. All 6 generators call it when TranslateEnvVars is enabled. |
| 11 | CLI convert command for cross-scheduler migration | VERIFIED | `cmd/hpcparser/convert.go` (153 lines): --to (required), --from, --output, --strict flags. Auto-detection of source. Registered in main.go. 11 convert tests pass. |
| 12 | Round-trip correctness verified | VERIFIED | `pkg/hpcparser/generator/roundtrip_test.go` (335 lines): Same-scheduler (Slurm->Slurm) and cross-scheduler double round-trips (Slurm->PBS->Slurm, Slurm->LSF->Slurm) with semantic equivalence checks on all critical fields. All pass. |

**Score:** 12/12 truths verified

### Required Artifacts

| Artifact | Expected | Status | Details |
|----------|----------|--------|---------|
| `pkg/hpcparser/generator/interface.go` | Generator interface | VERIFIED | 24 lines, Generator interface with Name()+Generate(), no stubs |
| `pkg/hpcparser/generator/registry.go` | GeneratorRegistry | VERIFIED | 82 lines, thread-safe Register/Get/List/Generate, NoGeneratorError |
| `pkg/hpcparser/generator/options.go` | GenerateConfig + functional options | VERIFIED | 88 lines, WithStrict/WithoutProvenance/WithoutEnvVarTranslation/WithSourceScheduler/WithSourceFile |
| `pkg/hpcparser/generator/format.go` | FormatTime + FormatMemory + FormatProvenance | VERIFIED | 163 lines, all 6 scheduler time/memory formats, provenance header |
| `pkg/hpcparser/generator/envsubst.go` | SubstituteEnvVars | VERIFIED | 70 lines, longest-first replacement, $VAR and ${VAR} forms |
| `pkg/hpcparser/schedulers/slurm/generator.go` | Slurm generator | VERIFIED | 152 lines, full #SBATCH directive synthesis |
| `pkg/hpcparser/schedulers/pbs/generator.go` | PBS generator | VERIFIED | 266 lines, select=/placement/multi-chunk |
| `pkg/hpcparser/schedulers/lsf/generator.go` | LSF generator | VERIFIED | 299 lines, -R reconstruction, span, GPU |
| `pkg/hpcparser/schedulers/gridengine/generator.go` | Grid Engine generator | VERIFIED | 167 lines, #$ directives, -pe smp, -cwd |
| `pkg/hpcparser/schedulers/htcondor/generator.go` | HTCondor generator | VERIFIED | 166 lines, ClassAd format, queue terminator |
| `pkg/hpcparser/schedulers/loadleveler/generator.go` | LoadLeveler generator | VERIFIED | 148 lines, # @ directives, ConsumableMemory |
| `pkg/hpcparser/schedulers/register.go` | RegisterAllGenerators + NewDefaultGeneratorRegistry | VERIFIED | 71 lines, registers all 6 generators |
| `cmd/hpcparser/convert.go` | CLI convert command | VERIFIED | 153 lines, --to/--from/--output/--strict, auto-detection, stdin support |
| `cmd/hpcparser/convert_test.go` | Convert tests | VERIFIED | 183 lines, 11 test cases |
| `pkg/hpcparser/generator/roundtrip_test.go` | Round-trip tests | VERIFIED | 335 lines, same-scheduler + cross-scheduler double round-trips |

### Key Link Verification

| From | To | Via | Status | Details |
|------|----|-----|--------|---------|
| convert.go | GeneratorRegistry | schedulers.NewDefaultGeneratorRegistry() | WIRED | Line 59: lazy-init genRegistry |
| convert.go | parser.Registry | registry.Parse / registry.ParseWithDetection | WIRED | Lines 110, 117: parses source script |
| convert.go | genRegistry.Generate() | genReg.Generate(convertTo, spec, genOpts...) | WIRED | Line 137: generates target script |
| main.go | convertCmd | rootCmd.AddCommand(convertCmd) | WIRED | Line 67 |
| register.go | All 6 generators | RegisterAllGenerators() calls NewGenerator() on each | WIRED | Lines 55-62 |
| All generators | SubstituteEnvVars | generator.SubstituteEnvVars(body, source, target) | WIRED | Each generator calls it when cfg.TranslateEnvVars is true |
| All generators | FormatTime/FormatMemory | generator.FormatTime()/FormatMemory() | WIRED | Each generator uses shared format helpers |
| roundtrip_test.go | Parse + Generate registries | schedulers.NewDefaultRegistry() + NewDefaultGeneratorRegistry() | WIRED | Full parse->generate->parse cycle |

### Requirements Coverage

| Requirement | Status | Evidence |
|-------------|--------|----------|
| ENV-05: Replace detected variables with target scheduler equivalents | SATISFIED | SubstituteEnvVars in envsubst.go, called by all 6 generators |
| GEN-01: Generator interface defined | SATISFIED | interface.go: Generator with Name()+Generate() |
| GEN-02: Slurm script generator | SATISFIED | slurm/generator.go, 13 tests pass |
| GEN-03: PBS script generator | SATISFIED | pbs/generator.go, 20 tests pass |
| GEN-04: LSF script generator | SATISFIED | lsf/generator.go, 22 tests pass |
| GEN-05: Grid Engine script generator | SATISFIED | gridengine/generator.go, 14 tests pass |
| GEN-06: Time format conversion | SATISFIED | format.go FormatTime() for all 6 schedulers, round-trip time tests pass |
| GEN-07: Memory unit normalization | SATISFIED | format.go FormatMemory() for all 6 schedulers, round-trip memory tests pass |
| GEN-08: Constraint expression translation where possible | SATISFIED | Slurm generator emits --constraint, PBS uses Chunks/Custom, GE uses -l. Translation is best-effort by design. |
| GEN-09: Env var substitution in script body | SATISFIED | envsubst.go SubstituteEnvVars(), all generators apply it |
| GEN-10: CLI convert command | SATISFIED | convert.go with --to/--from/--output/--strict, registered in main.go, 11 tests pass |
| GEN-11: Round-trip correctness | SATISFIED | roundtrip_test.go: Slurm->Slurm, Slurm->PBS->Slurm, Slurm->LSF->Slurm double round-trips |
| GEN-12: Generated scripts include script body with translated env vars | SATISFIED | All 6 generators emit ScriptBody with SubstituteEnvVars applied |

### Anti-Patterns Found

| File | Line | Pattern | Severity | Impact |
|------|------|---------|----------|--------|
| None found | - | - | - | No TODO, FIXME, placeholder, or stub patterns detected in any phase 19 files |

### Human Verification Required

### 1. CLI Convert End-to-End
**Test:** Run `hpcparser convert --to pbs testdata/slurm/001-basic-job.sh` and inspect output
**Expected:** Valid PBS script with #PBS directives, correct resource translation, script body with PBS env vars
**Why human:** Verifying output readability and correctness of a real-world script conversion needs human judgment

### 2. Visual Inspection of Generated Scripts
**Test:** Generate scripts for all 6 target schedulers from the same Slurm source and review
**Expected:** Each script follows the target scheduler's conventions and would be accepted by the scheduler
**Why human:** Scheduler acceptance testing requires domain expertise; structural checks cannot validate all conventions

### Gaps Summary

No gaps found. All 12 requirements are satisfied with substantive implementations, comprehensive tests (94+ generator-specific tests plus 5 round-trip tests), and verified wiring. All packages compile cleanly and all tests pass.

---

_Verified: 2026-03-14_
_Verifier: Claude (gsd-verifier)_
