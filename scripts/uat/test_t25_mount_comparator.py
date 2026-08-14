#!/usr/bin/env python3
import unittest

from t25_mount_comparator import canonical_mounts, mounts_equal


class MountComparatorTest(unittest.TestCase):
    def test_reordered_equivalent_mounts_compare_equal(self):
        first = "/var/lib/docker=/work/data;/certs=/work/certs;"
        second = "/certs=/work/certs;/var/lib/docker=/work/data;"

        self.assertTrue(mounts_equal(first, second))
        self.assertEqual(
            canonical_mounts(first),
            (("/certs", "/work/certs"), ("/var/lib/docker", "/work/data")),
        )

    def test_changed_source_destination_missing_and_extra_mounts_differ(self):
        expected = "/data=/work/data;/certs=/work/certs;"

        self.assertFalse(mounts_equal(expected, "/data=/other/data;/certs=/work/certs;"))
        self.assertFalse(mounts_equal(expected, "/changed=/work/data;/certs=/work/certs;"))
        self.assertFalse(mounts_equal(expected, "/data=/work/data;"))
        self.assertFalse(mounts_equal(expected, "/data=/work/data;/certs=/work/certs;/extra=/work/extra;"))

    def test_duplicate_and_malformed_records_fail_comparison(self):
        invalid = (
            "/data=/work/data;/data=/other/data;",
            "/data=/work/data",
            "/data=/work/data;;",
            "/data-/work/data;",
            "=/work/data;",
            "/data=;",
        )

        for record in invalid:
            with self.subTest(record=record):
                with self.assertRaises(ValueError):
                    canonical_mounts(record)
                self.assertFalse(mounts_equal(record, ""))


if __name__ == "__main__":
    unittest.main()
