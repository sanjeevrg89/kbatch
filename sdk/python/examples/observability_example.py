"""
QuantumHPC Observability Examples
OpenObserve integration for logs, metrics, traces, and alerts
"""

import quantum
from quantum.observability import Alert, LogLevel
from datetime import datetime, timedelta

# ==============================================================================
# Example 1: Real-time Logs
# ==============================================================================

print("=" * 80)
print("Example 1: Streaming Logs")
print("=" * 80)

# Submit a job
job = quantum.submit("train.sh", accelerator="h100", count=8)
print(f"Job submitted: {job.id}")

# Get observability client
obs = job.observability()

# Stream logs in real-time
print("\nStreaming logs (press Ctrl+C to stop):")
print("-" * 80)

try:
    for log in obs.logs(follow=True, tail=10):
        print(log)
except KeyboardInterrupt:
    print("\nStopped streaming")

# Filter logs by level
print("\nError logs only:")
for log in obs.logs(tail=100, level=LogLevel.ERROR):
    print(f"[ERROR] {log.timestamp}: {log.message}")

# Search logs
print("\nLogs containing 'loss':")
for log in obs.logs(tail=100, search="loss"):
    print(f"{log.timestamp}: {log.message}")


# ==============================================================================
# Example 2: Real-time Metrics
# ==============================================================================

print("\n" + "=" * 80)
print("Example 2: Real-time Metrics")
print("=" * 80)

# Get current metrics
metrics = obs.metrics()

print(f"\n📊 Job Metrics:")
print(f"   Timestamp: {metrics.timestamp}")
print(f"\n   CPU:")
print(f"     Utilization: {metrics.cpu_utilization:.1f}%")
print(f"     Memory: {metrics.memory_used:.1f}/{metrics.memory_total:.1f} GB ({metrics.memory_utilization:.1f}%)")

print(f"\n   GPU:")
print(f"     Count: {metrics.gpu_count}")
print(f"     Utilization (avg): {metrics.gpu_utilization_avg:.1f}%")
print(f"     Memory (total): {metrics.gpu_memory_used_total:.1f}/{metrics.gpu_memory_total:.1f} GB")
print(f"     Memory Utilization (avg): {metrics.gpu_memory_utilization_avg:.1f}%")
print(f"     Max Temperature: {metrics.gpu_temperature_max:.1f}°C")
print(f"     Total Power: {metrics.gpu_power_usage_total:.1f}W")

if metrics.training_loss:
    print(f"\n   Training:")
    print(f"     Loss: {metrics.training_loss:.4f}")
    if metrics.training_accuracy:
        print(f"     Accuracy: {metrics.training_accuracy:.4f}")
    if metrics.samples_per_sec:
        print(f"     Throughput: {metrics.samples_per_sec:.1f} samples/sec")

print(f"\n   Network:")
print(f"     RX: {metrics.network_rx_bytes:.1f} MB ({metrics.network_rx_rate:.1f} MB/s)")
print(f"     TX: {metrics.network_tx_bytes:.1f} MB ({metrics.network_tx_rate:.1f} MB/s)")

# Per-GPU breakdown
if metrics.gpus:
    print(f"\n   Per-GPU Metrics:")
    for gpu in metrics.gpus:
        print(f"     GPU {gpu.gpu_id}:")
        print(f"       Utilization: {gpu.utilization:.1f}%")
        print(f"       Memory: {gpu.memory_used:.1f}/{gpu.memory_total:.1f} GB ({gpu.memory_utilization:.1f}%)")
        print(f"       Temperature: {gpu.temperature:.1f}°C")
        print(f"       Power: {gpu.power_usage:.1f}/{gpu.power_limit:.1f}W")
        print(f"       SM Clock: {gpu.sm_clock} MHz")
        print(f"       Memory Clock: {gpu.memory_clock} MHz")


# ==============================================================================
# Example 3: Metric History & Trends
# ==============================================================================

print("\n" + "=" * 80)
print("Example 3: Metric History")
print("=" * 80)

# Get GPU utilization over last hour
history = obs.metric_history(
    "gpu_utilization_avg",
    since=datetime.now() - timedelta(hours=1)
)

print(f"\nGPU Utilization (last hour):")
print("-" * 80)

for i, point in enumerate(history[-20:]):  # Last 20 points
    bar_length = int(point.value / 2)  # Scale to 50 chars
    bar = "█" * bar_length
    print(f"{point.timestamp.strftime('%H:%M:%S')} │ {bar} {point.value:.1f}%")

# Calculate statistics
if history:
    values = [p.value for p in history]
    avg = sum(values) / len(values)
    min_val = min(values)
    max_val = max(values)

    print(f"\nStatistics:")
    print(f"  Average: {avg:.1f}%")
    print(f"  Min: {min_val:.1f}%")
    print(f"  Max: {max_val:.1f}%")

# Get training loss history
loss_history = obs.metric_history(
    "training_loss",
    since=datetime.now() - timedelta(hours=1)
)

if loss_history:
    print(f"\n\nTraining Loss:")
    print("-" * 80)
    for point in loss_history[-10:]:  # Last 10 points
        print(f"{point.timestamp.strftime('%H:%M:%S')} │ {point.value:.4f}")


# ==============================================================================
# Example 4: Dashboard
# ==============================================================================

print("\n" + "=" * 80)
print("Example 4: Dashboard")
print("=" * 80)

# Get dashboard URL
dashboard_url = obs.dashboard_url()
print(f"\n📊 View job dashboard:")
print(f"   {dashboard_url}")

# Create custom dashboard
print(f"\nCreating custom dashboard...")
dashboard_id = obs.create_dashboard()
print(f"   Dashboard ID: {dashboard_id}")


# ==============================================================================
# Example 5: Alerts
# ==============================================================================

print("\n" + "=" * 80)
print("Example 5: Alerts")
print("=" * 80)

# Alert on low GPU utilization
print("\nCreating alert: Low GPU Utilization")
alert1 = Alert(
    name="Low GPU Utilization",
    condition="gpu_util < 50%",
    threshold=50.0,
    comparison="<",
    duration="5m",
    actions=["notify_slack", "notify_email"]
)
alert1_id = obs.create_alert(alert1)
print(f"   Alert ID: {alert1_id}")

# Alert on high GPU temperature
print("\nCreating alert: High GPU Temperature")
alert2 = Alert(
    name="High GPU Temperature",
    condition="gpu_temp > 85°C",
    threshold=85.0,
    comparison=">",
    duration="2m",
    actions=["notify_slack"]
)
alert2_id = obs.create_alert(alert2)
print(f"   Alert ID: {alert2_id}")

# Alert on training not converging
print("\nCreating alert: Training Loss Not Decreasing")
alert3 = Alert(
    name="Training Loss Not Decreasing",
    condition="training_loss > initial_loss",
    threshold=0.5,
    comparison=">",
    duration="30m",
    actions=["notify_email"]
)
alert3_id = obs.create_alert(alert3)
print(f"   Alert ID: {alert3_id}")

# List all alerts
print("\nAll alerts:")
alerts = obs.list_alerts()
for alert in alerts:
    status = "✓ Enabled" if alert.enabled else "✗ Disabled"
    print(f"   {status} {alert.name}: {alert.condition} for {alert.duration}")


# ==============================================================================
# Example 6: Distributed Traces
# ==============================================================================

print("\n" + "=" * 80)
print("Example 6: Distributed Traces")
print("=" * 80)

# Get traces for the job
traces = obs.traces(since=datetime.now() - timedelta(hours=1))

print(f"\nRecent traces:")
print("-" * 80)

for span in traces[:10]:  # First 10 spans
    indent = "  " * (span.parent_span_id is not None)
    status_icon = "✓" if span.status == "ok" else "✗"
    print(f"{indent}{status_icon} {span.operation_name} ({span.service_name})")
    print(f"{indent}   Duration: {span.duration.total_seconds():.3f}s")
    if span.tags:
        print(f"{indent}   Tags: {span.tags}")


# ==============================================================================
# Example 7: Monitoring Loop
# ==============================================================================

print("\n" + "=" * 80)
print("Example 7: Real-time Monitoring Loop")
print("=" * 80)

print("\nMonitoring job metrics (press Ctrl+C to stop):")
print("-" * 80)

import time

try:
    while True:
        metrics = obs.metrics(refresh=True)

        # Print one-line status
        print(f"\r[{datetime.now().strftime('%H:%M:%S')}] "
              f"GPU: {metrics.gpu_utilization_avg:5.1f}% | "
              f"Mem: {metrics.gpu_memory_utilization_avg:5.1f}% | "
              f"Temp: {metrics.gpu_temperature_max:5.1f}°C | "
              f"Power: {metrics.gpu_power_usage_total:6.1f}W",
              end='', flush=True)

        time.sleep(5)  # Update every 5 seconds

except KeyboardInterrupt:
    print("\n\nStopped monitoring")


# ==============================================================================
# Example 8: Complete Observability Workflow
# ==============================================================================

print("\n" + "=" * 80)
print("Example 8: Complete Workflow")
print("=" * 80)

print("\nComplete observability workflow:")
print("-" * 80)

# 1. Submit job
job = quantum.submit("train.sh", accelerator="h100", count=8)
print(f"✓ Job submitted: {job.id}")

# 2. Get observability client
obs = job.observability()
print(f"✓ Observability client ready")

# 3. Set up alerts
alert = Alert(
    name="Job Monitor",
    condition="gpu_util < 50%",
    threshold=50.0,
    comparison="<",
    duration="5m",
    actions=["notify_slack"]
)
obs.create_alert(alert)
print(f"✓ Alert configured")

# 4. Open dashboard
print(f"✓ Dashboard: {obs.dashboard_url()}")

# 5. Monitor in real-time
print(f"\n📊 Monitoring...")

# Stream logs and metrics in parallel
import threading

def stream_logs():
    for log in obs.logs(follow=True, level=LogLevel.WARNING):
        print(f"[LOG] {log}")

def monitor_metrics():
    while True:
        metrics = obs.metrics(refresh=True)
        if metrics.gpu_utilization_avg < 50:
            print(f"[ALERT] Low GPU utilization: {metrics.gpu_utilization_avg:.1f}%")
        time.sleep(30)

# Start monitoring threads
log_thread = threading.Thread(target=stream_logs, daemon=True)
metric_thread = threading.Thread(target=monitor_metrics, daemon=True)

log_thread.start()
metric_thread.start()

# Wait for job completion
status = job.wait()

print(f"\n✓ Job completed with status: {status}")

# 6. Final report
print(f"\n📈 Final Report:")
final_metrics = obs.metrics()
print(f"   Duration: {job.duration}")
print(f"   Avg GPU Utilization: {final_metrics.gpu_utilization_avg:.1f}%")
print(f"   Max Temperature: {final_metrics.gpu_temperature_max:.1f}°C")
print(f"   Total Cost: ${job.cost().billed:.2f}")


print("\n" + "=" * 80)
print("All Examples Complete!")
print("=" * 80)
print("\nKey Takeaways:")
print("1. job.observability() provides full OpenObserve integration")
print("2. Real-time logs, metrics, and traces")
print("3. Per-GPU breakdowns and training metrics")
print("4. Custom dashboards and alerts")
print("5. Metric history and trend analysis")
print("6. Distributed tracing for debugging")
