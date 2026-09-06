#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/.." && pwd)"
go_bin="${GO_BIN:-go}"
npm_bin="${NPM_BIN:-npm}"
gpg_bin="${GPG_BIN:-gpg}"
python_bin="${PYTHON_BIN:-python3}"
release_mode="${RELEASE_MODE:-0}"
warnings=0

fail_or_warn() {
  if [[ "$release_mode" == 1 ]]; then echo "SECURITY CHECK FAILED: $*" >&2; exit 1; fi
  echo "SECURITY CHECK WARNING: $*" >&2
  warnings=$((warnings + 1))
}

gofmt_bin="$(dirname -- "$(command -v "$go_bin")")/gofmt"
if [[ ! -x "$gofmt_bin" ]]; then gofmt_bin="gofmt"; fi
if [[ -n "$(find "$repo_root" -path '*/vendor' -prune -o -name '*.go' -type f -print0 | xargs -0 "$gofmt_bin" -l)" ]]; then
  fail_or_warn "Go sources are not gofmt clean"
fi

"$go_bin" test ./...
"$go_bin" test -race ./...
"$go_bin" vet ./...

npm_path="$(command -v "$npm_bin")"
export PATH="$(dirname -- "$npm_path"):$PATH"
(cd "$repo_root/web" && "$npm_bin" run check && "$npm_bin" test && "$npm_bin" run build)
if [[ "$release_mode" == 1 || "${RUN_E2E:-0}" == 1 ]]; then
  (cd "$repo_root/web" && "$npm_bin" run test:e2e)
fi

govulncheck_bin="${GOVULNCHECK_BIN:-govulncheck}"
if command -v "$govulncheck_bin" >/dev/null 2>&1; then
  "$govulncheck_bin" ./...
else
  fail_or_warn "govulncheck is not installed; install a pinned release scanner before signing"
fi

npm_audit_bin="${NPM_AUDIT_BIN:-$npm_bin}"
if command -v "$npm_audit_bin" >/dev/null 2>&1 && (cd "$repo_root/web" && "$npm_audit_bin" audit --audit-level=high); then
  :
else
  fail_or_warn "npm high-severity audit did not complete successfully"
fi

if grep -RInE --exclude-dir=.git --exclude-dir=.cache --exclude-dir=build --exclude-dir=dist --exclude-dir=node_modules --exclude-dir=release --exclude-dir=test-results --exclude='*.db' --exclude='*.lock' --exclude='security-check.sh' -- '-----BEGIN (RSA|EC|OPENSSH|PRIVATE) KEY-----|gh[pousr]_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}' "$repo_root" >/dev/null 2>&1; then
  fail_or_warn "repository contains a credential-shaped value"
fi
if find "$repo_root" -path "$repo_root/.git" -prune -o -path "$repo_root/.cache" -prune -o -path "$repo_root/build" -prune -o -path "$repo_root/release" -prune -o -path "$repo_root/web/node_modules" -prune -o -type f \( -name 'admin.token' -o -name '*.db' -o -name '*.key' \) -print | grep . >/dev/null 2>&1; then
  fail_or_warn "credential or database files are tracked"
fi

if grep -RInE --exclude='*_test.go' --exclude='*.md' --exclude='*.json' 'nft[[:space:]]+flush[[:space:]]+ruleset' "$repo_root/cmd" "$repo_root/internal" "$repo_root/packaging" "$repo_root/scripts" >/dev/null 2>&1; then
  fail_or_warn "production sources contain a global nftables flush"
fi
for script in "$repo_root"/scripts/*.sh; do bash -n "$script"; done
for required in LICENSE NOTICE THIRD_PARTY_NOTICES.md packaging/licenses/README.md packaging/debian/copyright packaging/RELEASE_VERIFICATION.md SECURITY.md docs/THREAT_MODEL.md docs/SECURITY_REVIEW.md; do
  [[ -f "$repo_root/$required" ]] || fail_or_warn "missing security/release file: $required"
done

GO_BIN="$go_bin" PYTHON_BIN="$python_bin" LICENSE_OVERRIDES="${LICENSE_OVERRIDES:-$repo_root/packaging/licenses/overrides.json}" \
  "$script_dir/license-check.sh"

sbom_check="$(mktemp /tmp/routeforge-sbom-check.XXXXXX)"
trap 'rm -f "$sbom_check"' EXIT
"$python_bin" "$script_dir/generate-sbom.py" --output "$sbom_check" --version check --go-bin "$go_bin" --require-licenses
if grep -Eq 'BEGIN (RSA|EC|OPENSSH|PRIVATE) KEY|admin\.token|routeforge\.db' "$sbom_check"; then
  fail_or_warn "generated SBOM contains a credential or database reference"
fi
"$python_bin" - "$sbom_check" <<'PY'
import json, sys
doc = json.load(open(sys.argv[1], encoding="utf-8"))
required = {"spdxVersion", "dataLicense", "SPDXID", "name", "documentNamespace", "creationInfo", "packages", "relationships"}
if any(key not in doc for key in required) or doc.get("spdxVersion") != "SPDX-2.3" or doc.get("dataLicense") != "CC0-1.0":
    raise SystemExit("SBOM is missing required SPDX fields")
ids = {package.get("SPDXID") for package in doc["packages"]}
if None in ids or len(ids) != len(doc["packages"]):
    raise SystemExit("SBOM package identifiers are not unique")
if any(relation.get("spdxElementId") != "SPDXRef-DOCUMENT" or relation.get("relatedSpdxElement") not in ids for relation in doc["relationships"]):
    raise SystemExit("SBOM relationships are incomplete")
PY

if [[ -n "${ROUTEFORGE_RELEASE_DIR:-}" ]]; then
  [[ -f "$ROUTEFORGE_RELEASE_DIR/manifest.json" ]] || fail_or_warn "release manifest is missing"
  [[ -f "$ROUTEFORGE_RELEASE_DIR/routeforge-release-key.asc" ]] || fail_or_warn "release public key is missing"
  "$script_dir/verify-release.sh" "$ROUTEFORGE_RELEASE_DIR" "$ROUTEFORGE_RELEASE_DIR/routeforge-release-key.asc" "$gpg_bin"
fi

if [[ "$warnings" -gt 0 ]]; then
  echo "Security checks completed with $warnings warning(s)" >&2
else
  echo "Security checks passed"
fi
