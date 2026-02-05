// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package cluster

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/kind/pkg/apis/config/v1alpha4"
	kinddefaults "sigs.k8s.io/kind/pkg/apis/config/defaults"
)

// KindCluster manages a kind cluster for E2E testing
type KindCluster struct {
	name       string
	kubeconfig string
	config     *v1alpha4.Cluster
	t          *testing.T
}

// KindConfig holds configuration for creating a kind cluster
type KindConfig struct {
	Name       string
	Kubeconfig string
	Image      string
	Nodes      int
	DisableCNI bool
}

// DefaultKindConfig returns default kind cluster configuration
func DefaultKindConfig() KindConfig {
	return KindConfig{
		Name:       fmt.Sprintf("quantumhpc-e2e-%d", time.Now().Unix()),
		Kubeconfig: filepath.Join(os.TempDir(), fmt.Sprintf("kubeconfig-%d", time.Now().Unix())),
		Image:      "kindest/node:v1.29.0",
		Nodes:      3,
		DisableCNI: false,
	}
}

// NewKindCluster creates a new kind cluster manager
func NewKindCluster(t *testing.T, cfg KindConfig) *KindCluster {
	t.Helper()

	// Create kind cluster config
	config := &v1alpha4.Cluster{
		TypeMeta: v1alpha4.TypeMeta{
			APIVersion: v1alpha4.SchemeGroupVersion.String(),
			Kind:       "Cluster",
		},
		Name: cfg.Name,
	}

	// Add control plane
	controlPlane := v1alpha4.Node{}
	controlPlane.Role = v1alpha4.ControlPlaneRole
	if cfg.Image != "" {
		controlPlane.Image = cfg.Image
	}
	config.Nodes = append(config.Nodes, controlPlane)

	// Add worker nodes
	for i := 0; i < cfg.Nodes-1; i++ {
		worker := v1alpha4.Node{
			Role: v1alpha4.WorkerRole,
		}
		if cfg.Image != "" {
			worker.Image = cfg.Image
		}
		config.Nodes = append(config.Nodes, worker)
	}

	return &KindCluster{
		name:       cfg.Name,
		kubeconfig: cfg.Kubeconfig,
		config:     config,
		t:          t,
	}
}

// Create provisions the kind cluster
func (k *KindCluster) Create(ctx context.Context) error {
	k.t.Helper()

	k.t.Logf("Creating kind cluster: %s", k.name)

	// Write config to temp file
	configFile := filepath.Join(os.TempDir(), fmt.Sprintf("kind-config-%s.yaml", k.name))
	configData, err := json.Marshal(k.config)
	if err != nil {
		return fmt.Errorf("failed to marshal kind config: %w", err)
	}

	// Convert to YAML (simplified - in production use proper YAML marshaling)
	configYAML := fmt.Sprintf("kind: Cluster\napiVersion: kind.x-k8s.io/v1alpha4\nnodes:\n")
	for _, node := range k.config.Nodes {
		configYAML += fmt.Sprintf("- role: %s\n", node.Role)
		if node.Image != "" {
			configYAML += fmt.Sprintf("  image: %s\n", node.Image)
		}
	}

	if err := os.WriteFile(configFile, []byte(configYAML), 0644); err != nil {
		return fmt.Errorf("failed to write kind config: %w", err)
	}
	defer os.Remove(configFile)

	// Create cluster
	cmd := exec.CommandContext(ctx, "kind", "create", "cluster",
		"--name", k.name,
		"--config", configFile,
		"--kubeconfig", k.kubeconfig,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to create kind cluster: %w\nOutput: %s", err, string(output))
	}

	k.t.Logf("Kind cluster created successfully: %s", k.name)
	k.t.Logf("Kubeconfig: %s", k.kubeconfig)

	return nil
}

// Destroy deletes the kind cluster
func (k *KindCluster) Destroy(ctx context.Context) error {
	k.t.Helper()

	k.t.Logf("Destroying kind cluster: %s", k.name)

	cmd := exec.CommandContext(ctx, "kind", "delete", "cluster",
		"--name", k.name,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to delete kind cluster: %w\nOutput: %s", err, string(output))
	}

	// Clean up kubeconfig
	os.Remove(k.kubeconfig)

	k.t.Logf("Kind cluster destroyed: %s", k.name)
	return nil
}

// KubeconfigPath returns the path to the kubeconfig file
func (k *KindCluster) KubeconfigPath() string {
	return k.kubeconfig
}

// Name returns the cluster name
func (k *KindCluster) Name() string {
	return k.name
}

// LoadImage loads a Docker image into the kind cluster
func (k *KindCluster) LoadImage(ctx context.Context, image string) error {
	k.t.Helper()

	k.t.Logf("Loading image into kind cluster: %s", image)

	cmd := exec.CommandContext(ctx, "kind", "load", "docker-image",
		image,
		"--name", k.name,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to load image: %w\nOutput: %s", err, string(output))
	}

	return nil
}

// LoadImageFromFile loads an image archive into the kind cluster
func (k *KindCluster) LoadImageFromFile(ctx context.Context, archivePath string) error {
	k.t.Helper()

	k.t.Logf("Loading image archive into kind cluster: %s", archivePath)

	cmd := exec.CommandContext(ctx, "kind", "load", "image-archive",
		archivePath,
		"--name", k.name,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to load image archive: %w\nOutput: %s", err, string(output))
	}

	return nil
}

// ExportLogs exports cluster logs to a directory
func (k *KindCluster) ExportLogs(ctx context.Context, dir string) error {
	k.t.Helper()

	k.t.Logf("Exporting kind cluster logs to: %s", dir)

	cmd := exec.CommandContext(ctx, "kind", "export", "logs",
		"--name", k.name,
		dir,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to export logs: %w\nOutput: %s", err, string(output))
	}

	return nil
}

// WaitForReady waits for the cluster to be ready
func (k *KindCluster) WaitForReady(ctx context.Context, timeout time.Duration) error {
	k.t.Helper()
	k.t.Logf("Waiting for kind cluster to be ready: %s", k.name)

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(timeout)
	}

	// Use kubectl to wait for nodes
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("context canceled while waiting for cluster readiness")
		case <-time.After(deadline.Sub(time.Now())):
			return fmt.Errorf("timed out waiting for cluster readiness")
		case <-ticker.C:
			if k.checkReady(ctx) {
				k.t.Logf("Kind cluster is ready: %s", k.name)
				return nil
			}
		}
	}
}

// checkReady checks if all nodes are ready
func (k *KindCluster) checkReady(ctx context.Context) bool {
	cmd := exec.CommandContext(ctx, "kubectl", "get", "nodes",
		"--kubeconfig", k.kubeconfig,
		"-o", "json",
	)

	output, err := cmd.Output()
	if err != nil {
		return false
	}

	var result struct {
		Items []struct {
			Status struct {
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal(output, &result); err != nil {
		return false
	}

	for _, node := range result.Items {
		for _, cond := range node.Status.Conditions {
			if cond.Type == "Ready" && cond.Status != "True" {
				return false
			}
		}
	}

	return true
}

// GetKubeconfig returns the kubeconfig contents
func (k *KindCluster) GetKubeconfig() (string, error) {
	data, err := os.ReadFile(k.kubeconfig)
	if err != nil {
		return "", fmt.Errorf("failed to read kubeconfig: %w", err)
	}
	return string(data), nil
}

// ListClusters returns a list of existing kind clusters
func ListClusters(ctx context.Context) ([]string, error) {
	cmd := exec.CommandContext(ctx, "kind", "get", "clusters")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to list kind clusters: %w", err)
	}

	clusters := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(clusters) == 1 && clusters[0] == "" {
		return []string{}, nil
	}

	return clusters, nil
}

// ClusterExists checks if a kind cluster exists
func ClusterExists(ctx context.Context, name string) (bool, error) {
	clusters, err := ListClusters(ctx)
	if err != nil {
		return false, err
	}

	for _, c := range clusters {
		if c == name {
			return true, nil
		}
	}

	return false, nil
}

// DeleteCluster deletes a kind cluster by name
func DeleteCluster(ctx context.Context, name string) error {
	cmd := exec.CommandContext(ctx, "kind", "delete", "cluster", "--name", name)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to delete cluster: %w\nOutput: %s", err, string(output))
	}
	return nil
}

// InstallKindBinary downloads and installs kind if not already installed
func InstallKindBinary(ctx context.Context) error {
	// Check if kind is already installed
	_, err := exec.LookPath("kind")
	if err == nil {
		return nil
	}

	// Install kind using go install
	cmd := exec.CommandContext(ctx, "go", "install", "sigs.k8s.io/kind@v0.22.0")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to install kind: %w\nOutput: %s", err, string(output))
	}

	return nil
}

// ValidateKindVersion checks if kind is installed and returns version info
func ValidateKindVersion(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "kind", "version")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("kind not found: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}
