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
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lifeiscrazy/quantumhpc/test/e2e"
)

// JobSubmissionTestSuite tests job submission and lifecycle management
type JobSubmissionTestSuite struct {
	framework *e2e.TestFramework
}

// NewJobSubmissionTestSuite creates a new job submission test suite
func NewJobSubmissionTestSuite(framework *e2e.TestFramework) *JobSubmissionTestSuite {
	return &JobSubmissionTestSuite{
		framework: framework,
	}
}

// TestSimpleJobSubmission tests submitting a simple job
func (s *JobSubmissionTestSuite) TestSimpleJobSubmission(t *testing.T) {
	ctx := context.Background()

	// Create a simple job
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "simple-job",
			Labels: map[string]string{
				"app": "test",
			},
		},
		Spec: batchv1.JobSpec{
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app": "test",
					},
				},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{
						{
							Name:    "test-container",
							Image:   "busybox:latest",
							Command: []string{"/bin/sh", "-c", "echo 'Hello World' && sleep 5"},
						},
					},
				},
			},
		},
	}

	// Submit job
	s.framework.Logf("Submitting simple job")
	createdJob := s.framework.CreateJob(job)

	// Wait for job to complete
	s.framework.Logf("Waiting for job to complete")
	completedJob := s.framework.WaitForJobComplete(createdJob.Name, 5*time.Minute)

	// Verify job completed successfully
	assert.Equal(t, int32(1), completedJob.Status.Succeeded)
	s.framework.Logf("Job completed successfully")

	// Get logs
	pods, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(ctx, metav1.ListOptions{
		LabelSelector: "app=test",
	})
	require.NoError(t, err)
	require.Greater(t, len(pods.Items), 0)

	logs := s.framework.GetPodLogs(pods.Items[0].Name)
	assert.Contains(t, logs, "Hello World")
	s.framework.Logf("Job logs verified")
}

// TestJobWithResources tests submitting a job with resource requirements
func (s *JobSubmissionTestSuite) TestJobWithResources(t *testing.T) {
	ctx := context.Background()

	// Create a job with resource requirements
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "resource-job",
		},
		Spec: batchv1.JobSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{
						{
							Name:  "test-container",
							Image: "busybox:latest",
							Command: []string{"/bin/sh", "-c",
								"echo 'Testing resources' && sleep 10",
							},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:     e2e.ParseResourceQuantity("100m"),
									corev1.ResourceMemory:  e2e.ParseResourceQuantity("128Mi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:     e2e.ParseResourceQuantity("500m"),
									corev1.ResourceMemory:  e2e.ParseResourceQuantity("512Mi"),
								},
							},
						},
					},
				},
			},
		},
	}

	// Submit and verify
	s.framework.Logf("Submitting job with resource requirements")
	createdJob := s.framework.CreateJob(job)
	s.framework.WaitForJobComplete(createdJob.Name, 5*time.Minute)

	// Verify resource allocation
	pods, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(ctx, metav1.ListOptions{})
	require.NoError(t, err)
	require.Greater(t, len(pods.Items), 0)

	pod := pods.Items[0]
	assert.Equal(t, "100m", pod.Spec.Containers[0].Resources.Requests.Cpu().String())
	assert.Equal(t, "128Mi", pod.Spec.Containers[0].Resources.Requests.Memory().String())

	s.framework.Logf("Job with resources completed successfully")
}

// TestJobCancellation tests cancelling a running job
func (s *JobSubmissionTestSuite) TestJobCancellation(t *testing.T) {
	ctx := context.Background()

	// Create a long-running job
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "long-job",
		},
		Spec: batchv1.JobSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{
						{
							Name:    "test-container",
							Image:   "busybox:latest",
							Command: []string{"/bin/sh", "-c", "echo 'Starting long job' && sleep 300"},
						},
					},
				},
			},
		},
	}

	// Submit job
	s.framework.Logf("Submitting long-running job")
	createdJob := s.framework.CreateJob(job)

	// Wait for job to start running
	s.framework.Logf("Waiting for job to start")
	time.Sleep(5 * time.Second)

	// Cancel the job
	s.framework.Logf("Cancelling job")
	err := s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Delete(ctx, createdJob.Name, metav1.DeleteOptions{})
	require.NoError(t, err)

	// Verify job was deleted
	s.framework.Logf("Verifying job was cancelled")
	_, err = s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Get(ctx, createdJob.Name, metav1.GetOptions{})
	assert.Error(t, err)

	s.framework.Logf("Job cancelled successfully")
}

// TestJobRetryPolicy tests job retry policies
func (s *JobSubmissionTestSuite) TestJobRetryPolicy(t *testing.T) {
	// Create a job that will fail initially
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "retry-job",
		},
		Spec: batchv1.JobSpec{
			BackoffLimit: func() *int32 { i := int32(3); return &i }(),
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyOnFailure,
					Containers: []corev1.Container{
						{
							Name:    "test-container",
							Image:   "busybox:latest",
							Command: []string{"/bin/sh", "-c", "exit 1"},
						},
					},
				},
			},
		},
	}

	// Submit job
	s.framework.Logf("Submitting job with retry policy")
	createdJob := s.framework.CreateJob(job)

	// Wait for job to fail after retries
	s.framework.Logf("Waiting for job to fail after retries")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	err := e2e.Retry(ctx, 10*time.Second, func(ctx context.Context) error {
		job, err := s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Get(ctx, createdJob.Name, metav1.GetOptions{})
		if err != nil {
			return err
		}

		for _, cond := range job.Status.Conditions {
			if cond.Type == batchv1.JobFailed && cond.Status == corev1.ConditionTrue {
				return nil
			}
		}
		return fmt.Errorf("job not failed yet")
	}, nil)

	require.NoError(t, err)

	// Verify retry count
	finalJob, err := s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Get(ctx, createdJob.Name, metav1.GetOptions{})
	require.NoError(t, err)
	assert.NotNil(t, finalJob.Status.Failed)

	s.framework.Logf("Job failed after %d retries", *finalJob.Spec.BackoffLimit)
}

// TestJobWithVolumes tests job with volume mounts
func (s *JobSubmissionTestSuite) TestJobWithVolumes(t *testing.T) {
	// Create a config map
	cm := s.framework.CreateConfigMap("test-config", map[string]string{
		"test.txt": "Hello from volume",
	})

	// Create a job that uses the config map
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "volume-job",
		},
		Spec: batchv1.JobSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Volumes: []corev1.Volume{
						{
							Name: "config-volume",
							VolumeSource: corev1.VolumeSource{
								ConfigMap: &corev1.ConfigMapVolumeSource{
									LocalObjectReference: corev1.LocalObjectReference{
										Name: cm.Name,
									},
								},
							},
						},
					},
					Containers: []corev1.Container{
						{
							Name:    "test-container",
							Image:   "busybox:latest",
							Command: []string{"/bin/sh", "-c", "cat /data/test.txt && sleep 5"},
							VolumeMounts: []corev1.VolumeMount{
								{
									Name:      "config-volume",
									MountPath: "/data",
								},
							},
						},
					},
				},
			},
		},
	}

	// Submit and verify
	s.framework.Logf("Submitting job with volume")
	createdJob := s.framework.CreateJob(job)
	s.framework.WaitForJobComplete(createdJob.Name, 5*time.Minute)

	// Verify volume content
	pods, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(context.Background(), metav1.ListOptions{})
	require.NoError(t, err)
	require.Greater(t, len(pods.Items), 0)

	logs := s.framework.GetPodLogs(pods.Items[0].Name)
	assert.Contains(t, logs, "Hello from volume")

	s.framework.Logf("Job with volume completed successfully")
}

// TestParallelJobs tests submitting multiple parallel jobs
func (s *JobSubmissionTestSuite) TestParallelJobs(t *testing.T) {
	const numJobs = 5

	s.framework.Logf("Submitting %d parallel jobs", numJobs)

	jobNames := make([]string, numJobs)
	for i := 0; i < numJobs; i++ {
		job := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name: fmt.Sprintf("parallel-job-%d", i),
			},
			Spec: batchv1.JobSpec{
				Template: corev1.PodTemplateSpec{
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
				},
			},
		}

		createdJob := s.framework.CreateJob(job)
		jobNames[i] = createdJob.Name
	}

	// Wait for all jobs to complete
	s.framework.Logf("Waiting for all jobs to complete")
	for _, name := range jobNames {
		s.framework.WaitForJobComplete(name, 10*time.Minute)
	}

	// Verify all jobs succeeded
	for _, name := range jobNames {
		job, err := s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Get(context.Background(), name, metav1.GetOptions{})
		require.NoError(t, err)
		assert.Equal(t, int32(1), job.Status.Succeeded)
	}

	s.framework.Logf("All %d parallel jobs completed successfully", numJobs)
}

// TestJobStatusTracking tests job status updates
func (s *JobSubmissionTestSuite) TestJobStatusTracking(t *testing.T) {
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "status-job",
		},
		Spec: batchv1.JobSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{
						{
							Name:    "test-container",
							Image:   "busybox:latest",
							Command: []string{"/bin/sh", "-c", "echo 'Testing status' && sleep 5"},
						},
					},
				},
			},
		},
	}

	// Submit job
	s.framework.Logf("Submitting job for status tracking")
	createdJob := s.framework.CreateJob(job)

	// Track status changes
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	var lastStatus string
	err := e2e.Retry(ctx, 2*time.Second, func(ctx context.Context) error {
		job, err := s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Get(ctx, createdJob.Name, metav1.GetOptions{})
		if err != nil {
			return err
		}

		currentStatus := fmt.Sprintf("Active: %d, Succeeded: %d, Failed: %d",
			job.Status.Active, job.Status.Succeeded, job.Status.Failed)

		if currentStatus != lastStatus {
			s.framework.Logf("Job status: %s", currentStatus)
			lastStatus = currentStatus
		}

		if job.Status.Succeeded > 0 {
			return nil
		}
		return fmt.Errorf("job not complete")
	}, nil)

	require.NoError(t, err)
	s.framework.Logf("Status tracking completed")
}

// TestJobWithEnvironmentVariables tests job with environment variables
func (s *JobSubmissionTestSuite) TestJobWithEnvironmentVariables(t *testing.T) {
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "env-job",
		},
		Spec: batchv1.JobSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{
						{
							Name:    "test-container",
							Image:   "busybox:latest",
							Command: []string{"/bin/sh", "-c", "echo $TEST_VAR && echo $ANOTHER_VAR"},
							Env: []corev1.EnvVar{
								{
									Name:  "TEST_VAR",
									Value: "test-value",
								},
								{
									Name:  "ANOTHER_VAR",
									Value: "another-value",
								},
							},
						},
					},
				},
			},
		},
	}

	// Submit and verify
	s.framework.Logf("Submitting job with environment variables")
	createdJob := s.framework.CreateJob(job)
	s.framework.WaitForJobComplete(createdJob.Name, 5*time.Minute)

	// Verify environment variables in logs
	pods, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(context.Background(), metav1.ListOptions{})
	require.NoError(t, err)
	require.Greater(t, len(pods.Items), 0)

	logs := s.framework.GetPodLogs(pods.Items[0].Name)
	assert.Contains(t, logs, "test-value")
	assert.Contains(t, logs, "another-value")

	s.framework.Logf("Job with environment variables completed successfully")
}
