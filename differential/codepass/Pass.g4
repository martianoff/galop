// A grammar whose code runs in some statements only, for the first pass of
// galop's native Go parser (see codepass_test.go), which parses without the
// code and stops where it meets some: actions that change what later
// predicates read, predicates before and after a decision's first token, on
// arguments and locals, beside precedence predicates, with fail options, and
// ones that only read tokens, which the pass evaluates itself.
grammar Pass;

@parser::members {
// Trace records what the actions saw, in order.
var Trace []string

// On is what the predicates read; 'on' and 'off' set it.
var On = true

func tr(format string, args ...interface{}) { Trace = append(Trace, fmt.Sprintf(format, args...)) }

func next(n int) int {
	tr("next %d", n)
	return n + 1
}

// seen is a predicate that shows it was evaluated, however many times in a row.
func seen() bool {
	if len(Trace) == 0 || Trace[len(Trace)-1] != "seen" {
		tr("seen")
	}
	return true
}
}

prog : stmt* EOF ;

stmt
    // No code: SLL prediction takes the wrong way out of list in a row.
    : 'row' e ';'                                                        # Row
    | 'on' ';' { On = true; tr("on") }                                   # SetOn
    | 'off' ';' { On = false; tr("off") }                                # SetOff
    // The same tokens either way: the predicate alone decides.
    | 'if' ({On}? ID ID | ID name) ';' { tr("if %v", On) }               # If
    // Met where no prediction evaluates it.
    | 'must' ID {On}?<fail='it is off'> ID ';'                           # Must
    // LA(1) is ID where prediction starts and '=' where the parse is after it.
    | 'set' ({p.GetTokenStream().LA(1) != PassParserB}? ID | B) '=' ID ';' # Set
    | 'at' ID {p.GetTokenStream().LA(1) == PassParserID}? (ID | B) ';'   # At
    // The predicate reads two tokens past the one the parse is at.
    | 'ahead' {p.GetTokenStream().LA(3) != PassParserB}? ID ID (ID | B) ';' # Ahead
    | 'scan' scan ';'                                                    # ScanIds
    | 'gap' gap rest ';'                                                 # GapRest
    // Arguments: a literal and one passed on, which are no code, and a call.
    | 'arg' pass[1] ';'                                                  # Arg
    | 'call' pass[next(1)] ';'                                           # Call
    | 'many' many[0] ';'                                                 # ManyIds
    | 'loc' loc ';'                                                      # Local
    | 'sum' x ';'                                                        # Sum
    ;

pass[int n] : deep[$n] ;
deep[int n] : ID | '[' pass[$n] ']' ;
many[int n] : ({$n < 2}? ID | B) (many[next($n)])? ;
loc locals [int k] : ({$k == 0}? ID { $k = 1 } | {$k == 1}? B { $k = 0 })+ ;

x : x '*' x
  | x {On}? '+' x
  | x '+' '+'
  | x '-' x { tr("minus") }
  | {p.GetTokenStream().LA(1) != PassParserB}? (ID | B)
  | '(' x ')'
  ;

// On '[a a a' SLL prediction settles skip's conflict, and the parse gets to the
// predicate; LL prediction finds no alternative for skip, and stops there.
scan : '[' skip {p.GetTokenStream().LA(3) != PassParserB}? ID ']' | '(' skip ID* ')' ;
skip : ID? ;

// gap is left without a token past late's action first, so SLL prediction
// goes no further on the path past its empty alternative, the one that
// collects rest's predicate. Full-context prediction, after the conflict on
// 'gap a a ;', evaluates it, and no other code is met.
gap : ID | late ;
late : ( { tr("late") } | ) ;
rest : {seen()}? ID ID B | ID* ;

name : ID ;

e : '(' list ',' e ')' | ID '(' list ')' | '(' e ')' | e 'in' '(' e ')' | ID ;
list : e (',' e)* ;

B : 'b' ;
ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
