//go:build ignore

package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
)

var logsCmd = &cobra.Command{
	Use:   "logs [job-id]",
	Short: "View job logs (equivalent to viewing slurm-*.out)",
	Long: `View logs for a running or completed job.

This command retrieves logs from the job's pods, similar to viewing
the slurm-<job-id>.out file in traditional Slurm.

Examples:
  quantum logs 12345              # View logs for job 12345
  quantum logs 12345 --follow     # Stream logs in real-time
  quantum logs 12345 --previous   # View logs from previous run (if restarted)
  quantum logs 12345 --tail 100   # Show last 100 lines
`,
	Args: cobra.ExactArgs(1),
	RunE: viewLogs,
}

var (
	logsFollow   bool
	logsPrevious bool
	logsTail     int64
	logsWorker   int
)

func init() {
	logsCmd.Flags().BoolVarP(&logsFollow, "follow", "f", false, "Stream logs in real-time")
	logsCmd.Flags().BoolVarP(&logsPrevious, "previous", "p", false, "Show logs from previous run")
	logsCmd.Flags().Int64Var(&logsTail, "tail", -1, "Number of lines to show from end of logs")
	logsCmd.Flags().IntVar(&logsWorker, "worker", -1, "Show logs for specific worker (0-indexed, -1 for master)")

	rootCmd.AddCommand(logsCmd)
}

func viewLogs(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	jobID := args[0]

	// Get job tracker instance
	tracker := getJobTracker()
	if tracker == nil {
		return fmt.Errorf("job tracker not initialized\n\nPlease verify cluster connectivity: kubectl get nodes")
	}

	// Get job record
	job, err := tracker.GetJob(jobID)
	if err != nil {
		return fmt.Errorf("job '%s' not found: %w\n\nTips:\n  • Check job ID: quantum queue\n  • Use full job ID (not shortened)\n  • Job may have been deleted", jobID, err)
	}

	// Get Kubernetes client
	client := getK8sClient()
	if client == nil {
		return fmt.Errorf("kubernetes client not initialized\n\nPlease configure kubectl and verify cluster access")
	}

	// Determine which pod to get logs from
	podName := ""
	podLabel := ""

	// For distributed training, determine if master or worker
	if logsWorker >= 0 {
		podLabel = fmt.Sprintf("training.kubeflow.org/replica-type=worker,training.kubeflow.org/replica-index=%d", logsWorker)
	} else {
		// Default to master/rank-0
		podLabel = "training.kubeflow.org/replica-type=master"
	}

	// List pods with label
	pods, err := client.ListPods(ctx, job.Namespace, podLabel)
	if err != nil {
		return fmt.Errorf("failed to list pods: %w\n\nTroubleshooting:\n  • Check if job is running: quantum queue\n  • Verify namespace: kubectl get pods -n %s", err, job.Namespace)
	}

	if len(pods) == 0 {
		return fmt.Errorf("no pods found for job '%s'\n\nPossible reasons:\n  • Job hasn't started yet (check: quantum queue)\n  • Pods were deleted\n  • Job failed before pods were created\n\nTry: kubectl get pods -n %s -l training.kubeflow.org/job-name=%s", jobID, job.Namespace, job.JobName)
	}

	// Use first matching pod
	podName = pods[0].Name

	// Build log options
	logOpts := &corev1.PodLogOptions{
		Follow:    logsFollow,
		Previous:  logsPrevious,
		TailLines: nil,
	}

	if logsTail >= 0 {
		logOpts.TailLines = &logsTail
	}

	// Get logs
	logStream, err := client.GetPodLogs(ctx, job.Namespace, podName, logOpts)
	if err != nil {
		return fmt.Errorf("failed to get logs: %w\n\nPossible reasons:\n  • Pod is not running yet\n  • Container hasn't started\n  • Logs were rotated/deleted\n\nTry:\n  • Check pod status: kubectl describe pod %s -n %s\n  • Wait and retry if pod is starting", err, podName, job.Namespace)
	}
	defer logStream.Close()

	// Stream logs to stdout
	if _, err := io.Copy(os.Stdout, logStream); err != nil {
		return fmt.Errorf("failed to read logs: %w\n\nConnection may have been interrupted. Try again.", err)
	}

	return nil
}
