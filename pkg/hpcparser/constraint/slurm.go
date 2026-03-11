// Package constraint provides parsers for HPC scheduler constraint expressions.
// The Slurm parser handles --constraint values like "(gpu&a100)|(gpu&v100)",
// matching OR brackets "[rack1|rack2]", feature counts "gpu*4", and Slurm's
// left-to-right precedence (& and | at the same level, no implicit precedence).
package constraint

import (
	"fmt"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// ---------- Lexer ----------

var slurmLexer = lexer.MustSimple([]lexer.SimpleRule{
	{Name: "Ident", Pattern: `[a-zA-Z_][a-zA-Z0-9_-]*`},
	{Name: "Int", Pattern: `[0-9]+`},
	{Name: "And", Pattern: `&`},
	{Name: "Or", Pattern: `\|`},
	{Name: "Star", Pattern: `\*`},
	{Name: "LParen", Pattern: `\(`},
	{Name: "RParen", Pattern: `\)`},
	{Name: "LBracket", Pattern: `\[`},
	{Name: "RBracket", Pattern: `\]`},
	{Name: "Whitespace", Pattern: `\s+`},
})

// ---------- Grammar AST (participle) ----------

// slurmExpr is a flat chain of terms connected by operators.
// Slurm evaluates & and | left-to-right at the same precedence.
type slurmExpr struct {
	First *slurmTerm    `@@`
	Rest  []*slurmOpTerm `@@*`
}

type slurmOpTerm struct {
	Op   string     `@("&" | "|")`
	Term *slurmTerm `@@`
}

type slurmTerm struct {
	Group   *slurmExpr    `( "(" @@ ")"`
	MatchOr *slurmMatchOr `| @@`
	Feature *slurmFeature `| @@ )`
}

type slurmFeature struct {
	Name  string `@Ident`
	Count *int   `( "*" @Int )?`
}

type slurmMatchOr struct {
	First string   `"[" @Ident`
	Rest  []string `( "|" @Ident )* "]"`
}

// ---------- Parser ----------

var slurmParser = participle.MustBuild[slurmExpr](
	participle.Lexer(slurmLexer),
	participle.Elide("Whitespace"),
)

// ParseSlurmConstraint parses a Slurm --constraint expression into an IR AST.
// The expression may contain features, counts (*N), AND (&), OR (|),
// parenthesized grouping, and matching OR brackets ([feat1|feat2]).
//
// Slurm uses left-to-right evaluation with & and | at the same precedence.
// For example, "foo&bar|baz" is parsed as ((foo&bar)|baz).
func ParseSlurmConstraint(expr string) (*ir.ConstraintExpr, error) {
	if expr == "" {
		return nil, fmt.Errorf("empty constraint expression")
	}

	parsed, err := slurmParser.ParseString("", expr)
	if err != nil {
		return nil, fmt.Errorf("parsing constraint %q: %w", expr, err)
	}

	root := convertExpr(parsed)
	root.Raw = expr
	return root, nil
}

// ---------- Conversion to IR ----------

// convertExpr folds the flat chain into a left-associative binary tree.
// a&b|c becomes Or(And(a, b), c).
func convertExpr(e *slurmExpr) *ir.ConstraintExpr {
	if e == nil {
		return nil
	}

	result := convertTerm(e.First)

	for _, opTerm := range e.Rest {
		right := convertTerm(opTerm.Term)
		op := opToConstraint(opTerm.Op)

		// If the result already has the same operator, extend its children
		// to keep the tree flat for chains of the same operator.
		if result.Op == op && len(result.Children) > 0 {
			result.Children = append(result.Children, right)
		} else {
			result = &ir.ConstraintExpr{
				Op:       op,
				Children: []*ir.ConstraintExpr{result, right},
			}
		}
	}

	return result
}

func convertTerm(t *slurmTerm) *ir.ConstraintExpr {
	if t == nil {
		return nil
	}
	switch {
	case t.Group != nil:
		return convertExpr(t.Group)
	case t.MatchOr != nil:
		return convertMatchOr(t.MatchOr)
	case t.Feature != nil:
		return convertFeature(t.Feature)
	default:
		return nil
	}
}

func convertFeature(f *slurmFeature) *ir.ConstraintExpr {
	node := &ir.ConstraintExpr{
		Feature: f.Name,
	}
	if f.Count != nil {
		node.Count = *f.Count
	}
	return node
}

func convertMatchOr(m *slurmMatchOr) *ir.ConstraintExpr {
	children := make([]*ir.ConstraintExpr, 0, 1+len(m.Rest))
	children = append(children, &ir.ConstraintExpr{Feature: m.First})
	for _, name := range m.Rest {
		children = append(children, &ir.ConstraintExpr{Feature: name})
	}
	return &ir.ConstraintExpr{
		Op:       ir.ConstraintMatchOr,
		Children: children,
	}
}

func opToConstraint(op string) ir.ConstraintOp {
	switch op {
	case "&":
		return ir.ConstraintAnd
	case "|":
		return ir.ConstraintOr
	default:
		return ir.ConstraintAnd
	}
}
