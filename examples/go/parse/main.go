// Example: Parse an HPC job script using hpcparser.
//
// This example demonstrates how to:
//  1. Create a parser registry with all built-in schedulers
//  2. Parse a Slurm script with automatic scheduler detection
//  3. Inspect the parsed JobSpec fields
//  4. Print the result as JSON
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
)

func main() {
	// Sample Slurm job script
	script := `#!/bin/bash
#SBATCH --job-name=my-training
#SBATCH --partition=gpu
#SBATCH --nodes=2
#SBATCH --ntasks-per-node=4
#SBATCH --gres=gpu:a100:4
#SBATCH --time=24:00:00
#SBATCH --mem=64G
#SBATCH --output=train_%j.out
#SBATCH --error=train_%j.err
#SBATCH --account=research
#SBATCH --mail-type=END,FAIL
#SBATCH --mail-user=user@example.com

module load cuda/12.0
srun python train.py --epochs 100
`

	// Create a registry and register all built-in scheduler parsers
	registry := parser.NewRegistry()
	schedulers.RegisterAll(registry)

	// Parse with automatic scheduler detection
	result, err := registry.ParseWithDetection(strings.NewReader(script))
	if err != nil {
		log.Fatalf("Failed to parse script: %v", err)
	}

	jobspec := result.Spec

	// Inspect parsed fields
	fmt.Println("=== Parsed JobSpec ===")
	fmt.Printf("Detected scheduler: %s (confidence: %.2f)\n", result.DetectedScheduler, result.ConfidenceScore)
	fmt.Printf("Source scheduler:   %s\n", jobspec.SourceScheduler)
	fmt.Printf("Job name:           %s\n", jobspec.JobName)
	fmt.Printf("Queue/Partition:    %s\n", jobspec.Queue)
	fmt.Printf("Account:            %s\n", jobspec.Account)
	fmt.Printf("Nodes:              %d\n", jobspec.Resources.NodeCount)
	fmt.Printf("CPUs:               %d\n", jobspec.Resources.CpuCount)
	fmt.Printf("GPUs:               %d\n", jobspec.Resources.GpuCount)
	fmt.Printf("GPU type:           %s\n", jobspec.Resources.GpuType)
	fmt.Printf("Memory:             %s\n", jobspec.Resources.Memory)
	fmt.Printf("Walltime:           %s\n", jobspec.Resources.Walltime)
	fmt.Printf("Output file:        %s\n", jobspec.OutputFile)
	fmt.Printf("Error file:         %s\n", jobspec.ErrorFile)
	fmt.Printf("Mail type:          %s\n", jobspec.MailType)
	fmt.Printf("Mail user:          %s\n", jobspec.MailUser)

	// Print as JSON
	fmt.Println("\n=== JSON Output ===")
	data, err := json.MarshalIndent(jobspec, "", "  ")
	if err != nil {
		log.Fatalf("Failed to marshal JSON: %v", err)
	}
	fmt.Println(string(data))
}
