//go:build ignore

package controllers

import (
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/billing"
	"github.com/stretchr/testify/assert"
)

func TestCloudProvider_StringValues(t *testing.T) {
	providers := []billing.CloudProvider{
		billing.CloudAWS,
		billing.CloudGCP,
		billing.CloudAzure,
	}

	for _, provider := range providers {
		assert.NotEmpty(t, string(provider))
	}
}

func TestFramework_StringValues(t *testing.T) {
	frameworks := []billing.Framework{
		billing.FrameworkPyTorch,
		billing.FrameworkTensorFlow,
		billing.FrameworkRay,
		billing.FrameworkMPI,
		billing.FrameworkSpark,
		billing.FrameworkDask,
		billing.FrameworkJAX,
		billing.FrameworkVLLM,
		billing.FrameworkGeneric,
	}

	for _, framework := range frameworks {
		assert.NotEmpty(t, string(framework))
	}
}

func TestJobResources_DefaultValues(t *testing.T) {
	resources := billing.JobResources{}

	assert.Equal(t, 0, resources.CPUCores)
	assert.Equal(t, 0, resources.MemoryGB)
	assert.Equal(t, 0, resources.GPUCount)
	assert.Empty(t, resources.GPUType)
	assert.Equal(t, 0, resources.StorageGB)
	assert.Equal(t, 0, resources.NetworkGbps)
}

func TestBillingAliasConstants(t *testing.T) {
	// Test that alias constants match the original values
	assert.Equal(t, billing.CloudAWS, billing.ProviderAWS)
	assert.Equal(t, billing.CloudGCP, billing.ProviderGCP)
	assert.Equal(t, billing.CloudAzure, billing.ProviderAzure)
}

func TestJobPhase_Values(t *testing.T) {
	phases := []JobPhase{
		JobPhasePending,
		JobPhaseQueued,
		JobPhaseScheduled,
		JobPhaseRunning,
		JobPhaseSucceeded,
		JobPhaseFailed,
		JobPhaseCancelled,
		JobPhasePreempted,
		JobPhaseSuspended,
	}

	for _, phase := range phases {
		assert.NotEmpty(t, string(phase))
	}
}

func TestQuantumJobSpec_DefaultValues(t *testing.T) {
	spec := QuantumJobSpec{}

	assert.Empty(t, spec.Script)
	assert.Empty(t, spec.ConfigMap)
	assert.Empty(t, spec.Inline)
	assert.Equal(t, 0, spec.Nodes)
	assert.Equal(t, 0, spec.GPUsPerNode)
	assert.Equal(t, 0, spec.CPUsPerTask)
	assert.Empty(t, spec.Memory)
	assert.Empty(t, spec.TimeLimit)
	assert.Empty(t, spec.Partition)
	assert.Equal(t, int32(0), spec.Priority)
	assert.Nil(t, spec.PreferCloud)
	assert.Nil(t, spec.ExcludeCloud)
	assert.Empty(t, spec.AcceleratorType)
	assert.False(t, spec.RequireNVLink)
	assert.False(t, spec.RequireRDMA)
	assert.False(t, spec.SpotEnabled)
	assert.Equal(t, 0.0, spec.MaxBudget)
	assert.False(t, spec.CostOptimization)
	assert.Empty(t, spec.WorkloadType)
	assert.Empty(t, spec.Framework)
	assert.False(t, spec.IsInference)
	assert.False(t, spec.ElasticEnabled)
	assert.False(t, spec.CheckpointEnabled)
	assert.Empty(t, spec.CheckpointPath)
	assert.Empty(t, spec.CheckpointInterval)
	assert.Empty(t, spec.Image)
	assert.Nil(t, spec.ImagePullSecrets)
	assert.Nil(t, spec.Env)
	assert.Nil(t, spec.Volumes)
	assert.False(t, spec.NotifyOnComplete)
	assert.False(t, spec.NotifyOnFailure)
	assert.Nil(t, spec.NotifyChannels)
}

func TestQuantumJobStatus_DefaultValues(t *testing.T) {
	status := QuantumJobStatus{}

	assert.Empty(t, status.Phase)
	assert.Nil(t, status.Conditions)
	assert.Nil(t, status.SubmitTime)
	assert.Nil(t, status.StartTime)
	assert.Nil(t, status.CompletionTime)
	assert.Empty(t, status.Backend)
	assert.Empty(t, status.TargetCluster)
	assert.Empty(t, status.RoutingReason)
	assert.Empty(t, status.AllocatedCloud)
	assert.Empty(t, status.AllocatedRegion)
	assert.Equal(t, 0, status.AllocatedNodes)
	assert.Equal(t, 0, status.AllocatedGPUs)
	assert.Empty(t, status.AcceleratorType)
	assert.Equal(t, 0.0, status.EstimatedCostPerHour)
	assert.Equal(t, 0.0, status.ActualCost)
	assert.Nil(t, status.ChildResources)
	assert.Equal(t, 0, status.Progress)
	assert.Empty(t, status.ProgressMessage)
	assert.Empty(t, status.LastCheckpoint)
	assert.Nil(t, status.LastCheckpointTime)
	assert.Equal(t, 0, status.ExitCode)
	assert.Empty(t, status.Message)
	assert.Empty(t, status.Reason)
}

func TestDevModeSpec_DefaultValues(t *testing.T) {
	spec := DevModeSpec{}

	assert.Empty(t, spec.JobID)
	assert.Empty(t, spec.WorkloadType)
	assert.Nil(t, spec.WatchPaths)
	assert.Nil(t, spec.ExcludePattern)
	assert.Empty(t, spec.ReloadCommand)
	assert.False(t, spec.KeepAlive)
	assert.Empty(t, spec.SyncInterval)
}

func TestDevModeStatus_DefaultValues(t *testing.T) {
	status := DevModeStatus{}

	assert.Empty(t, status.Phase)
	assert.True(t, status.LastSyncTime.IsZero())
	assert.Equal(t, 0, status.SyncCount)
	assert.Empty(t, status.Message)
	assert.Empty(t, status.PodName)
	assert.Empty(t, status.PodPhase)
}

func TestWatchPath_DefaultValues(t *testing.T) {
	path := WatchPath{}

	assert.Empty(t, path.LocalPath)
	assert.Empty(t, path.RemotePath)
}

func TestCostOptimizerSpec_DefaultValues(t *testing.T) {
	spec := CostOptimizerSpec{}

	assert.Empty(t, spec.JobID)
	assert.False(t, spec.Enabled)
	assert.Empty(t, spec.Strategy)
	assert.Equal(t, 0, spec.MaxMigrations)
	assert.Empty(t, spec.CheckpointInterval)
	assert.Equal(t, 0, spec.SpotBiddingPercentage)
	assert.Equal(t, 0.0, spec.CostThreshold)
	assert.Nil(t, spec.CloudPreference)
	assert.False(t, spec.NotifyOnMigration)
}

func TestCostOptimizerStatus_DefaultValues(t *testing.T) {
	status := CostOptimizerStatus{}

	assert.Empty(t, status.Phase)
	assert.Empty(t, status.CurrentCloud)
	assert.Empty(t, status.CurrentInstanceType)
	assert.Equal(t, 0.0, status.CurrentCostPerHour)
	assert.Equal(t, 0.0, status.TotalSavings)
	assert.Equal(t, 0, status.MigrationCount)
	assert.True(t, status.LastCheckpointTime.IsZero())
	assert.True(t, status.LastMigrationTime.IsZero())
	assert.False(t, status.SpotInterruptionWarning)
	assert.Empty(t, status.Message)
	assert.Nil(t, status.MigrationHistory)
}

func TestMigrationRecord_DefaultValues(t *testing.T) {
	record := MigrationRecord{}

	assert.True(t, record.Timestamp.IsZero())
	assert.Empty(t, record.FromCloud)
	assert.Empty(t, record.ToCloud)
	assert.Empty(t, record.FromInstanceType)
	assert.Empty(t, record.ToInstanceType)
	assert.Equal(t, 0.0, record.FromCost)
	assert.Equal(t, 0.0, record.ToCost)
	assert.Equal(t, 0.0, record.Savings)
	assert.Empty(t, record.Reason)
}

func TestRoutingDecision_DefaultValues(t *testing.T) {
	decision := RoutingDecision{}

	assert.Empty(t, decision.Cluster)
	assert.Empty(t, decision.InstanceType)
	assert.Empty(t, decision.Cloud)
	assert.Equal(t, 0.0, decision.Score)
	assert.Empty(t, decision.Reason)
	assert.Equal(t, 0.0, decision.ComputeCostPerHour)
	assert.Equal(t, 0.0, decision.StorageCostPerHour)
	assert.Equal(t, 0.0, decision.NetworkCostPerHour)
	assert.Equal(t, 0.0, decision.TotalCostPerHour)
}

func TestResourceRequirements_DefaultValues(t *testing.T) {
	req := ResourceRequirements{}

	assert.Empty(t, req.Namespace)
	assert.Empty(t, req.Name)
	assert.Nil(t, req.Annotations)
	assert.Nil(t, req.Labels)
	assert.Equal(t, 0, req.CPUCores)
	assert.Equal(t, 0, req.MemoryGB)
	assert.Equal(t, 0, req.GPUCount)
	assert.Empty(t, req.GPUType)
	assert.Equal(t, 0, req.TPUCount)
	assert.Equal(t, 0, req.InferentiaCount)
	assert.Empty(t, req.AcceleratorType)
	assert.Equal(t, 0, req.StorageGB)
	assert.Equal(t, 0, req.Replicas)
	assert.Empty(t, req.PreferredCloud)
}

func TestVolumeMount_DefaultValues(t *testing.T) {
	mount := VolumeMount{}

	assert.Empty(t, mount.Name)
	assert.Empty(t, mount.MountPath)
	assert.Empty(t, mount.SubPath)
	assert.False(t, mount.ReadOnly)
	assert.Empty(t, mount.PVC)
	assert.Empty(t, mount.ConfigMap)
	assert.Empty(t, mount.Secret)
	assert.Empty(t, mount.HostPath)
	assert.False(t, mount.EmptyDir)
	assert.Nil(t, mount.NFS)
}

func TestNFSVolumeSource_DefaultValues(t *testing.T) {
	nfs := NFSVolumeSource{}

	assert.Empty(t, nfs.Server)
	assert.Empty(t, nfs.Path)
	assert.False(t, nfs.ReadOnly)
}

func TestChildResource_DefaultValues(t *testing.T) {
	child := ChildResource{}

	assert.Empty(t, child.APIVersion)
	assert.Empty(t, child.Kind)
	assert.Empty(t, child.Name)
	assert.Empty(t, child.Namespace)
	assert.Empty(t, child.UID)
}

func TestFailureReason_StringValues(t *testing.T) {
	reasons := []FailureReason{
		FailureOOM,
		FailurePreemption,
		FailureNodeFailure,
		FailureGPUError,
		FailureNetworkError,
		FailureImagePull,
		FailureUnknown,
	}

	for _, reason := range reasons {
		assert.NotEmpty(t, string(reason))
	}
}

func TestRetryStrategy_DefaultValues(t *testing.T) {
	strategy := RetryStrategy{}

	assert.Equal(t, FailureReason(""), strategy.Reason)
	assert.Equal(t, 0.0, strategy.MemoryMultiplier)
	assert.False(t, strategy.UseOnDemand)
	assert.False(t, strategy.DifferentCloud)
	assert.False(t, strategy.LargerInstance)
	assert.Equal(t, 0, strategy.MaxRetries)
}

func TestAcceleratorRequirement_DefaultValues(t *testing.T) {
	req := AcceleratorRequirement{}

	assert.Empty(t, req.Type)
	assert.Equal(t, 0, req.Count)
	assert.Empty(t, req.Memory)
}

func TestConstants(t *testing.T) {
	// Test that constants have expected values
	assert.Equal(t, "quantum.io/job-finalizer", quantumJobFinalizer)
	assert.Equal(t, 30*time.Second, reconcileInterval)
}

func TestDetectOOMInLogs_Patterns(t *testing.T) {
	// Test each OOM pattern
	tests := []struct {
		log         string
		shouldMatch bool
	}{
		{"Out of memory error", true},
		{"Process OOMKilled", true},
		{"Killed process 123", true},
		{"Cannot allocate memory", true},
		{"std::bad_alloc", true},
		{"MemoryError occurred", true},
		{"OutOfMemoryError exception", true},
		{"CUDA out of memory", true},
		{"Normal operation", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.log, func(t *testing.T) {
			result := detectOOMInLogs(tt.log)
			assert.Equal(t, tt.shouldMatch, result)
		})
	}
}

func TestMultiKueueRouterController_findAWSInstanceType_KnownCases(t *testing.T) {
	controller := &MultiKueueRouterController{}

	// Test known working cases
	tests := []struct {
		name           string
		gpuCount       int
		gpuType        string
		expectedResult string
	}{
		{"8x H100", 8, "h100", "p5.48xlarge"},
		{"8x A100", 8, "a100", "p4d.24xlarge"},
			{"8x T4", 8, "t4", "g4dn.24xlarge"},
		{"Trainium", 0, "trainium", "trn1.32xlarge"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &ResourceRequirements{
				GPUCount: tt.gpuCount,
				GPUType:  tt.gpuType,
			}

			if tt.gpuType == "trainium" {
				req.AcceleratorType = "trainium"
			}

			result := controller.findAWSInstanceType(req)
			assert.Equal(t, tt.expectedResult, result)
		})
	}
}

func TestMultiKueueRouterController_findGCPInstanceType_KnownCases(t *testing.T) {
	controller := &MultiKueueRouterController{}

	// Test TPU case
	req := &ResourceRequirements{
		TPUCount: 4,
		Annotations: map[string]string{},
	}
	result := controller.findGCPInstanceType(req)
	assert.Equal(t, "tpu-v4-4", result)

	// Test H100 case
	req = &ResourceRequirements{
		GPUCount: 8,
		GPUType:  "h100",
	}
	result = controller.findGCPInstanceType(req)
	assert.Equal(t, "a3-highgpu-8g", result)

	// Test A100 case
	req = &ResourceRequirements{
		GPUCount: 4,
		GPUType:  "a100",
		MemoryGB: 500,
	}
	result = controller.findGCPInstanceType(req)
	assert.Equal(t, "a2-highgpu-4g", result)

	// Test A100 high memory case
	req = &ResourceRequirements{
		GPUCount: 4,
		GPUType:  "a100",
		MemoryGB: 700,
	}
	result = controller.findGCPInstanceType(req)
	assert.Equal(t, "a2-ultragpu-4g", result)
}
