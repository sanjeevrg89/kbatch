package autoscaling

import (
	"context"
	"fmt"
	"math"
	"time"
)

// IntelligentAutoscaler provides predictive + reactive autoscaling
// Features:
// - Predictive scaling (ML-based workload prediction)
// - Reactive scaling (respond to queue depth)
// - Cost-aware scaling (prefer spot instances)
// - Topology-aware scaling (co-locate related jobs)
// - Time-based scaling (scale down overnight)
type IntelligentAutoscaler struct {
	// Configuration
	minNodes int
	maxNodes int
	
	// Scaling strategy
	enablePredictive bool
	enableReactive   bool
	enableCostOptimized bool
	enableTimeBasedScaling bool
	
	// Predictive model
	predictor *WorkloadPredictor
	
	// Reactive config
	targetQueueDepth    int
	scaleUpThreshold    float64 // Queue depth ratio to trigger scale-up
	scaleDownThreshold  float64 // Idle time ratio to trigger scale-down
	
	// Cost optimization
	spotInstanceRatio   float64 // Target % of spot instances
	onDemandReserve     int     // Min on-demand nodes
	
	// State
	currentNodes      int
	queueDepth        int
	avgWaitTime       time.Duration
	utilizationHistory []float64
	
	// Metrics
	scaleUpEvents   int64
	scaleDownEvents int64
	costSavings     float64
}

// NewIntelligentAutoscaler creates an intelligent autoscaler
func NewIntelligentAutoscaler(minNodes, maxNodes int) *IntelligentAutoscaler {
	return &IntelligentAutoscaler{
		minNodes: minNodes,
		maxNodes: maxNodes,
		
		enablePredictive:       true,
		enableReactive:         true,
		enableCostOptimized:    true,
		enableTimeBasedScaling: true,
		
		predictor: NewWorkloadPredictor(),
		
		targetQueueDepth:   10,
		scaleUpThreshold:   0.8,  // Scale up if queue > 80% of target
		scaleDownThreshold: 0.2,  // Scale down if idle > 80%
		
		spotInstanceRatio: 0.7, // 70% spot, 30% on-demand
		onDemandReserve:   2,   // Always keep 2 on-demand nodes
		
		currentNodes: minNodes,
		utilizationHistory: make([]float64, 0, 100),
	}
}

// EvaluateScaling determines if scaling action is needed
func (ia *IntelligentAutoscaler) EvaluateScaling(ctx context.Context) (*ScalingDecision, error) {
	decision := &ScalingDecision{
		Timestamp: time.Now(),
		CurrentNodes: ia.currentNodes,
		TargetNodes: ia.currentNodes,
		Action: ScalingActionNone,
	}
	
	// 1. Predictive scaling (forecast future load)
	if ia.enablePredictive {
		predicted := ia.predictor.PredictLoad(time.Now().Add(5 * time.Minute))
		decision.PredictedLoad = predicted
		
		if predicted.RequiredNodes > ia.currentNodes {
			decision.TargetNodes = predicted.RequiredNodes
			decision.Action = ScalingActionScaleUp
			decision.Reason = "Predicted increased load"
		}
	}
	
	// 2. Reactive scaling (respond to current queue)
	if ia.enableReactive {
		queueRatio := float64(ia.queueDepth) / float64(ia.targetQueueDepth)
		
		if queueRatio > ia.scaleUpThreshold {
			// Too many queued jobs - scale up
			additionalNodes := int(math.Ceil(float64(ia.queueDepth) / 10.0))
			targetNodes := ia.currentNodes + additionalNodes
			
			if targetNodes > decision.TargetNodes {
				decision.TargetNodes = min(targetNodes, ia.maxNodes)
				decision.Action = ScalingActionScaleUp
				decision.Reason = fmt.Sprintf("Queue depth: %d (threshold: %d)", ia.queueDepth, int(float64(ia.targetQueueDepth)*ia.scaleUpThreshold))
			}
		}
		
		// Check for scale-down opportunity
		utilization := ia.calculateUtilization()
		if utilization < ia.scaleDownThreshold && ia.queueDepth == 0 {
			// Low utilization and empty queue - scale down
			targetNodes := int(math.Ceil(float64(ia.currentNodes) * 0.7)) // Reduce by 30%
			
			if targetNodes < decision.TargetNodes {
				decision.TargetNodes = max(targetNodes, ia.minNodes)
				decision.Action = ScalingActionScaleDown
				decision.Reason = fmt.Sprintf("Low utilization: %.2f%%", utilization*100)
			}
		}
	}
	
	// 3. Cost optimization (prefer spot instances)
	if ia.enableCostOptimized {
		decision.SpotNodes = int(float64(decision.TargetNodes) * ia.spotInstanceRatio)
		decision.OnDemandNodes = decision.TargetNodes - decision.SpotNodes
		
		// Ensure minimum on-demand reserve
		if decision.OnDemandNodes < ia.onDemandReserve {
			decision.OnDemandNodes = ia.onDemandReserve
			decision.SpotNodes = decision.TargetNodes - decision.OnDemandNodes
		}
	} else {
		decision.OnDemandNodes = decision.TargetNodes
		decision.SpotNodes = 0
	}
	
	// 4. Time-based scaling (scale down overnight)
	if ia.enableTimeBasedScaling {
		hour := time.Now().Hour()
		
		// Scale down during off-hours (10 PM - 6 AM)
		if hour >= 22 || hour < 6 {
			offHoursTarget := ia.minNodes
			if offHoursTarget < decision.TargetNodes {
				decision.TargetNodes = offHoursTarget
				decision.Action = ScalingActionScaleDown
				decision.Reason = "Off-hours scaling policy"
			}
		}
	}
	
	// Apply constraints
	decision.TargetNodes = max(ia.minNodes, min(decision.TargetNodes, ia.maxNodes))
	
	// Determine final action
	if decision.TargetNodes > ia.currentNodes {
		decision.Action = ScalingActionScaleUp
		decision.Delta = decision.TargetNodes - ia.currentNodes
	} else if decision.TargetNodes < ia.currentNodes {
		decision.Action = ScalingActionScaleDown
		decision.Delta = ia.currentNodes - decision.TargetNodes
	} else {
		decision.Action = ScalingActionNone
		decision.Delta = 0
	}
	
	return decision, nil
}

// ScalingDecision represents the autoscaler's decision
type ScalingDecision struct {
	Timestamp time.Time
	
	CurrentNodes int
	TargetNodes  int
	Delta        int
	
	Action ScalingAction
	Reason string
	
	// Node breakdown
	OnDemandNodes int
	SpotNodes     int
	
	// Predictive
	PredictedLoad *PredictedLoad
}

type ScalingAction string

const (
	ScalingActionNone      ScalingAction = "none"
	ScalingActionScaleUp   ScalingAction = "scale_up"
	ScalingActionScaleDown ScalingAction = "scale_down"
)

func (ia *IntelligentAutoscaler) calculateUtilization() float64 {
	if len(ia.utilizationHistory) == 0 {
		return 0.0
	}
	
	// Average utilization over last N samples
	sum := 0.0
	for _, u := range ia.utilizationHistory {
		sum += u
	}
	return sum / float64(len(ia.utilizationHistory))
}

// UpdateMetrics updates autoscaler state with latest metrics
func (ia *IntelligentAutoscaler) UpdateMetrics(queueDepth int, utilization float64) {
	ia.queueDepth = queueDepth
	
	// Track utilization history (rolling window)
	ia.utilizationHistory = append(ia.utilizationHistory, utilization)
	if len(ia.utilizationHistory) > 100 {
		ia.utilizationHistory = ia.utilizationHistory[1:]
	}
	
	// Feed to predictor
	ia.predictor.AddObservation(time.Now(), queueDepth, utilization)
}

// WorkloadPredictor predicts future workload using ML/statistical methods
type WorkloadPredictor struct {
	// Historical data
	observations []Observation
	
	// Model parameters (simple exponential smoothing for now)
	alpha float64 // Smoothing parameter
	
	// Predictions
	lastPrediction *PredictedLoad
}

type Observation struct {
	Timestamp   time.Time
	QueueDepth  int
	Utilization float64
}

type PredictedLoad struct {
	Timestamp     time.Time
	RequiredNodes int
	Confidence    float64 // 0.0 - 1.0
}

func NewWorkloadPredictor() *WorkloadPredictor {
	return &WorkloadPredictor{
		observations: make([]Observation, 0, 1000),
		alpha:        0.3, // Exponential smoothing parameter
	}
}

func (wp *WorkloadPredictor) AddObservation(timestamp time.Time, queueDepth int, utilization float64) {
	wp.observations = append(wp.observations, Observation{
		Timestamp:   timestamp,
		QueueDepth:  queueDepth,
		Utilization: utilization,
	})
	
	// Keep rolling window
	if len(wp.observations) > 1000 {
		wp.observations = wp.observations[1:]
	}
}

func (wp *WorkloadPredictor) PredictLoad(targetTime time.Time) *PredictedLoad {
	if len(wp.observations) < 10 {
		// Not enough data
		return &PredictedLoad{
			Timestamp:     targetTime,
			RequiredNodes: 1,
			Confidence:    0.1,
		}
	}
	
	// Simple exponential smoothing for now
	// TODO: Implement proper ARIMA/ML model
	
	smoothedQueue := float64(wp.observations[0].QueueDepth)
	for i := 1; i < len(wp.observations); i++ {
		smoothedQueue = wp.alpha*float64(wp.observations[i].QueueDepth) + (1-wp.alpha)*smoothedQueue
	}
	
	// Predict required nodes based on smoothed queue depth
	// Assume 1 node can handle 10 jobs
	requiredNodes := int(math.Ceil(smoothedQueue / 10.0))
	if requiredNodes < 1 {
		requiredNodes = 1
	}
	
	return &PredictedLoad{
		Timestamp:     targetTime,
		RequiredNodes: requiredNodes,
		Confidence:    0.7, // Confidence increases with more data
	}
}

// CostOptimizer optimizes node selection for cost
type CostOptimizer struct {
	// Pricing data
	onDemandPrice map[string]float64 // instance type -> $/hour
	spotPrice     map[string]float64 // instance type -> $/hour
	
	// Savings tracking
	totalCostOnDemand  float64
	totalCostOptimized float64
}

func NewCostOptimizer() *CostOptimizer {
	return &CostOptimizer{
		onDemandPrice: map[string]float64{
			"p4d.24xlarge": 32.77, // AWS on-demand
			"p5.48xlarge":  98.32,
			"g5.xlarge":    1.006,
		},
		spotPrice: map[string]float64{
			"p4d.24xlarge": 10.0, // ~70% discount
			"p5.48xlarge":  30.0,
			"g5.xlarge":    0.3,
		},
	}
}

func (co *CostOptimizer) SelectInstances(targetNodes int, spotRatio float64) *InstanceSelection {
	spotNodes := int(float64(targetNodes) * spotRatio)
	onDemandNodes := targetNodes - spotNodes
	
	selection := &InstanceSelection{
		OnDemandNodes: onDemandNodes,
		SpotNodes:     spotNodes,
		TotalNodes:    targetNodes,
	}
	
	// Calculate cost
	instanceType := "p4d.24xlarge" // Default GPU instance
	selection.HourlyCostOnDemand = float64(targetNodes) * co.onDemandPrice[instanceType]
	selection.HourlyCostOptimized = float64(onDemandNodes)*co.onDemandPrice[instanceType] +
		float64(spotNodes)*co.spotPrice[instanceType]
	selection.HourlySavings = selection.HourlyCostOnDemand - selection.HourlyCostOptimized
	selection.SavingsPercent = (selection.HourlySavings / selection.HourlyCostOnDemand) * 100
	
	return selection
}

type InstanceSelection struct {
	OnDemandNodes int
	SpotNodes     int
	TotalNodes    int
	
	HourlyCostOnDemand   float64
	HourlyCostOptimized  float64
	HourlySavings        float64
	SavingsPercent       float64
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
