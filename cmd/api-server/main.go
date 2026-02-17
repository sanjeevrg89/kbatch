package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/api"
	"github.com/lifeiscrazy/quantumhpc/pkg/bootstrap"
	"github.com/lifeiscrazy/quantumhpc/pkg/db"
	"github.com/lifeiscrazy/quantumhpc/pkg/jobs"
	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"golang.org/x/time/rate"
)

const (
	version = "1.0.0"
)

var (
	// Server flags
	host           = flag.String("host", getEnv("API_HOST", "0.0.0.0"), "Server host")
	port           = flag.Int("port", getEnvInt("API_PORT", 8080), "Server port")
	enableTLS      = flag.Bool("tls", getEnvBool("API_TLS_ENABLED", false), "Enable TLS")
	certFile       = flag.String("cert", getEnv("API_TLS_CERT", ""), "TLS certificate file")
	keyFile        = flag.String("key", getEnv("API_TLS_KEY", ""), "TLS key file")

	// Authentication flags
	requireAuth    = flag.Bool("auth", getEnvBool("API_REQUIRE_AUTH", false), "Require authentication")
	jwtSecret      = flag.String("jwt-secret", getEnv("API_JWT_SECRET", "change-me-in-production"), "JWT secret")
	jwtIssuer      = flag.String("jwt-issuer", getEnv("API_JWT_ISSUER", "quantumhpc"), "JWT issuer")
	jwtAudience    = flag.String("jwt-audience", getEnv("API_JWT_AUDIENCE", "quantumhpc-api"), "JWT audience")
	jwtExpiration  = flag.Duration("jwt-expiration", getEnvDuration("API_JWT_EXPIRATION", 24*time.Hour), "JWT expiration")

	// API keys (comma-separated key:username pairs)
	apiKeys        = flag.String("api-keys", getEnv("API_KEYS", ""), "API keys (key:username,key:username)")

	// Rate limiting flags
	userRateLimit  = flag.Float64("user-rate-limit", getEnvFloat("API_USER_RATE_LIMIT", 50.0), "User rate limit (req/sec)")
	userBurst      = flag.Int("user-burst", getEnvInt("API_USER_BURST", 100), "User rate burst")
	globalRateLimit = flag.Float64("global-rate-limit", getEnvFloat("API_GLOBAL_RATE_LIMIT", 1000.0), "Global rate limit (req/sec)")
	globalBurst    = flag.Int("global-burst", getEnvInt("API_GLOBAL_BURST", 2000), "Global rate burst")

	// Timeouts
	readTimeout    = flag.Duration("read-timeout", getEnvDuration("API_READ_TIMEOUT", 30*time.Second), "Read timeout")
	writeTimeout   = flag.Duration("write-timeout", getEnvDuration("API_WRITE_TIMEOUT", 30*time.Second), "Write timeout")
	idleTimeout    = flag.Duration("idle-timeout", getEnvDuration("API_IDLE_TIMEOUT", 120*time.Second), "Idle timeout")
	shutdownTimeout = flag.Duration("shutdown-timeout", getEnvDuration("API_SHUTDOWN_TIMEOUT", 30*time.Second), "Shutdown timeout")

	// Feature flags
	enableCORS     = flag.Bool("cors", getEnvBool("API_CORS_ENABLED", true), "Enable CORS")
	enableMetrics  = flag.Bool("metrics", getEnvBool("API_METRICS_ENABLED", true), "Enable Prometheus metrics")
	enableLogging  = flag.Bool("logging", getEnvBool("API_LOGGING_ENABLED", true), "Enable request logging")

	// CORS flags
	corsOrigins    = flag.String("cors-origins", getEnv("API_CORS_ORIGINS", "*"), "CORS allowed origins (comma-separated)")

	// Kubernetes
	kubeconfig          = flag.String("kubeconfig", getEnv("KUBECONFIG", ""), "Path to kubeconfig file")
	requireK8s          = flag.Bool("require-k8s", getEnvBool("API_REQUIRE_K8S", false), "Require Kubernetes connection (fail if unavailable)")
	requireScheduler    = flag.Bool("require-scheduler", getEnvBool("API_REQUIRE_SCHEDULER", false), "Require scheduler (fail if unavailable)")

	// Database flags
	dbHost         = flag.String("db-host", getEnv("DB_HOST", "localhost"), "PostgreSQL host")
	dbPort         = flag.Int("db-port", getEnvInt("DB_PORT", 5432), "PostgreSQL port")
	dbName         = flag.String("db-name", getEnv("DB_NAME", "quantum"), "PostgreSQL database name")
	dbUser         = flag.String("db-user", getEnv("DB_USER", "quantum"), "PostgreSQL user")
	dbPassword     = flag.String("db-password", getEnv("DB_PASSWORD", ""), "PostgreSQL password")
	dbSSLMode      = flag.String("db-sslmode", getEnv("DB_SSLMODE", "prefer"), "PostgreSQL SSL mode")
	enableDB       = flag.Bool("db-enabled", getEnvBool("DB_ENABLED", true), "Enable PostgreSQL persistence")
)

func main() {
	flag.Parse()

	// Print banner
	printBanner()

	// Validate flags
	if err := validateFlags(); err != nil {
		log.Fatalf("Invalid configuration: %v", err)
	}

	// Initialize production runtime (logging, tracing, RBAC, circuit breakers, etc.)
	ctx := context.Background()
	productionConfig := bootstrap.DefaultProductionConfig()
	productionConfig.ServiceName = "quantum-api"
	productionConfig.ServiceVersion = version

	productionRuntime, err := bootstrap.InitializeProduction(ctx, productionConfig)
	if err != nil {
		log.Fatalf("Failed to initialize production runtime: %v", err)
	}

	// Setup graceful shutdown for production runtime
	shutdownCh := make(chan os.Signal, 1)
	signal.Notify(shutdownCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-shutdownCh
		log.Println("Received shutdown signal")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		productionRuntime.Shutdown(shutdownCtx)
	}()

	// Initialize Kubernetes client
	log.Println("Connecting to Kubernetes cluster...")
	if *kubeconfig != "" {
		log.Printf("Using kubeconfig: %s", *kubeconfig)
	}
	k8sClient, err := k8s.NewClientWithKubeconfigPath(*kubeconfig)
	if err != nil {
		if *requireK8s {
			log.Fatalf("FATAL: Failed to connect to Kubernetes (required): %v", err)
		}
		log.Printf("WARNING: Failed to connect to Kubernetes: %v", err)
		log.Println("API server will start but job submission will fail")
	} else {
		log.Println("Successfully connected to Kubernetes cluster")
	}

	// Initialize scheduler
	var sched scheduler.Scheduler
	if k8sClient != nil {
		log.Println("Initializing Kueue scheduler...")
		sched = scheduler.NewKueueScheduler(
			k8sClient.GetRuntimeClient(),
			k8sClient.GetClientset(),
			"default",
		)
		log.Println("Scheduler initialized")
	} else if *requireScheduler {
		log.Fatalf("FATAL: Scheduler requires Kubernetes connection but K8s is unavailable")
	}

	// Initialize database and job tracker
	var tracker jobs.TrackerInterface
	var dbClient *db.Client

	if *enableDB {
		log.Println("Connecting to PostgreSQL database...")
		dbConfig := &db.Config{
			Host:              *dbHost,
			Port:              *dbPort,
			Database:          *dbName,
			User:              *dbUser,
			Password:          *dbPassword,
			SSLMode:           *dbSSLMode,
			MaxConns:          100,
			MinConns:          10,
			MaxConnLifetime:   time.Hour,
			MaxConnIdleTime:   time.Minute * 30,
			HealthCheckPeriod: time.Minute,
			ConnectTimeout:    time.Second * 10,
			QueryTimeout:      time.Second * 30,
		}

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		var err error
		dbClient, err = db.NewClient(ctx, dbConfig)
		cancel()

		if err != nil {
			log.Printf("WARNING: Failed to connect to database: %v", err)
			log.Println("Falling back to in-memory job tracking (jobs will be lost on restart)")
			if sched != nil {
				tracker = jobs.NewJobTracker(sched)
			}
		} else {
			log.Println("Successfully connected to PostgreSQL database")

			// Create persistent tracker
			jobRepo := db.NewJobRepository(dbClient)
			persistentTracker, err := jobs.NewPersistentJobTracker(jobRepo, sched)
			if err != nil {
				log.Printf("WARNING: Failed to create persistent tracker: %v", err)
				log.Println("Falling back to in-memory job tracking")
				if sched != nil {
					tracker = jobs.NewJobTracker(sched)
				}
			} else {
				tracker = persistentTracker
				log.Println("Persistent job tracker initialized (PostgreSQL-backed)")
			}
		}
	} else {
		log.Println("Database disabled - using in-memory job tracking")
		if sched != nil {
			tracker = jobs.NewJobTracker(sched)
		}
	}

	// Ensure we close the database connection on shutdown
	if dbClient != nil {
		defer func() {
			log.Println("Closing database connection...")
			dbClient.Close()
		}()
	}

	// Build authentication config
	authConfig := &api.AuthConfig{
		JWTSecret:     *jwtSecret,
		JWTIssuer:     *jwtIssuer,
		JWTAudience:   *jwtAudience,
		JWTExpiration: *jwtExpiration,
		APIKeys:       parseAPIKeys(*apiKeys),
		RequireAuth:   *requireAuth,
		RateLimit:     rate.Limit(*userRateLimit),
		RateBurst:     *userBurst,
	}

	// Build CORS config
	corsConfig := &api.CORSConfig{
		AllowOrigins:     parseCommaSeparated(*corsOrigins),
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposeHeaders:    []string{"X-Request-ID"},
		AllowCredentials: false,
		MaxAge:           3600,
	}

	// Build server config
	serverConfig := &api.ServerConfig{
		Host:            *host,
		Port:            *port,
		ReadTimeout:     *readTimeout,
		WriteTimeout:    *writeTimeout,
		IdleTimeout:     *idleTimeout,
		MaxHeaderBytes:  1 << 20, // 1 MB
		EnableTLS:       *enableTLS,
		CertFile:        *certFile,
		KeyFile:         *keyFile,
		EnableCORS:      *enableCORS,
		CORSConfig:      corsConfig,
		EnableMetrics:   *enableMetrics,
		EnableLogging:   *enableLogging,
		AuthConfig:      authConfig,
		GlobalRateLimit: rate.Limit(*globalRateLimit),
		GlobalBurst:     *globalBurst,
		ShutdownTimeout: *shutdownTimeout,
	}

	// Create API handler
	var handler *api.APIHandler
	if dbClient != nil {
		handler = api.NewAPIHandlerWithDB(k8sClient, sched, tracker, dbClient, version)
	} else {
		handler = api.NewAPIHandler(k8sClient, sched, tracker, version)
	}

	// Create server
	server := api.NewServer(serverConfig, handler)

	// Validate dependencies and warn if degraded
	validateDependencies(k8sClient, sched, tracker)

	// Print configuration
	printConfig(serverConfig)

	// Start server with graceful shutdown
	log.Printf("Starting QuantumHPC API Server v%s", version)
	if err := server.StartWithGracefulShutdown(); err != nil {
		log.Fatalf("Server error: %v", err)
	}

	log.Println("Server stopped gracefully")
}

// ============================================
// Helper Functions
// ============================================

func printBanner() {
	banner := `
╔═══════════════════════════════════════════════════════════════╗
║                                                               ║
║      ⚛️  QuantumHPC API Server v` + version + `                      ║
║                                                               ║
║      Production-Grade REST API for HPC on Kubernetes         ║
║                                                               ║
╚═══════════════════════════════════════════════════════════════╝
`
	fmt.Println(banner)
}

func printConfig(config *api.ServerConfig) {
	fmt.Println("\n📋 Server Configuration:")
	fmt.Printf("   Endpoint:            http%s://%s:%d\n", getTLSScheme(config.EnableTLS), config.Host, config.Port)
	fmt.Printf("   Authentication:      %s\n", getAuthStatus(config.AuthConfig.RequireAuth))
	fmt.Printf("   CORS:                %s\n", getEnabledStatus(config.EnableCORS))
	fmt.Printf("   Metrics:             %s (http%s://%s:%d/metrics)\n", getEnabledStatus(config.EnableMetrics), getTLSScheme(config.EnableTLS), config.Host, config.Port)
	fmt.Printf("   Logging:             %s\n", getEnabledStatus(config.EnableLogging))
	fmt.Printf("   Rate Limit (User):   %.0f req/s (burst: %d)\n", config.AuthConfig.RateLimit, config.AuthConfig.RateBurst)
	fmt.Printf("   Rate Limit (Global): %.0f req/s (burst: %d)\n", config.GlobalRateLimit, config.GlobalBurst)
	fmt.Printf("   Read Timeout:        %s\n", config.ReadTimeout)
	fmt.Printf("   Write Timeout:       %s\n", config.WriteTimeout)

	fmt.Println("\n💾 Database Configuration:")
	if *enableDB {
		fmt.Printf("   PostgreSQL:          %s@%s:%d/%s\n", *dbUser, *dbHost, *dbPort, *dbName)
		fmt.Printf("   SSL Mode:            %s\n", *dbSSLMode)
		fmt.Println("   Job Persistence:     enabled ✓")
	} else {
		fmt.Println("   Job Persistence:     disabled (in-memory only)")
	}

	fmt.Println("\n📡 Available Endpoints:")
	fmt.Println("   POST   /v1/jobs                - Submit job")
	fmt.Println("   GET    /v1/jobs                - List jobs")
	fmt.Println("   GET    /v1/jobs/{id}           - Get job status")
	fmt.Println("   DELETE /v1/jobs/{id}           - Cancel job")
	fmt.Println("   GET    /v1/jobs/{id}/logs      - Get job logs (WebSocket for follow)")
	fmt.Println("   GET    /v1/clouds/pricing      - Get cloud pricing")
	fmt.Println("   GET    /v1/health              - Health check")
	fmt.Println("   GET    /healthz                - Kubernetes health check")
	fmt.Println("   GET    /readyz                 - Kubernetes readiness check")
	fmt.Println("   GET    /livez                  - Kubernetes liveness check")
	fmt.Println("   GET    /metrics                - Prometheus metrics")

	fmt.Println("\n🔐 Authentication:")
	if config.AuthConfig.RequireAuth {
		fmt.Println("   Method: Bearer Token (JWT) or APIKey")
		fmt.Printf("   JWT Issuer: %s\n", config.AuthConfig.JWTIssuer)
		fmt.Printf("   JWT Expiration: %s\n", config.AuthConfig.JWTExpiration)
		fmt.Printf("   API Keys: %d configured\n", len(config.AuthConfig.APIKeys))
	} else {
		fmt.Println("   ⚠️  Authentication disabled (development mode)")
	}

	fmt.Println("\n✅ Server ready to accept connections")
	fmt.Println()
}

func validateDependencies(k8sClient *k8s.Client, sched scheduler.Scheduler, tracker jobs.TrackerInterface) {
	var warnings []string

	if k8sClient == nil {
		warnings = append(warnings, "Kubernetes client unavailable - job submission will fail")
	}
	if sched == nil {
		warnings = append(warnings, "Scheduler unavailable - job cancellation will fail")
	}
	if tracker == nil {
		warnings = append(warnings, "Job tracker unavailable - job listing will fail")
	}

	if len(warnings) > 0 {
		fmt.Println("\n⚠️  DEGRADED MODE - The following components are unavailable:")
		for _, w := range warnings {
			fmt.Printf("   • %s\n", w)
		}
		fmt.Println("\n   Use --require-k8s and --require-scheduler flags to fail on missing dependencies")
		fmt.Println()
	}
}

func validateFlags() error {
	if *enableTLS {
		if *certFile == "" || *keyFile == "" {
			return fmt.Errorf("TLS enabled but cert or key file not specified")
		}
		if _, err := os.Stat(*certFile); os.IsNotExist(err) {
			return fmt.Errorf("cert file not found: %s", *certFile)
		}
		if _, err := os.Stat(*keyFile); os.IsNotExist(err) {
			return fmt.Errorf("key file not found: %s", *keyFile)
		}
	}

	if *port < 1 || *port > 65535 {
		return fmt.Errorf("invalid port: %d", *port)
	}

	if *requireAuth && *jwtSecret == "change-me-in-production" {
		log.Println("⚠️  WARNING: Using default JWT secret in production is insecure!")
	}

	return nil
}

func parseAPIKeys(keysStr string) map[string]string {
	keys := make(map[string]string)
	if keysStr == "" {
		return keys
	}

	pairs := parseCommaSeparated(keysStr)
	for _, pair := range pairs {
		parts := parseColonSeparated(pair)
		if len(parts) == 2 {
			keys[parts[0]] = parts[1]
		}
	}

	return keys
}

func parseCommaSeparated(s string) []string {
	if s == "" {
		return []string{}
	}
	parts := []string{}
	for _, part := range splitAndTrim(s, ",") {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func parseColonSeparated(s string) []string {
	return splitAndTrim(s, ":")
}

func splitAndTrim(s, sep string) []string {
	parts := []string{}
	for _, part := range splitString(s, sep) {
		trimmed := trimString(part)
		parts = append(parts, trimmed)
	}
	return parts
}

func splitString(s, sep string) []string {
	result := []string{}
	current := ""
	for _, c := range s {
		if string(c) == sep {
			result = append(result, current)
			current = ""
		} else {
			current += string(c)
		}
	}
	result = append(result, current)
	return result
}

func trimString(s string) string {
	start := 0
	end := len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n') {
		end--
	}
	return s[start:end]
}

func getTLSScheme(tls bool) string {
	if tls {
		return "s"
	}
	return ""
}

func getAuthStatus(enabled bool) string {
	if enabled {
		return "enabled ✓"
	}
	return "disabled (dev mode)"
}

func getEnabledStatus(enabled bool) string {
	if enabled {
		return "enabled ✓"
	}
	return "disabled"
}

// ============================================
// Environment Variable Helpers
// ============================================

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.Atoi(value); err == nil {
			return i
		}
	}
	return defaultValue
}

func getEnvFloat(key string, defaultValue float64) float64 {
	if value := os.Getenv(key); value != "" {
		if f, err := strconv.ParseFloat(value, 64); err == nil {
			return f
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if b, err := strconv.ParseBool(value); err == nil {
			return b
		}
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
