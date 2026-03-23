//go:build ignore

// QuantumHPC - Storage Provisioner Controller
// Automatically syncs data before jobs start using quantum:// URIs
package controllers

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"

	"github.com/lifeiscrazy/quantumhpc/pkg/storage"
)

// StorageProvisionerController syncs data before jobs start
type StorageProvisionerController struct {
	client.Client
	Scheme         *runtime.Scheme
	StorageGateway *storage.StorageGateway
}

// Reconcile watches workloads and provisions storage
func (r *StorageProvisionerController) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Get the Workload
	var workload kueuev1beta1.Workload
	if err := r.Get(ctx, req.NamespacedName, &workload); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Skip if already admitted (storage provisioning happens before admission)
	if workload.Status.Admission != nil {
		return ctrl.Result{}, nil
	}

	// Check if storage provisioning already done
	if workload.Annotations["quantum.io/storage-provisioned"] == "true" {
		return ctrl.Result{}, nil
	}

	logger.Info("Provisioning storage for workload",
		"workload", workload.Name,
		"namespace", workload.Namespace)

	// Detect target cloud from cluster assignment
	targetCloud, err := r.detectTargetCloud(&workload)
	if err != nil {
		logger.Error(err, "Failed to detect target cloud")
		return ctrl.Result{RequeueAfter: 10 * time.Second}, err
	}

	// Extract quantum:// URIs from workload
	quantumURIs := r.extractQuantumURIs(&workload)
	if len(quantumURIs) == 0 {
		logger.Info("No quantum:// URIs found, skipping storage provisioning")
		return r.markProvisioned(ctx, &workload)
	}

	logger.Info("Found quantum URIs",
		"count", len(quantumURIs),
		"uris", quantumURIs)

	// Provision each dataset
	for _, quantumURI := range quantumURIs {
		logger.Info("Provisioning dataset",
			"uri", quantumURI,
			"targetCloud", targetCloud)

		if err := r.ProvisionDataset(ctx, quantumURI, targetCloud); err != nil {
			logger.Error(err, "Failed to provision dataset",
				"uri", quantumURI)
			return ctrl.Result{RequeueAfter: 30 * time.Second}, err
		}

		logger.Info("Dataset provisioned successfully",
			"uri", quantumURI)
	}

	// Update workload with cloud-specific paths
	if err := r.updateWorkloadWithCloudPaths(ctx, &workload, quantumURIs, targetCloud); err != nil {
		logger.Error(err, "Failed to update workload with cloud paths")
		return ctrl.Result{}, err
	}

	// Mark as provisioned
	return r.markProvisioned(ctx, &workload)
}

// detectTargetCloud determines which cloud this job will run on
func (r *StorageProvisionerController) detectTargetCloud(workload *kueuev1beta1.Workload) (storage.CloudProvider, error) {
	// Check MultiKueue routing annotation
	if cluster := workload.Annotations["kueue.x-k8s.io/multikueue-target"]; cluster != "" {
		if strings.Contains(cluster, "aws") {
			return storage.ProviderAWS, nil
		}
		if strings.Contains(cluster, "gcp") {
			return storage.ProviderGCP, nil
		}
		if strings.Contains(cluster, "azure") {
			return storage.ProviderAzure, nil
		}
	}

	// Check explicit cloud annotation
	if cloud := workload.Annotations["quantum.io/target-cloud"]; cloud != "" {
		switch cloud {
		case "aws":
			return storage.ProviderAWS, nil
		case "gcp":
			return storage.ProviderGCP, nil
		case "azure":
			return storage.ProviderAzure, nil
		}
	}

	// Check queue name
	if workload.Spec.QueueName != "" {
		queueName := string(workload.Spec.QueueName)
		if strings.Contains(queueName, "aws") {
			return storage.ProviderAWS, nil
		}
		if strings.Contains(queueName, "gcp") {
			return storage.ProviderGCP, nil
		}
		if strings.Contains(queueName, "azure") {
			return storage.ProviderAzure, nil
		}
	}

	// Default to AWS
	return storage.ProviderAWS, nil
}

// extractQuantumURIs finds all quantum:// references in the workload
func (r *StorageProvisionerController) extractQuantumURIs(workload *kueuev1beta1.Workload) []string {
	uris := make(map[string]bool) // Use map to deduplicate
	quantumPattern := regexp.MustCompile(`quantum://[a-zA-Z0-9/_-]+`)

	// Check annotations
	for _, value := range workload.Annotations {
		matches := quantumPattern.FindAllString(value, -1)
		for _, uri := range matches {
			uris[uri] = true
		}
	}

	// Check PodSets
	for _, podSet := range workload.Spec.PodSets {
		// Check environment variables
		for _, container := range podSet.Template.Spec.Containers {
			for _, env := range container.Env {
				matches := quantumPattern.FindAllString(env.Value, -1)
				for _, uri := range matches {
					uris[uri] = true
				}
			}
			// Check args
			for _, arg := range container.Args {
				matches := quantumPattern.FindAllString(arg, -1)
				for _, uri := range matches {
					uris[uri] = true
				}
			}
			// Check command
			for _, cmd := range container.Command {
				matches := quantumPattern.FindAllString(cmd, -1)
				for _, uri := range matches {
					uris[uri] = true
				}
			}
		}

		// Check volume sources
		for _, volume := range podSet.Template.Spec.Volumes {
			// ConfigMap
			if volume.ConfigMap != nil {
				// ConfigMap values would be checked separately
			}
			// PVC - check annotations on PVC for quantum:// URIs
			if volume.PersistentVolumeClaim != nil {
				pvcURIs := r.extractURIsFromPVC(workload.Namespace, volume.PersistentVolumeClaim.ClaimName, quantumPattern)
				for _, uri := range pvcURIs {
					uris[uri] = true
				}
			}
		}
	}

	// Convert map to slice
	result := make([]string, 0, len(uris))
	for uri := range uris {
		result = append(result, uri)
	}

	return result
}

// extractURIsFromPVC extracts quantum:// URIs from PVC annotations
func (r *StorageProvisionerController) extractURIsFromPVC(namespace, pvcName string, pattern *regexp.Regexp) []string {
	ctx := context.Background()
	var uris []string

	// Get the PVC
	pvc := &corev1.PersistentVolumeClaim{}
	if err := r.Get(ctx, types.NamespacedName{Namespace: namespace, Name: pvcName}, pvc); err != nil {
		// PVC not found or error - skip
		return uris
	}

	// Check PVC annotations for quantum:// URIs
	for _, value := range pvc.Annotations {
		matches := pattern.FindAllString(value, -1)
		uris = append(uris, matches...)
	}

	// Check labels as well (some users put URIs in labels)
	for _, value := range pvc.Labels {
		matches := pattern.FindAllString(value, -1)
		uris = append(uris, matches...)
	}

	// Check the PVC spec for data source references
	if pvc.Spec.DataSource != nil && pvc.Spec.DataSource.Name != "" {
		// Check if data source name contains quantum URI
		matches := pattern.FindAllString(pvc.Spec.DataSource.Name, -1)
		uris = append(uris, matches...)
	}

	return uris
}

// provisionDataset ensures data is available in target cloud
// ProvisionDataset provisions a dataset for the target cloud
func (r *StorageProvisionerController) ProvisionDataset(ctx context.Context, quantumURI string, targetCloud storage.CloudProvider) error {
	logger := log.FromContext(ctx)

	// Get cloud-specific URI for logging
	cloudURI, err := r.StorageGateway.GetCloudURI(quantumURI, targetCloud)
	if err != nil {
		return fmt.Errorf("failed to resolve quantum URI: %w", err)
	}

	logger.Info("Resolved quantum URI",
		"quantum", quantumURI,
		"cloud", cloudURI)

	// Check if data exists in target cloud using ExistsInCloud
	exists, err := r.StorageGateway.ExistsInCloud(ctx, quantumURI, targetCloud)
	if err != nil {
		return fmt.Errorf("failed to check if data exists: %w", err)
	}

	if exists {
		logger.Info("Data already exists in target cloud, skipping sync",
			"uri", cloudURI)
		return nil
	}

	// Data doesn't exist - need to sync from primary source
	logger.Info("Data not found in target cloud, initiating sync",
		"quantum", quantumURI,
		"targetCloud", targetCloud)

	// Get primary source URI for logging
	primaryURI, err := r.StorageGateway.GetPrimaryURI(quantumURI)
	if err != nil {
		return fmt.Errorf("failed to get primary URI: %w", err)
	}

	// Check if primary exists using the quantum URI (which resolves to primary backend)
	primaryExists, err := r.StorageGateway.Exists(ctx, quantumURI)
	if err != nil {
		return fmt.Errorf("failed to check primary source: %w", err)
	}

	if !primaryExists {
		return fmt.Errorf("primary data source does not exist: %s", primaryURI)
	}

	// Initiate sync (async operation)
	logger.Info("Starting data sync",
		"from", primaryURI,
		"to", cloudURI)

	syncJob, err := r.StorageGateway.SyncData(ctx, primaryURI, cloudURI)
	if err != nil {
		return fmt.Errorf("failed to start sync: %w", err)
	}

	logger.Info("Sync job started",
		"jobID", syncJob.JobID,
		"estimatedDuration", syncJob.EstimatedDuration)

	// Wait for sync to complete (with timeout)
	timeout := time.After(30 * time.Minute) // Max 30 minutes
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-timeout:
			return fmt.Errorf("sync timeout after 30 minutes")
		case <-ticker.C:
			status, err := r.StorageGateway.GetSyncStatus(ctx, syncJob.JobID)
			if err != nil {
				logger.Error(err, "Failed to get sync status")
				continue
			}

			logger.Info("Sync progress",
				"jobID", syncJob.JobID,
				"status", status.State,
				"progress", fmt.Sprintf("%.1f%%", status.PercentComplete))

			switch status.State {
			case "completed":
				logger.Info("Sync completed successfully",
					"duration", status.Duration,
					"bytesTransferred", status.BytesTransferred)
				return nil
			case "failed":
				return fmt.Errorf("sync failed: %s", status.ErrorMessage)
			case "running":
				// Continue waiting
			default:
				logger.Info("Sync in state", "state", status.State)
			}
		}
	}
}

// updateWorkloadWithCloudPaths updates workload to use cloud-specific paths
func (r *StorageProvisionerController) updateWorkloadWithCloudPaths(ctx context.Context, workload *kueuev1beta1.Workload, quantumURIs []string, targetCloud storage.CloudProvider) error {
	logger := log.FromContext(ctx)

	// Build URI mapping
	uriMap := make(map[string]string)
	for _, quantumURI := range quantumURIs {
		cloudURI, err := r.StorageGateway.GetCloudURI(quantumURI, targetCloud)
		if err != nil {
			return err
		}
		uriMap[quantumURI] = cloudURI
	}

	logger.Info("URI mapping created",
		"count", len(uriMap),
		"mappings", uriMap)

	// Update PodSets with cloud-specific URIs
	for i := range workload.Spec.PodSets {
		podSet := &workload.Spec.PodSets[i]

		for j := range podSet.Template.Spec.Containers {
			container := &podSet.Template.Spec.Containers[j]

			// Update environment variables
			for k := range container.Env {
				env := &container.Env[k]
				for quantumURI, cloudURI := range uriMap {
					env.Value = strings.ReplaceAll(env.Value, quantumURI, cloudURI)
				}
			}

			// Update args
			for k := range container.Args {
				for quantumURI, cloudURI := range uriMap {
					container.Args[k] = strings.ReplaceAll(container.Args[k], quantumURI, cloudURI)
				}
			}

			// Update command
			for k := range container.Command {
				for quantumURI, cloudURI := range uriMap {
					container.Command[k] = strings.ReplaceAll(container.Command[k], quantumURI, cloudURI)
				}
			}
		}
	}

	// Update the workload
	if err := r.Update(ctx, workload); err != nil {
		return fmt.Errorf("failed to update workload with cloud paths: %w", err)
	}

	logger.Info("Workload updated with cloud-specific paths")
	return nil
}

// markProvisioned marks workload as storage-provisioned
func (r *StorageProvisionerController) markProvisioned(ctx context.Context, workload *kueuev1beta1.Workload) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	if workload.Annotations == nil {
		workload.Annotations = make(map[string]string)
	}

	workload.Annotations["quantum.io/storage-provisioned"] = "true"
	workload.Annotations["quantum.io/storage-provisioned-at"] = time.Now().Format(time.RFC3339)

	if err := r.Update(ctx, workload); err != nil {
		logger.Error(err, "Failed to mark workload as provisioned")
		return ctrl.Result{}, err
	}

	logger.Info("Storage provisioning completed",
		"workload", workload.Name)

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager
func (r *StorageProvisionerController) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&kueuev1beta1.Workload{}).
		Complete(r)
}
