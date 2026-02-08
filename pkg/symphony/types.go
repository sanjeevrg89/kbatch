package symphony

import (
	"encoding/xml"
	"fmt"
	"time"

	"go.uber.org/zap"
)

// SymphonyApplication represents a parsed IBM Symphony application profile.
// This is the internal representation after parsing XML application profiles.
type SymphonyApplication struct {
	// XMLName is the root element name
	XMLName xml.Name `xml:"application"`
	// Name is the application name
	Name string `xml:"name,attr"`
	// Version is the application version
	Version string `xml:"version,attr,omitempty"`
	// Consumer is the EGO consumer name for this application
	Consumer string `xml:"consumer,attr"`
	// Description of the application
	Description string `xml:"description,omitempty"`
	// Services defined in this application
	Services []Service `xml:"service"`
	// Resources allocation requirements
	Resources ResourceAllocation `xml:"resources"`
	// SSMConfig contains Session Manager configuration
	SSMConfig SessionManagerConfig `xml:"sessionManager"`
	// SIMConfig contains Service Instance Manager configuration
	SIMConfig ServiceInstanceConfig `xml:"serviceInstanceManager"`
	// SOAM contains SOAM-specific settings
	SOAM SOAMConfig `xml:"soam"`
	// Scheduling policies for the application
	Scheduling SchedulingPolicy `xml:"scheduling"`
	// HighAvailability settings
	HighAvailability HAConfig `xml:"highAvailability,omitempty"`
}

// Service represents a service definition in Symphony.
type Service struct {
	// XMLName is the service element name
	XMLName xml.Name `xml:"service"`
	// Name is the service name
	Name string `xml:"name,attr"`
	// Version is the service version
	Version string `xml:"version,attr,omitempty"`
	// Description of the service
	Description string `xml:"description,omitempty"`
	// Executable is the service binary/script path
	Executable string `xml:"executable"`
	// Working directory for the service
	WorkingDir string `xml:"workingDir,omitempty"`
	// Environment variables for the service
	Environment []EnvVar `xml:"environment>variable"`
	// Resources required by this service
	Resources ServiceResources `xml:"resources"`
	// Instances defines the number of service instances
	Instances InstanceConfig `xml:"instances"`
	// Input/Output specifications
	InputOutput IOConfig `xml:"inputOutput,omitempty"`
	// Service container type (sync, async, etc.)
	ContainerType string `xml:"containerType,attr,omitempty"`
	// Dependency services
	Dependencies []string `xml:"dependsOn>service"`
}

// EnvVar represents an environment variable.
type EnvVar struct {
	// Name of the environment variable
	Name string `xml:"name,attr"`
	// Value of the environment variable
	Value string `xml:"value,attr"`
}

// ServiceResources defines resource requirements for a service.
type ServiceResources struct {
	// MinMemory is minimum memory in MB
	MinMemory int `xml:"minMemory,omitempty"`
	// MaxMemory is maximum memory in MB
	MaxMemory int `xml:"maxMemory,omitempty"`
	// MinCPU is minimum CPU units (100 = 1 CPU)
	MinCPU int `xml:"minCPU,omitempty"`
	// MaxCPU is maximum CPU units
	MaxCPU int `xml:"maxCPU,omitempty"`
	// MinSlots is minimum resource slots required
	MinSlots int `xml:"minSlots,omitempty"`
	// MaxSlots is maximum resource slots allowed
	MaxSlots int `xml:"maxSlots,omitempty"`
	// CustomResources for GPU/FPGA/etc
	CustomResources []CustomResource `xml:"customResource"`
}

// CustomResource represents specialized resources like GPUs.
type CustomResource struct {
	// Type of resource (e.g., "GPU", "FPGA")
	Type string `xml:"type,attr"`
	// Vendor (e.g., "NVIDIA", "AMD")
	Vendor string `xml:"vendor,attr,omitempty"`
	// Count of resources required
	Count int `xml:"count,attr"`
	// Minimum model version (e.g., "V100", "A100")
	MinModel string `xml:"minModel,attr,omitempty"`
}

// InstanceConfig defines service instance configuration.
type InstanceConfig struct {
	// MinInstances is minimum number of instances
	MinInstances int `xml:"min,attr,omitempty"`
	// MaxInstances is maximum number of instances
	MaxInstances int `xml:"max,attr,omitempty"`
	// InitialInstances is starting number of instances
	InitialInstances int `xml:"initial,attr,omitempty"`
	// ScalingPolicy defines auto-scaling behavior
	ScalingPolicy ScalingPolicy `xml:"scalingPolicy"`
}

// ScalingPolicy defines how instances scale.
type ScalingPolicy struct {
	// Enabled enables auto-scaling
	Enabled bool `xml:"enabled,attr"`
	// Metric to scale on (cpu, memory, queueDepth)
	Metric string `xml:"metric,attr"`
	// Target value for scaling
	Target int `xml:"target,attr"`
	// Cooldown period between scaling actions
	Cooldown time.Duration `xml:"cooldown,omitempty"`
}

// IOConfig defines input/output configuration.
type IOConfig struct {
	// InputDir is input data directory
	InputDir string `xml:"inputDir,omitempty"`
	// OutputDir is output data directory
	OutputDir string `xml:"outputDir,omitempty"`
	// WorkingDir is temporary working directory
	WorkingDir string `xml:"workingDir,omitempty"`
	// Streaming enables streaming I/O
	Streaming bool `xml:"streaming,attr"`
}

// ResourceAllocation defines application-level resource allocation.
type ResourceAllocation struct {
	// Consumer is the EGO consumer name
	Consumer string `xml:"consumer,attr"`
	// ResourceGroup is the resource group name
	ResourceGroup string `xml:"resourceGroup,attr,omitempty"`
	// MinSlots is minimum slots reserved
	MinSlots int `xml:"minSlots,omitempty"`
	// MaxSlots is maximum slots allowed
	MaxSlots int `xml:"maxSlots,omitempty"`
	// Preemptive allows preemption
	Preemptive bool `xml:"preemptive,attr"`
	// Priority for resource allocation
	Priority int `xml:"priority,omitempty"`
}

// SessionManagerConfig defines SSM configuration.
type SessionManagerConfig struct {
	// Enabled enables the session manager
	Enabled bool `xml:"enabled,attr"`
	// MaxSessions is maximum concurrent sessions
	MaxSessions int `xml:"maxSessions,omitempty"`
	// SessionTimeout is session timeout duration
	SessionTimeout time.Duration `xml:"sessionTimeout,omitempty"`
	// TaskRetryCount is number of task retries
	TaskRetryCount int `xml:"taskRetryCount,omitempty"`
	// TaskRetryDelay is delay between retries
	TaskRetryDelay time.Duration `xml:"taskRetryDelay,omitempty"`
}

// ServiceInstanceConfig defines SIM configuration.
type ServiceInstanceConfig struct {
	// Enabled enables the service instance manager
	Enabled bool `xml:"enabled,attr"`
	// HealthCheckInterval is health check frequency
	HealthCheckInterval time.Duration `xml:"healthCheckInterval,omitempty"`
	// HealthCheckThreshold is failures before restart
	HealthCheckThreshold int `xml:"healthCheckThreshold,omitempty"`
	// RestartPolicy defines restart behavior
	RestartPolicy string `xml:"restartPolicy,attr"`
}

// SOAMConfig contains SOAM-specific settings.
type SOAMConfig struct {
	// APIClass is the SOAM API class
	APIClass string `xml:"apiClass,omitempty"`
	// SessionClass is the session class
	SessionClass string `xml:"sessionClass,omitempty"`
	// AllowUserImpersonation enables user impersonation
	AllowUserImpersonation bool `xml:"allowUserImpersonation,attr"`
	// Security settings
	Security SOAMSecurity `xml:"security"`
}

// SOAMSecurity defines security settings.
type SOAMSecurity struct {
	// Authentication enabled
	Authentication bool `xml:"authentication"`
	// Authorization enabled
	Authorization bool `xml:"authorization"`
	// Encryption enabled
	Encryption bool `xml:"encryption"`
}

// SchedulingPolicy defines scheduling policies.
type SchedulingPolicy struct {
	// Policy name (fifo, fair, priority)
	Policy string `xml:"policy,attr"`
	// QueueName is the scheduling queue
	QueueName string `xml:"queueName,omitempty"`
	// Priority level for this application
	Priority int `xml:"priority,attr,omitempty"`
	// GangScheduling requires all tasks start together
	GangScheduling bool `xml:"gangScheduling,omitempty"`
	// Preemptive allows preemption by higher priority
	Preemptive bool `xml:"preemptive,attr"`
	// Deadline for job completion
	Deadline *time.Time `xml:"deadline,omitempty"`
}

// HAConfig defines high availability configuration.
type HAConfig struct {
	// Enabled enables HA for this application
	Enabled bool `xml:"enabled,attr"`
	// FailoverMode defines failover behavior
	FailoverMode string `xml:"failoverMode,attr"`
	// MaxFailures before giving up
	MaxFailures int `xml:"maxFailures,omitempty"`
	// Checkpointing enables task checkpointing
	Checkpointing bool `xml:"checkpointing"`
}

// DeploymentDescriptor represents a Symphony deployment.xml file.
type DeploymentDescriptor struct {
	// XMLName is the root element
	XMLName xml.Name `xml:"deployment"`
	// Name is the deployment name
	Name string `xml:"name,attr"`
	// Version is deployment version
	Version string `xml:"version,attr,omitempty"`
	// Services in this deployment
	Services []DeployedService `xml:"service"`
	// Volumes required by services
	Volumes []Volume `xml:"volume"`
	// Networks for service communication
	Networks []Network `xml:"network"`
}

// DeployedService represents a service in deployment.xml.
type DeployedService struct {
	// Name is the service name
	Name string `xml:"name,attr"`
	// Package is the service package path
	Package string `xml:"package,attr"`
	// Version is service version
	Version string `xml:"version,attr,omitempty"`
	// Endpoints exposed by service
	Endpoints []Endpoint `xml:"endpoint"`
	// Volume mounts for this service
	VolumeMounts []VolumeMount `xml:"volumeMount"`
}

// Endpoint represents a service endpoint.
type Endpoint struct {
	// Name is endpoint name
	Name string `xml:"name,attr"`
	// Port is the port number
	Port int `xml:"port,attr"`
	// Protocol is the protocol (tcp, udp, http, etc.)
	Protocol string `xml:"protocol,attr"`
	// Publicly accessible
	Public bool `xml:"public,attr"`
}

// Volume represents a storage volume.
type Volume struct {
	// Name is volume name
	Name string `xml:"name,attr"`
	// Type is volume type (emptyDir, hostPath, pvc)
	Type string `xml:"type,attr"`
	// Path for hostPath volumes
	Path string `xml:"path,attr,omitempty"`
	// Size in GB
	SizeGB int `xml:"size,omitempty"`
	// StorageClass for PVC
	StorageClass string `xml:"storageClass,attr,omitempty"`
	// ReadOnly mount
	ReadOnly bool `xml:"readOnly,attr"`
}

// VolumeMount represents a volume mount.
type VolumeMount struct {
	// Name is volume name (references Volume.Name)
	Name string `xml:"name,attr"`
	// Mount path in container
	MountPath string `xml:"path,attr"`
	// ReadOnly mount
	ReadOnly bool `xml:"readOnly,attr"`
}

// Network represents a network configuration.
type Network struct {
	// Name is network name
	Name string `xml:"name,attr"`
	// Type is network type (pod, host)
	Type string `xml:"type,attr"`
	// CIDR for pod networks
	CIDR string `xml:"cidr,omitempty"`
}

// ServiceDescriptor represents an sd.xml service definition.
type ServiceDescriptor struct {
	// XMLName is the root element
	XMLName xml.Name `xml:"service"`
	// Name is the service name
	Name string `xml:"name,attr"`
	// Description of the service
	Description string `xml:"description,omitempty"`
	// Container is the service container definition
	Container ServiceContainer `xml:"container"`
	// Arguments passed to service
	Arguments []string `xml:"argument"`
	// Environment variables
	Environment []EnvVar `xml:"environment>variable"`
}

// ServiceContainer defines the service container.
type ServiceContainer struct {
	// Type is container type (ServiceContainer, etc.)
	Type string `xml:"type,attr"`
	// Class is the container class name
	Class string `xml:"class,attr"`
	// Library/DLL path
	Library string `xml:"library,omitempty"`
	// EntryPoint function
	EntryPoint string `xml:"entryPoint,omitempty"`
}

// ClusterInfo represents information about a Symphony cluster.
type ClusterInfo struct {
	// Name is the cluster name
	Name string
	// Version is Symphony version
	Version string
	// Host is the management host
	Host string
	// Port is the REST API port
	Port int
	// ConsumerCount is number of consumers
	ConsumerCount int
	// ApplicationCount is number of applications
	ApplicationCount int
	// TotalSlots is total compute slots
	TotalSlots int
	// UsedSlots is currently used slots
	UsedSlots int
	// Nodes in the cluster
	Nodes []NodeInfo
}

// NodeInfo represents a Symphony compute node.
type NodeInfo struct {
	// Name is the node name
	Name string
	// Host is the hostname
	Host string
	// Status (online, offline, drain)
	Status string
	// TotalSlots on this node
	TotalSlots int
	// AvailableSlots on this node
	AvailableSlots int
	// Attributes for scheduling
	Attributes map[string]string
}

// MigrationPlan represents a migration plan from Symphony to Kubernetes.
type MigrationPlan struct {
	// Source is the Symphony cluster info
	Source ClusterInfo
	// Applications to migrate
	Applications []SymphonyApplication
	// Target is the target Kubernetes cluster
	Target KubernetesCluster
	// Namespace for migrated applications
	Namespace string
	// Strategy defines migration strategy
	Strategy MigrationStrategy
	// Schedule defines phased migration schedule
	Schedule MigrationSchedule
	// Rollback plan
	Rollback RollbackPlan
}

// KubernetesCluster represents target K8s cluster.
type KubernetesCluster struct {
	// Name is cluster name
	Name string
	// Endpoint is API server endpoint
	Endpoint string
	// Context is kubeconfig context
	Context string
	// Scheduler to use (volcano, kueue, yunikorn, meta)
	Scheduler string
	// StorageClass for PVCs
	StorageClass string
	// NetworkPolicy enabled
	NetworkPolicy bool
}

// MigrationStrategy defines how migration is performed.
type MigrationStrategy struct {
	// Type of migration (big-bang, phased, parallel)
	Type string
	// ValidationLevel is strictness of validation
	ValidationLevel string
	// PreserveIPs preserves network addresses
	PreserveIPs bool
	// DataMigration handles data movement
	DataMigration DataMigrationStrategy
}

// DataMigrationStrategy defines data migration approach.
type DataMigrationStrategy struct {
	// Method (copy, sync, none)
	Method string
	// Source is source data location
	Source string
	// Target is target data location
	Target string
	// BandwidthLimit in MB/s
	BandwidthLimit int
}

// MigrationSchedule defines phased migration timeline.
type MigrationSchedule struct {
	// Phases are migration phases
	Phases []MigrationPhase
	// StartTime is when migration begins
	StartTime time.Time
	// CutoverTime is final cutover time
	CutoverTime time.Time
}

// MigrationPhase represents a single migration phase.
type MigrationPhase struct {
	// Name is phase name
	Name string
	// Applications in this phase
	Applications []string
	// Start time
	StartTime time.Time
	// Duration for this phase
	Duration time.Duration
	// ValidationRequired requires validation before next phase
	ValidationRequired bool
}

// RollbackPlan defines rollback procedures.
type RollbackPlan struct {
	// Enabled allows automatic rollback
	Enabled bool
	// TriggerConditions for rollback
	TriggerConditions []string
	// MaxTimeToRollback is time allowed for rollback
	MaxTimeToRollback time.Duration
	// PointInTime recovery point
	PointInTime time.Time
}

// MigrationResult represents the result of a migration operation.
type MigrationResult struct {
	// Success indicates if migration succeeded
	Success bool
	// ApplicationsMigrated count
	ApplicationsMigrated int
	// ServicesMigrated count
	ServicesMigrated int
	// WorkloadsMigrated count
	WorkloadsMigrated int
	// Errors encountered during migration
	Errors []MigrationError
	// Warnings during migration
	Warnings []MigrationWarning
	// StartTime of migration
	StartTime time.Time
	// EndTime of migration
	EndTime time.Time
	// RollbackPerformed indicates if rollback was done
	RollbackPerformed bool
}

// MigrationError represents a migration error.
type MigrationError struct {
	// Component that failed
	Component string
	// Error message
	Message string
	// Severity (critical, error, warning)
	Severity string
	// Timestamp of error
	Timestamp time.Time
}

// MigrationWarning represents a migration warning.
type MigrationWarning struct {
	// Component with warning
	Component string
	// Warning message
	Message string
	// Recommendation
	Recommendation string
	// Timestamp of warning
	Timestamp time.Time
}

// ValidationReport represents validation results.
type ValidationReport struct {
	// Valid indicates if migration is safe to proceed
	Valid bool
	// Warnings are non-blocking issues
	Warnings []ValidationIssue
	// Errors are blocking issues
	Errors []ValidationIssue
	// Recommendations for improvements
	Recommendations []string
	// CompatibilityScore 0-100
	CompatibilityScore int
}

// ValidationIssue represents a single validation issue.
type ValidationIssue struct {
	// Component with issue
	Component string
	// Type of issue (error, warning, info)
	Type string
	// Message describing issue
	Message string
	// Suggestion for fixing
	Suggestion string
}

// GeneratedManifests represents Kubernetes manifests generated from Symphony.
type GeneratedManifests struct {
	// CRDs for custom resources
	CRDs []string
	// Namespace manifest
	Namespace string
	// ConfigMaps for configuration
	ConfigMaps []string
	// Services for network access
	Services []string
	// Jobs/Deployments for workloads
	Workloads []string
	// ResourceQuotas for resource limits
	ResourceQuotas []string
	// LimitRanges for pod constraints
	LimitRanges []string
	// NetworkPolicies for security
	NetworkPolicies []string
	// PersistentVolumeClaims for storage
	PVCs []string
	// ServiceAccounts for identity
	ServiceAccounts []string
	// Roles and RoleBindings for RBAC
	RBAC []string
	// ConfigMaps for application config
	ApplicationConfigs []string
}

// ValidationReport represents the results of profile validation.
type ProfileValidationReport struct {
	Valid               bool
	Warnings            []ValidationIssue
	Errors              []ValidationIssue
	Recommendations     []string
	CompatibilityScore  int32
	MigrationComplexity string
	EstimatedDuration   time.Duration
}

// ProfileValidationIssue represents a single validation issue.
type ProfileValidationIssue struct {
	Component   string
	Type        string
	Message     string
	Suggestion  string
	Severity    string
	LineNumber  int32
	Column      int32
}

// ValidatorOptions configures the validator behavior.
type ValidatorOptions struct {
	Logger       *zap.Logger
	StrictMode   bool
	K8sVersion   string
	EnableSOAM   bool
}

// ProfileValidator validates Symphony application profiles.
type ProfileValidator struct {
	options ValidatorOptions
}

// NewProfileValidator creates a new profile validator.
func NewProfileValidator(opts ValidatorOptions) *ProfileValidator {
	if opts.Logger == nil {
		opts.Logger = zap.NewNop()
	}
	return &ProfileValidator{
		options: opts,
	}
}

// NewValidationReport creates a new validation report.
func NewValidationReport() *ProfileValidationReport {
	return &ProfileValidationReport{
		Valid:              true,
		Warnings:           []ValidationIssue{},
		Errors:             []ValidationIssue{},
		Recommendations:    []string{},
		CompatibilityScore: 100,
		MigrationComplexity: "medium",
	}
}

// ValidateProfile validates a Symphony application profile.
func (v *ProfileValidator) ValidateProfile(app *SymphonyApplication, report *ProfileValidationReport) error {
	if app.Name == "" {
		report.Valid = false
		report.Errors = append(report.Errors, ValidationIssue{
			Component: "application",
			Type:      "required",
			Message:   "Application name is required",
			Suggestion: "Add name attribute to application element",
		})
	}

	for i, svc := range app.Services {
		if svc.Name == "" {
			report.Valid = false
			report.Errors = append(report.Errors, ValidationIssue{
				Component: fmt.Sprintf("service[%d]", i),
				Type:      "required",
				Message:   "Service name is required",
				Suggestion: "Add name attribute to service element",
			})
		}

		if svc.Executable == "" {
			report.Valid = false
			report.Errors = append(report.Errors, ValidationIssue{
				Component: fmt.Sprintf("service[%s]", svc.Name),
				Type:      "required",
				Message:   "Executable is required",
				Suggestion: "Add executable element to service",
			})
		}
	}

	// Check for SOAM dependencies
	if app.SSMConfig.Enabled && v.options.EnableSOAM {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: "soam",
			Type:      "compatibility",
			Message:   "SOAM Session Manager enabled - may require refactoring",
			Suggestion: "Consider implementing SOAM compatibility layer",
		})
	}

	return nil
}
