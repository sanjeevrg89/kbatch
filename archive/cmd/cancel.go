//go:build ignore

package main

import (
	"fmt"

	"github.com/lifeiscrazy/quantumhpc/pkg/jobs"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/spf13/cobra"
)

var cancelCmd = &cobra.Command{
	Use:   "cancel [job-id...]",
	Short: "Cancel a job (equivalent to scancel)",
	Long: `Cancel one or more jobs by job ID.

This command is equivalent to Slurm's 'scancel' and will stop
running jobs or remove pending jobs from the queue.

Examples:
  quantum cancel 12345              # Cancel job 12345
  quantum cancel 12345 12346 12347  # Cancel multiple jobs
  quantum cancel --user alice       # Cancel all jobs for user alice
  quantum cancel --state PENDING    # Cancel all pending jobs
`,
	RunE: cancelJob,
}

var (
	cancelUser      string
	cancelAccount   string
	cancelPartition string
	cancelState     string
)

func init() {
	cancelCmd.Flags().StringVarP(&cancelUser, "user", "u", "", "Cancel all jobs for user")
	cancelCmd.Flags().StringVarP(&cancelAccount, "account", "A", "", "Cancel all jobs for account")
	cancelCmd.Flags().StringVarP(&cancelPartition, "partition", "p", "", "Cancel all jobs in partition")
	cancelCmd.Flags().StringVarP(&cancelState, "state", "t", "", "Cancel all jobs in state (PENDING,RUNNING,etc.)")

	rootCmd.AddCommand(cancelCmd)
}

func cancelJob(cmd *cobra.Command, args []string) error {
	// Get job tracker instance
	tracker := getJobTracker()
	if tracker == nil {
		return fmt.Errorf("job tracker not initialized\n\nPlease verify cluster connectivity: kubectl get nodes")
	}

	// Get scheduler
	sched := getScheduler()
	if sched == nil {
		return fmt.Errorf("scheduler not initialized\n\nPlease configure kubectl and verify cluster access")
	}

	var jobIDs []string

	// If job IDs provided, use those
	if len(args) > 0 {
		jobIDs = args
	} else {
		// Otherwise, use filters to find jobs to cancel
		if cancelUser == "" && cancelAccount == "" && cancelPartition == "" && cancelState == "" {
			return fmt.Errorf("must specify job IDs or filter options\n\nUsage:\n  quantum cancel JOB_ID [JOB_ID...]\n  quantum cancel --user USERNAME\n  quantum cancel --state PENDING\n\nExamples:\n  quantum cancel 12345\n  quantum cancel 12345 12346 12347\n  quantum cancel --user alice --state PENDING")
		}

		// Build filter
		filter := jobs.JobFilter{
			User:      cancelUser,
			Account:   cancelAccount,
			Partition: cancelPartition,
		}

		if cancelState != "" {
			state := parseJobState(cancelState)
			if state != "" {
				filter.States = []scheduler.JobState{state}
			}
		}

		// List matching jobs
		jobList, err := tracker.ListJobs(filter)
		if err != nil {
			return fmt.Errorf("failed to list jobs: %w\n\nTry:\n  • Check filters are valid\n  • Verify jobs exist: quantum queue", err)
		}

		for _, job := range jobList {
			jobIDs = append(jobIDs, job.JobID)
		}
	}

	if len(jobIDs) == 0 {
		fmt.Println("⚠️  No jobs found matching your criteria")
		fmt.Println("\nTo see all jobs:")
		fmt.Println("  quantum queue --all")
		return nil
	}

	// Show confirmation for bulk cancellations
	if len(jobIDs) > 1 {
		fmt.Printf("⚠️  About to cancel %d jobs\n", len(jobIDs))
		for _, id := range jobIDs {
			fmt.Printf("   • %s\n", id)
		}
		fmt.Print("\nProceed? (yes/no): ")
		var response string
		fmt.Scanln(&response)
		if response != "yes" && response != "y" {
			fmt.Println("Cancelled. No jobs were affected.")
			return nil
		}
	}

	// Cancel each job
	successCount := 0
	failCount := 0
	for _, jobID := range jobIDs {
		// Get job record
		job, err := tracker.GetJob(jobID)
		if err != nil {
			fmt.Printf("⚠️  Job '%s' not found: %v\n", jobID, err)
			failCount++
			continue
		}

		// Cancel via Kueue
		if err := sched.CancelJob(job.WorkloadName); err != nil {
			fmt.Printf("❌ Failed to cancel job '%s': %v\n", jobID, err)
			failCount++
			continue
		}

		// Update state
		if err := tracker.UpdateJobState(jobID, scheduler.JobStateCancelled, "Cancelled by user"); err != nil {
			fmt.Printf("⚠️  Warning: Job cancelled but state update failed for '%s': %v\n", jobID, err)
		}

		fmt.Printf("✓ Cancelled job '%s'\n", jobID)
		successCount++
	}

	// Summary
	fmt.Printf("\n📊 Summary: %d cancelled, %d failed\n", successCount, failCount)

	if successCount == 0 {
		return fmt.Errorf("failed to cancel any jobs\n\nTroubleshooting:\n  • Verify job IDs: quantum queue\n  • Check cluster access: kubectl get nodes\n  • Jobs may have already completed")
	}

	return nil
}
