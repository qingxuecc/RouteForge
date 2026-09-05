#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/.." && pwd)"
version="${VERSION:-0.5.0~alpha3}"
output_dir="${OUTPUT_DIR:-$repo_root/build}"
go_bin="${GO_BIN:-go}"
source_date_epoch="${SOURCE_DATE_EPOCH:-$(git -C "$repo_root" log -1 --format=%ct 2>/dev/null || date +%s)}"
target_arch="${GOARCH:-$("$go_bin" env GOARCH)}"
case "$target_arch" in amd64|arm64) deb_arch="$target_arch";; *) echo "Debian packaging supports amd64 and arm64" >&2; exit 1;; esac
if [[ ! "$version" =~ ^[0-9][A-Za-z0-9.+~-]*$ ]]; then echo "Invalid Debian VERSION" >&2; exit 1; fi
if [[ ! "$source_date_epoch" =~ ^[0-9]+$ ]]; then echo "SOURCE_DATE_EPOCH must be a non-negative integer" >&2; exit 1; fi
dpkg --validate-version "$version"
command -v dpkg-deb >/dev/null
mkdir -p "$output_dir"
output_dir="$(cd -- "$output_dir" && pwd)"
export SOURCE_DATE_EPOCH="$source_date_epoch"
VERSION="$version" GOOS=linux GOARCH="$target_arch" OUTPUT_DIR="$output_dir" SOURCE_DATE_EPOCH="$source_date_epoch" "$script_dir/build.sh"

stage="$(mktemp -d /tmp/routeforge-deb.XXXXXX)"
chmod 0755 "$stage"
cleanup() { find "$stage" -mindepth 1 -delete; rmdir "$stage"; }
trap cleanup EXIT
install -d "$stage/DEBIAN" "$stage/usr/bin" "$stage/usr/lib/systemd/system" "$stage/etc/default" "$stage/usr/share/doc/routeforge"
install -m0755 "$output_dir/routeforged" "$stage/usr/bin/routeforged"
install -m0644 "$repo_root/packaging/systemd/routeforge.service" "$stage/usr/lib/systemd/system/routeforge.service"
install -m0644 "$repo_root/packaging/debian/routeforge.default" "$stage/etc/default/routeforge"
install -m0644 "$repo_root/packaging/INSTALL.md" "$stage/usr/share/doc/routeforge/INSTALL.md"
install -m0644 "$repo_root/packaging/BACKUP_RESTORE.md" "$stage/usr/share/doc/routeforge/BACKUP_RESTORE.md"
install -m0644 "$repo_root/packaging/COMPATIBILITY.md" "$stage/usr/share/doc/routeforge/COMPATIBILITY.md"
install -m0644 "$repo_root/packaging/VM_VALIDATION.md" "$stage/usr/share/doc/routeforge/VM_VALIDATION.md"
install -m0644 "$repo_root/packaging/RELEASE_VERIFICATION.md" "$stage/usr/share/doc/routeforge/RELEASE_VERIFICATION.md"
install -m0644 "$repo_root/LICENSE" "$stage/usr/share/doc/routeforge/LICENSE"
install -m0644 "$repo_root/NOTICE" "$stage/usr/share/doc/routeforge/NOTICE"
third_party_notices="${THIRD_PARTY_NOTICES_FILE:-$repo_root/THIRD_PARTY_NOTICES.md}"
if [[ ! -f "$third_party_notices" || -L "$third_party_notices" ]]; then echo "Third-party notices file is missing or unsafe" >&2; exit 1; fi
install -m0644 "$third_party_notices" "$stage/usr/share/doc/routeforge/THIRD_PARTY_NOTICES.md"
install -m0644 "$repo_root/packaging/debian/copyright" "$stage/usr/share/doc/routeforge/copyright"
sed -e "s/@VERSION@/$version/g" -e "s/@ARCH@/$deb_arch/g" "$repo_root/packaging/debian/control.in" > "$stage/DEBIAN/control"
printf '%s\n' /etc/default/routeforge > "$stage/DEBIAN/conffiles"
for script in preinst postinst prerm postrm; do
  { printf '#!/bin/sh\nset -eu\nrf_package_version=%s\n' "$version"; cat "$repo_root/packaging/debian/common.sh" "$repo_root/packaging/debian/$script"; } > "$stage/DEBIAN/$script"
  chmod 0755 "$stage/DEBIAN/$script"
  sh -n "$stage/DEBIAN/$script"
done
package="routeforge_${version}_${deb_arch}.deb"
find "$stage" -print0 | xargs -0 touch --date="@$source_date_epoch"
(cd "$stage" && find usr etc -type f -print0 | sort -z | xargs -0 md5sum > DEBIAN/md5sums)
touch --date="@$source_date_epoch" "$stage/DEBIAN/md5sums"
dpkg-deb --root-owner-group --build "$stage" "$output_dir/$package"
(cd "$output_dir" && sha256sum "$package" > "$package.sha256")
echo "Built $output_dir/$package (${PACKAGE_CHANNEL:-unsigned local evaluation} package)"
