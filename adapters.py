#!/usr/bin/env python3
"""Compatibility entry point; implementation lives in technical_book_toolkit.adapters."""
import sys
from technical_book_toolkit import adapters as _implementation

sys.modules[__name__] = _implementation
