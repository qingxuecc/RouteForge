#!/usr/bin/env python3
"""Create a deterministic manifest for release artifacts."""

from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
from pathlib import Path


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--artifact-root", required=True, type=Path)
    parser.add_argument("--artifact", action="append", required=True, type=Path)
    parser.add_argument("--version", required=True)
    parser.add_argument("--architecture", required=True)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--source-date-epoch", required=True, type=int)
    parser.add_argument("--signing-key-fingerprint", required=True)
    parser.add_argument("--go-version", default="")
    parser.add_argument("--node-version", default="")
    parser.add_argument("--npm-version", default="")
    return parser.parse_args()


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def main() -> int:
    args = parse_args()
    root = args.artifact_root.resolve()
    artifacts: list[dict[str, object]] = []
    for raw_path in args.artifact:
        path = raw_path.resolve()
        if not path.is_file() or path.is_symlink():
            raise SystemExit(f"manifest artifact must be a regular file: {path}")
        try:
            name = path.relative_to(root).as_posix()
        except ValueError as error:
            raise SystemExit(f"manifest artifact is outside artifact root: {path}") from error
        artifacts.append({"name": name, "size": path.stat().st_size, "sha256": sha256(path)})
    artifacts.sort(key=lambda item: str(item["name"]))
    manifest = {
        "formatVersion": 1,
        "name": "routeforge",
        "version": args.version,
        "architecture": args.architecture,
        "gitRevision": args.revision,
        "sourceDateEpoch": args.source_date_epoch,
        "buildTime": dt.datetime.fromtimestamp(args.source_date_epoch, dt.timezone.utc).isoformat().replace("+00:00", "Z"),
        "signingKeyFingerprint": args.signing_key_fingerprint.upper(),
        "toolchain": {"go": args.go_version, "node": args.node_version, "npm": args.npm_version},
        "artifacts": artifacts,
    }
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
