#!/bin/sh
# Verify the distribution carries every license text THIRD-PARTY.md
# promises, plus the GPL source offer. Run in CI and before a release;
# see docs/compliance.md.
set -eu
cd "$(dirname "$0")/.."

fail=0
require_file() {
  if [ ! -s "$1" ]; then
    echo "missing or empty: $1" >&2
    fail=1
  fi
}

require_file resources/THIRD-PARTY.md
for f in \
  bowel-skins-NOTICE.txt \
  go-LICENSE.txt \
  go-linux-LICENSE.txt \
  ibm-plex-mono-OFL.txt \
  jost-OFL.txt \
  lucide-LICENSE.txt \
  musl-COPYRIGHT.txt \
  mygo-LICENSE.txt \
  onevra-LICENSE.txt \
  onevra-components-MyGo-LICENSE.txt \
  raise-sans-OFL.txt \
  unkernel-GPL-2.0.txt \
  unkernel-THIRD-PARTY.md \
  zig-LICENSE.txt
do
  require_file "resources/licenses/$f"
done
for d in brotli c-ares ca-bundle curl libidn2 libpsl libssh2 libunistring \
  nghttp2 nghttp3 ngtcp2 openssl zlib-ng zstd
do
  if [ ! -s "resources/licenses/curl/$d" ]; then
    echo "missing curl license dir: resources/licenses/curl/$d" >&2
    fail=1
  fi
done

if ! grep -q "GPL source offer" resources/THIRD-PARTY.md; then
  echo "THIRD-PARTY.md lacks the GPL source offer" >&2
  fail=1
fi
if ! grep -q "GPL-2.0" resources/THIRD-PARTY.md; then
  echo "THIRD-PARTY.md does not mention GPL-2.0" >&2
  fail=1
fi

if [ "$fail" -ne 0 ]; then
  echo "license check failed; see docs/compliance.md" >&2
  exit 1
fi
echo "license check ok"
