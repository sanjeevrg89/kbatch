---
phase: "09-deployment-features"
plan: "03"
subsystem: "deployment"
tags: ["spot-instances", "cost-optimization", "distributed-translation", "deploy-command"]

dependency_graph:
  requires: ["09-01", "09-02", "09-04"]
  provides: ["deploy-spot-support", "deploy-cost-reasoning", "deploy-hpc-translation"]
  affects: ["09-05"]

tech_stack:
  added: []
  patterns: ["dryrun-cost-capture", "hpc-command-auto-translation"]

file_tracking:
  key_files:
    created: []
    modified:
      - "cmd/hpcparser/deploy.go"
      - "pkg/hpcparser/skypilot/convert.go"
      - "pkg/hpcparser/skypilot/convert_test.go"

decisions:
  - id: "09-03-01"
    decision: "Cost reasoning captured via sky launch --dryrun with fallback"
    rationale: "Dryrun output provides actual cloud/region/cost selection; fallback if parsing fails"
  - id: "09-03-02"
    decision: "HPC commands translated in Convert via TranslateHPCCommands instead of just warning"
    rationale: "Actual translation is more useful than just warning about incompatible commands"
  - id: "09-03-03"
    decision: "Multi-node coordination warning suppressed when HPC commands were translated"
    rationale: "Translation already handles distributed coordination; redundant warning removed"

metrics:
  duration: "4 min"
  completed: "2026-03-08"
---

# Phase 09 Plan 03: Deploy Spot, Cost Reasoning, and HPC Translation Summary

Enhanced deploy command with spot instance support, cost auto-selection display, and distributed job translation by wiring Plans 01/02/04 into deploy.go and convert.go.

## What Was Done

### Task 1: Integrate distributed translation into Convert
- Replaced static HPC command warnings in `Convert()` with actual `TranslateHPCCommands()` calls
- When script contains srun/mpirun/mpiexec/ibrun or is multi-node, commands are auto-translated to torchrun equivalents
- module load/purge/swap/unload auto-removed with explanatory comments
- Multi-node coordination warning only emitted when no HPC commands were translated (avoids redundancy)
- Updated `TestConvert_HPCCommandsTranslated` and added `TestConvert_MultiNodeWithHPCCommandsNoCoordinationWarning`

### Task 2: Add --spot, --max-cost flags and cost reasoning
- Added `--spot` flag: triggers `sky jobs launch` via `runner.Launch(spot=true)` for managed spot jobs with auto-recovery
- Added `--max-cost` flag: displays hourly budget limit in deploy summary
- Cost reasoning (DEPLOY-01): when no `--infra` specified, runs `sky launch --dryrun` on generated YAML and parses output for cloud/region/cost selection
- Deploy summary now shows: spot mode indicator, budget line, and auto-selection reasoning
- Updated help text with spot and max-cost examples

## Decisions Made

| Decision | Rationale |
|----------|-----------|
| Cost reasoning via dryrun with fallback | Dryrun provides actual selection; graceful fallback if sky not installed or output format changes |
| Replace HPC warnings with translation | Translation is actionable; warnings only told users about problems |
| Suppress coordination warning after translation | Translated scripts already handle distributed coordination |

## Commits

| Hash | Message |
|------|---------|
| 60ea4bc | feat(09-03): integrate distributed translation into Convert |
| 1fced23 | feat(09-03): add --spot, --max-cost flags and cost reasoning to deploy |

## Deviations from Plan

None - plan executed exactly as written.

## Verification

- `go build ./pkg/hpcparser/... ./cmd/hpcparser/...` compiles cleanly
- `go test ./pkg/hpcparser/skypilot/...` passes (all 19 tests)
- `hpcparser deploy --help` shows --spot and --max-cost flags
- Deploy summary includes spot mode, cost reasoning from dryrun, and budget display

## Next Phase Readiness

Plan 09-05 (final wiring) can proceed. All deploy enhancements are in place:
- Spot launch routing works through runner.Launch(spot=true)
- Cost auto-selection captured from dryrun output
- Multi-node HPC commands auto-translated in Convert
