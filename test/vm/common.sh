# Sourced only by the repository's disposable-VM lifecycle entry point.
lab=/var/lib/routeforge-m53-lab
database=/var/lib/routeforge/routeforge.db
token=/etc/routeforge/admin.token
configuration=/etc/default/routeforge

die() { echo "$*" >&2; exit 1; }

require_disposable_vm() {
  [[ "$(id -u)" == 0 ]] || die "VM lifecycle tests require root inside a disposable VM; never run on the development host."
  [[ "$(cat /proc/1/comm)" == systemd ]] || die "systemd must be PID 1."
  case "$(systemd-detect-virt --vm 2>/dev/null)" in
    kvm|qemu|vmware|microsoft|oracle|parallels|xen) ;;
    *) die "A recognized full virtual machine is required; containers are not accepted." ;;
  esac
  local marker=/etc/routeforge-m53-disposable
  [[ -f "$marker" && ! -L "$marker" ]] || die "Missing explicit disposable-VM consent marker."
  [[ "$(stat -c '%u:%a' "$marker")" == 0:600 ]] || die "Consent marker must be root-owned mode 0600."
  [[ "$(cat "$marker")" == 'RouteForge M5.3 disposable VM; allow package install, service lifecycle and purge.' ]] || die "Invalid disposable-VM consent marker."
  grep -Eq '^ID=("debian"|debian)$' /etc/os-release || die "Debian is required."
  grep -Eq '^VERSION_ID=("13"|13)$' /etc/os-release || die "Debian 13 is required."
  for tool in dpkg dpkg-deb systemctl curl sha256sum timeout; do command -v "$tool" >/dev/null || die "Missing $tool"; done
  [[ -f "$old_package" && -f "$new_package" ]] || die "Both trusted local packages are required."
  for package in "$old_package" "$new_package"; do
    [[ "$(dpkg-deb -f "$package" Package)" == routeforge ]] || die "Unexpected package name."
    [[ "$(dpkg-deb -f "$package" Architecture)" == "$(dpkg --print-architecture)" ]] || die "Wrong package architecture."
  done
  old_version="$(dpkg-deb -f "$old_package" Version)"
  new_version="$(dpkg-deb -f "$new_package" Version)"
  dpkg --compare-versions "$new_version" gt "$old_version" || die "Second package must have a newer version."
}

service_action() { timeout 45s systemctl "$@" routeforge.service; }
require_stopped() {
  [[ "$(systemctl is-active routeforge.service || true)" == inactive ]] || die "RouteForge was unexpectedly started or failed."
}
require_version() { [[ "$(/usr/bin/routeforged -version)" == "routeforged $1" ]] || die "Unexpected installed binary version."; }

probe_web() {
  local ready=0
  for ((attempt=0; attempt<30; attempt++)); do
    if curl --silent --fail --max-time 1 http://127.0.0.1:8080/ -o "$lab/index.html"; then ready=1; break; fi
    sleep 1
  done
  [[ "$ready" == 1 ]] || die "Embedded Web did not become ready."
  grep -q 'id="app"' "$lab/index.html" || die "Missing embedded Web application."
  [[ "$(curl --silent --output /dev/null --write-out '%{http_code}' --max-time 3 http://127.0.0.1:8080/api/v1/status)" == 401 ]] || die "Unauthenticated API did not reject the request."
  service_action is-active --quiet
}

install_package() { timeout 90s dpkg --force-confold --install "$1"; }
expect_rejected() {
  local reason="$1"
  shift
  if timeout 90s dpkg --force-confold "$@" > "$lab/rejected.log" 2>&1; then die "Unsafe package operation unexpectedly succeeded."; fi
  grep -Eq "$reason" "$lab/rejected.log" || die "Package operation failed for an unexpected reason; inspect rejected.log."
}

record_environment() {
  {
    cat /etc/os-release
    uname -srvmo
    systemd --version
    dpkg-query -W -f='${Package} ${Version} ${Architecture}\n' systemd network-manager nftables dnsmasq iproute2
  } > "$lab/environment.txt"
}

verify_backups() {
  local backups=(/var/lib/routeforge/backups/before-upgrade-*.db)
  [[ -f "${backups[0]}" ]] || die "No safety backups were produced."
  for backup in "${backups[@]}"; do
    /usr/bin/routeforged maintenance verify -backup "$backup"
  done
}
