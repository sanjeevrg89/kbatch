package config

import (
	"os"
	"path/filepath"
	"testing"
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
