package ir

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestJobSpecOmitemptyNewFields(t *testing.T) {
	spec := JobSpec{}
	data, err := json.Marshal(spec)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	s := string(data)

	for _, field := range []string{
		"constraint_expr",
		"chunks",
		"placement",
		"resource_req",
		"detected_vars",
	} {
		if strings.Contains(s, field) {
			t.Errorf("zero-value JobSpec JSON should not contain %q, got: %s", field, s)
		}
	}
}

func TestConstraintExprFlatFeatures(t *testing.T) {
	tests := []struct {
		name     string
		expr     *ConstraintExpr
		wantOk   bool
		wantFeat []string
	}{
		{
			name:   "nil",
			expr:   nil,
			wantOk: false,
		},
		{
			name:     "single leaf",
			expr:     &ConstraintExpr{Feature: "gpu"},
			wantOk:   true,
			wantFeat: []string{"gpu"},
		},
		{
			name: "AND chain",
			expr: &ConstraintExpr{
				Op: ConstraintAnd,
				Children: []*ConstraintExpr{
					{Feature: "gpu"},
					{Feature: "haswell"},
				},
			},
			wantOk:   true,
			wantFeat: []string{"gpu", "haswell"},
		},
		{
			name: "OR not flat",
			expr: &ConstraintExpr{
				Op: ConstraintOr,
				Children: []*ConstraintExpr{
					{Feature: "gpu"},
					{Feature: "cpu"},
				},
			},
			wantOk: false,
		},
		{
			name: "nested AND not flat",
			expr: &ConstraintExpr{
				Op: ConstraintAnd,
				Children: []*ConstraintExpr{
					{Feature: "gpu"},
					{Op: ConstraintOr, Children: []*ConstraintExpr{
						{Feature: "a"},
						{Feature: "b"},
					}},
				},
			},
			wantOk: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			feat, ok := tt.expr.FlatFeatures()
			if ok != tt.wantOk {
				t.Errorf("FlatFeatures() ok = %v, want %v", ok, tt.wantOk)
			}
			if ok && len(feat) != len(tt.wantFeat) {
				t.Errorf("FlatFeatures() = %v, want %v", feat, tt.wantFeat)
			}
		})
	}
}

func TestConstraintExprString(t *testing.T) {
	tests := []struct {
		name string
		expr *ConstraintExpr
		want string
	}{
		{"nil", nil, ""},
		{"leaf", &ConstraintExpr{Feature: "gpu"}, "gpu"},
		{"leaf with count", &ConstraintExpr{Feature: "gpu", Count: 2}, "gpu*2"},
		{
			"AND",
			&ConstraintExpr{
				Op: ConstraintAnd,
				Children: []*ConstraintExpr{
					{Feature: "gpu"},
					{Feature: "haswell"},
				},
			},
			"gpu&haswell",
		},
		{
			"OR",
			&ConstraintExpr{
				Op: ConstraintOr,
				Children: []*ConstraintExpr{
					{Feature: "gpu"},
					{Feature: "cpu"},
				},
			},
			"gpu|cpu",
		},
		{
			"MatchOr",
			&ConstraintExpr{
				Op: ConstraintMatchOr,
				Children: []*ConstraintExpr{
					{Feature: "v100"},
					{Feature: "a100"},
				},
			},
			"[v100|a100]",
		},
		{
			"nested OR in AND gets parens",
			&ConstraintExpr{
				Op: ConstraintAnd,
				Children: []*ConstraintExpr{
					{Feature: "gpu"},
					{Op: ConstraintOr, Children: []*ConstraintExpr{
						{Feature: "haswell"},
						{Feature: "broadwell"},
					}},
				},
			},
			"gpu&(haswell|broadwell)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.expr.String()
			if got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}
