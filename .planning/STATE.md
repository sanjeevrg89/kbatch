# Project State

## Project Reference

See: .planning/PROJECT.md (updated 2026-02-22)

**Core value:** Parse any HPC job script, anywhere, with perfect accuracy and extensibility.
**Current focus:** Phase 9 - Deployment Features

## Current Position

Phase: 9 of 9 (Deployment Features)
Plan: 03 of 5 in phase
Status: In progress
Last activity: 2026-03-08 - Completed 09-03-PLAN.md (Deploy Spot, Cost Reasoning, HPC Translation)

Progress: [█████████████████████████████████████████░] 97% (32/33 plans)

## Performance Metrics

**Velocity:**
- Total plans completed: 32
- Average duration: 3 min
- Total execution time: 1.43 hours

**By Phase:**

| Phase | Plans | Total | Avg/Plan |
|-------|-------|-------|----------|
| 01-core-architecture | 6 | 17min | 3min |
| 02-existing-scheduler-validation | 4 | 15min | 4min |
| 03-new-scheduler-support | 1 | 12min | 12min |
| 04-cli-tool | 1 | 15min | 15min |
| 05-python-sdk | 3 | 13min | 4min |
| 06-testing-infrastructure | 4 | 15min | 4min |
| 07-sky-pilot-integration | 5 | 5min | 1min |

| 08-cloud-provider-support | 4 | 13min | 3min |
| 09-deployment-features | 4 | 26min | 7min |

**Recent Trend:**
- Last 5 plans: 3min, 3min, 3min, 15min, 4min
- Trend: On track

*Updated after each plan completion*

## Accumulated Context

### Decisions

Decisions are logged in PROJECT.md Key Decisions table.
Recent decisions affecting current work:

| Phase | Decision | Rationale |
|-------|----------|-----------|
| 01-01 | Resources embedded as flat struct in JobSpec | Simpler access pattern, no nested dot notation needed |
| 01-01 | Memory stored as raw string | Preserves scheduler-specific formats ("4G", "4096M") |
| 01-01 | No alternative candidates in detection metadata | Simpler API, per CONTEXT.md decision |
| 01-02 | ErrorKind implemented as string type | Better readability in debug output |
| 01-02 | ErrorList as slice type | Efficient multi-error handling with filtering |
| 01-03 | io.Reader as Parser input type | Maximum flexibility (files, strings, stdin) |
| 01-03 | Confidence scoring 0.0-1.0 for detection | Quantifiable detection quality |
| 01-03 | Fallback to slurm when no high-confidence match | Sensible default for most common scheduler |
| 01-04 | Permissive defaults with explicit=false | nodes=1, cpus=1, partition=default for usability |
| 01-04 | Directive tracking with line numbers | Source provenance for debugging |
| 01-04 | WorkloadType stored in Extensions | Scheduler-specific classification |
| 01-05 | Centralized DetectScheduler function | Single source of truth for detection logic |
| 01-05 | DetectionError type for low confidence | Clear error distinction from parse errors |
| 01-05 | Confidence threshold 0.3 for unknown | Balance between false positives and usability |
| 01-06 | Functional option pattern for configuration | Idiomatic Go, extensible, clear API |
| 01-06 | Strict mode disabled by default | Permissive defaults per CONTEXT.md |
| 01-06 | Required fields: job-name, output, time, resources | Per CONTEXT.md specification |
| 02-01 | PBS queue stored in Queue field (not Partition) | PBS uses queue not partition terminology |
| 02-01 | Priority stored as int in Extensions["priority"] | Fixed TODO from legacy parser; no universal field |
| 02-01 | PBS variables preserved in native form | Portable output; avoid coupling to Slurm variable names |
| 02-01 | mapPBSQueueToQOS heuristic preserved | Site-configurable; heuristic is reasonable default |
| 02-02 | LSF variable expansion uses ${LSF_JOBID} not Slurm vars | Correct for LSF-native output; old parser/lsf.go incorrectly used Slurm vars |
| 02-02 | Span directive: totalCores tracked via pointer through parseDirective | Allows span to refine NodeCount/CpuCount regardless of directive order |
| 02-02 | mapLSFQueueToQOS sets QoS alongside Queue | Heuristic: gpu->high, urgent/express->urgent, low/idle->low, high/priority->high |
| 02-03 | isSGEDirective() prevents #$ shell comment false positives | #$ is valid shell syntax; verify known SGE flag follows before treating as directive |
| 02-03 | PE unknown type defaults to distributed (NodeCount=slots, CpuCount=1) | Safer assumption for unknown site-specific PE names |
| 02-03 | SGE priority stored as raw int in Extensions["priority"] | Preserves SGE semantics (-1023 to +1024) without normalizing to another scale |
| 02-03 | -j y merge deferred post-parse to ensure output file is known | Prevents ErrorFile being set before OutputFile is parsed |
| 02-04 | Docs verified against actual parser.go regex patterns, not research | Research had some TODOs that were already implemented; code is source of truth |
| 02-04 | Added "| Directive | Maps To |" table to directive-coverage.md | Provides quick lookup across all schedulers |
| 03-01 | ScriptBody left empty for HTCondor (not shell scripts) | Submit files are configuration files, not scripts |
| 03-01 | executable/arguments stored in Extensions for HTCondor | No ScriptBody, so executable info goes in Extensions |
| 03-01 | Requirements expression stored as raw string in Constraints | Preserves HTCondor ClassAd expression syntax |
| 03-01 | Universe stored in Extensions["universe"] | HTCondor-specific concept with no direct equivalent |
| 03-01 | DAGMan files produce single JobSpec with workflow metadata | Unified output format for workflow definitions |
| 03-01 | Detection based on keyword combinations (no shebang) | HTCondor files lack unique prefix like #PBS/#SBATCH |
| 03-02 | LoadLeveler dual-format directive support (#@ and # @) | Historical syntax variants for maximum compatibility |
| 03-02 | LoadLeveler multi-step jobs: first in JobSpec, rest in Extensions["steps"] | Preserves all step data while maintaining unified JobSpec structure |
| 03-02 | LoadLeveler wall_clock_limit maps to Resources.Walltime | Consistent with other schedulers' time limit handling |
| 03-02 | LoadLeveler IBM-specific concepts stored in Extensions | job_type, blocking, bulkxfer, checkpoint stored in scheduler-specific extensions |
| 03-03 | Central registration file in schedulers package (not parser package) | Logical grouping with parser implementations |
| 03-03 | NewDefaultRegistry() creates pre-populated registry for convenience | One-line setup for all 6 parsers |
| 03-03 | RegisterAll() allows adding to existing registry | Flexibility for custom parser combinations |
| 04-01 | Binary name: hpcparser (no hyphen) | Consistent with common Go CLI naming (kubectl, terragrunt) |
| 04-01 | JSON default output, YAML via --format flag | JSON is machine-friendly default, YAML for humans |
| 04-01 | Input from file argument or stdin (no --file flag) | Unix convention, enables piping |
| 04-01 | Verbose output to stderr (not stdout) | Keeps stdout clean for piping to jq/yq |
| 04-01 | Three subcommands: parse, validate, detect | Separates concerns for different use cases |
| 04-01 | Exit codes: 0=success, 1=error, 2=usage | Standard Unix conventions |
| 05-01 | Pydantic V2 for Python models | 5-20x faster than V1 |
| 05-01 | Field aliases map Go camelCase to Python snake_case | Seamless Go JSON deserialization |
| 05-01 | populate_by_name=True in model_config | Allows both naming conventions |
| 05-01 | extra="ignore" in model_config | Handles unknown fields from Go JSON |
| 05-01 | Walltime as nanoseconds (Go time.Duration) | walltime_timedelta property for conversion |
| 05-03 | Build all platform binaries in single workflow run | Simpler workflow, all binaries available for each wheel |
| 05-03 | Skip musllinux wheels (CIBW_SKIP) | HPC systems use glibc, not Alpine's musl |
| 05-03 | PyPI publishing via OIDC trusted publishing | No API tokens needed, more secure |
| 06-01 | Coverage enforcement targets pkg/parser at 95% threshold | Focuses on primary parser package |
| 06-01 | Overall project coverage check is non-blocking | Many packages out of scope for testing phase |
| 06-01 | Table-driven tests use stretchr/testify | Cleaner assertions than standard testing package |
| 06-02 | 10 fixtures per scheduler with descriptive naming | Comprehensive coverage without redundancy |
| 06-02 | HTCondor uses .sub extension, others use .sh | HTCondor submit files are config files, not scripts |
| 06-02 | Edge case fixtures (010-edge-empty) for each scheduler | Tests parser resilience to missing directives |
| 06-03 | All fuzz tests in pkg/hpcparser/parser/ using registry pattern | Consistent with new parser architecture in pkg/hpcparser/schedulers/ |
| 06-03 | FuzzParseWithDetection tests auto-detection robustness | Tests registry's ability to handle malformed input |
| 06-03 | Seed corpus created from existing test fixtures | Reuses fixture library as fuzzing corpus |
| 06-04 | CI triggers on all branches (not just main) | Early issue detection during feature development |
| 06-04 | Coverage gate blocks PRs below 95% parser threshold | Enforces code quality on critical parser code |
| 06-04 | Quick fuzz tests (30s per target) on PRs | Keeps CI fast while ensuring parser robustness |
| 07-01 | MapResources returns MapResourcesResult struct | Cleaner API than multiple return values |
| 07-01 | Memory with no unit assumes MB | Common HPC convention |
| 07-01 | CPU mapped to N+ format (minimum CPUs) | Sky Pilot "at least N" semantics |
| 07-01 | Walltime maps to autostop with Down=true | Per user decision; provenance comment notes semantic difference |
| 07-01 | Envs sorted alphabetically in YAML | Deterministic output |
| 07-02 | Always --yes on launch/cancel/down to skip interactive prompts | Sky CLI defaults to prompting; non-interactive subprocess execution |
| 07-02 | Always --down on launch for auto-terminate | Clusters auto-terminate when job completes per user autostop decision |
| 07-02 | Mock testing via temp shell scripts | Realistic subprocess testing without requiring sky CLI installed |
| 07-03 | Provenance built from explicit directives only | Non-explicit defaults excluded from source tracing |
| 07-03 | HPC command regex detects srun, mpirun, module load/purge/swap | Warns about cloud-incompatible commands |
| 07-03 | SanitizeClusterName truncates to 40 chars | Fallback to hpcparser-job for empty/invalid names |
| 07-03 | parseJobScript extracted as shared helper | Reuse by sky-config and future deploy command |
| 07-04 | deploy checks sky CLI only after confirmation | Dry-run works without sky installed |
| 07-04 | Cluster name fallback: flag -> job name -> filename -> default | Sensible defaults for cluster naming |
| 07-04 | Commands defined but NOT registered in main.go | Deferred to Plan 05 for wiring |
| 07-05 | Version bumped to 0.2.0 | Marks Sky Pilot integration milestone |
| 08-01 | gpuTypeMap uses lowercase keys for case-insensitive lookup | HPC scripts use various cases; normalize to lowercase before lookup |
| 08-01 | Unknown GPU types fall back to generic GPU:N format | Graceful degradation for site-specific GPU names |
| 08-01 | Infra emitted as first field in resources YAML mapping | SkyPilot convention for resource provisioning target |
| 08-01 | Convert() takes infra as third parameter with empty default | Backward compatible; callers pass empty until infra flag wired |
| 08-04 | Consistent 6-section structure for cloud guides | Easy navigation across all 9 clouds |
| 08-04 | K8s guide warns about absolute paths | HPC scripts use /scratch etc. which fail in pods |
| 08-04 | CoreWeave as first-class cloud despite CKS interface | SkyPilot treats it separately from generic K8s |
| 08-02 | --infra placed before --dryrun in Launch args | SkyPilot convention: resource flags before execution flags |
| 08-02 | Install suggestion expanded to all 9 cloud extras | Users targeting any cloud need the appropriate extra installed |
| 08-03 | Vendor-prefixed GPU names fall back to generic GPU:N | gpuTypeMap uses bare names; vendor prefixes are site-specific |
| 08-03 | absolutePathPattern matches substrings with /word/word | Relative paths containing slash-separated segments trigger K8s warning |
| 09-01 | ConvertOptions struct replaces separate infra parameter | Cleaner API for adding future options (spot, maxcost) |
| 09-01 | JobRecovery defaults to FAILOVER when spot enabled | Standard SkyPilot recovery strategy |
| 09-01 | MaxCost emitted as YAML comment on resources key | SkyPilot has no native max-cost field |
| 09-01 | YAML field order: infra, cpus, memory, accelerators, disk_size, use_spot, job_recovery, autostop | SkyPilot convention |
| 09-02 | srun/mpirun/ibrun all map to torchrun with SkyPilot env vars | Unified distributed launch command for cloud |
| 09-02 | module load/purge/swap/unload stripped with explanation | No module system in cloud; pip/conda in setup |
| 09-02 | mpirun/mpiexec/ibrun get approximate translation WARNING | Translation may not be exact for all MPI programs |
| 09-02 | Distributed commands translated regardless of numNodes | srun is a distributed command even on single node |
| 09-04 | sky down --yes for cancel default | Avoids cancel+down race condition per RESEARCH.md Pitfall 2 |
| 09-04 | Spot launch omits --down and -c flags | Managed jobs handle lifecycle and don't use cluster names |
| 09-04 | Job ID with cancel requires --no-teardown | sky down tears down entire cluster, can't target single job |
| 09-03 | Cost reasoning via dryrun with fallback | Dryrun provides actual cloud selection; graceful fallback if sky not installed |
| 09-03 | Replace HPC warnings with translation in Convert | Translation is actionable; warnings only told users about problems |
| 09-03 | Suppress coordination warning after translation | Translated scripts already handle distributed coordination |

### Pending Todos

[From .planning/todos/pending/ -- ideas captured during sessions]

None yet.

### Blockers/Concerns

[Issues that affect future work]

None currently.

## Session Continuity

Last session: 2026-03-08 02:51 UTC
Stopped at: Completed 09-03-PLAN.md (Deploy Spot, Cost Reasoning, HPC Translation)
Resume file: None
