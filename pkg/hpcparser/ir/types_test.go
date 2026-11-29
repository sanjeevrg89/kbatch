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
		"array_spec",
		"dependency_expr",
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

func TestArraySpecExpand(t *testing.T) {
	tests := []struct {
		name    string
		spec    *ArraySpec
		want    []int
		wantErr string
	}{
		{
			name: "single range 1-5",
			spec: &ArraySpec{Ranges: []ArrayRange{{Start: 1, End: 5}}},
			want: []int{1, 2, 3, 4, 5},
		},
		{
			name: "range with step 1-10:3",
			spec: &ArraySpec{Ranges: []ArrayRange{{Start: 1, End: 10, Step: 3}}},
			want: []int{1, 4, 7, 10},
		},
		{
			name: "multi-range 1-3 + 7-9",
			spec: &ArraySpec{Ranges: []ArrayRange{
				{Start: 1, End: 3},
				{Start: 7, End: 9},
			}},
			want: []int{1, 2, 3, 7, 8, 9},
		},
		{
			name: "single index 5-5",
			spec: &ArraySpec{Ranges: []ArrayRange{{Start: 5, End: 5}}},
			want: []int{5},
		},
		{
			name: "nil receiver",
			spec: nil,
			want: nil,
		},
		{
			name:    "oversized range 0-200000",
			spec:    &ArraySpec{Ranges: []ArrayRange{{Start: 0, End: 200000}}},
			wantErr: "too large",
		},
		{
			name: "empty range start > end",
			spec: &ArraySpec{Ranges: []ArrayRange{{Start: 10, End: 5}}},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.spec.Expand()
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected error containing %q, got %q", tt.wantErr, err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("Expand() = %v (len %d), want %v (len %d)", got, len(got), tt.want, len(tt.want))
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("Expand()[%d] = %d, want %d", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestArraySpecCount(t *testing.T) {
	tests := []struct {
		name string
		spec *ArraySpec
	}{
		{"single range", &ArraySpec{Ranges: []ArrayRange{{Start: 1, End: 10}}}},
		{"with step", &ArraySpec{Ranges: []ArrayRange{{Start: 0, End: 20, Step: 5}}}},
		{"multi-range", &ArraySpec{Ranges: []ArrayRange{
			{Start: 1, End: 3},
			{Start: 10, End: 15, Step: 2},
		}}},
		{"single index", &ArraySpec{Ranges: []ArrayRange{{Start: 5, End: 5}}}},
		{"nil", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			count := tt.spec.Count()
			expanded, err := tt.spec.Expand()
			if err != nil {
				t.Fatalf("unexpected expand error: %v", err)
			}
			if count != len(expanded) {
				t.Errorf("Count() = %d, but len(Expand()) = %d", count, len(expanded))
			}
		})
	}
}

func TestArraySpecValidate(t *testing.T) {
	tests := []struct {
		name     string
		spec     *ArraySpec
		wantMsgs []string // substrings expected in warnings
	}{
		{
			name: "nil returns nil",
			spec: nil,
		},
		{
			name: "clean spec no warnings",
			spec: &ArraySpec{Ranges: []ArrayRange{{Start: 1, End: 100}}},
		},
		{
			name:     "oversized array",
			spec:     &ArraySpec{Ranges: []ArrayRange{{Start: 1, End: 20000}}},
			wantMsgs: []string{"20000 indices"},
		},
		{
			name:     "step produces one index",
			spec:     &ArraySpec{Ranges: []ArrayRange{{Start: 1, End: 3, Step: 5}}},
			wantMsgs: []string{"produces only one index"},
		},
		{
			name: "throttle exceeds size",
			spec: &ArraySpec{
				Ranges:   []ArrayRange{{Start: 1, End: 5}},
				Throttle: 20,
			},
			wantMsgs: []string{"throttle 20 exceeds array size 5"},
		},
		{
			name:     "negative throttle",
			spec:     &ArraySpec{Ranges: []ArrayRange{{Start: 1, End: 5}}, Throttle: -1},
			wantMsgs: []string{"negative throttle"},
		},
		{
			name:     "start > end",
			spec:     &ArraySpec{Ranges: []ArrayRange{{Start: 10, End: 5}}},
			wantMsgs: []string{"start 10 > end 5"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			warnings := tt.spec.Validate()
			if len(tt.wantMsgs) == 0 {
				if len(warnings) != 0 {
					t.Errorf("expected no warnings, got %v", warnings)
				}
				return
			}
			joined := strings.Join(warnings, " | ")
			for _, msg := range tt.wantMsgs {
				if !strings.Contains(joined, msg) {
					t.Errorf("expected warning containing %q in %v", msg, warnings)
				}
			}
		})
	}
}

func TestArraySpecString(t *testing.T) {
	tests := []struct {
		name string
		spec *ArraySpec
		want string
	}{
		{"nil", nil, ""},
		{
			"single range",
			&ArraySpec{Ranges: []ArrayRange{{Start: 1, End: 10}}},
			"1-10",
		},
		{
			"range with step",
			&ArraySpec{Ranges: []ArrayRange{{Start: 1, End: 10, Step: 3}}},
			"1-10:3",
		},
		{
			"single index",
			&ArraySpec{Ranges: []ArrayRange{{Start: 5, End: 5}}},
			"5",
		},
		{
			"multi-range with throttle",
			&ArraySpec{
				Ranges: []ArrayRange{
					{Start: 1, End: 5},
					{Start: 10, End: 20, Step: 2},
				},
				Throttle: 4,
			},
			"1-5,10-20:2%4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.spec.String()
			if got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDependencyExprString(t *testing.T) {
	tests := []struct {
		name string
		expr *DependencyExpr
		want string
	}{
		{"nil", nil, ""},
		{
			"leaf with targets",
			&DependencyExpr{Type: DepAfterOK, Targets: []string{"123", "456"}},
			"afterok(123,456)",
		},
		{
			"singleton no targets",
			&DependencyExpr{Type: DepSingleton},
			"singleton",
		},
		{
			"AND node",
			&DependencyExpr{
				Op: DependencyAnd,
				Children: []*DependencyExpr{
					{Type: DepAfterOK, Targets: []string{"100"}},
					{Type: DepAfterOK, Targets: []string{"200"}},
				},
			},
			"afterok(100) && afterok(200)",
		},
		{
			"OR node",
			&DependencyExpr{
				Op: DependencyOr,
				Children: []*DependencyExpr{
					{Type: DepAfterOK, Targets: []string{"100"}},
					{Type: DepAfterFail, Targets: []string{"200"}},
				},
			},
			"afterok(100) || afterfail(200)",
		},
		{
			"NOT node",
			&DependencyExpr{
				Op: DependencyNot,
				Children: []*DependencyExpr{
					{Type: DepAfterAny, Targets: []string{"999"}},
				},
			},
			"!(afterany(999))",
		},
		{
			"nested OR in AND gets parens",
			&DependencyExpr{
				Op: DependencyAnd,
				Children: []*DependencyExpr{
					{Type: DepAfterOK, Targets: []string{"1"}},
					{Op: DependencyOr, Children: []*DependencyExpr{
						{Type: DepAfterFail, Targets: []string{"2"}},
						{Type: DepAfterFail, Targets: []string{"3"}},
					}},
				},
			},
			"afterok(1) && (afterfail(2) || afterfail(3))",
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

func TestDependencyExprIsLeaf(t *testing.T) {
	tests := []struct {
		name string
		expr *DependencyExpr
		want bool
	}{
		{"nil", nil, false},
		{"leaf", &DependencyExpr{Type: DepAfterOK}, true},
		{"interior", &DependencyExpr{Op: DependencyAnd}, false},
		{"empty", &DependencyExpr{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.expr.IsLeaf()
			if got != tt.want {
				t.Errorf("IsLeaf() = %v, want %v", got, tt.want)
			}
		})
	}
}
