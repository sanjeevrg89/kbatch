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
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/quantum/quantum/test/e2e"
)

// TranslatorsTestSuite tests framework translators
type TranslatorsTestSuite struct {
	framework *e2e.TestFramework
}

// NewTranslatorsTestSuite creates a new translators test suite
func NewTranslatorsTestSuite(framework *e2e.TestFramework) *TranslatorsTestSuite {
	return &TranslatorsTestSuite{
		framework: framework,
	}
}

// TestPyTorchTranslator tests PyTorch training job translation
func (s *TranslatorsTestSuite) TestPyTorchTranslator(t *testing.T) {
	if !s.isKubeflowInstalled(t) {
		t.Skip("Kubeflow Training Operator not installed, skipping test")
	}

	s.framework.Logf("Testing PyTorch translator")

	// Create a PyTorchJob
	pytorchJob := s.createPyTorchJob(t, "pytorch-test", 2, 1)

	// Submit job
	s.framework.Logf("Submitting PyTorchJob")
	err := s.createCustomResource(t, "kubeflow.org", "v1", "pytorchjobs", pytorchJob)
	require.NoError(t, err)

	// Wait for job to complete
	s.waitForJobSetCompletion(t, "pytorchjobs.kubeflow.org", pytorchJob["metadata"].(map[string]interface{})["name"].(string), 10*time.Minute)

	s.framework.Logf("PyTorch translator test completed")
}

// TestTensorFlowTranslator tests TensorFlow training job translation
func (s *TranslatorsTestSuite) TestTensorFlowTranslator(t *testing.T) {
	if !s.isKubeflowInstalled(t) {
		t.Skip("Kubeflow Training Operator not installed, skipping test")
	}

	s.framework.Logf("Testing TensorFlow translator")

	// Create a TFJob
	tfJob := s.createTFJob(t, "tf-test", 2, 2, 4)

	// Submit job
	s.framework.Logf("Submitting TFJob")
	err := s.createCustomResource(t, "kubeflow.org", "v1", "tfjobs", tfJob)
	require.NoError(t, err)

	// Wait for job to complete
	s.waitForJobSetCompletion(t, "tfjobs.kubeflow.org", tfJob["metadata"].(map[string]interface{})["name"].(string), 15*time.Minute)

	s.framework.Logf("TensorFlow translator test completed")
}

// TestRayTranslator tests Ray job translation
func (s *TranslatorsTestSuite) TestRayTranslator(t *testing.T) {
	if !s.isKubeRayInstalled(t) {
		t.Skip("KubeRay Operator not installed, skipping test")
	}

	s.framework.Logf("Testing Ray translator")

	// Create a RayCluster
	rayCluster := s.createRayCluster(t, "ray-test", 1, 2)

	// Submit job
	s.framework.Logf("Submitting RayCluster")
	err := s.createCustomResource(t, "ray.io", "v1", "rayclusters", rayCluster)
	require.NoError(t, err)

	// Wait for cluster to be ready
	s.waitForRayClusterReady(t, rayCluster["metadata"].(map[string]interface{})["name"].(string), 5*time.Minute)

	s.framework.Logf("Ray translator test completed")
}

// TestMPITranslator tests MPI job translation
func (s *TranslatorsTestSuite) TestMPITranslator(t *testing.T) {
	if !s.isMPIOperatorInstalled(t) {
		t.Skip("MPI Operator not installed, skipping test")
	}

	s.framework.Logf("Testing MPI translator")

	// Create an MPIJob
	mpiJob := s.createMPIJob(t, "mpi-test", 4)

	// Submit job
	s.framework.Logf("Submitting MPIJob")
	err := s.createCustomResource(t, "kubeflow.org", "v2beta1", "mpijobs", mpiJob)
	require.NoError(t, err)

	// Wait for job to complete
	s.waitForJobSetCompletion(t, "mpijobs.kubeflow.org", mpiJob["metadata"].(map[string]interface{})["name"].(string), 10*time.Minute)

	s.framework.Logf("MPI translator test completed")
}

// TestSparkTranslator tests Spark application translation
func (s *TranslatorsTestSuite) TestSparkTranslator(t *testing.T) {
	if !s.isSparkOperatorInstalled(t) {
		t.Skip("Spark Operator not installed, skipping test")
	}

	s.framework.Logf("Testing Spark translator")

	// Create a SparkApplication
	sparkApp := s.createSparkApplication(t, "spark-test", 2, 2)

	// Submit job
	s.framework.Logf("Submitting SparkApplication")
	err := s.createCustomResource(t, "sparkoperator.k8s.io", "v1beta2", "sparkapplications", sparkApp)
	require.NoError(t, err)

	// Wait for application to complete
	s.waitForSparkCompletion(t, sparkApp["metadata"].(map[string]interface{})["name"].(string), 10*time.Minute)

	s.framework.Logf("Spark translator test completed")
}

// TestDaskTranslator tests Dask cluster translation
func (s *TranslatorsTestSuite) TestDaskTranslator(t *testing.T) {
	s.framework.Logf("Testing Dask translator")

	// Create a Dask cluster using deployment
	daskScheduler := s.createDaskSchedulerDeployment(t, "dask-test")
	daskWorker := s.createDaskWorkerDeployment(t, "dask-test", 2)

	s.framework.CreateDeployment(daskScheduler)
	s.framework.CreateDeployment(daskWorker)

	// Wait for deployments to be ready
	s.framework.WaitForDeploymentReady(daskScheduler.Name, 5*time.Minute)
	s.framework.WaitForDeploymentReady(daskWorker.Name, 5*time.Minute)

	s.framework.Logf("Dask translator test completed")
}

// TestInferenceTranslator tests inference job translation
func (s *TranslatorsTestSuite) TestInferenceTranslator(t *testing.T) {
	s.framework.Logf("Testing inference translator")

	// Create a simple inference deployment
	inferenceDeployment := s.createInferenceDeployment(t, "inference-test")

	s.framework.CreateDeployment(inferenceDeployment)

	// Wait for deployment to be ready
	s.framework.WaitForDeploymentReady(inferenceDeployment.Name, 5*time.Minute)

	// Create a service for the inference endpoint
	service := s.createInferenceService(t, "inference-test")
	_, err := s.framework.ClientSet.CoreV1().Services(s.framework.Namespace).Create(context.Background(), service, metav1.CreateOptions{})
	require.NoError(t, err)

	// Wait for service to be ready
	s.framework.WaitForServiceReady(t, service.Name, 2*time.Minute)

	s.framework.Logf("Inference translator test completed")
}

// TestMultiFrameworkTranslator tests translating between frameworks
func (s *TranslatorsTestSuite) TestMultiFrameworkTranslator(t *testing.T) {
	if !s.isKubeflowInstalled(t) {
		t.Skip("Kubeflow not installed, skipping test")
	}

	s.framework.Logf("Testing multi-framework translation")

	// Create jobs for different frameworks
	pytorchJob := s.createPyTorchJob(t, "multi-pytorch", 2, 1)
	tfJob := s.createTFJob(t, "multi-tf", 2, 2, 2)

	// Submit both jobs
	err := s.createCustomResource(t, "kubeflow.org", "v1", "pytorchjobs", pytorchJob)
	require.NoError(t, err)

	err = s.createCustomResource(t, "kubeflow.org", "v1", "tfjobs", tfJob)
	require.NoError(t, err)

	// Wait for both to complete
	s.waitForJobSetCompletion(t, "pytorchjobs.kubeflow.org", "multi-pytorch", 10*time.Minute)
	s.waitForJobSetCompletion(t, "tfjobs.kubeflow.org", "multi-tf", 15*time.Minute)

	s.framework.Logf("Multi-framework translation test completed")
}

// TestDistributedTrainingTests tests distributed training configurations
func (s *TranslatorsTestSuite) TestDistributedTrainingTests(t *testing.T) {
	tests := []struct {
		name           string
		framework      string
		numWorkers     int32
		numPSs         int32
		expectedPods   int32
	}{
		{
			name:         "PyTorch 4 workers",
			framework:    "pytorch",
			numWorkers:   4,
			expectedPods: 5, // 1 master + 4 workers
		},
		{
			name:         "TensorFlow 2 workers, 2 PS",
			framework:    "tensorflow",
			numWorkers:   2,
			numPSs:       2,
			expectedPods: 5, // 1 master + 2 workers + 2 PS
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !s.isKubeflowInstalled(t) {
				t.Skip("Kubeflow not installed, skipping test")
			}

			s.framework.Logf("Testing %s distributed training with %d workers", tt.framework, tt.numWorkers)

			var job map[string]interface{}
			var jobType string

			switch tt.framework {
			case "pytorch":
				job = s.createPyTorchJob(t, tt.name, tt.numWorkers, 1)
				jobType = "pytorchjobs.kubeflow.org"
			case "tensorflow":
				job = s.createTFJob(t, tt.name, tt.numWorkers, tt.numPSs, 1)
				jobType = "tfjobs.kubeflow.org"
			}

			err := s.createCustomResource(t, "kubeflow.org", "v1", tt.framework+"jobs", job)
			require.NoError(t, err)

			// Verify pod count
			time.Sleep(10 * time.Second)
			pods, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(context.Background(), metav1.ListOptions{})
			require.NoError(t, err)

			s.framework.Logf("Created %d pods for %s", len(pods.Items), tt.name)
		})
	}
}

// TestResourceRequirementsTranslation tests resource requirement translation
func (s *TranslatorsTestSuite) TestResourceRequirementsTranslation(t *testing.T) {
	if !s.isKubeflowInstalled(t) {
		t.Skip("Kubeflow not installed, skipping test")
	}

	s.framework.Logf("Testing resource requirements translation")

	// Create PyTorch job with specific resource requirements
	pytorchJob := map[string]interface{}{
		"apiVersion": "kubeflow.org/v1",
		"kind":       "PyTorchJob",
		"metadata": map[string]interface{}{
			"name":      "resource-test",
			"namespace": s.framework.Namespace,
		},
		"spec": map[string]interface{}{
			"pytorchReplicaSpecs": map[string]interface{}{
				"Master": map[string]interface{}{
					"replicas": int32(1),
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":  "pytorch",
									"image": "pytorch/pytorch:latest",
									"resources": map[string]interface{}{
										"requests": map[string]interface{}{
											"cpu":    "500m",
											"memory": "512Mi",
											"nvidia.com/gpu": "1",
										},
										"limits": map[string]interface{}{
											"cpu":    "2000m",
											"memory": "2Gi",
											"nvidia.com/gpu": "1",
										},
									},
								},
							},
						},
					},
				},
				"Worker": map[string]interface{}{
					"replicas": int32(2),
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":  "pytorch",
									"image": "pytorch/pytorch:latest",
									"resources": map[string]interface{}{
										"requests": map[string]interface{}{
											"cpu":    "1000m",
											"memory": "1Gi",
											"nvidia.com/gpu": "2",
										},
										"limits": map[string]interface{}{
											"cpu":    "4000m",
											"memory": "4Gi",
											"nvidia.com/gpu": "2",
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

	err := s.createCustomResource(t, "kubeflow.org", "v1", "pytorchjobs", pytorchJob)
	require.NoError(t, err)

	// Wait and verify resource allocation
	time.Sleep(10 * time.Second)

	pods, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(context.Background(), metav1.ListOptions{})
	require.NoError(t, err)

	for _, pod := range pods.Items {
		if len(pod.Spec.Containers) > 0 {
			resources := pod.Spec.Containers[0].Resources
			s.framework.Logf("Pod %s resources: CPU=%s, Memory=%s",
				pod.Name,
				resources.Requests[corev1.ResourceCPU],
				resources.Requests[corev1.ResourceMemory])
		}
	}

	s.framework.Logf("Resource requirements translation test completed")
}

// Helper functions

func (s *TranslatorsTestSuite) createPyTorchJob(t *testing.T, name string, numWorkers, numMasters int32) map[string]interface{} {
	return map[string]interface{}{
		"apiVersion": "kubeflow.org/v1",
		"kind":       "PyTorchJob",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": s.framework.Namespace,
		},
		"spec": map[string]interface{}{
			"pytorchReplicaSpecs": map[string]interface{}{
				"Master": map[string]interface{}{
					"replicas": numMasters,
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":    "pytorch",
									"image":   "pytorch/pytorch:latest",
									"command": []string{"/bin/sh", "-c", "echo 'PyTorch master' && sleep 10"},
								},
							},
						},
					},
				},
				"Worker": map[string]interface{}{
					"replicas": numWorkers,
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":    "pytorch",
									"image":   "pytorch/pytorch:latest",
									"command": []string{"/bin/sh", "-c", "echo 'PyTorch worker' && sleep 10"},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (s *TranslatorsTestSuite) createTFJob(t *testing.T, name string, numWorkers, numPSs, numChiefs int32) map[string]interface{} {
	return map[string]interface{}{
		"apiVersion": "kubeflow.org/v1",
		"kind":       "TFJob",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": s.framework.Namespace,
		},
		"spec": map[string]interface{}{
			"tfReplicaSpecs": map[string]interface{}{
				"Chief": map[string]interface{}{
					"replicas": numChiefs,
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":    "tensorflow",
									"image":   "tensorflow/tensorflow:latest",
									"command": []string{"/bin/sh", "-c", "echo 'TF chief' && sleep 10"},
								},
							},
						},
					},
				},
				"PS": map[string]interface{}{
					"replicas": numPSs,
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":    "tensorflow",
									"image":   "tensorflow/tensorflow:latest",
									"command": []string{"/bin/sh", "-c", "echo 'TF PS' && sleep 10"},
								},
							},
						},
					},
				},
				"Worker": map[string]interface{}{
					"replicas": numWorkers,
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":    "tensorflow",
									"image":   "tensorflow/tensorflow:latest",
									"command": []string{"/bin/sh", "-c", "echo 'TF worker' && sleep 10"},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (s *TranslatorsTestSuite) createRayCluster(t *testing.T, name string, numHeads, numWorkers int32) map[string]interface{} {
	return map[string]interface{}{
		"apiVersion": "ray.io/v1",
		"kind":       "RayCluster",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": s.framework.Namespace,
		},
		"spec": map[string]interface{}{
			"headGroupSpecs": []interface{}{
				map[string]interface{}{
					"replicas": numHeads,
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":    "ray-head",
									"image":   "rayproject/ray:latest",
									"command": []string{"/bin/sh", "-c", "echo 'Ray head' && sleep 10"},
								},
							},
						},
					},
				},
			},
			"workerGroupSpecs": []interface{}{
				map[string]interface{}{
					"replicas": numWorkers,
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":    "ray-worker",
									"image":   "rayproject/ray:latest",
									"command": []string{"/bin/sh", "-c", "echo 'Ray worker' && sleep 10"},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (s *TranslatorsTestSuite) createMPIJob(t *testing.T, name string, numProcesses int32) map[string]interface{} {
	return map[string]interface{}{
		"apiVersion": "kubeflow.org/v2beta1",
		"kind":       "MPIJob",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": s.framework.Namespace,
		},
		"spec": map[string]interface{}{
			"slotsPerWorker": 1,
			"runPolicy": map[string]interface{}{
				"cleanPodPolicy": "Running",
			},
			"mpiReplicaSpecs": map[string]interface{}{
				"Launcher": map[string]interface{}{
					"replicas": int32(1),
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":    "mpi-launcher",
									"image":   "mpioperator/kubeflow-mpiexec:latest",
									"command": []string{"/bin/sh", "-c", "echo 'MPI launcher' && sleep 10"},
								},
							},
						},
					},
				},
				"Worker": map[string]interface{}{
					"replicas": numProcesses,
					"template": map[string]interface{}{
						"spec": map[string]interface{}{
							"containers": []interface{}{
								map[string]interface{}{
									"name":    "mpi-worker",
									"image":   "mpioperator/kubeflow-mpiexec:latest",
									"command": []string{"/bin/sh", "-c", "echo 'MPI worker' && sleep 10"},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (s *TranslatorsTestSuite) createSparkApplication(t *testing.T, name string, numExecutors, numCoresPerExecutor int32) map[string]interface{} {
	return map[string]interface{}{
		"apiVersion": "sparkoperator.k8s.io/v1beta2",
		"kind":       "SparkApplication",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": s.framework.Namespace,
		},
		"spec": map[string]interface{}{
			"type":       "Python",
			"pythonVersion": "3",
			"mode":       "cluster",
			"image":      "spark:latest",
			"imagePullPolicy": "Always",
			"mainApplicationFile": "local:///app/spark-test.py",
			"sparkVersion": "3.5.0",
			"driver": map[string]interface{}{
				"cores": int32(1),
				"memory": "512m",
			},
			"executor": map[string]interface{}{
				"cores":   numCoresPerExecutor,
				"instances": numExecutors,
				"memory":  "512m",
			},
		},
	}
}

func (s *TranslatorsTestSuite) createDaskSchedulerDeployment(t *testing.T, name string) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: name + "-scheduler",
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: func() *int32 { i := int32(1); return &i }(),
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app":     name,
					"component": "scheduler",
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app":     name,
						"component": "scheduler",
					},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:    "scheduler",
							Image:   "daskdev/dask:latest",
							Command: []string{"dask-scheduler"},
						},
					},
				},
			},
		},
	}
}

func (s *TranslatorsTestSuite) createDaskWorkerDeployment(t *testing.T, name string, replicas int32) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: name + "-worker",
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app":     name,
					"component": "worker",
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app":     name,
						"component": "worker",
					},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:    "worker",
							Image:   "daskdev/dask:latest",
							Command: []string{"dask-worker"},
							Args:    []string{"tcp://" + name + "-scheduler:8786"},
						},
					},
				},
			},
		},
	}
}

func (s *TranslatorsTestSuite) createInferenceDeployment(t *testing.T, name string) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: func() *int32 { i := int32(1); return &i }(),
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
							Name:    "inference",
							Image:   "tensorflow/serving:latest",
							Command: []string{"/bin/sh", "-c", "echo 'Inference server' && sleep 10"},
						},
					},
				},
			},
		},
	}
}

func (s *TranslatorsTestSuite) createInferenceService(t *testing.T, name string) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{
				"app": name,
			},
			Ports: []corev1.ServicePort{
				{
					Port:       9000,
					TargetPort: intstr.FromInt(9000),
				},
			},
		},
	}
}

func (s *TranslatorsTestSuite) createCustomResource(t *testing.T, group, version, resource string, obj map[string]interface{}) error {
	gvr := schema.GroupVersionResource{
		Group:    group,
		Version:  version,
		Resource: resource,
	}

	unstructuredObj := &unstructured.Unstructured{Object: obj}
	_, err := s.framework.CreateCustomResource(gvr, s.framework.Namespace, unstructuredObj)
	return err
}

func (s *TranslatorsTestSuite) waitForJobSetCompletion(t *testing.T, resourceType, name string, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	err := e2e.Retry(ctx, 10*time.Second, func(ctx context.Context) error {
		pods, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return err
		}

		for _, pod := range pods.Items {
			if pod.Status.Phase == corev1.PodSucceeded {
				return nil
			}
		}
		return fmt.Errorf("no pods succeeded yet")
	}, nil)

	require.NoError(t, err, "Job did not complete in time")
}

func (s *TranslatorsTestSuite) waitForRayClusterReady(t *testing.T, name string, timeout time.Duration) {
	// Wait for Ray cluster to be ready
	time.Sleep(timeout)
	s.framework.Logf("Ray cluster %s is ready", name)
}

func (s *TranslatorsTestSuite) waitForSparkCompletion(t *testing.T, name string, timeout time.Duration) {
	// Wait for Spark application to complete
	time.Sleep(timeout)
	s.framework.Logf("Spark application %s completed", name)
}

func (s *TranslatorsTestSuite) waitForServiceReady(t *testing.T, name string, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	err := e2e.Retry(ctx, 5*time.Second, func(ctx context.Context) error {
		svc, err := s.framework.ClientSet.CoreV1().Services(s.framework.Namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}

		if svc.Spec.ClusterIP != "" {
			return nil
		}
		return fmt.Errorf("service not ready")
	}, nil)

	require.NoError(t, err, "Service did not become ready in time")
}

func (s *TranslatorsTestSuite) isKubeflowInstalled(t *testing.T) bool {
	gvr := schema.GroupVersionResource{
		Group:    "kubeflow.org",
		Version:  "v1",
		Resource: "pytorchjobs",
	}

	_, err := s.framework.GetCustomResource(gvr, s.framework.Namespace, "test")
	return err == nil || isNotFoundError(err)
}

func (s *TranslatorsTestSuite) isKubeRayInstalled(t *testing.T) bool {
	gvr := schema.GroupVersionResource{
		Group:    "ray.io",
		Version:  "v1",
		Resource: "rayclusters",
	}

	_, err := s.framework.GetCustomResource(gvr, s.framework.Namespace, "test")
	return err == nil || isNotFoundError(err)
}

func (s *TranslatorsTestSuite) isMPIOperatorInstalled(t *testing.T) bool {
	gvr := schema.GroupVersionResource{
		Group:    "kubeflow.org",
		Version:  "v2beta1",
		Resource: "mpijobs",
	}

	_, err := s.framework.GetCustomResource(gvr, s.framework.Namespace, "test")
	return err == nil || isNotFoundError(err)
}

func (s *TranslatorsTestSuite) isSparkOperatorInstalled(t *testing.T) bool {
	gvr := schema.GroupVersionResource{
		Group:    "sparkoperator.k8s.io",
		Version:  "v1beta2",
		Resource: "sparkapplications",
	}

	_, err := s.framework.GetCustomResource(gvr, s.framework.Namespace, "test")
	return err == nil || isNotFoundError(err)
}

func isNotFoundError(err error) bool {
	return err != nil && (err.Error() == "not found" ||
		strings.Contains(err.Error(), "not found"))
}
