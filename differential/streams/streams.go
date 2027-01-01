// Package streams has character streams that change what the lexer matches
// but not the tokens' texts, as programs write them to lex case
// insensitively: ANTLR's lexer matches what a stream's LA returns and takes
// token texts from its GetTextFromInterval. The tests of the antlr flavor's
// Go lexers lex through each, with ANTLR's lexer and galop's.
package streams

import (
	"unicode"

	"github.com/antlr4-go/antlr/v4"
)

// CaseChangingStream is ANTLR's documented way to lex case insensitively
// (doc/resources/case_changing_stream.go in ANTLR's repository): LA returns
// each character upper- or lower-cased, everything else is the wrapped
// stream's, so token texts keep the input's case.
type CaseChangingStream struct {
	antlr.CharStream
	Upper bool
}

// LA is the wrapped stream's LA in the stream's case.
func (is *CaseChangingStream) LA(offset int) int {
	in := is.CharStream.LA(offset)
	if in < 0 {
		return in
	}
	if is.Upper {
		return int(unicode.ToUpper(rune(in)))
	}
	return int(unicode.ToLower(rune(in)))
}

// upperInput embeds the runtime's own stream type and overrides LA.
type upperInput struct{ *antlr.InputStream }

func (is upperInput) LA(offset int) int {
	in := is.InputStream.LA(offset)
	if in < 0 {
		return in
	}
	return int(unicode.ToUpper(rune(in)))
}

// inTurn gives LA(1) only once the characters before it are consumed, as ANTLR's
// lexer reads them: one call of LA(1) and one of Consume each. A predicate may look
// further ahead.
type inTurn struct {
	*antlr.InputStream
	consumed int
}

func (is *inTurn) LA(offset int) int {
	if offset == 1 && is.Index() > is.consumed {
		return antlr.TokenEOF
	}
	return is.InputStream.LA(offset)
}

func (is *inTurn) Consume() {
	is.InputStream.Consume()
	is.consumed = max(is.consumed, is.Index())
}

// ownText embeds the runtime's own stream type and overrides the text its
// tokens get.
type ownText struct{ *antlr.InputStream }

func (is ownText) GetTextFromInterval(i antlr.Interval) string {
	return "<" + is.InputStream.GetTextFromInterval(i) + ">"
}

// upperOwnText is upperInput with a text of its own.
type upperOwnText struct{ upperInput }

func (is upperOwnText) GetTextFromInterval(i antlr.Interval) string {
	return "<" + is.upperInput.GetTextFromInterval(i) + ">"
}

// Stream makes a character stream from a text.
type Stream struct {
	Name string
	New  func(src string) antlr.CharStream
}

// All are the streams.
var All = []Stream{
	{"wrapper, upper case", func(src string) antlr.CharStream {
		return &CaseChangingStream{antlr.NewInputStream(src), true}
	}},
	{"wrapper, lower case", func(src string) antlr.CharStream {
		return &CaseChangingStream{antlr.NewInputStream(src), false}
	}},
	{"embedded, own LA", func(src string) antlr.CharStream { return upperInput{antlr.NewInputStream(src)} }},
	{"embedded, own LA and Consume", func(src string) antlr.CharStream {
		return &inTurn{InputStream: antlr.NewInputStream(src)}
	}},
	{"embedded, own text", func(src string) antlr.CharStream { return ownText{antlr.NewInputStream(src)} }},
	{"embedded, own LA and text", func(src string) antlr.CharStream {
		return upperOwnText{upperInput{antlr.NewInputStream(src)}}
	}},
}
