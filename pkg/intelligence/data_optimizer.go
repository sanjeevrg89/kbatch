package intelligence

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// DataPipelineRecommendation contains analysis results and optimization
// recommendations for training data loading pipelines.
type DataPipelineRecommendation struct {
	DataloaderOptimized bool
	CurrentBottleneck   string // "none", "dataloader", "io", "preprocessing"
	Recommendations     []DataRecommendation
	EnvVars             map[string]string
	EstimatedSpeedup    float64
}

// DataRecommendation is a single data pipeline optimization suggestion.
type DataRecommendation struct {
	Category    string // "dataloader", "format", "caching", "prefetch"
	Description string
	Setting     string // Specific config to apply
	Impact      string // "high", "medium", "low"
}

// dataLoadingProfile holds detected data loading patterns from a script.
type dataLoadingProfile struct {
	hasDataLoader     bool
	numWorkers        int
	numWorkersSet     bool
	hasPinMemory      bool
	pinMemoryEnabled  bool
	hasPrefetchFactor bool
	prefetchFactor    int
	usesFFCV          bool
	usesWebDataset    bool
	usesHuggingFace   bool
	usesRawImages     bool
	usesS3GCS         bool
	usesCSVJSON       bool
	hasRepeatedAccess bool
	isMultiNode       bool
}

var (
	reDataLoader     = regexp.MustCompile(`DataLoader\s*\(`)
	reNumWorkers     = regexp.MustCompile(`num_workers\s*=\s*(\d+)`)
	rePinMemoryTrue  = regexp.MustCompile(`pin_memory\s*=\s*True`)
	rePinMemoryFalse = regexp.MustCompile(`pin_memory\s*=\s*False`)
	rePinMemoryAny   = regexp.MustCompile(`pin_memory\s*=\s*(True|False)`)
	rePrefetchFactor = regexp.MustCompile(`prefetch_factor\s*=\s*(\d+)`)
	reFFCV           = regexp.MustCompile(`ffcv\.loader|from\s+ffcv`)
	reWebDataset     = regexp.MustCompile(`wds\.WebDataset|webdataset`)
	reHuggingFace    = regexp.MustCompile(`load_dataset\s*\(|datasets\.load_dataset`)
	reRawImages      = regexp.MustCompile(`ImageFolder|PIL\.Image|torchvision\.datasets`)
	reS3GCS          = regexp.MustCompile(`s3://|gs://`)
	reCSVJSON        = regexp.MustCompile(`read_csv|read_json|\.csv|\.json|pd\.read_`)
	reEpochLoop      = regexp.MustCompile(`for\s+epoch|num_epochs|epochs`)
)

// OptimizeDataPipeline analyzes a job script and returns data loading
// optimization recommendations based on detected patterns.
func OptimizeDataPipeline(spec *slurm.JobSpec, workloadType slurm.WorkloadType) *DataPipelineRecommendation {
	result := &DataPipelineRecommendation{
		EnvVars:          make(map[string]string),
		EstimatedSpeedup: 1.0,
	}

	profile := detectDataLoadingProfile(spec)
	hasGPU := spec.GPUsPerNode > 0

	// Already-optimized fast path: FFCV or WebDataset in use.
	if profile.usesFFCV {
		result.DataloaderOptimized = true
		result.CurrentBottleneck = "none"
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "format",
			Description: "FFCV data loading detected - pipeline is already highly optimized",
			Setting:     "ffcv.loader",
			Impact:      "low",
		})
		return result
	}

	if profile.usesWebDataset {
		result.DataloaderOptimized = true
		result.CurrentBottleneck = "none"
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "format",
			Description: "WebDataset streaming detected - pipeline is already optimized for I/O",
			Setting:     "wds.WebDataset",
			Impact:      "low",
		})
		return result
	}

	// Determine bottleneck.
	result.CurrentBottleneck = determineBottleneck(profile)

	// 1. Worker count optimization.
	optimizeWorkers(spec, profile, result)

	// 2. Pin memory recommendation.
	optimizePinMemory(hasGPU, profile, result)

	// 3. Prefetch factor recommendation.
	optimizePrefetch(profile, result)

	// 4. Data format recommendations.
	optimizeDataFormat(profile, result)

	// 5. HuggingFace-specific recommendations.
	optimizeHuggingFace(profile, result)

	// 6. Caching recommendations.
	optimizeCaching(profile, result)

	// Mark as optimized only if no high-impact recommendations remain.
	result.DataloaderOptimized = !hasHighImpactRecommendation(result.Recommendations)

	return result
}

// detectDataLoadingProfile scans the script body for data loading patterns.
func detectDataLoadingProfile(spec *slurm.JobSpec) dataLoadingProfile {
	script := spec.Script
	p := dataLoadingProfile{
		isMultiNode: spec.Nodes > 1,
	}

	p.hasDataLoader = reDataLoader.MatchString(script)

	if m := reNumWorkers.FindStringSubmatch(script); m != nil {
		p.numWorkersSet = true
		p.numWorkers, _ = strconv.Atoi(m[1])
	}

	if rePinMemoryAny.MatchString(script) {
		p.hasPinMemory = true
		p.pinMemoryEnabled = rePinMemoryTrue.MatchString(script)
	}

	if m := rePrefetchFactor.FindStringSubmatch(script); m != nil {
		p.hasPrefetchFactor = true
		p.prefetchFactor, _ = strconv.Atoi(m[1])
	}

	p.usesFFCV = reFFCV.MatchString(script)
	p.usesWebDataset = reWebDataset.MatchString(script)
	p.usesHuggingFace = reHuggingFace.MatchString(script)
	p.usesRawImages = reRawImages.MatchString(script)
	p.usesS3GCS = reS3GCS.MatchString(script)
	p.usesCSVJSON = reCSVJSON.MatchString(script)
	p.hasRepeatedAccess = reEpochLoop.MatchString(script)

	return p
}

// determineBottleneck identifies the primary data pipeline bottleneck.
func determineBottleneck(p dataLoadingProfile) string {
	if p.usesS3GCS {
		return "io"
	}
	if p.usesRawImages || p.usesCSVJSON {
		return "preprocessing"
	}
	if p.hasDataLoader && (!p.numWorkersSet || p.numWorkers == 0) {
		return "dataloader"
	}
	return "none"
}

// optimizeWorkers adds worker-count recommendations.
func optimizeWorkers(spec *slurm.JobSpec, p dataLoadingProfile, result *DataPipelineRecommendation) {
	cpus := spec.CPUsPerTask
	if cpus == 0 {
		cpus = 4 // sensible default
	}

	optimal := cpus
	if optimal > 8 {
		optimal = 8
	}

	if !p.numWorkersSet || p.numWorkers == 0 {
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "dataloader",
			Description: fmt.Sprintf("Set num_workers=%d (min of CPUsPerTask=%d and 8) for parallel data loading", optimal, cpus),
			Setting:     fmt.Sprintf("num_workers=%d", optimal),
			Impact:      "high",
		})
		result.EnvVars["DATALOADER_NUM_WORKERS"] = strconv.Itoa(optimal)
		result.EstimatedSpeedup *= 1.3
	} else if p.numWorkers > cpus {
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "dataloader",
			Description: fmt.Sprintf("WARNING: num_workers=%d exceeds CPUsPerTask=%d causing CPU oversubscription; reduce to %d", p.numWorkers, cpus, optimal),
			Setting:     fmt.Sprintf("num_workers=%d", optimal),
			Impact:      "high",
		})
		result.EnvVars["DATALOADER_NUM_WORKERS"] = strconv.Itoa(optimal)
		result.EstimatedSpeedup *= 1.2
	}
}

// optimizePinMemory adds pin_memory recommendations for GPU workloads.
func optimizePinMemory(hasGPU bool, p dataLoadingProfile, result *DataPipelineRecommendation) {
	if !hasGPU {
		return
	}
	if !p.hasPinMemory || !p.pinMemoryEnabled {
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "dataloader",
			Description: "Enable pin_memory=True for 5-10% data transfer speedup",
			Setting:     "pin_memory=True",
			Impact:      "medium",
		})
		result.EstimatedSpeedup *= 1.07
	}
}

// optimizePrefetch adds prefetch_factor recommendations.
func optimizePrefetch(p dataLoadingProfile, result *DataPipelineRecommendation) {
	if !p.hasPrefetchFactor {
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "prefetch",
			Description: "Set prefetch_factor=2 to overlap data loading with computation",
			Setting:     "prefetch_factor=2",
			Impact:      "medium",
		})
		result.EnvVars["DATALOADER_PREFETCH_FACTOR"] = "2"
		result.EstimatedSpeedup *= 1.1
	}
}

// optimizeDataFormat adds data format conversion recommendations.
func optimizeDataFormat(p dataLoadingProfile, result *DataPipelineRecommendation) {
	if p.usesRawImages {
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "format",
			Description: "Convert raw image loading (PIL/ImageFolder) to FFCV for up to 30x data loading speedup",
			Setting:     "ffcv.loader.Loader",
			Impact:      "high",
		})
		result.EstimatedSpeedup *= 3.0
	}

	if p.usesS3GCS {
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "format",
			Description: "Use WebDataset for efficient streaming from cloud storage (S3/GCS)",
			Setting:     "wds.WebDataset",
			Impact:      "high",
		})
		result.EstimatedSpeedup *= 2.0
	}

	if p.usesCSVJSON {
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "format",
			Description: "Convert CSV/JSON data to Arrow/Parquet for faster columnar reads",
			Setting:     "pyarrow.parquet or pandas.to_parquet",
			Impact:      "medium",
		})
		result.EstimatedSpeedup *= 1.5
	}
}

// optimizeHuggingFace adds HuggingFace datasets-specific recommendations.
func optimizeHuggingFace(p dataLoadingProfile, result *DataPipelineRecommendation) {
	if !p.usesHuggingFace {
		return
	}
	result.Recommendations = append(result.Recommendations, DataRecommendation{
		Category:    "format",
		Description: "Enable HuggingFace datasets streaming mode for large datasets to avoid full download",
		Setting:     "load_dataset(..., streaming=True)",
		Impact:      "high",
	})
	result.EstimatedSpeedup *= 1.5
}

// optimizeCaching adds caching and shared-filesystem recommendations.
func optimizeCaching(p dataLoadingProfile, result *DataPipelineRecommendation) {
	if p.hasRepeatedAccess {
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "caching",
			Description: "Cache frequently accessed data in /dev/shm (shared memory) or tmpfs for faster repeated reads",
			Setting:     "data_dir=/dev/shm/cache",
			Impact:      "medium",
		})
		result.EstimatedSpeedup *= 1.2
	}

	if p.isMultiNode {
		result.Recommendations = append(result.Recommendations, DataRecommendation{
			Category:    "caching",
			Description: "Use shared filesystem (FSx Lustre, GCS FUSE) for multi-node data access to avoid per-node duplication",
			Setting:     "shared_filesystem=true",
			Impact:      "medium",
		})
		result.EstimatedSpeedup *= 1.15
	}
}

// hasHighImpactRecommendation returns true if any recommendation has high impact.
func hasHighImpactRecommendation(recs []DataRecommendation) bool {
	for _, r := range recs {
		if strings.EqualFold(r.Impact, "high") {
			return true
		}
	}
	return false
}
