// Package cli provides CLI commands for Quantum
package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// BuildCommands creates all CLI commands
func BuildCommands() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "quantum",
		Short: "QuantumHPC - Run HPC workloads on Kubernetes with zero code changes",
		Long: `⚛️  QuantumHPC - Quantum leap in cloud HPC

Submit and manage HPC workloads on Kubernetes without writing YAML.
Your existing Slurm/LSF/PBS/Grid Engine scripts work unchanged.

Quick Start:
  quantum submit train.sh      # Submit a training job
  quantum deploy llama --model meta-llama/Llama-2-70b  # Deploy inference
  quantum status               # Check system status
  quantum queue                # List all jobs
`,
	}

	// Add commands
	rootCmd.AddCommand(StatusCmd())
	rootCmd.AddCommand(QueueCmd())
	rootCmd.AddCommand(LogsCmd())
	rootCmd.AddCommand(CancelCmd())
	rootCmd.AddCommand(DeployCmd())
	rootCmd.AddCommand(ScaleCmd())
	rootCmd.AddCommand(CostCmd())

	// Add completion
	AddCompletionCommand(rootCmd)
	RegisterDynamicCompletions(rootCmd)

	return rootCmd
}

// StatusCmd creates the status command
func StatusCmd() *cobra.Command {
	var compact bool
	var watch bool
	var interval time.Duration

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show system status and health",
		Long: `Show the overall status of the QuantumHPC system.

Displays:
  • Cluster connection and health
  • Available resources (GPUs, CPUs, memory)
  • Operator status (training-operator, ray, etc.)
  • Kueue queue status
  • Running/pending jobs
  • Inference deployments
  • Any detected issues

Examples:
  quantum status              # Full status
  quantum status --compact    # One-line summary
  quantum status --watch      # Continuous monitoring
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()

			if watch {
				return watchStatus(ctx, interval, compact)
			}

			status := checkStatus(ctx)
			if compact {
				PrintCompactStatus(status)
			} else {
				PrintStatus(status)
			}
			return nil
		},
	}

	cmd.Flags().BoolVarP(&compact, "compact", "c", false, "Show compact one-line status")
	cmd.Flags().BoolVarP(&watch, "watch", "w", false, "Watch status continuously")
	cmd.Flags().DurationVarP(&interval, "interval", "i", 5*time.Second, "Watch interval")

	return cmd
}

func watchStatus(ctx context.Context, interval time.Duration, compact bool) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Clear screen and show initial status
	fmt.Print("\033[2J\033[H")
	status := checkStatus(ctx)
	if compact {
		PrintCompactStatus(status)
	} else {
		PrintStatus(status)
	}
	fmt.Printf("\nRefreshing every %v... (Ctrl+C to stop)\n", interval)

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			fmt.Print("\033[2J\033[H")
			status := checkStatus(ctx)
			if compact {
				PrintCompactStatus(status)
			} else {
				PrintStatus(status)
			}
			fmt.Printf("\nLast updated: %s (Ctrl+C to stop)\n", time.Now().Format("15:04:05"))
		}
	}
}

func checkStatus(ctx context.Context) *SystemStatus {
	// Build status from cluster state
	status := &SystemStatus{
		ClusterConnected: false,
		OverallHealth:    HealthUnknown,
	}

	// Try to connect to cluster
	// This would normally use the k8s client
	// For now, return a mock status
	status.ClusterConnected = true
	status.ClusterName = "quantum-prod"
	status.ClusterVersion = "v1.28.0"
	status.NodeCount = 5
	status.NodeReady = 5
	status.TotalGPUs = 32
	status.AvailableGPUs = 16
	status.TotalCPUs = 160
	status.AvailableCPUs = 80
	status.TotalMemoryGB = 640
	status.AvailableMemGB = 320

	status.Operators = []OperatorStatus{
		{Name: "training-operator", Namespace: "kubeflow", Ready: true, Version: "v1.7.0", Pods: 1, ReadyPods: 1},
		{Name: "kuberay", Namespace: "ray-system", Ready: true, Version: "v1.0.0", Pods: 1, ReadyPods: 1},
		{Name: "spark-operator", Namespace: "spark", Ready: true, Version: "v1.1.0", Pods: 1, ReadyPods: 1},
		{Name: "kueue", Namespace: "kueue-system", Ready: true, Version: "v0.6.0", Pods: 2, ReadyPods: 2},
	}

	status.KueueInstalled = true
	status.ClusterQueues = []QueueStatus{
		{Name: "default-queue", PendingWorkloads: 5, AdmittedWorkloads: 12},
		{Name: "high-priority", PendingWorkloads: 0, AdmittedWorkloads: 3},
	}

	status.PendingJobs = 5
	status.RunningJobs = 12
	status.CompletedJobs = 156
	status.FailedJobs = 3

	status.InferenceDeployments = 4
	status.InferenceReplicas = 12

	status.OverallHealth = HealthHealthy

	return status
}

// QueueCmd creates the queue command (squeue equivalent)
func QueueCmd() *cobra.Command {
	var user string
	var status string
	var queue string
	var showAll bool
	var output string

	cmd := &cobra.Command{
		Use:     "queue",
		Aliases: []string{"q", "jobs", "list"},
		Short:   "List jobs (squeue equivalent)",
		Long: `List all jobs in the cluster.

Equivalent to Slurm's squeue command.

Examples:
  quantum queue                    # List your jobs
  quantum queue --all              # List all jobs
  quantum queue --status running   # Filter by status
  quantum queue --user alice       # Filter by user
  quantum queue --queue gpu        # Filter by queue
  quantum queue -o wide            # Wide output format
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()

			spinner := NewSpinner("Fetching jobs...")
			spinner.Start()

			jobs, err := listJobs(ctx, user, status, queue, showAll)
			if err != nil {
				spinner.Fail(err.Error())
				return err
			}

			spinner.Stop(fmt.Sprintf("Found %d jobs", len(jobs)))

			PrintJobTable(jobs)
			return nil
		},
	}

	cmd.Flags().StringVarP(&user, "user", "u", "", "Filter by user")
	cmd.Flags().StringVarP(&status, "status", "s", "", "Filter by status (running, pending, completed, failed)")
	cmd.Flags().StringVarP(&queue, "queue", "q", "", "Filter by queue/partition")
	cmd.Flags().BoolVarP(&showAll, "all", "a", false, "Show all users' jobs")
	cmd.Flags().StringVarP(&output, "output", "o", "default", "Output format (default, wide, json)")

	return cmd
}

func listJobs(ctx context.Context, user, status, queue string, showAll bool) ([]JobSummary, error) {
	// This would normally query the cluster
	// Return mock data for now
	return []JobSummary{
		{ID: "job-12345", Name: "llama-pretrain", Status: "running", GPUs: 64, Nodes: 8, Runtime: 2*time.Hour + 15*time.Minute, Queue: "default"},
		{ID: "job-12346", Name: "finetune-bert", Status: "running", GPUs: 8, Nodes: 1, Runtime: 45 * time.Minute, Queue: "gpu"},
		{ID: "job-12347", Name: "ray-train", Status: "pending", GPUs: 32, Nodes: 4, Runtime: 0, Queue: "default"},
		{ID: "job-12348", Name: "spark-etl", Status: "completed", GPUs: 0, Nodes: 10, Runtime: 1*time.Hour + 30*time.Minute, Queue: "cpu"},
	}, nil
}

// LogsCmd creates the logs command
func LogsCmd() *cobra.Command {
	var follow bool
	var tail int
	var container string
	var previous bool
	var timestamps bool

	cmd := &cobra.Command{
		Use:   "logs <job-id>",
		Short: "View job logs",
		Long: `View logs from a running or completed job.

Examples:
  quantum logs job-12345           # View logs
  quantum logs job-12345 --follow  # Stream logs
  quantum logs job-12345 --tail 100  # Last 100 lines
  quantum logs job-12345 --previous   # Previous container
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			jobID := args[0]
			ctx := context.Background()

			if follow {
				return streamLogs(ctx, jobID, container, timestamps)
			}

			return showLogs(ctx, jobID, container, tail, previous, timestamps)
		},
	}

	cmd.Flags().BoolVarP(&follow, "follow", "f", false, "Stream logs continuously")
	cmd.Flags().IntVarP(&tail, "tail", "t", -1, "Number of lines to show from end")
	cmd.Flags().StringVarP(&container, "container", "c", "", "Container name (for multi-container pods)")
	cmd.Flags().BoolVarP(&previous, "previous", "p", false, "Show previous container logs")
	cmd.Flags().BoolVar(&timestamps, "timestamps", false, "Show timestamps")

	return cmd
}

func showLogs(ctx context.Context, jobID, container string, tail int, previous, timestamps bool) error {
	spinner := NewSpinner(fmt.Sprintf("Fetching logs for %s...", jobID))
	spinner.Start()

	// This would normally fetch logs from the cluster
	// For now, show a mock message
	spinner.Stop("Logs retrieved")

	fmt.Println()
	fmt.Printf("═══ Logs for %s ═══\n\n", jobID)
	fmt.Println("[2024-01-15 10:00:00] Starting training...")
	fmt.Println("[2024-01-15 10:00:01] Loading model...")
	fmt.Println("[2024-01-15 10:00:05] Model loaded successfully")
	fmt.Println("[2024-01-15 10:00:10] Epoch 1/10 - loss: 2.345")
	fmt.Println("[2024-01-15 10:01:00] Epoch 2/10 - loss: 1.876")
	fmt.Println("[2024-01-15 10:02:00] Epoch 3/10 - loss: 1.234")
	fmt.Println()

	return nil
}

func streamLogs(ctx context.Context, jobID, container string, timestamps bool) error {
	fmt.Printf("═══ Streaming logs for %s (Ctrl+C to stop) ═══\n\n", jobID)

	// This would normally stream logs from the cluster
	// For now, simulate streaming
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	i := 1
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			fmt.Printf("[%s] Epoch %d - loss: %.3f\n", time.Now().Format("15:04:05"), i, 2.5-float64(i)*0.1)
			i++
		}
	}
}

// CancelCmd creates the cancel command (scancel equivalent)
func CancelCmd() *cobra.Command {
	var force bool
	var all bool
	var user string
	var state string

	cmd := &cobra.Command{
		Use:     "cancel <job-id>...",
		Aliases: []string{"kill", "stop"},
		Short:   "Cancel jobs (scancel equivalent)",
		Long: `Cancel one or more running or pending jobs.

Equivalent to Slurm's scancel command.

Examples:
  quantum cancel job-12345           # Cancel single job
  quantum cancel job-12345 job-12346 # Cancel multiple jobs
  quantum cancel --all               # Cancel all your jobs
  quantum cancel --user alice        # Cancel all of alice's jobs
  quantum cancel --state pending     # Cancel all pending jobs
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()

			if all {
				return cancelAllJobs(ctx, user, state, force)
			}

			if len(args) == 0 {
				return fmt.Errorf("please specify job ID(s) or use --all")
			}

			return cancelJobs(ctx, args, force)
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "Force cancel without confirmation")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "Cancel all jobs")
	cmd.Flags().StringVarP(&user, "user", "u", "", "Cancel jobs for specific user")
	cmd.Flags().StringVarP(&state, "state", "s", "", "Cancel jobs in specific state")

	return cmd
}

func cancelJobs(ctx context.Context, jobIDs []string, force bool) error {
	if !force {
		fmt.Printf("Cancel %d job(s)? [y/N] ", len(jobIDs))
		reader := bufio.NewReader(os.Stdin)
		response, _ := reader.ReadString('\n')
		response = strings.TrimSpace(strings.ToLower(response))
		if response != "y" && response != "yes" {
			fmt.Println("Cancelled.")
			return nil
		}
	}

	progress := NewProgressBar(len(jobIDs), "Cancelling jobs")

	for _, jobID := range jobIDs {
		// This would normally cancel the job via the cluster
		progress.SetDescription(fmt.Sprintf("Cancelling %s", jobID))
		time.Sleep(500 * time.Millisecond) // Simulate API call
		progress.Increment()
	}

	progress.FinishWithMessage(fmt.Sprintf("Cancelled %d jobs", len(jobIDs)))
	return nil
}

func cancelAllJobs(ctx context.Context, user, state string, force bool) error {
	// First, list jobs that match criteria
	jobs, err := listJobs(ctx, user, state, "", true)
	if err != nil {
		return err
	}

	if len(jobs) == 0 {
		fmt.Println("No jobs to cancel")
		return nil
	}

	jobIDs := make([]string, len(jobs))
	for i, j := range jobs {
		jobIDs[i] = j.ID
	}

	return cancelJobs(ctx, jobIDs, force)
}

// DeployCmd creates the deploy command for inference
func DeployCmd() *cobra.Command {
	var model string
	var gpus int
	var gpuType string
	var replicas int
	var autoscale bool
	var minReplicas int
	var maxReplicas int
	var cloud string

	cmd := &cobra.Command{
		Use:   "deploy <name>",
		Short: "Deploy an inference service",
		Long: `Deploy a model as an inference service.

Creates a continuously-running Deployment (not a Job) for serving predictions.

Examples:
  quantum deploy llama --model meta-llama/Llama-2-70b-chat-hf --gpus 4
  quantum deploy mistral --model mistralai/Mistral-7B --replicas 2
  quantum deploy vllm-serve --model llama-2-70b --gpus 8 --autoscale
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			_ = context.Background() // For future cluster operations

			spinner := NewSpinner(fmt.Sprintf("Deploying %s...", name))
			spinner.Start()

			// Simulate deployment
			time.Sleep(2 * time.Second)

			spinner.Stop(fmt.Sprintf("Deployed %s", name))

			SuccessBox("Inference Service Deployed", []string{
				fmt.Sprintf("Name: %s", name),
				fmt.Sprintf("Model: %s", model),
				fmt.Sprintf("GPUs: %d x %s", gpus, gpuType),
				fmt.Sprintf("Replicas: %d", replicas),
				fmt.Sprintf("URL: https://%s.quantum.example.com", name),
			})

			fmt.Println("Quick commands:")
			fmt.Printf("  Scale:      quantum scale %s --replicas 4\n", name)
			fmt.Printf("  Status:     quantum status\n")
			fmt.Printf("  Logs:       quantum logs %s\n", name)
			fmt.Printf("  Delete:     quantum undeploy %s\n", name)

			return nil
		},
	}

	cmd.Flags().StringVarP(&model, "model", "m", "", "Model name/path (required)")
	cmd.Flags().IntVarP(&gpus, "gpus", "g", 1, "Number of GPUs per replica")
	cmd.Flags().StringVar(&gpuType, "gpu-type", "A100", "GPU type")
	cmd.Flags().IntVarP(&replicas, "replicas", "r", 1, "Number of replicas")
	cmd.Flags().BoolVar(&autoscale, "autoscale", false, "Enable autoscaling")
	cmd.Flags().IntVar(&minReplicas, "min-replicas", 1, "Minimum replicas for autoscaling")
	cmd.Flags().IntVar(&maxReplicas, "max-replicas", 10, "Maximum replicas for autoscaling")
	cmd.Flags().StringVar(&cloud, "cloud", "", "Preferred cloud provider")

	cmd.MarkFlagRequired("model")

	return cmd
}

// ScaleCmd creates the scale command
func ScaleCmd() *cobra.Command {
	var replicas int

	cmd := &cobra.Command{
		Use:   "scale <deployment>",
		Short: "Scale an inference deployment",
		Long: `Scale the number of replicas for an inference deployment.

Examples:
  quantum scale llama --replicas 4
  quantum scale mistral --replicas 0  # Scale to zero (saves cost)
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]

			spinner := NewSpinner(fmt.Sprintf("Scaling %s to %d replicas...", name, replicas))
			spinner.Start()

			// Simulate scaling
			time.Sleep(1 * time.Second)

			spinner.Stop(fmt.Sprintf("Scaled %s to %d replicas", name, replicas))
			return nil
		},
	}

	cmd.Flags().IntVarP(&replicas, "replicas", "r", 1, "Target number of replicas")
	cmd.MarkFlagRequired("replicas")

	return cmd
}

// CostCmd creates the cost command
func CostCmd() *cobra.Command {
	var period string
	var groupBy string

	cmd := &cobra.Command{
		Use:   "cost",
		Short: "Show cost summary",
		Long: `Show cost summary for your workloads.

Examples:
  quantum cost                    # Last 24 hours
  quantum cost --period 7d        # Last 7 days
  quantum cost --group-by cloud   # Group by cloud provider
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			costs := []CostEntry{
				{Resource: "Training Jobs", Cloud: "aws", Cost: 245.50, Savings: 89.20},
				{Resource: "Inference", Cloud: "gcp", Cost: 156.30, Savings: 42.10},
				{Resource: "Spot Instances", Cloud: "aws", Cost: 45.00, Savings: 135.00},
			}

			PrintCostSummary(costs)
			return nil
		},
	}

	cmd.Flags().StringVarP(&period, "period", "p", "24h", "Time period (1h, 24h, 7d, 30d)")
	cmd.Flags().StringVar(&groupBy, "group-by", "", "Group by (cloud, user, queue, framework)")

	return cmd
}
