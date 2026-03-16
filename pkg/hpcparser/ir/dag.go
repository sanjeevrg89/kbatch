package ir

import (
	"fmt"
	"sort"
	"strings"
)

// DAG is a generic directed acyclic graph. It is used to model job dependency
// relationships built from DependencyExpr values. The type parameter T must be
// comparable so it can serve as a map key.
type DAG[T comparable] struct {
	nodes map[T]bool
	edges map[T][]T // adjacency list: from -> [to1, to2, ...]
}

// NewDAG creates an empty DAG.
func NewDAG[T comparable]() *DAG[T] {
	return &DAG[T]{
		nodes: make(map[T]bool),
		edges: make(map[T][]T),
	}
}

// AddNode adds a node to the graph. If the node already exists this is a no-op.
func (d *DAG[T]) AddNode(node T) {
	d.nodes[node] = true
}

// AddEdge adds a directed edge from -> to. Both nodes are implicitly added if
// they do not already exist.
func (d *DAG[T]) AddEdge(from, to T) {
	d.nodes[from] = true
	d.nodes[to] = true
	d.edges[from] = append(d.edges[from], to)
}

// Nodes returns all nodes in the graph. Order is not guaranteed.
func (d *DAG[T]) Nodes() []T {
	out := make([]T, 0, len(d.nodes))
	for n := range d.nodes {
		out = append(out, n)
	}
	return out
}

// Edges returns the direct successors of the given node.
func (d *DAG[T]) Edges(node T) []T {
	return d.edges[node]
}

// NodeCount returns the number of nodes in the graph.
func (d *DAG[T]) NodeCount() int {
	return len(d.nodes)
}

// EdgeCount returns the total number of edges in the graph.
func (d *DAG[T]) EdgeCount() int {
	count := 0
	for _, targets := range d.edges {
		count += len(targets)
	}
	return count
}

// TopologicalSort returns nodes in a valid topological order using Kahn's
// algorithm. If the graph contains a cycle an error is returned listing the
// participant nodes (up to 10).
func (d *DAG[T]) TopologicalSort() ([]T, error) {
	// Build in-degree map.
	inDegree := make(map[T]int, len(d.nodes))
	for n := range d.nodes {
		inDegree[n] = 0
	}
	for _, targets := range d.edges {
		for _, t := range targets {
			inDegree[t]++
		}
	}

	// Collect zero-degree nodes and sort for determinism.
	var queue []T
	for n, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, n)
		}
	}
	sortSlice(queue)

	var result []T
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		result = append(result, node)

		var newZero []T
		for _, succ := range d.edges[node] {
			inDegree[succ]--
			if inDegree[succ] == 0 {
				newZero = append(newZero, succ)
			}
		}
		sortSlice(newZero)
		queue = append(queue, newZero...)
	}

	if len(result) != len(d.nodes) {
		// Collect cycle participants (nodes not in result).
		resultSet := make(map[T]bool, len(result))
		for _, n := range result {
			resultSet[n] = true
		}
		var cycleNodes []string
		for n := range d.nodes {
			if !resultSet[n] {
				cycleNodes = append(cycleNodes, fmt.Sprintf("%v", n))
			}
		}
		sort.Strings(cycleNodes)
		display := cycleNodes
		if len(display) > 10 {
			display = display[:10]
		}
		return nil, fmt.Errorf("cycle detected involving %d nodes: [%s]", len(cycleNodes), strings.Join(display, ", "))
	}

	return result, nil
}

// HasCycle returns true if the graph contains at least one cycle.
func (d *DAG[T]) HasCycle() bool {
	_, err := d.TopologicalSort()
	return err != nil
}

// Ancestors returns all transitive predecessors of the given node using DFS on
// the reversed graph.
func (d *DAG[T]) Ancestors(node T) []T {
	// Build reverse adjacency list.
	rev := make(map[T][]T, len(d.nodes))
	for from, targets := range d.edges {
		for _, to := range targets {
			rev[to] = append(rev[to], from)
		}
	}

	visited := make(map[T]bool)
	var dfs func(T)
	dfs = func(n T) {
		for _, pred := range rev[n] {
			if !visited[pred] {
				visited[pred] = true
				dfs(pred)
			}
		}
	}
	dfs(node)

	out := make([]T, 0, len(visited))
	for n := range visited {
		out = append(out, n)
	}
	return out
}

// Descendants returns all transitive successors of the given node using DFS.
func (d *DAG[T]) Descendants(node T) []T {
	visited := make(map[T]bool)
	var dfs func(T)
	dfs = func(n T) {
		for _, succ := range d.edges[n] {
			if !visited[succ] {
				visited[succ] = true
				dfs(succ)
			}
		}
	}
	dfs(node)

	out := make([]T, 0, len(visited))
	for n := range visited {
		out = append(out, n)
	}
	return out
}

// TransitiveReduction removes redundant edges in-place. An edge from -> to is
// redundant if there is another path from -> ... -> to of length >= 2.
func (d *DAG[T]) TransitiveReduction() {
	for from := range d.nodes {
		successors := d.edges[from]
		if len(successors) < 2 {
			continue
		}

		// For each direct successor, check if it is reachable via another
		// successor (i.e., there is a longer path).
		redundant := make(map[T]bool)
		for _, s := range successors {
			// All descendants of s that are also direct successors are redundant.
			desc := d.Descendants(s)
			for _, dd := range desc {
				if dd != s {
					redundant[dd] = true
				}
			}
		}

		if len(redundant) > 0 {
			filtered := make([]T, 0, len(successors))
			for _, s := range successors {
				if !redundant[s] {
					filtered = append(filtered, s)
				}
			}
			d.edges[from] = filtered
		}
	}
}

// DOT exports the graph in Graphviz DOT format. Output is sorted for
// deterministic results.
func (d *DAG[T]) DOT(name string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("digraph %s {\n", name))

	// Sorted node list.
	nodeStrs := make([]string, 0, len(d.nodes))
	for n := range d.nodes {
		nodeStrs = append(nodeStrs, fmt.Sprintf("%v", n))
	}
	sort.Strings(nodeStrs)

	for _, ns := range nodeStrs {
		b.WriteString(fmt.Sprintf("  %q;\n", ns))
	}

	// Sorted edge list.
	type edge struct{ from, to string }
	var edgeList []edge
	for from, targets := range d.edges {
		for _, to := range targets {
			edgeList = append(edgeList, edge{fmt.Sprintf("%v", from), fmt.Sprintf("%v", to)})
		}
	}
	sort.Slice(edgeList, func(i, j int) bool {
		if edgeList[i].from != edgeList[j].from {
			return edgeList[i].from < edgeList[j].from
		}
		return edgeList[i].to < edgeList[j].to
	})
	for _, e := range edgeList {
		b.WriteString(fmt.Sprintf("  %q -> %q;\n", e.from, e.to))
	}

	b.WriteString("}\n")
	return b.String()
}

// sortSlice sorts a slice of any comparable type by its string representation.
// This provides deterministic ordering for topological sort output.
func sortSlice[T comparable](s []T) {
	sort.Slice(s, func(i, j int) bool {
		return fmt.Sprintf("%v", s[i]) < fmt.Sprintf("%v", s[j])
	})
}
