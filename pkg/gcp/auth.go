package gcp

import (
	"fmt"
	"os"

	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/clientcmd/api"
)

// LoadKubeconfigFromFile loads kubeconfig from a file path
// Typically obtained via: gcloud container clusters get-credentials CLUSTER_NAME --region REGION
func LoadKubeconfigFromFile(path string) ([]byte, error) {
	if path == "" {
		return nil, fmt.Errorf("kubeconfig path cannot be empty")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read kubeconfig file: %w", err)
	}

	// Validate that it's a valid kubeconfig
	if err := ValidateKubeconfig(data); err != nil {
		return nil, fmt.Errorf("invalid kubeconfig: %w", err)
	}

	return data, nil
}

// ValidateKubeconfig validates that the kubeconfig is well-formed
func ValidateKubeconfig(kubeconfig []byte) error {
	if len(kubeconfig) == 0 {
		return fmt.Errorf("kubeconfig is empty")
	}

	// Parse the kubeconfig to validate it
	config, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	// Check required fields
	if err := validateConfig(config); err != nil {
		return fmt.Errorf("invalid kubeconfig structure: %w", err)
	}

	return nil
}

// validateConfig checks that the kubeconfig has required fields
func validateConfig(config *api.Config) error {
	if config == nil {
		return fmt.Errorf("config is nil")
	}

	if len(config.Clusters) == 0 {
		return fmt.Errorf("no clusters defined in kubeconfig")
	}

	if len(config.AuthInfos) == 0 {
		return fmt.Errorf("no auth info defined in kubeconfig")
	}

	if len(config.Contexts) == 0 {
		return fmt.Errorf("no contexts defined in kubeconfig")
	}

	if config.CurrentContext == "" {
		return fmt.Errorf("no current context set in kubeconfig")
	}

	// Validate that current context exists
	if _, ok := config.Contexts[config.CurrentContext]; !ok {
		return fmt.Errorf("current context '%s' not found in kubeconfig", config.CurrentContext)
	}

	return nil
}

// LoadKubeconfigFromEnv loads kubeconfig from KUBECONFIG environment variable
func LoadKubeconfigFromEnv() ([]byte, error) {
	kubeconfigPath := os.Getenv("KUBECONFIG")
	if kubeconfigPath == "" {
		// Fall back to default location
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}
		kubeconfigPath = fmt.Sprintf("%s/.kube/config", home)
	}

	return LoadKubeconfigFromFile(kubeconfigPath)
}

// GetContexts returns list of available contexts in kubeconfig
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

// GetCurrentContext returns the current context name
func GetCurrentContext(kubeconfig []byte) (string, error) {
	config, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return "", fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	if config.CurrentContext == "" {
		return "", fmt.Errorf("no current context set")
	}

	return config.CurrentContext, nil
}

// SetCurrentContext sets the current context in kubeconfig
func SetCurrentContext(kubeconfig []byte, contextName string) ([]byte, error) {
	config, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to parse kubeconfig: %w", err)
	}

	// Check if context exists
	if _, ok := config.Contexts[contextName]; !ok {
		return nil, fmt.Errorf("context '%s' not found in kubeconfig", contextName)
	}

	config.CurrentContext = contextName

	// Write back to bytes
	return clientcmd.Write(*config)
}
