package controllers

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuantumJobReconciler_Reconcile_NewJob(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
		},
		Spec: QuantumJobSpec{
			Nodes:       4,
			GPUsPerNode: 8,
			Image:       "python:3.9",
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-job",
			Namespace: "default",
		},
	}

	result, err := reconciler.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.True(t, result.RequeueAfter > 0)

	// Verify job was updated to Queued phase
	updatedJob := &QuantumJob{}
	err = fakeClient.Get(ctx, req.NamespacedName, updatedJob)
	assert.NoError(t, err)
	assert.Equal(t, JobPhaseQueued, updatedJob.Status.Phase)
	assert.NotNil(t, updatedJob.Status.SubmitTime)
}

func TestQuantumJobReconciler_Reconcile_FinalizerAdded(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
		},
		Spec: QuantumJobSpec{
			Nodes: 4,
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-job",
			Namespace: "default",
		},
	}

	// First reconciliation adds finalizer and sets to Queued
	result, err := reconciler.Reconcile(ctx, req)
	assert.NoError(t, err)

	updatedJob := &QuantumJob{}
	err = fakeClient.Get(ctx, req.NamespacedName, updatedJob)
	assert.NoError(t, err)
	assert.True(t, controllerutil.ContainsFinalizer(updatedJob, quantumJobFinalizer))
}

func TestQuantumJobReconciler_Reconcile_JobNotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "non-existent-job",
			Namespace: "default",
		},
	}

	result, err := reconciler.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.Equal(t, ctrl.Result{}, result)
}

func TestQuantumJobReconciler_handlePending(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
		},
		Spec: QuantumJobSpec{
			Nodes:       4,
			GPUsPerNode: 8,
		},
		Status: QuantumJobStatus{
			Phase: "",
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()

	result, err := reconciler.handlePending(ctx, job)

	assert.NoError(t, err)
	assert.True(t, result.RequeueAfter > 0)
	assert.Equal(t, JobPhaseQueued, job.Status.Phase)
	assert.NotNil(t, job.Status.SubmitTime)
}

func TestQuantumJobReconciler_handleQueued(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
		},
		Spec: QuantumJobSpec{
			Nodes: 4,
		},
		Status: QuantumJobStatus{
			Phase: JobPhaseQueued,
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()

	result, err := reconciler.handleQueued(ctx, job)

	assert.NoError(t, err)
	assert.True(t, result.RequeueAfter > 0)
	assert.Equal(t, JobPhaseScheduled, job.Status.Phase)
	assert.Equal(t, "kueue", job.Status.Backend)
}

func TestQuantumJobReconciler_handleScheduled(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
		},
		Spec: QuantumJobSpec{
			Nodes: 4,
		},
		Status: QuantumJobStatus{
			Phase:   JobPhaseScheduled,
			Backend: "kueue",
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()

	result, err := reconciler.handleScheduled(ctx, job)

	assert.NoError(t, err)
	assert.True(t, result.RequeueAfter > 0)
	assert.Equal(t, JobPhaseRunning, job.Status.Phase)
	assert.NotNil(t, job.Status.StartTime)
}

func TestQuantumJobReconciler_handleRunning(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
		},
		Spec: QuantumJobSpec{
			Nodes: 4,
		},
		Status: QuantumJobStatus{
			Phase: JobPhaseRunning,
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()

	result, err := reconciler.handleRunning(ctx, job)

	assert.NoError(t, err)
	assert.True(t, result.RequeueAfter > 0)
}

func TestQuantumJobReconciler_handleCompleted_Succeeded(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
		},
		Spec: QuantumJobSpec{
			Nodes: 4,
		},
		Status: QuantumJobStatus{
			Phase: JobPhaseSucceeded,
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()

	result, err := reconciler.handleCompleted(ctx, job)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)
}

func TestQuantumJobReconciler_handleCompleted_Failed(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
		},
		Spec: QuantumJobSpec{
			Nodes: 4,
		},
		Status: QuantumJobStatus{
			Phase: JobPhaseFailed,
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()

	result, err := reconciler.handleCompleted(ctx, job)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)
}

func TestQuantumJobReconciler_handleSuspended(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
		},
		Spec: QuantumJobSpec{
			Nodes: 4,
		},
		Status: QuantumJobStatus{
			Phase: JobPhaseSuspended,
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()

	result, err := reconciler.handleSuspended(ctx, job)

	assert.NoError(t, err)
	assert.True(t, result.RequeueAfter > 0)
}

func TestQuantumJobReconciler_handleDeletion(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	now := metav1.Now()
	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "test-job",
			Namespace:         "default",
			DeletionTimestamp: &now,
			Finalizers:        []string{quantumJobFinalizer},
		},
		Spec: QuantumJobSpec{
			Nodes: 4,
		},
		Status: QuantumJobStatus{
			ChildResources: []ChildResource{
				{
					APIVersion: "batch/v1",
					Kind:       "Job",
					Name:       "child-job",
					Namespace:  "default",
				},
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()

	result, err := reconciler.handleDeletion(ctx, job)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)
	assert.False(t, controllerutil.ContainsFinalizer(job, quantumJobFinalizer))
}

func TestSetCondition(t *testing.T) {
	job := &QuantumJob{
		Status: QuantumJobStatus{
			Conditions: []JobCondition{},
		},
	}

	setCondition(job, "TestType", corev1.ConditionTrue, "TestReason", "Test message")

	assert.Len(t, job.Status.Conditions, 1)
	assert.Equal(t, "TestType", job.Status.Conditions[0].Type)
	assert.Equal(t, corev1.ConditionTrue, job.Status.Conditions[0].Status)
	assert.Equal(t, "TestReason", job.Status.Conditions[0].Reason)
	assert.Equal(t, "Test message", job.Status.Conditions[0].Message)
}

func TestSetCondition_UpdateExisting(t *testing.T) {
	job := &QuantumJob{
		Status: QuantumJobStatus{
			Conditions: []JobCondition{
				{
					Type:    "TestType",
					Status:  corev1.ConditionFalse,
					Reason:  "OldReason",
					Message: "Old message",
				},
			},
		},
	}

	setCondition(job, "TestType", corev1.ConditionTrue, "NewReason", "New message")

	assert.Len(t, job.Status.Conditions, 1)
	assert.Equal(t, "TestType", job.Status.Conditions[0].Type)
	assert.Equal(t, corev1.ConditionTrue, job.Status.Conditions[0].Status)
	assert.Equal(t, "NewReason", job.Status.Conditions[0].Reason)
	assert.Equal(t, "New message", job.Status.Conditions[0].Message)
}

func TestGetCondition(t *testing.T) {
	job := &QuantumJob{
		Status: QuantumJobStatus{
			Conditions: []JobCondition{
				{
					Type:   "TestType",
					Status: corev1.ConditionTrue,
				},
			},
		},
	}

	condition := getCondition(job, "TestType")

	assert.NotNil(t, condition)
	assert.Equal(t, "TestType", condition.Type)
	assert.Equal(t, corev1.ConditionTrue, condition.Status)
}

func TestGetCondition_NotFound(t *testing.T) {
	job := &QuantumJob{
		Status: QuantumJobStatus{
			Conditions: []JobCondition{},
		},
	}

	condition := getCondition(job, "NonExistent")

	assert.Nil(t, condition)
}

func TestQuantumJob_DeepCopy(t *testing.T) {
	original := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
			Labels: map[string]string{
				"app": "test",
			},
		},
		Spec: QuantumJobSpec{
			Nodes:       4,
			GPUsPerNode: 8,
			Env: map[string]string{
				"TEST_VAR": "test-value",
			},
		},
		Status: QuantumJobStatus{
			Phase: JobPhaseRunning,
			Conditions: []JobCondition{
				{
					Type:   "TestType",
					Status: corev1.ConditionTrue,
				},
			},
		},
	}

	copied := original.DeepCopy()

	assert.Equal(t, original.Name, copied.Name)
	assert.Equal(t, original.Namespace, copied.Namespace)
	assert.Equal(t, original.Spec.Nodes, copied.Spec.Nodes)
	assert.Equal(t, original.Spec.GPUsPerNode, copied.Spec.GPUsPerNode)
	assert.Equal(t, original.Status.Phase, copied.Status.Phase)

	// Verify it's a deep copy
	copied.Name = "modified-job"
	copied.Spec.Nodes = 8
	copied.Status.Phase = JobPhaseSucceeded

	assert.Equal(t, "test-job", original.Name)
	assert.Equal(t, 4, original.Spec.Nodes)
	assert.Equal(t, JobPhaseRunning, original.Status.Phase)
}

func TestQuantumJob_DeepCopyObject(t *testing.T) {
	original := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-job",
			Namespace: "default",
		},
		Spec: QuantumJobSpec{
			Nodes: 4,
		},
	}

	copiedObj := original.DeepCopyObject()
	copied, ok := copiedObj.(*QuantumJob)

	require.True(t, ok)
	assert.Equal(t, original.Name, copied.Name)
	assert.Equal(t, original.Spec.Nodes, copied.Spec.Nodes)
}

func TestQuantumJobSpec_DeepCopyInto(t *testing.T) {
	original := &QuantumJobSpec{
		Nodes:           4,
		GPUsPerNode:     8,
		CPUsPerTask:     4,
		Memory:          "64Gi",
		TimeLimit:       "2h",
		Partition:       "gpu",
		Priority:        100,
		PreferCloud:     []string{"aws", "gcp"},
		ExcludeCloud:    []string{"azure"},
		AcceleratorType: "h100",
		WorkloadType:    "training",
		Image:           "python:3.9",
		Env: map[string]string{
			"VAR1": "value1",
			"VAR2": "value2",
		},
		Volumes: []VolumeMount{
			{
				Name:      "data",
				MountPath: "/data",
			},
		},
		ImagePullSecrets: []string{"my-secret"},
		NotifyChannels:   []string{"slack"},
	}

	var copy QuantumJobSpec
	original.DeepCopyInto(&copy)

	assert.Equal(t, original.Nodes, copy.Nodes)
	assert.Equal(t, original.GPUsPerNode, copy.GPUsPerNode)
	assert.Equal(t, original.CPUsPerTask, copy.CPUsPerTask)
	assert.Equal(t, original.Memory, copy.Memory)
	assert.Equal(t, original.TimeLimit, copy.TimeLimit)
	assert.Equal(t, original.Partition, copy.Partition)
	assert.Equal(t, original.Priority, copy.Priority)
	assert.Equal(t, original.PreferCloud, copy.PreferCloud)
	assert.Equal(t, original.ExcludeCloud, copy.ExcludeCloud)
	assert.Equal(t, original.AcceleratorType, copy.AcceleratorType)
	assert.Equal(t, original.WorkloadType, copy.WorkloadType)
	assert.Equal(t, original.Image, copy.Image)
	assert.Equal(t, original.Env, copy.Env)
	assert.Equal(t, original.Volumes, copy.Volumes)
	assert.Equal(t, original.ImagePullSecrets, copy.ImagePullSecrets)
	assert.Equal(t, original.NotifyChannels, copy.NotifyChannels)
}

func TestQuantumJobStatus_DeepCopyInto(t *testing.T) {
	now := metav1.Now()
	original := &QuantumJobStatus{
		Phase:        JobPhaseRunning,
		Backend:      "kueue",
		TargetCluster: "aws-cluster",
		RoutingReason: "Cost optimized",
		AllocatedCloud: "aws",
		AllocatedNodes: 4,
		AllocatedGPUs:  32,
		Progress:       50,
		ProgressMessage: "Training in progress",
		Message:        "Job is running",
		SubmitTime:     &now,
		StartTime:      &now,
		Conditions: []JobCondition{
			{
				Type:   "TestType",
				Status: corev1.ConditionTrue,
			},
		},
		ChildResources: []ChildResource{
			{
				APIVersion: "batch/v1",
				Kind:       "Job",
				Name:       "child-job",
			},
		},
	}

	var copy QuantumJobStatus
	original.DeepCopyInto(&copy)

	assert.Equal(t, original.Phase, copy.Phase)
	assert.Equal(t, original.Backend, copy.Backend)
	assert.Equal(t, original.TargetCluster, copy.TargetCluster)
	assert.Equal(t, original.RoutingReason, copy.RoutingReason)
	assert.Equal(t, original.AllocatedCloud, copy.AllocatedCloud)
	assert.Equal(t, original.AllocatedNodes, copy.AllocatedNodes)
	assert.Equal(t, original.AllocatedGPUs, copy.AllocatedGPUs)
	assert.Equal(t, original.Progress, copy.Progress)
	assert.Equal(t, original.ProgressMessage, copy.ProgressMessage)
	assert.Equal(t, original.Message, copy.Message)
	assert.NotNil(t, copy.SubmitTime)
	assert.NotNil(t, copy.StartTime)
	assert.Len(t, copy.Conditions, 1)
	assert.Len(t, copy.ChildResources, 1)
}

func TestQuantumJobList_DeepCopy(t *testing.T) {
	original := &QuantumJobList{
		Items: []QuantumJob{
			{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "job-1",
					Namespace: "default",
				},
			},
			{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "job-2",
					Namespace: "default",
				},
			},
		},
	}

	copied := original.DeepCopy()

	assert.Len(t, copied.Items, 2)
	assert.Equal(t, "job-1", copied.Items[0].Name)
	assert.Equal(t, "job-2", copied.Items[1].Name)

	// Verify deep copy
	copied.Items[0].Name = "modified"
	assert.Equal(t, "job-1", original.Items[0].Name)
}

func TestJobPhase_StringValues(t *testing.T) {
	phases := []JobPhase{
		JobPhasePending,
		JobPhaseQueued,
		JobPhaseScheduled,
		JobPhaseRunning,
		JobPhaseSucceeded,
		JobPhaseFailed,
		JobPhaseCancelled,
		JobPhasePreempted,
		JobPhaseSuspended,
	}

	for _, phase := range phases {
		assert.NotEmpty(t, string(phase))
	}
}

func TestQuantumJobReconciler_Reconcile_UnknownPhase(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	job := &QuantumJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "test-job",
			Namespace:         "default",
			Finalizers:        []string{quantumJobFinalizer},
		},
		Spec: QuantumJobSpec{
			Nodes: 4,
		},
		Status: QuantumJobStatus{
			Phase: "UnknownPhase",
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(job).Build()
	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Client:   fakeClient,
		Scheme:   scheme,
		Recorder: recorder,
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-job",
			Namespace: "default",
		},
	}

	result, err := reconciler.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.True(t, result.RequeueAfter > 0)

	// Unknown phase should be treated as pending
	updatedJob := &QuantumJob{}
	err = fakeClient.Get(ctx, req.NamespacedName, updatedJob)
	assert.NoError(t, err)
	// Should transition to Queued
	assert.Equal(t, JobPhaseQueued, updatedJob.Status.Phase)
}

func TestQuantumJob_ReeplicateWithVolumes(t *testing.T) {
	volumes := []VolumeMount{
		{
			Name:      "data",
			MountPath: "/data",
			ReadOnly:  true,
			PVC:       "data-pvc",
		},
		{
			Name:      "config",
			MountPath: "/config",
			ConfigMap: "app-config",
		},
		{
			Name:      "secret",
			MountPath: "/secret",
			Secret:    "app-secret",
		},
		{
			Name:      "tmp",
			MountPath: "/tmp",
			EmptyDir:  true,
		},
		{
			Name:      "host-tmp",
			MountPath: "/host/tmp",
			HostPath:  "/tmp",
		},
		{
			Name:      "nfs-data",
			MountPath: "/nfs",
			NFS: &NFSVolumeSource{
				Server:   "nfs.example.com",
				Path:     "/exports/data",
				ReadOnly: false,
			},
		},
	}

	for _, vol := range volumes {
		assert.NotEmpty(t, vol.Name)
		assert.NotEmpty(t, vol.MountPath)
	}
}

func TestQuantumJobReconciler_SetupWithManager(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	recorder := record.NewFakeRecorder(10)
	reconciler := &QuantumJobReconciler{
		Scheme:   scheme,
		Recorder: recorder,
	}

	err := reconciler.SetupWithManager(nil)
	assert.NoError(t, err)
}

func TestChildResource_Structure(t *testing.T) {
	child := ChildResource{
		APIVersion: "batch/v1",
		Kind:       "Job",
		Name:       "test-job",
		Namespace:  "default",
		UID:        "test-uid-12345",
	}

	assert.Equal(t, "batch/v1", child.APIVersion)
	assert.Equal(t, "Job", child.Kind)
	assert.Equal(t, "test-job", child.Name)
	assert.Equal(t, "default", child.Namespace)
	assert.Equal(t, "test-uid-12345", child.UID)
}

func TestQuantumJobSpec_DefaultValues(t *testing.T) {
	spec := QuantumJobSpec{
		Image: "python:3.9",
	}

	// Test default values
	assert.False(t, spec.SpotEnabled)
	assert.False(t, spec.IsInference)
	assert.False(t, spec.ElasticEnabled)
	assert.False(t, spec.CheckpointEnabled)
	assert.False(t, costOptimization)
	assert.Equal(t, 0, spec.MaxBudget)
	assert.Equal(t, 0, spec.Nodes)
	assert.Equal(t, 0, spec.GPUsPerNode)
}

func TestQuantumJobStatus_AllocationInfo(t *testing.T) {
	status := QuantumJobStatus{
		AllocatedCloud:       "aws",
		AllocatedRegion:      "us-east-1",
		AllocatedNodes:       4,
		AllocatedGPUs:        32,
		AcceleratorType:      "h100-80gb",
		EstimatedCostPerHour: 25.50,
		ActualCost:           12.75,
	}

	assert.Equal(t, "aws", status.AllocatedCloud)
	assert.Equal(t, "us-east-1", status.AllocatedRegion)
	assert.Equal(t, 4, status.AllocatedNodes)
	assert.Equal(t, 32, status.AllocatedGPUs)
	assert.Equal(t, "h100-80gb", status.AcceleratorType)
	assert.Equal(t, 25.50, status.EstimatedCostPerHour)
	assert.Equal(t, 12.75, status.ActualCost)
}

func TestNFSVolumeSource_Structure(t *testing.T) {
	nfs := &NFSVolumeSource{
		Server:   "nfs.example.com",
		Path:     "/exports/data",
		ReadOnly: true,
	}

	assert.Equal(t, "nfs.example.com", nfs.Server)
	assert.Equal(t, "/exports/data", nfs.Path)
	assert.True(t, nfs.ReadOnly)
}
