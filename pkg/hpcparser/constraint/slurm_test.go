package constraint

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestParseSlurmConstraint(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantErr  bool
		check    func(t *testing.T, expr *ir.ConstraintExpr)
	}{
		// ---------- Basic features ----------
		{
			name:  "single feature",
			input: "gpu",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertLeaf(t, expr, "gpu", 0)
			},
		},
		{
			name:  "feature with count",
			input: "gpu*4",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertLeaf(t, expr, "gpu", 4)
			},
		},
		{
			name:  "feature with hyphen",
			input: "intel-xeon",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertLeaf(t, expr, "intel-xeon", 0)
			},
		},
		{
			name:  "feature with underscore",
			input: "cuda_11",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertLeaf(t, expr, "cuda_11", 0)
			},
		},

		// ---------- AND expressions ----------
		{
			name:  "simple AND two features",
			input: "haswell&avx2",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintAnd, 2)
				assertLeaf(t, expr.Children[0], "haswell", 0)
				assertLeaf(t, expr.Children[1], "avx2", 0)
				// FlatFeatures backward compat
				feats, ok := expr.FlatFeatures()
				if !ok {
					t.Fatal("FlatFeatures should return true for AND-only")
				}
				if len(feats) != 2 || feats[0] != "haswell" || feats[1] != "avx2" {
					t.Fatalf("FlatFeatures = %v, want [haswell avx2]", feats)
				}
			},
		},
		{
			name:  "AND three features",
			input: "gpu&haswell&infiniband",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintAnd, 3)
				assertLeaf(t, expr.Children[0], "gpu", 0)
				assertLeaf(t, expr.Children[1], "haswell", 0)
				assertLeaf(t, expr.Children[2], "infiniband", 0)
				feats, ok := expr.FlatFeatures()
				if !ok {
					t.Fatal("FlatFeatures should return true")
				}
				if len(feats) != 3 {
					t.Fatalf("expected 3 features, got %d", len(feats))
				}
			},
		},

		// ---------- OR expressions ----------
		{
			name:  "simple OR",
			input: "a100|v100",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintOr, 2)
				assertLeaf(t, expr.Children[0], "a100", 0)
				assertLeaf(t, expr.Children[1], "v100", 0)
				// FlatFeatures returns false for OR
				_, ok := expr.FlatFeatures()
				if ok {
					t.Fatal("FlatFeatures should return false for OR expression")
				}
			},
		},

		// ---------- Left-to-right precedence (CRITICAL) ----------
		{
			name:  "left-to-right: foo&bar|baz produces Or(And(foo,bar),baz)",
			input: "foo&bar|baz",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				// Must be Or at top, not And
				assertOp(t, expr, ir.ConstraintOr, 2)
				// Left child is And(foo, bar)
				assertOp(t, expr.Children[0], ir.ConstraintAnd, 2)
				assertLeaf(t, expr.Children[0].Children[0], "foo", 0)
				assertLeaf(t, expr.Children[0].Children[1], "bar", 0)
				// Right child is baz
				assertLeaf(t, expr.Children[1], "baz", 0)
			},
		},
		{
			name:  "left-to-right: foo|bar&baz produces And(Or(foo,bar),baz)",
			input: "foo|bar&baz",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				// Must be And at top
				assertOp(t, expr, ir.ConstraintAnd, 2)
				// Left child is Or(foo, bar)
				assertOp(t, expr.Children[0], ir.ConstraintOr, 2)
				assertLeaf(t, expr.Children[0].Children[0], "foo", 0)
				assertLeaf(t, expr.Children[0].Children[1], "bar", 0)
				// Right child is baz
				assertLeaf(t, expr.Children[1], "baz", 0)
			},
		},
		{
			name:  "left-to-right: a&b&c|d produces Or(And(a,b,c),d)",
			input: "a&b&c|d",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintOr, 2)
				assertOp(t, expr.Children[0], ir.ConstraintAnd, 3)
				assertLeaf(t, expr.Children[1], "d", 0)
			},
		},
		{
			name:  "left-to-right: a|b|c&d produces And(Or(a,b,c),d)",
			input: "a|b|c&d",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintAnd, 2)
				assertOp(t, expr.Children[0], ir.ConstraintOr, 3)
				assertLeaf(t, expr.Children[1], "d", 0)
			},
		},

		// ---------- Parenthesized grouping ----------
		{
			name:  "parentheses override left-to-right",
			input: "foo&(bar|baz)",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintAnd, 2)
				assertLeaf(t, expr.Children[0], "foo", 0)
				assertOp(t, expr.Children[1], ir.ConstraintOr, 2)
			},
		},
		{
			name:  "complex parenthesized: (gpu&a100)|(gpu&v100)",
			input: "(gpu&a100)|(gpu&v100)",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintOr, 2)
				assertOp(t, expr.Children[0], ir.ConstraintAnd, 2)
				assertLeaf(t, expr.Children[0].Children[0], "gpu", 0)
				assertLeaf(t, expr.Children[0].Children[1], "a100", 0)
				assertOp(t, expr.Children[1], ir.ConstraintAnd, 2)
				assertLeaf(t, expr.Children[1].Children[0], "gpu", 0)
				assertLeaf(t, expr.Children[1].Children[1], "v100", 0)
			},
		},
		{
			name:  "nested parentheses",
			input: "((a&b)|c)",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintOr, 2)
				assertOp(t, expr.Children[0], ir.ConstraintAnd, 2)
				assertLeaf(t, expr.Children[1], "c", 0)
			},
		},

		// ---------- Matching OR brackets ----------
		{
			name:  "matching OR brackets",
			input: "[rack1|rack2]",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintMatchOr, 2)
				assertLeaf(t, expr.Children[0], "rack1", 0)
				assertLeaf(t, expr.Children[1], "rack2", 0)
			},
		},
		{
			name:  "matching OR brackets three items",
			input: "[rack1|rack2|rack3]",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintMatchOr, 3)
			},
		},
		{
			name:  "brackets combined with AND",
			input: "gpu&[rack1|rack2]",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintAnd, 2)
				assertLeaf(t, expr.Children[0], "gpu", 0)
				assertOp(t, expr.Children[1], ir.ConstraintMatchOr, 2)
			},
		},

		// ---------- Feature counts ----------
		{
			name:  "feature with count combined",
			input: "gpu*4&mem*8",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintAnd, 2)
				assertLeaf(t, expr.Children[0], "gpu", 4)
				assertLeaf(t, expr.Children[1], "mem", 8)
			},
		},

		// ---------- Round-trip: Raw preserved ----------
		{
			name:  "Raw field preserved on root",
			input: "(gpu&a100)|(gpu&v100)",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				if expr.Raw != "(gpu&a100)|(gpu&v100)" {
					t.Fatalf("Raw = %q, want %q", expr.Raw, "(gpu&a100)|(gpu&v100)")
				}
			},
		},
		{
			name:  "String() round-trip structurally equivalent",
			input: "(gpu&a100)|(gpu&v100)",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				s := expr.String()
				// Parse the stringified version
				reparsed, err := ParseSlurmConstraint(s)
				if err != nil {
					t.Fatalf("re-parsing String() output %q: %v", s, err)
				}
				// Should produce equivalent structure
				if reparsed.String() != s {
					t.Fatalf("round-trip mismatch: %q -> %q", s, reparsed.String())
				}
			},
		},

		// ---------- Whitespace handling ----------
		{
			name:  "whitespace around operators",
			input: "gpu & a100 | v100",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				// Left-to-right: (gpu & a100) | v100
				assertOp(t, expr, ir.ConstraintOr, 2)
				assertOp(t, expr.Children[0], ir.ConstraintAnd, 2)
			},
		},

		// ---------- Complex nested ----------
		{
			name:  "complex: (gpu&a100)*4 not valid, but gpu*4&a100 is",
			input: "gpu*4&a100",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintAnd, 2)
				assertLeaf(t, expr.Children[0], "gpu", 4)
				assertLeaf(t, expr.Children[1], "a100", 0)
			},
		},
		{
			name:  "complex mixed: gpu&[rack1|rack2]&infiniband",
			input: "gpu&[rack1|rack2]&infiniband",
			check: func(t *testing.T, expr *ir.ConstraintExpr) {
				assertOp(t, expr, ir.ConstraintAnd, 3)
				assertLeaf(t, expr.Children[0], "gpu", 0)
				assertOp(t, expr.Children[1], ir.ConstraintMatchOr, 2)
				assertLeaf(t, expr.Children[2], "infiniband", 0)
			},
		},

		// ---------- Error cases ----------
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
		{
			name:    "unbalanced open paren",
			input:   "(gpu&a100",
			wantErr: true,
		},
		{
			name:    "unbalanced close paren",
			input:   "gpu&a100)",
			wantErr: true,
		},
		{
			name:    "unbalanced open bracket",
			input:   "[rack1|rack2",
			wantErr: true,
		},
		{
			name:    "dangling operator",
			input:   "gpu&",
			wantErr: true,
		},
		{
			name:    "leading operator",
			input:   "&gpu",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expr, err := ParseSlurmConstraint(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.check != nil {
				tt.check(t, expr)
			}
		})
	}
}

// ---------- FlatFeatures backward compat ----------

func TestFlatFeatures(t *testing.T) {
	tests := []struct {
		input    string
		wantOK   bool
		wantLen  int
	}{
		{"gpu", true, 1},
		{"haswell&avx2", true, 2},
		{"a&b&c&d", true, 4},
		{"a|b", false, 0},
		{"a&b|c", false, 0},
		{"(a&b)", true, 2},
		{"[a|b]", false, 0},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			expr, err := ParseSlurmConstraint(tt.input)
			if err != nil {
				t.Fatalf("parse error: %v", err)
			}
			feats, ok := expr.FlatFeatures()
			if ok != tt.wantOK {
				t.Fatalf("FlatFeatures ok = %v, want %v (feats=%v)", ok, tt.wantOK, feats)
			}
			if ok && len(feats) != tt.wantLen {
				t.Fatalf("FlatFeatures len = %d, want %d (feats=%v)", len(feats), tt.wantLen, feats)
			}
		})
	}
}

// ---------- Helpers ----------

func assertLeaf(t *testing.T, expr *ir.ConstraintExpr, feature string, count int) {
	t.Helper()
	if expr == nil {
		t.Fatal("expected non-nil expression")
	}
	if expr.Op != "" {
		t.Fatalf("expected leaf (op=\"\"), got op=%q", expr.Op)
	}
	if expr.Feature != feature {
		t.Fatalf("expected feature %q, got %q", feature, expr.Feature)
	}
	if expr.Count != count {
		t.Fatalf("expected count %d, got %d", count, expr.Count)
	}
}

func assertOp(t *testing.T, expr *ir.ConstraintExpr, op ir.ConstraintOp, children int) {
	t.Helper()
	if expr == nil {
		t.Fatal("expected non-nil expression")
	}
	if expr.Op != op {
		t.Fatalf("expected op %q, got %q", op, expr.Op)
	}
	if len(expr.Children) != children {
		t.Fatalf("expected %d children, got %d", children, len(expr.Children))
	}
}
