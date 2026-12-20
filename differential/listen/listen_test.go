// Package listen checks what the error listeners of galop's Go lexer, antlr
// flavor, see and may do, against ANTLR's Go lexer for ListenLexer.g4. They
// get the *antlr.BaseLexer, whose text, token start, input and simulator
// answer as ANTLR's do, and a listener that moves the input (as
// neilotoole/sq's does, to lex the character a token failed on again) changes
// the tokens as it changes ANTLR's. Under galop's parser, which reads every
// token before it parses, such a move changes nothing: a documented
// difference (docs/DESIGN.md, "The Go lexer, antlr flavor").
package listen

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	la "github.com/martianoff/galop/differential/listen/antlr"
)

// probe is an error listener that records what it sees of each error and,
// with resume, moves the input back one character after an error that read
// past the token's start, so that the lexer lexes the character it failed on
// again rather than skipping it, as sq's resumeAtFailedOnChar does.
type probe struct {
	*antlr.DefaultErrorListener
	resume bool
	seen   []string
}

func (p *probe) SyntaxError(rec antlr.Recognizer, _ any, line, column int, msg string, e antlr.RecognitionException) {
	lex, ok := rec.(*antlr.BaseLexer)
	if !ok {
		p.seen = append(p.seen, fmt.Sprintf("%d:%d %s | recognizer %T", line, column, msg, rec))
		return
	}
	in := lex.GetInputStream()
	sim := lex.Interpreter.(*antlr.LexerATNSimulator)
	p.seen = append(p.seen, fmt.Sprintf("%d:%d %s | text %q start %d at %d:%d index %d LA(1) %d at %d:%d %v",
		line, column, msg, lex.GetText(), lex.TokenStartCharIndex, lex.TokenStartLine, lex.TokenStartColumn,
		in.Index(), in.LA(1), sim.Line, sim.CharPositionInLine, e))
	if p.resume && in.Index() > lex.TokenStartCharIndex && in.LA(1) != antlr.TokenEOF && in.LA(-1) != '\n' {
		in.Seek(in.Index() - 1)
		sim.CharPositionInLine--
	}
}

// lexer is ANTLR's lexer for src or, with galop, galop's, with p as its
// only error listener.
func lexer(src string, galop bool, p *probe) antlr.Lexer {
	var lx antlr.Lexer
	if galop {
		lx = la.NewListenGalopLexer(antlr.NewInputStream(src))
	} else {
		lx = la.NewListenLexer(antlr.NewInputStream(src))
	}
	lx.RemoveErrorListeners()
	lx.AddErrorListener(p)
	return lx
}

func dump(tokens []antlr.Token) string {
	var b strings.Builder
	for _, t := range tokens {
		fmt.Fprintf(&b, "%d %q %d-%d %d:%d; ", t.GetTokenType(), t.GetText(), t.GetStart(), t.GetStop(), t.GetLine(), t.GetColumn())
	}
	return b.String()
}

// lexed is src's tokens from ANTLR's lexer or galop's, read one by one, and
// what the listener saw.
func lexed(src string, galop, resume bool) (string, []string) {
	p := &probe{resume: resume}
	lx := lexer(src, galop, p)
	var tokens []antlr.Token
	for {
		t := lx.NextToken()
		tokens = append(tokens, t)
		if t.GetTokenType() == antlr.TokenEOF {
			return dump(tokens), p.seen
		}
	}
}

// inputs are some inputs with errors, and mutants of each.
func inputs() []string {
	seeds := []string{
		"a -b", "a - b", "1.x", "1. 2", "#", "a#b", "-", "1.", "<ab#c>", "<a#",
		"é-é", "a\n-\nb", "ab -> 1.5 <xy> -x", "--", "<>", "<a\n#>", "a 1.é <#>",
	}
	r := rand.New(rand.NewSource(1))
	alphabet := []rune("-<>#.1aé \n")
	out := append([]string(nil), seeds...)
	for k := 0; k < 40; k++ {
		for _, seed := range seeds {
			s := []rune(seed)
			for n := 1 + r.Intn(3); n > 0; n-- {
				i := r.Intn(len(s) + 1)
				switch r.Intn(3) {
				case 0:
					s = append(s[:i], append([]rune{alphabet[r.Intn(len(alphabet))]}, s[i:]...)...)
				case 1:
					if i < len(s) {
						s = append(s[:i], s[i+1:]...)
					}
				default:
					if i+1 < len(s) {
						s[i], s[i+1] = s[i+1], s[i]
					}
				}
			}
			out = append(out, string(s))
		}
	}
	return out
}

// TestListenersSeeANTLRsLexer checks that the listeners get what ANTLR's get,
// and that the tokens are ANTLR's, whether or not the listener moves the
// input.
func TestListenersSeeANTLRsLexer(t *testing.T) {
	problems, moved := 0, 0
	for _, src := range inputs() {
		for _, resume := range []bool{false, true} {
			want, wantSeen := lexed(src, false, resume)
			got, gotSeen := lexed(src, true, resume)
			if got != want || strings.Join(gotSeen, "\n") != strings.Join(wantSeen, "\n") {
				if problems++; problems <= 10 {
					t.Errorf("%q, resuming %v:\ngalop %s\n  %s\nANTLR %s\n  %s", src, resume,
						got, strings.Join(gotSeen, "\n  "), want, strings.Join(wantSeen, "\n  "))
				}
			}
			if resume {
				if plain, _ := lexed(src, false, false); plain != want {
					moved++
				}
			}
		}
	}
	if moved == 0 {
		t.Error("no input whose tokens the listener's move changes")
	}
}

// TestGetTextInAMoreCommand checks BaseLexer.GetText where a token a more
// command started fails: ANTLR's gives the text from where the failed match
// started, not from the token's start, which the message names.
func TestGetTextInAMoreCommand(t *testing.T) {
	_, seen := lexed("<ab#", true, false)
	want := `1:0 token recognition error at: '<ab#' | text "" start 0 at 1:0 index 3 LA(1) 35 at 1:3 LexerNoViableAltException#`
	if len(seen) != 1 || seen[0] != want {
		t.Errorf("the listener saw %q, want %q", seen, want)
	}
}

// parsedTokens is the tokens the stream under ANTLR's parser or galop's
// holds after parsing src, with a listener on the lexer that moves the input
// as sq's does.
func parsedTokens(src string, galop bool) string {
	stream := antlr.NewCommonTokenStream(lexer(src, galop, &probe{resume: true}), antlr.TokenDefaultChannel)
	var p interface {
		antlr.Parser
		Prog() la.IProgContext
	}
	if galop {
		p = la.NewListenGalopParser(stream)
	} else {
		p = la.NewListenParser(stream)
	}
	p.RemoveErrorListeners()
	p.Prog()
	return dump(stream.GetAllTokens())
}

// TestParserIgnoresListenersMoves pins the documented difference: galop's
// parser reads every token before it parses and reports the lexer's errors
// later, so a listener's move of the input changes no token. In "a -b",
// ANTLR's lexer lexes the b it failed on again; galop's, under galop's
// parser, skips it, as without the move.
func TestParserIgnoresListenersMoves(t *testing.T) {
	const src = "a -b"
	ab := `2 "a" 0-0 1:0; 2 "b" 3-3 1:3; -1 "<EOF>" 4-3 1:4; `
	a := `2 "a" 0-0 1:0; -1 "<EOF>" 4-3 1:4; `
	if got := parsedTokens(src, false); got != ab {
		t.Errorf("ANTLR's parser read %s, want %s", got, ab)
	}
	if got := parsedTokens(src, true); got != a {
		t.Errorf("galop's parser read %s, want %s", got, a)
	}
}
