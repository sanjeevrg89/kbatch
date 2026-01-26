package k8s

import (
	"context"
	"fmt"
	"io"

	pytorchv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	rayv1 "github.com/ray-project/kuberay/ray-operator/apis/ray/v1"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"
)

// Client wraps Kubernetes client functionality
type Client struct {
	clientset     *kubernetes.Clientset
	runtimeClient client.Client
	config        *rest.Config
}

// NewClient creates a new Kubernetes client using default kubeconfig resolution
func NewClient() (*Client, error) {
	return NewClientWithKubeconfigPath("")
}

// NewClientWithKubeconfigPath creates a new Kubernetes client with an explicit kubeconfig path
// If kubeconfigPath is empty, uses default resolution (in-cluster, KUBECONFIG env, ~/.kube/config)
func NewClientWithKubeconfigPath(kubeconfigPath string) (*Client, error) {
	// Load kubeconfig from specified path or default locations
	config, err := getKubeConfigWithPath(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("failed to get kubeconfig: %w", err)
	}

	// Create clientset for core K8s resources
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create clientset: %w", err)
	}

	// Create runtime client for CRDs (PyTorchJob, RayJob, Kueue, etc.)
	scheme := runtime.NewScheme()

	// Add core K8s types
	if err := corev1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add core types to scheme: %w", err)
	}
	if err := appsv1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add apps types to scheme: %w", err)
	}
	if err := batchv1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add batch types to scheme: %w", err)
	}

	// Add Training Operator CRDs (PyTorch, TensorFlow, JAX, XGBoost, MPI, PaddlePaddle)
	if err := pytorchv1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add Training Operator types to scheme: %w", err)
	}

	// Add KubeRay CRDs
	if err := rayv1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add KubeRay types to scheme: %w", err)
	}

	// Add Kueue CRDs
	if err := kueuev1beta1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add Kueue to scheme: %w", err)
	}

	runtimeClient, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("failed to create runtime client: %w", err)
	}

	return &Client{
		clientset:     clientset,
		runtimeClient: runtimeClient,
		config:        config,
	}, nil
}

// NewClientFromKubeconfig creates a client from kubeconfig bytes
// This is useful when you have kubeconfig content (e.g., from CoreWeave, Crusoe, etc.)
func NewClientFromKubeconfig(kubeconfig []byte) (*Client, error) {
	// Parse kubeconfig from bytes
	config, err := clientcmd.RESTConfigFromKubeConfig(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	// Create clientset for core K8s resources
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create clientset: %w", err)
	}

	// Create runtime client for CRDs (PyTorchJob, RayJob, Kueue, etc.)
	scheme := runtime.NewScheme()

	// Add core K8s types
	if err := corev1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add core types to scheme: %w", err)
	}
	if err := appsv1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add apps types to scheme: %w", err)
	}
	if err := batchv1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add batch types to scheme: %w", err)
	}

	// Add Training Operator CRDs (PyTorch, TensorFlow, JAX, XGBoost, MPI, PaddlePaddle)
	if err := pytorchv1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add Training Operator types to scheme: %w", err)
	}

	// Add KubeRay CRDs
	if err := rayv1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add KubeRay types to scheme: %w", err)
	}

	// Add Kueue CRDs
	if err := kueuev1beta1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add Kueue to scheme: %w", err)
	}

	runtimeClient, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("failed to create runtime client: %w", err)
	}

	return &Client{
		clientset:     clientset,
		runtimeClient: runtimeClient,
		config:        config,
	}, nil
}

// getKubeConfig loads kubeconfig from default locations
func getKubeConfig() (*rest.Config, error) {
	return getKubeConfigWithPath("")
}

// getKubeConfigWithPath loads kubeconfig from a specific path, or uses defaults if path is empty
func getKubeConfigWithPath(kubeconfigPath string) (*rest.Config, error) {
	// If explicit path provided, use it
	if kubeconfigPath != "" {
		return clientcmd.BuildConfigFromFlags("", kubeconfigPath)
	}

	// Try in-cluster config first (when running inside K8s)
	config, err := rest.InClusterConfig()
	if err == nil {
		return config, nil
	}

	// Fall back to kubeconfig file (uses KUBECONFIG env var or ~/.kube/config)
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	configOverrides := &clientcmd.ConfigOverrides{}
	kubeConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, configOverrides)

	return kubeConfig.ClientConfig()
}

// GetPodLogsSimple gets logs from a pod as a string
func (c *Client) GetPodLogsSimple(ctx context.Context, namespace, podName string, follow bool) (string, error) {
	req := c.clientset.CoreV1().Pods(namespace).GetLogs(podName, &corev1.PodLogOptions{
		Follow: follow,
	})

	podLogs, err := req.Stream(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get pod logs: %w", err)
	}
	defer podLogs.Close()

	buf := make([]byte, 2000)
	var logs string
	for {
		numBytes, err := podLogs.Read(buf)
		if numBytes == 0 {
			break
		}
		if err != nil && err != io.EOF {
			return "", fmt.Errorf("failed to read pod logs: %w", err)
		}
		logs += string(buf[:numBytes])
		if err == io.EOF {
			break
		}
	}

	return logs, nil
}

// StreamPodLogs streams logs from a pod
func (c *Client) StreamPodLogs(ctx context.Context, namespace, podName string) (io.ReadCloser, error) {
	req := c.clientset.CoreV1().Pods(namespace).GetLogs(podName, &corev1.PodLogOptions{
		Follow: true,
	})

	return req.Stream(ctx)
}

// CreateResource creates any Kubernetes resource (generic method for all workload types)
func (c *Client) CreateResource(ctx context.Context, obj runtime.Object) error {
	clientObj, ok := obj.(client.Object)
	if !ok {
		return fmt.Errorf("object does not implement client.Object interface")
	}

	if err := c.runtimeClient.Create(ctx, clientObj); err != nil {
		return fmt.Errorf("failed to create resource: %w", err)
	}
	return nil
}

// CreatePyTorchJob creates a PyTorchJob in the cluster
func (c *Client) CreatePyTorchJob(ctx context.Context, job *pytorchv1.PyTorchJob) error {
	if err := c.runtimeClient.Create(ctx, job); err != nil {
		return fmt.Errorf("failed to create PyTorchJob: %w", err)
	}
	return nil
}

// GetPyTorchJob retrieves a PyTorchJob by name
func (c *Client) GetPyTorchJob(ctx context.Context, name, namespace string) (*pytorchv1.PyTorchJob, error) {
	job := &pytorchv1.PyTorchJob{}
	err := c.runtimeClient.Get(ctx, client.ObjectKey{
		Namespace: namespace,
		Name:      name,
	}, job)
	if err != nil {
		return nil, fmt.Errorf("failed to get PyTorchJob: %w", err)
	}
	return job, nil
}

// ListPyTorchJobs lists all PyTorchJobs in a namespace
func (c *Client) ListPyTorchJobs(ctx context.Context, namespace string) ([]pytorchv1.PyTorchJob, error) {
	jobList := &pytorchv1.PyTorchJobList{}
	err := c.runtimeClient.List(ctx, jobList, client.InNamespace(namespace))
	if err != nil {
		return nil, fmt.Errorf("failed to list PyTorchJobs: %w", err)
	}
	return jobList.Items, nil
}

// DeletePyTorchJob deletes a PyTorchJob
func (c *Client) DeletePyTorchJob(ctx context.Context, name, namespace string) error {
	job := &pytorchv1.PyTorchJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
	}
	if err := c.runtimeClient.Delete(ctx, job); err != nil {
		return fmt.Errorf("failed to delete PyTorchJob: %w", err)
	}
	return nil
}

// GetPodsForJob returns all pods associated with a PyTorchJob
func (c *Client) GetPodsForJob(ctx context.Context, jobName, namespace string) ([]corev1.Pod, error) {
	podList := &corev1.PodList{}
	err := c.runtimeClient.List(ctx, podList,
		client.InNamespace(namespace),
		client.MatchingLabels{
			"training.kubeflow.org/job-name": jobName,
		})
	if err != nil {
		return nil, fmt.Errorf("failed to list pods: %w", err)
	}
	return podList.Items, nil
}

// ListPods lists pods with optional label selector
func (c *Client) ListPods(ctx context.Context, namespace, labelSelector string) ([]corev1.Pod, error) {
	listOptions := metav1.ListOptions{}
	if labelSelector != "" {
		listOptions.LabelSelector = labelSelector
	}

	podList, err := c.clientset.CoreV1().Pods(namespace).List(ctx, listOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to list pods: %w", err)
	}

	return podList.Items, nil
}

// GetPodLogs streams logs from a pod with PodLogOptions
func (c *Client) GetPodLogs(ctx context.Context, namespace, podName string, opts *corev1.PodLogOptions) (io.ReadCloser, error) {
	req := c.clientset.CoreV1().Pods(namespace).GetLogs(podName, opts)

	stream, err := req.Stream(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to stream logs: %w", err)
	}

	return stream, nil
}

// GetJobStatus returns a human-readable status for a PyTorchJob
func GetJobStatus(job *pytorchv1.PyTorchJob) string {
	if job.Status.Conditions == nil || len(job.Status.Conditions) == 0 {
		return "Pending"
	}

	// Check latest condition
	for _, condition := range job.Status.Conditions {
		switch condition.Type {
		case pytorchv1.JobSucceeded:
			if condition.Status == corev1.ConditionTrue {
				return "Succeeded"
			}
		case pytorchv1.JobFailed:
			if condition.Status == corev1.ConditionTrue {
				return "Failed"
			}
		case pytorchv1.JobRunning:
			if condition.Status == corev1.ConditionTrue {
				return "Running"
			}
		}
	}

	return "Pending"
}

// GetNodeCount returns the total number of nodes (replicas) for a PyTorchJob
func GetNodeCount(job *pytorchv1.PyTorchJob) int {
	count := 0
	if job.Spec.PyTorchReplicaSpecs != nil {
		for _, spec := range job.Spec.PyTorchReplicaSpecs {
			if spec.Replicas != nil {
				count += int(*spec.Replicas)
			}
		}
	}
	return count
}

// GetGPUCount returns the total number of GPUs requested for a PyTorchJob
func GetGPUCount(job *pytorchv1.PyTorchJob) int {
	gpuCount := 0
	if job.Spec.PyTorchReplicaSpecs == nil {
		return 0
	}

	for _, spec := range job.Spec.PyTorchReplicaSpecs {
		if spec.Template.Spec.Containers == nil || len(spec.Template.Spec.Containers) == 0 {
			continue
		}

		container := spec.Template.Spec.Containers[0]
		if gpuResource, ok := container.Resources.Limits["nvidia.com/gpu"]; ok {
			gpusPerNode := int(gpuResource.Value())
			replicas := 1
			if spec.Replicas != nil {
				replicas = int(*spec.Replicas)
			}
			gpuCount += gpusPerNode * replicas
		}
	}

	return gpuCount
}

// Kueue Workload Operations

// CreateWorkload creates a Kueue Workload
func (c *Client) CreateWorkload(ctx context.Context, workload *kueuev1beta1.Workload) error {
	if err := c.runtimeClient.Create(ctx, workload); err != nil {
		return fmt.Errorf("failed to create Workload: %w", err)
	}
	return nil
}

// GetWorkload retrieves a Workload by name
func (c *Client) GetWorkload(ctx context.Context, name, namespace string) (*kueuev1beta1.Workload, error) {
	workload := &kueuev1beta1.Workload{}
	err := c.runtimeClient.Get(ctx, client.ObjectKey{
		Namespace: namespace,
		Name:      name,
	}, workload)
	if err != nil {
		return nil, fmt.Errorf("failed to get Workload: %w", err)
	}
	return workload, nil
}

// ListWorkloads lists all Workloads in a namespace
func (c *Client) ListWorkloads(ctx context.Context, namespace string) ([]kueuev1beta1.Workload, error) {
	workloadList := &kueuev1beta1.WorkloadList{}
	err := c.runtimeClient.List(ctx, workloadList, client.InNamespace(namespace))
	if err != nil {
		return nil, fmt.Errorf("failed to list Workloads: %w", err)
	}
	return workloadList.Items, nil
}

// DeleteWorkload deletes a Workload
func (c *Client) DeleteWorkload(ctx context.Context, name, namespace string) error {
	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
	}
	if err := c.runtimeClient.Delete(ctx, workload); err != nil {
		return fmt.Errorf("failed to delete Workload: %w", err)
	}
	return nil
}

// Kueue ClusterQueue Operations

// CreateClusterQueue creates a ClusterQueue
func (c *Client) CreateClusterQueue(ctx context.Context, cq *kueuev1beta1.ClusterQueue) error {
	if err := c.runtimeClient.Create(ctx, cq); err != nil {
		return fmt.Errorf("failed to create ClusterQueue: %w", err)
	}
	return nil
}

// GetClusterQueue retrieves a ClusterQueue by name
func (c *Client) GetClusterQueue(ctx context.Context, name string) (*kueuev1beta1.ClusterQueue, error) {
	cq := &kueuev1beta1.ClusterQueue{}
	err := c.runtimeClient.Get(ctx, client.ObjectKey{Name: name}, cq)
	if err != nil {
		return nil, fmt.Errorf("failed to get ClusterQueue: %w", err)
	}
	return cq, nil
}

// Kueue LocalQueue Operations

// CreateLocalQueue creates a LocalQueue
func (c *Client) CreateLocalQueue(ctx context.Context, lq *kueuev1beta1.LocalQueue) error {
	if err := c.runtimeClient.Create(ctx, lq); err != nil {
		return fmt.Errorf("failed to create LocalQueue: %w", err)
	}
	return nil
}

// GetLocalQueue retrieves a LocalQueue by name
func (c *Client) GetLocalQueue(ctx context.Context, name, namespace string) (*kueuev1beta1.LocalQueue, error) {
	lq := &kueuev1beta1.LocalQueue{}
	err := c.runtimeClient.Get(ctx, client.ObjectKey{
		Namespace: namespace,
		Name:      name,
	}, lq)
	if err != nil {
		return nil, fmt.Errorf("failed to get LocalQueue: %w", err)
	}
	return lq, nil
}

// Kueue ResourceFlavor Operations

// CreateResourceFlavor creates a ResourceFlavor
func (c *Client) CreateResourceFlavor(ctx context.Context, rf *kueuev1beta1.ResourceFlavor) error {
	if err := c.runtimeClient.Create(ctx, rf); err != nil {
		return fmt.Errorf("failed to create ResourceFlavor: %w", err)
	}
	return nil
}

// GetResourceFlavor retrieves a ResourceFlavor by name
func (c *Client) GetResourceFlavor(ctx context.Context, name string) (*kueuev1beta1.ResourceFlavor, error) {
	rf := &kueuev1beta1.ResourceFlavor{}
	err := c.runtimeClient.Get(ctx, client.ObjectKey{Name: name}, rf)
	if err != nil {
		return nil, fmt.Errorf("failed to get ResourceFlavor: %w", err)
	}
	return rf, nil
}

// GetRuntimeClient returns the controller-runtime client for direct access
func (c *Client) GetRuntimeClient() client.Client {
	return c.runtimeClient
}

// GetClientset returns the Kubernetes clientset for direct access
func (c *Client) GetClientset() *kubernetes.Clientset {
	return c.clientset
}

// GetResource retrieves a generic resource by GVK (Group/Version/Kind)
func (c *Client) GetResource(ctx context.Context, apiVersion, kind, namespace, name string) (runtime.Object, error) {
	// Use unstructured to retrieve generic resources
	u := &unstructured.Unstructured{}
	u.SetAPIVersion(apiVersion)
	u.SetKind(kind)

	err := c.runtimeClient.Get(ctx, client.ObjectKey{
		Namespace: namespace,
		Name:      name,
	}, u)
	if err != nil {
		return nil, fmt.Errorf("failed to get resource: %w", err)
	}

	return u, nil
}
