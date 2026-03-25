package intelligence

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// ClusterInfo describes a Kubernetes cluster that can accept workloads.
type ClusterInfo struct {
	Name          string
	Provider      string         // "aws", "gcp", "azure", "coreweave", "lambda", "on-prem"
	Region        string
	AvailableGPUs map[string]int // gpu_type → count available
	GPUPricePerHr float64
	SpotAvailable bool
	SpotPrice     float64
	Latency       string   // "local", "regional", "cross-region"
	KueueEnabled  bool
	Features      []string // "nvlink", "infiniband", "rdma", "efa"
}

// RoutingDecision is the output of the cluster routing engine.
type RoutingDecision struct {
	RecommendedCluster string
	Reason             string
	Alternatives       []ClusterAlternative
	EstimatedCost      float64
	EstimatedWaitTime  string
	Recommendations    []string
}

// ClusterAlternative represents a runner-up cluster option.
type ClusterAlternative struct {
	Cluster string
	Cost    float64
	Reason  string
}

// Scoring weights (sum to 1.0).
const (
	weightCost         = 0.40
	weightAvailability = 0.25
	weightNetwork      = 0.20
	weightLatency      = 0.15
)

// RouteWorkload recommends the optimal Kubernetes cluster for a workload based
// on resource requirements, cost, and availability. It returns nil only when
// clusters is empty.
func RouteWorkload(spec *slurm.JobSpec, workloadType slurm.WorkloadType, clusters []ClusterInfo) *RoutingDecision {
	if len(clusters) == 0 {
		return &RoutingDecision{
			Reason:          "no clusters provided",
			Recommendations: []string{"Register at least one cluster to enable routing"},
		}
	}

	gpuType, gpuPerNode := parseGRES(spec)
	nodes := spec.Nodes
	if nodes < 1 {
		nodes = 1
	}
	totalGPUs := gpuPerNode * nodes

	isMPI := workloadType == slurm.WorkloadTypeMPI ||
		workloadType == slurm.WorkloadTypeOpenFOAM ||
		workloadType == slurm.WorkloadTypeGROMACS ||
		workloadType == slurm.WorkloadTypeLAMMPS
	isInference := workloadType.Category() == "Inference/Serving"
	isLargeTraining := totalGPUs > 32
	isSpotEligible := isCheckpointable(workloadType) && spec.TimeLimit.Hours() > 4

	// --- Phase 1: Filter eligible clusters ---
	var eligible []scored

	for _, c := range clusters {
		if totalGPUs > 0 {
			avail := clusterGPUCapacity(c, gpuType)
			if avail < totalGPUs {
				continue
			}
		}

		// MPI hard requirement: must have InfiniBand or RDMA.
		if isMPI && !hasAnyFeature(c, "infiniband", "rdma") {
			continue
		}

		// Large training hard requirement: must have NVLink.
		if isLargeTraining && !hasFeature(c, "nvlink") {
			continue
		}

		eligible = append(eligible, scored{cluster: c})
	}

	if len(eligible) == 0 {
		return &RoutingDecision{
			Reason:          noEligibleReason(totalGPUs, gpuType, isMPI, isLargeTraining),
			Recommendations: []string{"Add clusters with sufficient GPU capacity and required interconnect features"},
		}
	}

	// --- Phase 2: Score each eligible cluster ---
	// Determine price range for normalization.
	var minPrice, maxPrice float64
	minPrice = math.MaxFloat64
	for i := range eligible {
		p := effectivePrice(eligible[i].cluster, isSpotEligible, totalGPUs)
		if p < minPrice {
			minPrice = p
		}
		if p > maxPrice {
			maxPrice = p
		}
	}

	// Determine max available GPUs for normalization.
	var maxAvail int
	for i := range eligible {
		a := clusterGPUCapacity(eligible[i].cluster, gpuType)
		if a > maxAvail {
			maxAvail = a
		}
	}

	for i := range eligible {
		c := eligible[i].cluster

		// Cost score: lower price = higher score [0-100].
		price := effectivePrice(c, isSpotEligible, totalGPUs)
		var costScore float64
		if maxPrice > minPrice {
			costScore = 100.0 * (1.0 - (price-minPrice)/(maxPrice-minPrice))
		} else {
			costScore = 100.0
		}

		// Availability score: more GPUs available = higher score [0-100].
		avail := clusterGPUCapacity(c, gpuType)
		var availScore float64
		if maxAvail > 0 {
			availScore = 100.0 * float64(avail) / float64(maxAvail)
		}

		// Network score: bonus for NVLink/InfiniBand [0-100].
		networkScore := networkFeatureScore(c, isMPI, isLargeTraining, nodes)

		// Latency score [0-100].
		latencyScore := latencyScoreValue(c.Latency, isInference)

		// Weighted total — inference shifts weight from cost toward latency.
		wCost, wAvail, wNet, wLat := weightCost, weightAvailability, weightNetwork, weightLatency
		if isInference {
			// Rebalance: latency 40%, cost 20%, availability 25%, network 15%.
			wCost = 0.20
			wNet = 0.15
			wLat = 0.40
		}
		total := costScore*wCost +
			availScore*wAvail +
			networkScore*wNet +
			latencyScore*wLat

		// Penalty: cross-region for MPI.
		if isMPI && c.Latency == "cross-region" {
			total *= 0.5
		}

		eligible[i].score = total
	}

	// Sort by score descending.
	sort.Slice(eligible, func(i, j int) bool {
		return eligible[i].score > eligible[j].score
	})

	best := eligible[0]
	bestPrice := effectivePrice(best.cluster, isSpotEligible, totalGPUs)

	// --- Phase 3: Build alternatives (top 3 excluding winner) ---
	var alts []ClusterAlternative
	for i := 1; i < len(eligible) && len(alts) < 3; i++ {
		c := eligible[i].cluster
		p := effectivePrice(c, isSpotEligible, totalGPUs)
		reason := fmt.Sprintf("score %.0f/100", eligible[i].score)
		if p < bestPrice {
			reason += fmt.Sprintf(", %.0f%% cheaper", (bestPrice-p)/bestPrice*100)
		}
		alts = append(alts, ClusterAlternative{
			Cluster: c.Name,
			Cost:    roundTo(p, 2),
			Reason:  reason,
		})
	}

	// --- Phase 4: Recommendations ---
	recs := buildRoutingRecommendations(eligible, best.cluster, bestPrice, isSpotEligible, totalGPUs)

	return &RoutingDecision{
		RecommendedCluster: best.cluster.Name,
		Reason:             buildSelectionReason(best.cluster, best.score, isMPI, isInference, isLargeTraining),
		Alternatives:       alts,
		EstimatedCost:      roundTo(bestPrice, 2),
		EstimatedWaitTime:  estimateWaitTime(best.cluster, totalGPUs, gpuType),
		Recommendations:    recs,
	}
}

// clusterGPUCapacity returns how many GPUs of the requested type (or total if
// gpuType is empty) are available on the cluster.
func clusterGPUCapacity(c ClusterInfo, gpuType string) int {
	if len(c.AvailableGPUs) == 0 {
		return 0
	}
	if gpuType == "" {
		// Sum all GPU types.
		total := 0
		for _, n := range c.AvailableGPUs {
			total += n
		}
		return total
	}
	return c.AvailableGPUs[gpuType]
}

// effectivePrice returns the hourly cost for the requested GPU count, using
// spot pricing when eligible and available.
func effectivePrice(c ClusterInfo, spotEligible bool, totalGPUs int) float64 {
	gpus := totalGPUs
	if gpus < 1 {
		gpus = 1
	}
	if spotEligible && c.SpotAvailable && c.SpotPrice > 0 {
		return c.SpotPrice * float64(gpus)
	}
	return c.GPUPricePerHr * float64(gpus)
}

// hasFeature checks whether a cluster advertises a specific feature.
func hasFeature(c ClusterInfo, feature string) bool {
	for _, f := range c.Features {
		if strings.EqualFold(f, feature) {
			return true
		}
	}
	return false
}

// hasAnyFeature checks whether a cluster advertises any of the given features.
func hasAnyFeature(c ClusterInfo, features ...string) bool {
	for _, feat := range features {
		if hasFeature(c, feat) {
			return true
		}
	}
	return false
}

// networkFeatureScore returns a score from 0-100 based on interconnect features.
func networkFeatureScore(c ClusterInfo, isMPI, isLargeTraining bool, nodes int) float64 {
	score := 0.0
	if hasFeature(c, "nvlink") {
		score += 40
	}
	if hasFeature(c, "infiniband") {
		score += 30
	}
	if hasFeature(c, "rdma") {
		score += 20
	}
	if hasFeature(c, "efa") {
		score += 10
	}

	// Multi-node workloads benefit more from interconnect.
	if nodes > 1 && (isMPI || isLargeTraining) {
		score = math.Min(score*1.5, 100)
	}

	return math.Min(score, 100)
}

// latencyScoreValue maps latency labels to scores. Inference workloads get a
// steeper penalty for higher latency.
func latencyScoreValue(latency string, isInference bool) float64 {
	base := map[string]float64{
		"local":        100,
		"regional":     60,
		"cross-region": 20,
	}

	score, ok := base[latency]
	if !ok {
		score = 50 // unknown latency
	}

	// Inference amplifies latency importance: cross-region is near-zero.
	if isInference && latency == "cross-region" {
		score = 5
	}
	return score
}

// noEligibleReason builds a human-readable explanation for why no cluster matched.
func noEligibleReason(totalGPUs int, gpuType string, isMPI, isLargeTraining bool) string {
	parts := []string{"no eligible cluster found"}
	if totalGPUs > 0 {
		if gpuType != "" {
			parts = append(parts, fmt.Sprintf("need %d %s GPUs", totalGPUs, gpuType))
		} else {
			parts = append(parts, fmt.Sprintf("need %d GPUs", totalGPUs))
		}
	}
	if isMPI {
		parts = append(parts, "MPI requires InfiniBand/RDMA")
	}
	if isLargeTraining {
		parts = append(parts, "large training requires NVLink")
	}
	return strings.Join(parts, "; ")
}

// buildSelectionReason explains why the winning cluster was chosen.
func buildSelectionReason(c ClusterInfo, score float64, isMPI, isInference, isLargeTraining bool) string {
	reasons := []string{fmt.Sprintf("best overall score %.0f/100", score)}
	if isMPI && hasAnyFeature(c, "infiniband", "rdma") {
		reasons = append(reasons, "has required InfiniBand/RDMA for MPI")
	}
	if isLargeTraining && hasFeature(c, "nvlink") {
		reasons = append(reasons, "has NVLink for large-scale training")
	}
	if isInference && c.Latency == "local" {
		reasons = append(reasons, "lowest latency for inference")
	}
	return strings.Join(reasons, "; ")
}

// estimateWaitTime produces a rough wait time estimate based on GPU utilisation.
func estimateWaitTime(c ClusterInfo, totalGPUs int, gpuType string) string {
	avail := clusterGPUCapacity(c, gpuType)
	if avail == 0 || totalGPUs == 0 {
		return "unknown"
	}
	ratio := float64(totalGPUs) / float64(avail)
	switch {
	case ratio <= 0.25:
		return "<1min"
	case ratio <= 0.5:
		return "~5min"
	case ratio <= 0.75:
		return "~15min"
	default:
		return "~30min"
	}
}

// buildRoutingRecommendations generates actionable suggestions.
func buildRoutingRecommendations(eligible []scored, best ClusterInfo, bestPrice float64, spotEligible bool, totalGPUs int) []string {
	var recs []string

	// Spot recommendation.
	for _, e := range eligible {
		c := e.cluster
		if c.SpotAvailable && c.SpotPrice > 0 && spotEligible {
			savings := (c.GPUPricePerHr - c.SpotPrice) * float64(totalGPUs)
			if savings > 0 {
				recs = append(recs, fmt.Sprintf(
					"Use spot on %s to save $%.2f/hr",
					c.Name, roundTo(savings, 2),
				))
				break
			}
		}
	}

	// Split recommendation: if two clusters together have capacity and the
	// second is cheaper, suggest splitting.
	if len(eligible) >= 2 {
		a := eligible[0].cluster
		b := eligible[1].cluster
		if a.Name != b.Name {
			priceA := a.GPUPricePerHr
			priceB := b.GPUPricePerHr
			if priceB < priceA {
				savingsPct := (priceA - priceB) / priceA * 100
				if savingsPct >= 10 {
					recs = append(recs, fmt.Sprintf(
						"Split across %s and %s for %.0f%% cost savings",
						a.Name, b.Name, roundTo(savingsPct, 0),
					))
				}
			}
		}
	}

	// Waiting recommendation.
	if len(eligible) >= 2 {
		bestWait := estimateWaitTime(best, totalGPUs, "")
		for _, e := range eligible[1:] {
			altWait := estimateWaitTime(e.cluster, totalGPUs, "")
			if bestWait != "<1min" && altWait == "<1min" {
				recs = append(recs, fmt.Sprintf(
					"Estimated %s queue wait on %s; %s available immediately",
					bestWait, best.Name, e.cluster.Name,
				))
				break
			}
		}
	}

	return recs
}

// scored is a helper type used internally during routing evaluation.
type scored struct {
	cluster ClusterInfo
	score   float64
}
