// Package cli provides CLI utilities for Quantum
package cli

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

// SystemStatus contains the overall system status
type SystemStatus struct {
	// Cluster
	ClusterConnected bool
	ClusterName      string
	ClusterVersion   string
	NodeCount        int
	NodeReady        int

	// Resources
	TotalGPUs       int
	AvailableGPUs   int
	TotalCPUs       int
	AvailableCPUs   int
	TotalMemoryGB   int
	AvailableMemGB  int

	// Operators
	Operators []OperatorStatus

	// Kueue
	KueueInstalled    bool
	ClusterQueues     []QueueStatus
	LocalQueues       []QueueStatus

	// Jobs
	PendingJobs  int
	RunningJobs  int
	CompletedJobs int
	FailedJobs   int

	// Inference
	InferenceDeployments int
	InferenceReplicas    int

	// Health
	OverallHealth HealthStatus
	Issues        []Issue
}

// OperatorStatus represents the status of a K8s operator
type OperatorStatus struct {
	Name      string
	Namespace string
	Ready     bool
	Version   string
	Pods      int
	ReadyPods int
}

// QueueStatus represents the status of a Kueue queue
type QueueStatus struct {
	Name             string
	Namespace        string
	PendingWorkloads int
	AdmittedWorkloads int
	Flavors          []string
}

// HealthStatus represents overall health
type HealthStatus int

const (
	HealthHealthy HealthStatus = iota
	HealthDegraded
	HealthUnhealthy
	HealthUnknown
)

func (h HealthStatus) String() string {
	switch h {
	case HealthHealthy:
		return "✅ Healthy"
	case HealthDegraded:
		return "⚠️  Degraded"
	case HealthUnhealthy:
		return "❌ Unhealthy"
	default:
		return "❓ Unknown"
	}
}

// Issue represents a detected issue
type Issue struct {
	Severity    string // warning, error, info
	Component   string
	Message     string
	Suggestion  string
}

// StatusChecker checks system status
type StatusChecker struct {
	ctx context.Context
}

// NewStatusChecker creates a new status checker
func NewStatusChecker(ctx context.Context) *StatusChecker {
	return &StatusChecker{ctx: ctx}
}

// PrintStatus prints the full system status
func PrintStatus(status *SystemStatus) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)

	// Header
	fmt.Println()
	fmt.Println("⚛️  QuantumHPC System Status")
	fmt.Println(strings.Repeat("═", 60))
	fmt.Println()

	// Overall Health
	fmt.Printf("Overall Status: %s\n\n", status.OverallHealth.String())

	// Cluster Section
	fmt.Println("📦 CLUSTER")
	fmt.Println(strings.Repeat("─", 40))
	if status.ClusterConnected {
		fmt.Fprintf(w, "  Name:\t%s\n", status.ClusterName)
		fmt.Fprintf(w, "  Version:\t%s\n", status.ClusterVersion)
		fmt.Fprintf(w, "  Nodes:\t%d/%d ready\n", status.NodeReady, status.NodeCount)
	} else {
		fmt.Println("  ❌ Not connected to cluster")
		fmt.Println("  Run: kubectl get nodes")
	}
	w.Flush()
	fmt.Println()

	// Resources Section
	fmt.Println("💻 RESOURCES")
	fmt.Println(strings.Repeat("─", 40))
	fmt.Fprintf(w, "  GPUs:\t%d/%d available\t%s\n",
		status.AvailableGPUs, status.TotalGPUs,
		resourceBar(status.AvailableGPUs, status.TotalGPUs))
	fmt.Fprintf(w, "  CPUs:\t%d/%d available\t%s\n",
		status.AvailableCPUs, status.TotalCPUs,
		resourceBar(status.AvailableCPUs, status.TotalCPUs))
	fmt.Fprintf(w, "  Memory:\t%dGB/%dGB available\t%s\n",
		status.AvailableMemGB, status.TotalMemoryGB,
		resourceBar(status.AvailableMemGB, status.TotalMemoryGB))
	w.Flush()
	fmt.Println()

	// Operators Section
	fmt.Println("🔧 OPERATORS")
	fmt.Println(strings.Repeat("─", 40))
	for _, op := range status.Operators {
		icon := "✅"
		if !op.Ready {
			icon = "❌"
		}
		fmt.Fprintf(w, "  %s %s\t%d/%d pods\t%s\n", icon, op.Name, op.ReadyPods, op.Pods, op.Version)
	}
	if len(status.Operators) == 0 {
		fmt.Println("  No operators detected")
	}
	w.Flush()
	fmt.Println()

	// Kueue Section
	fmt.Println("📊 KUEUE QUEUES")
	fmt.Println(strings.Repeat("─", 40))
	if status.KueueInstalled {
		for _, q := range status.ClusterQueues {
			fmt.Fprintf(w, "  %s\tpending: %d\tadmitted: %d\n", q.Name, q.PendingWorkloads, q.AdmittedWorkloads)
		}
		if len(status.ClusterQueues) == 0 {
			fmt.Println("  No ClusterQueues configured")
		}
	} else {
		fmt.Println("  ❌ Kueue not installed")
		fmt.Println("  Run: kubectl apply -f https://github.com/kubernetes-sigs/kueue/releases/download/v0.6.0/manifests.yaml")
	}
	w.Flush()
	fmt.Println()

	// Jobs Section
	fmt.Println("📋 WORKLOADS")
	fmt.Println(strings.Repeat("─", 40))
	totalJobs := status.PendingJobs + status.RunningJobs + status.CompletedJobs + status.FailedJobs
	fmt.Fprintf(w, "  Training Jobs:\t%d total\n", totalJobs)
	fmt.Fprintf(w, "    Pending:\t%d\n", status.PendingJobs)
	fmt.Fprintf(w, "    Running:\t%d\n", status.RunningJobs)
	fmt.Fprintf(w, "    Completed:\t%d\n", status.CompletedJobs)
	fmt.Fprintf(w, "    Failed:\t%d\n", status.FailedJobs)
	fmt.Fprintf(w, "  Inference Deployments:\t%d (%d replicas)\n", status.InferenceDeployments, status.InferenceReplicas)
	w.Flush()
	fmt.Println()

	// Issues Section
	if len(status.Issues) > 0 {
		fmt.Println("⚠️  ISSUES")
		fmt.Println(strings.Repeat("─", 40))
		for _, issue := range status.Issues {
			icon := "ℹ️ "
			switch issue.Severity {
			case "error":
				icon = "❌"
			case "warning":
				icon = "⚠️ "
			}
			fmt.Printf("  %s [%s] %s\n", icon, issue.Component, issue.Message)
			if issue.Suggestion != "" {
				fmt.Printf("     └─ %s\n", issue.Suggestion)
			}
		}
		fmt.Println()
	}

	// Quick Commands
	fmt.Println("🚀 QUICK COMMANDS")
	fmt.Println(strings.Repeat("─", 40))
	fmt.Println("  Submit job:     quantum submit <script>")
	fmt.Println("  List jobs:      quantum queue")
	fmt.Println("  View logs:      quantum logs <job-id>")
	fmt.Println("  Cancel job:     quantum cancel <job-id>")
	fmt.Println("  Deploy service: quantum deploy <name> --model <model>")
	fmt.Println()
}

func resourceBar(available, total int) string {
	if total == 0 {
		return "[░░░░░░░░░░]"
	}

	used := total - available
	usedPercent := float64(used) / float64(total)
	barWidth := 10
	filledWidth := int(usedPercent * float64(barWidth))

	if filledWidth > barWidth {
		filledWidth = barWidth
	}

	bar := strings.Repeat("█", filledWidth) + strings.Repeat("░", barWidth-filledWidth)
	return fmt.Sprintf("[%s] %.0f%% used", bar, usedPercent*100)
}

// PrintCompactStatus prints a compact one-line status
func PrintCompactStatus(status *SystemStatus) {
	var parts []string

	// Cluster
	if status.ClusterConnected {
		parts = append(parts, fmt.Sprintf("Cluster: ✅ %s", status.ClusterName))
	} else {
		parts = append(parts, "Cluster: ❌")
	}

	// GPUs
	parts = append(parts, fmt.Sprintf("GPUs: %d/%d", status.AvailableGPUs, status.TotalGPUs))

	// Jobs
	parts = append(parts, fmt.Sprintf("Jobs: %d running, %d pending", status.RunningJobs, status.PendingJobs))

	// Inference
	if status.InferenceDeployments > 0 {
		parts = append(parts, fmt.Sprintf("Inference: %d deployments", status.InferenceDeployments))
	}

	// Health
	parts = append(parts, status.OverallHealth.String())

	fmt.Println(strings.Join(parts, " | "))
}

// PrintJobTable prints jobs in a table format
func PrintJobTable(jobs []JobSummary) {
	if len(jobs) == 0 {
		fmt.Println("\n📭 No jobs found")
		fmt.Println("\n   Submit a job: quantum submit <script>")
		fmt.Println("   See examples:  ls examples/")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)

	fmt.Println()
	fmt.Fprintf(w, "JOB ID\tNAME\tSTATUS\tGPUs\tNODES\tRUNTIME\tQUEUE\n")
	fmt.Fprintf(w, "──────\t────\t──────\t────\t─────\t───────\t─────\n")

	for _, job := range jobs {
		status := formatJobStatus(job.Status)
		runtime := formatRuntime(job.Runtime)
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\t%s\t%s\n",
			job.ID, truncate(job.Name, 20), status, job.GPUs, job.Nodes, runtime, job.Queue)
	}

	w.Flush()
	fmt.Printf("\nTotal: %d jobs\n", len(jobs))
}

// JobSummary is a summary of a job for display
type JobSummary struct {
	ID        string
	Name      string
	Status    string
	GPUs      int
	Nodes     int
	Runtime   time.Duration
	Queue     string
	User      string
	Framework string
}

func formatJobStatus(status string) string {
	switch strings.ToLower(status) {
	case "running":
		return "🟢 Running"
	case "pending":
		return "🟡 Pending"
	case "completed", "succeeded":
		return "✅ Done"
	case "failed":
		return "❌ Failed"
	case "cancelled", "canceled":
		return "⚪ Cancelled"
	default:
		return status
	}
}

func formatRuntime(d time.Duration) string {
	if d == 0 {
		return "-"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	return fmt.Sprintf("%dd%dh", days, hours)
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// PrintInferenceTable prints inference deployments in a table format
func PrintInferenceTable(deployments []InferenceSummary) {
	if len(deployments) == 0 {
		fmt.Println("\n📭 No inference deployments found")
		fmt.Println("\n   Deploy a model: quantum deploy <name> --model <model>")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)

	fmt.Println()
	fmt.Fprintf(w, "NAME\tMODEL\tREPLICAS\tGPUs\tREQ/s\tP99 LATENCY\tSTATUS\n")
	fmt.Fprintf(w, "────\t─────\t────────\t────\t─────\t───────────\t──────\n")

	for _, d := range deployments {
		status := formatDeploymentStatus(d.Ready, d.Desired)
		fmt.Fprintf(w, "%s\t%s\t%d/%d\t%d\t%.1f\t%s\t%s\n",
			d.Name, truncate(d.Model, 25), d.Ready, d.Desired, d.GPUs,
			d.RequestsPerSec, formatLatency(d.P99Latency), status)
	}

	w.Flush()
	fmt.Printf("\nTotal: %d deployments\n", len(deployments))
}

// InferenceSummary is a summary of an inference deployment
type InferenceSummary struct {
	Name           string
	Model          string
	Ready          int
	Desired        int
	GPUs           int
	RequestsPerSec float64
	P99Latency     time.Duration
	URL            string
}

func formatDeploymentStatus(ready, desired int) string {
	if ready == desired && ready > 0 {
		return "🟢 Ready"
	}
	if ready > 0 {
		return "🟡 Scaling"
	}
	return "🔴 Starting"
}

func formatLatency(d time.Duration) string {
	if d == 0 {
		return "-"
	}
	if d < time.Millisecond {
		return fmt.Sprintf("%dµs", d.Microseconds())
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

// PrintCostSummary prints cost information
func PrintCostSummary(costs []CostEntry) {
	if len(costs) == 0 {
		fmt.Println("\n💰 No cost data available")
		return
	}

	// Sort by cost descending
	sort.Slice(costs, func(i, j int) bool {
		return costs[i].Cost > costs[j].Cost
	})

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)

	fmt.Println()
	fmt.Println("💰 COST SUMMARY (Last 24 hours)")
	fmt.Println(strings.Repeat("─", 50))
	fmt.Fprintf(w, "RESOURCE\tCLOUD\tCOST\tSAVINGS\n")
	fmt.Fprintf(w, "────────\t─────\t────\t───────\n")

	var totalCost, totalSavings float64
	for _, c := range costs {
		fmt.Fprintf(w, "%s\t%s\t$%.2f\t$%.2f\n", c.Resource, c.Cloud, c.Cost, c.Savings)
		totalCost += c.Cost
		totalSavings += c.Savings
	}

	fmt.Fprintf(w, "────────\t─────\t────\t───────\n")
	fmt.Fprintf(w, "TOTAL\t\t$%.2f\t$%.2f\n", totalCost, totalSavings)

	w.Flush()

	if totalSavings > 0 {
		savingsPercent := (totalSavings / (totalCost + totalSavings)) * 100
		fmt.Printf("\n✅ You saved %.0f%% with Quantum optimization!\n", savingsPercent)
	}
}

// CostEntry represents a cost line item
type CostEntry struct {
	Resource string
	Cloud    string
	Cost     float64
	Savings  float64
}
