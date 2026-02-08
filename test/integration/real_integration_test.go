// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

// Package test provides REAL integration tests that call actual
// QuantumHPC production components (not simulations).
//
// These tests are Mac-friendly (16GB RAM) and test at small scale.
package test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler/meta"
)

const (
	// Mac-friendly scale (16GB RAM)
	smallJobCount    = 10  // Instead of 1000
	smallBatchCount  = 2   // Instead of 20
	smallConcurrency = 3   // Instead of 100
)

// =============================================================================
// REAL Scheduler Integration Tests
// =============================================================================

// TestRealScheduler_ClassifyWorkload tests the ACTUAL UnifiedScheduler.ClassifyWorkload
func TestRealScheduler_ClassifyWorkload(t *testing.T) {
	t.Log("Testing REAL UnifiedScheduler.ClassifyWorkload()")

	ctx := context.Background()

	// Create REAL UnifiedScheduler (not a mock)
	scheduler, err := meta.NewUnifiedScheduler(nil)
	require.NoError(t, err, "Failed to create UnifiedScheduler")

	testCases := []struct {
		name             string
		workload         *meta.WorkloadCharacteristics
		expectedBackend  meta.SchedulerBackend
		description      string
	}{
		{
			name: "Large Training Job",
			workload: &meta.WorkloadCharacteristics{
				GPUCount: 128,
				Class:    meta.ClassLargeTraining,
			},
			expectedBackend: meta.BackendVolcano,
			description:     "128 GPU training should route to Volcano (Slurm not available)",
		},
		{
			name: "Medium Training Job",
			workload: &meta.WorkloadCharacteristics{
				GPUCount: 32,
				Class:    meta.ClassMediumTraining,
			},
			expectedBackend: meta.BackendVolcano,
			description:     "32 GPU training should route to Volcano",
		},
		{
			name: "Small Training Job",
			workload: &meta.WorkloadCharacteristics{
				GPUCount: 4,
				Class:    meta.ClassSmallTraining,
			},
			expectedBackend: meta.BackendKueue,
			description:     "4 GPU training should route to Kueue",
		},
		{
			name: "Realtime Inference",
			workload: &meta.WorkloadCharacteristics{
				GPUCount: 1,
				GPUType:  "nvidia-tesla-t4",
				Class:    meta.ClassRealtimeInference,
			},
			expectedBackend: meta.BackendNativeK8s,
			description:     "Inference should route to Native K8s for HPA",
		},
		{
			name: "Generic Batch Job",
			workload: &meta.WorkloadCharacteristics{
				GPUCount: 8,
				Class:    meta.ClassGenericBatch,
			},
			expectedBackend: meta.BackendKueue,
			description:     "Batch jobs should route to Kueue",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Call REAL ClassifyWorkload
			decision, err := scheduler.ClassifyWorkload(ctx, tc.workload)

			require.NoError(t, err, "ClassifyWorkload should not error")
			require.NotNil(t, decision, "Decision should not be nil")

			t.Logf("Workload: %s", tc.name)
			t.Logf("  → Backend: %s", decision.Backend)
			t.Logf("  → Reason: %s", decision.Reason)

			assert.Equal(t, tc.expectedBackend, decision.Backend,
				"Should route to expected backend")

			// Verify backend config is populated
			assert.NotNil(t, decision.BackendConfig,
				"Backend config should be populated")
		})
	}
}

// TestRealScheduler_ConcurrentClassification tests concurrent calls to REAL scheduler
func TestRealScheduler_ConcurrentClassification(t *testing.T) {
	t.Log("Testing REAL scheduler with concurrent workloads")

	ctx := context.Background()

	// Create REAL UnifiedScheduler
	scheduler, err := meta.NewUnifiedScheduler(nil)
	require.NoError(t, err)

	// Test concurrent classification (small scale for Mac)
	var wg sync.WaitGroup
	results := make(chan *meta.SchedulingDecision, smallJobCount)
	startTime := time.Now()

	for i := 0; i < smallJobCount; i++ {
		wg.Add(1)
		go func(jobNum int) {
			defer wg.Done()

			// Create different workload types
			var workload *meta.WorkloadCharacteristics
			switch jobNum % 4 {
			case 0:
				workload = &meta.WorkloadCharacteristics{
					GPUCount: 64 + jobNum,
					Class:    meta.ClassLargeTraining,
				}
			case 1:
				workload = &meta.WorkloadCharacteristics{
					GPUCount: 8 + jobNum,
					Class:    meta.ClassMediumTraining,
				}
			case 2:
				workload = &meta.WorkloadCharacteristics{
					GPUCount: 1,
					Class:    meta.ClassRealtimeInference,
				}
			case 3:
				workload = &meta.WorkloadCharacteristics{
					GPUCount: 4,
					Class:    meta.ClassGenericBatch,
				}
			}

			// Call REAL ClassifyWorkload
			decision, err := scheduler.ClassifyWorkload(ctx, workload)
			if err == nil {
				results <- decision
			}
		}(i)
	}

	wg.Wait()
	close(results)

	duration := time.Since(startTime)

	// Collect results
	backendCounts := make(map[meta.SchedulerBackend]int)
	for decision := range results {
		backendCounts[decision.Backend]++
	}

	t.Logf("=== Concurrent Classification Results ===")
	t.Logf("Duration: %v", duration)
	t.Logf("Throughput: %.2f decisions/sec", float64(smallJobCount)/duration.Seconds())
	for backend, count := range backendCounts {
		t.Logf("  %s: %d decisions", backend, count)
	}

	// Verify no deadlocks
	assert.Greater(t, len(backendCounts), 0, "Should have processed some jobs")
}

// =============================================================================
// REAL Scheduler Topology Tests
// =============================================================================

// TestRealScheduler_TopologyAwarePlacement tests REAL topology-aware placement
func TestRealScheduler_TopologyAwarePlacement(t *testing.T) {
	t.Log("Testing REAL topology-aware scheduling")

	ctx := context.Background()

	// Create REAL scheduler
	scheduler, err := meta.NewUnifiedScheduler(nil)
	require.NoError(t, err)

	topologyTestCases := []struct {
		name           string
		workload       *meta.WorkloadCharacteristics
		expectTopology bool
		description    string
	}{
		{
			name: "NVLink Required",
			workload: &meta.WorkloadCharacteristics{
				GPUCount:          8,
				Class:             meta.ClassLargeTraining,
				NVLinkRequired:    true,
				SameRackPreferred: true,
			},
			expectTopology: true,
			description:    "Should select topology-aware backend for NVLink",
		},
		{
			name: "Topology Aware Required",
			workload: &meta.WorkloadCharacteristics{
				GPUCount:             4,
				Class:                meta.ClassMediumTraining,
				RequiresTopologyAware: true,
			},
			expectTopology: true,
			description:    "Should consider topology awareness",
		},
		{
			name: "No Topology Required",
			workload: &meta.WorkloadCharacteristics{
				GPUCount: 1,
				Class:    meta.ClassRealtimeInference,
			},
			expectTopology: false,
			description:    "Inference doesn't require special topology",
		},
	}

	for _, tc := range topologyTestCases {
		t.Run(tc.name, func(t *testing.T) {
			decision, err := scheduler.ClassifyWorkload(ctx, tc.workload)

			require.NoError(t, err)
			t.Logf("Decision: %s", decision.Backend)
			t.Logf("Reason: %s", decision.Reason)

			if tc.expectTopology {
				// Should route to Slurm or Volcano (topology-aware)
				assert.Contains(t, []meta.SchedulerBackend{
					meta.BackendSlurm, meta.BackendVolcano,
				}, decision.Backend, "Should use topology-aware scheduler")
			}
		})
	}
}

// =============================================================================
// REAL HPC Script Parsing Tests
// =============================================================================

// TestRealHPCParser_SlurmScript tests REAL Slurm script parsing
func TestRealHPCParser_SlurmScript(t *testing.T) {
	t.Log("Testing REAL Slurm script parser")

	// Sample Slurm script
	slurmScript := `#!/bin/bash
#SBATCH --job-name=test-ml-training
#SBATCH --nodes=4
#SBATCH --ntasks-per-node=8
#SBATCH --cpus-per-task=4
#SBATCH --mem=64G
#SBATCH --time=04:00:00
#SBATCH --partition=gpu
#SBATCH --gres=gpu:8
#SBATCH --output=logs/%j.out

# Activate environment
source /opt/conda/etc/profile.d/conda.sh
conda activate ml-training

# Run training
python train.py --config config.yaml --epochs 100
`

	// Create REAL parser
	p := parser.NewUniversalParser()

	// Parse REAL script content
	result, err := p.ParseString(slurmScript)
	require.NoError(t, err, "Should parse Slurm script successfully")

	jobSpec := result.Spec
	totalGPUs := jobSpec.Nodes * jobSpec.GPUsPerNode

	t.Logf("=== Parsed Slurm Job ===")
	t.Logf("Job Name: %s", jobSpec.JobName)
	t.Logf("Nodes: %d", jobSpec.Nodes)
	t.Logf("CPUs per Task: %d", jobSpec.CPUsPerTask)
	t.Logf("Memory: %s", jobSpec.Memory)
	t.Logf("Time Limit: %v", jobSpec.TimeLimit)
	t.Logf("Partition: %s", jobSpec.Partition)
	t.Logf("GPUs Per Node: %d", jobSpec.GPUsPerNode)
	t.Logf("Total GPUs: %d", totalGPUs)

	// Verify parsed values
	assert.Equal(t, "test-ml-training", jobSpec.JobName)
	assert.Equal(t, 4, jobSpec.Nodes)
	assert.Equal(t, 8, jobSpec.GPUsPerNode)
	assert.Equal(t, 32, totalGPUs)
	assert.Equal(t, "gpu", jobSpec.Partition)
}

// =============================================================================
// Benchmark: Real Scheduler Performance
// =============================================================================

// BenchmarkRealScheduler_Classification benchmarks REAL scheduler classification
func BenchmarkRealScheduler_Classification(b *testing.B) {
	ctx := context.Background()
	scheduler, _ := meta.NewUnifiedScheduler(nil)

	workload := &meta.WorkloadCharacteristics{
		GPUCount:               32,
		Class:                  meta.ClassMediumTraining,
		NVLinkRequired:         true,
		SameRackPreferred:      true,
		EstimatedDuration:      2 * time.Hour,
		RequiresGangScheduling: true,
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, _ = scheduler.ClassifyWorkload(ctx, workload)
	}
}

// TestRealScheduler_BackendCapabilities tests REAL backend capabilities
func TestRealScheduler_BackendCapabilities(t *testing.T) {
	t.Log("Testing REAL backend capabilities")

	scheduler, err := meta.NewUnifiedScheduler(nil)
	require.NoError(t, err)

	// Get capabilities for each backend
	backends := []meta.SchedulerBackend{
		meta.BackendSlurm,
		meta.BackendVolcano,
		meta.BackendKueue,
		meta.BackendNativeK8s,
	}

	t.Log("=== Backend Capabilities ===")
	for _, backend := range backends {
		caps := scheduler.GetCapabilities(backend)
		if caps == nil {
			t.Logf("%s: capabilities not found", backend)
			continue
		}

		t.Logf("\n%s:", backend)
		t.Logf("  Gang Scheduling: %v", caps.SupportsGangScheduling)
		t.Logf("  Topology Aware: %v", caps.SupportsTopologyAware)
		t.Logf("  Preemption: %v", caps.SupportsPreemption)
		t.Logf("  Checkpointing: %v", caps.SupportsCheckpointing)
		t.Logf("  Max GPUs: %d", caps.MaxGPUsPerJob)
		t.Logf("  Latency P99: %v", caps.SchedulingLatencyP99)

		// Verify capabilities are reasonable
		assert.NotNil(t, caps, "Capabilities should not be nil")
		assert.Greater(t, caps.MaxGPUsPerJob, 0, "Should support GPUs")
	}
}

// TestRealScheduler_EndToEndFlow tests complete REAL scheduler flow
func TestRealScheduler_EndToEndFlow(t *testing.T) {
	t.Log("Testing REAL scheduler end-to-end flow")

	ctx := context.Background()

	// 1. Parse HPC script
	slurmScript := `#!/bin/bash
#SBATCH --job-name=e2e-test
#SBATCH --nodes=2
#SBATCH --gres=gpu:4
#SBATCH --time=01:00:00
#SBATCH --partition=gpu
`

	p := parser.NewUniversalParser()
	result, err := p.ParseString(slurmScript)
	require.NoError(t, err, "Should parse script")

	jobSpec := result.Spec
	totalGPUs := jobSpec.Nodes * jobSpec.GPUsPerNode

	t.Logf("1. Parsed job: %s with %d GPUs", jobSpec.JobName, totalGPUs)

	// 2. Create workload characteristics
	workload := &meta.WorkloadCharacteristics{
		GPUCount:               totalGPUs,
		NodeCount:              jobSpec.Nodes,
		Class:                  meta.ClassMediumTraining,
		RequiresGangScheduling: true,
		EstimatedDuration:      1 * time.Hour,
	}

	// 3. Classify workload through REAL scheduler
	scheduler, err := meta.NewUnifiedScheduler(nil)
	require.NoError(t, err)

	decision, err := scheduler.ClassifyWorkload(ctx, workload)
	require.NoError(t, err, "Should classify workload")

	t.Logf("2. Classification Result:")
	t.Logf("   Backend: %s", decision.Backend)
	t.Logf("   Reason: %s", decision.Reason)

	// Verify end-to-end flow
	assert.NotNil(t, decision, "Should have decision")
	assert.NotEmpty(t, decision.Backend, "Should select a backend")
	assert.NotEmpty(t, decision.Reason, "Should have a reason")

	t.Log("✓ End-to-end flow completed successfully")
}
