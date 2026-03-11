package ir

import "strings"

// ConstraintOp represents an operator in a Slurm constraint expression AST.
// Constraint expressions use & (AND), | (OR), and bracket notation (match-or)
// to combine feature requirements.
type ConstraintOp string

const (
	// ConstraintAnd requires all child features to be present on the node.
	ConstraintAnd ConstraintOp = "&"

	// ConstraintOr accepts any one of the child features on the node.
	ConstraintOr ConstraintOp = "|"

	// ConstraintMatchOr represents Slurm's bracket notation [feat1|feat2]
	// where the scheduler picks one matching feature across the allocation.
	ConstraintMatchOr ConstraintOp = "match_or"
)

// ConstraintExpr is an AST node for a parsed Slurm --constraint expression.
// Leaf nodes have Feature set (and optionally Count). Interior nodes have
// Op and Children set. The Raw field is only populated on the root node
// for round-trip fidelity.
type ConstraintExpr struct {
	// Op is the operator combining Children. Empty for leaf nodes.
	Op ConstraintOp `json:"op,omitempty" yaml:"op,omitempty"`

	// Feature is the feature name for leaf nodes (e.g., "gpu", "haswell").
	Feature string `json:"feature,omitempty" yaml:"feature,omitempty"`

	// Count is the optional multiplier from Slurm's *N syntax (e.g., gpu*2).
	// Zero means no multiplier was specified.
	Count int `json:"count,omitempty" yaml:"count,omitempty"`

	// Children holds sub-expressions for interior (Op) nodes.
	Children []*ConstraintExpr `json:"children,omitempty" yaml:"children,omitempty"`

	// Raw is the original constraint string, only populated on the root node
	// for round-trip preservation.
	Raw string `json:"raw,omitempty" yaml:"raw,omitempty"`
}

// FlatFeatures returns the feature names if this expression is a simple
// AND-only chain of leaf features with no nesting, OR, or MatchOr nodes.
// This enables backward-compatible flat feature lists for simple constraints
// like "gpu&haswell&infiniband".
//
// Returns (features, true) for AND-only expressions.
// Returns (nil, false) for any expression containing OR, MatchOr, or grouping.
func (c *ConstraintExpr) FlatFeatures() ([]string, bool) {
	if c == nil {
		return nil, false
	}
	// Single leaf node.
	if c.Op == "" && c.Feature != "" {
		return []string{c.Feature}, true
	}
	// Only AND chains qualify.
	if c.Op != ConstraintAnd {
		return nil, false
	}
	var features []string
	for _, child := range c.Children {
		if child.Op != "" || child.Feature == "" {
			// Nested operator or empty leaf -- not flat.
			return nil, false
		}
		features = append(features, child.Feature)
	}
	return features, len(features) > 0
}

// String re-serializes the AST to a Slurm constraint expression string.
// Leaf nodes return "feature" or "feature*count". AND nodes join children
// with "&". OR nodes join with "|". MatchOr uses "[child|child]" notation.
func (c *ConstraintExpr) String() string {
	if c == nil {
		return ""
	}
	// Leaf node.
	if c.Op == "" {
		if c.Count > 0 {
			return c.Feature + "*" + itoa(c.Count)
		}
		return c.Feature
	}

	parts := make([]string, 0, len(c.Children))
	for _, child := range c.Children {
		s := child.String()
		// Wrap grouped sub-expressions in parentheses when they contain
		// a different operator at a lower precedence level.
		if child.Op != "" && child.Op != c.Op && child.Op != ConstraintMatchOr {
			s = "(" + s + ")"
		}
		parts = append(parts, s)
	}

	switch c.Op {
	case ConstraintAnd:
		return strings.Join(parts, "&")
	case ConstraintOr:
		return strings.Join(parts, "|")
	case ConstraintMatchOr:
		return "[" + strings.Join(parts, "|") + "]"
	default:
		return strings.Join(parts, "&")
	}
}

// itoa converts a small positive integer to its string representation
// without importing strconv.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for n > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[pos:])
}
