//go:build ignore

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/lifeiscrazy/quantumhpc/pkg/jobs"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/spf13/cobra"
)

var queueCmd = &cobra.Command{
	Use:   "queue",
	Short: "Display the job queue (equivalent to squeue)",
	Long: `Display jobs in the queue with their current status.

This command is equivalent to Slurm's 'squeue' and shows all jobs
(pending, running, and recently completed) in a familiar format.

Examples:
  quantum queue                    # Show all jobs
  quantum queue --user alice       # Show jobs for user alice
  quantum queue --state RUNNING    # Show only running jobs
  quantum queue --partition gpu    # Show jobs in gpu partition
`,
	RunE: queueJob,
}

var (
	queueUser      string
	queueAccount   string
	queuePartition string
	queueStates    []string
	queueAll       bool
	queueJSON      bool
	queueVerbose   bool
)

func init() {
	queueCmd.Flags().StringVarP(&queueUser, "user", "u", "", "Filter by user")
	queueCmd.Flags().StringVarP(&queueAccount, "account", "A", "", "Filter by account")
	queueCmd.Flags().StringVarP(&queuePartition, "partition", "p", "", "Filter by partition")
	queueCmd.Flags().StringSliceVarP(&queueStates, "state", "t", nil, "Filter by states (PENDING,RUNNING,etc.)")
	queueCmd.Flags().BoolVar(&queueAll, "all", false, "Show all jobs including completed")
	queueCmd.Flags().BoolVar(&queueJSON, "json", false, "Output in JSON format")
	queueCmd.Flags().BoolVarP(&queueVerbose, "verbose", "v", false, "Verbose output with additional details")

	rootCmd.AddCommand(queueCmd)
}

func queueJob(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Get job tracker instance
	tracker := getJobTracker()
	if tracker == nil {
		return fmt.Errorf("job tracker not initialized\n\nThis usually means the cluster is not accessible.\nPlease run 'kubectl get nodes' to verify cluster connectivity")
	}

	// Sync with Kueue to get latest states
	if err := tracker.SyncWithKueue(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "⚠️  Warning: Failed to sync with Kueue: %v\n", err)
		fmt.Fprintf(os.Stderr, "    Showing cached job data (may be stale)\n\n")
	}

	// Build filter
	filter := jobs.JobFilter{
		User:      queueUser,
		Account:   queueAccount,
		Partition: queuePartition,
	}

	// Parse state filter
	if len(queueStates) > 0 {
		for _, stateStr := range queueStates {
			state := parseJobState(stateStr)
			if state != "" {
				filter.States = append(filter.States, state)
			}
		}
	} else if !queueAll {
		// Default: show only active jobs (not completed/failed/cancelled)
		filter.States = []scheduler.JobState{
			scheduler.JobStatePending,
			scheduler.JobStateRunning,
			scheduler.JobStateSuspended,
		}
	}

	// List jobs
	jobList, err := tracker.ListJobs(filter)
	if err != nil {
		return fmt.Errorf("failed to list jobs: %w\n\nTroubleshooting:\n  • Verify cluster access: kubectl get nodes\n  • Check job tracker database\n  • Run: quantum queue --all (to see all jobs)", err)
	}

	// Format and display
	if len(jobList) == 0 {
		// JSON output for empty results
		if queueJSON {
			fmt.Println("[]")
			return nil
		}

		msg := "No jobs found"
		if queueUser != "" || queueAccount != "" || queuePartition != "" || len(queueStates) > 0 {
			msg += " matching your filters"
			fmt.Printf("\n%s\n\n", msg)
			fmt.Println("Active filters:")
			if queueUser != "" {
				fmt.Printf("  • User: %s\n", queueUser)
			}
			if queueAccount != "" {
				fmt.Printf("  • Account: %s\n", queueAccount)
			}
			if queuePartition != "" {
				fmt.Printf("  • Partition: %s\n", queuePartition)
			}
			if len(queueStates) > 0 {
				fmt.Printf("  • States: %v\n", queueStates)
			}
			fmt.Println("\nTry: quantum queue --all  (to see all jobs)")
		} else {
			fmt.Printf("\n%s\n", msg)
			fmt.Println("\nTo submit your first job:")
			fmt.Println("  sbatch examples/hello-world.sh")
			fmt.Println("\nSee QUICKSTART.md for more examples")
		}
		return nil
	}

	// Output in requested format
	if queueJSON {
		// JSON output
		jsonData, err := json.MarshalIndent(jobList, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal jobs to JSON: %w", err)
		}
		fmt.Println(string(jsonData))
	} else {
		// Table output (verbose mode shows more columns via FormatJobTable)
		output := jobs.FormatJobTable(jobList)
		fmt.Print(output)

		// In verbose mode, print additional stats
		if queueVerbose {
			printQueueStats(jobList)
		}
	}

	return nil
}

// printQueueStats prints queue statistics in verbose mode
func printQueueStats(jobList []*jobs.JobRecord) {
	if len(jobList) == 0 {
		return
	}

	// Count by state
	stateCounts := make(map[scheduler.JobState]int)
	totalGPUs := 0
	totalCPUs := 0

	for _, job := range jobList {
		stateCounts[job.State]++
		totalGPUs += job.GPUs
		totalCPUs += job.CPUs
	}

	fmt.Println("\n📊 Queue Statistics:")
	fmt.Printf("   Total Jobs:    %d\n", len(jobList))
	fmt.Printf("   Total GPUs:    %d\n", totalGPUs)
	fmt.Printf("   Total CPUs:    %d\n", totalCPUs)

	fmt.Println("\n   By State:")
	for state, count := range stateCounts {
		fmt.Printf("     %s: %d\n", state, count)
	}
}

// parseJobState converts string to scheduler.JobState
func parseJobState(stateStr string) scheduler.JobState {
	switch stateStr {
	case "PENDING", "PD":
		return scheduler.JobStatePending
	case "RUNNING", "R":
		return scheduler.JobStateRunning
	case "COMPLETED", "CD":
		return scheduler.JobStateCompleted
	case "FAILED", "F":
		return scheduler.JobStateFailed
	case "CANCELLED", "CA":
		return scheduler.JobStateCancelled
	case "PREEMPTED", "PR":
		return scheduler.JobStatePreempted
	case "TIMEOUT", "TO":
		return scheduler.JobStateTimeout
	case "SUSPENDED", "S":
		return scheduler.JobStateSuspended
	case "NODE_FAIL", "NF":
		return scheduler.JobStateNodeFail
	case "REQUEUED", "RQ":
		return scheduler.JobStateRequeued
	default:
		return ""
	}
}
