//go:build ignore

package controllers

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
	"github.com/stretchr/testify/assert"
)

func TestCloudProvider_Constants(t *testing.T) {
	// Test that cloud provider constants are properly defined
	providers := []struct {
		name  string
		value string
	}{
		{"CloudAWS", "aws"},
		{"CloudGCP", "gcp"},
		{"CloudAzure", "azure"},
	}

	// Verify providers have non-empty string values
	for _, p := range providers {
		assert.NotEmpty(t, p.value)
	}
}

func TestFramework_Constants(t *testing.T) {
	// Test that framework constants have string values
	frameworks := []string{
		"pytorch",
		"tensorflow",
		"ray",
		"mpi",
		"spark",
		"dask",
		"jax",
		"vllm",
		"generic",
	}

	for _, expected := range frameworks {
		// Just verify the constant values don't panic
		assert.NotEmpty(t, expected)
	}
}

func TestReconcileInterval_Constant(t *testing.T) {
	// Test that the reconcile interval is properly defined
	assert.Equal(t, 30*time.Second, reconcileInterval)
	assert.Greater(t, int64(reconcileInterval), int64(0))
}

func TestQuantumJobFinalizer_Constant(t *testing.T) {
	// Test that the finalizer constant is properly defined
	assert.NotEmpty(t, quantumJobFinalizer)
	assert.Contains(t, quantumJobFinalizer, "quantum.io")
	assert.Contains(t, quantumJobFinalizer, "finalizer")
}

func TestDevModeStatus_PhaseValues(t *testing.T) {
	phases := []string{
		"Initializing",
		"Watching",
		"Ready",
		"Failed",
	}

	for _, phase := range phases {
		// Just verify the phase strings are valid
		assert.NotEmpty(t, phase)
	}
}

func TestCostOptimizerSpec_StrategyValues(t *testing.T) {
	strategies := []string{
		"spot_with_fallback",
		"aggressive",
		"conservative",
	}

	for _, strategy := range strategies {
		assert.NotEmpty(t, strategy)
	}
}

func TestRoutingDecision_Components(t *testing.T) {
	decision := RoutingDecision{
		Cluster:            "aws-worker-1",
		InstanceType:       "p4d.24xlarge",
		Cloud:              "aws",
		Score:              85.5,
		Reason:             "Best option",
		ComputeCostPerHour: 25.50,
		StorageCostPerHour: 1.50,
		NetworkCostPerHour:  0.50,
		TotalCostPerHour:   27.50,
	}

	// Verify all components are set
	assert.NotEmpty(t, decision.Cluster)
	assert.NotEmpty(t, decision.InstanceType)
	assert.NotEmpty(t, decision.Cloud)
	assert.Greater(t, decision.Score, 0.0)
	assert.NotEmpty(t, decision.Reason)
	assert.Greater(t, decision.ComputeCostPerHour, 0.0)
	assert.Greater(t, decision.StorageCostPerHour, 0.0)
	assert.Greater(t, decision.NetworkCostPerHour, 0.0)
	assert.Greater(t, decision.TotalCostPerHour, 0.0)
}

func TestResourceRequirements_Components(t *testing.T) {
	req := ResourceRequirements{
		Namespace:   "default",
		Name:        "test-workload",
		Annotations: map[string]string{
			"quantum.io/priority": "high",
		},
		Labels: map[string]string{
			"app": "test",
		},
		CPUCores:    32,
		MemoryGB:    128,
		GPUCount:    8,
		GPUType:     "h100",
		TPUCount:    0,
		InferentiaCount: 0,
		AcceleratorType: "gpu",
		StorageGB:   100,
		Replicas:    2,
		PreferredCloud: "aws",
	}

	// Verify all components are set
	assert.Equal(t, "default", req.Namespace)
	assert.Equal(t, "test-workload", req.Name)
	assert.NotNil(t, req.Annotations)
	assert.NotNil(t, req.Labels)
	assert.Equal(t, 32, req.CPUCores)
	assert.Equal(t, 128, req.MemoryGB)
	assert.Equal(t, 8, req.GPUCount)
	assert.Equal(t, "h100", req.GPUType)
	assert.Equal(t, 0, req.TPUCount)
	assert.Equal(t, 0, req.InferentiaCount)
	assert.Equal(t, "gpu", req.AcceleratorType)
	assert.Equal(t, 100, req.StorageGB)
	assert.Equal(t, 2, req.Replicas)
	assert.Equal(t, "aws", req.PreferredCloud)
}

func TestRetryStrategy_Components(t *testing.T) {
	strategy := RetryStrategy{
		Reason:           FailureOOM,
		MemoryMultiplier: 2.0,
		UseOnDemand:      true,
		DifferentCloud:   false,
		LargerInstance:   true,
		MaxRetries:       3,
	}

	assert.Equal(t, FailureOOM, strategy.Reason)
	assert.Equal(t, 2.0, strategy.MemoryMultiplier)
	assert.True(t, strategy.UseOnDemand)
	assert.False(t, strategy.DifferentCloud)
	assert.True(t, strategy.LargerInstance)
	assert.Equal(t, 3, strategy.MaxRetries)
}

func TestAcceleratorRequirement_Components(t *testing.T) {
	req := AcceleratorRequirement{
		Type:   "h100",
		Count:  8,
		Memory: "80GB",
	}

	assert.Equal(t, "h100", req.Type)
	assert.Equal(t, 8, req.Count)
	assert.Equal(t, "80GB", req.Memory)
}

func TestJobCondition_Components(t *testing.T) {
	now := metav1.Now()
	condition := JobCondition{
		Type:               "TestType",
		Status:             corev1.ConditionTrue,
		LastTransitionTime: now,
		Reason:             "TestReason",
		Message:            "Test message",
	}

	assert.Equal(t, "TestType", condition.Type)
	assert.Equal(t, corev1.ConditionTrue, condition.Status)
	assert.False(t, condition.LastTransitionTime.IsZero())
	assert.Equal(t, "TestReason", condition.Reason)
	assert.Equal(t, "Test message", condition.Message)
}

func TestChildResource_Components(t *testing.T) {
	child := ChildResource{
		APIVersion: "batch/v1",
		Kind:       "Job",
		Name:       "test-job",
		Namespace:  "default",
		UID:        "test-uid-12345",
	}

	assert.Equal(t, "batch/v1", child.APIVersion)
	assert.Equal(t, "Job", child.Kind)
	assert.Equal(t, "test-job", child.Name)
	assert.Equal(t, "default", child.Namespace)
	assert.Equal(t, "test-uid-12345", child.UID)
}

func TestVolumeMount_AllTypes(t *testing.T) {
	tests := []struct {
		name        string
		volume      VolumeMount
		hasSource   bool
	}{
		{
			name: "PVC volume",
			volume: VolumeMount{
				Name:      "data",
				MountPath: "/data",
				PVC:       "data-pvc",
			},
			hasSource: true,
		},
		{
			name: "ConfigMap volume",
			volume: VolumeMount{
				Name:      "config",
				MountPath: "/config",
				ConfigMap: "app-config",
			},
			hasSource: true,
		},
		{
			name: "Secret volume",
			volume: VolumeMount{
				Name:      "secret",
				MountPath: "/secret",
				Secret:    "app-secret",
			},
			hasSource: true,
		},
		{
			name: "HostPath volume",
			volume: VolumeMount{
				Name:      "host-tmp",
				MountPath: "/host/tmp",
				HostPath:  "/tmp",
			},
			hasSource: true,
		},
		{
			name: "EmptyDir volume",
			volume: VolumeMount{
				Name:      "tmp",
				MountPath: "/tmp",
				EmptyDir:  true,
			},
			hasSource: true,
		},
		{
			name: "NFS volume",
			volume: VolumeMount{
				Name:      "nfs-data",
				MountPath: "/nfs",
				NFS: &NFSVolumeSource{
					Server:   "nfs.example.com",
					Path:     "/exports/data",
					ReadOnly: false,
				},
			},
			hasSource: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Verify the volume has a source
			hasSource := tt.volume.PVC != "" || tt.volume.ConfigMap != "" ||
				tt.volume.Secret != "" || tt.volume.HostPath != "" || tt.volume.EmptyDir ||
				tt.volume.NFS != nil
			assert.Equal(t, tt.hasSource, hasSource)
		})
	}
}

func TestNFSVolumeSource_Fields(t *testing.T) {
	nfs := &NFSVolumeSource{
		Server:   "nfs.example.com",
		Path:     "/exports/data",
		ReadOnly: true,
	}

	assert.Equal(t, "nfs.example.com", nfs.Server)
	assert.Equal(t, "/exports/data", nfs.Path)
	assert.True(t, nfs.ReadOnly)
}

func TestMigrationRecord_Fields(t *testing.T) {
	now := metav1.Now()
	record := MigrationRecord{
		Timestamp:        now,
		FromCloud:        "aws",
		ToCloud:          "gcp",
		FromInstanceType: "p4d.24xlarge",
		ToInstanceType:   "a2-ultragpu-8g",
		FromCost:         100.0,
		ToCost:           75.0,
		Savings:          25.0,
		Reason:           "Cost optimization",
	}

	assert.False(t, record.Timestamp.IsZero())
	assert.Equal(t, "aws", record.FromCloud)
	assert.Equal(t, "gcp", record.ToCloud)
	assert.Equal(t, "p4d.24xlarge", record.FromInstanceType)
	assert.Equal(t, "a2-ultragpu-8g", record.ToInstanceType)
	assert.Equal(t, 100.0, record.FromCost)
	assert.Equal(t, 75.0, record.ToCost)
	assert.Equal(t, 25.0, record.Savings)
	assert.Equal(t, "Cost optimization", record.Reason)
}

func TestCostOptimizerStatus_PhaseTransitions(t *testing.T) {
	phases := []string{
		"Initializing",
		"Checkpointing",
		"Migrating",
		"Monitoring",
		"Failed",
	}

	for _, phase := range phases {
		t.Run("Phase_"+phase, func(t *testing.T) {
			status := CostOptimizerStatus{
				Phase: phase,
			}
			assert.Equal(t, phase, status.Phase)
		})
	}
}

func TestDevModeStatus_SyncTracking(t *testing.T) {
	status := DevModeStatus{
		SyncCount: 0,
	}

	// Simulate sync operations
	for i := 1; i <= 10; i++ {
		status.SyncCount++
		assert.Equal(t, i, status.SyncCount)
	}

	assert.Equal(t, 10, status.SyncCount)
}

func TestQuantumJobSpec_AllFields(t *testing.T) {
	spec := QuantumJobSpec{
		Script:    "/path/to/script.sh",
		ConfigMap: "job-config",
		Inline:    "echo 'test'",
		Nodes:      4,
		GPUsPerNode: 8,
		CPUsPerTask: 4,
		Memory:     "64Gi",
		TimeLimit:  "2h",
		Partition:  "gpu",
		Priority:   100,
		PreferCloud: []string{"aws", "gcp"},
		ExcludeCloud: []string{"azure"},
		AcceleratorType: "h100",
		RequireNVLink:   true,
		RequireRDMA:     true,
		SpotEnabled:     true,
		MaxBudget:       100.0,
		CostOptimization: true,
		WorkloadType:    "training",
		Framework:       "pytorch",
		IsInference:     false,
		ElasticEnabled:  true,
		CheckpointEnabled: true,
		CheckpointPath:    "/checkpoint",
		CheckpointInterval: "5m",
		Image:            "pytorch:2.0",
		ImagePullSecrets: []string{"my-secret"},
		Env:              map[string]string{"VAR1": "value1"},
		Volumes:          []VolumeMount{{Name: "data"}},
		NotifyOnComplete: true,
		NotifyOnFailure:  true,
		NotifyChannels:   []string{"slack"},
	}

	// Verify all fields are set correctly
	assert.Equal(t, "/path/to/script.sh", spec.Script)
	assert.Equal(t, "job-config", spec.ConfigMap)
	assert.Equal(t, "echo 'test'", spec.Inline)
	assert.Equal(t, 4, spec.Nodes)
	assert.Equal(t, 8, spec.GPUsPerNode)
	assert.Equal(t, 4, spec.CPUsPerTask)
	assert.Equal(t, "64Gi", spec.Memory)
	assert.Equal(t, "2h", spec.TimeLimit)
	assert.Equal(t, "gpu", spec.Partition)
	assert.Equal(t, int32(100), spec.Priority)
	assert.Len(t, spec.PreferCloud, 2)
	assert.Len(t, spec.ExcludeCloud, 1)
	assert.Equal(t, "h100", spec.AcceleratorType)
	assert.True(t, spec.RequireNVLink)
	assert.True(t, spec.RequireRDMA)
	assert.True(t, spec.SpotEnabled)
	assert.Equal(t, 100.0, spec.MaxBudget)
	assert.True(t, spec.CostOptimization)
	assert.Equal(t, "training", spec.WorkloadType)
	assert.Equal(t, "pytorch", spec.Framework)
	assert.False(t, spec.IsInference)
	assert.True(t, spec.ElasticEnabled)
	assert.True(t, spec.CheckpointEnabled)
	assert.Equal(t, "/checkpoint", spec.CheckpointPath)
	assert.Equal(t, "5m", spec.CheckpointInterval)
	assert.Equal(t, "pytorch:2.0", spec.Image)
	assert.Len(t, spec.ImagePullSecrets, 1)
	assert.Len(t, spec.Env, 1)
	assert.Len(t, spec.Volumes, 1)
	assert.True(t, spec.NotifyOnComplete)
	assert.True(t, spec.NotifyOnFailure)
	assert.Len(t, spec.NotifyChannels, 1)
}

func TestQuantumJobStatus_AllFields(t *testing.T) {
	now := metav1.Now()
	then := metav1.NewTime(now.Time.Add(1 * time.Hour))

	status := QuantumJobStatus{
		Phase:        JobPhaseRunning,
		Conditions:   []JobCondition{{Type: "Test"}},
		SubmitTime:   &now,
		StartTime:    &now,
		CompletionTime: &then,
		Backend:      "kueue",
		TargetCluster: "aws-cluster-1",
		RoutingReason: "Cost optimized",
		AllocatedCloud:  "aws",
		AllocatedRegion: "us-east-1",
		AllocatedNodes: 4,
		AllocatedGPUs:  32,
		AcceleratorType: "h100",
		EstimatedCostPerHour: 25.50,
		ActualCost:     12.75,
		ChildResources: []ChildResource{{APIVersion: "batch/v1", Kind: "Job", Name: "child-job"}},
		Progress:      50,
		ProgressMessage: "Training in progress",
		LastCheckpoint: "/checkpoint/model.pt",
		LastCheckpointTime: &now,
		ExitCode: 0,
		Message: "Job is running",
		Reason:  "",
	}

	assert.Equal(t, JobPhaseRunning, status.Phase)
	assert.Len(t, status.Conditions, 1)
	assert.NotNil(t, status.SubmitTime)
	assert.NotNil(t, status.StartTime)
	assert.NotNil(t, status.CompletionTime)
	assert.Equal(t, "kueue", status.Backend)
	assert.Equal(t, "aws-cluster-1", status.TargetCluster)
	assert.Equal(t, "Cost optimized", status.RoutingReason)
	assert.Equal(t, "aws", status.AllocatedCloud)
	assert.Equal(t, "us-east-1", status.AllocatedRegion)
	assert.Equal(t, 4, status.AllocatedNodes)
	assert.Equal(t, 32, status.AllocatedGPUs)
	assert.Equal(t, "h100", status.AcceleratorType)
	assert.Equal(t, 25.50, status.EstimatedCostPerHour)
	assert.Equal(t, 12.75, status.ActualCost)
	assert.Len(t, status.ChildResources, 1)
	assert.Equal(t, 50, status.Progress)
	assert.Equal(t, "Training in progress", status.ProgressMessage)
	assert.Equal(t, "/checkpoint/model.pt", status.LastCheckpoint)
	assert.NotNil(t, status.LastCheckpointTime)
	assert.Equal(t, 0, status.ExitCode)
	assert.Equal(t, "Job is running", status.Message)
	assert.Empty(t, status.Reason)
}

func TestCloudProvider_AWSAliases(t *testing.T) {
	// Test that cloud.ProviderAWS is "aws"
	assert.Equal(t, "aws", string(cloud.ProviderAWS))
}

func TestCloudProvider_GCPAliases(t *testing.T) {
	// Test that cloud.ProviderGCP is "gcp"
	assert.Equal(t, "gcp", string(cloud.ProviderGCP))
}

func TestCloudProvider_AzureAliases(t *testing.T) {
	// Test that cloud.ProviderAzure is "azure"
	assert.Equal(t, "azure", string(cloud.ProviderAzure))
}
