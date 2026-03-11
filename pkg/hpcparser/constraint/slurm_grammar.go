package constraint

// This file contains participle grammar types for the Slurm constraint parser.
// The struct tags use participle's grammar DSL syntax, which is intentionally
// non-standard and triggers `go vet -structtag` warnings. This is expected and
// documented: https://github.com/alecthomas/participle
// Run `go vet -structtag=false ./pkg/hpcparser/constraint/...` to skip these.

// slurmExpr is a flat chain of terms connected by operators.
// Slurm evaluates & and | left-to-right at the same precedence.
type slurmExpr struct {
	First *slurmTerm     `@@`          //nolint:govet
	Rest  []*slurmOpTerm `@@*`         //nolint:govet
}

type slurmOpTerm struct {
	Op   string     `@("&" | "|")` //nolint:govet
	Term *slurmTerm `@@`           //nolint:govet
}

type slurmTerm struct {
	Group   *slurmExpr    `( "(" @@ ")"` //nolint:govet
	MatchOr *slurmMatchOr `| @@`         //nolint:govet
	Feature *slurmFeature `| @@ )`       //nolint:govet
}

type slurmFeature struct {
	Name  string `@Ident`        //nolint:govet
	Count *int   `( "*" @Int )?` //nolint:govet
}

type slurmMatchOr struct {
	First string   `"[" @Ident`          //nolint:govet
	Rest  []string `( "|" @Ident )* "]"` //nolint:govet
}
