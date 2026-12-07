"""Regression tests for the CI failure caused by Git's newline conversion."""
import unittest
from audit_hashes import digest_bytes


class HashTests(unittest.TestCase):
    def test_cmd_lf_crlf_equivalent(self):
        self.assertEqual(digest_bytes('RESET_LOCAL_DATA.cmd', b'@echo off\r\nexit /b 0\r\n'),
                         digest_bytes('RESET_LOCAL_DATA.cmd', b'@echo off\nexit /b 0\n'))

    def test_binary_bytes_are_not_normalized(self):
        self.assertNotEqual(digest_bytes('program.exe', b'MZ\r\n'), digest_bytes('program.exe', b'MZ\n'))
        self.assertNotEqual(digest_bytes('font.woff', b'font\r\n'), digest_bytes('font.woff', b'font\n'))

    def test_real_text_change_detected(self):
        self.assertNotEqual(digest_bytes('a.cmd', b'exit /b 0\r\n'), digest_bytes('a.cmd', b'exit /b 1\n'))

    def test_unknown_extension_and_legacy_policy_use_raw_bytes(self):
        self.assertNotEqual(digest_bytes('unknown.asset', b'a\r\n'), digest_bytes('unknown.asset', b'a\n'))
        self.assertNotEqual(digest_bytes('a.md', b'a\r\n', policy='raw-sha256'),
                            digest_bytes('a.md', b'a\n', policy='raw-sha256'))

    def test_unknown_policy_is_rejected(self):
        with self.assertRaises(ValueError):
            digest_bytes('a.md', b'a', policy='unknown')


if __name__ == '__main__':
    unittest.main(verbosity=2)
