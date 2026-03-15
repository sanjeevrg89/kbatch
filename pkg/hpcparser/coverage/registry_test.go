package coverage

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockReporter implements CoverageReporter for testing.
type mockReporter struct {
	name     string
	coverage []DirectiveCoverage
}

func (m *mockReporter) Name() string                 { return m.name }
func (m *mockReporter) Coverage() []DirectiveCoverage { return m.coverage }

func newMockReporter(name string, directives ...DirectiveCoverage) *mockReporter {
	return &mockReporter{name: name, coverage: directives}
}

func TestRegistry_RegisterAndGet(t *testing.T) {
	tests := []struct {
		name       string
		register   string
		lookup     string
		wantFound  bool
		wantName   string
	}{
		{
			name:      "exact match",
			register:  "slurm",
			lookup:    "slurm",
			wantFound: true,
			wantName:  "slurm",
		},
		{
			name:      "case insensitive lookup",
			register:  "slurm",
			lookup:    "SLURM",
			wantFound: true,
			wantName:  "slurm",
		},
		{
			name:      "mixed case register",
			register:  "PBS",
			lookup:    "pbs",
			wantFound: true,
			wantName:  "PBS",
		},
		{
			name:      "not registered",
			register:  "slurm",
			lookup:    "pbs",
			wantFound: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := NewRegistry()
			mock := newMockReporter(tt.register)
			reg.Register(tt.register, mock)

			got, ok := reg.Get(tt.lookup)
			assert.Equal(t, tt.wantFound, ok)
			if tt.wantFound {
				require.NotNil(t, got)
				assert.Equal(t, tt.wantName, got.Name())
			}
		})
	}
}

func TestRegistry_RegisterReplaces(t *testing.T) {
	reg := NewRegistry()

	first := newMockReporter("slurm", DirectiveCoverage{Directive: "--nodes"})
	second := newMockReporter("slurm", DirectiveCoverage{Directive: "--ntasks"})

	reg.Register("slurm", first)
	reg.Register("slurm", second)

	got, ok := reg.Get("slurm")
	require.True(t, ok)
	assert.Len(t, got.Coverage(), 1)
	assert.Equal(t, "--ntasks", got.Coverage()[0].Directive)
}

func TestRegistry_List(t *testing.T) {
	reg := NewRegistry()
	reg.Register("pbs", newMockReporter("pbs"))
	reg.Register("slurm", newMockReporter("slurm"))
	reg.Register("lsf", newMockReporter("lsf"))

	names := reg.List()
	assert.Equal(t, []string{"lsf", "pbs", "slurm"}, names)
}

func TestRegistry_ListEmpty(t *testing.T) {
	reg := NewRegistry()
	assert.Empty(t, reg.List())
}

func TestRegistry_All(t *testing.T) {
	reg := NewRegistry()

	slurmCov := []DirectiveCoverage{
		{Directive: "--nodes", Status: StatusSupported, MapsTo: "JobSpec.Resources.NodeCount"},
		{Directive: "--time", Status: StatusSupported, MapsTo: "JobSpec.TimeLimit"},
	}
	pbsCov := []DirectiveCoverage{
		{Directive: "-l select", Status: StatusPartial, MapsTo: "JobSpec.Resources", Notes: "only basic resources"},
	}

	reg.Register("slurm", newMockReporter("slurm", slurmCov...))
	reg.Register("pbs", newMockReporter("pbs", pbsCov...))

	all := reg.All()
	assert.Len(t, all, 2)
	assert.Len(t, all["slurm"], 2)
	assert.Len(t, all["pbs"], 1)
	assert.Equal(t, StatusPartial, all["pbs"][0].Status)
}

func TestRegistry_GetNotFound(t *testing.T) {
	reg := NewRegistry()
	got, ok := reg.Get("nonexistent")
	assert.False(t, ok)
	assert.Nil(t, got)
}

func TestNoCoverageError(t *testing.T) {
	err := &NoCoverageError{Scheduler: "flux"}
	assert.Contains(t, err.Error(), "flux")
	assert.Contains(t, err.Error(), "no coverage reporter registered")
}

func TestRegistry_ConcurrentAccess(t *testing.T) {
	reg := NewRegistry()
	var wg sync.WaitGroup

	// Concurrent writers
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			name := []string{"slurm", "pbs", "lsf", "gridengine", "htcondor"}[n%5]
			reg.Register(name, newMockReporter(name))
		}(i)
	}

	// Concurrent readers
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reg.Get("slurm")
			reg.List()
			reg.All()
		}()
	}

	wg.Wait()

	// After all goroutines complete, registry should be consistent
	names := reg.List()
	assert.NotEmpty(t, names)
	assert.LessOrEqual(t, len(names), 5)
}
