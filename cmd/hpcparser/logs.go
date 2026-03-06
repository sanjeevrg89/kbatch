package main

import (
	"github.com/spf13/cobra"
)

var logsFollow bool

var logsCmd = &cobra.Command{
	Use:   "logs <cluster>",
	Short: "Show logs for a Sky Pilot cluster job",
	Long: `Show job logs for a Sky Pilot cluster.

Use --follow/-f to stream logs in real-time.

Examples:
  hpcparser logs mycluster        Show logs
  hpcparser logs mycluster -f     Stream logs in real-time

This command wraps "sky logs" and requires the Sky Pilot CLI.`,
	Args: cobra.ExactArgs(1),
	RunE: logsRun,
}

func init() {
	logsCmd.Flags().BoolVarP(&logsFollow, "follow", "f", false, "Stream logs in real-time")
}

func logsRun(cmd *cobra.Command, args []string) error {
	runner, err := requireSky()
	if err != nil {
		return err
	}

	return runner.Logs(args[0], logsFollow)
}
