package translate

import (
	"bytes"
	stdjson "encoding/json"

	pytorchv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	rayv1 "github.com/ray-project/kuberay/ray-operator/apis/ray/v1"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer/json"
	"k8s.io/client-go/kubernetes/scheme"
	sigyaml "sigs.k8s.io/yaml"
)

// Translator interface for converting Slurm jobs to K8s resources
type Translator interface {
	// Translate converts a Slurm JobSpec to a Kubernetes resource
	Translate(spec *slurm.JobSpec) (runtime.Object, error)

	// SupportedWorkloadType returns the workload type this translator handles
	SupportedWorkloadType() slurm.WorkloadType
}

// TranslateJob routes to the appropriate translator based on workload type
func TranslateJob(spec *slurm.JobSpec, workloadType slurm.WorkloadType) (runtime.Object, error) {
	var (
		obj runtime.Object
		err error
	)
	switch workloadType {
	case slurm.WorkloadTypePyTorch:
		obj, err = SlurmToPyTorchJob(spec)

	case slurm.WorkloadTypeTensorFlow:
		obj, err = SlurmToTensorFlowJob(spec)

	case slurm.WorkloadTypeJAX:
		obj, err = SlurmToJAXJob(spec)

	case slurm.WorkloadTypeXGBoost:
		obj, err = SlurmToXGBoostJob(spec)

	case slurm.WorkloadTypeMPI:
		obj, err = SlurmToMPIJob(spec)

	case slurm.WorkloadTypeRay, slurm.WorkloadTypeRayTrain:
		obj, err = SlurmToRayJob(spec, workloadType)

	case slurm.WorkloadTypeRayServe:
		obj, err = SlurmToRayService(spec)

	case slurm.WorkloadTypeDask:
		obj, err = SlurmToDaskJob(spec)

	case slurm.WorkloadTypeSpark:
		obj, err = SlurmToSparkJob(spec)

	case slurm.WorkloadTypevLLM:
		obj, err = SlurmToVLLMDeployment(spec)

	case slurm.WorkloadTypeKServe:
		obj, err = SlurmToInferenceService(spec)

	case slurm.WorkloadTypeJobSet:
		obj, err = SlurmToJobSet(spec)

	case slurm.WorkloadTypeLeaderWorkerSet:
		obj, err = SlurmToLeaderWorkerSet(spec)

	case slurm.WorkloadTypeTrainJob:
		obj, err = SlurmToTrainJob(spec)

	case slurm.WorkloadTypeGenericBatch:
		obj, err = SlurmToBatchJob(spec)

	default:
		// Fallback to generic batch job
		obj, err = SlurmToBatchJob(spec)
	}
	if err != nil || obj == nil {
		return obj, err
	}

	// Ensure configured namespace is applied uniformly and strip empty label values
	// across all 15 K8s resource types.
	if accessor, ok := obj.(metav1.ObjectMetaAccessor); ok {
		meta := accessor.GetObjectMeta()
		if ns := DefaultFrameworkConfig().Namespace; ns != "" {
			meta.SetNamespace(ns)
		}
		if labels := meta.GetLabels(); len(labels) > 0 {
			for k, v := range labels {
				if v == "" {
					delete(labels, k)
				}
			}
			meta.SetLabels(labels)
		}
	}
	return obj, nil
}

// cleanManifestJSON removes server-managed fields ("status" and null
// "metadata.creationTimestamp") from serialized Kubernetes object JSON so
// emitted manifests pass strict server-side decoding (kubectl apply --validate=strict)
// across all CRD versions (e.g., KubeRay v1.3+ rejects legacy status.rayJobInfo).
func cleanManifestJSON(raw []byte) ([]byte, error) {
	var doc map[string]interface{}
	if err := stdjson.Unmarshal(raw, &doc); err != nil {
		return raw, nil
	}
	delete(doc, "status")
	if meta, ok := doc["metadata"].(map[string]interface{}); ok {
		if ts, exists := meta["creationTimestamp"]; exists && ts == nil {
			delete(meta, "creationTimestamp")
		}
	}
	return stdjson.Marshal(doc)
}

// ToYAML serializes a Kubernetes runtime.Object to YAML format.
func ToYAML(obj runtime.Object) ([]byte, error) {
	return ToYAMLBytes(obj)
}

// ToYAMLBytes converts a runtime.Object to clean YAML via JSON intermediate.
func ToYAMLBytes(obj runtime.Object) ([]byte, error) {
	serializer := json.NewSerializerWithOptions(
		json.DefaultMetaFactory, scheme.Scheme, scheme.Scheme,
		json.SerializerOptions{Yaml: false, Pretty: false, Strict: false},
	)
	var jsonBuf bytes.Buffer
	if err := serializer.Encode(obj, &jsonBuf); err != nil {
		return nil, err
	}
	cleaned, err := cleanManifestJSON(jsonBuf.Bytes())
	if err != nil {
		return nil, err
	}
	return sigyaml.JSONToYAML(cleaned)
}

// frameworkConfig holds the global framework configuration.
var frameworkConfig *FrameworkConfig

// DefaultFrameworkConfig returns a copy of the current framework config (or sensible defaults).
func DefaultFrameworkConfig() *FrameworkConfig {
	if frameworkConfig != nil {
		cp := *frameworkConfig
		if cp.Namespace == "" {
			cp.Namespace = "default"
		}
		if cp.SharedMemorySize == "" {
			cp.SharedMemorySize = "64Gi"
		}
		if cp.CloudProfile == "" {
			cp.CloudProfile = "generic"
		}
		return &cp
	}
	return &FrameworkConfig{
		Namespace:        "default",
		SharedMemorySize: "64Gi",
		CloudProfile:     "generic",
	}
}

// SetFrameworkConfig sets the global framework configuration.
func SetFrameworkConfig(cfg *FrameworkConfig) {
	frameworkConfig = cfg
}

// FrameworkConfig holds configuration for framework-specific settings.
type FrameworkConfig struct {
	Namespace        string
	SharedMemorySize string
	// CloudProfile controls cloud-specific nodeSelectors, tolerations, networking,
	// and storage defaults. Valid values: "generic" (default, portable K8s),
	// "aws", "gcp", "azure", "coreweave".
	CloudProfile string
	// Image optionally overrides the default container image.
	Image string
	// StoragePVC optionally mounts a PersistentVolumeClaim at /scratch.
	StoragePVC string
}

// injectEnvVars adds env vars to all containers in all pod templates of the runtime object.
// It type-asserts known CRD types to reach the actual container specs.
func injectEnvVars(obj runtime.Object, envVars []corev1.EnvVar) {
	switch o := obj.(type) {
	// --- Kubeflow Training Operator CRDs (all use ReplicaSpec → PodTemplateSpec) ---
	case *pytorchv1.PyTorchJob:
		for _, rs := range o.Spec.PyTorchReplicaSpecs {
			if rs != nil {
				injectEnvIntoTemplate(&rs.Template, envVars)
			}
		}
	case *pytorchv1.TFJob:
		for _, rs := range o.Spec.TFReplicaSpecs {
			if rs != nil {
				injectEnvIntoTemplate(&rs.Template, envVars)
			}
		}
	case *pytorchv1.JAXJob:
		for _, rs := range o.Spec.JAXReplicaSpecs {
			if rs != nil {
				injectEnvIntoTemplate(&rs.Template, envVars)
			}
		}
	case *pytorchv1.XGBoostJob:
		for _, rs := range o.Spec.XGBReplicaSpecs {
			if rs != nil {
				injectEnvIntoTemplate(&rs.Template, envVars)
			}
		}
	case *pytorchv1.MPIJob:
		for _, rs := range o.Spec.MPIReplicaSpecs {
			if rs != nil {
				injectEnvIntoTemplate(&rs.Template, envVars)
			}
		}

	// --- KubeRay CRDs ---
	case *rayv1.RayJob:
		if o.Spec.RayClusterSpec != nil {
			injectEnvIntoTemplate(&o.Spec.RayClusterSpec.HeadGroupSpec.Template, envVars)
			for i := range o.Spec.RayClusterSpec.WorkerGroupSpecs {
				injectEnvIntoTemplate(&o.Spec.RayClusterSpec.WorkerGroupSpecs[i].Template, envVars)
			}
		}
	case *rayv1.RayService:
		injectEnvIntoTemplate(&o.Spec.RayClusterSpec.HeadGroupSpec.Template, envVars)
		for i := range o.Spec.RayClusterSpec.WorkerGroupSpecs {
			injectEnvIntoTemplate(&o.Spec.RayClusterSpec.WorkerGroupSpecs[i].Template, envVars)
		}

	// --- Core K8s types ---
	case *batchv1.Job:
		injectEnvIntoTemplate(&o.Spec.Template, envVars)
	case *appsv1.Deployment:
		injectEnvIntoTemplate(&o.Spec.Template, envVars)

	// --- Custom CRDs with PodTemplateSpec ---
	case *DaskCluster:
		injectEnvIntoTemplate(&o.Spec.Scheduler.Spec, envVars)
		injectEnvIntoTemplate(&o.Spec.Worker.Spec, envVars)
		if o.Spec.Job != nil {
			injectEnvIntoTemplate(&o.Spec.Job.Spec, envVars)
		}

	// --- Spark: Driver/Executor have Env fields directly (no PodTemplateSpec) ---
	case *SparkApplication:
		o.Spec.Driver.Env = append(o.Spec.Driver.Env, envVars...)
		o.Spec.Executor.Env = append(o.Spec.Executor.Env, envVars...)

	// --- KServe: Predictor has Containers directly (no PodTemplateSpec) ---
	case *InferenceService:
		for i := range o.Spec.Predictor.Containers {
			o.Spec.Predictor.Containers[i].Env = append(o.Spec.Predictor.Containers[i].Env, envVars...)
		}

	// --- Modern AI CRDs ---
	case *JobSet:
		for i := range o.Spec.ReplicatedJobs {
			injectEnvIntoTemplate(&o.Spec.ReplicatedJobs[i].Template.Spec.Template, envVars)
		}
	case *LeaderWorkerSet:
		if o.Spec.LeaderWorkerTemplate.LeaderTemplate != nil {
			injectEnvIntoTemplate(o.Spec.LeaderWorkerTemplate.LeaderTemplate, envVars)
		}
		injectEnvIntoTemplate(&o.Spec.LeaderWorkerTemplate.WorkerTemplate, envVars)
	case *TrainJob:
		if o.Spec.Trainer != nil {
			o.Spec.Trainer.Env = mergeEnvVars(o.Spec.Trainer.Env, envVars)
		}
	}
}

// injectEnvIntoTemplate merges env vars into every container in a PodTemplateSpec.
// If an env var with the same name already exists, it is overwritten (last-write-wins).
func injectEnvIntoTemplate(tmpl *corev1.PodTemplateSpec, envVars []corev1.EnvVar) {
	for i := range tmpl.Spec.Containers {
		tmpl.Spec.Containers[i].Env = mergeEnvVars(tmpl.Spec.Containers[i].Env, envVars)
	}
}

// mergeEnvVars merges new env vars into existing ones, deduplicating by name.
func mergeEnvVars(existing, additions []corev1.EnvVar) []corev1.EnvVar {
	idx := make(map[string]int, len(existing))
	for i, ev := range existing {
		idx[ev.Name] = i
	}
	for _, ev := range additions {
		if pos, ok := idx[ev.Name]; ok {
			existing[pos] = ev // overwrite duplicate
		} else {
			idx[ev.Name] = len(existing)
			existing = append(existing, ev)
		}
	}
	return existing
}

// applyOrchestrationAnnotations merges orchestration annotations/labels into the K8s resource
func applyOrchestrationAnnotations(obj runtime.Object, annotations map[string]string, labels map[string]string) {
	accessor, ok := obj.(metav1.ObjectMetaAccessor)
	if !ok {
		return
	}

	meta := accessor.GetObjectMeta()

	// Merge annotations
	existing := meta.GetAnnotations()
	if existing == nil {
		existing = make(map[string]string)
	}
	for k, v := range annotations {
		existing[k] = v
	}
	meta.SetAnnotations(existing)

	// Merge labels
	existingLabels := meta.GetLabels()
	if existingLabels == nil {
		existingLabels = make(map[string]string)
	}
	for k, v := range labels {
		existingLabels[k] = v
	}
	meta.SetLabels(existingLabels)
}

// GetRecommendedTranslator suggests the best translator for a given workload
func GetRecommendedTranslator(workloadType slurm.WorkloadType) string {
	recommendations := map[slurm.WorkloadType]string{
		slurm.WorkloadTypePyTorch:         "Kubeflow Training Operator (PyTorchJob)",
		slurm.WorkloadTypeTensorFlow:      "Kubeflow Training Operator (TFJob)",
		slurm.WorkloadTypeJAX:             "Kubeflow Training Operator (JAXJob)",
		slurm.WorkloadTypeXGBoost:         "Kubeflow Training Operator (XGBoostJob)",
		slurm.WorkloadTypeMPI:             "MPI Operator (MPIJob)",
		slurm.WorkloadTypeRay:             "KubeRay (RayJob)",
		slurm.WorkloadTypeRayTrain:        "KubeRay (RayJob with Ray Train)",
		slurm.WorkloadTypeRayServe:        "KubeRay (RayService)",
		slurm.WorkloadTypeDask:            "Dask Operator (DaskJob)",
		slurm.WorkloadTypeSpark:           "Spark Operator (SparkApplication)",
		slurm.WorkloadTypevLLM:            "vLLM Deployment",
		slurm.WorkloadTypeKServe:          "KServe (InferenceService)",
		slurm.WorkloadTypeJobSet:          "Kubernetes JobSet (jobset.x-k8s.io/v1alpha2)",
		slurm.WorkloadTypeLeaderWorkerSet: "LeaderWorkerSet (leaderworkerset.x-k8s.io/v1)",
		slurm.WorkloadTypeTrainJob:        "Kubeflow Trainer v2 (TrainJob)",
	}

	if rec, ok := recommendations[workloadType]; ok {
		return rec
	}
	return "Kubernetes Batch Job"
}
