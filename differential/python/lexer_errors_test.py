"""How galop's native Python lexer ends lexing: a token whose popMode finds no
saved mode raises LexerModeError (ANTLR's runtime raises a bare
Exception("Empty Stack")), and lex(..., stop_at_error=True) stops at the first
token recognition error.

It uses Modes.g4's and OmegaConf's native lexers, started in a mode other than
the first, where a closing token pops a mode no pushMode saved.
"""

import sys
import time
import unittest

import modes_lexer
import omegaconfgrammar_lexer as oc


def errors(errs):
    return [(e.line, e.column, e.msg) for e in errs]


class ModeErrorTest(unittest.TestCase):
    def test_located_with_the_errors_before_it(self):
        # In INTER, '!' matches no rule, then '}' pops a mode nothing saved.
        with self.assertRaises(modes_lexer.LexerModeError) as raised:
            modes_lexer.lex("ab ! }", mode=modes_lexer.INTER)
        e = raised.exception
        self.assertEqual(errors(e.errors), [
            (1, 3, "token recognition error at: '!'"),
            (1, 5, "popMode with no saved mode at: '}'"),
        ])
        self.assertEqual((e.line, e.column, e.msg), (1, 5, "popMode with no saved mode at: '}'"))
        self.assertEqual(str(e), "line 1:5 popMode with no saved mode at: '}'")
        self.assertIsInstance(e.errors[0], modes_lexer.LexError)

    def test_omegaconf(self):
        with self.assertRaises(oc.LexerModeError) as raised:
            oc.lex("}", mode=oc.VALUE_MODE)
        self.assertEqual(errors(raised.exception.errors), [(1, 0, "popMode with no saved mode at: '}'")])
        with self.assertRaises(oc.LexerModeError) as raised:
            oc.lex("${some_${resolver}:a, b, c}", mode=oc.VALUE_MODE)
        errs = errors(raised.exception.errors)
        self.assertEqual(errs[-1][2][:len("popMode with no saved mode at: ")], "popMode with no saved mode at: ")
        self.assertTrue(all(m.startswith("token recognition error at: ") for _, _, m in errs[:-1]), errs)
        self.assertEqual(errs, sorted(errs, key=lambda e: (e[0], e[1])))
        print("OmegaConf, VALUE_MODE, ${some_${resolver}:a, b, c}:", errs, file=sys.stderr)

    def test_still_an_exception(self):
        # Code that caught ANTLR's bare Exception still catches it.
        self.assertTrue(issubclass(modes_lexer.LexerModeError, Exception))


class StopAtErrorTest(unittest.TestCase):
    def test_stops_at_the_first_error(self):
        src = "<a !b !c>"
        full = modes_lexer.lex(src)
        self.assertEqual(len(full.errors), 2)
        self.assertFalse(full.stopped)
        ts = modes_lexer.lex(src, stop_at_error=True)
        self.assertTrue(ts.stopped)
        self.assertEqual(errors(ts.errors), [(1, 3, "token recognition error at: '!'")])
        # The tokens before the error, then EOF where it starts.
        self.assertEqual(ts.types, [modes_lexer.TAG_OPEN, modes_lexer.NAME, modes_lexer.EOF])
        self.assertEqual((ts.starts[-1], ts.ends[-1], ts.lines[-1], ts.columns[-1]), (3, 3, 1, 3))
        self.assertEqual(ts.error_at, [2])

    def test_valid_input_is_unchanged(self):
        src = "x <a b=\"${c.d}\"> y"
        a, b = modes_lexer.lex(src), modes_lexer.lex(src, stop_at_error=True)
        self.assertEqual((a.types, a.starts, a.ends, a.errors, a.stopped),
                         (b.types, b.starts, b.ends, b.errors, b.stopped))

    def test_long_invalid_run(self):
        src = "${r:" + "#" * 131072 + "}"
        t0 = time.perf_counter()
        full = oc.lex(src)
        t1 = time.perf_counter()
        first = oc.lex(src, stop_at_error=True)
        t2 = time.perf_counter()
        self.assertGreater(len(full.errors), 1)
        self.assertEqual(len(first.errors), 1)
        self.assertTrue(first.stopped)
        print("long invalid run: %d errors in %.1f ms; stop_at_error: 1 error in %.2f ms"
              % (len(full.errors), (t1 - t0) * 1000, (t2 - t1) * 1000), file=sys.stderr)


if __name__ == "__main__":
    unittest.main()
