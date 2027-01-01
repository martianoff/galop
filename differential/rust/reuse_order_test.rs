// Checks that what galop's Rust parser makes of an input does not depend on
// what the thread parsed before.
//
// fallback_answers.txt (see //differential/reuse) lists rules, inputs and
// ANTLR's answers in a fresh process. The crates are galop's parser, and copies
// with other bounds on a fallback's check and on what a parse remembers for a
// walk, which decide only how an answer is found. Each parses the inputs in one
// thread, in the file's order, where pairs that once went wrong come first, and
// then in random orders. Each answer must be ANTLR's every time.

const ANSWERS: &str = include_str!("../reuse/fallback_answers.txt");
const ORDERS: u64 = 6;

// Parse is a parser's answer from a rule: the tree, or "error".
type Parse = fn(&str) -> String;

// entries are the two answers a crate's entries of one rule give.
macro_rules! entries {
    ($crate_name:ident, $parse:ident, $recover:ident) => {{
        fn native(src: &str) -> String {
            match $crate_name::fallback_parser::$parse(src) {
                Ok(tree) => tree.to_string_tree(),
                // An error of galop's own is no answer.
                Err(e) if e.message.contains("galop:") => e.message,
                Err(_) => "error".to_string(),
            }
        }
        fn recovering(src: &str) -> String {
            let tree = $crate_name::fallback_parser::$recover(src);
            if tree.syntax_errors().is_empty() {
                tree.to_string_tree()
            } else {
                "error".to_string()
            }
        }
        [native as Parse, recovering as Parse]
    }};
}

macro_rules! parsers {
    ($crate_name:ident, $rule:expr) => {
        match $rule {
            "d0" => entries!($crate_name, parse_d0, parse_d0_with_recovery),
            "d1" => entries!($crate_name, parse_d1, parse_d1_with_recovery),
            "dent" => entries!($crate_name, parse_dent, parse_dent_with_recovery),
            "dtop" => entries!($crate_name, parse_dtop, parse_dtop_with_recovery),
            "e0" => entries!($crate_name, parse_e0, parse_e0_with_recovery),
            "e1" => entries!($crate_name, parse_e1, parse_e1_with_recovery),
            "e2" => entries!($crate_name, parse_e2, parse_e2_with_recovery),
            "eent" => entries!($crate_name, parse_eent, parse_eent_with_recovery),
            "etop" => entries!($crate_name, parse_etop, parse_etop_with_recovery),
            "f0" => entries!($crate_name, parse_f0, parse_f0_with_recovery),
            "f1" => entries!($crate_name, parse_f1, parse_f1_with_recovery),
            "ftop" => entries!($crate_name, parse_ftop, parse_ftop_with_recovery),
            "g0" => entries!($crate_name, parse_g0, parse_g0_with_recovery),
            "g1" => entries!($crate_name, parse_g1, parse_g1_with_recovery),
            "g2" => entries!($crate_name, parse_g2, parse_g2_with_recovery),
            "gent" => entries!($crate_name, parse_gent, parse_gent_with_recovery),
            "gtop" => entries!($crate_name, parse_gtop, parse_gtop_with_recovery),
            "h0" => entries!($crate_name, parse_h0, parse_h0_with_recovery),
            "h1" => entries!($crate_name, parse_h1, parse_h1_with_recovery),
            "h2" => entries!($crate_name, parse_h2, parse_h2_with_recovery),
            "h3" => entries!($crate_name, parse_h3, parse_h3_with_recovery),
            "hent" => entries!($crate_name, parse_hent, parse_hent_with_recovery),
            "htop" => entries!($crate_name, parse_htop, parse_htop_with_recovery),
            "i" => entries!($crate_name, parse_i, parse_i_with_recovery),
            "itop" => entries!($crate_name, parse_itop, parse_itop_with_recovery),
            rule => panic!("no rule {rule}"),
        }
    };
}

// shuffled is rows in the random order of seed, or as they are for 0.
fn shuffled<T: Copy>(rows: &[T], seed: u64) -> Vec<T> {
    let mut out = rows.to_vec();
    let mut x = seed;
    if seed > 0 {
        for i in (1..out.len()).rev() {
            x = (x * 1_103_515_245 + 12_345) % (1 << 31);
            out.swap(i, x as usize % (i + 1));
        }
    }
    out
}

fn check(parsers: fn(&str) -> [Parse; 2], orders: u64) {
    let rows: Vec<[&str; 3]> = ANSWERS
        .lines()
        .filter(|l| !l.is_empty() && !l.starts_with('#'))
        .map(|l| {
            let mut f = l.split('\t');
            [(); 3].map(|()| f.next().expect("three fields"))
        })
        .collect();
    assert!(rows.len() > 3000);
    for (k, what) in ["native", "recovering"].iter().enumerate() {
        for seed in 0..orders {
            let wrong: Vec<String> = shuffled(&rows, seed)
                .into_iter()
                .filter_map(|[rule, src, want]| {
                    let got = parsers(rule)[k](src);
                    (got != want).then(|| format!("{rule} {src}: {got}, want {want}"))
                })
                .collect();
            assert!(
                wrong.is_empty(),
                "{what}, order {seed}: {} of {} answers differ: {:#?}",
                wrong.len(),
                rows.len(),
                &wrong[..wrong.len().min(5)]
            );
        }
    }
}

macro_rules! order_test {
    ($crate_name:ident, $orders:expr) => {
        #[test]
        fn $crate_name() {
            check(|rule| parsers!($crate_name, rule), $orders);
        }
    };
}

order_test!(grammar, ORDERS);
order_test!(build0, 2);
order_test!(build1, 2);
order_test!(unbounded, 2);
// A walk computes every full-context prediction but the first again.
order_test!(keep0, 2);
