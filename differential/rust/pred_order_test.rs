// Checks that the order in which RsPredOrder.g4's predicates are evaluated does
// not depend on what the thread parsed before: each program's trace, in several
// orders, is the one it gives in a thread of its own. ANTLR has no Rust runtime
// to compare with, and its Go runtime evaluates them in the order of a Go map's
// keys (JStore.Values), which varies from one parse to the next. The Python,
// TypeScript and Java tests compare with ANTLR's.

use grammar::rspredorder_lexer::lex;
use grammar::rspredorder_parser::Parser;

fn trace(src: &str) -> Vec<String> {
    trace_until(src, None)
}

// trace_until is trace with a predicate that panics after panic_at others.
fn trace_until(src: &str, panic_at: Option<usize>) -> Vec<String> {
    let mut p = Parser::new(lex(src));
    p.panic_at = panic_at;
    // Input with a syntax error evaluates predicates too.
    let _ = p.parse_prog_with_recovery();
    std::mem::take(&mut p.trace)
}

// programs are the test's programs, and the trace of each in a thread of its own,
// which has nothing cached.
fn programs() -> (Vec<&'static str>, Vec<Vec<String>>) {
    let programs: Vec<&str> = include_str!("../reuse/pred_order_programs.txt")
        .lines()
        .filter(|l| !l.is_empty() && !l.starts_with("//"))
        .chain(["x a c", "x b c", "y b c", "y a c", "x a d", "x b d"])
        .collect();
    let alone = programs
        .iter()
        .map(|&p| std::thread::spawn(move || trace(p)).join().unwrap())
        .collect();
    (programs, alone)
}

#[test]
fn order_does_not_depend_on_earlier_parses() {
    let (programs, alone) = programs();
    assert_ne!(alone[0], alone[1]);
    for first in 0..programs.len() {
        let (programs, alone) = (programs.clone(), alone.clone());
        std::thread::spawn(move || {
            for k in 0..2 * programs.len() {
                let i = (first + k) % programs.len();
                assert_eq!(trace(programs[i]), alone[i], "{:?}, parse {k}", programs[i]);
            }
        })
        .join()
        .unwrap();
    }
}

// A panic that the program catches leaves the thread's caches right, whichever
// predicate raised it.
#[test]
fn a_panicking_predicate_does_not_change_later_parses() {
    let (programs, alone) = programs();
    for (first, want) in programs.iter().zip(&alone) {
        for k in 0..want.iter().filter(|t| *t != "end").count() {
            let (first, programs, alone) = (*first, programs.clone(), alone.clone());
            std::thread::spawn(move || {
                let parse = std::panic::catch_unwind(|| trace_until(first, Some(k)));
                assert!(parse.is_err(), "{first:?}: predicate {k} did not panic");
                for (src, want) in programs.iter().zip(&alone) {
                    assert_eq!(
                        &trace(src),
                        want,
                        "{src:?}, after a panic at {k} in {first:?}"
                    );
                }
            })
            .join()
            .unwrap();
        }
    }
}
