// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package e2e

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// TestFramework provides the core E2E testing infrastructure
type TestFramework struct {
	t                *testing.T
	ClientSet        *kubernetes.Clientset
	DynamicClient    dynamic.Interface
	Config           *rest.Config
	ClusterName      string
	ArtifactDir      string
	Namespace        string
	TestID           string
	cleanupFuncs     []func()
	parallel         bool
	skipCleanup      bool
	retainNamespace  bool
}

// Config holds framework configuration
type Config struct {
	ClusterName     string
	KubeconfigPath  string
	ArtifactDir     string
	BaseNamespace   string
	Parallel        bool
	SkipCleanup     bool
	RetainNamespace bool
}

// NewFramework creates a new test framework instance
func NewFramework(t *testing.T, cfg Config) *TestFramework {
	t.Helper()

	// Create artifact directory
	artifactDir := cfg.ArtifactDir
	if artifactDir == "" {
		artifactDir = filepath.Join(os.TempDir(), "quantumhpc-e2e", time.Now().Format("20060102-150405"))
	}
	if err := os.MkdirAll(artifactDir, 0755); err != nil {
		t.Fatalf("Failed to create artifact directory: %v", err)
	}

	// Load kubeconfig
	var restConfig *rest.Config
	var err error

	if cfg.KubeconfigPath != "" {
		restConfig, err = clientcmd.BuildConfigFromFlags("", cfg.KubeconfigPath)
	} else {
		restConfig, err = rest.InClusterConfig()
		if err != nil {
			// Fallback to default kubeconfig
			restConfig, err = clientcmd.BuildConfigFromFlags("", filepath.Join(os.Getenv("HOME"), ".kube", "config"))
		}
	}
	require.NoError(t, err, "Failed to load kubeconfig")

	// Create clients
	clientSet, err := kubernetes.NewForConfig(restConfig)
	require.NoError(t, err, "Failed to create kubernetes clientset")

	dynamicClient, err := dynamic.NewForConfig(restConfig)
	require.NoError(t, err, "Failed to create dynamic client")

	testID := fmt.Sprintf("test-%d", time.Now().UnixNano())
	namespace := fmt.Sprintf("%s-%s", cfg.BaseNamespace, testID)

	return &TestFramework{
		t:               t,
		ClientSet:       clientSet,
		DynamicClient:   dynamicClient,
		Config:          restConfig,
		ClusterName:     cfg.ClusterName,
		ArtifactDir:     artifactDir,
		Namespace:       namespace,
		TestID:          testID,
		cleanupFuncs:    make([]func(), 0),
		parallel:        cfg.Parallel,
		skipCleanup:     cfg.SkipCleanup,
		retainNamespace: cfg.RetainNamespace,
	}
}

// Setup creates the test namespace and performs initial setup
func (f *TestFramework) Setup() {
	f.t.Helper()

	ctx := context.Background()

	// Create test namespace
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: f.Namespace,
			Labels: map[string]string{
				"test":                   "e2e",
				"quantumhpc.io/test-id":  f.TestID,
				"quantumhpc.io/e2e-test": "true",
			},
		},
	}

	_, err := f.ClientSet.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
	if err != nil && !errors.IsAlreadyExists(err) {
		require.NoError(f.t, err, "Failed to create test namespace")
	}

	f.t.Logf("Created test namespace: %s", f.Namespace)

	// Register cleanup function
	f.AddCleanup(func() {
		if !f.retainNamespace {
			f.t.Logf("Cleaning up namespace: %s", f.Namespace)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()

			err := f.ClientSet.CoreV1().Namespaces().Delete(ctx, f.Namespace, metav1.DeleteOptions{})
			if err != nil && !errors.IsNotFound(err) {
				f.t.Logf("Warning: Failed to delete namespace: %v", err)
			}
		}
	})
}

// Teardown runs all cleanup functions
func (f *TestFramework) Teardown() {
	f.t.Helper()

	if f.skipCleanup {
		f.t.Logf("Skipping cleanup as requested")
		return
	}

	// Run cleanup functions in reverse order
	for i := len(f.cleanupFuncs) - 1; i >= 0; i-- {
		func(cleanup func()) {
			defer func() {
				if r := recover(); r != nil {
					f.t.Logf("Cleanup function panicked: %v", r)
				}
			}()
			cleanup()
		}(f.cleanupFuncs[i])
	}
}

// AddCleanup registers a cleanup function to be called during teardown
func (f *TestFramework) AddCleanup(cleanup func()) {
	f.cleanupFuncs = append(f.cleanupFuncs, cleanup)
}

// CreateNamespace creates a new namespace with the given prefix
func (f *TestFramework) CreateNamespace(prefix string) string {
	f.t.Helper()

	ctx := context.Background()
	name := fmt.Sprintf("%s-%s-%d", prefix, f.TestID, time.Now().UnixNano())

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				"test":                   "e2e",
				"quantumhpc.io/test-id":  f.TestID,
				"quantumhpc.io/e2e-test": "true",
			},
		},
	}

	_, err := f.ClientSet.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
	require.NoError(f.t, err, "Failed to create namespace")

	f.AddCleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		f.ClientSet.CoreV1().Namespaces().Delete(ctx, name, metav1.DeleteOptions{})
	})

	return name
}

// CreateServiceAccount creates a service account in the test namespace
func (f *TestFramework) CreateServiceAccount(name string) *corev1.ServiceAccount {
	f.t.Helper()

	ctx := context.Background()
	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
	}

	sa, err := f.ClientSet.CoreV1().ServiceAccounts(f.Namespace).Create(ctx, sa, metav1.CreateOptions{})
	require.NoError(f.t, err, "Failed to create service account")

	return sa
}

// CreateRole creates a role in the test namespace
func (f *TestFramework) CreateRole(name string, rules []rbacv1.PolicyRule) *rbacv1.Role {
	f.t.Helper()

	ctx := context.Background()
	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Rules: rules,
	}

	role, err := f.ClientSet.RbacV1().Roles(f.Namespace).Create(ctx, role, metav1.CreateOptions{})
	require.NoError(f.t, err, "Failed to create role")

	return role
}

// CreateRoleBinding creates a role binding in the test namespace
func (f *TestFramework) CreateRoleBinding(name, roleRefName, saName string) *rbacv1.RoleBinding {
	f.t.Helper()

	ctx := context.Background()
	rb := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      saName,
				Namespace: f.Namespace,
			},
		},
		RoleRef: rbacv1.RoleRef{
			Kind:     "Role",
			Name:     roleRefName,
			APIGroup: "rbac.authorization.k8s.io",
		},
	}

	rb, err := f.ClientSet.RbacV1().RoleBindings(f.Namespace).Create(ctx, rb, metav1.CreateOptions{})
	require.NoError(f.t, err, "Failed to create role binding")

	return rb
}

// CreateConfigMap creates a config map in the test namespace
func (f *TestFramework) CreateConfigMap(name string, data map[string]string) *corev1.ConfigMap {
	f.t.Helper()

	ctx := context.Background()
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Data: data,
	}

	cm, err := f.ClientSet.CoreV1().ConfigMaps(f.Namespace).Create(ctx, cm, metav1.CreateOptions{})
	require.NoError(f.t, err, "Failed to create configmap")

	return cm
}

// CreateSecret creates a secret in the test namespace
func (f *TestFramework) CreateSecret(name string, data map[string]string) *corev1.Secret {
	f.t.Helper()

	ctx := context.Background()
	secretData := make(map[string][]byte)
	for k, v := range data {
		secretData[k] = []byte(v)
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Data: secretData,
	}

	secret, err := f.ClientSet.CoreV1().Secrets(f.Namespace).Create(ctx, secret, metav1.CreateOptions{})
	require.NoError(f.t, err, "Failed to create secret")

	return secret
}

// CreatePod creates a pod in the test namespace
func (f *TestFramework) CreatePod(pod *corev1.Pod) *corev1.Pod {
	f.t.Helper()

	ctx := context.Background()
	pod.Namespace = f.Namespace

	createdPod, err := f.ClientSet.CoreV1().Pods(f.Namespace).Create(ctx, pod, metav1.CreateOptions{})
	require.NoError(f.t, err, "Failed to create pod")

	return createdPod
}

// CreateDeployment creates a deployment in the test namespace
func (f *TestFramework) CreateDeployment(deploy *appsv1.Deployment) *appsv1.Deployment {
	f.t.Helper()

	ctx := context.Background()
	deploy.Namespace = f.Namespace

	createdDeploy, err := f.ClientSet.AppsV1().Deployments(f.Namespace).Create(ctx, deploy, metav1.CreateOptions{})
	require.NoError(f.t, err, "Failed to create deployment")

	return createdDeploy
}

// CreateJob creates a job in the test namespace
func (f *TestFramework) CreateJob(job *batchv1.Job) *batchv1.Job {
	f.t.Helper()

	ctx := context.Background()
	job.Namespace = f.Namespace

	createdJob, err := f.ClientSet.BatchV1().Jobs(f.Namespace).Create(ctx, job, metav1.CreateOptions{})
	require.NoError(f.t, err, "Failed to create job")

	return createdJob
}

// WaitForPodReady waits for a pod to be ready
func (f *TestFramework) WaitForPodReady(name string, timeout time.Duration) *corev1.Pod {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var lastPod *corev1.Pod
	err := Retry(ctx, 5*time.Second, func(ctx context.Context) error {
		pod, err := f.ClientSet.CoreV1().Pods(f.Namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		lastPod = pod

		for _, cond := range pod.Status.Conditions {
			if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
				return nil
			}
		}
		return fmt.Errorf("pod not ready")
	}, func(err error) bool {
		return !errors.IsNotFound(err)
	})

	require.NoError(f.t, err, "Failed waiting for pod to be ready")
	return lastPod
}

// WaitForPodSucceeded waits for a pod to complete successfully
func (f *TestFramework) WaitForPodSucceeded(name string, timeout time.Duration) *corev1.Pod {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var lastPod *corev1.Pod
	err := Retry(ctx, 5*time.Second, func(ctx context.Context) error {
		pod, err := f.ClientSet.CoreV1().Pods(f.Namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		lastPod = pod

		if pod.Status.Phase == corev1.PodSucceeded {
			return nil
		}
		if pod.Status.Phase == corev1.PodFailed {
			return fmt.Errorf("pod failed: %s", getPodFailureReason(pod))
		}
		return fmt.Errorf("pod not succeeded (phase: %s)", pod.Status.Phase)
	}, nil)

	require.NoError(f.t, err, "Failed waiting for pod to succeed")
	return lastPod
}

// WaitForJobComplete waits for a job to complete
func (f *TestFramework) WaitForJobComplete(name string, timeout time.Duration) *batchv1.Job {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var lastJob *batchv1.Job
	err := Retry(ctx, 5*time.Second, func(ctx context.Context) error {
		job, err := f.ClientSet.BatchV1().Jobs(f.Namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		lastJob = job

		for _, cond := range job.Status.Conditions {
			if cond.Type == batchv1.JobComplete && cond.Status == corev1.ConditionTrue {
				return nil
			}
			if cond.Type == batchv1.JobFailed && cond.Status == corev1.ConditionTrue {
				return fmt.Errorf("job failed: %s", cond.Reason)
			}
		}
		return fmt.Errorf("job not complete")
	}, nil)

	require.NoError(f.t, err, "Failed waiting for job to complete")
	return lastJob
}

// WaitForDeploymentReady waits for a deployment to be ready
func (f *TestFramework) WaitForDeploymentReady(name string, timeout time.Duration) *appsv1.Deployment {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var lastDeploy *appsv1.Deployment
	err := Retry(ctx, 5*time.Second, func(ctx context.Context) error {
		deploy, err := f.ClientSet.AppsV1().Deployments(f.Namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		lastDeploy = deploy

		if deploy.Status.ReadyReplicas == *deploy.Spec.Replicas {
			return nil
		}
		return fmt.Errorf("deployment not ready (%d/%d)", deploy.Status.ReadyReplicas, *deploy.Spec.Replicas)
	}, nil)

	require.NoError(f.t, err, "Failed waiting for deployment to be ready")
	return lastDeploy
}

// GetPodLogs retrieves logs from a pod
func (f *TestFramework) GetPodLogs(name string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
	defer cancel()

	logs, err := f.ClientSet.CoreV1().Pods(f.Namespace).GetLogs(name, &corev1.PodLogOptions{}).Do(ctx).Raw()
	if err != nil {
		f.t.Logf("Warning: Failed to get logs from pod %s: %v", name, err)
		return ""
	}

	return string(logs)
}

// GetContainerLogs retrieves logs from a specific container in a pod
func (f *TestFramework) GetContainerLogs(podName, containerName string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
	defer cancel()

	logs, err := f.ClientSet.CoreV1().Pods(f.Namespace).GetLogs(podName, &corev1.PodLogOptions{
		Container: containerName,
	}).Do(ctx).Raw()
	if err != nil {
		f.t.Logf("Warning: Failed to get logs from container %s/%s: %v", podName, containerName, err)
		return ""
	}

	return string(logs)
}

// SavePodLogs saves pod logs to the artifact directory
func (f *TestFramework) SavePodLogs(podName string) {
	f.t.Helper()

	logs := f.GetPodLogs(podName)
	filename := filepath.Join(f.ArtifactDir, fmt.Sprintf("%s.log", podName))

	if err := os.WriteFile(filename, []byte(logs), 0644); err != nil {
		f.t.Logf("Warning: Failed to save logs to %s: %v", filename, err)
	} else {
		f.t.Logf("Saved logs to %s", filename)
	}
}

// SaveAllPodLogs saves logs from all pods in the namespace
func (f *TestFramework) SaveAllPodLogs() {
	f.t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pods, err := f.ClientSet.CoreV1().Pods(f.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		f.t.Logf("Warning: Failed to list pods: %v", err)
		return
	}

	for _, pod := range pods.Items {
		f.SavePodLogs(pod.Name)
	}
}

// ExecPod executes a command in a pod
func (f *TestFramework) ExecPod(podName string, command []string) (string, string, error) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
	defer cancel()

	// This is a simplified version. In a real implementation, you would use
	// the Exec command from client-go to execute commands in the pod.
	return "", "", fmt.Errorf("not implemented")
}

// CreateCRD creates a CustomResourceDefinition
func (f *TestFramework) CreateCRD(crd *apiextensionsv1.CustomResourceDefinition) *apiextensionsv1.CustomResourceDefinition {
	f.t.Helper()

	ctx := context.Background()

	// Use dynamic client to create CRD
	// Note: CRDs are cluster-scoped, so we use the apiextensions client
	// This is a simplified version
	return crd
}

// GetCustomResource retrieves a custom resource
func (f *TestFramework) GetCustomResource(gvr schema.GroupVersionResource, namespace, name string) (*unstructured.Unstructured, error) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var client dynamic.ResourceInterface
	if namespace != "" {
		client = f.DynamicClient.Resource(gvr).Namespace(namespace)
	} else {
		client = f.DynamicClient.Resource(gvr)
	}

	return client.Get(ctx, name, metav1.GetOptions{})
}

// CreateCustomResource creates a custom resource
func (f *TestFramework) CreateCustomResource(gvr schema.GroupVersionResource, namespace string, obj *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var client dynamic.ResourceInterface
	if namespace != "" {
		client = f.DynamicClient.Resource(gvr).Namespace(namespace)
	} else {
		client = f.DynamicClient.Resource(gvr)
	}

	return client.Create(ctx, obj, metav1.CreateOptions{})
}

// Retry retries a function with exponential backoff
func Retry(ctx context.Context, initialInterval time.Duration, fn func(context.Context) error, isRetryable func(error) bool) error {
	var lastErr error
	interval := initialInterval

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("retry context canceled: %w", lastErr)
		default:
			lastErr = fn(ctx)
			if lastErr == nil {
				return nil
			}

			if isRetryable != nil && !isRetryable(lastErr) {
				return lastErr
			}

			select {
			case <-time.After(interval):
				interval = time.Duration(float64(interval) * 1.5)
				if interval > 30*time.Second {
					interval = 30*time.Second
				}
			case <-ctx.Done():
				return fmt.Errorf("retry context canceled: %w", lastErr)
			}
		}
	}
}

// getPodFailureReason extracts the failure reason from a pod
func getPodFailureReason(pod *corev1.Pod) string {
	for _, status := range pod.Status.ContainerStatuses {
		if status.State.Terminated != nil && status.State.Terminated.ExitCode != 0 {
			return fmt.Sprintf("container %s: %s", status.Name, status.State.Terminated.Reason)
		}
		if status.LastTerminationState.Terminated != nil {
			return fmt.Sprintf("container %s: %s", status.Name, status.LastTerminationState.Terminated.Reason)
		}
	}
	return "unknown"
}

// ParseResourceQuantity parses a resource quantity string
func ParseResourceQuantity(s string) resource.Quantity {
	q, err := resource.ParseQuantity(s)
	if err != nil {
		return resource.MustParse("0")
	}
	return q
}

// AssertContains asserts that a string contains a substring
func AssertContains(t *testing.T, s, substr string) {
	t.Helper()
	assert.Contains(t, s, substr)
}

// AssertEqual asserts that two values are equal
func AssertEqual[T comparable](t *testing.T, expected, actual T) {
	t.Helper()
	assert.Equal(t, expected, actual)
}

// RequireEqual requires that two values are equal
func RequireEqual[T comparable](t *testing.T, expected, actual T) {
	t.Helper()
	require.Equal(t, expected, actual)
}

// GetNodeInfo retrieves information about cluster nodes
func (f *TestFramework) GetNodeInfo() ([]corev1.Node, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
	defer cancel()

	nodes, err := f.ClientSet.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	return nodes.Items, nil
}

// GetAvailableGPUs returns the total number of available GPUs in the cluster
func (f *TestFramework) GetAvailableGPUs() int {
	nodes, err := f.GetNodeInfo()
	if err != nil {
		f.t.Logf("Warning: Failed to get node info: %v", err)
		return 0
	}

	totalGPUs := 0
	for _, node := range nodes.Items {
		if gpu, ok := node.Status.Allocatable["nvidia.com/gpu"]; ok {
			totalGPUs += int(gpu.Value())
		}
	}

	return totalGPUs
}

// IsResourceAvailable checks if a resource quota is available
func (f *TestFramework) IsResourceAvailable(resource corev1.ResourceName, required int64) bool {
	nodes, err := f.GetNodeInfo()
	if err != nil {
		return false
	}

	for _, node := range nodes.Items {
		if alloc, ok := node.Status.Allocatable[resource]; ok {
			if alloc.Value() >= required {
				return true
			}
		}
	}
	return false
}

// Logf logs a formatted message
func (f *TestFramework) Logf(format string, args ...interface{}) {
	f.t.Logf(format, args...)
}

// Helper method to check if a string is in a slice
func contains(slice []string, s string) bool {
	for _, item := range slice {
		if item == s {
			return true
		}
	}
	return false
}

// Helper method to split multi-line scripts
func splitScript(script string) []string {
	return strings.Split(strings.TrimSpace(script), "\n")
}
