package main

import (
	"slices"
	"testing"
)

func TestRename(t *testing.T) {
	src := `grammar G;
// a type is a rule; 'type' is a keyword
s : 'type' type ';' | x=type ;
type
    : ID | '[' type ']' { let type = 1; }
    ;
fn_ : ID ;
match : 'match' ;
ID : [a-z]+ ; // ID, not type
`
	want := `grammar G;
// a type is a rule; 'type' is a keyword
s : 'type' type_ ';' | x=type_ ;
type_
    : ID | '[' type_ ']' { let type = 1; }
    ;
fn_ : ID ;
match_ : 'match' ;
ID : [a-z]+ ; // ID, not type
`
	got, names := rename(src)
	if got != want {
		t.Errorf("rename:\n%s\nwant:\n%s", got, want)
	}
	if !slices.Equal(names, []string{"type", "match"}) {
		t.Errorf("names = %q, want [type match]", names)
	}
}

func TestRenameLeavesOtherGrammarsAlone(t *testing.T) {
	src := "grammar G;\ns : expr EOF ;\nexpr : ID ;\nID : [a-z]+ ;\n"
	if got, names := rename(src); got != src || len(names) != 0 {
		t.Errorf("rename = %q, %q; want the grammar unchanged", got, names)
	}
}
