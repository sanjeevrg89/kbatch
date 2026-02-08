package controllers

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	ctrl "sigs.k8s.io/controller-runtime"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"

	"github.com/lifeiscrazy/quantumhpc/pkg/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockStorageGateway implements storage.StorageGateway for testing
type mockStorageGateway struct {
	cloudURIs   map[string]string
	primaryURIs map[string]string
	existsMap   map[string]bool
	syncJobs    map[string]*storage.SyncJobStatus
}

func newMockStorageGateway() *mockStorageGateway {
	return &mockStorageGateway{
		cloudURIs:   make(map[string]string),
		primaryURIs: make(map[string]string),
		existsMap:   make(map[string]bool),
		syncJobs:    make(map[string]*storage.SyncJobStatus),
	}
}

func (m *mockStorageGateway) GetCloudURI(quantumURI string, cloud storage.CloudProvider) (string, error) {
	key := string(cloud) + ":" + quantumURI
	if uri, ok := m.cloudURIs[key]; ok {
		return uri, nil
	}
	return "s3://bucket/" + quantumURI, nil
}

func (m *mockStorageGateway) GetPrimaryURI(quantumURI string) (string, error) {
	if uri, ok := m.primaryURIs[quantumURI]; ok {
		return uri, nil
	}
	return "s3://primary-bucket/" + quantumURI, nil
}

func (m *mockStorageGateway) Exists(ctx context.Context, quantumURI string) (bool, error) {
	if exists, ok := m.existsMap[quantumURI]; ok {
		return exists, nil
	}
	return false, nil
}

func (m *mockStorageGateway) ExistsInCloud(ctx context.Context, quantumURI string, cloud storage.CloudProvider) (bool, error) {
	key := string(cloud) + ":" + quantumURI
	if exists, ok := m.existsMap[key]; ok {
		return exists, nil
	}
	return false, nil
}

func (m *mockStorageGateway) SyncData(ctx context.Context, primaryURI, cloudURI string) (*storage.SyncJob, error) {
	jobID := "sync-job-" + primaryURI
	return &storage.SyncJob{
		JobID: jobID,
		EstimatedDuration: "5m",
	}, nil
}

func (m *mockStorageGateway) GetSyncStatus(ctx context.Context, jobID string) (*storage.SyncJobStatus, error) {
	if status, ok := m.syncJobs[jobID]; ok {
		return status, nil
	}
	return &storage.SyncJobStatus{
		State:           "completed",
		PercentComplete: 100.0,
		Duration:        "5m",
		BytesTransferred: 1024000,
	}, nil
}

func TestStorageProvisionerController_detectTargetCloud(t *testing.T) {
	controller := &StorageProvisionerController{}

	tests := []struct {
		name          string
		annotations   map[string]string
		queueName     string
		expectedCloud storage.CloudProvider
	}{
		{
			name: "AWS from MultiKueue target",
			annotations: map[string]string{
				"kueue.x-k8s.io/multikueue-target": "aws-worker-1",
			},
			expectedCloud: storage.ProviderAWS,
		},
		{
			name: "GCP from MultiKueue target",
			annotations: map[string]string{
				"kueue.x-k8s.io/multikueue-target": "gcp-worker-1",
			},
			expectedCloud: storage.ProviderGCP,
		},
		{
			name: "Azure from MultiKueue target",
			annotations: map[string]string{
				"kueue.x-k8s.io/multikueue-target": "azure-worker-1",
			},
			expectedCloud: storage.ProviderAzure,
		},
		{
			name: "AWS from target-cloud annotation",
			annotations: map[string]string{
				"quantum.io/target-cloud": "aws",
			},
			expectedCloud: storage.ProviderAWS,
		},
		{
			name: "GCP from target-cloud annotation",
			annotations: map[string]string{
				"quantum.io/target-cloud": "gcp",
			},
			expectedCloud: storage.ProviderGCP,
		},
		{
			name: "Azure from target-cloud annotation",
			annotations: map[string]string{
				"quantum.io/target-cloud": "azure",
			},
			expectedCloud: storage.ProviderAzure,
		},
		{
			name: "AWS from queue name",
			queueName:     "aws-queue",
			expectedCloud: storage.ProviderAWS,
		},
		{
			name: "GCP from queue name",
			queueName:     "gcp-queue",
			expectedCloud: storage.ProviderGCP,
		},
		{
			name:          "default to AWS",
			expectedCloud: storage.ProviderAWS,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workload := &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: tt.annotations,
				},
				Spec: kueuev1beta1.WorkloadSpec{
					QueueName: kueuev1beta1.LocalQueueName(tt.queueName),
				},
			}

			cloud, err := controller.detectTargetCloud(workload)
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedCloud, cloud)
		})
	}
}

func TestStorageProvisionerController_extractQuantumURIs(t *testing.T) {
	controller := &StorageProvisionerController{}

	tests := []struct {
		name           string
		annotations    map[string]string
		envVars        []corev1.EnvVar
		args           []string
		command        []string
		expectedURIs   []string
	}{
		{
			name: "URIs from annotations",
			annotations: map[string]string{
				"quantum.io/data-path": "quantum://datasets/mnist",
				"config":              "quantum://config/model.yaml",
			},
			expectedURIs: []string{
				"quantum://datasets/mnist",
				"quantum://config/model.yaml",
			},
		},
		{
			name: "URIs from environment variables",
			envVars: []corev1.EnvVar{
				{
					Name:  "DATA_PATH",
					Value: "quantum://datasets/cifar10",
				},
				{
					Name:  "MODEL_PATH",
					Value: "quantum://models/resnet50",
				},
			},
			expectedURIs: []string{
				"quantum://datasets/cifar10",
				"quantum://models/resnet50",
			},
		},
		{
			name: "URIs from args",
			args: []string{
				"--data",
				"quantum://datasets/imagenet",
				"--model",
				"quantum://models/bert",
			},
			expectedURIs: []string{
				"quantum://datasets/imagenet",
				"quantum://models/bert",
			},
		},
		{
			name: "URIs from command",
			command: []string{
				"python",
				"train.py",
				"--data=quantum://datasets/mnist",
			},
			expectedURIs: []string{
				"quantum://datasets/mnist",
			},
		},
		{
			name:         "no URIs",
			expectedURIs: []string{},
		},
		{
			name: "deduplicate URIs",
			envVars: []corev1.EnvVar{
				{
					Name:  "DATA_PATH",
					Value: "quantum://datasets/mnist",
				},
			},
			args: []string{
				"--data",
				"quantum://datasets/mnist",
			},
			expectedURIs: []string{
				"quantum://datasets/mnist",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workload := &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: tt.annotations,
				},
				Spec: kueuev1beta1.WorkloadSpec{
					PodSets: []kueuev1beta1.PodSet{
						{
							Name: "main",
							Template: corev1.PodTemplateSpec{
								Spec: corev1.PodSpec{
									Containers: []corev1.Container{
										{
											Name:    "worker",
											Env:     tt.envVars,
											Args:    tt.args,
											Command: tt.command,
										},
									},
								},
							},
						},
					},
				},
			}

			uris := controller.extractQuantumURIs(workload)

			// Convert to sets for comparison
			uriMap := make(map[string]bool)
			for _, uri := range uris {
				uriMap[uri] = true
			}

			for _, expectedURI := range tt.expectedURIs {
				assert.True(t, uriMap[expectedURI], "Expected URI %s not found", expectedURI)
			}

			assert.Equal(t, len(tt.expectedURIs), len(uris))
		})
	}
}

func TestStorageProvisionerController_Reconcile_SkipAdmitted(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workload",
			Namespace: "default",
		},
		Status: kueuev1beta1.WorkloadStatus{
			Admission: &kueuev1beta1.Admission{
				ClusterQueue: "cluster-queue-1",
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()
	controller := &StorageProvisionerController{
		Client:         fakeClient,
		Scheme:         scheme,
		StorageGateway: newMockStorageGateway(),
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-workload",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)
	assert.Equal(t, ctrl.Result{}, result)
}

func TestStorageProvisionerController_Reconcile_AlreadyProvisioned(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workload",
			Namespace: "default",
			Annotations: map[string]string{
				"quantum.io/storage-provisioned": "true",
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()
	controller := &StorageProvisionerController{
		Client:         fakeClient,
		Scheme:         scheme,
		StorageGateway: newMockStorageGateway(),
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-workload",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)
	assert.Equal(t, ctrl.Result{}, result)
}

func TestStorageProvisionerController_Reconcile_NoQuantumURIs(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workload",
			Namespace: "default",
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
								},
							},
						},
					},
				},
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()
	controller := &StorageProvisionerController{
		Client:         fakeClient,
		Scheme:         scheme,
		StorageGateway: newMockStorageGateway(),
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-workload",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)

	// Verify marked as provisioned
	updatedWorkload := &kueuev1beta1.Workload{}
	err = fakeClient.Get(ctx, req.NamespacedName, updatedWorkload)
	assert.NoError(t, err)
	assert.Equal(t, "true", updatedWorkload.Annotations["quantum.io/storage-provisioned"])
}

func TestStorageProvisionerController_Reconcile_WorkloadNotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	controller := &StorageProvisionerController{
		Client:         fakeClient,
		Scheme:         scheme,
		StorageGateway: newMockStorageGateway(),
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "non-existent-workload",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.Equal(t, ctrl.Result{}, result)
}

func TestStorageProvisionerController_extractURIsFromPVC(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-pvc",
			Namespace: "default",
			Annotations: map[string]string{
				"quantum.io/data-source": "quantum://datasets/mnist",
			},
			Labels: map[string]string{
				"quantum.io/model-source": "quantum://models/resnet50",
			},
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			DataSource: &corev1.TypedLocalObjectReference{
				Name: "quantum://checkpoint",
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pvc).Build()
	controller := &StorageProvisionerController{
		Client: fakeClient,
	}

	// Create a simple regex pattern for testing
	pattern := regexp.MustCompile(`quantum://[a-zA-Z0-9/_-]+`)

	uris := controller.extractURIsFromPVC("default", "test-pvc", pattern)

	// Check that we got the expected URIs
	uriMap := make(map[string]bool)
	for _, uri := range uris {
		uriMap[uri] = true
	}

	assert.True(t, uriMap["quantum://datasets/mnist"])
	assert.True(t, uriMap["quantum://models/resnet50"])
	assert.True(t, uriMap["quantum://checkpoint"])
}

func TestStorageProvisionerController_markProvisioned(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workload",
			Namespace: "default",
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()
	controller := &StorageProvisionerController{
		Client: fakeClient,
	}

	ctx := context.Background()

	result, err := controller.markProvisioned(ctx, workload)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)

	// Verify annotations were set
	updatedWorkload := &kueuev1beta1.Workload{}
	err = fakeClient.Get(ctx, types.NamespacedName{
		Name:      "test-workload",
		Namespace: "default",
	}, updatedWorkload)

	assert.NoError(t, err)
	assert.Equal(t, "true", updatedWorkload.Annotations["quantum.io/storage-provisioned"])
	assert.NotEmpty(t, updatedWorkload.Annotations["quantum.io/storage-provisioned-at"])
}

func TestStorageProvisionerController_updateWorkloadWithCloudPaths(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workload",
			Namespace: "default",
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
									Env: []corev1.EnvVar{
										{
											Name:  "DATA_PATH",
											Value: "quantum://datasets/mnist",
										},
									},
									Args: []string{
										"--model",
										"quantum://models/resnet50",
									},
									Command: []string{
										"python",
										"train.py",
									},
								},
							},
						},
					},
				},
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()

	gateway := newMockStorageGateway()
	controller := &StorageProvisionerController{
		Client:         fakeClient,
		StorageGateway: gateway,
	}

	ctx := context.Background()

	quantumURIs := []string{
		"quantum://datasets/mnist",
		"quantum://models/resnet50",
	}

	err := controller.updateWorkloadWithCloudPaths(ctx, workload, quantumURIs, storage.ProviderAWS)

	assert.NoError(t, err)

	// Verify that quantum URIs were replaced with cloud URIs
	updatedWorkload := &kueuev1beta1.Workload{}
	err = fakeClient.Get(ctx, types.NamespacedName{
		Name:      "test-workload",
		Namespace: "default",
	}, updatedWorkload)

	assert.NoError(t, err)

	container := updatedWorkload.Spec.PodSets[0].Template.Spec.Containers[0]

	// Check that environment variables and args were updated
	for _, env := range container.Env {
		if env.Name == "DATA_PATH" {
			assert.NotContains(t, env.Value, "quantum://")
			assert.Contains(t, env.Value, "s3://")
		}
	}

	for i, arg := range container.Args {
		if arg == "--model" && i+1 < len(container.Args) {
			assert.NotContains(t, container.Args[i+1], "quantum://")
			assert.Contains(t, container.Args[i+1], "s3://")
		}
	}
}

func TestStorageProvisionerController_ProvisionDataset_DataAlreadyExists(t *testing.T) {
	gateway := newMockStorageGateway()
	gateway.existsMap["aws:quantum://datasets/mnist"] = true

	controller := &StorageProvisionerController{
		StorageGateway: gateway,
	}

	ctx := context.Background()

	err := controller.ProvisionDataset(ctx, "quantum://datasets/mnist", storage.ProviderAWS)

	assert.NoError(t, err)
}

func TestStorageProvisionerController_ProvisionDataset_PrimaryNotExists(t *testing.T) {
	gateway := newMockStorageGateway()
	// Data doesn't exist in cloud
	gateway.existsMap["aws:quantum://datasets/mnist"] = false
	// Primary also doesn't exist
	gateway.existsMap["quantum://datasets/mnist"] = false

	controller := &StorageProvisionerController{
		StorageGateway: gateway,
	}

	ctx := context.Background()

	err := controller.ProvisionDataset(ctx, "quantum://datasets/mnist", storage.ProviderAWS)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "primary data source does not exist")
}

func TestStorageProvisionerController_Reconcile_CompleteProvisioning(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workload",
			Namespace: "default",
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
									Env: []corev1.EnvVar{
										{
											Name:  "DATA_PATH",
											Value: "quantum://datasets/mnist",
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()

	gateway := newMockStorageGateway()
	gateway.existsMap["aws:quantum://datasets/mnist"] = true // Data already exists

	controller := &StorageProvisionerController{
		Client:         fakeClient,
		Scheme:         scheme,
		StorageGateway: gateway,
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-workload",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)

	// Verify marked as provisioned
	updatedWorkload := &kueuev1beta1.Workload{}
	err = fakeClient.Get(ctx, req.NamespacedName, updatedWorkload)
	assert.NoError(t, err)
	assert.Equal(t, "true", updatedWorkload.Annotations["quantum.io/storage-provisioned"])
}

func TestStorageProvisionerController_Reconcile_MultipleURIs(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workload",
			Namespace: "default",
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
									Env: []corev1.EnvVar{
										{
											Name:  "DATA_PATH",
											Value: "quantum://datasets/mnist",
										},
										{
											Name:  "MODEL_PATH",
											Value: "quantum://models/resnet50",
										},
										{
											Name:  "CHECKPOINT_PATH",
											Value: "quantum://checkpoints/latest",
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()

	gateway := newMockStorageGateway()
	// All data exists
	gateway.existsMap["aws:quantum://datasets/mnist"] = true
	gateway.existsMap["aws:quantum://models/resnet50"] = true
	gateway.existsMap["aws:quantum://checkpoints/latest"] = true

	controller := &StorageProvisionerController{
		Client:         fakeClient,
		Scheme:         scheme,
		StorageGateway: gateway,
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-workload",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)

	// Verify all URIs were processed and workload marked as provisioned
	updatedWorkload := &kueuev1beta1.Workload{}
	err = fakeClient.Get(ctx, req.NamespacedName, updatedWorkload)
	assert.NoError(t, err)
	assert.Equal(t, "true", updatedWorkload.Annotations["quantum.io/storage-provisioned"])
}

func TestStorageProvisionerController_Reconcile_DifferentClouds(t *testing.T) {
	tests := []struct {
		name               string
		targetCloud        string
		annotation         string
		expectedProvider   storage.CloudProvider
	}{
		{
			name:             "provision for AWS",
			targetCloud:      "aws",
			annotation:       "quantum.io/target-cloud",
			expectedProvider: storage.ProviderAWS,
		},
		{
			name:             "provision for GCP",
			targetCloud:      "gcp",
			annotation:       "quantum.io/target-cloud",
			expectedProvider: storage.ProviderGCP,
		},
		{
			name:             "provision for Azure",
			targetCloud:      "azure",
			annotation:       "quantum.io/target-cloud",
			expectedProvider: storage.ProviderAzure,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			kueuev1beta1.AddToScheme(scheme)

			workload := &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-workload",
					Namespace: "default",
					Annotations: map[string]string{
						tt.annotation: tt.targetCloud,
					},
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
										},
									},
								},
							},
						},
					},
				},
			}

			fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()

			gateway := newMockStorageGateway()
			controller := &StorageProvisionerController{
				Client:         fakeClient,
				Scheme:         scheme,
				StorageGateway: gateway,
			}

			ctx := context.Background()

			cloud, err := controller.detectTargetCloud(workload)
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedProvider, cloud)
		})
	}
}

func TestStorageProvisionerController_SetupWithManager(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	controller := &StorageProvisionerController{
		Scheme:         scheme,
		StorageGateway: newMockStorageGateway(),
	}

	err := controller.SetupWithManager(nil)
	assert.NoError(t, err)
}
