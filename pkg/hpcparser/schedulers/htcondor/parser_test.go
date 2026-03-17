// Package htcondor_test provides tests for the HTCondor parser.
package htcondor_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/htcondor"
)

func TestParseSubmitFile(t *testing.T) {
	input := `# HTCondor submit file
universe = vanilla
executable = /usr/bin/python
arguments = myscript.py
output = output.txt
error = error.txt
log = job.log
request_cpus = 4
request_memory = 8GB
queue
`

	parser := htcondor.NewParser()
	spec, err := parser.Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Verify SourceScheduler
	if spec.SourceScheduler != "htcondor" {
		t.Errorf("Expected SourceScheduler=htcondor, got %s", spec.SourceScheduler)
	}

	// Verify ScriptBody is empty
	if spec.ScriptBody != "" {
		t.Errorf("Expected ScriptBody to be empty, got %q", spec.ScriptBody)
	}

	// Verify executable in Extensions
	if exe, ok := spec.Extensions["executable"].(string); !ok || exe != "/usr/bin/python" {
		t.Errorf("Expected executable=/usr/bin/python, got %v", spec.Extensions["executable"])
	}

	// Verify arguments in Extensions
	if args, ok := spec.Extensions["arguments"].(string); !ok || args != "myscript.py" {
		t.Errorf("Expected arguments=myscript.py, got %v", spec.Extensions["arguments"])
	}

	// Verify universe in Extensions
	if universe, ok := spec.Extensions["universe"].(string); !ok || universe != "vanilla" {
		t.Errorf("Expected universe=vanilla, got %v", spec.Extensions["universe"])
	}

	// Verify output file
	if spec.OutputFile != "output.txt" {
		t.Errorf("Expected OutputFile=output.txt, got %s", spec.OutputFile)
	}

	// Verify error file
	if spec.ErrorFile != "error.txt" {
		t.Errorf("Expected ErrorFile=error.txt, got %s", spec.ErrorFile)
	}

	// Verify CPU count
	if spec.Resources.CpuCount != 4 {
		t.Errorf("Expected CpuCount=4, got %d", spec.Resources.CpuCount)
	}

	// Verify memory
	if spec.Resources.Memory != "8GB" {
		t.Errorf("Expected Memory=8GB, got %s", spec.Resources.Memory)
	}
}

func TestParseDAGFile(t *testing.T) {
	input := `# DAGMan workflow file
JOB preprocess preprocess.sub
JOB compute compute.sub
JOB postprocess postprocess.sub
PARENT preprocess CHILD compute
PARENT compute CHILD postprocess
RETRY compute 3
`

	parser := htcondor.NewParser()
	spec, err := parser.Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Verify SourceScheduler
	if spec.SourceScheduler != "htcondor-dagman" {
		t.Errorf("Expected SourceScheduler=htcondor-dagman, got %s", spec.SourceScheduler)
	}

	// Verify dagman flag
	if dagman, ok := spec.Extensions["dagman"].(bool); !ok || !dagman {
		t.Errorf("Expected dagman=true, got %v", spec.Extensions["dagman"])
	}

	// Verify jobs map
	jobs, ok := spec.Extensions["jobs"].(map[string]string)
	if !ok {
		t.Fatalf("Expected jobs map, got %v", spec.Extensions["jobs"])
	}
	if len(jobs) != 3 {
		t.Errorf("Expected 3 jobs, got %d", len(jobs))
	}
	if jobs["preprocess"] != "preprocess.sub" {
		t.Errorf("Expected preprocess->preprocess.sub, got %s", jobs["preprocess"])
	}

	// Verify dependencies
	deps, ok := spec.Extensions["dependencies"].([]map[string][]string)
	if !ok {
		t.Fatalf("Expected dependencies slice, got %v", spec.Extensions["dependencies"])
	}
	if len(deps) != 2 {
		t.Errorf("Expected 2 dependencies, got %d", len(deps))
	}

	// Verify ScriptBody is empty
	if spec.ScriptBody != "" {
		t.Errorf("Expected ScriptBody to be empty, got %q", spec.ScriptBody)
	}
}

func TestDetectSubmitFile(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantConf   float64
		wantReason string
	}{
		{
			name: "valid submit file with all indicators",
			input: `universe = vanilla
executable = myprogram
queue
`,
			wantConf: 0.85,
		},
		{
			name: "submit file with executable and queue",
			input: `executable = myprogram
queue 10
`,
			wantConf: 0.7,
		},
		{
			name: "shell script with shebang",
			input: `#!/bin/bash
echo "hello"
`,
			wantConf: 0.0,
		},
		{
			name: "DAGMan file",
			input: `JOB job1 job1.sub
PARENT job1 CHILD job2
`,
			wantConf: 0.95,
		},
	}

	parser := htcondor.NewParser()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, conf, reasons, err := parser.Detect(strings.NewReader(tt.input))
			if err != nil {
				t.Fatalf("Detect failed: %v", err)
			}
			if conf < tt.wantConf-0.05 || conf > tt.wantConf+0.05 {
				t.Errorf("Expected confidence ~%.2f, got %.2f (reasons: %v)", tt.wantConf, conf, reasons)
			}
		})
	}
}

func TestQueueVariants(t *testing.T) {
	tests := []struct {
		name         string
		queueCmd     string
		expectedN    int
		expectedVar  string
		expectedList []string
	}{
		{
			name:      "queue without args",
			queueCmd:  "queue",
			expectedN: 1,
		},
		{
			name:      "queue N",
			queueCmd:  "queue 10",
			expectedN: 10,
		},
		{
			name:         "queue var in list",
			queueCmd:     "queue input in (a.txt b.txt c.txt)",
			expectedN:    3,
			expectedVar:  "input",
			expectedList: []string{"a.txt", "b.txt", "c.txt"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := "executable = test\n" + tt.queueCmd + "\n"
			parser := htcondor.NewParser()
			spec, err := parser.Parse(strings.NewReader(input))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}

			if n, ok := spec.Extensions["queue"].(int); !ok || n != tt.expectedN {
				t.Errorf("Expected queue=%d, got %v", tt.expectedN, spec.Extensions["queue"])
			}

			if tt.expectedVar != "" {
				if v, ok := spec.Extensions["queueVar"].(string); !ok || v != tt.expectedVar {
					t.Errorf("Expected queueVar=%s, got %v", tt.expectedVar, spec.Extensions["queueVar"])
				}
			}

			if tt.expectedList != nil {
				if items, ok := spec.Extensions["queueItems"].([]string); !ok || len(items) != len(tt.expectedList) {
					t.Errorf("Expected queueItems with %d items, got %v", len(tt.expectedList), spec.Extensions["queueItems"])
				}
			}
		})
	}
}

func TestUniverseWorkloadMapping(t *testing.T) {
	tests := []struct {
		universe     string
		expectedType string
	}{
		{"vanilla", "Generic"},
		{"mpi", "MPI"},
		{"parallel", "MPI"},
		{"docker", "Docker"},
		{"vm", "VM"},
	}

	for _, tt := range tests {
		t.Run(tt.universe, func(t *testing.T) {
			input := "universe = " + tt.universe + "\nexecutable = test\nqueue\n"
			parser := htcondor.NewParser()
			spec, err := parser.Parse(strings.NewReader(input))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}

			if wt, ok := spec.Extensions["workloadType"].(string); !ok || wt != tt.expectedType {
				t.Errorf("Expected workloadType=%s, got %v", tt.expectedType, spec.Extensions["workloadType"])
			}
		})
	}
}

func TestRequirementsStoredInConstraints(t *testing.T) {
	input := `executable = test
requirements = (Memory > 4000) && (Cpus >= 2)
queue
`
	parser := htcondor.NewParser()
	spec, err := parser.Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if spec.Constraints != "(Memory > 4000) && (Cpus >= 2)" {
		t.Errorf("Expected Constraints to contain requirements expression, got %s", spec.Constraints)
	}
}

func TestQueueN_ArraySpec(t *testing.T) {
	tests := []struct {
		name          string
		queueCmd      string
		wantArraySpec bool
		wantEnd       int
	}{
		{
			name:          "queue 10 produces ArraySpec 0-9",
			queueCmd:      "queue 10",
			wantArraySpec: true,
			wantEnd:       9,
		},
		{
			name:          "queue 1 does not produce ArraySpec",
			queueCmd:      "queue 1",
			wantArraySpec: false,
		},
		{
			name:          "queue without args does not produce ArraySpec",
			queueCmd:      "queue",
			wantArraySpec: false,
		},
		{
			name:          "queue 100 produces ArraySpec 0-99",
			queueCmd:      "queue 100",
			wantArraySpec: true,
			wantEnd:       99,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := "executable = test\n" + tt.queueCmd + "\n"
			p := htcondor.NewParser()
			spec, err := p.Parse(strings.NewReader(input))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}

			if tt.wantArraySpec {
				if spec.ArraySpec == nil {
					t.Fatalf("expected ArraySpec to be set, got nil")
				}
				if len(spec.ArraySpec.Ranges) != 1 {
					t.Fatalf("expected 1 range, got %d", len(spec.ArraySpec.Ranges))
				}
				if spec.ArraySpec.Ranges[0].Start != 0 {
					t.Errorf("expected Start=0, got %d", spec.ArraySpec.Ranges[0].Start)
				}
				if spec.ArraySpec.Ranges[0].End != tt.wantEnd {
					t.Errorf("expected End=%d, got %d", tt.wantEnd, spec.ArraySpec.Ranges[0].End)
				}
				expectedIndex := fmt.Sprintf("0-%d", tt.wantEnd)
				if spec.ArrayIndex != expectedIndex {
					t.Errorf("expected ArrayIndex=%q, got %q", expectedIndex, spec.ArrayIndex)
				}
			} else {
				if spec.ArraySpec != nil {
					t.Errorf("expected ArraySpec to be nil, got %+v", spec.ArraySpec)
				}
			}
		})
	}
}
