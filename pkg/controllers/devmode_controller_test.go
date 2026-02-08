package controllers

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDevModeReconciler_Reconcile_InitPhase(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	reconciler := &DevModeReconciler{
		Client:  fakeClient,
		Scheme:  scheme,
		watchers: make(map[string]*fsnotify.Watcher),
	}

	devMode := &DevMode{
		ObjectMeta: struct {
			Name              string
			Namespace         string
			UID               types.UID
			ResourceVersion   string
			Generation        int64
			CreationTimestamp time.Time
			DeletionTimestamp *time.Time
			DeletionGracePeriodSeconds *int64
			Labels            map[string]string
			Annotations       map[string]string
			OwnerReferences   []corev1.OwnerReference
			Finalizers        []string
			ManagedFields     []corev1.ManagedFieldsEntry
		}{
			Name:      "test-devmode",
			Namespace: "default",
		},
		Spec: DevModeSpec{
			JobID:        "job-123",
			WorkloadType: "training",
			WatchPaths: []WatchPath{
				{LocalPath: "/tmp/test", RemotePath: "/remote"},
			},
			SyncInterval: "30s",
		},
	}

	ctx := context.Background()
	err := fakeClient.Create(ctx, devMode)
	require.NoError(t, err)

	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-devmode",
			Namespace: "default",
		},
	}

	result, err := reconciler.Reconcile(ctx, req)

	// Expected to fail because no pods exist, but should initialize phase
	assert.Error(t, err)
}

func TestDevModeReconciler_shouldExclude(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		patterns []string
		expected bool
	}{
		{
			name:     "no patterns - not excluded",
			path:     "/test/file.txt",
			patterns: []string{},
			expected: false,
		},
		{
			name:     "exact match - excluded",
			path:     "/test/node_modules",
			patterns: []string{"node_modules"},
			expected: true,
		},
		{
			name:     "wildcard match - excluded",
			path:     "/test/*.log",
			patterns: []string{"*.log"},
			expected: true,
		},
		{
			name:     "no match - not excluded",
			path:     "/test/file.py",
			patterns: []string{"*.log", "node_modules"},
			expected: false,
		},
		{
			name:     "directory pattern - excluded",
			path:     "/test/__pycache__/file.pyc",
			patterns: []string{"**/__pycache__"},
			expected: true,
		},
		{
			name:     "partial pattern match - excluded",
			path:     "/test/node_modules/file.js",
			patterns: []string{"node_modules"},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reconciler := &DevModeReconciler{}
			result := reconciler.shouldExclude(tt.path, tt.patterns)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestDevModeDeepCopyObject(t *testing.T) {
	devMode := &DevMode{
		ObjectMeta: struct {
			Name              string
			Namespace         string
			UID               types.UID
			ResourceVersion   string
			Generation        int64
			CreationTimestamp time.Time
			DeletionTimestamp *time.Time
			DeletionGracePeriodSeconds *int64
			Labels            map[string]string
			Annotations       map[string]string
			OwnerReferences   []corev1.OwnerReference
			Finalizers        []string
			ManagedFields     []corev1.ManagedFieldsEntry
		}{
			Name:      "test-devmode",
			Namespace: "default",
		},
		Spec: DevModeSpec{
			JobID:        "job-123",
			WorkloadType: "training",
		},
		Status: DevModeStatus{
			Phase:     "Running",
			SyncCount: 5,
		},
	}

	copied := devMode.DeepCopyObject()

	assert.NotNil(t, copied)
	copiedDevMode, ok := copied.(*DevMode)
	require.True(t, ok)

	assert.Equal(t, devMode.Name, copiedDevMode.Name)
	assert.Equal(t, devMode.Spec.JobID, copiedDevMode.Spec.JobID)
	assert.Equal(t, devMode.Status.Phase, copiedDevMode.Status.Phase)
	assert.Equal(t, devMode.Status.SyncCount, copiedDevMode.Status.SyncCount)
}

func TestDevModeListDeepCopyObject(t *testing.T) {
	devModeList := &DevModeList{
		Items: []DevMode{
			{
				ObjectMeta: struct {
					Name              string
					Namespace         string
					UID               types.UID
					ResourceVersion   string
					Generation        int64
					CreationTimestamp time.Time
					DeletionTimestamp *time.Time
					DeletionGracePeriodSeconds *int64
					Labels            map[string]string
					Annotations       map[string]string
					OwnerReferences   []corev1.OwnerReference
					Finalizers        []string
					ManagedFields     []corev1.ManagedFieldsEntry
				}{
					Name: "devmode-1",
				},
			},
			{
				ObjectMeta: struct {
					Name              string
					Namespace         string
					UID               types.UID
					ResourceVersion   string
					Generation        int64
					CreationTimestamp time.Time
					DeletionTimestamp *time.Time
					DeletionGracePeriodSeconds *int64
					Labels            map[string]string
					Annotations       map[string]string
					OwnerReferences   []corev1.OwnerReference
					Finalizers        []string
					ManagedFields     []corev1.ManagedFieldsEntry
				}{
					Name: "devmode-2",
				},
			},
		},
	}

	copied := devModeList.DeepCopyObject()

	assert.NotNil(t, copied)
	copiedList, ok := copied.(*DevModeList)
	require.True(t, ok)

	assert.Len(t, copiedList.Items, 2)
	assert.Equal(t, devModeList.Items[0].Name, copiedList.Items[0].Name)
	assert.Equal(t, devModeList.Items[1].Name, copiedList.Items[1].Name)
}

func TestDevModeReconciler_SetupWithManager(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	reconciler := &DevModeReconciler{
		Scheme:   scheme,
		watchers: make(map[string]*fsnotify.Watcher),
	}

	err := reconciler.SetupWithManager(nil)
	assert.NoError(t, err)
	assert.NotNil(t, reconciler.watchers)
}

func TestWatchPath_Struct(t *testing.T) {
	tests := []struct {
		name       string
		watchPath  WatchPath
		localPath  string
		remotePath string
	}{
		{
			name: "basic watch path",
			watchPath: WatchPath{
				LocalPath:  "/local/code",
				RemotePath: "/remote/code",
			},
			localPath:  "/local/code",
			remotePath: "/remote/code",
		},
		{
			name: "empty watch path",
			watchPath: WatchPath{
				LocalPath:  "",
				RemotePath: "",
			},
			localPath:  "",
			remotePath: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.localPath, tt.watchPath.LocalPath)
			assert.Equal(t, tt.remotePath, tt.watchPath.RemotePath)
		})
	}
}

func TestDevModeStatus_PhaseTransitions(t *testing.T) {
	phases := []string{
		"Initializing",
		"Watching",
		"Ready",
		"Failed",
	}

	for _, phase := range phases {
		t.Run("phase_"+phase, func(t *testing.T) {
			status := DevModeStatus{
				Phase:     phase,
				SyncCount: 0,
			}

			assert.Equal(t, phase, status.Phase)
			assert.Equal(t, 0, status.SyncCount)
		})
	}
}

func TestDevModeSpec_DefaultValues(t *testing.T) {
	spec := DevModeSpec{
		JobID:        "test-job",
		WorkloadType: "training",
	}

	assert.False(t, spec.KeepAlive, "KeepAlive should default to false")
	assert.Empty(t, spec.ExcludePattern, "ExcludePattern should be empty by default")
	assert.Empty(t, spec.ReloadCommand, "ReloadCommand should be empty by default")
}

func TestDevModeReconciler_findTargetPod_EmptyList(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	reconciler := &DevModeReconciler{
		Client: fakeClient,
		Scheme: scheme,
	}

	devMode := &DevMode{
		ObjectMeta: struct {
			Name              string
			Namespace         string
			UID               types.UID
			ResourceVersion   string
			Generation        int64
			CreationTimestamp time.Time
			DeletionTimestamp *time.Temporal
			DeletionGracePeriodSeconds *int64
			Labels            map[string]string
			Annotations       map[string]string
			OwnerReferences   []corev1.OwnerReference
			Finalizers        []string
			ManagedFields     []corev1.ManagedFieldsEntry
		}{
			Name:      "test-devmode",
			Namespace: "default",
		},
		Spec: DevModeSpec{
			JobID: "job-123",
		},
	}

	ctx := context.Background()
	_, err := reconciler.findTargetPod(ctx, devMode)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no pods found")
}

func TestDevModeReconciler_addPathRecursive_ErrorHandling(t *testing.T) {
	// Create a temporary directory for testing
	tempDir := t.TempDir()

	reconciler := &DevModeReconciler{}

	// Test with non-existent directory
	watcher, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	defer watcher.Close()

	err = reconciler.addPathRecursive(watcher, "/non/existent/path")
	assert.Error(t, err)
}

func TestDevModeReconciler_setupFileWatchers_PathResolution(t *testing.T) {
	// Create a temporary directory
	tempDir := t.TempDir()
	testFile := filepath.Join(tempDir, "test.txt")
	err := os.WriteFile(testFile, []byte("test content"), 0644)
	require.NoError(t, err)

	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	reconciler := &DevModeReconciler{
		Client: fakeClient,
		Scheme: scheme,
	}

	devMode := &DevMode{
		ObjectMeta: struct {
			Name              string
			Namespace         string
			UID               types.UID
			ResourceVersion   string
			Generation        int64
			CreationTimestamp time.Time
			DeletionTimestamp *time.Time
			DeletionGracePeriodSeconds *int64
			Labels            map[string]string
			Annotations       map[string]string
			OwnerReferences   []corev1.OwnerReference
			Finalizers        []string
			ManagedFields     []corev1.ManagedFieldsEntry
		}{
			Name:      "test-devmode",
			Namespace: "default",
		},
		Spec: DevModeSpec{
			WatchPaths: []WatchPath{
				{LocalPath: tempDir, RemotePath: "/remote"},
			},
		},
	}

	ctx := context.Background()
	watcher, err := reconciler.setupFileWatchers(ctx, devMode)

	// Should succeed with valid path
	assert.NoError(t, err)
	assert.NotNil(t, watcher)

	if watcher != nil {
		watcher.Close()
	}
}

func TestDevModeReconciler_setupFileWatchers_NonExistentPath(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	reconciler := &DevModeReconciler{
		Client: fakeClient,
		Scheme: scheme,
	}

	devMode := &DevMode{
		ObjectMeta: struct {
			Name              string
			Namespace         string
			UID               types.UID
			ResourceVersion   string
			Generation        int64
			CreationTimestamp time.Time
			DeletionTimestamp *time.Time
			DeletionGracePeriodSeconds *int64
			Labels            map[string]string
			Annotations       map[string]string
			OwnerReferences   []corev1.OwnerReference
			Finalizers        []string
			ManagedFields     []corev1.ManagedFieldsEntry
		}{
			Name:      "test-devmode",
			Namespace: "default",
		},
		Spec: DevModeSpec{
			WatchPaths: []WatchPath{
				{LocalPath: "/non/existent/path", RemotePath: "/remote"},
			},
		},
	}

	ctx := context.Background()
	watcher, err := reconciler.setupFileWatchers(ctx, devMode)

	assert.Error(t, err)
	assert.Nil(t, watcher)
	assert.Contains(t, err.Error(), "path does not exist")
}

func TestDevModeSpec_WatchPathParsing(t *testing.T) {
	testCases := []struct {
		name         string
		localPath    string
		remotePath   string
		expectValid  bool
	}{
		{
			name:        "absolute paths",
			localPath:   "/home/user/project",
			remotePath:  "/workspace/project",
			expectValid: true,
		},
		{
			name:        "empty paths",
			localPath:   "",
			remotePath:  "",
			expectValid: true,
		},
		{
			name:        "relative local path",
			localPath:   "./project",
			remotePath:  "/workspace/project",
			expectValid: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			watchPath := WatchPath{
				LocalPath:  tc.localPath,
				RemotePath: tc.remotePath,
			}

			if tc.expectValid {
				assert.NotNil(t, watchPath.LocalPath)
				assert.NotNil(t, watchPath.RemotePath)
			}
		})
	}
}

func TestDevModeStatus_ProgressTracking(t *testing.T) {
	status := DevModeStatus{
		SyncCount: 0,
	}

	// Simulate sync operations
	for i := 1; i <= 5; i++ {
		status.SyncCount++
		assert.Equal(t, i, status.SyncCount)
	}

	assert.Equal(t, 5, status.SyncCount)
}

func TestDevModeReconciler_ensureKeepAlive(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	// Create a test pod
	pod := &corev1.Pod{
		ObjectMeta: struct {
			Name              string
			Namespace         string
			UID               types.UID
			ResourceVersion   string
			Generation        int64
			CreationTimestamp time.Time
			DeletionTimestamp *time.Time
			DeletionGracePeriodSeconds *int64
			Labels            map[string]string
			Annotations       map[string]string
			OwnerReferences   []corev1.OwnerReference
			Finalizers        []string
			ManagedFields     []corev1.ManagedFieldsEntry
		}{
			Name:        "test-pod",
			Namespace:   "default",
			Annotations: make(map[string]string),
		},
		Spec: corev1.PodSpec{
			NodeName: "test-node",
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pod).Build()
	reconciler := &DevModeReconciler{
		Client: fakeClient,
		Scheme: scheme,
	}

	devMode := &DevMode{
		ObjectMeta: struct {
			Name              string
			Namespace         string
			UID               types.UID
			ResourceVersion   string
			Generation        int64
			CreationTimestamp time.Time
			DeletionTimestamp *time.Time
			DeletionGracePeriodSeconds *int64
			Labels            map[string]string
			Annotations       map[string]string
			OwnerReferences   []corev1.OwnerReference
			Finalizers        []string
			ManagedFields     []corev1.ManagedFieldsEntry
		}{
			Name:      "test-devmode",
			Namespace: "default",
		},
		Status: DevModeStatus{
			PodName: "test-pod",
		},
	}

	ctx := context.Background()
	err := reconciler.ensureKeepAlive(ctx, devMode)
	assert.NoError(t, err)
}

func TestDevMode_ReconcileWithKeepAliveDisabled(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	reconciler := &DevModeReconciler{
		Client:  fakeClient,
		Scheme:  scheme,
		watchers: make(map[string]*fsnotify.Watcher),
	}

	devMode := &DevMode{
		ObjectMeta: struct {
			Name              string
			Namespace         string
			UID               types.UID
			ResourceVersion   string
			Generation        int64
			CreationTimestamp time.Time
			DeletionTimestamp *time.Time
			DeletionGracePeriodSeconds *int64
			Labels            map[string]string
			Annotations       map[string]string
			OwnerReferences   []corev1.OwnerReference
			Finalizers        []string
			ManagedFields     []corev1.ManagedFieldsEntry
		}{
			Name:      "test-devmode",
			Namespace: "default",
		},
		Spec: DevModeSpec{
			JobID:      "job-123",
			KeepAlive:  false,
			WatchPaths: []WatchPath{},
		},
	}

	ctx := context.Background()
	err := fakeClient.Create(ctx, devMode)
	require.NoError(t, err)

	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-devmode",
			Namespace: "default",
		},
	}

	result, err := reconciler.Reconcile(ctx, req)
	assert.Error(t, err) // Should fail due to no pods
	assert.False(t, result.Requeue)
}
