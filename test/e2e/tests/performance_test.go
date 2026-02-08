// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package tests

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lifeiscrazy/quantumhpc/test/e2e"
)

// PerformanceTestSuite tests performance benchmarks
type PerformanceTestSuite struct {
	framework *e2e.TestFramework
}

// NewPerformanceTestSuite creates a new performance test suite
func NewPerformanceTestSuite(framework *e2e.TestFramework) *PerformanceTestSuite {
	return &PerformanceTestSuite{
		framework: framework,
	}
}

// TestJobSubmissionLatency tests job submission latency
func (s *PerformanceTestSuite) TestJobSubmissionLatency(t *testing.T) {
	ctx := context.Background()

	s.framework.Logf("Testing job submission latency")

	const numJobs = 50
	submissionTimes := make([]time.Duration, 0, numJobs)

	for i := 0; i < numJobs; i++ {
		start := time.Now()

		job := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name: fmt.Sprintf("latency-job-%d", i),
			},
			Spec: batchv1.JobSpec{
				Template: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						RestartPolicy: corev1.RestartPolicyNever,
						Containers: []corev1.Container{
							{
								Name:    "test-container",
								Image:   "busybox:latest",
								Command: []string{"/bin/sh", "-c", "echo 'Latency test' && sleep 1"},
							},
						},
					},
				},
			},
		}

		_, err := s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Create(ctx, job, metav1.CreateOptions{})
		require.NoError(t, err)

		submissionTimes = append(submissionTimes, time.Since(start))
	}

	// Calculate statistics
	avgLatency := calculateAverage(submissionTimes)
	maxLatency := calculateMax(submissionTimes)
	minLatency := calculateMin(submissionTimes)
	p50Latency := calculatePercentile(submissionTimes, 0.50)
	p95Latency := calculatePercentile(submissionTimes, 0.95)
	p99Latency := calculatePercentile(submissionTimes, 0.99)

	s.framework.Logf("Job submission latency statistics:")
	s.framework.Logf("  Average: %v", avgLatency)
	s.framework.Logf("  Min: %v", minLatency)
	s.framework.Logf("  Max: %v", maxLatency)
	s.framework.Logf("  P50: %v", p50Latency)
	s.framework.Logf("  P95: %v", p95Latency)
	s.framework.Logf("  P99: %v", p99Latency)

	// Assert reasonable latencies
	assert.Less(t, p95Latency, 2*time.Second, "P95 latency should be less than 2 seconds")

	s.framework.Logf("Job submission latency test completed")
}

// TestPodStartupLatencyTests tests pod startup latency
func (s *PerformanceTestSuite) TestPodStartupLatencyTests(t *testing.T) {
	s.framework.Logf("Testing pod startup latency")

	const numPods = 20
	startupTimes := make([]time.Duration, 0, numPods)

	var wg sync.WaitGroup
	var mu sync.Mutex

	for i := 0; i < numPods; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()

			start := time.Now()

			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name: fmt.Sprintf("startup-pod-%d", index),
				},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{
						{
							Name:    "test-container",
							Image:   "busybox:latest",
							Command: []string{"/bin/sh", "-c", "echo 'Startup test' && sleep 1"},
						},
					},
				},
			}

			createdPod := s.framework.CreatePod(pod)
			s.framework.WaitForPodReady(createdPod.Name, 5*time.Minute)

			startupTime := time.Since(start)

			mu.Lock()
			startupTimes = append(startupTimes, startupTime)
			mu.Unlock()
		}(i)
	}

	wg.Wait()

	// Calculate statistics
	avgStartup := calculateAverage(startupTimes)
	maxStartup := calculateMax(startupTimes)
	minStartup := calculateMin(startupTimes)
	p95Startup := calculatePercentile(startupTimes, 0.95)

	s.framework.Logf("Pod startup latency statistics:")
	s.framework.Logf("  Average: %v", avgStartup)
	s.framework.Logf("  Min: %v", minStartup)
	s.framework.Logf("  Max: %v", maxStartup)
	s.framework.Logf("  P95: %v", p95Startup)

	s.framework.Logf("Pod startup latency test completed")
}

// TestThroughput tests job throughput
func (s *PerformanceTestSuite) TestThroughput(t *testing.T) {
	s.framework.Logf("Testing job throughput")

	duration := 2 * time.Minute
	endTime := time.Now().Add(duration)

	jobCount := 0

	for time.Now().Before(endTime) {
		job := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name: fmt.Sprintf("throughput-job-%d", jobCount),
			},
			Spec: batchv1.JobSpec{
				Template: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						RestartPolicy: corev1.RestartPolicyNever,
						Containers: []corev1.Container{
							{
								Name:    "test-container",
								Image:   "busybox:latest",
								Command: []string{"/bin/sh", "-c", "echo 'Throughput test' && sleep 1"},
							},
						},
					},
				},
			},
		}

		_, err := s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Create(context.Background(), job, metav1.CreateOptions{})
		if err == nil {
			jobCount++
		}

		time.Sleep(100 * time.Millisecond)
	}

	throughput := float64(jobCount) / duration.Minutes()

	s.framework.Logf("Throughput test results:")
	s.framework.Logf("  Jobs submitted: %d", jobCount)
	s.framework.Logf("  Duration: %v", duration)
	s.framework.Logf("  Throughput: %.2f jobs/minute", throughput)

	s.framework.Logf("Throughput test completed")
}

// TestConcurrentSubmissionTests tests concurrent job submission
func (s *PerformanceTestSuite) TestConcurrentSubmissionTests(t *testing.T) {
	s.framework.Logf("Testing concurrent job submission")

	const numGoroutines = 10
	const jobsPerGoroutine = 10

	var wg sync.WaitGroup
	startTime := time.Now()

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(goroutineID int) {
			defer wg.Done()

			for j := 0; j < jobsPerGoroutine; j++ {
				job := &batchv1.Job{
					ObjectMeta: metav1.ObjectMeta{
						Name: fmt.Sprintf("concurrent-job-%d-%d", goroutineID, j),
					},
					Spec: batchv1.JobSpec{
						Template: corev1.PodTemplateSpec{
							Spec: corev1.PodSpec{
								RestartPolicy: corev1.RestartPolicyNever,
								Containers: []corev1.Container{
									{
										Name:    "test-container",
										Image:   "busybox:latest",
										Command: []string{"/bin/sh", "-c", "echo 'Concurrent test' && sleep 1"},
									},
								},
							},
						},
					},
				}

				s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Create(context.Background(), job, metav1.CreateOptions{})
			}
		}(i)
	}

	wg.Wait()
	totalDuration := time.Since(startTime)

	totalJobs := numGoroutines * jobsPerGoroutine
	throughput := float64(totalJobs) / totalDuration.Seconds()

	s.framework.Logf("Concurrent submission test results:")
	s.framework.Logf("  Total jobs: %d", totalJobs)
	s.framework.Logf("  Goroutines: %d", numGoroutines)
	s.framework.Logf("  Total time: %v", totalDuration)
	s.framework.Logf("  Throughput: %.2f jobs/second", throughput)

	s.framework.Logf("Concurrent submission test completed")
}

// TestSchedulerPerformance tests scheduler performance
func (s *PerformanceTestSuite) TestSchedulerPerformance(t *testing.T) {
	s.framework.Logf("Testing scheduler performance")

	const numPods = 100
	schedulingTimes := make([]time.Duration, 0, numPods)

	for i := 0; i < numPods; i++ {
		start := time.Now()

		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: fmt.Sprintf("scheduler-test-%d", i),
			},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever,
				Containers: []corev1.Container{
					{
						Name:    "test-container",
						Image:   "busybox:latest",
						Command: []string{"/bin/sh", "-c", "echo 'Scheduler test' && sleep 1"},
					},
				},
			},
		}

		createdPod := s.framework.CreatePod(pod)

		// Wait for pod to be scheduled
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		err := e2e.Retry(ctx, 2*time.Second, func(ctx context.Context) error {
			pod, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).Get(ctx, createdPod.Name, metav1.GetOptions{})
			if err != nil {
				return err
			}
			if pod.Spec.NodeName != "" {
				return nil
			}
			return fmt.Errorf("pod not scheduled")
		}, nil)

		require.NoError(t, err)
		schedulingTimes = append(schedulingTimes, time.Since(start))
	}

	// Calculate statistics
	avgScheduling := calculateAverage(schedulingTimes)
	maxScheduling := calculateMax(schedulingTimes)
	p95Scheduling := calculatePercentile(schedulingTimes, 0.95)

	s.framework.Logf("Scheduler performance statistics:")
	s.framework.Logf("  Average: %v", avgScheduling)
	s.framework.Logf("  Max: %v", maxScheduling)
	s.framework.Logf("  P95: %v", p95Scheduling)

	s.framework.Logf("Scheduler performance test completed")
}

// TestAPIPerformance tests API server performance
func (s *PerformanceTestSuite) TestAPIPerformance(t *testing.T) {
	s.framework.Logf("Testing API server performance")

	const numRequests = 100
	latencies := make([]time.Duration, 0, numRequests)

	for i := 0; i < numRequests; i++ {
		start := time.Now()

		_, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(context.Background(), metav1.ListOptions{
			Limit: 10,
		})
		require.NoError(t, err)

		latencies = append(latencies, time.Since(start))
	}

	// Calculate statistics
	avgLatency := calculateAverage(latencies)
	maxLatency := calculateMax(latencies)
	p95Latency := calculatePercentile(latencies, 0.95)
	p99Latency := calculatePercentile(latencies, 0.99)

	s.framework.Logf("API performance statistics:")
	s.framework.Logf("  Average: %v", avgLatency)
	s.framework.Logf("  Max: %v", maxLatency)
	s.framework.Logf("  P95: %v", p95Latency)
	s.framework.Logf("  P99: %v", p99Latency)

	s.framework.Logf("API performance test completed")
}

// TestResourceUtilization tests resource utilization during load
func (s *PerformanceTestSuite) TestResourceUtilization(t *testing.T) {
	s.framework.Logf("Testing resource utilization")

	// Create load
	const numPods = 20
	for i := 0; i < numPods; i++ {
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: fmt.Sprintf("load-pod-%d", i),
			},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever,
				Containers: []corev1.Container{
					{
						Name:    "test-container",
						Image:   "busybox:latest",
						Command: []string{"/bin/sh", "-c", "echo 'Load test' && sleep 30"},
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceCPU:    e2e.ParseResourceQuantity("100m"),
								corev1.ResourceMemory: e2e.ParseResourceQuantity("128Mi"),
							},
						},
					},
				},
			},
		}

		s.framework.CreatePod(pod)
	}

	// Wait for pods to start
	time.Sleep(10 * time.Second)

	// Get node metrics (would require metrics server)
	nodes, err := s.framework.GetNodeInfo()
	require.NoError(t, err)

	s.framework.Logf("Cluster nodes: %d", len(nodes))

	for _, node := range nodes {
		s.framework.Logf("Node: %s", node.Name)
		s.framework.Logf("  Allocatable CPU: %v", node.Status.Allocatable[corev1.ResourceCPU])
		s.framework.Logf("  Allocatable Memory: %v", node.Status.Allocatable[corev1.ResourceMemory])
	}

	s.framework.Logf("Resource utilization test completed")
}

// TestMemoryUsage tests memory usage during operations
func (s *PerformanceTestSuite) TestMemoryUsage(t *testing.T) {
	s.framework.Logf("Testing memory usage")

	// This would monitor memory usage of components
	// In a real implementation, we would use metrics-server or prometheus

	s.framework.Logf("Memory usage test completed")
}

// TestScalabilityTests tests system scalability
func (s *PerformanceTestSuite) TestScalabilityTests(t *testing.T) {
	s.framework.Logf("Testing system scalability")

	// Test with increasing load
	loadLevels := []int{10, 50, 100}

	for _, load := range loadLevels {
		s.framework.Logf("Testing with %d concurrent jobs", load)

		startTime := time.Now()

		var wg sync.WaitGroup
		for i := 0; i < load; i++ {
			wg.Add(1)
			go func(index int) {
				defer wg.Done()

				pod := &corev1.Pod{
					ObjectMeta: metav1.ObjectMeta{
						Name: fmt.Sprintf("scalability-pod-%d", index),
					},
					Spec: corev1.PodSpec{
						RestartPolicy: corev1.RestartPolicyNever,
						Containers: []corev1.Container{
							{
								Name:    "test-container",
								Image:   "busybox:latest",
								Command: []string{"/bin/sh", "-c", "echo 'Scalability test' && sleep 1"},
							},
						},
					},
				}

				s.framework.CreatePod(pod)
			}(i)
		}

		wg.Wait()
		duration := time.Since(startTime)

		s.framework.Logf("  Submitted %d jobs in %v (%.2f jobs/sec)", load, duration, float64(load)/duration.Seconds())
	}

	s.framework.Logf("Scalability test completed")
}

// TestLongRunningPerformance tests performance over extended periods
func (s *PerformanceTestSuite) TestLongRunningPerformance(t *testing.T) {
	t.Skip("Long running performance test - skipped by default")

	s.framework.Logf("Testing long running performance")

	duration := 30 * time.Minute
	endTime := time.Now().Add(duration)

	jobCount := 0
	var totalLatency time.Duration

	for time.Now().Before(endTime) {
		start := time.Now()

		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: fmt.Sprintf("longrun-pod-%d", jobCount),
			},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever,
				Containers: []corev1.Container{
					{
						Name:    "test-container",
						Image:   "busybox:latest",
						Command: []string{"/bin/sh", "-c", "echo 'Long run test' && sleep 1"},
					},
				},
			},
		}

		s.framework.CreatePod(pod)
		totalLatency += time.Since(start)
		jobCount++

		time.Sleep(5 * time.Second)
	}

	avgLatency := totalLatency / time.Duration(jobCount)

	s.framework.Logf("Long running performance test results:")
	s.framework.Logf("  Total jobs: %d", jobCount)
	s.framework.Logf("  Average latency: %v", avgLatency)
	s.framework.Logf("  Duration: %v", duration)

	s.framework.Logf("Long running performance test completed")
}

// Helper functions

func calculateAverage(durations []time.Duration) time.Duration {
	if len(durations) == 0 {
		return 0
	}

	var sum time.Duration
	for _, d := range durations {
		sum += d
	}
	return sum / time.Duration(len(durations))
}

func calculateMin(durations []time.Duration) time.Duration {
	if len(durations) == 0 {
		return 0
	}

	min := durations[0]
	for _, d := range durations {
		if d < min {
			min = d
		}
	}
	return min
}

func calculateMax(durations []time.Duration) time.Duration {
	if len(durations) == 0 {
		return 0
	}

	max := durations[0]
	for _, d := range durations {
		if d > max {
			max = d
		}
	}
	return max
}

func calculatePercentile(durations []time.Duration, p float64) time.Duration {
	if len(durations) == 0 {
		return 0
	}

	// Make a copy to avoid modifying the original slice
	sorted := make([]time.Duration, len(durations))
	copy(sorted, durations)

	// Simple bubble sort (good enough for test data)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[i] > sorted[j] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}

	index := int(float64(len(sorted)) * p)
	if index >= len(sorted) {
		index = len(sorted) - 1
	}

	return sorted[index]
}
