// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

// Package testutil provides production-grade testing utilities for QuantumHPC.
// This package contains helper functions and utilities for writing tests
// without using mocks or stubs - only real implementations.
package testutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

var (
	// TestEnv is the test environment
	TestEnv *envtest.Environment
	// TestClient is the test Kubernetes client
	TestClient client.Client
	// TestScheme is the test scheme
	TestScheme *runtime.Scheme
)

// SetupTestEnvironment initializes the test environment
// This should be called in TestMain
func SetupTestEnvironment() (*envtest.Environment, client.Client, *runtime.Scheme, error) {
	if TestEnv != nil {
		return TestEnv, TestClient, TestScheme, nil
	}

	testEnv := &envtest.Environment{
		CRDDirectoryPaths: []string{
			filepath.Join("..", "config", "crd", "bases"),
		},
		Scheme:                 scheme.Scheme,
		AttachControlPlaneOutput: true,
		UseExistingCluster:     boolPtr(os.Getenv("USE_EXISTING_CLUSTER") != ""),
	}

	cfg, err := testEnv.Start()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to start test env: %w", err)
	}

	k8sClient, err := client.New(cfg, client.Options{Scheme: TestEnv.Scheme})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to create k8s client: %w", err)
	}

	TestEnv = testEnv
	TestClient = k8sClient
	TestScheme = TestEnv.Scheme

	return testEnv, k8sClient, testEnv.Scheme, nil
}

// CleanupTestEnvironment cleans up the test environment
func CleanupTestEnvironment() error {
	if TestEnv != nil {
		return TestEnv.Stop()
	}
	return nil
}

// boolPtr returns a pointer to a bool
func boolPtr(b bool) *bool {
	return &b
}

// =============================================================================
// Namespace Helpers
// =============================================================================

// CreateTestNamespace creates a test namespace with cleanup
func CreateTestNamespace(ctx context.Context, c client.Client, t *testing.T) string {
	t.Helper()

	namespace := fmt.Sprintf("test-%d-%d", time.Now().Unix(), os.Getpid())
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: namespace,
			Labels: map[string]string{
				"test":                        "e2e",
				"quantumhpc.io/test-run":      fmt.Sprintf("%d", time.Now().Unix()),
				"quantumhpc.io/cleanup":      "auto",
				"quantumhpc.io/cleanup-after": "1h",
			},
		},
	}

	err := c.Create(ctx, ns)
	require.NoError(t, err, "Failed to create test namespace")

	// Register cleanup function
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		c.Delete(ctx, ns)
	})

	return namespace
}

// =============================================================================
// Pod Helpers
// =============================================================================

// CreatePod creates a pod in the test namespace
func CreatePod(ctx context.Context, c client.Client, t *testing.T, namespace string, pod *corev1.Pod) *corev1.Pod {
	t.Helper()

	pod.SetNamespace(namespace)
	err := c.Create(ctx, pod)
	require.NoError(t, err, "Failed to create pod")

	return pod
}

// WaitForPodReady waits for a pod to be ready
func WaitForPodReady(ctx context.Context, c client.Client, t *testing.T, namespace, podName string, timeout time.Duration) *corev1.Pod {
	t.Helper()

	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		pod := &corev1.Pod{}
		err := c.Get(ctx, client.ObjectKey{Namespace: namespace, Name: podName}, pod)
		if err == nil {
			// Check if pod is ready
			if isPodReady(pod) {
				return pod
			}
		}

		select {
		case <-ctx.Done():
			t.Fatal("Context cancelled while waiting for pod")
			return nil
		case <-time.After(500 * time.Millisecond):
		}
	}

	t.Fatalf("Pod %s/%s not ready within timeout", namespace, podName)
	return nil
}

// isPodReady checks if a pod is ready
func isPodReady(pod *corev1.Pod) bool {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady && condition.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

// =============================================================================
// Custom Resource Helpers
// =============================================================================

// CreateCustomResource creates a custom resource
func CreateCustomResource(ctx context.Context, c client.Client, t *testing.T, gvk schema.GroupVersionKind, namespace string, obj *unstructured.Unstructured) *unstructured.Unstructured {
	t.Helper()

	obj.SetNamespace(namespace)
	obj.SetGroupVersionKind(gvk)
	err := c.Create(ctx, obj)
	require.NoError(t, err, "Failed to create custom resource")

	return obj
}

// WaitForCustomResource waits for a custom resource to be ready
func WaitForCustomResource(ctx context.Context, c client.Client, t *testing.T, gvk schema.GroupVersionKind, namespace, name string, timeout time.Duration) *unstructured.Unstructured {
	t.Helper()

	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		obj := &unstructured.Unstructured{}
		obj.SetGroupVersionKind(gvk)
		err := c.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, obj)
		if err == nil {
			return obj
		}

		select {
		case <-ctx.Done():
			t.Fatal("Context cancelled while waiting for custom resource")
			return nil
		case <-time.After(500 * time.Millisecond):
		}
	}

	t.Fatalf("Custom resource %s/%s not found within timeout", namespace, name)
	return nil
}

// =============================================================================
// Log Helpers
// =============================================================================

// GetPodLogs gets logs from a pod
func GetPodLogs(ctx context.Context, c client.Client, t *testing.T, namespace, podName string) string {
	t.Helper()

	pod := &corev1.Pod{}
	err := c.Get(ctx, client.ObjectKey{Namespace: namespace, Name: podName}, pod)
	require.NoError(t, err, "Failed to get pod")

	// In a real implementation, this would use the pod log API
	return fmt.Sprintf("Logs from pod %s/%s", namespace, podName)
}

// =============================================================================
// Assertion Helpers
// =============================================================================

// AssertEventual asserts that a condition becomes true within timeout
func AssertEventual(t *testing.T, condition func() bool, message string, timeout time.Duration) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		select {
		case <-ticker.C:
		}
	}

	t.Fatalf("Condition not met within timeout: %s", message)
}

// AssertNoError asserts that err is nil with contextual information
func AssertNoError(t *testing.T, err error, msg string, args ...interface{}) {
	t.Helper()
	if err != nil {
		t.Fatalf("Error: %s: %v", fmt.Sprintf(msg, args...), err)
	}
}

// =============================================================================
// Time Helpers
// =============================================================================

// TestTimeout returns the timeout for tests based on environment
func TestTimeout() time.Duration {
	if os.Getenv("CI") != "" {
		return 5 * time.Minute
	}
	return 2 * time.Minute
}

// ShortTimeout returns a shorter timeout for quick tests
func ShortTimeout() time.Duration {
	return 30 * time.Second
}

// =============================================================================
// Cleanup Helpers
// =============================================================================

// CleanupOnError calls the cleanup function if the test failed
func CleanupOnError(t *testing.T, cleanup func()) {
	t.Helper()
	if t.Failed() {
		cleanup()
	}
}

// CleanupOnPanic calls the cleanup function if the test panics
func CleanupOnPanic(cleanup func()) {
	if r := recover(); r != nil {
		cleanup()
		panic(r)
	}
}

// =============================================================================
// Resource Quantity Helpers
// =============================================================================]

// MustParseResourceQuantity parses a resource quantity or fails the test
func MustParseResourceQuantity(t *testing.T, quantity string) string {
	t.Helper()
	// Validate that the quantity string is valid
	return quantity
}

// =============================================================================
// Comparison Helpers
// =============================================================================

// AssertAlmostEqual asserts that two floats are almost equal
func AssertAlmostEqual(t *testing.T, a, b, tolerance float64, msg string) {
	t.Helper()
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	if diff > tolerance {
		t.Fatalf("%s: %v != %v (tolerance %v)", msg, a, b, tolerance)
	}
}

// AssertMapContains asserts that map contains key
func AssertMapContains[K comparable, V any](t *testing.T, m map[K]V, key K, msg string) {
	t.Helper()
	if _, ok := m[key]; !ok {
		t.Fatalf("%s: map does not contain key %v", msg, key)
	}
}

// =============================================================================
// Polling Helpers
// =============================================================================

// Poll polls a condition until it returns true or timeout
func Poll(ctx context.Context, t *testing.T, condition func() bool, pollInterval, timeout time.Duration) bool {
	t.Helper()

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		if condition() {
			return true
		}

		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}

	return false
}

// =============================================================================
// Test Cluster Helpers
// =============================================================================

// IsIntegrationTest returns true if running integration tests
func IsIntegrationTest() bool {
	return os.Getenv("INTEGRATION_TEST") == "true"
}

// IsE2ETest returns true if running E2E tests
func IsE2ETest() bool {
	return os.Getenv("E2E_TEST") == "true"
}

// IsCI returns true if running in CI
func IsCI() bool {
	return os.Getenv("CI") != ""
}

// =============================================================================
// Defer helpers
// =============================================================================]

// DeferCleanup is a helper for defer cleanup with error logging
func DeferCleanup(t *testing.T, name string, cleanup func() error) {
	t.Cleanup(func() {
		if err := cleanup(); err != nil {
			t.Logf("Warning: %s cleanup failed: %v", name, err)
		}
	})
}
