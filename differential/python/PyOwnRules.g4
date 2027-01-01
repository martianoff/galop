// The rules PyOwnParser.g4 imports (see there).
parser grammar PyOwnRules;

tokens { INNER }

item
    : ID ({self._input.LA(1) == self.CALL}? CALL | {self._input.LA(1) != self.INNER}? LP) ID* RP
    | SHARED (ID | INDEX | INNER) RP
    | RP INNER
    ;
