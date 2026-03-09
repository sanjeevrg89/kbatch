package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

var jobsCmd = &cobra.Command{
	Use:   "jobs",
	Short: "Manage SkyPilot managed spot jobs",
	Long: `Manage SkyPilot managed spot/preemptible jobs.

Managed jobs are launched with --spot and automatically recover from preemptions.
They run as "sky jobs" rather than regular "sky launch" clusters.

Examples:
  hpcparser jobs              Show managed job queue
  hpcparser jobs queue        Show managed job queue
  hpcparser jobs cancel 42    Cancel managed job 42

For regular cluster status, use "hpcparser status" instead.`,
	RunE: jobsQueueRun, // default: show queue
}

var jobsQueueCmd = &cobra.Command{
	Use:   "queue",
	Short: "Show managed job queue",
	Long: `Show the queue of managed spot/preemptible jobs.

Lists all managed jobs with their status, including jobs that are
running, recovering from preemption, or completed.

This command wraps "sky jobs queue" and requires the Sky Pilot CLI.`,
	RunE: jobsQueueRun,
}

var jobsCancelCmd = &cobra.Command{
	Use:   "cancel <job-id>",
	Short: "Cancel a managed spot job",
	Long: `Cancel a managed spot/preemptible job by its job ID.

The job ID can be found using "hpcparser jobs queue".

Examples:
  hpcparser jobs cancel 42    Cancel managed job 42

This command wraps "sky jobs cancel" and requires the Sky Pilot CLI.`,
	Args: cobra.ExactArgs(1),
	RunE: jobsCancelRun,
}

func init() {
	jobsCmd.AddCommand(jobsQueueCmd)
	jobsCmd.AddCommand(jobsCancelCmd)
}

func jobsQueueRun(cmd *cobra.Command, args []string) error {
	runner := requireSky()
	result, err := runner.Status("")
	if err != nil {
		return err
	}
	fmt.Print(result.Stdout)
	return nil
}

func jobsCancelRun(cmd *cobra.Command, args []string) error {
	runner := requireSky()
	_, err := runner.Down(args[0])
	return err
}
