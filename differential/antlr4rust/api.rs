// The entries of an antlr4rust parser that the bench program
// (differential/rust/bench.rs) and the dump program (dump.rs) read, in the
// shape of galop's: parse_start and parse_start_with_recovery, a parse's
// node_count and syntax_errors, and its tree in ANTLR's LISP form.
//
// The crate root that includes it (see defs.bzl) declares the grammar's
// modules and names GLexer and GParser, its lexer and parser; start!, which
// calls the start rule; and RENAMED, the rules it renamed for antlr4rust,
// whose new names the trees print with the grammar's names.

use antlr_rust::common_token_stream::CommonTokenStream;
use antlr_rust::error_listener::ErrorListener;
use antlr_rust::errors::ANTLRError;
use antlr_rust::recognizer::Recognizer;
use antlr_rust::token_factory::TokenFactory;
use antlr_rust::tree::{ParseTree, Tree};
use antlr_rust::{InputStream, Parser as _, PredictionMode};
use std::cell::{Cell, RefCell};
use std::rc::Rc;

/// SyntaxError is a syntax error a parse reported: its line (from 1),
/// column (from 0) and message.
#[derive(Clone)]
pub struct SyntaxError {
    pub line: isize,
    pub column: isize,
    pub message: String,
}

// Errors collects a parser's syntax errors.
struct Errors(Rc<RefCell<Vec<SyntaxError>>>);

impl<'a, T: Recognizer<'a>> ErrorListener<'a, T> for Errors {
    fn syntax_error(
        &self,
        _: &T,
        _: Option<&<T::TF as TokenFactory<'a>>::Inner>,
        line: isize,
        column: isize,
        message: &str,
        _: Option<&ANTLRError>,
    ) {
        self.0.borrow_mut().push(SyntaxError {
            line,
            column,
            message: message.to_string(),
        });
    }
}

thread_local! {
    static TREES: Cell<bool> = const { Cell::new(false) };
}

/// keep_trees makes the parses of this thread keep their trees in ANTLR's
/// LISP form, for to_string_tree. The bench program does not call it: a
/// parse it times builds antlr4rust's tree and nothing else.
pub fn keep_trees() {
    TREES.with(|t| t.set(true));
}

/// Parsed is a parse: the number of the root's children, its syntax errors,
/// and its tree in ANTLR's LISP form where keep_trees was called.
pub struct Parsed {
    children: usize,
    errors: Vec<SyntaxError>,
    tree: String,
}

impl Parsed {
    /// node_count is the number of the root's children: it keeps the bench
    /// program's work live (an antlr4rust tree has no node count to read
    /// without walking it).
    pub fn node_count(&self) -> usize {
        self.children
    }

    /// syntax_errors are the errors the parse reported.
    pub fn syntax_errors(&self) -> &[SyntaxError] {
        &self.errors
    }

    /// to_string_tree is the tree in ANTLR's LISP form, with the grammar's
    /// rule names (empty unless keep_trees was called).
    pub fn to_string_tree(&self) -> String {
        RENAMED.iter().fold(self.tree.clone(), |s, (to, from)| {
            s.replace(&format!("({to} "), &format!("({from} "))
        })
    }
}

// parse_once lexes and parses text with prediction mode and the default
// error strategy, which recovers and reports every error.
fn parse_once(text: &str, mode: PredictionMode) -> Parsed {
    let mut lexer = GLexer::new(InputStream::new(text));
    lexer.remove_error_listeners();
    let errors = Rc::new(RefCell::new(Vec::new()));
    let mut p = GParser::new(CommonTokenStream::new(lexer));
    p.remove_error_listeners();
    p.add_error_listener(Box::new(Errors(errors.clone())));
    p.get_interpreter().set_prediction_mode(mode);
    let (children, tree) = match start!(p) {
        Ok(root) => (
            root.get_child_count(),
            if TREES.with(Cell::get) {
                root.to_string_tree(&*p)
            } else {
                String::new()
            },
        ),
        Err(e) => {
            // A parse the strategy gave up on fails even if it reported nothing.
            if errors.borrow().is_empty() {
                errors.borrow_mut().push(SyntaxError {
                    line: 0,
                    column: 0,
                    message: format!("{e:?}"),
                });
            }
            (0, String::new())
        }
    };
    let errors = errors.borrow().clone();
    Parsed {
        children,
        errors,
        tree,
    }
}

/// parse_start lexes and parses text at antlr4rust's fastest, as the
/// performance gate drives ANTLR's Go parser: SLL prediction, then LL
/// prediction again only where SLL reports a syntax error (over tokens
/// lexed again: a parser keeps its token stream). It gives the parse, or
/// the errors of one with a syntax error.
pub fn parse_start(text: &str) -> Result<Parsed, Vec<SyntaxError>> {
    let mut parsed = parse_once(text, PredictionMode::SLL);
    if !parsed.errors.is_empty() {
        parsed = parse_once(text, PredictionMode::LL);
    }
    if parsed.errors.is_empty() {
        Ok(parsed)
    } else {
        Err(parsed.errors)
    }
}

/// parse_start_with_recovery lexes and parses text with error recovery at
/// antlr4rust's fastest: SLL prediction with the default error strategy.
pub fn parse_start_with_recovery(text: &str) -> Parsed {
    parse_once(text, PredictionMode::SLL)
}
