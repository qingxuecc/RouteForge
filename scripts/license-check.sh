#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/.." && pwd)"
go_bin="${GO_BIN:-go}"
python_bin="${PYTHON_BIN:-python3}"
version="${VERSION:-license-check}"
overrides="${LICENSE_OVERRIDES:-$repo_root/packaging/licenses/overrides.json}"

[[ -f "$overrides" && ! -L "$overrides" ]] || { echo "license override file is missing or unsafe" >&2; exit 1; }
tmp_sbom="$(mktemp /tmp/routeforge-license-check.XXXXXX.json)"
trap 'rm -f "$tmp_sbom"' EXIT
"$python_bin" "$script_dir/generate-sbom.py" \
  --output "$tmp_sbom" --version "$version" --go-bin "$go_bin" \
  --overrides "$overrides" --require-licenses
echo "License metadata check passed"
