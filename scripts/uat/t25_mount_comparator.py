#!/usr/bin/env python3
"""Canonical comparison for Docker inspect Destination=Source; mount records."""

import sys


def canonical_mounts(records):
    if not records:
        return ()

    mounts = []
    destinations = set()
    parts = records.split(";")
    if parts[-1] != "":
        raise ValueError("mount records must end with ';'")

    for record in parts[:-1]:
        destination, separator, source = record.partition("=")
        if not separator or not destination or not source or "=" in source:
            raise ValueError(f"malformed mount record: {record!r}")
        if destination in destinations:
            raise ValueError(f"duplicate mount destination: {destination!r}")
        destinations.add(destination)
        mounts.append((destination, source))

    return tuple(sorted(mounts))


def mounts_equal(expected, actual):
    try:
        return canonical_mounts(expected) == canonical_mounts(actual)
    except ValueError:
        return False


if __name__ == "__main__":
    if len(sys.argv) != 3:
        raise SystemExit("usage: t25_mount_comparator.py EXPECTED ACTUAL")
    try:
        equal = canonical_mounts(sys.argv[1]) == canonical_mounts(sys.argv[2])
    except ValueError as exc:
        print(f"invalid mount records: {exc}", file=sys.stderr)
        raise SystemExit(2)
    if not equal:
        print("mount source/destination pairs differ", file=sys.stderr)
        raise SystemExit(1)
