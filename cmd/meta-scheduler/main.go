package main

import (
	"fmt"
	"os"

	quantumhpcio "github.com/lifeiscrazy/quantumhpc/pkg/meta"
)

var (
	version = "dev"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "config":
		showConfig()
	case "version":
		fmt.Printf("meta-scheduler version %s\n", version)
	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("meta-scheduler - QuantumHPC Meta-Scheduler for Kubernetes")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  meta-scheduler config                 Show scheduler configuration")
	fmt.Println("  meta-scheduler version                 Show version information")
}

func showConfig() {
	config := quantumhpcio.DefaultConfig()

	fmt.Printf("Meta-Scheduler Configuration:\n")
	fmt.Printf("  Default Scheduler: %s\n", config.DefaultScheduler)
	fmt.Printf("  Failover Enabled: %v\n", config.FailoverEnabled)
	fmt.Printf("  Health Check Interval: %s\n", config.HealthCheckInterval)

	fmt.Printf("\nSchedulers:\n")
	for _, s := range config.Schedulers {
		fmt.Printf("  - %s:\n", s.Name)
		fmt.Printf("      Enabled: %v\n", s.Enabled)
		fmt.Printf("      Weight: %d\n", s.Weight)
		fmt.Printf("      Supported Types: %v\n", s.SupportedWorkloadTypes)
	}
}
