// Package observability provides OpenTelemetry-based tracing and metrics for Quantum.
//
// This package enables distributed tracing across the entire job lifecycle:
//   - Job submission → parsing → translation → scheduling → execution
//   - Cross-cluster tracing for multi-cluster deployments
//   - Integration with Jaeger, Zipkin, or any OTLP-compatible backend
package observability

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

const (
	// TracerName is the name of the Quantum tracer
	TracerName = "github.com/quantumhpc/quantum"

	// ServiceName is the default service name
	ServiceName = "quantum"
)

// TracingConfig configures the tracing system
type TracingConfig struct {
	// Enabled determines if tracing is enabled
	Enabled bool `json:"enabled" yaml:"enabled"`

	// Exporter type: "otlp", "jaeger", "zipkin", "stdout"
	Exporter string `json:"exporter" yaml:"exporter"`

	// Endpoint for OTLP exporter (e.g., "localhost:4317")
	Endpoint string `json:"endpoint" yaml:"endpoint"`

	// ServiceName identifies this service in traces
	ServiceName string `json:"service_name" yaml:"service_name"`

	// ServiceVersion is the version of this service
	ServiceVersion string `json:"service_version" yaml:"service_version"`

	// Environment (production, staging, development)
	Environment string `json:"environment" yaml:"environment"`

	// SampleRate is the sampling rate (0.0-1.0)
	SampleRate float64 `json:"sample_rate" yaml:"sample_rate"`

	// Insecure disables TLS for OTLP exporter
	Insecure bool `json:"insecure" yaml:"insecure"`

	// Headers for OTLP exporter authentication
	Headers map[string]string `json:"headers,omitempty" yaml:"headers,omitempty"`
}

// DefaultTracingConfig returns production-ready defaults
func DefaultTracingConfig() *TracingConfig {
	return &TracingConfig{
		Enabled:        true,
		Exporter:       "otlp",
		Endpoint:       "localhost:4317",
		ServiceName:    ServiceName,
		ServiceVersion: "1.0.0",
		Environment:    "production",
		SampleRate:     1.0, // Sample everything in production
		Insecure:       false,
	}
}

// TracerProvider wraps the OpenTelemetry tracer provider
type TracerProvider struct {
	provider *sdktrace.TracerProvider
	tracer   trace.Tracer
	config   *TracingConfig
}

// InitTracing initializes the tracing system
func InitTracing(ctx context.Context, config *TracingConfig) (*TracerProvider, error) {
	if config == nil {
		config = DefaultTracingConfig()
	}

	if !config.Enabled {
		// Return a no-op tracer
		return &TracerProvider{
			tracer: otel.Tracer(TracerName),
			config: config,
		}, nil
	}

	// Create exporter
	var exporter sdktrace.SpanExporter
	var err error

	switch config.Exporter {
	case "otlp":
		exporter, err = createOTLPExporter(ctx, config)
	case "stdout":
		exporter, err = stdouttrace.New(stdouttrace.WithPrettyPrint())
	default:
		return nil, fmt.Errorf("unsupported exporter type: %s", config.Exporter)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create exporter: %w", err)
	}

	// Create resource with service information
	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName(config.ServiceName),
			semconv.ServiceVersion(config.ServiceVersion),
			semconv.DeploymentEnvironment(config.Environment),
			attribute.String("quantum.component", "api"),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// Create sampler
	var sampler sdktrace.Sampler
	if config.SampleRate >= 1.0 {
		sampler = sdktrace.AlwaysSample()
	} else if config.SampleRate <= 0 {
		sampler = sdktrace.NeverSample()
	} else {
		sampler = sdktrace.TraceIDRatioBased(config.SampleRate)
	}

	// Create tracer provider
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sampler),
	)

	// Set global tracer provider and propagator
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return &TracerProvider{
		provider: provider,
		tracer:   provider.Tracer(TracerName),
		config:   config,
	}, nil
}

// createOTLPExporter creates an OTLP gRPC exporter
func createOTLPExporter(ctx context.Context, config *TracingConfig) (sdktrace.SpanExporter, error) {
	opts := []otlptracegrpc.Option{
		otlptracegrpc.WithEndpoint(config.Endpoint),
	}

	if config.Insecure {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}

	if len(config.Headers) > 0 {
		opts = append(opts, otlptracegrpc.WithHeaders(config.Headers))
	}

	client := otlptracegrpc.NewClient(opts...)
	return otlptrace.New(ctx, client)
}

// Tracer returns the tracer instance
func (tp *TracerProvider) Tracer() trace.Tracer {
	return tp.tracer
}

// Shutdown gracefully shuts down the tracer provider
func (tp *TracerProvider) Shutdown(ctx context.Context) error {
	if tp.provider != nil {
		return tp.provider.Shutdown(ctx)
	}
	return nil
}

// Quantum-specific span attributes
const (
	AttrJobID        = attribute.Key("quantum.job.id")
	AttrJobName      = attribute.Key("quantum.job.name")
	AttrJobUser      = attribute.Key("quantum.job.user")
	AttrJobAccount   = attribute.Key("quantum.job.account")
	AttrWorkloadType = attribute.Key("quantum.workload.type")
	AttrFramework    = attribute.Key("quantum.framework")
	AttrGPUCount     = attribute.Key("quantum.gpus")
	AttrNodeCount    = attribute.Key("quantum.nodes")
	AttrClusterID    = attribute.Key("quantum.cluster.id")
	AttrClusterName  = attribute.Key("quantum.cluster.name")
	AttrBackend      = attribute.Key("quantum.backend")
	AttrProvider     = attribute.Key("quantum.provider")
	AttrRegion       = attribute.Key("quantum.region")
	AttrScheduler    = attribute.Key("quantum.scheduler")
	AttrQueueName    = attribute.Key("quantum.queue")
	AttrPriority     = attribute.Key("quantum.priority")
)

// JobSpan creates a span for job-related operations
type JobSpan struct {
	span trace.Span
	ctx  context.Context
}

// StartJobSubmissionSpan starts a span for job submission
func (tp *TracerProvider) StartJobSubmissionSpan(ctx context.Context, jobID, jobName, user string) (*JobSpan, context.Context) {
	ctx, span := tp.tracer.Start(ctx, "job.submit",
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(
			AttrJobID.String(jobID),
			AttrJobName.String(jobName),
			AttrJobUser.String(user),
		),
	)

	return &JobSpan{span: span, ctx: ctx}, ctx
}

// StartParsingSpan starts a span for script parsing
func (tp *TracerProvider) StartParsingSpan(ctx context.Context, schedulerType string) (*JobSpan, context.Context) {
	ctx, span := tp.tracer.Start(ctx, "job.parse",
		trace.WithAttributes(
			AttrScheduler.String(schedulerType),
		),
	)

	return &JobSpan{span: span, ctx: ctx}, ctx
}

// StartTranslationSpan starts a span for job translation
func (tp *TracerProvider) StartTranslationSpan(ctx context.Context, workloadType, framework string) (*JobSpan, context.Context) {
	ctx, span := tp.tracer.Start(ctx, "job.translate",
		trace.WithAttributes(
			AttrWorkloadType.String(workloadType),
			AttrFramework.String(framework),
		),
	)

	return &JobSpan{span: span, ctx: ctx}, ctx
}

// StartSchedulingSpan starts a span for scheduling decisions
func (tp *TracerProvider) StartSchedulingSpan(ctx context.Context, backend string) (*JobSpan, context.Context) {
	ctx, span := tp.tracer.Start(ctx, "job.schedule",
		trace.WithAttributes(
			AttrBackend.String(backend),
		),
	)

	return &JobSpan{span: span, ctx: ctx}, ctx
}

// StartClusterDeploySpan starts a span for cluster deployment
func (tp *TracerProvider) StartClusterDeploySpan(ctx context.Context, clusterID, provider, region string) (*JobSpan, context.Context) {
	ctx, span := tp.tracer.Start(ctx, "job.deploy",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			AttrClusterID.String(clusterID),
			AttrProvider.String(provider),
			AttrRegion.String(region),
		),
	)

	return &JobSpan{span: span, ctx: ctx}, ctx
}

// SetJobAttributes sets job-specific attributes on the span
func (js *JobSpan) SetJobAttributes(gpus, nodes int, workloadType, queue string, priority int) {
	js.span.SetAttributes(
		AttrGPUCount.Int(gpus),
		AttrNodeCount.Int(nodes),
		AttrWorkloadType.String(workloadType),
		AttrQueueName.String(queue),
		AttrPriority.Int(priority),
	)
}

// SetClusterAttributes sets cluster-specific attributes on the span
func (js *JobSpan) SetClusterAttributes(clusterID, clusterName, backend string) {
	js.span.SetAttributes(
		AttrClusterID.String(clusterID),
		AttrClusterName.String(clusterName),
		AttrBackend.String(backend),
	)
}

// RecordError records an error on the span
func (js *JobSpan) RecordError(err error, description string) {
	js.span.RecordError(err)
	js.span.SetStatus(codes.Error, description)
}

// SetSuccess marks the span as successful
func (js *JobSpan) SetSuccess(message string) {
	js.span.SetStatus(codes.Ok, message)
}

// AddEvent adds an event to the span
func (js *JobSpan) AddEvent(name string, attrs ...attribute.KeyValue) {
	js.span.AddEvent(name, trace.WithAttributes(attrs...))
}

// End ends the span
func (js *JobSpan) End() {
	js.span.End()
}

// Context returns the span's context
func (js *JobSpan) Context() context.Context {
	return js.ctx
}

// TraceID returns the trace ID as a string
func (js *JobSpan) TraceID() string {
	return js.span.SpanContext().TraceID().String()
}

// SpanID returns the span ID as a string
func (js *JobSpan) SpanID() string {
	return js.span.SpanContext().SpanID().String()
}

// TracingMiddleware provides HTTP middleware for tracing
type TracingMiddleware struct {
	tracer trace.Tracer
}

// NewTracingMiddleware creates a new tracing middleware
func NewTracingMiddleware(tp *TracerProvider) *TracingMiddleware {
	return &TracingMiddleware{tracer: tp.tracer}
}

// ExtractTraceContext extracts trace context from a map (e.g., event metadata)
func ExtractTraceContext(ctx context.Context, carrier map[string]string) context.Context {
	propagator := otel.GetTextMapPropagator()
	return propagator.Extract(ctx, propagation.MapCarrier(carrier))
}

// InjectTraceContext injects trace context into a map
func InjectTraceContext(ctx context.Context, carrier map[string]string) {
	propagator := otel.GetTextMapPropagator()
	propagator.Inject(ctx, propagation.MapCarrier(carrier))
}

// MeasureDuration is a helper to measure operation duration
func MeasureDuration(span trace.Span, operation string) func() {
	start := time.Now()
	return func() {
		duration := time.Since(start)
		span.AddEvent(operation+" completed", trace.WithAttributes(
			attribute.Int64("duration_ms", duration.Milliseconds()),
		))
	}
}
