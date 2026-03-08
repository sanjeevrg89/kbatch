package skypilot

import (
	"fmt"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// SkyResources holds the Sky Pilot resource fields mapped from HPC resources.
type SkyResources struct {
	Cpus         string
	Memory       string
	Accelerators string
	DiskSize     int
	UseSpot      bool   // whether to use spot/preemptible instances
	JobRecovery  string // recovery strategy for managed spot jobs (e.g., "FAILOVER")
}

// SkyAutostop holds autostop configuration derived from HPC walltime.
type SkyAutostop struct {
	IdleMinutes int
	Down        bool
}

// MapResourcesResult holds the full result of mapping HPC resources to Sky Pilot.
type MapResourcesResult struct {
	Resources SkyResources
	Autostop  *SkyAutostop
	NumNodes  int
	Warnings  []Warning
}

// MapResources converts an ir.JobSpec's resources into Sky Pilot equivalents.
// Unmappable resources (Constraints, scheduler-specific Extensions) produce
// warnings rather than errors.
func MapResources(spec *ir.JobSpec) MapResourcesResult {
	var warnings []Warning

	mem, err := NormalizeMemory(spec.Memory)
	if err != nil {
		warnings = append(warnings, Warning{
			Field:   "memory",
			Message: fmt.Sprintf("could not normalize memory %q: %v", spec.Memory, err),
		})
		mem = ""
	}

	res := SkyResources{
		Cpus:         mapCpus(spec.CpuCount),
		Memory:       mem,
		Accelerators: mapGPU(spec.GpuCount, spec.GpuType),
	}

	autostop := walltimeToAutostop(spec.Walltime)

	numNodes := 0
	if spec.NodeCount > 1 {
		numNodes = spec.NodeCount
	}

	// Warn about unmappable fields
	if spec.Constraints != "" {
		warnings = append(warnings, Warning{
			Field:   "constraints",
			Message: fmt.Sprintf("constraints %q cannot be mapped to Sky Pilot resources", spec.Constraints),
		})
	}

	if len(spec.Extensions) > 0 {
		warnings = append(warnings, Warning{
			Field:   "extensions",
			Message: "scheduler-specific extensions are not mapped to Sky Pilot",
		})
	}

	return MapResourcesResult{
		Resources: res,
		Autostop:  autostop,
		NumNodes:  numNodes,
		Warnings:  warnings,
	}
}

// NormalizeMemory converts HPC memory strings to Sky Pilot format.
// Examples: "4G" -> "4GB", "4096M" -> "4096MB", "4gb" -> "4GB",
// "4096" -> "4096MB" (no unit assumes MB), "" -> "".
func NormalizeMemory(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}

	// Find where the numeric part ends
	var numStr, unit string
	i := 0
	for i < len(raw) && (raw[i] >= '0' && raw[i] <= '9' || raw[i] == '.') {
		i++
	}

	if i == 0 {
		return "", fmt.Errorf("invalid memory format: no numeric prefix in %q", raw)
	}

	numStr = raw[:i]
	unit = strings.ToUpper(strings.TrimSpace(raw[i:]))

	if unit == "" {
		// Pure numeric, assume MB
		unit = "MB"
	}

	// Normalize unit to standard form
	switch unit {
	case "K", "KB":
		unit = "KB"
	case "M", "MB":
		unit = "MB"
	case "G", "GB":
		unit = "GB"
	case "T", "TB":
		unit = "TB"
	case "P", "PB":
		unit = "PB"
	default:
		return "", fmt.Errorf("unknown memory unit %q in %q", unit, raw)
	}

	return numStr + unit, nil
}

// gpuTypeMap maps lowercase HPC GPU names to SkyPilot accelerator names.
var gpuTypeMap = map[string]string{
	"a100": "A100", "a100-80g": "A100-80GB", "a100-80gb": "A100-80GB",
	"a100-sxm": "A100-80GB-SXM", "h100": "H100", "h100-sxm": "H100-SXM",
	"h200": "H200", "v100": "V100", "t4": "T4",
	"l4": "L4", "l40": "L40", "l40s": "L40S",
	"a10": "A10", "a10g": "A10G", "a40": "A40", "a6000": "A6000",
	"rtx3090": "RTX3090", "rtx4090": "RTX4090",
}

// NormalizeGPUType looks up an HPC GPU type name in gpuTypeMap and returns
// the SkyPilot accelerator name. Returns empty string if unknown.
func NormalizeGPUType(gpuType string) string {
	if gpuType == "" {
		return ""
	}
	normalized := strings.ToLower(gpuType)
	if skyName, ok := gpuTypeMap[normalized]; ok {
		return skyName
	}
	return ""
}

// mapGPU converts an HPC GPU count and optional type to a Sky Pilot accelerators string.
// Returns empty string if no GPUs requested.
func mapGPU(gpuCount int, gpuType string) string {
	if gpuCount <= 0 {
		return ""
	}
	if gpuType != "" {
		if skyName := NormalizeGPUType(gpuType); skyName != "" {
			return fmt.Sprintf("%s:%d", skyName, gpuCount)
		}
	}
	return fmt.Sprintf("GPU:%d", gpuCount)
}

// walltimeToAutostop converts an HPC walltime duration to Sky Pilot autostop config.
// Returns nil if walltime is zero (no autostop).
func walltimeToAutostop(walltime time.Duration) *SkyAutostop {
	if walltime <= 0 {
		return nil
	}
	minutes := int(walltime.Minutes())
	if minutes < 1 {
		minutes = 1
	}
	return &SkyAutostop{
		IdleMinutes: minutes,
		Down:        true,
	}
}

// mapCpus converts an HPC CPU count to Sky Pilot cpus string format.
// Sky Pilot uses "N+" to mean "at least N CPUs".
func mapCpus(cpuCount int) string {
	if cpuCount <= 0 {
		return ""
	}
	return fmt.Sprintf("%d+", cpuCount)
}
