import os
import unittest
from unittest import mock

from rcagentx_voice import config

BASE = {
    "LIVEKIT_URL": "wss://x.livekit.cloud",
    "LIVEKIT_API_KEY": "k",
    "LIVEKIT_API_SECRET": "s",
    "SARVAM_API_KEY": "k",
    "GEMINI_API_KEY": "g",
}


class RelayURLTest(unittest.TestCase):
    def load(self, **env):
        with mock.patch.dict(os.environ, {**BASE, **env}, clear=True):
            return config.load()

    def test_plain_websocket_is_refused_for_public_hosts(self):
        with self.assertRaises(config.ConfigError):
            self.load(RELAY_URL="ws://relay.example.com")

    def test_plain_websocket_is_allowed_for_named_private_hosts(self):
        cfg = self.load(RELAY_URL="ws://relay:8081", RELAY_PRIVATE_HOSTS="relay")
        self.assertEqual(cfg.relay_url, "ws://relay:8081")

    def test_private_hosts_do_not_cover_other_names(self):
        with self.assertRaises(config.ConfigError):
            self.load(RELAY_URL="ws://evil.example.com", RELAY_PRIVATE_HOSTS="relay")

    def test_tls_and_localhost_still_work(self):
        self.load(RELAY_URL="wss://relay.example.com")
        self.load(RELAY_URL="ws://localhost:8081")


class ProvidersTest(unittest.TestCase):
    def load(self, **env):
        base = {k: v for k, v in BASE.items() if k != "GEMINI_API_KEY"}
        with mock.patch.dict(os.environ, {**base, **env}, clear=True):
            return config.load()

    def test_some_language_model_key_is_required(self):
        with self.assertRaises(config.ConfigError):
            self.load()

    def test_gemini_alone(self):
        (p,) = self.load(GEMINI_API_KEY="g").providers
        self.assertEqual((p.name, p.kind, p.model, p.base_url), ("gemini", "compatible", config.DEFAULT_GEMINI_MODEL, config.GEMINI_BASE_URL))

    def test_order_is_gemini_then_fallback_then_claude(self):
        cfg = self.load(ANTHROPIC_API_KEY="a", FALLBACK_LLM_API_KEY="f", GEMINI_API_KEY="g", GEMINI_MODEL="gemini-x")
        self.assertEqual([p.name for p in cfg.providers], ["gemini", "fallback", "claude"])
        self.assertEqual(cfg.providers[0].model, "gemini-x")
        self.assertEqual(cfg.providers[1].base_url, config.DEFAULT_FALLBACK_BASE_URL)
        self.assertEqual(cfg.providers[2].effort, "low")

    def test_fallback_address_can_be_another_provider_but_must_be_https(self):
        cfg = self.load(FALLBACK_LLM_API_KEY="f", FALLBACK_LLM_BASE_URL="https://api.example.com/v1", FALLBACK_LLM_MODEL="m")
        self.assertEqual((cfg.providers[0].base_url, cfg.providers[0].model), ("https://api.example.com/v1", "m"))
        with self.assertRaises(config.ConfigError):
            self.load(FALLBACK_LLM_API_KEY="f", FALLBACK_LLM_BASE_URL="http://api.example.com/v1")

    def test_keys_are_not_in_repr(self):
        cfg = self.load(GEMINI_API_KEY="very-secret-key")
        self.assertNotIn("very-secret-key", repr(cfg))


if __name__ == "__main__":
    unittest.main()
