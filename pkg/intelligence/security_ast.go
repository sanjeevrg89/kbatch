package intelligence

import (
	"bytes"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// scanBashAST parses a shell script into a full Bash AST using mvdan.cc/sh/v3/syntax
// and detects structural security issues that line-by-line regex cannot reliably catch:
//   - Multi-line or indirect remote code execution pipelines (curl/wget ... | sh/bash)
//   - Obfuscated base64-decoded shell execution (base64 -d | sh/bash)
//   - Real command invocations of sudo, chmod 777/a+rwx, and eval (ignoring echo/strings)
//
// Returns true if the script parsed cleanly as Bash AST.
func scanBashAST(script string, scan *SecurityScan) bool {
	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	file, err := parser.Parse(strings.NewReader(script), "script.sh")
	if err != nil || file == nil {
		return false
	}

	printer := syntax.NewPrinter()
	render := func(n syntax.Node) string {
		var buf bytes.Buffer
		_ = printer.Print(&buf, n)
		return strings.TrimSpace(buf.String())
	}

	syntax.Walk(file, func(node syntax.Node) bool {
		if node == nil {
			return false
		}

		switch n := node.(type) {
		case *syntax.BinaryCmd:
			if n.Op == syntax.Pipe || n.Op == syntax.PipeAll {
				line := int(n.Pos().Line())
				leftCmds := collectPipeCommandNames(n.X)
				rightCmds := collectPipeCommandNames(n.Y)

				// Detect curl/wget piped (directly or through tee/sudo) into a shell.
				if containsAnySlice(leftCmds, "curl", "wget") &&
					containsAnySlice(rightCmds, "sh", "bash", "zsh", "dash") {
					scan.addFinding(SeverityCritical, "code-injection",
						"Piping remote download directly into shell (curl/wget | sh)",
						line, render(n),
						"Download the script, verify its SHA-256 checksum, and bake dependencies into the container image")
				}

				// Detect obfuscated base64 decode piped into a shell.
				if containsAnySlice(leftCmds, "base64") &&
					containsAnySlice(rightCmds, "sh", "bash", "zsh", "dash") {
					scan.addFinding(SeverityCritical, "code-injection",
						"Piping base64-decoded payload into shell (obfuscated execution)",
						line, render(n),
						"Avoid obfuscated shell payloads; place readable, version-controlled scripts in the container image")
				}
			}

		case *syntax.CallExpr:
			if len(n.Args) == 0 {
				return true
			}
			cmdName := literalWord(n.Args[0])
			line := int(n.Pos().Line())
			evidence := render(n)

			switch cmdName {
			case "sudo":
				scan.addFinding(SeverityHigh, "privilege-escalation",
					"Use of sudo detected",
					line, evidence,
					"Avoid sudo in container scripts; configure required permissions in the Dockerfile or PodSecurityContext")
			case "eval":
				scan.addFinding(SeverityMedium, "code-injection",
					"Use of eval detected; potential code injection risk",
					line, evidence,
					"Replace eval with safer alternatives; validate all inputs before execution")
			case "chmod":
				for _, arg := range n.Args[1:] {
					v := literalWord(arg)
					if v == "777" || v == "0777" || v == "a+rwx" {
						scan.addFinding(SeverityHigh, "privilege-escalation",
							"chmod 777/a+rwx grants world-readable/writable permissions",
							line, evidence,
							"Use least-privilege permissions (e.g. chmod 750) instead of 777")
						break
					}
				}
			}
		}
		return true
	})

	return true
}

func literalWord(w *syntax.Word) string {
	if w == nil {
		return ""
	}
	if lit := w.Lit(); lit != "" {
		return lit
	}
	var b strings.Builder
	for _, part := range w.Parts {
		if l, ok := part.(*syntax.Lit); ok {
			b.WriteString(l.Value)
		}
	}
	return b.String()
}

func collectPipeCommandNames(stmt *syntax.Stmt) []string {
	var names []string
	if stmt == nil {
		return names
	}
	syntax.Walk(stmt, func(n syntax.Node) bool {
		if call, ok := n.(*syntax.CallExpr); ok && len(call.Args) > 0 {
			for i, arg := range call.Args {
				lit := literalWord(arg)
				if lit == "" {
					continue
				}
				// Include the command name, plus the target command after sudo/env.
				if i == 0 {
					names = append(names, baseCmdName(lit))
				} else if baseCmdName(literalWord(call.Args[0])) == "sudo" && !strings.HasPrefix(lit, "-") {
					names = append(names, baseCmdName(lit))
					break
				}
			}
		}
		return true
	})
	return names
}

func baseCmdName(cmd string) string {
	if idx := strings.LastIndex(cmd, "/"); idx >= 0 {
		return cmd[idx+1:]
	}
	return cmd
}

func containsAnySlice(items []string, targets ...string) bool {
	for _, it := range items {
		for _, t := range targets {
			if it == t {
				return true
			}
		}
	}
	return false
}
