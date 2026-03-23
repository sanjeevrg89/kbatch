//go:build ignore

package translate

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
)

// TestSparkApplicationDeepCopyObject tests the DeepCopyObject method for SparkApplication
func TestSparkApplicationDeepCopyObject(t *testing.T) {
	t.Run("copy nil SparkApplication", func(t *testing.T) {
		var app *SparkApplication
		result := app.DeepCopyObject()
		assert.Nil(t, result)
	})

	t.Run("copy valid SparkApplication", func(t *testing.T) {
		mainClass := "org.apache.spark.examples.SparkPi"
		original := &SparkApplication{
			Spec: SparkApplicationSpec{
				Image:               "spark:3.5.0",
				MainClass:           &mainClass,
				MainApplicationFile: "local:///opt/spark/examples/jars/spark-examples_2.12-3.5.0.jar",
				SparkVersion:        "3.5.0",
				Driver: DriverSpec{
					Cores:  1,
					Memory: "512m",
				},
				Executor: ExecutorSpec{
					Cores:     2,
					Instances: 3,
					Memory:    "1g",
				},
			},
		}

		result := original.DeepCopyObject()
		assert.NotNil(t, result)

		copied, ok := result.(*SparkApplication)
		assert.True(t, ok)
		assert.Equal(t, original.Spec.Image, copied.Spec.Image)
		assert.Equal(t, original.Spec.Driver.Cores, copied.Spec.Driver.Cores)
		assert.Equal(t, original.Spec.Executor.Instances, copied.Spec.Executor.Instances)
	})
}

// TestSlurmToSparkJob tests the SlurmToSparkJob function
func TestSlurmToSparkJob(t *testing.T) {
	t.Run("single node Spark job", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:    "spark-pi",
			Nodes:   1,
			Memory:  "2G",
			Script:  "spark-submit --class org.apache.spark.examples.SparkPi",
		}

		obj, err := SlurmToSparkJob(spec)
		assert.NoError(t, err)
		assert.NotNil(t, obj)

		job, ok := obj.(*SparkApplication)
		assert.True(t, ok)
		assert.Equal(t, "spark-pi", job.Name)
		assert.Equal(t, int32(1), job.Spec.Executor.Instances)
	})

	t.Run("multi-node Spark job", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:    "spark-analytics",
			Nodes:   5,
			Memory:  "8G",
			Script:  "spark-submit analytics.py",
		}

		obj, err := SlurmToSparkJob(spec)
		assert.NoError(t, err)
		assert.NotNil(t, obj)

		job, ok := obj.(*SparkApplication)
		assert.True(t, ok)
		assert.Equal(t, "spark-analytics", job.Name)
		assert.Equal(t, int32(4), job.Spec.Executor.Instances) // Nodes - 1
	})
}
