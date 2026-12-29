"""How long a call may last, as decided by the API from the caller's plan."""

from __future__ import annotations

from typing import Any

# Never trust a number outside what the API can issue.
MAX_CALL_SECONDS = 4 * 60 * 60
# How long before the end the caller is warned.
WARNING_SECONDS = 30


def call_limit(meta: dict[str, Any]) -> int | None:
    """Return the call's length limit in seconds, or None if the API sent none."""
    value = meta.get("max_seconds")
    if isinstance(value, bool) or not isinstance(value, int):
        return None
    if value <= 0:
        return None
    return min(value, MAX_CALL_SECONDS)


def warning_delay(limit: int) -> int:
    """Seconds into the call at which to warn that it is about to end."""
    return max(0, limit - WARNING_SECONDS)
