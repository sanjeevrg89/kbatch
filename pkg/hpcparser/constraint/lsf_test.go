package constraint

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestParseLSFResourceReq(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantSelect string
		wantOrder  string
		wantSpan   string
		wantSame   string
		wantRusage []ir.RusageEntry
		wantErr    bool
	}{
		{
			name:       "select only",
			input:      "select[mem>4000]",
			wantSelect: "mem>4000",
		},
		{
			name:       "full resource string",
			input:      "select[mem>4000] rusage[mem=4000:duration=1] span[hosts=1]",
			wantSelect: "mem>4000",
			wantSpan:   "hosts=1",
			wantRusage: []ir.RusageEntry{
				{Resource: "mem", Value: "4000", Duration: 1},
			},
		},
		{
			name:       "multiple rusage resources",
			input:      "rusage[mem=4000:tmp=2000]",
			wantRusage: []ir.RusageEntry{
				{Resource: "mem", Value: "4000"},
				{Resource: "tmp", Value: "2000"},
			},
		},
		{
			name:       "rusage with duration and decay",
			input:      "rusage[mem=4000:duration=10:decay=1]",
			wantRusage: []ir.RusageEntry{
				{Resource: "mem", Value: "4000", Duration: 10, Decay: 1},
			},
		},
		{
			name:       "rusage multiple resources with duration",
			input:      "rusage[mem=4000:duration=5:tmp=1000:duration=10]",
			wantRusage: []ir.RusageEntry{
				{Resource: "mem", Value: "4000", Duration: 5},
				{Resource: "tmp", Value: "1000", Duration: 10},
			},
		},
		{
			name:      "order section",
			input:     "order[r15s:pg]",
			wantOrder: "r15s:pg",
		},
		{
			name:     "same section",
			input:    "same[model]",
			wantSame: "model",
		},
		{
			name:       "all sections",
			input:      "select[type==Linux] order[r15s] rusage[mem=1000] span[hosts=1] same[model]",
			wantSelect: "type==Linux",
			wantOrder:  "r15s",
			wantSpan:   "hosts=1",
			wantSame:   "model",
			wantRusage: []ir.RusageEntry{
				{Resource: "mem", Value: "1000"},
			},
		},
		{
			name:       "complex select expression",
			input:      "select[type==Linux && mem>8000 && ngpus>0]",
			wantSelect: "type==Linux && mem>8000 && ngpus>0",
		},
		{
			name:    "empty input",
			input:   "",
			wantErr: true,
		},
		{
			name:       "span only",
			input:      "span[ptile=4]",
			wantSpan:   "ptile=4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseLSFResourceReq(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Select != tt.wantSelect {
				t.Errorf("Select = %q, want %q", got.Select, tt.wantSelect)
			}
			if got.Order != tt.wantOrder {
				t.Errorf("Order = %q, want %q", got.Order, tt.wantOrder)
			}
			if got.Span != tt.wantSpan {
				t.Errorf("Span = %q, want %q", got.Span, tt.wantSpan)
			}
			if got.Same != tt.wantSame {
				t.Errorf("Same = %q, want %q", got.Same, tt.wantSame)
			}
			if got.Raw != tt.input {
				t.Errorf("Raw = %q, want %q", got.Raw, tt.input)
			}
			if len(got.Rusage) != len(tt.wantRusage) {
				t.Fatalf("Rusage len = %d, want %d: %+v", len(got.Rusage), len(tt.wantRusage), got.Rusage)
			}
			for i, want := range tt.wantRusage {
				g := got.Rusage[i]
				if g.Resource != want.Resource {
					t.Errorf("Rusage[%d].Resource = %q, want %q", i, g.Resource, want.Resource)
				}
				if g.Value != want.Value {
					t.Errorf("Rusage[%d].Value = %q, want %q", i, g.Value, want.Value)
				}
				if g.Duration != want.Duration {
					t.Errorf("Rusage[%d].Duration = %d, want %d", i, g.Duration, want.Duration)
				}
				if g.Decay != want.Decay {
					t.Errorf("Rusage[%d].Decay = %d, want %d", i, g.Decay, want.Decay)
				}
			}
		})
	}
}

func TestMergeLSFResourceReqs(t *testing.T) {
	tests := []struct {
		name       string
		reqs       []*ir.ResourceRequirement
		wantNil    bool
		wantSelect string
		wantOrder  string
		wantSpan   string
		wantSame   string
		wantRaw    string
		wantRusLen int
	}{
		{
			name:    "nil input",
			reqs:    nil,
			wantNil: true,
		},
		{
			name: "single req passthrough",
			reqs: []*ir.ResourceRequirement{
				{Select: "mem>4000", Span: "hosts=1", Raw: "select[mem>4000] span[hosts=1]"},
			},
			wantSelect: "mem>4000",
			wantSpan:   "hosts=1",
			wantRaw:    "select[mem>4000] span[hosts=1]",
		},
		{
			name: "merge selects with AND",
			reqs: []*ir.ResourceRequirement{
				{Select: "mem>4000", Raw: "select[mem>4000]"},
				{Select: "ngpus>0", Raw: "select[ngpus>0]"},
			},
			wantSelect: "mem>4000 && ngpus>0",
			wantRaw:    "select[mem>4000]; select[ngpus>0]",
		},
		{
			name: "merge rusage entries",
			reqs: []*ir.ResourceRequirement{
				{Rusage: []ir.RusageEntry{{Resource: "mem", Value: "4000"}}, Raw: "rusage[mem=4000]"},
				{Rusage: []ir.RusageEntry{{Resource: "tmp", Value: "1000"}}, Raw: "rusage[tmp=1000]"},
			},
			wantRusLen: 2,
			wantRaw:    "rusage[mem=4000]; rusage[tmp=1000]",
		},
		{
			name: "span last wins",
			reqs: []*ir.ResourceRequirement{
				{Span: "hosts=1", Raw: "span[hosts=1]"},
				{Span: "ptile=4", Raw: "span[ptile=4]"},
			},
			wantSpan: "ptile=4",
			wantRaw:  "span[hosts=1]; span[ptile=4]",
		},
		{
			name: "order last wins",
			reqs: []*ir.ResourceRequirement{
				{Order: "r15s", Raw: "order[r15s]"},
				{Order: "r1m", Raw: "order[r1m]"},
			},
			wantOrder: "r1m",
			wantRaw:   "order[r15s]; order[r1m]",
		},
		{
			name: "same last wins",
			reqs: []*ir.ResourceRequirement{
				{Same: "model", Raw: "same[model]"},
				{Same: "type", Raw: "same[type]"},
			},
			wantSame: "type",
			wantRaw:  "same[model]; same[type]",
		},
		{
			name: "complex merge",
			reqs: []*ir.ResourceRequirement{
				{
					Select: "mem>4000",
					Rusage: []ir.RusageEntry{{Resource: "mem", Value: "4000", Duration: 5}},
					Span:   "hosts=1",
					Raw:    "select[mem>4000] rusage[mem=4000:duration=5] span[hosts=1]",
				},
				{
					Select: "ngpus>0",
					Rusage: []ir.RusageEntry{{Resource: "ngpus", Value: "2"}},
					Order:  "r15s",
					Raw:    "select[ngpus>0] rusage[ngpus=2] order[r15s]",
				},
			},
			wantSelect: "mem>4000 && ngpus>0",
			wantOrder:  "r15s",
			wantSpan:   "hosts=1",
			wantRusLen: 2,
			wantRaw:    "select[mem>4000] rusage[mem=4000:duration=5] span[hosts=1]; select[ngpus>0] rusage[ngpus=2] order[r15s]",
		},
		{
			name: "nil entries skipped",
			reqs: []*ir.ResourceRequirement{
				{Select: "mem>4000", Raw: "select[mem>4000]"},
				nil,
				{Select: "ngpus>0", Raw: "select[ngpus>0]"},
			},
			wantSelect: "mem>4000 && ngpus>0",
			wantRaw:    "select[mem>4000]; select[ngpus>0]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MergeLSFResourceReqs(tt.reqs)
			if tt.wantNil {
				if got != nil {
					t.Fatalf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("unexpected nil result")
			}
			if got.Select != tt.wantSelect {
				t.Errorf("Select = %q, want %q", got.Select, tt.wantSelect)
			}
			if got.Order != tt.wantOrder {
				t.Errorf("Order = %q, want %q", got.Order, tt.wantOrder)
			}
			if got.Span != tt.wantSpan {
				t.Errorf("Span = %q, want %q", got.Span, tt.wantSpan)
			}
			if got.Same != tt.wantSame {
				t.Errorf("Same = %q, want %q", got.Same, tt.wantSame)
			}
			if got.Raw != tt.wantRaw {
				t.Errorf("Raw = %q, want %q", got.Raw, tt.wantRaw)
			}
			if tt.wantRusLen > 0 && len(got.Rusage) != tt.wantRusLen {
				t.Errorf("Rusage len = %d, want %d", len(got.Rusage), tt.wantRusLen)
			}
		})
	}
}
