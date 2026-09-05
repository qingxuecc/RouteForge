#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
go_bin="${GO_BIN:-/data/workspace/sdk/go1.26.8/bin/go}"
npm_bin="${NPM_BIN:-/data/workspace/sdk/node-v24.20.0-linux-x64/bin/npm}"
gpg_bin="${GPG_BIN:-gpg}"
python_bin="${PYTHON_BIN:-python3}"
version="${VERSION:-0.5.0~m54test}"
source_date_epoch="${SOURCE_DATE_EPOCH:-1760000000}"
tmp_root="$(mktemp -d /tmp/routeforge-m54-release.XXXXXX)"
gnupg_home="$tmp_root/gnupg"
mkdir -m 700 "$gnupg_home"
cleanup() { rm -rf -- "$tmp_root"; }
trap cleanup EXIT

cat > "$tmp_root/key.batch" <<'EOF'
Key-Type: RSA
Key-Length: 2048
Name-Real: RouteForge M5.4 Test
Name-Email: routeforge-m54-test@example.invalid
Expire-Date: 0
%no-protection
%commit
EOF
GNUPGHOME="$gnupg_home" "$gpg_bin" --batch --generate-key "$tmp_root/key.batch" >/dev/null
signing_key="$(GNUPGHOME="$gnupg_home" "$gpg_bin" --batch --with-colons --list-secret-keys | awk -F: '$1 == "fpr" { print $10; exit }')"
if [[ ! "$signing_key" =~ ^[0-9A-Fa-f]{40}$ ]]; then
  echo "failed to create temporary signing key" >&2
  exit 1
fi

cat > "$tmp_root/govulncheck" <<'EOF'
#!/usr/bin/env sh
exit 0
EOF
cat > "$tmp_root/npm-audit" <<'EOF'
#!/usr/bin/env sh
exit 0
EOF
chmod 0755 "$tmp_root/govulncheck" "$tmp_root/npm-audit"

common_env=(
  GNUPGHOME="$gnupg_home"
  ROUTEFORGE_SIGNING_KEY="$signing_key"
  VERSION="$version"
  SOURCE_DATE_EPOCH="$source_date_epoch"
  GO_BIN="$go_bin"
  NPM_BIN="$npm_bin"
  GPG_BIN="$gpg_bin"
  SKIP_NPM_CI=1
  GOVULNCHECK_BIN="$tmp_root/govulncheck"
  NPM_AUDIT_BIN="$tmp_root/npm-audit"
  GOMODCACHE="${GOMODCACHE:-/home/cwc/go/pkg/mod}"
  GOPROXY="${GOPROXY:-off}"
  GOCACHE="${GOCACHE:-$tmp_root/gocache}"
)

if env "${common_env[@]}" ROUTEFORGE_SIGNING_KEY="${signing_key:0:16}" OUTPUT_DIR="$tmp_root/short-key" "$script_dir/release.sh" >/dev/null 2>&1; then
  echo "release unexpectedly accepted a truncated signing fingerprint" >&2
  exit 1
fi

first="$tmp_root/first"
second="$tmp_root/second"
env "${common_env[@]}" OUTPUT_DIR="$first" "$script_dir/release.sh"
env "${common_env[@]}" OUTPUT_DIR="$second" "$script_dir/release.sh"

for name in \
  "routeforged" \
  "routeforge-linux-amd64.tar.gz" \
  "routeforge-linux-amd64.sha256" \
  "routeforge_${version}_amd64.deb" \
  "routeforge_${version}_amd64.deb.sha256" \
  "routeforge-${version}-amd64.spdx.json" \
  "THIRD_PARTY_NOTICES.generated.md" \
  "manifest.json" \
  "routeforge-release-key.asc" \
  "routeforge-release-key.fingerprint"; do
  cmp "$first/$name" "$second/$name"
done

wrong_key="$tmp_root/wrong-key.asc"
cat > "$tmp_root/wrong.batch" <<'EOF'
Key-Type: RSA
Key-Length: 2048
Name-Real: RouteForge Wrong Test Key
Name-Email: routeforge-wrong-test@example.invalid
Expire-Date: 0
%no-protection
%commit
EOF
GNUPGHOME="$gnupg_home" "$gpg_bin" --batch --generate-key "$tmp_root/wrong.batch" >/dev/null
GNUPGHOME="$gnupg_home" "$gpg_bin" --batch --armor --export \
  "$(GNUPGHOME="$gnupg_home" "$gpg_bin" --batch --with-colons --list-secret-keys | awk -F: '$1 == "fpr" { print $10 }' | tail -1)" \
  > "$wrong_key"
if "$script_dir/verify-release.sh" "$first" "$wrong_key" "$gpg_bin" >/dev/null 2>&1; then
  echo "verification unexpectedly accepted the wrong public key" >&2
  exit 1
fi

tampered="$tmp_root/tampered"
cp -a "$first" "$tampered"
printf '\n' >> "$tampered/routeforged"
if "$script_dir/verify-release.sh" "$tampered" "$tampered/routeforge-release-key.asc" "$gpg_bin" >/dev/null 2>&1; then
  echo "verification unexpectedly accepted a tampered artifact" >&2
  exit 1
fi

missing="$tmp_root/missing"
cp -a "$first" "$missing"
rm -f "$missing/routeforge-linux-amd64.tar.gz"
if "$script_dir/verify-release.sh" "$missing" "$missing/routeforge-release-key.asc" "$gpg_bin" >/dev/null 2>&1; then
  echo "verification unexpectedly accepted a missing artifact" >&2
  exit 1
fi

wrong_fingerprint="$tmp_root/wrong-fingerprint"
cp -a "$first" "$wrong_fingerprint"
"$python_bin" - "$wrong_fingerprint/manifest.json" <<'PY'
import json
import sys
path = sys.argv[1]
data = json.loads(open(path, encoding="utf-8").read())
data["signingKeyFingerprint"] = "0" * 40
open(path, "w", encoding="utf-8").write(json.dumps(data, indent=2, sort_keys=True) + "\n")
PY
if "$script_dir/verify-release.sh" "$wrong_fingerprint" "$wrong_fingerprint/routeforge-release-key.asc" "$gpg_bin" >/dev/null 2>&1; then
  echo "verification unexpectedly accepted a wrong manifest fingerprint" >&2
  exit 1
fi

echo "M5.4 release signing and reproducibility checks passed"
