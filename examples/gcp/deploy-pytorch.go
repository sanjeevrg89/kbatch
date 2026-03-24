package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/gcp"
	pytorchv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func main() {
	// Get kubeconfig path from environment or use default
	// Obtain via: gcloud container clusters get-credentials CLUSTER_NAME --region REGION --project PROJECT_ID
	kubeconfigPath := os.Getenv("GKE_KUBECONFIG")
	if kubeconfigPath == "" {
		kubeconfigPath = os.Getenv("HOME") + "/.kube/config"
	}

	namespace := "default"
	if ns := os.Getenv("GKE_NAMESPACE"); ns != "" {
		namespace = ns
	}

	// Create GCP GKE Autopilot client
	fmt.Printf("Creating GCP GKE Autopilot client (kubeconfig: %s, namespace: %s)...\n", kubeconfigPath, namespace)
	client, err := gcp.NewClientFromFile(kubeconfigPath, namespace)
	if err != nil {
		log.Fatalf("Failed to create GCP client: %v", err)
	}

	// Create a PyTorchJob for distributed training
	jobName := fmt.Sprintf("pytorch-training-%d", time.Now().Unix())
	fmt.Printf("Creating PyTorchJob: %s\n", jobName)

	masterReplicas := int32(1)
	workerReplicas := int32(3)

	job := &pytorchv1.PyTorchJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubeflow.org/v1",
			Kind:       "PyTorchJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      jobName,
			Namespace: namespace,
			Labels: map[string]string{
				"app":     "pytorch-training",
				"example": "gcp-gke-autopilot-deployment",
			},
		},
		Spec: pytorchv1.PyTorchJobSpec{
			PyTorchReplicaSpecs: map[pytorchv1.ReplicaType]*pytorchv1.ReplicaSpec{
				pytorchv1.PyTorchJobReplicaTypeMaster: {
					Replicas: &masterReplicas,
					Template: createPodTemplate(true),
				},
				pytorchv1.PyTorchJobReplicaTypeWorker: {
					Replicas: &workerReplicas,
					Template: createPodTemplate(false),
				},
			},
		},
	}

	// Deploy the job
	ctx := context.Background()
	if err := client.DeployJob(ctx, job); err != nil {
		log.Fatalf("Failed to deploy PyTorchJob: %v", err)
	}

	fmt.Printf("Successfully deployed PyTorchJob: %s\n", jobName)
	fmt.Printf("Job deployed to GKE Autopilot with:\n")
	fmt.Printf("  - 1 master replica\n")
	fmt.Printf("  - 3 worker replicas\n")
	fmt.Printf("  - 2 A100 GPUs per replica (8 total)\n")
	fmt.Printf("  - GKE Autopilot will automatically provision nodes!\n")
	fmt.Printf("\nNote: GKE Autopilot provisions nodes based on resource requests.\n")
	fmt.Printf("      Nodes will be created automatically and scaled down when jobs complete.\n")

	// Monitor job status
	fmt.Println("\nMonitoring job status...")
	for i := 0; i < 10; i++ {
		status, err := client.GetJobStatus(ctx, jobName, "kubeflow.org/v1", "PyTorchJob")
		if err != nil {
			log.Printf("Error getting job status: %v", err)
		} else {
			fmt.Printf("Job status: %s\n", status)
			if status == "Succeeded" || status == "Failed" {
				break
			}
		}
		time.Sleep(5 * time.Second)
	}

	// List all jobs
	fmt.Println("\nListing all PyTorchJobs in namespace...")
	jobs, err := client.ListJobs(ctx, "kubeflow.org/v1", "PyTorchJob")
	if err != nil {
		log.Printf("Error listing jobs: %v", err)
	} else {
		fmt.Printf("Found %d PyTorchJobs\n", len(jobs))
		for _, job := range jobs {
			fmt.Printf("  - %s\n", job.GetName())
		}
	}

	fmt.Println("\nExample completed successfully!")
	fmt.Println("\nTo test multi-node GPU training:")
	fmt.Println("  1. Check if pods are scheduled across multiple nodes")
	fmt.Println("  2. kubectl get pods -n default -o wide")
	fmt.Println("  3. Verify GPU allocation: kubectl describe pod <pod-name>")
	fmt.Println("\nTo clean up:")
	fmt.Printf("  quantum delete %s\n", jobName)
}

func createPodTemplate(isMaster bool) corev1.PodTemplateSpec {
	return corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				"app": "pytorch-training",
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "pytorch",
					Image: "pytorch/pytorch:2.0.0-cuda11.7-cudnn8-runtime",
					Command: []string{
						"python",
						"-c",
						`
import torch
import os
print(f"PyTorch version: {torch.__version__}")
print(f"CUDA available: {torch.cuda.is_available()}")
print(f"CUDA device count: {torch.cuda.device_count()}")
print(f"Node: {os.environ.get('HOSTNAME', 'unknown')}")
print(f"Rank: {os.environ.get('RANK', 'N/A')}")
print(f"World size: {os.environ.get('WORLD_SIZE', 'N/A')}")
if torch.cuda.is_available():
    for i in range(torch.cuda.device_count()):
        print(f"GPU {i}: {torch.cuda.get_device_name(i)}")
						`,
					},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							"nvidia.com/gpu": resource.MustParse("2"),
							"cpu":            resource.MustParse("8"),
							"memory":         resource.MustParse("32Gi"),
						},
						Limits: corev1.ResourceList{
							"nvidia.com/gpu": resource.MustParse("2"),
							"cpu":            resource.MustParse("8"),
							"memory":         resource.MustParse("32Gi"),
						},
					},
					Env: []corev1.EnvVar{
						{Name: "NCCL_DEBUG", Value: "INFO"},
					},
				},
			},
		},
	}
}
