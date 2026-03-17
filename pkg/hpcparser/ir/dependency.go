package ir

import "strings"

// DependencyOp represents a boolean operator in a dependency expression AST.
type DependencyOp string

const (
	// DependencyAnd requires all child conditions to be satisfied.
	DependencyAnd DependencyOp = "and"

	// DependencyOr requires at least one child condition to be satisfied.
	DependencyOr DependencyOp = "or"

	// DependencyNot negates the child condition.
	DependencyNot DependencyOp = "not"
)

// DependencyType represents the kind of dependency relationship between jobs.
type DependencyType string

const (
	// DepAfterOK runs after the dependency completes successfully.
	DepAfterOK DependencyType = "afterok"

	// DepAfterFail runs after the dependency fails.
	DepAfterFail DependencyType = "afterfail"

	// DepAfterAny runs after the dependency completes regardless of status.
	DepAfterAny DependencyType = "afterany"

	// DepAfterStart runs after the dependency starts executing.
	DepAfterStart DependencyType = "afterstart"

	// DepAfterCorr runs after the corresponding array task completes.
	DepAfterCorr DependencyType = "aftercorr"

	// DepSingleton runs only if no other job with the same name is running.
	DepSingleton DependencyType = "singleton"

	// DepBefore ensures this job starts before the dependency.
	DepBefore DependencyType = "before"

	// DepBeforeOK starts this job before the dependency completes successfully.
	DepBeforeOK DependencyType = "beforeok"

	// DepBeforeFail starts this job before the dependency fails.
	DepBeforeFail DependencyType = "beforefail"
)

// DependencyExpr is an AST node for a parsed job dependency expression.
// Leaf nodes have Type and optionally Targets set. Interior nodes have Op
// and Children set. The Raw field is only populated on the root node for
// round-trip fidelity.
type DependencyExpr struct {
	// Op is the boolean operator combining Children. Empty for leaf nodes.
	Op DependencyOp `json:"op,omitempty" yaml:"op,omitempty"`

	// Type is the dependency type for leaf nodes (e.g., afterok, singleton).
	Type DependencyType `json:"type,omitempty" yaml:"type,omitempty"`

	// Targets lists the job IDs or names this dependency refers to.
	Targets []string `json:"targets,omitempty" yaml:"targets,omitempty"`

	// Negate inverts the dependency condition.
	Negate bool `json:"negate,omitempty" yaml:"negate,omitempty"`

	// ExitCode is a specific exit code condition used by LSF and LoadLeveler.
	ExitCode int `json:"exit_code,omitempty" yaml:"exit_code,omitempty"`

	// Children holds sub-expressions for interior (Op) nodes.
	Children []*DependencyExpr `json:"children,omitempty" yaml:"children,omitempty"`

	// Raw is the original dependency string, only populated on the root node
	// for round-trip preservation.
	Raw string `json:"raw,omitempty" yaml:"raw,omitempty"`
}

// IsValidDependencyType returns true if t is one of the 9 defined dependency types.
func IsValidDependencyType(t DependencyType) bool {
	switch t {
	case DepAfterOK, DepAfterFail, DepAfterAny, DepAfterStart, DepAfterCorr,
		DepSingleton, DepBefore, DepBeforeOK, DepBeforeFail:
		return true
	default:
		return false
	}
}

// IsLeaf returns true when this node is a leaf (has a dependency type but no
// boolean operator).
func (d *DependencyExpr) IsLeaf() bool {
	if d == nil {
		return false
	}
	return d.Op == "" && d.Type != ""
}

// String re-serializes the dependency expression to a human-readable string.
// Leaf nodes produce "type(target1,target2)" or just "type" if no targets.
// AND nodes join children with " && ". OR nodes join with " || ". NOT nodes
// produce "!(child)". A nil receiver returns "".
func (d *DependencyExpr) String() string {
	if d == nil {
		return ""
	}

	// Leaf node.
	if d.Op == "" {
		s := string(d.Type)
		if len(d.Targets) > 0 {
			s += "(" + strings.Join(d.Targets, ",") + ")"
		}
		return s
	}

	// NOT node.
	if d.Op == DependencyNot {
		if len(d.Children) > 0 {
			return "!(" + d.Children[0].String() + ")"
		}
		return "!()"
	}

	// AND/OR interior node.
	sep := " && "
	if d.Op == DependencyOr {
		sep = " || "
	}

	parts := make([]string, 0, len(d.Children))
	for _, child := range d.Children {
		s := child.String()
		// Wrap children in parens when they have a different compound Op.
		if child.Op != "" && child.Op != d.Op {
			s = "(" + s + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, sep)
}
