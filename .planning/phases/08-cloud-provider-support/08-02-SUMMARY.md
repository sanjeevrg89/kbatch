---
phase: "08"
plan: "02"
subsystem: "cli"
tags: [skypilot, cli, cloud-provider, infra-flag]
dependency_graph:
  requires: ["08-01"]
  provides: ["--infra flag on deploy and sky-config", "Runner.Launch with infra passthrough"]
  affects: ["08-03"]
tech_stack:
  added: []
  patterns: ["flag passthrough from CLI to subprocess"]
key_files:
  created: []
  modified:
    - "pkg/hpcparser/skypilot/runner.go"
    - "pkg/hpcparser/skypilot/runner_test.go"
    - "cmd/hpcparser/deploy.go"
    - "cmd/hpcparser/skyconfig.go"
decisions:
  - id: "08-02-01"
    decision: "--infra placed before --dryrun in Launch args"
    rationale: "SkyPilot convention: resource flags before execution flags"
  - id: "08-02-02"
    decision: "Install suggestion expanded to all 9 cloud extras"
    rationale: "Users targeting any cloud need the appropriate extra installed"
metrics:
  duration: "3 min"
  completed: "2026-03-06"
---

# Phase 08 Plan 02: CLI Infra Flag Wiring Summary

**One-liner:** Wire --infra flag through deploy/sky-config CLI commands and Runner.Launch for cloud provider targeting.

## What Was Done

### Task 1: Add --infra to Runner.Launch
- Extended `Runner.Launch` signature with `infra string` parameter
- When non-empty, appends `--infra <value>` to sky CLI subprocess args
- Placed --infra before --dryrun to follow SkyPilot argument conventions
- Added `TestRunnerLaunchWithInfra` and `TestRunnerLaunchWithInfraRegion` tests
- Updated all existing Launch test call sites for new 4-parameter signature

**Commit:** `b950788`

### Task 2: Add --infra flag to deploy and sky-config commands
- Added `--infra` flag to `deploy` command with description and help examples
- Added `--infra` flag to `sky-config` command with description and help examples
- Deploy passes `deployInfra` to both `skypilot.Convert()` and `runner.Launch()`
- Sky-config passes `skyConfigInfra` to `skypilot.Convert()`
- Deploy summary displays "Infra:" line when --infra is specified
- Updated `requireSky()` install suggestion to include all cloud extras

**Commit:** `70c5654`

## Verification Results

- `go build ./cmd/hpcparser/... ./pkg/hpcparser/...` -- compiles cleanly
- `go test ./pkg/hpcparser/... ./cmd/hpcparser/...` -- all pass
- `hpcparser deploy --help` -- shows --infra flag with examples
- `hpcparser sky-config --help` -- shows --infra flag with examples
- `hpcparser sky-config job.sh --infra aws` -- produces YAML with `infra: aws` in resources

## Deviations from Plan

None -- plan executed exactly as written.

## Decisions Made

| ID | Decision | Rationale |
|----|----------|-----------|
| 08-02-01 | --infra placed before --dryrun in Launch args | SkyPilot convention: resource flags before execution flags |
| 08-02-02 | Install suggestion expanded to all 9 cloud extras | Users targeting any cloud need the appropriate extra installed |

## Commits

| Hash | Type | Description |
|------|------|-------------|
| b950788 | feat | Add infra parameter to Runner.Launch |
| 70c5654 | feat | Add --infra flag to deploy and sky-config commands |

## Next Phase Readiness

Plan 08-02 completes the CLI wiring for --infra. Plan 08-03 (validation and tests) can proceed -- all plumbing is in place for end-to-end infra targeting.
