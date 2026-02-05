// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package cluster

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// LogCollector collects and saves logs from Kubernetes resources
type LogCollector struct {
	client     kubernetes.Interface
	t          *testing.T
	artifactDir string
}

// NewLogCollector creates a new log collector
func NewLogCollector(t *testing.T, client kubernetes.Interface, artifactDir string) *LogCollector {
	return &LogCollector{
		client:     client,
		t:          t,
		artifactDir: artifactDir,
	}
}

// CollectPodLogs collects logs from all pods in a namespace
func (lc *LogCollector) CollectPodLogs(ctx context.Context, namespace string) error {
	lc.t.Helper()

	lc.t.Logf("Collecting logs from all pods in namespace: %s", namespace)

	pods, err := lc.client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list pods: %w", err)
	}

	for _, pod := range pods.Items {
		if err := lc.CollectSinglePodLogs(ctx, pod); err != nil {
			lc.t.Logf("Warning: Failed to collect logs from pod %s: %v", pod.Name, err)
		}
	}

	return nil
}

// CollectSinglePodLogs collects logs from a single pod
func (lc *LogCollector) CollectSinglePodLogs(ctx context.Context, pod corev1.Pod) error {
	lc.t.Helper()

	podDir := filepath.Join(lc.artifactDir, pod.Namespace, pod.Name)
	if err := os.MkdirAll(podDir, 0755); err != nil {
		return fmt.Errorf("failed to create pod directory: %w", err)
	}

	// Collect logs from each container
	for _, container := range pod.Spec.Containers {
		logs, err := lc.getContainerLogs(ctx, pod, container.Name, false)
		if err != nil {
			lc.t.Logf("Warning: Failed to get logs from container %s: %v", container.Name, err)
			continue
		}

		logFile := filepath.Join(podDir, fmt.Sprintf("%s.log", container.Name))
		if err := os.WriteFile(logFile, []byte(logs), 0644); err != nil {
			lc.t.Logf("Warning: Failed to write logs to file: %v", err)
		}
	}

	// Collect logs from init containers
	for _, container := range pod.Spec.InitContainers {
		logs, err := lc.getContainerLogs(ctx, pod, container.Name, false)
		if err != nil {
			lc.t.Logf("Warning: Failed to get logs from init container %s: %v", container.Name, err)
			continue
		}

		logFile := filepath.Join(podDir, fmt.Sprintf("init-%s.log", container.Name))
		if err := os.WriteFile(logFile, []byte(logs), 0644); err != nil {
			lc.t.Logf("Warning: Failed to write logs to file: %v", err)
		}
	}

	// Collect previous container logs if they exist
	for _, container := range pod.Spec.Containers {
		logs, err := lc.getContainerLogs(ctx, pod, container.Name, true)
		if err != nil {
			continue
		}
		if logs == "" {
			continue
		}

		logFile := filepath.Join(podDir, fmt.Sprintf("%s.previous.log", container.Name))
		if err := os.WriteFile(logFile, []byte(logs), 0644); err != nil {
			lc.t.Logf("Warning: Failed to write previous logs to file: %v", err)
		}
	}

	// Save pod YAML
	podFile := filepath.Join(podDir, "pod.yaml")
	podYAML, err := lc.marshalPodYAML(pod)
	if err != nil {
		lc.t.Logf("Warning: Failed to marshal pod YAML: %v", err)
	} else {
		if err := os.WriteFile(podFile, []byte(podYAML), 0644); err != nil {
			lc.t.Logf("Warning: Failed to write pod YAML: %v", err)
		}
	}

	// Save pod events
	if err := lc.collectPodEvents(ctx, pod, podDir); err != nil {
		lc.t.Logf("Warning: Failed to collect pod events: %v", err)
	}

	return nil
}

// getContainerLogs retrieves logs from a specific container
func (lc *LogCollector) getContainerLogs(ctx context.Context, pod corev1.Pod, containerName string, previous bool) (string, error) {
	opts := &corev1.PodLogOptions{
		Container: containerName,
		Previous:  previous,
	}

	req := lc.client.CoreV1().Pods(pod.Namespace).GetLogs(pod.Name, opts)
	logs, err := req.Do(ctx).Raw()
	if err != nil {
		return "", err
	}

	return string(logs), nil
}

// collectPodEvents collects events related to a pod
func (lc *LogCollector) collectPodEvents(ctx context.Context, pod corev1.Pod, dir string) error {
	events, err := lc.client.CoreV1().Events(pod.Namespace).List(ctx, metav1.ListOptions{
		FieldSelector: fmt.Sprintf("involvedObject.name=%s", pod.Name),
	})
	if err != nil {
		return err
	}

	if len(events.Items) == 0 {
		return nil
	}

	var eventStrs []string
	for _, event := range events.Items {
		eventStrs = append(eventStrs, fmt.Sprintf(
			"%s %s %s - %s",
			event.LastTimestamp.Format(time.RFC3339),
			event.Type,
			event.Reason,
			event.Message,
		))
	}

	eventsFile := filepath.Join(dir, "events.log")
	return os.WriteFile(eventsFile, []byte(strings.Join(eventStrs, "\n")), 0644)
}

// marshalPodYAML converts a pod to YAML format (simplified)
func (lc *LogCollector) marshalPodYAML(pod corev1.Pod) (string, error) {
	// This is a simplified version. In production, you would use
	// a proper YAML marshaller like sigs.k8s.io/yaml
	return fmt.Sprintf("# Pod: %s\n# Namespace: %s\n# Phase: %s\n",
		pod.Name, pod.Namespace, pod.Status.Phase), nil
}

// CollectNodeLogs collects logs and information from nodes
func (lc *LogCollector) CollectNodeLogs(ctx context.Context) error {
	lc.t.Helper()

	lc.t.Logf("Collecting logs from all nodes")

	nodes, err := lc.client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list nodes: %w", err)
	}

	nodeDir := filepath.Join(lc.artifactDir, "nodes")
	if err := os.MkdirAll(nodeDir, 0755); err != nil {
		return fmt.Errorf("failed to create node directory: %w", err)
	}

	for _, node := range nodes.Items {
		// Save node description
		nodeFile := filepath.Join(nodeDir, fmt.Sprintf("%s.yaml", node.Name))
		nodeYAML := fmt.Sprintf("# Node: %s\n# Ready: %v\n",
			node.Name, lc.isNodeReady(node))

		if err := os.WriteFile(nodeFile, []byte(nodeYAML), 0644); err != nil {
			lc.t.Logf("Warning: Failed to write node info: %v", err)
		}

		// Collect node events
		events, err := lc.client.CoreV1().Events("").List(ctx, metav1.ListOptions{
			FieldSelector: fmt.Sprintf("involvedObject.name=%s,involvedObject.kind=Node", node.Name),
		})
		if err == nil && len(events.Items) > 0 {
			var eventStrs []string
			for _, event := range events.Items {
				eventStrs = append(eventStrs, fmt.Sprintf(
					"%s %s %s - %s",
					event.LastTimestamp.Format(time.RFC3339),
					event.Type,
					event.Reason,
					event.Message,
				))
			}

			eventsFile := filepath.Join(nodeDir, fmt.Sprintf("%s-events.log", node.Name))
			if err := os.WriteFile(eventsFile, []byte(strings.Join(eventStrs, "\n")), 0644); err != nil {
				lc.t.Logf("Warning: Failed to write node events: %v", err)
			}
		}
	}

	return nil
}

// CollectNamespaceLogs collects logs from all resources in a namespace
func (lc *LogCollector) CollectNamespaceLogs(ctx context.Context, namespace string) error {
	lc.t.Helper()

	lc.t.Logf("Collecting logs from namespace: %s", namespace)

	nsDir := filepath.Join(lc.artifactDir, namespace)
	if err := os.MkdirAll(nsDir, 0755); err != nil {
		return fmt.Errorf("failed to create namespace directory: %w", err)
	}

	// Collect pod logs
	if err := lc.CollectPodLogs(ctx, namespace); err != nil {
		lc.t.Logf("Warning: Failed to collect pod logs: %v", err)
	}

	// Collect events
	events, err := lc.client.CoreV1().Events(namespace).List(ctx, metav1.ListOptions{})
	if err == nil && len(events.Items) > 0 {
		var eventStrs []string
		for _, event := range events.Items {
			eventStrs = append(eventStrs, fmt.Sprintf(
				"%s %s/%s %s %s - %s",
				event.LastTimestamp.Format(time.RFC3339),
				event.InvolvedObject.Kind,
				event.InvolvedObject.Name,
				event.Type,
				event.Reason,
				event.Message,
			))
		}

		eventsFile := filepath.Join(nsDir, "events.log")
		if err := os.WriteFile(eventsFile, []byte(strings.Join(eventStrs, "\n")), 0644); err != nil {
			lc.t.Logf("Warning: Failed to write events: %v", err)
		}
	}

	return nil
}

// CollectClusterLogs collects logs from the entire cluster
func (lc *LogCollector) CollectClusterLogs(ctx context.Context) error {
	lc.t.Helper()

	lc.t.Logf("Collecting logs from entire cluster")

	// Collect namespace-specific logs
	namespaces, err := lc.client.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list namespaces: %w", err)
	}

	for _, ns := range namespaces.Items {
		if err := lc.CollectNamespaceLogs(ctx, ns.Name); err != nil {
			lc.t.Logf("Warning: Failed to collect logs from namespace %s: %v", ns.Name, err)
		}
	}

	// Collect node logs
	if err := lc.CollectNodeLogs(ctx); err != nil {
		lc.t.Logf("Warning: Failed to collect node logs: %v", err)
	}

	return nil
}

// isNodeReady checks if a node is ready
func (lc *LogCollector) isNodeReady(node corev1.Node) bool {
	for _, cond := range node.Status.Conditions {
		if cond.Type == corev1.NodeReady {
			return cond.Status == corev1.ConditionTrue
		}
	}
	return false
}

// SaveTestSummary saves a test summary with links to all collected logs
func (lc *LogCollector) SaveTestSummary(testName string) error {
	summaryFile := filepath.Join(lc.artifactDir, "test-summary.txt")
	summary := fmt.Sprintf("Test: %s\nArtifact Directory: %s\n\n", testName, lc.artifactDir)

	// List all collected files
	err := filepath.Walk(lc.artifactDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			relPath, err := filepath.Rel(lc.artifactDir, path)
			if err != nil {
				return err
			}
			summary += fmt.Sprintf("- %s\n", relPath)
		}
		return nil
	})

	if err != nil {
		return err
	}

	return os.WriteFile(summaryFile, []byte(summary), 0644)
}

// LogAnalyzer provides log analysis capabilities
type LogAnalyzer struct {
	t *testing.T
}

// NewLogAnalyzer creates a new log analyzer
func NewLogAnalyzer(t *testing.T) *LogAnalyzer {
	return &LogAnalyzer{t: t}
}

// AnalyzePodLogs analyzes pod logs for common issues
func (la *LogAnalyzer) AnalyzePodLogs(logs string) []string {
	la.t.Helper()

	issues := []string{}

	// Check for common error patterns
	errorPatterns := []struct {
		pattern string
		message string
	}{
		{"OutOfMemory", "Out of memory error detected"},
		{"OOMKilled", "Container was OOMKilled"},
		{"CrashLoopBackOff", "Pod is in CrashLoopBackOff"},
		{"Failed to pull image", "Image pull error detected"},
		{"Connection refused", "Connection refused error detected"},
		{"Timeout", "Timeout error detected"},
		{"Error: couldn't find task", "Task scheduling error detected"},
		{"FailedMount", "Volume mount error detected"},
	}

	for _, ep := range errorPatterns {
		if strings.Contains(logs, ep.pattern) {
			issues = append(issues, ep.message)
		}
	}

	return issues
}

// CheckForErrors checks if logs contain errors
func (la *LogAnalyzer) CheckForErrors(logs string) bool {
	la.t.Helper()

	errorKeywords := []string{"ERROR", "Error", "error", "FATAL", "Fatal", "fatal", "PANIC", "panic"}
	for _, keyword := range errorKeywords {
		if strings.Contains(logs, keyword) {
			return true
		}
	}
	return false
}

// ExtractErrors extracts error lines from logs
func (la *LogAnalyzer) ExtractErrors(logs string) []string {
	la.t.Helper()

	var errors []string
	lines := strings.Split(logs, "\n")

	for _, line := range lines {
		if la.CheckForErrors(line) {
			errors = append(errors, line)
		}
	}

	return errors
}
