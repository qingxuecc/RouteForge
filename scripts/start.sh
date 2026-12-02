#!/usr/bin/env bash

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/.." && pwd)"
bash "$script_dir/build.sh"
cd  "$repo_root/build/"
sudo ./routeforged