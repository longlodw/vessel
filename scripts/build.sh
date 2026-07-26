#!/bin/sh
# scripts/build.sh — build a static, CGO-free vessel binary.
#
# Usage:
#   ./scripts/build.sh
#
# Produces bin/vessel relative to the repository root, regardless of the
# directory this script is invoked from.
set -eu

# Resolve the repository root (parent of this script's directory) so the
# script can be run from anywhere.
script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repo_root=$(CDPATH= cd -- "$script_dir/.." && pwd)

out="$repo_root/bin/vessel"

mkdir -p "$repo_root/bin"

CGO_ENABLED=0 go build -trimpath -o "$out" "$repo_root/cmd/vessel"

echo "built: $out"
