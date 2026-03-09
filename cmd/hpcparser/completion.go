package main

import (
	"os"

	"github.com/spf13/cobra"
)

var completionCmd = &cobra.Command{
	Use:   "completion [bash|zsh|fish|powershell]",
	Short: "Generate shell completion scripts",
	Long: `Generate shell completion scripts for hpcparser.

Bash:
  # Load completions in current shell
  source <(hpcparser completion bash)

  # Install completions system-wide (Linux)
  hpcparser completion bash > /etc/bash_completion.d/hpcparser

  # Install completions via Homebrew (macOS)
  hpcparser completion bash > $(brew --prefix)/etc/bash_completion.d/hpcparser

Zsh:
  # Load completions in current shell
  source <(hpcparser completion zsh)

  # Install completions system-wide
  hpcparser completion zsh > "${fpath[1]}/_hpcparser"

Fish:
  # Load completions in current shell
  hpcparser completion fish | source

  # Install completions for current user
  hpcparser completion fish > ~/.config/fish/completions/hpcparser.fish
`,
	DisableFlagsInUseLine: true,
	ValidArgs:             []string{"bash", "zsh", "fish", "powershell"},
	Args:                  cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
	RunE: func(cmd *cobra.Command, args []string) error {
		switch args[0] {
		case "bash":
			return rootCmd.GenBashCompletion(os.Stdout)
		case "zsh":
			return rootCmd.GenZshCompletion(os.Stdout)
		case "fish":
			return rootCmd.GenFishCompletion(os.Stdout, true)
		case "powershell":
			return rootCmd.GenPowerShellCompletionWithDesc(os.Stdout)
		}
		return nil
	},
}
