package lsf

import (
	"strings"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// ---- Integration: parser wiring ----

// TestLSFParser_DependencyExprWired verifies that parsing a full LSF script with
// a -w directive populates spec.DependencyExpr in addition to spec.Dependencies.
func TestLSFParser_DependencyExprWired(t *testing.T) {
	script := `#!/bin/bash
#BSUB -J test-job
#BSUB -w "done(job1) && exit(job2)"
echo hello
`
	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script))
	if err != nil {
		t.Fatalf("ParseDetailed error: %v", err)
	}

	spec := result.Spec
	if len(spec.Dependencies) == 0 {
		t.Fatal("spec.Dependencies is empty; expected raw value")
	}
	if spec.DependencyExpr == nil {
		t.Fatal("spec.DependencyExpr is nil; expected parsed expression")
	}
	if spec.DependencyExpr.Op != ir.DependencyAnd {
		t.Errorf("root op = %q, want AND", spec.DependencyExpr.Op)
	}
	if len(spec.DependencyExpr.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(spec.DependencyExpr.Children))
	}
	left := spec.DependencyExpr.Children[0]
	right := spec.DependencyExpr.Children[1]
	if !left.IsLeaf() || left.Type != ir.DepAfterOK || left.Targets[0] != "job1" {
		t.Errorf("left = %+v, want done(job1)", left)
	}
	if !right.IsLeaf() || right.Type != ir.DepAfterFail || right.Targets[0] != "job2" {
		t.Errorf("right = %+v, want exit(job2)", right)
	}
}

// TestLSFParser_SimpleDependency verifies a single -w "done(jobA)" is wired.
func TestLSFParser_SimpleDependency(t *testing.T) {
	script := `#!/bin/bash
#BSUB -J myjob
#BSUB -w done(jobA)
`
	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script))
	if err != nil {
		t.Fatalf("ParseDetailed error: %v", err)
	}

	spec := result.Spec
	if spec.DependencyExpr == nil {
		t.Fatal("spec.DependencyExpr is nil")
	}
	if !spec.DependencyExpr.IsLeaf() {
		t.Errorf("expected leaf, got op=%q", spec.DependencyExpr.Op)
	}
	if spec.DependencyExpr.Type != ir.DepAfterOK {
		t.Errorf("type = %q, want DepAfterOK", spec.DependencyExpr.Type)
	}
	if len(spec.DependencyExpr.Targets) == 0 || spec.DependencyExpr.Targets[0] != "jobA" {
		t.Errorf("targets = %v, want [jobA]", spec.DependencyExpr.Targets)
	}
}

// TestLSFParser_DependencyExprAccumulation verifies that two -w lines are AND-combined.
func TestLSFParser_DependencyExprAccumulation(t *testing.T) {
	script := `#!/bin/bash
#BSUB -w done(job1)
#BSUB -w done(job2)
`
	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script))
	if err != nil {
		t.Fatalf("ParseDetailed error: %v", err)
	}

	spec := result.Spec
	if spec.DependencyExpr == nil {
		t.Fatal("spec.DependencyExpr is nil")
	}
	// Two -w lines should produce AND(done(job1), done(job2)).
	if spec.DependencyExpr.Op != ir.DependencyAnd {
		t.Errorf("root op = %q, want AND (two -w lines must be AND-combined)", spec.DependencyExpr.Op)
	}
	if len(spec.DependencyExpr.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(spec.DependencyExpr.Children))
	}
	if spec.DependencyExpr.Children[0].Targets[0] != "job1" {
		t.Errorf("child[0] target = %q, want job1", spec.DependencyExpr.Children[0].Targets[0])
	}
	if spec.DependencyExpr.Children[1].Targets[0] != "job2" {
		t.Errorf("child[1] target = %q, want job2", spec.DependencyExpr.Children[1].Targets[0])
	}
}

// TestLSFParser_InvalidDependencyExprWarning verifies that a malformed -w value
// adds a SeverityWarning diagnostic and leaves DependencyExpr nil.
func TestLSFParser_InvalidDependencyExprWarning(t *testing.T) {
	script := `#!/bin/bash
#BSUB -w unknown_cond(job1)
`
	p := NewParser()
	result, err := p.ParseDetailed(strings.NewReader(script))
	if err != nil {
		t.Fatalf("ParseDetailed error: %v", err)
	}

	if result.Spec.DependencyExpr != nil {
		t.Error("expected DependencyExpr to be nil for unknown condition name")
	}
	warnings := result.Warnings()
	found := false
	for _, w := range warnings {
		if w.Field == "DependencyExpr" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected a DependencyExpr warning diagnostic, got warnings: %+v", warnings)
	}
}

// ---- Serialization: serializeLSFDep table-driven ----

func TestSerializeLSFDep(t *testing.T) {
	tests := []struct {
		name string
		expr *ir.DependencyExpr
		want string
	}{
		{
			name: "nil_returns_empty",
			expr: nil,
			want: "",
		},
		{
			name: "leaf_done",
			expr: &ir.DependencyExpr{
				Type:    ir.DepAfterOK,
				Targets: []string{"job1"},
			},
			want: "done(job1)",
		},
		{
			name: "leaf_exit_no_code",
			expr: &ir.DependencyExpr{
				Type:    ir.DepAfterFail,
				Targets: []string{"job1"},
			},
			want: "exit(job1)",
		},
		{
			name: "leaf_exit_with_code",
			expr: &ir.DependencyExpr{
				Type:     ir.DepAfterFail,
				Targets:  []string{"job1"},
				ExitCode: 127,
			},
			want: "exit(job1, 127)",
		},
		{
			name: "leaf_ended",
			expr: &ir.DependencyExpr{
				Type:    ir.DepAfterAny,
				Targets: []string{"jobX"},
			},
			want: "ended(jobX)",
		},
		{
			name: "leaf_started",
			expr: &ir.DependencyExpr{
				Type:    ir.DepAfterStart,
				Targets: []string{"jobY"},
			},
			want: "started(jobY)",
		},
		{
			name: "and_two_leaves",
			expr: &ir.DependencyExpr{
				Op: ir.DependencyAnd,
				Children: []*ir.DependencyExpr{
					{Type: ir.DepAfterOK, Targets: []string{"A"}},
					{Type: ir.DepAfterOK, Targets: []string{"B"}},
				},
			},
			want: "done(A) && done(B)",
		},
		{
			name: "or_two_leaves",
			expr: &ir.DependencyExpr{
				Op: ir.DependencyOr,
				Children: []*ir.DependencyExpr{
					{Type: ir.DepAfterOK, Targets: []string{"A"}},
					{Type: ir.DepAfterFail, Targets: []string{"B"}},
				},
			},
			want: "done(A) || exit(B)",
		},
		{
			name: "not_leaf",
			expr: &ir.DependencyExpr{
				Op: ir.DependencyNot,
				Children: []*ir.DependencyExpr{
					{Type: ir.DepAfterOK, Targets: []string{"A"}},
				},
			},
			want: "!(done(A))",
		},
		{
			name: "and_with_or_child_gets_parens",
			// AND(A, OR(B, C)) -> "done(A) && (done(B) || done(C))"
			expr: &ir.DependencyExpr{
				Op: ir.DependencyAnd,
				Children: []*ir.DependencyExpr{
					{Type: ir.DepAfterOK, Targets: []string{"A"}},
					{
						Op: ir.DependencyOr,
						Children: []*ir.DependencyExpr{
							{Type: ir.DepAfterOK, Targets: []string{"B"}},
							{Type: ir.DepAfterOK, Targets: []string{"C"}},
						},
					},
				},
			},
			want: "done(A) && (done(B) || done(C))",
		},
		{
			name: "and_three_leaves",
			expr: &ir.DependencyExpr{
				Op: ir.DependencyAnd,
				Children: []*ir.DependencyExpr{
					{Type: ir.DepAfterOK, Targets: []string{"X"}},
					{Type: ir.DepAfterAny, Targets: []string{"Y"}},
					{Type: ir.DepAfterFail, Targets: []string{"Z"}},
				},
			},
			want: "done(X) && ended(Y) && exit(Z)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := serializeLSFDep(tc.expr)
			if got != tc.want {
				t.Errorf("serializeLSFDep() = %q, want %q", got, tc.want)
			}
		})
	}
}

// ---- Generator integration: DependencyExpr preference ----

func TestLSFGenerator_UsesDependencyExprOverRaw(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "depjob",
		// DependencyExpr should take priority over raw Dependencies slice.
		DependencyExpr: &ir.DependencyExpr{
			Op: ir.DependencyAnd,
			Children: []*ir.DependencyExpr{
				{Type: ir.DepAfterOK, Targets: []string{"job1"}},
				{Type: ir.DepAfterFail, Targets: []string{"job2"}},
			},
		},
		Dependencies: []string{"old_raw_dep"},
	}

	out, err := g.Generate(spec)
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#BSUB -w done(job1) && exit(job2)") {
		t.Errorf("output missing expected -w directive.\nGot:\n%s", out)
	}
	if strings.Contains(out, "old_raw_dep") {
		t.Errorf("output should not contain raw dep when DependencyExpr is set.\nGot:\n%s", out)
	}
}

func TestLSFGenerator_FallsBackToRawDependencies(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName:      "depjob",
		Dependencies: []string{"done(jobA)"},
	}

	out, err := g.Generate(spec)
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#BSUB -w done(jobA)") {
		t.Errorf("output missing -w fallback.\nGot:\n%s", out)
	}
}

// ---- Round-trip: parse -> serialize -> verify ----

func TestLSFDependency_RoundTrip(t *testing.T) {
	cases := []struct {
		input string
		// wantSerialized is what we expect after parse+serialize.
		// Some forms normalize (e.g. quote stripping) so we check semantic equiv.
		wantSerialized string
	}{
		{"done(job1)", "done(job1)"},
		{"exit(job1)", "exit(job1)"},
		{"exit(job1, 2)", "exit(job1, 2)"},
		{"ended(job1)", "ended(job1)"},
		{"started(job1)", "started(job1)"},
		{"done(A) && done(B)", "done(A) && done(B)"},
		{"done(A) || done(B)", "done(A) || done(B)"},
		{"!done(A)", "!(done(A))"},
		{"done(A) && (done(B) || done(C))", "done(A) && (done(B) || done(C))"},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			expr, err := ParseLSFDependency(tc.input)
			if err != nil {
				t.Fatalf("ParseLSFDependency(%q) error: %v", tc.input, err)
			}
			got := serializeLSFDep(expr)
			if got != tc.wantSerialized {
				t.Errorf("round-trip(%q) = %q, want %q", tc.input, got, tc.wantSerialized)
			}
		})
	}
}
