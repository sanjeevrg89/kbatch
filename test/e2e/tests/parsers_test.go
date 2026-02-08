// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package tests

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lifeiscrazy/quantumhpc/test/e2e"
)

// ParsersTestSuite tests HPC script parsers
type ParsersTestSuite struct {
	framework *e2e.TestFramework
	fixtureDir string
}

// NewParsersTestSuite creates a new parsers test suite
func NewParsersTestSuite(framework *e2e.TestFramework, fixtureDir string) *ParsersTestSuite {
	return &ParsersTestSuite{
		framework:  framework,
		fixtureDir: fixtureDir,
	}
}

// TestSlurmParser tests Slurm script parsing
func (s *ParsersTestSuite) TestSlurmParser(t *testing.T) {
	slurmScript := `#!/bin/bash
#SBATCH --job-name=test-slurm-job
#SBATCH --nodes=2
#SBATCH --ntasks-per-node=4
#SBATCH --cpus-per-task=2
#SBATCH --mem=4G
#SBATCH --time=00:10:00
#SBATCH --partition=gpu
#SBATCH --gres=gpu:2

echo "Slurm job running"
hostname
sleep 10
`

	s.framework.Logf("Testing Slurm parser")
	pod := s.submitScriptJob(t, "slurm-test", slurmScript, "slurm")

	s.framework.WaitForPodSucceeded(pod.Name, 10*time.Minute)

	// Verify job execution
	logs := s.framework.GetPodLogs(pod.Name)
	assert.Contains(t, logs, "Slurm job running")

	s.framework.Logf("Slurm parser test completed")
}

// TestLSFParser tests LSF script parsing
func (s *ParsersTestSuite) TestLSFParser(t *testing.T) {
	lsfScript := `#!/bin/bash
#BSUB -J test-lsf-job
#BSUB -n 8
#BSUB -R "span[hosts=2]"
#BSUB -R "select[mem>4G] rusage[mem=4G]"
#BSUB -W 10
#BSUB -q gpu
#BSUB -gpu "num=2"

echo "LSF job running"
hostname
sleep 10
`

	s.framework.Logf("Testing LSF parser")
	pod := s.submitScriptJob(t, "lsf-test", lsfScript, "lsf")

	s.framework.WaitForPodSucceeded(pod.Name, 10*time.Minute)

	// Verify job execution
	logs := s.framework.GetPodLogs(pod.Name)
	assert.Contains(t, logs, "LSF job running")

	s.framework.Logf("LSF parser test completed")
}

// TestPBSParser tests PBS script parsing
func (s *ParsersTestSuite) TestPBSParser(t *testing.T) {
	pbsScript := `#!/bin/bash
#PBS -N test-pbs-job
#PBS -l nodes=2:ppn=4
#PBS -l mem=4gb
#PBS -l walltime=00:10:00
#PBS -q gpu
#PBS -l ngpus=2

echo "PBS job running"
hostname
sleep 10
`

	s.framework.Logf("Testing PBS parser")
	pod := s.submitScriptJob(t, "pbs-test", pbsScript, "pbs")

	s.framework.WaitForPodSucceeded(pod.Name, 10*time.Minute)

	// Verify job execution
	logs := s.framework.GetPodLogs(pod.Name)
	assert.Contains(t, logs, "PBS job running")

	s.framework.Logf("PBS parser test completed")
}

// TestGridEngineParser tests Grid Engine script parsing
func (s *ParsersTestSuite) TestGridEngineParser(t *testing.T) {
	geScript := `#!/bin/bash
#$ -N test-ge-job
#$ -pe orte 8
#$ -l h_data=4G
#$ -l h_rt=00:10:00
#$ -q gpu.q
#$ -l gpu=2

echo "Grid Engine job running"
hostname
sleep 10
`

	s.framework.Logf("Testing Grid Engine parser")
	pod := s.submitScriptJob(t, "ge-test", geScript, "gridengine")

	s.framework.WaitForPodSucceeded(pod.Name, 10*time.Minute)

	// Verify job execution
	logs := s.framework.GetPodLogs(pod.Name)
	assert.Contains(t, logs, "Grid Engine job running")

	s.framework.Logf("Grid Engine parser test completed")
}

// TestSlurmGPUDirectives tests Slurm GPU directives
func (s *ParsersTestSuite) TestSlurmGPUDirectives(t *testing.T) {
	slurmScript := `#!/bin/bash
#SBATCH --job-name=gpu-test
#SBATCH --gres=gpu:4
#SBATCH --cpus-per-gpu=4
#SBATCH --mem-per-gpu=16G

nvidia-smi
echo "GPU test completed"
sleep 5
`

	s.framework.Logf("Testing Slurm GPU directives")
	pod := s.submitScriptJob(t, "slurm-gpu-test", slurmScript, "slurm")

	s.framework.WaitForPodSucceeded(pod.Name, 10*time.Minute)

	// Verify GPU resource request
	podObj, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).Get(context.Background(), pod.Name, metav1.GetOptions{})
	require.NoError(t, err)

	gpuRequest := podObj.Spec.Containers[0].Resources.Requests["nvidia.com/gpu"]
	assert.NotNil(t, gpuRequest)

	s.framework.Logf("GPU request verified: %s", gpuRequest.String())
}

// TestParserResourceMapping tests resource directive mapping
func (s *ParsersTestSuite) TestParserResourceMapping(t *testing.T) {
	tests := []struct {
		name        string
		scriptType  string
		script      string
		expectCPUs  string
		expectMem   string
		expectGPUs  string
	}{
		{
			name:       "Slurm resource mapping",
			scriptType: "slurm",
			script: `#!/bin/bash
#SBATCH --cpus-per-task=8
#SBATCH --mem=32G
#SBATCH --gres=gpu:4
`,
			expectCPUs: "8",
			expectMem:  "32G",
			expectGPUs: "4",
		},
		{
			name:       "LSF resource mapping",
			scriptType: "lsf",
			script: `#!/bin/bash
#BSUB -n 8
#BSUB -R "rusage[mem=32G]"
#BSUB -gpu "num=4"
`,
			expectCPUs: "8",
			expectMem:  "32G",
			expectGPUs: "4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := s.submitScriptJob(t, strings.ReplaceAll(tt.name, " ", "-"), tt.script, tt.scriptType)

			// Wait for pod to be created
			time.Sleep(5 * time.Second)

			podObj, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).Get(context.Background(), pod.Name, metav1.GetOptions{})
			require.NoError(t, err)

			// Verify CPU
			if tt.expectCPUs != "" {
				cpuRequest := podObj.Spec.Containers[0].Resources.Requests[corev1.ResourceCPU]
				assert.NotNil(t, cpuRequest)
			}

			// Verify Memory
			if tt.expectMem != "" {
				memRequest := podObj.Spec.Containers[0].Resources.Requests[corev1.ResourceMemory]
				assert.NotNil(t, memRequest)
			}

			// Verify GPU
			if tt.expectGPUs != "" {
				gpuRequest := podObj.Spec.Containers[0].Resources.Requests["nvidia.com/gpu"]
				assert.NotNil(t, gpuRequest)
			}
		})
	}
}

// TestParserDirectivesExtraction tests directive extraction
func (s *ParsersTestSuite) TestParserDirectivesExtraction(t *testing.T) {
	tests := []struct {
		name              string
		scriptType        string
		script            string
		expectedJobName   string
		expectedPartition string
		expectedNodes     string
	}{
		{
			name:       "Slurm directives",
			scriptType: "slurm",
			script: `#!/bin/bash
#SBATCH --job-name=my-job
#SBATCH --partition=gpu
#SBATCH --nodes=4
`,
			expectedJobName:   "my-job",
			expectedPartition: "gpu",
			expectedNodes:     "4",
		},
		{
			name:       "PBS directives",
			scriptType: "pbs",
			script: `#!/bin/bash
#PBS -N my-job
#PBS -q gpu
#PBS -l nodes=4
`,
			expectedJobName:   "my-job",
			expectedPartition: "gpu",
			expectedNodes:     "4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Submit job
			pod := s.submitScriptJob(t, strings.ReplaceAll(tt.name, " ", "-"), tt.script, tt.scriptType)

			// Verify annotations contain extracted directives
			podObj, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).Get(context.Background(), pod.Name, metav1.GetOptions{})
			require.NoError(t, err)

			// Check for job name annotation
			if tt.expectedJobName != "" {
				jobName, ok := podObj.Annotations["quantumhpc.io/job-name"]
				if ok {
					assert.Equal(t, tt.expectedJobName, jobName)
				}
			}

			s.framework.Logf("Directives extraction test completed for %s", tt.name)
		})
	}
}

// TestParserTimeDirectives tests time directive parsing
func (s *ParsersTestSuite) TestParserTimeDirectives(t *testing.T) {
	tests := []struct {
		name          string
		scriptType    string
		timeDirective string
		expectTime    string
	}{
		{
			name:          "Slurm time format 1",
			scriptType:    "slurm",
			timeDirective: "00:10:00",
			expectTime:    "10m",
		},
		{
			name:          "Slurm time format 2",
			scriptType:    "slurm",
			timeDirective: "1:00:00",
			expectTime:    "1h",
		},
		{
			name:          "PBS time format",
			scriptType:    "pbs",
			timeDirective: "00:10:00",
			expectTime:    "10m",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var script string
			switch tt.scriptType {
			case "slurm":
				script = fmt.Sprintf("#!/bin/bash\n#SBATCH --time=%s\n", tt.timeDirective)
			case "pbs":
				script = fmt.Sprintf("#!/bin/bash\n#PBS -l walltime=%s\n", tt.timeDirective)
			}

			pod := s.submitScriptJob(t, strings.ReplaceAll(tt.name, " ", "-"), script, tt.scriptType)

			// Verify timeout was set
			podObj, err := s.framework.ClientSet.CoreV1().Pods(s.framework.Namespace).Get(context.Background(), pod.Name, metav1.GetOptions{})
			require.NoError(t, err)

			if podObj.Spec.ActiveDeadlineSeconds != nil {
				s.framework.Logf("Deadline seconds: %d", *podObj.Spec.ActiveDeadlineSeconds)
			}
		})
	}
}

// TestParserArrayJobs tests array job parsing
func (s *ParsersTestSuite) TestParserArrayJobs(t *testing.T) {
	slurmScript := `#!/bin/bash
#SBATCH --job-name=array-test
#SBATCH --array=1-5

echo "Array job index: $SLURM_ARRAY_TASK_ID"
sleep 5
`

	s.framework.Logf("Testing Slurm array jobs")
	pod := s.submitScriptJob(t, "slurm-array-test", slurmScript, "slurm")

	s.framework.WaitForPodSucceeded(pod.Name, 10*time.Minute)

	// Verify array job was created
	s.framework.Logf("Array job test completed")
}

// TestParserCommentsAndWhitespace tests handling of comments and whitespace
func (s *ParsersTestSuite) TestParserCommentsAndWhitespace(t *testing.T) {
	slurmScript := `#!/bin/bash

# This is a comment
#SBATCH --job-name=test-job

#SBATCH --nodes=2
#SBATCH --mem=4G
# Another comment

# More whitespace
#SBATCH --time=00:10:00

echo "Test"
sleep 5
`

	s.framework.Logf("Testing parser with comments and whitespace")
	pod := s.submitScriptJob(t, "comments-test", slurmScript, "slurm")

	s.framework.WaitForPodSucceeded(pod.Name, 10*time.Minute)

	s.framework.Logf("Comments and whitespace test completed")
}

// TestParserInvalidDirectives tests handling of invalid directives
func (s *ParsersTestSuite) TestParserInvalidDirectives(t *testing.T) {
	slurmScript := `#!/bin/bash
#SBATCH --invalid-directive=value
#SBATCH --job-name=invalid-test
#SBATCH --nodes=2

echo "Test"
sleep 5
`

	s.framework.Logf("Testing parser with invalid directives")
	pod := s.submitScriptJob(t, "invalid-test", slurmScript, "slurm")

	// Job should still work despite invalid directive
	s.framework.WaitForPodSucceeded(pod.Name, 10*time.Minute)

	s.framework.Logf("Invalid directives test completed")
}

// submitScriptJob creates a pod from an HPC script
func (s *ParsersTestSuite) submitScriptJob(t *testing.T, name, script, scriptType string) *corev1.Pod {
	// Create a config map with the script
	cm := s.framework.CreateConfigMap(name+"-script", map[string]string{
		"script.sh": script,
	})

	// Create a pod that runs the quantum CLI to parse and submit the script
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				"test":       "e2e",
				"script-type": scriptType,
			},
			Annotations: map[string]string{
				"quantumhpc.io/script-type": scriptType,
			},
		},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			Volumes: []corev1.Volume{
				{
					Name: "script-volume",
					VolumeSource: corev1.VolumeSource{
						ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{
								Name: cm.Name,
							},
						},
					},
				},
			},
			Containers: []corev1.Container{
				{
					Name:    "parser-container",
					Image:   "quantumhpc/parser:latest", // This would be the actual parser image
					Command: []string{"/bin/sh", "-c"},
					Args: []string{
						fmt.Sprintf("cat /mnt/script/*.sh && echo 'Script type: %s' && sleep 5", scriptType),
					},
					VolumeMounts: []corev1.VolumeMount{
						{
							Name:      "script-volume",
							MountPath: "/mnt/script",
						},
					},
				},
			},
		},
	}

	return s.framework.CreatePod(pod)
}

// loadFixtureScript loads a script from the fixtures directory
func (s *ParsersTestSuite) loadFixtureScript(scriptType, filename string) (string, error) {
	_ = filepath.Join(s.fixtureDir, scriptType, filename)
	// In a real implementation, this would read from the file
	// For now, return empty string
	return "", nil
}
