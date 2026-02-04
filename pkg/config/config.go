// Package config provides configurable resource limits and defaults
// loaded from ~/.quantum/config.yaml or quantum.yaml in the project root.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// QuantumConfig represents the full user/project configuration.
type QuantumConfig struct {
	Defaults   DefaultsConfig   `yaml:"defaults"`
	Validation ValidationConfig `yaml:"validation"`
	Queue      QueueConfig      `yaml:"queue,omitempty"`
}

// DefaultsConfig holds default job parameters.
type DefaultsConfig struct {
	Namespace    string `yaml:"namespace"`
	DefaultQueue string `yaml:"default_queue"`
	DefaultImage string `yaml:"default_image,omitempty"`
}

// ValidationConfig holds resource limit enforcement parameters.
type ValidationConfig struct {
	MaxGPUsPerJob     int      `yaml:"max_gpus_per_job"`
	MaxMemoryPerJob   string   `yaml:"max_memory_per_job"`
	MaxCPUsPerJob     int      `yaml:"max_cpus_per_job"`
	AllowedRegistries []string `yaml:"allowed_registries"`
	AllowedNamespaces []string `yaml:"allowed_namespaces"`
	DenyPrivileged    bool     `yaml:"deny_privileged"`
}

// QueueConfig holds async queue parameters.
type QueueConfig struct {
	Enabled  bool   `yaml:"enabled"`
	QueueURL string `yaml:"queue_url,omitempty"`
	Region   string `yaml:"region,omitempty"`
}

// DefaultConfig returns a sensible default configuration.
func DefaultConfig() *QuantumConfig {
	return &QuantumConfig{
		Defaults: DefaultsConfig{
			Namespace:    "default",
			DefaultQueue: "default-queue",
		},
		Validation: ValidationConfig{
			MaxGPUsPerJob:   64,
			MaxMemoryPerJob: "512Gi",
			MaxCPUsPerJob:   512,
			AllowedRegistries: []string{
				"docker.io",
				"nvcr.io",
				"ghcr.io",
			},
			DenyPrivileged: true,
		},
	}
}

// LoadConfig loads configuration from the standard search paths:
// 1. ./quantum.yaml (project root)
// 2. ~/.quantum/config.yaml (user home)
// 3. Falls back to defaults if no file found.
func LoadConfig() (*QuantumConfig, error) {
	// Try project-local config
	if cfg, err := loadFromFile("quantum.yaml"); err == nil {
		return cfg, nil
	}

	// Try user home config
	home, err := os.UserHomeDir()
	if err == nil {
		homePath := filepath.Join(home, ".quantum", "config.yaml")
		if cfg, err := loadFromFile(homePath); err == nil {
			return cfg, nil
		}
	}

	// Fall back to defaults
	return DefaultConfig(), nil
}

// LoadConfigFromPath loads configuration from a specific file path.
func LoadConfigFromPath(path string) (*QuantumConfig, error) {
	return loadFromFile(path)
}

func loadFromFile(path string) (*QuantumConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config file not found: %w", err)
	}

	cfg := DefaultConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config %s: %w", path, err)
	}

	return cfg, nil
}

// SaveConfig writes the configuration to ~/.quantum/config.yaml.
func SaveConfig(cfg *QuantumConfig) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("cannot determine home directory: %w", err)
	}

	dir := filepath.Join(home, ".quantum")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("cannot create config directory: %w", err)
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	return nil
}
