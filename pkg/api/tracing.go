package api

import (
	"context"
	"fmt"
	"net/http"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/jaeger"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.17.0"
	"go.opentelemetry.io/otel/trace"
)

// TracingConfig holds configuration for distributed tracing
type TracingConfig struct {
	Enabled      bool
	ServiceName  string
	Environment  string
	JaegerURL    string
	SamplingRate float64
}

// DefaultTracingConfig returns default tracing configuration
func DefaultTracingConfig() *TracingConfig {
	return &TracingConfig{
		Enabled:      true,
		ServiceName:  "quantum-api",
		Environment:  "production",
		JaegerURL:    "http://jaeger-collector:14268/api/traces",
		SamplingRate: 1.0, // 100% sampling for production (adjust based on load)
	}
}

// InitTracing initializes OpenTelemetry tracing with Jaeger
func InitTracing(config *TracingConfig) (func(context.Context) error, error) {
	if !config.Enabled {
		return func(context.Context) error { return nil }, nil
	}

	// Create Jaeger exporter
	exp, err := jaeger.New(
		jaeger.WithCollectorEndpoint(jaeger.WithEndpoint(config.JaegerURL)),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create Jaeger exporter: %w", err)
	}

	// Create resource with service information
	res, err := resource.New(
		context.Background(),
		resource.WithAttributes(
			semconv.ServiceName(config.ServiceName),
			semconv.DeploymentEnvironment(config.Environment),
			attribute.String("version", "1.0.0"),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// Create trace provider
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.TraceIDRatioBased(config.SamplingRate)),
	)

	// Register global trace provider
	otel.SetTracerProvider(tp)

	// Set global propagator to tracecontext (W3C Trace Context)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	// Return cleanup function
	return tp.Shutdown, nil
}

// GetTracer returns a tracer instance
func GetTracer(name string) trace.Tracer {
	return otel.Tracer(name)
}

// tracingMiddleware adds distributed tracing to HTTP requests
func (s *Server) tracingMiddleware(next http.Handler) http.Handler {
	tracer := GetTracer("quantum-api")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract trace context from headers
		ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))

		// Start span
		ctx, span := tracer.Start(ctx, fmt.Sprintf("%s %s", r.Method, r.URL.Path),
			trace.WithAttributes(
				semconv.HTTPMethod(r.Method),
				semconv.HTTPTarget(r.URL.Path),
				semconv.HTTPScheme(r.URL.Scheme),
				attribute.String("http.host", r.Host),
				semconv.HTTPUserAgent(r.UserAgent()),
				semconv.HTTPClientIP(getClientIP(r)),
			),
		)
		defer span.End()

		// Add trace ID to response headers
		w.Header().Set("X-Trace-ID", span.SpanContext().TraceID().String())

		// Wrap response writer to capture status code
		wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		// Process request
		next.ServeHTTP(wrapped, r.WithContext(ctx))

		// Add status code to span
		span.SetAttributes(
			semconv.HTTPStatusCode(wrapped.statusCode),
		)

		// Mark span as error if status >= 500
		if wrapped.statusCode >= 500 {
			span.RecordError(fmt.Errorf("HTTP %d", wrapped.statusCode))
		}
	})
}

// TraceJobSubmission creates a trace span for job submission
func TraceJobSubmission(ctx context.Context, jobID, framework, cloud string) (context.Context, trace.Span) {
	tracer := GetTracer("quantum-jobs")
	return tracer.Start(ctx, "job.submit",
		trace.WithAttributes(
			attribute.String("job.id", jobID),
			attribute.String("job.framework", framework),
			attribute.String("job.cloud", cloud),
		),
	)
}

// TraceParser creates a trace span for script parsing
func TraceParser(ctx context.Context, parserType string) (context.Context, trace.Span) {
	tracer := GetTracer("quantum-parser")
	return tracer.Start(ctx, "parser.parse",
		trace.WithAttributes(
			attribute.String("parser.type", parserType),
		),
	)
}

// TraceTranslation creates a trace span for translation
func TraceTranslation(ctx context.Context, workloadType string) (context.Context, trace.Span) {
	tracer := GetTracer("quantum-translator")
	return tracer.Start(ctx, "translator.translate",
		trace.WithAttributes(
			attribute.String("translator.workload_type", workloadType),
		),
	)
}

// TraceK8sOperation creates a trace span for Kubernetes operations
func TraceK8sOperation(ctx context.Context, operation, resourceType string) (context.Context, trace.Span) {
	tracer := GetTracer("quantum-k8s")
	return tracer.Start(ctx, fmt.Sprintf("k8s.%s", operation),
		trace.WithAttributes(
			attribute.String("k8s.operation", operation),
			attribute.String("k8s.resource_type", resourceType),
		),
	)
}

// TraceCloudQuery creates a trace span for cloud provider queries
func TraceCloudQuery(ctx context.Context, provider, operation string) (context.Context, trace.Span) {
	tracer := GetTracer("quantum-cloud")
	return tracer.Start(ctx, fmt.Sprintf("cloud.%s", operation),
		trace.WithAttributes(
			attribute.String("cloud.provider", provider),
			attribute.String("cloud.operation", operation),
		),
	)
}

// TraceDBQuery creates a trace span for database queries
func TraceDBQuery(ctx context.Context, operation, table string) (context.Context, trace.Span) {
	tracer := GetTracer("quantum-db")
	return tracer.Start(ctx, fmt.Sprintf("db.%s", operation),
		trace.WithAttributes(
			attribute.String("db.operation", operation),
			attribute.String("db.table", table),
			attribute.String("db.system", "postgresql"),
		),
	)
}

// TraceRoutingDecision creates a trace span for routing decisions
func TraceRoutingDecision(ctx context.Context, jobID string) (context.Context, trace.Span) {
	tracer := GetTracer("quantum-router")
	return tracer.Start(ctx, "router.decide",
		trace.WithAttributes(
			attribute.String("job.id", jobID),
		),
	)
}

// AddSpanEvent adds an event to the current span
func AddSpanEvent(ctx context.Context, name string, attrs ...attribute.KeyValue) {
	span := trace.SpanFromContext(ctx)
	span.AddEvent(name, trace.WithAttributes(attrs...))
}

// SetSpanError marks the current span as error
func SetSpanError(ctx context.Context, err error) {
	span := trace.SpanFromContext(ctx)
	span.RecordError(err)
}

// GetTraceID extracts trace ID from context
func GetTraceID(ctx context.Context) string {
	span := trace.SpanFromContext(ctx)
	return span.SpanContext().TraceID().String()
}

// GetSpanID extracts span ID from context
func GetSpanID(ctx context.Context) string {
	span := trace.SpanFromContext(ctx)
	return span.SpanContext().SpanID().String()
}
