// Package autoscaling provides KEDA (Kubernetes Event-Driven Autoscaling) support.
// KEDA enables scale-to-zero, queue-based scaling, and custom metrics scaling
// for inference workloads on Kubernetes.
package autoscaling

import (
	"context"
	"fmt"
	"time"
)

// =============================================================================
// KEDA Types - Kubernetes Event-Driven Autoscaling
// =============================================================================

// KEDAScaledObject represents a KEDA ScaledObject resource
// Enables event-driven autoscaling for Deployments, StatefulSets, or Custom Resources
type KEDAScaledObject struct {
	Name             string                 `json:"name"`
	Namespace        string                 `json:"namespace"`
	TargetRef        ScaleTargetRef         `json:"scaleTargetRef"`
	MinReplicaCount  *int32                 `json:"minReplicaCount,omitempty"` // nil = scale to zero
	MaxReplicaCount  int32                  `json:"maxReplicaCount"`
	CooldownPeriod   int32                  `json:"cooldownPeriod,omitempty"`   // seconds before scale down
	PollingInterval  int32                  `json:"pollingInterval,omitempty"`  // seconds between metric checks
	IdleReplicaCount *int32                 `json:"idleReplicaCount,omitempty"` // replicas when idle
	Triggers         []ScaleTrigger         `json:"triggers"`
	Advanced         *AdvancedConfig        `json:"advanced,omitempty"`
	Fallback         *FallbackConfig        `json:"fallback,omitempty"`
}

// ScaleTargetRef identifies the target resource to scale
type ScaleTargetRef struct {
	APIVersion string `json:"apiVersion,omitempty"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
}

// ScaleTrigger defines a scaling trigger (metric source)
type ScaleTrigger struct {
	Type       TriggerType       `json:"type"`
	Name       string            `json:"name,omitempty"`
	Metadata   map[string]string `json:"metadata"`
	AuthRef    *AuthRef          `json:"authenticationRef,omitempty"`
	MetricType MetricTargetType  `json:"metricType,omitempty"`
}

// TriggerType defines the type of KEDA trigger
type TriggerType string

const (
	// Queue-based triggers
	TriggerPrometheus        TriggerType = "prometheus"
	TriggerKafka             TriggerType = "kafka"
	TriggerRabbitMQ          TriggerType = "rabbitmq"
	TriggerRedis             TriggerType = "redis"
	TriggerAWSSQS            TriggerType = "aws-sqs-queue"
	TriggerGCPPubSub         TriggerType = "gcp-pubsub"
	TriggerAzureServiceBus   TriggerType = "azure-servicebus"

	// HTTP-based triggers
	TriggerHTTP              TriggerType = "http"
	TriggerMetricsAPI        TriggerType = "metrics-api"

	// Cloud-specific triggers
	TriggerAWSCloudWatch     TriggerType = "aws-cloudwatch"
	TriggerGCPStackdriver    TriggerType = "gcp-stackdriver"
	TriggerAzureMonitor      TriggerType = "azure-monitor"
	TriggerDatadog           TriggerType = "datadog"
	TriggerNewRelic          TriggerType = "new-relic"

	// Custom triggers
	TriggerCPU               TriggerType = "cpu"
	TriggerMemory            TriggerType = "memory"
	TriggerCron              TriggerType = "cron"
	TriggerExternal          TriggerType = "external"
	TriggerExternalPush      TriggerType = "external-push"

	// GPU-specific (custom)
	TriggerGPUUtilization    TriggerType = "gpu-utilization"
	TriggerInferenceLatency  TriggerType = "inference-latency"
	TriggerInferenceQueueDepth TriggerType = "inference-queue"
)

// MetricTargetType defines how the metric threshold is evaluated
type MetricTargetType string

const (
	MetricAverageValue MetricTargetType = "AverageValue"
	MetricUtilization  MetricTargetType = "Utilization"
	MetricValue        MetricTargetType = "Value"
)

// AuthRef references a TriggerAuthentication
type AuthRef struct {
	Name string `json:"name"`
	Kind string `json:"kind,omitempty"` // TriggerAuthentication or ClusterTriggerAuthentication
}

// AdvancedConfig provides advanced scaling options
type AdvancedConfig struct {
	RestoreToOriginalReplicaCount bool                   `json:"restoreToOriginalReplicaCount,omitempty"`
	HorizontalPodAutoscalerConfig *HPAConfig             `json:"horizontalPodAutoscalerConfig,omitempty"`
	ScalingModifiers              *ScalingModifiers      `json:"scalingModifiers,omitempty"`
}

// HPAConfig provides HPA-compatible settings
type HPAConfig struct {
	Name     string            `json:"name,omitempty"`
	Behavior *HPAScalingBehavior `json:"behavior,omitempty"`
}

// HPAScalingBehavior configures HPA scaling behavior
type HPAScalingBehavior struct {
	ScaleDown *HPAScalingRules `json:"scaleDown,omitempty"`
	ScaleUp   *HPAScalingRules `json:"scaleUp,omitempty"`
}

// HPAScalingRules defines scaling policy rules
type HPAScalingRules struct {
	StabilizationWindowSeconds *int32       `json:"stabilizationWindowSeconds,omitempty"`
	SelectPolicy               string       `json:"selectPolicy,omitempty"` // Max, Min, Disabled
	Policies                   []HPAPolicy  `json:"policies,omitempty"`
}

// HPAPolicy defines a single scaling policy
type HPAPolicy struct {
	Type          string `json:"type"`          // Pods or Percent
	Value         int32  `json:"value"`
	PeriodSeconds int32  `json:"periodSeconds"`
}

// ScalingModifiers provides formula-based scaling
type ScalingModifiers struct {
	Formula   string `json:"formula,omitempty"`   // Mathematical formula
	Target    string `json:"target,omitempty"`    // Target metric name
	ActivationTarget string `json:"activationTarget,omitempty"`
}

// FallbackConfig provides fallback behavior when metrics are unavailable
type FallbackConfig struct {
	FailureThreshold int32 `json:"failureThreshold"`
	Replicas         int32 `json:"replicas"`
}

// =============================================================================
// KEDA Trigger Authentication
// =============================================================================

// TriggerAuthentication provides credentials for KEDA triggers
type TriggerAuthentication struct {
	Name        string           `json:"name"`
	Namespace   string           `json:"namespace"`
	SecretRefs  []SecretRef      `json:"secretTargetRef,omitempty"`
	EnvRefs     []EnvRef         `json:"env,omitempty"`
	PodIdentity *PodIdentityAuth `json:"podIdentity,omitempty"`
	HashiVault  *HashiVaultAuth  `json:"hashiCorpVault,omitempty"`
	AWSAuth     *AWSAuth         `json:"awsSecretManager,omitempty"`
	AzureAuth   *AzureKeyVault   `json:"azureKeyVault,omitempty"`
	GCPAuth     *GCPSecretManager `json:"gcpSecretManager,omitempty"`
}

// SecretRef references a Kubernetes secret
type SecretRef struct {
	Parameter string `json:"parameter"`
	Name      string `json:"name"`
	Key       string `json:"key"`
}

// EnvRef references an environment variable
type EnvRef struct {
	Parameter string `json:"parameter"`
	Name      string `json:"name"`
	ContainerName string `json:"containerName,omitempty"`
}

// PodIdentityAuth for cloud provider managed identities
type PodIdentityAuth struct {
	Provider         string `json:"provider"` // azure, aws, gcp
	IdentityID       string `json:"identityId,omitempty"`
	IdentityOwner    string `json:"identityOwner,omitempty"`
	RoleArn          string `json:"roleArn,omitempty"` // AWS
}

// HashiVaultAuth for HashiCorp Vault
type HashiVaultAuth struct {
	Address      string          `json:"address"`
	Authentication string        `json:"authentication"` // token, kubernetes
	Role         string          `json:"role,omitempty"`
	Mount        string          `json:"mount,omitempty"`
	Secrets      []VaultSecret   `json:"secrets"`
}

// VaultSecret defines a secret in HashiCorp Vault
type VaultSecret struct {
	Parameter string `json:"parameter"`
	Path      string `json:"path"`
	Key       string `json:"key"`
}

// AWSAuth for AWS Secrets Manager
type AWSAuth struct {
	Region  string           `json:"region"`
	Secrets []AWSSecret      `json:"secrets"`
}

// AWSSecret defines a secret in AWS Secrets Manager
type AWSSecret struct {
	Parameter string `json:"parameter"`
	Name      string `json:"name"`
	Key       string `json:"key,omitempty"`
}

// AzureKeyVault for Azure Key Vault
type AzureKeyVault struct {
	VaultURI string        `json:"vaultUri"`
	Secrets  []AzureSecret `json:"secrets"`
	Cloud    *AzureCloud   `json:"cloud,omitempty"`
}

// AzureSecret defines a secret in Azure Key Vault
type AzureSecret struct {
	Parameter string `json:"parameter"`
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
}

// AzureCloud specifies Azure environment
type AzureCloud struct {
	Type             string `json:"type,omitempty"` // AzurePublicCloud, AzureUSGovernmentCloud, etc.
	KeyVaultResource string `json:"keyVaultResourceURL,omitempty"`
	ActiveDirectoryEndpoint string `json:"activeDirectoryEndpoint,omitempty"`
}

// GCPSecretManager for GCP Secret Manager
type GCPSecretManager struct {
	Secrets []GCPSecret `json:"secrets"`
}

// GCPSecret defines a secret in GCP Secret Manager
type GCPSecret struct {
	Parameter string `json:"parameter"`
	ID        string `json:"id"`
	Version   string `json:"version,omitempty"`
}

// =============================================================================
// KEDA Manager - Creates and Manages ScaledObjects
// =============================================================================

// KEDAManager manages KEDA ScaledObjects for inference workloads
type KEDAManager struct {
	namespace    string
	defaultMin   *int32
	defaultMax   int32
	cooldownSec  int32
	pollInterval int32
}

// KEDAConfig configures the KEDA manager
type KEDAConfig struct {
	Namespace       string `json:"namespace"`
	DefaultMin      *int32 `json:"defaultMin,omitempty"` // nil = scale to zero
	DefaultMax      int32  `json:"defaultMax"`
	CooldownSeconds int32  `json:"cooldownSeconds"`
	PollInterval    int32  `json:"pollInterval"`
}

// NewKEDAManager creates a new KEDA manager
func NewKEDAManager(config *KEDAConfig) *KEDAManager {
	if config == nil {
		config = &KEDAConfig{
			Namespace:       "default",
			DefaultMax:      10,
			CooldownSeconds: 300,  // 5 minutes
			PollInterval:    30,   // 30 seconds
		}
	}

	return &KEDAManager{
		namespace:    config.Namespace,
		defaultMin:   config.DefaultMin, // nil = scale to zero
		defaultMax:   config.DefaultMax,
		cooldownSec:  config.CooldownSeconds,
		pollInterval: config.PollInterval,
	}
}

// =============================================================================
// Inference-Specific KEDA Configurations
// =============================================================================

// InferenceScalingConfig provides inference-specific scaling configuration
type InferenceScalingConfig struct {
	// Target deployment/service
	DeploymentName string `json:"deploymentName"`
	Namespace      string `json:"namespace"`

	// Scaling limits
	MinReplicas *int32 `json:"minReplicas,omitempty"` // nil = scale to zero
	MaxReplicas int32  `json:"maxReplicas"`

	// Scaling triggers (priority order)
	ScaleOnQueueDepth    bool    `json:"scaleOnQueueDepth"`
	QueueDepthThreshold  int     `json:"queueDepthThreshold"`

	ScaleOnLatency       bool    `json:"scaleOnLatency"`
	LatencyThresholdMs   int     `json:"latencyThresholdMs"`

	ScaleOnGPUUtilization bool   `json:"scaleOnGpuUtilization"`
	GPUUtilizationTarget  int    `json:"gpuUtilizationTarget"` // percentage

	ScaleOnHTTPRequests  bool    `json:"scaleOnHttpRequests"`
	HTTPRequestsTarget   int     `json:"httpRequestsTarget"` // requests per second

	// Scale to zero configuration
	EnableScaleToZero    bool    `json:"enableScaleToZero"`
	ScaleToZeroGracePeriod time.Duration `json:"scaleToZeroGracePeriod"`

	// Metrics source
	PrometheusURL        string `json:"prometheusUrl,omitempty"`
	MetricsEndpoint      string `json:"metricsEndpoint,omitempty"`
}

// CreateInferenceScaledObject creates a KEDA ScaledObject for an inference deployment
func (km *KEDAManager) CreateInferenceScaledObject(ctx context.Context, config *InferenceScalingConfig) (*KEDAScaledObject, error) {
	if config.DeploymentName == "" {
		return nil, fmt.Errorf("deployment name is required")
	}

	namespace := config.Namespace
	if namespace == "" {
		namespace = km.namespace
	}

	so := &KEDAScaledObject{
		Name:      fmt.Sprintf("%s-scaler", config.DeploymentName),
		Namespace: namespace,
		TargetRef: ScaleTargetRef{
			APIVersion: "apps/v1",
			Kind:       "Deployment",
			Name:       config.DeploymentName,
		},
		MinReplicaCount: config.MinReplicas, // nil = scale to zero
		MaxReplicaCount: config.MaxReplicas,
		CooldownPeriod:  km.cooldownSec,
		PollingInterval: km.pollInterval,
		Triggers:        make([]ScaleTrigger, 0),
	}

	// Enable scale to zero
	if config.EnableScaleToZero {
		so.MinReplicaCount = nil // nil enables scale to zero
		zero := int32(0)
		so.IdleReplicaCount = &zero
	}

	// Add triggers based on configuration

	// 1. Queue depth trigger (most important for inference)
	if config.ScaleOnQueueDepth {
		so.Triggers = append(so.Triggers, ScaleTrigger{
			Type: TriggerPrometheus,
			Name: "queue-depth",
			Metadata: map[string]string{
				"serverAddress": config.PrometheusURL,
				"metricName":    "inference_queue_depth",
				"query":         fmt.Sprintf(`sum(inference_queue_depth{deployment="%s"})`, config.DeploymentName),
				"threshold":     fmt.Sprintf("%d", config.QueueDepthThreshold),
			},
			MetricType: MetricAverageValue,
		})
	}

	// 2. Latency trigger (scale up when latency exceeds threshold)
	if config.ScaleOnLatency {
		so.Triggers = append(so.Triggers, ScaleTrigger{
			Type: TriggerPrometheus,
			Name: "latency",
			Metadata: map[string]string{
				"serverAddress": config.PrometheusURL,
				"metricName":    "inference_latency_p99",
				"query":         fmt.Sprintf(`histogram_quantile(0.99, sum(rate(inference_request_duration_seconds_bucket{deployment="%s"}[1m])) by (le))`, config.DeploymentName),
				"threshold":     fmt.Sprintf("%d", config.LatencyThresholdMs),
			},
			MetricType: MetricAverageValue,
		})
	}

	// 3. GPU utilization trigger
	if config.ScaleOnGPUUtilization {
		so.Triggers = append(so.Triggers, ScaleTrigger{
			Type: TriggerPrometheus,
			Name: "gpu-utilization",
			Metadata: map[string]string{
				"serverAddress": config.PrometheusURL,
				"metricName":    "dcgm_gpu_utilization",
				"query":         fmt.Sprintf(`avg(DCGM_FI_DEV_GPU_UTIL{pod=~"%s-.*"})`, config.DeploymentName),
				"threshold":     fmt.Sprintf("%d", config.GPUUtilizationTarget),
			},
			MetricType: MetricUtilization,
		})
	}

	// 4. HTTP requests trigger (for HTTP-based inference endpoints)
	if config.ScaleOnHTTPRequests {
		so.Triggers = append(so.Triggers, ScaleTrigger{
			Type: TriggerHTTP,
			Name: "http-requests",
			Metadata: map[string]string{
				"scalingMetric": "requestRate",
				"targetValue":   fmt.Sprintf("%d", config.HTTPRequestsTarget),
			},
		})
	}

	// Add advanced HPA behavior for gradual scaling
	so.Advanced = &AdvancedConfig{
		HorizontalPodAutoscalerConfig: &HPAConfig{
			Behavior: &HPAScalingBehavior{
				ScaleDown: &HPAScalingRules{
					StabilizationWindowSeconds: int32Ptr(300), // 5 min stabilization
					SelectPolicy:               "Max",
					Policies: []HPAPolicy{
						{Type: "Percent", Value: 10, PeriodSeconds: 60},  // Max 10% per minute
						{Type: "Pods", Value: 1, PeriodSeconds: 60},     // Or 1 pod per minute
					},
				},
				ScaleUp: &HPAScalingRules{
					StabilizationWindowSeconds: int32Ptr(0), // Scale up immediately
					SelectPolicy:               "Max",
					Policies: []HPAPolicy{
						{Type: "Percent", Value: 100, PeriodSeconds: 15}, // Double every 15s
						{Type: "Pods", Value: 4, PeriodSeconds: 15},     // Or 4 pods per 15s
					},
				},
			},
		},
	}

	// Add fallback configuration
	so.Fallback = &FallbackConfig{
		FailureThreshold: 3,
		Replicas:         1, // Keep 1 replica if metrics fail
	}

	return so, nil
}

// =============================================================================
// vLLM-Specific KEDA Configuration
// =============================================================================

// VLLMScalingConfig provides vLLM-specific scaling settings
type VLLMScalingConfig struct {
	DeploymentName      string `json:"deploymentName"`
	Namespace           string `json:"namespace"`
	MinReplicas         *int32 `json:"minReplicas,omitempty"`
	MaxReplicas         int32  `json:"maxReplicas"`
	EnableScaleToZero   bool   `json:"enableScaleToZero"`

	// vLLM-specific metrics
	KVCacheUtilizationTarget int `json:"kvCacheUtilizationTarget"` // percentage
	PendingRequestsThreshold int `json:"pendingRequestsThreshold"`
	GPUMemoryTarget          int `json:"gpuMemoryTarget"` // percentage

	PrometheusURL string `json:"prometheusUrl"`
}

// CreateVLLMScaledObject creates a KEDA ScaledObject optimized for vLLM
func (km *KEDAManager) CreateVLLMScaledObject(ctx context.Context, config *VLLMScalingConfig) (*KEDAScaledObject, error) {
	namespace := config.Namespace
	if namespace == "" {
		namespace = km.namespace
	}

	so := &KEDAScaledObject{
		Name:      fmt.Sprintf("%s-vllm-scaler", config.DeploymentName),
		Namespace: namespace,
		TargetRef: ScaleTargetRef{
			APIVersion: "apps/v1",
			Kind:       "Deployment",
			Name:       config.DeploymentName,
		},
		MinReplicaCount: config.MinReplicas,
		MaxReplicaCount: config.MaxReplicas,
		CooldownPeriod:  km.cooldownSec,
		PollingInterval: 15, // More aggressive polling for inference
		Triggers:        make([]ScaleTrigger, 0),
	}

	if config.EnableScaleToZero {
		so.MinReplicaCount = nil
		zero := int32(0)
		so.IdleReplicaCount = &zero
	}

	// vLLM-specific metrics

	// 1. KV Cache utilization - scale when cache is filling up
	so.Triggers = append(so.Triggers, ScaleTrigger{
		Type: TriggerPrometheus,
		Name: "kv-cache-utilization",
		Metadata: map[string]string{
			"serverAddress": config.PrometheusURL,
			"metricName":    "vllm_kv_cache_usage_percent",
			"query":         fmt.Sprintf(`avg(vllm_kv_cache_usage_percent{deployment="%s"})`, config.DeploymentName),
			"threshold":     fmt.Sprintf("%d", config.KVCacheUtilizationTarget),
		},
		MetricType: MetricUtilization,
	})

	// 2. Pending requests - scale when requests are queuing
	so.Triggers = append(so.Triggers, ScaleTrigger{
		Type: TriggerPrometheus,
		Name: "pending-requests",
		Metadata: map[string]string{
			"serverAddress": config.PrometheusURL,
			"metricName":    "vllm_pending_requests",
			"query":         fmt.Sprintf(`sum(vllm_num_requests_waiting{deployment="%s"})`, config.DeploymentName),
			"threshold":     fmt.Sprintf("%d", config.PendingRequestsThreshold),
		},
		MetricType: MetricAverageValue,
	})

	// 3. GPU memory utilization - scale before OOM
	so.Triggers = append(so.Triggers, ScaleTrigger{
		Type: TriggerPrometheus,
		Name: "gpu-memory",
		Metadata: map[string]string{
			"serverAddress": config.PrometheusURL,
			"metricName":    "vllm_gpu_memory_usage_percent",
			"query":         fmt.Sprintf(`avg(vllm_gpu_memory_usage_percent{deployment="%s"})`, config.DeploymentName),
			"threshold":     fmt.Sprintf("%d", config.GPUMemoryTarget),
		},
		MetricType: MetricUtilization,
	})

	// 4. Time to first token (TTFT) - latency-sensitive scaling
	so.Triggers = append(so.Triggers, ScaleTrigger{
		Type: TriggerPrometheus,
		Name: "ttft-latency",
		Metadata: map[string]string{
			"serverAddress": config.PrometheusURL,
			"metricName":    "vllm_time_to_first_token_seconds",
			"query":         fmt.Sprintf(`histogram_quantile(0.95, sum(rate(vllm_time_to_first_token_seconds_bucket{deployment="%s"}[1m])) by (le))`, config.DeploymentName),
			"threshold":     "2", // Scale if p95 TTFT > 2 seconds
		},
		MetricType: MetricAverageValue,
	})

	return so, nil
}

// =============================================================================
// Triton Inference Server KEDA Configuration
// =============================================================================

// TritonScalingConfig provides Triton-specific scaling settings
type TritonScalingConfig struct {
	DeploymentName       string `json:"deploymentName"`
	Namespace            string `json:"namespace"`
	MinReplicas          *int32 `json:"minReplicas,omitempty"`
	MaxReplicas          int32  `json:"maxReplicas"`
	EnableScaleToZero    bool   `json:"enableScaleToZero"`

	// Triton-specific metrics
	InferenceQueueTarget int `json:"inferenceQueueTarget"`
	GPUPowerTarget       int `json:"gpuPowerTarget"` // watts
	ModelLatencyTarget   int `json:"modelLatencyTarget"` // ms

	PrometheusURL string `json:"prometheusUrl"`
	ModelName     string `json:"modelName"`
}

// CreateTritonScaledObject creates a KEDA ScaledObject for Triton
func (km *KEDAManager) CreateTritonScaledObject(ctx context.Context, config *TritonScalingConfig) (*KEDAScaledObject, error) {
	namespace := config.Namespace
	if namespace == "" {
		namespace = km.namespace
	}

	so := &KEDAScaledObject{
		Name:      fmt.Sprintf("%s-triton-scaler", config.DeploymentName),
		Namespace: namespace,
		TargetRef: ScaleTargetRef{
			APIVersion: "apps/v1",
			Kind:       "Deployment",
			Name:       config.DeploymentName,
		},
		MinReplicaCount: config.MinReplicas,
		MaxReplicaCount: config.MaxReplicas,
		CooldownPeriod:  km.cooldownSec,
		PollingInterval: 15,
		Triggers:        make([]ScaleTrigger, 0),
	}

	if config.EnableScaleToZero {
		so.MinReplicaCount = nil
	}

	// Triton-specific metrics

	// 1. Inference queue time - scale when requests are waiting
	so.Triggers = append(so.Triggers, ScaleTrigger{
		Type: TriggerPrometheus,
		Name: "inference-queue",
		Metadata: map[string]string{
			"serverAddress": config.PrometheusURL,
			"metricName":    "nv_inference_queue_duration_us",
			"query":         fmt.Sprintf(`avg(nv_inference_queue_duration_us{model="%s"})`, config.ModelName),
			"threshold":     fmt.Sprintf("%d", config.InferenceQueueTarget*1000), // Convert ms to us
		},
		MetricType: MetricAverageValue,
	})

	// 2. Inference count per second - scale on throughput
	so.Triggers = append(so.Triggers, ScaleTrigger{
		Type: TriggerPrometheus,
		Name: "inference-rate",
		Metadata: map[string]string{
			"serverAddress": config.PrometheusURL,
			"metricName":    "nv_inference_count",
			"query":         fmt.Sprintf(`sum(rate(nv_inference_count{model="%s"}[1m]))`, config.ModelName),
			"threshold":     "100", // Scale if > 100 inferences/second
		},
		MetricType: MetricAverageValue,
	})

	// 3. GPU power utilization
	so.Triggers = append(so.Triggers, ScaleTrigger{
		Type: TriggerPrometheus,
		Name: "gpu-power",
		Metadata: map[string]string{
			"serverAddress": config.PrometheusURL,
			"metricName":    "DCGM_FI_DEV_POWER_USAGE",
			"query":         fmt.Sprintf(`avg(DCGM_FI_DEV_POWER_USAGE{pod=~"%s-.*"})`, config.DeploymentName),
			"threshold":     fmt.Sprintf("%d", config.GPUPowerTarget),
		},
		MetricType: MetricAverageValue,
	})

	return so, nil
}

// =============================================================================
// Cron-Based Scheduled Scaling
// =============================================================================

// ScheduledScalingConfig provides time-based scaling
type ScheduledScalingConfig struct {
	DeploymentName string            `json:"deploymentName"`
	Namespace      string            `json:"namespace"`
	Schedules      []ScalingSchedule `json:"schedules"`
}

// ScalingSchedule defines a scheduled scaling action
type ScalingSchedule struct {
	Name            string `json:"name"`
	Cron            string `json:"cron"` // Cron expression (e.g., "0 8 * * 1-5" for 8am weekdays)
	Timezone        string `json:"timezone"`
	DesiredReplicas int32  `json:"desiredReplicas"`
}

// CreateScheduledScaledObject creates a KEDA ScaledObject with cron-based triggers
func (km *KEDAManager) CreateScheduledScaledObject(ctx context.Context, config *ScheduledScalingConfig) (*KEDAScaledObject, error) {
	namespace := config.Namespace
	if namespace == "" {
		namespace = km.namespace
	}

	so := &KEDAScaledObject{
		Name:      fmt.Sprintf("%s-scheduled-scaler", config.DeploymentName),
		Namespace: namespace,
		TargetRef: ScaleTargetRef{
			APIVersion: "apps/v1",
			Kind:       "Deployment",
			Name:       config.DeploymentName,
		},
		MinReplicaCount: int32Ptr(0),
		MaxReplicaCount: 100, // High max, controlled by schedules
		Triggers:        make([]ScaleTrigger, 0),
	}

	// Add cron triggers for each schedule
	for _, schedule := range config.Schedules {
		so.Triggers = append(so.Triggers, ScaleTrigger{
			Type: TriggerCron,
			Name: schedule.Name,
			Metadata: map[string]string{
				"timezone":        schedule.Timezone,
				"start":           schedule.Cron,
				"end":             schedule.Cron, // Same as start for point-in-time scaling
				"desiredReplicas": fmt.Sprintf("%d", schedule.DesiredReplicas),
			},
		})
	}

	return so, nil
}

// =============================================================================
// Generate K8s YAML from ScaledObject
// =============================================================================

// ToYAML converts a KEDAScaledObject to K8s YAML
func (so *KEDAScaledObject) ToYAML() string {
	triggers := ""
	for _, t := range so.Triggers {
		metadata := ""
		for k, v := range t.Metadata {
			metadata += fmt.Sprintf("        %s: \"%s\"\n", k, v)
		}
		triggers += fmt.Sprintf(`  - type: %s
    name: %s
    metadata:
%s`, t.Type, t.Name, metadata)
	}

	minReplicas := ""
	if so.MinReplicaCount != nil {
		minReplicas = fmt.Sprintf("  minReplicaCount: %d\n", *so.MinReplicaCount)
	}

	yaml := fmt.Sprintf(`apiVersion: keda.sh/v1alpha1
kind: ScaledObject
metadata:
  name: %s
  namespace: %s
spec:
  scaleTargetRef:
    apiVersion: %s
    kind: %s
    name: %s
%s  maxReplicaCount: %d
  cooldownPeriod: %d
  pollingInterval: %d
  triggers:
%s`,
		so.Name,
		so.Namespace,
		so.TargetRef.APIVersion,
		so.TargetRef.Kind,
		so.TargetRef.Name,
		minReplicas,
		so.MaxReplicaCount,
		so.CooldownPeriod,
		so.PollingInterval,
		triggers,
	)

	return yaml
}

// =============================================================================
// Helper Functions
// =============================================================================

func int32Ptr(i int32) *int32 {
	return &i
}
