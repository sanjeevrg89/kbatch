# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.0.0] - 2026-03-25

### Added
- `taksha intelligence` CLI command -- runs all 10 intelligence modules against any HPC script
- `--modules` flag for selective analysis (e.g., `--modules security,cost,memory`)
- Framework-aware profiling injection for PyTorch, TensorFlow, and JAX
- Multi-cluster workload router with weighted scoring (cost, availability, network, latency)
- Carbon-aware scheduler with 9-region emissions database and temporal shifting
- Historical learning optimizer that recommends settings from past job outcomes
- Comprehensive package documentation (`doc.go`) for the intelligence engine
- 8 CLI integration tests for the intelligence command
- Water usage estimation for large GPU training jobs

## [1.3.0] - 2026-03-22

### Added
- Checkpoint strategy recommender with FSDP, DeepSpeed, Lightning, HuggingFace, and PyTorch backends
- Automatic checkpoint interval tuning based on walltime and spot instance risk
- Sharded checkpoint support for large models (>10GB) and multi-node (>4 nodes)
- Async (non-blocking) checkpoint for long-running jobs (>8h)
- Elastic training configuration with auto-scaling worker ranges
- Rendezvous backend selection (c10d, etcd) for PyTorch elastic
- Framework detection for torchrun, horovod, and ray elastic workloads
- Data pipeline bottleneck detector (dataloader, I/O, preprocessing)
- Format upgrade recommendations (FFCV, WebDataset, Parquet)
- Worker tuning and caching strategy recommendations
- 31 tests across checkpoint, elastic, and data pipeline modules

## [1.2.0] - 2026-03-16

### Added
- GPU memory predictor with VRAM estimation and OOM risk scoring (Safe/Moderate/High/Critical)
- Model size detection for known architectures (LLaMA-70B, BERT-Large, GPT-2, etc.)
- Optimization technique detection (gradient checkpointing, mixed precision, quantization, LoRA)
- Security scanner with 6 vulnerability categories (credentials, privilege escalation, injection, etc.)
- Pattern-based detection for AWS keys, private keys, passwords, unsafe pip, sudo, eval
- Multi-cloud cost estimator across AWS, GCP, Azure, CoreWeave, and Lambda Labs
- Spot/preemptible pricing comparison with savings calculation
- ML framework intelligence optimizer recommending FSDP/DDP/ZeRO/Pipeline/Tensor Parallel
- 57 tests across memory predictor, security scanner, and cost estimator

## [1.1.0] - 2026-03-09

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
- Docker images on GHCR (`ghcr.io/sanjeevrg89/hpcparser`)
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

[Unreleased]: https://github.com/sanjeevrg89/taksha/compare/v2.0.0...HEAD
[2.0.0]: https://github.com/sanjeevrg89/taksha/compare/v1.3.0...v2.0.0
[1.3.0]: https://github.com/sanjeevrg89/taksha/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/sanjeevrg89/taksha/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/sanjeevrg89/taksha/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/sanjeevrg89/taksha/releases/tag/v1.0.0
