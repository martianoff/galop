// strip_code.mjs writes a grammar without its code: named actions
// (@header {...}), embedded actions ({...}, a predicate's {...}? too) and rule
// arguments and parameters ([...] right after a rule name). Quoted literals,
// lexer sets and comments are copied as they are.
//
// Usage: node strip_code.mjs <grammar> <output>

import { readFileSync, writeFileSync } from "node:fs";

const [src, out] = process.argv.slice(2);
const s = readFileSync(src, "utf8");
let o = "";
let i = 0;

// skipBalanced returns the index past the bracket that closes the one at j.
function skipBalanced(j, open, close) {
  let depth = 0;
  for (; j < s.length; j++) {
    const c = s[j];
    if (c === '"' || c === "'" || c === "`") {
      const q = c;
      for (j++; j < s.length && s[j] !== q; j++) {
        if (s[j] === "\\") {
          j++;
        }
      }
    } else if (c === open) {
      depth++;
    } else if (c === close && --depth === 0) {
      return j + 1;
    }
  }
  throw new Error("unbalanced " + open + " in " + src);
}

while (i < s.length) {
  const c = s[i];
  if (s.startsWith("//", i)) {
    const j = s.indexOf("\n", i);
    const end = j < 0 ? s.length : j;
    o += s.slice(i, end);
    i = end;
  } else if (s.startsWith("/*", i)) {
    const end = s.indexOf("*/", i) + 2;
    o += s.slice(i, end);
    i = end;
  } else if (c === "'") {
    let j = i + 1;
    while (s[j] !== "'") {
      j += s[j] === "\\" ? 2 : 1;
    }
    o += s.slice(i, j + 1);
    i = j + 1;
  } else if (c === "@") {
    // A named action: @name {...} or @scope::name {...}.
    const m = /^@[A-Za-z_][\w]*(::[A-Za-z_]\w*)?\s*/.exec(s.slice(i));
    i = skipBalanced(i + m[0].length, "{", "}");
  } else if (c === "{") {
    i = skipBalanced(i, "{", "}");
    if (s[i] === "?") {
      i++;
    }
  } else if (c === "[" && /(^|\W)[a-z]\w*$/.test(o)) {
    // Arguments or parameters of a parser rule, after its name.
    i = skipBalanced(i, "[", "]");
  } else if (c === "[") {
    // A lexer set, copied as it is.
    let j = i + 1;
    while (s[j] !== "]") {
      j += s[j] === "\\" ? 2 : 1;
    }
    o += s.slice(i, j + 1);
    i = j + 1;
  } else {
    o += c;
    i++;
  }
}
writeFileSync(out, o);
