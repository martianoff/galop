// The Go target's API as docs/api/go.md documents it, called from Go on
// Calc.g4's parsers: every documented function, type, field and constant of
// the native flavor, and the antlr flavor's constructors, rule methods and
// converter. It fails to compile when a documented item is renamed or
// removed, and fails when one stops doing what the reference says.
package convert

import (
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ca "github.com/martianoff/galop/differential/convert/calc/antlr"
	calc "github.com/martianoff/galop/differential/convert/calc/native"
)

const src = "x = 1; print x, 2;"

func TestLexer(t *testing.T) {
	ts := calc.CalcLex(src)
	if len(ts.Tokens) != 10 || ts.Tokens[9].Type != calc.CalcEOF || ts.Src != src || ts.Stopped {
		t.Fatalf("tokens %v", ts.Tokens)
	}
	var tok calc.CalcToken = ts.Tokens[0]
	if tok.Type != calc.CalcID || tok.Start != 0 || tok.End != 1 || tok.Line != 1 || tok.Column != 0 || tok.Text(src) != "x" {
		t.Fatalf("token %+v", tok)
	}
	if ts.Text(0) != "x" || calc.CalcTokenName(calc.CalcID) != "ID" || calc.CalcTokenName(calc.CalcT__0) != "'='" {
		t.Fatal("token names")
	}
	if calc.CalcLiteralNames[calc.CalcT__0] != "'='" || calc.CalcSymbolicNames[calc.CalcID] != "ID" {
		t.Fatal("literal and symbolic names")
	}
	if calc.CalcDefaultChannel != 0 || calc.CalcHiddenChannel != 1 {
		t.Fatal("channels")
	}
	// No channel in Calc.g4 holds tokens: Hidden is empty.
	var hidden []calc.CalcHiddenToken = ts.HiddenBefore(1)
	if len(ts.Hidden) != 0 || len(hidden) != 0 {
		t.Fatal("hidden tokens")
	}
	for range ts.Hidden {
		_ = ts.HiddenText(0)
	}
	var h calc.CalcHiddenToken
	_, _, _ = h.CalcToken, h.Channel, h.Next

	at := calc.CalcLexAt("y", 3, 7)
	if at.Tokens[0].Line != 3 || at.Tokens[0].Column != 7 {
		t.Fatalf("CalcLexAt: %+v", at.Tokens[0])
	}
	bad := calc.CalcLex("x = 1 # 2;")
	var e calc.CalcSyntaxError = bad.Errors[0]
	if len(bad.Errors) != 1 || bad.Stopped || e.Line != 1 || e.Column != 6 || e.Error() != "line 1:6 token recognition error at: '#'" {
		t.Fatalf("errors %v", bad.Errors)
	}
	if len(bad.ErrorAt) != 1 || bad.ErrorAt[0] != 3 {
		t.Fatalf("ErrorAt %v", bad.ErrorAt)
	}
	stop := calc.CalcLexStopAtError("x = 1 # 2;", 1, 0)
	if !stop.Stopped || len(stop.Tokens) != 4 || stop.Tokens[3].Type != calc.CalcEOF {
		t.Fatalf("CalcLexStopAtError: %v", stop.Tokens)
	}
	// Calc.g4 has the default mode alone; CalcLexWith from it is CalcLexAt,
	// or CalcLexStopAtError with stopAtError.
	if calc.CalcDefaultMode != 0 {
		t.Fatal("CalcDefaultMode")
	}
	with := calc.CalcLexWith("y", 3, 7, calc.CalcDefaultMode, false)
	if len(with.Tokens) != 2 || with.Tokens[0] != at.Tokens[0] {
		t.Fatalf("CalcLexWith: %+v", with.Tokens)
	}
	if w := calc.CalcLexWith("x = 1 # 2;", 1, 0, calc.CalcDefaultMode, true); !w.Stopped || len(w.Tokens) != 4 {
		t.Fatalf("CalcLexWith, stopping at an error: %v", w.Tokens)
	}
}

func TestParser(t *testing.T) {
	ts := calc.CalcLex(src)
	prog, err := calc.ParseProg(ts)
	if err != nil {
		t.Fatal(err)
	}
	var n calc.CalcNodeRef = prog.CalcNodeRef
	tree := n.Tree()
	if !n.Ok() || tree.Root() != n || n.Rule() != calc.CalcRULE_prog || calc.CalcRuleNames[n.Rule()] != "prog" || n.Alt() != 0 {
		t.Fatal("root")
	}
	if tree.Node(n.Index()) != n || tree.Token(0).Type != calc.CalcID || tree.Text(0) != "x" {
		t.Fatal("tree")
	}
	// As in ANTLR, the root stops at the last token before EOF.
	if n.StartIndex() != 0 || n.StopIndex() != 8 || n.Start().Type != calc.CalcID || n.Stop().Type != calc.CalcT__1 {
		t.Fatal("start and stop")
	}
	if n.GetText() != "x=1;printx,2;<EOF>" || n.SourceText() != src || len(n.HiddenBefore()) != 0 {
		t.Fatalf("text %q %q", n.GetText(), n.SourceText())
	}
	want := "(prog (stat x = (expr (term (factor (primary 1)))) ;) (stat print (expr (term (factor (primary x)))) , (expr (term (factor (primary 2)))) ;) <EOF>)"
	if n.ToStringTree() != want {
		t.Fatalf("tree %s", n.ToStringTree())
	}
	if n.ChildCount() != 3 || n.Child(0).IsToken() || n.Child(0).IsError() || !n.Child(2).IsToken() {
		t.Fatal("children")
	}
	if n.Child(0).Node().Parent() != n || n.Child(2).Terminal().GetText() != "<EOF>" || !prog.EOF().Ok() {
		t.Fatal("child and parent")
	}
	if prog.Token(calc.CalcEOF).Index() != 9 || len(prog.Tokens(calc.CalcEOF)) != 1 {
		t.Fatal("tokens by type")
	}
	nodes := 0
	n.Walk(func(calc.CalcNodeRef) bool { nodes++; return true })
	if nodes != 15 {
		t.Fatalf("Walk: %d nodes", nodes)
	}

	// The handles: getters, labels and labeled alternatives.
	stats := prog.AllStat()
	if len(stats) != 2 || prog.Stat(1) != stats[1] {
		t.Fatal("AllStat")
	}
	assign, ok := stats[0].AsAssign()
	if !ok || assign.ID().GetText() != "x" || assign.GetTarget().Token().Type != calc.CalcID || assign.Expr() != assign.GetValue() {
		t.Fatal("Assign")
	}
	if assign.Alt() != 1 || calc.CalcAltNames[calc.CalcRULE_stat][assign.Alt()] != "Assign" || assign.Kind() != calc.CalcKIND_Assign {
		t.Fatal("labeled alternative")
	}
	if _, ok := stats[0].Typed().(*calc.AssignNode); !ok {
		t.Fatalf("Typed: %T", stats[0].Typed())
	}
	var _ calc.CalcHandle = stats[0].Ref()
	if prog.Kind() != calc.CalcKIND_prog {
		t.Fatal("Kind")
	}
	var print calc.PrintNode
	if print, ok = stats[1].AsPrint(); !ok || len(print.AllExpr()) != 2 || print.Expr(1) != print.GetArgs()[1] {
		t.Fatal("Print")
	}
	if ops := print.Expr(0).GetOps(); len(ops) != 0 {
		t.Fatal("GetOps")
	}

	// ParseStat and the others: one function per rule.
	if st, err := calc.ParseStat(calc.CalcLex("y = 2;")); err != nil || st.GetText() != "y=2;" {
		t.Fatal("ParseStat")
	}
}

func TestErrorsAndRecovery(t *testing.T) {
	ts := calc.CalcLex("x = ; print 1;")
	_, err := calc.ParseProg(ts)
	se, ok := err.(*calc.CalcSyntaxError)
	if !ok || se.Error() != "line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}" {
		t.Fatalf("ParseProg: %v", err)
	}
	prog, errs := calc.ParseProgWithRecovery(ts)
	if len(errs) != 1 || errs[0].Msg != se.Msg || errs[0].Line != 1 || errs[0].Column != 4 {
		t.Fatalf("ParseProgWithRecovery: %v", errs)
	}
	var e calc.CalcParseError = errs[0]
	if e.Token != 2 || e.Node < 0 || e.Kids < 0 || e.Read < e.Token || len(e.Expected) != 4 {
		t.Fatalf("CalcParseError %+v", e)
	}
	if len(prog.AllStat()) != 2 {
		t.Fatalf("recovered tree %s", prog.ToStringTree())
	}
	root, errs2 := calc.CalcParseWithRecovery(ts, calc.CalcRULE_prog)
	if root.ToStringTree() != prog.ToStringTree() || len(errs2) != 1 {
		t.Fatal("CalcParseWithRecovery")
	}
}

func TestStringEntriesAndMergedErrors(t *testing.T) {
	// The string entry points lex with CalcLex, then parse.
	prog, err := calc.ParseProgString(src)
	if err != nil || prog.ToStringTree() != mustParse(t, src).ToStringTree() {
		t.Fatalf("ParseProgString: %v", err)
	}
	if _, err := calc.ParseProgString("x = ; print 1;"); err == nil || err.Error() != "line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}" {
		t.Fatalf("ParseProgString: %v", err)
	}
	if st, err := calc.ParseStatString("y = 2;"); err != nil || st.GetText() != "y=2;" {
		t.Fatal("ParseStatString")
	}

	// A token recognition error ('#'), then a syntax error: ANTLR reports
	// them in that order. The recovering parse returns the syntax error; the
	// lexer's are in the tokens, and CalcMergeErrors puts them in order.
	const bad = "x = # ; print 1; y = 2; #"
	ts := calc.CalcLex(bad)
	rprog, errs := calc.ParseProgWithRecovery(ts)
	sprog, serrs := calc.ParseProgStringWithRecovery(bad)
	if len(errs) != 1 || len(serrs) != 1 || serrs[0].Msg != errs[0].Msg || sprog.ToStringTree() != rprog.ToStringTree() {
		t.Fatalf("ParseProgStringWithRecovery: %v, want %v", serrs, errs)
	}
	if len(sprog.Tree().Errors) != 2 {
		t.Fatalf("the lexer's errors in the tree's tokens: %v", sprog.Tree().Errors)
	}
	var merged []calc.CalcSyntaxError = calc.CalcMergeErrors(ts, rprog.Ref(), errs)
	var got []string
	for _, e := range merged {
		got = append(got, e.Error())
	}
	want := []string{
		"line 1:4 token recognition error at: '#'",
		"line 1:6 mismatched input ';' expecting {'-', '(', ID, INT}",
		"line 1:24 token recognition error at: '#'",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("CalcMergeErrors:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// mustParse parses s as prog.
func mustParse(t *testing.T, s string) calc.ProgNode {
	t.Helper()
	prog, err := calc.ParseProg(calc.CalcLex(s))
	if err != nil {
		t.Fatal(err)
	}
	return prog
}

// listener counts the assignments it enters.
type listener struct {
	calc.CalcBaseListener
	targets []string
	rules   int
}

func (l *listener) EnterEveryRule(calc.CalcNodeRef) { l.rules++ }

func (l *listener) EnterAssign(n calc.AssignNode) { l.targets = append(l.targets, n.GetTarget().GetText()) }

// printer prints assignments and visits the rest's children.
type printer struct {
	calc.CalcBaseVisitor[string]
}

func (p printer) VisitProg(n calc.ProgNode) string {
	return calc.CalcVisitChildren[string](n.CalcNodeRef, p, "", func(acc, next string) string { return acc + next })
}

func (p printer) VisitAssign(n calc.AssignNode) string { return n.GetTarget().GetText() + ";" }

func TestListenerAndVisitor(t *testing.T) {
	prog, err := calc.ParseProg(calc.CalcLex("x = 1; y = 2; print x;"))
	if err != nil {
		t.Fatal(err)
	}
	l := &listener{}
	var _ calc.CalcListener = l
	calc.CalcWalk(prog.CalcNodeRef, l)
	if strings.Join(l.targets, ",") != "x,y" || l.rules != 16 {
		t.Fatalf("listener: %v, %d rules", l.targets, l.rules)
	}
	var v calc.CalcVisitor[string] = printer{}
	if got := calc.CalcAccept(prog.CalcNodeRef, v); got != "x;y;" {
		t.Fatalf("visitor: %q", got)
	}
}

// TestANTLRFlavorDifferences pins how the antlr flavor's token stream
// matches ANTLR's runtime (DESIGN.md, the Go lexer, antlr flavor): the parser
// reads the token stream to EOF before it parses, then leaves it holding what
// ANTLR's parse reads, and a panic of the token source comes where ANTLR's
// parse would meet it.
func TestANTLRFlavorDifferences(t *testing.T) {
	const src = "x = 1; y = 2;"
	// Stat stops after "x = 1;". Both streams then hold the tokens through
	// the one after the statement, y.
	antlrStream := antlr.NewCommonTokenStream(ca.NewCalcLexer(antlr.NewInputStream(src)), 0)
	antlrStat := ca.NewCalcParser(antlrStream).Stat()
	galopLexer := ca.NewCalcGalopLexer(antlr.NewInputStream(src))
	galopStream := antlr.NewCommonTokenStream(galopLexer, 0)
	galopStat := ca.NewCalcGalopParser(galopStream).Stat()
	if galopStat.GetText() != antlrStat.GetText() {
		t.Fatalf("Stat: %s, want %s", galopStat.GetText(), antlrStat.GetText())
	}
	for _, s := range []struct {
		name   string
		stream *antlr.CommonTokenStream
	}{{"ANTLR's", antlrStream}, {"galop's", galopStream}} {
		all := s.stream.GetAllTokens()
		if s.stream.Index() != 4 || len(all) != 5 || all[4].GetText() != "y" {
			t.Fatalf("%s stream after Stat: index %d, %d tokens", s.name, s.stream.Index(), len(all))
		}
	}
	// Read on, the stream gets the rest of the tokens, and its own lexer back.
	antlrStream.Fill()
	galopStream.Fill()
	if got, want := tokenTexts(galopStream), tokenTexts(antlrStream); got != want {
		t.Fatalf("galop's stream filled: %s, want %s", got, want)
	}
	if galopStream.GetTokenSource() != antlr.TokenSource(galopLexer) {
		t.Fatalf("galop's stream's source: %T", galopStream.GetTokenSource())
	}

	// A lexer that panics at its sixth token: Stat never asks for it, and
	// reading on does.
	for _, s := range []struct {
		name  string
		lexer antlr.Lexer
		stat  func(antlr.TokenStream)
	}{
		{"ANTLR's", ca.NewCalcLexer(antlr.NewInputStream(src)), func(s antlr.TokenStream) { ca.NewCalcParser(s).Stat() }},
		{"galop's", ca.NewCalcGalopLexer(antlr.NewInputStream(src)), func(s antlr.TokenStream) { ca.NewCalcGalopParser(s).Stat() }},
	} {
		stream := antlr.NewCommonTokenStream(&limitedLexer{Lexer: s.lexer, max: 5}, 0)
		s.stat(stream)
		if r := recovered(stream.Fill); r != "token limit" {
			t.Fatalf("%s Fill after Stat: recovered %v, want the token limit", s.name, r)
		}
	}
	// Prog asks for it, and panics before it reports the syntax error at the
	// end of the tokens before it.
	for _, s := range []struct {
		name  string
		lexer antlr.Lexer
		prog  func(antlr.TokenStream, antlr.ErrorListener)
	}{
		{"ANTLR's", ca.NewCalcLexer(antlr.NewInputStream(src)), func(s antlr.TokenStream, l antlr.ErrorListener) {
			p := ca.NewCalcParser(s)
			p.RemoveErrorListeners()
			p.AddErrorListener(l)
			p.Prog()
		}},
		{"galop's", ca.NewCalcGalopLexer(antlr.NewInputStream(src)), func(s antlr.TokenStream, l antlr.ErrorListener) {
			p := ca.NewCalcGalopParser(s)
			p.RemoveErrorListeners()
			p.AddErrorListener(l)
			p.Prog()
		}},
	} {
		l := &errorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
		stream := antlr.NewCommonTokenStream(&limitedLexer{Lexer: s.lexer, max: 3}, 0)
		if r := recovered(func() { s.prog(stream, l) }); r != "token limit" || len(l.msgs) != 0 {
			t.Fatalf("%s Prog: recovered %v, errors %v; want the token limit and no error", s.name, r, l.msgs)
		}
	}
}

// tokenTexts are the texts of the tokens stream holds.
func tokenTexts(stream *antlr.CommonTokenStream) string {
	var texts []string
	for _, t := range stream.GetAllTokens() {
		texts = append(texts, t.GetText())
	}
	return strings.Join(texts, " ")
}

// recovered is what f panics with, or nil.
func recovered(f func()) (r any) {
	defer func() { r = recover() }()
	f()
	return nil
}

// limitedLexer hands out its lexer's tokens and panics at the one past max.
type limitedLexer struct {
	antlr.Lexer
	n, max int
}

func (l *limitedLexer) NextToken() antlr.Token {
	l.n++
	if l.n > l.max {
		panic("token limit")
	}
	return l.Lexer.NextToken()
}

// errorListener records the syntax errors ANTLR's parser API reports.
type errorListener struct {
	*antlr.DefaultErrorListener
	msgs []string
}

func (l *errorListener) SyntaxError(_ antlr.Recognizer, _ interface{}, line, column int, msg string, _ antlr.RecognitionException) {
	l.msgs = append(l.msgs, msg)
}

func TestANTLRFlavor(t *testing.T) {
	stream := func(s string) *antlr.CommonTokenStream {
		var lexer *ca.CalcGalopLexer = ca.NewCalcGalopLexer(antlr.NewInputStream(s))
		return antlr.NewCommonTokenStream(lexer, 0)
	}
	var p *ca.CalcGalopParser = ca.NewCalcGalopParser(stream("x = ; print 1;"))
	l := &errorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p.RemoveErrorListeners()
	p.AddErrorListener(l)
	var prog ca.IProgContext = p.Prog()
	if len(l.msgs) != 1 || len(prog.AllStat()) != 2 {
		t.Fatalf("Prog: %v %s", l.msgs, prog.GetText())
	}
	_, err := ca.NewCalcGalopParser(stream("x = ;")).ParseProg()
	if se, ok := err.(*ca.CalcGalopSyntaxError); !ok || se.Msg != "mismatched input ';' expecting {'-', '(', ID, INT}" || se.Token.GetLine() != 1 {
		t.Fatalf("ParseProg: %v", err)
	}
	if st, err := ca.NewCalcGalopParser(stream("y = 2;")).ParseStat(); err != nil || st.GetText() != "y=2;" {
		t.Fatal("ParseStat")
	}
	_ = ca.NewCalcGalopParser(stream("y = 2;")).Stat()

	// The converter to the native tree.
	s := stream(src)
	ctx, err := ca.NewCalcGalopParser(s).ParseProg()
	if err != nil {
		t.Fatal(err)
	}
	tree, root := ca.CalcToNative(ctx, s, src)
	native, _ := calc.ParseProg(calc.CalcLex(src))
	if tree.Root() != root || root.ToStringTree() != native.ToStringTree() {
		t.Fatalf("CalcToNative: %s", root.ToStringTree())
	}
	_, root2, ctxs := ca.CalcToNativeContexts(ctx, s, src)
	if ctxs[root2.Index()] != ctx {
		t.Fatal("CalcToNativeContexts")
	}
}

// recordingStrategy is a DefaultErrorStrategy that records which of its
// methods the parser calls, each once, in the order first called.
type recordingStrategy struct {
	*antlr.DefaultErrorStrategy
	calls []string
}

func (s *recordingStrategy) note(name string) {
	for _, c := range s.calls {
		if c == name {
			return
		}
	}
	s.calls = append(s.calls, name)
}

func (s *recordingStrategy) Sync(p antlr.Parser) {
	s.note("Sync")
	s.DefaultErrorStrategy.Sync(p)
}

func (s *recordingStrategy) ReportError(p antlr.Parser, e antlr.RecognitionException) {
	s.note("ReportError")
	s.DefaultErrorStrategy.ReportError(p, e)
}

func (s *recordingStrategy) Recover(p antlr.Parser, e antlr.RecognitionException) {
	s.note("Recover")
	s.DefaultErrorStrategy.Recover(p, e)
}

func (s *recordingStrategy) RecoverInline(p antlr.Parser) antlr.Token {
	s.note("RecoverInline")
	return s.DefaultErrorStrategy.RecoverInline(p)
}

// TestANTLRFlavorStrategies pins a documented difference from ANTLR's
// runtime (docs/api/go.md, the antlr flavor): the rule methods recover as
// ANTLR's default error strategy does, and an error strategy set on the
// embedded parser is not used, BailErrorStrategy included.
func TestANTLRFlavorStrategies(t *testing.T) {
	const src = "x = ; print 1;"
	const want = "mismatched input ';' expecting {'-', '(', ID, INT}"
	stream := func() *antlr.CommonTokenStream {
		lexer := ca.NewCalcLexer(antlr.NewInputStream(src))
		lexer.RemoveErrorListeners()
		return antlr.NewCommonTokenStream(lexer, 0)
	}
	strategy := &recordingStrategy{DefaultErrorStrategy: antlr.NewDefaultErrorStrategy()}
	l := &errorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	antlrParser := ca.NewCalcParser(stream())
	antlrParser.RemoveErrorListeners()
	antlrParser.AddErrorListener(l)
	antlrParser.SetErrorHandler(strategy)
	antlrParser.Prog()
	if strings.Join(l.msgs, "|") != want || strings.Join(strategy.calls, ",") != "Sync,ReportError,Recover" {
		t.Fatalf("ANTLR's parser with its own strategy: %v, calls %v", l.msgs, strategy.calls)
	}

	strategy = &recordingStrategy{DefaultErrorStrategy: antlr.NewDefaultErrorStrategy()}
	l = &errorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p := ca.NewCalcGalopParser(stream())
	p.RemoveErrorListeners()
	p.AddErrorListener(l)
	p.SetErrorHandler(strategy)
	if prog := p.Prog(); strings.Join(l.msgs, "|") != want || len(strategy.calls) != 0 || len(prog.AllStat()) != 2 {
		t.Fatalf("galop's parser with its own strategy: %v, calls %v", l.msgs, strategy.calls)
	}

	// Under BailErrorStrategy, ANTLR's Go parse does not stop: the generated
	// rule clears the strategy's ParseCancellationException after Recover, so
	// the parse goes on and GetError() is nil. With the strategy's no-op Sync
	// the error is a failed prediction. galop's reports the mismatch that
	// ANTLR's default strategy reports.
	l = &errorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	bail := ca.NewCalcParser(stream())
	bail.RemoveErrorListeners()
	bail.AddErrorListener(l)
	bail.SetErrorHandler(antlr.NewBailErrorStrategy())
	if prog := bail.Prog(); strings.Join(l.msgs, "|") != "no viable alternative at input ';'" || len(prog.AllStat()) != 2 || bail.GetError() != nil {
		t.Fatalf("ANTLR's parser under BailErrorStrategy: %v, error %v", l.msgs, bail.GetError())
	}
	l = &errorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p = ca.NewCalcGalopParser(stream())
	p.RemoveErrorListeners()
	p.AddErrorListener(l)
	p.SetErrorHandler(antlr.NewBailErrorStrategy())
	if prog := p.Prog(); strings.Join(l.msgs, "|") != want || len(prog.AllStat()) != 2 || p.GetError() != nil {
		t.Fatalf("galop's parser under BailErrorStrategy: %v, error %v", l.msgs, p.GetError())
	}
}
