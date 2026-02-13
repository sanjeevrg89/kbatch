// Package oracle provides client for interacting with Oracle Cloud Infrastructure (OCI)
// Kubernetes Engine (OKE) clusters. Oracle OKE is a managed Kubernetes service that
// supports standard kubeconfig-based access.
package oracle

import (
	"context"
	"fmt"

	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	// DefaultNamespace is the default namespace for Oracle OKE deployments
	DefaultNamespace = "default"

	// LabelOracleManaged indicates the resource is managed by Quantum on Oracle OKE
	LabelOracleManaged = "quantum.io/oracle-managed"

	// LabelOracleCluster indicates the Oracle OKE cluster name
	LabelOracleCluster = "quantum.io/oracle-cluster"
)

// Client wraps Kubernetes client functionality for Oracle OKE.
// Oracle OKE provides managed Kubernetes clusters accessible via standard kubeconfig.
type Client struct {
	k8sClient *k8s.Client
	namespace string
	cluster   string // OKE cluster name for tracking
}

// NewClient creates an Oracle OKE client from kubeconfig bytes.
// The kubeconfig should be obtained from Oracle Cloud Console or OCI CLI:
//
//	oci ce cluster create-kubeconfig --cluster-id <ocid> --file kubeconfig
func NewClient(kubeconfig []byte, namespace string) (*Client, error) {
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
		k8sClient: k8sClient,
		namespace: namespace,
	}, nil
}

// NewClientFromFile creates an Oracle OKE client from a kubeconfig file path.
func NewClientFromFile(kubeconfigPath string, namespace string) (*Client, error) {
	kubeconfig, err := LoadKubeconfigFromFile(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load kubeconfig: %w", err)
	}

	return NewClient(kubeconfig, namespace)
}

// SetClusterName sets the OKE cluster name for tracking labels
func (c *Client) SetClusterName(name string) {
	c.cluster = name
}

// DeployJob deploys a CRD to Oracle OKE.
// Supports PyTorchJob, RayJob, MPIJob, TensorFlowJob, etc.
func (c *Client) DeployJob(ctx context.Context, crd runtime.Object) error {
	// Add Oracle-specific labels
	if obj, ok := crd.(client.Object); ok {
		labels := obj.GetLabels()
		if labels == nil {
			labels = make(map[string]string)
		}
		labels[LabelOracleManaged] = "true"
		if c.cluster != "" {
			labels[LabelOracleCluster] = c.cluster
		}
		obj.SetLabels(labels)

		// Set namespace if not set
		if obj.GetNamespace() == "" {
			obj.SetNamespace(c.namespace)
		}
	}

	return c.k8sClient.CreateResource(ctx, crd)
}

// DeployUnstructured deploys an unstructured Kubernetes resource to Oracle OKE.
// This is useful when you have CRDs as YAML or JSON.
func (c *Client) DeployUnstructured(ctx context.Context, obj *unstructured.Unstructured) error {
	// Add Oracle-specific labels
	labels := obj.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels[LabelOracleManaged] = "true"
	if c.cluster != "" {
		labels[LabelOracleCluster] = c.cluster
	}
	obj.SetLabels(labels)

	// Set namespace if not set
	if obj.GetNamespace() == "" {
		obj.SetNamespace(c.namespace)
	}

	return c.k8sClient.CreateResource(ctx, obj)
}

// GetJobStatus gets status of a deployed job.
// Returns a human-readable status string: "Pending", "Running", "Succeeded", "Failed", "Unknown"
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

// DeleteJob deletes a job from Oracle OKE.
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

// GetPodLogs retrieves logs from a pod associated with a job.
func (c *Client) GetPodLogs(ctx context.Context, podName string) (string, error) {
	return c.k8sClient.GetPodLogsSimple(ctx, c.namespace, podName, false)
}

// ListJobs lists all jobs of a specific type in the namespace.
// Returns unstructured objects that can be inspected.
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

// ListManagedJobs lists all jobs managed by Quantum in the namespace.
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
		client.MatchingLabels{LabelOracleManaged: "true"},
	}

	if err := c.k8sClient.GetRuntimeClient().List(ctx, list, opts...); err != nil {
		return nil, fmt.Errorf("failed to list managed jobs: %w", err)
	}

	return list.Items, nil
}

// GetNamespace returns the current namespace.
func (c *Client) GetNamespace() string {
	return c.namespace
}

// GetK8sClient returns the underlying k8s client for advanced operations.
func (c *Client) GetK8sClient() *k8s.Client {
	return c.k8sClient
}

// Healthy checks if the connection to Oracle OKE is healthy.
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
