// Package input is the input the performance gates lex with grammars-v4's
// PlSqlLexer.g4 (see //differential/plsql): PL/SQL-like scripts made from a
// fixed seed. PlSqlLexer.g4 has about 2,000 keywords, matched in any case,
// so galop's static DFA for it stops at its state limit and the lexer
// matches the rest of most keywords on the DFA its simulator fills in at
// runtime, as ANTLR's lexer matches every token. The gates hold galop's
// lexers to be no slower than ANTLR's on it. It is a package of its own, with
// no generated code, so that the tool writing the gates' input builds
// quickly.
package input

import (
	"math/rand"
	"regexp"
	"strings"
)

// Files and Lines size the performance gates' input (see Input).
const (
	Files = 100
	Lines = 30
)

// keywordRule is a lexer rule that is one keyword: `SELECT : 'SELECT';`.
var keywordRule = regexp.MustCompile(`(?m)^([A-Z][A-Z0-9_]*)\s*:\s*'([A-Z][A-Z0-9_]*)'\s*;`)

// Keywords are the keywords of grammar, PlSqlLexer.g4's text: the literal of
// each rule that is exactly one, in order.
func Keywords(grammar string) []string {
	var out []string
	for _, m := range keywordRule.FindAllStringSubmatch(grammar, -1) {
		out = append(out, m[2])
	}
	return out
}

// Input is the performance gates' input: files scripts of lines lines each,
// the i-th made from seed i+1, with keywords from keywords (see Keywords).
func Input(keywords []string, files, lines int) []string {
	srcs := make([]string, files)
	for i := range srcs {
		srcs[i] = Source(keywords, int64(i+1), lines)
	}
	return srcs
}

// common are keywords PL/SQL code uses most, so that they come up more often
// than the rest of the grammar's.
var common = strings.Fields(`SELECT FROM WHERE AND OR NOT IN IS NULL AS ON JOIN LEFT
	INNER OUTER GROUP BY ORDER HAVING UNION ALL DISTINCT INSERT INTO VALUES UPDATE
	SET DELETE CREATE OR REPLACE TABLE VIEW INDEX PACKAGE BODY PROCEDURE FUNCTION
	RETURN BEGIN END IF THEN ELSE ELSIF LOOP FOR WHILE EXIT WHEN CASE DECLARE
	CURSOR OPEN FETCH CLOSE COMMIT ROLLBACK EXCEPTION RAISE VARCHAR2 NUMBER DATE
	INTEGER BOOLEAN CONSTANT DEFAULT PRIMARY KEY FOREIGN REFERENCES CONSTRAINT
	SEQUENCE TRIGGER BEFORE AFTER EACH ROW GRANT EXECUTE TO PARTITION TABLESPACE
	MERGE USING MATCHED BETWEEN LIKE EXISTS COUNT SUM MAX MIN NVL DECODE TO_DATE
	TO_CHAR SYSDATE ROWNUM DESC ASC LIMIT OFFSET WITH RECURSIVE`)

var operators = strings.Fields(`= <> != < > <= >= := || + - * / ( ) , ; . => ** %`)

// gen writes random PL/SQL-like scripts: lines of keywords (in any case),
// names, numbers, strings, bind variables, operators and comments, separated
// by spaces, with now and then a SQL*Plus REM or PROMPT line, whose rules
// start with a predicate on the position, and q'[...]' strings, which end
// with one.
type gen struct {
	r        *rand.Rand
	b        strings.Builder
	keywords []string
}

// Source is a script of n lines, made from seed.
func Source(keywords []string, seed int64, n int) string {
	g := &gen{r: rand.New(rand.NewSource(seed)), keywords: keywords}
	for i := 0; i < n; i++ {
		g.line()
	}
	return g.b.String()
}

func (g *gen) line() {
	switch g.r.Intn(30) {
	case 0:
		g.b.WriteString("REM " + g.name() + " " + g.name() + "\n")
		return
	case 1:
		g.b.WriteString("PROMPT " + g.name() + "\n")
		return
	case 2:
		g.b.WriteString("-- " + g.name() + " " + g.keyword() + "\n")
		return
	}
	for i, n := 0, 4+g.r.Intn(10); i < n; i++ {
		if i > 0 {
			g.b.WriteByte(' ')
		}
		g.b.WriteString(g.token())
	}
	g.b.WriteString(";\n")
}

func (g *gen) token() string {
	switch k := g.r.Intn(100); {
	case k < 35:
		return g.cased(common[g.r.Intn(len(common))])
	case k < 50:
		return g.keyword()
	case k < 70:
		return g.name()
	case k < 77:
		return g.number()
	case k < 82:
		return g.str()
	case k < 84:
		return ":" + g.name()
	case k < 85:
		return `"` + g.name() + `"`
	case k < 86:
		return "/* " + g.name() + " */"
	default:
		return operators[g.r.Intn(len(operators))]
	}
}

// keyword is any of the grammar's keywords, in any case.
func (g *gen) keyword() string {
	return g.cased(g.keywords[g.r.Intn(len(g.keywords))])
}

// cased is w in upper, lower or title case.
func (g *gen) cased(w string) string {
	switch g.r.Intn(10) {
	case 0, 1, 2:
		return strings.ToLower(w)
	case 3:
		return w[:1] + strings.ToLower(w[1:])
	}
	return w
}

// name is an identifier: often a keyword with a suffix, which the lexer
// follows through the keyword's states before it settles on a name.
func (g *gen) name() string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	if g.r.Intn(3) == 0 {
		return g.cased(g.keywords[g.r.Intn(len(g.keywords))]) + "_" + string(letters[g.r.Intn(26)]) + string(rune('0'+g.r.Intn(10)))
	}
	var b strings.Builder
	for i, n := 0, 1+g.r.Intn(10); i < n; i++ {
		b.WriteByte(letters[g.r.Intn(26)])
	}
	if g.r.Intn(4) == 0 {
		b.WriteString("_id")
	}
	return b.String()
}

func (g *gen) number() string {
	switch g.r.Intn(4) {
	case 0:
		return "3.25"
	case 1:
		return "1.5E3"
	}
	return string(rune('1'+g.r.Intn(9))) + strings.Repeat("0", g.r.Intn(4))
}

func (g *gen) str() string {
	switch g.r.Intn(4) {
	case 0:
		return "q'[" + g.name() + " ]'"
	case 1:
		return "'it''s " + g.name() + "'"
	}
	return "'" + g.name() + "'"
}
