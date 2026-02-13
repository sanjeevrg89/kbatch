package main

import (
	"fmt"
	"os"

	"github.com/lifeiscrazy/quantumhpc/pkg/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/lifeiscrazy/quantumhpc/pkg/translate"
	"github.com/spf13/cobra"
)

var version = "0.2.0"

var rootCmd = &cobra.Command{
	Use:   "quantum",
	Short: "QuantumHPC Translator - Convert HPC scripts to Kubernetes",
	Long: `QuantumHPC Translator converts Slurm, PBS, LSF, and Grid Engine scripts
into Kubernetes workloads automatically.

Your existing HPC scripts. Cloud-native Kubernetes. Zero YAML required.`,
	Version: version,
}

var translateCmd = &cobra.Command{
	Use:   "translate <script>",
	Short: "Translate an HPC script to Kubernetes YAML",
	Long: `Parse an HPC script and output the equivalent Kubernetes YAML.
Supports Slurm, PBS, LSF, and Grid Engine script formats.`,
	Args: cobra.ExactArgs(1),
	RunE: translateScript,
}

var validateCmd = &cobra.Command{
	Use:   "validate <script>",
	Short: "Validate an HPC script",
	Long: `Validate an HPC script and display parsed information
without generating Kubernetes resources.`,
	Args: cobra.ExactArgs(1),
	RunE: validateScript,
}

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Run the translation API server",
	Long:  `Start an HTTP server that provides translation via REST API.`,
	RunE:  serveAPI,
}

func translateScript(cmd *cobra.Command, args []string) error {
	scriptPath := args[0]

	// Parse the script
	universalParser := parser.NewUniversalParser()
	result, err := universalParser.Parse(scriptPath)
	if err != nil {
		return fmt.Errorf("failed to parse script: %w", err)
	}

	// Translate to Kubernetes
	k8sResource, err := translate.TranslateJob(result.Spec, result.WorkloadType)
	if err != nil {
		return fmt.Errorf("failed to translate: %w", err)
	}

	// Output YAML
	yamlBytes, err := translate.ToYAML(k8sResource)
	if err != nil {
		return fmt.Errorf("failed to serialize: %w", err)
	}

	fmt.Println(string(yamlBytes))
	return nil
}

func validateScript(cmd *cobra.Command, args []string) error {
	scriptPath := args[0]

	// Parse the script
	universalParser := parser.NewUniversalParser()
	result, err := universalParser.Parse(scriptPath)
	if err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}

	spec := result.Spec

	fmt.Println("Script is valid!")
	fmt.Println()
	fmt.Println("Parsed Job Specification:")
	fmt.Printf("   Name:         %s\n", spec.Name)
	fmt.Printf("   Nodes:        %d\n", spec.Nodes)
	fmt.Printf("   GPUs/Node:    %d\n", spec.GPUsPerNode)
	fmt.Printf("   Total GPUs:   %d\n", spec.Nodes*spec.GPUsPerNode)
	fmt.Printf("   CPUs/Task:    %d\n", spec.CPUsPerTask)
	if spec.Memory != "" {
		fmt.Printf("   Memory:       %s\n", spec.Memory)
	}
	if spec.TimeLimit > 0 {
		fmt.Printf("   Time Limit:   %s\n", spec.TimeLimit)
	}
	fmt.Printf("   Workload:     %s\n", result.WorkloadType)
	fmt.Printf("   Queue:        %s\n", spec.Partition)

	return nil
}

func serveAPI(cmd *cobra.Command, args []string) error {
	fmt.Println("Starting QuantumHPC Translator API server...")
	fmt.Println("   Port: 8080")
	fmt.Println("   Endpoints:")
	fmt.Println("     POST /v1/translate - Translate a script")
	fmt.Println("     POST /v1/validate  - Validate a script")
	fmt.Println("     GET  /health       - Health check")
	// TODO: Start actual API server
	fmt.Println("\nWarning: API server not yet implemented in this version")
	return nil
}

func main() {
	rootCmd.AddCommand(translateCmd)
	rootCmd.AddCommand(validateCmd)
	rootCmd.AddCommand(serveCmd)

	// Add slurm package import reference to avoid unused import error
	_ = slurm.JobSpec{}

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
