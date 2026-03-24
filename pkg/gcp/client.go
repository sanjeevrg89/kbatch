// Package gcp provides client for interacting with Google Cloud GKE Autopilot clusters
package gcp

import (
	"context"
	"fmt"

	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Client wraps Kubernetes client functionality for GCP GKE Autopilot
// GKE Autopilot is a fully managed Kubernetes platform that automatically
// provisions, manages, and scales nodes based on workload requirements.
type Client struct {
	k8sClient *k8s.Client
	namespace string
}

// NewClient creates a GCP GKE client from kubeconfig bytes
// The kubeconfig should be obtained from GCP Console or via gcloud command:
// gcloud container clusters get-credentials CLUSTER_NAME --region REGION --project PROJECT_ID
func NewClient(kubeconfig []byte, namespace string) (*Client, error) {
	if len(kubeconfig) == 0 {
		return nil, fmt.Errorf("kubeconfig cannot be empty")
	}

	if namespace == "" {
		namespace = "default"
	}

	// Create k8s client from kubeconfig bytes
	k8sClient, err := k8s.NewClientFromKubeconfig(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create Kubernetes client: %w", err)
	}

	return &Client{
		k8sClient: k8sClient,
		namespace: namespace,
	}, nil
}

// NewClientFromFile creates a GCP GKE client from kubeconfig file path
func NewClientFromFile(kubeconfigPath string, namespace string) (*Client, error) {
	kubeconfig, err := LoadKubeconfigFromFile(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load kubeconfig: %w", err)
	}

	return NewClient(kubeconfig, namespace)
}

// DeployJob deploys a CRD to GKE Autopilot
// Supports PyTorchJob, RayJob, MPIJob, TensorFlowJob, SparkApplication, etc.
// GKE Autopilot automatically provisions the right node types based on resource requests
func (c *Client) DeployJob(ctx context.Context, crd runtime.Object) error {
	// Convert to client.Object for controller-runtime
	clientObj, ok := crd.(client.Object)
	if !ok {
		return fmt.Errorf("object does not implement client.Object interface")
	}

	// Set namespace if not already set
	if clientObj.GetNamespace() == "" {
		clientObj.SetNamespace(c.namespace)
	}

	// Add GCP-specific labels for tracking and cost allocation
	labels := clientObj.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["quantumhpc.io/deployed-by"] = "quantum-cli"
	labels["quantumhpc.io/platform"] = "gcp-gke-autopilot"
	clientObj.SetLabels(labels)

	// Deploy using k8s client
	if err := c.k8sClient.CreateResource(ctx, crd); err != nil {
		return fmt.Errorf("failed to create resource on GKE Autopilot: %w", err)
	}

	return nil
}

// DeployUnstructured deploys an unstructured Kubernetes resource to GKE Autopilot
// This is useful when you have CRDs as YAML or JSON
func (c *Client) DeployUnstructured(ctx context.Context, obj *unstructured.Unstructured) error {
	// Set namespace if not already set
	if obj.GetNamespace() == "" {
		obj.SetNamespace(c.namespace)
	}

	// Add GCP-specific labels
	labels := obj.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["quantumhpc.io/deployed-by"] = "quantum-cli"
	labels["quantumhpc.io/platform"] = "gcp-gke-autopilot"
	obj.SetLabels(labels)

	// Deploy using runtime client
	runtimeClient := c.k8sClient.GetRuntimeClient()
	if err := runtimeClient.Create(ctx, obj); err != nil {
		return fmt.Errorf("failed to create unstructured resource: %w", err)
	}

	return nil
}

// GetJobStatus gets status of a deployed job
// Returns a human-readable status string (Pending, Running, Succeeded, Failed)
func (c *Client) GetJobStatus(ctx context.Context, jobName, apiVersion, kind string) (string, error) {
	obj, err := c.k8sClient.GetResource(ctx, apiVersion, kind, c.namespace, jobName)
	if err != nil {
		return "", fmt.Errorf("failed to get resource: %w", err)
	}

	// Extract status from unstructured object
	unstructuredObj, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return "", fmt.Errorf("failed to convert to unstructured")
	}

	// Get status field
	status, found, err := unstructured.NestedMap(unstructuredObj.Object, "status")
	if err != nil {
		return "", fmt.Errorf("failed to get status: %w", err)
	}
	if !found {
		return "Pending", nil
	}

	// Check for conditions
	conditions, found, err := unstructured.NestedSlice(status, "conditions")
	if err == nil && found && len(conditions) > 0 {
		// Get the latest condition
		latestCondition := conditions[len(conditions)-1]
		if conditionMap, ok := latestCondition.(map[string]interface{}); ok {
			if condType, ok := conditionMap["type"].(string); ok {
				if status, ok := conditionMap["status"].(string); ok && status == "True" {
					return condType, nil
				}
			}
		}
	}

	return "Running", nil
}

// DeleteJob deletes a job from GKE Autopilot
// GKE Autopilot will automatically deprovision nodes when jobs are deleted
func (c *Client) DeleteJob(ctx context.Context, jobName, apiVersion, kind string) error {
	// Create an unstructured object for deletion
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion(apiVersion)
	obj.SetKind(kind)
	obj.SetName(jobName)
	obj.SetNamespace(c.namespace)

	runtimeClient := c.k8sClient.GetRuntimeClient()
	if err := runtimeClient.Delete(ctx, obj); err != nil {
		return fmt.Errorf("failed to delete resource: %w", err)
	}

	return nil
}

// GetPodLogs retrieves logs from a pod associated with a job
func (c *Client) GetPodLogs(ctx context.Context, podName string) (string, error) {
	logs, err := c.k8sClient.GetPodLogsSimple(ctx, c.namespace, podName, false)
	if err != nil {
		return "", fmt.Errorf("failed to get pod logs: %w", err)
	}
	return logs, nil
}

// ListJobs lists all jobs in the namespace
// Returns unstructured objects that can be inspected
func (c *Client) ListJobs(ctx context.Context, apiVersion, kind string) ([]unstructured.Unstructured, error) {
	list := &unstructured.UnstructuredList{}
	list.SetAPIVersion(apiVersion)
	list.SetKind(kind + "List")

	runtimeClient := c.k8sClient.GetRuntimeClient()
	if err := runtimeClient.List(ctx, list, client.InNamespace(c.namespace)); err != nil {
		return nil, fmt.Errorf("failed to list resources: %w", err)
	}

	return list.Items, nil
}

// GetNamespace returns the current namespace
func (c *Client) GetNamespace() string {
	return c.namespace
}

// GetK8sClient returns the underlying k8s client for advanced operations
func (c *Client) GetK8sClient() *k8s.Client {
	return c.k8sClient
}
