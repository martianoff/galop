// A grammar for galop's tests of parses that end before the input does: prog
// does not end with EOF, so an alternative that ends it stays possible
// whatever comes next, and ANTLR takes it unless another one ends prog
// further on. Static lookahead follows the end of a rule into every call of
// it, those in call too, which prog never comes from.
grammar Early;

prog : '1' list | '2' sum | '3' op | '4' either | '5' some ;
call : list A list | sum A op ;

// `b a b`: after `b a`, both alternatives could go on past list in call.
list : none B | B A* ;
none : ;
// `a b`: no operator starts with `b`, so sum ends before it.
sum : none | maybe A maybe | sum A maybe ;
maybe : C?? ;
// `a b a`: the operator that starts with `b` does not go on with `a`, so op
// ends before it.
op : op ( B B op+ | C ) | C | C op | A ;
// An entry that does end with EOF, for parsers that parse one after the other.
whole : prog EOF ;

// `4 4`: ANTLR's code picks either's alternative by one token and reports any
// other, though the first alternative could end prog there.
either : A? | B ;
// `5 c`: no token tells some's alternatives apart, but ANTLR's prediction
// reads one and reports it if neither goes on with it.
some : word? word ;
word : ( C B )? ;

// Entered on its own, on no input: only alone calls alone, and ANTLR lets EOF
// follow only a rule nothing calls. Its code then finds no alternative for it.
alone : A alone B | C? ;

A : 'a' ;
B : 'b' ;
C : 'c' ;
WS : [ \n]+ -> skip ;
