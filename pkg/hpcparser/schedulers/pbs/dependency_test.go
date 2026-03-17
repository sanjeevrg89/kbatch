package pbs

import (
	"strings"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestParsePBSDependency(t *testing.T) {
	cases := []struct {
		name           string
		input          string
		wantErr        bool
		wantOp         ir.DependencyOp
		wantType       ir.DependencyType
		wantTargets    []string
		wantChildCount int
	}{
		{
			name:        "single clause afterok",
			input:       "afterok:123",
			wantType:    ir.DepAfterOK,
			wantTargets: []string{"123"},
		},
		{
			name:        "server-qualified target preserved",
			input:       "afterok:123.server",
			wantType:    ir.DepAfterOK,
			wantTargets: []string{"123.server"},
		},
		{
			name:        "multiple server-qualified targets",
			input:       "afterok:123.server:456.server",
			wantType:    ir.DepAfterOK,
			wantTargets: []string{"123.server", "456.server"},
		},
		{
			name:           "multi-clause becomes AND",
			input:          "afterok:123,afterfail:456",
			wantOp:         ir.DependencyAnd,
			wantChildCount: 2,
		},
		{
			name:        "aftercorr",
			input:       "aftercorr:123",
			wantType:    ir.DepAfterCorr,
			wantTargets: []string{"123"},
		},
		{
			name:        "beforenotok maps to DepBeforeFail",
			input:       "beforenotok:456",
			wantType:    ir.DepBeforeFail,
			wantTargets: []string{"456"},
		},
		{
			name:        "afterfail",
			input:       "afterfail:789",
			wantType:    ir.DepAfterFail,
			wantTargets: []string{"789"},
		},
		{
			name:        "afterany",
			input:       "afterany:100",
			wantType:    ir.DepAfterAny,
			wantTargets: []string{"100"},
		},
		{
			name:        "after (afterstart)",
			input:       "after:200",
			wantType:    ir.DepAfterStart,
			wantTargets: []string{"200"},
		},
		{
			name:        "before",
			input:       "before:300",
			wantType:    ir.DepBefore,
			wantTargets: []string{"300"},
		},
		{
			name:        "beforeok",
			input:       "beforeok:400",
			wantType:    ir.DepBeforeOK,
			wantTargets: []string{"400"},
		},
		{
			name:    "invalid type returns error",
			input:   "bogus:123",
			wantErr: true,
		},
		{
			name:    "empty string returns error",
			input:   "",
			wantErr: true,
		},
		{
			name:           "three clauses produces AND",
			input:          "afterok:1,afterfail:2,afterany:3",
			wantOp:         ir.DependencyAnd,
			wantChildCount: 3,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parsePBSDependency(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Errorf("parsePBSDependency(%q) wanted error, got nil", tc.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("parsePBSDependency(%q) unexpected error: %v", tc.input, err)
			}
			if tc.wantOp != "" {
				if got.Op != tc.wantOp {
					t.Errorf("Op = %q, want %q", got.Op, tc.wantOp)
				}
				if tc.wantChildCount > 0 && len(got.Children) != tc.wantChildCount {
					t.Errorf("len(Children) = %d, want %d", len(got.Children), tc.wantChildCount)
				}
			} else {
				if got.Type != tc.wantType {
					t.Errorf("Type = %q, want %q", got.Type, tc.wantType)
				}
				if len(tc.wantTargets) > 0 {
					if len(got.Targets) != len(tc.wantTargets) {
						t.Errorf("len(Targets) = %d, want %d", len(got.Targets), len(tc.wantTargets))
					} else {
						for i, want := range tc.wantTargets {
							if got.Targets[i] != want {
								t.Errorf("Targets[%d] = %q, want %q", i, got.Targets[i], want)
							}
						}
					}
				} else if len(got.Targets) != 0 {
					t.Errorf("Targets = %v, want empty", got.Targets)
				}
			}
		})
	}
}

func TestPBSDependencyRoundTrip(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"afterok:123", "afterok:123"},
		{"afterok:123.server:456.server", "afterok:123.server:456.server"},
		{"afterok:123,afterfail:456", "afterok:123,afterfail:456"},
		// beforenotok parses to DepBeforeFail, then PBSDependencyType returns "beforenotok"
		{"beforenotok:500", "beforenotok:500"},
		{"aftercorr:200", "aftercorr:200"},
	}

	gen := NewGenerator()
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			expr, err := parsePBSDependency(tc.input)
			if err != nil {
				t.Fatalf("parse error: %v", err)
			}
			spec := &ir.JobSpec{
				SourceScheduler: "pbs",
				DependencyExpr:  expr,
				Environment:     make(map[string]string),
				Extensions:      make(map[string]interface{}),
				Directives:      []ir.Directive{},
			}
			out, err := gen.Generate(spec)
			if err != nil {
				t.Fatalf("generate error: %v", err)
			}
			// Extract the dependency directive value from the output
			const prefix = "#PBS -W depend="
			got := ""
			for _, line := range strings.Split(out, "\n") {
				if strings.HasPrefix(line, prefix) {
					got = strings.TrimPrefix(line, prefix)
					break
				}
			}
			if got != tc.want {
				t.Errorf("round-trip: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPBSDependencyAccumulation(t *testing.T) {
	// Simulate parsing two separate -W depend= lines
	spec := &ir.JobSpec{
		SourceScheduler: "pbs",
		Environment:     make(map[string]string),
		Extensions:      make(map[string]interface{}),
		Directives:      []ir.Directive{},
	}

	expr1, err := parsePBSDependency("afterok:100.server")
	if err != nil {
		t.Fatalf("first parse error: %v", err)
	}
	spec.DependencyExpr = expr1

	expr2, err := parsePBSDependency("afterfail:200")
	if err != nil {
		t.Fatalf("second parse error: %v", err)
	}
	// AND-accumulate as the parser would do
	spec.DependencyExpr = &ir.DependencyExpr{
		Op:       ir.DependencyAnd,
		Children: []*ir.DependencyExpr{spec.DependencyExpr, expr2},
	}

	// Verify the accumulated result
	if spec.DependencyExpr.Op != ir.DependencyAnd {
		t.Errorf("Op = %q, want %q", spec.DependencyExpr.Op, ir.DependencyAnd)
	}
	if len(spec.DependencyExpr.Children) != 2 {
		t.Fatalf("len(Children) = %d, want 2", len(spec.DependencyExpr.Children))
	}
	if spec.DependencyExpr.Children[0].Type != ir.DepAfterOK {
		t.Errorf("Children[0].Type = %q, want %q", spec.DependencyExpr.Children[0].Type, ir.DepAfterOK)
	}
	if spec.DependencyExpr.Children[0].Targets[0] != "100.server" {
		t.Errorf("Children[0].Targets[0] = %q, want %q", spec.DependencyExpr.Children[0].Targets[0], "100.server")
	}
	if spec.DependencyExpr.Children[1].Type != ir.DepAfterFail {
		t.Errorf("Children[1].Type = %q, want %q", spec.DependencyExpr.Children[1].Type, ir.DepAfterFail)
	}

	// Verify serialization
	serialized := serializePBSDep(spec.DependencyExpr)
	want := "afterok:100.server,afterfail:200"
	if serialized != want {
		t.Errorf("serialized = %q, want %q", serialized, want)
	}
}
