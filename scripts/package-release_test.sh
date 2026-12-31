#!/usr/bin/env bash
# Synthetic tests for package-release.sh: build fake dist/ layouts in a
# temp dir and assert the collector accepts a complete release and
# refuses partial or stale ones. Run in CI so a packaging regression
# fails on push, not at tag time. Usage: scripts/package-release_test.sh
set -euo pipefail

src="$(cd "$(dirname "$0")" && pwd)/package-release.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

fail=0
check() { # check <name> <expected-exit: 0|nonzero> <actual-exit>
  if [ "$2" = 0 ] && [ "$3" -ne 0 ]; then
    echo "FAIL: $1 (expected success, got exit $3)"; fail=1
  elif [ "$2" != 0 ] && [ "$3" -eq 0 ]; then
    echo "FAIL: $1 (expected failure, got success)"; fail=1
  else
    echo "ok: $1"
  fi
}

# new_case <dir>: fresh repo skeleton with the script under test.
new_case() {
  mkdir -p "$1/scripts" "$1/dist/windows-amd64" "$1/dist/linux-amd64"
  cp "$src" "$1/scripts/package-release.sh"
  echo exe > "$1/dist/windows-amd64/Vessel.exe"
}
linux_pkgs() { # linux_pkgs <dir> <version>
  echo tar > "$1/dist/linux-amd64/vessel-$2-linux-amd64.tar.gz"
  echo deb > "$1/dist/linux-amd64/vessel_$2_amd64.deb"
  echo rpm > "$1/dist/linux-amd64/vessel-$2-1.x86_64.rpm"
}
run_case() { # run_case <dir> <version>; echoes exit code
  set +e
  (cd "$1" && bash scripts/package-release.sh "$2" > run.log 2>&1)
  echo $?
  set -e
}

# Complete layout: all assets collected, SHA256SUMS covers each one.
d="$work/complete"; new_case "$d"; linux_pkgs "$d" 0.3.0
check "complete layout succeeds" 0 "$(run_case "$d" 0.3.0)"
for f in Vessel-0.3.0-windows-amd64.zip vessel-0.3.0-linux-amd64.tar.gz \
         vessel_0.3.0_amd64.deb vessel-0.3.0-1.x86_64.rpm; do
  [ -e "$d/dist/release/$f" ] || { echo "FAIL: missing asset $f"; fail=1; }
done
lines="$(wc -l < "$d/dist/release/SHA256SUMS.txt")"
[ "$lines" -eq 4 ] || { echo "FAIL: SHA256SUMS has $lines lines, want 4"; fail=1; }

# Each Linux format is required on its own (v0.2.0 shipped none).
for ext in tar.gz deb rpm; do
  d="$work/missing-$ext"; new_case "$d"; linux_pkgs "$d" 0.3.0
  rm "$d"/dist/linux-amd64/*."$ext"
  check "missing .$ext fails" nonzero "$(run_case "$d" 0.3.0)"
done

# A stale package from an earlier build must not ship under a new tag.
d="$work/stale"; new_case "$d"; linux_pkgs "$d" 0.2.0
check "stale-version packages fail" nonzero "$(run_case "$d" 0.3.0)"

# Missing Windows build fails instead of shipping Linux-only.
d="$work/no-windows"; new_case "$d"; linux_pkgs "$d" 0.3.0
rm -rf "$d/dist/windows-amd64"
check "missing windows build fails" nonzero "$(run_case "$d" 0.3.0)"

# Older layout (Linux packages directly in dist/) still works.
d="$work/old-layout"; new_case "$d"
echo tar > "$d/dist/vessel-0.3.0-linux-amd64.tar.gz"
echo deb > "$d/dist/vessel_0.3.0_amd64.deb"
echo rpm > "$d/dist/vessel-0.3.0-1.x86_64.rpm"
check "old dist/ layout succeeds" 0 "$(run_case "$d" v0.3.0)"

if [ "$fail" -ne 0 ]; then
  echo "package-release tests FAILED" >&2
  exit 1
fi
echo "package-release tests passed"
