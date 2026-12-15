#!/usr/bin/env python3
"""Sync the vendored ziggy-js UMD helper from tightenco/ziggy at a pinned commit.

Usage:
  scripts/sync-ziggy-js.py --source /path/to/ziggy   # copy from a local checkout
  scripts/sync-ziggy-js.py                           # shallow-clone the pinned tag
  scripts/sync-ziggy-js.py --check                   # verify committed assets match metadata
"""

from __future__ import annotations

import argparse
import hashlib
import json
import pathlib
import shutil
import subprocess
import sys
import tempfile

UPSTREAM_PACKAGE = "tightenco/ziggy"
JS_PACKAGE = "ziggy-js"
UPSTREAM_REPO = "https://github.com/tighten/ziggy.git"
UPSTREAM_VERSION = "2.7.0"
UPSTREAM_TAG = "v2.7.0"
UPSTREAM_COMMIT = "332b33cdffae2a110312a19932f7344374653855"
UPSTREAM_LICENSE = "MIT"
UPSTREAM_FILE = "dist/route.umd.js"

FORBIDDEN_SEQUENCES = (
    "</script",
    "<!--",
    "-->",
    "\u2028",
    "\u2029",
)


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def verify_script_safety(data: bytes) -> None:
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError as exc:
        raise SystemExit(f"ERROR: {UPSTREAM_FILE} is not valid UTF-8: {exc}") from exc

    lower = text.lower()
    for seq in FORBIDDEN_SEQUENCES:
        if seq in lower:
            raise SystemExit(
                f"ERROR: {UPSTREAM_FILE} contains forbidden <script>-breaking sequence {seq!r}"
            )


def root_dir() -> pathlib.Path:
    return pathlib.Path(__file__).resolve().parent.parent


def sync_from_source(source_dir: pathlib.Path, verify_git: bool) -> None:
    if verify_git:
        head = (
            subprocess.check_output(
                ["git", "-C", str(source_dir), "rev-parse", "HEAD"],
                text=True,
            )
            .strip()
        )
        if head != UPSTREAM_COMMIT:
            raise SystemExit(
                f"ERROR: source commit {head} does not match pinned commit {UPSTREAM_COMMIT}"
            )

    src_file = source_dir / UPSTREAM_FILE
    if not src_file.is_file():
        raise SystemExit(f"ERROR: missing upstream file {src_file}")

    data = src_file.read_bytes()
    verify_script_safety(data)

    assets_dir = root_dir() / "assets"
    assets_dir.mkdir(parents=True, exist_ok=True)

    dest_file = assets_dir / "route.umd.js"
    dest_file.write_bytes(data)

    meta = {
        "js_package": JS_PACKAGE,
        "upstream_package": UPSTREAM_PACKAGE,
        "upstream_url": "https://github.com/tighten/ziggy",
        "version": UPSTREAM_VERSION,
        "tag": UPSTREAM_TAG,
        "commit": UPSTREAM_COMMIT,
        "license": UPSTREAM_LICENSE,
        "file": UPSTREAM_FILE,
        "bytes": len(data),
        "sha256": sha256_bytes(data),
    }
    meta_file = assets_dir / "ziggy-js.json"
    meta_file.write_text(json.dumps(meta, indent=2) + "\n", encoding="utf-8")
    print(f"Synced {JS_PACKAGE} v{UPSTREAM_VERSION} ({len(data)} bytes, sha256={meta['sha256']})")


def check_assets() -> None:
    assets_dir = root_dir() / "assets"
    dest_file = assets_dir / "route.umd.js"
    meta_file = assets_dir / "ziggy-js.json"

    if not dest_file.is_file() or not meta_file.is_file():
        raise SystemExit("ERROR: missing assets/route.umd.js or assets/ziggy-js.json")

    data = dest_file.read_bytes()
    verify_script_safety(data)

    meta = json.loads(meta_file.read_text(encoding="utf-8"))
    if meta.get("version") != UPSTREAM_VERSION:
        raise SystemExit(f"ERROR: metadata version {meta.get('version')} != {UPSTREAM_VERSION}")
    if meta.get("commit") != UPSTREAM_COMMIT:
        raise SystemExit(f"ERROR: metadata commit {meta.get('commit')} != {UPSTREAM_COMMIT}")
    if meta.get("license") != UPSTREAM_LICENSE:
        raise SystemExit(f"ERROR: metadata license {meta.get('license')} != {UPSTREAM_LICENSE}")

    actual_sha = sha256_bytes(data)
    if meta.get("sha256") != actual_sha:
        raise SystemExit(
            f"ERROR: assets/route.umd.js sha256 {actual_sha} != metadata {meta.get('sha256')}"
        )
    if meta.get("bytes") != len(data):
        raise SystemExit(
            f"ERROR: assets/route.umd.js size {len(data)} != metadata {meta.get('bytes')}"
        )
    print(f"OK: {JS_PACKAGE} v{UPSTREAM_VERSION} verified ({len(data)} bytes, sha256={actual_sha})")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=pathlib.Path, help="Local checkout of tightenco/ziggy")
    parser.add_argument(
        "--check",
        action="store_true",
        help="Verify committed assets/route.umd.js against assets/ziggy-js.json",
    )
    args = parser.parse_args()

    if args.check:
        check_assets()
        return 0

    if args.source is not None:
        sync_from_source(args.source, verify_git=(args.source / ".git").exists())
        return 0

    tmp = pathlib.Path(tempfile.mkdtemp(prefix="sync-ziggy-js-"))
    try:
        subprocess.check_call(
            [
                "git",
                "clone",
                "--depth",
                "1",
                "--branch",
                UPSTREAM_TAG,
                UPSTREAM_REPO,
                str(tmp / "ziggy"),
            ]
        )
        sync_from_source(tmp / "ziggy", verify_git=True)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
