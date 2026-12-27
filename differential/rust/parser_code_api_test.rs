// What the comparison of the Rust parsers of grammars with code against
// ANTLR's Go parsers cannot reach (see rscode/rscode_test.go): a Parser that
// parses several inputs and keeps its fields, the attributes and contexts a
// parse leaves, and, on RsCodeApi.g4, notify_error_listeners, a parse an action
// runs on the same thread, the members that read where the parse is, and
// $stop in a left-recursive rule's @after.

use attrs::rsattrs_lexer::lex as attrs_lex;
use attrs::rsattrs_parser::{rule, Parser as AttrsParser};
use code::rscodeapi_lexer::lex;
use code::rscodeapi_parser::{ParseErrorKind, Parser};

#[test]
fn parser_keeps_its_fields_from_one_parse_to_the_next() {
    let src = "x = 1;";
    let mut p = AttrsParser::new(attrs_lex(src));
    p.parse_prog(5).unwrap();
    let once = p.trace.len();
    p.parse_prog(5).unwrap();
    assert_eq!(p.trace.len(), 2 * once);
    assert_eq!(p.trace[0], p.trace[once]);
}

#[test]
fn attributes_and_contexts_stay_until_the_next_parse() {
    let src = "x = 1 + 2; print a, b;";
    let mut p = AttrsParser::new(attrs_lex(src));
    let parsed = p.parse_prog(5).unwrap();
    let prog = parsed.ctx.expect("the entry rule's context");
    assert_eq!(p.prog_attrs(prog).count, 5);
    assert_eq!(p.prog_attrs(prog).depth, 5);
    assert_eq!(prog.rule_index(&p), rule::prog);
    assert_eq!(prog.parent(&p), None);
    assert_eq!(prog.invoking_state(&p), -1);
    assert_eq!(prog.text(&p), "x=1+2;printa,b;<EOF>");
    assert_eq!(prog.start(&p).text, "x");
    assert_eq!(prog.stop(&p).map(|t| t.text), Some(String::from(";")));
    // Two statements and EOF.
    assert_eq!(prog.child_count(&p), 3);
    // s labels the last statement.
    let last = p.prog_attrs(prog).s.expect("the label s");
    assert_eq!(last.parent(&p), Some(prog));
    assert_eq!(p.stmt_attrs(last).n, 2);
    assert_eq!(p.stmt_attrs(last).ids.len(), 2);
    p.prog_attrs_mut(prog).count = 7;
    assert_eq!(p.prog_attrs(prog).count, 7);
    // The tree is the parse's, whatever the parser does next.
    let tree = parsed.tree;
    p.parse_prog(1).unwrap();
    assert_eq!(tree.root().text(), "x=1+2;printa,b;<EOF>");
}

#[test]
fn notify_error_listeners_reports_an_error() {
    let src = "a; warn bad; b;";
    let mut p = Parser::new(lex(src));
    let parsed = p.parse_prog_with_recovery();
    let errors = parsed.tree.syntax_errors();
    assert_eq!(errors.len(), 1);
    assert_eq!(errors[0].kind, ParseErrorKind::Notified);
    assert_eq!(errors[0].to_string(), "line 1:8 warned bad");
    assert_eq!(errors[0].token_index, Some(3));
    assert_eq!(p.log, ["errors 1"]);
    // The parse carries on after it, as after any error ANTLR's parser
    // reports: no recovery, the tree as without it.
    assert_eq!(
        parsed.tree.to_string_tree(),
        "(prog (stmt a ;) (stmt warn bad ;) (stmt b ;) <EOF>)"
    );
    // A parse that stops at its first error stops there, once the action
    // that reported it ran.
    let mut p = Parser::new(lex(src));
    let err = p.parse_prog().map(|_| ()).unwrap_err();
    assert_eq!(err.to_string(), "line 1:8 warned bad");
    assert_eq!(p.log, ["errors 1"]);
}

#[test]
fn merged_errors_put_the_lexers_where_antlr_reports_them() {
    // Matching the ';' before '#' reads the token after it, and lexes '#'
    // on the way, before the action reports its error.
    let mut p = Parser::new(lex("a; warn bad; # b;"));
    let parsed = p.parse_prog_with_recovery();
    let merged: Vec<String> = parsed.tree.merged_errors().iter().map(|e| e.to_string()).collect();
    assert_eq!(
        merged,
        ["line 1:13 token recognition error at: '#'", "line 1:8 warned bad"]
    );
    let mut p = Parser::new(lex("a; warn bad; b; #"));
    let parsed = p.parse_prog_with_recovery();
    let merged: Vec<String> = parsed.tree.merged_errors().iter().map(|e| e.to_string()).collect();
    assert_eq!(
        merged,
        ["line 1:8 warned bad", "line 1:16 token recognition error at: '#'"]
    );
}

#[test]
fn an_action_parses_with_a_new_parser() {
    let src = "nest \"where y; z;\"; where x;";
    let mut p = Parser::new(lex(src));
    p.parse_prog().unwrap();
    assert_eq!(
        p.log,
        [
            "nested where y; z; 1",
            "where stmt prog true true true <EOF>"
        ]
    );
}

#[test]
fn a_left_recursive_rule_has_its_stop_in_after_once_its_loop_ran() {
    // ANTLR's Go parser sets the stop token of the context its loop made
    // before @after, as of a context it did not replace (checked against
    // ANTLR 4.13.2's Go output for this grammar with Go code).
    let mut p = Parser::new(lex("sum a; sum b + c;"));
    p.parse_prog().unwrap();
    assert_eq!(
        p.log,
        ["sum Some(\"a\")", "sum Some(\"c\")", "sum Some(\"c\")"]
    );
}
