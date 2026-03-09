# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.1.0] - 2026-03-XX

### Added
- PBS Pro job script parser (`#PBS` directives)
- LSF job script parser (`#BSUB` directives)
- Grid Engine job script parser (`#$` directives)
- HTCondor job script parser (`.sub` ClassAd format)
- LoadLeveler job script parser (`#@` directives)
- Automatic scheduler detection across all 6 schedulers
- Shell completion for bash, zsh, and fish (`hpcparser completion`)
- Sky Pilot integration for cloud deployment (`hpcparser deploy`, `hpcparser sky-config`)
- Cluster management commands (`hpcparser status`, `hpcparser cancel`, `hpcparser logs`, `hpcparser jobs`)
- Python SDK with bundled Go binary (`pip install hpcparser`)
- Homebrew tap installation (`brew install sanjeevrg89/tap/hpcparser`)
- Automated cross-platform binary releases via goreleaser
- Docker images on GHCR (`ghcr.io/lifeiscrazy/hpcparser`)
- Benchmark tests for all 6 parsers
- CITATION.cff for academic citations
- Comprehensive godoc comments on all exported symbols

### Changed
- Improved error messages with line numbers and context
- Deduplicated parseJobScript implementation (skyconfig.go and deploy.go share single function)
- Removed dead code from parser/options.go

### Fixed
- Edge cases in multi-line SBATCH directive parsing
- `gpu_type` field now round-trips correctly through Python SDK

## [1.0.0] - 2026-03-07

### Added
- Initial release with Slurm job script parser (`#SBATCH` directives)
- CLI tool with `parse`, `detect`, and `validate` subcommands
- JSON and YAML output formats
- Script validation with error reporting
- Unified JobSpec model for structured job representation

[Unreleased]: https://github.com/lifeiscrazy/quantumhpc/compare/v1.1.0...HEAD
[1.1.0]: https://github.com/lifeiscrazy/quantumhpc/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/lifeiscrazy/quantumhpc/releases/tag/v1.0.0
