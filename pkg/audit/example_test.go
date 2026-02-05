package audit_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/quantumhpc/quantumhpc/pkg/audit"
	"go.uber.org/zap"
)

// Example demonstrates basic usage of the audit logging system
func Example() {
	// Create a zap logger
	zapLogger, err := zap.NewProduction()
	if err != nil {
		log.Fatal(err)
	}

	// Configure the audit logger
	config := &audit.Config{
		Outputs:       []audit.OutputType{audit.OutputTypeDatabase},
		BufferSize:    10000,
		BatchSize:     100,
		FlushInterval: 5 * time.Second,
		EnableHashChain: true,
		Immutable:     true,
		ClusterID:     "production-cluster",
		NodeID:        "node-1",
		DatabaseConfig: &audit.DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			Database: "audit_logs",
			User:     "audit_user",
			Password: "secret",
			SSLMode:  "require",
			MaxConnections: 50,
		},
	}

	// Create storage backend
	storage, err := audit.NewPostgreSQLStorage(config.DatabaseConfig, zapLogger)
	if err != nil {
		log.Fatal(err)
	}
	defer storage.Close()

	// Create audit logger
	logger, err := audit.NewAuditLogger(config, storage)
	if err != nil {
		log.Fatal(err)
	}
	defer logger.Close()

	// Log a job submission event
	jobEvent := &audit.AuditEvent{
		EventType:   audit.JobSubmit,
		Severity:    audit.SeverityInfo,
		Result:      audit.ResultSuccess,
		UserID:      "user-123",
		Username:    "john.doe",
		ResourceID:  "job-abc123",
		ResourceType: "job",
		Message:     "Submitted training job",
		IPAddress:   "192.168.1.100",
		UserAgent:   "quantum-cli/1.0",
		Metadata: map[string]string{
			"job_type":     "training",
			"gpu_count":    "4",
			"cpus":         "16",
			"memory_gb":    "64",
			"image":        "pytorch:latest",
			"command":      "python train.py",
		},
	}

	if err := logger.LogEvent(context.Background(), jobEvent); err != nil {
		log.Printf("Failed to log job event: %v", err)
	}

	fmt.Println("Job submission event logged successfully")
}

// ExampleHTTPMiddleware demonstrates using the HTTP middleware
func ExampleHTTPMiddleware() {
	zapLogger, _ := zap.NewProduction()

	config := &audit.Config{
		BufferSize:    1000,
		BatchSize:     50,
		FlushInterval: 5 * time.Second,
		DatabaseConfig: &audit.DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			Database: "audit_logs",
			User:     "audit_user",
			Password: "secret",
		},
	}

	storage, _ := audit.NewPostgreSQLStorage(config.DatabaseConfig, zapLogger)
	logger, _ := audit.NewAuditLogger(config, storage)
	defer logger.Close()

	// Create middleware
	middleware := audit.NewMiddleware(logger, zapLogger)

	// Your existing handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate setting user info from auth
		ctx := context.WithValue(r.Context(), "user_id", "user-456")
		ctx = context.WithValue(ctx, "username", "jane.smith")
		r = r.WithContext(ctx)

		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	// Wrap with audit middleware
	wrappedHandler := middleware.Handler(handler)

	// Use wrapped handler
	server := &http.Server{
		Addr:    ":8080",
		Handler: wrappedHandler,
	}

	fmt.Println("Server starting on :8080 with audit logging")
	_ = server
}

// ExampleAsyncLogging demonstrates async logging for high throughput
func ExampleAsyncLogging() {
	zapLogger, _ := zap.NewProduction()

	config := &audit.Config{
		BufferSize:    50000,
		BatchSize:     500,
		FlushInterval: 10 * time.Second,
		DatabaseConfig: &audit.DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			Database: "audit_logs",
			User:     "audit_user",
			Password: "secret",
		},
	}

	storage, _ := audit.NewPostgreSQLStorage(config.DatabaseConfig, zapLogger)
	logger, _ := audit.NewAuditLogger(config, storage)
	defer logger.Close()

	// Log many events asynchronously
	ctx := context.Background()
	for i := 0; i < 1000; i++ {
		event := &audit.AuditEvent{
			EventType:   audit.APICall,
			Severity:    audit.SeverityInfo,
			Result:      audit.ResultSuccess,
			UserID:      fmt.Sprintf("user-%d", i%100),
			Username:    fmt.Sprintf("user-%d", i%100),
			Message:     fmt.Sprintf("API call #%d", i),
			ResourceID:  fmt.Sprintf("/api/v1/resource/%d", i),
			ResourceType: "api_endpoint",
		}

		errChan := logger.LogEventAsync(ctx, event)
		select {
		case err := <-errChan:
			if err != nil {
				log.Printf("Failed to log event: %v", err)
			}
		case <-time.After(5 * time.Second):
			log.Println("Timeout logging event")
		}
	}

	fmt.Println("1000 events logged asynchronously")
}

// ExampleQuery demonstrates querying audit logs
func ExampleQuery() {
	zapLogger, _ := zap.NewProduction()

	config := &audit.Config{
		DatabaseConfig: &audit.DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			Database: "audit_logs",
			User:     "audit_user",
			Password: "secret",
		},
	}

	storage, _ := audit.NewPostgreSQLStorage(config.DatabaseConfig, zapLogger)
	logger, _ := audit.NewAuditLogger(config, storage)
	defer logger.Close()

	// Query for failed job submissions
	now := time.Now()
	yesterday := now.Add(-24 * time.Hour)

	filter := audit.AuditFilter{
		StartTime: &yesterday,
		EndTime:   &now,
		EventTypes: []audit.EventType{
			audit.JobSubmit,
			audit.JobFail,
		},
		Severities: []audit.EventSeverity{
			audit.SeverityError,
			audit.SeverityCritical,
		},
		Limit: 100,
	}

	options := audit.AuditQueryOptions{
		Filter:         filter,
		OrderBy:        "timestamp",
		OrderDirection: "DESC",
		IncludeDetails: true,
	}

	ctx := context.Background()
	events, err := logger.Query(ctx, options)
	if err != nil {
		log.Printf("Failed to query events: %v", err)
		return
	}

	fmt.Printf("Found %d events\n", len(events))
	for _, event := range events {
		fmt.Printf("- %s: %s\n", event.Timestamp.Format(time.RFC3339), event.Message)
	}
}

// ExampleStats demonstrates getting audit statistics
func ExampleStats() {
	zapLogger, _ := zap.NewProduction()

	config := &audit.Config{
		DatabaseConfig: &audit.DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			Database: "audit_logs",
			User:     "audit_user",
			Password: "secret",
		},
	}

	storage, _ := audit.NewPostgreSQLStorage(config.DatabaseConfig, zapLogger)
	logger, _ := audit.NewAuditLogger(config, storage)
	defer logger.Close()

	// Get statistics for the last 24 hours
	now := time.Now()
	yesterday := now.Add(-24 * time.Hour)

	filter := audit.AuditFilter{
		StartTime: &yesterday,
		EndTime:   &now,
	}

	ctx := context.Background()
	stats, err := logger.Stats(ctx, filter)
	if err != nil {
		log.Printf("Failed to get stats: %v", err)
		return
	}

	fmt.Printf("Audit Statistics (Last 24h)\n")
	fmt.Printf("Total Events: %d\n", stats.TotalEvents)
	fmt.Printf("Events by Type:\n")
	for eventType, count := range stats.EventsByType {
		fmt.Printf("  %s: %d\n", eventType, count)
	}
	fmt.Printf("Events by Severity:\n")
	for severity, count := range stats.EventsBySeverity {
		fmt.Printf("  %s: %d\n", severity, count)
	}
	fmt.Printf("Events by User:\n")
	for username, count := range stats.EventsByUser {
		fmt.Printf("  %s: %d\n", username, count)
	}
}

// ExampleSIEMIntegration demonstrates SIEM integration
func ExampleSIEMIntegration() {
	zapLogger, _ := zap.NewProduction()

	// Configure Elasticsearch integration
	siemConfig := &audit.SIEMConfig{
		Format:    audit.SIEMFormatElasticsearch,
		Endpoint:  "http://elasticsearch:9200/audit/_doc",
		Token:     "your-elasticsearch-token",
		Index:     "quantumhpc-audit",
		BatchSize: 100,
		Timeout:   30 * time.Second,
	}

	siem, err := audit.NewSIEMIntegration(siemConfig, zapLogger)
	if err != nil {
		log.Fatal(err)
	}
	defer siem.Close()

	// Send event to SIEM
	event := &audit.AuditEvent{
		EventType:   audit.SecurityAlert,
		Severity:    audit.SeverityCritical,
		Result:      audit.ResultFailure,
		UserID:      "user-123",
		Username:    "john.doe",
		Message:     "Multiple failed login attempts",
		IPAddress:   "203.0.113.42",
		ResourceID:  "/api/v1/auth/login",
		ResourceType: "api_endpoint",
	}

	ctx := context.Background()
	if err := siem.SendEvent(ctx, event); err != nil {
		log.Printf("Failed to send to SIEM: %v", err)
	}

	fmt.Println("Event sent to SIEM successfully")
}

// ExampleExport demonstrates exporting audit logs
func ExampleExport() {
	zapLogger, _ := zap.NewProduction()

	config := &audit.Config{
		DatabaseConfig: &audit.DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			Database: "audit_logs",
			User:     "audit_user",
			Password: "secret",
		},
	}

	storage, _ := audit.NewPostgreSQLStorage(config.DatabaseConfig, zapLogger)

	// Export last week's events to JSON
	now := time.Now()
	lastWeek := now.Add(-7 * 24 * time.Hour)

	filter := audit.AuditFilter{
		StartTime: &lastWeek,
		EndTime:   &now,
	}

	options := audit.ExportOptions{
		Format:        audit.ExportFormatJSON,
		Filter:        filter,
		IncludeHashes: true,
		Compress:      true,
	}

	ctx := context.Background()
	if err := storage.Export(ctx, options, "/tmp/audit-export.json"); err != nil {
		log.Printf("Failed to export: %v", err)
		return
	}

	fmt.Println("Audit logs exported successfully")
}

// ExampleRetentionPolicies demonstrates retention policy configuration
func ExampleRetentionPolicies() {
	policies := []*audit.RetentionPolicy{
		{
			Name:            "standard-retention",
			Description:     "Standard 90-day retention",
			RetentionPeriod: 90 * 24 * time.Hour,
			EventTypes: []audit.EventType{
				audit.JobSubmit,
				audit.JobStart,
				audit.JobComplete,
				audit.APICall,
			},
			ComplianceMode: false,
		},
		{
			Name:            "security-retention",
			Description:     "Extended 1-year retention for security events",
			RetentionPeriod: 365 * 24 * time.Hour,
			EventTypes: []audit.EventType{
				audit.SecurityAlert,
				audit.SecurityViolation,
				audit.AuthFailure,
			},
			ComplianceMode: true,
		},
		{
			Name:            "compliance-retention",
			Description:     "7-year retention for compliance (HIPAA, SOC2)",
			RetentionPeriod: 7 * 365 * 24 * time.Hour,
			EventTypes: []audit.EventType{
				audit.ComplianceAudit,
				audit.DataExport,
				audit.DataDelete,
			},
			ComplianceMode: true,
		},
	}

	for _, policy := range policies {
		fmt.Printf("Policy: %s\n", policy.Name)
		fmt.Printf("  Description: %s\n", policy.Description)
		fmt.Printf("  Retention: %v\n", policy.RetentionPeriod)
		fmt.Printf("  Compliance Mode: %v\n", policy.ComplianceMode)
		fmt.Println()
	}
}

// ExampleCustomEventTypes demonstrates creating custom audit events
func ExampleCustomEventTypes() {
	zapLogger, _ := zap.NewProduction()

	config := &audit.Config{
		DatabaseConfig: &audit.DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			Database: "audit_logs",
			User:     "audit_user",
			Password: "secret",
		},
	}

	storage, _ := audit.NewPostgreSQLStorage(config.DatabaseConfig, zapLogger)
	logger, _ := audit.NewAuditLogger(config, storage)
	defer logger.Close()

	// Custom events with detailed metadata
	events := []*audit.AuditEvent{
		{
			EventType:   audit.DataExport,
			Severity:    audit.SeverityWarning,
			Result:      audit.ResultSuccess,
			UserID:      "user-789",
			Username:    "researcher",
			Message:     "Exported training dataset",
			ResourceID:  "dataset-imagenet",
			ResourceType: "dataset",
			Metadata: map[string]string{
				"export_format":  "csv",
				"record_count":   "50000",
				"file_size_mb":   "250",
				"destination":    "s3://my-bucket/exports/",
				"purpose":        "research",
			},
		},
		{
			EventType:   audit.PermissionChange,
			Severity:    audit.SeverityWarning,
			Result:      audit.ResultSuccess,
			UserID:      "admin-1",
			Username:    "admin",
			SubjectID:   "user-456",
			SubjectType: "user",
			Message:     "Granted admin permissions to user",
			Metadata: map[string]string{
				"role":          "admin",
				"previous_role": "user",
				"reason":        "project lead",
			},
		},
		{
			EventType:   audit.SecurityViolation,
			Severity:    audit.SeverityCritical,
			Result:      audit.ResultFailure,
			UserID:      "user-999",
			Username:    "suspicious-user",
			Message:     "Attempted to access restricted resource",
			ResourceID:  "secret-credentials",
			ResourceType: "secret",
			IPAddress:   "203.0.113.99",
			Metadata: map[string]string{
				"violation_type": "unauthorized_access",
				"blocked":        "true",
			},
		},
	}

	ctx := context.Background()
	for _, event := range events {
		if err := logger.LogEvent(ctx, event); err != nil {
			log.Printf("Failed to log event: %v", err)
		}
	}

	fmt.Println("Custom events logged successfully")
}

// ExampleMetrics demonstrates accessing audit metrics
func ExampleMetrics() {
	zapLogger, _ := zap.NewProduction()

	config := &audit.Config{
		DatabaseConfig: &audit.DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			Database: "audit_logs",
			User:     "audit_user",
			Password: "secret",
		},
	}

	storage, _ := audit.NewPostgreSQLStorage(config.DatabaseConfig, zapLogger)
	logger, _ := audit.NewAuditLogger(config, storage)
	defer logger.Close()

	// Log some events
	ctx := context.Background()
	for i := 0; i < 100; i++ {
		event := &audit.AuditEvent{
			EventType:   audit.APICall,
			Severity:    audit.SeverityInfo,
			Result:      audit.ResultSuccess,
			UserID:      "user-123",
			Username:    "testuser",
			Message:     "Test event",
		}
		_ = logger.LogEvent(ctx, event)
	}

	// Get metrics
	metrics := logger.GetMetrics()

	fmt.Printf("Audit Logger Metrics:\n")
	fmt.Printf("  Events Logged: %d\n", metrics.eventsLogged)
	fmt.Printf("  Events Failed: %d\n", metrics.eventsFailed)
	fmt.Printf("  Total Latency: %v\n", metrics.totalLatency)
	fmt.Printf("  Throughput: %.2f events/sec\n", metrics.throughputPerSec)
}

// ExampleCompleteWorkflow demonstrates a complete workflow
func ExampleCompleteWorkflow() {
	// Setup
	zapLogger, _ := zap.NewProduction()
	ctx := context.Background()

	config := &audit.Config{
		BufferSize:    10000,
		BatchSize:     100,
		FlushInterval: 5 * time.Second,
		EnableHashChain: true,
		Immutable:     true,
		DatabaseConfig: &audit.DatabaseConfig{
			Host:     "localhost",
			Port:     5432,
			Database: "audit_logs",
			User:     "audit_user",
			Password: "secret",
		},
	}

	storage, _ := audit.NewPostgreSQLStorage(config.DatabaseConfig, zapLogger)
	logger, _ := audit.NewAuditLogger(config, storage)
	defer logger.Close()

	// 1. Log user login
	loginEvent := &audit.AuditEvent{
		EventType:   audit.UserLogin,
		Severity:    audit.SeverityInfo,
		Result:      audit.ResultSuccess,
		UserID:      "user-123",
		Username:    "john.doe",
		IPAddress:   "192.168.1.100",
		Message:     "User logged in successfully",
	}
	logger.LogEvent(ctx, loginEvent)

	// 2. Log job submission
	jobEvent := &audit.AuditEvent{
		EventType:   audit.JobSubmit,
		Severity:    audit.SeverityInfo,
		Result:      audit.ResultSuccess,
		UserID:      "user-123",
		Username:    "john.doe",
		ResourceID:  "job-abc123",
		ResourceType: "job",
		Message:     "Submitted ML training job",
		Duration:    150 * time.Millisecond,
	}
	logger.LogEventAsync(ctx, jobEvent)

	// 3. Query recent events
	filter := audit.AuditFilter{
		UserIDs:   []string{"user-123"},
		StartTime: ptrTime(time.Now().Add(-1 * time.Hour)),
	}

	options := audit.AuditQueryOptions{
		Filter: filter,
		Limit:  10,
	}

	events, _ := logger.Query(ctx, options)
	fmt.Printf("Found %d recent events\n", len(events))

	// 4. Get statistics
	stats, _ := logger.Stats(ctx, filter)
	fmt.Printf("Total events: %d\n", stats.TotalEvents)

	// 5. Check metrics
	metrics := logger.GetMetrics()
	fmt.Printf("Events logged: %d\n", metrics.eventsLogged)
}

// Helper function
func ptrTime(t time.Time) *time.Time {
	return &t
}
