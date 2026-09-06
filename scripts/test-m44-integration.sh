#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/.." && pwd)"
export PATH="/usr/sbin:/usr/bin:/sbin:/bin:$PATH"

if [[ "${1:-}" == "--namespace" ]]; then
  if [[ "$(id -u)" != "0" || "$(readlink /proc/self/ns/net)" == "${ROUTEFORGE_M44_PARENT_NETNS:-}" || -z "${ROUTEFORGE_M44_PARENT_NETNS:-}" ]]; then
    echo "The network integration suite must run in a fresh root network/mount/PID namespace" >&2
    exit 1
  fi
  mount --make-rprivate /
  # Docker/containerd must not see the host runtime sockets or netns mounts.
  mount -t tmpfs -o mode=755 tmpfs /run
  ip link set lo up
  sysctl -q -w net.ipv4.ip_forward=1
  exec "$2/m44.test" -test.v -test.timeout=5m
fi

for executable in docker dockerd containerd runc ip nft iptables-save nsenter unshare mount sudo sysctl; do
  command -v "$executable" >/dev/null || { echo "Network integration dependency missing: $executable" >&2; exit 1; }
done
go_bin="${GO_BIN:-go}"
build_dir="$(mktemp -d /tmp/routeforge-m44-build.XXXXXX)"
cleanup() { find "$build_dir" -mindepth 1 -delete; rmdir "$build_dir"; }
trap cleanup EXIT
cd "$repo_root"
CGO_ENABLED=0 "$go_bin" build -o "$build_dir/netprobe" ./test/fixtures/netprobe
"$go_bin" test -c -tags=m44integration -o "$build_dir/m44.test" ./test/integration
for backend in iptables nftables; do
  sudo -n unshare --mount --net --pid --fork --mount-proc --kill-child \
    env ROUTEFORGE_M44_INTEGRATION=1 ROUTEFORGE_M44_NETPROBE="$build_dir/netprobe" \
    ROUTEFORGE_M44_BACKEND="$backend" ROUTEFORGE_M44_PARENT_NETNS="$(readlink /proc/self/ns/net)" \
    "$0" --namespace "$build_dir"
done
