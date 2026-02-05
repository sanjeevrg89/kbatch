package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/quantum/quantum/pkg/sla"
	"go.uber.org/zap"
)

func main() {
	// Create logger
	logger, err := zap.NewProduction()
	if err != nil {
		log.Fatalf("Failed to create logger: %v", err)
	}
	defer logger.Sync()

	// Get default SLA definition
	slaDefinition := sla.DefaultSLADefinition()

	logger.Info("Starting SLA Monitor Example",
		zap.String("sla_name", slaDefinition.Name),
		zap.String("sla_version", slaDefinition.Version),
		zap.Int("slos", len(slaDefinition.Objectives)),
	)

	// Create monitor configuration
	cfg := &sla.MonitorConfig{
		SLA:           slaDefinition,
		RedisAddr:     "localhost:6379",
		RedisPassword: "",
		RedisDB:       0,
		CheckInterval: 30 * time.Second,
		Logger:        logger,
	}

	// Create monitor
	monitor, err := sla.NewMonitor(cfg)
	if err != nil {
		logger.Fatal("Failed to create monitor", zap.Error(err))
	}
	defer monitor.Close()

	// Create context for cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start monitoring
	if err := monitor.Start(ctx); err != nil {
		logger.Fatal("Failed to start monitoring", zap.Error(err))
	}
	defer monitor.Stop()

	// Setup signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Simulate some activity
	go simulateActivity(monitor)

	logger.Info("SLA Monitor running. Press Ctrl+C to stop.")

	// Wait for interrupt signal
	<-sigChan
	logger.Info("Shutting down SLA Monitor...")
}

// simulateActivity simulates system activity for demonstration
func simulateActivity(monitor *sla.Monitor) {
	ctx := context.Background()
	recorder := monitor.GetRecorder()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	jobCount := 0

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Simulate job submissions
			for i := 0; i < 10; i++ {
				jobCount++

				// Record job submission latency
				latency := time.Duration(5+jobCount%50) * time.Millisecond
				if err := recorder.RecordLatency(ctx, latency, "submit_job", map[string]string{
					"user": "test-user",
				}); err != nil {
					log.Printf("Failed to record latency: %v", err)
				}

				// Record job outcome (95% success rate)
				success := (jobCount % 20) != 0
				reason := ""
				if !success {
					reason = "simulated failure"
				}

				if err := recorder.RecordJobOutcome(ctx, fmt.Sprintf("job-%d", jobCount), success, reason, map[string]string{
					"partition": "gpu-queue",
					"qos":       "normal",
				}); err != nil {
					log.Printf("Failed to record job outcome: %v", err)
				}
			}

			// Record scheduler availability
			available := true
			if err := recorder.RecordAvailability(ctx, "scheduler", available, nil); err != nil {
				log.Printf("Failed to record availability: %v", err)
			}

			// Record throughput
			if err := recorder.RecordThroughput(ctx, "submit_job", 10, 5*time.Second, nil); err != nil {
				log.Printf("Failed to record throughput: %v", err)
			}

			// Print current status every minute
			if jobCount%120 == 0 {
				printStatus(monitor)
			}
		}
	}
}

// printStatus prints current SLA status
func printStatus(monitor *sla.Monitor) {
	summary := monitor.GetSLASummary()

	fmt.Println("\n=== SLA Status Summary ===")
	fmt.Printf("Overall Score: %.2f%%\n", summary.OverallScore)
	fmt.Printf("Total SLOs: %d\n", summary.TotalSLOs)
	fmt.Printf("Compliant: %d\n", summary.CompliantSLOs)
	fmt.Printf("Warning: %d\n", summary.WarningSLOs)
	fmt.Printf("Breaching: %d\n", summary.BreachingSLOs)
	fmt.Printf("Trend: %s\n", summary.Trend)

	if len(summary.TopBreaches) > 0 {
		fmt.Println("\nTop Breaches:")
		for _, breach := range summary.TopBreaches {
			fmt.Printf("  - %s\n", breach)
		}
	}

	// Print individual SLO status
	status := monitor.GetCurrentStatus()
	fmt.Println("\n=== SLO Details ===")
	for _, sloStatus := range status {
		fmt.Printf("\n%s:\n", sloStatus.SLOName)
		fmt.Printf("  Current: %.2f %s\n", sloStatus.CurrentValue, "ms") // Simplified
		fmt.Printf("  Target: %.2f\n", sloStatus.TargetValue)
		fmt.Printf("  Compliance: %.2f%%\n", sloStatus.CompliancePercent)
		fmt.Printf("  Status: %s\n", sloStatus.Status)
		if sloStatus.BreachLevel != "" {
			fmt.Printf("  Breach Level: %s\n", sloStatus.BreachLevel)
			fmt.Printf("  Breach Duration: %v\n", sloStatus.BreachDuration)
		}
	}

	fmt.Println("========================\n")
}
