// streams.mjs has character streams that change what the lexer matches but
// not the tokens' texts, as programs write them to lex case insensitively:
// ANTLR's lexer matches what a stream's LA returns and takes token texts from
// its getText. lexer_test.mjs, actions_test.mjs and flavor_test.mjs lex
// through each, with ANTLR's lexer and galop's.

import { CharStream, CharStreams } from "antlr4";

// changed is code point c upper- or lower-cased; EOF, and a character whose
// other case is longer, is left as it is.
function changed(c, upper = true) {
  if (c <= 0) {
    return c;
  }
  const s = String.fromCodePoint(c);
  const t = upper ? s.toUpperCase() : s.toLowerCase();
  return [...t].length === 1 ? t.codePointAt(0) : c;
}

// CaseChangingStream is ANTLR's documented way to lex case insensitively
// (doc/resources/CaseChangingStream.js in ANTLR's repository): a class of its
// own that wraps a stream and changes what its LA returns.
class CaseChangingStream {
  constructor(stream, upper) {
    this._stream = stream;
    this._upper = upper;
  }
  LA(offset) {
    return changed(this._stream.LA(offset), this._upper);
  }
  LT(offset) {
    return this._stream.LT(offset);
  }
  reset() {
    this._stream.reset();
  }
  consume() {
    this._stream.consume();
  }
  mark() {
    return this._stream.mark();
  }
  release(marker) {
    this._stream.release(marker);
  }
  seek(index) {
    this._stream.seek(index);
  }
  getText(start, stop) {
    return this._stream.getText(start, stop);
  }
  toString() {
    return this._stream.toString();
  }
  get index() {
    return this._stream.index;
  }
  get size() {
    return this._stream.size;
  }
}

// InTurn gives LA(1) only once the characters before it are consumed, as ANTLR's
// lexer reads them: one LA(1) and one consume each. A predicate may look further
// ahead.
class InTurn extends CaseChangingStream {
  constructor(stream) {
    super(stream, true);
    this.consumed = 0;
  }
  LA(offset) {
    return offset === 1 && this.index > this.consumed ? -1 : super.LA(offset);
  }
  consume() {
    super.consume();
    this.consumed = Math.max(this.consumed, this.index);
  }
}

// proxied is stream behind a Proxy that changes only LA.
function proxied(stream) {
  return new Proxy(stream, {
    get(target, prop) {
      if (prop === "LA") {
        return (i) => changed(target.LA(i));
      }
      const v = Reflect.get(target, prop, target);
      return typeof v === "function" ? v.bind(target) : v;
    },
    set(target, prop, value) {
      return Reflect.set(target, prop, value, target);
    },
  });
}

// UpperLA overrides LA.
class UpperLA extends CharStream {
  constructor(text) {
    super(text, true);
  }
  LA(offset) {
    return changed(super.LA(offset));
  }
}

// UpperData changes data, which the runtime's LA reads. The runtime's getText
// reads it too, so this class's reads the text it was made of.
class UpperData extends CharStream {
  constructor(text) {
    super(text, true);
    this.original = this.data;
    this.data = this.data.map((c) => changed(c));
  }
  getText(start, stop) {
    return String.fromCodePoint(...this.original.slice(start, stop + 1));
  }
}

// UpperConsume overrides consume, to upper-case the next character in data,
// which the runtime's LA reads.
class UpperConsume extends CharStream {
  constructor(text) {
    super(text, true);
  }
  consume() {
    super.consume();
    if (this.index < this.size) {
      this.data[this.index] = changed(this.data[this.index]);
    }
  }
}

// SwappedText is UpperLA with a getText of its own.
class SwappedText extends UpperLA {
  getText(start, stop) {
    return "<" + super.getText(start, stop) + ">";
  }
}

function assigned(text, name, value) {
  const stream = CharStreams.fromString(text);
  stream[name] = value(stream);
  return stream;
}

// STREAMS makes each stream from a text, by name.
export const STREAMS = {
  "wrapper, upper case": (text) => new CaseChangingStream(CharStreams.fromString(text), true),
  "wrapper, lower case": (text) => new CaseChangingStream(CharStreams.fromString(text), false),
  "proxy": (text) => proxied(CharStreams.fromString(text)),
  "subclass overriding LA": (text) => new UpperLA(text),
  "LA assigned": (text) => assigned(text, "LA", (s) => (i) => changed(CharStream.prototype.LA.call(s, i))),
  "wrapper with its own consume": (text) => new InTurn(CharStreams.fromString(text)),
  "subclass overriding consume": (text) => new UpperConsume(text),
  "data assigned": (text) => assigned(text, "data", (s) => s.data.map((c) => changed(c))),
  "data assigned, a typed array": (text) => assigned(text, "data", (s) => Uint32Array.from(s.data, (c) => changed(c))),
  "subclass changing data": (text) => new UpperData(text),
  "subclass overriding LA, own getText": (text) => new SwappedText(text),
};

const WRAPPERS = ["wrapper, upper case", "wrapper, lower case"];
const OTHERS = Object.keys(STREAMS).filter((name) => !WRAPPERS.includes(name));

// namesFor is the names of the streams to lex the i-th of n inputs through:
// every one of a small set, else the wrappers and one of the others in turn.
export function namesFor(i, n) {
  return n < 200 ? Object.keys(STREAMS) : [...WRAPPERS, OTHERS[i % OTHERS.length]];
}
