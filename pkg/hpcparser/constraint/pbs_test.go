package constraint

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestParsePBSChunks(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      []ir.Chunk
		wantErr   bool
		wantCount int // expected number of chunks if not checking full slice
	}{
		{
			name:  "single chunk basic",
			input: "4:ncpus=2",
			want: []ir.Chunk{
				{Count: 4, NCpus: 2},
			},
		},
		{
			name:  "single chunk with mem and gpus",
			input: "2:ncpus=8:mem=16gb:ngpus=4",
			want: []ir.Chunk{
				{Count: 2, NCpus: 8, Mem: "16gb", NGpus: 4},
			},
		},
		{
			name:  "heterogeneous two chunks",
			input: "6:ncpus=2+3:ncpus=8",
			want: []ir.Chunk{
				{Count: 6, NCpus: 2},
				{Count: 3, NCpus: 8},
			},
		},
		{
			name:  "heterogeneous three chunks with mpiprocs",
			input: "1:ncpus=4:mpiprocs=4+2:ncpus=8:mpiprocs=8+1:ncpus=16:ngpus=2",
			want: []ir.Chunk{
				{Count: 1, NCpus: 4, MpiProcs: 4},
				{Count: 2, NCpus: 8, MpiProcs: 8},
				{Count: 1, NCpus: 16, NGpus: 2},
			},
		},
		{
			name:  "custom resource keys",
			input: "2:ncpus=4:arch=linux:interconnect=hdr",
			want: []ir.Chunk{
				{Count: 2, NCpus: 4, Custom: map[string]string{
					"arch":         "linux",
					"interconnect": "hdr",
				}},
			},
		},
		{
			name:  "mixed known and custom keys",
			input: "1:ncpus=2:mem=8gb:ngpus=1:software=matlab:license=campus",
			want: []ir.Chunk{
				{Count: 1, NCpus: 2, Mem: "8gb", NGpus: 1, Custom: map[string]string{
					"software": "matlab",
					"license":  "campus",
				}},
			},
		},
		{
			name:    "empty input",
			input:   "",
			wantErr: true,
		},
		{
			name:    "invalid count",
			input:   "abc:ncpus=2",
			wantErr: true,
		},
		{
			name:  "whitespace handling",
			input: " 4 : ncpus = 2 + 3 : ncpus = 8 ",
			want: []ir.Chunk{
				{Count: 4, NCpus: 2},
				{Count: 3, NCpus: 8},
			},
		},
		{
			name:  "count only",
			input: "5",
			want: []ir.Chunk{
				{Count: 5},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePBSChunks(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantCount > 0 {
				if len(got) != tt.wantCount {
					t.Fatalf("expected %d chunks, got %d", tt.wantCount, len(got))
				}
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("expected %d chunks, got %d: %+v", len(tt.want), len(got), got)
			}
			for i, want := range tt.want {
				g := got[i]
				if g.Count != want.Count {
					t.Errorf("chunk[%d].Count = %d, want %d", i, g.Count, want.Count)
				}
				if g.NCpus != want.NCpus {
					t.Errorf("chunk[%d].NCpus = %d, want %d", i, g.NCpus, want.NCpus)
				}
				if g.Mem != want.Mem {
					t.Errorf("chunk[%d].Mem = %q, want %q", i, g.Mem, want.Mem)
				}
				if g.NGpus != want.NGpus {
					t.Errorf("chunk[%d].NGpus = %d, want %d", i, g.NGpus, want.NGpus)
				}
				if g.MpiProcs != want.MpiProcs {
					t.Errorf("chunk[%d].MpiProcs = %d, want %d", i, g.MpiProcs, want.MpiProcs)
				}
				if len(g.Custom) != len(want.Custom) {
					t.Errorf("chunk[%d].Custom len = %d, want %d", i, len(g.Custom), len(want.Custom))
				}
				for k, v := range want.Custom {
					if g.Custom[k] != v {
						t.Errorf("chunk[%d].Custom[%q] = %q, want %q", i, k, g.Custom[k], v)
					}
				}
			}
		})
	}
}

func TestParsePBSPlacement(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    *ir.Placement
		wantErr bool
	}{
		{
			name:  "scatter only",
			input: "scatter",
			want:  &ir.Placement{Arrangement: ir.PlacementScatter},
		},
		{
			name:  "pack only",
			input: "pack",
			want:  &ir.Placement{Arrangement: ir.PlacementPack},
		},
		{
			name:  "free only",
			input: "free",
			want:  &ir.Placement{Arrangement: ir.PlacementFree},
		},
		{
			name:  "scatter with excl sharing",
			input: "scatter:excl",
			want:  &ir.Placement{Arrangement: ir.PlacementScatter, Sharing: "excl"},
		},
		{
			name:  "pack with shared",
			input: "pack:shared",
			want:  &ir.Placement{Arrangement: ir.PlacementPack, Sharing: "shared"},
		},
		{
			name:  "scatter with group",
			input: "scatter:group=switch",
			want:  &ir.Placement{Arrangement: ir.PlacementScatter, GroupBy: "switch"},
		},
		{
			name:  "pack with excl and group",
			input: "pack:excl:group=host",
			want:  &ir.Placement{Arrangement: ir.PlacementPack, Sharing: "excl", GroupBy: "host"},
		},
		{
			name:  "excl as arrangement",
			input: "excl",
			want:  &ir.Placement{Arrangement: ir.PlacementExcl},
		},
		{
			name:  "exclhost sharing",
			input: "scatter:exclhost",
			want:  &ir.Placement{Arrangement: ir.PlacementScatter, Sharing: "exclhost"},
		},
		{
			name:    "empty input",
			input:   "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePBSPlacement(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Arrangement != tt.want.Arrangement {
				t.Errorf("Arrangement = %q, want %q", got.Arrangement, tt.want.Arrangement)
			}
			if got.Sharing != tt.want.Sharing {
				t.Errorf("Sharing = %q, want %q", got.Sharing, tt.want.Sharing)
			}
			if got.GroupBy != tt.want.GroupBy {
				t.Errorf("GroupBy = %q, want %q", got.GroupBy, tt.want.GroupBy)
			}
		})
	}
}
