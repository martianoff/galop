// samples.mjs writes files as sentences in galop-sample's format (each one's
// length in bytes on a line, then its bytes and a newline), so that a test
// that reads sentences parses each file whole and its mutants.
//
// Usage: node samples.mjs <output> <file>...

import { readFileSync, writeFileSync } from "node:fs";

const [out, ...files] = process.argv.slice(2);
const parts = [];
for (const f of files) {
  const b = readFileSync(f);
  parts.push(Buffer.from(b.length + "\n"), b, Buffer.from("\n"));
}
writeFileSync(out, Buffer.concat(parts));
