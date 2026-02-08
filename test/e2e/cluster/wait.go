// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package cluster

import (
	"context"
	"fmt"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
)

// Waiter provides wait functionality for Kubernetes resources
type Waiter struct {
	client    kubernetes.Interface
	t         *testing.T
	timeout   time.Duration
	interval  time.Duration
}

// NewWaiter creates a new waiter instance
func NewWaiter(t *testing.T, client kubernetes.Interface) *Waiter {
	return &Waiter{
		client:   client,
		t:        t,
		timeout:  5 * time.Minute,
		interval: 5 * time.Second,
	}
}

// WithTimeout sets the wait timeout
func (w *Waiter) WithTimeout(timeout time.Duration) *Waiter {
	w.timeout = timeout
	return w
}

// WithInterval sets the polling interval
func (w *Waiter) WithInterval(interval time.Duration) *Waiter {
	w.interval = interval
	return w
}

// WaitForPodReady waits for a pod to be ready
func (w *Waiter) WaitForPodReady(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for pod %s/%s to be ready", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		pod, err := w.client.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		// Check if pod is scheduled
		if pod.Spec.NodeName == "" {
			return false, nil
		}

		// Check pod phase
		if pod.Status.Phase == corev1.PodFailed {
			return false, fmt.Errorf("pod failed: %s", getPodFailureMessage(pod))
		}

		// Check if all containers are ready
		for _, cond := range pod.Status.Conditions {
			if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
				return true, nil
			}
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("pod %s/%s not ready: %w", namespace, name, err)
	}

	return nil
}

// WaitForPodSucceeded waits for a pod to complete successfully
func (w *Waiter) WaitForPodSucceeded(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for pod %s/%s to succeed", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		pod, err := w.client.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		switch pod.Status.Phase {
		case corev1.PodSucceeded:
			return true, nil
		case corev1.PodFailed:
			return false, fmt.Errorf("pod failed: %s", getPodFailureMessage(pod))
		default:
			return false, nil
		}
	})

	if err != nil {
		return fmt.Errorf("pod %s/%s did not succeed: %w", namespace, name, err)
	}

	return nil
}

// WaitForPodDeleted waits for a pod to be deleted
func (w *Waiter) WaitForPodDeleted(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for pod %s/%s to be deleted", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		_, err := w.client.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
		if errors.IsNotFound(err) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		return false, nil
	})

	if err != nil {
		return fmt.Errorf("pod %s/%s not deleted: %w", namespace, name, err)
	}

	return nil
}

// WaitForDeploymentReady waits for a deployment to be ready
func (w *Waiter) WaitForDeploymentReady(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for deployment %s/%s to be ready", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		deploy, err := w.client.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		if deploy.Status.ReadyReplicas == *deploy.Spec.Replicas {
			return true, nil
		}

		for _, cond := range deploy.Status.Conditions {
			if cond.Type == appsv1.DeploymentProgressing && cond.Reason == "ProgressDeadlineExceeded" {
				return false, fmt.Errorf("deployment failed to progress: %s", cond.Message)
			}
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("deployment %s/%s not ready: %w", namespace, name, err)
	}

	return nil
}

// WaitForStatefulSetReady waits for a statefulset to be ready
func (w *Waiter) WaitForStatefulSetReady(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for statefulset %s/%s to be ready", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		sts, err := w.client.AppsV1().StatefulSets(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		if sts.Status.ReadyReplicas == *sts.Spec.Replicas {
			return true, nil
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("statefulset %s/%s not ready: %w", namespace, name, err)
	}

	return nil
}

// WaitForDaemonSetReady waits for a daemonset to be ready
func (w *Waiter) WaitForDaemonSetReady(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for daemonset %s/%s to be ready", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		ds, err := w.client.AppsV1().DaemonSets(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		if ds.Status.DesiredNumberScheduled == ds.Status.NumberReady {
			return true, nil
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("daemonset %s/%s not ready: %w", namespace, name, err)
	}

	return nil
}

// WaitForJobComplete waits for a job to complete
func (w *Waiter) WaitForJobComplete(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for job %s/%s to complete", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		job, err := w.client.BatchV1().Jobs(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		for _, cond := range job.Status.Conditions {
			if cond.Type == batchv1.JobComplete && cond.Status == corev1.ConditionTrue {
				return true, nil
			}
			if cond.Type == batchv1.JobFailed && cond.Status == corev1.ConditionTrue {
				return false, fmt.Errorf("job failed: %s", cond.Reason)
			}
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("job %s/%s did not complete: %w", namespace, name, err)
	}

	return nil
}

// WaitForServiceReady waits for a service to have endpoints
func (w *Waiter) WaitForServiceReady(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for service %s/%s to be ready", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		endpoints, err := w.client.CoreV1().Endpoints(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		if len(endpoints.Subsets) > 0 {
			for _, subset := range endpoints.Subsets {
				if len(subset.Addresses) > 0 {
					return true, nil
				}
			}
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("service %s/%s not ready: %w", namespace, name, err)
	}

	return nil
}

// WaitForConfigMapReady waits for a configmap to exist
func (w *Waiter) WaitForConfigMapReady(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for configmap %s/%s to be ready", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		_, err := w.client.CoreV1().ConfigMaps(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}
		return true, nil
	})

	if err != nil {
		return fmt.Errorf("configmap %s/%s not ready: %w", namespace, name, err)
	}

	return nil
}

// WaitForSecretReady waits for a secret to exist
func (w *Waiter) WaitForSecretReady(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for secret %s/%s to be ready", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		_, err := w.client.CoreV1().Secrets(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}
		return true, nil
	})

	if err != nil {
		return fmt.Errorf("secret %s/%s not ready: %w", namespace, name, err)
	}

	return nil
}

// WaitForNamespaceActive waits for a namespace to be active
func (w *Waiter) WaitForNamespaceActive(ctx context.Context, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for namespace %s to be active", name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		ns, err := w.client.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		if ns.Status.Phase == corev1.NamespaceActive {
			return true, nil
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("namespace %s not active: %w", name, err)
	}

	return nil
}

// WaitForNodeReady waits for a node to be ready
func (w *Waiter) WaitForNodeReady(ctx context.Context, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for node %s to be ready", name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		node, err := w.client.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		for _, cond := range node.Status.Conditions {
			if cond.Type == corev1.NodeReady && cond.Status == corev1.ConditionTrue {
				return true, nil
			}
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("node %s not ready: %w", name, err)
	}

	return nil
}

// WaitForPVBound waits for a persistent volume to be bound
func (w *Waiter) WaitForPVBound(ctx context.Context, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for PV %s to be bound", name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		pv, err := w.client.CoreV1().PersistentVolumes().Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		if pv.Status.Phase == corev1.VolumeBound {
			return true, nil
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("PV %s not bound: %w", name, err)
	}

	return nil
}

// WaitForPVCBound waits for a persistent volume claim to be bound
func (w *Waiter) WaitForPVCBound(ctx context.Context, namespace, name string) error {
	w.t.Helper()
	w.t.Logf("Waiting for PVC %s/%s to be bound", namespace, name)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		pvc, err := w.client.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if errors.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}

		if pvc.Status.Phase == corev1.ClaimBound {
			return true, nil
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("PVC %s/%s not bound: %w", namespace, name, err)
	}

	return nil
}

// WaitForCustomResource waits for a custom resource to be ready
func (w *Waiter) WaitForCustomResource(
	ctx context.Context,
	gvr schema.GroupVersionResource,
	namespace, name string,
	readyCheck func(*unstructured.Unstructured) (bool, error),
) error {
	w.t.Helper()
	w.t.Logf("Waiting for custom resource %s/%s to be ready", namespace, name)

	// This would require a dynamic client
	// For simplicity, we'll just return not implemented
	return fmt.Errorf("not implemented")
}

// WaitForNumberOfPods waits for a specific number of pods to be running
func (w *Waiter) WaitForNumberOfPods(ctx context.Context, namespace string, count int) error {
	w.t.Helper()
	w.t.Logf("Waiting for %d pods in namespace %s", count, namespace)

	err := wait.PollUntilContextTimeout(ctx, w.interval, w.timeout, true, func(ctx context.Context) (bool, error) {
		pods, err := w.client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return false, err
		}

		running := 0
		for _, pod := range pods.Items {
			if pod.Status.Phase == corev1.PodRunning {
				running++
			}
		}

		if running >= count {
			return true, nil
		}

		return false, nil
	})

	if err != nil {
		return fmt.Errorf("did not see %d pods in namespace %s: %w", count, namespace, err)
	}

	return nil
}

// WaitForPodCountStable waits for the pod count to remain stable for a duration
func (w *Waiter) WaitForPodCountStable(ctx context.Context, namespace string, stableFor time.Duration) error {
	w.t.Helper()
	w.t.Logf("Waiting for pod count in namespace %s to be stable for %s", namespace, stableFor)

	lastCount := -1
	stableSince := time.Time{}
	checkInterval := 10 * time.Second

	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	timeout := time.After(w.timeout)

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("context canceled")
		case <-timeout:
			return fmt.Errorf("timeout waiting for pod count to stabilize")
		case <-ticker.C:
			pods, err := w.client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
			if err != nil {
				return err
			}

			currentCount := len(pods.Items)

			if currentCount == lastCount {
				if time.Since(stableSince) >= stableFor {
					return nil
				}
			} else {
				lastCount = currentCount
				stableSince = time.Now()
			}
		}
	}
}

// getPodFailureMessage extracts a failure message from a pod
func getPodFailureMessage(pod *corev1.Pod) string {
	for _, status := range pod.Status.ContainerStatuses {
		if status.State.Terminated != nil && status.State.Terminated.ExitCode != 0 {
			return fmt.Sprintf("container %s: %s - %s", status.Name, status.State.Terminated.Reason, status.State.Terminated.Message)
		}
		if status.LastTerminationState.Terminated != nil {
			return fmt.Sprintf("container %s: %s - %s", status.Name, status.LastTerminationState.Terminated.Reason, status.LastTerminationState.Terminated.Message)
		}
		if status.State.Waiting != nil && status.State.Waiting.Message != "" {
			return fmt.Sprintf("container %s: %s - %s", status.Name, status.State.Waiting.Reason, status.State.Waiting.Message)
		}
	}

	if pod.Status.Message != "" {
		return pod.Status.Message
	}

	return "unknown failure"
}

// PollFunc is a function that can be polled
type PollFunc func(ctx context.Context) (done bool, err error)

// PollUntilContextTimeout polls a function until it returns true or times out
func PollUntilContextTimeout(ctx context.Context, interval, timeout time.Duration, f PollFunc) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Convert PollFunc to wait.ConditionWithContextFunc
	conditionFunc := wait.ConditionWithContextFunc(func(ctx context.Context) (bool, error) {
		return f(ctx)
	})
	return wait.PollUntilContextTimeout(ctx, interval, timeout, true, conditionFunc)
}
