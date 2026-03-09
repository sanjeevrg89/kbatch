package skypilot

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// SkyResources represents the resources section of a SkyPilot task YAML.
// It maps HPC resource specifications to cloud instance requirements.
type SkyResources struct {
	// Cloud is the target cloud provider (e.g., "aws", "gcp", "azure").
	// Empty means SkyPilot auto-selects the cheapest.
	Cloud string `yaml:"cloud,omitempty"`

	// Region constrains the deployment to a specific cloud region.
	Region string `yaml:"region,omitempty"`

	// Accelerators specifies GPU requirements (e.g., "V100:4", "A100:8").
	Accelerators string `yaml:"accelerators,omitempty"`

	// Cpus specifies the minimum vCPU count (e.g., "4+").
	Cpus string `yaml:"cpus,omitempty"`

	// Memory specifies the minimum memory (e.g., "16+").
	Memory string `yaml:"memory,omitempty"`

	// DiskSize specifies the disk size in GB.
	DiskSize int `yaml:"disk_size,omitempty"`

	// UseSpot enables spot/preemptible instances for cost savings.
	UseSpot bool `yaml:"use_spot,omitempty"`

	// InstanceType specifies an exact instance type (overrides cpus/memory).
	InstanceType string `yaml:"instance_type,omitempty"`
}

// MapResources converts an ir.Resources to SkyPilot resource specifications.
// It translates CPU count, memory, GPU requirements, and other compute
// resources to the format expected by SkyPilot YAML.
func MapResources(res ir.Resources) SkyResources {
	sky := SkyResources{}

	// Map CPUs
	if res.CpuCount > 0 {
		sky.Cpus = fmt.Sprintf("%d+", res.CpuCount)
	}

	// Map memory
	if res.Memory != "" {
		sky.Memory = normalizeMemory(res.Memory)
	}

	// Map GPUs
	if res.GpuCount > 0 {
		if res.GpuType != "" {
			sky.Accelerators = fmt.Sprintf("%s:%d", res.GpuType, res.GpuCount)
		} else {
			sky.Accelerators = fmt.Sprintf("GPU:%d", res.GpuCount)
		}
	}

	return sky
}

// normalizeMemory converts HPC memory strings to SkyPilot format.
// HPC uses formats like "4G", "4096M", "4096MB" while SkyPilot uses "4+".
func normalizeMemory(mem string) string {
	mem = strings.TrimSpace(mem)
	mem = strings.ToUpper(mem)

	// Extract numeric value
	var numStr string
	var unit string
	for i, c := range mem {
		if c >= '0' && c <= '9' || c == '.' {
			numStr = mem[:i+1]
		} else {
			unit = mem[i:]
			break
		}
	}
	if numStr == "" {
		return mem
	}

	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return mem
	}

	// Convert to GB
	switch {
	case strings.HasPrefix(unit, "T"):
		val *= 1024
	case strings.HasPrefix(unit, "G"):
		// already in GB
	case strings.HasPrefix(unit, "M"):
		val /= 1024
	case strings.HasPrefix(unit, "K"):
		val /= (1024 * 1024)
	}

	return fmt.Sprintf("%.0f+", val)
}
