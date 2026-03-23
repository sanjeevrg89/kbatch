package constraint

// This file contains participle grammar types for the Slurm constraint parser.
// The struct tags use participle's grammar DSL syntax wrapped in parser:"" keys.
// See: https://github.com/alecthomas/participle

// slurmExpr is a flat chain of terms connected by operators.
// Slurm evaluates & and | left-to-right at the same precedence.
type slurmExpr struct {
	First *slurmTerm     `parser:"@@"`
	Rest  []*slurmOpTerm `parser:"@@*"`
}

type slurmOpTerm struct {
	Op   string     `parser:"@('&' | '|')"`
	Term *slurmTerm `parser:"@@"`
}

type slurmTerm struct {
	Group   *slurmExpr    `parser:"( '(' @@ ')'"`
	MatchOr *slurmMatchOr `parser:"| @@"`
	Feature *slurmFeature `parser:"| @@ )"`
}

type slurmFeature struct {
	Name  string `parser:"@Ident"`
	Count *int   `parser:"( '*' @Int )?"`
}

type slurmMatchOr struct {
	First string   `parser:"'[' @Ident"`
	Rest  []string `parser:"( '|' @Ident )* ']'"`
}
