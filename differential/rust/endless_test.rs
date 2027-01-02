// Checks that a recovering parse of //differential/endless:Endless.g4, which has rules
// no input ends, ends: with the syntax errors up to there, one that names the rule, and
// the tree built so far.

use grammar::endless_parser::{parse_s_with_recovery, ParseErrorKind};

// CASES are the inputs, with the tree and the errors, the same in every target.
const CASES: &[(&str, &str, &[&str])] = &[
    (
        "",
        "s",
        &[
            "line 1:0 mismatched input '<EOF>' expecting {'k', 'm', 'x'}",
        ],
    ),
    (
        "x",
        "(s (a (b x) (a b (a (b <EOF>)))))",
        &[
            "line 1:1 mismatched input '<EOF>' expecting 'x'",
            "line 1:1 parse stopped: rule a can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "x x",
        "(s (a (b x) (a (b x) (a b (a (b <EOF>))))))",
        &[
            "line 1:3 mismatched input '<EOF>' expecting 'x'",
            "line 1:3 parse stopped: rule a can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "x y",
        "(s (a (b x) (a (b y) (a b (a (b <EOF>))))))",
        &[
            "line 1:2 mismatched input 'y' expecting 'x'",
            "line 1:3 parse stopped: rule a can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "y",
        "(s y)",
        &[
            "line 1:0 mismatched input 'y' expecting {'k', 'm', 'x'}",
        ],
    ),
    (
        "k",
        "(s k (t u) <EOF>)",
        &[
            "line 1:1 mismatched input '<EOF>' expecting 'y'",
        ],
    ),
    (
        "k y",
        "(s k (t (u y (t u))) <EOF>)",
        &[
            "line 1:3 mismatched input '<EOF>' expecting 'y'",
        ],
    ),
    (
        "k y y x",
        "(s k (t (u y (t (u y (t (t u) x))))) <EOF>)",
        &[
            "line 1:6 mismatched input 'x' expecting 'y'",
        ],
    ),
    (
        "k x",
        "(s k (t (t u) x) <EOF>)",
        &[
            "line 1:2 mismatched input 'x' expecting 'y'",
        ],
    ),
    (
        "m",
        "(s m (l b (l (b <EOF>))))",
        &[
            "line 1:1 mismatched input '<EOF>' expecting 'x'",
            "line 1:1 parse stopped: rule l can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "m x",
        "(s m (l (b x) (l b (l (b <EOF>)))))",
        &[
            "line 1:3 mismatched input '<EOF>' expecting 'x'",
            "line 1:3 parse stopped: rule l can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "m x y",
        "(s m (l (b x) (l b (l (b y) (l (b <EOF>))))))",
        &[
            "line 1:4 mismatched input 'y' expecting 'x'",
            "line 1:5 parse stopped: rule l can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "m y x y",
        "(s m (l (b y x) (l b (l (b y) (l (b <EOF>))))))",
        &[
            "line 1:2 extraneous input 'y' expecting 'x'",
            "line 1:6 mismatched input 'y' expecting 'x'",
            "line 1:7 parse stopped: rule l can never end, it calls itself again without reading a token",
        ],
    ),
];

#[test]
fn answers() {
    for (src, tree, want) in CASES {
        let got = parse_s_with_recovery(src);
        let errors: Vec<String> = got.syntax_errors().iter().map(|e| e.to_string()).collect();
        assert_eq!(got.root().to_string_tree(), *tree, "{src}");
        assert_eq!(errors, *want, "{src}");
        for e in got.syntax_errors() {
            assert_eq!(
                e.kind == ParseErrorKind::EndlessRule,
                e.to_string().contains("can never end"),
                "{src}"
            );
        }
    }
}
