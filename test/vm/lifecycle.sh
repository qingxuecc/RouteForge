#!/usr/bin/env bash
# MUTATING guest-only test. See packaging/VM_VALIDATION.md before running.
set -Eeuo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
[[ $# == 3 ]] || { echo "Usage: $0 prepare|after-reboot old.deb new.deb" >&2; exit 1; }
phase="$1"
case "$phase" in prepare|after-reboot) ;; *) echo "Invalid phase" >&2; exit 1;; esac
old_package="$(realpath -e -- "$2")"
new_package="$(realpath -e -- "$3")"
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
source "$script_dir/common.sh"
require_disposable_vm

if [[ "$phase" == prepare ]]; then
  for path in "$lab" /var/lib/routeforge /etc/routeforge "$configuration" /usr/bin/routeforged /etc/systemd/system/routeforge.service; do
    [[ ! -e "$path" && ! -L "$path" ]] || die "Fresh VM required; existing path: $path"
  done
  [[ "$(systemctl show --property=LoadState --value routeforge.service)" == not-found ]] || die "RouteForge unit already exists."
  install -d -m0700 "$lab"
  record_environment
  sha256sum "$old_package" "$new_package" > "$lab/packages.sha256"
  # Dependencies must already be provisioned; this test never invokes apt.
  "$script_dir/../../scripts/preflight-deb.sh" "$old_package" -json > "$lab/preflight.json"
  install_package "$old_package"
  require_stopped
  [[ "$(systemctl is-enabled routeforge.service || true)" == disabled ]] || die "Installation unexpectedly enabled RouteForge."
  require_version "$old_version"
  [[ "$(stat -c '%u:%a' "$token")" == 0:600 ]] || die "Insecure bootstrap token."
  printf '\n# RouteForge administrator conffile preservation fixture\n' >> "$configuration"
  sha256sum "$token" "$configuration" > "$lab/configuration.sha256"
  service_action start
  probe_web
  first_pid="$(systemctl show --property=MainPID --value routeforge.service)"
  service_action restart
  probe_web
  [[ "$(systemctl show --property=MainPID --value routeforge.service)" != "$first_pid" ]] || die "Restart did not replace daemon process."
  expect_rejected 'Resolve all ChangeSets|database is in use' --install "$new_package"
  expect_rejected 'Resolve all ChangeSets|database is in use' --remove routeforge
  require_version "$old_version"
  probe_web
  service_action stop
  require_stopped
  /usr/bin/routeforged maintenance check
  service_action enable
  service_action start
  probe_web
  cat /proc/sys/kernel/random/boot_id > "$lab/previous-boot-id"
  printf 'prepared\n' > "$lab/phase"
  echo "Prepare passed. Reboot this disposable VM explicitly, then run the after-reboot phase with the same package paths."
else
  [[ -d "$lab" && ! -L "$lab" && "$(stat -c '%u:%a' "$lab")" == 0:700 ]] || die "Missing private VM evidence directory."
  [[ "$(cat "$lab/phase")" == prepared ]] || die "Prepare phase has not completed, or this run already finished."
  [[ "$(cat /proc/sys/kernel/random/boot_id)" != "$(cat "$lab/previous-boot-id")" ]] || die "A real guest reboot is required."
  sha256sum --check --status "$lab/packages.sha256"
  # Also bind the supplied paths to the original package pair.
  [[ "$(sha256sum "$old_package" "$new_package")" == "$(cat "$lab/packages.sha256")" ]] || die "Package pair changed."
  require_version "$old_version"
  service_action is-enabled --quiet
  probe_web
  service_action stop
  require_stopped
  /usr/bin/routeforged maintenance check
  install_package "$new_package"
  require_stopped
  require_version "$new_version"
  sha256sum --check --status "$lab/configuration.sha256"
  verify_backups
  service_action is-enabled --quiet
  service_action start
  probe_web
  service_action stop
  /usr/bin/routeforged maintenance check
  expect_rejected 'package downgrade is not supported' --install "$old_package"
  require_version "$new_version"
  timeout 90s dpkg --remove routeforge
  [[ -f "$database" && -f "$token" && -f "$configuration" ]] || die "Remove lost retained state/configuration."
  [[ ! -e /etc/systemd/system/multi-user.target.wants/routeforge.service && ! -L /etc/systemd/system/multi-user.target.wants/routeforge.service ]] || die "Remove retained the enablement link."
  timeout 90s dpkg --purge routeforge
  [[ -f "$database" && -d /var/lib/routeforge/backups ]] || die "Purge removed retained state."
  [[ ! -e "$token" && ! -e "$configuration" ]] || die "Purge did not remove generated credentials/conffile."
  install_package "$new_package"
  require_stopped
  [[ "$(systemctl is-enabled routeforge.service || true)" == disabled ]] || die "Reinstall unexpectedly enabled RouteForge."
  /usr/bin/routeforged maintenance check
  verify_backups
  service_action start
  probe_web
  service_action stop
  require_stopped
  printf 'passed\n' > "$lab/phase"
  echo "VM package/systemd lifecycle passed. Evidence and retained state remain in the guest; service is stopped and disabled. No ChangeSet was applied."
fi
