#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/.." && pwd)"

if [[ "${ROUTEFORGE_M35_NAMESPACE:-0}" != "1" ]]; then
  exec unshare --user --map-root-user --net --mount --pid --fork --mount-proc \
    env ROUTEFORGE_M35_NAMESPACE=1 GO_BIN="${GO_BIN:-go}" \
    GOCACHE="${GOCACHE:-/tmp/routeforge-m35-gocache}" \
    GOMODCACHE="${GOMODCACHE:-/tmp/routeforge-m35-gomodcache}" \
    "$0" "$@"
fi

export PATH="/usr/sbin:/usr/bin:/sbin:/bin:$PATH"

required=(dbus-daemon NetworkManager nmcli ip nft dnsmasq sysctl mount)
for executable in "${required[@]}"; do
  if ! command -v "$executable" >/dev/null 2>&1; then
    echo "Network transaction integration dependency is missing: $executable" >&2
    exit 1
  fi
done

go_bin="${GO_BIN:-go}"
if ! command -v "$go_bin" >/dev/null 2>&1; then
  echo "Go compiler not found: $go_bin" >&2
  exit 1
fi

sandbox_root="$(mktemp -d /tmp/routeforge-m35-XXXXXX)"
connections_source="$sandbox_root/connections"
nm_config_dir="$sandbox_root/nm-conf.d"
nm_system_config_dir="$sandbox_root/nm-system-conf.d"
nm_pid=""
dbus_pid=""
connections_mounted=0

cleanup() {
  if [[ -n "$nm_pid" ]]; then
    kill "$nm_pid" 2>/dev/null || true
    wait "$nm_pid" 2>/dev/null || true
  fi
  if [[ -n "$dbus_pid" ]]; then
    kill "$dbus_pid" 2>/dev/null || true
    wait "$dbus_pid" 2>/dev/null || true
  fi
  if [[ "$connections_mounted" == "1" ]]; then
    umount /etc/NetworkManager/system-connections 2>/dev/null || true
  fi
  if [[ -d "$sandbox_root" ]]; then
    find "$sandbox_root" -mindepth 1 -delete
    rmdir "$sandbox_root"
  fi
}
trap cleanup EXIT

mount --make-rprivate /
mkdir -p "$connections_source" "$nm_config_dir" "$nm_system_config_dir"
chmod 700 "$connections_source"
mount --bind "$connections_source" /etc/NetworkManager/system-connections
connections_mounted=1

printf '%s\n' \
  '[main]' \
  'plugins=keyfile' \
  'dhcp=internal' \
  'dns=none' \
  'rc-manager=unmanaged' \
  'no-auto-default=*' \
  '' \
  '[connectivity]' \
  'enabled=false' \
  '' \
  '[keyfile]' \
  'unmanaged-devices=interface-name:wan-peer;interface-name:lan-client' \
  >"$sandbox_root/NetworkManager.conf"

ip link set lo up
ip link add wan0 type veth peer name wan-peer
ip link set wan0 address 02:00:00:00:00:01
ip link set wan-peer address 02:00:00:00:01:01
ip address add 192.0.2.1/24 dev wan-peer
ip link set wan-peer up
ip link add lan0 type veth peer name lan-client
ip link set lan0 address 02:00:00:00:00:02
ip link set lan-client address 02:00:00:00:01:02
ip address add 10.10.1.2/24 dev lan-client
ip link set lan-client up
sysctl -q -w net.ipv4.ip_forward=0

dbus-daemon --session --address="unix:path=$sandbox_root/dbus.sock" --nofork --nopidfile \
  >"$sandbox_root/dbus.log" 2>&1 &
dbus_pid=$!
export DBUS_SYSTEM_BUS_ADDRESS="unix:path=$sandbox_root/dbus.sock"

NetworkManager --no-daemon \
  --config="$sandbox_root/NetworkManager.conf" \
  --config-dir="$nm_config_dir" \
  --system-config-dir="$nm_system_config_dir" \
  --intern-config="$sandbox_root/NetworkManager-intern.conf" \
  --state-file="$sandbox_root/NetworkManager.state" \
  --pid-file="$sandbox_root/NetworkManager.pid" \
  --log-level=WARN >"$sandbox_root/NetworkManager.log" 2>&1 &
nm_pid=$!

nm_ready=0
for _ in $(seq 1 100); do
  if nmcli general status >/dev/null 2>&1; then
    nm_ready=1
    break
  fi
  if ! kill -0 "$nm_pid" 2>/dev/null; then
    break
  fi
  sleep 0.05
done
if [[ "$nm_ready" != "1" ]]; then
  echo "NetworkManager failed to become ready" >&2
  sed -n '1,200p' "$sandbox_root/NetworkManager.log" >&2
  exit 1
fi

export ROUTEFORGE_M35_INTEGRATION=1
export ROUTEFORGE_M35_ROOT="$sandbox_root"
export ROUTEFORGE_M35_CONNECTIONS=/etc/NetworkManager/system-connections

cd "$repo_root"
"$go_bin" test -tags=m35integration -count=1 -v ./test/integration
