package main

import (
	"os"

	"github.com/spf13/cobra"
)

var completionCmd = &cobra.Command{
	Use:   "completion [bash|zsh|fish|powershell]",
	Short: "Generate shell completion scripts",
	Long: `Generate shell completion scripts for kbatch.

Bash:
  # Load completions in current shell
  source <(kbatch completion bash)

  # Install completions system-wide (Linux)
  kbatch completion bash > /etc/bash_completion.d/kbatch

  # Install completions via Homebrew (macOS)
  kbatch completion bash > $(brew --prefix)/etc/bash_completion.d/kbatch

Zsh:
  # Load completions in current shell
  source <(kbatch completion zsh)

  # Install completions system-wide
  kbatch completion zsh > "${fpath[1]}/_kbatch"

Fish:
  # Load completions in current shell
  kbatch completion fish | source

  # Install completions for current user
  kbatch completion fish > ~/.config/fish/completions/kbatch.fish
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
