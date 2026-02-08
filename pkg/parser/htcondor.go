package parser

import (
	"fmt"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// ParseHTCondor parses an HTCondor submit file (stub for future implementation)
func ParseHTCondor(scriptPath string) (*slurm.ParseResult, error) {
	return nil, fmt.Errorf("HTCondor parser not yet implemented")
}
