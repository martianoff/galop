// Paths past an action and paths without one that leave a rule at the same
// place, for galop's Go target against ANTLR's (see predpaths_test.go). A path
// past an action collects no predicate, and ANTLR's prediction follows only
// the first path out of a rule: whether a predicate after the rule counts
// depends on which comes first.
grammar Paths;

@parser::members {
// Trace records what the actions ran, in order.
var Trace []string

// On is what the predicates read; 'on' and 'off' set it.
var On = true

func tr(s string) { Trace = append(Trace, s) }
}

prog : stmt* EOF ;

stmt
    : 'on' ';' { On = true }
    | 'off' ';' { On = false }
    // The loop in plain and late is left without the action first, in early
    // past the action first.
    | 'plain' plain {On}? '!' ';' { tr("plain") }
    | 'late' late {On}? '!' ';' { tr("late") }
    | 'early' early {On}? '!' ';' { tr("early") }
    | 'late' late '?' ';'
    | 'early' early '?' ';'
    // The two paths meet where inner calls test: prediction follows both.
    | 'in' (inner | ID '?') ';' { tr("inner") }
    // A left-recursive rule, whose loop is left past the action ending an
    // alternative too.
    | 'sum' e {On}? '!' ';' { tr("sum") }
    | 'sum' e '?' ';'
    | 'mul' m {On}? '!' ';' { tr("mul") }
    | 'held' held[1] held[0] ';' { tr("held") }
    ;

// The predicate reads an attribute after a call. ANTLR's Go runtime counts the
// call after its return too, and does not evaluate the predicate in
// prediction: it takes the first alternative, where the predicate then fails.
held[int k] : nothing {$k > 0}? ID | ID ;
nothing : ;

plain : ID* ;
late : ID* ( | { tr("in late") } ) ;
early : ID* ( { tr("in early") } | ) ;

inner : ( | { tr("in inner") } ) test ;
test : {On}? ID '!' ;

e : e '*' e { tr("times") }
  | e '+' e
  | ID
  | '(' e ')'
  ;

m : ID
  | m {On}? '*' m { tr("m") }
  | m '+' m
  ;

ID : [a-z] ;
WS : [ \t\r\n]+ -> skip ;
