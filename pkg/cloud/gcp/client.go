// Package gcp provides Google Cloud Platform (GCP) client implementation for GKE clusters.
// GKE uses standard kubeconfig authentication obtained via gcloud or service account credentials.
package gcp

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	// DefaultNamespace is the default namespace for GKE deployments
	DefaultNamespace = "default"

	// LabelGCPManaged indicates the resource is managed by Quantum on GKE
	LabelGCPManaged = "taksha.io/gcp-managed"

	// LabelGCPCluster indicates the GKE cluster name
	LabelGCPCluster = "taksha.io/gcp-cluster"
)

// Client represents a Google Cloud Platform client for GKE
type Client struct {
	projectID   string
	region      string
	clusterName string
	namespace   string
	credentials string // Path to JSON key file or JSON content
	k8sClient   *k8s.Client
}

// Config holds configuration for GCP client
type Config struct {
	ProjectID   string
	Region      string
	ClusterName string
	Namespace   string
	Credentials string // JSON key file path or JSON content

	// Optional: provide kubeconfig directly
	Kubeconfig []byte
}

// NewClient creates a new GCP client
func NewClient(ctx context.Context, cfg *Config) (*Client, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is required")
	}

	// Validate required fields
	if cfg.ProjectID == "" {
		return nil, fmt.Errorf("projectID is required")
	}
	if cfg.Region == "" {
		cfg.Region = "us-central1" // Default region
	}
	if cfg.Namespace == "" {
		cfg.Namespace = DefaultNamespace
	}
	if cfg.ClusterName == "" {
		return nil, fmt.Errorf("clusterName is required")
	}

	c := &Client{
		projectID:   cfg.ProjectID,
		region:      cfg.Region,
		clusterName: cfg.ClusterName,
		namespace:   cfg.Namespace,
		credentials: cfg.Credentials,
	}

	// Create K8s client - either from provided kubeconfig or by fetching from GKE
	var k8sClient *k8s.Client
	var err error

	if len(cfg.Kubeconfig) > 0 {
		// Use provided kubeconfig
		k8sClient, err = k8s.NewClientFromKubeconfig(cfg.Kubeconfig)
	} else {
		// Fetch kubeconfig from GKE
		kubeconfig, err := c.getGKEKubeconfig(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to get GKE kubeconfig: %w", err)
		}
		k8sClient, err = k8s.NewClientFromKubeconfig(kubeconfig)
		if err != nil {
			return nil, fmt.Errorf("failed to create k8s client: %w", err)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create k8s client: %w", err)
	}

	c.k8sClient = k8sClient
	return c, nil
}

// NewClientFromKubeconfig creates a GCP client from kubeconfig bytes
func NewClientFromKubeconfig(kubeconfig []byte, projectID, clusterName, namespace string) (*Client, error) {
	if len(kubeconfig) == 0 {
		return nil, fmt.Errorf("kubeconfig cannot be empty")
	}

	if namespace == "" {
		namespace = DefaultNamespace
	}

	k8sClient, err := k8s.NewClientFromKubeconfig(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create kubernetes client: %w", err)
	}

	return &Client{
		projectID:   projectID,
		clusterName: clusterName,
		namespace:   namespace,
		k8sClient:   k8sClient,
	}, nil
}

// getGKEKubeconfig fetches kubeconfig for the GKE cluster
func (c *Client) getGKEKubeconfig(ctx context.Context) ([]byte, error) {
	// First try using gcloud CLI (most common case)
	kubeconfig, err := c.getKubeconfigViaGcloud(ctx)
	if err == nil {
		return kubeconfig, nil
	}

	// Fall back to API-based approach if gcloud isn't available
	return c.getKubeconfigViaAPI(ctx)
}

// getKubeconfigViaGcloud uses gcloud CLI to get kubeconfig
func (c *Client) getKubeconfigViaGcloud(ctx context.Context) ([]byte, error) {
	// Create a temp file for kubeconfig
	tmpFile, err := os.CreateTemp("", "gke-kubeconfig-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	// Build gcloud command
	args := []string{
		"container", "clusters", "get-credentials",
		c.clusterName,
		"--project", c.projectID,
		"--region", c.region,
	}

	cmd := exec.CommandContext(ctx, "gcloud", args...)
	cmd.Env = append(os.Environ(), fmt.Sprintf("KUBECONFIG=%s", tmpPath))

	// If credentials are specified, use them
	if c.credentials != "" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GOOGLE_APPLICATION_CREDENTIALS=%s", c.credentials))
	}

	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("gcloud get-credentials failed: %w: %s", err, string(output))
	}

	// Read the generated kubeconfig
	kubeconfig, err := os.ReadFile(tmpPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read kubeconfig: %w", err)
	}

	return kubeconfig, nil
}

// getKubeconfigViaAPI builds kubeconfig using GKE API
// This requires the container.clusters.get permission
func (c *Client) getKubeconfigViaAPI(ctx context.Context) ([]byte, error) {
	// In a production implementation, this would:
	// 1. Use google.golang.org/api/container/v1 to get cluster info
	// 2. Extract endpoint and CA certificate
	// 3. Build kubeconfig with GCP auth provider

	// For now, try to use existing kubeconfig if available
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get home directory: %w", err)
	}

	kubeconfigPath := filepath.Join(homeDir, ".kube", "config")
	if envPath := os.Getenv("KUBECONFIG"); envPath != "" {
		kubeconfigPath = envPath
	}

	kubeconfig, err := os.ReadFile(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read kubeconfig from %s: %w", kubeconfigPath, err)
	}

	// Validate it can connect to our cluster
	config, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	// Look for a context matching our cluster
	targetContext := fmt.Sprintf("gke_%s_%s_%s", c.projectID, c.region, c.clusterName)
	if _, ok := config.Contexts[targetContext]; ok {
		config.CurrentContext = targetContext
		return clientcmd.Write(*config)
	}

	return kubeconfig, nil
}

// DeployJob deploys a job to GKE cluster
func (c *Client) DeployJob(ctx context.Context, crd runtime.Object) error {
	// Add GCP-specific labels
	if obj, ok := crd.(client.Object); ok {
		labels := obj.GetLabels()
		if labels == nil {
			labels = make(map[string]string)
		}
		labels[LabelGCPManaged] = "true"
		if c.clusterName != "" {
			labels[LabelGCPCluster] = c.clusterName
		}
		obj.SetLabels(labels)

		// Set namespace if not set
		if obj.GetNamespace() == "" {
			obj.SetNamespace(c.namespace)
		}
	}

	return c.k8sClient.CreateResource(ctx, crd)
}

// DeployUnstructured deploys an unstructured Kubernetes resource to GKE
func (c *Client) DeployUnstructured(ctx context.Context, obj *unstructured.Unstructured) error {
	// Add GCP-specific labels
	labels := obj.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels[LabelGCPManaged] = "true"
	if c.clusterName != "" {
		labels[LabelGCPCluster] = c.clusterName
	}
	obj.SetLabels(labels)

	// Set namespace if not set
	if obj.GetNamespace() == "" {
		obj.SetNamespace(c.namespace)
	}

	return c.k8sClient.CreateResource(ctx, obj)
}

// GetJobStatus retrieves the status of a job from GKE
func (c *Client) GetJobStatus(ctx context.Context, jobName, apiVersion, kind string) (string, error) {
	gv, err := schema.ParseGroupVersion(apiVersion)
	if err != nil {
		return "", fmt.Errorf("invalid apiVersion %s: %w", apiVersion, err)
	}

	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   gv.Group,
		Version: gv.Version,
		Kind:    kind,
	})

	key := client.ObjectKey{
		Namespace: c.namespace,
		Name:      jobName,
	}

	if err := c.k8sClient.GetRuntimeClient().Get(ctx, key, obj); err != nil {
		return "", fmt.Errorf("failed to get job %s: %w", jobName, err)
	}

	return extractJobStatus(obj), nil
}

// extractJobStatus extracts a human-readable status from an unstructured job object
func extractJobStatus(obj *unstructured.Unstructured) string {
	status, found, err := unstructured.NestedMap(obj.Object, "status")
	if err != nil || !found {
		return "Unknown"
	}

	// Check conditions (common pattern for Kubeflow operators)
	conditions, found, _ := unstructured.NestedSlice(status, "conditions")
	if found && len(conditions) > 0 {
		for i := len(conditions) - 1; i >= 0; i-- {
			condition, ok := conditions[i].(map[string]interface{})
			if !ok {
				continue
			}
			condType, _ := condition["type"].(string)
			condStatus, _ := condition["status"].(string)

			if condStatus == "True" {
				switch condType {
				case "Succeeded", "Complete", "Completed":
					return "Succeeded"
				case "Failed":
					return "Failed"
				case "Running":
					return "Running"
				case "Created", "Pending":
					return "Pending"
				}
			}
		}
	}

	// Check phase (common for some job types)
	phase, found, _ := unstructured.NestedString(status, "phase")
	if found {
		return phase
	}

	// Check active/succeeded/failed counts (batch/v1 Jobs)
	active, _, _ := unstructured.NestedInt64(status, "active")
	succeeded, _, _ := unstructured.NestedInt64(status, "succeeded")
	failed, _, _ := unstructured.NestedInt64(status, "failed")

	if succeeded > 0 {
		return "Succeeded"
	}
	if failed > 0 {
		return "Failed"
	}
	if active > 0 {
		return "Running"
	}

	return "Pending"
}

// DeleteJob deletes a job from GKE
func (c *Client) DeleteJob(ctx context.Context, jobName, apiVersion, kind string) error {
	gv, err := schema.ParseGroupVersion(apiVersion)
	if err != nil {
		return fmt.Errorf("invalid apiVersion %s: %w", apiVersion, err)
	}

	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   gv.Group,
		Version: gv.Version,
		Kind:    kind,
	})
	obj.SetName(jobName)
	obj.SetNamespace(c.namespace)

	if err := c.k8sClient.GetRuntimeClient().Delete(ctx, obj); err != nil {
		return fmt.Errorf("failed to delete job %s: %w", jobName, err)
	}

	return nil
}

// GetClusterInfo retrieves information about the GKE cluster
func (c *Client) GetClusterInfo(ctx context.Context) (map[string]interface{}, error) {
	// List nodes to get cluster info
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "",
		Version: "v1",
		Kind:    "NodeList",
	})

	if err := c.k8sClient.GetRuntimeClient().List(ctx, list); err != nil {
		return nil, fmt.Errorf("failed to list nodes: %w", err)
	}

	// Count GPUs and get node info
	totalGPUs := 0
	nodeCount := len(list.Items)
	gpuTypes := make(map[string]int)

	for _, node := range list.Items {
		// Check for NVIDIA GPU capacity
		capacity, found, _ := unstructured.NestedMap(node.Object, "status", "capacity")
		if found {
			if gpuStr, ok := capacity["nvidia.com/gpu"].(string); ok {
				var gpuCount int
				fmt.Sscanf(gpuStr, "%d", &gpuCount)
				totalGPUs += gpuCount
			}
		}

		// Get GPU type from labels
		labels, _, _ := unstructured.NestedStringMap(node.Object, "metadata", "labels")
		if gpuType, ok := labels["cloud.google.com/gke-accelerator"]; ok {
			gpuTypes[gpuType]++
		}
	}

	return map[string]interface{}{
		"project_id":   c.projectID,
		"region":       c.region,
		"cluster_name": c.clusterName,
		"node_count":   nodeCount,
		"total_gpus":   totalGPUs,
		"gpu_types":    gpuTypes,
		"namespace":    c.namespace,
	}, nil
}

// ListJobs lists all jobs of a specific type in the namespace
func (c *Client) ListJobs(ctx context.Context, apiVersion, kind string) ([]unstructured.Unstructured, error) {
	gv, err := schema.ParseGroupVersion(apiVersion)
	if err != nil {
		return nil, fmt.Errorf("invalid apiVersion %s: %w", apiVersion, err)
	}

	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   gv.Group,
		Version: gv.Version,
		Kind:    kind + "List",
	})

	if err := c.k8sClient.GetRuntimeClient().List(ctx, list, client.InNamespace(c.namespace)); err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}

	return list.Items, nil
}

// ListManagedJobs lists all jobs managed by Quantum in the namespace
func (c *Client) ListManagedJobs(ctx context.Context, apiVersion, kind string) ([]unstructured.Unstructured, error) {
	gv, err := schema.ParseGroupVersion(apiVersion)
	if err != nil {
		return nil, fmt.Errorf("invalid apiVersion %s: %w", apiVersion, err)
	}

	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   gv.Group,
		Version: gv.Version,
		Kind:    kind + "List",
	})

	opts := []client.ListOption{
		client.InNamespace(c.namespace),
		client.MatchingLabels{LabelGCPManaged: "true"},
	}

	if err := c.k8sClient.GetRuntimeClient().List(ctx, list, opts...); err != nil {
		return nil, fmt.Errorf("failed to list managed jobs: %w", err)
	}

	return list.Items, nil
}

// GetPodLogs retrieves logs from a pod
func (c *Client) GetPodLogs(ctx context.Context, podName string) (string, error) {
	return c.k8sClient.GetPodLogsSimple(ctx, c.namespace, podName, false)
}

// GetNamespace returns the current namespace
func (c *Client) GetNamespace() string {
	return c.namespace
}

// GetK8sClient returns the underlying k8s client for advanced operations
func (c *Client) GetK8sClient() *k8s.Client {
	return c.k8sClient
}

// Healthy checks if the connection to GKE is healthy
func (c *Client) Healthy(ctx context.Context) error {
	// Try to list namespaces as a health check
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "",
		Version: "v1",
		Kind:    "NamespaceList",
	})

	if err := c.k8sClient.GetRuntimeClient().List(ctx, list); err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}

	return nil
}

// BuildRestConfig builds a rest.Config for direct K8s API access
// This is useful when you need to use client-go directly
func (c *Client) BuildRestConfig() (*rest.Config, error) {
	// Get kubeconfig
	kubeconfig, err := c.getGKEKubeconfig(context.Background())
	if err != nil {
		return nil, fmt.Errorf("failed to get kubeconfig: %w", err)
	}

	config, err := clientcmd.RESTConfigFromKubeConfig(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to build rest config: %w", err)
	}

	return config, nil
}

// GKEClusterInfo contains GKE cluster information
type GKEClusterInfo struct {
	Name         string `json:"name"`
	Endpoint     string `json:"endpoint"`
	ProjectID    string `json:"project_id"`
	Region       string `json:"region"`
	NodeCount    int    `json:"node_count"`
	TotalGPUs    int    `json:"total_gpus"`
	MasterVersion string `json:"master_version"`
}

// GetGKEClusterInfo returns detailed GKE cluster information
func (c *Client) GetGKEClusterInfo(ctx context.Context) (*GKEClusterInfo, error) {
	info, err := c.GetClusterInfo(ctx)
	if err != nil {
		return nil, err
	}

	nodeCount := 0
	if n, ok := info["node_count"].(int); ok {
		nodeCount = n
	}

	totalGPUs := 0
	if g, ok := info["total_gpus"].(int); ok {
		totalGPUs = g
	}

	return &GKEClusterInfo{
		Name:      c.clusterName,
		ProjectID: c.projectID,
		Region:    c.region,
		NodeCount: nodeCount,
		TotalGPUs: totalGPUs,
	}, nil
}

// ParseGKEContext parses a GKE context string (gke_PROJECT_REGION_CLUSTER)
func ParseGKEContext(contextName string) (projectID, region, clusterName string, err error) {
	if !strings.HasPrefix(contextName, "gke_") {
		return "", "", "", fmt.Errorf("not a GKE context: %s", contextName)
	}

	parts := strings.Split(contextName, "_")
	if len(parts) < 4 {
		return "", "", "", fmt.Errorf("invalid GKE context format: %s", contextName)
	}

	projectID = parts[1]
	region = parts[2]
	clusterName = strings.Join(parts[3:], "_") // Cluster name might have underscores

	return projectID, region, clusterName, nil
}

// Base64Decode decodes a base64 string (useful for certificates)
func Base64Decode(encoded string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(encoded)
}
