// A stand-in for Quint's quintError module, which the @header of Quint.g4
// imports (as `../quintError`, beside the directories of the parsers):
// quintErrorToString writes an error's code and message. ANTLR's parser and
// galop's both call it, so what they report can be compared.
export function quintErrorToString(err) {
  return "[" + err.code + "] " + err.message;
}
