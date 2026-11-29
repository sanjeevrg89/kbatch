// Package intelligence security scanner analyzes HPC scripts for security
// vulnerabilities before deployment to Kubernetes. It performs line-by-line
// static analysis to detect hardcoded credentials, unsafe package installs,
// privilege escalation, code injection, data exposure, and dependency risks.
package intelligence

import (
	"fmt"
	"regexp"
	"strings"
)

// SecurityScan holds the full result of scanning a script.
type SecurityScan struct {
	Findings  []SecurityFinding `json:"findings"`
	Score     int               `json:"score"` // 0-100 (100 = clean)
	Summary   string            `json:"summary"`
	ASTParsed bool              `json:"ast_parsed"`
}

// SecurityFinding represents a single security issue detected in a script.
type SecurityFinding struct {
	Severity    SecuritySeverity `json:"severity"`
	Category    string           `json:"category"`
	Description string           `json:"description"`
	Line        int              `json:"line"`
	Evidence    string           `json:"evidence"`
	Remediation string           `json:"remediation"`
}

// SecuritySeverity indicates how severe a finding is.
type SecuritySeverity string

const (
	SeverityCritical SecuritySeverity = "critical"
	SeverityHigh     SecuritySeverity = "high"
	SeverityMedium   SecuritySeverity = "medium"
	SeverityLow      SecuritySeverity = "low"
	SeverityInfo     SecuritySeverity = "info"
)

// severityPenalty maps each severity to the score deduction it causes.
var severityPenalty = map[SecuritySeverity]int{
	SeverityCritical: 25,
	SeverityHigh:     15,
	SeverityMedium:   10,
	SeverityLow:      5,
	SeverityInfo:     0,
}

// Precompiled regexes for credential detection.
var (
	reAWSKey       = regexp.MustCompile(`AKIA[0-9A-Z]{16}`)
	reAWSSecret    = regexp.MustCompile(`(?i)aws_secret_access_key\s*=\s*['"]?[A-Za-z0-9/+=]{30,}['"]?`)
	reHFToken      = regexp.MustCompile(`\bhf_[A-Za-z0-9]{20,}\b`)
	reGitHubToken  = regexp.MustCompile(`\b(?:ghp_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{20,})\b`)
	reOpenAIKey    = regexp.MustCompile(`\bsk-(?:proj-|ant-)?[A-Za-z0-9_-]{20,}\b`)
	rePassword     = regexp.MustCompile(`(?i)password\s*=\s*['"][^'"]+['"]`)
	reAPIKey       = regexp.MustCompile(`(?i)api_key\s*=\s*['"][^'"]+['"]`)
	reToken        = regexp.MustCompile(`(?i)token\s*=\s*['"][^'"]{11,}['"]`)
	rePrivateKey   = regexp.MustCompile(`-----BEGIN.*PRIVATE KEY-----`)
	reCurlPipeBash = regexp.MustCompile(`\b(?:curl|wget)\b[^|\n]*\|\s*(?:sudo\s+)?(?:ba)?sh\b`)

	// Unsafe pip patterns.
	rePipInstall       = regexp.MustCompile(`pip\s+install\s+`)
	rePipTrustedHost   = regexp.MustCompile(`pip\s+install\s+.*--trusted-host`)
	rePipHTTP          = regexp.MustCompile(`pip\s+install\s+.*https?://`)
	rePipEditableGit   = regexp.MustCompile(`pip\s+install\s+.*-e\s+git\+`)
	rePipVersionPinned = regexp.MustCompile(`==`)
	rePipFlag          = regexp.MustCompile(`^-`)
	rePipRequirements  = regexp.MustCompile(`-r\s+\S*requirements`)

	// Privilege escalation patterns.
	reSudo     = regexp.MustCompile(`\bsudo\b`)
	reChmod777 = regexp.MustCompile(`chmod\s+(777|a\+rwx)\b`)
	reSetuid   = regexp.MustCompile(`\b(setuid|setgid)\b`)
	reUserRoot = regexp.MustCompile(`(?i)USER\s+root`)

	// Code injection patterns.
	reEvalBash   = regexp.MustCompile(`\beval\b`)
	reExecPython = regexp.MustCompile(`\bexec\s*\(`)
	reShellTrue  = regexp.MustCompile(`subprocess\.call\(.*shell\s*=\s*True`)

	// Data exposure patterns.
	reCurlHTTP     = regexp.MustCompile(`\bcurl\b.*\bhttp://`)
	reWgetHTTP     = regexp.MustCompile(`\bwget\b.*\bhttp://`)
	reCurlInsecure = regexp.MustCompile(`\bcurl\b.*(\s--insecure\b|\s-k\b)`)
	reTmpSensitive = regexp.MustCompile(`/tmp/\S*(password|secret|key|token|cred)`)

	// Dependency risk patterns.
	reRequirementsNoHash = regexp.MustCompile(`pip\s+install\s+.*-r\s+\S*requirements\S*`)
	reCondaInstall       = regexp.MustCompile(`conda\s+install\b`)
	reCondaChannel       = regexp.MustCompile(`-c\s+\S+|--channel\s+\S+`)
	reNPMInstall         = regexp.MustCompile(`npm\s+install\b`)
)

// ScanScript performs Bash AST + static secret/dependency analysis of an HPC
// script and returns all findings plus a computed security score (0-100).
func ScanScript(script string) *SecurityScan {
	scan := &SecurityScan{Score: 100}

	// Pass 1: Real Bash AST analysis (handles multi-line pipes, ignores echo/strings).
	scan.ASTParsed = scanBashAST(script, scan)

	lines := strings.Split(script, "\n")

	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)

		// Skip empty lines.
		if trimmed == "" {
			continue
		}

		isComment := strings.HasPrefix(trimmed, "#")

		// --- 1. Hardcoded credentials (CRITICAL) ---
		// AWS keys are always flagged, even in comments.
		if loc := reAWSKey.FindString(line); loc != "" {
			scan.addFinding(SeverityCritical, "hardcoded-credentials",
				"Hardcoded AWS access key detected",
				lineNum, line,
				"Use environment variables or a secrets manager (e.g. AWS Secrets Manager, Vault) instead of hardcoding credentials")
		}

		// Private keys are always flagged.
		if rePrivateKey.MatchString(line) {
			scan.addFinding(SeverityCritical, "hardcoded-credentials",
				"Private key material embedded in script",
				lineNum, line,
				"Mount private keys from Kubernetes secrets or a secrets manager; never embed them in scripts")
		}

		// HuggingFace, GitHub, OpenAI/Anthropic, and AWS secret keys are always flagged.
		if reAWSSecret.MatchString(line) {
			scan.addFinding(SeverityCritical, "hardcoded-credentials",
				"Hardcoded AWS secret access key detected",
				lineNum, line,
				"Use IAM roles (IRSA/Workload Identity) or Kubernetes secrets instead of embedding AWS_SECRET_ACCESS_KEY")
		}
		if reHFToken.MatchString(line) {
			scan.addFinding(SeverityCritical, "hardcoded-credentials",
				"Hardcoded HuggingFace token detected",
				lineNum, line,
				"Inject HF_TOKEN via Kubernetes Secret rather than hardcoding in job scripts")
		}
		if reGitHubToken.MatchString(line) {
			scan.addFinding(SeverityCritical, "hardcoded-credentials",
				"Hardcoded GitHub personal access token detected",
				lineNum, line,
				"Store GitHub tokens in a secrets manager or CI secret and inject at runtime")
		}
		if reOpenAIKey.MatchString(line) {
			scan.addFinding(SeverityCritical, "hardcoded-credentials",
				"Hardcoded API secret key (sk-*) detected",
				lineNum, line,
				"Inject model API keys via Kubernetes Secrets or a secrets manager")
		}

		// Remote code execution via curl|sh or wget|bash (CRITICAL).
		if !isComment && reCurlPipeBash.MatchString(line) {
			scan.addFinding(SeverityCritical, "code-injection",
				"Piping remote download directly into shell (curl/wget | sh)",
				lineNum, line,
				"Download the script, verify its SHA-256 checksum, and bake dependencies into the container image")
		}

		// Password, API key, and token only flagged outside comments.
		if !isComment {
			if rePassword.MatchString(line) {
				scan.addFinding(SeverityCritical, "hardcoded-credentials",
					"Hardcoded password detected",
					lineNum, line,
					"Use environment variables or Kubernetes secrets for passwords")
			}
			if reAPIKey.MatchString(line) {
				scan.addFinding(SeverityCritical, "hardcoded-credentials",
					"Hardcoded API key detected",
					lineNum, line,
					"Store API keys in a secrets manager and inject via environment variables")
			}
			if reToken.MatchString(line) {
				scan.addFinding(SeverityCritical, "hardcoded-credentials",
					"Hardcoded token detected",
					lineNum, line,
					"Use Kubernetes secrets or a vault for tokens; do not embed them in scripts")
			}
		}

		// --- 2. Unsafe pip installs (HIGH) ---
		if rePipInstall.MatchString(line) && !isComment {
			if rePipTrustedHost.MatchString(line) {
				scan.addFinding(SeverityHigh, "unsafe-pip-install",
					"pip install with --trusted-host disables TLS verification",
					lineNum, line,
					"Remove --trusted-host and use a properly signed package index")
			}
			if rePipHTTP.MatchString(line) {
				scan.addFinding(SeverityHigh, "unsafe-pip-install",
					"pip install from non-PyPI HTTP source",
					lineNum, line,
					"Use HTTPS URLs for package sources; configure a trusted internal PyPI mirror")
			}
			if rePipEditableGit.MatchString(line) {
				scan.addFinding(SeverityHigh, "unsafe-pip-install",
					"pip install from editable git source",
					lineNum, line,
					"Pin to a specific commit hash and verify the repository is trusted")
			}
			// Unpinned packages: only for direct package installs, not flags or requirements files.
			if !rePipTrustedHost.MatchString(line) &&
				!rePipHTTP.MatchString(line) &&
				!rePipEditableGit.MatchString(line) {
				checkUnpinnedPip(scan, line, lineNum)
			}
		}

		// --- 3. Privilege escalation (HIGH) ---
		if !isComment {
			// When Bash AST succeeded, sudo & chmod 777 are detected structurally
			// (avoiding false positives on echo "sudo" etc.). Fall back to regex only
			// for non-bash scripts.
			if !scan.ASTParsed {
				if reSudo.MatchString(line) {
					scan.addFinding(SeverityHigh, "privilege-escalation",
						"Use of sudo detected",
						lineNum, line,
						"Avoid sudo in container scripts; configure required permissions in the Dockerfile or PodSecurityContext")
				}
				if reChmod777.MatchString(line) {
					scan.addFinding(SeverityHigh, "privilege-escalation",
						"chmod 777/a+rwx grants world-readable/writable permissions",
						lineNum, line,
						"Use least-privilege permissions (e.g. chmod 750) instead of 777")
				}
			}
			if reSetuid.MatchString(line) {
				scan.addFinding(SeverityHigh, "privilege-escalation",
					"setuid/setgid usage detected",
					lineNum, line,
					"Avoid setuid/setgid; use Kubernetes SecurityContext capabilities instead")
			}
			if reUserRoot.MatchString(line) {
				scan.addFinding(SeverityHigh, "privilege-escalation",
					"Running as root user detected",
					lineNum, line,
					"Use a non-root user; set USER to a dedicated service account")
			}
		}

		// --- 4. Code injection risks (MEDIUM) ---
		if !isComment {
			if !scan.ASTParsed && reEvalBash.MatchString(line) {
				scan.addFinding(SeverityMedium, "code-injection",
					"Use of eval detected; potential code injection risk",
					lineNum, line,
					"Replace eval with safer alternatives; validate all inputs before execution")
			}
			if reExecPython.MatchString(line) {
				scan.addFinding(SeverityMedium, "code-injection",
					"Use of exec() detected; potential code injection risk",
					lineNum, line,
					"Replace exec() with explicit function calls or importlib")
			}
			if reShellTrue.MatchString(line) {
				scan.addFinding(SeverityMedium, "code-injection",
					"subprocess.call with shell=True is vulnerable to shell injection",
					lineNum, line,
					"Use subprocess.call with a list of arguments instead of shell=True")
			}
		}

		// --- 5. Data exposure (MEDIUM) ---
		if !isComment {
			if reCurlHTTP.MatchString(line) {
				scan.addFinding(SeverityMedium, "data-exposure",
					"curl to HTTP (unencrypted) URL",
					lineNum, line,
					"Use HTTPS instead of HTTP to protect data in transit")
			}
			if reWgetHTTP.MatchString(line) {
				scan.addFinding(SeverityMedium, "data-exposure",
					"wget to HTTP (unencrypted) URL",
					lineNum, line,
					"Use HTTPS instead of HTTP to protect data in transit")
			}
			if reCurlInsecure.MatchString(line) {
				scan.addFinding(SeverityMedium, "data-exposure",
					"curl with --insecure/-k disables certificate verification",
					lineNum, line,
					"Remove --insecure/-k and fix the underlying certificate issue")
			}
			if reTmpSensitive.MatchString(line) {
				scan.addFinding(SeverityMedium, "data-exposure",
					"Writing sensitive-looking data to world-readable /tmp path",
					lineNum, line,
					"Use a private directory with restricted permissions for sensitive files")
			}
		}

		// --- 6. Dependency risks (LOW) ---
		if !isComment {
			if reRequirementsNoHash.MatchString(line) && !strings.Contains(line, "--require-hashes") {
				scan.addFinding(SeverityLow, "dependency-risk",
					"pip install from requirements.txt without hash checking",
					lineNum, line,
					"Add --require-hashes to pip install and include hashes in requirements.txt")
			}
			if reCondaInstall.MatchString(line) && !reCondaChannel.MatchString(line) {
				scan.addFinding(SeverityLow, "dependency-risk",
					"conda install without channel pinning",
					lineNum, line,
					"Pin the conda channel with -c (e.g. -c conda-forge) for reproducible builds")
			}
			if reNPMInstall.MatchString(line) && !strings.Contains(line, "--package-lock") && !strings.Contains(line, "ci") {
				scan.addFinding(SeverityLow, "dependency-risk",
					"npm install without lock file enforcement",
					lineNum, line,
					"Use 'npm ci' instead of 'npm install' to ensure lock file is respected")
			}
		}
	}

	// Clamp score.
	if scan.Score < 0 {
		scan.Score = 0
	}

	// Build summary.
	scan.Summary = buildSummary(scan)
	return scan
}

// addFinding appends a deduplicated finding and adjusts the score.
func (s *SecurityScan) addFinding(severity SecuritySeverity, category, description string, line int, evidence, remediation string) {
	// Deduplicate findings at the same line + category + description (e.g. AST + regex).
	for _, existing := range s.Findings {
		if existing.Line == line && existing.Category == category && existing.Description == description {
			return
		}
	}

	// Truncate evidence to 80 characters.
	if len(evidence) > 80 {
		evidence = evidence[:80]
	}
	evidence = strings.TrimSpace(evidence)

	s.Findings = append(s.Findings, SecurityFinding{
		Severity:    severity,
		Category:    category,
		Description: description,
		Line:        line,
		Evidence:    evidence,
		Remediation: remediation,
	})

	s.Score -= severityPenalty[severity]
}

// checkUnpinnedPip inspects a pip install line for packages without version pinning.
func checkUnpinnedPip(scan *SecurityScan, line string, lineNum int) {
	// Extract everything after "pip install".
	idx := rePipInstall.FindStringIndex(line)
	if idx == nil {
		return
	}
	rest := line[idx[1]:]
	parts := strings.Fields(rest)

	for _, part := range parts {
		// Skip flags.
		if rePipFlag.MatchString(part) {
			continue
		}
		// Skip requirements files (handled by dependency risk check).
		if strings.Contains(part, "requirements") {
			continue
		}
		// Skip URLs.
		if strings.Contains(part, "://") {
			continue
		}
		// Skip if it looks like a file path.
		if strings.HasPrefix(part, ".") || strings.HasPrefix(part, "/") {
			continue
		}
		// Check for version pinning.
		if !strings.Contains(part, "==") {
			scan.addFinding(SeverityHigh, "unsafe-pip-install",
				fmt.Sprintf("pip install without version pinning: %s", part),
				lineNum, line,
				fmt.Sprintf("Pin the package version: %s==<version>", part))
			return // One finding per line is sufficient.
		}
	}
}

// buildSummary creates a human-readable summary of the scan results.
func buildSummary(scan *SecurityScan) string {
	if len(scan.Findings) == 0 {
		return "No security issues detected"
	}

	counts := make(map[SecuritySeverity]int)
	for _, f := range scan.Findings {
		counts[f.Severity]++
	}

	parts := []string{}
	for _, sev := range []SecuritySeverity{SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow, SeverityInfo} {
		if c := counts[sev]; c > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c, sev))
		}
	}

	return fmt.Sprintf("Found %d issue(s): %s (score: %d/100)",
		len(scan.Findings), strings.Join(parts, ", "), scan.Score)
}
