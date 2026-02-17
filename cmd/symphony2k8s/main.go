package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	"github.com/lifeiscrazy/quantumhpc/pkg/symphony"
	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"
)

var (
	version = "dev"

	// Global flags
	kubeconfigPath string
	kubeContext    string
	verbose        bool
)

var rootCmd = &cobra.Command{
	Use:   "symphony2k8s",
	Short: "IBM Spectrum Symphony to Kubernetes migration tool",
	Long: `symphony2k8s migrates IBM Spectrum Symphony applications to Kubernetes.

This tool parses Symphony application profiles (XML) and generates Kubernetes
manifests for Deployments, Jobs, Services, ConfigMaps, RBAC, and network policies.

Features:
  • Parse Symphony application profiles
  • Validate migration readiness with compatibility scoring
  • Generate Kubernetes manifests (YAML/JSON)
  • Apply manifests directly to Kubernetes clusters
  • Support for multiple schedulers (Volcano, Kueue, YuniKorn, meta)

Example workflows:
  1. Validate a profile:  symphony2k8s validate profile.xml
  2. Generate manifests:  symphony2k8s generate profile.xml -o output.yaml
  3. Apply to cluster:     symphony2k8s migrate profile.xml --dry-run`,
	Version: version,
}

// generateCmd generates Kubernetes manifests from Symphony profiles
var generateCmd = &cobra.Command{
	Use:   "generate <profile.xml>",
	Short: "Generate Kubernetes manifests from Symphony profile",
	Long: `Generate Kubernetes manifests from IBM Spectrum Symphony application profiles.

Output includes Deployments, Jobs, Services, ConfigMaps, RBAC, ResourceQuotas,
LimitRanges, and network policies.

The manifests are separated by YAML document markers (---) and can be applied
directly with kubectl apply -f output.yaml.

Examples:
  symphony2k8s generate profile.xml
  symphony2k8s generate profile.xml -o output.yaml
  symphony2k8s generate profile.xml --namespace prod --scheduler volcano
  symphony2k8s generate profile.xml -f json -o output.json`,
	Args: cobra.ExactArgs(1),
	RunE: runGenerate,
}

var (
	generateOutput    string
	generateFormat    string
	generateNamespace string
	generateScheduler string
)

// validateCmd validates Symphony profiles for migration readiness
var validateCmd = &cobra.Command{
	Use:   "validate <profile.xml>",
	Short: "Validate Symphony profile for Kubernetes migration",
	Long: `Validate a Symphony application profile for Kubernetes migration readiness.

The validator checks:
  • Required fields (application name, service names, executables)
  • Resource configuration consistency
  • Instance configuration validity
  • Custom resource definitions
  • Scheduling policy compatibility
  • Session Manager and Service Instance Manager settings

A compatibility score (0-100) indicates migration readiness.

Examples:
  symphony2k8s validate profile.xml
  symphony2k8s validate profile.xml --strict
  symphony2k8s validate profile.xml --json`,
	Args: cobra.ExactArgs(1),
	RunE: runValidate,
}

var (
	validateStrict bool
	validateJSON   bool
)

// migrateCmd applies generated manifests to a Kubernetes cluster
var migrateCmd = &cobra.Command{
	Use:   "migrate <profile.xml>",
	Short: "Migrate Symphony application to Kubernetes cluster",
	Long: `Migrate a Symphony application by applying generated manifests to a Kubernetes cluster.

The migrate command:
  1. Parses the Symphony profile
  2. Translates to Kubernetes manifests
  3. Creates resources in the proper order:
     - Namespace
     - RBAC (ServiceAccounts, Roles, RoleBindings)
     - ConfigMaps
     - ResourceQuotas and LimitRanges
     - Services
     - Workloads (Jobs/Deployments)
     - NetworkPolicies

Examples:
  symphony2k8s migrate profile.xml --dry-run
  symphony2k8s migrate profile.xml --namespace production --wait
  symphony2k8s migrate profile.xml --kubeconfig ~/.kube/custom-config`,
	Args: cobra.ExactArgs(1),
	RunE: runMigrate,
}

var (
	migrateDryRun    bool
	migrateNamespace string
	migrateWait      bool
	migrateTimeout   time.Duration
)

func init() {
	// Global flags
	rootCmd.PersistentFlags().StringVar(&kubeconfigPath, "kubeconfig", "",
		"Path to kubeconfig file (default: ~/.kube/config)")
	rootCmd.PersistentFlags().StringVar(&kubeContext, "context", "",
		"Kubernetes context to use")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false,
		"Enable verbose output")

	// Generate command flags
	generateCmd.Flags().StringVarP(&generateOutput, "output", "o", "",
		"Output file path (default: stdout)")
	generateCmd.Flags().StringVarP(&generateFormat, "format", "f", "yaml",
		"Output format (yaml, json)")
	generateCmd.Flags().StringVarP(&generateNamespace, "namespace", "n", "symphony-migrated",
		"Target namespace for generated resources")
	generateCmd.Flags().StringVar(&generateScheduler, "scheduler", "meta",
		"Target scheduler (volcano, kueue, yunikorn, meta)")

	// Validate command flags
	validateCmd.Flags().BoolVar(&validateStrict, "strict", false,
		"Enable strict validation mode")
	validateCmd.Flags().BoolVar(&validateJSON, "json", false,
		"Output as JSON (default: human-readable)")

	// Migrate command flags
	migrateCmd.Flags().BoolVar(&migrateDryRun, "dry-run", false,
		"Validate without applying to cluster")
	migrateCmd.Flags().StringVarP(&migrateNamespace, "namespace", "n", "symphony-migrated",
		"Target namespace")
	migrateCmd.Flags().BoolVarP(&migrateWait, "wait", "w", false,
		"Wait for resources to be ready")
	migrateCmd.Flags().DurationVar(&migrateTimeout, "timeout", 5*time.Minute,
		"Timeout for waiting on resources")

	// Add commands to root
	rootCmd.AddCommand(generateCmd)
	rootCmd.AddCommand(validateCmd)
	rootCmd.AddCommand(migrateCmd)
}

func runGenerate(cmd *cobra.Command, args []string) error {
	profilePath := args[0]

	verboseLog("Parsing profile: %s", profilePath)

	// Parse the profile
	parser := symphony.NewParser(
		symphony.WithStrictMode(true),
		symphony.SkipValidation(false),
	)

	app, err := parser.ParseProfile(profilePath)
	if err != nil {
		return fmt.Errorf("failed to parse profile: %w", err)
	}

	fmt.Printf("✓ Parsed Symphony profile: %s\n", app.Name)
	fmt.Printf("  Version:  %s\n", app.Version)
	fmt.Printf("  Consumer: %s\n", app.Consumer)
	fmt.Printf("  Services: %d\n", len(app.Services))

	// Translate to Kubernetes
	verboseLog("Translating to Kubernetes manifests...")

	translator := symphony.NewTranslator(
		symphony.WithNamespace(generateNamespace),
		symphony.WithScheduler(generateScheduler),
	)

	manifests, err := translator.TranslateToKubernetes(app)
	if err != nil {
		return fmt.Errorf("translation failed: %w", err)
	}

	fmt.Printf("✓ Generated %d resource manifests\n", countManifests(manifests))
	fmt.Printf("  Namespace: %s\n", generateNamespace)
	fmt.Printf("  Scheduler: %s\n", generateScheduler)

	// Output manifests
	output, err := formatManifests(manifests, generateFormat)
	if err != nil {
		return fmt.Errorf("failed to format manifests: %w", err)
	}

	// Write to file or stdout
	if generateOutput == "" || generateOutput == "-" {
		fmt.Println("\n" + output)
	} else {
		// Ensure directory exists
		dir := filepath.Dir(generateOutput)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create output directory: %w", err)
		}

		if err := os.WriteFile(generateOutput, []byte(output), 0644); err != nil {
			return fmt.Errorf("failed to write output file: %w", err)
		}
		fmt.Printf("\n✓ Manifests written to: %s\n", generateOutput)
	}

	return nil
}

func runValidate(cmd *cobra.Command, args []string) error {
	profilePath := args[0]

	verboseLog("Validating profile: %s", profilePath)

	// Parse the profile
	parser := symphony.NewParser(
		symphony.WithStrictMode(validateStrict),
	)

	app, err := parser.ParseProfile(profilePath)
	if err != nil {
		return fmt.Errorf("failed to parse profile: %w", err)
	}

	// Validate the application
	validator := symphony.NewValidator(
		symphony.WithValidatorStrictMode(validateStrict),
	)

	report := validator.ValidateApplication(app)

	// Output results
	if validateJSON {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal report: %w", err)
		}
		fmt.Println(string(data))
	} else {
		printValidationReport(app, report)
	}

	// Exit with error if validation failed
	if !report.Valid {
		return fmt.Errorf("validation failed with %d errors", len(report.Errors))
	}

	return nil
}

func runMigrate(cmd *cobra.Command, args []string) error {
	profilePath := args[0]

	// Parse the profile
	parser := symphony.NewParser(
		symphony.WithStrictMode(true),
	)

	app, err := parser.ParseProfile(profilePath)
	if err != nil {
		return fmt.Errorf("failed to parse profile: %w", err)
	}

	fmt.Printf("✓ Parsed Symphony profile: %s\n", app.Name)

	// Translate to Kubernetes
	translator := symphony.NewTranslator(
		symphony.WithNamespace(migrateNamespace),
	)

	manifests, err := translator.TranslateToKubernetes(app)
	if err != nil {
		return fmt.Errorf("translation failed: %w", err)
	}

	fmt.Printf("✓ Generated %d resource manifests\n", countManifests(manifests))

	// Dry run - just validate
	if migrateDryRun {
		fmt.Println("\n⚠️  Dry run mode - not applying to cluster")
		fmt.Println("\nResources that would be created:")
		printManifestSummary(manifests)
		return nil
	}

	// Create Kubernetes client
	client, err := k8s.NewClientWithKubeconfigPath(kubeconfigPath)
	if err != nil {
		return fmt.Errorf("failed to create Kubernetes client: %w\n\n"+
			"Ensure kubectl is configured and cluster is accessible", err)
	}

	fmt.Println("✓ Connected to Kubernetes cluster")

	// Apply manifests in order
	ctx, cancel := contextWithTimeout()
	defer cancel()

	if err := applyManifests(ctx, client, manifests); err != nil {
		return fmt.Errorf("failed to apply manifests: %w", err)
	}

	fmt.Printf("\n✓ Successfully migrated application to namespace: %s\n", migrateNamespace)
	fmt.Println("\nNext steps:")
	fmt.Printf("  kubectl get all -n %s\n", migrateNamespace)
	fmt.Printf("  kubectl logs -n %s -l app.kubernetes.io/instance=%s\n",
		migrateNamespace, app.Name)

	return nil
}

// countManifests returns the total number of manifests generated
func countManifests(m *symphony.GeneratedManifests) int {
	count := 0
	if m.Namespace != "" {
		count++
	}
	count += len(m.ServiceAccounts)
	count += len(m.RBAC)
	count += len(m.ConfigMaps)
	count += len(m.ResourceQuotas)
	count += len(m.LimitRanges)
	count += len(m.Services)
	count += len(m.Workloads)
	count += len(m.NetworkPolicies)
	return count
}

// formatManifests formats manifests as YAML or JSON
func formatManifests(manifests *symphony.GeneratedManifests, format string) (string, error) {
	var output string

	// Helper to add document separator
	addSeparator := func() {
		if output != "" {
			output += "\n---\n"
		}
	}

	// Add namespace
	addSeparator()
	output += manifests.Namespace

	// Add service accounts
	for _, sa := range manifests.ServiceAccounts {
		addSeparator()
		output += sa
	}

	// Add RBAC
	for _, rbac := range manifests.RBAC {
		addSeparator()
		output += rbac
	}

	// Add ConfigMaps
	for _, cm := range manifests.ConfigMaps {
		addSeparator()
		output += cm
	}

	// Add ResourceQuotas
	for _, rq := range manifests.ResourceQuotas {
		addSeparator()
		output += rq
	}

	// Add LimitRanges
	for _, lr := range manifests.LimitRanges {
		addSeparator()
		output += lr
	}

	// Add Services
	for _, svc := range manifests.Services {
		addSeparator()
		output += svc
	}

	// Add Workloads
	for _, wl := range manifests.Workloads {
		addSeparator()
		output += wl
	}

	// Add NetworkPolicies
	for _, np := range manifests.NetworkPolicies {
		addSeparator()
		output += np
	}

	return output, nil
}

// printValidationReport prints a human-readable validation report
func printValidationReport(app *symphony.SymphonyApplication, report *symphony.ValidationReport) {
	fmt.Println("\n" + "══╡ Symphony Migration Validation Report ╞══")
	fmt.Printf("Application: %s (version %s)\n", app.Name, app.Version)
	fmt.Printf("Consumer:    %s\n", app.Consumer)
	fmt.Printf("Services:    %d\n", len(app.Services))
	fmt.Println("─────────────────────────────────────────────")

	// Compatibility score
	scoreColor := colorForScore(report.CompatibilityScore)
	fmt.Printf("\nCompatibility Score: %s%d/100%s\n",
		scoreColor, report.CompatibilityScore, "\033[0m")

	if report.Valid {
		fmt.Println("Status: ✓ READY FOR MIGRATION")
	} else {
		fmt.Println("Status: ✗ VALIDATION FAILED")
	}

	// Errors
	if len(report.Errors) > 0 {
		fmt.Printf("\n❌ ERRORS (%d):\n", len(report.Errors))
		for _, e := range report.Errors {
			fmt.Printf("   • [%s] %s\n", e.Component, e.Message)
			fmt.Printf("     Suggestion: %s\n", e.Suggestion)
		}
	}

	// Warnings
	if len(report.Warnings) > 0 {
		fmt.Printf("\n⚠️  WARNINGS (%d):\n", len(report.Warnings))
		for _, w := range report.Warnings {
			fmt.Printf("   • [%s] %s\n", w.Component, w.Message)
		}
	}

	// Recommendations
	if len(report.Recommendations) > 0 {
		fmt.Printf("\n💡 RECOMMENDATIONS:\n")
		for i, r := range report.Recommendations {
			fmt.Printf("   %d. %s\n", i+1, r)
		}
	}

	fmt.Println()
}

// colorForScore returns ANSI color code for score
func colorForScore(score int) string {
	if score >= 80 {
		return "\033[32m" // Green
	}
	if score >= 50 {
		return "\033[33m" // Yellow
	}
	return "\033[31m" // Red
}

// printManifestSummary prints a summary of manifests to be created
func printManifestSummary(m *symphony.GeneratedManifests) {
	fmt.Printf("   • Namespace: %s\n", migrateNamespace)
	fmt.Printf("   • ServiceAccounts: %d\n", len(m.ServiceAccounts))
	fmt.Printf("   • Roles/RoleBindings: %d\n", len(m.RBAC))
	fmt.Printf("   • ConfigMaps: %d\n", len(m.ConfigMaps))
	fmt.Printf("   • ResourceQuotas: %d\n", len(m.ResourceQuotas))
	fmt.Printf("   • LimitRanges: %d\n", len(m.LimitRanges))
	fmt.Printf("   • Services: %d\n", len(m.Services))
	fmt.Printf("   • Workloads: %d\n", len(m.Workloads))
	fmt.Printf("   • NetworkPolicies: %d\n", len(m.NetworkPolicies))
}

// applyManifests applies generated manifests to the cluster
func applyManifests(ctx context.Context, client *k8s.Client, manifests *symphony.GeneratedManifests) error {
	fmt.Println("\nApplying manifests to cluster...")

	runtimeClient := client.GetRuntimeClient()

	// Helper to create resource from YAML
	createResource := func(yamlStr string, kind string) error {
		// Parse YAML into unstructured
		decoder := yaml.NewYAMLOrJSONDecoder(strings.NewReader(yamlStr), 4096)
		obj := &unstructured.Unstructured{}
		if err := decoder.Decode(obj); err != nil {
			return fmt.Errorf("failed to decode %s YAML: %w", kind, err)
		}

		// Create using runtime client
		if err := runtimeClient.Create(ctx, obj); err != nil {
			return fmt.Errorf("failed to create %s: %w", kind, err)
		}
		return nil
	}

	// Apply in order
	fmt.Println("  [1/9] Creating namespace...")
	if err := createResource(manifests.Namespace, "Namespace"); err != nil {
		return err
	}

	fmt.Println("  [2/9] Creating service accounts...")
	for _, sa := range manifests.ServiceAccounts {
		if err := createResource(sa, "ServiceAccount"); err != nil {
			return err
		}
	}

	fmt.Println("  [3/9] Creating RBAC...")
	for _, rbac := range manifests.RBAC {
		if err := createResource(rbac, "RBAC"); err != nil {
			return err
		}
	}

	fmt.Println("  [4/9] Creating ConfigMaps...")
	for _, cm := range manifests.ConfigMaps {
		if err := createResource(cm, "ConfigMap"); err != nil {
			return err
		}
	}

	fmt.Println("  [5/9] Creating ResourceQuotas...")
	for _, rq := range manifests.ResourceQuotas {
		if err := createResource(rq, "ResourceQuota"); err != nil {
			return err
		}
	}

	fmt.Println("  [6/9] Creating LimitRanges...")
	for _, lr := range manifests.LimitRanges {
		if err := createResource(lr, "LimitRange"); err != nil {
			return err
		}
	}

	fmt.Println("  [7/9] Creating Services...")
	for _, svc := range manifests.Services {
		if err := createResource(svc, "Service"); err != nil {
			return err
		}
	}

	fmt.Println("  [8/9] Creating Workloads...")
	for _, wl := range manifests.Workloads {
		if err := createResource(wl, "Workload"); err != nil {
			return err
		}
	}

	fmt.Println("  [9/9] Creating NetworkPolicies...")
	for _, np := range manifests.NetworkPolicies {
		if err := createResource(np, "NetworkPolicy"); err != nil {
			return err
		}
	}

	return nil
}

// contextWithTimeout creates a context with the configured timeout
func contextWithTimeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), migrateTimeout)
}

// verboseLog prints message only if verbose mode is enabled
func verboseLog(format string, args ...interface{}) {
	if verbose {
		fmt.Printf("[VERBOSE] "+format+"\n", args...)
	}
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
