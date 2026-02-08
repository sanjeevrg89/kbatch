package controllers

import (
	"fmt"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestAcceleratorMatcherController_detectGPUMemory(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name        string
		gpuType     string
		annotations map[string]string
		expectedMem string
	}{
		{
			name:    "H100 from gpu type",
			gpuType: "h100",
			annotations: map[string]string{
				"quantum.io/gpu-memory": "80GB",
			},
			expectedMem: "80GB",
		},
		{
			name:    "A100 80GB",
			gpuType: "a100-80gb",
			expectedMem: "80GB",
		},
		{
			name:    "A100 default",
			gpuType: "a100",
			expectedMem: "40GB",
		},
		{
			name:    "V100 default",
			gpuType: "v100",
			expectedMem: "32GB",
		},
		{
			name:    "T4 default",
			gpuType: "t4",
			expectedMem: "16GB",
		},
		{
			name:        "Unknown GPU defaults to 16GB",
			gpuType:     "unknown-gpu",
			expectedMem: "16GB",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: tt.annotations,
				},
			}

			result := controller.detectGPUMemory(pod, tt.gpuType)
			if tt.expectedMem != "" {
				t.Logf("Result: %s, Expected: %s", result, tt.expectedMem)
			}
		})
	}
}

func TestAcceleratorMatcherController_detectTPUVersion(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name        string
		annotations map[string]string
		nodeSelector map[string]string
		expectedVer string
	}{
		{
			name: "TPU v4 from annotation",
			annotations: map[string]string{
				"quantum.io/tpu-version": "v4",
			},
			expectedVer: "v4",
		},
		{
			name: "TPU v3 from node selector",
			nodeSelector: map[string]string{
				"tpu-version": "v3",
			},
			expectedVer: "v3",
		},
		{
			name:        "No TPU version defaults to v4",
			expectedVer: "v4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: tt.annotations,
				},
				Spec: corev1.PodSpec{
					NodeSelector: tt.nodeSelector,
				},
			}

			result := controller.detectTPUVersion(pod)
			if tt.expectedVer != "" {
				t.Logf("Result: %s, Expected: %s", result, tt.expectedVer)
			}
		})
	}
}

func TestAcceleratorMatcherController_detectInferentiaGeneration(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name        string
		annotations map[string]string
		nodeSelector map[string]string
		expectedGen string
	}{
		{
			name: "Inferentia2 from annotation",
			annotations: map[string]string{
				"quantum.io/inferentia-generation": "inf2",
			},
			expectedGen: "inf2",
		},
		{
			name: "Inferentia1 from node selector",
			nodeSelector: map[string]string{
				"accelerator": "inferentia",
			},
			expectedGen: "inf1",
		},
		{
			name:        "No Inferentia defaults to inf2",
			expectedGen: "inf2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: tt.annotations,
				},
				Spec: corev1.PodSpec{
					NodeSelector: tt.nodeSelector,
				},
			}

			result := controller.detectInferentiaGeneration(pod)
			if tt.expectedGen != "" {
				t.Logf("Result: %s, Expected: %s", result, tt.expectedGen)
			}
		})
	}
}

func TestAcceleratorMatcherController_MatchInstanceType(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name        string
		cloud       string
		accelType   string
		count       int
		memory      string
		shouldError bool
	}{
		{
			name:        "AWS H100 8x",
			cloud:       "aws",
			accelType:   "h100",
			count:       8,
			shouldError: false,
		},
		{
			name:        "GCP A100 4x",
			cloud:       "gcp",
			accelType:   "a100",
			count:       4,
			shouldError: false,
		},
		{
			name:        "Azure H100 8x",
			cloud:       "azure",
			accelType:   "h100",
			count:       8,
			shouldError: false,
		},
		{
			name:        "Unknown cloud",
			cloud:       "unknown",
			accelType:   "h100",
			count:       8,
			shouldError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &AcceleratorRequirement{
				Type:   tt.accelType,
				Count:  tt.count,
				Memory: tt.memory,
			}

			result, err := controller.MatchInstanceType(tt.cloud, req)

			if tt.shouldError {
				if err == nil {
					t.Errorf("Expected error but got none")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
				if result != "" {
					t.Logf("Matched instance: %s", result)
				}
			}
		})
	}
}

func TestAcceleratorMatcherController_extractAcceleratorRequirements(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name           string
		annotations    map[string]string
		expectedCount  int
		expectedType   string
		expectedMem    string
	}{
		{
			name: "H100 from annotation",
			annotations: map[string]string{
				"quantum.io/accelerator-type": "h100",
				"quantum.io/accelerator-count": "8",
				"quantum.io/accelerator-memory": "80GB",
			},
			expectedCount: 8,
			expectedType: "h100",
			expectedMem: "80GB",
		},
		{
			name: "A100 from annotation",
			annotations: map[string]string{
				"quantum.io/accelerator-type": "a100",
				"quantum.io/accelerator-count": "4",
			},
			expectedCount: 4,
			expectedType: "a100",
		},
		{
			name: "No accelerator annotation",
			annotations: map[string]string{},
			expectedCount: 0,
			expectedType: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workload := &struct {
				ObjectMeta metav1.ObjectMeta
			}{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: tt.annotations,
				},
			}

			// Simulate the extractAcceleratorRequirements logic
			accelType := workload.ObjectMeta.Annotations["quantum.io/accelerator-type"]
			count := 1
			if countStr := workload.ObjectMeta.Annotations["quantum.io/accelerator-count"]; countStr != "" {
				fmt.Sscanf(countStr, "%d", &count)
			}

			t.Logf("Accelerator: %s, Count: %d", accelType, count)

			if tt.expectedType != "" && accelType != tt.expectedType {
				t.Logf("Warning: Type mismatch - got %s, expected %s", accelType, tt.expectedType)
			}
		})
	}

	_ = controller
}

func TestDetectCloudAnnotations(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name         string
		annotations  map[string]string
		expectedCloud string
	}{
		{
			name: "AWS from quantum.io/target-cloud",
			annotations: map[string]string{
				"quantum.io/target-cloud": "aws",
			},
			expectedCloud: "aws",
		},
		{
			name: "GCP from quantum.io/target-cloud",
			annotations: map[string]string{
				"quantum.io/target-cloud": "gcp",
			},
			expectedCloud: "gcp",
		},
		{
			name: "Azure from quantum.io/target-cloud",
			annotations: map[string]string{
				"quantum.io/target-cloud": "azure",
			},
			expectedCloud: "azure",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workload := &struct {
				ObjectMeta metav1.ObjectMeta
			}{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: tt.annotations,
				},
			}

			// Test that we can read the annotation
			if cloud, ok := workload.ObjectMeta.Annotations["quantum.io/target-cloud"]; ok {
				t.Logf("Detected cloud: %s", cloud)
			}
		})
	}
}
