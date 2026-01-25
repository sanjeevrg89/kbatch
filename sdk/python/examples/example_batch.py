#!/usr/bin/env python3
"""
Batch job processing example for QuantumHPC SDK.

This example shows how to submit and process a batch of jobs
with different configurations, track their progress, and analyze results.
"""

import time
from typing import List
from quantumhpc import QuantumClient, Job, OptimizeFor, CloudProvider


class BatchJobRunner:
    """Helper class for running batch jobs."""

    def __init__(self, client: QuantumClient):
        self.client = client
        self.jobs: List[Job] = []

    def submit_hyperparameter_sweep(
        self,
        script_template: str,
        learning_rates: List[float],
        batch_sizes: List[int],
    ):
        """Submit a hyperparameter sweep."""

        print("Submitting hyperparameter sweep...")
        print(f"Learning rates: {learning_rates}")
        print(f"Batch sizes: {batch_sizes}")
        print()

        for lr in learning_rates:
            for bs in batch_sizes:
                job = self.client.submit(
                    script=script_template,
                    name=f"hp-lr{lr}-bs{bs}",
                    gpus=8,
                    optimize_for=OptimizeFor.COST,
                    env={
                        "LEARNING_RATE": str(lr),
                        "BATCH_SIZE": str(bs),
                    },
                    metadata={
                        "learning_rate": lr,
                        "batch_size": bs,
                        "experiment_type": "hyperparameter_sweep",
                    },
                )

                self.jobs.append(job)
                print(f"✓ Submitted: {job.name} (ID: {job.id})")

        print()
        print(f"Total jobs submitted: {len(self.jobs)}")
        print()

    def wait_for_all(self, poll_interval: int = 30):
        """Wait for all jobs to complete with progress updates."""

        print("Waiting for all jobs to complete...")
        print()

        start_time = time.time()

        while True:
            # Refresh all jobs
            for i, job in enumerate(self.jobs):
                self.jobs[i] = self.client.get(job.id)

            # Count by status
            pending = sum(1 for j in self.jobs if j.status.value == "PENDING")
            running = sum(1 for j in self.jobs if j.status.value == "RUNNING")
            completed = sum(1 for j in self.jobs if j.is_complete)

            # Print progress
            elapsed = time.time() - start_time
            print(f"[{elapsed/60:.1f}m] Pending: {pending} | Running: {running} | Completed: {completed}/{len(self.jobs)}")

            # Check if all complete
            if completed == len(self.jobs):
                break

            time.sleep(poll_interval)

        print()
        print("✓ All jobs completed!")
        print()

    def analyze_results(self):
        """Analyze results from completed jobs."""

        print("=" * 60)
        print("Results Analysis")
        print("=" * 60)
        print()

        successful = [j for j in self.jobs if j.is_successful]
        failed = [j for j in self.jobs if not j.is_successful]

        print(f"Total jobs: {len(self.jobs)}")
        print(f"Successful: {len(successful)}")
        print(f"Failed: {len(failed)}")
        print()

        if successful:
            # Cost analysis
            total_cost = sum(j.cost for j in successful)
            avg_cost = total_cost / len(successful)
            min_cost = min(j.cost for j in successful)
            max_cost = max(j.cost for j in successful)

            print("Cost Analysis:")
            print(f"  Total cost: ${total_cost:.2f}")
            print(f"  Average cost: ${avg_cost:.2f}")
            print(f"  Min cost: ${min_cost:.2f}")
            print(f"  Max cost: ${max_cost:.2f}")
            print()

            # Duration analysis
            total_duration = sum(j.duration for j in successful)
            avg_duration = total_duration / len(successful)

            print("Duration Analysis:")
            print(f"  Total duration: {total_duration/3600:.2f} hours")
            print(f"  Average duration: {avg_duration/60:.1f} minutes")
            print()

            # Cloud distribution
            by_cloud = {}
            for job in successful:
                cloud = job.cloud or "unknown"
                by_cloud[cloud] = by_cloud.get(cloud, 0) + 1

            print("Cloud Distribution:")
            for cloud, count in sorted(by_cloud.items()):
                pct = (count / len(successful)) * 100
                print(f"  {cloud}: {count} ({pct:.1f}%)")
            print()

        if failed:
            print("Failed Jobs:")
            for job in failed:
                print(f"  - {job.name} ({job.id}): {job.reason}")
            print()

    def get_best_hyperparameters(self):
        """
        Get best hyperparameters based on job metadata.

        NOTE: In production, you would parse actual metrics from logs
        or a metrics tracking service like Weights & Biases.
        """

        print("Best Configuration (by cost):")
        successful = [j for j in self.jobs if j.is_successful]

        if successful:
            best_job = min(successful, key=lambda j: j.cost)
            lr = best_job.metadata.get("learning_rate")
            bs = best_job.metadata.get("batch_size")

            print(f"  Learning rate: {lr}")
            print(f"  Batch size: {bs}")
            print(f"  Cost: ${best_job.cost:.2f}")
            print(f"  Duration: {best_job.duration/60:.1f} minutes")


def main():
    """Run batch job example."""

    print("=" * 60)
    print("QuantumHPC SDK - Batch Job Processing")
    print("=" * 60)
    print()

    # Initialize client
    client = QuantumClient()

    # Create batch runner
    runner = BatchJobRunner(client)

    # Submit hyperparameter sweep
    runner.submit_hyperparameter_sweep(
        script_template="train.sh",
        learning_rates=[1e-4, 5e-4, 1e-3, 5e-3],
        batch_sizes=[32, 64, 128, 256],
    )

    # Wait for all jobs
    runner.wait_for_all(poll_interval=30)

    # Analyze results
    runner.analyze_results()

    # Get best configuration
    runner.get_best_hyperparameters()


def example_data_processing_pipeline():
    """Example: Submit a data processing pipeline."""

    client = QuantumClient()

    print("Submitting data processing pipeline...")
    print()

    # Stage 1: Data preprocessing (10 parallel jobs)
    preprocess_jobs = []
    for i in range(10):
        job = client.submit(
            script="preprocess.sh",
            name=f"preprocess-{i}",
            gpus=0,  # CPU-only
            cpus_per_task=32,
            env={"SHARD_ID": str(i), "TOTAL_SHARDS": "10"},
        )
        preprocess_jobs.append(job)
        print(f"✓ Preprocessing shard {i}: {job.id}")

    # Wait for preprocessing to complete
    print()
    print("Waiting for preprocessing...")
    for job in preprocess_jobs:
        job.wait()

    print("✓ Preprocessing complete!")
    print()

    # Stage 2: Training (single large job)
    print("Starting training...")
    train_job = client.submit(
        script="train.sh",
        name="training",
        gpus=64,
        nodes=8,
        optimize_for=OptimizeFor.SPEED,
    )

    print(f"✓ Training job: {train_job.id}")
    train_job.wait()

    print()
    print("✓ Training complete!")
    print()

    # Print total cost
    total_cost = sum(j.cost for j in preprocess_jobs) + train_job.cost
    print(f"Total pipeline cost: ${total_cost:.2f}")


if __name__ == "__main__":
    main()

    # Or run the data processing pipeline example:
    # example_data_processing_pipeline()
