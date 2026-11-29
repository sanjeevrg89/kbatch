// Package intelligence is kbatch's optimization brain — ten modules that
// analyze HPC-to-Kubernetes workloads and generate actionable recommendations
// for performance, cost, safety, and sustainability.
//
// # Architecture
//
// Every module follows the same contract: accept a parsed [slurm.JobSpec] and
// [slurm.WorkloadType], return a typed decision struct containing concrete
// recommendations with environment variables, impact ratings, and human-readable
// explanations. Modules are stateless and safe for concurrent use.
//
// # Pre-Flight Intelligence (v1.1–v1.2)
//
// These modules run before the workload starts to catch issues early:
//
//   - [Optimize] recommends the optimal distributed training strategy
//     (FSDP, DDP, ZeRO, Pipeline/Tensor Parallel) based on GPU count,
//     framework, and interconnect topology.
//
//   - [PredictMemory] estimates GPU VRAM consumption from model size,
//     optimizer state, gradients, and activations — flagging OOM risk
//     before the job launches.
//
//   - [ScanScript] performs static security analysis of HPC scripts,
//     detecting hardcoded credentials, privilege escalation, unsafe
//     dependencies, and code injection patterns.
//
//   - [EstimateCost] computes multi-cloud cost breakdowns across AWS,
//     GCP, Azure, CoreWeave, and Lambda Labs with spot pricing.
//
// # Runtime Intelligence (v1.3)
//
// These modules optimize workload resilience during execution:
//
//   - [RecommendCheckpoint] selects the checkpoint backend (FSDP,
//     DeepSpeed, Lightning, HuggingFace), interval, and sharding
//     strategy based on walltime, model size, and spot instance risk.
//
//   - [RecommendElastic] configures elastic training with auto-scaling
//     worker ranges, rendezvous backends, and framework-specific
//     environment variables for PyTorch, Horovod, and Ray.
//
//   - [OptimizeDataPipeline] identifies data loading bottlenecks and
//     recommends format upgrades (FFCV, WebDataset, Parquet), worker
//     tuning, and caching strategies.
//
// # Operational Intelligence (v2.0)
//
// These modules govern where and how workloads run at fleet scale:
//
//   - [GenerateProfilingConfig] and [AnalyzeProfile] inject
//     framework-native profilers (PyTorch, TensorFlow, JAX) and
//     classify bottlenecks into compute, communication, dataloader,
//     or memory categories with optimization recipes.
//
//   - [RouteWorkload] scores clusters on cost, GPU availability,
//     network features (NVLink, InfiniBand, RDMA), and latency to
//     recommend the optimal placement — with MPI and inference-aware
//     weight rebalancing.
//
//   - [RecommendCarbonAware] estimates job emissions across 9 cloud
//     regions using GPU TDP models, recommends the lowest-carbon
//     region, and suggests temporal shifting for off-peak scheduling.
//
//   - [LearningOptimizer] records job outcomes and recommends settings
//     from the best-performing historical runs, with confidence scoring
//     based on sample size.
package intelligence
