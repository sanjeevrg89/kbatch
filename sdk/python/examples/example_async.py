#!/usr/bin/env python3
"""
Async job submission example for QuantumHPC SDK.

This example shows how to use the async client to submit and manage
multiple jobs concurrently for maximum performance.
"""

import asyncio
from quantumhpc import AsyncQuantumClient, OptimizeFor, JobStatus


async def submit_training_job(client, experiment_id):
    """Submit a single training job."""
    job = await client.submit(
        script=f"experiments/exp_{experiment_id}.sh",
        name=f"exp-{experiment_id}",
        gpus=8,
        optimize_for=OptimizeFor.COST,
        max_cost=50.0,
        metadata={"experiment_id": experiment_id},
    )

    print(f"✓ Submitted job {job.id} for experiment {experiment_id}")
    return job


async def monitor_job(client, job_id, experiment_id):
    """Monitor a job until completion."""
    print(f"[Exp {experiment_id}] Monitoring job {job_id}...")

    while True:
        job = await client.get(job_id)

        if job.is_complete:
            break

        # Print status update
        status_line = f"[Exp {experiment_id}] Status: {job.status.value}"
        if job.metrics.estimated_remaining_seconds:
            remaining_min = job.metrics.estimated_remaining_seconds / 60
            status_line += f" | ETA: {remaining_min:.1f}m"
        if job.cost:
            status_line += f" | Cost: ${job.cost:.2f}"

        print(status_line)

        await asyncio.sleep(30)  # Check every 30 seconds

    print(f"[Exp {experiment_id}] Completed: {job.status.value} (${job.cost:.2f})")
    return job


async def main():
    """Submit and monitor multiple jobs concurrently."""

    print("=" * 60)
    print("QuantumHPC SDK - Async Job Submission")
    print("=" * 60)
    print()

    # Initialize async client
    async with AsyncQuantumClient() as client:

        # Submit 10 jobs in parallel
        print("Submitting 10 jobs in parallel...")
        jobs = await asyncio.gather(*[
            submit_training_job(client, i)
            for i in range(10)
        ])

        print()
        print(f"✓ All {len(jobs)} jobs submitted!")
        print()

        # Monitor all jobs concurrently
        print("Monitoring all jobs...")
        print("-" * 60)
        print()

        completed_jobs = await asyncio.gather(*[
            monitor_job(client, job.id, i)
            for i, job in enumerate(jobs)
        ])

        # Print summary
        print()
        print("=" * 60)
        print("All Jobs Completed!")
        print("=" * 60)
        print()

        total_cost = sum(j.cost for j in completed_jobs if j.cost)
        total_duration = sum(j.duration for j in completed_jobs if j.duration)
        successful = sum(1 for j in completed_jobs if j.is_successful)

        print(f"Total jobs: {len(completed_jobs)}")
        print(f"Successful: {successful}")
        print(f"Failed: {len(completed_jobs) - successful}")
        print()
        print(f"Total cost: ${total_cost:.2f}")
        print(f"Total duration: {total_duration / 60:.1f} minutes")
        print(f"Average cost per job: ${total_cost / len(completed_jobs):.2f}")

        # Print details for failed jobs
        failed_jobs = [j for j in completed_jobs if not j.is_successful]
        if failed_jobs:
            print()
            print("Failed jobs:")
            for job in failed_jobs:
                print(f"  - {job.id}: {job.reason}")


async def parallel_job_submission():
    """
    Alternative pattern: Submit jobs as fast as possible,
    then wait for all at once.
    """
    async with AsyncQuantumClient() as client:

        # Submit 100 jobs as fast as possible
        print("Submitting 100 jobs...")
        jobs = await asyncio.gather(*[
            client.submit(
                script=f"job_{i}.sh",
                gpus=8,
                optimize_for=OptimizeFor.COST,
            )
            for i in range(100)
        ])

        print(f"Submitted {len(jobs)} jobs!")

        # Wait for all to complete
        print("Waiting for all jobs to complete...")
        await asyncio.gather(*[
            job.wait() for job in jobs
        ])

        total_cost = sum(j.cost for j in jobs)
        print(f"All jobs complete. Total cost: ${total_cost:.2f}")


async def job_with_streaming_logs():
    """Example of streaming logs from a running job."""
    async with AsyncQuantumClient() as client:

        # Submit job
        job = await client.submit(script="train.sh", gpus=8)
        print(f"Job submitted: {job.id}")

        # Stream logs (async iterator)
        print("Streaming logs...")
        print("-" * 60)

        async for line in await client.logs(job.id, follow=True):
            print(line)

        print("-" * 60)
        print("Job completed!")


if __name__ == "__main__":
    # Run main example
    asyncio.run(main())

    # Or run alternative patterns:
    # asyncio.run(parallel_job_submission())
    # asyncio.run(job_with_streaming_logs())
