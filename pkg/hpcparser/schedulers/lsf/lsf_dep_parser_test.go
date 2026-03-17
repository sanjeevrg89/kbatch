package lsf

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// TestParseLSFDependency covers all LSF -w expression forms via TDD.
func TestParseLSFDependency(t *testing.T) {
	t.Run("simple_done", func(t *testing.T) {
		expr, err := ParseLSFDependency("done(job1)")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !expr.IsLeaf() {
			t.Fatalf("expected leaf node, got op=%q", expr.Op)
		}
		if expr.Type != ir.DepAfterOK {
			t.Errorf("type = %q, want %q", expr.Type, ir.DepAfterOK)
		}
		if len(expr.Targets) != 1 || expr.Targets[0] != "job1" {
			t.Errorf("targets = %v, want [job1]", expr.Targets)
		}
	})

	t.Run("exit_with_code", func(t *testing.T) {
		expr, err := ParseLSFDependency("exit(job1, 1)")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !expr.IsLeaf() {
			t.Fatalf("expected leaf node")
		}
		if expr.Type != ir.DepAfterFail {
			t.Errorf("type = %q, want %q", expr.Type, ir.DepAfterFail)
		}
		if len(expr.Targets) != 1 || expr.Targets[0] != "job1" {
			t.Errorf("targets = %v, want [job1]", expr.Targets)
		}
		if expr.ExitCode != 1 {
			t.Errorf("ExitCode = %d, want 1", expr.ExitCode)
		}
	})

	t.Run("exit_with_relop", func(t *testing.T) {
		expr, err := ParseLSFDependency("exit(job1, != 0)")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !expr.IsLeaf() {
			t.Fatalf("expected leaf node")
		}
		if expr.Type != ir.DepAfterFail {
			t.Errorf("type = %q, want %q", expr.Type, ir.DepAfterFail)
		}
		if len(expr.Targets) != 1 || expr.Targets[0] != "job1" {
			t.Errorf("targets = %v, want [job1]", expr.Targets)
		}
		// Raw should contain the relop+value for round-trip fidelity
		if expr.Raw == "" {
			t.Error("Raw should be set for relational exit condition")
		}
	})

	t.Run("and_expression", func(t *testing.T) {
		expr, err := ParseLSFDependency("done(A) && done(B)")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if expr.Op != ir.DependencyAnd {
			t.Errorf("op = %q, want %q", expr.Op, ir.DependencyAnd)
		}
		if len(expr.Children) != 2 {
			t.Fatalf("children = %d, want 2", len(expr.Children))
		}
		if expr.Children[0].Type != ir.DepAfterOK || expr.Children[0].Targets[0] != "A" {
			t.Errorf("child[0] = %+v, want done(A)", expr.Children[0])
		}
		if expr.Children[1].Type != ir.DepAfterOK || expr.Children[1].Targets[0] != "B" {
			t.Errorf("child[1] = %+v, want done(B)", expr.Children[1])
		}
	})

	t.Run("or_expression", func(t *testing.T) {
		expr, err := ParseLSFDependency("done(A) || done(B)")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if expr.Op != ir.DependencyOr {
			t.Errorf("op = %q, want %q", expr.Op, ir.DependencyOr)
		}
		if len(expr.Children) != 2 {
			t.Fatalf("children = %d, want 2", len(expr.Children))
		}
	})

	t.Run("not_expression", func(t *testing.T) {
		expr, err := ParseLSFDependency("!done(A)")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if expr.Op != ir.DependencyNot {
			t.Errorf("op = %q, want %q", expr.Op, ir.DependencyNot)
		}
		if len(expr.Children) != 1 {
			t.Fatalf("children = %d, want 1", len(expr.Children))
		}
		if expr.Children[0].Type != ir.DepAfterOK || expr.Children[0].Targets[0] != "A" {
			t.Errorf("child[0] = %+v, want done(A)", expr.Children[0])
		}
	})

	t.Run("precedence_and_over_or", func(t *testing.T) {
		// done(A) || done(B) && done(C) must parse as OR(A, AND(B,C))
		// not AND(OR(A,B), C)
		expr, err := ParseLSFDependency("done(A) || done(B) && done(C)")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if expr.Op != ir.DependencyOr {
			t.Fatalf("root op = %q, want OR (AND binds tighter than OR)", expr.Op)
		}
		if len(expr.Children) != 2 {
			t.Fatalf("children = %d, want 2", len(expr.Children))
		}
		// Left child should be leaf done(A)
		if !expr.Children[0].IsLeaf() {
			t.Errorf("left child should be leaf done(A), got op=%q", expr.Children[0].Op)
		}
		// Right child should be AND(B, C)
		if expr.Children[1].Op != ir.DependencyAnd {
			t.Errorf("right child op = %q, want AND", expr.Children[1].Op)
		}
	})

	t.Run("nested_parens", func(t *testing.T) {
		// (done(A) || done(B)) && done(C) -> AND(OR(A,B), C)
		expr, err := ParseLSFDependency("(done(A) || done(B)) && done(C)")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if expr.Op != ir.DependencyAnd {
			t.Fatalf("root op = %q, want AND", expr.Op)
		}
		if len(expr.Children) != 2 {
			t.Fatalf("children = %d, want 2", len(expr.Children))
		}
		if expr.Children[0].Op != ir.DependencyOr {
			t.Errorf("left child op = %q, want OR", expr.Children[0].Op)
		}
		if !expr.Children[1].IsLeaf() || expr.Children[1].Targets[0] != "C" {
			t.Errorf("right child should be leaf done(C), got %+v", expr.Children[1])
		}
	})

	t.Run("complex_nested", func(t *testing.T) {
		// done(job1) && (exit(job2) || ended(job3)) -> AND(leaf, OR(leaf, leaf))
		expr, err := ParseLSFDependency("done(job1) && (exit(job2) || ended(job3))")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if expr.Op != ir.DependencyAnd {
			t.Fatalf("root op = %q, want AND", expr.Op)
		}
		if len(expr.Children) != 2 {
			t.Fatalf("children = %d, want 2", len(expr.Children))
		}
		left := expr.Children[0]
		right := expr.Children[1]
		if !left.IsLeaf() || left.Type != ir.DepAfterOK {
			t.Errorf("left = %+v, want done(job1)", left)
		}
		if right.Op != ir.DependencyOr || len(right.Children) != 2 {
			t.Errorf("right = %+v, want OR with 2 children", right)
		}
		if right.Children[0].Type != ir.DepAfterFail {
			t.Errorf("right.Children[0].Type = %q, want DepAfterFail", right.Children[0].Type)
		}
		if right.Children[1].Type != ir.DepAfterAny {
			t.Errorf("right.Children[1].Type = %q, want DepAfterAny", right.Children[1].Type)
		}
	})

	t.Run("all_condition_types", func(t *testing.T) {
		cases := []struct {
			input    string
			wantType ir.DependencyType
		}{
			{"ended(j)", ir.DepAfterAny},
			{"started(j)", ir.DepAfterStart},
			{"post_done(j)", ir.DepAfterOK},
			{"post_err(j)", ir.DepAfterFail},
			{"done(j)", ir.DepAfterOK},
			{"exit(j)", ir.DepAfterFail},
			{"numexit(j)", ir.DepAfterFail},
		}
		for _, c := range cases {
			expr, err := ParseLSFDependency(c.input)
			if err != nil {
				t.Errorf("ParseLSFDependency(%q) error: %v", c.input, err)
				continue
			}
			if expr.Type != c.wantType {
				t.Errorf("ParseLSFDependency(%q).Type = %q, want %q", c.input, expr.Type, c.wantType)
			}
		}
	})

	t.Run("array_index_in_target", func(t *testing.T) {
		expr, err := ParseLSFDependency("done(job[1-10])")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(expr.Targets) != 1 || expr.Targets[0] != "job[1-10]" {
			t.Errorf("targets = %v, want [job[1-10]]", expr.Targets)
		}
	})

	t.Run("quoted_input", func(t *testing.T) {
		expr, err := ParseLSFDependency(`"done(job1)"`)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !expr.IsLeaf() || expr.Type != ir.DepAfterOK {
			t.Errorf("expected done leaf, got %+v", expr)
		}
		if len(expr.Targets) != 1 || expr.Targets[0] != "job1" {
			t.Errorf("targets = %v, want [job1]", expr.Targets)
		}
	})

	t.Run("empty_input", func(t *testing.T) {
		_, err := ParseLSFDependency("")
		if err == nil {
			t.Error("expected error for empty input")
		}
	})

	t.Run("whitespace_only", func(t *testing.T) {
		_, err := ParseLSFDependency("   ")
		if err == nil {
			t.Error("expected error for whitespace-only input")
		}
	})

	t.Run("raw_set_on_root", func(t *testing.T) {
		input := "done(job1)"
		expr, err := ParseLSFDependency(input)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if expr.Raw != input {
			t.Errorf("Raw = %q, want %q", expr.Raw, input)
		}
	})

	t.Run("numeric_job_id", func(t *testing.T) {
		expr, err := ParseLSFDependency("done(12345)")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(expr.Targets) != 1 || expr.Targets[0] != "12345" {
			t.Errorf("targets = %v, want [12345]", expr.Targets)
		}
	})

	t.Run("exit_no_code", func(t *testing.T) {
		expr, err := ParseLSFDependency("exit(job1)")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if expr.Type != ir.DepAfterFail {
			t.Errorf("type = %q, want DepAfterFail", expr.Type)
		}
		if expr.ExitCode != 0 {
			t.Errorf("ExitCode = %d, want 0", expr.ExitCode)
		}
	})
}
