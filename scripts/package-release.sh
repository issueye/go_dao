#!/usr/bin/env bash
# Collect Vessel release assets from dist/ into dist/release/ and write
# SHA256SUMS.txt. Run after `mygo build` for windows/amd64 and linux/amd64
# (see docs/release.md). Usage: scripts/package-release.sh <version>
set -euo pipefail

version="${1:?usage: package-release.sh <version>}"
version="${version#v}"
root="$(cd "$(dirname "$0")/.." && pwd)"
dist="$root/dist"
out="$dist/release"

rm -rf "$out"
mkdir -p "$out"

# Windows: mygo build leaves the app directory (executable + resources).
if [ -d "$dist/windows-amd64" ]; then
  (cd "$dist" && zip -qr "$out/Vessel-$version-windows-amd64.zip" windows-amd64)
  echo "packaged Vessel-$version-windows-amd64.zip"
else
  echo "error: dist/windows-amd64 not found; run mygo build for windows/amd64 first" >&2
  exit 1
fi

# Linux: mygo build puts the tar.gz / deb / rpm packages in
# dist/linux-amd64/ (next to the executable), not in dist/ itself.
# Search both locations so older layouts still work, but fail loudly
# when nothing is found instead of silently shipping a Windows-only
# release (which is how v0.2.0 lost its Linux assets).
found_linux=0
for asset in "$dist/linux-amd64"/*.tar.gz "$dist/linux-amd64"/*.deb "$dist/linux-amd64"/*.rpm \
             "$dist"/*.tar.gz "$dist"/*.deb "$dist"/*.rpm; do
  [ -e "$asset" ] || continue
  base="$(basename "$asset")"
  [ -e "$out/$base" ] && continue
  cp "$asset" "$out/"
  echo "packaged $base"
  found_linux=1
done
if [ "$found_linux" -eq 0 ]; then
  echo "error: no Linux packages found in dist/linux-amd64/ or dist/; run mygo build for linux/amd64 first" >&2
  exit 1
fi

if [ -z "$(ls -A "$out")" ]; then
  echo "error: no release assets collected; run mygo build first" >&2
  exit 1
fi

(cd "$out" && sha256sum -- * > SHA256SUMS.txt)
echo "assets in dist/release/:"
ls -1 "$out"
