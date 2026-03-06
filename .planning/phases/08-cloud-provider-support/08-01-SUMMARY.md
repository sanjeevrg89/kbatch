---
phase: 08-cloud-provider-support
plan: 01
subsystem: skypilot-resources
tags: [gpu, accelerators, ir, skypilot, yaml, infra]
dependency-graph:
  requires: [07-sky-pilot-integration]
  provides: [gpu-type-mapping, infra-field, typed-accelerators]
  affects: [08-02, 08-03, 08-04]
tech-stack:
  added: []
  patterns: [gpu-type-normalization-map, infra-plumbing]
file-tracking:
  key-files:
    modified:
      - pkg/hpcparser/ir/types.go
      - pkg/hpcparser/schedulers/slurm/parser.go
      - pkg/hpcparser/skypilot/resources.go
      - pkg/hpcparser/skypilot/yamlgen.go
      - pkg/hpcparser/skypilot/convert.go
      - pkg/hpcparser/skypilot/resources_test.go
      - pkg/hpcparser/skypilot/convert_test.go
      - cmd/hpcparser/deploy.go
      - cmd/hpcparser/skyconfig.go
decisions:
  - id: 08-01-01
    decision: "gpuTypeMap uses lowercase keys for case-insensitive lookup"
    rationale: "HPC scripts use various cases; normalize to lowercase before lookup"
  - id: 08-01-02
    decision: "Unknown GPU types fall back to generic GPU:N format"
    rationale: "Better to produce output than fail on site-specific GPU names"
  - id: 08-01-03
    decision: "Infra emitted as first field in resources YAML mapping"
    rationale: "SkyPilot convention; infra determines where resources are provisioned"
  - id: 08-01-04
    decision: "Convert() takes infra as third parameter with empty string default"
    rationale: "Backward compatible; callers pass empty until infra flag is wired"
metrics:
  duration: 4min
  completed: 2026-03-06
---

# Phase 8 Plan 01: GPU Type Mapping and Infra Plumbing Summary

GPU type capture from Slurm --gres directives with SkyPilot accelerator mapping table (a100->A100:2) and infra field plumbing through SkyTask/YAML generation.

## What Was Done

### Task 1: Add GpuType to IR and update Slurm gres regex
- Added `GpuType string` field to `ir.Resources` struct after `GpuCount`
- Updated Slurm gres regex from `(?:gpu:)?(\d+)` to `gpu(?::([a-zA-Z0-9_-]+))?:(\d+)` to capture optional GPU type
- Updated gres handler to extract both type (m[1]) and count (m[2])
- Directive value now includes type when present (e.g., "gpu:a100:2")
- Verified regex matches: `gpu:2`, `gpu:a100:2`, `gpu:nvidia_a100:4`, `gpu:v100-32g:1`

### Task 2: Add GPU type mapping and infra field to SkyTask/YAML
- Added `gpuTypeMap` covering 18 GPU types: A100, A100-80GB, H100, H100-SXM, H200, V100, T4, L4, L40, L40S, A10, A10G, A40, A6000, RTX3090, RTX4090
- Added `NormalizeGPUType()` function for case-insensitive lookup
- Updated `mapGPU()` to accept `gpuType` parameter and produce typed accelerators (e.g., "A100:2")
- Added `Infra string` field to `SkyTask` struct
- Infra emitted as first field under resources mapping in YAML output
- Updated `Convert()` signature to accept `infra string` parameter
- Added Kubernetes path warning: when infra contains "kubernetes" or "k8s", warns about absolute paths in script body
- Updated all callers (deploy.go, skyconfig.go) with empty string default
- Added comprehensive tests for NormalizeGPUType and typed mapGPU

## Decisions Made

| ID | Decision | Rationale |
|----|----------|-----------|
| 08-01-01 | gpuTypeMap uses lowercase keys | Case-insensitive lookup for HPC script variants |
| 08-01-02 | Unknown GPU types fall back to GPU:N | Graceful degradation for site-specific GPU names |
| 08-01-03 | Infra is first field in resources YAML | SkyPilot convention for resource provisioning target |
| 08-01-04 | Convert() takes infra as third param | Backward compatible; empty default until infra flag wired |

## Deviations from Plan

None - plan executed exactly as written.

## Verification

- `go build ./pkg/hpcparser/... ./cmd/hpcparser/...` compiles cleanly
- `go test ./pkg/hpcparser/...` all pass (no regressions)
- Regex verified against all gres formats: gpu:2, gpu:a100:2, gpu:nvidia_a100:4, gpu:v100-32g:1
- mapGPU("a100", 2) produces "A100:2"
- SkyTask.Infra flows to YAML under resources as first field

## Commits

| Hash | Message |
|------|---------|
| 9f7dc12 | feat(08-01): add GpuType to IR and update Slurm gres regex |
| bafd2e7 | feat(08-01): add GPU type mapping, infra field, and K8s path warnings |

## Next Phase Readiness

Plan 08-02 (cloud provider registry) can proceed. The infra field is plumbed through Convert and YAML generation. GPU types are mapped to SkyPilot accelerator names. The foundation is ready for provider-specific configuration.
