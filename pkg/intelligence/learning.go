package intelligence

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sanjeevrg89/kbatch/pkg/slurm"
)

// JobRecord stores the outcome of a past job for learning.
type JobRecord struct {
	ID              string
	Timestamp       time.Time
	GPUType         string
	GPUCount        int
	Nodes           int
	WorkloadType    string
	Framework       string // "pytorch", "tensorflow", etc.
	Strategy        ParallelStrategy
	BatchSize       int
	MixedPrecision  string
	Checkpointing   bool
	WalltimeMinutes int
	Succeeded       bool
	ThroughputGPU   float64 // samples/sec/GPU or tokens/sec/GPU
	GPUUtilization  float64 // 0-100
	PeakMemoryGB    float64
	Settings        map[string]string // All env vars/settings used
}

// LearningOptimizer recommends settings based on historical job data.
type LearningOptimizer struct {
	Records []JobRecord
}

// HistoricalRecommendation contains a recommendation derived from past jobs.
type HistoricalRecommendation struct {
	BasedOnJobs     int
	Confidence      float64 // 0-1 based on number of matching records
	Strategy        ParallelStrategy
	BatchSize       int
	MixedPrecision  string
	Settings        map[string]string
	Recommendations []string
}

// NewLearningOptimizer creates a new LearningOptimizer with empty history.
func NewLearningOptimizer() *LearningOptimizer {
	return &LearningOptimizer{
		Records: []JobRecord{},
	}
}

// RecordJob adds a job outcome to the learning history.
func (lo *LearningOptimizer) RecordJob(record JobRecord) {
	lo.Records = append(lo.Records, record)
}

// Recommend returns a historical recommendation for a job spec and workload type.
// It finds similar past jobs, filters to successful ones, and extracts the best
// performing settings.
func (lo *LearningOptimizer) Recommend(spec *slurm.JobSpec, workloadType slurm.WorkloadType) *HistoricalRecommendation {
	gpuType := inferGPUType(spec)
	gpuCount := spec.TotalGPUs()
	wtStr := workloadType.String()

	// Find similar successful jobs.
	var matches []JobRecord
	for _, r := range lo.Records {
		if !r.Succeeded {
			continue
		}
		if !strings.EqualFold(r.GPUType, gpuType) {
			continue
		}
		if r.WorkloadType != wtStr {
			continue
		}
		if !similarGPUCount(r.GPUCount, gpuCount) {
			continue
		}
		matches = append(matches, r)
	}

	rec := &HistoricalRecommendation{
		BasedOnJobs: len(matches),
		Confidence:  confidence(len(matches)),
		Settings:    make(map[string]string),
	}

	if len(matches) == 0 {
		rec.Recommendations = []string{
			"Limited history. Using default optimization. Run more jobs to improve recommendations.",
		}
		return rec
	}

	// Sort by throughput descending to find best performer.
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].ThroughputGPU > matches[j].ThroughputGPU
	})

	best := matches[0]
	worst := matches[len(matches)-1]

	rec.Strategy = best.Strategy
	rec.BatchSize = best.BatchSize
	rec.MixedPrecision = best.MixedPrecision

	// Copy settings from best performer.
	for k, v := range best.Settings {
		rec.Settings[k] = v
	}

	// Build recommendation messages.
	rec.Recommendations = append(rec.Recommendations,
		fmt.Sprintf("Based on %d similar jobs, recommended strategy is %s with batch_size=%d",
			len(matches), best.Strategy, best.BatchSize),
	)

	if worst.ThroughputGPU > 0 {
		ratio := best.ThroughputGPU / worst.ThroughputGPU
		if ratio >= 2.0 {
			rec.Recommendations = append(rec.Recommendations,
				fmt.Sprintf("Best settings achieve %.1fx throughput vs default", ratio),
			)
		}
	}

	return rec
}

// Stats returns a count of recorded jobs grouped by workload type.
func (lo *LearningOptimizer) Stats() map[string]int {
	counts := make(map[string]int)
	for _, r := range lo.Records {
		counts[r.WorkloadType]++
	}
	return counts
}

// DefaultHistoryPath returns the default on-disk path for persisted job history
// (~/.kbatch/history.json).
func DefaultHistoryPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".kbatch", "history.json")
}

// LoadHistory loads historical job records from a JSON file. If the file does
// not exist, an empty LearningOptimizer is returned with no error.
func LoadHistory(path string) (*LearningOptimizer, error) {
	lo := NewLearningOptimizer()
	if path == "" {
		return lo, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return lo, nil
		}
		return lo, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return lo, nil
	}
	if err := json.Unmarshal(data, &lo.Records); err != nil {
		return lo, err
	}
	return lo, nil
}

// SaveHistory persists recorded job outcomes to a JSON file, creating parent
// directories if needed.
func (lo *LearningOptimizer) SaveHistory(path string) error {
	if path == "" {
		return fmt.Errorf("empty history path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(lo.Records, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// similarGPUCount returns true if the counts are within +-50% of each other.
func similarGPUCount(a, b int) bool {
	if a == 0 && b == 0 {
		return true
	}
	if a == 0 || b == 0 {
		return false
	}
	ratio := float64(a) / float64(b)
	return ratio >= 0.5 && ratio <= 1.5
}

// confidence maps the number of matching records to a confidence score.
func confidence(n int) float64 {
	switch {
	case n == 0:
		return 0.0
	case n <= 2:
		return 0.3
	case n <= 5:
		return 0.6
	case n <= 10:
		return 0.8
	default:
		return 0.95
	}
}

// inferGPUType is a package-internal function defined in framework_optimizer.go.
// We call it directly since we are in the same package.
