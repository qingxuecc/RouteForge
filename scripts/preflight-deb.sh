#!/usr/bin/env bash
# Inspect a trusted local package without installing it or running maintscripts.
set -Eeuo pipefail
export PATH="/usr/sbin:/usr/bin:/sbin:/bin:$PATH"
if [[ $# -lt 1 ]]; then echo "Usage: $0 trusted-package.deb [-json] [-timeout 30s]" >&2; exit 1; fi
package="$(realpath -e -- "$1")"
shift
[[ -f "$package" ]] || { echo "Package must be a regular file" >&2; exit 1; }
[[ "$(dpkg-deb --field "$package" Package)" == routeforge ]] || { echo "Not a RouteForge package" >&2; exit 1; }
[[ "$(dpkg-deb --field "$package" Architecture)" == "$(dpkg --print-architecture)" ]] || { echo "Package architecture does not match this host" >&2; exit 1; }
stage="$(mktemp -d /tmp/routeforge-preflight.XXXXXX)"
cleanup() { find "$stage" -mindepth 1 -delete; rmdir "$stage"; }
trap cleanup EXIT
dpkg-deb --extract "$package" "$stage"
binary="$stage/usr/bin/routeforged"
[[ -f "$binary" && ! -L "$binary" && -x "$binary" ]] || { echo "Invalid package binary" >&2; exit 1; }
"$binary" preflight "$@"
