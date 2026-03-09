package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status [cluster]",
	Short: "Show Sky Pilot cluster status",
	Long: `Show the status of Sky Pilot clusters.

If a cluster name is provided, shows only that cluster's status.
Without a cluster name, shows all clusters.

For managed spot jobs (launched with --spot), use "hpcparser jobs" instead.

Examples:
  hpcparser status              Show all clusters
  hpcparser status mycluster    Show specific cluster status

This command wraps "sky status" and requires the Sky Pilot CLI.`,
	Args: cobra.MaximumNArgs(1),
	RunE: statusRun,
}

func statusRun(cmd *cobra.Command, args []string) error {
	runner := requireSky()

	clusterName := ""
	if len(args) > 0 {
		clusterName = args[0]
	}

	result, err := runner.Status(clusterName)
	if err != nil {
		return err
	}
	fmt.Print(result.Stdout)
	return nil
}
