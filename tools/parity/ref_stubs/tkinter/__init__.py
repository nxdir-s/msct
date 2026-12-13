"""A stand-in for Python's tkinter, for tools/parity's runs of the reference.

msct's own file. The reference's maple_exp.py holds its finders and readers next to its
window, so importing it imports tkinter. This package takes tkinter's place on sys.path:
every name it is asked for is an empty class, so the module's `class X(tk.Canvas)` lines
load, and no window can be opened, by mistake or otherwise (calling any of it raises).
"""


class _Nothing:
    """What every tkinter name is here. Making one is an error: the parity scripts open no window."""

    def __init__(self, *args, **kwargs):
        raise RuntimeError("tools/parity runs the reference's generators and readers only: no window")


def __getattr__(name):
    if name.startswith("__"):
        raise AttributeError(name)
    return type(name, (_Nothing,), {})
