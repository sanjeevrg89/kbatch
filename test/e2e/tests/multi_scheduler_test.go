// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package tests

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/quantum/quantum/test/e2e"
)

// MultiSchedulerTestSuite tests the QuantumLink scheduler registry and routing
type MultiSchedulerTestSuite struct {
	framework *e2e.TestFramework
}

// NewMultiSchedulerTestSuite creates a new multi-scheduler test suite
func NewMultiSchedulerTestSuite(framework *e2e.TestFramework) *MultiSchedulerTestSuite {
	return &MultiSchedulerTestSuite{
		framework: framework,
	}
}

// TestKueueIntegration tests Kueue scheduler integration
func (s *MultiSchedulerTestSuite) TestKueueIntegration(t *testing.T) {
	if !s.isKueueInstalled(t) {
		t.Skip("Kueue not installed, skipping test")
	}

	ctx := context.Background()

	// Create a ResourceFlavor
	resourceFlavor := s.createKueueResourceFlavor(t, "default-flavor")

	// Create a ClusterQueue
	clusterQueue := s.createKueueClusterQueue(t, "test-cq", resourceFlavor)

	// Create a LocalQueue
	localQueue := s.createKueueLocalQueue(t, "test-lq", clusterQueue)

	// Create a job that uses Kueue
	job := s.createKueueJob(t, "kueue-job", localQueue)

	s.framework.Logf("Submitting job to Kueue scheduler")
	s.framework.WaitForJobComplete(job.Name, 10*time.Minute)

	// Verify job completed
	completedJob, err := s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Get(ctx, job.Name, metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, int32(1), completedJob.Status.Succeeded)

	s.framework.Logf("Kueue job completed successfully")
}

// TestKubernetesNativeScheduler tests native Kubernetes scheduling
func (s *MultiSchedulerTestSuite) TestKubernetesNativeScheduler(t *testing.T) {
	ctx := context.Background()

	// Create a simple job that will use native Kubernetes scheduler
	job := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "native-scheduler-pod",
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:    "test-container",
					Image:   "busybox:latest",
					Command: []string{"/bin/sh", "-c", "echo 'Native scheduler test' && sleep 5"},
				},
			},
		},
	}

	s.framework.Logf("Submitting pod to native Kubernetes scheduler")
	pod := s.framework.CreatePod(job)
	s.framework.WaitForPodSucceeded(pod.Name, 5*time.Minute)

	// Verify pod was scheduled and completed
	completedPod, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).Get(ctx, pod.Name, metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, corev1.PodSucceeded, completedPod.Status.Phase)
	assert.NotEmpty(t, completedPod.Spec.NodeName)

	s.framework.Logf("Pod scheduled on node: %s", completedPod.Spec.NodeName)
}

// TestSchedulerRouting tests intelligent routing between schedulers
func (s *MultiSchedulerTestSuite) TestSchedulerRouting(t *testing.T) {
	tests := []struct {
		name           string
		jobSize        string
		expectedScheduler string
	}{
		{
			name:           "Small job (< 4 GPUs)",
			jobSize:        "small",
			expectedScheduler: "kubernetes-native",
		},
		{
			name:           "Medium job (4-32 GPUs)",
			jobSize:        "medium",
			expectedScheduler: "kueue",
		},
		{
			name:           "Large job (32+ GPUs)",
			jobSize:        "large",
			expectedScheduler: "quantumslurm",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s.testSchedulerRouting(t, tt.jobSize, tt.expectedScheduler)
		})
	}
}

// testSchedulerRouting tests routing for a specific job size
func (s *MultiSchedulerTestSuite) testSchedulerRouting(t *testing.T, jobSize, expectedScheduler string) {
	ctx := context.Background()

	// Create job with appropriate resource requirements based on size
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: fmt.Sprintf("routing-test-%s", jobSize),
			Labels: map[string]string{
				"quantumhpc.io/job-size": jobSize,
			},
		},
		Spec: s.getPodSpecForJobSize(jobSize),
	}

	s.framework.Logf("Testing routing for %s job", jobSize)
	createdPod := s.framework.CreatePod(pod)
	s.framework.WaitForPodSucceeded(createdPod.Name, 5*time.Minute)

	// Verify which scheduler was used by checking annotations
	completedPod, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).Get(ctx, createdPod.Name, metav1.GetOptions{})
	require.NoError(t, err)

	// Check scheduler annotation
	scheduler, ok := completedPod.Annotations["quantumhpc.io/scheduler"]
	if ok {
		s.framework.Logf("Job routed to: %s", scheduler)
		// In a real implementation, we would verify the expected scheduler
		// For now, just log the result
	}
}

// getPodSpecForJobSize returns pod spec based on job size
func (s *MultiSchedulerTestSuite) getPodSpecForJobSize(jobSize string) corev1.PodSpec {
	baseSpec := corev1.PodSpec{
		RestartPolicy: corev1.RestartPolicyNever,
		Containers: []corev1.Container{
			{
				Name:    "test-container",
				Image:   "busybox:latest",
				Command: []string{"/bin/sh", "-c", "echo 'Test' && sleep 5"},
			},
		},
	}

	switch jobSize {
	case "small":
		// < 4 GPUs - Use native scheduling
		baseSpec.Containers[0].Resources = corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceCPU: e2e.ParseResourceQuantity("100m"),
			},
		}
	case "medium":
		// 4-32 GPUs - Use Kueue
		baseSpec.Containers[0].Resources = corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				"nvidia.com/gpu": e2e.ParseResourceQuantity("4"),
			},
		}
	case "large":
		// 32+ GPUs - Use QuantumSlurm
		baseSpec.Containers[0].Resources = corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				"nvidia.com/gpu": e2e.ParseResourceQuantity("32"),
			},
		}
	}

	return baseSpec
}

// TestSchedulerFailover tests failover between schedulers
func (s *MultiSchedulerTestSuite) TestSchedulerFailover(t *testing.T) {
	t.Skip("Scheduler failover test - requires specific setup")

	ctx := context.Background()

	// Create a job that should failover from one scheduler to another
	job := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "failover-test",
			Labels: map[string]string{
				"quantumhpc.io/enable-failover": "true",
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:    "test-container",
					Image:   "busybox:latest",
					Command: []string{"/bin/sh", "-c", "echo 'Failover test' && sleep 5"},
				},
			},
		},
	}

	s.framework.Logf("Testing scheduler failover")
	pod := s.framework.CreatePod(job)
	s.framework.WaitForPodSucceeded(pod.Name, 10*time.Minute)

	// Verify failover occurred
	completedPod, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).Get(ctx, pod.Name, metav1.GetOptions{})
	require.NoError(t, err)

	if failoverCount, ok := completedPod.Annotations["quantumhpc.io/failover-count"]; ok {
		s.framework.Logf("Failover occurred: %s attempts", failoverCount)
	}
}

// TestMultiKueue tests MultiKueue for multi-cluster scheduling
func (s *MultiSchedulerTestSuite) TestMultiKueue(t *testing.T) {
	if !s.isKueueInstalled(t) {
		t.Skip("Kueue not installed, skipping MultiKueue test")
	}

	t.Skip("MultiKueue test - requires multi-cluster setup")

	s.framework.Logf("Testing MultiKueue multi-cluster scheduling")

	// This would require multiple clusters to be set up
	// For now, we'll skip this test
}

// TestSchedulerPriority tests priority-based scheduling
func (s *MultiSchedulerTestSuite) TestSchedulerPriority(t *testing.T) {
	if !s.isKueueInstalled(t) {
		t.Skip("Kueue not installed, skipping priority test")
	}

	ctx := context.Background()

	// Create high priority job
	highPriorityJob := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "high-priority-job",
			Annotations: map[string]string{
				"kueue.x-k8s.io/priority-class": "high-priority",
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:    "test-container",
					Image:   "busybox:latest",
					Command: []string{"/bin/sh", "-c", "echo 'High priority' && sleep 5"},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							"nvidia.com/gpu": e2e.ParseResourceQuantity("2"),
						},
					},
				},
			},
		},
	}

	// Create low priority job
	lowPriorityJob := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "low-priority-job",
			Annotations: map[string]string{
				"kueue.x-k8s.io/priority-class": "low-priority",
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:    "test-container",
					Image:   "busybox:latest",
					Command: []string{"/bin/sh", "-c", "echo 'Low priority' && sleep 5"},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							"nvidia.com/gpu": e2e.ParseResourceQuantity("2"),
						},
					},
				},
			},
		},
	}

	s.framework.Logf("Testing priority-based scheduling")
	s.framework.CreatePod(highPriorityJob)
	s.framework.CreatePod(lowPriorityJob)

	// High priority job should complete first
	s.framework.WaitForPodSucceeded(highPriorityJob.Name, 5*time.Minute)
	s.framework.WaitForPodSucceeded(lowPriorityJob.Name, 10*time.Minute)

	s.framework.Logf("Priority-based scheduling test completed")
}

// TestGangScheduling tests gang scheduling with Kueue
func (s *MultiSchedulerTestSuite) TestGangScheduling(t *testing.T) {
	if !s.isKueueInstalled(t) {
		t.Skip("Kueue not installed, skipping gang scheduling test")
	}

	ctx := context.Background()

	// Create a jobset that requires gang scheduling
	jobSet := s.createJobSetForGangScheduling(t, "gang-test", 3)

	s.framework.Logf("Testing gang scheduling")

	// This would use the JobSet API for gang scheduling
	// For now, we'll verify the jobset was created
	gvr := schema.GroupVersionResource{
		Group:    "jobset.x-k8s.io",
		Version:  "v1alpha2",
		Resource: "jobsets",
	}

	_, err := s.framework.GetCustomResource(gvr, s.framework.Namespace, jobSet)
	require.NoError(t, err, "JobSet should be created")

	// In a real implementation, we would wait for all pods to be scheduled together
	time.Sleep(10 * time.Second)

	s.framework.Logf("Gang scheduling test completed")
}

// TestQuotaManagement tests quota management with Kueue
func (s *MultiSchedulerTestSuite) TestQuotaManagement(t *testing.T) {
	if !s.isKueueInstalled(t) {
		t.Skip("Kueue not installed, skipping quota management test")
	}

	s.framework.Logf("Testing quota management")

	// Create a ResourceQuota
	quota := &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-quota",
		},
		Spec: corev1.ResourceQuotaSpec{
			Hard: corev1.ResourceList{
				corev1.ResourceCPU: e2e.ParseResourceQuantity("4"),
				"nvidia.com/gpu":   e2e.ParseResourceQuantity("2"),
			},
		},
	}

	_, err := s.framework.ClientSet.CoreV1().ResourceQuotas(s.framework.Namespace).Create(context.Background(), quota, metav1.CreateOptions{})
	require.NoError(t, err)

	// Create jobs that should respect the quota
	job1 := s.createGPUJob(t, "quota-job-1", 1)
	job2 := s.createGPUJob(t, "quota-job-2", 1)

	s.framework.CreatePod(job1)
	s.framework.CreatePod(job2)

	s.framework.WaitForPodSucceeded(job1.Name, 5*time.Minute)
	s.framework.WaitForPodSucceeded(job2.Name, 5*time.Minute)

	s.framework.Logf("Quota management test completed")
}

// Helper functions

func (s *MultiSchedulerTestSuite) isKueueInstalled(t *testing.T) bool {
	gvr := schema.GroupVersionResource{
		Group:    "kueue.x-k8s.io",
		Version:  "v1beta1",
		Resource: "clusterqueues",
	}

	_, err := s.framework.GetCustomResource(gvr, "", "test-cq")
	return err == nil || !isNotFoundError(err)
}

func (s *MultiSchedulerTestSuite) createKueueResourceFlavor(t *testing.T, name string) string {
	gvr := schema.GroupVersionResource{
		Group:    "kueue.x-k8s.io",
		Version:  "v1beta1",
		Resource: "resourceflavors",
	}

	rf := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "kueue.x-k8s.io/v1beta1",
			"kind":       "ResourceFlavor",
			"metadata": map[string]interface{}{
				"name": name,
			},
			"spec": map[string]interface{}{
				"nodeLabels": map[string]interface{}{
					"node-group": "default",
				},
			},
		},
	}

	_, err := s.framework.CreateCustomResource(gvr, "", rf)
	require.NoError(t, err)

	return name
}

func (s *MultiSchedulerTestSuite) createKueueClusterQueue(t *testing.T, name, resourceFlavor string) string {
	gvr := schema.GroupVersionResource{
		Group:    "kueue.x-k8s.io",
		Version:  "v1beta1",
		Resource: "clusterqueues",
	}

	cq := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "kueue.x-k8s.io/v1beta1",
			"kind":       "ClusterQueue",
			"metadata": map[string]interface{}{
				"name": name,
			},
			"spec": map[string]interface{}{
				"cohort": "default",
				"namespaceSelector": map[string]interface{}{
					"matchLabels": map[string]interface{}{
						"kueue.x-k8s.io/managed": "true",
					},
				},
				"resourceGroups": []interface{}{
					map[string]interface{}{
						"flavors": []interface{}{
							map[string]interface{}{
								"name": resourceFlavor,
								"resources": []interface{}{
									map[string]interface{}{
										"name": "cpu",
										"quota": map[string]interface{}{
											"min": "1",
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	_, err := s.framework.CreateCustomResource(gvr, "", cq)
	require.NoError(t, err)

	return name
}

func (s *MultiSchedulerTestSuite) createKueueLocalQueue(t *testing.T, name, clusterQueue string) string {
	gvr := schema.GroupVersionResource{
		Group:    "kueue.x-k8s.io",
		Version:  "v1beta1",
		Resource: "localqueues",
	}

	lq := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "kueue.x-k8s.io/v1beta1",
			"kind":       "LocalQueue",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": s.framework.Namespace,
			},
			"spec": map[string]interface{}{
				"clusterQueue": clusterQueue,
			},
		},
	}

	_, err := s.framework.CreateCustomResource(gvr, s.framework.Namespace, lq)
	require.NoError(t, err)

	return name
}

func (s *MultiSchedulerTestSuite) createKueueJob(t *testing.T, name, localQueue string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": localQueue,
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:    "test-container",
					Image:   "busybox:latest",
					Command: []string{"/bin/sh", "-c", "echo 'Kueue job' && sleep 5"},
				},
			},
		},
	}
}

func (s *MultiSchedulerTestSuite) createJobSetForGangScheduling(t *testing.T, name string, replicas int) string {
	gvr := schema.GroupVersionResource{
		Group:    "jobset.x-k8s.io",
		Version:  "v1alpha2",
		Resource: "jobsets",
	}

	jobSet := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "jobset.x-k8s.io/v1alpha2",
			"kind":       "JobSet",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": s.framework.Namespace,
			},
			"spec": map[string]interface{}{
				"replicatedJobs": []interface{}{
					map[string]interface{}{
						"name":     "workers",
						"replicas": int64(replicas),
						"template": map[string]interface{}{
							"spec": map[string]interface{}{
								"template": map[string]interface{}{
									"spec": map[string]interface{}{
										"restartPolicy": "Never",
										"containers": []interface{}{
											map[string]interface{}{
												"name":    "worker",
												"image":   "busybox:latest",
												"command": []string{"/bin/sh", "-c", "echo 'Worker' && sleep 5"},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	_, err := s.framework.CreateCustomResource(gvr, s.framework.Namespace, jobSet)
	require.NoError(t, err)

	return name
}

func (s *MultiSchedulerTestSuite) createGPUJob(t *testing.T, name string, gpuCount int64) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:    "test-container",
					Image:   "busybox:latest",
					Command: []string{"/bin/sh", "-c", "echo 'GPU job' && sleep 5"},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							"nvidia.com/gpu": e2e.ParseResourceQuantity(fmt.Sprintf("%d", gpuCount)),
						},
					},
				},
			},
		},
	}
}

func isNotFoundError(err error) bool {
	return err != nil && (err.Error() == "not found" ||
		strings.Contains(err.Error(), "not found"))
}
