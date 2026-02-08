// QuantumHPC - Admission Webhook Server
// Intercepts job creation and orchestrates intelligent routing
package webhook

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
	"github.com/lifeiscrazy/quantumhpc/pkg/controllers"
	"github.com/lifeiscrazy/quantumhpc/pkg/storage"
)

// AdmissionWebhook handles admission requests
type AdmissionWebhook struct {
	Client  client.Client
	Decoder runtime.Decoder

	// Controllers
	Router              *controllers.MultiKueueRouterController
	StorageProvisioner  *controllers.StorageProvisionerController
	AcceleratorMatcher  *controllers.AcceleratorMatcherController
}

// NewAdmissionWebhook creates a new admission webhook
func NewAdmissionWebhook(client client.Client) *AdmissionWebhook {
	scheme := runtime.NewScheme()
	_ = kueuev1beta1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	return &AdmissionWebhook{
		Client:  client,
		Decoder: serializer.NewCodecFactory(scheme).UniversalDeserializer(),
	}
}

// Handle processes admission requests
func (w *AdmissionWebhook) Handle(ctx context.Context, req *admissionv1.AdmissionRequest) *admissionv1.AdmissionResponse {
	logger := log.FromContext(ctx)

	logger.Info("Processing admission request",
		"kind", req.Kind.Kind,
		"namespace", req.Namespace,
		"name", req.Name,
		"operation", req.Operation)

	// Only handle Workload creation
	if req.Kind.Kind != "Workload" || req.Operation != admissionv1.Create {
		return &admissionv1.AdmissionResponse{
			Allowed: true,
		}
	}

	// Decode workload
	var workload kueuev1beta1.Workload
	if err := json.Unmarshal(req.Object.Raw, &workload); err != nil {
		logger.Error(err, "Failed to decode workload")
		return &admissionv1.AdmissionResponse{
			Allowed: false,
			Result: &metav1.Status{
				Message: fmt.Sprintf("Failed to decode workload: %v", err),
			},
		}
	}

	logger.Info("Processing workload",
		"workload", workload.Name,
		"queueName", workload.Spec.QueueName)

	// Skip if not targeting multi-cloud queue
	if workload.Spec.QueueName != "multi-cloud-queue" {
		logger.Info("Workload not in multi-cloud queue, skipping")
		return &admissionv1.AdmissionResponse{
			Allowed: true,
		}
	}

	// Extract requirements
	requirements := w.extractRequirements(&workload)

	// STEP 1: Make routing decision
	logger.Info("Step 1: Making routing decision")
	decision, err := w.Router.MakeRoutingDecision(ctx, requirements)
	if err != nil {
		logger.Error(err, "Failed to make routing decision")
		return &admissionv1.AdmissionResponse{
			Allowed: false,
			Result: &metav1.Status{
				Message: fmt.Sprintf("Failed to route job: %v", err),
			},
		}
	}

	logger.Info("Routing decision made",
		"cluster", decision.Cluster,
		"cloud", decision.Cloud,
		"instance", decision.InstanceType,
		"score", decision.Score,
		"cost", decision.TotalCostPerHour)

	// STEP 2: Provision storage
	logger.Info("Step 2: Provisioning storage")
	quantumURIs := w.extractQuantumURIs(&workload)
	if len(quantumURIs) > 0 {
		targetCloud := w.toStorageProvider(decision.Cloud)
		for _, uri := range quantumURIs {
			if err := w.StorageProvisioner.ProvisionDataset(ctx, uri, targetCloud); err != nil {
				logger.Error(err, "Failed to provision storage", "uri", uri)
				return &admissionv1.AdmissionResponse{
					Allowed: false,
					Result: &metav1.Status{
						Message: fmt.Sprintf("Failed to provision storage: %v", err),
					},
				}
			}
		}
		logger.Info("Storage provisioned", "count", len(quantumURIs))
	} else {
		logger.Info("No storage provisioning needed")
	}

	// STEP 3: Match accelerators
	logger.Info("Step 3: Matching accelerators")
	accelReq := w.extractAcceleratorRequirement(requirements)
	if accelReq != nil {
		instanceType, err := w.AcceleratorMatcher.MatchInstanceType(accelReq, w.toCloudProvider(decision.Cloud))
		if err != nil {
			logger.Error(err, "Failed to match accelerator")
			return &admissionv1.AdmissionResponse{
				Allowed: false,
				Result: &metav1.Status{
					Message: fmt.Sprintf("Failed to match accelerator: %v", err),
				},
			}
		}
		logger.Info("Accelerator matched", "instanceType", instanceType)
	}

	// STEP 4: Create patches for workload
	patches := []map[string]interface{}{}

	// Add routing annotations
	if workload.Annotations == nil {
		patches = append(patches, map[string]interface{}{
			"op":    "add",
			"path":  "/metadata/annotations",
			"value": map[string]string{},
		})
	}

	patches = append(patches, map[string]interface{}{
		"op":    "add",
		"path":  "/metadata/annotations/kueue.x-k8s.io~1multikueue-target",
		"value": decision.Cluster,
	})
	patches = append(patches, map[string]interface{}{
		"op":    "add",
		"path":  "/metadata/annotations/quantum.io~1target-cloud",
		"value": decision.Cloud,
	})
	patches = append(patches, map[string]interface{}{
		"op":    "add",
		"path":  "/metadata/annotations/quantum.io~1instance-type",
		"value": decision.InstanceType,
	})
	patches = append(patches, map[string]interface{}{
		"op":    "add",
		"path":  "/metadata/annotations/quantum.io~1routing-score",
		"value": fmt.Sprintf("%.2f", decision.Score),
	})
	patches = append(patches, map[string]interface{}{
		"op":    "add",
		"path":  "/metadata/annotations/quantum.io~1estimated-cost-per-hour",
		"value": fmt.Sprintf("$%.2f", decision.TotalCostPerHour),
	})
	patches = append(patches, map[string]interface{}{
		"op":    "add",
		"path":  "/metadata/annotations/quantum.io~1routing-reason",
		"value": decision.Reason,
	})
	patches = append(patches, map[string]interface{}{
		"op":    "add",
		"path":  "/metadata/annotations/quantum.io~1routed-at",
		"value": time.Now().Format(time.RFC3339),
	})

	// Serialize patches
	patchBytes, err := json.Marshal(patches)
	if err != nil {
		logger.Error(err, "Failed to marshal patches")
		return &admissionv1.AdmissionResponse{
			Allowed: false,
			Result: &metav1.Status{
				Message: fmt.Sprintf("Failed to create patches: %v", err),
			},
		}
	}

	logger.Info("Admission successful", "patches", len(patches))

	patchType := admissionv1.PatchTypeJSONPatch
	return &admissionv1.AdmissionResponse{
		Allowed:   true,
		Patch:     patchBytes,
		PatchType: &patchType,
	}
}

// ServeHTTP implements http.Handler
func (w *AdmissionWebhook) ServeHTTP(resp http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	logger := log.FromContext(ctx)

	// Parse admission review
	var admissionReview admissionv1.AdmissionReview
	if err := json.NewDecoder(req.Body).Decode(&admissionReview); err != nil {
		logger.Error(err, "Failed to decode admission review")
		http.Error(resp, "Invalid request", http.StatusBadRequest)
		return
	}

	// Process request
	admissionResponse := w.Handle(ctx, admissionReview.Request)

	// Build response
	responseReview := admissionv1.AdmissionReview{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "admission.k8s.io/v1",
			Kind:       "AdmissionReview",
		},
		Response: admissionResponse,
	}
	responseReview.Response.UID = admissionReview.Request.UID

	// Send response
	resp.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(resp).Encode(responseReview); err != nil {
		logger.Error(err, "Failed to encode response")
		http.Error(resp, "Failed to encode response", http.StatusInternalServerError)
		return
	}
}

// Helper functions

func (w *AdmissionWebhook) extractRequirements(workload *kueuev1beta1.Workload) *controllers.ResourceRequirements {
	requirements := &controllers.ResourceRequirements{
		Namespace:   workload.Namespace,
		Name:        workload.Name,
		Annotations: workload.Annotations,
		Labels:      workload.Labels,
	}

	// Extract from PodSets
	for _, podSet := range workload.Spec.PodSets {
		for _, container := range podSet.Template.Spec.Containers {
			if container.Resources.Requests != nil {
				// CPU
				if cpu := container.Resources.Requests.Cpu(); cpu != nil {
					requirements.CPUCores += int(cpu.Value())
				}
				// Memory
				if memory := container.Resources.Requests.Memory(); memory != nil {
					requirements.MemoryGB += int(memory.Value() / (1024 * 1024 * 1024))
				}
				// GPUs
				if gpu := container.Resources.Requests["nvidia.com/gpu"]; !gpu.IsZero() {
					requirements.GPUCount += int(gpu.Value())
				}
				// TPU
				if tpu := container.Resources.Requests["google.com/tpu"]; !tpu.IsZero() {
					requirements.TPUCount += int(tpu.Value())
				}
				// Inferentia
				if inf := container.Resources.Requests["aws.amazon.com/neuron"]; !inf.IsZero() {
					requirements.InferentiaCount += int(inf.Value())
				}
			}
		}

		// Extract GPU type from node selector
		if podSet.Template.Spec.NodeSelector != nil {
			if gpuType, ok := podSet.Template.Spec.NodeSelector["gpu-type"]; ok {
				requirements.GPUType = gpuType
			}
			if accelType, ok := podSet.Template.Spec.NodeSelector["accelerator-type"]; ok {
				requirements.AcceleratorType = accelType
			}
		}
	}

	// Replicas
	if len(workload.Spec.PodSets) > 0 {
		requirements.Replicas = int(workload.Spec.PodSets[0].Count)
	}

	// Preferred cloud
	if cloud := workload.Annotations["quantum.io/preferred-cloud"]; cloud != "" {
		requirements.PreferredCloud = cloud
	}

	return requirements
}

func (w *AdmissionWebhook) extractQuantumURIs(workload *kueuev1beta1.Workload) []string {
	// This would use the same logic as StorageProvisionerController
	// Simplified here for brevity
	uris := []string{}

	// Check annotations
	if datasetURI := workload.Annotations["quantum.io/dataset"]; datasetURI != "" {
		uris = append(uris, datasetURI)
	}

	return uris
}

func (w *AdmissionWebhook) extractAcceleratorRequirement(requirements *controllers.ResourceRequirements) *controllers.AcceleratorRequirement {
	if requirements.GPUCount > 0 {
		return &controllers.AcceleratorRequirement{
			Type:  requirements.GPUType,
			Count: requirements.GPUCount,
		}
	}
	if requirements.TPUCount > 0 {
		tpuVersion := "v4"
		if v := requirements.Annotations["quantum.io/tpu-version"]; v != "" {
			tpuVersion = v
		}
		return &controllers.AcceleratorRequirement{
			Type:  fmt.Sprintf("tpu-%s", tpuVersion),
			Count: requirements.TPUCount,
		}
	}
	if requirements.InferentiaCount > 0 {
		return &controllers.AcceleratorRequirement{
			Type:  "inferentia-inf2",
			Count: requirements.InferentiaCount,
		}
	}
	return nil
}

func (w *AdmissionWebhook) toStorageProvider(cloudStr string) storage.CloudProvider {
	switch cloudStr {
	case "aws":
		return storage.ProviderAWS
	case "gcp":
		return storage.ProviderGCP
	case "azure":
		return storage.ProviderAzure
	default:
		return storage.ProviderAWS
	}
}

func (w *AdmissionWebhook) toCloudProvider(cloudStr string) cloud.CloudProvider {
	switch cloudStr {
	case "aws":
		return cloud.ProviderAWS
	case "gcp":
		return cloud.ProviderGCP
	case "azure":
		return cloud.ProviderAzure
	default:
		return cloud.ProviderAWS
	}
}
