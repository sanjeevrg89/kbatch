package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Defaults.Namespace != "default" {
		t.Errorf("Expected default namespace=default, got %s", cfg.Defaults.Namespace)
	}
	if cfg.Defaults.DefaultQueue != "default-queue" {
		t.Errorf("Expected default queue=default-queue, got %s", cfg.Defaults.DefaultQueue)
	}
	if cfg.Validation.MaxGPUsPerJob != 64 {
		t.Errorf("Expected MaxGPUsPerJob=64, got %d", cfg.Validation.MaxGPUsPerJob)
	}
	if cfg.Validation.MaxMemoryPerJob != "512Gi" {
		t.Errorf("Expected MaxMemoryPerJob=512Gi, got %s", cfg.Validation.MaxMemoryPerJob)
	}
	if len(cfg.Validation.AllowedRegistries) != 3 {
		t.Errorf("Expected 3 default registries, got %d", len(cfg.Validation.AllowedRegistries))
	}
	if !cfg.Validation.DenyPrivileged {
		t.Error("Expected DenyPrivileged=true by default")
	}
}

func TestLoadConfigFromPath_ValidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
defaults:
  namespace: ml-team
  default_queue: gpu-queue
  default_image: nvcr.io/nvidia/pytorch:latest
validation:
  max_gpus_per_job: 128
  max_memory_per_job: "1Ti"
  max_cpus_per_job: 1024
  allowed_registries:
    - docker.io
    - nvcr.io
  deny_privileged: true
queue:
  enabled: true
  queue_url: "https://sqs.us-east-1.amazonaws.com/123/quantum"
  region: us-east-1
`
	if err := os.WriteFile(cfgPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("Failed to write test config: %v", err)
	}

	cfg, err := LoadConfigFromPath(cfgPath)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	if cfg.Defaults.Namespace != "ml-team" {
		t.Errorf("Expected namespace=ml-team, got %s", cfg.Defaults.Namespace)
	}
	if cfg.Defaults.DefaultQueue != "gpu-queue" {
		t.Errorf("Expected queue=gpu-queue, got %s", cfg.Defaults.DefaultQueue)
	}
	if cfg.Validation.MaxGPUsPerJob != 128 {
		t.Errorf("Expected MaxGPUsPerJob=128, got %d", cfg.Validation.MaxGPUsPerJob)
	}
	if !cfg.Queue.Enabled {
		t.Error("Expected queue enabled")
	}
	if len(cfg.Validation.AllowedRegistries) != 2 {
		t.Errorf("Expected 2 registries, got %d", len(cfg.Validation.AllowedRegistries))
	}
}

func TestLoadConfigFromPath_FileNotFound(t *testing.T) {
	_, err := LoadConfigFromPath("/nonexistent/config.yaml")
	if err == nil {
		t.Error("Expected error for nonexistent config file")
	}
}

func TestLoadConfigFromPath_InvalidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "bad.yaml")

	if err := os.WriteFile(cfgPath, []byte("{{{{not yaml"), 0644); err != nil {
		t.Fatalf("Failed to write file: %v", err)
	}

	_, err := LoadConfigFromPath(cfgPath)
	if err == nil {
		t.Error("Expected error for invalid YAML")
	}
}

func TestLoadConfig_FallsBackToDefaults(t *testing.T) {
	// When no config file exists in known paths, LoadConfig returns defaults
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig should not error on fallback: %v", err)
	}
	if cfg.Defaults.Namespace != "default" {
		t.Errorf("Fallback should return default namespace, got %s", cfg.Defaults.Namespace)
	}
}

func TestSaveConfig(t *testing.T) {
	// Override HOME to temp dir for isolated test
	tmpDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	t.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", originalHome)

	cfg := DefaultConfig()
	cfg.Defaults.Namespace = "test-ns"

	if err := SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	// Verify file exists
	savedPath := filepath.Join(tmpDir, ".quantum", "config.yaml")
	if _, err := os.Stat(savedPath); os.IsNotExist(err) {
		t.Error("Config file should exist after save")
	}

	// Reload and verify
	loaded, err := LoadConfigFromPath(savedPath)
	if err != nil {
		t.Fatalf("Failed to reload saved config: %v", err)
	}
	if loaded.Defaults.Namespace != "test-ns" {
		t.Errorf("Expected namespace=test-ns, got %s", loaded.Defaults.Namespace)
	}
}

// TestLoadConfig_Priority tests that project-local config takes priority
func TestLoadConfig_Priority(t *testing.T) {
	tmpDir := t.TempDir()
	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	os.Chdir(tmpDir)

	// Create project-local config
	projectYAML := `
defaults:
  namespace: project-local
  default_queue: project-queue
validation:
  max_gpus_per_job: 256
`
	if err := os.WriteFile("quantum.yaml", []byte(projectYAML), 0644); err != nil {
		t.Fatalf("Failed to write project config: %v", err)
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// Project-local config should take priority
	if cfg.Defaults.Namespace != "project-local" {
		t.Errorf("Expected namespace=project-local, got %s", cfg.Defaults.Namespace)
	}
	if cfg.Validation.MaxGPUsPerJob != 256 {
		t.Errorf("Expected MaxGPUsPerJob=256 from project config, got %d", cfg.Validation.MaxGPUsPerJob)
	}
}

// TestLoadConfig_UserHomeConfig tests loading from user home directory
func TestLoadConfig_UserHomeConfig(t *testing.T) {
	tmpDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	defer os.Setenv("HOME", originalHome)
	os.Setenv("HOME", tmpDir)

	// Create user home config
	quantumDir := filepath.Join(tmpDir, ".quantum")
	if err := os.MkdirAll(quantumDir, 0755); err != nil {
		t.Fatalf("Failed to create .quantum dir: %v", err)
	}

	homeYAML := `
defaults:
  namespace: user-home
  default_queue: home-queue
validation:
  max_gpus_per_job: 128
`
	if err := os.WriteFile(filepath.Join(quantumDir, "config.yaml"), []byte(homeYAML), 0644); err != nil {
		t.Fatalf("Failed to write home config: %v", err)
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	if cfg.Defaults.Namespace != "user-home" {
		t.Errorf("Expected namespace=user-home, got %s", cfg.Defaults.Namespace)
	}
	if cfg.Validation.MaxGPUsPerJob != 128 {
		t.Errorf("Expected MaxGPUsPerJob=128, got %d", cfg.Validation.MaxGPUsPerJob)
	}
}

// TestValidationConfig_AllowedNamespaces tests allowed namespaces configuration
func TestValidationConfig_AllowedNamespaces(t *testing.T) {
	cfg := &QuantumConfig{
		Validation: ValidationConfig{
			AllowedNamespaces: []string{"default", "production", "staging"},
		},
	}

	assert.Equal(t, 3, len(cfg.Validation.AllowedNamespaces))
	assert.Equal(t, "default", cfg.Validation.AllowedNamespaces[0])
	assert.Equal(t, "production", cfg.Validation.AllowedNamespaces[1])
	assert.Equal(t, "staging", cfg.Validation.AllowedNamespaces[2])
}

// TestQueueConfig_DisabledByDefault tests queue config defaults
func TestQueueConfig_DisabledByDefault(t *testing.T) {
	cfg := DefaultConfig()

	assert.False(t, cfg.Queue.Enabled, "Queue should be disabled by default")
	assert.Empty(t, cfg.Queue.QueueURL, "Queue URL should be empty by default")
	assert.Empty(t, cfg.Queue.Region, "Queue region should be empty by default")
}

// TestSaveConfig_CreatesDirectory tests that SaveConfig creates the .quantum directory
func TestSaveConfig_CreatesDirectory(t *testing.T) {
	tmpDir := t.TempDir()
	originalHome := os.Getenv("HOME")
	defer os.Setenv("HOME", originalHome)
	os.Setenv("HOME", tmpDir)

	cfg := DefaultConfig()
	cfg.Defaults.Namespace = "directory-test"

	if err := SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	// Verify directory was created
	quantumDir := filepath.Join(tmpDir, ".quantum")
	info, err := os.Stat(quantumDir)
	if err != nil {
		t.Fatalf("Failed to stat .quantum directory: %v", err)
	}

	assert.True(t, info.IsDir(), ".quantum should be a directory")

	// Verify permissions (should be 0755)
	mode := info.Mode().Perm()
	expectedMode := os.FileMode(0755)
	if mode != expectedMode {
		t.Errorf("Expected directory permissions 0755, got %04o", mode)
	}
}

// TestDefaultsConfig_DefaultImageOptional tests default image is optional
func TestDefaultsConfig_DefaultImageOptional(t *testing.T) {
	t.Run("config with default image", func(t *testing.T) {
		tmpDir := t.TempDir()
		cfgPath := filepath.Join(tmpDir, "config.yaml")

		yamlContent := `
defaults:
  namespace: test
  default_image: "nvidia/cuda:12.0-runtime"
`
		if err := os.WriteFile(cfgPath, []byte(yamlContent), 0644); err != nil {
			t.Fatalf("Failed to write config: %v", err)
		}

		cfg, err := LoadConfigFromPath(cfgPath)
		if err != nil {
			t.Fatalf("Failed to load config: %v", err)
		}

		assert.Equal(t, "nvidia/cuda:12.0-runtime", cfg.Defaults.DefaultImage)
	})

	t.Run("config without default image", func(t *testing.T) {
		cfg := DefaultConfig()
		assert.Empty(t, cfg.Defaults.DefaultImage, "Default image should be empty")
	})
}

// TestConfig_MergeWithDefaults tests that loading config merges with defaults
func TestConfig_MergeWithDefaults(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "partial-config.yaml")

	// Only specify some values, rest should come from defaults
	yamlContent := `
defaults:
  namespace: custom-ns
validation:
  max_gpus_per_job: 32
`
	if err := os.WriteFile(cfgPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}

	cfg, err := LoadConfigFromPath(cfgPath)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Custom value
	assert.Equal(t, "custom-ns", cfg.Defaults.Namespace)
	assert.Equal(t, 32, cfg.Validation.MaxGPUsPerJob)

	// Default value (not specified in config)
	assert.Equal(t, "default-queue", cfg.Defaults.DefaultQueue, "Should get default queue")
	assert.Equal(t, "512Gi", cfg.Validation.MaxMemoryPerJob, "Should get default memory")
}

// TestValidationConfig_DenyPrivilegedTrue tests deny privileged setting
func TestValidationConfig_DenyPrivilegedTrue(t *testing.T) {
	cfg := &QuantumConfig{
		Validation: ValidationConfig{
			DenyPrivileged: true,
		},
	}

	assert.True(t, cfg.Validation.DenyPrivileged)
}

// TestValidationConfig_DenyPrivilegedFalse tests allowing privileged containers
func TestValidationConfig_DenyPrivilegedFalse(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
validation:
  deny_privileged: false
`
	if err := os.WriteFile(cfgPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}

	cfg, err := LoadConfigFromPath(cfgPath)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	assert.False(t, cfg.Validation.DenyPrivileged, "Privileged containers should be allowed")
}

// TestConfig_AllRegistriesPreserved tests that allowed registries list is preserved
func TestConfig_AllRegistriesPreserved(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
validation:
  allowed_registries:
    - "docker.io"
    - "gcr.io"
    - "private-registry.com"
    - "localhost:5000"
`
	if err := os.WriteFile(cfgPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}

	cfg, err := LoadConfigFromPath(cfgPath)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	assert.Equal(t, 4, len(cfg.Validation.AllowedRegistries))
	assert.Contains(t, cfg.Validation.AllowedRegistries, "docker.io")
	assert.Contains(t, cfg.Validation.AllowedRegistries, "gcr.io")
	assert.Contains(t, cfg.Validation.AllowedRegistries, "private-registry.com")
	assert.Contains(t, cfg.Validation.AllowedRegistries, "localhost:5000")
}
