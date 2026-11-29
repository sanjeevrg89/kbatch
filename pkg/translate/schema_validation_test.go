package translate

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	batchv1 "k8s.io/api/batch/v1"
	"sigs.k8s.io/yaml"
)

var reRFC1123 = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// TestAll15KubernetesTargetsSchemaIntegrity validates that every one of the 15
// supported K8s target types produces valid YAML with required apiVersion, kind,
// namespace propagation, and zero hardcoded AWS lock-in under generic profile.
func TestAll15KubernetesTargetsSchemaIntegrity(t *testing.T) {
	SetFrameworkConfig(&FrameworkConfig{
		Namespace:    "ml-workloads",
		CloudProfile: "generic",
	})
	defer SetFrameworkConfig(nil)

	targets := []struct {
		wt       slurm.WorkloadType
		wantAPI  string
		wantKind string
	}{
		{slurm.WorkloadTypePyTorch, "kubeflow.org/v1", "PyTorchJob"},
		{slurm.WorkloadTypeTensorFlow, "kubeflow.org/v1", "TFJob"},
		{slurm.WorkloadTypeJAX, "kubeflow.org/v1", "JAXJob"},
		{slurm.WorkloadTypeXGBoost, "kubeflow.org/v1", "XGBoostJob"},
		{slurm.WorkloadTypeMPI, "kubeflow.org/v1", "MPIJob"},
		{slurm.WorkloadTypeTrainJob, "trainer.kubeflow.org/v1alpha1", "TrainJob"},
		{slurm.WorkloadTypeJobSet, "jobset.x-k8s.io/v1alpha2", "JobSet"},
		{slurm.WorkloadTypeLeaderWorkerSet, "leaderworkerset.x-k8s.io/v1", "LeaderWorkerSet"},
		{slurm.WorkloadTypeRay, "ray.io/v1", "RayJob"},
		{slurm.WorkloadTypeRayServe, "ray.io/v1", "RayService"},
		{slurm.WorkloadTypeDask, "kubernetes.dask.org/v1", "DaskCluster"},
		{slurm.WorkloadTypeSpark, "sparkoperator.k8s.io/v1beta2", "SparkApplication"},
		{slurm.WorkloadTypevLLM, "apps/v1", "Deployment"},
		{slurm.WorkloadTypeKServe, "serving.kserve.io/v1beta1", "InferenceService"},
		{slurm.WorkloadTypeGenericBatch, "batch/v1", "Job"},
	}

	spec := &slurm.JobSpec{
		Name:         "llama-train",
		JobName:      "llama-train",
		Nodes:        4,
		GPUsPerNode:  8,
		CPUsPerTask:  8,
		TasksPerNode: 8,
		Memory:       "256G",
		GRES:         "gpu:h100:8",
		Partition:    "gpu",
		Account:      "research",
		TimeLimit:    12 * time.Hour,
		Script:       "module load cuda/12.4\ntorchrun --master_addr=$SLURM_SUBMIT_HOST train.py",
	}

	for _, tc := range targets {
		t.Run(tc.wantKind, func(t *testing.T) {
			obj, err := TranslateJob(spec, tc.wt)
			require.NoError(t, err)
			require.NotNil(t, obj)

			yamlBytes, err := ToYAMLBytes(obj)
			require.NoError(t, err)

			var parsed map[string]interface{}
			require.NoError(t, yaml.Unmarshal(yamlBytes, &parsed))

			assert.Equal(t, tc.wantAPI, parsed["apiVersion"])
			assert.Equal(t, tc.wantKind, parsed["kind"])

			meta, ok := parsed["metadata"].(map[string]interface{})
			require.True(t, ok, "metadata must be a YAML mapping")
			assert.Equal(t, "ml-workloads", meta["namespace"])
			name, _ := meta["name"].(string)
			assert.Regexp(t, reRFC1123, name, "metadata.name must be valid RFC-1123")

			// Never emit server-managed status field (breaks strict CRD decoding, e.g. KubeRay v1.3+)
			assert.NotContains(t, parsed, "status", "generated manifest must not contain server-managed status field")
			assert.NotContains(t, meta, "creationTimestamp", "metadata.creationTimestamp must be omitted")
			if labels, ok := meta["labels"].(map[string]interface{}); ok {
				for lk, lv := range labels {
					assert.NotEmpty(t, lv, "label %q must not have empty value", lk)
				}
			}

			// Verify zero hardcoded AWS lock-in in generic profile
			yamlStr := string(yamlBytes)
			assert.NotContains(t, yamlStr, "p4d.24xlarge")
			assert.NotContains(t, yamlStr, "karpenter.sh/capacity-type")
			assert.NotContains(t, yamlStr, "vpc.amazonaws.com/efa")
			assert.NotContains(t, yamlStr, "fsx-lustre-claim")
			assert.NotContains(t, yamlStr, "FI_PROVIDER")
			assert.NotContains(t, yamlStr, "efa0,efa1")
		})
	}
}

func TestIndexedJobFromSlurmArray(t *testing.T) {
	irSpec := &ir.JobSpec{
		SourceScheduler: "slurm",
		JobName:         "Sweep_Job_01",
		Queue:           "batch",
		ArrayIndex:      "1-100%10",
		Resources: ir.Resources{
			NodeCount: 1,
			CpuCount:  4,
			Memory:    "16G",
		},
		ScriptBody: "python eval.py --idx $SLURM_ARRAY_TASK_ID",
	}

	tr, err := TranslateIR(irSpec, "job")
	require.NoError(t, err)

	job, ok := tr.Object.(*batchv1.Job)
	require.True(t, ok, "expected *batchv1.Job")
	assert.Equal(t, "sweep-job-01", job.Name)
	require.NotNil(t, job.Spec.CompletionMode)
	assert.Equal(t, batchv1.IndexedCompletion, *job.Spec.CompletionMode)
	require.NotNil(t, job.Spec.Completions)
	assert.Equal(t, int32(100), *job.Spec.Completions)
	require.NotNil(t, job.Spec.Parallelism)
	assert.Equal(t, int32(10), *job.Spec.Parallelism)

	// Migration diagnostic should explain Indexed Job mapping
	foundArrayInfo := false
	for _, d := range tr.Diagnostics {
		if d.Category == "array-job" && d.Severity == DiagInfo {
			foundArrayInfo = true
		}
	}
	assert.True(t, foundArrayInfo, "expected array-job info diagnostic")
}

func TestTranslateIR_MigrationDiagnostics(t *testing.T) {
	irSpec := &ir.JobSpec{
		SourceScheduler: "pbs",
		JobName:         "cfd-sim",
		Queue:           "hpc",
		ArrayIndex:      "1-20",
		Dependencies:    []string{"afterok:9999"},
		Constraints:     "infiniband&a100",
		MailUser:        "user@example.com",
		Chunks:          []ir.Chunk{{Count: 1, NCpus: 16}, {Count: 2, NCpus: 32}},
		Placement:       &ir.Placement{Arrangement: ir.PlacementScatter},
		ScriptBody:      "module load openmpi/4.1\nconda activate sim\nmpirun ./solve",
		DetectedVars: []ir.DetectedVar{
			{Name: "SLURM_SUBMIT_HOST", Class: "runtime"},
			{Name: "PBS_NODEFILE", Class: "runtime"},
		},
	}

	tr, err := TranslateIR(irSpec, "jobset")
	require.NoError(t, err)
	assert.True(t, tr.HasWarnings())

	cats := make(map[string]DiagnosticSeverity)
	for _, d := range tr.Diagnostics {
		cats[d.Category] = d.Severity
	}
	assert.Equal(t, DiagWarning, cats["array-job"])
	assert.Equal(t, DiagWarning, cats["dependency"])
	assert.Equal(t, DiagWarning, cats["heterogeneous-resources"])
	assert.Equal(t, DiagWarning, cats["placement"])
	assert.Equal(t, DiagInfo, cats["constraints"])
	assert.Equal(t, DiagInfo, cats["notifications"])
	assert.Equal(t, DiagInfo, cats["script-sanitization"])
}

func TestSanitizeK8sName(t *testing.T) {
	assert.Equal(t, "my-job-1", sanitizeK8sName("My_Job.1"))
	assert.Equal(t, "kbatch-job", sanitizeK8sName("___"))
	long := strings.Repeat("a", 80)
	assert.Len(t, sanitizeK8sName(long), 63)
}
