package coreweave

import (
	"os"
	"testing"
)

func TestLoadKubeconfigFromFile(t *testing.T) {
	// Create a temporary kubeconfig file
	tmpfile, err := os.CreateTemp("", "kubeconfig-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())

	// Write mock kubeconfig
	kubeconfigContent := mockKubeconfig()
	if _, err := tmpfile.Write(kubeconfigContent); err != nil {
		t.Fatal(err)
	}
	if err := tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	// Test loading from file
	data, err := LoadKubeconfigFromFile(tmpfile.Name())
	if err != nil {
		t.Fatalf("Failed to load kubeconfig: %v", err)
	}

	if len(data) == 0 {
		t.Error("Expected non-empty kubeconfig data")
	}

	// Test with non-existent file
	_, err = LoadKubeconfigFromFile("/nonexistent/path/kubeconfig")
	if err == nil {
		t.Error("Expected error with non-existent file")
	}

	// Test with empty path
	_, err = LoadKubeconfigFromFile("")
	if err == nil {
		t.Error("Expected error with empty path")
	}
}

func TestValidateKubeconfig(t *testing.T) {
	// Test with valid kubeconfig
	validKubeconfig := mockKubeconfig()
	if err := ValidateKubeconfig(validKubeconfig); err != nil {
		t.Errorf("Expected valid kubeconfig to pass validation: %v", err)
	}

	// Test with empty kubeconfig
	if err := ValidateKubeconfig([]byte{}); err == nil {
		t.Error("Expected error with empty kubeconfig")
	}

	// Test with invalid YAML
	invalidYAML := []byte("this is not valid YAML: {]}")
	if err := ValidateKubeconfig(invalidYAML); err == nil {
		t.Error("Expected error with invalid YAML")
	}

	// Test with incomplete kubeconfig (missing clusters)
	incompleteConfig := []byte(`
apiVersion: v1
kind: Config
current-context: test
contexts:
- context:
    cluster: test
    user: test
  name: test
users:
- name: test
  user:
    token: test
`)
	if err := ValidateKubeconfig(incompleteConfig); err == nil {
		t.Error("Expected error with incomplete kubeconfig (no clusters)")
	}
}

func TestGetContexts(t *testing.T) {
	kubeconfig := mockKubeconfig()

	contexts, err := GetContexts(kubeconfig)
	if err != nil {
		t.Fatalf("Failed to get contexts: %v", err)
	}

	if len(contexts) == 0 {
		t.Error("Expected at least one context")
	}

	// Check if expected context exists
	found := false
	for _, ctx := range contexts {
		if ctx == "coreweave-ord1" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Expected to find 'coreweave-ord1' context")
	}
}

func TestGetCurrentContext(t *testing.T) {
	kubeconfig := mockKubeconfig()

	currentContext, err := GetCurrentContext(kubeconfig)
	if err != nil {
		t.Fatalf("Failed to get current context: %v", err)
	}

	if currentContext != "coreweave-ord1" {
		t.Errorf("Expected current context 'coreweave-ord1', got: %s", currentContext)
	}

	// Test with kubeconfig that has no current context
	noCurrentContext := []byte(`
apiVersion: v1
kind: Config
clusters:
- cluster:
    server: https://test.com
  name: test
contexts:
- context:
    cluster: test
    user: test
  name: test
users:
- name: test
  user:
    token: test
`)

	_, err = GetCurrentContext(noCurrentContext)
	if err == nil {
		t.Error("Expected error when no current context is set")
	}
}

func TestSetCurrentContext(t *testing.T) {
	// Create kubeconfig with multiple contexts
	multiContextConfig := []byte(`
apiVersion: v1
kind: Config
current-context: context1
clusters:
- cluster:
    server: https://test1.com
  name: cluster1
- cluster:
    server: https://test2.com
  name: cluster2
contexts:
- context:
    cluster: cluster1
    user: user1
  name: context1
- context:
    cluster: cluster2
    user: user2
  name: context2
users:
- name: user1
  user:
    token: token1
- name: user2
  user:
    token: token2
`)

	// Set to context2
	updatedConfig, err := SetCurrentContext(multiContextConfig, "context2")
	if err != nil {
		t.Fatalf("Failed to set current context: %v", err)
	}

	// Verify it was updated
	currentContext, err := GetCurrentContext(updatedConfig)
	if err != nil {
		t.Fatalf("Failed to get current context: %v", err)
	}

	if currentContext != "context2" {
		t.Errorf("Expected current context 'context2', got: %s", currentContext)
	}

	// Test setting non-existent context
	_, err = SetCurrentContext(multiContextConfig, "nonexistent")
	if err == nil {
		t.Error("Expected error when setting non-existent context")
	}
}
