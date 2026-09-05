#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/.." && pwd)"
web_dir="$repo_root/web"
embed_dir="$repo_root/internal/webui/dist"
output_dir="${OUTPUT_DIR:-$repo_root/build}"
go_bin="${GO_BIN:-go}"
npm_bin="${NPM_BIN:-npm}"
stage_dir=""
version="${VERSION:-dev}"
source_date_epoch="${SOURCE_DATE_EPOCH:-$(git -C "$repo_root" log -1 --format=%ct 2>/dev/null || date +%s)}"
if [[ ! "$version" =~ ^[A-Za-z0-9.+~-]+$ ]]; then
  echo "VERSION must contain only letters, digits, dots, +, ~ or -" >&2
  exit 1
fi
if [[ ! "$source_date_epoch" =~ ^[0-9]+$ ]]; then
  echo "SOURCE_DATE_EPOCH must be a non-negative integer" >&2
  exit 1
fi
export SOURCE_DATE_EPOCH="$source_date_epoch"

cleanup() {
  if [[ -d "$embed_dir" ]]; then
    find "$embed_dir" -mindepth 1 -delete
    rmdir "$embed_dir"
  fi
  if [[ -n "$stage_dir" && -d "$stage_dir" ]]; then
    find "$stage_dir" -mindepth 1 -delete
    rmdir "$stage_dir"
  fi
}
trap cleanup EXIT

if ! command -v "$go_bin" >/dev/null 2>&1; then
  echo "Go compiler not found: $go_bin (set GO_BIN or PATH)" >&2
  exit 1
fi
if ! command -v "$npm_bin" >/dev/null 2>&1; then
  echo "npm not found: $npm_bin (set NPM_BIN or PATH)" >&2
  exit 1
fi

export PATH="$(dirname -- "$(command -v "$npm_bin")"):$PATH"

if [[ "${SKIP_NPM_CI:-0}" != "1" ]]; then
  (cd "$web_dir" && "$npm_bin" ci)
fi
(cd "$web_dir" && "$npm_bin" run build)

mkdir -p "$embed_dir" "$output_dir"
cp -a "$web_dir/dist/." "$embed_dir/"

target_os="${GOOS:-$("$go_bin" env GOOS)}"
target_arch="${GOARCH:-$("$go_bin" env GOARCH)}"
binary_name="routeforged"
if [[ "$target_os" == "windows" ]]; then
  binary_name+=".exe"
fi
binary_path="$output_dir/$binary_name"

(cd "$repo_root" && CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" "$go_bin" build -tags webui -buildvcs=false -trimpath -ldflags "${LDFLAGS:--s -w} -buildid= -X main.version=$version" -o "$binary_path" ./cmd/routeforged)

stage_dir="$(mktemp -d)"
cp "$binary_path" "$stage_dir/$binary_name"
archive_path="$output_dir/routeforge-$target_os-$target_arch.tar.gz"
tar --sort=name --mtime="@$source_date_epoch" --owner=0 --group=0 --numeric-owner -czf "$archive_path" -C "$stage_dir" "$binary_name"

checksum_path="$output_dir/routeforge-$target_os-$target_arch.sha256"
(cd "$output_dir" && sha256sum "$binary_name" "$(basename -- "$archive_path")" > "$checksum_path")

echo "Built $binary_path"
echo "Packed $archive_path"
echo "Checksums $checksum_path"
