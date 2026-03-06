package main

import (
	"github.com/spf13/cobra"
)

var cancelCmd = &cobra.Command{
	Use:   "cancel <cluster> [job-id]",
	Short: "Cancel jobs on a Sky Pilot cluster",
	Long: `Cancel running jobs on a Sky Pilot cluster.

If a job ID is provided, cancels only that specific job.
Without a job ID, cancels all jobs on the cluster.

The --yes flag is always passed to skip Sky Pilot's confirmation prompt.

Examples:
  hpcparser cancel mycluster        Cancel all jobs on cluster
  hpcparser cancel mycluster 42     Cancel specific job

This command wraps "sky cancel" and requires the Sky Pilot CLI.`,
	Args: cobra.RangeArgs(1, 2),
	RunE: cancelRun,
}

func cancelRun(cmd *cobra.Command, args []string) error {
	runner, err := requireSky()
	if err != nil {
		return err
	}

	clusterName := args[0]
	jobID := ""
	if len(args) > 1 {
		jobID = args[1]
	}

	return runner.Cancel(clusterName, jobID)
}
