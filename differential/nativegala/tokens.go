// Package nativegala holds galop's parser for gala.g4 in the Go target's
// native flavor, generated at build time, and GALA's line-break rule ported
// to its token list. It does not depend on ANTLR.
package nativegala

import "strings"

// bom is the UTF-8 encoding of U+FEFF, the byte order mark.
const bom = "\xef\xbb\xbf"

// Tokens is the token list the GALA compiler parses src from: galop's native
// lexer with GALA's line-break re-typing applied, byte order mark stripped.
func Tokens(src string) *GalaTokens {
	ts := GalaLex(strings.TrimPrefix(src, bom))
	RetypeLines(ts)
	return ts
}

// TokensAt is Tokens for text whose first character sits at line and column
// of an enclosing file (line from 1, column from 0).
func TokensAt(src string, line, column int) *GalaTokens {
	ts := GalaLexAt(src, line, column)
	RetypeLines(ts)
	return ts
}

// Parse parses src as a GALA source file. Lexical errors count as errors, as
// in the GALA compiler.
func Parse(src string) (SourceFileNode, error) {
	ts := Tokens(src)
	if len(ts.Errors) > 0 {
		return SourceFileNode{}, &ts.Errors[0]
	}
	return ParseSourceFile(ts)
}

// ParseByRerun parses src as Parse does, but after a syntax error of the SLL
// pass it reruns the whole parse in LL mode, as ANTLR does, instead of
// repairing the failed parse: the reference the repair is checked against.
func ParseByRerun(src string) (SourceFileNode, error) {
	ts := Tokens(src)
	if len(ts.Errors) > 0 {
		return SourceFileNode{}, &ts.Errors[0]
	}
	t, root, err := newgalaGalopParser(ts).run((*galaGalopParser).ruleSourceFile, galaGalopRuleStartState[GalaRULE_sourceFile], false)
	if err != nil {
		return SourceFileNode{}, err
	}
	return SourceFileNode{GalaNodeRef{t, root}}, nil
}

// RecoverAlways parses ts as sourceFile with the recovering walk that
// ParseSourceFileWithRecovery runs after a syntax error, even when there is
// none: on valid input it must build the tree ParseSourceFile builds.
func RecoverAlways(ts *GalaTokens) (*GalaTree, int32, []GalaParseError) {
	p := newgalaGalopParser(ts)
	return p.recoverParse(GalaRULE_sourceFile)
}

// ParseWithRecovery parses src as a GALA source file as the GALA compiler
// does: galop's tokens (Tokens), then ParseSourceFileWithRecovery.
func ParseWithRecovery(src string) (SourceFileNode, []GalaParseError) {
	return ParseSourceFileWithRecovery(Tokens(src))
}
