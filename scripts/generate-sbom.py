#!/usr/bin/env python3
"""Generate a deterministic SPDX 2.3 JSON document for a RouteForge release."""

from __future__ import annotations

import argparse
import base64
import datetime as dt
import hashlib
import json
import os
import subprocess
import sys
from pathlib import Path
from urllib.parse import quote


LICENSE_FILES = ("license", "copying", "notice")


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--version", required=True)
    parser.add_argument("--repo-root", type=Path, default=Path(__file__).resolve().parents[1])
    parser.add_argument("--go-bin", default=os.environ.get("GO_BIN", "go"))
    parser.add_argument("--revision", default="")
    parser.add_argument("--source-date-epoch", type=int, default=0)
    parser.add_argument("--artifact", action="append", type=Path, default=[])
    parser.add_argument("--artifact-root", type=Path)
    parser.add_argument("--overrides", type=Path)
    parser.add_argument("--notices-output", type=Path)
    parser.add_argument("--require-licenses", action="store_true")
    return parser.parse_args()


def run_go_modules(go_bin: str, repo_root: Path) -> list[dict]:
    result = subprocess.run(
        [go_bin, "list", "-m", "-json", "all"],
        cwd=repo_root,
        check=False,
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        raise RuntimeError("go list -m -json all failed:\n" + result.stderr.strip())
    decoder = json.JSONDecoder()
    modules: list[dict] = []
    offset = 0
    while offset < len(result.stdout):
        while offset < len(result.stdout) and result.stdout[offset].isspace():
            offset += 1
        if offset >= len(result.stdout):
            break
        value, end = decoder.raw_decode(result.stdout, offset)
        modules.append(value)
        offset = end
    return modules


def go_module_sums(repo_root: Path) -> dict[tuple[str, str], list[tuple[str, str]]]:
    """Read stable Go module and go.mod sums from the checked-in go.sum."""
    values: dict[tuple[str, str], set[tuple[str, str]]] = {}
    try:
        lines = (repo_root / "go.sum").read_text(encoding="utf-8").splitlines()
    except OSError:
        return {}
    for line in lines:
        fields = line.split()
        if len(fields) != 3 or not fields[2].startswith("h1:"):
            continue
        module, version = fields[0], fields[1]
        kind = "go-mod-sum" if version.endswith("/go.mod") else "go-module-sum"
        version = version.removesuffix("/go.mod")
        values.setdefault((module, version), set()).add((kind, fields[2]))
    return {key: sorted(items) for key, items in values.items()}


def normalize_license(value: object) -> str:
    if isinstance(value, dict):
        value = value.get("type") or value.get("name")
    if isinstance(value, list):
        value = " OR ".join(str(item) for item in value)
    if not isinstance(value, str):
        return "NOASSERTION"
    value = value.strip()
    aliases = {
        "Apache License 2.0": "Apache-2.0",
        "Apache 2.0": "Apache-2.0",
        "MIT License": "MIT",
        "BSD 2-Clause License": "BSD-2-Clause",
        "BSD 3-Clause License": "BSD-3-Clause",
        "MPL 2.0": "MPL-2.0",
    }
    return aliases.get(value, value or "NOASSERTION")


def override_present(overrides: dict[str, str], *keys: str) -> bool:
    return any(key in overrides for key in keys)


def license_from_text(path: Path) -> str:
    try:
        text = path.read_text(encoding="utf-8", errors="ignore")
    except OSError:
        return "NOASSERTION"
    if "Apache License" in text and "Version 2.0" in text:
        return "Apache-2.0"
    if "Redistribution and use in source and binary forms" in text:
        if "Neither the name" in text or "may be used to endorse" in text:
            return "BSD-3-Clause"
        return "BSD-2-Clause"
    if "MIT License" in text or "Permission is hereby granted, free of charge" in text:
        return "MIT"
    if "Mozilla Public License" in text and "2.0" in text:
        return "MPL-2.0"
    if "ISC License" in text:
        return "ISC"
    return "NOASSERTION"


def module_license(module: dict, overrides: dict[str, str]) -> str:
    path = str(module.get("Path", ""))
    version = str(module.get("Version", ""))
    for key in (f"go:{path}@{version}", f"go:{path}", path):
        if key in overrides:
            return normalize_license(overrides[key])
    directory = Path(module["Dir"]) if module.get("Dir") else None
    if directory:
        try:
            candidates = sorted(
                candidate for candidate in directory.iterdir()
                if candidate.is_file() and candidate.name.lower().startswith(LICENSE_FILES)
            )
        except OSError:
            candidates = []
        for candidate in candidates:
            detected = license_from_text(candidate)
            if detected != "NOASSERTION":
                return detected
    return "NOASSERTION"


def npm_license(package: dict, package_path: Path, name: str, version: str, overrides: dict[str, str]) -> str:
    for key in (f"npm:{name}@{version}", f"npm:{name}", name):
        if key in overrides:
            return normalize_license(overrides[key])
    value = package.get("license")
    if value:
        return normalize_license(value)
    manifest = package_path / "package.json"
    try:
        value = json.loads(manifest.read_text(encoding="utf-8")).get("license")
    except (OSError, ValueError):
        value = None
    return normalize_license(value)


def spdx_id(prefix: str, name: str, version: str) -> str:
    digest = hashlib.sha256(f"{prefix}:{name}@{version}".encode()).hexdigest()[:20]
    return f"SPDXRef-{prefix}-{digest}"


def purl(kind: str, name: str, version: str) -> str:
    if kind == "npm":
        encoded_name = quote(name, safe="@/")
        encoded_version = quote(version, safe=".+-_")
        return f"pkg:npm/{encoded_name}@{encoded_version}"
    encoded_name = quote(name, safe="/._-")
    encoded_version = quote(version, safe=".+-_")
    return f"pkg:golang/{encoded_name}@{encoded_version}"


def package_record(spdx: str, name: str, version: str, license_value: str, location: str, reference: str | None = None) -> dict:
    record = {
        "SPDXID": spdx,
        "name": name,
        "versionInfo": version or "NOASSERTION",
        "downloadLocation": location,
        "filesAnalyzed": False,
        "licenseConcluded": license_value,
        "licenseDeclared": license_value,
    }
    if reference:
        record["externalRefs"] = [{"referenceCategory": "PACKAGE-MANAGER", "referenceType": "purl", "referenceLocator": reference}]
    return record


def add_external_ref(record: dict, category: str, reference_type: str, locator: str) -> None:
    refs = record.setdefault("externalRefs", [])
    refs.append({"referenceCategory": category, "referenceType": reference_type, "referenceLocator": locator})
    refs.sort(key=lambda item: (item["referenceType"], item["referenceLocator"]))


def artifact_record(path: Path, root: Path) -> dict:
    digest = hashlib.sha256(path.read_bytes()).hexdigest()
    relative = path.relative_to(root).as_posix()
    spdx = spdx_id("Artifact", relative, digest)
    return {
        "SPDXID": spdx,
        "name": relative,
        "versionInfo": "NOASSERTION",
        "downloadLocation": "NOASSERTION",
        "filesAnalyzed": False,
        "licenseConcluded": "NOASSERTION",
        "licenseDeclared": "NOASSERTION",
        "checksums": [{"algorithm": "SHA256", "checksumValue": digest}],
    }


def write_notices(path: Path, packages: list[dict], overrides: dict[str, str]) -> None:
    lines = [
        "# Third-Party Notices",
        "",
        "This file is generated from the locked Go and npm dependency metadata.",
        "The accompanying SPDX 2.3 document is the machine-readable inventory.",
        "",
        "| Package | Version | License | Source |",
        "| --- | --- | --- | --- |",
    ]
    for package in packages:
        if package["name"] in {"routeforge", "routeforge-web"}:
            continue
        source = package.get("downloadLocation", "NOASSERTION")
        lines.append(f"| `{package['name']}` | `{package['versionInfo']}` | `{package['licenseDeclared']}` | {source} |")
    if overrides:
        lines += ["", "License overrides are maintained in `packaging/licenses/overrides.json` and are reviewed before release."]
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("\n".join(lines) + "\n", encoding="utf-8")


def main() -> int:
    args = parse_args()
    repo_root = args.repo_root.resolve()
    overrides_path = args.overrides or repo_root / "packaging/licenses/overrides.json"
    try:
        overrides = json.loads(overrides_path.read_text(encoding="utf-8")) if overrides_path.is_file() else {}
        if not isinstance(overrides, dict):
            raise ValueError("license overrides must be a JSON object")
        modules = run_go_modules(args.go_bin, repo_root)
        module_sums = go_module_sums(repo_root)
        lock = json.loads((repo_root / "web/package-lock.json").read_text(encoding="utf-8"))
    except (OSError, ValueError, RuntimeError) as error:
        print(f"SBOM generation failed: {error}", file=sys.stderr)
        return 1

    packages: list[dict] = []
    package_ids: list[str] = []
    root_id = spdx_id("Package", "routeforge", args.version)
    packages.append(package_record(root_id, "routeforge", args.version, "Apache-2.0", "NOASSERTION"))
    package_ids.append(root_id)

    for module in modules:
        name = module.get("Path", "")
        if name == "routeforge":
            continue
        version = module.get("Version", "")
        license_value = module_license(module, overrides)
        override_keys = (f"go:{name}@{version}", f"go:{name}", name)
        if args.require_licenses and license_value == "NOASSERTION" and not override_present(overrides, *override_keys):
            print(f"Missing reviewed license for Go module {name}@{version}", file=sys.stderr)
            return 1
        identifier = spdx_id("Go", name, version)
        record = package_record(identifier, name, version, license_value, f"https://proxy.golang.org/{name}/@v/{version}.zip", purl("go", name, version))
        for sum_kind, sum_value in module_sums.get((name, version), []):
            add_external_ref(record, "OTHER", sum_kind, sum_value)
        packages.append(record)
        package_ids.append(identifier)

    lock_packages = lock.get("packages", {})
    web_root = repo_root / "web"
    web_root_meta = lock_packages.get("", {})
    web_name = web_root_meta.get("name", "routeforge-web")
    web_version = web_root_meta.get("version", "0.1.0")
    web_id = spdx_id("Package", web_name, web_version)
    packages.append(package_record(web_id, web_name, web_version, "Apache-2.0", "NOASSERTION", purl("npm", web_name, web_version)))
    package_ids.append(web_id)
    npm_package_ids: set[str] = set()
    for key, package in lock_packages.items():
        if not key or not key.startswith("node_modules/"):
            continue
        name = package.get("name") or key.rsplit("node_modules/", 1)[-1]
        version = str(package.get("version", ""))
        package_path = web_root / key
        license_value = npm_license(package, package_path, name, version, overrides)
        override_keys = (f"npm:{name}@{version}", f"npm:{name}", name)
        if args.require_licenses and license_value == "NOASSERTION" and not override_present(overrides, *override_keys):
            print(f"Missing reviewed license for npm package {name}@{version}", file=sys.stderr)
            return 1
        identifier = spdx_id("Npm", name, version)
        # package-lock records physical installation paths. The same logical
        # package/version can occur at multiple nested paths, while SPDX IDs
        # and package URLs identify the logical package. Describe it once.
        if identifier in npm_package_ids:
            continue
        npm_package_ids.add(identifier)
        location = package.get("resolved", "NOASSERTION")
        record = package_record(identifier, name, version, license_value, location, purl("npm", name, version))
        integrity = package.get("integrity", "")
        if integrity.startswith("sha512-"):
            try:
                checksum = base64.b64decode(integrity.removeprefix("sha512-")).hex()
                record["checksums"] = [{"algorithm": "SHA512", "checksumValue": checksum}]
            except (ValueError, OSError):
                pass
        packages.append(record)
        package_ids.append(identifier)

    artifact_paths = [path.resolve() for path in args.artifact]
    artifact_root = (args.artifact_root or args.output.parent).resolve()
    for path in artifact_paths:
        if not path.is_file() or path.is_symlink():
            print(f"SBOM artifact must be a regular file: {path}", file=sys.stderr)
            return 1
        try:
            path.relative_to(artifact_root)
        except ValueError:
            print(f"SBOM artifact is outside artifact root {artifact_root}: {path}", file=sys.stderr)
            return 1
        packages.append(artifact_record(path, artifact_root))
        package_ids.append(packages[-1]["SPDXID"])

    epoch = args.source_date_epoch or 0
    timestamp = dt.datetime.fromtimestamp(epoch, dt.timezone.utc).isoformat().replace("+00:00", "Z")
    packages.sort(key=lambda item: (item["name"], item.get("versionInfo", ""), item["SPDXID"]))
    if len({item["SPDXID"] for item in packages}) != len(packages):
        print("Generated SPDX package identifiers are not unique", file=sys.stderr)
        return 1
    relationships = [{"spdxElementId": "SPDXRef-DOCUMENT", "relationshipType": "DESCRIBES", "relatedSpdxElement": item} for item in sorted(set(package_ids))]
    document = {
        "spdxVersion": "SPDX-2.3",
        "dataLicense": "CC0-1.0",
        "SPDXID": "SPDXRef-DOCUMENT",
        "name": f"RouteForge {args.version}",
        "documentNamespace": f"https://github.com/qingxuecc/RouteForge/spdx/{args.version}",
        "creationInfo": {"created": timestamp, "creators": ["Tool: RouteForge SBOM generator"]},
        "packages": packages,
        "relationships": relationships,
    }
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(document, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    if args.notices_output:
        write_notices(args.notices_output, packages, overrides)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
