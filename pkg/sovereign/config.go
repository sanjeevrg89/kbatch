// Package sovereign provides private/sovereign cloud deployment configuration.
// Enables data sovereignty, compliance, and air-gapped deployments.
package sovereign

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// DeploymentMode represents the deployment mode
type DeploymentMode string

const (
	// ModePublicCloud deploys on public cloud providers
	ModePublicCloud DeploymentMode = "public-cloud"

	// ModePrivateCloud deploys on private/on-premises infrastructure
	ModePrivateCloud DeploymentMode = "private-cloud"

	// ModeSovereign deploys with data sovereignty requirements
	ModeSovereign DeploymentMode = "sovereign"

	// ModeAirGapped deploys in air-gapped environments
	ModeAirGapped DeploymentMode = "air-gapped"

	// ModeHybrid combines public and private resources
	ModeHybrid DeploymentMode = "hybrid"
)

// ComplianceFramework represents a compliance framework
type ComplianceFramework string

const (
	ComplianceGDPR      ComplianceFramework = "gdpr"
	ComplianceHIPAA     ComplianceFramework = "hipaa"
	ComplianceSOC2      ComplianceFramework = "soc2"
	ComplianceFedRAMP   ComplianceFramework = "fedramp"
	CompliancePCIDSS    ComplianceFramework = "pci-dss"
	ComplianceISO27001  ComplianceFramework = "iso-27001"
	ComplianceCCPA      ComplianceFramework = "ccpa"
	ComplianceNIST      ComplianceFramework = "nist"
)

// DataResidency represents data residency requirements
type DataResidency struct {
	AllowedRegions    []string `json:"allowed_regions"`
	ForbiddenRegions  []string `json:"forbidden_regions"`
	RequireEncryption bool     `json:"require_encryption"`
	EncryptionKeyType string   `json:"encryption_key_type"` // customer-managed, provider-managed
}

// SovereignConfig configures sovereign/private cloud deployment
type SovereignConfig struct {
	Mode              DeploymentMode        `json:"mode"`
	OrganizationID    string                `json:"organization_id"`
	OrganizationName  string                `json:"organization_name"`

	// Data Residency
	DataResidency     DataResidency         `json:"data_residency"`

	// Compliance
	Compliance        []ComplianceFramework `json:"compliance"`
	AuditLogging      bool                  `json:"audit_logging"`
	RetentionDays     int                   `json:"retention_days"`

	// Network Isolation
	NetworkPolicy     NetworkPolicy         `json:"network_policy"`

	// Air-gapped settings
	AirGapped         AirGappedConfig       `json:"air_gapped,omitempty"`

	// Private infrastructure
	PrivateInfra      *PrivateInfraConfig   `json:"private_infra,omitempty"`

	// Encryption
	Encryption        EncryptionConfig      `json:"encryption"`

	// Access Control
	AccessControl     AccessControlConfig   `json:"access_control"`

	// Timestamps
	CreatedAt         time.Time             `json:"created_at"`
	UpdatedAt         time.Time             `json:"updated_at"`
}

// NetworkPolicy defines network isolation rules
type NetworkPolicy struct {
	IsolateNamespaces     bool     `json:"isolate_namespaces"`
	AllowedEgress         []string `json:"allowed_egress"`         // CIDR blocks
	AllowedIngress        []string `json:"allowed_ingress"`        // CIDR blocks
	DenyPublicEndpoints   bool     `json:"deny_public_endpoints"`
	RequirePrivateLink    bool     `json:"require_private_link"`
	EnableNetworkPolicies bool     `json:"enable_network_policies"`
}

// AirGappedConfig configures air-gapped deployments
type AirGappedConfig struct {
	Enabled              bool     `json:"enabled"`
	LocalRegistryURL     string   `json:"local_registry_url"`
	LocalChartRepoURL    string   `json:"local_chart_repo_url"`
	OfflinePackagesPath  string   `json:"offline_packages_path"`
	ProxyURL             string   `json:"proxy_url,omitempty"`
	AllowedExternalHosts []string `json:"allowed_external_hosts,omitempty"`
}

// PrivateInfraConfig configures private infrastructure
type PrivateInfraConfig struct {
	Type              string            `json:"type"` // openstack, vmware, bare-metal
	Endpoint          string            `json:"endpoint"`
	AuthMethod        string            `json:"auth_method"`
	CACertPath        string            `json:"ca_cert_path,omitempty"`
	GPUNodes          []GPUNodeConfig   `json:"gpu_nodes"`
	StorageBackend    string            `json:"storage_backend"` // nfs, ceph, glusterfs
	StorageEndpoint   string            `json:"storage_endpoint"`
}

// GPUNodeConfig configures a private GPU node
type GPUNodeConfig struct {
	Name       string            `json:"name"`
	Address    string            `json:"address"`
	GPUType    string            `json:"gpu_type"`
	GPUCount   int               `json:"gpu_count"`
	CPUCores   int               `json:"cpu_cores"`
	MemoryGB   int               `json:"memory_gb"`
	Labels     map[string]string `json:"labels,omitempty"`
}

// EncryptionConfig configures encryption settings
type EncryptionConfig struct {
	AtRest                bool   `json:"at_rest"`
	InTransit             bool   `json:"in_transit"`
	KMSProvider           string `json:"kms_provider"` // aws-kms, gcp-kms, azure-keyvault, hashicorp-vault
	KMSKeyID              string `json:"kms_key_id,omitempty"`
	CustomerManagedKeys   bool   `json:"customer_managed_keys"`
	RotationIntervalDays  int    `json:"rotation_interval_days"`
}

// AccessControlConfig configures access control
type AccessControlConfig struct {
	SSOEnabled       bool     `json:"sso_enabled"`
	SSOProvider      string   `json:"sso_provider"` // okta, azure-ad, google, custom-oidc
	MFARequired      bool     `json:"mfa_required"`
	AllowedDomains   []string `json:"allowed_domains"`
	RBACEnabled      bool     `json:"rbac_enabled"`
	AuditAllAccess   bool     `json:"audit_all_access"`
}

// SovereignManager manages sovereign/private cloud configurations
type SovereignManager struct {
	mu sync.RWMutex

	configs     map[string]*SovereignConfig
	activeOrg   string
}

// NewSovereignManager creates a new sovereign manager
func NewSovereignManager() *SovereignManager {
	return &SovereignManager{
		configs: make(map[string]*SovereignConfig),
	}
}

// CreateConfig creates a new sovereign configuration
func (m *SovereignManager) CreateConfig(ctx context.Context, config *SovereignConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if config.OrganizationID == "" {
		return fmt.Errorf("organization ID is required")
	}

	// Set defaults
	now := time.Now()
	config.CreatedAt = now
	config.UpdatedAt = now

	if config.RetentionDays == 0 {
		config.RetentionDays = 90
	}

	// Validate compliance requirements
	if err := m.validateCompliance(config); err != nil {
		return err
	}

	m.configs[config.OrganizationID] = config

	return nil
}

// GetConfig retrieves a sovereign configuration
func (m *SovereignManager) GetConfig(orgID string) (*SovereignConfig, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	config, exists := m.configs[orgID]
	if !exists {
		return nil, fmt.Errorf("config not found for org: %s", orgID)
	}

	return config, nil
}

// ValidateJobPlacement checks if a job can be placed according to sovereign rules
func (m *SovereignManager) ValidateJobPlacement(ctx context.Context, orgID string, region string, providers []string) (*PlacementValidation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	config, exists := m.configs[orgID]
	if !exists {
		// No sovereign config, allow all
		return &PlacementValidation{Allowed: true}, nil
	}

	validation := &PlacementValidation{
		OrgID:    orgID,
		Region:   region,
		Checked:  time.Now(),
	}

	// Check region restrictions
	if len(config.DataResidency.AllowedRegions) > 0 {
		allowed := false
		for _, allowedRegion := range config.DataResidency.AllowedRegions {
			if region == allowedRegion {
				allowed = true
				break
			}
		}
		if !allowed {
			validation.Allowed = false
			validation.Reason = fmt.Sprintf("Region %s not in allowed regions: %v", region, config.DataResidency.AllowedRegions)
			return validation, nil
		}
	}

	// Check forbidden regions
	for _, forbiddenRegion := range config.DataResidency.ForbiddenRegions {
		if region == forbiddenRegion {
			validation.Allowed = false
			validation.Reason = fmt.Sprintf("Region %s is forbidden for this organization", region)
			return validation, nil
		}
	}

	// Check air-gapped mode
	if config.AirGapped.Enabled {
		for _, provider := range providers {
			if provider != "on-prem" && provider != "private" {
				validation.Allowed = false
				validation.Reason = "Air-gapped mode only allows on-premises providers"
				return validation, nil
			}
		}
	}

	// Check private cloud mode
	if config.Mode == ModePrivateCloud && config.PrivateInfra == nil {
		validation.Allowed = false
		validation.Reason = "Private cloud mode requires private infrastructure configuration"
		return validation, nil
	}

	validation.Allowed = true
	return validation, nil
}

// PlacementValidation represents the result of placement validation
type PlacementValidation struct {
	OrgID   string    `json:"org_id"`
	Region  string    `json:"region"`
	Allowed bool      `json:"allowed"`
	Reason  string    `json:"reason,omitempty"`
	Checked time.Time `json:"checked"`
}

// validateCompliance validates compliance configuration
func (m *SovereignManager) validateCompliance(config *SovereignConfig) error {
	for _, framework := range config.Compliance {
		switch framework {
		case ComplianceGDPR:
			// GDPR requires EU data residency
			if len(config.DataResidency.AllowedRegions) == 0 {
				return fmt.Errorf("GDPR compliance requires explicit allowed regions")
			}
			if !config.Encryption.AtRest || !config.Encryption.InTransit {
				return fmt.Errorf("GDPR compliance requires encryption at rest and in transit")
			}
			if !config.AuditLogging {
				return fmt.Errorf("GDPR compliance requires audit logging")
			}

		case ComplianceHIPAA:
			// HIPAA requires strict encryption
			if !config.Encryption.AtRest || !config.Encryption.InTransit {
				return fmt.Errorf("HIPAA compliance requires encryption at rest and in transit")
			}
			if !config.AuditLogging {
				return fmt.Errorf("HIPAA compliance requires audit logging")
			}
			if config.RetentionDays < 365*6 {
				return fmt.Errorf("HIPAA compliance requires 6-year audit log retention")
			}

		case ComplianceFedRAMP:
			// FedRAMP requires US data residency
			usOnly := false
			for _, region := range config.DataResidency.AllowedRegions {
				if region == "us-east-1" || region == "us-west-2" || region == "us-gov-west-1" {
					usOnly = true
				}
			}
			if !usOnly {
				return fmt.Errorf("FedRAMP compliance requires US data residency")
			}
			if !config.AccessControl.MFARequired {
				return fmt.Errorf("FedRAMP compliance requires MFA")
			}

		case CompliancePCIDSS:
			// PCI-DSS requires network isolation
			if !config.NetworkPolicy.IsolateNamespaces {
				return fmt.Errorf("PCI-DSS compliance requires namespace isolation")
			}
			if !config.Encryption.AtRest || !config.Encryption.InTransit {
				return fmt.Errorf("PCI-DSS compliance requires encryption")
			}
		}
	}

	return nil
}

// GenerateComplianceReport generates a compliance status report
func (m *SovereignManager) GenerateComplianceReport(ctx context.Context, orgID string) (*ComplianceReport, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	config, exists := m.configs[orgID]
	if !exists {
		return nil, fmt.Errorf("config not found for org: %s", orgID)
	}

	report := &ComplianceReport{
		OrgID:        orgID,
		Mode:         config.Mode,
		Frameworks:   config.Compliance,
		GeneratedAt:  time.Now(),
		Controls:     make([]ComplianceControl, 0),
	}

	// Check encryption controls
	report.Controls = append(report.Controls, ComplianceControl{
		Name:        "Encryption at Rest",
		Required:    true,
		Implemented: config.Encryption.AtRest,
		Status:      boolToStatus(config.Encryption.AtRest),
	})

	report.Controls = append(report.Controls, ComplianceControl{
		Name:        "Encryption in Transit",
		Required:    true,
		Implemented: config.Encryption.InTransit,
		Status:      boolToStatus(config.Encryption.InTransit),
	})

	report.Controls = append(report.Controls, ComplianceControl{
		Name:        "Audit Logging",
		Required:    true,
		Implemented: config.AuditLogging,
		Status:      boolToStatus(config.AuditLogging),
	})

	report.Controls = append(report.Controls, ComplianceControl{
		Name:        "Network Isolation",
		Required:    config.NetworkPolicy.IsolateNamespaces,
		Implemented: config.NetworkPolicy.IsolateNamespaces,
		Status:      boolToStatus(config.NetworkPolicy.IsolateNamespaces),
	})

	report.Controls = append(report.Controls, ComplianceControl{
		Name:        "MFA Required",
		Required:    config.AccessControl.MFARequired,
		Implemented: config.AccessControl.MFARequired,
		Status:      boolToStatus(config.AccessControl.MFARequired),
	})

	report.Controls = append(report.Controls, ComplianceControl{
		Name:        "RBAC Enabled",
		Required:    config.AccessControl.RBACEnabled,
		Implemented: config.AccessControl.RBACEnabled,
		Status:      boolToStatus(config.AccessControl.RBACEnabled),
	})

	// Calculate overall status
	allPassing := true
	for _, control := range report.Controls {
		if control.Required && !control.Implemented {
			allPassing = false
			break
		}
	}

	if allPassing {
		report.OverallStatus = "COMPLIANT"
	} else {
		report.OverallStatus = "NON-COMPLIANT"
	}

	return report, nil
}

// ComplianceReport represents a compliance status report
type ComplianceReport struct {
	OrgID         string                `json:"org_id"`
	Mode          DeploymentMode        `json:"mode"`
	Frameworks    []ComplianceFramework `json:"frameworks"`
	OverallStatus string                `json:"overall_status"`
	Controls      []ComplianceControl   `json:"controls"`
	GeneratedAt   time.Time             `json:"generated_at"`
}

// ComplianceControl represents a single compliance control
type ComplianceControl struct {
	Name        string `json:"name"`
	Required    bool   `json:"required"`
	Implemented bool   `json:"implemented"`
	Status      string `json:"status"`
	Notes       string `json:"notes,omitempty"`
}

func boolToStatus(b bool) string {
	if b {
		return "PASS"
	}
	return "FAIL"
}

// GetSovereignTemplate returns a pre-configured template for common sovereign scenarios
func GetSovereignTemplate(scenario string) *SovereignConfig {
	switch scenario {
	case "gdpr-eu":
		return &SovereignConfig{
			Mode: ModeSovereign,
			DataResidency: DataResidency{
				AllowedRegions:    []string{"eu-west-1", "eu-central-1", "eu-north-1", "eu-west-2", "eu-west-3"},
				RequireEncryption: true,
				EncryptionKeyType: "customer-managed",
			},
			Compliance: []ComplianceFramework{ComplianceGDPR},
			AuditLogging: true,
			RetentionDays: 365 * 3, // 3 years
			NetworkPolicy: NetworkPolicy{
				IsolateNamespaces:   true,
				DenyPublicEndpoints: true,
			},
			Encryption: EncryptionConfig{
				AtRest:              true,
				InTransit:           true,
				CustomerManagedKeys: true,
			},
			AccessControl: AccessControlConfig{
				RBACEnabled:    true,
				AuditAllAccess: true,
			},
		}

	case "hipaa-us":
		return &SovereignConfig{
			Mode: ModeSovereign,
			DataResidency: DataResidency{
				AllowedRegions:    []string{"us-east-1", "us-west-2"},
				RequireEncryption: true,
				EncryptionKeyType: "customer-managed",
			},
			Compliance: []ComplianceFramework{ComplianceHIPAA},
			AuditLogging: true,
			RetentionDays: 365 * 6, // 6 years for HIPAA
			NetworkPolicy: NetworkPolicy{
				IsolateNamespaces:   true,
				DenyPublicEndpoints: true,
				RequirePrivateLink:  true,
			},
			Encryption: EncryptionConfig{
				AtRest:               true,
				InTransit:            true,
				CustomerManagedKeys:  true,
				RotationIntervalDays: 90,
			},
			AccessControl: AccessControlConfig{
				MFARequired:    true,
				RBACEnabled:    true,
				AuditAllAccess: true,
			},
		}

	case "fedramp-gov":
		return &SovereignConfig{
			Mode: ModeSovereign,
			DataResidency: DataResidency{
				AllowedRegions:    []string{"us-gov-west-1", "us-gov-east-1"},
				RequireEncryption: true,
				EncryptionKeyType: "customer-managed",
			},
			Compliance: []ComplianceFramework{ComplianceFedRAMP, ComplianceNIST},
			AuditLogging: true,
			RetentionDays: 365 * 7, // 7 years
			NetworkPolicy: NetworkPolicy{
				IsolateNamespaces:     true,
				DenyPublicEndpoints:   true,
				RequirePrivateLink:    true,
				EnableNetworkPolicies: true,
			},
			Encryption: EncryptionConfig{
				AtRest:               true,
				InTransit:            true,
				KMSProvider:          "aws-kms",
				CustomerManagedKeys:  true,
				RotationIntervalDays: 365,
			},
			AccessControl: AccessControlConfig{
				SSOEnabled:     true,
				MFARequired:    true,
				RBACEnabled:    true,
				AuditAllAccess: true,
			},
		}

	case "air-gapped":
		return &SovereignConfig{
			Mode: ModeAirGapped,
			AirGapped: AirGappedConfig{
				Enabled:             true,
				LocalRegistryURL:    "registry.internal:5000",
				LocalChartRepoURL:   "charts.internal:8080",
				OfflinePackagesPath: "/opt/quantum/offline",
			},
			NetworkPolicy: NetworkPolicy{
				IsolateNamespaces:   true,
				DenyPublicEndpoints: true,
				AllowedEgress:       []string{}, // No external egress
			},
			Encryption: EncryptionConfig{
				AtRest:    true,
				InTransit: true,
			},
			AccessControl: AccessControlConfig{
				MFARequired: true,
				RBACEnabled: true,
			},
		}

	case "private-cloud":
		return &SovereignConfig{
			Mode: ModePrivateCloud,
			PrivateInfra: &PrivateInfraConfig{
				Type:           "bare-metal",
				StorageBackend: "nfs",
			},
			NetworkPolicy: NetworkPolicy{
				IsolateNamespaces: true,
			},
			Encryption: EncryptionConfig{
				AtRest:    true,
				InTransit: true,
			},
			AccessControl: AccessControlConfig{
				RBACEnabled: true,
			},
		}

	default:
		return nil
	}
}
