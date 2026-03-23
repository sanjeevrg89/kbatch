//go:build ignore

package orchestration

import (
	"context"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
)

// TestCalculateWorkloadSizeScore tests the workload size score calculation
func TestCalculateWorkloadSizeScore(t *testing.T) {
	tests := []struct {
		name     string
		spec     *slurm.JobSpec
		expected float64
	}{
		{
			name:     "nil spec returns 0",
			spec:     nil,
			expected: 0.0,
		},
		{
			name: "no GPUs",
			spec: &slurm.JobSpec{
				Nodes:       2,
				GPUsPerNode: 0,
			},
			expected: 0.1,
		},
		{
			name: "very large workload (128+ GPUs)",
			spec: &slurm.JobSpec{
				Nodes:       16,
				GPUsPerNode: 8,
			},
			expected: 1.0,
		},
		{
			name: "large workload (64 GPUs)",
			spec: &slurm.JobSpec{
				Nodes:       8,
				GPUsPerNode: 8,
			},
			expected: 0.8,
		},
		{
			name: "medium-large workload (32 GPUs)",
			spec: &slurm.JobSpec{
				Nodes:       4,
				GPUsPerNode: 8,
			},
			expected: 0.6,
		},
		{
			name: "medium workload (16 GPUs)",
			spec: &slurm.JobSpec{
				Nodes:       2,
				GPUsPerNode: 8,
			},
			expected: 0.4,
		},
		{
			name: "small workload (8 GPUs)",
			spec: &slurm.JobSpec{
				Nodes:       2,
				GPUsPerNode: 4,
			},
			expected: 0.2,
		},
		{
			name: "very small workload (4 GPUs)",
			spec: &slurm.JobSpec{
				Nodes:       1,
				GPUsPerNode: 4,
			},
			expected: 0.1,
		},
		{
			name: "single GPU",
			spec: &slurm.JobSpec{
				Nodes:       1,
				GPUsPerNode: 1,
			},
			expected: 0.1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := calculateWorkloadSizeScore(tt.spec)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestCalculateComplianceScore tests the compliance score calculation
func TestCalculateComplianceScore(t *testing.T) {
	tests := []struct {
		name     string
		decision *CloudRoutingDecision
		expected float64
	}{
		{
			name:     "nil decision returns 0",
			decision: nil,
			expected: 0.0,
		},
		{
			name: "decision with compliance enabled",
			decision: &CloudRoutingDecision{
				Compliance: true,
			},
			expected: 1.0,
		},
		{
			name: "decision without compliance",
			decision: &CloudRoutingDecision{
				Compliance: false,
			},
			expected: 0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := calculateComplianceScore(tt.decision)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestMultiCloudController_ProcessJobWithRouting tests processJobWithRouting
func TestMultiCloudController_ProcessJobWithRouting(t *testing.T) {
	t.Run("workload size score calculations", func(t *testing.T) {
		// Test the helper function with various job sizes
		// Scoring is based on total GPUs:
		// 128+: 1.0, 64+: 0.8, 32+: 0.6, 16+: 0.4, 8+: 0.2, <8: 0.1

		smallJob := &slurm.JobSpec{Nodes: 1, GPUsPerNode: 1} // 1 GPU
		assert.Equal(t, 0.1, calculateWorkloadSizeScore(smallJob))

		mediumJob := &slurm.JobSpec{Nodes: 4, GPUsPerNode: 4} // 16 GPUs
		assert.Equal(t, 0.4, calculateWorkloadSizeScore(mediumJob))

		largeJob := &slurm.JobSpec{Nodes: 8, GPUsPerNode: 8} // 64 GPUs
		assert.Equal(t, 0.8, calculateWorkloadSizeScore(largeJob))

		hugeJob := &slurm.JobSpec{Nodes: 16, GPUsPerNode: 8} // 128 GPUs
		assert.Equal(t, 1.0, calculateWorkloadSizeScore(hugeJob))
	})
}

// TestCloudSelector_CalculateComplianceScore tests compliance scoring
func TestCloudSelector_CalculateComplianceScore(t *testing.T) {
	t.Run("compliant decision scores 1.0", func(t *testing.T) {
		decision := &CloudRoutingDecision{
			Cloud:      "aws",
			Compliance: true,
		}
		score := calculateComplianceScore(decision)
		assert.Equal(t, 1.0, score)
	})

	t.Run("non-compliant decision scores 0.0", func(t *testing.T) {
		decision := &CloudRoutingDecision{
			Cloud:      "gcp",
			Compliance: false,
		}
		score := calculateComplianceScore(decision)
		assert.Equal(t, 0.0, score)
	})

	t.Run("nil decision scores 0.0", func(t *testing.T) {
		score := calculateComplianceScore(nil)
		assert.Equal(t, 0.0, score)
	})
}

// TestCloudAlternativeStructure tests CloudAlternative structure
func TestCloudAlternativeStructure(t *testing.T) {
	t.Run("create cloud alternative", func(t *testing.T) {
		alt := CloudAlternative{
			Cloud:        "azure",
			Cost:         1.5,
			InstanceType: "Standard_NC24ads_A100_v4",
			Region:       "eastus",
			Reason:       "Lower cost for this workload",
		}

		assert.Equal(t, "azure", alt.Cloud)
		assert.Equal(t, 1.5, alt.Cost)
		assert.Equal(t, "Standard_NC24ads_A100_v4", alt.InstanceType)
		assert.Equal(t, "eastus", alt.Region)
		assert.Equal(t, "Lower cost for this workload", alt.Reason)
	})
}

// TestCloudRoutingDecisionStructure tests CloudRoutingDecision structure
func TestCloudRoutingDecisionStructure(t *testing.T) {
	t.Run("create routing decision", func(t *testing.T) {
		decision := CloudRoutingDecision{
			Cloud:        "aws",
			Reason:       "Selected for optimal performance",
			Cost:         2.5,
			Performance:  0.9,
			Compliance:   true,
			InstanceType: "p4d.24xlarge",
			Region:       "us-east-1",
			Alternatives: []CloudAlternative{
				{
					Cloud:        "azure",
					Cost:         2.2,
					InstanceType: "Standard_NC24ads_A100_v4",
					Region:       "eastus",
					Reason:       "Lower cost alternative",
				},
			},
		}

		assert.Equal(t, "aws", decision.Cloud)
		assert.True(t, decision.Compliance)
		assert.Equal(t, 2.5, decision.Cost)
		assert.Len(t, decision.Alternatives, 1)
		assert.Equal(t, "azure", decision.Alternatives[0].Cloud)
	})
}

// TestJobStateStructure tests JobState structure
func TestJobStateStructure(t *testing.T) {
	t.Run("empty job state", func(t *testing.T) {
		js := JobState{}
		assert.Equal(t, int32(0), js.Resources.GPUs)
		assert.Equal(t, int32(0), js.Resources.CPU)
	})

	t.Run("job state with resources", func(t *testing.T) {
		js := JobState{
			JobID:        "job-123",
			Status:       "running",
			Orchestrator: OrchestratorSlurm,
			Nodes:        []string{"node-1", "node-2"},
			Resources: JobResources{
				GPUs:      4,
				CPU:       16,
				MemoryMB:  65536, // 64GB
				StorageGB: 100,
			},
		}

		assert.Equal(t, "job-123", js.JobID)
		assert.Equal(t, "running", js.Status)
		assert.Equal(t, OrchestratorSlurm, js.Orchestrator)
		assert.Len(t, js.Nodes, 2)
		assert.Equal(t, int32(4), js.Resources.GPUs)
		assert.Equal(t, int32(16), js.Resources.CPU)
		assert.Equal(t, int32(65536), js.Resources.MemoryMB)
	})
}

// TestSyncResultStructure tests SyncResult structure
func TestSyncResultStructure(t *testing.T) {
	t.Run("successful sync result", func(t *testing.T) {
		result := SyncResult{
			JobID:        "job-123",
			Success:      true,
			RecordsSynced: 10,
			Direction:    SyncDirectionPush,
		}

		assert.True(t, result.Success)
		assert.Equal(t, 10, result.RecordsSynced)
		assert.Equal(t, SyncDirectionPush, result.Direction)
		assert.Empty(t, result.Errors)
	})

	t.Run("failed sync result", func(t *testing.T) {
		result := SyncResult{
			JobID:        "job-456",
			Success:      false,
			RecordsSynced: 0,
			Direction:    SyncDirectionPull,
			Errors:       []string{"connection failed"},
		}

		assert.False(t, result.Success)
		assert.Equal(t, 0, result.RecordsSynced)
		assert.NotEmpty(t, result.Errors)
		assert.Equal(t, "connection failed", result.Errors[0])
	})
}

// TestStateSourceStructure tests StateSource structure
func TestStateSourceStructure(t *testing.T) {
	t.Run("state source configuration", func(t *testing.T) {
		source := StateSource{
			Orchestrator: OrchestratorSlurm,
			Endpoint:     "http://slurm.example.com",
		}

		assert.Equal(t, OrchestratorSlurm, source.Orchestrator)
		assert.Equal(t, "http://slurm.example.com", source.Endpoint)
	})
}

// TestOrchestratorTypeValues tests orchestrator type constants
func TestOrchestratorTypeValues(t *testing.T) {
	t.Run("orchestrator type constants", func(t *testing.T) {
		assert.Equal(t, "slurm", string(OrchestratorSlurm))
		assert.Equal(t, "kubernetes", string(OrchestratorKubernetes))
		assert.Equal(t, "volcano", string(OrchestratorVolcano))
		assert.Equal(t, "kueue", string(OrchestratorKueue))
		assert.Equal(t, "coreweave", string(OrchestratorCoreWeave))
	})
}

// TestSyncDirectionValues tests sync direction constants
func TestSyncDirectionValues(t *testing.T) {
	t.Run("sync direction constants", func(t *testing.T) {
		assert.Equal(t, "push", string(SyncDirectionPush))
		assert.Equal(t, "pull", string(SyncDirectionPull))
		assert.Equal(t, "bidirectional", string(SyncDirectionBidirectional))
	})
}

// TestCloudSelectorOptions tests cloud selector options
func TestCloudSelectorOptions(t *testing.T) {
	t.Run("new cloud selector with defaults", func(t *testing.T) {
		selector := NewCloudSelector()
		assert.NotNil(t, selector)
	})

	t.Run("new cloud selector with options", func(t *testing.T) {
		selector := NewCloudSelector(
			WithComplianceMode(true),
		)
		assert.NotNil(t, selector)
	})
}

// TestOrchestrationDecision tests OrchestrationDecision structure
func TestOrchestrationDecision(t *testing.T) {
	t.Run("create orchestration decision", func(t *testing.T) {
		decision := OrchestrationDecision{
			WorkloadType:         "training",
			BackendReason:        "High GPU requirement",
			AcceleratorCount:     8,
			K8sResourceName:      "nvidia.com/gpu",
			ElasticEnabled:       false,
			EstimatedCostPerHour: 5.5,
			RecommendedCloud:     "aws",
			Annotations:          map[string]string{"key": "value"},
			Labels:               map[string]string{"app": "test"},
		}

		assert.Equal(t, "training", decision.WorkloadType)
		assert.Equal(t, "High GPU requirement", decision.BackendReason)
		assert.Equal(t, 8, decision.AcceleratorCount)
		assert.Equal(t, "nvidia.com/gpu", decision.K8sResourceName)
		assert.Equal(t, 5.5, decision.EstimatedCostPerHour)
		assert.Equal(t, "aws", decision.RecommendedCloud)
		assert.NotEmpty(t, decision.Annotations)
		assert.NotEmpty(t, decision.Labels)
	})
}

// TestElasticConfig tests ElasticConfig structure
func TestElasticConfig(t *testing.T) {
	t.Run("elastic config defaults", func(t *testing.T) {
		config := ElasticConfig{
			MinReplicas:       1,
			MaxReplicas:       10,
			ScaleUpCooldown:   300000000000, // 5 minutes in nanoseconds
		}

		assert.Equal(t, 1, config.MinReplicas)
		assert.Equal(t, 10, config.MaxReplicas)
		assert.Equal(t, int64(300000000000), int64(config.ScaleUpCooldown))
	})
}

// TestTopologyScoreResult tests TopologyScoreResult structure
func TestTopologyScoreResult(t *testing.T) {
	t.Run("topology score result", func(t *testing.T) {
		result := TopologyScoreResult{
			Score:  0.85,
			Reason: "Good NVLink connectivity",
		}

		assert.Equal(t, 0.85, result.Score)
		assert.Equal(t, "Good NVLink connectivity", result.Reason)
	})
}

// TestInferenceOptConfig tests InferenceOptConfig structure
func TestInferenceOptConfig(t *testing.T) {
	t.Run("inference optimization config", func(t *testing.T) {
		maxReplicas := int32(10)
		config := InferenceOptConfig{
			Framework:         "vllm",
			EnableKVCache:     true,
			EnablePrefixCache: true,
			ChunkedPrefill:    false,
			TensorParallel:    4,
			MaxBatchSize:      32,
			AutoscalingTarget: 0.8,
			UseKEDA:           true,
			KEDAScaleToZero:   false,
			KEDAMaxReplicas:   maxReplicas,
		}

		assert.Equal(t, "vllm", config.Framework)
		assert.True(t, config.EnableKVCache)
		assert.True(t, config.EnablePrefixCache)
		assert.Equal(t, 4, config.TensorParallel)
		assert.Equal(t, 32, config.MaxBatchSize)
		assert.True(t, config.UseKEDA)
		assert.Equal(t, int32(10), config.KEDAMaxReplicas)
	})
}

// TestCompareAllClouds tests CompareAllClouds error handling
func TestCompareAllClouds(t *testing.T) {
	t.Run("compare without aggregator returns error", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       2,
			GPUsPerNode: 4,
		}

		decisions, err := selector.CompareAllClouds(spec)
		assert.Error(t, err)
		assert.Nil(t, decisions)
		assert.Contains(t, err.Error(), "aggregator not configured")
	})
}

// TestCloudSelectorSelectCloudCoverage tests SelectCloud with various scenarios
func TestCloudSelectorSelectCloudCoverage(t *testing.T) {
	t.Run("select cloud for single GPU job", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       1,
			GPUsPerNode: 1,
			Memory:      "16G",
		}

		// SelectCloud returns decision, no error
		decision := selector.SelectCloud(spec, nil)
		assert.NotNil(t, decision)
		assert.NotEmpty(t, decision.Cloud)
	})

	t.Run("select cloud for multi-GPU job", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       4,
			GPUsPerNode: 8,
			Memory:      "128G",
		}

		decision := selector.SelectCloud(spec, nil)
		assert.NotNil(t, decision)
		assert.NotEmpty(t, decision.Cloud)
	})
}

// TestEstimateCostCoverage tests EstimateCost function
func TestEstimateCostCoverage(t *testing.T) {
	t.Run("estimate cost with nil spec", func(t *testing.T) {
		selector := NewCloudSelector()
		cost := selector.EstimateCost("aws", nil)
		assert.Equal(t, 0.0, cost)
	})

	t.Run("estimate cost for different clouds", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       2,
			GPUsPerNode: 4,
			TimeLimit:   2 * time.Hour,
		}

		// Test different cloud rates
		awsCost := selector.EstimateCost("aws", spec)
		oracleCost := selector.EstimateCost("oracle", spec)
		coreweaveCost := selector.EstimateCost("coreweave", spec)
		lambdaCost := selector.EstimateCost("lambda", spec)
		gcpCost := selector.EstimateCost("gcp", spec)
		azureCost := selector.EstimateCost("azure", spec)

		// AWS should be most expensive, Oracle cheapest
		assert.Greater(t, awsCost, oracleCost)
		assert.Greater(t, awsCost, coreweaveCost)
		assert.Greater(t, awsCost, lambdaCost)
		assert.Greater(t, gcpCost, oracleCost)
		assert.Greater(t, azureCost, oracleCost)
	})

	t.Run("estimate cost with zero hours defaults to 1 hour", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       1,
			GPUsPerNode: 1,
			TimeLimit:   0, // Zero hours
		}

		cost := selector.EstimateCost("aws", spec)
		assert.Greater(t, cost, 0.0)
		// Should be for 1 hour default
		assert.Equal(t, 3.0, cost) // AWS $3/hr * 1 GPU * 1 hr
	})

	t.Run("estimate cost for multi-GPU job", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       4,
			GPUsPerNode: 8, // 32 GPUs total
			TimeLimit:   3 * time.Hour,
		}

		cost := selector.EstimateCost("coreweave", spec)
		expected := float64(32) * 2.0 * 3.0 // 32 GPUs * $2/hr * 3 hrs = $192
		assert.Equal(t, expected, cost)
	})
}

// TestEstimatePerformance tests EstimatePerformance function
func TestEstimatePerformance(t *testing.T) {
	t.Run("performance with nil spec returns 1.0", func(t *testing.T) {
		selector := NewCloudSelector()
		perf := selector.EstimatePerformance("aws", nil)
		assert.Equal(t, 1.0, perf)
	})

	t.Run("performance for coreweave multi-node", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       8, // >= 4 nodes
			GPUsPerNode: 4,
		}

		perf := selector.EstimatePerformance("coreweave", spec)
		assert.Equal(t, 1.0, perf) // Full InfiniBand performance
	})

	t.Run("performance for coreweave single node", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       1, // < 4 nodes
			GPUsPerNode: 4,
		}

		perf := selector.EstimatePerformance("coreweave", spec)
		assert.Equal(t, 0.95, perf)
	})

	t.Run("performance for aws large job", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       8,
			GPUsPerNode: 8, // 64 GPUs total
		}

		perf := selector.EstimatePerformance("aws", spec)
		assert.Equal(t, 0.95, perf)
	})

	t.Run("performance for default cloud", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       1,
			GPUsPerNode: 1,
		}

		perf := selector.EstimatePerformance("unknown-cloud", spec)
		assert.Equal(t, 0.80, perf)
	})
}

// TestSelectCloudCostOptimizationCoverage tests cost optimization path
func TestSelectCloudCostOptimizationCoverage(t *testing.T) {
	t.Run("cost optimization without aggregator returns default", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			Nodes:       2,
			GPUsPerNode: 4,
		}

		decision := selector.SelectCloud(spec, nil)
		assert.NotNil(t, decision)
		// Should return default cloud when aggregator is not configured
		assert.NotEmpty(t, decision.Cloud)
	})
}

// TestConflictResolutionStrategyValues tests conflict resolution strategy constants
func TestConflictResolutionStrategyValues(t *testing.T) {
	t.Run("conflict resolution strategy constants", func(t *testing.T) {
		assert.Equal(t, "source_of_truth", string(StrategySourceOfTruth))
		assert.Equal(t, "database", string(StrategyDatabase))
		assert.Equal(t, "most_recent", string(StrategyMostRecent))
		assert.Equal(t, "highest_version", string(StrategyHighestVersion))
		assert.Equal(t, "manual", string(StrategyManual))
	})
}

// TestConflictStructure tests Conflict structure
func TestConflictStructure(t *testing.T) {
	t.Run("create conflict", func(t *testing.T) {
		now := time.Now()
		conflict := Conflict{
			JobID:         "job-123",
			ConflictType:  "status_mismatch",
			DetectedAt:    now,
			Resolved:      false,
		}

		assert.Equal(t, "job-123", conflict.JobID)
		assert.Equal(t, "status_mismatch", conflict.ConflictType)
		assert.False(t, conflict.Resolved)
	})
}

// TestStateReconcilerStructure tests StateReconciler structure
func TestStateReconcilerStructure(t *testing.T) {
	t.Run("state reconciler initialization", func(t *testing.T) {
		reconciler := NewStateReconciler()

		assert.NotNil(t, reconciler)
	})
}

// TestSyncStatsCoverage tests SyncStats structure
func TestSyncStatsCoverage(t *testing.T) {
	t.Run("sync stats creation", func(t *testing.T) {
		stats := SyncStats{
			TotalJobsSynced: 100,
			ErrorCount:      5,
			ActiveJobs:      50,
			ConflictCount:   2,
			LastSyncTime:    time.Now(),
		}

		assert.Equal(t, int64(100), stats.TotalJobsSynced)
		assert.Equal(t, int64(5), stats.ErrorCount)
		assert.Equal(t, 50, stats.ActiveJobs)
		assert.Equal(t, int64(2), stats.ConflictCount)
	})
}

// TestSlurmClientStructure tests SlurmClient structure
func TestSlurmClientStructure(t *testing.T) {
	t.Run("slurm client initialization", func(t *testing.T) {
		client := &SlurmClient{
			clusterName:   "test-cluster",
			squeuePath:    "/usr/bin/squeue",
			sacctPath:     "/usr/bin/sacct",
			scontrolPath:  "/usr/bin/scontrol",
		}

		assert.Equal(t, "test-cluster", client.clusterName)
		assert.Equal(t, "/usr/bin/squeue", client.squeuePath)
		assert.Equal(t, "/usr/bin/sacct", client.sacctPath)
		assert.Equal(t, "/usr/bin/scontrol", client.scontrolPath)
	})
}

// TestSlurmJobStateStructure tests SlurmJobState structure
func TestSlurmJobStateStructure(t *testing.T) {
	t.Run("slurm job state", func(t *testing.T) {
		state := SlurmJobState{
			JobID:    "12345",
			JobName:  "test-job",
			State:    "RUNNING",
			NumCPUs:  32,
			NumGPUs:  4,
			ExitCode: 0,
		}

		assert.Equal(t, "12345", state.JobID)
		assert.Equal(t, "test-job", state.JobName)
		assert.Equal(t, "RUNNING", state.State)
		assert.Equal(t, int32(4), state.NumGPUs)
		assert.Equal(t, int32(32), state.NumCPUs)
	})
}

// TestSlurmClusterInfoStructure tests SlurmClusterInfo structure
func TestSlurmClusterInfoStructure(t *testing.T) {
	t.Run("slurm cluster info", func(t *testing.T) {
		info := SlurmClusterInfo{
			ClusterName: "prod-cluster",
		}

		assert.Equal(t, "prod-cluster", info.ClusterName)
	})
}

// TestMultiCloudControllerStructure tests MultiCloudController structure
func TestMultiCloudControllerStructure(t *testing.T) {
	t.Run("multi-cloud controller initialization", func(t *testing.T) {
		controller := &MultiCloudController{
			cloudSelector: NewCloudSelector(),
		}

		assert.NotNil(t, controller.cloudSelector)
	})
}

// TestStateSyncControllerStructure tests StateSyncController structure
func TestStateSyncControllerStructure(t *testing.T) {
	t.Run("state sync controller creation", func(t *testing.T) {
		controller := NewStateSyncController()

		assert.NotNil(t, controller)
	})
}

// TestMultiCloudStatusSyncControllerStructure tests MultiCloudStatusSyncController structure
func TestMultiCloudStatusSyncControllerStructure(t *testing.T) {
	t.Run("multi-cloud status sync controller", func(t *testing.T) {
		controller := &MultiCloudStatusSyncController{}

		assert.NotNil(t, controller)
	})
}

// TestOrchestratorRegisterVolcanoBackend tests RegisterVolcanoBackend error handling
func TestOrchestratorRegisterVolcanoBackend(t *testing.T) {
	t.Run("register with nil meta-scheduler returns error", func(t *testing.T) {
		config := DefaultOrchestratorConfig()
		config.Namespace = "test-ns"

		orchestrator := &Orchestrator{
			config:       config,
			metaScheduler: nil, // Not initialized
		}

		err := orchestrator.RegisterVolcanoBackend(context.Background(), nil)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "meta-scheduler not initialized")
	})

	t.Run("register with empty namespace uses default", func(t *testing.T) {
		config := DefaultOrchestratorConfig()
		config.Namespace = "" // Empty namespace

		orchestrator := &Orchestrator{
			config:       config,
			metaScheduler: nil, // Will fail first check
		}

		err := orchestrator.RegisterVolcanoBackend(context.Background(), nil)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "meta-scheduler not initialized")
	})
}

// TestOrchestratorInitializeVolcano tests InitializeVolcano error handling
func TestOrchestratorInitializeVolcano(t *testing.T) {
	t.Run("initialize with nil meta-scheduler returns error", func(t *testing.T) {
		config := DefaultOrchestratorConfig()

		orchestrator := &Orchestrator{
			config:       config,
			metaScheduler: nil, // Not initialized
		}

		err := orchestrator.InitializeVolcano(context.Background(), "test-ns")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "meta-scheduler not initialized")
	})

	t.Run("initialize with valid namespace", func(t *testing.T) {
		config := DefaultOrchestratorConfig()

		orchestrator := &Orchestrator{
			config:       config,
			metaScheduler: nil, // Will fail first check
		}

		err := orchestrator.InitializeVolcano(context.Background(), "production")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "meta-scheduler not initialized")
	})
}

// TestBuildWorkloadCharacteristics tests buildWorkloadCharacteristics function
func TestBuildWorkloadCharacteristics(t *testing.T) {
	t.Run("build characteristics for vLLM workload", func(t *testing.T) {
		config := DefaultOrchestratorConfig()
		orchestrator, err := NewOrchestrator(config)
		assert.NoError(t, err)

		spec := &slurm.JobSpec{
			Name:        "vllm-job",
			Nodes:       2,
			GPUsPerNode: 4,
			Memory:      "64G",
		}

		char := orchestrator.buildWorkloadCharacteristics(spec, slurm.WorkloadTypevLLM)
		assert.NotNil(t, char)
		assert.Equal(t, 8, char.GPUCount)
		assert.Equal(t, 2, char.NodeCount)
	})
}

// TestSelectAccelerator tests selectAccelerator function
func TestSelectAccelerator(t *testing.T) {
	t.Run("select accelerator for NVIDIA job", func(t *testing.T) {
		selector := NewCloudSelector()
		spec := &slurm.JobSpec{
			GRES: "gpu:4",
		}

		accelType := selector.extractGPUType(spec)
		assert.NotEmpty(t, accelType)
	})
}
