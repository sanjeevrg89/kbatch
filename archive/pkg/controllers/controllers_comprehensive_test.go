//go:build ignore

package controllers

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	ctrl "sigs.k8s.io/controller-runtime"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAcceleratorMatcherController_detectCloud_AllCases(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name         string
		annotations  map[string]string
		expectedCloud cloud.CloudProvider
	}{
		{
			name: "AWS from quantum.io/target-cloud",
			annotations: map[string]string{
				"quantum.io/target-cloud": "aws",
			},
			expectedCloud: cloud.ProviderAWS,
		},
		{
			name: "GCP from quantum.io/target-cloud",
			annotations: map[string]string{
				"quantum.io/target-cloud": "gcp",
			},
			expectedCloud: cloud.ProviderGCP,
		},
		{
			name: "Azure from quantum.io/target-cloud",
			annotations: map[string]string{
				"quantum.io/target-cloud": "azure",
			},
			expectedCloud: cloud.ProviderAzure,
		},
		{
			name: "AWS from multikueue annotation",
			annotations: map[string]string{
				"kueue.x-k8s.io/multikueue-target": "aws-cluster",
			},
			expectedCloud: cloud.ProviderAWS,
		},
		{
			name: "GCP from multikueue annotation",
			annotations: map[string]string{
				"kueue.x-k8s.io/multikueue-target": "gcp-cluster",
			},
			expectedCloud: cloud.ProviderGCP,
		},
		{
			name: "Azure from multikueue annotation",
			annotations: map[string]string{
				"kueue.x-k8s.io/multikueue-target": "azure-cluster",
			},
			expectedCloud: cloud.ProviderAzure,
		},
		{
			name:         "No annotation defaults to AWS",
			annotations:  map[string]string{},
			expectedCloud: cloud.ProviderAWS,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workload := &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: tt.annotations,
				},
			}

			result := controller.detectCloud(workload)
			assert.Equal(t, tt.expectedCloud, result)
		})
	}
}

func TestAcceleratorMatcherController_detectGPUType(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name        string
		nodeSelector map[string]string
		annotations  map[string]string
		expectedGPU string
	}{
		{
			name: "GPU type from node selector",
			nodeSelector: map[string]string{
				"gpu-type": "a100-80gb",
			},
			expectedGPU: "a100-80gb",
		},
		{
			name: "GPU type from accelerator node selector",
			nodeSelector: map[string]string{
				"accelerator-type": "h100",
			},
			expectedGPU: "h100",
		},
		{
			name: "GPU type from annotation",
			annotations: map[string]string{
				"quantum.io/gpu-type": "v100",
			},
			expectedGPU: "v100",
		},
		{
			name:         "No GPU type specified",
			nodeSelector: map[string]string{},
			annotations:  map[string]string{},
			expectedGPU: "a100",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					NodeSelector: tt.nodeSelector,
				},
				ObjectMeta: metav1.ObjectMeta{
					Annotations: tt.annotations,
				},
			}

			result := controller.detectGPUType(pod, corev1.ResourceList{})
			assert.Equal(t, tt.expectedGPU, result)
		})
	}
}

func TestAcceleratorMatcherController_matchAWSInstance_KnownCases(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name           string
		accelType      string
		count          int
		expectedResult string
		shouldError    bool
	}{
		{
			name:           "8x H100",
			accelType:      "h100",
			count:          8,
			expectedResult: "p5.48xlarge",
			shouldError:    false,
		},
			{
			name:           "8x A100 40GB",
			accelType:      "a100",
			count:          8,
			expectedResult: "p4d.24xlarge",
			shouldError:    false,
		},
		{
			name:           "8x A100 80GB",
			accelType:      "a100-80gb",
			count:          8,
			expectedResult: "p4de.24xlarge",
			shouldError:    false,
		},
		{
			name:           "1x A10G",
			accelType:      "a10g",
			count:          1,
			expectedResult: "g5.xlarge",
			shouldError:    false,
		},
		{
			name:           "4x T4",
			accelType:      "t4",
			count:          4,
			expectedResult: "g4dn.12xlarge",
			shouldError:    false,
		},
		{
			name:           "8x T4",
			accelType:      "t4",
			count:          8,
			expectedResult: "g4dn.metal",
			shouldError:    false,
		},
		{
			name:        "Unknown accelerator",
			accelType:   "unknown-gpu",
			count:       1,
			shouldError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &AcceleratorRequirement{
				Type:  tt.accelType,
				Count: tt.count,
			}

			result, err := controller.matchAWSInstance(req)

			if tt.shouldError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedResult, result)
			}
		})
	}
}

func TestAcceleratorMatcherController_matchGCPInstance_KnownCases(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name           string
		accelType      string
		count          int
		expectedResult string
		shouldError    bool
	}{
		{
			name:           "8x H100",
			accelType:      "h100",
			count:          8,
			expectedResult: "a3-highgpu-8g",
			shouldError:    false,
		},
		{
			name:           "4x A100 40GB",
			accelType:      "a100",
			count:          4,
			expectedResult: "a2-highgpu-4g",
			shouldError:    false,
		},
		{
			name:           "4x A100 80GB",
			accelType:      "a100-80gb",
			count:          4,
			expectedResult: "a2-ultragpu-4g",
			shouldError:    false,
		},
		{
			name:        "Unknown accelerator",
			accelType:   "unknown-gpu",
			count:       1,
			shouldError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &AcceleratorRequirement{
				Type:  tt.accelType,
				Count: tt.count,
			}

			result, err := controller.matchGCPInstance(req)

			if tt.shouldError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedResult, result)
			}
		})
	}
}

func TestAcceleratorMatcherController_matchAzureInstance_KnownCases(t *testing.T) {
	controller := &AcceleratorMatcherController{}

	tests := []struct {
		name           string
		accelType      string
		count          int
		expectedResult string
		shouldError    bool
	}{
		{
			name:           "8x H100",
			accelType:      "h100",
			count:          8,
			expectedResult: "Standard_ND96isr_H100_v5",
			shouldError:    false,
		},
		{
			name:           "8x A100",
			accelType:      "a100",
			count:          8,
			expectedResult: "Standard_ND96asr_v4",
			shouldError:    false,
		},
		{
			name:           "8x A100 80GB",
			accelType:      "a100-80gb",
			count:          8,
			expectedResult: "Standard_ND96amsr_A100_v4",
			shouldError:    false,
		},
		{
			name:        "Unknown accelerator",
			accelType:   "unknown-gpu",
			count:       1,
			shouldError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &AcceleratorRequirement{
				Type:  tt.accelType,
				Count: tt.count,
			}

			result, err := controller.matchAzureInstance(req)

			if tt.shouldError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedResult, result)
			}
		})
	}
}

func TestAcceleratorMatcherController_Reconcile_SkipConditions(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	tests := []struct {
		name          string
		workload      *kueuev1beta1.Workload
		expectRequeue bool
	}{
		{
			name: "skip if already admitted",
			workload: &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-workload",
				},
				Status: kueuev1beta1.WorkloadStatus{
					Admission: &kueuev1beta1.Admission{},
				},
			},
			expectRequeue: false,
		},
		{
			name: "skip if already matched",
			workload: &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "test-workload",
					Annotations: map[string]string{
						"quantum.io/accelerator-matched": "true",
					},
				},
			},
			expectRequeue: false,
		},
		{
			name: "skip if no accelerators and not matched",
			workload: &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-workload",
				},
				Spec: kueuev1beta1.WorkloadSpec{
					PodSets: []kueuev1beta1.PodSet{
						{
							Name: "main",
							Template: corev1.PodTemplateSpec{
								Spec: corev1.PodSpec{
									Containers: []corev1.Container{
										{
											Name: "worker",
											Resources: corev1.ResourceRequirements{
												Requests: corev1.ResourceList{},
											},
										},
									},
								},
							},
						},
					},
				},
			},
			expectRequeue: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
			controller := &AcceleratorMatcherController{
				Client: fakeClient,
				Scheme: scheme,
			}

			ctx := context.Background()
			err := fakeClient.Create(ctx, tt.workload)
			require.NoError(t, err)

			req := ctrl.Request{
				NamespacedName: types.NamespacedName{
					Name:      tt.workload.Name,
					Namespace: tt.workload.Namespace,
				},
			}

			result, err := controller.Reconcile(ctx, req)

			assert.NoError(t, err)
			assert.Equal(t, tt.expectRequeue, result.Requeue)
		})
	}
}

func TestAcceleratorMatcherController_markMatched(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-workload",
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()
	controller := &AcceleratorMatcherController{
		Client: fakeClient,
	}

	ctx := context.Background()

	result, err := controller.markMatched(ctx, workload, "p4d.24xlarge")

	assert.NoError(t, err)
	assert.False(t, result.Requeue)

	// Verify annotations
	updatedWorkload := &kueuev1beta1.Workload{}
	err = fakeClient.Get(ctx, types.NamespacedName{Name: "test-workload"}, updatedWorkload)
	assert.NoError(t, err)
	assert.Equal(t, "true", updatedWorkload.Annotations["quantum.io/accelerator-matched"])
	assert.Equal(t, "p4d.24xlarge", updatedWorkload.Annotations["quantum.io/matched-instance-type"])
	assert.NotEmpty(t, updatedWorkload.Annotations["quantum.io/matched-at"])
}

func TestDevModeReconciler_shouldExclude_Patterns(t *testing.T) {
	reconciler := &DevModeReconciler{}

	tests := []struct {
		name     string
		path     string
		patterns []string
		expected bool
	}{
		{
			name:     "exact match - node_modules",
			path:     "/test/node_modules/file.js",
			patterns: []string{"node_modules"},
			expected: true,
		},
		{
			name:     "wildcard match - *.log",
			path:     "/test/debug.log",
			patterns: []string{"*.log"},
			expected: true,
		},
		{
			name:     "no match",
			path:     "/test/file.py",
			patterns: []string{"*.log", "node_modules"},
			expected: false,
		},
		{
			name:     "directory pattern",
			path:     "/test/__pycache__/file.pyc",
			patterns: []string{"__pycache__"},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := reconciler.shouldExclude(tt.path, tt.patterns)
			assert.Equal(t, tt.expected, result)
		})
	}
}
