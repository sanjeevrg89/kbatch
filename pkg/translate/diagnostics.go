package translate

import (
	"fmt"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	"k8s.io/apimachinery/pkg/runtime"
)

// DiagnosticSeverity classifies a K8s migration diagnostic.
type DiagnosticSeverity string

const (
	DiagInfo    DiagnosticSeverity = "info"
	DiagWarning DiagnosticSeverity = "warning"
	DiagError   DiagnosticSeverity = "error"
)

// MigrationDiagnostic explains a lossy, adapted, or non-portable translation
// decision made while lowering an HPC ir.JobSpec to a Kubernetes manifest.
type MigrationDiagnostic struct {
	Severity   DiagnosticSeverity `json:"severity"`
	Category   string             `json:"category"`
	Field      string             `json:"field"`
	Original   string             `json:"original,omitempty"`
	Message    string             `json:"message"`
	Suggestion string             `json:"suggestion,omitempty"`
}

// TranslateResult bundles the generated Kubernetes resource with structured
// migration diagnostics derived from the full ir.JobSpec.
type TranslateResult struct {
	Object       runtime.Object        `json:"-"`
	WorkloadType slurm.WorkloadType    `json:"-"`
	WorkloadName string                `json:"workload_type"`
	TargetKind   string                `json:"target_kind"`
	Reason       string                `json:"reason"`
	Diagnostics  []MigrationDiagnostic `json:"diagnostics"`
}

// HasWarnings returns true if any diagnostic has warning or error severity.
func (r *TranslateResult) HasWarnings() bool {
	if r == nil {
		return false
	}
	for _, d := range r.Diagnostics {
		if d.Severity == DiagWarning || d.Severity == DiagError {
			return true
		}
	}
	return false
}

// TranslateIR translates a scheduler-agnostic ir.JobSpec to a Kubernetes
// manifest and emits structured migration diagnostics for every field or shell
// construct that was adapted, approximated, or cannot map 1:1 to Kubernetes.
func TranslateIR(irSpec *ir.JobSpec, overrideType string) (*TranslateResult, error) {
	if irSpec == nil {
		return nil, fmt.Errorf("nil ir.JobSpec")
	}

	workloadType, reason := ResolveWorkloadType(irSpec, overrideType)
	slurmSpec := IRToSlurmSpec(irSpec)

	obj, err := TranslateJob(slurmSpec, workloadType)
	if err != nil {
		return nil, err
	}

	diags := collectMigrationDiagnostics(irSpec, workloadType)

	return &TranslateResult{
		Object:       obj,
		WorkloadType: workloadType,
		WorkloadName: workloadType.String(),
		TargetKind:   GetRecommendedTranslator(workloadType),
		Reason:       reason,
		Diagnostics:  diags,
	}, nil
}

func collectMigrationDiagnostics(irSpec *ir.JobSpec, wt slurm.WorkloadType) []MigrationDiagnostic {
	var diags []MigrationDiagnostic

	// 1. Job arrays (--array / -J / -t)
	if irSpec.ArrayIndex != "" || irSpec.ArraySpec != nil {
		if wt == slurm.WorkloadTypeGenericBatch {
			diags = append(diags, MigrationDiagnostic{
				Severity:   DiagInfo,
				Category:   "array-job",
				Field:      "ArraySpec",
				Original:   irSpec.ArrayIndex,
				Message:    "Mapped HPC job array to Kubernetes Indexed Job (completionMode: Indexed)",
				Suggestion: "Read JOB_COMPLETION_INDEX (0-based) in your container entrypoint",
			})
		} else {
			diags = append(diags, MigrationDiagnostic{
				Severity:   DiagWarning,
				Category:   "array-job",
				Field:      "ArraySpec",
				Original:   irSpec.ArrayIndex,
				Message:    fmt.Sprintf("Target %s does not natively execute HPC array indices", wt.String()),
				Suggestion: "Use --type job (Indexed Job) or --type jobset for parametric array sweeps",
			})
		}
	}

	// 2. Job dependencies (--dependency / -W depend= / -w)
	if len(irSpec.Dependencies) > 0 || irSpec.DependencyExpr != nil {
		diags = append(diags, MigrationDiagnostic{
			Severity:   DiagWarning,
			Category:   "dependency",
			Field:      "Dependencies",
			Original:   strings.Join(irSpec.Dependencies, ","),
			Message:    "Cross-job DAG dependencies cannot be enforced inside a single Kubernetes manifest",
			Suggestion: "Orchestrate multi-stage DAGs with Argo Workflows, Kubeflow Pipelines, or Kueue",
		})
	}

	// 3. PBS heterogeneous multi-chunk allocations
	if len(irSpec.Chunks) > 1 {
		diags = append(diags, MigrationDiagnostic{
			Severity:   DiagWarning,
			Category:   "heterogeneous-resources",
			Field:      "Chunks",
			Original:   fmt.Sprintf("%d heterogeneous chunks", len(irSpec.Chunks)),
			Message:    "Multi-chunk PBS select= specification was flattened to uniform pod resources",
			Suggestion: "Use --type jobset and define distinct replicatedJobs per heterogeneous pod group",
		})
	}

	// 4. PBS placement constraints (scatter/excl)
	if irSpec.Placement != nil {
		diags = append(diags, MigrationDiagnostic{
			Severity:   DiagWarning,
			Category:   "placement",
			Field:      "Placement",
			Original:   string(irSpec.Placement.Arrangement),
			Message:    "Scheduler placement directive is not automatically enforced as pod topology rules",
			Suggestion: "Add Kubernetes podAntiAffinity, topologySpreadConstraints, or Kueue Topology-Aware Scheduling",
		})
	}

	// 5. Node constraints (--constraint)
	if irSpec.Constraints != "" {
		diags = append(diags, MigrationDiagnostic{
			Severity:   DiagInfo,
			Category:   "constraints",
			Field:      "Constraints",
			Original:   irSpec.Constraints,
			Message:    "Mapped node constraint expression to label selector kbatch.io/constraint",
			Suggestion: "Pass --cloud aws|gcp|azure|coreweave or map to cluster nodeAffinity labels",
		})
	}

	// 6. Email notifications
	if irSpec.MailUser != "" || irSpec.MailType != "" {
		diags = append(diags, MigrationDiagnostic{
			Severity:   DiagInfo,
			Category:   "notifications",
			Field:      "MailUser",
			Original:   irSpec.MailUser,
			Message:    "Email job notifications are not native to Kubernetes Job specs",
			Suggestion: "Configure Prometheus Alertmanager, Slack webhooks, or Kubeflow event watchers",
		})
	}

	// 7. Host-only HPC shell commands sanitized during containerization
	if irSpec.ScriptBody != "" {
		var skipped []string
		for _, line := range strings.Split(irSpec.ScriptBody, "\n") {
			t := strings.TrimSpace(line)
			if strings.HasPrefix(t, "module load ") || t == "module purge" ||
				strings.HasPrefix(t, "conda activate ") ||
				(strings.HasPrefix(t, "source ") && strings.Contains(t, "conda.sh")) {
				skipped = append(skipped, t)
			}
		}
		if len(skipped) > 0 {
			diags = append(diags, MigrationDiagnostic{
				Severity:   DiagInfo,
				Category:   "script-sanitization",
				Field:      "ScriptBody",
				Original:   strings.Join(skipped, "; "),
				Message:    fmt.Sprintf("Commented out %d host-only HPC command(s) in container args", len(skipped)),
				Suggestion: "Bake required CUDA/Python/conda dependencies into a custom container image and pass --image",
			})
		}
	}

	// 8. Runtime-only scheduler environment variables referenced in script body
	seenVars := make(map[string]bool)
	for _, dv := range irSpec.DetectedVars {
		if dv.Class == "runtime" && !seenVars[dv.Name] {
			seenVars[dv.Name] = true
			if dv.Name == "SLURM_SUBMIT_HOST" {
				diags = append(diags, MigrationDiagnostic{
					Severity: DiagInfo,
					Category: "envvar",
					Field:    dv.Name,
					Original: "$" + dv.Name,
					Message:  "Rewrote $SLURM_SUBMIT_HOST to ${MASTER_ADDR:-localhost} for Kubernetes pod networking",
				})
			} else if dv.Name != "SLURM_JOB_ID" && dv.Name != "SLURM_JOB_NAME" {
				diags = append(diags, MigrationDiagnostic{
					Severity:   DiagWarning,
					Category:   "envvar",
					Field:      dv.Name,
					Original:   "$" + dv.Name,
					Message:    fmt.Sprintf("Runtime-only scheduler variable $%s is not automatically populated by Kubernetes", dv.Name),
					Suggestion: "Replace with Kubernetes downward API, JOB_COMPLETION_INDEX, or RANK/WORLD_SIZE",
				})
			}
		}
	}

	return diags
}
