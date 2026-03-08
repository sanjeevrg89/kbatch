package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/skypilot"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var deployDryRun bool
var deployCluster string
var deployInfra string

var deployCmd = &cobra.Command{
	Use:   "deploy [script]",
	Short: "Parse an HPC script, convert to Sky Pilot, and launch",
	Long: `Deploy an HPC job script to cloud via Sky Pilot.

Parses the script, converts to Sky Pilot YAML, shows a resource summary,
and prompts for confirmation before launching.

Examples:
  hpcparser deploy job.sh                    Deploy with auto-detected scheduler
  hpcparser deploy job.sh --dry-run          Show what would happen without launching
  hpcparser deploy job.sh -c mycluster       Launch with a specific cluster name
  hpcparser deploy job.sh --infra aws        Deploy to AWS
  hpcparser deploy job.sh --infra gcp/us-west1  Deploy to GCP region
  hpcparser deploy job.sh --infra kubernetes Deploy to local K8s

The deploy command:
  1. Parses the HPC script (auto-detects scheduler)
  2. Converts resources to Sky Pilot equivalents
  3. Shows a resource summary with any warnings
  4. Prompts for y/N confirmation
  5. Writes Sky Pilot YAML to a temp file
  6. Launches via "sky launch" with streaming output`,
	Args: cobra.ExactArgs(1),
	RunE: deployRun,
}

func init() {
	deployCmd.Flags().BoolVar(&deployDryRun, "dry-run", false, "Show what would happen without launching")
	deployCmd.Flags().StringVarP(&deployCluster, "cluster", "c", "", "Cluster name (default: derived from job name)")
	deployCmd.Flags().StringVar(&deployInfra, "infra", "", "Target infrastructure (e.g., aws, gcp/us-central1, kubernetes)")
}

// requireSky creates a new skypilot.Runner, returning a user-friendly error
// with install instructions if the sky CLI is not found.
func requireSky() (*skypilot.Runner, error) {
	runner, err := skypilot.NewRunner()
	if err != nil {
		return nil, fmt.Errorf("Sky Pilot CLI is required for this command.\n\n"+
			"Install with:\n"+
			"  pip install 'skypilot[aws,gcp,azure,oci,ibm,lambda,runpod,coreweave,kubernetes]'\n\n"+
			"See: https://docs.skypilot.co/en/stable/getting-started/installation.html\n\n"+
			"Underlying error: %w", err)
	}
	return runner, nil
}

func deployRun(cmd *cobra.Command, args []string) error {
	scriptPath := args[0]

	// Parse the HPC script
	file, err := os.Open(scriptPath)
	if err != nil {
		return fmt.Errorf("cannot open script %q: %w", scriptPath, err)
	}
	defer file.Close()

	jobspec, err := registry.ParseWithDetection(file)
	if err != nil {
		return fmt.Errorf("parse error: %w", err)
	}

	// Convert to SkyTask
	task, warnings := skypilot.Convert(jobspec, scriptPath, skypilot.ConvertOptions{Infra: deployInfra})

	// Determine cluster name
	clusterName := deployCluster
	if clusterName == "" {
		clusterName = skypilot.SanitizeClusterName(jobspec.JobName)
		if clusterName == "" {
			// Derive from filename
			base := filepath.Base(scriptPath)
			ext := filepath.Ext(base)
			clusterName = skypilot.SanitizeClusterName(strings.TrimSuffix(base, ext))
		}
		if clusterName == "" {
			clusterName = "hpcparser-job"
		}
	}

	// Show resource summary to stderr
	fmt.Fprintln(os.Stderr, "=== Deploy Summary ===")
	fmt.Fprintf(os.Stderr, "Source:    %s (%s)\n", scriptPath, jobspec.DetectedScheduler)
	fmt.Fprintf(os.Stderr, "Cluster:   %s\n", clusterName)
	if deployInfra != "" {
		fmt.Fprintf(os.Stderr, "Infra:     %s\n", deployInfra)
	}
	fmt.Fprintln(os.Stderr)

	fmt.Fprintln(os.Stderr, "Resources:")
	if task.Resources.Cpus != "" {
		fmt.Fprintf(os.Stderr, "  CPUs:          %s\n", task.Resources.Cpus)
	}
	if task.Resources.Memory != "" {
		fmt.Fprintf(os.Stderr, "  Memory:        %s\n", task.Resources.Memory)
	}
	if task.Resources.Accelerators != "" {
		fmt.Fprintf(os.Stderr, "  Accelerators:  %s\n", task.Resources.Accelerators)
	}
	if task.NumNodes > 1 {
		fmt.Fprintf(os.Stderr, "  Nodes:         %d\n", task.NumNodes)
	}
	if task.Autostop != nil {
		fmt.Fprintf(os.Stderr, "  Autostop:      %d min (auto-down)\n", task.Autostop.IdleMinutes)
	}
	fmt.Fprintln(os.Stderr)

	// Show warnings
	if len(warnings) > 0 {
		fmt.Fprintln(os.Stderr, "Warnings:")
		for _, w := range warnings {
			fmt.Fprintf(os.Stderr, "  - [%s] %s\n", w.Field, w.Message)
		}
		fmt.Fprintln(os.Stderr)
	}

	// Dry run: show YAML and exit
	if deployDryRun {
		fmt.Fprintln(os.Stderr, "--- Dry run: YAML that would be launched ---")
		doc, err := skypilot.BuildYAMLDocument(task, scriptPath)
		if err != nil {
			return fmt.Errorf("YAML generation error: %w", err)
		}
		enc := yaml.NewEncoder(os.Stdout)
		enc.SetIndent(2)
		if err := enc.Encode(doc); err != nil {
			return fmt.Errorf("YAML encoding error: %w", err)
		}
		enc.Close()
		return nil
	}

	// Check sky CLI availability before prompting
	runner, err := requireSky()
	if err != nil {
		return err
	}

	// Prompt for confirmation
	fmt.Fprint(os.Stderr, "Launch this job? [y/N] ")
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Scan()
	response := strings.TrimSpace(strings.ToLower(scanner.Text()))
	if response != "y" && response != "yes" {
		fmt.Fprintln(os.Stderr, "Cancelled.")
		return nil
	}

	// Generate YAML document
	doc, err := skypilot.BuildYAMLDocument(task, scriptPath)
	if err != nil {
		return fmt.Errorf("YAML generation error: %w", err)
	}

	// Write to temp file
	tmpFile, err := os.CreateTemp("", "hpcparser-*.yaml")
	if err != nil {
		return fmt.Errorf("cannot create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name())

	enc := yaml.NewEncoder(tmpFile)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		tmpFile.Close()
		return fmt.Errorf("YAML encoding error: %w", err)
	}
	enc.Close()
	tmpFile.Close()

	// Launch with streaming output
	fmt.Fprintf(os.Stderr, "\nLaunching via sky launch %s -c %s ...\n\n", tmpFile.Name(), clusterName)
	return runner.Launch(tmpFile.Name(), clusterName, false, deployInfra, false)
}
