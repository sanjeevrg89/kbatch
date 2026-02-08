package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/agent"
	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
)

const version = "1.0.0"

var (
	// Cluster identification
	clusterID   = flag.String("cluster-id", getEnv("CLUSTER_ID", ""), "Unique cluster identifier")
	clusterName = flag.String("cluster-name", getEnv("CLUSTER_NAME", "default"), "Human-readable cluster name")

	// Control plane
	controlPlaneURL   = flag.String("control-plane", getEnv("CONTROL_PLANE_URL", "http://localhost:8080"), "Control plane URL")
	controlPlaneToken = flag.String("token", getEnv("CONTROL_PLANE_TOKEN", ""), "Control plane authentication token")

	// Kubernetes
	namespace  = flag.String("namespace", getEnv("NAMESPACE", "default"), "Kubernetes namespace to watch")
	kubeconfig = flag.String("kubeconfig", getEnv("KUBECONFIG", ""), "Path to kubeconfig file")

	// Cloud provider
	cloudProvider = flag.String("cloud-provider", getEnv("CLOUD_PROVIDER", ""), "Cloud provider (aws, gcp, azure, coreweave)")
	region        = flag.String("region", getEnv("REGION", ""), "Cloud region")

	// Intervals
	heartbeatInterval = flag.Duration("heartbeat-interval", getEnvDuration("HEARTBEAT_INTERVAL", 30*time.Second), "Heartbeat interval")
	metricsInterval   = flag.Duration("metrics-interval", getEnvDuration("METRICS_INTERVAL", 60*time.Second), "Metrics collection interval")
	syncInterval      = flag.Duration("sync-interval", getEnvDuration("SYNC_INTERVAL", 10*time.Second), "Job sync interval")
)

func main() {
	flag.Parse()

	printBanner()

	// Validate required flags
	if *clusterID == "" {
		log.Fatal("cluster-id is required")
	}

	// Build agent config
	config := &agent.AgentConfig{
		ClusterID:         *clusterID,
		ClusterName:       *clusterName,
		ControlPlaneURL:   *controlPlaneURL,
		ControlPlaneToken: *controlPlaneToken,
		Namespace:         *namespace,
		CloudProvider:     *cloudProvider,
		Region:            *region,
		HeartbeatInterval: *heartbeatInterval,
		MetricsInterval:   *metricsInterval,
		SyncInterval:      *syncInterval,
	}

	// Initialize Kubernetes client
	log.Println("Connecting to Kubernetes cluster...")
	k8sClient, err := k8s.NewClient()
	if err != nil {
		log.Fatalf("Failed to connect to Kubernetes: %v", err)
	}
	log.Println("Successfully connected to Kubernetes cluster")

	// Initialize Kueue scheduler
	log.Println("Initializing Kueue scheduler...")
	sched := scheduler.NewKueueScheduler(
		k8sClient.GetRuntimeClient(),
		k8sClient.GetClientset(),
		*namespace,
	)
	log.Println("Scheduler initialized")

	// Create controller
	controller, err := agent.NewController(config, k8sClient, sched)
	if err != nil {
		log.Fatalf("Failed to create controller: %v", err)
	}

	// Print configuration
	printConfig(config)

	// Create context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		log.Printf("Received signal %v, shutting down...", sig)
		cancel()
	}()

	// Run controller
	log.Printf("Starting Quantum Cluster Agent v%s", version)
	if err := controller.Run(ctx); err != nil {
		log.Fatalf("Controller error: %v", err)
	}

	log.Println("Agent stopped gracefully")
}

func printBanner() {
	banner := `
╔═══════════════════════════════════════════════════════════════╗
║                                                               ║
║      ⚛️  Quantum Cluster Agent v` + version + `                       ║
║                                                               ║
║      Multi-Cluster GPU Orchestration                          ║
║                                                               ║
╚═══════════════════════════════════════════════════════════════╝
`
	fmt.Println(banner)
}

func printConfig(config *agent.AgentConfig) {
	fmt.Println("\n📋 Agent Configuration:")
	fmt.Printf("   Cluster ID:          %s\n", config.ClusterID)
	fmt.Printf("   Cluster Name:        %s\n", config.ClusterName)
	fmt.Printf("   Control Plane:       %s\n", config.ControlPlaneURL)
	fmt.Printf("   Cloud Provider:      %s\n", config.CloudProvider)
	fmt.Printf("   Region:              %s\n", config.Region)
	fmt.Printf("   Namespace:           %s\n", config.Namespace)
	fmt.Printf("   Heartbeat Interval:  %s\n", config.HeartbeatInterval)
	fmt.Printf("   Metrics Interval:    %s\n", config.MetricsInterval)
	fmt.Printf("   Sync Interval:       %s\n", config.SyncInterval)
	fmt.Println()
}

// Environment variable helpers
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if d, err := time.ParseDuration(value); err == nil {
			return d
		}
	}
	return defaultValue
}
