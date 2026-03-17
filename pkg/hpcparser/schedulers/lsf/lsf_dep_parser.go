package lsf

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// tokenKind classifies LSF dependency expression tokens.
type tokenKind int

const (
	tokIdent    tokenKind = iota // identifier or keyword (done, exit, job1, etc.)
	tokInt                       // integer literal
	tokLParen                    // (
	tokRParen                    // )
	tokLBracket                  // [
	tokRBracket                  // ]
	tokAnd                       // &&
	tokOr                        // ||
	tokNot                       // !
	tokComma                     // ,
	tokRelOp                     // >=, <=, !=, ==, >, <, ~
	tokEOF                       // end of input
)

// token is a single lexed unit from the LSF dependency expression.
type token struct {
	kind tokenKind
	val  string
	pos  int
}

// tokenizeLSFDep lexes a raw LSF -w expression string into a token slice.
// Array bracket contents (e.g. [1-10]) are absorbed into the preceding ident
// so that "job[1-10]" becomes a single tokIdent with value "job[1-10]".
func tokenizeLSFDep(s string) ([]token, error) {
	var tokens []token
	i := 0
	for i < len(s) {
		ch := s[i]

		// Skip whitespace.
		if unicode.IsSpace(rune(ch)) {
			i++
			continue
		}

		pos := i

		switch {
		case ch == '(':
			tokens = append(tokens, token{tokLParen, "(", pos})
			i++

		case ch == ')':
			tokens = append(tokens, token{tokRParen, ")", pos})
			i++

		case ch == '[':
			tokens = append(tokens, token{tokLBracket, "[", pos})
			i++

		case ch == ']':
			tokens = append(tokens, token{tokRBracket, "]", pos})
			i++

		case ch == ',':
			tokens = append(tokens, token{tokComma, ",", pos})
			i++

		case ch == '&' && i+1 < len(s) && s[i+1] == '&':
			tokens = append(tokens, token{tokAnd, "&&", pos})
			i += 2

		case ch == '|' && i+1 < len(s) && s[i+1] == '|':
			tokens = append(tokens, token{tokOr, "||", pos})
			i += 2

		case ch == '!':
			// Distinguish != (relop) from ! (not).
			if i+1 < len(s) && s[i+1] == '=' {
				tokens = append(tokens, token{tokRelOp, "!=", pos})
				i += 2
			} else {
				tokens = append(tokens, token{tokNot, "!", pos})
				i++
			}

		case ch == '>' && i+1 < len(s) && s[i+1] == '=':
			tokens = append(tokens, token{tokRelOp, ">=", pos})
			i += 2

		case ch == '<' && i+1 < len(s) && s[i+1] == '=':
			tokens = append(tokens, token{tokRelOp, "<=", pos})
			i += 2

		case ch == '=' && i+1 < len(s) && s[i+1] == '=':
			tokens = append(tokens, token{tokRelOp, "==", pos})
			i += 2

		case ch == '>':
			tokens = append(tokens, token{tokRelOp, ">", pos})
			i++

		case ch == '<':
			tokens = append(tokens, token{tokRelOp, "<", pos})
			i++

		case ch == '~':
			tokens = append(tokens, token{tokRelOp, "~", pos})
			i++

		case unicode.IsDigit(rune(ch)):
			// Scan integer.
			j := i
			for j < len(s) && unicode.IsDigit(rune(s[j])) {
				j++
			}
			tokens = append(tokens, token{tokInt, s[i:j], pos})
			i = j

		case unicode.IsLetter(rune(ch)) || ch == '_':
			// Scan identifier (letters, digits, underscores, hyphens).
			j := i
			for j < len(s) && (unicode.IsLetter(rune(s[j])) || unicode.IsDigit(rune(s[j])) || s[j] == '_' || s[j] == '-') {
				j++
			}
			val := s[i:j]
			// If the next non-whitespace char is '[', absorb bracket contents
			// into the identifier (e.g. job[1-10] -> tokIdent "job[1-10]").
			k := j
			for k < len(s) && unicode.IsSpace(rune(s[k])) {
				k++
			}
			if k < len(s) && s[k] == '[' {
				// Find matching ']'.
				end := k + 1
				for end < len(s) && s[end] != ']' {
					end++
				}
				if end < len(s) {
					val = s[i : end+1]
					j = end + 1
				}
			}
			tokens = append(tokens, token{tokIdent, val, pos})
			i = j

		default:
			return nil, fmt.Errorf("unexpected character %q at position %d", ch, i)
		}
	}
	tokens = append(tokens, token{tokEOF, "", len(s)})
	return tokens, nil
}

// lsfDepParser is a recursive descent parser for LSF -w dependency expressions.
type lsfDepParser struct {
	tokens []token
	pos    int
}

// peek returns the current token without consuming it.
func (p *lsfDepParser) peek() token {
	if p.pos >= len(p.tokens) {
		return token{tokEOF, "", 0}
	}
	return p.tokens[p.pos]
}

// consume returns the current token and advances the position.
func (p *lsfDepParser) consume() token {
	t := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return t
}

// expect consumes a token of the given kind or returns an error.
func (p *lsfDepParser) expect(k tokenKind) (token, error) {
	t := p.peek()
	if t.kind != k {
		return t, fmt.Errorf("expected token kind %d, got %q at position %d", k, t.val, t.pos)
	}
	return p.consume(), nil
}

// parseExpr is the entry point into the grammar.
// Grammar:
//
//	expr       -> or_expr
//	or_expr    -> and_expr ("||" and_expr)*
//	and_expr   -> not_expr ("&&" not_expr)*
//	not_expr   -> "!" primary | primary
//	primary    -> "(" expr ")" | condition
//	condition  -> ident "(" jobRef ["," exitSpec] ")"
func (p *lsfDepParser) parseExpr() (*ir.DependencyExpr, error) {
	return p.parseOrExpr()
}

// parseOrExpr parses OR expressions (lowest precedence).
func (p *lsfDepParser) parseOrExpr() (*ir.DependencyExpr, error) {
	left, err := p.parseAndExpr()
	if err != nil {
		return nil, err
	}

	for p.peek().kind == tokOr {
		p.consume() // consume "||"
		right, err := p.parseAndExpr()
		if err != nil {
			return nil, err
		}
		// Flatten consecutive OR into a single node.
		if left.Op == ir.DependencyOr {
			left.Children = append(left.Children, right)
		} else {
			left = &ir.DependencyExpr{
				Op:       ir.DependencyOr,
				Children: []*ir.DependencyExpr{left, right},
			}
		}
	}
	return left, nil
}

// parseAndExpr parses AND expressions (higher precedence than OR).
func (p *lsfDepParser) parseAndExpr() (*ir.DependencyExpr, error) {
	left, err := p.parseNotExpr()
	if err != nil {
		return nil, err
	}

	for p.peek().kind == tokAnd {
		p.consume() // consume "&&"
		right, err := p.parseNotExpr()
		if err != nil {
			return nil, err
		}
		// Flatten consecutive AND into a single node.
		if left.Op == ir.DependencyAnd {
			left.Children = append(left.Children, right)
		} else {
			left = &ir.DependencyExpr{
				Op:       ir.DependencyAnd,
				Children: []*ir.DependencyExpr{left, right},
			}
		}
	}
	return left, nil
}

// parseNotExpr parses NOT expressions (highest precedence).
func (p *lsfDepParser) parseNotExpr() (*ir.DependencyExpr, error) {
	if p.peek().kind == tokNot {
		p.consume() // consume "!"
		child, err := p.parsePrimary()
		if err != nil {
			return nil, err
		}
		return &ir.DependencyExpr{
			Op:       ir.DependencyNot,
			Children: []*ir.DependencyExpr{child},
		}, nil
	}
	return p.parsePrimary()
}

// parsePrimary parses a parenthesized expression or a condition leaf.
func (p *lsfDepParser) parsePrimary() (*ir.DependencyExpr, error) {
	if p.peek().kind == tokLParen {
		p.consume() // consume "("
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(tokRParen); err != nil {
			return nil, fmt.Errorf("missing closing parenthesis: %w", err)
		}
		return expr, nil
	}
	return p.parseCondition()
}

// lsfConditionMap maps LSF condition names to IR dependency types.
var lsfConditionMap = map[string]ir.DependencyType{
	"done":      ir.DepAfterOK,
	"exit":      ir.DepAfterFail,
	"ended":     ir.DepAfterAny,
	"started":   ir.DepAfterStart,
	"post_done": ir.DepAfterOK,
	"post_err":  ir.DepAfterFail,
	"numexit":   ir.DepAfterFail,
}

// parseCondition parses a single dependency condition: ident(jobRef[, exitSpec]).
func (p *lsfDepParser) parseCondition() (*ir.DependencyExpr, error) {
	// Expect condition name identifier.
	nameTok, err := p.expect(tokIdent)
	if err != nil {
		return nil, fmt.Errorf("expected condition name: %w", err)
	}

	condName := strings.ToLower(nameTok.val)
	depType, known := lsfConditionMap[condName]
	if !known {
		return nil, fmt.Errorf("unknown LSF dependency condition %q at position %d", nameTok.val, nameTok.pos)
	}

	// Expect opening paren.
	if _, err := p.expect(tokLParen); err != nil {
		return nil, fmt.Errorf("expected '(' after condition %q: %w", condName, err)
	}

	// Parse job reference (identifier or integer).
	jobRef, err := p.parseJobRef()
	if err != nil {
		return nil, fmt.Errorf("expected job reference in %q(): %w", condName, err)
	}

	leaf := &ir.DependencyExpr{
		Type:    depType,
		Targets: []string{jobRef},
	}

	// Optional comma + exit specification.
	if p.peek().kind == tokComma {
		p.consume() // consume ","
		rawExitSpec, exitCode, isRelop, err := p.parseExitSpec()
		if err != nil {
			return nil, fmt.Errorf("invalid exit spec in %q(): %w", condName, err)
		}
		if isRelop {
			// Store the relational expression in Raw for round-trip fidelity.
			leaf.Raw = rawExitSpec
		} else {
			leaf.ExitCode = exitCode
			// exit(job, 0) means success.
			if condName == "exit" && exitCode == 0 {
				leaf.Type = ir.DepAfterOK
			}
		}
	}

	// Expect closing paren.
	if _, err := p.expect(tokRParen); err != nil {
		return nil, fmt.Errorf("expected ')' to close condition %q: %w", condName, err)
	}

	return leaf, nil
}

// parseJobRef consumes a job reference token (ident or integer, possibly with
// bracket suffix already absorbed during tokenization) and returns its string.
func (p *lsfDepParser) parseJobRef() (string, error) {
	t := p.peek()
	if t.kind == tokIdent || t.kind == tokInt {
		p.consume()
		return t.val, nil
	}
	return "", fmt.Errorf("expected job name or ID, got %q at position %d", t.val, t.pos)
}

// parseExitSpec parses the exit code argument after the comma in exit(job, ...).
// Returns (rawSpec, exitCode, isRelop, error).
// For plain integers: isRelop=false, exitCode=parsed value.
// For relational: isRelop=true, rawSpec contains the full "!= 0" text.
func (p *lsfDepParser) parseExitSpec() (string, int, bool, error) {
	t := p.peek()

	// Relational operator: !=, >=, <=, ==, >, <, ~
	if t.kind == tokRelOp {
		op := t.val
		p.consume()
		numTok := p.peek()
		if numTok.kind != tokInt {
			return "", 0, true, fmt.Errorf("expected integer after relop %q, got %q", op, numTok.val)
		}
		p.consume()
		raw := op + " " + numTok.val
		return raw, 0, true, nil
	}

	// Plain integer.
	if t.kind == tokInt {
		p.consume()
		n, err := strconv.Atoi(t.val)
		if err != nil {
			return "", 0, false, fmt.Errorf("invalid exit code %q: %w", t.val, err)
		}
		return "", n, false, nil
	}

	return "", 0, false, fmt.Errorf("expected exit code or relational operator, got %q at position %d", t.val, t.pos)
}

// ParseLSFDependency parses a raw LSF -w dependency expression string into a
// DependencyExpr AST. Surrounding quotes and whitespace are stripped before
// parsing. The Raw field on the root node is set to the original input.
//
// Returns an error for empty input, unknown condition names, and syntax errors.
// For best-effort partial results from malformed expressions, callers should
// emit a SeverityWarning diagnostic and continue with nil DependencyExpr.
func ParseLSFDependency(raw string) (*ir.DependencyExpr, error) {
	original := raw

	// Strip surrounding whitespace and optional outer quotes.
	raw = strings.TrimSpace(raw)
	if len(raw) >= 2 && ((raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '\'' && raw[len(raw)-1] == '\'')) {
		raw = raw[1 : len(raw)-1]
		raw = strings.TrimSpace(raw)
	}

	if raw == "" {
		return nil, fmt.Errorf("empty LSF dependency expression")
	}

	tokens, err := tokenizeLSFDep(raw)
	if err != nil {
		return nil, fmt.Errorf("LSF dependency tokenize error: %w", err)
	}

	p := &lsfDepParser{tokens: tokens}
	expr, err := p.parseExpr()
	if err != nil {
		return nil, fmt.Errorf("LSF dependency parse error: %w", err)
	}

	// Ensure all tokens were consumed (no trailing garbage).
	if p.peek().kind != tokEOF {
		return nil, fmt.Errorf("unexpected token %q at position %d", p.peek().val, p.peek().pos)
	}

	// Always set Raw on the root node to the original input string.
	// For leaf nodes that also carry a relational exit spec in Raw (e.g.
	// "!= 0"), we overwrite with the full expression — callers that need
	// the relop text inspect ExitCode == 0 and Raw != "" on the leaf.
	expr.Raw = original

	return expr, nil
}
