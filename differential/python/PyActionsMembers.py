"""The superclass of the native PyActions lexer of superclass_test.py. A
native lexer's superclass has no ANTLR lexer to build on: it adds members
the grammar's code may use, here a count of the lexers made."""


class PyActionsMembers:
    made = 0

    def __init__(self):
        PyActionsMembers.made += 1
