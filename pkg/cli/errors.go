// Package cli provides CLI utilities for Quantum
package cli

import (
	"fmt"
	"os"
	"strings"
)

// CLIError is an error with suggestions for fixing
type CLIError struct {
	Message     string
	Cause       error
	Suggestions []string
	DocsLink    string
	ExitCode    int
}

func (e *CLIError) Error() string {
	return e.Message
}

// PrintError prints a formatted error with suggestions
func PrintError(err error) {
	if cliErr, ok := err.(*CLIError); ok {
		printCLIError(cliErr)
	} else {
		fmt.Fprintf(os.Stderr, "\n❌ Error: %v\n", err)
	}
}

func printCLIError(e *CLIError) {
	fmt.Fprintf(os.Stderr, "\n❌ Error: %s\n", e.Message)

	if e.Cause != nil {
		fmt.Fprintf(os.Stderr, "\n   Cause: %v\n", e.Cause)
	}

	if len(e.Suggestions) > 0 {
		fmt.Fprintf(os.Stderr, "\n💡 Suggestions:\n")
		for _, s := range e.Suggestions {
			fmt.Fprintf(os.Stderr, "   • %s\n", s)
		}
	}

	if e.DocsLink != "" {
		fmt.Fprintf(os.Stderr, "\n📚 Documentation: %s\n", e.DocsLink)
	}

	fmt.Fprintln(os.Stderr)
}

// Common error constructors

// ErrScriptNotFound returns an error for missing script files
func ErrScriptNotFound(path string) *CLIError {
	return &CLIError{
		Message: fmt.Sprintf("Script file not found: %s", path),
		Suggestions: []string{
			"Check that the file path is correct",
			"Use an absolute path if the relative path isn't working",
			fmt.Sprintf("Run: ls -la %s", path),
		},
		ExitCode: 1,
	}
}

// ErrParseScript returns an error for script parsing failures
func ErrParseScript(path string, cause error) *CLIError {
	return &CLIError{
		Message: fmt.Sprintf("Failed to parse script: %s", path),
		Cause:   cause,
		Suggestions: []string{
			"Ensure the script has valid HPC directives (#SBATCH, #BSUB, #PBS, or #$)",
			"Check for syntax errors in the resource specifications",
			"Verify the script is a valid shell script",
			"Run: quantum submit --validate <script> to check for issues",
		},
		DocsLink: "docs/migrate-from-slurm.md",
		ExitCode: 1,
	}
}

// ErrNoCluster returns an error when Kubernetes cluster is not accessible
func ErrNoCluster() *CLIError {
	return &CLIError{
		Message: "Cannot connect to Kubernetes cluster",
		Suggestions: []string{
			"Deploy a cluster: cd infrastructure/aws && terraform apply",
			"Configure kubectl: aws eks update-kubeconfig --name <cluster> --region <region>",
			"Verify access: kubectl get nodes",
			"Check your kubeconfig: echo $KUBECONFIG",
		},
		DocsLink: "QUICKSTART.md",
		ExitCode: 1,
	}
}

// ErrJobNotFound returns an error when a job cannot be found
func ErrJobNotFound(jobID string) *CLIError {
	return &CLIError{
		Message: fmt.Sprintf("Job not found: %s", jobID),
		Suggestions: []string{
			"List all jobs: quantum queue",
			"Check if the job was already completed or cancelled",
			"Verify you're connected to the correct cluster",
			fmt.Sprintf("Search by name: quantum queue --name %s", jobID),
		},
		ExitCode: 1,
	}
}

// ErrSubmissionFailed returns an error when job submission fails
func ErrSubmissionFailed(cause error) *CLIError {
	suggestions := []string{
		"Check that required operators are installed: kubectl get pods -n kubeflow",
		"Verify Kueue is configured: kubectl get clusterqueues",
		"Check cluster resources: kubectl top nodes",
		"View recent events: kubectl get events --sort-by='.lastTimestamp'",
	}

	// Add specific suggestions based on error message
	errStr := cause.Error()
	if strings.Contains(errStr, "forbidden") {
		suggestions = append([]string{
			"Check your RBAC permissions: kubectl auth can-i create pytorchjobs",
		}, suggestions...)
	}
	if strings.Contains(errStr, "not found") {
		suggestions = append([]string{
			"The required CRD may not be installed",
			"Install operators: kubectl apply -f infrastructure/operators/",
		}, suggestions...)
	}
	if strings.Contains(errStr, "quota") || strings.Contains(errStr, "exceeded") {
		suggestions = append([]string{
			"You may have hit a resource quota limit",
			"Check quotas: kubectl describe resourcequota",
			"Request a quota increase from your admin",
		}, suggestions...)
	}

	return &CLIError{
		Message:     "Job submission failed",
		Cause:       cause,
		Suggestions: suggestions,
		DocsLink:    "TROUBLESHOOTING.md",
		ExitCode:    1,
	}
}

// ErrOperatorNotInstalled returns an error when a required operator is missing
func ErrOperatorNotInstalled(operator string, workloadType string) *CLIError {
	installCmd := fmt.Sprintf("kubectl apply -f https://github.com/kubeflow/training-operator/releases/download/v1.7.0/training-operator.yaml")

	switch operator {
	case "training-operator":
		installCmd = "kubectl apply -f https://github.com/kubeflow/training-operator/releases/download/v1.7.0/training-operator.yaml"
	case "ray-operator":
		installCmd = "helm install kuberay-operator kuberay/kuberay-operator"
	case "spark-operator":
		installCmd = "helm install spark-operator spark-operator/spark-operator"
	case "mpi-operator":
		installCmd = "kubectl apply -f https://raw.githubusercontent.com/kubeflow/mpi-operator/master/deploy/v2beta1/mpi-operator.yaml"
	}

	return &CLIError{
		Message: fmt.Sprintf("Required operator not installed for %s workloads", workloadType),
		Suggestions: []string{
			fmt.Sprintf("Install %s: %s", operator, installCmd),
			"Or deploy full infrastructure: cd infrastructure/aws && terraform apply",
			"Check operator status: kubectl get pods -n kubeflow",
		},
		DocsLink: "docs/deployment.md",
		ExitCode: 1,
	}
}

// ErrInvalidConfig returns an error for invalid configuration
func ErrInvalidConfig(field string, value string, expected string) *CLIError {
	return &CLIError{
		Message: fmt.Sprintf("Invalid configuration: %s = %s", field, value),
		Suggestions: []string{
			fmt.Sprintf("Expected: %s", expected),
			"Check the script directives",
			"See examples in examples/ directory",
		},
		ExitCode: 1,
	}
}

// ErrAuthenticationFailed returns an error for authentication failures
func ErrAuthenticationFailed() *CLIError {
	return &CLIError{
		Message: "Authentication failed",
		Suggestions: []string{
			"Set your API key: export QUANTUM_API_KEY=qhpc_...",
			"Or pass it directly: quantum --api-key <key> <command>",
			"Get an API key from your admin",
		},
		ExitCode: 1,
	}
}

// ErrRateLimited returns an error when rate limited
func ErrRateLimited(retryAfter int) *CLIError {
	return &CLIError{
		Message: "Rate limit exceeded",
		Suggestions: []string{
			fmt.Sprintf("Retry after %d seconds", retryAfter),
			"Consider batching your requests",
			"Contact support if you need higher limits",
		},
		ExitCode: 1,
	}
}

// ErrTimeout returns an error for timeouts
func ErrTimeout(operation string) *CLIError {
	return &CLIError{
		Message: fmt.Sprintf("Operation timed out: %s", operation),
		Suggestions: []string{
			"Check cluster health: kubectl get nodes",
			"Check for resource pressure: kubectl top nodes",
			"Try increasing the timeout: quantum --timeout 120s <command>",
			"Check network connectivity to the cluster",
		},
		ExitCode: 1,
	}
}

// ErrInsufficientResources returns an error when resources are unavailable
func ErrInsufficientResources(resource string, requested int, available int) *CLIError {
	return &CLIError{
		Message: fmt.Sprintf("Insufficient %s: requested %d, available %d", resource, requested, available),
		Suggestions: []string{
			"Wait for other jobs to complete: quantum queue",
			"Request fewer resources in your script",
			"Scale up the cluster",
			fmt.Sprintf("Check %s availability: kubectl describe nodes | grep %s", resource, resource),
		},
		ExitCode: 1,
	}
}

// ErrUnsupportedWorkload returns an error for unsupported workload types
func ErrUnsupportedWorkload(workloadType string) *CLIError {
	supported := []string{
		"PyTorch", "TensorFlow", "JAX", "MPI", "Horovod", "DeepSpeed",
		"Ray", "Spark", "Dask", "vLLM", "KServe", "Triton",
	}

	return &CLIError{
		Message: fmt.Sprintf("Unsupported workload type: %s", workloadType),
		Suggestions: []string{
			fmt.Sprintf("Supported types: %s", strings.Join(supported, ", ")),
			"Check your script for framework detection hints",
			"Add explicit type: quantum submit --type pytorch <script>",
		},
		DocsLink: "docs/frameworks.md",
		ExitCode: 1,
	}
}

// WarningBox prints a warning box
func WarningBox(title string, messages []string) {
	width := 60
	fmt.Printf("\n╭%s╮\n", strings.Repeat("─", width))
	fmt.Printf("│ ⚠️  %-*s│\n", width-4, title)
	fmt.Printf("├%s┤\n", strings.Repeat("─", width))
	for _, msg := range messages {
		// Word wrap long messages
		wrapped := wrapText(msg, width-4)
		for _, line := range wrapped {
			fmt.Printf("│ %-*s│\n", width-2, line)
		}
	}
	fmt.Printf("╰%s╯\n\n", strings.Repeat("─", width))
}

// InfoBox prints an info box
func InfoBox(title string, messages []string) {
	width := 60
	fmt.Printf("\n╭%s╮\n", strings.Repeat("─", width))
	fmt.Printf("│ ℹ️  %-*s│\n", width-4, title)
	fmt.Printf("├%s┤\n", strings.Repeat("─", width))
	for _, msg := range messages {
		wrapped := wrapText(msg, width-4)
		for _, line := range wrapped {
			fmt.Printf("│ %-*s│\n", width-2, line)
		}
	}
	fmt.Printf("╰%s╯\n\n", strings.Repeat("─", width))
}

// SuccessBox prints a success box
func SuccessBox(title string, messages []string) {
	width := 60
	fmt.Printf("\n╭%s╮\n", strings.Repeat("─", width))
	fmt.Printf("│ ✅ %-*s│\n", width-4, title)
	fmt.Printf("├%s┤\n", strings.Repeat("─", width))
	for _, msg := range messages {
		wrapped := wrapText(msg, width-4)
		for _, line := range wrapped {
			fmt.Printf("│ %-*s│\n", width-2, line)
		}
	}
	fmt.Printf("╰%s╯\n\n", strings.Repeat("─", width))
}

func wrapText(text string, width int) []string {
	if len(text) <= width {
		return []string{text}
	}

	var lines []string
	words := strings.Fields(text)
	currentLine := ""

	for _, word := range words {
		if len(currentLine)+len(word)+1 <= width {
			if currentLine == "" {
				currentLine = word
			} else {
				currentLine += " " + word
			}
		} else {
			if currentLine != "" {
				lines = append(lines, currentLine)
			}
			currentLine = word
		}
	}

	if currentLine != "" {
		lines = append(lines, currentLine)
	}

	return lines
}
