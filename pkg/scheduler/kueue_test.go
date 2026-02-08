// Package scheduler provides tests for Kueue scheduler implementation
package scheduler

import (
	"os"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"
)

// Test helper to create a fake client
func newFakeClient(objects ...runtime.Object) client.Client {
	scheme := runtime.NewScheme()
	_ = kueuev1beta1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	builder := fakeclient.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(objects...)
	return builder.Build()
}

func TestNewKueueScheduler(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")

	if scheduler == nil {
		t.Fatal("Expected non-nil scheduler")
	}

	if scheduler.namespace != "default" {
		t.Errorf("Expected namespace 'default', got '%s'", scheduler.namespace)
	}

	if scheduler.client == nil {
		t.Error("Expected client to be initialized")
	}

	// kubeClient can be nil in tests
	_ = scheduler.kubeClient
}

func TestKueueScheduler_TranslateSlurmToPolicy(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")

	tests := []struct {
		name     string
		spec     *slurm.JobSpec
		expected *SchedulingPolicy
	}{
		{
			name: "Single node job",
			spec: &slurm.JobSpec{
				Name:      "test-job",
				Nodes:     1,
				CPUsPerTask: 4,
				Memory:    "16G",
				Partition: "cpu-general",
				QOS:       "normal",
				Account:   "test-account",
				TimeLimit: 1 * time.Hour,
			},
			expected: &SchedulingPolicy{
				GangScheduling:  false,
				MinAvailable:    1,
				Account:         "test-account",
				Partition:       "cpu-general",
				QOS:             "normal",
				TimeLimit:       1 * time.Hour,
				MaxRetries:      3,
				RestartPolicy:   RestartOnFailure,
				BackfillEligible: true,
				ExclusiveNodes:  false,
			},
		},
		{
			name: "Multi-node job - gang scheduling",
			spec: &slurm.JobSpec{
				Name:      "multi-node-job",
				Nodes:     4,
				CPUsPerTask: 8,
				Memory:    "32G",
				Partition: "gpu-queue",
				QOS:       "high",
				Account:   "test-account",
				TimeLimit: 4 * time.Hour,
				Exclusive: true,
			},
			expected: &SchedulingPolicy{
				GangScheduling:  true,
				MinAvailable:    4,
				Account:         "test-account",
				Partition:       "gpu-queue",
				QOS:             "high",
				TimeLimit:       4 * time.Hour,
				MaxRetries:      3,
				RestartPolicy:   RestartOnFailure,
				BackfillEligible: false,
				ExclusiveNodes:  true,
			},
		},
		{
			name: "Large job - auto exclusive",
			spec: &slurm.JobSpec{
				Name:      "large-job",
				Nodes:     16,
				CPUsPerTask: 8,
				Memory:    "64G",
				Partition: "gpu-queue",
				QOS:       "urgent",
				Account:   "urgent-account",
				TimeLimit: 8 * time.Hour,
			},
			expected: &SchedulingPolicy{
				GangScheduling:  true,
				MinAvailable:    16,
				Account:         "urgent-account",
				Partition:       "gpu-queue",
				QOS:             "urgent",
				TimeLimit:       8 * time.Hour,
				MaxRetries:      3,
				RestartPolicy:   RestartOnFailure,
				BackfillEligible: false,
				ExclusiveNodes:  true,
			},
		},
		{
			name: "Short job - backfill eligible",
			spec: &slurm.JobSpec{
				Name:      "short-job",
				Nodes:     1,
				CPUsPerTask: 2,
				Memory:    "4G",
				Partition: "cpu-general",
				QOS:       "low",
				Account:   "test-account",
				TimeLimit: 30 * time.Minute,
			},
			expected: &SchedulingPolicy{
				GangScheduling:  false,
				MinAvailable:    1,
				Account:         "test-account",
				Partition:       "cpu-general",
				QOS:             "low",
				TimeLimit:       30 * time.Minute,
				MaxRetries:      3,
				RestartPolicy:   RestartOnFailure,
				BackfillEligible: true,
				ExclusiveNodes:  false,
			},
		},
		{
			name: "Job with dependencies",
			spec: &slurm.JobSpec{
				Name:        "dependent-job",
				Nodes:       1,
				CPUsPerTask: 4,
				Memory:      "8G",
				Partition:   "cpu-general",
				QOS:         "normal",
				Account:     "test-account",
				TimeLimit:   2 * time.Hour,
				Dependency:  "afterok:12345,afterany:67890",
			},
			expected: &SchedulingPolicy{
				GangScheduling:  false,
				MinAvailable:    1,
				Account:         "test-account",
				Partition:       "cpu-general",
				QOS:             "normal",
				TimeLimit:       2 * time.Hour,
				MaxRetries:      3,
				RestartPolicy:   RestartOnFailure,
				BackfillEligible: true,
				ExclusiveNodes:  false,
				DependsOn: []JobDependency{
					{Type: DependencyAfterOK, JobID: "12345"},
					{Type: DependencyAfterAny, JobID: "67890"},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy := scheduler.translateSlurmToPolicy(tt.spec)

			if policy.GangScheduling != tt.expected.GangScheduling {
				t.Errorf("Expected GangScheduling %v, got %v", tt.expected.GangScheduling, policy.GangScheduling)
			}

			if policy.MinAvailable != tt.expected.MinAvailable {
				t.Errorf("Expected MinAvailable %d, got %d", tt.expected.MinAvailable, policy.MinAvailable)
			}

			if policy.Account != tt.expected.Account {
				t.Errorf("Expected Account %s, got %s", tt.expected.Account, policy.Account)
			}

			if policy.Partition != tt.expected.Partition {
				t.Errorf("Expected Partition %s, got %s", tt.expected.Partition, policy.Partition)
			}

			if policy.QOS != tt.expected.QOS {
				t.Errorf("Expected QOS %s, got %s", tt.expected.QOS, policy.QOS)
			}

			if policy.BackfillEligible != tt.expected.BackfillEligible {
				t.Errorf("Expected BackfillEligible %v, got %v", tt.expected.BackfillEligible, policy.BackfillEligible)
			}

			if policy.ExclusiveNodes != tt.expected.ExclusiveNodes {
				t.Errorf("Expected ExclusiveNodes %v, got %v", tt.expected.ExclusiveNodes, policy.ExclusiveNodes)
			}

			if len(policy.DependsOn) != len(tt.expected.DependsOn) {
				t.Errorf("Expected %d dependencies, got %d", len(tt.expected.DependsOn), len(policy.DependsOn))
			}

			// Check preemption settings
			if tt.spec.QOS == "urgent" || tt.spec.QOS == "high" {
				if !policy.AllowPreemption {
					t.Error("Expected AllowPreemption to be true for urgent/high QOS")
				}
			}

			if tt.spec.QOS == "low" || tt.spec.QOS == "normal" {
				if !policy.CanBePreempted {
					t.Error("Expected CanBePreempted to be true for low/normal QOS")
				}
			}
		})
	}
}

func TestKueueScheduler_CalculatePriority(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")
	 // Scheduler already initialized above

	tests := []struct {
		name          string
		partition     string
		qos           string
		minPriority   int32
		maxPriority   int32
	}{
		{
			name:        "Interactive urgent",
			partition:   "interactive",
			qos:         "urgent",
			minPriority: 1900,
			maxPriority: 1900,
		},
		{
			name:        "GPU queue high",
			partition:   "gpu-queue",
			qos:         "high",
			minPriority: 800,
			maxPriority: 800,
		},
		{
			name:        "CPU general normal",
			partition:   "cpu-general",
			qos:         "normal",
			minPriority: 100,
			maxPriority: 100,
		},
		{
			name:        "GPU queue low",
			partition:   "gpu-queue",
			qos:         "low",
			minPriority: 300,
			maxPriority: 300,
		},
		{
			name:        "Unknown partition and QOS",
			partition:   "unknown",
			qos:         "unknown",
			minPriority: -200,
			maxPriority: 100, // Base priority for unknown partition + unknown QOS boost
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			priority := scheduler.calculatePriority(tt.partition, tt.qos)

			if priority < tt.minPriority || priority > tt.maxPriority {
				t.Errorf("Expected priority between %d and %d, got %d", tt.minPriority, tt.maxPriority, priority)
			}
		})
	}
}

func TestKueueScheduler_GetPreemptionPolicy(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")
	 // Scheduler already initialized above

	tests := []struct {
		name             string
		qos              string
		expectedPolicy   PreemptionPolicy
	}{
		{
			name:           "Urgent QOS",
			qos:            "urgent",
			expectedPolicy: PreemptionAny,
		},
		{
			name:           "High QOS",
			qos:            "high",
			expectedPolicy: PreemptionLowerPriority,
		},
		{
			name:           "Normal QOS",
			qos:            "normal",
			expectedPolicy: PreemptionLowerPriority,
		},
		{
			name:           "Low QOS",
			qos:            "low",
			expectedPolicy: PreemptionNever,
		},
		{
			name:           "Unknown QOS",
			qos:            "unknown",
			expectedPolicy: PreemptionNever,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy := scheduler.getPreemptionPolicy(tt.qos)

			if policy != tt.expectedPolicy {
				t.Errorf("Expected preemption policy %s, got %s", tt.expectedPolicy, policy)
			}
		})
	}
}

func TestKueueScheduler_ParseDependencies(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")
	 // Scheduler already initialized above

	tests := []struct {
		name           string
		depStr         string
		expectedDeps   int
		validateDeps   func(t *testing.T, deps []JobDependency)
	}{
		{
			name:         "Empty dependency",
			depStr:       "",
			expectedDeps: 0,
		},
		{
			name:         "Single afterok dependency",
			depStr:       "afterok:12345",
			expectedDeps: 1,
			validateDeps: func(t *testing.T, deps []JobDependency) {
				if deps[0].Type != DependencyAfterOK {
					t.Errorf("Expected type %s, got %s", DependencyAfterOK, deps[0].Type)
				}
				if deps[0].JobID != "12345" {
					t.Errorf("Expected JobID '12345', got '%s'", deps[0].JobID)
				}
			},
		},
		{
			name:         "Multiple dependencies",
			depStr:       "afterok:12345,afterany:67890",
			expectedDeps: 2,
			validateDeps: func(t *testing.T, deps []JobDependency) {
				if deps[0].Type != DependencyAfterOK {
					t.Errorf("Expected first type %s, got %s", DependencyAfterOK, deps[0].Type)
				}
				if deps[1].Type != DependencyAfterAny {
					t.Errorf("Expected second type %s, got %s", DependencyAfterAny, deps[1].Type)
				}
			},
		},
		{
			name:         "Dependency with multiple job IDs",
			depStr:       "afterok:12345+67890",
			expectedDeps: 2,
		},
		{
			name:         "All dependency types",
			depStr:       "after:1,afterok:2,afternotok:3,afterany:4,expand:5",
			expectedDeps: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := scheduler.parseDependencies(tt.depStr)

			if len(deps) != tt.expectedDeps {
				t.Errorf("Expected %d dependencies, got %d", tt.expectedDeps, len(deps))
			}

			if tt.validateDeps != nil {
				tt.validateDeps(t, deps)
			}
		})
	}
}

func TestKueueScheduler_GetPriorityClassName(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")
	 // Scheduler already initialized above

	tests := []struct {
		name              string
		qos               string
		expectedClassName string
	}{
		{
			name:              "Urgent QOS",
			qos:               "urgent",
			expectedClassName: "quantum-urgent",
		},
		{
			name:              "High QOS",
			qos:               "high",
			expectedClassName: "quantum-high",
		},
		{
			name:              "Normal QOS",
			qos:               "normal",
			expectedClassName: "quantum-normal",
		},
		{
			name:              "Low QOS",
			qos:               "low",
			expectedClassName: "quantum-low",
		},
		{
			name:              "Unknown QOS",
			qos:               "unknown",
			expectedClassName: "quantum-normal",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			className := scheduler.getPriorityClassName(tt.qos)

			if className != tt.expectedClassName {
				t.Errorf("Expected class name '%s', got '%s'", tt.expectedClassName, className)
			}
		})
	}
}

func TestKueueScheduler_BuildResourceRequests(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")
	 // Scheduler already initialized above

	tests := []struct {
		name         string
		spec         *slurm.JobSpec
		validateCPU  bool
		validateMem  bool
		validateGPU  bool
		validateEFA  bool
	}{
		{
			name: "CPU-only job",
			spec: &slurm.JobSpec{
				CPUsPerTask: 4,
				Memory:      "16G",
				Nodes:       1,
			},
			validateCPU: true,
			validateMem: true,
			validateGPU: false,
			validateEFA: false,
		},
		{
			name: "GPU job",
			spec: &slurm.JobSpec{
				CPUsPerTask: 8,
				Memory:      "32G",
				GPUsPerNode: 4,
				Nodes:       1,
			},
			validateCPU: true,
			validateMem: true,
			validateGPU: true,
			validateEFA: false,
		},
		{
			name: "Multi-node GPU job with EFA",
			spec: &slurm.JobSpec{
				CPUsPerTask: 8,
				Memory:      "32G",
				GPUsPerNode: 8,
				Nodes:       4,
			},
			validateCPU: true,
			validateMem: true,
			validateGPU: true,
			validateEFA: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resources := scheduler.buildResourceRequests(tt.spec)

			// Validate CPU
			if tt.validateCPU {
				cpu := resources.Cpu()
				if cpu == nil || cpu.Value() != int64(tt.spec.CPUsPerTask) {
					t.Errorf("Expected CPU %d, got %v", tt.spec.CPUsPerTask, cpu)
				}
			}

			// Validate Memory
			if tt.validateMem {
				mem := resources.Memory()
				if mem == nil {
					t.Error("Expected memory to be set")
				}
			}

			// Validate GPU
			if tt.validateGPU {
				gpu := resources["nvidia.com/gpu"]
				if gpu.IsZero() {
					t.Error("Expected GPU to be set")
				}
				if gpu.Value() != int64(tt.spec.GPUsPerNode) {
					t.Errorf("Expected GPU %d, got %d", tt.spec.GPUsPerNode, gpu.Value())
				}
			}

			// Validate EFA
			if tt.validateEFA {
				efa := resources["vpc.amazonaws.com/efa"]
				if efa.IsZero() {
					t.Error("Expected EFA to be set for multi-node job")
				}
			}
		})
	}
}

func TestKueueScheduler_WorkloadStateToJobState(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")
	 // Scheduler already initialized above

	tests := []struct {
		name             string
		conditions       []metav1.Condition
		expectedState    JobState
	}{
		{
			name:          "No conditions",
			conditions:    []metav1.Condition{},
			expectedState: JobStatePending,
		},
		{
			name: "Admitted condition",
			conditions: []metav1.Condition{
				{
					Type:   "Admitted",
					Status: metav1.ConditionTrue,
				},
			},
			expectedState: JobStateRunning,
		},
		{
			name: "Finished with success",
			conditions: []metav1.Condition{
				{
					Type:   "Finished",
					Status: metav1.ConditionTrue,
					Reason: "Success",
				},
			},
			expectedState: JobStateCompleted,
		},
		{
			name: "Finished with failure",
			conditions: []metav1.Condition{
				{
					Type:   "Finished",
					Status: metav1.ConditionTrue,
					Reason: "Error",
				},
			},
			expectedState: JobStateFailed,
		},
		{
			name: "Admitted but not finished",
			conditions: []metav1.Condition{
				{
					Type:   "Admitted",
					Status: metav1.ConditionTrue,
				},
				{
					Type:   "Finished",
					Status: metav1.ConditionFalse,
				},
			},
			expectedState: JobStateRunning,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := scheduler.workloadStateToJobState(tt.conditions)

			if state != tt.expectedState {
				t.Errorf("Expected state %s, got %s", tt.expectedState, state)
			}
		})
	}
}

func TestParseMemory(t *testing.T) {
	tests := []struct {
		name          string
		memStr        string
		expectError   bool
		checkQuantity bool
		minValue      int64
		maxValue      int64
	}{
		{
			name:          "Empty string - returns default",
			memStr:        "",
			expectError:   false,
			checkQuantity: true,
			minValue:      4 * 1024 * 1024 * 1024, // 4Gi default
			maxValue:      4 * 1024 * 1024 * 1024,
		},
		{
			name:          "Gigabytes with G suffix (decimal)",
			memStr:        "16G",
			expectError:   false,
			checkQuantity: true,
			minValue:      15 * 1000 * 1000 * 1000, // ~15GB
			maxValue:      17 * 1000 * 1000 * 1000, // ~17GB
		},
		{
			name:          "Gigabytes with GB suffix",
			memStr:        "32GB",
			expectError:   false,
			checkQuantity: true,
			minValue:      31 * 1000 * 1000 * 1000, // ~31GB
			maxValue:      33 * 1000 * 1000 * 1000, // ~33GB
		},
		{
			name:          "Megabytes with M suffix",
			memStr:        "4000M",
			expectError:   false,
			checkQuantity: true,
			minValue:      3999 * 1000 * 1000, // ~4GB
			maxValue:      4001 * 1000 * 1000,
		},
		{
			name:          "Kilobytes with K suffix",
			memStr:        "4000000K",
			expectError:   false,
			checkQuantity: true,
			minValue:      3999999 * 1024, // ~4GB binary
			maxValue:      4000001 * 1024,
		},
		{
			name:          "Standard Kubernetes format (binary)",
			memStr:        "4Gi",
			expectError:   false,
			checkQuantity: true,
			minValue:      4 * 1024 * 1024 * 1024, // 4Gi
			maxValue:      4 * 1024 * 1024 * 1024,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			quantity := parseMemory(tt.memStr)

			if tt.checkQuantity {
				value := quantity.Value()
				if value < tt.minValue || value > tt.maxValue {
					t.Errorf("Expected quantity between %d and %d, got %d", tt.minValue, tt.maxValue, value)
				}
			}
		})
	}
}

func TestNormalizeMemoryString(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "Lowercase g",
			input:    "16g",
			expected: "16G",
		},
		{
			name:     "With B suffix",
			input:    "16GB",
			expected: "16G",
		},
		{
			name:     "Lowercase with B",
			input:    "16gb",
			expected: "16G",
		},
		{
			name:     "Megabytes",
			input:    "4000m",
			expected: "4000M",
		},
		{
			name:     "Megabytes with B",
			input:    "4000MB",
			expected: "4000M",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeMemoryString(tt.input)

			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestGetUser(t *testing.T) {
	// Save original environment variables
	oldQuantumUser := os.Getenv("QUANTUM_USER")
	oldUser := os.Getenv("USER")
	oldLogname := os.Getenv("LOGNAME")
	oldServiceAccount := os.Getenv("KUBERNETES_SERVICE_ACCOUNT_NAME")
	defer func() {
		os.Setenv("QUANTUM_USER", oldQuantumUser)
		os.Setenv("USER", oldUser)
		os.Setenv("LOGNAME", oldLogname)
		os.Setenv("KUBERNETES_SERVICE_ACCOUNT_NAME", oldServiceAccount)
	}()

	tests := []struct {
		name     string
		setupEnv func()
		expected string
	}{
		{
			name: "QUANTUM_USER takes priority",
			setupEnv: func() {
				os.Setenv("QUANTUM_USER", "quantum-test-user")
				os.Setenv("USER", "regular-user")
				os.Setenv("LOGNAME", "logname-user")
			},
			expected: "quantum-test-user",
		},
		{
			name: "USER as fallback",
			setupEnv: func() {
				os.Unsetenv("QUANTUM_USER")
				os.Setenv("USER", "regular-user")
				os.Setenv("LOGNAME", "logname-user")
			},
			expected: "regular-user",
		},
		{
			name: "LOGNAME as fallback",
			setupEnv: func() {
				os.Unsetenv("QUANTUM_USER")
				os.Unsetenv("USER")
				os.Setenv("LOGNAME", "logname-user")
			},
			expected: "logname-user",
		},
		{
			name: "Service account as fallback",
			setupEnv: func() {
				os.Unsetenv("QUANTUM_USER")
				os.Unsetenv("USER")
				os.Unsetenv("LOGNAME")
				os.Setenv("KUBERNETES_SERVICE_ACCOUNT_NAME", "service-account")
			},
			expected: "service-account",
		},
		{
			name: "Default user when nothing set",
			setupEnv: func() {
				os.Unsetenv("QUANTUM_USER")
				os.Unsetenv("USER")
				os.Unsetenv("LOGNAME")
				os.Unsetenv("KUBERNETES_SERVICE_ACCOUNT_NAME")
			},
			expected: "default-user",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setupEnv()
			user := getCurrentUser()

			if user != tt.expected {
				t.Errorf("Expected user '%s', got '%s'", tt.expected, user)
			}
		})
	}
}

func TestSplitDependencyString(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "Single dependency",
			input:    "afterok:12345",
			expected: []string{"afterok:12345"},
		},
		{
			name:     "Multiple dependencies",
			input:    "afterok:12345,afterany:67890",
			expected: []string{"afterok:12345", "afterany:67890"},
		},
		{
			name:     "Three dependencies",
			input:    "after:1,afterok:2,afterany:3",
			expected: []string{"after:1", "afterok:2", "afterany:3"},
		},
		{
			name:     "Empty string",
			input:    "",
			expected: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := splitDependencyString(tt.input)

			if len(result) != len(tt.expected) {
				t.Errorf("Expected %d parts, got %d", len(tt.expected), len(result))
			}

			for i, part := range result {
				if i < len(tt.expected) && part != tt.expected[i] {
					t.Errorf("Part %d: expected '%s', got '%s'", i, tt.expected[i], part)
				}
			}
		})
	}
}

func TestFindFirstColon(t *testing.T) {
	tests := []struct {
	name     string
	input    string
	expected int
	}{
		{
			name:     "Colon present",
			input:    "afterok:12345",
			expected: 7,
		},
		{
			name:     "No colon",
			input:    "no-colon-here",
			expected: -1,
		},
		{
			name:     "Empty string",
			input:    "",
			expected: -1,
		},
		{
			name:     "Multiple colons",
			input:    "after:time:12:30",
			expected: 5,
		},
		{
			name:     "Colon at start",
			input:    ":start",
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := findFirstColon(tt.input)

			if result != tt.expected {
				t.Errorf("Expected %d, got %d", tt.expected, result)
			}
		})
	}
}

func TestSplitJobIDs(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "Single job ID",
			input:    "12345",
			expected: []string{"12345"},
		},
		{
			name:     "Job IDs separated by +",
			input:    "12345+67890",
			expected: []string{"12345", "67890"},
		},
		{
			name:     "Job IDs separated by :",
			input:    "12345:67890",
			expected: []string{"12345", "67890"},
		},
		{
			name:     "Mixed separators",
			input:    "12345+67890:11111",
			expected: []string{"12345", "67890", "11111"},
		},
		{
			name:     "Empty string",
			input:    "",
			expected: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := splitJobIDs(tt.input)

			if len(result) != len(tt.expected) {
				t.Errorf("Expected %d parts, got %d", len(tt.expected), len(result))
			}

			for i, part := range result {
				if i < len(tt.expected) && part != tt.expected[i] {
					t.Errorf("Part %d: expected '%s', got '%s'", i, tt.expected[i], part)
				}
			}
		})
	}
}

func TestIsAlreadyExistsError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "Already exists error",
			err:      &testError{"some resource already exists"},
			expected: true,
		},
		{
			name:     "Different error",
			err:      &testError{"some other error"},
			expected: false,
		},
		{
			name:     "Nil error",
			err:      nil,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isAlreadyExistsError(tt.err)

			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

// Test helper type
type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}

func TestKueueScheduler_BuildNodeSelector(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")
	 // Scheduler already initialized above

	tests := []struct {
		name           string
		spec           *slurm.JobSpec
		expectedLabels map[string]string
	}{
		{
			name: "CPU-only job",
			spec: &slurm.JobSpec{
				GPUsPerNode: 0,
			},
			expectedLabels: map[string]string{},
		},
		{
			name: "GPU job",
			spec: &slurm.JobSpec{
				GPUsPerNode: 4,
			},
			expectedLabels: map[string]string{
				"quantum.io/gpu-type": "a100",
			},
		},
		{
			name: "8 GPU job - specific instance type",
			spec: &slurm.JobSpec{
				GPUsPerNode: 8,
			},
			expectedLabels: map[string]string{
				"quantum.io/gpu-type":           "a100",
				"node.kubernetes.io/instance-type": "p4d.24xlarge",
			},
		},
		{
			name: "Job with constraint",
			spec: &slurm.JobSpec{
				GPUsPerNode:  2,
				Constraint:   "fast-storage",
			},
			expectedLabels: map[string]string{
				"quantum.io/gpu-type":     "a100",
				"quantum.io/constraint":   "fast-storage",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selector := scheduler.buildNodeSelector(tt.spec)

			for key, expectedValue := range tt.expectedLabels {
				actualValue, ok := selector[key]
				if !ok {
					t.Errorf("Expected label '%s' to be set", key)
				}
				if actualValue != expectedValue {
					t.Errorf("Label '%s': expected '%s', got '%s'", key, expectedValue, actualValue)
				}
			}
		})
	}
}

func TestKueueScheduler_BuildAffinity(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")
	 // Scheduler already initialized above

	tests := []struct {
		name           string
		policy         *SchedulingPolicy
		expectNil      bool
		expectAntiAffinity bool
	}{
		{
			name: "Non-exclusive nodes",
			policy: &SchedulingPolicy{
				ExclusiveNodes: false,
			},
			expectNil:      true,
			expectAntiAffinity: false,
		},
		{
			name: "Exclusive nodes",
			policy: &SchedulingPolicy{
				ExclusiveNodes: true,
			},
			expectNil:      false,
			expectAntiAffinity: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			affinity := scheduler.buildAffinity(tt.policy)

			if tt.expectNil && affinity != nil {
				t.Error("Expected affinity to be nil")
			}

			if !tt.expectNil && affinity == nil {
				t.Error("Expected affinity to be non-nil")
			}

			if tt.expectAntiAffinity && affinity != nil {
				if affinity.PodAntiAffinity == nil {
					t.Error("Expected PodAntiAffinity to be set")
				}
			}
		})
	}
}

func TestKueueScheduler_CreateWorkload(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")
	 // Scheduler already initialized above

	spec := &slurm.JobSpec{
		Name:        "test-workload",
		JobName:     "test-job-name",
		Nodes:       2,
		CPUsPerTask: 4,
		Memory:      "16G",
		GPUsPerNode: 4,
	}

	policy := &SchedulingPolicy{
		Account:    "test-account",
		Partition:  "gpu-queue",
		QOS:        "high",
		Priority:   1000,
		TimeLimit:  4 * time.Hour,
	}

	workload := scheduler.createWorkload(spec, policy)

	// Validate workload metadata
	if workload.Name != spec.Name {
		t.Errorf("Expected name '%s', got '%s'", spec.Name, workload.Name)
	}

	if workload.Namespace != "default" {
		t.Errorf("Expected namespace 'default', got '%s'", workload.Namespace)
	}

	// Validate labels
	if workload.Labels["quantum.io/account"] != policy.Account {
		t.Errorf("Expected account label '%s', got '%s'", policy.Account, workload.Labels["quantum.io/account"])
	}

	if workload.Labels["quantum.io/partition"] != policy.Partition {
		t.Errorf("Expected partition label '%s', got '%s'", policy.Partition, workload.Labels["quantum.io/partition"])
	}

	// Validate annotations
	if workload.Annotations["quantum.io/slurm-job-name"] != spec.JobName {
		t.Errorf("Expected job name annotation '%s', got '%s'", spec.JobName, workload.Annotations["quantum.io/slurm-job-name"])
	}

	// Validate workload spec
	if workload.Spec.QueueName != kueuev1beta1.LocalQueueName(policy.Partition) {
		t.Errorf("Expected queue name '%s', got '%s'", policy.Partition, workload.Spec.QueueName)
	}

	if *workload.Spec.Priority != policy.Priority {
		t.Errorf("Expected priority %d, got %d", policy.Priority, *workload.Spec.Priority)
	}

	// Validate pod sets
	if len(workload.Spec.PodSets) == 0 {
		t.Error("Expected pod sets to be created")
	}

	podSet := workload.Spec.PodSets[0]
	if podSet.Count != int32(spec.Nodes) {
		t.Errorf("Expected pod count %d, got %d", spec.Nodes, podSet.Count)
	}
}

func TestKueueScheduler_GetAdmissionChecks(t *testing.T) {
	fakeClient := newFakeClient()
	scheduler := NewKueueScheduler(fakeClient, nil, "default")
	 // Scheduler already initialized above

	tests := []struct {
		name              string
		policy            *SchedulingPolicy
		expectedChecks    []string
	}{
		{
			name: "Gang scheduling only",
			policy: &SchedulingPolicy{
				GangScheduling: true,
			},
			expectedChecks: []string{"gang-scheduling"},
		},
		{
			name: "With resource quota",
			policy: &SchedulingPolicy{
				GangScheduling: true,
				ResourceQuota:  &ResourceQuota{MaxCPU: 1000},
			},
			expectedChecks: []string{"gang-scheduling", "resource-quota"},
		},
		{
			name: "With dependencies",
			policy: &SchedulingPolicy{
				DependsOn: []JobDependency{
					{Type: DependencyAfterOK, JobID: "12345"},
				},
			},
			expectedChecks: []string{"job-dependency"},
		},
		{
			name: "All checks",
			policy: &SchedulingPolicy{
				GangScheduling: true,
				ResourceQuota:   &ResourceQuota{MaxCPU: 1000},
				DependsOn: []JobDependency{
					{Type: DependencyAfterOK, JobID: "12345"},
				},
			},
			expectedChecks: []string{"gang-scheduling", "resource-quota", "job-dependency"},
		},
		{
			name:           "No checks",
			policy:         &SchedulingPolicy{},
			expectedChecks: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checks := scheduler.getAdmissionChecks(tt.policy)

			if len(checks) != len(tt.expectedChecks) {
				t.Errorf("Expected %d checks, got %d", len(tt.expectedChecks), len(checks))
			}

			for i, check := range checks {
				if i < len(tt.expectedChecks) && check != tt.expectedChecks[i] {
					t.Errorf("Check %d: expected '%s', got '%s'", i, tt.expectedChecks[i], check)
				}
			}
		})
	}
}
