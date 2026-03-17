package htcondor

import (
	"strings"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

const dagMultiEdge = `
JOB A a.sub
JOB B b.sub
JOB C c.sub
PARENT A CHILD B
PARENT B CHILD C
`

func TestDAGManDependencyExpr_MultiEdge(t *testing.T) {
	spec, err := ParseDAG(strings.NewReader(dagMultiEdge))
	if err != nil {
		t.Fatalf("ParseDAG: %v", err)
	}
	if spec.DependencyExpr == nil {
		t.Fatal("expected DependencyExpr to be set")
	}
	// Unique parents: A and B -> AND tree with two leaves
	if spec.DependencyExpr.Op != ir.DependencyAnd {
		t.Errorf("expected AND node, got op %q", spec.DependencyExpr.Op)
	}
	if len(spec.DependencyExpr.Children) != 2 {
		t.Fatalf("expected 2 children, got %d: %+v", len(spec.DependencyExpr.Children), spec.DependencyExpr.Children)
	}
	// Both children should be DepAfterOK leaves with unique parent names
	parents := map[string]bool{}
	for _, child := range spec.DependencyExpr.Children {
		if child.Type != ir.DepAfterOK {
			t.Errorf("expected child type DepAfterOK, got %q", child.Type)
		}
		if len(child.Targets) != 1 {
			t.Errorf("expected 1 target per child, got %d: %v", len(child.Targets), child.Targets)
			continue
		}
		parents[child.Targets[0]] = true
	}
	if !parents["A"] {
		t.Error("expected parent A in DependencyExpr")
	}
	if !parents["B"] {
		t.Error("expected parent B in DependencyExpr")
	}
}

func TestDAGManSingleEdge(t *testing.T) {
	dag := `
JOB A a.sub
JOB B b.sub
PARENT A CHILD B
`
	spec, err := ParseDAG(strings.NewReader(dag))
	if err != nil {
		t.Fatalf("ParseDAG: %v", err)
	}
	if spec.DependencyExpr == nil {
		t.Fatal("expected DependencyExpr to be set")
	}
	// Single unique parent -> single leaf, not AND node
	if spec.DependencyExpr.Op != "" {
		t.Errorf("expected leaf (no op), got op %q", spec.DependencyExpr.Op)
	}
	if spec.DependencyExpr.Type != ir.DepAfterOK {
		t.Errorf("expected DepAfterOK, got %q", spec.DependencyExpr.Type)
	}
	if len(spec.DependencyExpr.Targets) != 1 || spec.DependencyExpr.Targets[0] != "A" {
		t.Errorf("expected target [A], got %v", spec.DependencyExpr.Targets)
	}
}

func TestDAGManNoDependencies(t *testing.T) {
	dag := `
JOB A a.sub
JOB B b.sub
`
	spec, err := ParseDAG(strings.NewReader(dag))
	if err != nil {
		t.Fatalf("ParseDAG: %v", err)
	}
	if spec.DependencyExpr != nil {
		t.Errorf("expected nil DependencyExpr for DAG with no edges, got %+v", spec.DependencyExpr)
	}
}

func TestDAGManMultiParent(t *testing.T) {
	// PARENT A B CHILD C -> two unique parents A and B
	dag := `
JOB A a.sub
JOB B b.sub
JOB C c.sub
PARENT A B CHILD C
`
	spec, err := ParseDAG(strings.NewReader(dag))
	if err != nil {
		t.Fatalf("ParseDAG: %v", err)
	}
	if spec.DependencyExpr == nil {
		t.Fatal("expected DependencyExpr to be set")
	}
	if spec.DependencyExpr.Op != ir.DependencyAnd {
		t.Errorf("expected AND node, got op %q", spec.DependencyExpr.Op)
	}
	if len(spec.DependencyExpr.Children) != 2 {
		t.Fatalf("expected 2 children (A and B), got %d", len(spec.DependencyExpr.Children))
	}
	parents := map[string]bool{}
	for _, child := range spec.DependencyExpr.Children {
		if len(child.Targets) > 0 {
			parents[child.Targets[0]] = true
		}
	}
	if !parents["A"] || !parents["B"] {
		t.Errorf("expected parents A and B, got %v", parents)
	}
}

func TestHTCondorGeneratorDependencyComment(t *testing.T) {
	spec := &ir.JobSpec{
		SourceScheduler: "htcondor",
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
	if !strings.Contains(out, "# Dependency: afterok(upstream_job)") {
		t.Errorf("expected dependency comment in output, got:\n%s", out)
	}
	// Must NOT contain invalid HTCondor syntax (no bare "dependency =" line)
	for _, line := range strings.Split(out, "\n") {
		lower := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(lower, "dependency =") {
			t.Errorf("generator emitted invalid HTCondor 'dependency =' directive: %q", line)
		}
	}
}

func TestHTCondorGeneratorDagDependencyComment(t *testing.T) {
	// When dagDependencies is in Extensions, generator should add DAG note
	spec := &ir.JobSpec{
		SourceScheduler: "htcondor",
		DependencyExpr: &ir.DependencyExpr{
			Type:    ir.DepAfterOK,
			Targets: []string{"A"},
		},
		Environment: make(map[string]string),
		Extensions: map[string]interface{}{
			"dagDependencies": [][]string{{"A", "B"}},
		},
	}
	gen := NewGenerator()
	out, err := gen.Generate(spec)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(out, "# Dependency:") {
		t.Errorf("expected '# Dependency:' comment, got:\n%s", out)
	}
	if !strings.Contains(out, "# (DAG dependencies defined in .dag file)") {
		t.Errorf("expected DAG note comment, got:\n%s", out)
	}
}
