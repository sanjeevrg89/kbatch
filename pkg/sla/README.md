# QuantumHPC SLA (Service Level Agreement) System

A comprehensive SLA monitoring and compliance system for the QuantumHPC scheduler with real-time metrics, alerting, and reporting capabilities.

## Features

### Core Capabilities

- **Real-time SLO Monitoring**: Track Service Level Objectives with configurable measurement windows
- **Multi-Metric Support**: Latency, availability, success rate, error rate, throughput, queue depth
- **Flexible Alerting**: PagerDuty, Slack, and email integrations with escalation policies
- **Comprehensive Reporting**: Daily, weekly, and monthly reports in JSON, CSV, and Prometheus formats
- **Dashboard Integration**: Grafana dashboards and Prometheus metrics export
- **Historical Analysis**: Trend analysis and compliance tracking over time

### Service Level Objectives (SLOs)

The system monitors the following SLOs out of the box:

1. **Job Submission Latency**: p99 < 100ms
   - Actual performance: ~5ms (massive headroom)
   - Measurement window: 24 hours (rolling)

2. **Job Success Rate**: 99.9% monthly
   - Tracks successful vs failed job completions
   - Measurement window: 30 days (rolling)

3. **Scheduler Uptime**: 99.95% monthly
   - Tracks scheduler availability
   - Measurement window: 30 days (rolling)

4. **API Availability**: 99.9% monthly
   - Tracks API endpoint availability
   - Measurement window: 30 days (rolling)

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                     SLA Monitor                             │
│  ┌──────────────────────────────────────────────────────┐  │
│  │              Metrics Recorder                         │  │
│  │  • Latency measurements                               │  │
│  │  • Job outcomes (success/failure)                     │  │
│  │  • Availability tracking                              │  │
│  │  • Throughput metrics                                 │  │
│  └──────────────────────────────────────────────────────┘  │
│                           ↓                                 │
│  ┌──────────────────────────────────────────────────────┐  │
│  │              SLO Evaluator                            │  │
│  │  • Real-time compliance calculation                   │  │
│  │  • Breach detection                                   │  │
│  │  • Trend analysis                                     │  │
│  └──────────────────────────────────────────────────────┘  │
│                           ↓                                 │
│  ┌──────────────────────────────────────────────────────┐  │
│  │              Alerting Engine                          │  │
│  │  • PagerDuty integration                              │  │
│  │  • Slack notifications                                │  │
│  │  • Email alerts                                       │  │
│  │  • Escalation policies                                │  │
│  └──────────────────────────────────────────────────────┘  │
│                           ↓                                 │
│  ┌──────────────────────────────────────────────────────┐  │
│  │              Reporting Engine                          │  │
│  │  • Daily/Weekly/Monthly reports                       │  │
│  │  • JSON/CSV/Prometheus export                         │  │
│  │  • Credit calculation                                 │  │
│  └──────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────┘
```

## Installation

### Kubernetes Deployment

```bash
# Deploy SLA monitoring stack
kubectl apply -f k8s/sla/deployment.yaml
kubectl apply -f k8s/sla/servicemonitor.yaml
kubectl apply -f k8s/sla/grafana-dashboard.yaml
kubectl apply -f k8s/sla/alertmanager.yaml
```

### Local Development

```bash
# Install dependencies
go get github.com/quantum/quantum/pkg/sla

# Run the example
cd examples/sla
go run main.go
```

## Usage

### Basic Monitoring

```go
package main

import (
    "context"
    "log"
    "time"

    "github.com/quantum/quantum/pkg/sla"
    "go.uber.org/zap"
)

func main() {
    // Create logger
    logger, _ := zap.NewProduction()

    // Get default SLA definition
    slaDefinition := sla.DefaultSLADefinition()

    // Create monitor
    monitor, err := sla.NewMonitor(&sla.MonitorConfig{
        SLA:           slaDefinition,
        CheckInterval: 30 * time.Second,
        Logger:        logger,
    })
    if err != nil {
        log.Fatal(err)
    }
    defer monitor.Close()

    // Start monitoring
    ctx := context.Background()
    if err := monitor.Start(ctx); err != nil {
        log.Fatal(err)
    }

    // Get current status
    status := monitor.GetCurrentStatus()
    for _, sloStatus := range status {
        log.Printf("%s: %.2f%% compliant", sloStatus.SLOName, sloStatus.CompliancePercent)
    }
}
```

### Recording Metrics

```go
import "github.com/quantum/quantum/pkg/sla"

// Record job submission latency
recorder.RecordLatency(ctx, 5*time.Millisecond, "submit_job", map[string]string{
    "user": "john",
    "partition": "gpu-queue",
})

// Record job outcome
recorder.RecordJobOutcome(ctx, "job-123", true, "", map[string]string{
    "partition": "gpu-queue",
    "qos": "normal",
})

// Record scheduler availability
recorder.RecordAvailability(ctx, "scheduler", true, nil)

// Record throughput
recorder.RecordThroughput(ctx, "submit_job", 1000, 10*time.Second, nil)
```

### Generating Reports

```go
import "github.com/quantum/quantum/pkg/sla"

reporter := sla.NewReporter(&sla.ReporterConfig{
    Recorder: recorder,
    Logger:   logger,
})

// Generate daily report
dailyReport, err := reporter.GenerateDailyReport(ctx, slaDefinition)

// Export to different formats
jsonData, _ := reporter.ExportJSON(dailyReport)
csvData, _ := reporter.ExportCSV(dailyReport)
promData, _ := reporter.ExportPrometheus(dailyReport)
```

### Alerting

```go
import "github.com/quantum/quantum/pkg/sla"

// Create alerter with integrations
alerter := sla.NewAlerter(&sla.AlerterConfig{
    PagerDutyIntegrationKey: "your-key",
    SlackWebhookURL:         "https://hooks.slack.com/...",
    EmailSMTPHost:           "smtp.example.com",
    EmailUsername:           "alerts@example.com",
    EmailPassword:           "password",
    EmailFrom:               "alertmanager@example.com",
    Logger:                  logger,
})

// Send alert
alert := &sla.Alert{
    AlertID:      "alert-1",
    SLOId:        "job-submission-latency",
    SLOName:      "Job Submission Latency",
    Level:        sla.BreachCritical,
    Status:       sla.StatusBreaching,
    CurrentValue: 150,
    TargetValue:  100,
    Timestamp:    time.Now(),
    Description:  "Job submission latency exceeds target",
}

alerter.SendAlert(ctx, alert)
```

### Escalation Policies

```go
import "github.com/quantum/quantum/pkg/sla"

// Create escalation manager
escalationMgr := sla.NewEscalationManager(alerter, logger)

// Add default escalation policy
escalationMgr.AddPolicy(sla.DefaultEscalationPolicy())

// Check for escalations
escalationMgr.CheckEscalation(ctx, alert)
```

## Configuration

### SLA Definition

```go
slaDefinition := &sla.SLADefinition{
    Name:        "custom-sla",
    Description: "Custom Service Level Agreement",
    Version:     "1.0.0",
    Objectives: []sla.SLO{
        {
            ID:          "custom-metric",
            Name:        "Custom Metric",
            MetricType:  sla.MetricLatency,
            Target:      50,
            TargetUnit:  "ms",
            MeasurementWindow: sla.MeasurementWindow{
                Duration: 1 * time.Hour,
                Rolling:  true,
            },
            Threshold:     75,
            ThresholdType: sla.ThresholdAbove,
            Enabled:       true,
            Weight:        0.5,
        },
    },
    Penalties: []sla.SLAPenalty{
        {
            ID:              "credit-minor",
            SLOId:           "*",
            BreachLevel:     sla.BreachMinor,
            CreditPercentage: 5.0,
            Action:          sla.PenaltyCredit,
        },
    },
}
```

### Monitor Configuration

```go
cfg := &sla.MonitorConfig{
    SLA:           slaDefinition,
    RedisAddr:     "localhost:6379",
    RedisPassword: "",
    RedisDB:       0,
    CheckInterval: 30 * time.Second,
    Logger:        logger,
}
```

## API Endpoints

The SLA monitor exposes HTTP endpoints for querying metrics:

- `GET /health` - Health check
- `GET /metrics` - Prometheus metrics
- `GET /api/v1/sla/status` - Current SLO statuses
- `GET /api/v1/sla/summary` - SLA summary
- `GET /api/v1/sla/metrics` - Raw metrics
- `GET /api/v1/sla/report?period=daily&format=json` - Generate report
- `GET /api/v1/grafana/dashboard` - Grafana dashboard JSON

## Prometheus Metrics

The system exports the following Prometheus metrics:

```
# SLO compliance percentage
quantumhpc_sla_compliance_percent{slo_id, slo_name, window}

# Current SLO metric value
quantumhpc_sla_current_value{slo_id, slo_name, window, unit}

# SLO breach indicator
quantumhpc_sla_breaches_total{slo_id, slo_name, window, level}

# Job submission latency
quantumhpc_job_submission_latency_milliseconds{operation}

# Job success/failure counts
quantumhpc_job_success_total{partition, qos}
quantumhpc_job_failure_total{partition, qos, reason}

# Scheduler uptime
quantumhpc_scheduler_uptime_seconds

# API availability
quantumhpc_api_available

# Queue depth
quantumhpc_queue_depth{partition}
```

## Grafana Dashboard

Import the provided Grafana dashboard from `k8s/sla/grafana-dashboard.yaml` or access it via:

```bash
curl http://sla-monitor:9090/api/v1/grafana/dashboard | jq .
```

## Testing

Run the comprehensive test suite:

```bash
# Run all tests
go test ./pkg/sla/... -v

# Run specific test
go test ./pkg/sla -run TestMonitorEvaluateSLOs -v

# Run with coverage
go test ./pkg/sla/... -cover -coverprofile=coverage.out
go tool cover -html=coverage.out

# Run benchmarks
go test ./pkg/sla/... -bench=. -benchmem
```

## Performance

The SLA system is designed for high-performance environments:

- **Throughput**: >10,000 metrics/second
- **Latency**: <5ms p99 for metric recording
- **Memory**: <100MB for 100K metrics in memory
- **Storage**: Redis for persistence, in-memory fallback

## License

Copyright 2024 QuantumHPC

## Support

For issues, questions, or contributions, please visit:
- GitHub: https://github.com/quantum/quantum
- Documentation: https://docs.quantumhpc.example.com
- Slack: #quantumhpc-sla
