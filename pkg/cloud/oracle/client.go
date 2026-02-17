// Package oracle provides Oracle Cloud Infrastructure (OCI) client implementation
package oracle

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/containerengine"
	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// Client represents an Oracle Cloud Infrastructure client
type Client struct {
	tenancyID     string
	userID        string
	region        string
	fingerprint   string
	privateKeyPEM string
	namespace     string
	clusterOCID   string
	kubeconfig    []byte
	k8sClient     *k8s.Client
}

// Config holds configuration for Oracle Cloud client
type Config struct {
	TenancyID     string
	UserID        string
	Region        string
	Fingerprint   string
	PrivateKeyPEM string
	Namespace     string
	ClusterOCID   string   // OKE cluster OCID
	Kubeconfig    []byte   // Optional: provide kubeconfig directly
}

// NewClient creates a new Oracle Cloud client
func NewClient(ctx context.Context, cfg *Config) (*Client, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is required")
	}

	// Validate required fields
	if cfg.TenancyID == "" {
		return nil, fmt.Errorf("tenancyID is required")
	}
	if cfg.UserID == "" {
		return nil, fmt.Errorf("userID is required")
	}
	if cfg.Region == "" {
		cfg.Region = "us-ashburn-1" // Default region
	}
	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}

	c := &Client{
		tenancyID:     cfg.TenancyID,
		userID:        cfg.UserID,
		region:        cfg.Region,
		fingerprint:   cfg.Fingerprint,
		privateKeyPEM: cfg.PrivateKeyPEM,
		namespace:     cfg.Namespace,
		clusterOCID:   cfg.ClusterOCID,
		kubeconfig:    cfg.Kubeconfig,
	}

	// If kubeconfig is provided, initialize K8s client
	if len(cfg.Kubeconfig) > 0 {
		k8sClient, err := k8s.NewClientFromKubeconfig(cfg.Kubeconfig)
		if err != nil {
			return nil, fmt.Errorf("failed to create K8s client from kubeconfig: %w", err)
		}
		c.k8sClient = k8sClient
	}

	return c, nil
}

// DeployJob deploys a job to Oracle Cloud OKE cluster
func (c *Client) DeployJob(ctx context.Context, resource interface{}) error {
	// Ensure K8s client is initialized
	if c.k8sClient == nil {
		return fmt.Errorf("K8s client not initialized - provide kubeconfig in config")
	}

	// Convert resource to runtime.Object
	obj, ok := resource.(runtime.Object)
	if !ok {
		return fmt.Errorf("resource does not implement runtime.Object")
	}

	// Create the resource in the cluster
	if err := c.k8sClient.CreateResource(ctx, obj); err != nil {
		return fmt.Errorf("failed to deploy job to OKE: %w", err)
	}

	return nil
}

// GetJobStatus retrieves the status of a job from Oracle Cloud
func (c *Client) GetJobStatus(ctx context.Context, jobName, apiVersion, kind string) (string, error) {
	// Ensure K8s client is initialized
	if c.k8sClient == nil {
		return "", fmt.Errorf("K8s client not initialized - provide kubeconfig in config")
	}

	// Get the resource from the cluster
	resource, err := c.k8sClient.GetResource(ctx, apiVersion, kind, c.namespace, jobName)
	if err != nil {
		return "", fmt.Errorf("failed to get job status from OKE: %w", err)
	}

	// Extract status from unstructured resource
	u, ok := resource.(*unstructured.Unstructured)
	if !ok {
		return "", fmt.Errorf("unexpected resource type")
	}

	// Try to get status.conditions or status.phase
	status, found, err := unstructured.NestedString(u.Object, "status", "phase")
	if err == nil && found && status != "" {
		return mapK8sStatusToCommon(status), nil
	}

	// Check conditions for job-like resources
	conditions, found, err := unstructured.NestedSlice(u.Object, "status", "conditions")
	if err == nil && found && len(conditions) > 0 {
		return extractStatusFromConditions(conditions), nil
	}

	return "unknown", nil
}

// DeleteJob deletes a job from Oracle Cloud
func (c *Client) DeleteJob(ctx context.Context, jobName, apiVersion, kind string) error {
	// Ensure K8s client is initialized
	if c.k8sClient == nil {
		return fmt.Errorf("K8s client not initialized - provide kubeconfig in config")
	}

	// Create unstructured object for deletion
	u := &unstructured.Unstructured{}
	u.SetAPIVersion(apiVersion)
	u.SetKind(kind)
	u.SetName(jobName)
	u.SetNamespace(c.namespace)

	// Delete using runtime client
	if err := c.k8sClient.GetRuntimeClient().Delete(ctx, u); err != nil {
		return fmt.Errorf("failed to delete job from OKE: %w", err)
	}

	return nil
}

// GetClusterInfo retrieves information about the OKE cluster
func (c *Client) GetClusterInfo(ctx context.Context) (map[string]interface{}, error) {
	// Ensure K8s client is initialized
	if c.k8sClient == nil {
		return nil, fmt.Errorf("K8s client not initialized - provide kubeconfig in config")
	}

	// Get cluster version info
	version, err := c.k8sClient.GetClientset().Discovery().ServerVersion()
	if err != nil {
		return nil, fmt.Errorf("failed to get cluster version: %w", err)
	}

	// Get node count
	nodes, err := c.k8sClient.GetClientset().CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list nodes: %w", err)
	}

	info := map[string]interface{}{
		"provider":          "oracle",
		"region":            c.region,
		"clusterOCID":       c.clusterOCID,
		"kubernetesVersion": version.GitVersion,
		"nodeCount":         len(nodes.Items),
		"namespace":         c.namespace,
	}

	return info, nil
}

// getOKEClusterClient returns the Kubernetes client for the OKE cluster
func (c *Client) getOKEClusterClient(ctx context.Context) (*k8s.Client, error) {
	if c.k8sClient != nil {
		return c.k8sClient, nil
	}

	// If kubeconfig not provided, generate using OCI SDK
	if c.clusterOCID == "" {
		return nil, fmt.Errorf("clusterOCID is required to generate kubeconfig")
	}

	// Create OCI configuration provider
	configProvider, err := c.createOCIConfigProvider()
	if err != nil {
		return nil, fmt.Errorf("failed to create OCI config provider: %w", err)
	}

	// Create Container Engine client
	ceClient, err := containerengine.NewContainerEngineClientWithConfigurationProvider(configProvider)
	if err != nil {
		return nil, fmt.Errorf("failed to create Container Engine client: %w", err)
	}

	// Generate kubeconfig using OCI SDK
	kubeconfigBytes, err := c.generateKubeconfig(ctx, ceClient)
	if err != nil {
		return nil, fmt.Errorf("failed to generate kubeconfig: %w", err)
	}

	// Create K8s client from kubeconfig
	k8sClient, err := k8s.NewClientFromKubeconfig(kubeconfigBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to create K8s client from kubeconfig: %w", err)
	}

	c.k8sClient = k8sClient
	c.kubeconfig = kubeconfigBytes

	return c.k8sClient, nil
}

// createOCIConfigProvider creates an OCI configuration provider from client credentials
func (c *Client) createOCIConfigProvider() (common.ConfigurationProvider, error) {
	if c.privateKeyPEM == "" {
		return nil, fmt.Errorf("privateKeyPEM is required for OCI authentication")
	}
	if c.fingerprint == "" {
		return nil, fmt.Errorf("fingerprint is required for OCI authentication")
	}

	// Create a raw configuration provider with the provided credentials
	configProvider := common.NewRawConfigurationProvider(
		c.tenancyID,
		c.userID,
		c.region,
		c.fingerprint,
		c.privateKeyPEM,
		nil, // passphrase
	)

	return configProvider, nil
}

// generateKubeconfig generates kubeconfig for an OKE cluster using the OCI SDK
func (c *Client) generateKubeconfig(ctx context.Context, ceClient containerengine.ContainerEngineClient) ([]byte, error) {
	// Create the kubeconfig request
	// Using TOKEN_EXCHANGE_PUBLIC_ENDPOINT for public cluster access
	request := containerengine.CreateKubeconfigRequest{
		ClusterId: common.String(c.clusterOCID),
		CreateClusterKubeconfigContentDetails: containerengine.CreateClusterKubeconfigContentDetails{
			TokenVersion: common.String("2.0.0"),
			Expiration:   common.Int(60 * 60 * 24), // 24 hours in seconds
			Endpoint:     containerengine.CreateClusterKubeconfigContentDetailsEndpointPublicEndpoint,
		},
	}

	// Call the OCI API to generate kubeconfig
	response, err := ceClient.CreateKubeconfig(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("failed to call CreateKubeconfig: %w", err)
	}

	// Read the kubeconfig content from the response
	defer response.Content.Close()
	kubeconfigBytes, err := io.ReadAll(response.Content)
	if err != nil {
		return nil, fmt.Errorf("failed to read kubeconfig content: %w", err)
	}

	return kubeconfigBytes, nil
}

// SetKubeconfig allows setting kubeconfig after client creation
func (c *Client) SetKubeconfig(kubeconfig []byte) error {
	k8sClient, err := k8s.NewClientFromKubeconfig(kubeconfig)
	if err != nil {
		return fmt.Errorf("failed to create K8s client from kubeconfig: %w", err)
	}
	c.k8sClient = k8sClient
	c.kubeconfig = kubeconfig
	return nil
}

// mapK8sStatusToCommon maps Kubernetes status phases to common status strings
func mapK8sStatusToCommon(status string) string {
	status = strings.ToLower(status)
	switch {
	case status == "running" || status == "active":
		return "running"
	case status == "succeeded" || status == "complete" || status == "completed":
		return "succeeded"
	case status == "failed" || status == "error":
		return "failed"
	case status == "pending" || status == "waiting":
		return "pending"
	case status == "terminating" || status == "deleting":
		return "terminating"
	default:
		return status
	}
}

// extractStatusFromConditions extracts status from K8s conditions
func extractStatusFromConditions(conditions []interface{}) string {
	for _, cond := range conditions {
		condMap, ok := cond.(map[string]interface{})
		if !ok {
			continue
		}

		condType, _ := condMap["type"].(string)
		condStatus, _ := condMap["status"].(string)

		if condStatus != "True" {
			continue
		}

		switch strings.ToLower(condType) {
		case "succeeded", "complete":
			return "succeeded"
		case "failed":
			return "failed"
		case "running":
			return "running"
		}
	}
	return "pending"
}
