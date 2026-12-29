import os
import unittest
from unittest import mock

from rcagentx_voice import config

BASE = {
    "LIVEKIT_URL": "wss://x.livekit.cloud",
    "LIVEKIT_API_KEY": "k",
    "LIVEKIT_API_SECRET": "s",
    "SARVAM_API_KEY": "k",
    "ANTHROPIC_API_KEY": "k",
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


if __name__ == "__main__":
    unittest.main()
