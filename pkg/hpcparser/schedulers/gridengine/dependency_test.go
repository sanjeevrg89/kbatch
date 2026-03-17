package gridengine

import (
	"strings"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestParseSGEDependency_SingleTarget(t *testing.T) {
	expr, err := parseSGEDependency("jobname1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expr.Type != ir.DepAfterOK {
		t.Errorf("expected DepAfterOK, got %q", expr.Type)
	}
	if len(expr.Targets) != 1 || expr.Targets[0] != "jobname1" {
		t.Errorf("expected targets [jobname1], got %v", expr.Targets)
	}
	if expr.Raw != "jobname1" {
		t.Errorf("expected Raw %q, got %q", "jobname1", expr.Raw)
	}
}

func TestParseSGEDependency_MultiTargets(t *testing.T) {
	expr, err := parseSGEDependency("job1,job2,job3")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expr.Type != ir.DepAfterOK {
		t.Errorf("expected DepAfterOK, got %q", expr.Type)
	}
	want := []string{"job1", "job2", "job3"}
	if len(expr.Targets) != len(want) {
		t.Fatalf("expected %d targets, got %d: %v", len(want), len(expr.Targets), expr.Targets)
	}
	for i, w := range want {
		if expr.Targets[i] != w {
			t.Errorf("target[%d]: expected %q, got %q", i, w, expr.Targets[i])
		}
	}
}

func TestParseSGEDependency_Wildcard(t *testing.T) {
	expr, err := parseSGEDependency("*")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expr.Type != ir.DepAfterOK {
		t.Errorf("expected DepAfterOK, got %q", expr.Type)
	}
	if len(expr.Targets) != 1 || expr.Targets[0] != "*" {
		t.Errorf("expected targets [*], got %v", expr.Targets)
	}
}

func TestParseSGEDependency_Empty(t *testing.T) {
	_, err := parseSGEDependency("")
	if err == nil {
		t.Error("expected error for empty input, got nil")
	}
}

func TestParseSGEDependency_SpacesAroundComma(t *testing.T) {
	expr, err := parseSGEDependency("job1 , job2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(expr.Targets) != 2 {
		t.Fatalf("expected 2 targets, got %d: %v", len(expr.Targets), expr.Targets)
	}
	if expr.Targets[0] != "job1" || expr.Targets[1] != "job2" {
		t.Errorf("expected [job1, job2], got %v", expr.Targets)
	}
}

func TestSGEDependencyRoundTrip(t *testing.T) {
	// Parse then generate -- single target
	spec := &ir.JobSpec{
		SourceScheduler: "gridengine",
		Dependencies:    []string{"upstream_job"},
		DependencyExpr: &ir.DependencyExpr{
			Type:    ir.DepAfterOK,
			Targets: []string{"upstream_job"},
		},
		Environment: make(map[string]string),
		Extensions:  make(map[string]interface{}),
	}
	gen := NewGenerator()
	out, err := gen.Generate(spec)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(out, "-hold_jid upstream_job") {
		t.Errorf("expected -hold_jid upstream_job in output, got:\n%s", out)
	}
}

func TestSGEGeneratorNonAfterOKWarning(t *testing.T) {
	// A DependencyExpr with DepAfterFail should produce a warning comment
	spec := &ir.JobSpec{
		SourceScheduler: "gridengine",
		DependencyExpr: &ir.DependencyExpr{
			Type:    ir.DepAfterFail,
			Targets: []string{"some_job"},
		},
		Environment: make(map[string]string),
		Extensions:  make(map[string]interface{}),
	}
	gen := NewGenerator()
	out, err := gen.Generate(spec)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(out, "-hold_jid some_job") {
		t.Errorf("expected -hold_jid some_job in output, got:\n%s", out)
	}
	if !strings.Contains(out, "WARNING: SGE only supports hold") {
		t.Errorf("expected warning comment in output, got:\n%s", out)
	}
}

func TestSGEParserDependencyExpr(t *testing.T) {
	script := `#!/bin/bash
#$ -N test_job
#$ -hold_jid dep1,dep2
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
	want := []string{"dep1", "dep2"}
	if len(spec.DependencyExpr.Targets) != len(want) {
		t.Fatalf("expected targets %v, got %v", want, spec.DependencyExpr.Targets)
	}
}
