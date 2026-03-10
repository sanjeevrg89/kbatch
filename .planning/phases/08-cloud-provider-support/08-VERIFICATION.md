---
phase: 08-cloud-provider-support
verified: 2026-03-06T14:30:00Z
status: human_needed
score: 6/6 must-haves verified (structural)
human_verification:
  - test: "Deploy a job to AWS with --infra aws"
    expected: "SkyPilot provisions an EC2/EKS instance and runs the job"
    why_human: "Requires AWS credentials and real cloud infrastructure"
  - test: "Deploy a job to GCP with --infra gcp"
    expected: "SkyPilot provisions a GCE/GKE instance and runs the job"
    why_human: "Requires GCP credentials and real cloud infrastructure"
  - test: "Deploy a job to Azure with --infra azure"
    expected: "SkyPilot provisions an Azure VM/AKS and runs the job"
    why_human: "Requires Azure credentials and real cloud infrastructure"
  - test: "Deploy a job to Lambda Labs with --infra lambda"
    expected: "SkyPilot provisions a Lambda Labs GPU instance"
    why_human: "Requires Lambda Labs API key and account"
  - test: "Deploy a job to Kubernetes with --infra kubernetes"
    expected: "SkyPilot deploys to local K8s cluster"
    why_human: "Requires configured kubeconfig and running cluster"
  - test: "Verify GPU type mapping produces correct accelerator in YAML"
    expected: "hpcparser sky-config job-with-a100.sh --infra aws produces accelerators: A100:2"
    why_human: "Can verify with CLI but needs manual inspection of output"
---

# Phase 8: Cloud Provider Support Verification Report

**Phase Goal:** Support all major clouds, GPU clouds, and on-prem Kubernetes clusters
**Verified:** 2026-03-06T14:30:00Z
**Status:** human_needed
**Re-verification:** No -- initial verification

## Goal Achievement

### Architecture Note

This phase implements cloud provider support via a **thin plumbing layer** that delegates to SkyPilot. The project does NOT implement cloud-specific provisioning logic. Instead, it:

1. Captures GPU type from Slurm `--gres` directives into the IR
2. Maps GPU types to SkyPilot accelerator names (a100 -> A100)
3. Plumbs an `--infra` flag from CLI through Convert/YAML/Runner to `sky launch --infra`
4. Provides per-cloud setup documentation for users

This is architecturally correct -- SkyPilot is the multi-cloud orchestrator, and this project correctly wires the targeting through. But it means actual deployment to each cloud requires human verification with real credentials.

### Observable Truths

| # | Truth | Status | Evidence |
|---|-------|--------|----------|
| 1 | Jobs can deploy to AWS (EC2, EKS) | ? NEEDS HUMAN | `--infra aws` flag wired through CLI -> Convert -> YAML -> Runner.Launch -> `sky launch --infra aws`. Docs at `docs/cloud-setup/aws.md` (137 lines). Structural plumbing verified. |
| 2 | Jobs can deploy to GCP (GCE, GKE) | ? NEEDS HUMAN | `--infra gcp` flag wired identically. Docs at `docs/cloud-setup/gcp.md` (119 lines). Structural plumbing verified. |
| 3 | Jobs can deploy to Azure (VMs, AKS) | ? NEEDS HUMAN | `--infra azure` flag wired identically. Docs at `docs/cloud-setup/azure.md` (107 lines). Structural plumbing verified. |
| 4 | Jobs can deploy to GPU clouds (Lambda, CoreWeave, RunPod) | ? NEEDS HUMAN | `--infra lambda/coreweave/runpod` wired. Docs exist (82/108/87 lines). GPU type mapping covers A100, H100, V100, T4, L4, L40S, RTX3090, RTX4090 (18 types total). |
| 5 | Jobs can deploy to on-prem Kubernetes | ? NEEDS HUMAN | `--infra kubernetes` wired. K8s path warning implemented in Convert (absolute paths detected and warned). Docs at `docs/cloud-setup/kubernetes.md` (144 lines) with path warning. |
| 6 | Jobs can deploy to IBM Cloud and Oracle Cloud | ? NEEDS HUMAN | `--infra ibm/oci` wired. Docs at `docs/cloud-setup/ibm.md` (97 lines) and `docs/cloud-setup/oci.md` (110 lines). |

**Score:** 6/6 truths structurally verified, all 6 need human verification for end-to-end confirmation

### Required Artifacts

| Artifact | Expected | Status | Details |
|----------|----------|--------|---------|
| `pkg/hpcparser/ir/types.go` | GpuType field in Resources | VERIFIED | Line 23: `GpuType string` field present with json/yaml tags |
| `pkg/hpcparser/schedulers/slurm/parser.go` | Gres regex captures GPU type | VERIFIED | Line 63: regex `gpu(?::([a-zA-Z0-9_-]+))?:(\d+)` captures optional type. Line 183: `spec.Resources.GpuType = gpuType` |
| `pkg/hpcparser/skypilot/resources.go` | gpuTypeMap and NormalizeGPUType | VERIFIED | 192 lines. gpuTypeMap has 18 entries. NormalizeGPUType does case-insensitive lookup. mapGPU produces typed accelerators. |
| `pkg/hpcparser/skypilot/yamlgen.go` | Infra field in SkyTask and YAML emission | VERIFIED | 192 lines. SkyTask.Infra field at line 24. Emitted as first field under resources (lines 65-68). |
| `pkg/hpcparser/skypilot/convert.go` | Convert with infra parameter, K8s warnings | VERIFIED | 203 lines. Convert signature takes `infra string` (line 21). K8s path warning at lines 121-131. |
| `pkg/hpcparser/skypilot/runner.go` | Launch with infra parameter | VERIFIED | 142 lines. Launch accepts `infra string` (line 49). Passes `--infra` to sky CLI (lines 51-53). |
| `cmd/hpcparser/deploy.go` | --infra flag on deploy command | VERIFIED | 193 lines. `deployInfra` var (line 17). Flag registered (line 49). Passed to Convert (line 82) and Launch (line 191). Shown in summary (lines 103-105). |
| `cmd/hpcparser/skyconfig.go` | --infra flag on sky-config command | VERIFIED | 141 lines. `skyConfigInfra` var (line 44). Flag registered (line 48). Passed to Convert (line 84). |
| `docs/cloud-setup/README.md` | Index of all cloud guides | VERIFIED | 63 lines. Table with all 9 clouds, identifiers, and links to individual guides. |
| `docs/cloud-setup/aws.md` | AWS setup guide | VERIFIED | 137 lines. Has prerequisites, credentials, verify, example, GPU, troubleshooting sections. |
| `docs/cloud-setup/gcp.md` | GCP setup guide | VERIFIED | 119 lines. Complete guide structure. |
| `docs/cloud-setup/azure.md` | Azure setup guide | VERIFIED | 107 lines. Complete guide structure. |
| `docs/cloud-setup/lambda.md` | Lambda Labs setup guide | VERIFIED | 82 lines. Complete guide structure. |
| `docs/cloud-setup/coreweave.md` | CoreWeave setup guide | VERIFIED | 108 lines. Notes CKS/Kubernetes relationship. |
| `docs/cloud-setup/runpod.md` | RunPod setup guide | VERIFIED | 87 lines. Complete guide structure. |
| `docs/cloud-setup/kubernetes.md` | K8s setup guide with path warnings | VERIFIED | 144 lines. Absolute path warning present. |
| `docs/cloud-setup/ibm.md` | IBM Cloud setup guide | VERIFIED | 97 lines. Complete guide structure. |
| `docs/cloud-setup/oci.md` | Oracle Cloud setup guide | VERIFIED | 110 lines. Complete guide structure. |

### Key Link Verification

| From | To | Via | Status | Details |
|------|----|-----|--------|---------|
| `slurm/parser.go` | `ir/types.go` | `spec.Resources.GpuType = gpuType` | WIRED | Line 183 assigns GPU type from regex group 1 |
| `skypilot/resources.go` | `ir/types.go` | `mapGPU(spec.GpuCount, spec.GpuType)` | WIRED | Line 51 passes both count and type to mapGPU |
| `skypilot/yamlgen.go` | `SkyTask.Infra` | `task.Infra != ""` check + emit | WIRED | Lines 65-68 emit infra as first field in resources |
| `cmd/deploy.go` | `skypilot/convert.go` | `skypilot.Convert(jobspec, scriptPath, deployInfra)` | WIRED | Line 82 passes deployInfra to Convert |
| `cmd/deploy.go` | `skypilot/runner.go` | `runner.Launch(..., deployInfra)` | WIRED | Line 191 passes deployInfra to Launch |
| `cmd/skyconfig.go` | `skypilot/convert.go` | `skypilot.Convert(jobspec, sourceFile, skyConfigInfra)` | WIRED | Line 84 passes skyConfigInfra to Convert |
| `skypilot/runner.go` | sky CLI subprocess | `args = append(args, "--infra", infra)` | WIRED | Lines 51-53 append --infra to sky launch args |

### Requirements Coverage

| Requirement | Status | Blocking Issue |
|-------------|--------|----------------|
| CLOUD-01: AWS deployment | STRUCTURAL PASS, NEEDS HUMAN | --infra aws fully wired; requires real AWS credentials to confirm |
| CLOUD-02: GCP deployment | STRUCTURAL PASS, NEEDS HUMAN | --infra gcp fully wired; requires real GCP credentials to confirm |
| CLOUD-03: Azure deployment | STRUCTURAL PASS, NEEDS HUMAN | --infra azure fully wired; requires real Azure credentials to confirm |
| CLOUD-04: GPU clouds | STRUCTURAL PASS, NEEDS HUMAN | --infra lambda/coreweave/runpod wired; GPU type mapping covers 18 types |
| CLOUD-05: On-prem K8s | STRUCTURAL PASS, NEEDS HUMAN | --infra kubernetes wired with path warnings; requires real cluster |
| CLOUD-06: IBM + Oracle | STRUCTURAL PASS, NEEDS HUMAN | --infra ibm/oci wired; requires real cloud credentials |

### Anti-Patterns Found

| File | Line | Pattern | Severity | Impact |
|------|------|---------|----------|--------|
| (none) | - | - | - | No anti-patterns detected in any phase 8 artifacts |

### Test Coverage

All tests pass (`go test ./pkg/hpcparser/... ./cmd/hpcparser/...`):

| Test File | Tests | Coverage |
|-----------|-------|----------|
| `skypilot/resources_test.go` (308 lines) | TestNormalizeGPUType (23 cases), TestMapGPUWithType, TestMapGPUWithVendorPrefix | All 18 GPU type map entries |
| `skypilot/yamlgen_test.go` (305 lines) | TestBuildYAMLDocumentWithInfra, WithoutInfra, Kubernetes | Infra emission in YAML |
| `skypilot/convert_test.go` (414 lines) | TestConvertWithInfra, WithEmptyInfra, KubernetesPathWarning, NoWarningForRelativePaths, GPUTypeFlowsToAccelerators | Convert + K8s warnings |
| `skypilot/runner_test.go` (288 lines) | TestRunnerLaunchWithInfra, WithInfraRegion | Runner --infra passthrough |
| `slurm/parser_test.go` (71 lines) | TestGresGPUTypeExtraction (7 gres format variants) | Gres regex coverage |

### Human Verification Required

### 1. End-to-End AWS Deployment
**Test:** Run `hpcparser deploy job.sh --infra aws` with configured AWS credentials
**Expected:** SkyPilot provisions an EC2 instance, runs the job, and auto-terminates
**Why human:** Requires real AWS credentials and account

### 2. End-to-End GCP Deployment
**Test:** Run `hpcparser deploy job.sh --infra gcp`
**Expected:** SkyPilot provisions a GCE instance, runs the job
**Why human:** Requires real GCP credentials

### 3. End-to-End Azure Deployment
**Test:** Run `hpcparser deploy job.sh --infra azure`
**Expected:** SkyPilot provisions an Azure VM, runs the job
**Why human:** Requires real Azure credentials

### 4. GPU Cloud Deployment (any of Lambda/CoreWeave/RunPod)
**Test:** Run `hpcparser deploy gpu-job.sh --infra lambda` with a script containing `--gres=gpu:a100:2`
**Expected:** YAML contains `accelerators: A100:2` and SkyPilot provisions GPU instance
**Why human:** Requires GPU cloud account and API key

### 5. Kubernetes Deployment
**Test:** Run `hpcparser deploy job.sh --infra kubernetes` with configured kubeconfig
**Expected:** SkyPilot deploys to K8s cluster; warning emitted for absolute paths in script
**Why human:** Requires running K8s cluster with kubeconfig

### 6. GPU Type Mapping in sky-config Output
**Test:** Run `hpcparser sky-config gpu-job.sh --infra aws` where script has `--gres=gpu:a100:2`
**Expected:** YAML output shows `infra: aws` and `accelerators: A100:2` under resources
**Why human:** Can be done without cloud credentials but needs manual output inspection

### Gaps Summary

No structural gaps found. All artifacts exist, are substantive (no stubs, no placeholders, no TODOs), and are fully wired through the system. The complete data flow is verified:

1. Slurm `--gres=gpu:a100:2` -> IR `GpuType="a100"` (parser.go line 183)
2. IR `GpuType` -> SkyPilot `A100:2` accelerator (resources.go gpuTypeMap + mapGPU)
3. CLI `--infra aws` -> Convert infra param -> SkyTask.Infra (convert.go line 28)
4. SkyTask.Infra -> YAML `infra: aws` under resources (yamlgen.go lines 65-68)
5. CLI `--infra` -> Runner.Launch -> `sky launch --infra aws` subprocess (runner.go lines 51-53)

The phase's approach of delegating to SkyPilot for actual cloud orchestration is architecturally sound. The project's responsibility is to correctly translate HPC resources and pass the infra target through, which it does completely. Human verification is needed only to confirm that SkyPilot itself works correctly with each cloud provider.

---

_Verified: 2026-03-06T14:30:00Z_
_Verifier: Claude (gsd-verifier)_
