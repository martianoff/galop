// The Rust target's API as docs/api/rust.md documents it, called on Calc.g4's
// lexer and parser, built in as the crate grammar: every documented item. It
// does not compile when one is renamed or removed or changes its type, and
// fails when one stops doing what the reference says.

use grammar::calc_lexer::{
    channel, lex, lex_with, mode, token, token_name, HiddenToken, LexError, LexErrorKind, LexOptions, Token, Tokens,
    LITERAL_NAMES, SYMBOLIC_NAMES,
};
use grammar::calc_parser::{
    parse_prog, parse_prog_tokens, parse_prog_with_recovery, parse_prog_with_recovery_tokens, parse_stat, rule, walk,
    AnyError, AssignNode, CalcListener, CalcVisitor, Child, Node, ParseError, ParseErrorKind, PrintNode, ProgNode, Stat, StatNode,
    Terminal, Tree, RULE_NAMES,
};

const SRC: &str = "x = 1; print x, 2;";

#[test]
fn lexer() {
    let ts: Tokens<'_> = lex(SRC);
    assert_eq!(ts.tokens.len(), 10);
    assert_eq!(ts.tokens[9].kind, token::EOF);
    assert_eq!(ts.src, SRC);
    assert!(!ts.stopped);
    let tok: Token = ts.tokens[0];
    assert_eq!(
        (tok.kind, tok.start, tok.end, tok.line, tok.column),
        (token::ID, 0, 1, 1, 0)
    );
    assert_eq!((tok.span(), tok.text(SRC), ts.text(0)), (0..1, "x", "x"));
    // No channel of Calc.g4 holds tokens.
    let hidden: &[HiddenToken] = ts.hidden_before(1);
    assert!(ts.hidden.is_empty() && hidden.is_empty());
    for (i, h) in ts.hidden.iter().enumerate() {
        assert_eq!(ts.hidden_text(i), h.token.text(SRC), "{} {}", h.channel, h.next);
    }
    assert_eq!((channel::DEFAULT_CHANNEL, channel::HIDDEN_CHANNEL), (0, 1));
    assert_eq!(mode::DEFAULT_MODE, 0);
    assert_eq!((token_name(token::ID), token_name(token::T__0)), ("ID", "'='"));
    assert_eq!(LITERAL_NAMES[token::T__0 as usize], "'='");
    assert_eq!(SYMBOLIC_NAMES[token::ID as usize], "ID");

    let at = lex_with("y", LexOptions::default().line(3).column(7).mode(mode::DEFAULT_MODE));
    assert_eq!((at.tokens[0].line, at.tokens[0].column), (3, 7));
    let bad = lex("x = 1 # 2;");
    let err: &LexError = &bad.errors[0];
    assert_eq!(bad.errors.len(), 1);
    assert_eq!(err.kind, LexErrorKind::TokenRecognition);
    assert_eq!((err.line, err.column, err.token_index), (1, 6, 3));
    assert_eq!(err.message, "token recognition error at: '#'");
    assert_eq!(err.to_string(), "line 1:6 token recognition error at: '#'");
    let stop = lex_with("x = 1 # 2;", LexOptions::default().stop_at_error(true));
    assert!(stop.stopped);
    assert_eq!(stop.tokens.last().map(|t| t.kind), Some(token::EOF));
    let opts = LexOptions::default();
    assert_eq!((opts.line, opts.column, opts.mode, opts.stop_at_error), (1, 0, 0, false));
    assert_ne!(LexErrorKind::PopModeWithNoSavedMode, LexErrorKind::InputTooLarge);
}

#[test]
fn parser() {
    let tree: Tree<'_, ProgNode<'static>> = parse_prog(SRC).expect("parse_prog");
    let prog: ProgNode<'_> = tree.root();
    let node: Node<'_> = prog.node();
    assert_eq!((node.rule(), node.rule_name(), node.alt()), (rule::prog, "prog", 0));
    assert_eq!(RULE_NAMES[rule::stat], "stat");
    assert_eq!(node.start().index(), 0);
    // As in ANTLR, the root stops at the last token before EOF.
    assert_eq!(node.stop().map(|t| t.index()), Some(8));
    assert_eq!((node.child_count(), node.children().count()), (3, 3));
    assert!(node.parent().is_none() && node.child(5).is_none());
    assert_eq!(node.text(), "x=1;printx,2;<EOF>");
    let want = "(prog (stat x = (expr (term (factor (primary 1)))) ;) \
                (stat print (expr (term (factor (primary x)))) , (expr (term (factor (primary 2)))) ;) <EOF>)";
    assert_eq!((node.to_string_tree(), tree.to_string_tree()), (want.to_string(), want.to_string()));
    assert_eq!(node.tokens().tokens.len(), 10);
    assert_eq!(tree.tokens().tokens.len(), 10);
    assert_eq!(tree.node(node.index()), Some(node));
    assert_eq!(tree.node_count(), 15);
    assert!(tree.syntax_errors().is_empty());
    assert_eq!(ProgNode::cast(node), Some(prog));

    assert_eq!(prog.stat_all().count(), 2);
    let stat: StatNode<'_> = prog.stat(0).expect("stat(0)");
    let assign: AssignNode<'_> = match stat.typed() {
        Stat::Assign(a) => a,
        other => panic!("typed: {other:?}"),
    };
    assert_eq!(assign.alt(), 1);
    assert_eq!(assign.parent(), Some(node));
    let target: Terminal<'_> = assign.target().expect("target");
    assert_eq!(
        (target.kind(), target.text(), target.line(), target.column(), target.index()),
        (token::ID, "x", 1, 0, 0)
    );
    assert!(!target.is_error() && !target.is_missing());
    assert_eq!((target.token().start, target.to_string_tree()), (0, "x".to_string()));
    assert!(target.hidden_before().is_empty());
    assert_eq!(assign.ID().map(|t| t.text()), Some("x"));
    assert_eq!(assign.value().map(|e| e.text()), assign.expr().map(|e| e.text()));
    match node.child(0) {
        Some(c @ Child::Node(_)) => assert_eq!(c.node(), Some(stat.node())),
        other => panic!("child(0): {other:?}"),
    }
    assert_eq!(node.child(2).and_then(Child::terminal).map(|t| t.text()), Some("<EOF>"));

    let print = PrintNode::cast(prog.stat(1).expect("stat(1)").node()).expect("PrintNode");
    assert_eq!(print.args().map(|a| a.text()).collect::<Vec<_>>(), ["x", "2"]);
    assert_eq!(print.expr_all().count(), 2);
    assert_eq!(print.expr(1).map(|e| e.text()), Some("2".to_string()));
    assert_eq!(prog.EOF().map(|t| t.kind()), Some(token::EOF));

    let tokens: Tokens<'_> = parse_prog_tokens(lex(SRC)).expect("parse_prog_tokens").into_tokens();
    assert_eq!(tokens.tokens.len(), 10);
    assert_eq!(parse_stat("y = 2;").expect("parse_stat").root().text(), "y=2;");
}

#[test]
fn errors_and_recovery() {
    let src = "x = ; print 1;";
    let err: ParseError = parse_prog(src).expect_err("parse_prog");
    assert_eq!(err.kind, ParseErrorKind::InputMismatch);
    assert_eq!((err.line, err.column, err.token_index, err.start_index), (1, 4, Some(2), None));
    assert_eq!(err.message, "mismatched input ';' expecting {'-', '(', ID, INT}");
    assert_eq!(err.to_string(), "line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}");

    let tree = parse_prog_with_recovery(src);
    assert_eq!(tree.syntax_errors(), [err.clone()]);
    assert_eq!(tree.root().stat_all().count(), 2);
    let again = parse_prog_with_recovery_tokens(lex(src));
    assert_eq!(again.to_string_tree(), tree.to_string_tree());
    let kinds = [
        ParseErrorKind::NoViableAlt,
        ParseErrorKind::FailedPredicate,
        ParseErrorKind::ExtraneousInput,
        ParseErrorKind::MissingToken,
        ParseErrorKind::NoEof,
        ParseErrorKind::Internal,
    ];
    assert!(!kinds.contains(&err.kind));
}

#[test]
fn merged_errors() {
    // ANTLR reads the ';' after '#' before it reports the syntax error there,
    // and lexes up to it on the way.
    let tree = parse_prog_with_recovery("x = # ; print 1;");
    let merged: Vec<AnyError<'_>> = tree.merged_errors();
    let lines: Vec<String> = merged.iter().map(|e| e.to_string()).collect();
    assert_eq!(
        lines,
        [
            "line 1:4 token recognition error at: '#'",
            "line 1:6 mismatched input ';' expecting {'-', '(', ID, INT}",
        ]
    );
    assert!(matches!(merged[0], AnyError::Lex(e) if e == &tree.tokens().errors[0]));
    assert!(matches!(merged[1], AnyError::Syntax(e) if e == &tree.syntax_errors()[0]));
    assert_eq!((merged[0].line(), merged[0].column(), merged[0].message()), (1, 4, "token recognition error at: '#'"));
    // The syntax error comes first where the lexer's error is further on.
    let tree = parse_prog_with_recovery("x = ; print 1 # ;");
    let lines: Vec<String> = tree.merged_errors().iter().map(|e| e.to_string()).collect();
    assert_eq!(
        lines,
        [
            "line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}",
            "line 1:14 token recognition error at: '#'",
        ]
    );
    // Without a syntax error, the lexer's errors ANTLR reports.
    let tree = parse_prog("x = 1 # ;").expect("parse_prog");
    let lines: Vec<String> = tree.merged_errors().iter().map(|e| e.to_string()).collect();
    assert_eq!(lines, ["line 1:6 token recognition error at: '#'"]);
}

// Targets records the assignments' targets and counts what it walks.
#[derive(Default)]
struct Targets {
    targets: Vec<String>,
    rules: usize,
    terminals: usize,
}

impl<'t> CalcListener<'t> for Targets {
    fn enter_every_rule(&mut self, _node: Node<'t>) {
        self.rules += 1;
    }

    fn visit_terminal(&mut self, _terminal: Terminal<'t>) {
        self.terminals += 1;
    }

    fn enter_assign(&mut self, node: AssignNode<'t>) {
        self.targets.extend(node.target().map(|t| t.text().to_string()));
    }
}

// Printer gives the assignments' targets.
struct Printer;

impl<'t> CalcVisitor<'t> for Printer {
    type Output = String;

    fn default_result(&mut self) -> String {
        String::new()
    }

    fn aggregate_result(&mut self, aggregate: String, next: String) -> String {
        aggregate + &next
    }

    fn should_visit_next_child(&mut self, _node: Node<'t>, _current: &String) -> bool {
        true
    }

    fn visit_terminal(&mut self, _terminal: Terminal<'t>) -> String {
        String::new()
    }

    fn visit_assign(&mut self, node: AssignNode<'t>) -> String {
        node.target().map(|t| t.text()).unwrap_or_default().to_string() + ";"
    }
}

#[test]
fn listener_and_visitor() {
    let tree = parse_prog("x = 1; y = 2; print x;").expect("parse_prog");
    let prog = tree.root();
    let mut listener = Targets::default();
    walk(&mut listener, prog);
    assert_eq!((listener.targets.clone(), listener.rules, listener.terminals), (vec!["x".to_string(), "y".to_string()], 16, 12));

    // Every listener method defaults to doing nothing.
    struct Nothing;
    impl CalcListener<'_> for Nothing {}
    let mut nothing = Nothing;
    nothing.exit_every_rule(prog.node());
    nothing.enter_prog(prog);
    nothing.exit_prog(prog);
    if let Some(eof) = prog.EOF() {
        nothing.visit_error_node(eof);
    }

    let mut printer = Printer;
    assert_eq!(printer.visit(prog.node()), "x;y;");
    assert_eq!(printer.visit_children(prog.node()), "x;y;");
    assert_eq!(printer.visit_prog(prog), "x;y;");
    assert_eq!(prog.EOF().map(|t| printer.visit_error_node(t)), Some(String::new()));
}
