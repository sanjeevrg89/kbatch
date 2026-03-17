package loadleveler

import (
	"strings"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestParseLLDependency_Simple(t *testing.T) {
	// No exit code -> DepAfterAny
	expr, err := parseLLDependency("12345")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expr.Type != ir.DepAfterAny {
		t.Errorf("expected DepAfterAny, got %q", expr.Type)
	}
	if len(expr.Targets) != 1 || expr.Targets[0] != "12345" {
		t.Errorf("expected targets [12345], got %v", expr.Targets)
	}
}

func TestParseLLDependency_ExitCodeZero(t *testing.T) {
	// Exit code 0 -> DepAfterOK
	expr, err := parseLLDependency("12345:0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expr.Type != ir.DepAfterOK {
		t.Errorf("expected DepAfterOK, got %q", expr.Type)
	}
	if len(expr.Targets) != 1 || expr.Targets[0] != "12345" {
		t.Errorf("expected targets [12345], got %v", expr.Targets)
	}
	if expr.ExitCode != 0 {
		t.Errorf("expected ExitCode 0, got %d", expr.ExitCode)
	}
}

func TestParseLLDependency_ExitCodeNonZero(t *testing.T) {
	// Exit code 1 -> DepAfterFail with ExitCode: 1
	expr, err := parseLLDependency("12345:1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expr.Type != ir.DepAfterFail {
		t.Errorf("expected DepAfterFail, got %q", expr.Type)
	}
	if expr.ExitCode != 1 {
		t.Errorf("expected ExitCode 1, got %d", expr.ExitCode)
	}
	if len(expr.Targets) != 1 || expr.Targets[0] != "12345" {
		t.Errorf("expected targets [12345], got %v", expr.Targets)
	}
}

func TestParseLLDependency_Multi(t *testing.T) {
	// Two clauses: AND(DepAfterOK[123], DepAfterFail[456])
	expr, err := parseLLDependency("123:0,456:1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expr.Op != ir.DependencyAnd {
		t.Errorf("expected AND node, got op %q", expr.Op)
	}
	if len(expr.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(expr.Children))
	}
	c0 := expr.Children[0]
	if c0.Type != ir.DepAfterOK || len(c0.Targets) != 1 || c0.Targets[0] != "123" {
		t.Errorf("child[0]: expected DepAfterOK[123], got %v %v", c0.Type, c0.Targets)
	}
	c1 := expr.Children[1]
	if c1.Type != ir.DepAfterFail || c1.ExitCode != 1 || len(c1.Targets) != 1 || c1.Targets[0] != "456" {
		t.Errorf("child[1]: expected DepAfterFail[456] ExitCode=1, got %v %v ec=%d", c1.Type, c1.Targets, c1.ExitCode)
	}
}

func TestParseLLDependency_Empty(t *testing.T) {
	_, err := parseLLDependency("")
	if err == nil {
		t.Error("expected error for empty input, got nil")
	}
}

func TestParseLLDependency_InvalidExitCode(t *testing.T) {
	_, err := parseLLDependency("12345:notanint")
	if err == nil {
		t.Error("expected error for invalid exit code, got nil")
	}
}

func TestLLDependencyRoundTrip(t *testing.T) {
	// Single DepAfterOK -> "12345:0"
	spec := &ir.JobSpec{
		SourceScheduler: "loadleveler",
		DependencyExpr: &ir.DependencyExpr{
			Type:    ir.DepAfterOK,
			Targets: []string{"12345"},
		},
		Environment: make(map[string]string),
		Extensions:  make(map[string]interface{}),
	}
	gen := NewGenerator()
	out, err := gen.Generate(spec)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(out, "# @ dependency = 12345:0") {
		t.Errorf("expected '# @ dependency = 12345:0' in output, got:\n%s", out)
	}
}

func TestLLDependencyRoundTrip_AfterFail(t *testing.T) {
	// DepAfterFail with ExitCode 2 -> "myjob:2"
	spec := &ir.JobSpec{
		SourceScheduler: "loadleveler",
		DependencyExpr: &ir.DependencyExpr{
			Type:     ir.DepAfterFail,
			Targets:  []string{"myjob"},
			ExitCode: 2,
		},
		Environment: make(map[string]string),
		Extensions:  make(map[string]interface{}),
	}
	gen := NewGenerator()
	out, err := gen.Generate(spec)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(out, "# @ dependency = myjob:2") {
		t.Errorf("expected '# @ dependency = myjob:2' in output, got:\n%s", out)
	}
}

func TestLLDependencyRoundTrip_AfterAny(t *testing.T) {
	// DepAfterAny -> "myjob" (no exit code suffix)
	spec := &ir.JobSpec{
		SourceScheduler: "loadleveler",
		DependencyExpr: &ir.DependencyExpr{
			Type:    ir.DepAfterAny,
			Targets: []string{"myjob"},
		},
		Environment: make(map[string]string),
		Extensions:  make(map[string]interface{}),
	}
	gen := NewGenerator()
	out, err := gen.Generate(spec)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(out, "# @ dependency = myjob\n") {
		t.Errorf("expected '# @ dependency = myjob' in output, got:\n%s", out)
	}
}

func TestLLParserDependencyExpr(t *testing.T) {
	script := `#!/bin/bash
# @ job_name = test
# @ dependency = 42:0
# @ queue
echo hello
`
	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	if spec.DependencyExpr == nil {
		t.Fatal("expected DependencyExpr to be set")
	}
	if spec.DependencyExpr.Type != ir.DepAfterOK {
		t.Errorf("expected DepAfterOK, got %q", spec.DependencyExpr.Type)
	}
	if len(spec.DependencyExpr.Targets) != 1 || spec.DependencyExpr.Targets[0] != "42" {
		t.Errorf("expected targets [42], got %v", spec.DependencyExpr.Targets)
	}
}
