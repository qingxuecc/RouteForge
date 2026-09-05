#!/usr/bin/env python3
"""Verify signatures, hashes, and SPDX metadata for a RouteForge release."""

from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
import os
import re
import subprocess
import tempfile
from pathlib import Path


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("release_dir", type=Path)
    parser.add_argument("public_key", type=Path)
    parser.add_argument("--gpg-bin", default=os.environ.get("GPG_BIN", "gpg"))
    return parser.parse_args()


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def fingerprints(gpg_bin: str, home: Path) -> set[str]:
    result = subprocess.run([gpg_bin, "--batch", "--homedir", str(home), "--with-colons", "--list-keys"], capture_output=True, text=True, check=True)
    return {line.split(":")[9].upper() for line in result.stdout.splitlines() if line.startswith("fpr:")}


def verify_signature(gpg_bin: str, home: Path, artifact: Path, expected_fingerprint: str) -> None:
    signature = Path(str(artifact) + ".asc")
    if not signature.is_file() or signature.is_symlink():
        raise SystemExit(f"missing detached signature: {signature.name}")
    result = subprocess.run([gpg_bin, "--batch", "--homedir", str(home), "--status-fd", "1", "--verify", str(signature), str(artifact)], capture_output=True, text=True, check=False)
    valid_signer = any(
        line.startswith("[GNUPG:] VALIDSIG ")
        and len(line.split()) > 2
        and line.split()[2].upper() == expected_fingerprint
        for line in result.stdout.splitlines()
    )
    if result.returncode != 0 or "[GNUPG:] GOODSIG " not in result.stdout or not valid_signer:
        raise SystemExit(f"invalid signature: {signature.name}")


def release_file(release_dir: Path, name: str) -> Path:
    relative = Path(name)
    if relative.is_absolute() or ".." in relative.parts or not name:
        raise SystemExit(f"manifest contains unsafe artifact path: {name!r}")
    raw_path = release_dir / relative
    if raw_path.is_symlink():
        raise SystemExit(f"manifest artifact must not be a symlink: {name!r}")
    for parent in raw_path.parents:
        if parent == release_dir:
            break
        if parent.is_symlink():
            raise SystemExit(f"manifest artifact path contains a symlink: {name!r}")
    path = raw_path.resolve()
    try:
        path.relative_to(release_dir)
    except ValueError as error:
        raise SystemExit(f"manifest artifact escapes release directory: {name!r}") from error
    return path


def main() -> int:
    args = parse_args()
    release_dir = args.release_dir.resolve()
    manifest_path = release_dir / "manifest.json"
    if not manifest_path.is_file() or manifest_path.is_symlink():
        raise SystemExit("manifest.json is missing")
    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise SystemExit(f"invalid manifest: {error}") from error
    if manifest.get("formatVersion") != 1 or manifest.get("name") != "routeforge":
        raise SystemExit("unsupported manifest")
    signing_key = str(manifest.get("signingKeyFingerprint", "")).upper()
    if not re.fullmatch(r"[0-9A-F]{40}(?:[0-9A-F]{24})?", signing_key):
        raise SystemExit("manifest does not contain a signing key fingerprint")
    epoch = manifest.get("sourceDateEpoch")
    expected_time = None
    if isinstance(epoch, int) and epoch >= 0:
        expected_time = dt.datetime.fromtimestamp(epoch, dt.timezone.utc).isoformat().replace("+00:00", "Z")
    if expected_time is None or manifest.get("buildTime") != expected_time:
        raise SystemExit("manifest build time does not match sourceDateEpoch")
    artifact_items = manifest.get("artifacts", [])
    if not isinstance(artifact_items, list) or not artifact_items:
        raise SystemExit("manifest must contain artifacts")
    names = [str(item.get("name", "")) for item in artifact_items]
    if len(names) != len(set(names)):
        raise SystemExit("manifest contains duplicate artifact names")
    sbom_names = [name for name in names if name.endswith(".spdx.json")]
    if len(sbom_names) != 1:
        raise SystemExit("manifest must contain exactly one SPDX SBOM")
    if not args.public_key.is_file() or args.public_key.is_symlink():
        raise SystemExit("release public key is missing")
    fingerprint_path = release_dir / "routeforge-release-key.fingerprint"
    if not fingerprint_path.is_file() or fingerprint_path.is_symlink():
        raise SystemExit("release key fingerprint is missing")
    if fingerprint_path.read_text(encoding="utf-8").strip().upper() != signing_key:
        raise SystemExit("release key fingerprint file does not match manifest")

    with tempfile.TemporaryDirectory(prefix="routeforge-verify-") as temp:
        home = Path(temp)
        os.chmod(home, 0o700)
        imported = subprocess.run([args.gpg_bin, "--batch", "--homedir", str(home), "--import", str(args.public_key)], capture_output=True, text=True, check=False)
        if imported.returncode != 0:
            raise SystemExit("could not import release public key")
        if not any(value == signing_key for value in fingerprints(args.gpg_bin, home)):
            raise SystemExit("release public key does not match manifest fingerprint")
        for item in artifact_items:
            name = str(item.get("name", ""))
            path = release_file(release_dir, name)
            if not path.is_file() or path.is_symlink():
                raise SystemExit(f"manifest artifact is missing: {name}")
            if int(item.get("size", -1)) != path.stat().st_size or str(item.get("sha256", "")).lower() != sha256(path):
                raise SystemExit(f"manifest checksum mismatch: {name}")
            verify_signature(args.gpg_bin, home, path, signing_key)
        verify_signature(args.gpg_bin, home, manifest_path, signing_key)

    try:
        sbom = json.loads((release_dir / sbom_names[0]).read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise SystemExit(f"invalid SPDX SBOM: {error}") from error
    if sbom.get("spdxVersion") != "SPDX-2.3" or sbom.get("name") != f"RouteForge {manifest['version']}":
        raise SystemExit("SBOM version or document name does not match manifest")
    if not any(package.get("name") == "routeforge" and package.get("versionInfo") == manifest["version"] for package in sbom.get("packages", [])):
        raise SystemExit("SBOM does not describe the release version")
    print(f"Verified RouteForge {manifest['version']} ({manifest['architecture']})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
