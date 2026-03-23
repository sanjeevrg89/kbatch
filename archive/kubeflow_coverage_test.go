//go:build ignore

package translate

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
	tfjobv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
)

// TestSlurmToTensorFlowJob tests the SlurmToTensorFlowJob function
func TestSlurmToTensorFlowJob(t *testing.T) {
	t.Run("single node TensorFlow job", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:      "tf-job",
			Nodes:     1,
			Partition: "default",
			Account:   "research",
			Memory:    "16G",
		}

		obj, err := SlurmToTensorFlowJob(spec)
		assert.NoError(t, err)
		assert.NotNil(t, obj)

		job, ok := obj.(*tfjobv1.TFJob)
		assert.True(t, ok)
		assert.Equal(t, "tf-job", job.Name)
		assert.NotNil(t, job.Spec.TFReplicaSpecs)
	})

	t.Run("multi-node TensorFlow job with workers", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:      "tf-distributed",
			Nodes:     4,
			Partition: "gpu-queue",
			Memory:    "64G",
		}

		obj, err := SlurmToTensorFlowJob(spec)
		assert.NoError(t, err)
		assert.NotNil(t, obj)

		job, ok := obj.(*tfjobv1.TFJob)
		assert.True(t, ok)
		assert.Equal(t, "tf-distributed", job.Name)
	})

	t.Run("large TensorFlow job with parameter servers", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:  "tf-large",
			Nodes: 12, // Should trigger PS creation
			Memory: "128G",
		}

		obj, err := SlurmToTensorFlowJob(spec)
		assert.NoError(t, err)
		assert.NotNil(t, obj)

		job, ok := obj.(*tfjobv1.TFJob)
		assert.True(t, ok)
		assert.NotNil(t, job.Spec.TFReplicaSpecs)
	})
}

// TestSlurmToJAXJob tests the SlurmToJAXJob function
func TestSlurmToJAXJob(t *testing.T) {
	t.Run("single node JAX job", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:    "jax-job",
			Nodes:   1,
			Memory:  "32G",
			Script:  "python train.py",
		}

		obj, err := SlurmToJAXJob(spec)
		assert.NoError(t, err)
		assert.NotNil(t, obj)

		job, ok := obj.(*tfjobv1.JAXJob)
		assert.True(t, ok)
		assert.Equal(t, "jax-job", job.Name)
	})

	t.Run("multi-node JAX job", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:    "jax-distributed",
			Nodes:   8,
			Memory:  "256G",
			Script:  "python jax_train.py --parallel",
		}

		obj, err := SlurmToJAXJob(spec)
		assert.NoError(t, err)
		assert.NotNil(t, obj)

		job, ok := obj.(*tfjobv1.JAXJob)
		assert.True(t, ok)
		assert.Equal(t, "jax-distributed", job.Name)
	})
}

// TestSlurmToXGBoostJob tests the SlurmToXGBoostJob function
func TestSlurmToXGBoostJob(t *testing.T) {
	t.Run("single node XGBoost job", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:    "xgb-job",
			Nodes:   1,
			Memory:  "16G",
			Script:  "python xgb_train.py",
		}

		obj, err := SlurmToXGBoostJob(spec)
		assert.NoError(t, err)
		assert.NotNil(t, obj)

		job, ok := obj.(*tfjobv1.XGBoostJob)
		assert.True(t, ok)
		assert.Equal(t, "xgb-job", job.Name)
	})

	t.Run("distributed XGBoost job", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:    "xgb-distributed",
			Nodes:   4,
			Memory:  "64G",
			Script:  "python xgb_distributed.py",
		}

		obj, err := SlurmToXGBoostJob(spec)
		assert.NoError(t, err)
		assert.NotNil(t, obj)

		job, ok := obj.(*tfjobv1.XGBoostJob)
		assert.True(t, ok)
		assert.Equal(t, "xgb-distributed", job.Name)
	})
}
