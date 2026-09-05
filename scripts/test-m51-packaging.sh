#!/usr/bin/env bash
set -Eeuo pipefail
export PATH="/usr/sbin:/usr/bin:/sbin:/bin:$PATH"

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/.." && pwd)"
if [[ "$(id -u)" == 0 ]]; then echo "Run packaging tests as an unprivileged user, not root" >&2; exit 1; fi
for tool in dpkg dpkg-deb systemd-analyze; do command -v "$tool" >/dev/null || { echo "Missing $tool" >&2; exit 1; }; done
go_bin="${GO_BIN:-go}"
test_dir="$(mktemp -d /tmp/routeforge-m51-build.XXXXXX)"
cleanup() { find "$test_dir" -mindepth 1 -delete; rmdir "$test_dir"; }
trap cleanup EXIT
cd "$repo_root"
arch="$("$go_bin" env GOHOSTARCH)"
for version in 0.5.0~test1 0.5.0~test2; do
  VERSION="$version" GOARCH="$arch" OUTPUT_DIR="$test_dir" "$script_dir/build-deb.sh"
done
ROUTEFORGE_M51_PACKAGES="$test_dir" ROUTEFORGE_M51_ARCH="$arch" \
  "$go_bin" test -tags=m51packaging -count=1 -v ./test/packaging
