import unittest

from playwright.async_api import Error as PlaywrightError

from app.errors import friendly_message


class FriendlyMessageTests(unittest.TestCase):
    def test_connection_refused(self):
        exc = PlaywrightError(
            'Page.goto: NS_ERROR_CONNECTION_REFUSED at https://acg.rip/\n'
            'Call log:\n  - navigating to "https://acg.rip/", waiting until "domcontentloaded"'
        )
        self.assertEqual(
            friendly_message(exc, "https://acg.rip/search?q=x"),
            "Unable to connect to acg.rip: connection refused.",
        )

    def test_dns_failure(self):
        exc = PlaywrightError("Page.goto: NS_ERROR_UNKNOWN_HOST at https://nosuch.example/")
        self.assertEqual(
            friendly_message(exc, "https://nosuch.example/"),
            "Unable to connect to nosuch.example: could not resolve the host.",
        )

    def test_timeout(self):
        exc = PlaywrightError("Page.goto: Timeout 30000ms exceeded.")
        self.assertEqual(
            friendly_message(exc, "https://slow.example/"),
            "Unable to connect to slow.example: timed out.",
        )

    def test_certificate_error(self):
        exc = PlaywrightError("Page.goto: SEC_ERROR_BAD_CERT_DOMAIN at https://ebb.la/")
        self.assertEqual(
            friendly_message(exc, "https://ebb.la/"),
            "ebb.la presented a certificate that could not be verified.",
        )

    def test_unrecognized_playwright_error_still_names_host(self):
        exc = PlaywrightError("Page.goto: something odd happened\nCall log:\n  - ...")
        self.assertEqual(
            friendly_message(exc, "https://odd.example/"),
            "Unable to connect to odd.example.",
        )

    def test_non_playwright_exception_is_untouched(self):
        exc = ValueError("some internal bug")
        self.assertEqual(friendly_message(exc, "https://example.com/"), "some internal bug")


if __name__ == "__main__":
    unittest.main()
