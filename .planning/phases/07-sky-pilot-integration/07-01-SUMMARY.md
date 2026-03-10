---
phase: 07-sky-pilot-integration
plan: 01
subsystem: cloud-integration
tags: [skypilot, yaml, resource-mapping, hpc-to-cloud]

# Dependency graph
requires:
  - phase: 01-core-architecture
    provides: ir.JobSpec and ir.Resources types for resource mapping input
provides:
  - SkyResources and SkyAutostop types for HPC-to-SkyPilot resource mapping
  - NormalizeMemory function for HPC memory format conversion
  - MapResources function for full JobSpec resource translation
  - BuildYAMLDocument function for yaml.v3 Node trees with provenance comments
  - Warning type for non-fatal unmappable resource reporting
  - SkyTask struct as logical Sky Pilot task representation
affects: [07-02-convert, 07-03-runner, 07-04-cli-commands, 07-05-deploy]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "yaml.v3 Node API for YAML generation with comments"
    - "Provenance comments on value nodes (not key nodes)"
    - "Warning accumulation pattern for non-fatal mapping issues"

key-files:
  created:
    - pkg/hpcparser/skypilot/errors.go
    - pkg/hpcparser/skypilot/resources.go
    - pkg/hpcparser/skypilot/resources_test.go
    - pkg/hpcparser/skypilot/yamlgen.go
    - pkg/hpcparser/skypilot/yamlgen_test.go
  modified: []

key-decisions:
  - "MapResources returns MapResourcesResult struct (not multiple returns) for cleaner API"
  - "NumNodes only set when > 1 (Sky Pilot default is 1)"
  - "Memory with no unit suffix assumes MB"
  - "CPU mapping uses N+ format (Sky Pilot minimum CPUs)"
  - "Walltime maps to autostop with Down=true and provenance comment noting semantic difference"
  - "Envs sorted alphabetically for deterministic YAML output"

patterns-established:
  - "Warning accumulation: unmappable resources produce []Warning, not errors"
  - "yaml.v3 Node builder: HeadComment on root, LineComment on value nodes only"
  - "Provenance map: field name -> source directive text for inline comments"

# Metrics
duration: 3min
completed: 2026-03-06
---

# Phase 7 Plan 1: Resource Mapping and YAML Generation Summary

**HPC-to-SkyPilot resource mapping (memory, GPU, CPU, walltime) with yaml.v3 Node builder producing provenance-commented YAML**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-06T01:59:23Z
- **Completed:** 2026-03-06T02:02:20Z
- **Tasks:** 2
- **Files created:** 5

## Accomplishments
- NormalizeMemory handles all HPC memory formats (4G->4GB, 4096M->4096MB, pure numeric->MB)
- MapResources converts full JobSpec to SkyResources with warnings for unmappable fields (constraints, extensions)
- BuildYAMLDocument generates yaml.v3 Node trees with provenance comments showing source HPC directives
- 38 test cases covering resource mapping, YAML generation, edge cases, and provenance comment placement

## Task Commits

Each task was committed atomically:

1. **Task 1: Create errors.go and resources.go with HPC-to-SkyPilot resource mapping** - `c82dc9b` (feat)
2. **Task 2: Create yamlgen.go YAML Node builder with provenance comments** - `1bef511` (feat)

## Files Created/Modified
- `pkg/hpcparser/skypilot/errors.go` - Warning type, ErrSkyNotFound sentinel error
- `pkg/hpcparser/skypilot/resources.go` - NormalizeMemory, MapResources, mapGPU, mapCpus, walltimeToAutostop
- `pkg/hpcparser/skypilot/resources_test.go` - Table-driven tests for all resource mapping functions
- `pkg/hpcparser/skypilot/yamlgen.go` - SkyTask struct, BuildYAMLDocument with provenance comments
- `pkg/hpcparser/skypilot/yamlgen_test.go` - YAML generation tests including comment placement verification

## Decisions Made
- MapResources returns a MapResourcesResult struct bundling Resources, Autostop, NumNodes, and Warnings for a cleaner API than multiple return values
- NumNodes only populated when > 1 since Sky Pilot defaults to single node
- Pure numeric memory values (no unit) assumed to be MB per common HPC convention
- CPU count mapped to "N+" format (Sky Pilot "at least N" semantics)
- Autostop provenance comment includes "(autostop, not hard limit)" to clarify semantic difference from HPC walltime

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Fixed yaml.LiteralScalarStyle -> yaml.LiteralStyle**
- **Found during:** Task 2 (YAML generation)
- **Issue:** Used `yaml.LiteralScalarStyle` which does not exist in gopkg.in/yaml.v3; correct constant is `yaml.LiteralStyle`
- **Fix:** Changed to `yaml.LiteralStyle`
- **Files modified:** pkg/hpcparser/skypilot/yamlgen.go
- **Verification:** Build and tests pass
- **Committed in:** 1bef511 (Task 2 commit)

**2. [Rule 1 - Bug] Fixed test assertions for unquoted YAML values**
- **Found during:** Task 2 (YAML generation tests)
- **Issue:** Tests expected quoted output (`"GPU:2"`, `"0.001"`) but yaml.v3 renders these unquoted
- **Fix:** Updated assertions to match actual yaml.v3 output format
- **Files modified:** pkg/hpcparser/skypilot/yamlgen_test.go
- **Verification:** All tests pass
- **Committed in:** 1bef511 (Task 2 commit)

---

**Total deviations:** 2 auto-fixed (2 bugs)
**Impact on plan:** Minor yaml.v3 API corrections. No scope creep.

## Issues Encountered
None beyond the auto-fixed deviations above.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- SkyResources, SkyAutostop, and SkyTask types ready for convert.go (Plan 02)
- BuildYAMLDocument ready for sky-config and deploy commands
- Warning accumulation pattern established for downstream plans

---
*Phase: 07-sky-pilot-integration*
*Completed: 2026-03-06*
