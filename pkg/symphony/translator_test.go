package symphony

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTranslator(t *testing.T) {
	t.Run("default options", func(t *testing.T) {
		trans := NewTranslator()

		assert.Equal(t, "symphony-migrated", trans.namespace)
		assert.Equal(t, "meta", trans.scheduler)
		assert.Equal(t, "standard", trans.storageClass)
		assert.False(t, trans.preserveNetwork)
		assert.True(t, trans.enableRBAC)
		assert.True(t, trans.enableNetworkPolicy)
	})

	t.Run("with options", func(t *testing.T) {
		trans := NewTranslator(
			WithNamespace("production"),
			WithScheduler("volcano"),
			WithStorageClass("fast-ssd"),
			PreserveNetwork(true),
			EnableRBAC(false),
			EnableNetworkPolicy(false),
		)

		assert.Equal(t, "production", trans.namespace)
		assert.Equal(t, "volcano", trans.scheduler)
		assert.Equal(t, "fast-ssd", trans.storageClass)
		assert.True(t, trans.preserveNetwork)
		assert.False(t, trans.enableRBAC)
		assert.False(t, trans.enableNetworkPolicy)
	})
}

func TestTranslator_TranslateToKubernetes(t *testing.T) {
	tests := []struct {
		name       string
		profileXML string
		options    []TranslatorOption
		validate   func(t *testing.T, app *SymphonyApplication, manifests *GeneratedManifests)
	}{
		{
			name: "simple application",
			profileXML: `<?xml version="1.0"?>
<application name="TestApp" version="1.0" consumer="default">
	<scheduling policy="fair" priority="100">
		<queueName>default</queueName>
	</scheduling>
	<service name="testSvc" containerType="sync">
		<executable>/bin/test</executable>
		<resources>
			<minMemory>256</minMemory>
			<maxMemory>512</maxMemory>
		</resources>
		<instances min="1" max="1" initial="1"/>
	</service>
</application>`,
			validate: func(t *testing.T, app *SymphonyApplication, manifests *GeneratedManifests) {
				// Check namespace
				assert.Contains(t, manifests.Namespace, "name: symphony-migrated")
				assert.Contains(t, manifests.Namespace, "quantumhpc.io/scheduler: meta")

				// Check service account
				assert.Len(t, manifests.ServiceAccounts, 1)
				assert.Contains(t, manifests.ServiceAccounts[0], "name: testapp")

				// Check RBAC
				assert.Len(t, manifests.RBAC, 2) // Role + RoleBinding

				// Check ConfigMap
				assert.Len(t, manifests.ConfigMaps, 1)
				assert.Contains(t, manifests.ConfigMaps[0], "application.name: \"TestApp\"")

				// Check Service
				assert.Len(t, manifests.Services, 1)

				// Check Workload (Job for sync container)
				assert.Len(t, manifests.Workloads, 1)
				assert.Contains(t, manifests.Workloads[0], "kind: Job")

				// Check ResourceQuota
				assert.Len(t, manifests.ResourceQuotas, 1)

				// Check LimitRange
				assert.Len(t, manifests.LimitRanges, 1)

				// Check NetworkPolicy
				assert.Len(t, manifests.NetworkPolicies, 1)
			},
		},
		{
			name: "async service creates deployment",
			profileXML: `<?xml version="1.0"?>
<application name="AsyncApp" version="1.0" consumer="default">
	<scheduling policy="fair"></scheduling>
	<service name="asyncSvc" containerType="async">
		<executable>/bin/async</executable>
		<instances min="2" max="5" initial="3"/>
	</service>
</application>`,
			validate: func(t *testing.T, app *SymphonyApplication, manifests *GeneratedManifests) {
				assert.Len(t, manifests.Workloads, 1)
				assert.Contains(t, manifests.Workloads[0], "kind: Deployment")
				assert.Contains(t, manifests.Workloads[0], "replicas: 3")
			},
		},
		{
			name: "GPU resources are included",
			profileXML: `<?xml version="1.0"?>
<application name="GPUApp" version="1.0" consumer="default">
	<scheduling policy="fair"></scheduling>
	<service name="gpuSvc" containerType="sync">
		<executable>/bin/train</executable>
		<resources>
			<customResource type="GPU" vendor="NVIDIA" count="4"/>
		</resources>
		<instances min="1" max="1" initial="1"/>
	</service>
</application>`,
			validate: func(t *testing.T, app *SymphonyApplication, manifests *GeneratedManifests) {
				assert.Contains(t, manifests.Workloads[0], "nvidia.com/gpu: \"4\"")
			},
		},
		{
			name: "volcano scheduler annotations",
			profileXML: `<?xml version="1.0"?>
<application name="VolcanoApp" version="1.0" consumer="default">
	<scheduling policy="fair" priority="500">
		<queueName>gpu-queue</queueName>
		<gangScheduling>true</gangScheduling>
	</scheduling>
	<service name="svc" containerType="sync">
		<executable>/bin/test</executable>
		<instances min="1" max="1" initial="1"/>
	</service>
</application>`,
			options: []TranslatorOption{WithScheduler("volcano")},
			validate: func(t *testing.T, app *SymphonyApplication, manifests *GeneratedManifests) {
				assert.Contains(t, manifests.Workloads[0], "volcano.sh/gang-scheduling: \"true\"")
				assert.Contains(t, manifests.Workloads[0], "volcano.sh/queue-name: \"gpu-queue\"")
				assert.Contains(t, manifests.Workloads[0], "volcano.sh/task-priority: \"500\"")
			},
		},
		{
			name: "custom namespace",
			profileXML: `<?xml version="1.0"?>
<application name="CustomNS" version="1.0" consumer="default">
	<scheduling policy="fair"></scheduling>
	<service name="svc" containerType="sync">
		<executable>/bin/test</executable>
		<instances min="1" max="1" initial="1"/>
	</service>
</application>`,
			options: []TranslatorOption{WithNamespace("production")},
			validate: func(t *testing.T, app *SymphonyApplication, manifests *GeneratedManifests) {
				assert.Contains(t, manifests.Namespace, "name: production")
				assert.Contains(t, manifests.ServiceAccounts[0], "namespace: production")
			},
		},
		{
			name: "RBAC disabled",
			profileXML: `<?xml version="1.0"?>
<application name="NoRBAC" version="1.0" consumer="default">
	<scheduling policy="fair"></scheduling>
	<service name="svc" containerType="sync">
		<executable>/bin/test</executable>
		<instances min="1" max="1" initial="1"/>
	</service>
</application>`,
			options: []TranslatorOption{EnableRBAC(false)},
			validate: func(t *testing.T, app *SymphonyApplication, manifests *GeneratedManifests) {
				assert.Empty(t, manifests.ServiceAccounts)
				assert.Empty(t, manifests.RBAC)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser := NewParser(SkipValidation(true))
			app, err := parser.ParseProfileFromString(tt.profileXML)
			require.NoError(t, err)

			trans := NewTranslator(tt.options...)
			manifests, err := trans.TranslateToKubernetes(app)
			require.NoError(t, err)

			require.NotNil(t, manifests)
			if tt.validate != nil {
				tt.validate(t, app, manifests)
			}
		})
	}
}

func TestTranslator_GenerateNamespace(t *testing.T) {
	trans := NewTranslator(WithNamespace("test-ns"))
	result := trans.generateNamespace()

	assert.Contains(t, result, "name: test-ns")
	assert.Contains(t, result, "quantumhpc.io/scheduler: meta")
}

func TestTranslator_GenerateSchedulerAnnotations(t *testing.T) {
	tests := []struct {
		name       string
		scheduler  string
		app        *SymphonyApplication
		svc        *Service
		mustContain []string
		mustNotContain []string
	}{
		{
			name:      "volcano with gang scheduling",
			scheduler: "volcano",
			app: &SymphonyApplication{
				Scheduling: SchedulingPolicy{
					QueueName:      "test-queue",
					GangScheduling: true,
					Priority:       100,
				},
			},
			svc: &Service{},
			mustContain: []string{
				"volcano.sh/gang-scheduling: \"true\"",
				"volcano.sh/queue-name: \"test-queue\"",
				"volcano.sh/task-priority: \"100\"",
			},
		},
		{
			name:      "kueue annotations",
			scheduler: "kueue",
			app: &SymphonyApplication{
				Scheduling: SchedulingPolicy{
					QueueName:      "kueue-queue",
					GangScheduling: true,
				},
			},
			svc: &Service{},
			mustContain: []string{
				"kueue.x-k8s.io/queue-name: kueue-queue",
				"kueue.x-k8s.io/gang-scheduling: \"true\"",
			},
		},
		{
			name:      "yunikorn annotations",
			scheduler: "yunikorn",
			app: &SymphonyApplication{
				Scheduling: SchedulingPolicy{
					QueueName:      "yunikorn-queue",
					GangScheduling: true,
				},
			},
			svc: &Service{},
			mustContain: []string{
				"yunikorn.apache.org/queue-name: \"yunikorn-queue\"",
				"yunikorn.apache.org/gang-scheduling: \"true\"",
			},
		},
		{
			name:      "meta scheduler annotations",
			scheduler: "meta",
			app: &SymphonyApplication{
				Scheduling: SchedulingPolicy{
					QueueName:      "meta-queue",
					GangScheduling: true,
					Priority:       200,
					Preemptive:     true,
				},
			},
			svc: &Service{},
			mustContain: []string{
				"quantumhpc.io/gang-scheduling: \"true\"",
				"quantumhpc.io/queue-name: \"meta-queue\"",
				"quantumhpc.io/priority: \"200\"",
				"quantumhpc.io/preemptible: \"true\"",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trans := NewTranslator(WithScheduler(tt.scheduler))
			result := trans.generateSchedulerAnnotations(tt.app, tt.svc)

			for _, mustContain := range tt.mustContain {
				assert.Contains(t, result, mustContain)
			}
			for _, mustNotContain := range tt.mustNotContain {
				assert.NotContains(t, result, mustNotContain)
			}
		})
	}
}

func TestTranslator_GenerateWorkload(t *testing.T) {
	tests := []struct {
		name       string
		svc        *Service
		kind       string // "Job" or "Deployment"
		mustContain []string
	}{
		{
			name: "sync service creates Job",
			svc: &Service{
				Name:         "sync-job",
				ContainerType: "sync",
				Executable:   "/bin/job",
				Resources: ServiceResources{
					MinMemory: 2048,
					MaxMemory: 4096,
					MinCPU:     500,
					MaxCPU:     1000,
				},
				Instances: InstanceConfig{
					MinInstances: 1,
					MaxInstances: 1,
					InitialInstances: 1,
				},
			},
			kind: "Job",
			mustContain: []string{
				"kind: Job",
				"name: testapp-sync-job",
				"/bin/job",
				"memory: \"2048Mi\"",
				"cpu: \"500m\"",
			},
		},
		{
			name: "async service creates Deployment",
			svc: &Service{
				Name:         "async-deploy",
				ContainerType: "async",
				Executable:   "/bin/server",
				Instances: InstanceConfig{
					InitialInstances: 3,
				},
			},
			kind: "Deployment",
			mustContain: []string{
				"kind: Deployment",
				"name: testapp-async-deploy",
				"replicas: 3",
				"/bin/server",
			},
		},
		{
			name: "multi-instance sync service creates Deployment",
			svc: &Service{
				Name:         "multi-instance",
				ContainerType: "sync",
				Executable:   "/bin/service",
				Instances: InstanceConfig{
					MinInstances: 2,
					MaxInstances: 10,
					InitialInstances: 5,
				},
			},
			kind: "Deployment",
			mustContain: []string{
				"kind: Deployment",
				"replicas: 5",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := &SymphonyApplication{Name: "TestApp"}
			trans := NewTranslator()

			workload, err := trans.generateWorkload(app, tt.svc)
			require.NoError(t, err)

			assert.Contains(t, workload, tt.kind)
			for _, mustContain := range tt.mustContain {
				assert.Contains(t, workload, mustContain)
			}
		})
	}
}

func TestTranslator_GenerateEnvironmentVariables(t *testing.T) {
	app := &SymphonyApplication{
		Name: "TestApp",
		Scheduling: SchedulingPolicy{
			QueueName: "test-queue",
		},
	}

	svc := &Service{
		Name: "testSvc",
		Environment: []EnvVar{
			{Name: "VAR1", Value: "value1"},
			{Name: "VAR2", Value: "value2"},
		},
	}

	trans := NewTranslator()
	workload, err := trans.generateDeployment(app, svc)
	require.NoError(t, err)

	assert.Contains(t, workload, "name: VAR1")
	assert.Contains(t, workload, "value: \"value1\"")
	assert.Contains(t, workload, "name: VAR2")
	assert.Contains(t, workload, "value: \"value2\"")
}

func TestTranslator_GenerateSessionManagerConfig(t *testing.T) {
	app := &SymphonyApplication{
		Name: "TestApp",
		SSMConfig: SessionManagerConfig{
			Enabled:         true,
			TaskRetryCount:  3,
			SessionTimeout:  7200_000_000_000, // 2 hours in nanoseconds
		},
	}

	trans := NewTranslator()
	job, err := trans.generateJob(app, &Service{
		Name:       "testSvc",
		Executable: "/bin/test",
		Instances:  InstanceConfig{MinInstances: 1, MaxInstances: 1, InitialInstances: 1},
	})
	require.NoError(t, err)

	assert.Contains(t, job, "backoffLimit: 3")
	assert.Contains(t, job, "activeDeadlineSeconds:")
}

func TestRenderTemplate(t *testing.T) {
	tmplStr := `apiVersion: v1
kind: ConfigMap
metadata:
  name: {{ .Name }}
data:
  key: "{{ .Value }}"`

	data := struct {
		Name  string
		Value string
	}{
		Name:  "test-cm",
		Value: "test-value",
	}

	result, err := RenderTemplate(tmplStr, data)
	require.NoError(t, err)

	assert.Contains(t, result, "name: test-cm")
	assert.Contains(t, result, "key: \"test-value\"")

	// Invalid template should error
	_, err = RenderTemplate("{{ .Invalid }}", data)
	assert.Error(t, err)
}

// Test with actual profile files
func TestTranslator_WithRealProfiles(t *testing.T) {
	profileFiles := []string{
		"testdata/profiles/simple_app.xml",
		"testdata/profiles/complex_app.xml",
		"testdata/profiles/app_with_soam.xml",
	}

	for _, profileFile := range profileFiles {
		t.Run(profileFile, func(t *testing.T) {
			parser := NewParser()
			app, err := parser.ParseProfile(profileFile)
			require.NoError(t, err)

			trans := NewTranslator()
			manifests, err := trans.TranslateToKubernetes(app)
			require.NoError(t, err)

			// Validate basic structure
			assert.NotEmpty(t, manifests.Namespace)
			assert.NotEmpty(t, manifests.ServiceAccounts)
			assert.NotEmpty(t, manifests.ConfigMaps)
			assert.NotEmpty(t, manifests.Workloads)
			assert.NotEmpty(t, manifests.ResourceQuotas)
			assert.NotEmpty(t, manifests.LimitRanges)
			assert.NotEmpty(t, manifests.NetworkPolicies)

			// Verify YAML is valid by checking document markers
			allManifests := formatAllManifests(manifests)
			assert.Contains(t, allManifests, "apiVersion:")
			assert.Contains(t, allManifests, "kind:")
		})
	}
}

func TestTranslator_TranslateAll(t *testing.T) {
	t.Run("multiple applications", func(t *testing.T) {
		app1 := &SymphonyApplication{
			Name:     "App1",
			Consumer: "default",
			Services: []Service{
				{Name: "svc1", Executable: "/bin/test",
					Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
					Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500}},
			},
		}
		app2 := &SymphonyApplication{
			Name:     "App2",
			Consumer: "default",
			Services: []Service{
				{Name: "svc2", Executable: "/bin/test",
					Instances: InstanceConfig{MinInstances: 1, MaxInstances: 1},
					Resources: ServiceResources{MaxMemory: 1024, MaxCPU: 500}},
			},
		}

		trans := NewTranslator()
		manifests, err := trans.TranslateAll([]*SymphonyApplication{app1, app2})
		require.NoError(t, err)

		// Should have namespace, configs, services, and workloads for both apps
		assert.NotEmpty(t, manifests.Namespace)
		assert.Len(t, manifests.ConfigMaps, 2)
		assert.Len(t, manifests.Workloads, 2)
		assert.Contains(t, manifests.Namespace, "name: symphony-migrated")
	})
}

func TestParser_ParseDeployment(t *testing.T) {
	t.Run("deployment descriptor", func(t *testing.T) {
		// Create a test deployment.xml file
		tmpDir := t.TempDir()
		deploymentPath := filepath.Join(tmpDir, "deployment.xml")
		content := `<?xml version="1.0"?>
<deployment name="testDeployment">
	<service name="testService">
		<executable>/bin/test</executable>
	</service>
</deployment>`
		err := os.WriteFile(deploymentPath, []byte(content), 0644)
		require.NoError(t, err)

		parser := NewParser()
		deployment, err := parser.ParseDeployment(deploymentPath)
		require.NoError(t, err)
		assert.Equal(t, "testDeployment", deployment.Name)
		assert.Len(t, deployment.Services, 1)
	})

	t.Run("non-existent file", func(t *testing.T) {
		parser := NewParser()
		_, err := parser.ParseDeployment("/nonexistent/file.xml")
		assert.Error(t, err)
	})
}

func TestParser_ParseServiceDescriptor(t *testing.T) {
	t.Run("service descriptor", func(t *testing.T) {
		// Create a test sd.xml file
		tmpDir := t.TempDir()
		servicePath := filepath.Join(tmpDir, "sd.xml")
		content := `<?xml version="1.0"?>
<service name="testService">
	<description>Test service</description>
	<container>
		<image>test:latest</image>
	</container>
</service>`
		err := os.WriteFile(servicePath, []byte(content), 0644)
		require.NoError(t, err)

		parser := NewParser()
		service, err := parser.ParseServiceDescriptor(servicePath)
		require.NoError(t, err)
		assert.Equal(t, "testService", service.Name)
		assert.Equal(t, "Test service", service.Description)
	})

	t.Run("non-existent file", func(t *testing.T) {
		parser := NewParser()
		_, err := parser.ParseServiceDescriptor("/nonexistent/sd.xml")
		assert.Error(t, err)
	})
}

func TestParser_DetectSymphonyVersion(t *testing.T) {
	t.Run("with version file", func(t *testing.T) {
		tmpDir := t.TempDir()
		versionPath := filepath.Join(tmpDir, "version")
		err := os.WriteFile(versionPath, []byte("1.2.3"), 0644)
		require.NoError(t, err)

		parser := NewParser()
		version, err := parser.detectSymphonyVersion(tmpDir)
		require.NoError(t, err)
		assert.Equal(t, "1.2.3", version)
	})

	t.Run("without version file", func(t *testing.T) {
		tmpDir := t.TempDir()

		parser := NewParser()
		version, err := parser.detectSymphonyVersion(tmpDir)
		require.NoError(t, err)
		assert.Equal(t, "unknown", version)
	})
}

func TestParser_ParseBundle(t *testing.T) {
	t.Run("valid bundle", func(t *testing.T) {
		tmpDir := t.TempDir()

		// Create profiles directory
		profilesDir := filepath.Join(tmpDir, "profiles")
		err := os.Mkdir(profilesDir, 0755)
		require.NoError(t, err)

		// Create profile in profiles subdirectory
		profilePath := filepath.Join(profilesDir, "profile.xml")
		profileContent := `<?xml version="1.0"?>
<application name="TestApp" version="1.0" consumer="default">
	<scheduling policy="fair"></scheduling>
	<service name="svc" containerType="sync">
		<executable>/bin/test</executable>
		<instances min="1" max="1" initial="1"/>
	</service>
</application>`
		err = os.WriteFile(profilePath, []byte(profileContent), 0644)
		require.NoError(t, err)

		parser := NewParser(SkipValidation(true))
		bundle, err := parser.ParseBundle(tmpDir)
		require.NoError(t, err)
		assert.Equal(t, "TestApp", bundle.Applications[0].Name)
	})

	t.Run("invalid bundle path", func(t *testing.T) {
		parser := NewParser()
		_, err := parser.ParseBundle("/nonexistent/bundle")
		assert.Error(t, err)
	})
}

// Helper function for testing
func formatAllManifests(m *GeneratedManifests) string {
	var parts []string
	parts = append(parts, m.Namespace)
	parts = append(parts, m.ServiceAccounts...)
	parts = append(parts, m.RBAC...)
	parts = append(parts, m.ConfigMaps...)
	parts = append(parts, m.Services...)
	parts = append(parts, m.Workloads...)
	parts = append(parts, m.NetworkPolicies...)
	return strings.Join(parts, "\n---\n")
}
