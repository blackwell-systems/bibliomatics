#!/usr/bin/env python3
"""Compatibility entry point; implementation lives in technical_book_toolkit.policy."""
import sys
from technical_book_toolkit import policy as _implementation

sys.modules[__name__] = _implementation
