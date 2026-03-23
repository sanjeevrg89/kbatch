//go:build ignore

package translate

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/runtime"
)

// TestTranslateJob tests the TranslateJob function
func TestTranslateJob(t *testing.T) {
	tests := []struct {
		name         string
		workloadType slurm.WorkloadType
		validate     func(*testing.T, runtime.Object, error)
	}{
		{
			name:         "PyTorch job",
			workloadType: slurm.WorkloadTypePyTorch,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "TensorFlow job",
			workloadType: slurm.WorkloadTypeTensorFlow,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "JAX job",
			workloadType: slurm.WorkloadTypeJAX,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "XGBoost job",
			workloadType: slurm.WorkloadTypeXGBoost,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "Ray job",
			workloadType: slurm.WorkloadTypeRay,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "Ray Train job",
			workloadType: slurm.WorkloadTypeRayTrain,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "Ray Serve job",
			workloadType: slurm.WorkloadTypeRayServe,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "Dask job",
			workloadType: slurm.WorkloadTypeDask,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "Spark job",
			workloadType: slurm.WorkloadTypeSpark,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "vLLM job",
			workloadType: slurm.WorkloadTypevLLM,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "KServe job",
			workloadType: slurm.WorkloadTypeKServe,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "Generic batch job",
			workloadType: slurm.WorkloadTypeGenericBatch,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
		{
			name:         "Unknown workload type falls back to batch job",
			workloadType: slurm.WorkloadTypeUnknown,
			validate: func(t *testing.T, obj runtime.Object, err error) {
				assert.NoError(t, err)
				assert.NotNil(t, obj)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &slurm.JobSpec{
				Name:    "test-job",
				Nodes:   2,
				Memory:  "32G",
				Script:  "python train.py",
			}
			obj, err := TranslateJob(spec, tt.workloadType)
			tt.validate(t, obj, err)
		})
	}
}

// TestGetRecommendedTranslator tests the GetRecommendedTranslator function
func TestGetRecommendedTranslator(t *testing.T) {
	tests := []struct {
		name         string
		workloadType slurm.WorkloadType
		expected     string
	}{
		{
			name:         "PyTorch recommendation",
			workloadType: slurm.WorkloadTypePyTorch,
			expected:     "Kubeflow Training Operator (PyTorchJob)",
		},
		{
			name:         "TensorFlow recommendation",
			workloadType: slurm.WorkloadTypeTensorFlow,
			expected:     "Kubeflow Training Operator (TFJob)",
		},
		{
			name:         "JAX recommendation",
			workloadType: slurm.WorkloadTypeJAX,
			expected:     "Kubeflow Training Operator (JAXJob)",
		},
		{
			name:         "XGBoost recommendation",
			workloadType: slurm.WorkloadTypeXGBoost,
			expected:     "Kubeflow Training Operator (XGBoostJob)",
		},
		{
			name:         "MPI recommendation",
			workloadType: slurm.WorkloadTypeMPI,
			expected:     "MPI Operator (MPIJob)",
		},
		{
			name:         "Ray recommendation",
			workloadType: slurm.WorkloadTypeRay,
			expected:     "KubeRay (RayJob)",
		},
		{
			name:         "Ray Train recommendation",
			workloadType: slurm.WorkloadTypeRayTrain,
			expected:     "KubeRay (RayJob with Ray Train)",
		},
		{
			name:         "Ray Serve recommendation",
			workloadType: slurm.WorkloadTypeRayServe,
			expected:     "KubeRay (RayService)",
		},
		{
			name:         "Dask recommendation",
			workloadType: slurm.WorkloadTypeDask,
			expected:     "Dask Operator (DaskJob)",
		},
		{
			name:         "Spark recommendation",
			workloadType: slurm.WorkloadTypeSpark,
			expected:     "Spark Operator (SparkApplication)",
		},
		{
			name:         "vLLM recommendation",
			workloadType: slurm.WorkloadTypevLLM,
			expected:     "vLLM Deployment",
		},
		{
			name:         "KServe recommendation",
			workloadType: slurm.WorkloadTypeKServe,
			expected:     "KServe (InferenceService)",
		},
		{
			name:         "Unknown workload type",
			workloadType: slurm.WorkloadTypeUnknown,
			expected:     "Kubernetes Batch Job",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetRecommendedTranslator(tt.workloadType)
			assert.Equal(t, tt.expected, result)
		})
	}
}
