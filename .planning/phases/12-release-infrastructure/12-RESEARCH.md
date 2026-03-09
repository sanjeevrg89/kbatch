# Phase 12: Release Infrastructure - Research

**Researched:** 2026-03-08
**Domain:** Release automation (goreleaser, Homebrew, PyPI, changelogs)
**Confidence:** HIGH

## Summary

This phase automates the release pipeline so that pushing a git tag produces cross-platform binaries, a Docker image on GHCR, a Homebrew tap formula, and a PyPI package -- all without manual steps. The standard approach for Go CLI tools is goreleaser with GitHub Actions, which handles binary builds, archives, checksums, Docker images, Homebrew tap updates, and GitHub Release creation in a single pipeline.

The project already has a `release.yml` workflow and `build-wheels.yml` workflow, but both are outdated (reference `./cmd/quantum`, use Go 1.21, and don't use goreleaser). These will be replaced entirely by a goreleaser-based workflow. The Python SDK already has the right structure (`sdk/hpcparser/`) with binary bundling support via `_binary.py` and `pyproject.toml` with `package-data` for `bin/*`.

**Primary recommendation:** Use goreleaser v2 with GitHub Actions for the Go release pipeline, and a separate job in the same workflow for PyPI publishing via trusted publishing (OIDC, no tokens).

## Standard Stack

### Core
| Tool | Version | Purpose | Why Standard |
|------|---------|---------|--------------|
| goreleaser | v2 (latest) | Binary builds, archives, checksums, Docker, Homebrew | 15k+ stars, used by GitHub CLI, standard for Go |
| goreleaser/goreleaser-action | v7 | GitHub Actions integration | Official action, handles install + run |
| pypa/gh-action-pypi-publish | release/v1 | PyPI trusted publishing | Official PyPA action, OIDC-based |
| spf13/cobra | v1.10.1 (already in go.mod) | Shell completion generation | Built-in `GenBashCompletion` etc. |

### Supporting
| Tool | Purpose | When to Use |
|------|---------|-------------|
| docker buildx | Multi-arch Docker images | Building linux/amd64 + linux/arm64 images |
| actions/checkout@v4 | Git checkout with full history | `fetch-depth: 0` required for goreleaser changelog |
| actions/setup-go@v5 | Go toolchain setup | Match go.mod version (1.25) |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| goreleaser | Manual `go build` + scripts | Current approach; goreleaser eliminates 100+ lines of shell |
| Trusted publishing | API token | Token requires secret management; OIDC is zero-config |
| cibuildwheel | Simple `python -m build` | cibuildwheel overkill -- this is a pure-Python wrapper with bundled binary |

**Installation (dev):**
```bash
# goreleaser (local testing)
brew install goreleaser/tap/goreleaser
# or
go install github.com/goreleaser/goreleaser/v2@latest
```

## Architecture Patterns

### Recommended Project Structure (new/modified files)
```
.goreleaser.yml              # goreleaser configuration
Dockerfile.release           # Scratch-based Docker image for GHCR
CHANGELOG.md                 # Keep a Changelog format
.github/workflows/
  release.yml                # REPLACED: goreleaser + PyPI pipeline
cmd/hpcparser/
  main.go                    # MODIFIED: version via ldflags
  completion.go              # NEW: completion subcommand
sdk/hpcparser/
  pyproject.toml             # MODIFIED: version sync
```

### Pattern 1: goreleaser Configuration
**What:** Single `.goreleaser.yml` drives the entire Go release pipeline.
**When to use:** Every tagged release.
**Example:**
```yaml
# .goreleaser.yml
version: 2

builds:
  - id: hpcparser
    main: ./cmd/hpcparser
    binary: hpcparser
    env:
      - CGO_ENABLED=0
    goos:
      - linux
    goarch:
      - amd64
      - arm64
    ldflags:
      - -s -w
      - -X main.version={{.Version}}
      - -X main.commit={{.ShortCommit}}
      - -X main.date={{.CommitDate}}
    mod_timestamp: "{{.CommitTimestamp}}"
    flags:
      - -trimpath

archives:
  - id: hpcparser
    builds:
      - hpcparser
    format: tar.gz
    name_template: "hpcparser_{{.Version}}_{{.Os}}_{{.Arch}}"
    files:
      - LICENSE*
      - README*

checksum:
  name_template: "checksums.txt"

changelog:
  disable: true
  # We use --release-notes flag instead

release:
  github:
    owner: lifeiscrazy
    name: quantumhpc
  draft: false
  prerelease: auto

brews:
  - name: hpcparser
    repository:
      owner: sanjeevrg89
      name: homebrew-tap
      branch: main
      token: "{{.Env.HOMEBREW_TAP_TOKEN}}"
    directory: Formula
    homepage: "https://github.com/lifeiscrazy/quantumhpc"
    description: "Universal HPC job script parser"
    license: "MIT"
    install: |
      bin.install "hpcparser"
    test: |
      system "#{bin}/hpcparser", "--version"
    skip_upload: auto
    commit_msg_template: "chore: update hpcparser to {{.Tag}}"

dockers:
  - id: hpcparser-amd64
    goos: linux
    goarch: amd64
    ids:
      - hpcparser
    image_templates:
      - "ghcr.io/lifeiscrazy/hpcparser:{{.Version}}-amd64"
      - "ghcr.io/lifeiscrazy/hpcparser:latest-amd64"
    dockerfile: Dockerfile.release
    use: buildx
    build_flag_templates:
      - "--platform=linux/amd64"
      - "--label=org.opencontainers.image.created={{.Date}}"
      - "--label=org.opencontainers.image.title={{.ProjectName}}"
      - "--label=org.opencontainers.image.revision={{.FullCommit}}"
      - "--label=org.opencontainers.image.version={{.Version}}"
      - "--label=org.opencontainers.image.source={{.GitURL}}"
  - id: hpcparser-arm64
    goos: linux
    goarch: arm64
    ids:
      - hpcparser
    image_templates:
      - "ghcr.io/lifeiscrazy/hpcparser:{{.Version}}-arm64"
      - "ghcr.io/lifeiscrazy/hpcparser:latest-arm64"
    dockerfile: Dockerfile.release
    use: buildx
    build_flag_templates:
      - "--platform=linux/arm64"
      - "--label=org.opencontainers.image.created={{.Date}}"
      - "--label=org.opencontainers.image.title={{.ProjectName}}"
      - "--label=org.opencontainers.image.revision={{.FullCommit}}"
      - "--label=org.opencontainers.image.version={{.Version}}"
      - "--label=org.opencontainers.image.source={{.GitURL}}"

docker_manifests:
  - name_template: "ghcr.io/lifeiscrazy/hpcparser:{{.Version}}"
    image_templates:
      - "ghcr.io/lifeiscrazy/hpcparser:{{.Version}}-amd64"
      - "ghcr.io/lifeiscrazy/hpcparser:{{.Version}}-arm64"
  - name_template: "ghcr.io/lifeiscrazy/hpcparser:latest"
    image_templates:
      - "ghcr.io/lifeiscrazy/hpcparser:latest-amd64"
      - "ghcr.io/lifeiscrazy/hpcparser:latest-arm64"
```

### Pattern 2: Scratch Docker Image
**What:** Minimal Docker image with just the Go binary.
**Example:**
```dockerfile
# Dockerfile.release
FROM scratch
COPY hpcparser /usr/bin/hpcparser
ENTRYPOINT ["/usr/bin/hpcparser"]
```
Note: goreleaser copies the correct platform binary automatically. The binary name in COPY must match the `binary` field in builds.

### Pattern 3: Cobra Shell Completion Subcommand
**What:** Built-in `completion` command that generates shell scripts at runtime.
**Example:**
```go
// cmd/hpcparser/completion.go
package main

import (
    "os"
    "github.com/spf13/cobra"
)

var completionCmd = &cobra.Command{
    Use:   "completion [bash|zsh|fish|powershell]",
    Short: "Generate shell completion scripts",
    Long: `Generate shell completion scripts for hpcparser.

To load completions:

Bash:
  $ source <(hpcparser completion bash)
  # To load completions for each session, execute once:
  # Linux:
  $ hpcparser completion bash > /etc/bash_completion.d/hpcparser
  # macOS:
  $ hpcparser completion bash > $(brew --prefix)/etc/bash_completion.d/hpcparser

Zsh:
  $ source <(hpcparser completion zsh)
  # To load completions for each session, execute once:
  $ hpcparser completion zsh > "${fpath[1]}/_hpcparser"

Fish:
  $ hpcparser completion fish | source
  # To load completions for each session, execute once:
  $ hpcparser completion fish > ~/.config/fish/completions/hpcparser.fish
`,
    DisableFlagsInUseLine: true,
    ValidArgs:             []string{"bash", "zsh", "fish", "powershell"},
    Args:                  cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
    RunE: func(cmd *cobra.Command, args []string) error {
        switch args[0] {
        case "bash":
            return rootCmd.GenBashCompletion(os.Stdout)
        case "zsh":
            return rootCmd.GenZshCompletion(os.Stdout)
        case "fish":
            return rootCmd.GenFishCompletion(os.Stdout, true)
        case "powershell":
            return rootCmd.GenPowerShellCompletionWithDesc(os.Stdout)
        }
        return nil
    },
}
```
Then add `rootCmd.AddCommand(completionCmd)` in `main()`.

### Pattern 4: GitHub Actions Release Workflow
**What:** Single workflow triggered by git tag, runs goreleaser + PyPI publish.
**Example:**
```yaml
name: Release
on:
  push:
    tags:
      - "v*"

permissions:
  contents: write
  packages: write
  id-token: write

jobs:
  goreleaser:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0  # REQUIRED for goreleaser changelog
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - name: Extract release notes from CHANGELOG.md
        id: changelog
        run: |
          VERSION=${GITHUB_REF#refs/tags/v}
          # Extract section between version headers
          awk '/^## \['"$VERSION"'\]/{flag=1; next} /^## \[/{flag=0} flag' CHANGELOG.md > /tmp/release-notes.md
      - name: Login to GHCR
        uses: docker/login-action@v3
        with:
          registry: ghcr.io
          username: ${{ github.actor }}
          password: ${{ secrets.GITHUB_TOKEN }}
      - uses: goreleaser/goreleaser-action@v7
        with:
          distribution: goreleaser
          version: "~> v2"
          args: release --clean --release-notes=/tmp/release-notes.md
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
          HOMEBREW_TAP_TOKEN: ${{ secrets.HOMEBREW_TAP_TOKEN }}

  pypi-publish:
    needs: goreleaser
    runs-on: ubuntu-latest
    environment:
      name: pypi
      url: https://pypi.org/p/hpcparser
    permissions:
      id-token: write
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - uses: actions/setup-python@v5
        with:
          python-version: "3.11"
      - name: Build Go binary for linux/amd64
        run: |
          VERSION=${GITHUB_REF#refs/tags/v}
          mkdir -p sdk/hpcparser/src/hpcparser/bin
          CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
            -ldflags="-s -w -X main.version=${VERSION}" \
            -trimpath \
            -o sdk/hpcparser/src/hpcparser/bin/hpcparser-linux-amd64 \
            ./cmd/hpcparser
          chmod +x sdk/hpcparser/src/hpcparser/bin/hpcparser-linux-amd64
      - name: Sync version to pyproject.toml
        run: |
          VERSION=${GITHUB_REF#refs/tags/v}
          sed -i "s/^version = .*/version = \"${VERSION}\"/" sdk/hpcparser/pyproject.toml
      - name: Build sdist and wheel
        run: |
          pip install build
          cd sdk/hpcparser
          python -m build
      - name: Publish to PyPI
        uses: pypa/gh-action-pypi-publish@release/v1
        with:
          packages-dir: sdk/hpcparser/dist/
```

### Pattern 5: CHANGELOG.md (Keep a Changelog)
**What:** Standardized changelog format that goreleaser can extract from.
**Example:**
```markdown
# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.1.0] - 2026-03-XX

### Added
- PBS Pro, LSF, Grid Engine, HTCondor, LoadLeveler parser support
- Sky Pilot integration for cloud deployment
- Shell completion for bash, zsh, fish
- Python SDK with bundled binary
- Homebrew tap installation

### Changed
- Improved error messages with line numbers

### Fixed
- Edge case in multi-line SBATCH directive parsing

## [1.0.0] - 2026-XX-XX

### Added
- Initial release with Slurm parser
- JSON/YAML output formats
- Script validation
- CLI tool (parse, detect, validate)
```

### Anti-Patterns to Avoid
- **Building Docker images in goreleaser without buildx:** Always use `use: buildx` for multi-arch support.
- **Using `fetch-depth: 1` in checkout:** goreleaser needs full git history for changelog and version detection.
- **Storing PyPI API tokens as secrets:** Use trusted publishing (OIDC) instead -- zero secret management.
- **Running goreleaser without `--clean`:** Old artifacts in `dist/` cause conflicts.
- **Hardcoding Go version in CI:** Use `go-version-file: go.mod` to stay in sync.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Cross-compilation matrix | Shell script with GOOS/GOARCH loops | goreleaser `builds` section | Handles archives, checksums, naming conventions |
| GitHub Release creation | `softprops/action-gh-release` manually | goreleaser `release` section | Integrated with build artifacts, checksums |
| Homebrew formula generation | Manual .rb file maintenance | goreleaser `brews` section | Auto-generates formula, auto-pushes to tap repo |
| Shell completion scripts | Handwritten bash/zsh/fish files | Cobra's built-in `GenXCompletion` | Stays in sync with command tree automatically |
| Release notes extraction | Custom awk/sed script | `awk` one-liner in CI (shown above) | Simple enough; no tool needed |
| Docker multi-arch manifests | Manual `docker manifest create` | goreleaser `docker_manifests` | Handles manifest creation and push atomically |

**Key insight:** goreleaser replaces the existing 58-line `release.yml` and adds Docker, Homebrew, and checksums for free. The existing workflow manually builds 2 platforms; goreleaser handles all targets declaratively.

## Common Pitfalls

### Pitfall 1: HOMEBREW_TAP_TOKEN Permissions
**What goes wrong:** goreleaser fails to push formula to tap repo with 403 error.
**Why it happens:** `GITHUB_TOKEN` is scoped to the current repo only. Pushing to `sanjeevrg89/homebrew-tap` requires cross-repo access.
**How to avoid:** Create a Personal Access Token (classic) with `repo` scope, or a fine-grained PAT with Contents write on the tap repo. Store as `HOMEBREW_TAP_TOKEN` secret.
**Warning signs:** goreleaser succeeds for everything except brew formula push.

### Pitfall 2: PyPI Version Mismatch
**What goes wrong:** PyPI package version doesn't match git tag.
**Why it happens:** `pyproject.toml` has hardcoded `version = "0.1.0"`, and nobody updates it before build.
**How to avoid:** Use `sed` in CI to replace version from git tag before building. Or use `setuptools-scm` for automatic git-tag-based versioning.
**Warning signs:** `pip install hpcparser==1.1.0` fails because PyPI has `0.1.0`.

### Pitfall 3: Binary Not Executable in PyPI Package
**What goes wrong:** `pip install hpcparser` works but binary calls fail with permission denied.
**Why it happens:** Go binary loses execute permission during wheel building.
**How to avoid:** Explicitly `chmod +x` the binary before building the wheel. Verify with `file` command in CI.
**Warning signs:** Works on CI (Linux), fails after install.

### Pitfall 4: goreleaser Docker Needs Login First
**What goes wrong:** Docker push to GHCR fails with authentication error.
**Why it happens:** goreleaser doesn't handle registry login; it assumes you're already authenticated.
**How to avoid:** Add `docker/login-action@v3` step before goreleaser runs.
**Warning signs:** goreleaser builds succeed, Docker push fails.

### Pitfall 5: Scratch Docker Image Missing CA Certificates
**What goes wrong:** hpcparser binary works in Docker but HTTPS calls fail.
**Why it happens:** `scratch` image has no root CA certificates.
**How to avoid:** For a CLI parser that doesn't make network calls, scratch is fine. If it ever needs HTTPS (e.g., Sky Pilot), switch to `gcr.io/distroless/static-debian12` or copy `/etc/ssl/certs/ca-certificates.crt` from a builder stage.
**Warning signs:** TLS handshake errors at runtime.

### Pitfall 6: ldflags Version Variable Path
**What goes wrong:** `hpcparser --version` shows empty or "dev" version.
**Why it happens:** goreleaser's `-X main.version={{.Version}}` must match the Go variable name exactly.
**How to avoid:** Verify the variable is `var version = "..."` in `main.go` (current code has `var version = "0.2.0"` -- correct). The ldflags path must be `main.version` since cmd/hpcparser is package main.
**Warning signs:** Binary reports wrong version after release.

## Code Examples

### Cobra Completion Registration (in main.go)
```go
// Add to main() alongside other subcommands
rootCmd.AddCommand(completionCmd)
```

### awk One-Liner for CHANGELOG Extraction
```bash
# Extract release notes for version X.Y.Z from Keep a Changelog format
VERSION=${GITHUB_REF#refs/tags/v}
awk '/^## \['"$VERSION"'\]/{flag=1; next} /^## \[/{flag=0} flag' CHANGELOG.md > /tmp/release-notes.md
```

### PyPI Trusted Publishing Setup
On PyPI (https://pypi.org/manage/account/publishing/), configure:
- PyPI project name: `hpcparser`
- Owner: `lifeiscrazy`
- Repository name: `quantumhpc`
- Workflow name: `release.yml`
- Environment name: `pypi`

### goreleaser Local Testing
```bash
# Validate config
goreleaser check

# Dry run (no publish)
goreleaser release --snapshot --clean

# Full release (after tagging)
git tag -a v1.1.0 -m "Release v1.1.0"
git push origin v1.1.0
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|-------------|------------------|--------------|--------|
| goreleaser v1 YAML | goreleaser v2 with `version: 2` header | 2024 | New config format, `dockers` section changes |
| `brews` with `tap` field | `brews` with `repository` field | goreleaser v2 | `tap` renamed to `repository` |
| PyPI API token secrets | Trusted publishing (OIDC) | 2023-2024 | No secrets to manage, 25%+ of PyPI uploads use it |
| `softprops/action-gh-release` | goreleaser handles releases | N/A | goreleaser integrates release creation |
| `dockers` (v1) | `dockers` (v2) with buildx native | goreleaser v2.12+ | Old `dockers` deprecated, v2 supports multi-platform natively |

**Deprecated/outdated:**
- The existing `release.yml` references `./cmd/quantum` (not `./cmd/hpcparser`) and Go 1.21 (project uses 1.25)
- The existing `build-wheels.yml` uses `cibuildwheel` which is overkill for bundling a pre-built binary
- goreleaser `dockers` (v1) is being phased out in favor of `dockers` (v2) or `dockers_v2`

## Open Questions

1. **goreleaser v2 dockers vs dockers_v2**
   - What we know: goreleaser v2 is deprecating the old `dockers` section in favor of `dockers_v2` (which uses buildx natively). Both work currently.
   - What's unclear: Whether `dockers` (v1 style) is still fully supported in latest goreleaser v2, or if `dockers_v2` is required.
   - Recommendation: Use the v1-style `dockers` config with `use: buildx` -- it works and has more community examples. Migrate to `dockers_v2` if goreleaser warns during `goreleaser check`.

2. **PyPI package: sdist vs wheel**
   - What we know: Decision says bundle linux/amd64 binary only. `python -m build` creates both sdist and wheel by default.
   - What's unclear: Whether sdist should also include the binary (large), or just the Python source.
   - Recommendation: Build only the wheel (`python -m build --wheel`) since the binary is platform-specific. Include sdist without binary as fallback for source installs.

3. **Homebrew tap: source formula**
   - What we know: Decision says "both pre-built binary formula AND source formula available."
   - What's unclear: goreleaser only generates a binary bottle formula. A source formula requires a separate hand-written `.rb` file.
   - Recommendation: Start with goreleaser's binary formula only. Add source formula manually later if users request it.

## Sources

### Primary (HIGH confidence)
- [GoReleaser Builds Configuration](https://goreleaser.com/customization/builds/go/) - build config fields
- [GoReleaser Homebrew Taps](https://goreleaser.com/customization/homebrew/) - brews section (redirects to homebrew_formulas)
- [GoReleaser Homebrew Formulas](https://goreleaser.com/customization/homebrew_formulas/) - full brews config reference
- [GoReleaser Docker v2](https://goreleaser.com/customization/dockers_v2/) - multi-platform Docker config
- [GoReleaser GitHub Actions](https://goreleaser.com/ci/actions/) - CI integration
- [Cobra Shell Completion](https://cobra.dev/docs/how-to-guides/shell-completion/) - built-in completion support
- [PyPI Trusted Publishing](https://docs.pypi.org/trusted-publishers/using-a-publisher/) - OIDC setup
- [pypa/gh-action-pypi-publish](https://github.com/pypa/gh-action-pypi-publish) - official PyPI publish action

### Secondary (MEDIUM confidence)
- [GoReleaser + Homebrew Tutorial](https://dev.to/aurelievache/learning-go-by-examples-part-9-use-homebrew-goreleaser-for-distributing-a-golang-app-44ae) - end-to-end walkthrough
- [Carlos Becker multi-platform Docker](https://carlosbecker.com/posts/multi-platform-docker-images-goreleaser-gh-actions/) - Docker manifest patterns
- [GoReleaser Completions with Cobra](https://carlosbecker.com/posts/golang-completions-cobra/) - practical examples

### Tertiary (LOW confidence)
- goreleaser `dockers_v2` vs `dockers` deprecation timeline - based on single doc page note

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - goreleaser is the de facto standard, verified via official docs
- Architecture: HIGH - patterns verified across official docs and multiple tutorials
- Pitfalls: HIGH - derived from official docs (token scoping, fetch-depth) and project-specific analysis (version variable, existing workflows)
- Docker config: MEDIUM - v2 deprecation status unclear, but v1-style with buildx works

**Research date:** 2026-03-08
**Valid until:** 2026-04-08 (goreleaser is stable; 30-day window)
