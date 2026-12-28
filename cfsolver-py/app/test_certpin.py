import asyncio
import unittest

from app.certpin import _normalize, matches_pin


class NormalizeTests(unittest.TestCase):
    def test_strips_colons_and_lowercases(self):
        self.assertEqual(_normalize("8C:42:EA:BB"), "8c42eabb")
        self.assertEqual(_normalize("8c42eabb"), "8c42eabb")


class MatchesPinTests(unittest.TestCase):
    def test_empty_fingerprints_short_circuits(self):
        self.assertFalse(asyncio.run(matches_pin("https://example.com/", [])))

    def test_non_https_short_circuits(self):
        self.assertFalse(
            asyncio.run(matches_pin("http://example.com/", ["8c42eabb66586c314a729ec8b9a98877007f9886"]))
        )

    def test_unreachable_host_is_not_pinned(self):
        # No real connection is made for a host that can't resolve/connect --
        # matches_pin treats that the same as "not pinned" and lets the real
        # navigation surface its own (friendlier, #459) error.
        self.assertFalse(
            asyncio.run(
                matches_pin(
                    "https://this-host-should-not-exist.invalid/",
                    ["8c42eabb66586c314a729ec8b9a98877007f9886"],
                )
            )
        )


if __name__ == "__main__":
    unittest.main()
