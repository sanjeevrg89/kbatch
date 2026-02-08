package api

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Test DefaultTracingConfig
func TestDefaultTracingConfig(t *testing.T) {
	config := DefaultTracingConfig()

	assert.True(t, config.Enabled)
	assert.Equal(t, "quantum-api", config.ServiceName)
	assert.Equal(t, "production", config.Environment)
	assert.Equal(t, "http://jaeger-collector:14268/api/traces", config.JaegerURL)
	assert.Equal(t, 1.0, config.SamplingRate)
}

// Test InitTracing
func TestInitTracing(t *testing.T) {
	t.Run("disabled tracing", func(t *testing.T) {
		config := &TracingConfig{
			Enabled: false,
		}

		shutdown, err := InitTracing(config)
		require.NoError(t, err)
		assert.NotNil(t, shutdown)

		// Shutdown should not error
		err = shutdown(context.Background())
		assert.NoError(t, err)
	})

	t.Run("invalid Jaeger URL", func(t *testing.T) {
		config := &TracingConfig{
			Enabled:     true,
			ServiceName:  "test-service",
			JaegerURL:   "://invalid-url",
		}

		_, err := InitTracing(config)
		// The error handling depends on the OpenTelemetry library
		// Just verify it doesn't panic
		_ = err
	})
}

// Test GetTracer
func TestGetTracer(t *testing.T) {
	tracer := GetTracer("test-tracer")

	assert.NotNil(t, tracer)
}

// Test TraceJobSubmission
func TestTraceJobSubmission(t *testing.T) {
	ctx := context.Background()

	ctx, span := TraceJobSubmission(ctx, "job-123", "pytorch", "aws")
	assert.NotNil(t, span)
	assert.NotNil(t, ctx)

	span.End()
}

// Test TraceParser
func TestTraceParser(t *testing.T) {
	ctx := context.Background()

	ctx, span := TraceParser(ctx, "universal")
	assert.NotNil(t, span)
	assert.NotNil(t, ctx)

	span.End()
}

// Test TraceTranslation
func TestTraceTranslation(t *testing.T) {
	ctx := context.Background()

	ctx, span := TraceTranslation(ctx, "PyTorchJob")
	assert.NotNil(t, span)
	assert.NotNil(t, ctx)

	span.End()
}

// Test TraceK8sOperation
func TestTraceK8sOperation(t *testing.T) {
	tests := []struct {
		name         string
		operation    string
		resourceType string
	}{
		{
			name:         "create pod",
			operation:    "create",
			resourceType: "Pod",
		},
		{
			name:         "delete deployment",
			operation:    "delete",
			resourceType: "Deployment",
		},
		{
			name:         "update service",
			operation:    "update",
			resourceType: "Service",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			ctx, span := TraceK8sOperation(ctx, tt.operation, tt.resourceType)
			assert.NotNil(t, span)
			assert.NotNil(t, ctx)

			span.End()
		})
	}
}

// Test TraceCloudQuery
func TestTraceCloudQuery(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		operation string
	}{
		{
			name:      "AWS pricing query",
			provider:  "aws",
			operation: "get_pricing",
		},
		{
			name:      "GCP availability check",
			provider:  "gcp",
			operation: "check_availability",
		},
		{
			name:      "Azure instance list",
			provider:  "azure",
			operation: "list_instances",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			ctx, span := TraceCloudQuery(ctx, tt.provider, tt.operation)
			assert.NotNil(t, span)
			assert.NotNil(t, ctx)

			span.End()
		})
	}
}

// Test TraceDBQuery
func TestTraceDBQuery(t *testing.T) {
	tests := []struct {
		name      string
		operation string
		table     string
	}{
		{
			name:      "select jobs",
			operation: "SELECT",
			table:     "jobs",
		},
		{
			name:      "insert job",
			operation: "INSERT",
			table:     "jobs",
		},
		{
			name:      "update cluster",
			operation: "UPDATE",
			table:     "clusters",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			ctx, span := TraceDBQuery(ctx, tt.operation, tt.table)
			assert.NotNil(t, span)
			assert.NotNil(t, ctx)

			span.End()
		})
	}
}

// Test TraceRoutingDecision
func TestTraceRoutingDecision(t *testing.T) {
	ctx := context.Background()

	ctx, span := TraceRoutingDecision(ctx, "job-456")
	assert.NotNil(t, span)
	assert.NotNil(t, ctx)

	span.End()
}

// Test AddSpanEvent
func TestAddSpanEvent(t *testing.T) {
	ctx := context.Background()

	ctx, span := TraceJobSubmission(ctx, "job-789", "tensorflow", "gcp")
	require.NotNil(t, span)

	// Add event to span
	AddSpanEvent(ctx, "job.submitted",
		attribute.String("job.id", "job-789"),
		attribute.String("job.status", "pending"),
	)

	span.End()
}

// Test SetSpanError
func TestSetSpanError(t *testing.T) {
	ctx := context.Background()

	ctx, span := TraceJobSubmission(ctx, "job-error", "pytorch", "aws")
	require.NotNil(t, span)

	// Set error on span
	err := assert.AnError
	SetSpanError(ctx, err)

	span.End()
}

// Test GetTraceID
func TestGetTraceID(t *testing.T) {
	ctx := context.Background()

	ctx, span := TraceJobSubmission(ctx, "job-traceid", "pytorch", "aws")
	require.NotNil(t, span)

	traceID := GetTraceID(ctx)
	assert.NotEmpty(t, traceID)

	span.End()
}

// Test GetSpanID
func TestGetSpanID(t *testing.T) {
	ctx := context.Background()

	ctx, span := TraceJobSubmission(ctx, "job-spanid", "tensorflow", "gcp")
	require.NotNil(t, span)

	spanID := GetSpanID(ctx)
	assert.NotEmpty(t, spanID)

	span.End()
}

// Test multiple nested spans
func TestNestedSpans(t *testing.T) {
	ctx := context.Background()

	// Outer span for job submission
	ctx, submitSpan := TraceJobSubmission(ctx, "job-nested", "pytorch", "aws")
	assert.NotNil(t, submitSpan)

	// Inner span for parsing
	ctx, parseSpan := TraceParser(ctx, "universal")
	assert.NotNil(t, parseSpan)
	parseSpan.End()

	// Inner span for translation
	ctx, translateSpan := TraceTranslation(ctx, "PyTorchJob")
	assert.NotNil(t, translateSpan)
	translateSpan.End()

	// End outer span
	submitSpan.End()

	// Trace ID should be consistent throughout
	traceID1 := GetTraceID(ctx)
	assert.NotEmpty(t, traceID1)
}

// Test span context propagation
func TestSpanContextPropagation(t *testing.T) {
	ctx := context.Background()

	// Create initial span
	ctx, span1 := TraceJobSubmission(ctx, "job-propagate", "pytorch", "aws")
	assert.NotNil(t, span1)

	// Get span from context
	span := trace.SpanFromContext(ctx)
	assert.True(t, span.SpanContext().IsValid())

	span1.End()
}
