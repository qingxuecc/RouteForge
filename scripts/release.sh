#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/.." && pwd)"
go_bin="${GO_BIN:-go}"
npm_bin="${NPM_BIN:-npm}"
gpg_bin="${GPG_BIN:-gpg}"
python_bin="${PYTHON_BIN:-python3}"
version="${VERSION:-0.5.0~beta1}"
target_arch="${GOARCH:-$("$go_bin" env GOARCH)}"
source_date_epoch="${SOURCE_DATE_EPOCH:-$(git -C "$repo_root" log -1 --format=%ct 2>/dev/null || date +%s)}"
signing_key="${ROUTEFORGE_SIGNING_KEY:-${GPG_KEY_FINGERPRINT:-}}"
output_dir="${OUTPUT_DIR:-$repo_root/release/$version/$target_arch}"

case "$target_arch" in
  amd64|arm64) ;;
  *) echo "release supports amd64 and arm64" >&2; exit 1 ;;
esac
if [[ ! "$version" =~ ^[0-9][A-Za-z0-9.+~-]*$ ]]; then echo "Invalid release VERSION" >&2; exit 1; fi
if [[ ! "$source_date_epoch" =~ ^[0-9]+$ ]]; then echo "SOURCE_DATE_EPOCH must be a non-negative integer" >&2; exit 1; fi
if [[ ! "$signing_key" =~ ^[0-9A-Fa-f]{40}([0-9A-Fa-f]{24})?$ ]]; then
  echo "ROUTEFORGE_SIGNING_KEY must be a full GPG fingerprint" >&2
  exit 1
fi
for tool in "$go_bin" "$npm_bin" "$gpg_bin" "$python_bin" git sha256sum; do
  command -v "$tool" >/dev/null 2>&1 || { echo "Missing release tool: $tool" >&2; exit 1; }
done

npm_path="$(command -v "$npm_bin")"
export PATH="$(dirname -- "$npm_path"):$PATH"
if ! "$gpg_bin" --batch --with-colons --list-secret-keys "$signing_key" >/dev/null 2>&1; then
  echo "Configured GPG signing key is not available in the injected keyring" >&2
  exit 1
fi
signing_fingerprint="$("$gpg_bin" --batch --with-colons --list-secret-keys "$signing_key" | awk -F: '$1 == "fpr" { print toupper($10); exit }')"
if [[ ! "$signing_fingerprint" =~ ^[0-9A-F]{40}([0-9A-F]{24})?$ ]]; then
  echo "Unable to resolve a full fingerprint for the configured GPG signing key" >&2
  exit 1
fi

if [[ "$output_dir" != /* ]]; then output_dir="$repo_root/$output_dir"; fi
if [[ -L "$output_dir" ]]; then echo "Refusing symlink release directory: $output_dir" >&2; exit 1; fi
mkdir -p "$output_dir"
if [[ -n "$(find "$output_dir" -mindepth 1 -maxdepth 1 -print -quit)" ]]; then
  echo "Release output directory must be empty: $output_dir" >&2
  exit 1
fi
output_dir="$(cd -- "$output_dir" && pwd)"

export SOURCE_DATE_EPOCH="$source_date_epoch"
VERSION="$version" GOOS=linux GOARCH="$target_arch" OUTPUT_DIR="$output_dir" SOURCE_DATE_EPOCH="$source_date_epoch" "$script_dir/build.sh"

binary="$output_dir/routeforged"
archive="$output_dir/routeforge-linux-$target_arch.tar.gz"
checksum="$output_dir/routeforge-linux-$target_arch.sha256"
package="$output_dir/routeforge_"$version"_"$target_arch".deb"
package_checksum="$package.sha256"
notices="$output_dir/THIRD_PARTY_NOTICES.generated.md"
sbom="$output_dir/routeforge-$version-$target_arch.spdx.json"
manifest="$output_dir/manifest.json"

"$python_bin" "$script_dir/generate-sbom.py" \
  --output "$sbom" --artifact-root "$output_dir" --version "$version" --go-bin "$go_bin" \
  --revision "$(git -C "$repo_root" rev-parse HEAD)" --source-date-epoch "$source_date_epoch" \
  --artifact "$binary" --artifact "$archive" --artifact "$checksum" \
  --notices-output "$notices" --require-licenses

VERSION="$version" GOOS=linux GOARCH="$target_arch" OUTPUT_DIR="$output_dir" SOURCE_DATE_EPOCH="$source_date_epoch" \
  THIRD_PARTY_NOTICES_FILE="$notices" PACKAGE_CHANNEL="Beta release assembly" "$script_dir/build-deb.sh"

"$python_bin" "$script_dir/generate-sbom.py" \
  --output "$sbom" --artifact-root "$output_dir" --version "$version" --go-bin "$go_bin" \
  --revision "$(git -C "$repo_root" rev-parse HEAD)" --source-date-epoch "$source_date_epoch" \
  --artifact "$binary" --artifact "$archive" --artifact "$checksum" \
  --artifact "$package" --artifact "$package_checksum" --artifact "$notices" \
  --notices-output "$notices" --require-licenses

artifacts=("$binary" "$archive" "$checksum" "$package" "$package_checksum" "$sbom" "$notices")
manifest_args=()
for artifact in "${artifacts[@]}"; do manifest_args+=(--artifact "$artifact"); done
"$python_bin" "$script_dir/create-manifest.py" \
  --output "$manifest" --artifact-root "$output_dir" --version "$version" --architecture "$target_arch" \
  --revision "$(git -C "$repo_root" rev-parse HEAD)" --source-date-epoch "$source_date_epoch" \
  --signing-key-fingerprint "$signing_fingerprint" --go-version "$("$go_bin" version)" \
  --node-version "$(node --version)" --npm-version "$("$npm_bin" --version)" \
  "${manifest_args[@]}"

for artifact in "${artifacts[@]}" "$manifest"; do
  "$gpg_bin" --batch --yes --armor --detach-sign --local-user "$signing_fingerprint" --output "$artifact.asc" "$artifact"
done
"$gpg_bin" --batch --armor --export "$signing_fingerprint" > "$output_dir/routeforge-release-key.asc"
printf '%s\n' "$signing_fingerprint" > "$output_dir/routeforge-release-key.fingerprint"
find "$output_dir" -maxdepth 1 -type f -print0 | xargs -0 -r touch --date="@$source_date_epoch"

"$script_dir/verify-release.sh" "$output_dir" "$output_dir/routeforge-release-key.asc" "$gpg_bin"
RELEASE_MODE=1 ROUTEFORGE_RELEASE_DIR="$output_dir" GO_BIN="$go_bin" NPM_BIN="$npm_bin" GPG_BIN="$gpg_bin" \
  "$script_dir/security-check.sh"

echo "Release verified: $output_dir"
