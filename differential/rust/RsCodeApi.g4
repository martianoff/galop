// What a Rust parser's code can call that ANTLR's Go parser has no
// counterpart for in the differential tests (see parser_code_api_test.rs):
// notify_error_listeners, a parse that an action runs with a new Parser on
// the same thread, the members that read where the parse is, and $stop in a
// left-recursive rule's @after, which ANTLR's Go parser sets once an
// iteration of the rule's loop made a new context too.
grammar RsCodeApi;

@parser::structmembers {
    pub log: Vec<String>,
}

@parser::members {
impl<'a> Parser<'a> {
    // note records what an action saw.
    fn note(&mut self, s: String) {
        self.log.push(s);
    }
}
}

prog : stmt* EOF ;

stmt
    : 'warn' ID ';' {
        let id = $ID.clone();
        self.notify_error_listeners(&format!("warned {}", $ID.text), id.as_ref());
        let n = self.number_of_syntax_errors();
        self.note(format!("errors {}", n));
    }
    | 'nest' STR ';' {
        let text = $STR.text;
        let src = &text[1..text.len() - 1];
        let mut inner = Parser::new(lex(src));
        let n = inner.parse_prog().map_or(-1, |_| inner.log.len() as i32);
        self.note(format!("nested {} {}", src, n));
    }
    | 'where' ID ';' {
        let stack = self.rule_invocation_stack().join(" ");
        let state = self.state();
        let inside = self.in_context("stmt");
        let outer = self.invoking_context(rule::prog).is_some();
        let next = self.lt(1).map_or(String::new(), |t| t.text);
        self.note(format!("where {} {} {} {} {}", stack, state > 0, inside, outer, next));
    }
    | 'sum' sum ';'
    | ID ';'
    ;

sum
@after { self.note(format!("sum {:?}", $stop.as_ref().map(|t| t.text.clone()))); }
    : sum '+' sum
    | ID
    ;

ID : [a-z]+ ;
STR : '"' ~'"'* '"' ;
WS : [ \t\r\n]+ -> skip ;
