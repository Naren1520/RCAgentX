import unittest

from rcagentx_voice.limits import MAX_CALL_SECONDS, call_limit, warning_delay


class CallLimitTest(unittest.TestCase):
    def test_reads_the_limit_the_api_sent(self):
        self.assertEqual(call_limit({"max_seconds": 600}), 600)

    def test_missing_or_malformed_limit_is_none(self):
        for meta in ({}, {"max_seconds": "600"}, {"max_seconds": 0}, {"max_seconds": -5}, {"max_seconds": True}, {"max_seconds": 1.5}):
            self.assertIsNone(call_limit(meta), meta)

    def test_limit_is_capped(self):
        self.assertEqual(call_limit({"max_seconds": 10**9}), MAX_CALL_SECONDS)

    def test_warning_comes_before_the_end(self):
        self.assertEqual(warning_delay(600), 570)
        self.assertEqual(warning_delay(10), 0)


if __name__ == "__main__":
    unittest.main()
