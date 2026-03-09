---
phase: 12
plan: 01
subsystem: release-infrastructure
tags: [goreleaser, docker, shell-completion, cobra, homebrew, ghcr]
depends_on: []
provides:
  - Shell completion subcommand (bash/zsh/fish/powershell)
  - Goreleaser v2 cross-platform build configuration
  - Scratch-based Docker release image
  - Homebrew tap formula auto-publish
  - Multi-arch Docker manifest for GHCR
affects:
  - 12-02 (GitHub Actions release workflow uses goreleaser config)
  - 12-03 (install script references release artifacts)
tech_stack:
  added: [goreleaser-v2]
  patterns: [ldflags-injection, multi-arch-docker, scratch-container]
key_files:
  created:
    - cmd/hpcparser/completion.go
    - .goreleaser.yml
    - Dockerfile.release
  modified:
    - cmd/hpcparser/main.go
    - cmd/hpcparser/cancel.go
    - cmd/hpcparser/deploy.go
    - cmd/hpcparser/detect.go
    - cmd/hpcparser/jobs.go
    - cmd/hpcparser/logs.go
    - cmd/hpcparser/parse.go
    - cmd/hpcparser/skyconfig.go
    - cmd/hpcparser/status.go
    - cmd/hpcparser/validate.go
    - pkg/hpcparser/schedulers/loadleveler/parser.go
decisions:
  - Used cobra built-in GenBashCompletion/GenZshCompletion/GenFishCompletion for shell completion
  - Goreleaser v2 format with version header
  - Scratch-based Docker image for minimal container footprint
  - Homebrew tap at sanjeevrg89/homebrew-tap with skip_upload auto
metrics:
  duration: 6 min
  completed: 2026-03-09
---

# Phase 12 Plan 01: Shell Completion and Release Config Summary

Shell completion subcommand via cobra built-ins, goreleaser v2 config for cross-platform builds (linux/darwin, amd64/arm64) with Docker GHCR and Homebrew tap, scratch-based release Dockerfile.

## What Was Done

### Task 1: Shell completion subcommand and version variables
- Created `cmd/hpcparser/completion.go` with cobra-based completion for bash, zsh, fish, and powershell
- Added `commit` and `date` variables alongside existing `version` in main.go for goreleaser ldflags injection
- Registered `completionCmd` in main() after existing subcommands

### Task 2: Goreleaser config and Docker release image
- Created `.goreleaser.yml` with version 2 header
- Configured builds for linux+darwin on amd64+arm64 with CGO_ENABLED=0 and -trimpath
- Set ldflags for version/commit/date injection via `main.version`, `main.commit`, `main.date`
- Added archives with tar.gz format and checksums
- Configured GitHub release (draft: false, prerelease: auto)
- Added Homebrew tap formula auto-publish to sanjeevrg89/homebrew-tap
- Added two Docker image entries (amd64, arm64) using Dockerfile.release with buildx and OCI labels
- Added two docker_manifests combining amd64+arm64 for versioned and latest tags
- Created `Dockerfile.release` as a scratch-based minimal container

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] Fixed pre-existing CLI build errors**
- **Found during:** Task 1
- **Issue:** `cmd/hpcparser` package did not compile due to numerous API mismatches between CLI commands and underlying packages
- **Fix:** Updated 10 CLI files to match current API signatures:
  - `schedulers.NewDefaultRegistry()` -> `parser.NewRegistry()` + `schedulers.RegisterAll()`
  - `DetectScheduler(content, registry)` -> `DetectScheduler(content)` returning `(string, float64)`
  - `jobspec.DetectedScheduler` -> `jobspec.SourceScheduler`
  - `ParseWithDetection(Reader)` -> `ParseWithDetection(string)`
  - `requireSky()` returning `(*Runner, error)` -> returning `*Runner`
  - `skypilot.Convert()` -> `skypilot.ConvertJobSpec()`
  - `BuildYAMLDocument(task, string)` -> `BuildYAMLDocument(task, warnings)`
  - `runner.Launch(5 args)` -> `runner.Launch(yamlPath, clusterName)`
  - `runner.Cancel()` / `runner.Logs()` / `runner.JobsQueue()` -> available Runner methods
  - Removed duplicate `loadlevelerParser.Detect` method (detection.go vs parser.go)
- **Files modified:** cancel.go, deploy.go, detect.go, jobs.go, logs.go, parse.go, skyconfig.go, status.go, validate.go, loadleveler/parser.go
- **Commit:** e775825

## Verification Results

All 7 criteria passed:
1. `go build ./cmd/hpcparser` compiles without errors
2. `./hpcparser completion bash` outputs bash completion script
3. `./hpcparser completion zsh` outputs zsh completion script
4. `./hpcparser completion fish` outputs fish completion script
5. `.goreleaser.yml` exists and is valid YAML with `version: 2`
6. `.goreleaser.yml` includes both `linux` and `darwin` in goos
7. `Dockerfile.release` exists with scratch base

## Commits

| Commit | Type | Description |
|--------|------|-------------|
| e775825 | feat | Add shell completion subcommand and fix CLI build |
| 77957f1 | feat | Add goreleaser config and Docker release image |
