package lexcode

import (
	"slices"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	oa "github.com/martianoff/galop/differential/lexcode/order/antlr"
	on "github.com/martianoff/galop/differential/lexcode/order/native"
)

// TestLexerActionsRunBeforeTheParse shows a documented difference from
// ANTLR (docs/DESIGN.md, "Running it (Go, native flavor)"): galop's native
// lexer lexes the whole input before the parse, so every lexer action runs
// before the first parser action, where ANTLR's token stream lexes as its
// parser reads ahead. On Order.g4, a parser action that reads a count the
// lexer's actions keep sees the tokens lexed so far in ANTLR and all of
// them in galop; the tokens and the tree are the same.
func TestLexerActionsRunBeforeTheParse(t *testing.T) {
	const src = "a; b; c;"

	oa.Lexed, oa.Seen = 0, nil
	lexer := oa.NewOrderLexer(antlr.NewInputStream(src))
	p := oa.NewOrderParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	want := p.Prog().ToStringTree(nil, p)
	// ANTLR's parser has read one token past each statement when its
	// action runs, and the last statement's action sees EOF read too.
	if !slices.Equal(oa.Seen, []int{3, 5, 6}) || oa.Lexed != 6 {
		t.Errorf("ANTLR: Seen %v, Lexed %d; want [3 5 6], 6", oa.Seen, oa.Lexed)
	}

	on.Lexed, on.Seen = 0, nil
	q := on.NewOrderParser(on.OrderLex(src))
	got := q.Prog().ToStringTree(nil, q)
	if !slices.Equal(on.Seen, []int{6, 6, 6}) || on.Lexed != 6 {
		t.Errorf("native: Seen %v, Lexed %d; want [6 6 6], 6", on.Seen, on.Lexed)
	}
	if got != want || len(q.Errors()) != 0 {
		t.Errorf("native tree %s, errors %v; ANTLR's %s", got, q.Errors(), want)
	}
}
