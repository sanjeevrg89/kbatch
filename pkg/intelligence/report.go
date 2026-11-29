package intelligence

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Report is the structured output of a full kbatch intelligence run across
// up to 10 analysis modules.
type Report struct {
	Source       string                      `json:"source"`
	Workload     string                      `json:"workload"`
	Reason       string                      `json:"reason"`
	GPUs         int                         `json:"gpus"`
	Nodes        int                         `json:"nodes"`
	Walltime     string                      `json:"walltime,omitempty"`
	ModulesRun   int                         `json:"modules_run"`
	Optimization *OptimizationPlan           `json:"optimization,omitempty"`
	Memory       *MemoryPrediction           `json:"memory,omitempty"`
	Security     *SecurityScan               `json:"security,omitempty"`
	Cost         *CostEstimate               `json:"cost,omitempty"`
	Checkpoint   *CheckpointStrategy         `json:"checkpoint,omitempty"`
	Elastic      *ElasticConfig              `json:"elastic,omitempty"`
	Data         *DataPipelineRecommendation `json:"data,omitempty"`
	Profiling    *ProfilingConfig            `json:"profiling,omitempty"`
	Carbon       *CarbonAwareDecision        `json:"carbon,omitempty"`
	Learning     *HistoricalRecommendation   `json:"learning,omitempty"`
}

// --- SARIF 2.1.0 structures for GitHub Code Scanning / CI integration ---

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	InformationURI string      `json:"informationUri"`
	Version        string      `json:"version"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID               string       `json:"id"`
	ShortDescription sarifMessage `json:"shortDescription"`
	Help             sarifMessage `json:"help,omitempty"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	Level     string          `json:"level"`
	Message   sarifMessage    `json:"message"`
	Locations []sarifLocation `json:"locations,omitempty"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           *sarifRegion          `json:"region,omitempty"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine int `json:"startLine"`
}

// ToSARIF serializes security findings and high/critical GPU memory OOM risks
// into a SARIF 2.1.0 document compatible with GitHub Code Scanning.
func ToSARIF(sourceFile, version string, scan *SecurityScan, mem *MemoryPrediction) ([]byte, error) {
	if sourceFile == "" {
		sourceFile = "script.sh"
	}
	if version == "" {
		version = "2.0.0"
	}

	ruleIndex := make(map[string]bool)
	var rules []sarifRule
	var results []sarifResult

	addRule := func(id, desc, help string) {
		if !ruleIndex[id] {
			ruleIndex[id] = true
			rules = append(rules, sarifRule{
				ID:               id,
				ShortDescription: sarifMessage{Text: desc},
				Help:             sarifMessage{Text: help},
			})
		}
	}

	if scan != nil {
		for _, f := range scan.Findings {
			ruleID := "kbatch/security/" + f.Category
			addRule(ruleID, f.Description, f.Remediation)

			level := "note"
			switch f.Severity {
			case SeverityCritical, SeverityHigh:
				level = "error"
			case SeverityMedium:
				level = "warning"
			}

			line := f.Line
			if line < 1 {
				line = 1
			}
			msg := f.Description
			if f.Remediation != "" {
				msg = fmt.Sprintf("%s. Remediation: %s", f.Description, f.Remediation)
			}

			results = append(results, sarifResult{
				RuleID:  ruleID,
				Level:   level,
				Message: sarifMessage{Text: msg},
				Locations: []sarifLocation{
					{
						PhysicalLocation: sarifPhysicalLocation{
							ArtifactLocation: sarifArtifactLocation{URI: sourceFile},
							Region:           &sarifRegion{StartLine: line},
						},
					},
				},
			})
		}
	}

	if mem != nil && (mem.Risk == MemoryRiskCritical || mem.Risk == MemoryRiskHigh) {
		ruleID := "kbatch/memory/oom-risk"
		addRule(ruleID, "Predicted GPU out-of-memory risk",
			"Enable FSDP/ZeRO-3 sharding, bf16 mixed precision, gradient checkpointing, or QLoRA")
		level := "warning"
		if mem.Risk == MemoryRiskCritical {
			level = "error"
		}
		results = append(results, sarifResult{
			RuleID: ruleID,
			Level:  level,
			Message: sarifMessage{
				Text: fmt.Sprintf("Predicted GPU VRAM %.1f GB exceeds safe budget on %.1f GB GPU (%.0f%% utilization, risk: %s)",
					mem.EstimatedVRAMGB, mem.AvailableVRAMGB, mem.UtilizationPercent, mem.Risk),
			},
			Locations: []sarifLocation{
				{
					PhysicalLocation: sarifPhysicalLocation{
						ArtifactLocation: sarifArtifactLocation{URI: sourceFile},
						Region:           &sarifRegion{StartLine: 1},
					},
				},
			},
		})
	}

	if rules == nil {
		rules = []sarifRule{}
	}
	if results == nil {
		results = []sarifResult{}
	}

	doc := sarifLog{
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Version: "2.1.0",
		Runs: []sarifRun{
			{
				Tool: sarifTool{
					Driver: sarifDriver{
						Name:           "kbatch",
						InformationURI: "https://github.com/sanjeevrg89/kbatch",
						Version:        version,
						Rules:          rules,
					},
				},
				Results: results,
			},
		},
	}

	return json.MarshalIndent(doc, "", "  ")
}

// severityRank returns an ordered numeric rank for threshold comparison.
func severityRank(s string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "low":
		return 1, true
	case "medium":
		return 2, true
	case "high":
		return 3, true
	case "critical":
		return 4, true
	default:
		return 0, false
	}
}

// CheckFailThreshold evaluates security findings and GPU OOM risk against a
// CI severity threshold ("low", "medium", "high", "critical").
func CheckFailThreshold(threshold string, scan *SecurityScan, mem *MemoryPrediction) error {
	if strings.TrimSpace(threshold) == "" {
		return nil
	}
	minRank, ok := severityRank(threshold)
	if !ok {
		return fmt.Errorf("invalid --fail-on threshold %q (valid: low, medium, high, critical)", threshold)
	}

	violations := 0
	if scan != nil {
		for _, f := range scan.Findings {
			if r, ok := severityRank(string(f.Severity)); ok && r >= minRank {
				violations++
			}
		}
	}
	if mem != nil {
		if r, ok := severityRank(string(mem.Risk)); ok && r >= minRank {
			violations++
		}
	}

	if violations > 0 {
		return fmt.Errorf("policy gate failed: %d finding(s) at or above severity %q", violations, strings.ToLower(threshold))
	}
	return nil
}
