// Package telemetry provides OpenTelemetry distributed tracing for QuantumLink
// This enables end-to-end request tracing across all components
package telemetry

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// Tracer manages OpenTelemetry tracing
type Tracer struct {
	logger    *zap.Logger
	provider  *sdktrace.TracerProvider
	tracer    trace.Tracer
	shutdown  func(context.Context) error
}

// Config holds tracing configuration
type Config struct {
	// Service info
	ServiceName     string `json:"service_name" env:"OTEL_SERVICE_NAME" default:"quantumlink"`
	ServiceVersion  string `json:"service_version" env:"OTEL_SERVICE_VERSION" default:"1.0.0"`

	// OTLP endpoint
	OTLPEndpoint    string `json:"otlp_endpoint" env:"OTEL_EXPORTER_OTLP_ENDPOINT" default:"localhost:4317"`
	OTLPHeaders     string `json:"otlp_headers" env:"OTEL_EXPORTER_OTLP_HEADERS"`

	// Sampling
	SampleRate      float64 `json:"sample_rate" env:"OTEL_TRACES_SAMPLER" default:"1.0"`

	// Batch settings
	BatchTimeout    time.Duration `json:"batch_timeout" default:"5s"`
	MaxQueueSize    int           `json:"max_queue_size" default:"2048"`
	MaxBatchSize    int           `json:"max_batch_size" default:"512"`

	// Environment
	Environment     string `json:"environment" env:"ENVIRONMENT" default:"production"`
}

// NewTracer creates a new OpenTelemetry tracer
func NewTracer(config *Config, logger *zap.Logger) (*Tracer, error) {
	if config == nil {
		config = &Config{}
	}

	// Create resource with service info
	res, err := resource.New(
		context.Background(),
		resource.WithAttributes(
			attribute.String("service.name", config.ServiceName),
			attribute.String("service.version", config.ServiceVersion),
			attribute.String("deployment.environment", config.Environment),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// Create OTLP exporter
	exporter, err := otlptracegrpc.New(
		context.Background(),
		otlptracegrpc.WithEndpoint(config.OTLPEndpoint),
		otlptracegrpc.WithInsecure(),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create OTLP exporter: %w", err)
	}

	// Create tracer provider
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(config.SampleRate))),
	)

	// Set global propagator
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	// Register as global provider
	otel.SetTracerProvider(provider)

	tracer := &Tracer{
		logger:   logger.Named("opentelemetry"),
		provider: provider,
		tracer:   provider.Tracer(config.ServiceName),
		shutdown: provider.Shutdown,
	}

	logger.Info("OpenTelemetry tracer initialized",
		zap.String("service", config.ServiceName),
		zap.String("endpoint", config.OTLPEndpoint),
		zap.Float64("sample_rate", config.SampleRate),
	)

	return tracer, nil
}

// Start starts the tracer
func (t *Tracer) Start(ctx context.Context) error {
	t.logger.Info("Starting OpenTelemetry tracer")
	return nil
}

// Shutdown stops the tracer
func (t *Tracer) Shutdown(ctx context.Context) error {
	t.logger.Info("Shutting down OpenTelemetry tracer")
	return t.shutdown(ctx)
}

// Tracer returns the underlying OpenTelemetry tracer
func (t *Tracer) Tracer() trace.Tracer {
	return t.tracer
}

// Provider returns the tracer provider
func (t *Tracer) Provider() *sdktrace.TracerProvider {
	return t.provider
}

// StartSpan creates a new span
func (t *Tracer) StartSpan(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	return t.tracer.Start(ctx, name, opts...)
}

// AddAttributes adds attributes to the current span
func AddAttributes(ctx context.Context, attrs ...attribute.KeyValue) {
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(attrs...)
}

// AddEvent adds an event to the current span
func AddEvent(ctx context.Context, name string, attrs ...attribute.KeyValue) {
	span := trace.SpanFromContext(ctx)
	span.AddEvent(name, trace.WithAttributes(attrs...))
}

// RecordError records an error in the current span
func RecordError(ctx context.Context, err error, opts ...trace.EventOption) {
	span := trace.SpanFromContext(ctx)
	span.RecordError(err, opts...)
}

// WithSpan wraps a function with a span
func WithSpan(ctx context.Context, name string, fn func(context.Context) error, opts ...trace.SpanStartOption) error {
	ctx, span := otel.Tracer(name).Start(ctx, name, opts...)
	defer span.End()

	if err := fn(ctx); err != nil {
		span.RecordError(err)
		return err
	}

	return nil
}

// Common attributes
var (
	// Job attributes
	AttrJobID          = attribute.String("quantumlink.job.id", "")
	AttrJobName        = attribute.String("quantumlink.job.name", "")
	AttrJobNamespace   = attribute.String("quantumlink.job.namespace", "")
	AttrJobScheduler    = attribute.String("quantumlink.job.scheduler", "")
	AttrJobPriority    = attribute.Int64("quantumlink.job.priority", 0)

	// GPU attributes
	AttrGPUCount       = attribute.Int64("quantumlink.gpus.count", 0)
	AttrGPUsPerNode    = attribute.Int64("quantumlink.gpus.per_node", 0)
	AttrNVLinkEnabled  = attribute.Bool("quantumlink.nvlink.enabled", false)
	AttrNVSwitchID     = attribute.Int64("quantumlink.nvswitch.id", 0)

	// Node attributes
	AttrNodeName       = attribute.String("quantumlink.node.name", "")
	AttrNodeZone       = attribute.String("quantumlink.node.zone", "")

	// Scheduler attributes
	AttrSchedulerName  = attribute.String("quantumlink.scheduler.name", "")
	AttrSchedulerDecision = attribute.String("quantumlink.scheduler.decision", "")

	// Error attributes
	AttrErrorType      = attribute.String("quantumlink.error.type", "")
	AttrErrorMessage   = attribute.String("quantumlink.error.message", "")
)

// Helper functions for common tracing patterns

// TraceJobSubmission traces a job submission
func (t *Tracer) TraceJobSubmission(ctx context.Context, jobID, scheduler string, fn func(context.Context) error) error {
	ctx, span := t.StartSpan(ctx, "JobSubmission",
		trace.WithAttributes(
			AttrJobID.String(jobID),
			AttrSchedulerName.String(scheduler),
		),
	)
	defer span.End()

	if err := fn(ctx); err != nil {
		span.SetAttributes(
			AttrErrorType.String("submission_failed"),
			AttrErrorMessage.String(err.Error()),
		)
		span.RecordError(err)
		return err
	}

	span.SetAttributes(attribute.String("quantumlink.job.status", "submitted"))
	return nil
}

// TraceSchedulerCall traces a scheduler operation
func (t *Tracer) TraceSchedulerCall(ctx context.Context, scheduler, operation string, fn func(context.Context) error) error {
	ctx, span := t.StartSpan(ctx, "SchedulerCall",
		trace.WithAttributes(
			AttrSchedulerName.String(scheduler),
			attribute.String("quantumlink.scheduler.operation", operation),
		),
	)
	defer span.End()

	if err := fn(ctx); err != nil {
		span.SetAttributes(
			AttrErrorType.String("scheduler_error"),
			AttrErrorMessage.String(err.Error()),
		)
		span.RecordError(err)
		return err
	}

	return nil
}

// TraceSyncOperation traces a state sync operation
func (t *Tracer) TraceSyncOperation(ctx context.Context, operation, source string, fn func(context.Context) error) error {
	ctx, span := t.StartSpan(ctx, "StateSync",
		trace.WithAttributes(
			attribute.String("quantumlink.sync.operation", operation),
			attribute.String("quantumlink.sync.source", source),
		),
	)
	defer span.End()

	if err := fn(ctx); err != nil {
		span.SetAttributes(
			AttrErrorType.String("sync_error"),
			AttrErrorMessage.String(err.Error()),
		)
		span.RecordError(err)
		return err
	}

	return nil
}

// TraceTopologyDiscovery traces topology discovery
func (t *Tracer) TraceTopologyDiscovery(ctx context.Context, node string, fn func(context.Context) error) error {
	ctx, span := t.StartSpan(ctx, "TopologyDiscovery",
		trace.WithAttributes(
			AttrNodeName.String(node),
		),
	)
	defer span.End()

	if err := fn(ctx); err != nil {
		span.SetAttributes(
			AttrErrorType.String("discovery_error"),
			AttrErrorMessage.String(err.Error()),
		)
		span.RecordError(err)
		return err
	}

	return nil
}

// TraceAdmissionRequest traces an admission webhook request
func (t *Tracer) TraceAdmissionRequest(ctx context.Context, operation string, fn func(context.Context) error) error {
	ctx, span := t.StartSpan(ctx, "AdmissionRequest",
		trace.WithAttributes(
			attribute.String("quantumlink.admission.operation", operation),
		),
	)
	defer span.End()

	if err := fn(ctx); err != nil {
		span.SetAttributes(
			AttrErrorType.String("admission_error"),
			AttrErrorMessage.String(err.Error()),
		)
		span.RecordError(err)
		return err
	}

	return nil
}

// Middleware helpers

// HTTPMiddleware wraps an HTTP handler with tracing
func (t *Tracer) HTTPMiddleware(operation string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, span := t.StartSpan(r.Context(), "HTTPRequest",
				trace.WithAttributes(
					attribute.String("http.method", r.Method),
					attribute.String("http.url", r.URL.String()),
					attribute.String("http.operation", operation),
				),
			)
			defer span.End()

			// Add span to request context
			r = r.WithContext(ctx)

			// Call next handler
			next.ServeHTTP(w, r)
		})
	}
}

// GRPCMiddleware wraps a gRPC method with tracing
func (t *Tracer) GRPCMiddleware(method string) func(ctx context.Context, req interface{}, handlerInfo *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	return func(ctx context.Context, req interface{}, handlerInfo *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		ctx, span := t.StartSpan(ctx, "GRPCRequest",
			trace.WithAttributes(
				attribute.String("grpc.method", handlerInfo.FullMethod),
			),
		)
		defer span.End()

		// Call handler
		resp, err := handler(ctx, req)

		if err != nil {
			span.SetAttributes(
				AttrErrorType.String("grpc_error"),
				AttrErrorMessage.String(err.Error()),
			)
			span.RecordError(err)
		}

		return resp, err
	}
}

// SpanContextCarrier extracts span context from headers
type SpanContextCarrier struct {
	TraceID  string
	SpanID   string
	Sampled  string
}

// GetSpanContext extracts span context from HTTP headers
func GetSpanContext(r *http.Request) context.Context {
	carrier := SpanContextCarrier{
		TraceID: r.Header.Get("Traceparent"),
		SpanID:  r.Header.Get("Traceparent"),
		Sampled:  r.Header.Get("Traceparent"),
	}

	ctx := otel.GetTextMapPropagator().Extract(r.Context(), carrier)
	return ctx
}

// InjectSpanContext injects span context into HTTP headers
func InjectSpanContext(ctx context.Context, r *http.Request) {
	otel.GetTextMapPropagator().Inject(ctx, r.Header)
}
