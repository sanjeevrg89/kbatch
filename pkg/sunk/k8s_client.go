// K8s client implementation for SUNK - translates Slurm jobs to Kubernetes workloads
package sunk

import (
	"context"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// DefaultK8sJobClient implements K8sJobClient using controller-runtime
type DefaultK8sJobClient struct {
	client    client.Client
	namespace string
	config    *K8sClientConfig
}

// K8sClientConfig configures the K8s job client
type K8sClientConfig struct {
	// Default namespace
	Namespace string

	// Image settings
	DefaultImage      string
	ImagePullPolicy   corev1.PullPolicy
	ImagePullSecrets  []string

	// Resource defaults
	DefaultCPURequest    string
	DefaultMemoryRequest string

	// Scheduling
	SchedulerName    string // volcano, kueue, default
	PriorityClass    string
	NodeSelector     map[string]string
	Tolerations      []corev1.Toleration

	// Networking
	HostNetwork bool
	DNSPolicy   corev1.DNSPolicy

	// Storage
	WorkDirVolume  string // PVC name for shared work directory
	HomeVolume     string // PVC name for home directories
	ScratchVolume  string // PVC name for scratch space

	// Labels
	CommonLabels map[string]string
}

// NewDefaultK8sJobClient creates a new K8s job client
func NewDefaultK8sJobClient(k8sClient client.Client, config *K8sClientConfig) *DefaultK8sJobClient {
	if config == nil {
		config = &K8sClientConfig{
			Namespace:            "default",
			DefaultImage:         "nvcr.io/nvidia/pytorch:24.01-py3",
			ImagePullPolicy:      corev1.PullIfNotPresent,
			DefaultCPURequest:    "1",
			DefaultMemoryRequest: "4Gi",
			SchedulerName:        "volcano",
		}
	}

	return &DefaultK8sJobClient{
		client:    k8sClient,
		namespace: config.Namespace,
		config:    config,
	}
}

// Create creates a K8s workload from a Slurm job
func (c *DefaultK8sJobClient) Create(ctx context.Context, job *SlurmJob) (namespace, name, kind string, err error) {
	// Determine workload type based on job characteristics
	workloadType := c.determineWorkloadType(job)

	switch workloadType {
	case "PyTorchJob":
		return c.createPyTorchJob(ctx, job)
	case "MPIJob":
		return c.createMPIJob(ctx, job)
	case "Job":
		return c.createBatchJob(ctx, job)
	case "VolcanoJob":
		return c.createVolcanoJob(ctx, job)
	default:
		return c.createBatchJob(ctx, job)
	}
}

// determineWorkloadType analyzes job to determine optimal K8s workload type
func (c *DefaultK8sJobClient) determineWorkloadType(job *SlurmJob) string {
	script := strings.ToLower(job.Command)

	// Check for distributed training patterns
	if strings.Contains(script, "torchrun") ||
		strings.Contains(script, "torch.distributed") ||
		strings.Contains(script, "pytorch") && job.NumNodes > 1 {
		return "PyTorchJob"
	}

	// Check for MPI patterns
	if strings.Contains(script, "mpirun") ||
		strings.Contains(script, "mpiexec") ||
		strings.Contains(script, "srun") && job.NumTasks > 1 {
		return "MPIJob"
	}

	// Multi-node with GPUs -> Volcano Job for gang scheduling
	if job.NumNodes > 1 && job.GPUs > 0 {
		return "VolcanoJob"
	}

	// Default to batch job
	return "Job"
}

// createPyTorchJob creates a PyTorchJob for distributed training
func (c *DefaultK8sJobClient) createPyTorchJob(ctx context.Context, job *SlurmJob) (string, string, string, error) {
	namespace := c.getNamespace(job)
	name := c.generateName(job)

	// Calculate replicas
	masterReplicas := 1
	workerReplicas := job.NumNodes - 1
	if workerReplicas < 0 {
		workerReplicas = 0
	}

	// Build PyTorchJob
	pytorchJob := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "kubeflow.org/v1",
			"kind":       "PyTorchJob",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": namespace,
				"labels":    c.buildLabels(job),
			},
			"spec": map[string]interface{}{
				"pytorchReplicaSpecs": map[string]interface{}{
					"Master": map[string]interface{}{
						"replicas": int64(masterReplicas),
						"template": c.buildPodTemplate(job, "master"),
					},
					"Worker": map[string]interface{}{
						"replicas": int64(workerReplicas),
						"template": c.buildPodTemplate(job, "worker"),
					},
				},
			},
		},
	}

	// Add Kueue/Volcano annotations
	c.addSchedulingAnnotations(pytorchJob, job)

	if err := c.client.Create(ctx, pytorchJob); err != nil {
		return "", "", "", fmt.Errorf("failed to create PyTorchJob: %w", err)
	}

	return namespace, name, "PyTorchJob", nil
}

// createMPIJob creates an MPIJob for MPI workloads
func (c *DefaultK8sJobClient) createMPIJob(ctx context.Context, job *SlurmJob) (string, string, string, error) {
	namespace := c.getNamespace(job)
	name := c.generateName(job)

	// Build MPIJob
	mpiJob := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "kubeflow.org/v1",
			"kind":       "MPIJob",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": namespace,
				"labels":    c.buildLabels(job),
			},
			"spec": map[string]interface{}{
				"slotsPerWorker": int64(c.calculateSlotsPerWorker(job)),
				"runPolicy": map[string]interface{}{
					"cleanPodPolicy": "Running",
				},
				"mpiReplicaSpecs": map[string]interface{}{
					"Launcher": map[string]interface{}{
						"replicas": int64(1),
						"template": c.buildLauncherPodTemplate(job),
					},
					"Worker": map[string]interface{}{
						"replicas": int64(job.NumNodes),
						"template": c.buildPodTemplate(job, "worker"),
					},
				},
			},
		},
	}

	c.addSchedulingAnnotations(mpiJob, job)

	if err := c.client.Create(ctx, mpiJob); err != nil {
		return "", "", "", fmt.Errorf("failed to create MPIJob: %w", err)
	}

	return namespace, name, "MPIJob", nil
}

// createVolcanoJob creates a Volcano Job for gang scheduling
func (c *DefaultK8sJobClient) createVolcanoJob(ctx context.Context, job *SlurmJob) (string, string, string, error) {
	namespace := c.getNamespace(job)
	name := c.generateName(job)

	// Build Volcano Job
	volcanoJob := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "batch.volcano.sh/v1alpha1",
			"kind":       "Job",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": namespace,
				"labels":    c.buildLabels(job),
			},
			"spec": map[string]interface{}{
				"minAvailable":  int64(job.NumNodes),
				"schedulerName": "volcano",
				"queue":         c.getQueue(job),
				"policies": []interface{}{
					map[string]interface{}{
						"event":  "PodEvicted",
						"action": "RestartJob",
					},
				},
				"tasks": []interface{}{
					map[string]interface{}{
						"name":     "worker",
						"replicas": int64(job.NumNodes),
						"template": c.buildPodTemplate(job, "worker"),
					},
				},
			},
		},
	}

	if err := c.client.Create(ctx, volcanoJob); err != nil {
		return "", "", "", fmt.Errorf("failed to create Volcano Job: %w", err)
	}

	return namespace, name, "VolcanoJob", nil
}

// createBatchJob creates a standard Kubernetes batch Job
func (c *DefaultK8sJobClient) createBatchJob(ctx context.Context, job *SlurmJob) (string, string, string, error) {
	namespace := c.getNamespace(job)
	name := c.generateName(job)

	// Build batch Job
	batchJob := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "batch/v1",
			"kind":       "Job",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": namespace,
				"labels":    c.buildLabels(job),
			},
			"spec": map[string]interface{}{
				"completions":  int64(1),
				"parallelism":  int64(1),
				"backoffLimit": int64(0),
				"template":     c.buildPodTemplate(job, ""),
			},
		},
	}

	// Add suspend annotation for Kueue
	c.addSchedulingAnnotations(batchJob, job)

	if err := c.client.Create(ctx, batchJob); err != nil {
		return "", "", "", fmt.Errorf("failed to create Job: %w", err)
	}

	return namespace, name, "Job", nil
}

// buildPodTemplate builds a pod template from Slurm job
func (c *DefaultK8sJobClient) buildPodTemplate(job *SlurmJob, role string) map[string]interface{} {
	container := c.buildContainer(job)

	// Build volumes
	volumes := c.buildVolumes(job)

	// Add volume mounts to container
	volumeMounts := c.buildVolumeMounts(job)
	container["volumeMounts"] = volumeMounts

	template := map[string]interface{}{
		"metadata": map[string]interface{}{
			"labels": c.buildLabels(job),
		},
		"spec": map[string]interface{}{
			"containers":         []interface{}{container},
			"restartPolicy":      "Never",
			"volumes":            volumes,
			"serviceAccountName": "default",
		},
	}

	spec := template["spec"].(map[string]interface{})

	// Add scheduler name
	if c.config.SchedulerName != "" {
		spec["schedulerName"] = c.config.SchedulerName
	}

	// Add node selector
	nodeSelector := c.buildNodeSelector(job)
	if len(nodeSelector) > 0 {
		spec["nodeSelector"] = nodeSelector
	}

	// Add tolerations
	if len(c.config.Tolerations) > 0 {
		tolerations := make([]interface{}, len(c.config.Tolerations))
		for i, t := range c.config.Tolerations {
			tolerations[i] = map[string]interface{}{
				"key":      t.Key,
				"operator": string(t.Operator),
				"value":    t.Value,
				"effect":   string(t.Effect),
			}
		}
		spec["tolerations"] = tolerations
	}

	// Add priority class
	if c.config.PriorityClass != "" {
		spec["priorityClassName"] = c.config.PriorityClass
	}

	// Host network for RDMA/InfiniBand
	if c.config.HostNetwork {
		spec["hostNetwork"] = true
		spec["dnsPolicy"] = "ClusterFirstWithHostNet"
	}

	return template
}

// buildLauncherPodTemplate builds a launcher pod template for MPI
func (c *DefaultK8sJobClient) buildLauncherPodTemplate(job *SlurmJob) map[string]interface{} {
	// Launcher doesn't need GPUs, just CPU
	launcherJob := *job
	launcherJob.GPUs = 0

	template := c.buildPodTemplate(&launcherJob, "launcher")

	// Add MPI-specific configuration
	spec := template["spec"].(map[string]interface{})
	containers := spec["containers"].([]interface{})
	container := containers[0].(map[string]interface{})

	// Override command for launcher
	container["command"] = []interface{}{
		"mpirun",
		"--allow-run-as-root",
		"-np", fmt.Sprintf("%d", job.NumTasks),
	}
	container["args"] = []interface{}{"/bin/bash", "-c", job.Command}

	return template
}

// buildContainer builds a container spec from Slurm job
func (c *DefaultK8sJobClient) buildContainer(job *SlurmJob) map[string]interface{} {
	container := map[string]interface{}{
		"name":            "main",
		"image":           c.getImage(job),
		"imagePullPolicy": string(c.config.ImagePullPolicy),
		"command":         []interface{}{"/bin/bash", "-c"},
		"args":            []interface{}{c.buildCommand(job)},
		"resources":       c.buildResources(job),
		"env":             c.buildEnvVars(job),
	}

	// Working directory
	if job.WorkDir != "" {
		container["workingDir"] = job.WorkDir
	}

	return container
}

// buildResources builds resource requirements
func (c *DefaultK8sJobClient) buildResources(job *SlurmJob) map[string]interface{} {
	limits := map[string]interface{}{}
	requests := map[string]interface{}{}

	// CPU
	cpus := job.NumCPUs
	if cpus == 0 {
		cpus = job.CPUsPerTask * job.NumTasks
	}
	if cpus == 0 {
		cpus = 1
	}
	limits["cpu"] = fmt.Sprintf("%d", cpus)
	requests["cpu"] = fmt.Sprintf("%d", cpus)

	// Memory
	if job.MemoryMB > 0 {
		memStr := fmt.Sprintf("%dMi", job.MemoryMB)
		limits["memory"] = memStr
		requests["memory"] = memStr
	} else {
		limits["memory"] = c.config.DefaultMemoryRequest
		requests["memory"] = c.config.DefaultMemoryRequest
	}

	// GPUs
	if job.GPUs > 0 {
		gpuResource := "nvidia.com/gpu"
		// Use specific GPU type if requested
		if job.GPUType != "" {
			// Could map to MIG profiles or specific GPU resources
			// For now, use the generic resource
		}
		limits[gpuResource] = fmt.Sprintf("%d", job.GPUs)
		requests[gpuResource] = fmt.Sprintf("%d", job.GPUs)
	}

	return map[string]interface{}{
		"limits":   limits,
		"requests": requests,
	}
}

// buildEnvVars builds environment variables
func (c *DefaultK8sJobClient) buildEnvVars(job *SlurmJob) []interface{} {
	envVars := []interface{}{
		// Slurm compatibility environment variables
		map[string]interface{}{
			"name":  "SLURM_JOB_ID",
			"value": fmt.Sprintf("%d", job.JobID),
		},
		map[string]interface{}{
			"name":  "SLURM_JOB_NAME",
			"value": job.Name,
		},
		map[string]interface{}{
			"name":  "SLURM_NTASKS",
			"value": fmt.Sprintf("%d", job.NumTasks),
		},
		map[string]interface{}{
			"name":  "SLURM_NNODES",
			"value": fmt.Sprintf("%d", job.NumNodes),
		},
		map[string]interface{}{
			"name":  "SLURM_CPUS_PER_TASK",
			"value": fmt.Sprintf("%d", job.CPUsPerTask),
		},
		map[string]interface{}{
			"name":  "SLURM_GPUS",
			"value": fmt.Sprintf("%d", job.GPUs),
		},
		// Array job variables
		map[string]interface{}{
			"name":  "SLURM_ARRAY_JOB_ID",
			"value": fmt.Sprintf("%d", job.ArrayJobID),
		},
		map[string]interface{}{
			"name":  "SLURM_ARRAY_TASK_ID",
			"value": fmt.Sprintf("%d", job.ArrayTaskID),
		},
	}

	// Add user-specified environment
	for _, env := range job.Environment {
		parts := strings.SplitN(env, "=", 2)
		if len(parts) == 2 {
			envVars = append(envVars, map[string]interface{}{
				"name":  parts[0],
				"value": parts[1],
			})
		}
	}

	// Add CUDA_VISIBLE_DEVICES if GPUs requested
	if job.GPUs > 0 {
		envVars = append(envVars, map[string]interface{}{
			"name":  "NVIDIA_VISIBLE_DEVICES",
			"value": "all",
		})
	}

	return envVars
}

// buildVolumes builds volume specifications
func (c *DefaultK8sJobClient) buildVolumes(job *SlurmJob) []interface{} {
	volumes := []interface{}{}

	// Shared work directory
	if c.config.WorkDirVolume != "" {
		volumes = append(volumes, map[string]interface{}{
			"name": "workdir",
			"persistentVolumeClaim": map[string]interface{}{
				"claimName": c.config.WorkDirVolume,
			},
		})
	}

	// Home directory
	if c.config.HomeVolume != "" {
		volumes = append(volumes, map[string]interface{}{
			"name": "home",
			"persistentVolumeClaim": map[string]interface{}{
				"claimName": c.config.HomeVolume,
			},
		})
	}

	// Scratch space
	if c.config.ScratchVolume != "" {
		volumes = append(volumes, map[string]interface{}{
			"name": "scratch",
			"persistentVolumeClaim": map[string]interface{}{
				"claimName": c.config.ScratchVolume,
			},
		})
	}

	// Shared memory for PyTorch distributed
	if job.GPUs > 0 {
		volumes = append(volumes, map[string]interface{}{
			"name": "dshm",
			"emptyDir": map[string]interface{}{
				"medium":    "Memory",
				"sizeLimit": "64Gi",
			},
		})
	}

	return volumes
}

// buildVolumeMounts builds volume mount specifications
func (c *DefaultK8sJobClient) buildVolumeMounts(job *SlurmJob) []interface{} {
	mounts := []interface{}{}

	if c.config.WorkDirVolume != "" {
		mounts = append(mounts, map[string]interface{}{
			"name":      "workdir",
			"mountPath": "/workdir",
		})
	}

	if c.config.HomeVolume != "" {
		mounts = append(mounts, map[string]interface{}{
			"name":      "home",
			"mountPath": "/home",
		})
	}

	if c.config.ScratchVolume != "" {
		mounts = append(mounts, map[string]interface{}{
			"name":      "scratch",
			"mountPath": "/scratch",
		})
	}

	// Shared memory
	if job.GPUs > 0 {
		mounts = append(mounts, map[string]interface{}{
			"name":      "dshm",
			"mountPath": "/dev/shm",
		})
	}

	return mounts
}

// buildLabels builds standard labels
func (c *DefaultK8sJobClient) buildLabels(job *SlurmJob) map[string]interface{} {
	labels := map[string]interface{}{
		"app.kubernetes.io/managed-by": "sunk",
		"sunk.quantum.io/job-id":       fmt.Sprintf("%d", job.JobID),
		"sunk.quantum.io/job-name":     job.Name,
		"sunk.quantum.io/user":         job.UserName,
		"sunk.quantum.io/partition":    job.Partition,
	}

	if job.Account != "" {
		labels["sunk.quantum.io/account"] = job.Account
	}
	if job.QOS != "" {
		labels["sunk.quantum.io/qos"] = job.QOS
	}
	if job.ArrayJobID > 0 {
		labels["sunk.quantum.io/array-job-id"] = fmt.Sprintf("%d", job.ArrayJobID)
		labels["sunk.quantum.io/array-task-id"] = fmt.Sprintf("%d", job.ArrayTaskID)
	}

	// Add common labels from config
	for k, v := range c.config.CommonLabels {
		labels[k] = v
	}

	return labels
}

// buildNodeSelector builds node selector based on job requirements
func (c *DefaultK8sJobClient) buildNodeSelector(job *SlurmJob) map[string]interface{} {
	selector := map[string]interface{}{}

	// Add config defaults
	for k, v := range c.config.NodeSelector {
		selector[k] = v
	}

	// Add GPU type selector
	if job.GPUType != "" {
		selector["nvidia.com/gpu.product"] = strings.ToUpper(job.GPUType)
	}

	// Parse features/constraints
	if job.Features != "" {
		// Features like "h100&nvlink" become node selectors
		for _, feature := range strings.Split(job.Features, "&") {
			feature = strings.TrimSpace(feature)
			switch feature {
			case "h100", "a100", "l4", "v100":
				selector["nvidia.com/gpu.product"] = strings.ToUpper(feature)
			case "nvlink":
				selector["nvidia.com/gpu.nvlink"] = "true"
			case "rdma", "infiniband":
				selector["network.kubernetes.io/rdma"] = "true"
			default:
				// Generic feature
				selector[fmt.Sprintf("node.kubernetes.io/%s", feature)] = "true"
			}
		}
	}

	return selector
}

// addSchedulingAnnotations adds Kueue/Volcano scheduling annotations
func (c *DefaultK8sJobClient) addSchedulingAnnotations(obj *unstructured.Unstructured, job *SlurmJob) {
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = make(map[string]string)
	}

	// Kueue annotations
	annotations["kueue.x-k8s.io/queue-name"] = c.getQueue(job)

	// Volcano annotations
	if c.config.SchedulerName == "volcano" {
		annotations["volcano.sh/queue-name"] = c.getQueue(job)
		annotations["scheduling.volcano.sh/group-name"] = obj.GetName()
	}

	// Priority
	if job.Priority > 0 {
		annotations["scheduling.k8s.io/priority"] = fmt.Sprintf("%d", job.Priority)
	}

	obj.SetAnnotations(annotations)
}

// Helper functions

func (c *DefaultK8sJobClient) getNamespace(job *SlurmJob) string {
	if job.K8sNamespace != "" {
		return job.K8sNamespace
	}
	return c.namespace
}

func (c *DefaultK8sJobClient) generateName(job *SlurmJob) string {
	name := strings.ToLower(job.Name)
	name = strings.ReplaceAll(name, "_", "-")
	name = strings.ReplaceAll(name, " ", "-")

	// Ensure valid K8s name
	if len(name) > 50 {
		name = name[:50]
	}

	return fmt.Sprintf("%s-%d", name, job.JobID)
}

func (c *DefaultK8sJobClient) getImage(job *SlurmJob) string {
	// Could be determined from job script or partition
	return c.config.DefaultImage
}

func (c *DefaultK8sJobClient) buildCommand(job *SlurmJob) string {
	// Wrap command with stdout/stderr redirection if specified
	cmd := job.Command

	// Add output redirection
	if job.StdOut != "" {
		// Replace %j with job ID
		stdout := strings.ReplaceAll(job.StdOut, "%j", fmt.Sprintf("%d", job.JobID))
		stdout = strings.ReplaceAll(stdout, "%x", job.Name)
		cmd = fmt.Sprintf("(%s) > %s 2>&1", cmd, stdout)
	}

	return cmd
}

func (c *DefaultK8sJobClient) getQueue(job *SlurmJob) string {
	// Map Slurm partition to Kueue queue
	if job.QOS != "" {
		return fmt.Sprintf("%s-%s", job.Partition, job.QOS)
	}
	return job.Partition
}

func (c *DefaultK8sJobClient) calculateSlotsPerWorker(job *SlurmJob) int {
	// For MPI, slots = GPUs per node or tasks per node
	if job.GPUs > 0 {
		return job.GPUs / job.NumNodes
	}
	return job.NumTasks / job.NumNodes
}

// Delete deletes a K8s workload
func (c *DefaultK8sJobClient) Delete(ctx context.Context, namespace, name, kind string) error {
	gvk := c.kindToGVK(kind)

	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(gvk)
	obj.SetNamespace(namespace)
	obj.SetName(name)

	// Delete with propagation policy
	propagation := metav1.DeletePropagationBackground
	return c.client.Delete(ctx, obj, &client.DeleteOptions{
		PropagationPolicy: &propagation,
	})
}

// GetStatus gets the status of a K8s workload
func (c *DefaultK8sJobClient) GetStatus(ctx context.Context, namespace, name, kind string) (*K8sJobStatus, error) {
	gvk := c.kindToGVK(kind)

	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(gvk)

	key := client.ObjectKey{Namespace: namespace, Name: name}
	if err := c.client.Get(ctx, key, obj); err != nil {
		return nil, err
	}

	return c.parseStatus(obj, kind)
}

// List lists K8s workloads matching labels
func (c *DefaultK8sJobClient) List(ctx context.Context, namespace string, labels map[string]string) ([]*K8sJobStatus, error) {
	// List across all supported kinds
	kinds := []string{"Job", "PyTorchJob", "MPIJob", "VolcanoJob"}

	var results []*K8sJobStatus

	for _, kind := range kinds {
		gvk := c.kindToGVK(kind)

		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   gvk.Group,
			Version: gvk.Version,
			Kind:    gvk.Kind + "List",
		})

		opts := []client.ListOption{client.InNamespace(namespace)}
		if len(labels) > 0 {
			opts = append(opts, client.MatchingLabels(labels))
		}

		if err := c.client.List(ctx, list, opts...); err != nil {
			continue // Kind might not be installed
		}

		for _, item := range list.Items {
			status, err := c.parseStatus(&item, kind)
			if err != nil {
				continue
			}
			results = append(results, status)
		}
	}

	return results, nil
}

func (c *DefaultK8sJobClient) kindToGVK(kind string) schema.GroupVersionKind {
	switch kind {
	case "PyTorchJob":
		return schema.GroupVersionKind{
			Group:   "kubeflow.org",
			Version: "v1",
			Kind:    "PyTorchJob",
		}
	case "MPIJob":
		return schema.GroupVersionKind{
			Group:   "kubeflow.org",
			Version: "v1",
			Kind:    "MPIJob",
		}
	case "VolcanoJob":
		return schema.GroupVersionKind{
			Group:   "batch.volcano.sh",
			Version: "v1alpha1",
			Kind:    "Job",
		}
	default:
		return schema.GroupVersionKind{
			Group:   "batch",
			Version: "v1",
			Kind:    "Job",
		}
	}
}

func (c *DefaultK8sJobClient) parseStatus(obj *unstructured.Unstructured, kind string) (*K8sJobStatus, error) {
	status := &K8sJobStatus{
		Namespace: obj.GetNamespace(),
		Name:      obj.GetName(),
		Kind:      kind,
		State:     "Pending",
	}

	statusObj, found, _ := unstructured.NestedMap(obj.Object, "status")
	if !found {
		return status, nil
	}

	switch kind {
	case "Job":
		// Batch job status
		active, _, _ := unstructured.NestedInt64(statusObj, "active")
		succeeded, _, _ := unstructured.NestedInt64(statusObj, "succeeded")
		failed, _, _ := unstructured.NestedInt64(statusObj, "failed")

		status.Replicas = int32(active + succeeded + failed)
		status.ReadyReplicas = int32(active)
		status.FailedReplicas = int32(failed)

		if succeeded > 0 {
			status.State = "Succeeded"
		} else if failed > 0 {
			status.State = "Failed"
		} else if active > 0 {
			status.State = "Running"
		}

	case "PyTorchJob", "MPIJob":
		// Kubeflow job status
		conditions, found, _ := unstructured.NestedSlice(statusObj, "conditions")
		if found {
			for _, cond := range conditions {
				condMap, ok := cond.(map[string]interface{})
				if !ok {
					continue
				}
				condType, _ := condMap["type"].(string)
				condStatus, _ := condMap["status"].(string)

				if condStatus == "True" {
					switch condType {
					case "Running":
						status.State = "Running"
					case "Succeeded":
						status.State = "Succeeded"
					case "Failed":
						status.State = "Failed"
					}
				}
			}
		}

	case "VolcanoJob":
		// Volcano job status
		state, found, _ := unstructured.NestedString(statusObj, "state", "phase")
		if found {
			switch state {
			case "Running":
				status.State = "Running"
			case "Completed", "Succeeded":
				status.State = "Succeeded"
			case "Failed", "Aborted":
				status.State = "Failed"
			default:
				status.State = "Pending"
			}
		}

		running, _, _ := unstructured.NestedInt64(statusObj, "running")
		succeeded, _, _ := unstructured.NestedInt64(statusObj, "succeeded")
		failed, _, _ := unstructured.NestedInt64(statusObj, "failed")

		status.Replicas = int32(running + succeeded + failed)
		status.ReadyReplicas = int32(running)
		status.FailedReplicas = int32(failed)
	}

	// Extract timestamps
	startTimeStr, found, _ := unstructured.NestedString(statusObj, "startTime")
	if found {
		if t, err := time.Parse(time.RFC3339, startTimeStr); err == nil {
			status.StartTime = &t
		}
	}

	completionTimeStr, found, _ := unstructured.NestedString(statusObj, "completionTime")
	if found {
		if t, err := time.Parse(time.RFC3339, completionTimeStr); err == nil {
			status.EndTime = &t
		}
	}

	return status, nil
}

// Ensure interface compliance
var (
	_ K8sJobClient = (*DefaultK8sJobClient)(nil)
	_ resource.Quantity
)
