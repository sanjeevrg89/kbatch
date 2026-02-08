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

// Common attribute keys
const (
	// Job attributes
	AttrJobIDKey          = "quantumlink.job.id"
	AttrJobNameKey        = "quantumlink.job.name"
	AttrJobNamespaceKey   = "quantumlink.job.namespace"
	AttrJobSchedulerKey   = "quantumlink.job.scheduler"
	AttrJobPriorityKey    = "quantumlink.job.priority"

	// GPU attributes
	AttrGPUCountKey       = "quantumlink.gpus.count"
	AttrGPUsPerNodeKey    = "quantumlink.gpus.per_node"
	AttrNVLinkEnabledKey  = "quantumlink.nvlink.enabled"
	AttrNVSwitchIDKey     = "quantumlink.nvswitch.id"

	// Node attributes
	AttrNodeNameKey       = "quantumlink.node.name"
	AttrNodeZoneKey       = "quantumlink.node.zone"

	// Scheduler attributes
	AttrSchedulerNameKey  = "quantumlink.scheduler.name"
	AttrSchedulerDecisionKey = "quantumlink.scheduler.decision"

	// Error attributes
	AttrErrorTypeKey      = "quantumlink.error.type"
	AttrErrorMessageKey   = "quantumlink.error.message"
)

// Helper functions for common tracing patterns

// TraceJobSubmission traces a job submission
func (t *Tracer) TraceJobSubmission(ctx context.Context, jobID, scheduler string, fn func(context.Context) error) error {
	ctx, span := t.StartSpan(ctx, "JobSubmission",
		trace.WithAttributes(
			attribute.String(AttrJobIDKey, jobID),
			attribute.String(AttrSchedulerNameKey, scheduler),
		),
	)
	defer span.End()

	if err := fn(ctx); err != nil {
		span.SetAttributes(
			attribute.String(AttrErrorTypeKey, "submission_failed"),
			attribute.String(AttrErrorMessageKey, err.Error()),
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
			attribute.String(AttrSchedulerNameKey, scheduler),
			attribute.String("quantumlink.scheduler.operation", operation),
		),
	)
	defer span.End()

	if err := fn(ctx); err != nil {
		span.SetAttributes(
			attribute.String(AttrErrorTypeKey, "scheduler_error"),
			attribute.String(AttrErrorMessageKey, err.Error()),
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
			attribute.String(AttrErrorTypeKey, "sync_error"),
			attribute.String(AttrErrorMessageKey, err.Error()),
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
			attribute.String(AttrNodeNameKey, node),
		),
	)
	defer span.End()

	if err := fn(ctx); err != nil {
		span.SetAttributes(
			attribute.String(AttrErrorTypeKey, "discovery_error"),
			attribute.String(AttrErrorMessageKey, err.Error()),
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
			attribute.String(AttrErrorTypeKey, "admission_error"),
			attribute.String(AttrErrorMessageKey, err.Error()),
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
				attribute.String(AttrErrorTypeKey, "grpc_error"),
				attribute.String(AttrErrorMessageKey, err.Error()),
			)
			span.RecordError(err)
		}

		return resp, err
	}
}


// SpanContextCarrier extracts span context from headers
type SpanContextCarrier struct {
	headers map[string]string
}

// NewSpanContextCarrier creates a new carrier from HTTP headers
func NewSpanContextCarrier(h http.Header) SpanContextCarrier {
	c := SpanContextCarrier{headers: make(map[string]string)}
	for k, v := range h {
		if len(v) > 0 {
			c.headers[k] = v[0]
		}
	}
	return c
}

// Get implements propagation.TextMapCarrier
func (c SpanContextCarrier) Get(key string) string {
	return c.headers[key]
}

// Set implements propagation.TextMapCarrier
func (c SpanContextCarrier) Set(key string, value string) {
	c.headers[key] = value
}

// Keys implements propagation.TextMapCarrier
func (c SpanContextCarrier) Keys() []string {
	keys := make([]string, 0, len(c.headers))
	for k := range c.headers {
		keys = append(keys, k)
	}
	return keys
}

// GetSpanContext extracts span context from HTTP headers
func GetSpanContext(r *http.Request) context.Context {
	prop := propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{})
	carrier := propagation.HeaderCarrier(r.Header)
	return prop.Extract(r.Context(), carrier)
}

// InjectSpanContext injects span context into HTTP headers
func InjectSpanContext(ctx context.Context, r *http.Request) {
	prop := propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{})
	carrier := propagation.HeaderCarrier(r.Header)
	prop.Inject(ctx, carrier)
}
