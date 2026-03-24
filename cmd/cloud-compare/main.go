package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/aws"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/azure"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/coreweave"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/crusoe"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/gcp"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/lambda"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/oracle"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: cloud-compare <gpu-type> <gpu-count> [duration-hours]")
		fmt.Println("Example: cloud-compare H100 8 24")
		fmt.Println("         cloud-compare A100 4 12")
		os.Exit(1)
	}

	gpuType := os.Args[1]
	var gpuCount int
	fmt.Sscanf(os.Args[2], "%d", &gpuCount)

	durationHours := 24.0
	if len(os.Args) >= 4 {
		fmt.Sscanf(os.Args[3], "%f", &durationHours)
	}

	fmt.Printf("\n=== Multi-Cloud GPU Pricing Comparison ===\n")
	fmt.Printf("GPU Type: %s x%d\n", gpuType, gpuCount)
	fmt.Printf("Duration: %.1f hours\n\n", durationHours)

	ctx := context.Background()

	// Initialize providers
	providers := initializeProviders(ctx)

	// Create aggregator
	agg := unified.NewAggregator(providers)

	// Build job request
	req := &unified.JobRequest{
		GPUType:       gpuType,
		GPUCount:      gpuCount,
		CPUCores:      32,
		MemoryGB:      256,
		DurationHours: durationHours,
		AllowSpot:     true,
	}

	// Get routing decision
	fmt.Println("Querying all cloud providers...")
	startTime := time.Now()

	decision, err := agg.FindBestCloud(ctx, req)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	queryTime := time.Since(startTime)

	// Display best option
	fmt.Printf("\n✓ Found best cloud in %v\n\n", queryTime)
	displayRoutingDecision(decision)

	// Get detailed comparison
	fmt.Println("\n=== Detailed Provider Comparison ===")
	compareResults, err := agg.CompareAllProviders(ctx, req)
	if err != nil {
		fmt.Printf("Warning: %v\n", err)
	} else {
		displayUnifiedComparison(compareResults)
	}

	// Display provider health
	fmt.Println("\n=== Provider Health Status ===")
	displayProviderHealth(agg)
}

func initializeProviders(ctx context.Context) []unified.CloudProvider {
	var providers []unified.CloudProvider

	// AWS Spot
	awsProvider, err := aws.NewSpotProvider(ctx, "us-east-1")
	if err != nil {
		fmt.Printf("Warning: Could not initialize AWS: %v\n", err)
	} else {
		providers = append(providers, awsProvider)
	}

	// GCP Preemptible
	gcpProject := os.Getenv("GCP_PROJECT")
	if gcpProject != "" {
		gcpProvider, err := gcp.NewSpotProvider(ctx, gcpProject, "us-central1")
		if err != nil {
			fmt.Printf("Warning: Could not initialize GCP: %v\n", err)
		} else {
			providers = append(providers, gcpProvider)
		}
	}

	// Azure Spot
	azureSubscription := os.Getenv("AZURE_SUBSCRIPTION_ID")
	azureResourceGroup := os.Getenv("AZURE_RESOURCE_GROUP")
	if azureSubscription != "" && azureResourceGroup != "" {
		azureProvider, err := azure.NewSpotProvider(ctx, azureSubscription, azureResourceGroup, "eastus")
		if err != nil {
			fmt.Printf("Warning: Could not initialize Azure: %v\n", err)
		} else {
			providers = append(providers, azureProvider)
		}
	}

	// Oracle Spot (skeleton)
	oracleCompartment := os.Getenv("ORACLE_COMPARTMENT_ID")
	if oracleCompartment != "" {
		oracleProvider, err := oracle.NewSpotProvider(ctx, oracleCompartment, "us-ashburn-1")
		if err != nil {
			fmt.Printf("Warning: Could not initialize Oracle: %v\n", err)
		} else {
			providers = append(providers, oracleProvider)
		}
	}

	// Lambda Labs
	lambdaKey := os.Getenv("LAMBDA_API_KEY")
	if lambdaKey != "" {
		lambdaProvider := lambda.NewUnifiedProvider(lambdaKey)
		providers = append(providers, lambdaProvider)
	}

	// CoreWeave
	coreweaveToken := os.Getenv("COREWEAVE_API_TOKEN")
	coreweaveNamespace := os.Getenv("COREWEAVE_NAMESPACE")
	if coreweaveToken != "" {
		if coreweaveNamespace == "" {
			coreweaveNamespace = "default"
		}
		coreweaveProvider, err := coreweave.NewProvider(ctx, coreweaveToken, coreweaveNamespace, "ORD1")
		if err != nil {
			fmt.Printf("Warning: Could not initialize CoreWeave: %v\n", err)
		} else {
			providers = append(providers, coreweaveProvider)
		}
	}

	// Crusoe Cloud
	crusoeKey := os.Getenv("CRUSOE_API_KEY")
	crusoeProject := os.Getenv("CRUSOE_PROJECT_ID")
	if crusoeKey != "" {
		if crusoeProject == "" {
			crusoeProject = "default"
		}
		crusoeProvider, err := crusoe.NewProvider(crusoeKey, crusoeProject)
		if err != nil {
			fmt.Printf("Warning: Could not initialize Crusoe: %v\n", err)
		} else {
			providers = append(providers, crusoeProvider)
		}
	}

	if len(providers) == 0 {
		fmt.Println("Warning: No cloud providers initialized. Set environment variables:")
		fmt.Println("  Hyperscalers:")
		fmt.Println("    - AWS: Automatic via AWS SDK")
		fmt.Println("    - GCP_PROJECT: Your GCP project ID")
		fmt.Println("    - AZURE_SUBSCRIPTION_ID, AZURE_RESOURCE_GROUP: Azure credentials")
		fmt.Println("    - ORACLE_COMPARTMENT_ID: Oracle Cloud compartment ID")
		fmt.Println("  Neo-Clouds:")
		fmt.Println("    - LAMBDA_API_KEY: Lambda Labs API key")
		fmt.Println("    - COREWEAVE_API_TOKEN, COREWEAVE_NAMESPACE: CoreWeave credentials")
		fmt.Println("    - CRUSOE_API_KEY, CRUSOE_PROJECT_ID: Crusoe Cloud credentials")
	}

	return providers
}

func displayRoutingDecision(d *unified.RoutingDecision) {
	fmt.Println("╔════════════════════════════════════════════════════════════╗")
	fmt.Printf("║  RECOMMENDED: %-44s ║\n", d.Provider)
	fmt.Println("╠════════════════════════════════════════════════════════════╣")
	fmt.Printf("║  Region:          %-40s ║\n", d.Region)
	fmt.Printf("║  Instance Type:   %-40s ║\n", d.InstanceType)
	fmt.Printf("║  Price/Hour:      $%-39.2f ║\n", d.PricePerHour)
	fmt.Printf("║  Total Cost:      $%-39.2f ║\n", d.EstimatedCost)
	fmt.Printf("║  Spot Instance:   %-40s ║\n", formatBool(d.SpotInstance))
	fmt.Printf("║  Interruption:    %-39.1f%% ║\n", d.InterruptionRate*100)
	fmt.Println("╠════════════════════════════════════════════════════════════╣")
	fmt.Printf("║  Overall Score:   %-40.2f ║\n", d.Score)
	fmt.Printf("║  - Price:         %-40.2f ║\n", d.PriceScore)
	fmt.Printf("║  - Availability:  %-40.2f ║\n", d.AvailabilityScore)
	fmt.Printf("║  - Reliability:   %-40.2f ║\n", d.ReliabilityScore)
	fmt.Printf("║  - Speed:         %-40.2f ║\n", d.SpeedScore)
	fmt.Println("╠════════════════════════════════════════════════════════════╣")
	fmt.Printf("║  Reasoning: %-47s ║\n", wordWrap(d.Reasoning, 47))
	fmt.Println("╚════════════════════════════════════════════════════════════╝")

	if len(d.Alternatives) > 0 {
		fmt.Println("\nAlternative Options:")
		for i, alt := range d.Alternatives {
			fmt.Printf("  %d. %s (%s) - $%.2f/hr [Score: %.2f]\n",
				i+1, alt.Provider, alt.InstanceType, alt.PricePerHour, alt.Score)
		}
	}
}

func displayUnifiedComparison(results []unified.ScoredResult) {
	fmt.Printf("%-20s %-20s %-15s %-12s %-8s %-8s\n",
		"PROVIDER", "INSTANCE TYPE", "PRICE/HR", "TOTAL", "SCORE", "STATUS")
	fmt.Println(strings.Repeat("-", 95))

	for _, r := range results {
		if r.Error != nil {
			fmt.Printf("%-20s %-20s %-15s %-12s %-8s %-8s\n",
				r.Provider, "-", "-", "-", "-", "ERROR")
			continue
		}

		status := "✓ Available"
		if !r.Pricing.Available {
			status = "⏳ Wait"
		}

		fmt.Printf("%-20s %-20s $%-14.2f $%-11.2f %-8.2f %-8s\n",
			r.Provider,
			truncate(r.Pricing.InstanceType, 20),
			r.Pricing.PricePerHour,
			r.Pricing.EstimatedCost,
			r.Score,
			status)
	}
}

func displayProviderHealth(agg *unified.Aggregator) {
	health := agg.GetProviderHealth()

	fmt.Printf("%-20s %-12s %-15s %-12s %-10s\n",
		"PROVIDER", "STATUS", "LAST SUCCESS", "FAILURES", "AVG LATENCY")
	fmt.Println(strings.Repeat("-", 75))

	for name, h := range health {
		status := "✓ Healthy"
		if h.CircuitOpen {
			status := "✗ Circuit Open"
			_ = status
		} else if !h.Healthy {
			status = "⚠ Degraded"
		}

		lastSuccess := "never"
		if !h.LastSuccess.IsZero() {
			lastSuccess = formatDuration(time.Since(h.LastSuccess))
		}

		avgLatency := "-"
		if h.AvgResponseTime > 0 {
			avgLatency = fmt.Sprintf("%dms", h.AvgResponseTime.Milliseconds())
		}

		fmt.Printf("%-20s %-12s %-15s %-12d %-10s\n",
			name, status, lastSuccess, h.FailureCount, avgLatency)
	}
}

func formatBool(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	} else if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh ago", int(d.Hours()))
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func wordWrap(s string, width int) string {
	if len(s) <= width {
		return s
	}
	return s[:width-3] + "..."
}
