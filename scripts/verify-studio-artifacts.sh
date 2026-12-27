#!/usr/bin/env bash
set -euo pipefail
dir=${1:?usage: verify-studio-artifacts.sh DIRECTORY}
for arch in amd64; do
  for name in "ReasonixStudio-windows-$arch-installer.exe" "ReasonixStudio-windows-$arch-portable.zip"; do
    test -s "$dir/$name" || { echo "missing or empty Studio artifact: $name" >&2; exit 1; }
  done
done
