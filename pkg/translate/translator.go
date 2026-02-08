package translate

import (
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"k8s.io/apimachinery/pkg/runtime"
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
	switch workloadType {
	case slurm.WorkloadTypePyTorch:
		return SlurmToPyTorchJob(spec)

	case slurm.WorkloadTypeTensorFlow:
		return SlurmToTensorFlowJob(spec)

	case slurm.WorkloadTypeJAX:
		return SlurmToJAXJob(spec)

	case slurm.WorkloadTypeXGBoost:
		return SlurmToXGBoostJob(spec)

	case slurm.WorkloadTypeMPI:
		return SlurmToMPIJob(spec)

	case slurm.WorkloadTypeRay, slurm.WorkloadTypeRayTrain:
		return SlurmToRayJob(spec, workloadType)

	case slurm.WorkloadTypeRayServe:
		return SlurmToRayService(spec)

	case slurm.WorkloadTypeDask:
		return SlurmToDaskJob(spec)

	case slurm.WorkloadTypeSpark:
		return SlurmToSparkJob(spec)

	case slurm.WorkloadTypevLLM:
		return SlurmToVLLMDeployment(spec)

	case slurm.WorkloadTypeKServe:
		return SlurmToInferenceService(spec)

	case slurm.WorkloadTypeGenericBatch:
		return SlurmToBatchJob(spec)

	default:
		// Fallback to generic batch job
		return SlurmToBatchJob(spec)
	}
}

// GetRecommendedTranslator suggests the best translator for a given workload
func GetRecommendedTranslator(workloadType slurm.WorkloadType) string {
	recommendations := map[slurm.WorkloadType]string{
		slurm.WorkloadTypePyTorch:    "Kubeflow Training Operator (PyTorchJob)",
		slurm.WorkloadTypeTensorFlow: "Kubeflow Training Operator (TFJob)",
		slurm.WorkloadTypeJAX:         "Kubeflow Training Operator (JAXJob)",
		slurm.WorkloadTypeXGBoost:     "Kubeflow Training Operator (XGBoostJob)",
		slurm.WorkloadTypeMPI:         "MPI Operator (MPIJob)",
		slurm.WorkloadTypeRay:         "KubeRay (RayJob)",
		slurm.WorkloadTypeRayTrain:    "KubeRay (RayJob with Ray Train)",
		slurm.WorkloadTypeRayServe:    "KubeRay (RayService)",
		slurm.WorkloadTypeDask:        "Dask Operator (DaskJob)",
		slurm.WorkloadTypeSpark:       "Spark Operator (SparkApplication)",
		slurm.WorkloadTypevLLM:        "vLLM Deployment",
		slurm.WorkloadTypeKServe:      "KServe (InferenceService)",
	}

	if rec, ok := recommendations[workloadType]; ok {
		return rec
	}
	return "Kubernetes Batch Job"
}

// Note: Actual implementations are in separate files:
// - ray.go: Ray, RayTrain, RayServe
// - kubeflow.go: TensorFlow, JAX, XGBoost, MPI
// - dask.go: Dask
// - spark.go: Spark
// - inference.go: vLLM, KServe, generic Batch Job
