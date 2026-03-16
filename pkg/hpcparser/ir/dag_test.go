package ir

import (
	"sort"
	"strings"
	"testing"
)

func TestDAGTopologicalSort(t *testing.T) {
	tests := []struct {
		name     string
		edges    [][2]string
		wantLen  int
		wantErr  bool
	}{
		{
			name:    "linear chain A->B->C->D",
			edges:   [][2]string{{"A", "B"}, {"B", "C"}, {"C", "D"}},
			wantLen: 4,
		},
		{
			name:    "diamond A->B,C B->D C->D",
			edges:   [][2]string{{"A", "B"}, {"A", "C"}, {"B", "D"}, {"C", "D"}},
			wantLen: 4,
		},
		{
			name:    "disconnected A->B and C->D",
			edges:   [][2]string{{"A", "B"}, {"C", "D"}},
			wantLen: 4,
		},
		{
			name:    "single node",
			edges:   nil, // node added manually
			wantLen: 1,
		},
		{
			name:    "empty graph",
			edges:   nil,
			wantLen: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dag := NewDAG[string]()
			if tt.name == "single node" {
				dag.AddNode("A")
			}
			for _, e := range tt.edges {
				dag.AddEdge(e[0], e[1])
			}

			order, err := dag.TopologicalSort()
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(order) != tt.wantLen {
				t.Fatalf("got %d nodes, want %d", len(order), tt.wantLen)
			}

			// Verify topological property: for every edge u->v, u appears before v.
			pos := make(map[string]int, len(order))
			for i, n := range order {
				pos[n] = i
			}
			for _, e := range tt.edges {
				if pos[e[0]] >= pos[e[1]] {
					t.Errorf("edge %s->%s violates order: pos[%s]=%d >= pos[%s]=%d",
						e[0], e[1], e[0], pos[e[0]], e[1], pos[e[1]])
				}
			}
		})
	}
}

func TestDAGCycleDetection(t *testing.T) {
	tests := []struct {
		name  string
		edges [][2]string
		want  bool
	}{
		{
			name:  "simple cycle A->B->C->A",
			edges: [][2]string{{"A", "B"}, {"B", "C"}, {"C", "A"}},
			want:  true,
		},
		{
			name:  "self-loop A->A",
			edges: [][2]string{{"A", "A"}},
			want:  true,
		},
		{
			name:  "cycle in larger graph",
			edges: [][2]string{{"A", "B"}, {"B", "C"}, {"C", "D"}, {"D", "B"}, {"A", "E"}},
			want:  true,
		},
		{
			name:  "no cycle diamond",
			edges: [][2]string{{"A", "B"}, {"A", "C"}, {"B", "D"}, {"C", "D"}},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dag := NewDAG[string]()
			for _, e := range tt.edges {
				dag.AddEdge(e[0], e[1])
			}
			if got := dag.HasCycle(); got != tt.want {
				t.Errorf("HasCycle() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDAGCycleErrorMessage(t *testing.T) {
	dag := NewDAG[string]()
	dag.AddEdge("A", "B")
	dag.AddEdge("B", "C")
	dag.AddEdge("C", "A")

	_, err := dag.TopologicalSort()
	if err == nil {
		t.Fatal("expected cycle error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "cycle detected involving 3 nodes") {
		t.Errorf("error message %q does not mention 3 cycle nodes", msg)
	}
}

func TestDAGAncestorsDescendants(t *testing.T) {
	// Diamond: A -> B -> D, A -> C -> D
	dag := NewDAG[string]()
	dag.AddEdge("A", "B")
	dag.AddEdge("A", "C")
	dag.AddEdge("B", "D")
	dag.AddEdge("C", "D")

	t.Run("ancestors of D", func(t *testing.T) {
		anc := dag.Ancestors("D")
		sort.Strings(anc)
		want := []string{"A", "B", "C"}
		if !sliceEqual(anc, want) {
			t.Errorf("Ancestors(D) = %v, want %v", anc, want)
		}
	})

	t.Run("ancestors of A", func(t *testing.T) {
		anc := dag.Ancestors("A")
		if len(anc) != 0 {
			t.Errorf("Ancestors(A) = %v, want empty", anc)
		}
	})

	t.Run("descendants of A", func(t *testing.T) {
		desc := dag.Descendants("A")
		sort.Strings(desc)
		want := []string{"B", "C", "D"}
		if !sliceEqual(desc, want) {
			t.Errorf("Descendants(A) = %v, want %v", desc, want)
		}
	})

	t.Run("descendants of D", func(t *testing.T) {
		desc := dag.Descendants("D")
		if len(desc) != 0 {
			t.Errorf("Descendants(D) = %v, want empty", desc)
		}
	})
}

func TestDAGTransitiveReduction(t *testing.T) {
	tests := []struct {
		name      string
		edges     [][2]string
		wantEdges int
	}{
		{
			name:      "triangle A->B B->C A->C removes A->C",
			edges:     [][2]string{{"A", "B"}, {"B", "C"}, {"A", "C"}},
			wantEdges: 2,
		},
		{
			name:      "diamond keeps all edges",
			edges:     [][2]string{{"A", "B"}, {"A", "C"}, {"B", "D"}, {"C", "D"}},
			wantEdges: 4,
		},
		{
			name:      "chain with shortcut A->B->C->D plus A->D",
			edges:     [][2]string{{"A", "B"}, {"B", "C"}, {"C", "D"}, {"A", "D"}},
			wantEdges: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dag := NewDAG[string]()
			for _, e := range tt.edges {
				dag.AddEdge(e[0], e[1])
			}
			dag.TransitiveReduction()
			if got := dag.EdgeCount(); got != tt.wantEdges {
				t.Errorf("EdgeCount after reduction = %d, want %d", got, tt.wantEdges)
			}
		})
	}
}

func TestDAGDOT(t *testing.T) {
	dag := NewDAG[string]()
	dag.AddEdge("A", "B")
	dag.AddEdge("B", "C")

	dot := dag.DOT("test")

	checks := []string{"digraph test", `"A"`, `"B"`, `"C"`, "->"}
	for _, c := range checks {
		if !strings.Contains(dot, c) {
			t.Errorf("DOT output missing %q:\n%s", c, dot)
		}
	}
}

func TestDAGIntegerNodes(t *testing.T) {
	dag := NewDAG[int]()
	dag.AddEdge(1, 2)
	dag.AddEdge(2, 3)
	dag.AddEdge(1, 3)

	if dag.NodeCount() != 3 {
		t.Fatalf("NodeCount = %d, want 3", dag.NodeCount())
	}

	order, err := dag.TopologicalSort()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(order) != 3 {
		t.Fatalf("got %d nodes in sort, want 3", len(order))
	}

	// Verify 1 comes before 2, 2 comes before 3.
	pos := make(map[int]int)
	for i, n := range order {
		pos[n] = i
	}
	if pos[1] >= pos[2] {
		t.Errorf("1 should come before 2")
	}
	if pos[2] >= pos[3] {
		t.Errorf("2 should come before 3")
	}
}

func TestDAGNodeCountEdgeCount(t *testing.T) {
	dag := NewDAG[string]()
	if dag.NodeCount() != 0 || dag.EdgeCount() != 0 {
		t.Fatal("new DAG should have 0 nodes and 0 edges")
	}

	dag.AddNode("A")
	dag.AddNode("B")
	dag.AddEdge("A", "B")
	dag.AddEdge("A", "C") // C implicitly added

	if dag.NodeCount() != 3 {
		t.Errorf("NodeCount = %d, want 3", dag.NodeCount())
	}
	if dag.EdgeCount() != 2 {
		t.Errorf("EdgeCount = %d, want 2", dag.EdgeCount())
	}
}

func TestDAGDOTDeterministic(t *testing.T) {
	// Run DOT multiple times on the same graph; output must be identical.
	dag := NewDAG[string]()
	dag.AddEdge("C", "D")
	dag.AddEdge("A", "B")
	dag.AddEdge("B", "C")

	first := dag.DOT("determinism")
	for i := 0; i < 10; i++ {
		if got := dag.DOT("determinism"); got != first {
			t.Fatalf("DOT output not deterministic on iteration %d", i)
		}
	}
}

// sliceEqual compares two string slices for equality.
func sliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
