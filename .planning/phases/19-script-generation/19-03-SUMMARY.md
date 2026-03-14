---
phase: 19
plan: 03
subsystem: script-generation
tags: [generator, gridengine, htcondor, loadleveler, registry]
depends_on: ["19-01"]
provides:
  - "Grid Engine script generator"
  - "HTCondor submit file generator"
  - "LoadLeveler job command file generator"
  - "RegisterAllGenerators function"
  - "NewDefaultGeneratorRegistry convenience function"
affects: ["19-04"]
tech-stack:
  added: []
  patterns:
    - "ClassAd key=value format for HTCondor (no shebang)"
    - "# @ directive format for LoadLeveler with queue terminator"
    - "#$ directive format for Grid Engine with -cwd default"
key-files:
  created:
    - pkg/hpcparser/schedulers/gridengine/generator.go
    - pkg/hpcparser/schedulers/gridengine/generator_test.go
    - pkg/hpcparser/schedulers/htcondor/generator.go
    - pkg/hpcparser/schedulers/htcondor/generator_test.go
    - pkg/hpcparser/schedulers/loadleveler/generator.go
    - pkg/hpcparser/schedulers/loadleveler/generator_test.go
  modified:
    - pkg/hpcparser/schedulers/register.go
decisions:
  - "Grid Engine defaults to -cwd when no WorkingDirectory set, uses -wd when explicit"
  - "HTCondor uses +JobName ClassAd (custom attribute) since no native job name field"
  - "HTCondor outputs script body as commented block for reference"
  - "HTCondor uses +MaxWallTimeMins for walltime (custom attribute convention)"
  - "LoadLeveler uses ConsumableMemory() resource syntax for memory"
  - "LoadLeveler notification values are lowercase (always, complete, error, never)"
metrics:
  duration: "4m 38s"
  completed: "2026-03-14"
---

# Phase 19 Plan 03: Grid Engine, HTCondor, LoadLeveler Generators Summary

Three remaining scheduler generators plus unified RegisterAllGenerators for all 6 schedulers.

## What Was Done

### Task 1: Grid Engine, HTCondor, and LoadLeveler generators

Created three generators implementing generator.Generator interface:

**Grid Engine** -- Produces #$ directive scripts:
- `-N`, `-q`, `-A` for job identity
- `-pe smp <N>` for parallel environment CPU requests
- `-l h_rt=HH:MM:SS`, `-l h_vmem=<mem>`, `-l gpu=<N>` for resource limits
- `-o/-e` for output, `-M/-m` for mail with type translation (BEGIN->b, END->e, FAIL->a, ALL->bea)
- `-hold_jid`, `-t` for dependencies and arrays
- Defaults to `-cwd` when no explicit working directory

**HTCondor** -- Produces ClassAd submit files (no shebang):
- `universe = vanilla`, `executable = job.sh` as mandatory headers
- `request_cpus`, `request_memory`, `request_gpus` for resources
- `output/error/log` for I/O, `notify_user/notification` for mail
- `environment = "KEY=VAL ..."` for env vars (sorted, quoted)
- `+MaxWallTimeMins` for walltime limits
- Script body as commented block for reference
- `queue 1` as mandatory last line

**LoadLeveler** -- Produces `# @ key = value` job command files:
- `job_name`, `class`, `account_no` for identity
- `node`, `total_tasks`, `wall_clock_limit` for resources
- `resources = ConsumableMemory(<mb>)` for memory
- `notify_user`, `notification` (lowercase values: always/complete/error/never)
- `# @ queue` MUST be last directive (terminates block)

### Task 2: RegisterAllGenerators and default registry

Added to register.go:
- `RegisterAllGenerators(*generator.GeneratorRegistry)` -- registers all 6 generators
- `NewDefaultGeneratorRegistry() *generator.GeneratorRegistry` -- convenience constructor

## Deviations from Plan

None -- plan executed exactly as written.

## Decisions Made

| Decision | Rationale |
|---|---|
| Grid Engine defaults to -cwd | Convention: GE jobs run in submission dir by default |
| HTCondor +JobName custom attribute | No native ClassAd job name; +JobName is common convention |
| HTCondor script body as comments | Submit files aren't shell scripts; body is informational |
| LoadLeveler ConsumableMemory() | Standard LL resource syntax for memory requests |
| LoadLeveler lowercase notifications | LL convention uses lowercase values unlike other schedulers |

## Test Results

- Grid Engine: 14 tests passing (basic, -pe smp, h_rt/h_vmem, gpu, cwd, mail types, deps, array, provenance, env, body)
- HTCondor: 12 tests passing (ClassAd format, resources, queue terminator, env, notification types, output, walltime, workdir, provenance, script body)
- LoadLeveler: 13 tests passing (directive format, queue terminator, wall_clock_limit, node/tasks, memory, notification types, output, provenance, env, body, full job)

## Commits

| Task | Commit | Description |
|---|---|---|
| 1 | 24a96cb | Grid Engine, HTCondor, LoadLeveler generators + tests |
| 2 | 502511e | RegisterAllGenerators and NewDefaultGeneratorRegistry |
