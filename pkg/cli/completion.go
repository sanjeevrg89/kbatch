// Package cli provides CLI utilities for Quantum
package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// AddCompletionCommand adds completion commands to the root command
func AddCompletionCommand(rootCmd *cobra.Command) {
	completionCmd := &cobra.Command{
		Use:   "completion [bash|zsh|fish|powershell]",
		Short: "Generate shell completion scripts",
		Long: `Generate shell completion scripts for Quantum CLI.

To enable completions:

Bash:
  # Add to ~/.bashrc:
  source <(quantum completion bash)

  # Or install system-wide:
  quantum completion bash > /etc/bash_completion.d/quantum

Zsh:
  # Add to ~/.zshrc:
  source <(quantum completion zsh)

  # Or if using Oh My Zsh, add to ~/.oh-my-zsh/completions:
  quantum completion zsh > ~/.oh-my-zsh/completions/_quantum

Fish:
  quantum completion fish > ~/.config/fish/completions/quantum.fish

PowerShell:
  quantum completion powershell >> $PROFILE
`,
		DisableFlagsInUseLine: true,
		ValidArgs:             []string{"bash", "zsh", "fish", "powershell"},
		Args:                  cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch args[0] {
			case "bash":
				return cmd.Root().GenBashCompletion(os.Stdout)
			case "zsh":
				return cmd.Root().GenZshCompletion(os.Stdout)
			case "fish":
				return cmd.Root().GenFishCompletion(os.Stdout, true)
			case "powershell":
				return cmd.Root().GenPowerShellCompletionWithDesc(os.Stdout)
			}
			return nil
		},
	}

	rootCmd.AddCommand(completionCmd)
}

// RegisterDynamicCompletions registers dynamic completion functions
func RegisterDynamicCompletions(rootCmd *cobra.Command) {
	// Job ID completion
	jobIDCompletion := func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		// Get running/pending jobs for completion
		jobs := getRecentJobIDs()
		return jobs, cobra.ShellCompDirectiveNoFileComp
	}

	// Queue name completion
	queueCompletion := func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		queues := getAvailableQueues()
		return queues, cobra.ShellCompDirectiveNoFileComp
	}

	// Framework completion
	frameworkCompletion := func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		frameworks := []string{
			"pytorch", "tensorflow", "jax", "mpi", "horovod", "deepspeed",
			"ray", "spark", "dask", "vllm", "kserve", "triton",
		}
		return frameworks, cobra.ShellCompDirectiveNoFileComp
	}

	// GPU type completion
	gpuTypeCompletion := func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		gpuTypes := []string{
			"A100", "H100", "H200", "L40S", "L4",
			"MI300X", "MI250X",
			"TPUv5e", "TPUv4",
			"Trainium2", "Inferentia2",
			"Gaudi3", "Gaudi2",
		}
		return gpuTypes, cobra.ShellCompDirectiveNoFileComp
	}

	// Cloud provider completion
	cloudCompletion := func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		clouds := []string{"aws", "gcp", "azure", "oracle", "lambda", "coreweave"}
		return clouds, cobra.ShellCompDirectiveNoFileComp
	}

	// Deployment name completion
	deploymentCompletion := func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		deployments := getInferenceDeployments()
		return deployments, cobra.ShellCompDirectiveNoFileComp
	}

	// Register completions on subcommands
	for _, cmd := range rootCmd.Commands() {
		switch cmd.Name() {
		case "logs", "cancel", "dev":
			cmd.ValidArgsFunction = jobIDCompletion

		case "submit":
			// Script files
			cmd.ValidArgsFunction = func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
				return nil, cobra.ShellCompDirectiveDefault // Use default file completion
			}
			// Flags
			if f := cmd.Flags().Lookup("queue"); f != nil {
				cmd.RegisterFlagCompletionFunc("queue", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
					return queueCompletion(cmd, args, toComplete)
				})
			}
			if f := cmd.Flags().Lookup("type"); f != nil {
				cmd.RegisterFlagCompletionFunc("type", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
					return frameworkCompletion(cmd, args, toComplete)
				})
			}
			if f := cmd.Flags().Lookup("gpu-type"); f != nil {
				cmd.RegisterFlagCompletionFunc("gpu-type", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
					return gpuTypeCompletion(cmd, args, toComplete)
				})
			}
			if f := cmd.Flags().Lookup("cloud"); f != nil {
				cmd.RegisterFlagCompletionFunc("cloud", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
					return cloudCompletion(cmd, args, toComplete)
				})
			}

		case "deploy":
			if f := cmd.Flags().Lookup("gpu-type"); f != nil {
				cmd.RegisterFlagCompletionFunc("gpu-type", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
					return gpuTypeCompletion(cmd, args, toComplete)
				})
			}
			if f := cmd.Flags().Lookup("cloud"); f != nil {
				cmd.RegisterFlagCompletionFunc("cloud", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
					return cloudCompletion(cmd, args, toComplete)
				})
			}

		case "scale", "undeploy":
			cmd.ValidArgsFunction = deploymentCompletion
		}
	}
}

// Helper functions to get dynamic completions
// These would normally query the cluster

func getRecentJobIDs() []string {
	// In a real implementation, this would query the cluster
	// For now, return empty - completions will work once connected
	return []string{}
}

func getAvailableQueues() []string {
	// Default queues
	return []string{"default", "gpu", "high-priority", "preemptible"}
}

func getInferenceDeployments() []string {
	// In a real implementation, this would query the cluster
	return []string{}
}

// InstallCompletions installs completion scripts automatically
func InstallCompletions() error {
	shell := os.Getenv("SHELL")

	switch {
	case contains(shell, "bash"):
		return installBashCompletions()
	case contains(shell, "zsh"):
		return installZshCompletions()
	case contains(shell, "fish"):
		return installFishCompletions()
	default:
		return fmt.Errorf("unknown shell: %s", shell)
	}
}

func installBashCompletions() error {
	fmt.Println("To enable bash completions, add to your ~/.bashrc:")
	fmt.Println()
	fmt.Println("  source <(quantum completion bash)")
	fmt.Println()
	return nil
}

func installZshCompletions() error {
	fmt.Println("To enable zsh completions, add to your ~/.zshrc:")
	fmt.Println()
	fmt.Println("  source <(quantum completion zsh)")
	fmt.Println()
	fmt.Println("Or if using Oh My Zsh:")
	fmt.Println()
	fmt.Println("  quantum completion zsh > ~/.oh-my-zsh/completions/_quantum")
	fmt.Println()
	return nil
}

func installFishCompletions() error {
	fmt.Println("To enable fish completions, run:")
	fmt.Println()
	fmt.Println("  quantum completion fish > ~/.config/fish/completions/quantum.fish")
	fmt.Println()
	return nil
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && s[len(s)-len(substr):] == substr
}
