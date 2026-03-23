//go:build ignore

package controllers

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// DevMode represents the DevMode CRD
type DevMode struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   DevModeSpec   `json:"spec,omitempty"`
	Status DevModeStatus `json:"status,omitempty"`
}

// DevModeSpec defines the desired state of DevMode
type DevModeSpec struct {
	JobID          string         `json:"jobID"`
	WorkloadType   string         `json:"workloadType"`
	WatchPaths     []WatchPath    `json:"watchPaths"`
	ExcludePattern []string       `json:"excludePatterns,omitempty"`
	ReloadCommand  string         `json:"reloadCommand,omitempty"`
	KeepAlive      bool           `json:"keepAlive"`
	SyncInterval   string         `json:"syncInterval"`
}

// WatchPath defines a local-to-remote path mapping
type WatchPath struct {
	LocalPath  string `json:"localPath"`
	RemotePath string `json:"remotePath"`
}

// DevModeStatus defines the observed state of DevMode
type DevModeStatus struct {
	Phase        string      `json:"phase,omitempty"`
	LastSyncTime metav1.Time `json:"lastSyncTime,omitempty"`
	SyncCount    int         `json:"syncCount"`
	Message      string      `json:"message,omitempty"`
	PodName      string      `json:"podName,omitempty"`
	PodPhase     string      `json:"podPhase,omitempty"`
}

// DevModeList contains a list of DevMode
type DevModeList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DevMode `json:"items"`
}

// DeepCopyObject implements runtime.Object
func (d *DevMode) DeepCopyObject() runtime.Object {
	if d == nil {
		return nil
	}
	out := new(DevMode)
	*out = *d
	return out
}

// DeepCopyObject implements runtime.Object for list
func (d *DevModeList) DeepCopyObject() runtime.Object {
	if d == nil {
		return nil
	}
	out := new(DevModeList)
	*out = *d
	return out
}

// DevModeReconciler reconciles DevMode objects
type DevModeReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	watchers map[string]*fsnotify.Watcher
}


// +kubebuilder:rbac:groups=quantum.io,resources=devmodes,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=quantum.io,resources=devmodes/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=quantum.io,resources=devmodes/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=pods/exec,verbs=create

// Reconcile handles DevMode reconciliation
func (r *DevModeReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Fetch the DevMode instance
	devMode := &DevMode{}
	if err := r.Get(ctx, req.NamespacedName, devMode); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	logger.Info("Reconciling DevMode", "jobID", devMode.Spec.JobID, "phase", devMode.Status.Phase)

	// Initialize status if empty
	if devMode.Status.Phase == "" {
		devMode.Status.Phase = "Initializing"
		devMode.Status.Message = "Starting dev mode initialization"
		if err := r.Status().Update(ctx, devMode); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Find the target pod
	podName, err := r.findTargetPod(ctx, devMode)
	if err != nil {
		logger.Error(err, "Failed to find target pod")
		devMode.Status.Phase = "Failed"
		devMode.Status.Message = fmt.Sprintf("Failed to find target pod: %v", err)
		r.Status().Update(ctx, devMode)
		return ctrl.Result{RequeueAfter: 10 * time.Second}, err
	}

	devMode.Status.PodName = podName
	devMode.Status.Phase = "Watching"
	devMode.Status.Message = fmt.Sprintf("Watching pod: %s", podName)
	if err := r.Status().Update(ctx, devMode); err != nil {
		return ctrl.Result{}, err
	}

	// Set up file watchers if not already set up
	watcherKey := req.NamespacedName.String()
	if _, exists := r.watchers[watcherKey]; !exists {
		watcher, err := r.setupFileWatchers(ctx, devMode)
		if err != nil {
			logger.Error(err, "Failed to setup file watchers")
			return ctrl.Result{RequeueAfter: 10 * time.Second}, err
		}
		r.watchers[watcherKey] = watcher

		// Start watching in background
		go r.watchFiles(ctx, devMode, watcher)
	}

	// Keep alive: Ensure pod doesn't get scaled down
	if devMode.Spec.KeepAlive {
		if err := r.ensureKeepAlive(ctx, devMode); err != nil {
			logger.Error(err, "Failed to ensure keep-alive")
		}
	}

	devMode.Status.Phase = "Ready"
	devMode.Status.Message = "Dev mode active, watching for changes"
	if err := r.Status().Update(ctx, devMode); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
}

// findTargetPod finds the pod associated with the job
func (r *DevModeReconciler) findTargetPod(ctx context.Context, devMode *DevMode) (string, error) {
	// List pods with job label
	podList := &corev1.PodList{}
	listOpts := []client.ListOption{
		client.InNamespace(devMode.Namespace),
		client.MatchingLabels{
			"quantum.io/job-id": devMode.Spec.JobID,
		},
	}

	if err := r.List(ctx, podList, listOpts...); err != nil {
		return "", err
	}

	if len(podList.Items) == 0 {
		return "", fmt.Errorf("no pods found for job %s", devMode.Spec.JobID)
	}

	// Return first running pod
	for _, pod := range podList.Items {
		if pod.Status.Phase == corev1.PodRunning {
			return pod.Name, nil
		}
	}

	// If no running pods, return first pod
	return podList.Items[0].Name, nil
}

// setupFileWatchers creates file system watchers for local paths
func (r *DevModeReconciler) setupFileWatchers(ctx context.Context, devMode *DevMode) (*fsnotify.Watcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	// Add each watch path
	for _, watchPath := range devMode.Spec.WatchPaths {
		// Resolve absolute path
		absPath, err := filepath.Abs(watchPath.LocalPath)
		if err != nil {
			watcher.Close()
			return nil, fmt.Errorf("failed to resolve path %s: %w", watchPath.LocalPath, err)
		}

		// Check if path exists
		if _, err := os.Stat(absPath); os.IsNotExist(err) {
			watcher.Close()
			return nil, fmt.Errorf("path does not exist: %s", absPath)
		}

		// Add path to watcher (recursively for directories)
		if err := r.addPathRecursive(watcher, absPath); err != nil {
			watcher.Close()
			return nil, err
		}
	}

	return watcher, nil
}

// addPathRecursive adds a path and all subdirectories to the watcher
func (r *DevModeReconciler) addPathRecursive(watcher *fsnotify.Watcher, path string) error {
	if err := watcher.Add(path); err != nil {
		return err
	}

	// Walk subdirectories
	return filepath.Walk(path, func(walkPath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && walkPath != path {
			if err := watcher.Add(walkPath); err != nil {
				return err
			}
		}
		return nil
	})
}

// watchFiles watches for file changes and syncs to pod
func (r *DevModeReconciler) watchFiles(ctx context.Context, devMode *DevMode, watcher *fsnotify.Watcher) {
	logger := log.FromContext(ctx)

	debounce := time.NewTimer(500 * time.Millisecond)
	debounce.Stop()
	needsSync := false

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}

			// Ignore if excluded
			if r.shouldExclude(event.Name, devMode.Spec.ExcludePattern) {
				continue
			}

			logger.Info("File change detected", "file", event.Name, "op", event.Op)

			// Set flag and reset debounce timer
			needsSync = true
			debounce.Reset(500 * time.Millisecond)

		case <-debounce.C:
			if needsSync {
				// Perform sync
				logger.Info("Syncing changes to pod", "pod", devMode.Status.PodName)
				if err := r.syncToPod(ctx, devMode); err != nil {
					logger.Error(err, "Failed to sync to pod")
				} else {
					// Update status
					devMode.Status.SyncCount++
					devMode.Status.LastSyncTime = metav1.Now()
					devMode.Status.Message = fmt.Sprintf("Synced successfully (%d syncs total)", devMode.Status.SyncCount)
					r.Status().Update(ctx, devMode)
				}
				needsSync = false
			}

		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			logger.Error(err, "File watcher error")

		case <-ctx.Done():
			return
		}
	}
}

// shouldExclude checks if a path should be excluded from syncing
func (r *DevModeReconciler) shouldExclude(path string, patterns []string) bool {
	for _, pattern := range patterns {
		matched, err := filepath.Match(pattern, filepath.Base(path))
		if err == nil && matched {
			return true
		}

		// Check if any parent directory matches
		if strings.Contains(path, strings.TrimPrefix(pattern, "**/")) {
			return true
		}
	}
	return false
}

// syncToPod syncs local files to the pod using rsync over kubectl exec
func (r *DevModeReconciler) syncToPod(ctx context.Context, devMode *DevMode) error {
	for _, watchPath := range devMode.Spec.WatchPaths {
		// Build exclude flags
		excludeFlags := []string{}
		for _, pattern := range devMode.Spec.ExcludePattern {
			excludeFlags = append(excludeFlags, "--exclude", pattern)
		}

		// Use rsync via kubectl exec
		// rsync -avz --delete <local> <remote>
		args := []string{
			"exec", "-n", devMode.Namespace, devMode.Status.PodName, "--",
			"mkdir", "-p", watchPath.RemotePath,
		}
		mkdirCmd := exec.CommandContext(ctx, "kubectl", args...)
		if err := mkdirCmd.Run(); err != nil {
			return fmt.Errorf("failed to create remote directory: %w", err)
		}

		// Sync files
		rsyncArgs := []string{"-avz", "--delete"}
		rsyncArgs = append(rsyncArgs, excludeFlags...)
		rsyncArgs = append(rsyncArgs, watchPath.LocalPath+"/")
		rsyncArgs = append(rsyncArgs, fmt.Sprintf("$(kubectl get pod -n %s %s -o jsonpath='{.status.podIP}'):%s",
			devMode.Namespace, devMode.Status.PodName, watchPath.RemotePath))

		// Use kubectl cp instead (more portable)
		cpArgs := []string{
			"cp", "-n", devMode.Namespace,
			watchPath.LocalPath + "/.",
			fmt.Sprintf("%s/%s:%s", devMode.Namespace, devMode.Status.PodName, watchPath.RemotePath),
		}
		cpCmd := exec.CommandContext(ctx, "kubectl", cpArgs...)
		if output, err := cpCmd.CombinedOutput(); err != nil {
			return fmt.Errorf("failed to sync files: %w (output: %s)", err, string(output))
		}
	}

	// Execute reload command if specified
	if devMode.Spec.ReloadCommand != "" {
		reloadArgs := []string{
			"exec", "-n", devMode.Namespace, devMode.Status.PodName, "--",
			"sh", "-c", devMode.Spec.ReloadCommand,
		}
		reloadCmd := exec.CommandContext(ctx, "kubectl", reloadArgs...)
		if output, err := reloadCmd.CombinedOutput(); err != nil {
			return fmt.Errorf("failed to execute reload command: %w (output: %s)", err, string(output))
		}
	}

	return nil
}

// ensureKeepAlive prevents the pod from being scaled down
func (r *DevModeReconciler) ensureKeepAlive(ctx context.Context, devMode *DevMode) error {
	// Add annotation to prevent scale-down
	pod := &corev1.Pod{}
	if err := r.Get(ctx, types.NamespacedName{
		Name:      devMode.Status.PodName,
		Namespace: devMode.Namespace,
	}, pod); err != nil {
		return err
	}

	if pod.Annotations == nil {
		pod.Annotations = make(map[string]string)
	}

	if pod.Annotations["quantum.io/dev-mode"] != "enabled" {
		pod.Annotations["quantum.io/dev-mode"] = "enabled"
		pod.Annotations["quantum.io/keep-alive"] = "true"
		return r.Update(ctx, pod)
	}

	return nil
}

// SetupWithManager sets up the controller with the Manager
func (r *DevModeReconciler) SetupWithManager(mgr ctrl.Manager) error {
	r.watchers = make(map[string]*fsnotify.Watcher)
	return ctrl.NewControllerManagedBy(mgr).
		For(&DevMode{}).
		Complete(r)
}
