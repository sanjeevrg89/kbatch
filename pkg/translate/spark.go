package translate

import (
	"fmt"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// SparkApplication represents a Spark Operator SparkApplication CR
type SparkApplication struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              SparkApplicationSpec   `json:"spec"`
	Status            SparkApplicationStatus `json:"status,omitempty"`
}

type SparkApplicationSpec struct {
	Type                string                 `json:"type"`
	Mode                string                 `json:"mode"`
	Image               string                 `json:"image"`
	MainClass           *string                `json:"mainClass,omitempty"`
	MainApplicationFile string                 `json:"mainApplicationFile"`
	SparkVersion        string                 `json:"sparkVersion"`
	RestartPolicy       RestartPolicy          `json:"restartPolicy"`
	Driver              DriverSpec             `json:"driver"`
	Executor            ExecutorSpec           `json:"executor"`
	Volumes             []corev1.Volume        `json:"volumes,omitempty"`
	NodeSelector        map[string]string      `json:"nodeSelector,omitempty"`
}

type RestartPolicy struct {
	Type string `json:"type"`
}

type DriverSpec struct {
	Cores              int32                       `json:"cores"`
	CoreLimit          string                      `json:"coreLimit,omitempty"`
	Memory             string                      `json:"memory"`
	ServiceAccount     string                      `json:"serviceAccount,omitempty"`
	Labels             map[string]string           `json:"labels,omitempty"`
	VolumeMounts       []corev1.VolumeMount        `json:"volumeMounts,omitempty"`
	Env                []corev1.EnvVar             `json:"env,omitempty"`
}

type ExecutorSpec struct {
	Cores       int32                `json:"cores"`
	CoreLimit   string               `json:"coreLimit,omitempty"`
	Instances   int32                `json:"instances"`
	Memory      string               `json:"memory"`
	Labels      map[string]string    `json:"labels,omitempty"`
	VolumeMounts []corev1.VolumeMount `json:"volumeMounts,omitempty"`
	Env         []corev1.EnvVar      `json:"env,omitempty"`
}

type SparkApplicationStatus struct {
	Phase string `json:"phase,omitempty"`
}

// DeepCopyObject implements runtime.Object interface
func (in *SparkApplication) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(SparkApplication)
	*out = *in
	return out
}

// SlurmToSparkJob converts a Slurm JobSpec to a Spark Operator SparkApplication
func SlurmToSparkJob(spec *slurm.JobSpec) (runtime.Object, error) {
	executorInstances := int32(spec.Nodes - 1)
	if executorInstances < 1 {
		executorInstances = 1
	}

	envVars := buildSparkEnvironment(spec)
	memoryStr := spec.Memory
	if memoryStr == "" {
		memoryStr = "4G"
	}

	app := &SparkApplication{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "sparkoperator.k8s.io/v1beta2",
			Kind:       "SparkApplication",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: "default",
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"quantum.io/cost-center":    spec.Account,
				"quantum.io/user":           getCurrentUser(),
				"quantum.io/workload-type":  "spark",
			},
			Annotations: map[string]string{
				"quantum.io/submission-time": getCurrentTime(),
				"quantum.io/original-script": spec.Script,
			},
		},
		Spec: SparkApplicationSpec{
			Type:                "Python", // Default to PySpark, could detect from script
			Mode:                "cluster",
			Image:               getSparkImage(spec),
			MainApplicationFile: "local:///opt/spark/work-dir/job.py",
			SparkVersion:        "3.5.0",
			RestartPolicy: RestartPolicy{
				Type: "Never",
			},
			Driver: DriverSpec{
				Cores:     int32(spec.CPUsPerTask),
				CoreLimit: fmt.Sprintf("%d", spec.CPUsPerTask),
				Memory:    memoryStr,
				Labels: map[string]string{
					"quantum.io/role": "driver",
				},
				VolumeMounts: []corev1.VolumeMount{
					{
						Name:      "shared-scratch",
						MountPath: "/scratch",
					},
				},
				Env: envVars,
			},
			Executor: ExecutorSpec{
				Cores:     int32(spec.CPUsPerTask),
				CoreLimit: fmt.Sprintf("%d", spec.CPUsPerTask),
				Instances: executorInstances,
				Memory:    memoryStr,
				Labels: map[string]string{
					"quantum.io/role": "executor",
				},
				VolumeMounts: []corev1.VolumeMount{
					{
						Name:      "shared-scratch",
						MountPath: "/scratch",
					},
				},
				Env: envVars,
			},
			Volumes: []corev1.Volume{
				{
					Name: "shared-scratch",
					VolumeSource: corev1.VolumeSource{
						PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
							ClaimName: "fsx-lustre-claim",
						},
					},
				},
			},
			NodeSelector: buildNodeSelector(spec),
		},
	}

	return app, nil
}

func buildSparkEnvironment(spec *slurm.JobSpec) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		// Spark configuration
		{Name: "SPARK_EXECUTOR_MEMORY", Value: spec.Memory},
		{Name: "SPARK_DRIVER_MEMORY", Value: spec.Memory},
		{Name: "PYTHONUNBUFFERED", Value: "1"},

		// Slurm compatibility
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
		{Name: "SLURM_NNODES", Value: fmt.Sprintf("%d", spec.Nodes)},
	}

	// GPU configuration for Spark Rapids
	if spec.GPUsPerNode > 0 {
		envVars = append(envVars, []corev1.EnvVar{
			{Name: "SPARK_RAPIDS_ENABLED", Value: "true"},
			{Name: "SPARK_EXECUTOR_RESOURCE_GPU_AMOUNT", Value: fmt.Sprintf("%d", spec.GPUsPerNode)},
		}...)
	}

	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	return envVars
}

func getSparkImage(spec *slurm.JobSpec) string {
	if spec.GPUsPerNode > 0 {
		// Spark with RAPIDS acceleration
		return "nvcr.io/nvidia/spark:3.5.0-rapids-23.10-cuda12.0"
	}
	return "apache/spark:3.5.0-python3"
}
