use sum_parser::Parser;

fn main() {
    let mut parser = Parser::new(sum_lexer::lex("1 2 39"));
    let parsed = parser.parse_prog().unwrap();
    assert_eq!(parser.total, 42);
    println!("{}", parsed.tree.to_string_tree());
}
