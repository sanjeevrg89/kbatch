#!/usr/bin/env python3
"""
Job monitoring example for QuantumHPC SDK.

This example shows how to monitor running jobs in real-time,
track metrics, and implement custom alerting logic.
"""

import time
from datetime import datetime
from typing import List
from quantumhpc import QuantumClient, Job, JobStatus


class JobMonitor:
    """Monitor jobs with custom callbacks and alerts."""

    def __init__(self, client: QuantumClient):
        self.client = client
        self.alerts_triggered = []

    def monitor_job(
        self,
        job_id: str,
        poll_interval: int = 10,
        cost_threshold: float = None,
        duration_threshold: int = None,
    ):
        """
        Monitor a single job with real-time updates and alerts.

        Args:
            job_id: Job ID to monitor
            poll_interval: How often to poll (seconds)
            cost_threshold: Alert if cost exceeds this value
            duration_threshold: Alert if duration exceeds this value (seconds)
        """

        print(f"Monitoring job: {job_id}")
        print(f"Cost threshold: ${cost_threshold}" if cost_threshold else "No cost limit")
        print(f"Duration threshold: {duration_threshold}s" if duration_threshold else "No time limit")
        print()
        print("-" * 80)
        print()

        start_time = time.time()

        while True:
            job = self.client.get(job_id)

            # Print status update
            self._print_status(job, start_time)

            # Check alerts
            if cost_threshold and job.cost and job.cost > cost_threshold:
                self._alert(f"Cost threshold exceeded: ${job.cost:.2f} > ${cost_threshold:.2f}")

            if duration_threshold and job.duration and job.duration > duration_threshold:
                self._alert(f"Duration threshold exceeded: {job.duration:.0f}s > {duration_threshold}s")

            # Check if complete
            if job.is_complete:
                print()
                print("-" * 80)
                print()
                self._print_summary(job)
                break

            time.sleep(poll_interval)

    def _print_status(self, job: Job, start_time: float):
        """Print job status line."""

        elapsed = time.time() - start_time
        timestamp = datetime.now().strftime("%H:%M:%S")

        status_line = f"[{timestamp}] Status: {job.status.value:<10}"

        if job.cloud:
            status_line += f" | Cloud: {job.cloud.value:<8}"

        if job.cost:
            status_line += f" | Cost: ${job.cost:>6.2f}"

        if job.duration:
            duration_min = job.duration / 60
            status_line += f" | Duration: {duration_min:>5.1f}m"

        if job.metrics.estimated_remaining_seconds:
            eta_min = job.metrics.estimated_remaining_seconds / 60
            status_line += f" | ETA: {eta_min:>5.1f}m"

        if job.metrics.gpu_utilization_percent:
            status_line += f" | GPU: {job.metrics.gpu_utilization_percent:>4.0f}%"

        print(status_line)

    def _print_summary(self, job: Job):
        """Print job completion summary."""

        print("Job Completed!")
        print()
        print(f"Final Status: {job.status.value}")
        print(f"Cloud: {job.cloud}")
        print(f"Region: {job.region}")
        print()
        print(f"Duration: {job.duration/60:.1f} minutes")
        print(f"Total Cost: ${job.cost:.2f}")
        print(f"Cost per GPU-hour: ${job.metrics.cost_per_gpu_hour:.2f}")
        print()

        if job.metrics.gpu_utilization_percent:
            print(f"Average GPU utilization: {job.metrics.gpu_utilization_percent:.1f}%")
            print()

        if job.is_successful:
            print("✓ Job completed successfully!")
        else:
            print("✗ Job failed")
            print(f"Reason: {job.reason}")
            print(f"Exit code: {job.exit_code}")

        if self.alerts_triggered:
            print()
            print(f"Alerts triggered: {len(self.alerts_triggered)}")
            for alert in self.alerts_triggered:
                print(f"  - {alert}")

    def _alert(self, message: str):
        """Trigger an alert."""
        if message not in self.alerts_triggered:
            timestamp = datetime.now().strftime("%H:%M:%S")
            print()
            print(f"⚠️  ALERT [{timestamp}]: {message}")
            print()
            self.alerts_triggered.append(message)

    def monitor_multiple(
        self,
        job_ids: List[str],
        poll_interval: int = 30,
    ):
        """Monitor multiple jobs with aggregated view."""

        print(f"Monitoring {len(job_ids)} jobs...")
        print()

        start_time = time.time()

        while True:
            # Fetch all jobs
            jobs = [self.client.get(job_id) for job_id in job_ids]

            # Print header
            elapsed = time.time() - start_time
            timestamp = datetime.now().strftime("%H:%M:%S")

            print(f"\n[{timestamp}] Elapsed: {elapsed/60:.1f}m")
            print("-" * 80)

            # Count by status
            by_status = {}
            for job in jobs:
                status = job.status.value
                by_status[status] = by_status.get(status, 0) + 1

            # Print status summary
            print("Status:")
            for status, count in sorted(by_status.items()):
                print(f"  {status:<12}: {count:>3}")

            # Calculate totals
            total_cost = sum(j.cost for j in jobs if j.cost)
            completed = sum(1 for j in jobs if j.is_complete)
            successful = sum(1 for j in jobs if j.is_successful)

            print()
            print(f"Progress: {completed}/{len(jobs)} completed ({completed/len(jobs)*100:.1f}%)")
            print(f"Success rate: {successful}/{completed} ({successful/max(completed,1)*100:.1f}%)" if completed > 0 else "Success rate: N/A")
            print(f"Total cost: ${total_cost:.2f}")

            # Check if all complete
            if completed == len(jobs):
                print()
                print("✓ All jobs completed!")
                break

            time.sleep(poll_interval)

    def stream_logs(self, job_id: str, filter_pattern: str = None):
        """Stream logs with optional filtering."""

        print(f"Streaming logs for job: {job_id}")
        if filter_pattern:
            print(f"Filter: {filter_pattern}")
        print()
        print("-" * 80)
        print()

        for line in self.client.logs(job_id, follow=True):
            # Apply filter if specified
            if filter_pattern and filter_pattern not in line:
                continue

            timestamp = datetime.now().strftime("%H:%M:%S.%f")[:-3]
            print(f"[{timestamp}] {line}")


def main():
    """Run monitoring examples."""

    print("=" * 80)
    print("QuantumHPC SDK - Job Monitoring")
    print("=" * 80)
    print()

    # Initialize client
    client = QuantumClient()

    # Submit a job to monitor
    print("Submitting test job...")
    job = client.submit(
        script="train.sh",
        name="monitored-job",
        gpus=8,
    )
    print(f"✓ Job submitted: {job.id}")
    print()

    # Create monitor
    monitor = JobMonitor(client)

    # Monitor with alerts
    monitor.monitor_job(
        job_id=job.id,
        poll_interval=10,
        cost_threshold=50.0,  # Alert if cost > $50
        duration_threshold=3600,  # Alert if duration > 1 hour
    )


def example_multi_job_monitoring():
    """Example: Monitor multiple jobs at once."""

    client = QuantumClient()
    monitor = JobMonitor(client)

    # Submit multiple jobs
    print("Submitting 5 jobs...")
    jobs = []
    for i in range(5):
        job = client.submit(
            script=f"job_{i}.sh",
            gpus=8,
        )
        jobs.append(job)
        print(f"✓ Job {i}: {job.id}")

    print()

    # Monitor all jobs
    job_ids = [j.id for j in jobs]
    monitor.monitor_multiple(job_ids, poll_interval=30)


def example_log_streaming():
    """Example: Stream logs with filtering."""

    client = QuantumClient()
    monitor = JobMonitor(client)

    # Submit job
    job = client.submit(script="train.sh", gpus=8)
    print(f"Job submitted: {job.id}")
    print()

    # Stream logs filtered by pattern
    monitor.stream_logs(
        job_id=job.id,
        filter_pattern="loss",  # Only show lines containing "loss"
    )


def example_dashboard_view():
    """Example: Create a dashboard view of all running jobs."""

    client = QuantumClient()

    print("QuantumHPC Dashboard")
    print("=" * 80)
    print()

    # Get all running jobs
    running_jobs = client.list(status=JobStatus.RUNNING)

    if not running_jobs.jobs:
        print("No running jobs")
        return

    # Print table header
    print(f"{'Job ID':<15} {'Name':<20} {'GPUs':<6} {'Cloud':<8} {'Cost':<10} {'Duration':<10}")
    print("-" * 80)

    # Print each job
    for job in running_jobs.jobs:
        duration_str = f"{job.duration/60:.1f}m" if job.duration else "N/A"
        cost_str = f"${job.cost:.2f}" if job.cost else "N/A"
        cloud_str = job.cloud.value if job.cloud else "N/A"

        print(f"{job.id:<15} {job.name:<20} {job.gpus:<6} {cloud_str:<8} {cost_str:<10} {duration_str:<10}")

    # Print totals
    print("-" * 80)
    total_gpus = sum(j.gpus for j in running_jobs.jobs)
    total_cost = sum(j.cost for j in running_jobs.jobs if j.cost)
    print(f"Total: {len(running_jobs.jobs)} jobs | {total_gpus} GPUs | ${total_cost:.2f}")


if __name__ == "__main__":
    main()

    # Or run other examples:
    # example_multi_job_monitoring()
    # example_log_streaming()
    # example_dashboard_view()
