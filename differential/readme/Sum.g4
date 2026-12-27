// Sum.g4
grammar Sum;

@parser::structmembers {
    pub total: i64,
}

prog : (n=INT { self.total += i64::from($n.int); })+ EOF ;

INT : [0-9]+ ;
WS : [ \t\r\n]+ -> skip ;
