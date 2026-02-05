// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package cluster

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Kubectl provides helper functions for kubectl operations
type Kubectl struct {
	kubeconfig string
	context    string
	t          *testing.T
}

// NewKubectl creates a new kubectl helper
func NewKubectl(t *testing.T, kubeconfig, context string) *Kubectl {
	return &Kubectl{
		kubeconfig: kubeconfig,
		context:    context,
		t:          t,
	}
}

// Command builds a kubectl command with the appropriate context
func (k *Kubectl) Command(args ...string) *exec.Cmd {
	cmdArgs := []string{}
	if k.kubeconfig != "" {
		cmdArgs = append(cmdArgs, "--kubeconfig", k.kubeconfig)
	}
	if k.context != "" {
		cmdArgs = append(cmdArgs, "--context", k.context)
	}
	cmdArgs = append(cmdArgs, args...)

	return exec.Command("kubectl", cmdArgs...)
}

// Run executes a kubectl command and returns the output
func (k *Kubectl) Run(ctx context.Context, args ...string) (string, error) {
	k.t.Helper()

	cmd := k.Command(args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("kubectl %s failed: %w\nOutput: %s", strings.Join(args, " "), err, string(output))
	}
	return string(output), nil
}

// Apply applies a YAML manifest
func (k *Kubectl) Apply(ctx context.Context, manifest string) error {
	k.t.Helper()

	k.t.Logf("Applying manifest via kubectl")

	cmd := k.Command("apply", "-f", "-")
	cmd.Stdin = strings.NewReader(manifest)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("kubectl apply failed: %w\nOutput: %s", err, string(output))
	}

	return nil
}

// ApplyFromFile applies a YAML manifest from a file
func (k *Kubectl) ApplyFromFile(ctx context.Context, filename string) error {
	k.t.Helper()

	k.t.Logf("Applying manifest from file: %s", filename)

	cmd := k.Command("apply", "-f", filename)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("kubectl apply -f %s failed: %w\nOutput: %s", filename, err, string(output))
	}

	return nil
}

// Delete deletes resources using a YAML manifest
func (k *Kubectl) Delete(ctx context.Context, manifest string) error {
	k.t.Helper()

	k.t.Logf("Deleting resources via kubectl")

	cmd := k.Command("delete", "-f", "-")
	cmd.Stdin = strings.NewReader(manifest)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("kubectl delete failed: %w\nOutput: %s", err, string(output))
	}

	return nil
}

// DeleteFromFile deletes resources using a YAML manifest file
func (k *Kubectl) DeleteFromFile(ctx context.Context, filename string) error {
	k.t.Helper()

	k.t.Logf("Deleting resources from file: %s", filename)

	cmd := k.Command("delete", "-f", filename)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("kubectl delete -f %s failed: %w\nOutput: %s", filename, err, string(output))
	}

	return nil
}

// Get retrieves a resource and returns its JSON representation
func (k *Kubectl) Get(ctx context.Context, resource, name string, namespace ...string) (map[string]interface{}, error) {
	k.t.Helper()

	args := []string{"get", resource, name, "-o", "json"}
	if len(namespace) > 0 && namespace[0] != "" {
		args = append([]string{"-n", namespace[0]}, args...)
	}

	output, err := k.Run(ctx, args...)
	if err != nil {
		return nil, err
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	return result, nil
}

// List lists resources and returns their JSON representation
func (k *Kubectl) List(ctx context.Context, resource string, namespace ...string) (map[string]interface{}, error) {
	k.t.Helper()

	args := []string{"get", resource, "-o", "json"}
	if len(namespace) > 0 && namespace[0] != "" {
		args = append([]string{"-n", namespace[0]}, args...)
	}

	output, err := k.Run(ctx, args...)
	if err != nil {
		return nil, err
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	return result, nil
}

// Logs retrieves logs from a pod
func (k *Kubectl) Logs(ctx context.Context, podName string, opts ...LogsOption) (string, error) {
	k.t.Helper()

	args := []string{"logs", podName}
	options := &LogsOptions{}
	for _, opt := range opts {
		opt(options)
	}

	if options.namespace != "" {
		args = append([]string{"-n", options.namespace}, args...)
	}
	if options.container != "" {
		args = append(args, "-c", options.container)
	}
	if options.sinceTime != "" {
		args = append(args, "--since-time", options.sinceTime)
	}
	if options.tailLines > 0 {
		args = append(args, "--tail", fmt.Sprintf("%d", options.tailLines)
	}
	if options.previous {
		args = append(args, "--previous")
	}

	return k.Run(ctx, args...)
}

// LogsOptions holds options for retrieving logs
type LogsOptions struct {
	namespace  string
	container  string
	sinceTime  string
	tailLines  int
	previous   bool
	follow     bool
}

// LogsOption configures log retrieval
type LogsOption func(*LogsOptions)

// WithNamespace sets the namespace for log retrieval
func WithNamespace(ns string) LogsOption {
	return func(o *LogsOptions) {
		o.namespace = ns
	}
}

// WithContainer sets the container for log retrieval
func WithContainer(c string) LogsOption {
	return func(o *LogsOptions) {
		o.container = c
	}
}

// WithPrevious retrieves logs from a previous container instance
func WithPrevious() LogsOption {
	return func(o *LogsOptions) {
		o.previous = true
	}
}

// WithTailLines sets the number of lines to retrieve from the end
func WithTailLines(n int) LogsOption {
	return func(o *LogsOptions) {
		o.tailLines = n
	}
}

// Exec executes a command in a pod
func (k *Kubectl) Exec(ctx context.Context, podName string, command []string, opts ...ExecOption) (string, error) {
	k.t.Helper()

	args := []string{"exec", podName, "--"}
	args = append(args, command...)

	options := &ExecOptions{}
	for _, opt := range opts {
		opt(options)
	}

	if options.namespace != "" {
		args = append([]string{"-n", options.namespace}, args...)
	}
	if options.container != "" {
		args = append(args, "-c", options.container)
	}
	if options.stdin != nil {
		args = append([]string{"-i"}, args...)
	}
	if options.stdout {
		args = append([]string{}, args...)
	}

	cmd := k.Command(args...)
	if options.stdin != nil {
		cmd.Stdin = options.stdin
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("kubectl exec failed: %w\nOutput: %s", err, string(output))
	}

	return string(output), nil
}

// ExecOptions holds options for executing commands in pods
type ExecOptions struct {
	namespace string
	container string
	stdin     io.Reader
	stdout    bool
}

// ExecOption configures command execution
type ExecOption func(*ExecOptions)

// WithExecNamespace sets the namespace for exec
func WithExecNamespace(ns string) ExecOption {
	return func(o *ExecOptions) {
		o.namespace = ns
	}
}

// WithExecContainer sets the container for exec
func WithExecContainer(c string) ExecOption {
	return func(o *ExecOptions) {
		o.container = c
	}
}

// PortForward forwards a local port to a pod
func (k *Kubectl) PortForward(ctx context.Context, podName string, localPort, remotePort int, namespace ...string) error {
	k.t.Helper()

	args := []string{"port-forward", podName, fmt.Sprintf("%d:%d", localPort, remotePort)}
	if len(namespace) > 0 && namespace[0] != "" {
		args = append([]string{"-n", namespace[0]}, args...)
	}

	cmd := k.Command(args...)
	return cmd.Run()
}

// WaitFor waits for a specific condition on a resource
func (k *Kubectl) WaitFor(ctx context.Context, resource, name, condition string, timeout time.Duration, namespace ...string) error {
	k.t.Helper()

	k.t.Logf("Waiting for %s/%s to reach condition: %s", resource, name, condition)

	args := []string{"wait", resource, name, "--for", condition, "--timeout", timeout.String()}
	if len(namespace) > 0 && namespace[0] != "" {
		args = append([]string{"-n", namespace[0]}, args...)
	}

	cmd := k.Command(args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("kubectl wait failed: %w\nOutput: %s", err, string(output))
	}

	return nil
}

// RolloutRestart restarts a deployment
func (k *Kubectl) RolloutRestart(ctx context.Context, deployment string, namespace ...string) error {
	k.t.Helper()

	args := []string{"rollout", "restart", "deployment", deployment}
	if len(namespace) > 0 && namespace[0] != "" {
		args = append([]string{"-n", namespace[0]}, args...)
	}

	_, err := k.Run(ctx, args...)
	return err
}

// RolloutStatus waits for a rollout to complete
func (k *Kubectl) RolloutStatus(ctx context.Context, resource string, namespace ...string) error {
	k.t.Helper()

	args := []string{"rollout", "status", resource}
	if len(namespace) > 0 && namespace[0] != "" {
		args = append([]string{"-n", namespace[0]}, args...)
	}

	_, err := k.Run(ctx, args...)
	return err
}

// Scale scales a resource
func (k *Kubectl) Scale(ctx context.Context, resource, name string, replicas int, namespace ...string) error {
	k.t.Helper()

	args := []string{"scale", resource, name, "--replicas", fmt.Sprintf("%d", replicas)}
	if len(namespace) > 0 && namespace[0] != "" {
		args = append([]string{"-n", namespace[0]}, args...)
	}

	_, err := k.Run(ctx, args...)
	return err
}

// TopPods returns resource usage for pods
func (k *Kubectl) TopPods(ctx context.Context, namespace ...string) (string, error) {
	k.t.Helper()

	args := []string{"top", "pods"}
	if len(namespace) > 0 && namespace[0] != "" {
		args = append([]string{"-n", namespace[0]}, args...)
	}

	return k.Run(ctx, args...)
}

// TopNodes returns resource usage for nodes
func (k *Kubectl) TopNodes(ctx context.Context) (string, error) {
	k.t.Helper()

	return k.Run(ctx, "top", "nodes")
}

// Version returns kubectl version
func (k *Kubectl) Version(ctx context.Context) (string, error) {
	return k.Run(ctx, "version", "--output", "json")
}

// ClusterInfo returns cluster information
func (k *Kubectl) ClusterInfo(ctx context.Context) (string, error) {
	return k.Run(ctx, "cluster-info")
}

// GetContext returns the current context
func (k *Kubectl) GetContext(ctx context.Context) (string, error) {
	return k.Run(ctx, "config", "current-context")
}

// UseContext sets the current context
func (k *Kubectl) UseContext(ctx context.Context, context string) error {
	_, err := k.Run(ctx, "config", "use-context", context)
	return err
}

// ValidateKubectl checks if kubectl is installed and returns version info
func ValidateKubectl(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "kubectl", "version", "--client", "--output", "json")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("kubectl not found: %w", err)
	}

	var result struct {
		ClientVersion struct {
			GitVersion string `json:"gitVersion"`
		} `json:"clientVersion"`
	}

	if err := json.Unmarshal(output, &result); err != nil {
		return strings.TrimSpace(string(output)), nil
	}

	return result.ClientVersion.GitVersion, nil
}

// WaitForCRDReady waits for a CRD to be ready
func (k *Kubectl) WaitForCRDReady(ctx context.Context, crdName string, timeout time.Duration) error {
	k.t.Helper()
	k.t.Logf("Waiting for CRD %s to be ready", crdName)

	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("context canceled waiting for CRD %s", crdName)
		case <-time.After(deadline.Sub(time.Now())):
			return fmt.Errorf("timeout waiting for CRD %s to be ready", crdName)
		case <-ticker.C:
			output, err := k.Run(ctx, "get", "crd", crdName)
			if err == nil && strings.Contains(output, crdName) {
				k.t.Logf("CRD %s is ready", crdName)
				return nil
			}
		}
	}
}

// WaitForCRDEstablished waits for a CRD to be established
func (k *Kubectl) WaitForCRDEstablished(ctx context.Context, crdName string, timeout time.Duration) error {
	k.t.Helper()
	return k.WaitFor(ctx, "crd", crdName, "condition=established", timeout)
}

// GetNodeNames returns a list of node names
func (k *Kubectl) GetNodeNames(ctx context.Context) ([]string, error) {
	output, err := k.Run(ctx, "get", "nodes", "-o", "jsonpath={.items[*].metadata.name}")
	if err != nil {
		return nil, err
	}

	nodes := strings.Fields(strings.TrimSpace(output))
	return nodes, nil
}

// GetPodNames returns a list of pod names in a namespace
func (k *Kubectl) GetPodNames(ctx context.Context, namespace string) ([]string, error) {
	output, err := k.Run(ctx, "get", "pods", "-n", namespace, "-o", "jsonpath={.items[*].metadata.name}")
	if err != nil {
		return nil, err
	}

	pods := strings.Fields(strings.TrimSpace(output))
	return pods, nil
}

// GetNamespaceNames returns a list of namespace names
func (k *Kubectl) GetNamespaceNames(ctx context.Context) ([]string, error) {
	output, err := k.Run(ctx, "get", "ns", "-o", "jsonpath={.items[*].metadata.name}")
	if err != nil {
		return nil, err
	}

	namespaces := strings.Fields(strings.TrimSpace(output))
	return namespaces, nil
}
