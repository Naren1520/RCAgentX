"""Environment configuration for the voice worker."""

from __future__ import annotations

import os
from dataclasses import dataclass
from urllib.parse import urlparse


class ConfigError(Exception):
    """Raised when the environment is missing something the worker needs."""


@dataclass(frozen=True)
class Config:
    relay_url: str
    sarvam_language: str
    sarvam_speaker: str | None
    llm_model: str
    llm_effort: str


_EFFORTS = {"low", "medium", "high", "xhigh", "max"}
_LOCAL_HOSTS = {"localhost", "127.0.0.1", "::1"}


def load() -> Config:
    missing = [
        name
        for name in ("LIVEKIT_URL", "LIVEKIT_API_KEY", "LIVEKIT_API_SECRET", "SARVAM_API_KEY", "ANTHROPIC_API_KEY")
        if not os.environ.get(name)
    ]
    if missing:
        raise ConfigError("missing environment variables: " + ", ".join(missing))

    relay_url = os.environ.get("RELAY_URL", "ws://localhost:8081").rstrip("/")
    parsed = urlparse(relay_url)
    if parsed.scheme not in ("ws", "wss") or not parsed.hostname:
        raise ConfigError("RELAY_URL must be a ws:// or wss:// address")
    # The grant travels over this connection, so TLS may be skipped only for
    # local development, or for a relay named in RELAY_PRIVATE_HOSTS that is
    # reached over a private network (the same Docker network, for example).
    private = {h.strip() for h in os.environ.get("RELAY_PRIVATE_HOSTS", "").split(",") if h.strip()}
    if parsed.scheme == "ws" and parsed.hostname not in _LOCAL_HOSTS | private:
        raise ConfigError(
            "RELAY_URL must use wss:// unless it points at localhost or a host in RELAY_PRIVATE_HOSTS"
        )

    effort = os.environ.get("VOICE_LLM_EFFORT", "low")
    if effort not in _EFFORTS:
        raise ConfigError("VOICE_LLM_EFFORT must be one of: " + ", ".join(sorted(_EFFORTS)))

    return Config(
        relay_url=relay_url,
        sarvam_language=os.environ.get("SARVAM_LANGUAGE", "en-IN"),
        sarvam_speaker=os.environ.get("SARVAM_SPEAKER") or None,
        llm_model=os.environ.get("VOICE_LLM_MODEL", "claude-opus-5-6"),
        llm_effort=effort,
    )
