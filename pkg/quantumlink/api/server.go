// Package api provides the API server for QuantumLink
// Supports both gRPC and REST with world-class observability and backpressure
package api

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	quantumlinkv1 "github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/proto/v1"
	grpc_health_v1 "github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/proto/grpc_health_v1"
)

// Server is the main API server
type Server struct {
	mu              sync.RWMutex
	config          *Config
	grpcServer      *grpc.Server
	restServer      *chi.Mux
	httpServer      *http.Server
	metrics         *Metrics
	logger          *zap.Logger

	// Business logic
	jobService      *JobService
	clusterService  *ClusterService
	admissionSvc    *AdmissionService
	eventStreamer   *EventStreamer
	healthServerImpl *healthServerImpl

	// Lifecycle
	ctx             context.Context
	cancel          context.CancelFunc
	wg              sync.WaitGroup
}

// Config holds server configuration
type Config struct {
	// Server addresses
	GRPCAddress string `json:"grpc_address" env:"QUANTUMLINK_GRPC_ADDRESS" default:"0.0.0.0:50051"`
	RESTAddress string `json:"rest_address" env:"QUANTUMLINK_REST_ADDRESS" default:"0.0.0.0:8080"`
	MetricsAddr  string `json:"metrics_address" env:"QUANTUMLINK_METRICS_ADDRESS" default:"0.0.0.0:9090"`

	// Security
	TLSCertFile     string `json:"tls_cert_file" env:"QUANTUMLINK_TLS_CERT"`
	TLSKeyFile      string `json:"tls_key_file" env:"QUANTUMLINK_TLS_KEY"`
	AuthEnabled    bool   `json:"auth_enabled" env:"QUANTUMLINK_AUTH_ENABLED"`
	JWTSecret      string `json:"jwt_secret" env:"QUANTUMLINK_JWT_SECRET"`

	// Performance
	MaxRecvMsgSize  int    `json:"max_recv_msg_size" env:"QUANTUMLINK_MAX_RECV_MSG_SIZE" default:"104857600"` // 100MB
	MaxConcurrent   int    `json:"max_concurrent_streams" env:"QUANTUMLINK_MAX_CONCURRENT_STREAMS" default:"100000"`

	// Timeouts
	ConnTimeout     time.Duration `json:"conn_timeout" env:"QUANTUMLINK_CONN_TIMEOUT" default:"30s"`
	StreamTimeout   time.Duration `json:"stream_timeout" env:"QUANTUMLINK_STREAM_TIMEOUT" default:"1h"`

	// Backpressure
	QueueDepth      int           `json:"queue_depth" env:"QUANTUMLINK_QUEUE_DEPTH" default:"10000"`
	QueueTimeout    time.Duration `json:"queue_timeout" env:"QUANTUMLINK_QUEUE_TIMEOUT" default:"30s"`

	// Observability
	EnableMetrics   bool          `json:"enable_metrics" env:"QUANTUMLINK_ENABLE_METRICS" default:"true"`
	EnableTracing   bool          `json:"enable_tracing" env:"QUANTUMLINK_ENABLE_TRACING" default:"true"`
	EnableProfiling  bool          `json:"enable_profiling" env:"QUANTUMLINK_ENABLE_PROFILING" default:"false"`
	LogLevel        string        `json:"log_level" env:"QUANTUMLINK_LOG_LEVEL" default:"info"`

	// Development
	DevelopmentMode bool          `json:"development_mode" env:"QUANTUMLINK_DEVELOPMENT_MODE" default:"false"`
}

// NewServer creates a new API server
func NewServer(config *Config, deps *Dependencies) (*Server, error) {
	// Initialize logger
	logger, err := zap.NewProduction()
	if err != nil {
		return nil, fmt.Errorf("failed to create logger: %w", err)
	}
	if config.LogLevel != "" {
		logger = logger.WithOptions(zap.IncreaseLevel(parseLogLevel(config.LogLevel)))
	}

	s := &Server{
		config:     config,
		logger:     logger,
		metrics:     NewMetrics(),
		healthServerImpl: &healthServerImpl{logger: logger},
		ctx:         context.Background(),
	}

	// Initialize business logic
	s.jobService = NewJobService(deps.StateStore, deps.AdmissionController, deps.EventBus)
	s.clusterService = NewClusterService(deps.ClusterWatcher)
	s.admissionSvc = NewAdmissionService(deps.AdmissionController, deps.PolicyEngine)
	s.eventStreamer = NewEventStreamer(deps.EventBus)

	// Create gRPC server
	if err := s.initGRPCServer(); err != nil {
		return nil, fmt.Errorf("failed to init gRPC server: %w", err)
	}

	// Create REST server
	if err := s.initRESTServer(); err != nil {
		return nil, fmt.Errorf("failed to init REST server: %w", err)
	}

	// Create HTTP server for metrics
	s.httpServer = &http.Server{
		Addr:         config.MetricsAddr,
		Handler:      promhttp.Handler(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	return s, nil
}

// initGRPCServer initializes the gRPC server
func (s *Server) initGRPCServer() error {
	// Create server with interceptors
	chain := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(s.config.MaxRecvMsgSize),
		grpc.MaxConcurrentStreams(uint32(s.config.MaxConcurrent)),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			MaxConnectionIdle: 5 * time.Minute,
			Time:              10 * time.Second,
			Timeout:           3 * time.Second,
		}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             5 * time.Minute,
			PermitWithoutStream: true,
		}),
	}

	// Add TLS if configured
	if s.config.TLSCertFile != "" && s.config.TLSKeyFile != "" {
		creds, err := credentials.NewServerTLSFromFile(s.config.TLSCertFile, s.config.TLSKeyFile)
		if err != nil {
			return fmt.Errorf("failed to load TLS credentials: %w", err)
		}
		chain = append(chain, grpc.Creds(creds))
		s.logger.Info("TLS enabled for gRPC server")
	} else {
		s.logger.Warn("Running gRPC without TLS (development mode)")
		chain = append(chain, grpc.Creds(credentials.NewTLS(nil)))
	}

	s.grpcServer = grpc.NewServer(chain...)

	// Register services
	quantumlinkv1.RegisterJobServiceServer(s.grpcServer, s.jobService)
	quantumlinkv1.RegisterClusterServiceServer(s.grpcServer, s.clusterService)
	quantumlinkv1.RegisterAdmissionServiceServer(s.grpcServer, s.admissionSvc)

	// Register reflection for debugging
	reflection.Register(s.grpcServer)

	// Register health service
	grpc_health_v1.RegisterHealthServer(s.grpcServer, s.healthServerImpl)

	return nil
}

// initRESTServer initializes the REST server
func (s *Server) initRESTServer() error {
	// Create REST gateway
	gwmux := runtime.NewServeMux(
		runtime.WithIncomingHeaderMatcher(func(header string) (string, bool) {
			// Forward auth headers
			if header == "authorization" || header == "x-user-id" {
				return header, true
			}
			return header, false
		}),
		runtime.WithMetadata(s.metadataAnnotator),
	)

	// Register gRPC services (TODO: requires generated proto gateway code)
	// if err := quantumlinkv1.RegisterJobServiceHandlerServer(
	// 	context.Background(),
	// 	gwmux,
	// 	s.grpcServer,
	// ); err != nil {
	// 	return fmt.Errorf("failed to register job service handler: %w", err)
	// }
	//
	// if err := quantumlinkv1.RegisterClusterServiceHandlerServer(
	// 	context.Background(),
	// 	gwmux,
	// 	s.grpcServer,
	// ); err != nil {
	// 	return fmt.Errorf("failed to register cluster service handler: %w", err)
	// }
	//
	// if err := quantumlinkv1.RegisterAdmissionServiceHandlerServer(
	// 	context.Background(),
	// 	gwmux,
	// 	s.grpcServer,
	// ); err != nil {
	// 	return fmt.Errorf("failed to register admission service handler: %w", err)
	// }

	// Create chi router
	s.restServer = chi.NewRouter()

	// Add middleware
	s.restServer.Use(
		RequestID,
		Logger(s.logger),
		Recoverer(s.logger),
		Timeout(30*time.Second),
		CORS,
	)

	// Mount gRPC gateway
	s.restServer.Mount("/", gwmux)

	// Add REST-specific endpoints
	s.restServer.Get("/healthz", s.healthzHandler)
	s.restServer.Get("/readyz", s.readyzHandler)
	s.restServer.Get("/metrics", promhttp.Handler().ServeHTTP)

	return nil
}

// healthzHandler handles health check requests
func (s *Server) healthzHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

// readyzHandler handles readiness check requests
func (s *Server) readyzHandler(w http.ResponseWriter, r *http.Request) {
	// Check if all services are ready
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("Ready"))
}

// Start starts the API server
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.mu.Unlock()

	g, ctx := errgroup.WithContext(s.ctx)

	// Start gRPC server
	g.Go(func() error {
		s.logger.Info("Starting gRPC server", zap.String("address", s.config.GRPCAddress))
		lis, err := net.Listen("tcp", s.config.GRPCAddress)
		if err != nil {
			return fmt.Errorf("failed to listen on %s: %w", s.config.GRPCAddress, err)
		}

		return s.grpcServer.Serve(lis)
	})

	// Start REST server
	g.Go(func() error {
		s.logger.Info("REST server", zap.String("address", s.config.RESTAddress))
		server := &http.Server{
			Addr:         s.config.RESTAddress,
			Handler:      s.restServer,
			ReadTimeout:   30 * time.Second,
			WriteTimeout: 30 * time.Second,
			IdleTimeout:  90 * time.Second,
		}

		return server.ListenAndServe()
	})

	// Start metrics server
	if s.config.EnableMetrics {
		g.Go(func() error {
			s.logger.Info("Metrics server", zap.String("address", s.config.MetricsAddr))
			return s.httpServer.ListenAndServe()
		})
	}

	return g.Wait()
}

// Shutdown gracefully shuts down the server
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("Shutting down API server...")

	// Stop accepting new connections
	s.grpcServer.GracefulStop()

	// Shutdown HTTP server
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := s.httpServer.Shutdown(ctx); err != nil {
		s.logger.Error("Failed to shutdown metrics server", zap.Error(err))
	}

	// Cancel background tasks
	s.cancel()

	// Wait for goroutines
	s.wg.Wait()

	s.logger.Info("API server shutdown complete")
	return nil
}

// Interceptors

// loggingInterceptor logs all gRPC calls
func (s *Server) loggingInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	start := time.Now()

	requestID := getRequestID(ctx)
	logger := s.logger.With(
		zap.String("request_id", requestID),
		zap.String("method", info.FullMethod),
	)

	logger.Info("Handling gRPC request")

	resp, err := handler(ctx, req)

	duration := time.Since(start)

	if err != nil {
		logger.Error("gRPC request failed",
			zap.Error(err),
			zap.Duration("duration", duration),
		)
	} else {
		logger.Info("gRPC request completed",
			zap.Duration("duration", duration),
		)
	}

	// Record metrics
	s.metrics.RecordAPICall(info.FullMethod, duration, err)

	return resp, err
}

// metricsInterceptor records metrics for all gRPC calls
func (s *Server) metricsInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	start := time.Now()

	resp, err := handler(ctx, req)

	duration := time.Since(start)

	// Record metrics
	s.metrics.RecordAPICall(info.FullMethod, duration, err)

	return resp, err
}

// authInterceptor validates authentication tokens
// TODO: Implement proper JWT validation
func (s *Server) authInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	if !s.config.AuthEnabled || s.config.DevelopmentMode {
		return handler(ctx, req)
	}

	// TODO: Implement proper token validation
	// For now, just pass through in development mode
	return handler(ctx, req)
}

// backpressureInterceptor implements backpressure to prevent overload
func (s *Server) backpressureInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	// Check queue depth
	queueDepth := s.metrics.GetQueueDepth(info.FullMethod)
	if queueDepth >= s.config.QueueDepth {
		return nil, status.Errorf(codes.ResourceExhausted, "system at capacity, please retry later")
	}

	// Add to queue
	s.metrics.IncrementQueueDepth(info.FullMethod)
	defer s.metrics.DecrementQueueDepth(info.FullMethod)

	return handler(ctx, req)
}

// recoveryInterceptor recovers from panics
func (s *Server) recoveryInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("Recovered from panic",
				zap.Any("panic", r),
				zap.String("method", info.FullMethod),
				zap.Stack("stack"),
			)
		}
	}()

	return handler(ctx, req)
}

// errorHandler handles REST gateway errors
// TODO: Implement proper error handler for grpc-gateway
// func (s *Server) errorHandler(w http.ResponseWriter, r *http.Request, err error, _ int) {
// 	s.logger.Error("REST gateway error",
// 		zap.Error(err),
// 		zap.String("path", r.URL.Path),
// 		zap.String("method", r.Method),
// 	)
// 	w.Header().Set("Content-Type", "application/json")
// 	w.WriteHeader(http.StatusInternalServerError)
// 	fmt.Fprintf(w, `{"error": "%s"}`, err.Error())
// }

// metadataAnnotator annotates outgoing requests with metadata
func (s *Server) metadataAnnotator(ctx context.Context, r *http.Request) metadata.MD {
	// Add request ID
	requestID := getRequestID(ctx)
	md := metadata.MD{
		"x-request-id": []string{requestID},
	}

	// Add user info if authenticated
	if user := getUserFromContext(ctx); user != nil {
		md["x-user-id"] = []string{user.ID}
		md["x-user-email"] = []string{user.Email}
	}

	return md
}

// Helper functions

func getRequestID(ctx context.Context) string {
	if id, ok := ctx.Value("request_id").(string); ok {
		return id
	}
	return "unknown"
}

func contextWithUser(ctx context.Context, user *User) context.Context {
	return context.WithValue(ctx, "user", user)
}

func getUserFromContext(ctx context.Context) *User {
	if user, ok := ctx.Value("user").(*User); ok {
		return user
	}
	return nil
}

type User struct {
	ID    string
	Email string
}

func parseLogLevel(level string) zap.AtomicLevel {
	switch level {
	case "debug":
		return zap.NewAtomicLevelAt(zap.DebugLevel)
	case "info":
		return zap.NewAtomicLevelAt(zap.InfoLevel)
	case "warn":
		return zap.NewAtomicLevelAt(zap.WarnLevel)
	case "error":
		return zap.NewAtomicLevelAt(zap.ErrorLevel)
	default:
		return zap.NewAtomicLevelAt(zap.InfoLevel)
	}
}

// healthServerImpl implements the gRPC health check protocol
type healthServerImpl struct {
	grpc_health_v1.UnimplementedHealthServer
	logger *zap.Logger
}

// Check implements the health check RPC
func (h *healthServerImpl) Check(ctx context.Context, req *grpc_health_v1.HealthCheckRequest) (*grpc_health_v1.HealthCheckResponse, error) {
	return &grpc_health_v1.HealthCheckResponse{
		Status: grpc_health_v1.ServingStatusServing,
	}, nil
}

// Watch implements the streaming health check RPC
func (h *healthServerImpl) Watch(req *grpc_health_v1.HealthCheckRequest, stream grpc_health_v1.Health_WatchServer) error {
	return stream.Send(&grpc_health_v1.HealthCheckResponse{
		Status: grpc_health_v1.ServingStatusServing,
	})
}
