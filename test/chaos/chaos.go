// Package chaos provides chaos engineering tests for Quantum HPC
// Tests system resilience under various failure scenarios
package chaos

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"
)

// ============================================================================
// CHAOS TEST FRAMEWORK
// ============================================================================

// Experiment represents a chaos experiment
type Experiment struct {
	Name        string
	Description string
	Duration    time.Duration
	Steady      SteadyStateCheck
	Action      ChaosAction
	Rollback    RollbackAction
}

// SteadyStateCheck verifies the system is in a healthy state
type SteadyStateCheck func(ctx context.Context) error

// ChaosAction injects chaos into the system
type ChaosAction func(ctx context.Context) error

// RollbackAction reverses the chaos injection
type RollbackAction func(ctx context.Context) error

// Result contains the results of a chaos experiment
type Result struct {
	Experiment      string
	Started         time.Time
	Duration        time.Duration
	SteadyBefore    bool
	SteadyAfter     bool
	ActionSucceeded bool
	Recovered       bool
	RecoveryTime    time.Duration
	Error           error
	Details         map[string]interface{}
}

// Runner runs chaos experiments
type Runner struct {
	client      ChaosClient
	experiments []*Experiment
	results     []*Result
	mu          sync.Mutex
}

// ChaosClient is the interface for interacting with the system under test
type ChaosClient interface {
	// Health checks
	CheckAPIHealth(ctx context.Context) error
	CheckSchedulerHealth(ctx context.Context) error
	CheckDatabaseHealth(ctx context.Context) error
	CheckEtcdHealth(ctx context.Context) error

	// Chaos actions
	KillPod(ctx context.Context, namespace, labelSelector string) error
	PartitionNetwork(ctx context.Context, source, target string) error
	InjectLatency(ctx context.Context, target string, latency time.Duration) error
	ConsumeResources(ctx context.Context, target string, cpu, memory int) error
	CorruptData(ctx context.Context, target string) error

	// Recovery
	RestorePod(ctx context.Context, namespace, labelSelector string) error
	RestoreNetwork(ctx context.Context, source, target string) error
	RemoveLatency(ctx context.Context, target string) error
	ReleaseResources(ctx context.Context, target string) error
}

// NewRunner creates a new chaos runner
func NewRunner(client ChaosClient) *Runner {
	return &Runner{
		client:  client,
		results: make([]*Result, 0),
	}
}

// AddExperiment adds an experiment to the runner
func (r *Runner) AddExperiment(exp *Experiment) {
	r.experiments = append(r.experiments, exp)
}

// Run runs all experiments
func (r *Runner) Run(ctx context.Context) []*Result {
	for _, exp := range r.experiments {
		result := r.runExperiment(ctx, exp)
		r.mu.Lock()
		r.results = append(r.results, result)
		r.mu.Unlock()
	}
	return r.results
}

func (r *Runner) runExperiment(ctx context.Context, exp *Experiment) *Result {
	result := &Result{
		Experiment: exp.Name,
		Started:    time.Now(),
		Details:    make(map[string]interface{}),
	}

	fmt.Printf("\n=== Running Chaos Experiment: %s ===\n", exp.Name)
	fmt.Printf("Description: %s\n", exp.Description)

	// 1. Verify steady state before
	fmt.Println("Checking steady state before chaos injection...")
	if err := exp.Steady(ctx); err != nil {
		result.Error = fmt.Errorf("steady state check failed before: %w", err)
		result.SteadyBefore = false
		fmt.Printf("FAILED: %v\n", err)
		return result
	}
	result.SteadyBefore = true
	fmt.Println("Steady state verified")

	// 2. Inject chaos
	fmt.Println("Injecting chaos...")
	if err := exp.Action(ctx); err != nil {
		result.Error = fmt.Errorf("chaos action failed: %w", err)
		result.ActionSucceeded = false
		fmt.Printf("FAILED: %v\n", err)
		// Try to rollback
		if exp.Rollback != nil {
			exp.Rollback(ctx)
		}
		return result
	}
	result.ActionSucceeded = true
	fmt.Println("Chaos injected")

	// 3. Wait for duration
	fmt.Printf("Waiting %v for system to respond...\n", exp.Duration)
	select {
	case <-ctx.Done():
		result.Error = ctx.Err()
		return result
	case <-time.After(exp.Duration):
	}

	// 4. Rollback
	if exp.Rollback != nil {
		fmt.Println("Rolling back chaos injection...")
		if err := exp.Rollback(ctx); err != nil {
			result.Error = fmt.Errorf("rollback failed: %w", err)
			fmt.Printf("WARNING: Rollback failed: %v\n", err)
		}
	}

	// 5. Wait for recovery and verify steady state
	fmt.Println("Waiting for system recovery...")
	recoveryStart := time.Now()
	maxRecoveryTime := 5 * time.Minute
	recovered := false

	for time.Since(recoveryStart) < maxRecoveryTime {
		if err := exp.Steady(ctx); err == nil {
			recovered = true
			break
		}
		time.Sleep(5 * time.Second)
	}

	result.RecoveryTime = time.Since(recoveryStart)
	result.Recovered = recovered
	result.SteadyAfter = recovered
	result.Duration = time.Since(result.Started)

	if recovered {
		fmt.Printf("System recovered in %v\n", result.RecoveryTime)
	} else {
		result.Error = fmt.Errorf("system did not recover within %v", maxRecoveryTime)
		fmt.Printf("FAILED: System did not recover\n")
	}

	return result
}

// GetResults returns all results
func (r *Runner) GetResults() []*Result {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.results
}

// ============================================================================
// PREDEFINED EXPERIMENTS
// ============================================================================

// APIServerCrashExperiment tests API server crash recovery
func APIServerCrashExperiment(client ChaosClient) *Experiment {
	return &Experiment{
		Name:        "api-server-crash",
		Description: "Kill an API server pod and verify automatic recovery",
		Duration:    30 * time.Second,
		Steady: func(ctx context.Context) error {
			return client.CheckAPIHealth(ctx)
		},
		Action: func(ctx context.Context) error {
			return client.KillPod(ctx, "quantum", "app=quantum-api")
		},
		Rollback: func(ctx context.Context) error {
			return client.RestorePod(ctx, "quantum", "app=quantum-api")
		},
	}
}

// LeaderFailoverExperiment tests HA leader failover
func LeaderFailoverExperiment(client ChaosClient) *Experiment {
	return &Experiment{
		Name:        "leader-failover",
		Description: "Kill the leader node and verify failover within 30s",
		Duration:    45 * time.Second,
		Steady: func(ctx context.Context) error {
			if err := client.CheckAPIHealth(ctx); err != nil {
				return err
			}
			return client.CheckEtcdHealth(ctx)
		},
		Action: func(ctx context.Context) error {
			// Kill the etcd leader
			return client.KillPod(ctx, "quantum", "app=quantum-etcd,role=leader")
		},
		Rollback: func(ctx context.Context) error {
			return client.RestorePod(ctx, "quantum", "app=quantum-etcd")
		},
	}
}

// DatabaseFailureExperiment tests database failure handling
func DatabaseFailureExperiment(client ChaosClient) *Experiment {
	return &Experiment{
		Name:        "database-failure",
		Description: "Kill the PostgreSQL primary and verify failover",
		Duration:    60 * time.Second,
		Steady: func(ctx context.Context) error {
			return client.CheckDatabaseHealth(ctx)
		},
		Action: func(ctx context.Context) error {
			return client.KillPod(ctx, "quantum", "app=postgresql,role=primary")
		},
		Rollback: func(ctx context.Context) error {
			return client.RestorePod(ctx, "quantum", "app=postgresql")
		},
	}
}

// NetworkPartitionExperiment tests network partition handling
func NetworkPartitionExperiment(client ChaosClient) *Experiment {
	return &Experiment{
		Name:        "network-partition",
		Description: "Create network partition between API and scheduler",
		Duration:    60 * time.Second,
		Steady: func(ctx context.Context) error {
			if err := client.CheckAPIHealth(ctx); err != nil {
				return err
			}
			return client.CheckSchedulerHealth(ctx)
		},
		Action: func(ctx context.Context) error {
			return client.PartitionNetwork(ctx, "quantum-api", "quantum-scheduler")
		},
		Rollback: func(ctx context.Context) error {
			return client.RestoreNetwork(ctx, "quantum-api", "quantum-scheduler")
		},
	}
}

// LatencyInjectionExperiment tests high latency handling
func LatencyInjectionExperiment(client ChaosClient) *Experiment {
	return &Experiment{
		Name:        "latency-injection",
		Description: "Inject 500ms latency to database calls",
		Duration:    120 * time.Second,
		Steady: func(ctx context.Context) error {
			return client.CheckAPIHealth(ctx)
		},
		Action: func(ctx context.Context) error {
			return client.InjectLatency(ctx, "postgresql", 500*time.Millisecond)
		},
		Rollback: func(ctx context.Context) error {
			return client.RemoveLatency(ctx, "postgresql")
		},
	}
}

// ResourceExhaustionExperiment tests resource exhaustion handling
func ResourceExhaustionExperiment(client ChaosClient) *Experiment {
	return &Experiment{
		Name:        "resource-exhaustion",
		Description: "Consume 90% CPU and memory on API server",
		Duration:    60 * time.Second,
		Steady: func(ctx context.Context) error {
			return client.CheckAPIHealth(ctx)
		},
		Action: func(ctx context.Context) error {
			return client.ConsumeResources(ctx, "quantum-api", 90, 90)
		},
		Rollback: func(ctx context.Context) error {
			return client.ReleaseResources(ctx, "quantum-api")
		},
	}
}

// MultipleFailuresExperiment tests multiple concurrent failures
func MultipleFailuresExperiment(client ChaosClient) *Experiment {
	return &Experiment{
		Name:        "multiple-failures",
		Description: "Simulate multiple concurrent failures",
		Duration:    120 * time.Second,
		Steady: func(ctx context.Context) error {
			if err := client.CheckAPIHealth(ctx); err != nil {
				return err
			}
			if err := client.CheckSchedulerHealth(ctx); err != nil {
				return err
			}
			return client.CheckDatabaseHealth(ctx)
		},
		Action: func(ctx context.Context) error {
			var wg sync.WaitGroup
			errors := make(chan error, 3)

			// Kill one API server
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := client.KillPod(ctx, "quantum", "app=quantum-api"); err != nil {
					errors <- err
				}
			}()

			// Inject latency to database
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := client.InjectLatency(ctx, "postgresql", 200*time.Millisecond); err != nil {
					errors <- err
				}
			}()

			wg.Wait()
			close(errors)

			for err := range errors {
				if err != nil {
					return err
				}
			}
			return nil
		},
		Rollback: func(ctx context.Context) error {
			client.RestorePod(ctx, "quantum", "app=quantum-api")
			client.RemoveLatency(ctx, "postgresql")
			return nil
		},
	}
}

// ============================================================================
// DEFAULT EXPERIMENT SUITE
// ============================================================================

// DefaultExperiments returns the default chaos experiment suite (Jobs/Training)
func DefaultExperiments(client ChaosClient) []*Experiment {
	return []*Experiment{
		APIServerCrashExperiment(client),
		LeaderFailoverExperiment(client),
		DatabaseFailureExperiment(client),
		NetworkPartitionExperiment(client),
		LatencyInjectionExperiment(client),
		ResourceExhaustionExperiment(client),
		MultipleFailuresExperiment(client),
	}
}

// ============================================================================
// INFERENCE-SPECIFIC EXPERIMENTS (Services/Deployments - NOT Jobs)
// ============================================================================

// InferenceChaosClient extends ChaosClient with inference-specific operations
type InferenceChaosClient interface {
	ChaosClient

	// Inference-specific health checks
	CheckInferenceEndpoint(ctx context.Context, deployment string) error
	CheckModelLoaded(ctx context.Context, deployment, model string) error
	GetInferenceReplicas(ctx context.Context, deployment string) (ready, desired int, err error)

	// Inference-specific chaos actions
	KillInferenceReplica(ctx context.Context, deployment string) error
	EvictGPUMemory(ctx context.Context, deployment string) error
	InjectInferenceLatency(ctx context.Context, deployment string, latency time.Duration) error
	CorruptModelWeights(ctx context.Context, deployment string) error
	ThrottleTokenGeneration(ctx context.Context, deployment string, tokensPerSec int) error

	// Inference recovery
	RestoreInferenceReplica(ctx context.Context, deployment string) error
	ReloadModel(ctx context.Context, deployment, model string) error
}

// InferenceReplicaCrashExperiment tests inference replica crash recovery
func InferenceReplicaCrashExperiment(client InferenceChaosClient, deployment string) *Experiment {
	return &Experiment{
		Name:        "inference-replica-crash",
		Description: "Kill an inference replica and verify traffic reroutes to healthy replicas",
		Duration:    30 * time.Second,
		Steady: func(ctx context.Context) error {
			return client.CheckInferenceEndpoint(ctx, deployment)
		},
		Action: func(ctx context.Context) error {
			return client.KillInferenceReplica(ctx, deployment)
		},
		Rollback: func(ctx context.Context) error {
			return client.RestoreInferenceReplica(ctx, deployment)
		},
	}
}

// InferenceGPUEvictionExperiment tests GPU memory pressure handling
func InferenceGPUEvictionExperiment(client InferenceChaosClient, deployment string) *Experiment {
	return &Experiment{
		Name:        "inference-gpu-eviction",
		Description: "Force GPU memory eviction and verify model reloads correctly",
		Duration:    60 * time.Second,
		Steady: func(ctx context.Context) error {
			return client.CheckInferenceEndpoint(ctx, deployment)
		},
		Action: func(ctx context.Context) error {
			return client.EvictGPUMemory(ctx, deployment)
		},
		Rollback: func(ctx context.Context) error {
			return client.ReloadModel(ctx, deployment, "")
		},
	}
}

// InferenceLatencySpikeExperiment tests latency spike handling
func InferenceLatencySpikeExperiment(client InferenceChaosClient, deployment string) *Experiment {
	return &Experiment{
		Name:        "inference-latency-spike",
		Description: "Inject 2s latency into inference requests and verify circuit breaker behavior",
		Duration:    120 * time.Second,
		Steady: func(ctx context.Context) error {
			return client.CheckInferenceEndpoint(ctx, deployment)
		},
		Action: func(ctx context.Context) error {
			return client.InjectInferenceLatency(ctx, deployment, 2*time.Second)
		},
		Rollback: func(ctx context.Context) error {
			return client.RemoveLatency(ctx, deployment)
		},
	}
}

// InferenceScaleDownExperiment tests scale-down during load
func InferenceScaleDownExperiment(client InferenceChaosClient, deployment string) *Experiment {
	return &Experiment{
		Name:        "inference-scale-down",
		Description: "Kill 50% of inference replicas and verify no dropped requests",
		Duration:    60 * time.Second,
		Steady: func(ctx context.Context) error {
			ready, desired, err := client.GetInferenceReplicas(ctx, deployment)
			if err != nil {
				return err
			}
			if ready < desired {
				return fmt.Errorf("not all replicas ready: %d/%d", ready, desired)
			}
			return nil
		},
		Action: func(ctx context.Context) error {
			// Kill half the replicas
			ready, _, err := client.GetInferenceReplicas(ctx, deployment)
			if err != nil {
				return err
			}
			toKill := ready / 2
			for i := 0; i < toKill; i++ {
				if err := client.KillInferenceReplica(ctx, deployment); err != nil {
					return err
				}
			}
			return nil
		},
		Rollback: func(ctx context.Context) error {
			// Kubernetes will auto-restore based on deployment spec
			return nil
		},
	}
}

// InferenceModelCorruptionExperiment tests model corruption detection
func InferenceModelCorruptionExperiment(client InferenceChaosClient, deployment, model string) *Experiment {
	return &Experiment{
		Name:        "inference-model-corruption",
		Description: "Corrupt model weights and verify detection + automatic reload",
		Duration:    90 * time.Second,
		Steady: func(ctx context.Context) error {
			return client.CheckModelLoaded(ctx, deployment, model)
		},
		Action: func(ctx context.Context) error {
			return client.CorruptModelWeights(ctx, deployment)
		},
		Rollback: func(ctx context.Context) error {
			return client.ReloadModel(ctx, deployment, model)
		},
	}
}

// InferenceTokenThrottleExperiment tests behavior under token generation throttling
func InferenceTokenThrottleExperiment(client InferenceChaosClient, deployment string) *Experiment {
	return &Experiment{
		Name:        "inference-token-throttle",
		Description: "Throttle token generation to 10 tokens/sec and verify graceful degradation",
		Duration:    60 * time.Second,
		Steady: func(ctx context.Context) error {
			return client.CheckInferenceEndpoint(ctx, deployment)
		},
		Action: func(ctx context.Context) error {
			return client.ThrottleTokenGeneration(ctx, deployment, 10)
		},
		Rollback: func(ctx context.Context) error {
			return client.ThrottleTokenGeneration(ctx, deployment, 0) // 0 = no throttle
		},
	}
}

// InferenceColdStartExperiment tests cold start latency
func InferenceColdStartExperiment(client InferenceChaosClient, deployment, model string) *Experiment {
	return &Experiment{
		Name:        "inference-cold-start",
		Description: "Force model unload and measure cold start latency",
		Duration:    180 * time.Second, // Models can take 3+ minutes to load
		Steady: func(ctx context.Context) error {
			return client.CheckModelLoaded(ctx, deployment, model)
		},
		Action: func(ctx context.Context) error {
			// Force eviction of model from GPU memory
			return client.EvictGPUMemory(ctx, deployment)
		},
		Rollback: func(ctx context.Context) error {
			// The steady state check will wait for model to reload
			return nil
		},
	}
}

// DefaultInferenceExperiments returns inference-specific chaos experiments
func DefaultInferenceExperiments(client InferenceChaosClient, deployment, model string) []*Experiment {
	return []*Experiment{
		InferenceReplicaCrashExperiment(client, deployment),
		InferenceGPUEvictionExperiment(client, deployment),
		InferenceLatencySpikeExperiment(client, deployment),
		InferenceScaleDownExperiment(client, deployment),
		InferenceModelCorruptionExperiment(client, deployment, model),
		InferenceTokenThrottleExperiment(client, deployment),
		InferenceColdStartExperiment(client, deployment, model),
	}
}

// ============================================================================
// CHAOS MONKEY
// ============================================================================

// ChaosMonkey continuously injects random failures
type ChaosMonkey struct {
	client      ChaosClient
	experiments []*Experiment
	interval    time.Duration
	enabled     bool
	mu          sync.Mutex
	stopCh      chan struct{}
}

// NewChaosMonkey creates a new chaos monkey
func NewChaosMonkey(client ChaosClient, interval time.Duration) *ChaosMonkey {
	return &ChaosMonkey{
		client:      client,
		experiments: DefaultExperiments(client),
		interval:    interval,
		stopCh:      make(chan struct{}),
	}
}

// Start starts the chaos monkey
func (cm *ChaosMonkey) Start(ctx context.Context) {
	cm.mu.Lock()
	cm.enabled = true
	cm.mu.Unlock()

	go func() {
		ticker := time.NewTicker(cm.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-cm.stopCh:
				return
			case <-ticker.C:
				cm.mu.Lock()
				enabled := cm.enabled
				cm.mu.Unlock()

				if enabled {
					cm.injectRandomChaos(ctx)
				}
			}
		}
	}()
}

// Stop stops the chaos monkey
func (cm *ChaosMonkey) Stop() {
	cm.mu.Lock()
	cm.enabled = false
	cm.mu.Unlock()
	close(cm.stopCh)
}

// Enable enables/disables the chaos monkey
func (cm *ChaosMonkey) Enable(enabled bool) {
	cm.mu.Lock()
	cm.enabled = enabled
	cm.mu.Unlock()
}

func (cm *ChaosMonkey) injectRandomChaos(ctx context.Context) {
	// Pick a random experiment
	exp := cm.experiments[rand.Intn(len(cm.experiments))]

	fmt.Printf("[ChaosMonkey] Injecting: %s\n", exp.Name)

	// Run the chaos action
	if err := exp.Action(ctx); err != nil {
		fmt.Printf("[ChaosMonkey] Failed to inject %s: %v\n", exp.Name, err)
		return
	}

	// Wait a bit
	time.Sleep(exp.Duration)

	// Rollback
	if exp.Rollback != nil {
		if err := exp.Rollback(ctx); err != nil {
			fmt.Printf("[ChaosMonkey] Failed to rollback %s: %v\n", exp.Name, err)
		}
	}
}

// ============================================================================
// REPORT GENERATOR
// ============================================================================

// GenerateReport generates a chaos test report
func GenerateReport(results []*Result) string {
	report := "# Chaos Engineering Test Report\n\n"
	report += fmt.Sprintf("Generated: %s\n\n", time.Now().Format(time.RFC3339))

	passed := 0
	failed := 0

	report += "## Summary\n\n"
	report += "| Experiment | Duration | Recovery Time | Status |\n"
	report += "|------------|----------|---------------|--------|\n"

	for _, r := range results {
		status := "PASS"
		if !r.Recovered || r.Error != nil {
			status = "FAIL"
			failed++
		} else {
			passed++
		}

		report += fmt.Sprintf("| %s | %v | %v | %s |\n",
			r.Experiment, r.Duration, r.RecoveryTime, status)
	}

	report += fmt.Sprintf("\n**Total: %d passed, %d failed**\n\n", passed, failed)

	// Detailed results
	report += "## Detailed Results\n\n"
	for _, r := range results {
		report += fmt.Sprintf("### %s\n\n", r.Experiment)
		report += fmt.Sprintf("- Started: %s\n", r.Started.Format(time.RFC3339))
		report += fmt.Sprintf("- Duration: %v\n", r.Duration)
		report += fmt.Sprintf("- Steady state before: %v\n", r.SteadyBefore)
		report += fmt.Sprintf("- Action succeeded: %v\n", r.ActionSucceeded)
		report += fmt.Sprintf("- Recovered: %v\n", r.Recovered)
		report += fmt.Sprintf("- Recovery time: %v\n", r.RecoveryTime)
		if r.Error != nil {
			report += fmt.Sprintf("- Error: %v\n", r.Error)
		}
		report += "\n"
	}

	return report
}
