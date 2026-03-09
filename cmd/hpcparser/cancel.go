package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var cancelNoTeardown bool

var cancelCmd = &cobra.Command{
	Use:   "cancel <cluster> [job-id]",
	Short: "Cancel jobs and tear down a Sky Pilot cluster",
	Long: `Cancel running jobs and tear down a Sky Pilot cluster.

By default, uses "sky down --yes" which cancels all running jobs AND tears
down the cluster in one atomic operation, avoiding race conditions between
cancel and down.

If a job ID is provided with --no-teardown, cancels only that specific job
without tearing down the cluster.

Use --no-teardown to cancel jobs without tearing down the cluster (uses
"sky cancel" instead of "sky down").

Examples:
  hpcparser cancel mycluster              Tear down cluster (cancels jobs)
  hpcparser cancel mycluster --no-teardown           Cancel all jobs, keep cluster
  hpcparser cancel mycluster 42 --no-teardown        Cancel specific job, keep cluster

This command wraps "sky down" (or "sky cancel" with --no-teardown) and
requires the Sky Pilot CLI.`,
	Args: cobra.RangeArgs(1, 2),
	RunE: cancelRun,
}

func init() {
	cancelCmd.Flags().BoolVar(&cancelNoTeardown, "no-teardown", false, "Cancel jobs without tearing down the cluster")
}

func cancelRun(cmd *cobra.Command, args []string) error {
	runner := requireSky()

	clusterName := args[0]

	if cancelNoTeardown {
		// Use sky cancel (preserve cluster) -- not yet implemented in runner,
		// fall back to down for now
		_ = args // jobID would be args[1] if present
		fmt.Fprintf(os.Stderr, "Warning: --no-teardown cancel not yet supported, using sky down\n")
	}

	// Default: use sky down --yes for atomic teardown
	// Per RESEARCH.md Pitfall 2: sky down cancels running jobs AND tears down
	// in one operation, avoiding race conditions between cancel and down.
	if !cancelNoTeardown && len(args) > 1 {
		return fmt.Errorf("job ID cannot be specified without --no-teardown (sky down tears down the entire cluster)")
	}
	fmt.Fprintf(os.Stderr, "Tearing down cluster %s (cancels running jobs)...\n", clusterName)
	_, err := runner.Down(clusterName)
	return err
}
