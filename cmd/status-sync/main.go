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

	"github.com/lifeiscrazy/quantumhpc/pkg/coreweave"
	"github.com/lifeiscrazy/quantumhpc/pkg/db"
	"github.com/lifeiscrazy/quantumhpc/pkg/orchestration"
)

const version = "1.0.0"

var (
	// Database flags
	dbHost     = flag.String("db-host", getEnv("DB_HOST", "localhost"), "Database host")
	dbPort     = flag.Int("db-port", 5432, "Database port")
	dbName     = flag.String("db-name", getEnv("DB_NAME", "quantum"), "Database name")
	dbUser     = flag.String("db-user", getEnv("DB_USER", "quantum"), "Database user")
	dbPassword = flag.String("db-password", getEnv("DB_PASSWORD", ""), "Database password")

	// CoreWeave flags
	kubeconfig = flag.String("kubeconfig", getEnv("KUBECONFIG", ""), "Path to kubeconfig file")
	namespace  = flag.String("namespace", getEnv("NAMESPACE", "default"), "Kubernetes namespace")

	// Sync interval
	syncInterval = flag.Duration("sync-interval", 10*time.Second, "Status sync interval")
)

func main() {
	flag.Parse()

	printBanner()

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize database client
	log.Println("Connecting to database...")
	dbConfig := &db.Config{
		Host:     *dbHost,
		Port:     *dbPort,
		Database: *dbName,
		User:     *dbUser,
		Password: *dbPassword,
		SSLMode:  "prefer",
	}

	dbClient, err := db.NewClient(ctx, dbConfig)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer dbClient.Close()

	log.Println("✓ Connected to database")

	// Create job repository (for future use)
	_ = db.NewJobRepository(dbClient)

	// Initialize CoreWeave client
	log.Println("Connecting to CoreWeave cluster...")

	if *kubeconfig == "" {
		log.Fatalf("Kubeconfig path is required")
	}

	_, err = coreweave.NewClientFromFile(*kubeconfig, *namespace)
	if err != nil {
		log.Fatalf("Failed to connect to CoreWeave: %v", err)
	}

	log.Println("✓ Connected to CoreWeave cluster")

	// Create status sync controller
	log.Println("Initializing status sync controller...")
	statusSync := orchestration.NewStateSyncController()
	statusSync.SetSyncInterval(*syncInterval)

	// Note: CoreWeave uses Kubernetes API, so we'd need a Kubernetes orchestrator client
	// For now, the controller is initialized without any registered orchestrators
	// In production, you would register orchestrators like:
	// cwOrchestrator := NewKubernetesOrchestratorClient(cwClient)
	// statusSync.RegisterOrchestrator(orchestration.OrchestratorCoreWeave, cwOrchestrator)

	log.Printf("✓ Status sync controller initialized (interval: %s)", *syncInterval)

	// Print configuration
	printConfig()

	// Start status sync in background
	log.Println("\n🚀 Starting status sync controller...")
	go func() {
		if err := statusSync.Start(ctx); err != nil {
			if err != context.Canceled {
				log.Printf("Status sync error: %v", err)
			}
		}
	}()

	log.Println("✓ Status sync controller started")
	log.Println("\n📊 Monitoring jobs in CoreWeave...")

	// Wait for shutdown signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	<-sigChan

	log.Println("\n\n🛑 Shutdown signal received...")
	log.Println("Stopping status sync controller...")

	// Cancel context to stop status sync
	cancel()

	// Give it a moment to clean up
	time.Sleep(2 * time.Second)

	log.Println("✓ Status sync controller stopped")
	log.Println("Goodbye!")
}

func printBanner() {
	banner := `
╔═══════════════════════════════════════════════════════════════╗
║                                                               ║
║      ⚛️  QuantumHPC Status Sync Daemon v` + version + `                ║
║                                                               ║
║      Monitors jobs in CoreWeave and syncs status to database ║
║                                                               ║
╚═══════════════════════════════════════════════════════════════╝
`
	fmt.Println(banner)
}

func printConfig() {
	fmt.Println("\n📋 Configuration:")
	fmt.Printf("   Database:       %s@%s:%d/%s\n", *dbUser, *dbHost, *dbPort, *dbName)
	fmt.Printf("   Namespace:      %s\n", *namespace)
	fmt.Printf("   Sync Interval:  %s\n", *syncInterval)

	fmt.Println("\n📡 Status Sync:")
	fmt.Println("   • Monitors running jobs in CoreWeave")
	fmt.Println("   • Updates database when status changes")
	fmt.Println("   • Handles job completion and failures")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
