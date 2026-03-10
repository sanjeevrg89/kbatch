---
phase: 06-testing-infrastructure
plan: 02
subsystem: testing
tags: [fixtures, testdata, slurm, pbs, lsf, gridengine, htcondor, loadleveler, hpc]

# Dependency graph
requires:
  - phase: 06-01
    provides: Unit test infrastructure with coverage
provides:
  - 60 HPC job script fixtures (10 per scheduler)
  - Organized testdata directory structure
  - Feature coverage: basic jobs, arrays, GPU, MPI, dependencies, output, mail, constraints
affects:
  - 06-03 (Fuzzing tests will use fixtures as seed corpus)
  - Parser tests can reference fixtures for integration testing

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Fixtures organized by scheduler subdirectory"
    - "Descriptive naming: 001-feature-name.ext"
    - "Edge case fixtures for parser resilience testing"

key-files:
  created:
    - testdata/slurm/001-basic-job.sh through 010-edge-empty.sh
    - testdata/pbs/001-basic-job.sh through 010-edge-empty.sh
    - testdata/lsf/001-basic-job.sh through 010-edge-empty.sh
    - testdata/gridengine/001-basic-job.sh through 010-edge-empty.sh
    - testdata/htcondor/001-basic-job.sub through 010-edge-empty.sub
    - testdata/loadleveler/001-basic-job.sh through 010-edge-empty.sh
  modified: []

key-decisions:
  - "10 fixtures per scheduler for comprehensive feature coverage"
  - "Consistent naming convention with numeric prefix for ordering"
  - "Edge case fixtures (010-edge-empty) test parser resilience"
  - "HTCondor uses .sub extension (submit files), others use .sh (shell scripts)"

patterns-established:
  - "Fixture naming: NNN-feature-description.ext (e.g., 003-gpu-job.sh)"
  - "Each scheduler includes: basic job, arrays, GPU, walltime, output, mail, edge-empty"
  - "Fixtures are valid, parseable scripts ready for fuzzing seed corpus"

# Metrics
duration: 2min
completed: 2026-03-03
---

# Phase 6 Plan 02: Test Fixture Library Summary

**Comprehensive fixture library with 60 real-world HPC job scripts covering all 6 schedulers (10 fixtures each)**

## Performance

- **Duration:** 2 min
- **Started:** 2026-03-03T21:13:39Z
- **Completed:** 2026-03-03T21:15:XXZ
- **Tasks:** 2
- **Files modified:** 60 created

## Accomplishments

- Created 60 HPC job script fixtures for 6 schedulers
- Each scheduler has 10 fixtures covering major features
- Fixtures organized by scheduler subdirectory with descriptive names
- Edge case fixtures test parser resilience (empty directive handling)

## Task Commits

Each task was committed atomically:

1. **Task 1: Create Slurm and PBS fixtures** - `c00df56` (feat)
2. **Task 2: Create LSF, Grid Engine, HTCondor, LoadLeveler fixtures** - `66bacbd` (feat)

**Plan metadata:** (pending)

## Files Created/Modified

### Slurm (10 fixtures)
- `testdata/slurm/001-basic-job.sh` - Basic Slurm job
- `testdata/slurm/002-array-jobs.sh` - Job arrays
- `testdata/slurm/003-gpu-job.sh` - GPU request
- `testdata/slurm/004-mpi-job.sh` - MPI parallel job
- `testdata/slurm/005-dependencies.sh` - Job dependencies
- `testdata/slurm/006-environment.sh` - Environment variables
- `testdata/slurm/007-output-files.sh` - Output/error files
- `testdata/slurm/008-mail.sh` - Email notifications
- `testdata/slurm/009-constraints.sh` - Node constraints
- `testdata/slurm/010-edge-empty.sh` - Edge case: no directives

### PBS (10 fixtures)
- `testdata/pbs/001-basic-job.sh` - Basic PBS job
- `testdata/pbs/002-select-syntax.sh` - PBS Pro select syntax
- `testdata/pbs/003-nodes-ppn.sh` - Classic nodes:ppn syntax
- `testdata/pbs/004-gpu-job.sh` - GPU request
- `testdata/pbs/005-walltime.sh` - Extended walltime
- `testdata/pbs/006-array-jobs.sh` - Job arrays
- `testdata/pbs/007-project.sh` - Project/account
- `testdata/pbs/008-mail.sh` - Email notifications
- `testdata/pbs/009-dependencies.sh` - Job dependencies
- `testdata/pbs/010-edge-empty.sh` - Edge case: no directives

### LSF (10 fixtures)
- `testdata/lsf/001-basic-job.sh` - Basic LSF job
- `testdata/lsf/002-span.sh` - Span directives
- `testdata/lsf/003-gpu-job.sh` - GPU request
- `testdata/lsf/004-walltime.sh` - Extended walltime
- `testdata/lsf/005-queue.sh` - Queue selection
- `testdata/lsf/006-array-jobs.sh` - Job arrays
- `testdata/lsf/007-output.sh` - Output/error files
- `testdata/lsf/008-mail.sh` - Email notifications
- `testdata/lsf/009-dependencies.sh` - Job dependencies
- `testdata/lsf/010-edge-empty.sh` - Edge case: no directives

### Grid Engine (10 fixtures)
- `testdata/gridengine/001-basic-job.sh` - Basic Grid Engine job
- `testdata/gridengine/002-pe.sh` - Parallel environment
- `testdata/gridengine/003-gpu.sh` - GPU request
- `testdata/gridengine/004-walltime.sh` - Extended walltime
- `testdata/gridengine/005-queue.sh` - Queue selection
- `testdata/gridengine/006-array-jobs.sh` - Job arrays
- `testdata/gridengine/007-output.sh` - Output/error files
- `testdata/gridengine/008-mail.sh` - Email notifications
- `testdata/gridengine/009-hard.sh` - Hard resource requests
- `testdata/gridengine/010-edge-empty.sh` - Edge case: no directives

### HTCondor (10 fixtures - .sub files)
- `testdata/htcondor/001-basic-job.sub` - Basic HTCondor submit
- `testdata/htcondor/002-universe.sub` - Universe selection
- `testdata/htcondor/003-gpu.sub` - GPU request
- `testdata/htcondor/004-request-memory.sub` - Memory request
- `testdata/htcondor/005-queue.sub` - Queue/priority
- `testdata/htcondor/006-array-jobs.sub` - Job cluster (100 jobs)
- `testdata/htcondor/007-output.sub` - Output/error files
- `testdata/htcondor/008-notification.sub` - Email notifications
- `testdata/htcondor/009-requirements.sub` - Resource requirements
- `testdata/htcondor/010-edge-empty.sub` - Edge case: minimal

### LoadLeveler (10 fixtures)
- `testdata/loadleveler/001-basic-job.sh` - Basic LoadLeveler job
- `testdata/loadleveler/002-multi-step.sh` - Multi-step job
- `testdata/loadleveler/003-gpu.sh` - GPU request
- `testdata/loadleveler/004-walltime.sh` - Extended walltime
- `testdata/loadleveler/005-queue.sh` - Class selection
- `testdata/loadleveler/006-output.sh` - Output/error files
- `testdata/loadleveler/007-notification.sh` - Email notifications
- `testdata/loadleveler/008-checkpoint.sh` - Checkpoint configuration
- `testdata/loadleveler/009-account.sh` - Account specification
- `testdata/loadleveler/010-edge-empty.sh` - Edge case: no directives

## Decisions Made

- **10 fixtures per scheduler:** Provides comprehensive coverage without redundancy
- **Consistent naming:** `NNN-feature-description.ext` pattern for easy navigation
- **Edge case fixtures:** Each scheduler has a 010-edge-empty fixture to test parser resilience
- **HTCondor extension:** Uses `.sub` (submit file) instead of `.sh` since HTCondor submit files are config files, not shell scripts

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None - fixture creation was straightforward.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

- Fixture library ready for use in fuzzing tests (06-03)
- Fixtures can serve as seed corpus for fuzzing infrastructure
- Parser integration tests can reference fixtures for validation

---
*Phase: 06-testing-infrastructure*
*Completed: 2026-03-03*
