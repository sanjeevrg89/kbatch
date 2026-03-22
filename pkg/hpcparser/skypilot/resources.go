package skypilot

import (
	"strconv"
	"strings"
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

	// Memory specifies the minimum memory in GB (e.g., "16GB").
	Memory string `yaml:"memory,omitempty"`

	// DiskSize specifies the disk size in GB.
	DiskSize int `yaml:"disk_size,omitempty"`

	// UseSpot enables spot/preemptible instances for cost savings.
	UseSpot bool `yaml:"use_spot,omitempty"`

	// JobRecovery specifies the recovery strategy for spot instances
	// (e.g., "FAILOVER").
	JobRecovery string `yaml:"job_recovery,omitempty"`

	// InstanceType specifies an exact instance type (overrides cpus/memory).
	InstanceType string `yaml:"instance_type,omitempty"`
}

// normalizeMemory converts HPC memory strings to SkyPilot GB format (e.g., "16GB").
func normalizeMemory(mem string) string {
	mem = strings.TrimSpace(mem)
	upper := strings.ToUpper(mem)

	var numStr string
	var unit string
	for i, c := range upper {
		if c >= '0' && c <= '9' || c == '.' {
			numStr = upper[:i+1]
		} else {
			unit = upper[i:]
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

	// Format as integer GB when possible, otherwise one decimal place
	if val == float64(int(val)) {
		return strconv.Itoa(int(val)) + "GB"
	}
	return strconv.FormatFloat(val, 'f', 1, 64) + "GB"
}
