// Package oracle provides authentication and kubeconfig utilities for Oracle OKE.
package oracle

import (
	"fmt"
	"os"
	"path/filepath"

	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/clientcmd/api"
)

// LoadKubeconfigFromFile loads kubeconfig from a file path.
// The kubeconfig can be obtained from Oracle Cloud Console or via OCI CLI:
//
//	oci ce cluster create-kubeconfig --cluster-id <ocid> --file kubeconfig
func LoadKubeconfigFromFile(path string) ([]byte, error) {
	if path == "" {
		return nil, fmt.Errorf("kubeconfig path cannot be empty")
	}

	// Expand ~ to home directory
	if path[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}
		path = filepath.Join(home, path[1:])
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read kubeconfig file %s: %w", path, err)
	}

	// Validate the kubeconfig before returning
	if err := ValidateKubeconfig(data); err != nil {
		return nil, fmt.Errorf("invalid kubeconfig: %w", err)
	}

	return data, nil
}

// ValidateKubeconfig validates that the kubeconfig is well-formed.
func ValidateKubeconfig(kubeconfig []byte) error {
	if len(kubeconfig) == 0 {
		return fmt.Errorf("kubeconfig cannot be empty")
	}

	config, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	return validateConfig(config)
}

// validateConfig checks that the kubeconfig has required fields.
func validateConfig(config *api.Config) error {
	if len(config.Clusters) == 0 {
		return fmt.Errorf("kubeconfig must contain at least one cluster")
	}

	if len(config.AuthInfos) == 0 {
		return fmt.Errorf("kubeconfig must contain at least one user")
	}

	if len(config.Contexts) == 0 {
		return fmt.Errorf("kubeconfig must contain at least one context")
	}

	if config.CurrentContext == "" {
		return fmt.Errorf("kubeconfig must have a current context set")
	}

	// Validate current context exists
	if _, ok := config.Contexts[config.CurrentContext]; !ok {
		return fmt.Errorf("current context %q not found in kubeconfig", config.CurrentContext)
	}

	return nil
}

// LoadKubeconfigFromEnv loads kubeconfig from KUBECONFIG environment variable.
// Falls back to ~/.kube/config if KUBECONFIG is not set.
func LoadKubeconfigFromEnv() ([]byte, error) {
	kubeconfigPath := os.Getenv("KUBECONFIG")
	if kubeconfigPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}
		kubeconfigPath = filepath.Join(home, ".kube", "config")
	}

	return LoadKubeconfigFromFile(kubeconfigPath)
}

// GetContexts returns list of available contexts in kubeconfig.
func GetContexts(kubeconfig []byte) ([]string, error) {
	config, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	contexts := make([]string, 0, len(config.Contexts))
	for name := range config.Contexts {
		contexts = append(contexts, name)
	}

	return contexts, nil
}

// GetCurrentContext returns the current context name.
func GetCurrentContext(kubeconfig []byte) (string, error) {
	config, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return "", fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	return config.CurrentContext, nil
}

// SetCurrentContext sets the current context in kubeconfig.
// Returns the modified kubeconfig bytes.
func SetCurrentContext(kubeconfig []byte, contextName string) ([]byte, error) {
	config, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	// Validate context exists
	if _, ok := config.Contexts[contextName]; !ok {
		available := make([]string, 0, len(config.Contexts))
		for name := range config.Contexts {
			available = append(available, name)
		}
		return nil, fmt.Errorf("context %q not found, available contexts: %v", contextName, available)
	}

	config.CurrentContext = contextName

	// Serialize back to bytes
	data, err := clientcmd.Write(*config)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize kubeconfig: %w", err)
	}

	return data, nil
}

// GetClusterEndpoint returns the API server endpoint for the current context.
func GetClusterEndpoint(kubeconfig []byte) (string, error) {
	config, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return "", fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	context, ok := config.Contexts[config.CurrentContext]
	if !ok {
		return "", fmt.Errorf("current context %q not found", config.CurrentContext)
	}

	cluster, ok := config.Clusters[context.Cluster]
	if !ok {
		return "", fmt.Errorf("cluster %q not found for context %q", context.Cluster, config.CurrentContext)
	}

	return cluster.Server, nil
}

// GetOKEClusterInfo extracts Oracle OKE-specific information from kubeconfig.
// Oracle OKE kubeconfigs typically include cluster OCID in the cluster name.
func GetOKEClusterInfo(kubeconfig []byte) (*OKEClusterInfo, error) {
	config, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	context, ok := config.Contexts[config.CurrentContext]
	if !ok {
		return nil, fmt.Errorf("current context %q not found", config.CurrentContext)
	}

	cluster, ok := config.Clusters[context.Cluster]
	if !ok {
		return nil, fmt.Errorf("cluster %q not found", context.Cluster)
	}

	return &OKEClusterInfo{
		Name:     context.Cluster,
		Endpoint: cluster.Server,
		Context:  config.CurrentContext,
	}, nil
}

// OKEClusterInfo contains Oracle OKE cluster information.
type OKEClusterInfo struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	Context  string `json:"context"`
}
