package symphony

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewValidator(t *testing.T) {
	t.Run("default options", func(t *testing.T) {
		v := NewValidator()

		assert.True(t, v.strictMode)
		assert.Equal(t, "1.28.0", v.k8sVersion)
		assert.NotNil(t, v.allowedResources)
		assert.True(t, v.allowedResources["gpu"])
		assert.True(t, v.allowedResources["fpga"])
		assert.True(t, v.allowedResources["tpu"])
	})

	t.Run("with options", func(t *testing.T) {
		v := NewValidator(
			WithValidatorStrictMode(false),
			WithK8sVersion("1.29.0"),
		)

		assert.False(t, v.strictMode)
		assert.Equal(t, "1.29.0", v.k8sVersion)
	})
}

func TestValidator_ValidateApplication(t *testing.T) {
	tests := []struct {
		name       string
		app        *SymphonyApplication
		wantValid  bool
		wantScore  int
		wantErrors int
		wantWarns  int
		check      func(t *testing.T, report *ValidationReport)
	}{
		{
			name: "valid simple application",
			app: &SymphonyApplication{
				Name:     "ValidApp",
				Version:  "1.0",
				Consumer: "default",
				Services: []Service{
					{
						Name:       "testSvc",
						Executable: "/bin/test",
						Resources: ServiceResources{
							MinMemory: 256,
							MaxMemory: 512,
							MinCPU:     100,
							MaxCPU:     200,
						},
						Instances: InstanceConfig{
							MinInstances: 1,
							MaxInstances: 3,
							InitialInstances: 1,
						},
					},
				},
				Scheduling: SchedulingPolicy{
					Policy:   "fair",
					Priority: 100,
				},
				SSMConfig: SessionManagerConfig{
					Enabled:        true,
					MaxSessions:    10,
					TaskRetryCount: 3,
				},
			},
			wantValid:  true,
			wantScore:  100,
			wantErrors: 0,
			wantWarns:  0,
		},
		{
			name: "missing application name",
			app: &SymphonyApplication{
				Name: "",
				Services: []Service{
					{Name: "svc", Executable: "/bin/test",
						Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500}},
				},
			},
			wantValid:  false,
			wantScore:  60, // 100 - 20 - 20 for two errors
			wantErrors: 2,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Errors[0].Message, "Application name is required")
			},
		},
		{
			name: "missing_consumer",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "",
				Services: []Service{
					{Name: "svc", Executable: "/bin/test",
						Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500}},
				},
			},
			wantValid:  false,
			wantScore:  80, // 100 - 20 for missing consumer error
			wantErrors: 1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Errors[0].Message, "Consumer name is required")
			},
		},
		{
			name: "service without name",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{Name: "", Executable: "/bin/test",
						Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500}},
				},
			},
			wantValid:  false,
			wantScore:  80, // 100 - 20 for missing service name error
			wantErrors: 1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Errors[0].Message, "Service name is required")
			},
		},
		{
			name: "service without executable",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{Name: "svc", Executable: "",
						Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500}},
				},
			},
			wantValid:  false,
			wantScore:  80, // 100 - 20 for missing executable error
			wantErrors: 1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Errors[0].Message, "Service executable is required")
			},
		},
		{
			name: "invalid instance configuration",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{
						Name:       "svc",
						Executable: "/bin/test",
						Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500},
						Instances: InstanceConfig{
							MinInstances: 5,
							MaxInstances: 2,
						},
					},
				},
			},
			wantValid:  false,
			wantScore:  80, // 100 - 20 for invalid instance config error
			wantErrors: 1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Errors[0].Message, "MaxInstances less than MinInstances")
			},
		},
		{
			name: "invalid memory limits",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{
						Name:       "svc",
						Executable: "/bin/test",
						Resources: ServiceResources{
							MinMemory: 8192,
							MaxMemory: 4096,
							MaxCPU:    500,
						},
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
					},
				},
			},
			wantValid:  false,
			wantScore:  80, // 100 - 20 for invalid memory limits error
			wantErrors: 1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Errors[0].Message, "MinMemory exceeds MaxMemory")
			},
		},
		{
			name: "missing max memory - warning",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{
						Name:       "svc",
						Executable: "/bin/test",
						Resources: ServiceResources{
							MinMemory: 2048,
							MaxMemory: 0,
							MaxCPU:    500,
						},
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
					},
				},
			},
			wantValid:  true,
			wantScore:  95, // 100 - 5 for warning
			wantWarns:  1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Warnings[0].Message, "No maximum memory limit specified")
			},
		},
		{
			name: "invalid custom resource count",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{
						Name:       "svc",
						Executable: "/bin/test",
						Resources: ServiceResources{
							MaxMemory: 1024,
							MaxCPU:    500,
							CustomResources: []CustomResource{
								{Type: "GPU", Count: 0},
							},
						},
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
					},
				},
			},
			wantValid:  false,
			wantScore:  80, // 100 - 20 for invalid custom resource count error
			wantErrors: 1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Errors[0].Message, "Custom resource count must be positive")
			},
		},
		{
			name: "unknown custom resource type - warning",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{
						Name:       "svc",
						Executable: "/bin/test",
						Resources: ServiceResources{
							MaxMemory: 1024,
							MaxCPU:    500,
							CustomResources: []CustomResource{
								{Type: "UNKNOWN_ACCELERATOR", Count: 1},
							},
						},
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
					},
				},
			},
			wantValid:  true,
			wantScore:  95, // 100 - 5 for unknown resource warning
			wantWarns:  1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Warnings[0].Message, "may not be available")
			},
		},
		{
			name: "invalid scheduling policy - warning",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{Name: "svc", Executable: "/bin/test",
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
						Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500}},
				},
				Scheduling: SchedulingPolicy{
					Policy: "invalid_policy",
				},
			},
			wantValid:  true,
			wantScore:  95, // 100 - 5 for invalid policy warning
			wantWarns:  1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Warnings[0].Message, "Unknown scheduling policy")
			},
		},
		{
			name: "negative values in SSM config",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{Name: "svc", Executable: "/bin/test",
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
						Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500}},
				},
				SSMConfig: SessionManagerConfig{
					MaxSessions:    -1,
					TaskRetryCount: -1,
				},
			},
			wantValid:  false,
			wantScore:  60, // 100 - 20 - 20 for two SSM config errors
			wantErrors: 2,
		},
		{
			name: "invalid SIM restart policy - warning",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{Name: "svc", Executable: "/bin/test",
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
						Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500}},
				},
				SIMConfig: ServiceInstanceConfig{
					RestartPolicy: "invalid_policy",
				},
			},
			wantValid:  true,
			wantScore:  95, // 100 - 5 for invalid policy warning
			wantWarns:  1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Warnings[0].Message, "Unknown restart policy")
			},
		},
		{
			name: "invalid HA failover mode - warning",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{Name: "svc", Executable: "/bin/test",
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
						Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500}},
				},
				HighAvailability: HAConfig{
					Enabled:      true,
					FailoverMode: "invalid_mode",
				},
			},
			wantValid:  true,
			wantScore:  95, // 100 - 5 for invalid failover mode warning
			wantWarns:  1,
			check: func(t *testing.T, report *ValidationReport) {
				assert.Contains(t, report.Warnings[0].Message, "Unknown failover mode")
			},
		},
		{
			name: "multiple services with issues",
			app: &SymphonyApplication{
				Name:     "TestApp",
				Consumer: "default",
				Services: []Service{
					{Name: "goodSvc", Executable: "/bin/test",
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
						Resources: ServiceResources{MinMemory: 512, MinCPU: 250, MaxMemory: 1024, MaxCPU: 500}},
					{Name: "badSvc", Executable: "",
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1}},
					{Name: "anotherSvc", Executable: "/bin/test2",
						Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
						Resources: ServiceResources{MinMemory: 256, MinCPU: 100, MaxMemory: 512, MaxCPU: 250}},
				},
			},
			wantValid:  false,
			wantScore:  80, // 100 - 20 for missing executable error
			wantErrors: 1, // Missing executable
			wantWarns:  0, // No warnings because validation returns early for badSvc
			check: func(t *testing.T, report *ValidationReport) {
				assert.Len(t, report.Errors, 1)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := NewValidator(WithValidatorStrictMode(true))
			report := v.ValidateApplication(tt.app)

			assert.Equal(t, tt.wantValid, report.Valid)
			assert.Equal(t, tt.wantScore, report.CompatibilityScore)
			assert.Len(t, report.Errors, tt.wantErrors)
			assert.Len(t, report.Warnings, tt.wantWarns)

			if tt.check != nil {
				tt.check(t, report)
			}
		})
	}
}

func TestValidator_ValidateCluster(t *testing.T) {
	tests := []struct {
		name      string
		cluster   *ClusterInfo
		wantValid bool
		wantWarns int
	}{
		{
			name: "valid cluster",
			cluster: &ClusterInfo{
				Name:          "test-cluster",
				Host:          "mgmt.example.com",
				Port:          8080,
				TotalSlots:    1000,
				UsedSlots:     500,
				ConsumerCount: 5,
			},
			wantValid: true,
			wantWarns: 0,
		},
		{
			name: "cluster without name",
			cluster: &ClusterInfo{
				Name: "",
			},
			wantValid: false,
			wantWarns: 2, // Missing host and total slots warnings
		},
		{
			name: "cluster without host",
			cluster: &ClusterInfo{
				Name:       "test-cluster",
				TotalSlots: 100,
			},
			wantValid: true,
			wantWarns: 1, // Missing host warning
		},
		{
			name: "cluster with zero slots",
			cluster: &ClusterInfo{
				Name: "test-cluster",
				Host: "example.com",
				TotalSlots: 0,
			},
			wantValid: true,
			wantWarns: 1, // Zero slots warning
		},
		{
			name: "cluster without consumers",
			cluster: &ClusterInfo{
				Name:          "test-cluster",
				Host:          "example.com",
				TotalSlots:    100,
				ConsumerCount: 0,
			},
			wantValid: true,
			wantWarns: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := NewValidator()
			report := v.ValidateCluster(tt.cluster)

			assert.Equal(t, tt.wantValid, report.Valid)
			assert.Len(t, report.Warnings, tt.wantWarns)
		})
	}
}

func TestValidator_ValidateMigrationPlan(t *testing.T) {
	v := NewValidator()

	plan := &MigrationPlan{
		Source: ClusterInfo{
			Name:          "symphony-cluster",
			Host:          "symphony.example.com",
			TotalSlots:    500,
			ConsumerCount: 2,
		},
		Applications: []SymphonyApplication{
			{
				Name:     "App1",
				Consumer: "default",
				Services: []Service{
					{
						Name: "svc1",
						Executable: "/bin/test",
						Resources: ServiceResources{
							MaxMemory: 1024,
							MaxCPU: 500,
						},
					},
				},
			},
		},
		Target: KubernetesCluster{
			Name:     "k8s-cluster",
			Endpoint: "https://k8s.example.com",
		},
		Namespace: "migrated",
		Strategy: MigrationStrategy{
			Type: "phased",
		},
		Schedule: MigrationSchedule{
			Phases: []MigrationPhase{
				{Name: "phase1", StartTime: epochTime(), Duration: 3600000000000},
			},
		},
	}

	report := v.ValidateMigrationPlan(plan)
	assert.True(t, report.Valid)
	assert.Equal(t, 100, report.CompatibilityScore)
}

func TestValidator_CalculateScore(t *testing.T) {
	tests := []struct {
		name         string
		errors       int
		warnings     int
		baseScore    int
		wantScore    int
		wantValid    bool
		strictMode   bool
	}{
		{
			name:      "perfect score",
			errors:    0,
			warnings:  0,
			baseScore: 100,
			wantScore: 100,
			wantValid: true,
		},
		{
			name:      "one error",
			errors:    1,
			warnings:  0,
			baseScore: 100,
			wantScore: 80, // 100 - 20
			wantValid: false,
		},
		{
			name:      "one warning",
			errors:    0,
			warnings:  1,
			baseScore: 100,
			wantScore: 95, // 100 - 5
			wantValid: true,
		},
		{
			name:      "multiple errors",
			errors:    3,
			warnings:  0,
			baseScore: 100,
			wantScore: 40, // 100 - 60
			wantValid: false,
		},
		{
			name:      "low score strict mode",
			errors:    0,
			warnings:  11, // Need more than 10 to get score below 50
			baseScore: 100,
			wantScore: 45, // 100 - 55
			wantValid: false,
			strictMode: true,
		},
		{
			name:      "low score non-strict mode",
			errors:    0,
			warnings:  10,
			baseScore: 100,
			wantScore: 50,
			wantValid: true, // Valid in non-strict mode with no errors
			strictMode: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := NewValidator(WithValidatorStrictMode(tt.strictMode))
			report := &ValidationReport{
				Valid:             true,
				CompatibilityScore: tt.baseScore,
			}

			for i := 0; i < tt.errors; i++ {
				report.Errors = append(report.Errors, ValidationIssue{Type: "error"})
			}
			for i := 0; i < tt.warnings; i++ {
				report.Warnings = append(report.Warnings, ValidationIssue{Type: "warning"})
			}

			v.calculateScore(report)

			assert.Equal(t, tt.wantScore, report.CompatibilityScore)
			if tt.wantValid {
				assert.True(t, report.Valid)
			} else {
				assert.False(t, report.Valid)
			}
		})
	}
}

// Test with actual profile files
func TestValidator_WithRealProfiles(t *testing.T) {
	tests := []struct {
		profileFile string
		wantValid   bool
		minScore    int
	}{
		{
			profileFile: "testdata/profiles/simple_app.xml",
			wantValid:   true,
			minScore:    90,
		},
		{
			profileFile: "testdata/profiles/complex_app.xml",
			wantValid:   true,
			minScore:    90,
		},
		{
			profileFile: "testdata/profiles/app_with_soam.xml",
			wantValid:   true,
			minScore:    80, // Lower score due to SOAM warnings
		},
		{
			profileFile: "testdata/profiles/invalid_profile.xml",
			wantValid:   false,
			minScore:    0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.profileFile, func(t *testing.T) {
			// Skip validation during parsing for profiles that intentionally have errors
			parser := NewParser(SkipValidation(true))
			app, err := parser.ParseProfile(tt.profileFile)
			require.NoError(t, err, "Profile should parse successfully")

			v := NewValidator()
			report := v.ValidateApplication(app)

			assert.Equal(t, tt.wantValid, report.Valid)
			assert.GreaterOrEqual(t, report.CompatibilityScore, tt.minScore,
				"Score should be at least %d for %s", tt.minScore, tt.profileFile)

			// Print report for debugging
			t.Logf("Profile: %s", tt.profileFile)
			t.Logf("  Valid: %v", report.Valid)
			t.Logf("  Score: %d", report.CompatibilityScore)
			t.Logf("  Errors: %d", len(report.Errors))
			t.Logf("  Warnings: %d", len(report.Warnings))
			t.Logf("  Recommendations: %d", len(report.Recommendations))

			for _, e := range report.Errors {
				t.Logf("  ERROR: %s - %s", e.Component, e.Message)
			}
			for _, w := range report.Warnings {
				t.Logf("  WARNING: %s - %s", w.Component, w.Message)
			}
		})
	}
}

// Helper function
func epochTime() time.Time {
	return time.Unix(0, 0)
}
