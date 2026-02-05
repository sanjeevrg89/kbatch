package cloud

import (
	"context"
	"fmt"
)

// CloudProvider represents the cloud platform
type CloudProvider string

const (
	ProviderAWS   CloudProvider = "aws"
	ProviderAzure CloudProvider = "azure"
	ProviderGCP   CloudProvider = "gcp"
)

// ClusterConfig represents the configuration for creating a Kubernetes cluster
type ClusterConfig struct {
	// Common fields
	Name          string        `json:"name"`
	Provider      CloudProvider `json:"provider"`
	Region        string        `json:"region"`
	KubernetesVersion string    `json:"kubernetesVersion"`

	// Node configuration
	NodePools     []NodePool    `json:"nodePools"`

	// Networking
	VPCConfig     *VPCConfig    `json:"vpcConfig,omitempty"`

	// Storage
	StorageConfig *StorageConfig `json:"storageConfig,omitempty"`

	// Tags/Labels
	Tags          map[string]string `json:"tags,omitempty"`

	// Provider-specific configuration
	AWS           *AWSConfig    `json:"aws,omitempty"`
	Azure         *AzureConfig  `json:"azure,omitempty"`
	GCP           *GCPConfig    `json:"gcp,omitempty"`
}

// NodePool represents a group of nodes with similar characteristics
type NodePool struct {
	Name         string            `json:"name"`
	InstanceType string            `json:"instanceType"` // Provider-specific
	MinNodes     int               `json:"minNodes"`
	MaxNodes     int               `json:"maxNodes"`
	GPUType      string            `json:"gpuType,omitempty"` // e.g., "nvidia-tesla-a100"
	GPUCount     int               `json:"gpuCount,omitempty"`
	DiskSize     int               `json:"diskSize"` // GB
	Labels       map[string]string `json:"labels,omitempty"`
	Taints       []Taint           `json:"taints,omitempty"`

	// Auto-scaling
	Autoscaling  bool              `json:"autoscaling"`
}

// Taint represents a Kubernetes node taint
type Taint struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Effect string `json:"effect"` // NoSchedule, PreferNoSchedule, NoExecute
}

// VPCConfig represents network configuration
type VPCConfig struct {
	CIDR            string   `json:"cidr"`
	PublicSubnets   []string `json:"publicSubnets,omitempty"`
	PrivateSubnets  []string `json:"privateSubnets,omitempty"`
	EnableNATGateway bool    `json:"enableNATGateway"`
}

// StorageConfig represents shared storage configuration
type StorageConfig struct {
	// High-performance parallel filesystem
	EnableParallelFS bool   `json:"enableParallelFS"`
	ParallelFSType   string `json:"parallelFSType"` // "fsx-lustre", "azure-netapp", "filestore"
	Capacity         int    `json:"capacity"` // GB
	Throughput       int    `json:"throughput"` // MB/s
}

// AWSConfig represents AWS-specific configuration
type AWSConfig struct {
	// EKS specific
	EndpointPrivateAccess bool     `json:"endpointPrivateAccess"`
	EndpointPublicAccess  bool     `json:"endpointPublicAccess"`

	// EFA (Elastic Fabric Adapter) for HPC
	EnableEFA             bool     `json:"enableEFA"`

	// FSx for Lustre
	FSxLustreConfig       *FSxLustreConfig `json:"fsxLustreConfig,omitempty"`

	// Karpenter for autoscaling
	EnableKarpenter       bool     `json:"enableKarpenter"`

	// Cost optimization
	EnableSpotInstances   bool     `json:"enableSpotInstances"`
	SpotPercentage        int      `json:"spotPercentage"` // 0-100
}

// FSxLustreConfig represents FSx for Lustre configuration
type FSxLustreConfig struct {
	DeploymentType       string `json:"deploymentType"` // SCRATCH_1, SCRATCH_2, PERSISTENT_1, PERSISTENT_2
	StorageCapacity      int    `json:"storageCapacity"` // GB
	PerUnitStorageThroughput int `json:"perUnitStorageThroughput"` // MB/s/TiB
	ImportPath           string `json:"importPath,omitempty"` // S3 bucket
	ExportPath           string `json:"exportPath,omitempty"` // S3 bucket
}

// AzureConfig represents Azure-specific configuration
type AzureConfig struct {
	// AKS specific
	NetworkPlugin         string `json:"networkPlugin"` // "azure" or "kubenet"
	NetworkPolicy         string `json:"networkPolicy"` // "azure" or "calico"

	// InfiniBand for HPC
	EnableInfiniBand      bool   `json:"enableInfiniBand"`

	// Azure NetApp Files
	NetAppConfig          *NetAppConfig `json:"netAppConfig,omitempty"`

	// Azure Spot VMs
	EnableSpotVMs         bool   `json:"enableSpotVMs"`
	SpotPercentage        int    `json:"spotPercentage"`

	// VMSS (Virtual Machine Scale Sets)
	EnableVMSS            bool   `json:"enableVMSS"`
}

// NetAppConfig represents Azure NetApp Files configuration
type NetAppConfig struct {
	ServiceLevel    string `json:"serviceLevel"` // Standard, Premium, Ultra
	CapacityTiB     int    `json:"capacityTiB"`
	ProtocolTypes   []string `json:"protocolTypes"` // NFSv3, NFSv4.1
}

// GCPConfig represents GCP-specific configuration
type GCPConfig struct {
	// GKE specific
	NetworkingMode        string `json:"networkingMode"` // VPC_NATIVE, ROUTES

	// GPUDirect for HPC
	EnableGPUDirect       bool   `json:"enableGPUDirect"`

	// Filestore for shared storage
	FilestoreConfig       *FilestoreConfig `json:"filestoreConfig,omitempty"`

	// Preemptible VMs
	EnablePreemptibleVMs  bool   `json:"enablePreemptibleVMs"`
	PreemptiblePercentage int    `json:"preemptiblePercentage"`

	// Compact placement for low latency
	EnableCompactPlacement bool  `json:"enableCompactPlacement"`
}

// FilestoreConfig represents GCP Filestore configuration
type FilestoreConfig struct {
	Tier         string `json:"tier"` // BASIC_HDD, BASIC_SSD, HIGH_SCALE_SSD, ENTERPRISE
	CapacityGB   int    `json:"capacityGB"`
	FileShareName string `json:"fileShareName"`
}

// ClusterStatus represents the current state of a cluster
type ClusterStatus struct {
	Phase             string `json:"phase"` // Creating, Active, Deleting, Failed
	Ready             bool   `json:"ready"`
	Endpoint          string `json:"endpoint,omitempty"`
	KubeConfig        string `json:"kubeConfig,omitempty"`
	NodeCount         int    `json:"nodeCount"`
	ErrorMessage      string `json:"errorMessage,omitempty"`
	KubernetesVersion string `json:"kubernetesVersion,omitempty"`
	PlatformVersion   string `json:"platformVersion,omitempty"`
	CreatedAt         string `json:"createdAt,omitempty"`
}

// DeprecatedError is returned when a method is deprecated
type DeprecatedError struct {
	Method        string
	Message       string
	Documentation string
}

func (e *DeprecatedError) Error() string {
	if e.Documentation != "" {
		return fmt.Sprintf("%s is deprecated: %s\nSee: %s", e.Method, e.Message, e.Documentation)
	}
	return fmt.Sprintf("%s is deprecated: %s", e.Method, e.Message)
}

// ClusterNotFoundError is returned when a cluster doesn't exist
type ClusterNotFoundError struct {
	ClusterName string
	Provider    CloudProvider
	Region      string
}

func (e *ClusterNotFoundError) Error() string {
	return fmt.Sprintf("cluster '%s' not found in %s region %s", e.ClusterName, e.Provider, e.Region)
}

// NotImplementedError is returned when a feature is not yet implemented
type NotImplementedError struct {
	Method  string
	Message string
}

func (e *NotImplementedError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s: %s", e.Method, e.Message)
	}
	return fmt.Sprintf("%s is not implemented", e.Method)
}

// ClusterProvider is the interface for cloud-specific cluster operations
type ClusterProvider interface {
	// Cluster lifecycle
	CreateCluster(ctx context.Context, config *ClusterConfig) error
	DeleteCluster(ctx context.Context, name string) error
	GetClusterStatus(ctx context.Context, name string) (*ClusterStatus, error)
	GetKubeConfig(ctx context.Context, name string) (string, error)

	// Node management
	ScaleNodePool(ctx context.Context, clusterName, poolName string, nodeCount int) error

	// Storage
	CreateParallelFS(ctx context.Context, config *StorageConfig) error
	DeleteParallelFS(ctx context.Context, name string) error

	// Network optimization (EFA, InfiniBand, GPUDirect)
	EnableHighPerformanceNetwork(ctx context.Context, clusterName string) error

	// Cost optimization
	GetClusterCost(ctx context.Context, clusterName string) (*ClusterCost, error)
}

// ClusterCost represents cost information for a cluster
type ClusterCost struct {
	TotalCostUSD     float64           `json:"totalCostUSD"`
	ComputeCostUSD   float64           `json:"computeCostUSD"`
	StorageCostUSD   float64           `json:"storageCostUSD"`
	NetworkCostUSD   float64           `json:"networkCostUSD"`
	CostByWorkload   map[string]float64 `json:"costByWorkload,omitempty"`
	Period           string            `json:"period"` // "hourly", "daily", "monthly"
}

// OperatorConfig represents the configuration for installing K8s operators
type OperatorConfig struct {
	// Core operators
	InstallKueue              bool   `json:"installKueue"`
	InstallKarpenter          bool   `json:"installKarpenter"` // AWS-only
	InstallClusterAutoscaler  bool   `json:"installClusterAutoscaler"` // Azure/GCP

	// Training operators
	InstallTrainingOperator   bool   `json:"installTrainingOperator"`
	InstallMPIOperator        bool   `json:"installMPIOperator"`
	InstallKubeRay            bool   `json:"installKubeRay"`
	InstallDaskOperator       bool   `json:"installDaskOperator"`
	InstallSparkOperator      bool   `json:"installSparkOperator"`

	// Inference operators
	InstallKServe             bool   `json:"installKServe"`

	// GPU support
	InstallNvidiaDevicePlugin bool   `json:"installNvidiaDevicePlugin"`
	InstallEFADevicePlugin    bool   `json:"installEFADevicePlugin"` // AWS-only

	// Monitoring
	InstallPrometheus         bool   `json:"installPrometheus"`
	InstallGrafana            bool   `json:"installGrafana"`

	// Networking
	InstallIstio              bool   `json:"installIstio"`
	InstallCilium             bool   `json:"installCilium"`
}

// GetDefaultOperatorConfig returns recommended operator configuration
func GetDefaultOperatorConfig(provider CloudProvider) *OperatorConfig {
	config := &OperatorConfig{
		// Core (all clouds)
		InstallKueue:             true,
		InstallTrainingOperator:  true,
		InstallMPIOperator:       true,
		InstallKubeRay:           true,
		InstallDaskOperator:      true,
		InstallSparkOperator:     true,
		InstallKServe:            true,
		InstallNvidiaDevicePlugin: true,
		InstallPrometheus:        true,
		InstallGrafana:           true,
	}

	switch provider {
	case ProviderAWS:
		config.InstallKarpenter = true
		config.InstallEFADevicePlugin = true
		config.InstallCilium = true
	case ProviderAzure:
		config.InstallClusterAutoscaler = true
		config.InstallCilium = true
	case ProviderGCP:
		config.InstallClusterAutoscaler = true
		config.InstallIstio = true
	}

	return config
}
