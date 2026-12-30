"""Environment configuration for the voice worker."""

from __future__ import annotations

import os
from dataclasses import dataclass, field
from urllib.parse import urlparse


class ConfigError(Exception):
    """Raised when the environment is missing something the worker needs."""


@dataclass(frozen=True)
class Provider:
    """One language model the assistant may think with.

    kind is "compatible" for a provider with a chat-completions endpoint
    (Gemini, Grok and others) or "anthropic" for Claude. The key is kept out
    of repr so it cannot end up in a log line.
    """

    name: str
    kind: str
    model: str
    api_key: str = field(repr=False)
    base_url: str | None = None
    effort: str | None = None


@dataclass(frozen=True)
class Config:
    relay_url: str
    sarvam_language: str
    sarvam_speaker: str | None
    # Asked in this order: the next one takes over when one fails.
    providers: tuple[Provider, ...]


_EFFORTS = {"low", "medium", "high", "xhigh", "max"}

GEMINI_BASE_URL = "https://generativelanguage.googleapis.com/v1beta/openai/"
# An alias Google keeps pointed at its current Flash-Lite model: quick enough for
# a spoken reply, and the model the free tier answers reliably.
DEFAULT_GEMINI_MODEL = "gemini-flash-lite-latest"
# The fallback defaults to xAI's Grok; FALLBACK_LLM_BASE_URL points it elsewhere.
DEFAULT_FALLBACK_BASE_URL = "https://api.x.ai/v1"
DEFAULT_FALLBACK_MODEL = "grok-4.7"
_LLM_KEYS = ("GEMINI_API_KEY", "FALLBACK_LLM_API_KEY", "ANTHROPIC_API_KEY")
_LOCAL_HOSTS = {"localhost", "127.0.0.1", "::1"}


def load() -> Config:
    missing = [
        name
        for name in ("LIVEKIT_URL", "LIVEKIT_API_KEY", "LIVEKIT_API_SECRET", "SARVAM_API_KEY")
        if not os.environ.get(name)
    ]
    if not any(os.environ.get(name) for name in _LLM_KEYS):
        missing.append("one of " + ", ".join(_LLM_KEYS))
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

    fallback_url = os.environ.get("FALLBACK_LLM_BASE_URL") or DEFAULT_FALLBACK_BASE_URL
    # The fallback key and what is said on a call go to this address.
    if not fallback_url.startswith("https://"):
        raise ConfigError("FALLBACK_LLM_BASE_URL must start with https://")

    providers: list[Provider] = []
    if key := os.environ.get("GEMINI_API_KEY"):
        model = os.environ.get("GEMINI_MODEL") or DEFAULT_GEMINI_MODEL
        providers.append(Provider("gemini", "compatible", model, key, base_url=GEMINI_BASE_URL))
    if key := os.environ.get("FALLBACK_LLM_API_KEY"):
        model = os.environ.get("FALLBACK_LLM_MODEL") or DEFAULT_FALLBACK_MODEL
        providers.append(Provider("fallback", "compatible", model, key, base_url=fallback_url))
    if key := os.environ.get("ANTHROPIC_API_KEY"):
        model = os.environ.get("VOICE_LLM_MODEL") or "claude-opus-5-6"
        providers.append(Provider("claude", "anthropic", model, key, effort=effort))

    return Config(
        relay_url=relay_url,
        sarvam_language=os.environ.get("SARVAM_LANGUAGE", "en-IN"),
        sarvam_speaker=os.environ.get("SARVAM_SPEAKER") or None,
        providers=tuple(providers),
    )
