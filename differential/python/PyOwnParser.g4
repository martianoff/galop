// A parser grammar with tokens its lexer does not have, as
// //differential/addedtokens:AddedParser.g4, and with code: a predicate of the
// grammar it imports uses one of them, and that grammar adds one more.
parser grammar PyOwnParser;

options { tokenVocab = PyOwnLexer; }

import PyOwnRules;

tokens { CALL, SHARED, INDEX }

prog : item* EOF ;
