# Included in each generated maintainer script; not sourced from mutable /etc.
rf_root=${DPKG_ROOT:-}
case "$rf_root" in ""|/*) ;; *) echo "DPKG_ROOT must be absolute" >&2; exit 1;; esac
rf_state="$rf_root/var/lib/routeforge"
rf_database="$rf_state/routeforge.db"
rf_binary="$rf_root/usr/bin/routeforged"
for rf_directory in "$rf_state" "$rf_root/etc/routeforge"; do
  if [ -L "$rf_directory" ]; then echo "Refusing symlink directory: $rf_directory" >&2; exit 1; fi
done

rf_no_downgrade() {
  if [ -n "$1" ] && dpkg --compare-versions "$2" lt "$1"; then
    echo "RouteForge package downgrade is not supported ($1 -> $2)." >&2
    exit 1
  fi
}

rf_stopped() {
  if [ -z "$rf_root" ] && [ -d /run/systemd/system ]; then
    rf_status=$(systemctl is-active routeforge.service 2>/dev/null) || true
    case "$rf_status" in
      inactive|failed|unknown) ;;
      *) echo "Resolve all ChangeSets, then stop routeforge.service before package maintenance." >&2; exit 1;;
    esac
  fi
}

rf_inspect() {
  if [ -e "$rf_database" ]; then
    "$rf_binary" maintenance "$1" -database "$rf_database" -backup-directory "$rf_state/backups"
  fi
}

rf_reload() {
  if [ -z "$rf_root" ] && [ -d /run/systemd/system ]; then
    systemctl daemon-reload
  fi
}

rf_disable() {
  # Remove enablement links only; never stop an active service from a script.
  if [ -n "$rf_root" ]; then
    systemctl --root="$rf_root" --no-reload disable routeforge.service
  else
    systemctl --no-reload disable routeforge.service
  fi
}
