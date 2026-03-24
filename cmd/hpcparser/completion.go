package main

import (
	"os"

	"github.com/spf13/cobra"
)

var completionCmd = &cobra.Command{
	Use:   "completion [bash|zsh|fish|powershell]",
	Short: "Generate shell completion scripts",
	Long: `Generate shell completion scripts for taksha.

Bash:
  # Load completions in current shell
  source <(taksha completion bash)

  # Install completions system-wide (Linux)
  taksha completion bash > /etc/bash_completion.d/taksha

  # Install completions via Homebrew (macOS)
  taksha completion bash > $(brew --prefix)/etc/bash_completion.d/taksha

Zsh:
  # Load completions in current shell
  source <(taksha completion zsh)

  # Install completions system-wide
  taksha completion zsh > "${fpath[1]}/_taksha"

Fish:
  # Load completions in current shell
  taksha completion fish | source

  # Install completions for current user
  taksha completion fish > ~/.config/fish/completions/taksha.fish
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
