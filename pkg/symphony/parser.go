package symphony

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Parser handles parsing of IBM Symphony XML files.
type Parser struct {
	// strictMode enables strict validation
	strictMode bool
	// skipValidation skips validation for faster parsing
	skipValidation bool
}

// NewParser creates a new Symphony parser.
func NewParser(opts ...ParserOption) *Parser {
	p := &Parser{
		strictMode:     true,
		skipValidation: false,
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// ParserOption configures the parser.
type ParserOption func(*Parser)

// WithStrictMode enables strict XML validation.
func WithStrictMode(strict bool) ParserOption {
	return func(p *Parser) {
		p.strictMode = strict
	}
}

// SkipValidation disables validation checks.
func SkipValidation(skip bool) ParserOption {
	return func(p *Parser) {
		p.skipValidation = skip
	}
}

// ParseProfile parses a Symphony application profile XML file.
// The application profile defines the characteristics of an application
// and the environment in which it runs.
func (p *Parser) ParseProfile(path string) (*SymphonyApplication, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read application profile: %w", err)
	}

	var app SymphonyApplication
	decoder := xml.NewDecoder(strings.NewReader(string(data)))
	if p.strictMode {
		decoder.Strict = true
	}

	if err := decoder.Decode(&app); err != nil {
		return nil, fmt.Errorf("failed to decode application profile XML: %w", err)
	}

	// Set defaults for missing values
	p.setProfileDefaults(&app)

	// Validate if not skipped
	if !p.skipValidation {
		if err := p.validateProfile(&app); err != nil {
			return nil, fmt.Errorf("application profile validation failed: %w", err)
		}
	}

	return &app, nil
}

// ParseProfileFromString parses an application profile from XML string.
func (p *Parser) ParseProfileFromString(xmlStr string) (*SymphonyApplication, error) {
	var app SymphonyApplication
	decoder := xml.NewDecoder(strings.NewReader(xmlStr))
	if p.strictMode {
		decoder.Strict = true
	}

	if err := decoder.Decode(&app); err != nil {
		return nil, fmt.Errorf("failed to decode application profile XML: %w", err)
	}

	p.setProfileDefaults(&app)

	if !p.skipValidation {
		if err := p.validateProfile(&app); err != nil {
			return nil, fmt.Errorf("application profile validation failed: %w", err)
		}
	}

	return &app, nil
}

// ParseDeployment parses a deployment.xml file.
// The deployment descriptor applies to service package deployment.
func (p *Parser) ParseDeployment(path string) (*DeploymentDescriptor, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read deployment descriptor: %w", err)
	}

	var deployment DeploymentDescriptor
	decoder := xml.NewDecoder(strings.NewReader(string(data)))
	if p.strictMode {
		decoder.Strict = true
	}

	if err := decoder.Decode(&deployment); err != nil {
		return nil, fmt.Errorf("failed to decode deployment XML: %w", err)
	}

	return &deployment, nil
}

// ParseServiceDescriptor parses an sd.xml service definition file.
// The service descriptor defines how a service container is configured.
func (p *Parser) ParseServiceDescriptor(path string) (*ServiceDescriptor, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read service descriptor: %w", err)
	}

	var sd ServiceDescriptor
	decoder := xml.NewDecoder(strings.NewReader(string(data)))
	if p.strictMode {
		decoder.Strict = true
	}

	if err := decoder.Decode(&sd); err != nil {
		return nil, fmt.Errorf("failed to decode service descriptor XML: %w", err)
	}

	return &sd, nil
}

// ParseClusterFromDirectory scans a Symphony cluster directory and extracts cluster info.
// This looks for standard Symphony files and directories to understand the cluster configuration.
func (p *Parser) ParseClusterFromDirectory(clusterPath string) (*ClusterInfo, error) {
	info := &ClusterInfo{
		Name:    filepath.Base(clusterPath),
		Version: "unknown",
		Nodes:   []NodeInfo{},
	}

	// Check for common Symphony files
	symphonyHome := filepath.Join(clusterPath, "symphony")
	if _, err := os.Stat(symphonyHome); err == nil {
		info.Version, _ = p.detectSymphonyVersion(symphonyHome)
	}

	// Parse ego.conf for cluster configuration
	egoConfPath := filepath.Join(clusterPath, "conf", "ego.conf")
	if egoConf, err := p.parseEGOConf(egoConfPath); err == nil {
		info.Name = egoConf.ClusterName
		info.Host = egoConf.ManagementHost
	}

	// Parse consumer definitions
	consumerDir := filepath.Join(clusterPath, "conf", "consumer")
	if consumers, err := p.parseConsumers(consumerDir); err == nil {
		info.ConsumerCount = len(consumers)
	}

	// Parse application profiles
	appProfileDir := filepath.Join(clusterPath, "profiles")
	if apps, err := p.discoverApplicationProfiles(appProfileDir); err == nil {
		info.ApplicationCount = len(apps)
	}

	return info, nil
}

// ParseMultipleProfiles parses multiple application profiles from a directory.
func (p *Parser) ParseMultipleProfiles(dirPath string) ([]*SymphonyApplication, error) {
	var apps []*SymphonyApplication

	err := filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories
		if info.IsDir() {
			return nil
		}

		// Only process XML files
		if !strings.HasSuffix(strings.ToLower(path), ".xml") {
			return nil
		}

		// Try to parse as application profile
		app, err := p.ParseProfile(path)
		if err != nil {
			// Not a valid application profile, skip
			return nil
		}

		apps = append(apps, app)
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to scan directory: %w", err)
	}

	return apps, nil
}

// setProfileDefaults sets default values for missing optional fields.
func (p *Parser) setProfileDefaults(app *SymphonyApplication) {
	// Set default consumer if not specified
	if app.Consumer == "" {
		app.Consumer = "default"
	}

	// Set default scheduling policy
	if app.Scheduling.Policy == "" {
		app.Scheduling.Policy = "fair"
	}

	// Set default priority
	if app.Scheduling.Priority == 0 {
		app.Scheduling.Priority = 100
	}

	// Set defaults for each service
	for i := range app.Services {
		p.setServiceDefaults(&app.Services[i])
	}
}

// setServiceDefaults sets default values for service fields.
func (p *Parser) setServiceDefaults(svc *Service) {
	// Set default instance configuration
	if svc.Instances.MinInstances == 0 {
		svc.Instances.MinInstances = 1
	}
	if svc.Instances.MaxInstances == 0 {
		svc.Instances.MaxInstances = svc.Instances.MinInstances
	}
	if svc.Instances.InitialInstances == 0 {
		svc.Instances.InitialInstances = svc.Instances.MinInstances
	}

	// Set default container type
	if svc.ContainerType == "" {
		svc.ContainerType = "sync"
	}

	// Set default restart policy
	if svc.Resources.CustomResources == nil {
		svc.Resources.CustomResources = []CustomResource{}
	}
}

// validateProfile validates the application profile.
func (p *Parser) validateProfile(app *SymphonyApplication) error {
	// Check required fields
	if app.Name == "" {
		return fmt.Errorf("application name is required")
	}

	if app.Consumer == "" {
		return fmt.Errorf("consumer name is required")
	}

	// Validate services
	for i, svc := range app.Services {
		if err := p.validateService(&svc); err != nil {
			return fmt.Errorf("service[%d] validation failed: %w", i, err)
		}
	}

	// Validate resource allocation
	if app.Resources.MaxSlots > 0 && app.Resources.MinSlots > app.Resources.MaxSlots {
		return fmt.Errorf("minSlots (%d) cannot exceed maxSlots (%d)",
			app.Resources.MinSlots, app.Resources.MaxSlots)
	}

	return nil
}

// validateService validates a service definition.
func (p *Parser) validateService(svc *Service) error {
	if svc.Name == "" {
		return fmt.Errorf("service name is required")
	}

	if svc.Executable == "" {
		return fmt.Errorf("service executable is required")
	}

	// Validate instance configuration
	if svc.Instances.MinInstances < 0 {
		return fmt.Errorf("minInstances cannot be negative")
	}

	if svc.Instances.MaxInstances < svc.Instances.MinInstances {
		return fmt.Errorf("maxInstances (%d) cannot be less than minInstances (%d)",
			svc.Instances.MaxInstances, svc.Instances.MinInstances)
	}

	// Validate resource requirements
	if svc.Resources.MinMemory < 0 {
		return fmt.Errorf("minMemory cannot be negative")
	}

	if svc.Resources.MaxMemory > 0 && svc.Resources.MinMemory > svc.Resources.MaxMemory {
		return fmt.Errorf("minMemory (%d) cannot exceed maxMemory (%d)",
			svc.Resources.MinMemory, svc.Resources.MaxMemory)
	}

	// Validate custom resources
	for _, cr := range svc.Resources.CustomResources {
		if cr.Type == "" {
			return fmt.Errorf("custom resource type is required")
		}
		if cr.Count < 0 {
			return fmt.Errorf("custom resource count cannot be negative")
		}
	}

	return nil
}

// egoConf represents parsed ego.conf structure.
type egoConf struct {
	ClusterName    string
	ManagementHost string
	Port           int
}

// parseEGOConf parses the EGO configuration file.
func (p *Parser) parseEGOConf(path string) (*egoConf, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	conf := &egoConf{}
	lines := strings.Split(string(data), "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(strings.Trim(parts[1], `"`))

		switch key {
		case "EGO_CLUSTER_NAME":
			conf.ClusterName = value
		case "EGO_MANAGEMENT_HOST":
			conf.ManagementHost = value
		case "EGO_MANAGEMENT_PORT":
			fmt.Sscanf(value, "%d", &conf.Port)
		}
	}

	return conf, nil
}

// parseConsumers parses consumer definitions from directory.
func (p *Parser) parseConsumers(dirPath string) (map[string]string, error) {
	consumers := make(map[string]string)

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			consumers[entry.Name()] = filepath.Join(dirPath, entry.Name())
		}
	}

	return consumers, nil
}

// discoverApplicationProfiles finds all application profile XML files.
func (p *Parser) discoverApplicationProfiles(dirPath string) ([]string, error) {
	var profiles []string

	err := filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors, continue walking
		}

		if info.IsDir() {
			return nil
		}

		if strings.HasSuffix(strings.ToLower(path), ".xml") {
			profiles = append(profiles, path)
		}

		return nil
	})

	return profiles, err
}

// detectSymphonyVersion attempts to detect Symphony version from installation.
func (p *Parser) detectSymphonyVersion(symphonyHome string) (string, error) {
	// Check version file
	versionFile := filepath.Join(symphonyHome, "version")
	if data, err := os.ReadFile(versionFile); err == nil {
		return strings.TrimSpace(string(data)), nil
	}

	// Fallback: check directory name for version pattern
	dirName := filepath.Base(symphonyHome)
	// Common pattern: de732, de731, etc.
	if strings.HasPrefix(dirName, "de") && len(dirName) >= 5 {
		// Extract version from directory name like "de732" -> "7.3.2"
		if len(dirName) >= 5 {
			major := string(dirName[2])
			minor := string(dirName[3])
			patch := string(dirName[4])
			return fmt.Sprintf("%s.%s.%s", major, minor, patch), nil
		}
	}

	return "unknown", nil
}

// ParseBundle parses a complete Symphony application bundle including profile,
// deployment descriptor, and service descriptors.
func (p *Parser) ParseBundle(bundlePath string) (*MigrationPlan, error) {
	info, err := p.ParseClusterFromDirectory(bundlePath)
	if err != nil {
		return nil, fmt.Errorf("failed to parse cluster info: %w", err)
	}

	apps, err := p.ParseMultipleProfiles(filepath.Join(bundlePath, "profiles"))
	if err != nil {
		return nil, fmt.Errorf("failed to parse application profiles: %w", err)
	}

	plan := &MigrationPlan{
		Source:       *info,
		Applications: make([]SymphonyApplication, len(apps)),
	}

	for i, app := range apps {
		plan.Applications[i] = *app
	}

	return plan, nil
}
