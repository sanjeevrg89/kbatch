// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package fixtures

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/sla"
)

// TestFixture provides production-grade test fixtures
type TestFixture struct {
	t         testingT
	namespace string
	ctx       context.Context
	cancel    context.CancelFunc
}

type testingT interface {
	Helper()
	Cleanup(func())
	Errorf(format string, args ...interface{})
	FailNow()
}

// NewTestFixture creates a new test fixture
func NewTestFixture(t testingT) *TestFixture {
	ctx, cancel := context.WithCancel(context.Background())

	// Use test namespace or create one
	namespace := "quantumhpc-test-" + fmt.Sprintf("%d", time.Now().Unix())

	return &TestFixture{
		t:         t,
		namespace: namespace,
		ctx:       ctx,
		cancel:    cancel,
	}
}

// Cleanup cleans up the test fixture
func (f *TestFixture) Cleanup() {
	f.cancel()
}

// Namespace returns the test namespace
func (f *TestFixture) Namespace() string {
	return f.namespace
}

// Context returns the test context
func (f *TestFixture) Context() context.Context {
	return f.ctx
}

// =============================================================================
// Job Fixtures
// =============================================================================

// SimplePod returns a simple test pod
func (f *TestFixture) SimplePod(name string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: f.namespace,
			Labels: map[string]string{
				"test": "e2e",
				"app": name,
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:    "test-container",
					Image:   "busybox:latest",
					Command: []string{"/bin/sh", "-c", "echo 'Test' && sleep 5"},
				},
			},
		},
	}
}

// GPUPod returns a GPU-enabled test pod
func (f *TestFixture) GPUPod(name string, gpuCount int64) *corev1.Pod {
	pod := f.SimplePod(name)
	pod.Spec.Containers[0].Resources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			"nvidia.com/gpu": resource.MustParse(fmt.Sprintf("%d", gpuCount)),
		},
	}
	return pod
}

// =============================================================================
// Scheduler Fixtures
// =============================================================================

// JobResources returns test job resources
func (f *TestFixture) JobResources() *scheduler.JobResources {
	return &scheduler.JobResources{
		GPUs:      4,
		CPU:       16,
		MemoryMB:  64000,
		StorageMB: 100000,
	}
}

// PlacementRequest returns a test placement request
func (f *TestFixture) PlacementRequest() *scheduler.PlacementRequest {
	return &scheduler.PlacementRequest{
		GPUCount:       4,
		GPUType:        "nvidia-tesla-v100",
		PreferNVLink:   true,
		PreferSameRack: true,
		RequireRDMA:    false,
	}
}

// =============================================================================
// SLA Fixtures
// =============================================================================

// DefaultSLADefinition returns the default SLA for testing
func (f *TestFixture) DefaultSLADefinition() *sla.SLADefinition {
	return sla.DefaultSLADefinition()
}

// CustomSLADefinition returns a custom SLA for testing
func (f *TestFixture) CustomSLADefinition() *sla.SLADefinition {
	return &sla.SLADefinition{
		Name:    "test-sla",
		Version: "1.0.0",
		Objectives: []sla.SLO{
			{
				ID:          "test-slo-1",
				Name:        "Test SLO",
				MetricType:  sla.MetricLatency,
				Target:      100,
				TargetUnit:  "ms",
				Threshold:   500,
				MeasurementWindow: sla.MeasurementWindow{
					Duration: 5 * time.Minute,
					Rolling:  true,
				},
				Enabled: true,
			},
		},
	}
}

// =============================================================================
// HPC Script Fixtures
// =============================================================================

// SlurmScript returns a sample Slurm script
func (f *TestFixture) SlurmScript() string {
	return `#!/bin/bash
#SBATCH --job-name=test-slurm-job
#SBATCH --nodes=2
#SBATCH --ntasks-per-node=4
#SBATCH --cpus-per-task=2
#SBATCH --mem=4G
#SBATCH --time=00:10:00
#SBATCH --partition=gpu
#SBATCH --gres=gpu:2

echo "Slurm job running"
hostname
sleep 10
`
}

// LSFScript returns a sample LSF script
func (f *TestFixture) LSFScript() string {
	return `#!/bin/bash
#BSUB -J test-lsf-job
#BSUB -n 8
#BSUB -R "span[hosts=2]"
#BSUB -R "select[mem>4G] rusage[mem=4G]"
#BSUB -W 10
#BSUB -q gpu
#BSUB -gpu "num=2"

echo "LSF job running"
hostname
sleep 10
`
}

// PBSScript returns a sample PBS script
func (f *TestFixture) PBSScript() string {
	return `#!/bin/bash
#PBS -N test-pbs-job
#PBS -l nodes=2:ppn=4
#PBS -l mem=4gb
#PBS -l walltime=00:10:00
#PBS -q gpu
#PBS -l ngpus=2

echo "PBS job running"
hostname
sleep 10
`
}

// GridEngineScript returns a sample Grid Engine script
func (f *TestFixture) GridEngineScript() string {
	return `#!/bin/bash
#$ -N test-ge-job
#$ -pe orte 8
#$ -l h_data=4G
#$ -l h_rt=00:10:00
#$ -q gpu.q
#$ -l gpu=2

echo "Grid Engine job running"
hostname
sleep 10
`
}

// =============================================================================
// Configuration Fixtures
// =============================================================================

// TestConfig returns test configuration
func (f *TestFixture) TestConfig() map[string]interface{} {
	return map[string]interface{}{
		"cluster": map[string]interface{}{
			"id":       "test-cluster",
			"region":   "us-west-2",
			"provider": "aws",
		},
		"scheduler": map[string]interface{}{
			"type":   "volcano",
			"policy": "gang-scheduling",
		},
		"monitoring": map[string]interface{}{
			"enabled": true,
			"metrics": []string{"scheduler", "jobs", "cloud"},
		},
	}
}

// =============================================================================
// NamespacedName returns a namespaced name
func (f *TestFixture) NamespacedName(name string) string {
	return fmt.Sprintf("%s-%s", f.namespace, name)
}

// UniqueName returns a unique name for testing
func (f *TestFixture) UniqueName(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

// =============================================================================
// Cleanup Helpers
// =============================================================================

// CreateNamespace creates the test namespace
func (f *TestFixture) CreateNamespace() error {
	// In a real test with kube client, this would create the namespace
	return nil
}

// DeleteNamespace deletes the test namespace
func (f *TestFixture) DeleteNamespace() error {
	// In a real test with kube client, this would delete the namespace
	return nil
}
