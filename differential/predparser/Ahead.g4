// A grammar whose only code is predicates that read no attribute but use the
// parser, as ANTLR's Go target lets them: p in a predicate, a method of the
// parser type in @members, a token constant, and a fail option's code. galop's
// native Go flavor evaluates other such grammars' predicates as plain Go, with
// no parser of ANTLR's kind.
grammar Ahead;

@parser::members {
// short says whether the current token's text has one character.
func (p *AheadParser) short() bool { return len(p.GetCurrentToken().GetText()) == 1 }
}

prog : stmt* EOF ;

stmt
    : {p.GetTokenStream().LA(2) != AheadParserB}? A+ ';'  # Run
    | {p.GetTokenStream().LA(2) == AheadParserB}? A B ';' # Pair
    | 'x' ({p.short()}? C | C C) ';'                      # Short
    | 'y' C {p.GetTokenStream().LT(-1).GetText() == "cc"}?<fail={p.GetCurrentToken().GetText() + " after " + p.GetTokenStream().LT(-1).GetText()}> ';' # Before
    | 'z' depth ';'                                       # Deep
    | 'w' '(' depth ')' ';'                               # Deep
    ;

// What calls it decides: z depth has a B only, w ( depth ) an A only.
depth
    : {len(p.GetRuleInvocationStack(nil)) > 0 && p.GetTokenStream().LT(-1).GetText() == "z"}? B
    | {p.GetTokenStream().LT(-1).GetText() != "z"}? A
    ;

A : 'a' ;
B : 'b' ;
C : 'c' 'c'? ;
WS : [ \t\r\n]+ -> channel(HIDDEN) ;
