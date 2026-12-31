// Alternatives that end in a call. ANTLR's ATN factory makes such a call
// return straight to the end of the alternatives' block only where its
// TailEpsilonRemover reaches the call: the remover walks an alternative from
// its start and follows a rule call into the rule called, never past it, so
// a call after another call keeps a return state of its own. Full-context
// prediction groups configurations by state and context: where two
// alternatives' last calls return to one state, the configurations inside
// those calls agree, and prediction takes the lower alternative; with return
// states of their own they stay apart until the input tells the alternatives
// apart, or until no alternative is viable and prediction fails at the
// decision.
grammar Tails;

// Both alternatives match l(a) = b, and the calls of n inside their last
// calls can go on past b with '.'. The first alternative reaches its last
// call past v, the second past dl: neither call returns to the block's end.
s1 : (x ';')* EOF ;
x : x '+' x # XAdd
  | 'l' '(' v ')' '=' x # XAssign
  | dl '=' x # XDestructure
  | n # XName
  ;
v : ID ;
dl : 'l' '(' ID ')' ;
n : ID ('.' ID)* ;

// Here nothing comes before the last calls, which return to the block's end.
s2 : (y ';')* EOF ;
y : y '+' y # YAdd
  | 'k' '=' y # Y1
  | 'k' '=' y # Y2
  | n # YName
  ;

// Not a tail call: the antlr flavor's recovery at the input's start, which
// CEL's tests reached once calls returned where ANTLR's do. On "- ) - a", w
// fails at the first token and recovers without reading one, and z's loop
// then starts an iteration before any token was read.
s3 : z EOF ;
z : z '-' z | w ;
w : '-' ID | '-' '(' ID ')' | ID ;

// Alternatives that end in a token. The remover points a last token's
// transition at the block's end too, so the paths of f's alternatives ID and
// ID ID are one configuration there, with their contexts merged. On
// "C D a a a * a a", full-context prediction at f's loop asks whether all of
// the merged contexts return to the end of an operand; asked of each path
// alone it takes an alternative too early.
s4 : t ';' EOF ;
t : (u 'D' f)* ;
u : 'C' | f f 'B' ;
f : f '*' f | ID | ID ID ;

ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
