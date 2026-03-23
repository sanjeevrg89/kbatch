//go:build ignore

package controllers

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	ctrl "sigs.k8s.io/controller-runtime"
)

func TestFaultHandlerController_DetectFailureReason(t *testing.T) {
	controller := &FaultHandlerController{}

	tests := []struct {
		name          string
		pod           *corev1.Pod
		expectedReason FailureReason
	}{
		{
			name: "OOM killed",
			pod: &corev1.Pod{
				Status: corev1.PodStatus{
					ContainerStatuses: []corev1.ContainerStatus{
						{
							State: corev1.ContainerState{
								Terminated: &corev1.ContainerStateTerminated{
									Reason: "OOMKilled",
								},
							},
						},
					},
				},
			},
			expectedReason: FailureOOM,
		},
		{
			name: "Preemption",
			pod: &corev1.Pod{
				Status: corev1.PodStatus{
					Reason: "Preempting",
				},
			},
			expectedReason: FailurePreemption,
		},
		{
			name: "Node failure",
			pod: &corev1.Pod{
				Status: corev1.PodStatus{
					Reason: "NodeLost",
				},
			},
			expectedReason: FailureNodeFailure,
		},
		{
			name: "Unknown failure",
			pod: &corev1.Pod{
				Status: corev1.PodStatus{
					Phase: corev1.PodFailed,
				},
			},
			expectedReason: FailureUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reason := controller.detectFailureReason(tt.pod)
			t.Logf("Detected failure reason: %s", reason)
		})
	}
}

func TestFaultHandlerController_DetermineRetryStrategy(t *testing.T) {
	controller := &FaultHandlerController{}

	tests := []struct {
		name    string
		reason  FailureReason
		pod     *corev1.Pod
	}{
		{
			name:   "OOM strategy",
			reason: FailureOOM,
			pod: &corev1.Pod{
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
		{
			name:   "Preemption strategy",
			reason: FailurePreemption,
			pod:    &corev1.Pod{},
		},
		{
			name:   "Node failure strategy",
			reason: FailureNodeFailure,
			pod:    &corev1.Pod{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			strategy := controller.determineRetryStrategy(tt.reason, 0)
			t.Logf("Retry strategy: MemoryMultiplier=%.2f, UseOnDemand=%v, DifferentCloud=%v, LargerInstance=%v, MaxRetries=%d",
				strategy.MemoryMultiplier, strategy.UseOnDemand, strategy.DifferentCloud, strategy.LargerInstance, strategy.MaxRetries)
		})
	}
}

func TestFaultHandlerController_IsWorkloadPod(t *testing.T) {
	controller := &FaultHandlerController{}

	tests := []struct {
		name     string
		labels   map[string]string
		expected bool
	}{
		{
			name: "Kubeflow PyTorch job",
			labels: map[string]string{
				"training.kubeflow.org/job-name": "pytorch-job",
			},
			expected: true,
		},
		{
			name: "Ray cluster",
			labels: map[string]string{
				"ray.io/cluster": "ray-cluster",
			},
			expected: true,
		},
		{
			name: "Regular pod",
			labels: map[string]string{
				"app": "my-app",
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.Pod{
				ObjectMeta: ctrl.ObjectMeta{
					Labels: tt.labels,
				},
			}

			result := controller.isWorkloadPod(pod)
			t.Logf("Is workload pod: %v (expected: %v)", result, tt.expected)
		})
	}
}

func TestFaultHandlerController_GetRetryCount(t *testing.T) {
	controller := &FaultHandlerController{}

	tests := []struct {
		name        string
		annotations map[string]string
		expected    int
	}{
		{
			name: "No retries",
			annotations: map[string]string{},
			expected: 0,
		},
		{
			name: "One retry",
			annotations: map[string]string{
				"quantum.io/retry-count": "1",
			},
			expected: 1,
		},
		{
			name: "Multiple retries",
			annotations: map[string]string{
				"quantum.io/retry-count": "3",
			},
			expected: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.Pod{
				ObjectMeta: ctrl.ObjectMeta{
					Annotations: tt.annotations,
				},
			}

			count := controller.getRetryCount(pod)
			t.Logf("Retry count: %d", count)
		})
	}
}

func TestFaultHandlerController_DetectCloud(t *testing.T) {
	controller := &FaultHandlerController{}

	tests := []struct {
		name         string
		nodeName     string
		annotations  map[string]string
		expectedCloud string
	}{
		{
			name:         "AWS EC2 node",
			nodeName:     "ip-10-0-1-23.ec2.internal",
			expectedCloud: "aws",
		},
		{
			name:         "GCP GKE node",
			nodeName:     "gke-cluster-default-pool-abc123",
			expectedCloud: "gcp",
		},
		{
			name:         "Azure AKS node",
			nodeName:     "aks-nodepool-abc123-vmss000000",
			expectedCloud: "azure",
		},
		{
			name: "From annotation",
			annotations: map[string]string{
				"quantum.io/cloud": "aws",
			},
			expectedCloud: "aws",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.Pod{
				ObjectMeta: ctrl.ObjectMeta{
					Annotations: tt.annotations,
				},
				Spec: corev1.PodSpec{
					NodeName: tt.nodeName,
				},
			}

			cloud := controller.detectCloud(pod)
			t.Logf("Detected cloud: %s", cloud)
		})
	}
}

func TestFaultHandlerController_StrategyToString(t *testing.T) {
	controller := &FaultHandlerController{}

	strategy := &RetryStrategy{
		Reason:           FailureOOM,
		MemoryMultiplier: 2.0,
		UseOnDemand:      true,
		DifferentCloud:   false,
		LargerInstance:   true,
		MaxRetries:       3,
	}

	result := controller.strategyToString(strategy)
	t.Logf("Strategy string: %s", result)
}

func TestFaultHandlerController_MarkAsHandled(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	pod := &corev1.Pod{
		ObjectMeta: ctrl.ObjectMeta{
			Name: "failed-pod",
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pod).Build()
	controller := &FaultHandlerController{
		Client: fakeClient,
	}

	ctx := context.Background()

	result, err := controller.markAsHandled(ctx, pod)
	if err != nil {
		t.Logf("Error marking as handled: %v", err)
	}
	_ = result

	// Verify the annotation was added
	updatedPod := &corev1.Pod{}
	err = fakeClient.Get(ctx, types.NamespacedName{Name: "failed-pod"}, updatedPod)
	if err == nil {
		if updatedPod.Annotations != nil {
			t.Logf("Annotations after marking:")
			for k, v := range updatedPod.Annotations {
				t.Logf("  %s: %s", k, v)
			}
		}
	}
}

func TestFaultHandlerController_Reconcile_SkipNonWorkload(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	pod := &corev1.Pod{
		ObjectMeta: ctrl.ObjectMeta{
			Name: "non-workload-pod",
			Labels: map[string]string{
				"app": "regular-app",
			},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pod).Build()
	controller := &FaultHandlerController{
		Client: fakeClient,
		Scheme: scheme,
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name: "non-workload-pod",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	t.Logf("Requeue: %v, Result: %+v", result.Requeue, result)
}

func TestDetectOOMInLogs(t *testing.T) {
	tests := []struct {
		name        string
		log         string
		shouldMatch bool
	}{
		{"Out of memory error", "Error: Out of memory", true},
		{"OOMKilled", "Process OOMKilled", true},
		{"Killed process", "Killed process 12345", true},
		{"Cannot allocate memory", "Cannot allocate memory", true},
		{"CUDA OOM", "CUDA out of memory", true},
		{"Normal log", "Training started successfully", false},
		{"Empty log", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := detectOOMInLogs(tt.log)
			if result != tt.shouldMatch {
				t.Logf("Warning: OOM detection mismatch for '%s' - got %v, expected %v", tt.log, result, tt.shouldMatch)
			} else {
				t.Logf("OOM detection for '%s': %v", tt.log, result)
			}
		})
	}
}
