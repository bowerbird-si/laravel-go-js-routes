#!/usr/bin/env python3
"""Sync the vendored ziggy-js runtime and TypeScript definitions from tightenco/ziggy.

Usage:
  scripts/sync-ziggy-js.py --source /path/to/ziggy   # read pinned Git blobs from a local clone
  scripts/sync-ziggy-js.py                           # shallow-clone the pinned tag
  scripts/sync-ziggy-js.py --check                   # verify committed assets against pinned digests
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

UPSTREAM_ROUTE_FILE = "dist/route.umd.js"
UPSTREAM_ROUTE_SHA256 = "b1e9fc7f73f93df969d9d8bd46e3c85d47492f590402ebb6f6728cb3be553fd3"

UPSTREAM_TYPES_FILE = "src/js/index.d.ts"
UPSTREAM_TYPES_SHA256 = "7f704ba774afc70bf32640ac3ca94d482dde7bcdd73daf29f67405fd61afce80"

BUNDLED_DEPENDENCIES = [
    {
        "name": "qs-esm",
        "version": "8.0.2",
        "license": "BSD-3-Clause",
        "url": "https://github.com/payloadcms/qs-esm",
    }
]

FORBIDDEN_SEQUENCES = (
    "</script",
    "<!--",
    "-->",
    "\u2028",
    "\u2029",
)


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def verify_script_safety(data: bytes, name: str) -> None:
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError as exc:
        raise SystemExit(f"ERROR: {name} is not valid UTF-8: {exc}") from exc

    lower = text.lower()
    for seq in FORBIDDEN_SEQUENCES:
        if seq in lower:
            raise SystemExit(
                f"ERROR: {name} contains forbidden <script>-breaking sequence {seq!r}"
            )


def verify_digest(data: bytes, expected: str, label: str) -> str:
    actual = sha256_bytes(data)
    if actual != expected:
        raise SystemExit(
            f"ERROR: {label} sha256 {actual} does not match pinned digest {expected}"
        )
    return actual


def root_dir() -> pathlib.Path:
    return pathlib.Path(__file__).resolve().parent.parent


def read_git_blob(source_dir: pathlib.Path, rel_path: str) -> bytes:
    return subprocess.check_output(
        ["git", "-C", str(source_dir), "show", f"{UPSTREAM_COMMIT}:{rel_path}"],
    )


def sync_from_source(source_dir: pathlib.Path) -> None:
    if (source_dir / ".git").exists():
        # Verify the pinned commit exists and read immutable Git blobs directly
        # so dirty working-tree edits can never be misattributed to UPSTREAM_COMMIT.
        resolved = (
            subprocess.check_output(
                ["git", "-C", str(source_dir), "rev-parse", f"{UPSTREAM_COMMIT}^{{commit}}"],
                text=True,
            )
            .strip()
        )
        if resolved != UPSTREAM_COMMIT:
            raise SystemExit(
                f"ERROR: resolved commit {resolved} does not match pinned {UPSTREAM_COMMIT}"
            )
        route_data = read_git_blob(source_dir, UPSTREAM_ROUTE_FILE)
        types_data = read_git_blob(source_dir, UPSTREAM_TYPES_FILE)
    else:
        route_path = source_dir / UPSTREAM_ROUTE_FILE
        types_path = source_dir / UPSTREAM_TYPES_FILE
        if not route_path.is_file() or not types_path.is_file():
            raise SystemExit(
                f"ERROR: missing {UPSTREAM_ROUTE_FILE} or {UPSTREAM_TYPES_FILE} in {source_dir}"
            )
        route_data = route_path.read_bytes()
        types_data = types_path.read_bytes()

    verify_script_safety(route_data, UPSTREAM_ROUTE_FILE)
    route_sha = verify_digest(route_data, UPSTREAM_ROUTE_SHA256, UPSTREAM_ROUTE_FILE)
    types_sha = verify_digest(types_data, UPSTREAM_TYPES_SHA256, UPSTREAM_TYPES_FILE)

    assets_dir = root_dir() / "assets"
    assets_dir.mkdir(parents=True, exist_ok=True)

    (assets_dir / "route.umd.js").write_bytes(route_data)
    (assets_dir / "index.d.ts").write_bytes(types_data)

    meta = {
        "js_package": JS_PACKAGE,
        "upstream_package": UPSTREAM_PACKAGE,
        "upstream_url": "https://github.com/tighten/ziggy",
        "version": UPSTREAM_VERSION,
        "tag": UPSTREAM_TAG,
        "commit": UPSTREAM_COMMIT,
        "license": UPSTREAM_LICENSE,
        "file": UPSTREAM_ROUTE_FILE,
        "bytes": len(route_data),
        "sha256": route_sha,
        "types_file": UPSTREAM_TYPES_FILE,
        "types_bytes": len(types_data),
        "types_sha256": types_sha,
        "bundled_dependencies": BUNDLED_DEPENDENCIES,
    }
    (assets_dir / "ziggy-js.json").write_text(
        json.dumps(meta, indent=2) + "\n", encoding="utf-8"
    )
    print(
        f"Synced {JS_PACKAGE} v{UPSTREAM_VERSION} "
        f"(route.umd.js={len(route_data)}B sha256={route_sha}, "
        f"index.d.ts={len(types_data)}B sha256={types_sha})"
    )


def check_assets() -> None:
    assets_dir = root_dir() / "assets"
    route_file = assets_dir / "route.umd.js"
    types_file = assets_dir / "index.d.ts"
    meta_file = assets_dir / "ziggy-js.json"

    for required in (route_file, types_file, meta_file):
        if not required.is_file():
            raise SystemExit(f"ERROR: missing required asset {required}")

    route_data = route_file.read_bytes()
    types_data = types_file.read_bytes()
    verify_script_safety(route_data, UPSTREAM_ROUTE_FILE)
    route_sha = verify_digest(route_data, UPSTREAM_ROUTE_SHA256, "assets/route.umd.js")
    types_sha = verify_digest(types_data, UPSTREAM_TYPES_SHA256, "assets/index.d.ts")

    meta = json.loads(meta_file.read_text(encoding="utf-8"))
    if meta.get("version") != UPSTREAM_VERSION:
        raise SystemExit(f"ERROR: metadata version {meta.get('version')} != {UPSTREAM_VERSION}")
    if meta.get("commit") != UPSTREAM_COMMIT:
        raise SystemExit(f"ERROR: metadata commit {meta.get('commit')} != {UPSTREAM_COMMIT}")
    if meta.get("license") != UPSTREAM_LICENSE:
        raise SystemExit(f"ERROR: metadata license {meta.get('license')} != {UPSTREAM_LICENSE}")
    if meta.get("sha256") != route_sha or meta.get("bytes") != len(route_data):
        raise SystemExit("ERROR: assets/route.umd.js metadata mismatch")
    if meta.get("types_sha256") != types_sha or meta.get("types_bytes") != len(types_data):
        raise SystemExit("ERROR: assets/index.d.ts metadata mismatch")
    if meta.get("bundled_dependencies") != BUNDLED_DEPENDENCIES:
        raise SystemExit("ERROR: bundled_dependencies metadata mismatch")

    print(
        f"OK: {JS_PACKAGE} v{UPSTREAM_VERSION} verified "
        f"(route.umd.js={len(route_data)}B, index.d.ts={len(types_data)}B)"
    )


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=pathlib.Path, help="Local checkout of tightenco/ziggy")
    parser.add_argument(
        "--check",
        action="store_true",
        help="Verify committed assets against pinned digests and metadata",
    )
    args = parser.parse_args()

    if args.check:
        check_assets()
        return 0

    if args.source is not None:
        sync_from_source(args.source)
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
        sync_from_source(tmp / "ziggy")
    finally:
        shutil.rmtree(tmp, ignore_errors=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
