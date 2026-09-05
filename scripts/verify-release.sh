#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
if [[ $# -lt 2 || $# -gt 3 ]]; then
  echo "usage: $0 RELEASE_DIR PUBLIC_KEY [GPG_BIN]" >&2
  exit 2
fi
gpg_bin="${GPG_BIN:-${3:-gpg}}"
python_bin="${PYTHON_BIN:-python3}"
exec "$python_bin" "$script_dir/verify-release.py" "$1" "$2" --gpg-bin "$gpg_bin"
