package parser

import (
	"fmt"
	"os"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// SchedulerType represents the HPC scheduler type
type SchedulerType string

const (
	SchedulerSlurm      SchedulerType = "slurm"       // #SBATCH
	SchedulerLSF        SchedulerType = "lsf"         // #BSUB
	SchedulerPBS        SchedulerType = "pbs"         // #PBS
	SchedulerGridEngine SchedulerType = "gridengine"  // #$
	SchedulerHTCondor   SchedulerType = "htcondor"    // # (HTCondor submit file)
	SchedulerUnknown    SchedulerType = "unknown"
)

// UniversalParser auto-detects scheduler type and parses job scripts
type UniversalParser struct{}

// NewUniversalParser creates a new universal parser
func NewUniversalParser() *UniversalParser {
	return &UniversalParser{}
}

// Parse auto-detects scheduler type and parses the script
func (up *UniversalParser) Parse(scriptPath string) (*slurm.ParseResult, error) {
	// Read file to detect scheduler type
	content, err := os.ReadFile(scriptPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read script: %w", err)
	}

	// Detect scheduler type
	schedulerType := DetectSchedulerType(string(content))

	// Route to appropriate parser
	switch schedulerType {
	case SchedulerSlurm:
		return slurm.ParseSbatch(scriptPath)
	case SchedulerLSF:
		return ParseLSF(scriptPath)
	case SchedulerPBS:
		return ParsePBS(scriptPath)
	case SchedulerGridEngine:
		return ParseGridEngine(scriptPath)
	case SchedulerHTCondor:
		return ParseHTCondor(scriptPath)
	default:
		// Try Slurm as fallback (most common)
		return slurm.ParseSbatch(scriptPath)
	}
}

// ParseString parses script content directly (without file path)
func (up *UniversalParser) ParseString(content string) (*slurm.ParseResult, error) {
	// Detect scheduler type
	schedulerType := DetectSchedulerType(content)

	// Route to appropriate parser
	switch schedulerType {
	case SchedulerSlurm:
		return slurm.ParseSbatchString(content)
	default:
		// Try Slurm as fallback (most common)
		return slurm.ParseSbatchString(content)
	}
}

// DetectSchedulerType detects the scheduler type from script content
func DetectSchedulerType(content string) SchedulerType {
	lines := strings.Split(content, "\n")

	// Track directive counts
	slurmCount := 0
	lsfCount := 0
	pbsCount := 0
	sgeCount := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Check for scheduler-specific directives
		if strings.HasPrefix(trimmed, "#SBATCH") {
			slurmCount++
		} else if strings.HasPrefix(trimmed, "#BSUB") {
			lsfCount++
		} else if strings.HasPrefix(trimmed, "#PBS") {
			pbsCount++
		} else if strings.HasPrefix(trimmed, "#$") {
			sgeCount++
		}
	}

	// Determine scheduler by directive count
	if slurmCount > 0 {
		return SchedulerSlurm
	}
	if lsfCount > 0 {
		return SchedulerLSF
	}
	if pbsCount > 0 {
		return SchedulerPBS
	}
	if sgeCount > 0 {
		return SchedulerGridEngine
	}

	// No directives found - check for HTCondor submit file
	if strings.Contains(content, "executable") &&
	   strings.Contains(content, "queue") &&
	   !strings.HasPrefix(content, "#") {
		return SchedulerHTCondor
	}

	return SchedulerUnknown
}

// GetSchedulerInfo returns human-readable scheduler information
func GetSchedulerInfo(schedulerType SchedulerType) string {
	switch schedulerType {
	case SchedulerSlurm:
		return "Slurm Workload Manager (#SBATCH directives)"
	case SchedulerLSF:
		return "IBM Spectrum LSF (#BSUB directives)"
	case SchedulerPBS:
		return "PBS Pro / OpenPBS (#PBS directives)"
	case SchedulerGridEngine:
		return "Grid Engine / SGE (#$ directives)"
	case SchedulerHTCondor:
		return "HTCondor (submit file format)"
	default:
		return "Unknown scheduler"
	}
}
