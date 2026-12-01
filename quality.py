#!/usr/bin/env python3
"""Compatibility entry point; implementation lives in technical_book_toolkit.quality."""
import sys
from technical_book_toolkit import quality as _implementation

if __name__ == "__main__":
    sys.exit(_implementation.main())
else:
    sys.modules[__name__] = _implementation
