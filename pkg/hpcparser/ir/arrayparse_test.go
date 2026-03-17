package ir

import (
	"testing"
)

func TestParseArraySpec(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantErr  bool
		ranges   []ArrayRange
		throttle int
	}{
		{
			name:     "simple range",
			input:    "0-15",
			ranges:   []ArrayRange{{Start: 0, End: 15}},
			throttle: 0,
		},
		{
			name:     "range with step",
			input:    "0-15:2",
			ranges:   []ArrayRange{{Start: 0, End: 15, Step: 2}},
			throttle: 0,
		},
		{
			name:     "range with throttle",
			input:    "0-15%4",
			ranges:   []ArrayRange{{Start: 0, End: 15}},
			throttle: 4,
		},
		{
			name:     "range with step and throttle",
			input:    "0-15:2%4",
			ranges:   []ArrayRange{{Start: 0, End: 15, Step: 2}},
			throttle: 4,
		},
		{
			name:  "comma separated mixed",
			input: "1,3,5-10,20",
			ranges: []ArrayRange{
				{Start: 1, End: 1},
				{Start: 3, End: 3},
				{Start: 5, End: 10},
				{Start: 20, End: 20},
			},
			throttle: 0,
		},
		{
			name:     "single index",
			input:    "5",
			ranges:   []ArrayRange{{Start: 5, End: 5}},
			throttle: 0,
		},
		{
			name:  "multi range with steps",
			input: "1-10:2,20-30:5",
			ranges: []ArrayRange{
				{Start: 1, End: 10, Step: 2},
				{Start: 20, End: 30, Step: 5},
			},
			throttle: 0,
		},
		{
			name:     "PBS style range",
			input:    "1-100:2",
			ranges:   []ArrayRange{{Start: 1, End: 100, Step: 2}},
			throttle: 0,
		},
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
		{
			name:    "non numeric",
			input:   "abc",
			wantErr: true,
		},
		{
			name:    "malformed range triple dash",
			input:   "1-2-3",
			wantErr: true,
		},
		{
			name:    "bad throttle",
			input:   "1-10%abc",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec, err := ParseArraySpec(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error for input %q, got nil", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for input %q: %v", tt.input, err)
			}
			if spec.Throttle != tt.throttle {
				t.Errorf("throttle: got %d, want %d", spec.Throttle, tt.throttle)
			}
			if len(spec.Ranges) != len(tt.ranges) {
				t.Fatalf("ranges length: got %d, want %d", len(spec.Ranges), len(tt.ranges))
			}
			for i, r := range spec.Ranges {
				want := tt.ranges[i]
				if r.Start != want.Start || r.End != want.End || r.Step != want.Step {
					t.Errorf("range[%d]: got {%d,%d,%d}, want {%d,%d,%d}",
						i, r.Start, r.End, r.Step, want.Start, want.End, want.Step)
				}
			}
			if spec.Raw != tt.input {
				t.Errorf("raw: got %q, want %q", spec.Raw, tt.input)
			}
		})
	}
}

func TestParseLSFArraySpec(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantErr  bool
		wantName string
		ranges   []ArrayRange
		throttle int
	}{
		{
			name:     "name with range and throttle",
			input:    "myname[1-100]%10",
			wantName: "myname",
			ranges:   []ArrayRange{{Start: 1, End: 100}},
			throttle: 10,
		},
		{
			name:     "name with range no throttle",
			input:    "job[1-50]",
			wantName: "job",
			ranges:   []ArrayRange{{Start: 1, End: 50}},
			throttle: 0,
		},
		{
			name:     "no name just brackets",
			input:    "[1-10]",
			wantName: "",
			ranges:   []ArrayRange{{Start: 1, End: 10}},
			throttle: 0,
		},
		{
			name:    "no brackets",
			input:   "myname",
			wantErr: true,
		},
		{
			name:    "empty brackets",
			input:   "myname[]",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, spec, err := ParseLSFArraySpec(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error for input %q, got nil", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for input %q: %v", tt.input, err)
			}
			if name != tt.wantName {
				t.Errorf("name: got %q, want %q", name, tt.wantName)
			}
			if spec.Throttle != tt.throttle {
				t.Errorf("throttle: got %d, want %d", spec.Throttle, tt.throttle)
			}
			if len(spec.Ranges) != len(tt.ranges) {
				t.Fatalf("ranges length: got %d, want %d", len(spec.Ranges), len(tt.ranges))
			}
			for i, r := range spec.Ranges {
				want := tt.ranges[i]
				if r.Start != want.Start || r.End != want.End || r.Step != want.Step {
					t.Errorf("range[%d]: got {%d,%d,%d}, want {%d,%d,%d}",
						i, r.Start, r.End, r.Step, want.Start, want.End, want.Step)
				}
			}
		})
	}
}
