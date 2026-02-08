// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lifeiscrazy/quantumhpc/test/e2e"
)

// ScalingTestSuite tests auto-scaling behavior
type ScalingTestSuite struct {
	framework *e2e.TestFramework
}

// NewScalingTestSuite creates a new scaling test suite
func NewScalingTestSuite(framework *e2e.TestFramework) *ScalingTestSuite {
	return &ScalingTestSuite{
		framework: framework,
	}
}

// TestHorizontalPodAutoscaler tests HPA with training workloads
func (s *ScalingTestSuite) TestHorizontalPodAutoscaler(t *testing.T) {
	ctx := context.Background()

	// Create a deployment
	deploy := s.createScalableDeployment(t, "hpa-test", 2)
	s.framework.CreateDeployment(deploy)

	// Wait for deployment to be ready
	s.framework.WaitForDeploymentReady(deploy.Name, 5*time.Minute)

	// Create HPA
	hpa := &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{
			Name: "hpa-test",
		},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{
				APIVersion: "apps/v1",
				Kind:       "Deployment",
				Name:       deploy.Name,
			},
			MinReplicas: func() *int32 { i := int32(2); return &i }(),
			MaxReplicas: 10,
			Metrics: []autoscalingv2.MetricSpec{
				{
					Type: autoscalingv2.ResourceMetricSourceType,
					Resource: &autoscalingv2.ResourceMetricSource{
						Name: corev1.ResourceCPU,
						Target: autoscalingv2.MetricTarget{
							Type:               autoscalingv2.UtilizationMetricType,
							AverageUtilization: func() *int32 { i := int32(50); return &i }(),
						},
					},
				},
			},
		},
	}

	_, err := s.framework.ClientSet.AutoscalingV2().HorizontalPodAutoscalers(s.framework.Namespace).Create(ctx, hpa, metav1.CreateOptions{})
	require.NoError(t, err)

	s.framework.Logf("Created HPA for deployment")

	// Wait for HPA to become active
	s.waitForHPAActive(t, hpa.Name, 2*time.Minute)

	// Create load generator
	s.createLoadGenerator(t, deploy.Name, 5*time.Minute)

	// Wait for scaling to occur
	s.waitForScaleUp(t, deploy.Name, 4, 5*time.Minute)

	s.framework.Logf("HPA scaling test completed")
}

// TestClusterAutoscaling tests cluster autoscaling with Karpenter
func (s *ScalingTestSuite) TestClusterAutoscaling(t *testing.T) {
	t.Skip("Cluster autoscaling test - requires cloud provider setup")

	s.framework.Logf("Testing cluster autoscaling")

	// Create a job that requires more resources than available
	job := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "autoscale-job",
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:    "test-container",
					Image:   "busybox:latest",
					Command: []string{"/bin/sh", "-c", "echo 'Cluster autoscaling test' && sleep 30"},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							"nvidia.com/gpu": e2e.ParseResourceQuantity("8"),
						},
					},
				},
			},
		},
	}

	s.framework.CreatePod(job)

	// In a real cluster, this would trigger cluster autoscaler/Karpenter
	// to provision new nodes

	s.framework.Logf("Cluster autoscaling test completed")
}

// TestJobQueueDepth tests queue depth and job batching
func (s *ScalingTestSuite) TestJobQueueDepth(t *testing.T) {
	ctx := context.Background()

	s.framework.Logf("Testing job queue depth")

	// Submit multiple jobs to test queue management
	const numJobs = 10

	for i := 0; i < numJobs; i++ {
		job := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: fmt.Sprintf("queue-job-%d", i),
			},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever,
				Containers: []corev1.Container{
					{
						Name:    "test-container",
						Image:   "busybox:latest",
						Command: []string{"/bin/sh", "-c", fmt.Sprintf("echo 'Job %d' && sleep 10", i)},
					},
				},
			},
		}

		s.framework.CreatePod(job)
	}

	// Monitor queue behavior
	initialPods, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(ctx, metav1.ListOptions{})
	require.NoError(t, err)

	s.framework.Logf("Submitted %d jobs, %d pods created", numJobs, len(initialPods.Items))

	// Wait for some jobs to complete
	time.Sleep(15 * time.Second)

	runningPods, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(ctx, metav1.ListOptions{})
	require.NoError(t, err)

	var running, completed, pending int
	for _, pod := range runningPods.Items {
		switch pod.Status.Phase {
		case corev1.PodRunning:
			running++
		case corev1.PodSucceeded:
			completed++
		case corev1.PodPending:
			pending++
		}
	}

	s.framework.Logf("Pod status: Running=%d, Completed=%d, Pending=%d", running, completed, pending)

	s.framework.Logf("Job queue depth test completed")
}

// TestElasticScaling tests elastic scaling with variable workloads
func (s *ScalingTestSuite) TestElasticScaling(t *testing.T) {
	s.framework.Logf("Testing elastic scaling")

	// Create deployment with variable load
	deploy := s.createScalableDeployment(t, "elastic-test", 1)
	s.framework.CreateDeployment(deploy)

	s.framework.WaitForDeploymentReady(deploy.Name, 5*time.Minute)

	// Phase 1: Low load (1 replica)
	s.framework.Logf("Phase 1: Low load")
	time.Sleep(10 * time.Second)

	// Phase 2: Scale up to 3 replicas
	s.framework.Logf("Phase 2: Scaling up")
	s.scaleDeployment(t, deploy.Name, 3)
	s.framework.WaitForDeploymentReady(deploy.Name, 5*time.Minute)

	// Phase 3: Scale down to 2 replicas
	s.framework.Logf("Phase 3: Scaling down")
	s.scaleDeployment(t, deploy.Name, 2)
	s.framework.WaitForDeploymentReady(deploy.Name, 5*time.Minute)

	// Phase 4: Scale up to 5 replicas
	s.framework.Logf("Phase 4: Scaling up again")
	s.scaleDeployment(t, deploy.Name, 5)
	s.framework.WaitForDeploymentReady(deploy.Name, 5*time.Minute)

	s.framework.Logf("Elastic scaling test completed")
}

// TestPredictiveScaling tests predictive scaling based on patterns
func (s *ScalingTestSuite) TestPredictiveScaling(t *testing.T) {
	t.Skip("Predictive scaling test - requires historical data")

	s.framework.Logf("Testing predictive scaling")

	// This would test the system's ability to predict scaling needs
	// based on historical patterns

	s.framework.Logf("Predictive scaling test completed")
}

// TestMultiRegionalScaling tests multi-cluster scaling across regions
func (s *ScalingTestSuite) TestMultiRegionalScaling(t *testing.T) {
	t.Skip("Multi-regional scaling test - requires multi-cluster setup")

	s.framework.Logf("Testing multi-regional scaling")

	// This would test scaling across multiple clusters in different regions

	s.framework.Logf("Multi-regional scaling test completed")
}

// TestScalingWithGPUTests tests scaling behavior with GPU workloads
func (s *ScalingTestSuite) TestScalingWithGPUTests(t *testing.T) {
	s.framework.Logf("Testing scaling with GPU workloads")

	availableGPUs := s.framework.GetAvailableGPUs()
	if availableGPUs == 0 {
		t.Skip("No GPUs available in cluster")
	}

	s.framework.Logf("Available GPUs: %d", availableGPUs)

	// Create GPU-intensive deployment
	deploy := s.createGPUDeployment(t, "gpu-scaling-test", 2)
	s.framework.CreateDeployment(deploy)

	s.framework.WaitForDeploymentReady(deploy.Name, 5*time.Minute)

	// Verify GPU allocation
	pods, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(context.Background(), metav1.ListOptions{})
	require.NoError(t, err)

	for _, pod := range pods.Items {
		if len(pod.Spec.Containers) > 0 {
			gpuRequest := pod.Spec.Containers[0].Resources.Requests["nvidia.com/gpu"]
			s.framework.Logf("Pod %s GPU request: %s", pod.Name, gpuRequest.String())
		}
	}

	s.framework.Logf("GPU scaling test completed")
}

// TestScalingLimits tests scaling limits and constraints
func (s *ScalingTestSuite) TestScalingLimits(t *testing.T) {
	ctx := context.Background()

	s.framework.Logf("Testing scaling limits")

	// Create deployment with max replicas
	deploy := s.createScalableDeployment(t, "limits-test", 1)
	s.framework.CreateDeployment(deploy)

	// Create HPA with aggressive scaling
	hpa := &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{
			Name: "limits-hpa",
		},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{
				APIVersion: "apps/v1",
				Kind:       "Deployment",
				Name:       deploy.Name,
			},
			MinReplicas: func() *int32 { i := int32(1); return &i }(),
			MaxReplicas: 5,
			Metrics: []autoscalingv2.MetricSpec{
				{
					Type: autoscalingv2.ResourceMetricSourceType,
					Resource: &autoscalingv2.ResourceMetricSource{
						Name: corev1.ResourceCPU,
						Target: autoscalingv2.MetricTarget{
							Type:               autoscalingv2.UtilizationMetricType,
							AverageUtilization: func() *int32 { i := int32(20); return &i }(),
						},
					},
				},
			},
		},
	}

	_, err := s.framework.ClientSet.AutoscalingV2().HorizontalPodAutoscalers(s.framework.Namespace).Create(ctx, hpa, metav1.CreateOptions{})
	require.NoError(t, err)

	// Verify HPA respects max replicas
	s.waitForScaleUp(t, deploy.Name, 3, 5*time.Minute)

	// Check that it doesn't exceed max
	finalDeploy, err := s.framework.ClientSet.AppsV1().Deployments(s.framework.Namespace).Get(ctx, deploy.Name, metav1.GetOptions{})
	require.NoError(t, err)
	assert.LessOrEqual(t, *finalDeploy.Spec.Replicas, int32(5))

	s.framework.Logf("Scaling limits test completed")
}

// TestScaleToZero tests scale-to-zero functionality
func (s *ScalingTestSuite) TestScaleToZero(t *testing.T) {
	s.framework.Logf("Testing scale-to-zero")

	// Create deployment
	deploy := s.createScalableDeployment(t, "scale-zero-test", 2)
	s.framework.CreateDeployment(deploy)

	s.framework.WaitForDeploymentReady(deploy.Name, 5*time.Minute)

	// Scale to zero
	s.scaleDeployment(t, deploy.Name, 0)

	// Wait for replicas to be zero
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	err := e2e.Retry(ctx, 5*time.Second, func(ctx context.Context) error {
		deploy, err := s.framework.ClientSet.AppsV1().Deployments(s.framework.Namespace).Get(ctx, deploy.Name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		if deploy.Status.ReadyReplicas == 0 {
			return nil
		}
		return fmt.Errorf("waiting for replicas to reach 0")
	}, nil)

	require.NoError(t, err)

	// Scale back up
	s.scaleDeployment(t, deploy.Name, 2)
	s.framework.WaitForDeploymentReady(deploy.Name, 5*time.Minute)

	s.framework.Logf("Scale-to-zero test completed")
}

// Helper functions

func (s *ScalingTestSuite) createScalableDeployment(t *testing.T, name string, replicas int32) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				"app": name,
				"test": "e2e",
			},
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app": name,
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app": name,
					},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:  "app",
							Image: "nginx:latest",
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    e2e.ParseResourceQuantity("100m"),
									corev1.ResourceMemory: e2e.ParseResourceQuantity("128Mi"),
								},
							},
						},
					},
				},
			},
		},
	}
}

func (s *ScalingTestSuite) createGPUDeployment(t *testing.T, name string, replicas int32) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app": name,
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app": name,
					},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:  "gpu-app",
							Image: "nvidia/cuda:latest",
							Command: []string{"/bin/sh", "-c", "nvidia-smi && sleep 10"},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									"nvidia.com/gpu": e2e.ParseResourceQuantity("1"),
								},
							},
						},
					},
				},
			},
		},
	}
}

func (s *ScalingTestSuite) createLoadGenerator(t *testing.T, target string, duration time.Duration) {
	loadPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "load-generator",
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Containers: []corev1.Container{
				{
					Name:    "loader",
					Image:   "busybox:latest",
					Command: []string{"/bin/sh", "-c"},
					Args:    []string{fmt.Sprintf("for i in $(seq 1 100); do wget -q -O- http://%s || true; done && sleep %d", target, int(duration.Seconds()))},
				},
			},
		},
	}

	s.framework.CreatePod(loadPod)
}

func (s *ScalingTestSuite) scaleDeployment(t *testing.T, name string, replicas int32) {
	ctx := context.Background()

	deploy, err := s.framework.ClientSet.AppsV1().Deployments(s.framework.Namespace).Get(ctx, name, metav1.GetOptions{})
	require.NoError(t, err)

	deploy.Spec.Replicas = &replicas
	_, err = s.framework.ClientSet.AppsV1().Deployments(s.framework.Namespace).Update(ctx, deploy, metav1.UpdateOptions{})
	require.NoError(t, err)

	s.framework.Logf("Scaled deployment %s to %d replicas", name, replicas)
}

func (s *ScalingTestSuite) waitForHPAActive(t *testing.T, name string, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	err := e2e.Retry(ctx, 5*time.Second, func(ctx context.Context) error {
		hpa, err := s.framework.ClientSet.AutoscalingV2().HorizontalPodAutoscalers(s.framework.Namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}

		if hpa.Status.DesiredReplicas > 0 {
			return nil
		}
		return fmt.Errorf("HPA not active yet")
	}, nil)

	require.NoError(t, err)
}

func (s *ScalingTestSuite) waitForScaleUp(t *testing.T, name string, minReplicas int, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	err := e2e.Retry(ctx, 10*time.Second, func(ctx context.Context) error {
		deploy, err := s.framework.ClientSet.AppsV1().Deployments(s.framework.Namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}

		if deploy.Status.ReadyReplicas >= int32(minReplicas) {
			return nil
		}
		return fmt.Errorf("waiting for scale-up to %d replicas (current: %d)", minReplicas, deploy.Status.ReadyReplicas)
	}, nil)

	require.NoError(t, err)
}
