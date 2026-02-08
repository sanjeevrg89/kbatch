package symphony

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParser_ParseProfile(t *testing.T) {
	tests := []struct {
		name        string
		profileFile string
		wantErr     bool
		errContains string
		validateApp func(t *testing.T, app *SymphonyApplication)
	}{
		{
			name:        "simple application profile",
			profileFile: "testdata/profiles/simple_app.xml",
			wantErr:     false,
			validateApp: func(t *testing.T, app *SymphonyApplication) {
				assert.Equal(t, "SampleApp", app.Name)
				assert.Equal(t, "1.0", app.Version)
				assert.Equal(t, "default", app.Consumer)
				assert.Len(t, app.Services, 1)

				svc := app.Services[0]
				assert.Equal(t, "computeService", svc.Name)
				assert.Equal(t, "/usr/bin/python3", svc.Executable)
				assert.Equal(t, "/opt/app", svc.WorkingDir)
				assert.Equal(t, "sync", svc.ContainerType)
				assert.Equal(t, 2048, svc.Resources.MinMemory)
				assert.Equal(t, 4096, svc.Resources.MaxMemory)
				assert.Equal(t, 1, svc.Instances.MinInstances)
			},
		},
		{
			name:        "complex application with GPU",
			profileFile: "testdata/profiles/complex_app.xml",
			wantErr:     false,
			validateApp: func(t *testing.T, app *SymphonyApplication) {
				assert.Equal(t, "ComplexMLApp", app.Name)
				assert.Equal(t, "2.0", app.Version)
				assert.Equal(t, "ml-team", app.Consumer)
				assert.Len(t, app.Services, 3)

				// Check trainer service with GPU
				trainer := app.Services[1]
				assert.Equal(t, "trainer", trainer.Name)
				assert.Len(t, trainer.Resources.CustomResources, 1)
				assert.Equal(t, "GPU", trainer.Resources.CustomResources[0].Type)
				assert.Equal(t, "NVIDIA", trainer.Resources.CustomResources[0].Vendor)
				assert.Equal(t, 4, trainer.Resources.CustomResources[0].Count)

				// Check HA config
				assert.True(t, app.HighAvailability.Enabled)
				assert.Equal(t, "automatic", app.HighAvailability.FailoverMode)
				assert.True(t, app.HighAvailability.Checkpointing)
			},
		},
		{
			name:        "SOAM application",
			profileFile: "testdata/profiles/app_with_soam.xml",
			wantErr:     false,
			validateApp: func(t *testing.T, app *SymphonyApplication) {
				assert.Equal(t, "SOAMApplication", app.Name)
				assert.True(t, app.SSMConfig.Enabled)
				assert.True(t, app.SIMConfig.Enabled)
				assert.Equal(t, "com.ibm.soam.client.api.ServiceAPIClass", app.SOAM.APIClass)
				assert.True(t, app.SOAM.Security.Authentication)
				assert.True(t, app.SOAM.Security.Encryption)

				// Check service with scaling policy
				svc := app.Services[0]
				assert.True(t, svc.Instances.ScalingPolicy.Enabled)
				assert.Equal(t, "queueDepth", svc.Instances.ScalingPolicy.Metric)
			},
		},
		{
			name:        "invalid profile - should fail validation",
			profileFile: "testdata/profiles/invalid_profile.xml",
			wantErr:     true,
			errContains: "validation failed",
		},
		{
			name:        "non-existent file",
			profileFile: "testdata/profiles/nonexistent.xml",
			wantErr:     true,
			errContains: "failed to read",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser := NewParser(
				WithStrictMode(true),
				SkipValidation(false),
			)

			app, err := parser.ParseProfile(tt.profileFile)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.errContains != "" {
					assert.Contains(t, err.Error(), tt.errContains)
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, app)
				if tt.validateApp != nil {
					tt.validateApp(t, app)
				}
			}
		})
	}
}

func TestParser_ParseProfile_SkipValidation(t *testing.T) {
	parser := NewParser(
		WithStrictMode(false),
		SkipValidation(true),
	)

	app, err := parser.ParseProfile("testdata/profiles/invalid_profile.xml")

	// Should parse without error when validation is skipped
	assert.NoError(t, err)
	assert.NotNil(t, app)
	assert.Equal(t, "InvalidApp", app.Name)
}

func TestParser_ParseProfileFromString(t *testing.T) {
	xmlContent := `<?xml version="1.0" encoding="UTF-8"?>
<application name="TestApp" version="1.0" consumer="test">
    <scheduling policy="fair">
        <queueName>default</queueName>
    </scheduling>
    <service name="testService" containerType="sync">
        <executable>/bin/test</executable>
        <instances min="1" max="1" initial="1"/>
    </service>
</application>`

	parser := NewParser()
	app, err := parser.ParseProfileFromString(xmlContent)

	require.NoError(t, err)
	assert.Equal(t, "TestApp", app.Name)
	assert.Len(t, app.Services, 1)
	assert.Equal(t, "testService", app.Services[0].Name)
}

func TestParser_ParseProfileDefaults(t *testing.T) {
	xmlContent := `<?xml version="1.0" encoding="UTF-8"?>
<application name="DefaultsTest">
    <service name="svc" containerType="sync">
        <executable>/bin/sh</executable>
    </service>
</application>`

	parser := NewParser(SkipValidation(true))
	app, err := parser.ParseProfileFromString(xmlContent)

	require.NoError(t, err)

	// Check defaults are set
	assert.Equal(t, "default", app.Consumer)
	assert.Equal(t, "fair", app.Scheduling.Policy)
	assert.Equal(t, 100, app.Scheduling.Priority)

	svc := app.Services[0]
	assert.Equal(t, 1, svc.Instances.MinInstances)
	assert.Equal(t, 1, svc.Instances.MaxInstances)
	assert.Equal(t, 1, svc.Instances.InitialInstances)
	assert.Equal(t, "sync", svc.ContainerType)
}

func TestParser_ParseMultipleProfiles(t *testing.T) {
	parser := NewParser()

	apps, err := parser.ParseMultipleProfiles("testdata/profiles")

	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(apps), 3, "Should parse at least 3 valid profiles")

	// Find and check simple app
	var simpleApp *SymphonyApplication
	for _, app := range apps {
		if app.Name == "SampleApp" {
			simpleApp = app
			break
		}
	}
	assert.NotNil(t, simpleApp, "Should find SampleApp")
}

func TestParser_ParseClusterFromDirectory(t *testing.T) {
	// Create a temporary cluster directory structure
	tmpDir := t.TempDir()

	// Create conf directory
	confDir := filepath.Join(tmpDir, "conf")
	err := os.MkdirAll(confDir, 0755)
	require.NoError(t, err)

	// Create ego.conf in conf directory
	egoConf := `# EGO Configuration
EGO_CLUSTER_NAME=test-cluster
EGO_MANAGEMENT_HOST=mgmt.example.com
EGO_MANAGEMENT_PORT=8080`
	err = os.WriteFile(filepath.Join(confDir, "ego.conf"), []byte(egoConf), 0644)
	require.NoError(t, err)

	parser := NewParser()
	info, err := parser.ParseClusterFromDirectory(tmpDir)

	require.NoError(t, err)
	assert.Equal(t, "test-cluster", info.Name)
	assert.Equal(t, "mgmt.example.com", info.Host)
}

func TestToK8sName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"simple", "simple"},
		{"CamelCase", "camelcase"},
		{"with_underscore", "with-underscore"},
		{"with space", "with-space"},
		{"with.special@chars!", "with.special-chars-a"},
		{"a", "a"},
		{"A", "a"},
		{"-leading", "a-leading"},
		{"trailing-", "trailing-a"},
		// Very long name should be truncated
		{string(make([]rune, 300)), "a" + strings.Repeat("-", 250) + "a"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := toK8sName(tt.input)
			assert.Equal(t, tt.expected, result)

			// Verify result is valid DNS-1123 subdomain
			assert.LessOrEqual(t, len(result), 253, "Result should be at most 253 characters")
			assert.NotEmpty(t, result, "Result should not be empty")

			// First char must be alphanumeric
			first := result[0]
			assert.True(t, (first >= 'a' && first <= 'z') || (first >= '0' && first <= '9'),
				"First character must be alphanumeric, got: %c", first)

			// Last char must be alphanumeric
			last := result[len(result)-1]
			assert.True(t, (last >= 'a' && last <= 'z') || (last >= '0' && last <= '9'),
				"Last character must be alphanumeric, got: %c", last)
		})
	}
}
