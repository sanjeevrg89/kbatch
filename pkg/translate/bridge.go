package translate

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
)

// IRToSlurmSpec converts an hpcparser ir.JobSpec to the slurm.JobSpec expected by translators.
func IRToSlurmSpec(irSpec *ir.JobSpec) *slurm.JobSpec {
	if irSpec == nil {
		return &slurm.JobSpec{}
	}

	spec := &slurm.JobSpec{
		Name:         irSpec.JobName,
		JobName:      irSpec.JobName,
		Nodes:        irSpec.Resources.NodeCount,
		GPUsPerNode:  irSpec.Resources.GpuCount,
		CPUsPerTask:  irSpec.Resources.CpuCount,
		TasksPerNode: irSpec.Resources.TasksPerNode,
		Memory:       irSpec.Resources.Memory,
		TimeLimit:    irSpec.Resources.Walltime,
		Partition:    irSpec.Queue,
		Account:      irSpec.Account,
		QOS:          irSpec.QoS,
		Script:       irSpec.ScriptBody,
		WorkDir:      irSpec.WorkingDirectory,
		Output:       irSpec.OutputFile,
		Error:        irSpec.ErrorFile,
		Email:        irSpec.MailUser,
		MailType:     irSpec.MailType,
		Constraint:   irSpec.Constraints,
		ArraySpec:    irSpec.ArrayIndex,
	}

	// Map dependencies: join the slice into the comma-separated format Slurm uses.
	if len(irSpec.Dependencies) > 0 {
		spec.Dependency = strings.Join(irSpec.Dependencies, ",")
	}

	// Map array index to GRES only when no explicit GPU type is set;
	// otherwise build the "gpu:TYPE:COUNT" GRES string.
	if irSpec.Resources.GpuType != "" && irSpec.Resources.GpuCount > 0 {
		spec.GRES = fmt.Sprintf("gpu:%s:%d", irSpec.Resources.GpuType, irSpec.Resources.GpuCount)
	} else if irSpec.Resources.GpuType != "" {
		spec.GRES = fmt.Sprintf("gpu:%s", irSpec.Resources.GpuType)
	}

	// Copy environment variables.
	if len(irSpec.Environment) > 0 {
		spec.Env = make(map[string]string, len(irSpec.Environment))
		for k, v := range irSpec.Environment {
			spec.Env[k] = v
		}
	}

	return spec
}

// workloadTypeMap is the canonical mapping from lowercase alias to WorkloadType.
var workloadTypeMap = map[string]slurm.WorkloadType{
	"pytorchjob":       slurm.WorkloadTypePyTorch,
	"pytorch":          slurm.WorkloadTypePyTorch,
	"tfjob":            slurm.WorkloadTypeTensorFlow,
	"tensorflow":       slurm.WorkloadTypeTensorFlow,
	"jaxjob":           slurm.WorkloadTypeJAX,
	"jax":              slurm.WorkloadTypeJAX,
	"mpijob":           slurm.WorkloadTypeMPI,
	"mpi":              slurm.WorkloadTypeMPI,
	"xgboostjob":       slurm.WorkloadTypeXGBoost,
	"xgboost":          slurm.WorkloadTypeXGBoost,
	"rayjob":           slurm.WorkloadTypeRay,
	"ray":              slurm.WorkloadTypeRay,
	"rayservice":       slurm.WorkloadTypeRayServe,
	"rayserve":         slurm.WorkloadTypeRayServe,
	"daskjob":          slurm.WorkloadTypeDask,
	"dask":             slurm.WorkloadTypeDask,
	"sparkjob":         slurm.WorkloadTypeSpark,
	"spark":            slurm.WorkloadTypeSpark,
	"vllm":             slurm.WorkloadTypevLLM,
	"kserve":           slurm.WorkloadTypeKServe,
	"inferenceservice": slurm.WorkloadTypeKServe,
	"jobset":           slurm.WorkloadTypeJobSet,
	"leaderworkerset":  slurm.WorkloadTypeLeaderWorkerSet,
	"lws":              slurm.WorkloadTypeLeaderWorkerSet,
	"trainjob":         slurm.WorkloadTypeTrainJob,
	"job":              slurm.WorkloadTypeGenericBatch,
	"batch":            slurm.WorkloadTypeGenericBatch,
}

// WorkloadTypeFromString maps user-friendly type names to slurm.WorkloadType.
// It returns the matched type and true on success, or WorkloadTypeUnknown and false
// if the string does not match any known alias.
func WorkloadTypeFromString(s string) (slurm.WorkloadType, bool) {
	wt, ok := workloadTypeMap[strings.ToLower(strings.TrimSpace(s))]
	return wt, ok
}

// ListSupportedTypes returns all supported K8s workload type names for help text.
// The list is sorted alphabetically for stable output.
func ListSupportedTypes() []string {
	seen := make(map[string]bool)
	var names []string
	for alias := range workloadTypeMap {
		if !seen[alias] {
			seen[alias] = true
			names = append(names, alias)
		}
	}
	sort.Strings(names)
	return names
}

// ResolveWorkloadType determines the K8s workload type from IR extensions and script body.
// If overrideType is non-empty, it is used directly via WorkloadTypeFromString.
// Otherwise the function checks irSpec.Extensions["workloadType"], and finally
// falls back to slurm.DetectWorkloadType on the script body.
// It returns the resolved WorkloadType and a human-readable reason string.
func ResolveWorkloadType(irSpec *ir.JobSpec, overrideType string) (slurm.WorkloadType, string) {
	// 1. Explicit override from caller.
	if overrideType != "" {
		if wt, ok := WorkloadTypeFromString(overrideType); ok {
			return wt, fmt.Sprintf("explicit override: %s", overrideType)
		}
		// If the override string is unrecognized, fall through to other strategies
		// rather than silently failing.
	}

	// 2. Extension hint set by the parser (e.g., HTCondor universe mapping).
	if irSpec != nil && irSpec.Extensions != nil {
		if raw, ok := irSpec.Extensions["workloadType"]; ok {
			if s, ok := raw.(string); ok && s != "" {
				if wt, found := WorkloadTypeFromString(s); found {
					return wt, fmt.Sprintf("extension hint: %s", s)
				}
			}
		}
	}

	// 3. Auto-detect from script body.
	if irSpec != nil && irSpec.ScriptBody != "" {
		wt := slurm.DetectWorkloadType(irSpec.ScriptBody)
		if wt != slurm.WorkloadTypeUnknown {
			return wt, "auto-detected from script body"
		}
	}

	// 4. Default fallback.
	return slurm.WorkloadTypeGenericBatch, "default fallback"
}
