# Third-party software

What the `golinux` binaries of go-linux's releases carry that is not
go-linux's own, under which license, and where its source is. Every
program built with go-linux carries the same. go-linux's own code is
MIT licensed ([licenses/go-linux-LICENSE.txt](licenses/go-linux-LICENSE.txt)).

## The kernel

`github.com/goccy/linuxwasm2go` v0.2.0, the Go module go-linux requires,
is the Linux kernel and initramfs that
[unkernel](https://github.com/pithings/unkernel) builds for WebAssembly,
translated into Go by [wasm2go](https://github.com/goccy/wasm2go). It is
licensed GPL-2.0-only as a whole: the full text is
[licenses/unkernel-GPL-2.0.txt](licenses/unkernel-GPL-2.0.txt), and unkernel's
own notices for what it carries are
[licenses/unkernel-THIRD-PARTY.md](licenses/unkernel-THIRD-PARTY.md).

It holds:

- **Linux** v7.3.8 with unkernel's patches and its `arch/wasm`, and
  unkernel's own code of the kernel (GPL-2.0).
- **BusyBox** 1.37.0, Alpine Linux's `busybox-static-1.37.0-r31` package,
  in the initramfs (GPL-2.0), linked statically with Alpine's **musl**.
- **unkernel's own programs** of the initramfs, its `kw` layer (`kwbox`,
  `kw-overlay`, `/usr/lib/kw/`, `libvulkan_kw.so`, `kw_drv_video.so` and
  their scripts), GPL-2.0-or-later; the initramfs carries their notice
  (`/usr/share/licenses/unkernel` of its layer). `kwbox` is built with
  Zig 0.16.0 and linked statically with its C library: **musl** 1.2.5
  and **Zig**'s own libc and compiler_rt, which stand in for part of
  musl.
- **musl** is MIT licensed
  ([licenses/musl-COPYRIGHT.txt](licenses/musl-COPYRIGHT.txt), musl 1.2.5's; the
  later releases' differ in a contributor's name), and so is **Zig**
  ([licenses/zig-LICENSE.txt](licenses/zig-LICENSE.txt), Zig 0.16.0's).

Its complete source, at the revisions built:

- unkernel's release
  [v0.3.0-261207-8a09fc1](https://github.com/pithings/unkernel/releases/tag/v0.3.0-261207-8a09fc1)
  (commit
  [8a09fc1](https://github.com/pithings/unkernel/tree/8a09fc177abc18a8b5b92dba0ddb2f1ee2a0ae2f)),
  whose asset `unkernel-up.wasm` (SHA-256
  `74d63419e054458a1a7934b220f74afa78958db161644be58e8f6fed4da418e9`) is
  the kernel translated, once linux-wasm (below) has routed four of its
  functions (`kw_run` and the TLB's) through entries of its function
  table. Its tree has the kernel's patches
  (`kernel/patches/linux`), unkernel's own code, and how the kernel and
  its initramfs are built (`kernel/build.sh`, `guest/base/pins.sh`).
- Linux at the stable commit
  [5c986616994475d0e5f56f22dfddd2fadcd2c07b](https://git.kernel.org/pub/scm/linux/kernel/git/stable/linux.git/commit/?id=5c986616994475d0e5f56f22dfddd2fadcd2c07b)
  (v7.3.8), from kernel.org, which unkernel's build patches.
- BusyBox 1.37.0: <https://busybox.net>, and Alpine's aports at
  [c3ef5d10](https://gitlab.alpinelinux.org/alpine/aports/-/tree/c3ef5d10e6ef6528852c51f0564963e2f8c1be19/main/busybox),
  the package's build of `1.37.0-r31`.
- The translation: [linux-wasm](https://github.com/goccy/linux-wasm)
  v0.2.0, which rewrites the asset above (`cmd/kwslots`), translates it
  and attests its output, and the module it publishes,
  [linuxwasm2go](https://github.com/goccy/linuxwasm2go) v0.2.0.

## Go

`internal/zstd` holds source files of the Go standard library, and every
Go program carries the Go runtime and standard library: they are under
the Go project's BSD-style license,
[licenses/go-LICENSE.txt](licenses/go-LICENSE.txt).

## PTY terminal

The terminal view uses MyGo's `plugins/terminal` package and the
libghostty-vt library from [Ghostty](https://github.com/ghostty-org/ghostty),
which is MIT licensed. MyGo itself is MIT licensed. Vessel selects the
platform library through MyGo's terminal plugin when the terminal is opened.

## Bundled curl

Vessel embeds the static `curl` 8.24.0 binary for Linux `aarch64` (musl) from
[stunnel/static-curl](https://github.com/stunnel/static-curl/releases/tag/8.24.0),
file `curl-linux-aarch64-musl-8.24.0.tar.xz`, SHA-256 of `curl`
`da4d3e5d72771f45c864a72fb90c4bbd283339acd5a113a08066de74821c7da4`.
Vessel copies it into a Linux instance's `/usr/bin/curl` when its image has
no curl. The binary includes curl, OpenSSL, zlib-ng, brotli, zstd, c-ares,
libidn2, libunistring, libpsl, libssh2, nghttp2, ngtcp2, nghttp3 and an
embedded CA certificate bundle. Their license notices are in
`licenses/curl/` next to this file.

## Fonts and skins

Vessel embeds three font families in its binary: Raise Sans, IBM Plex Mono
and Jost, each under the SIL Open Font License 1.1. Their license texts ship
in `licenses/raise-sans-OFL.txt`, `licenses/ibm-plex-mono-OFL.txt` and
`licenses/jost-OFL.txt` next to this file.

The 17 built-in skin packs are unmodified copies of Bowel's built-in packs,
published under the MIT license declared in each pack. Their notice ships in
`licenses/bowel-skins-NOTICE.txt` next to this file.

## Go module dependencies

Linked into the binary (versions in the source repository's `go.mod`):

- `github.com/egoist/mygo`, `github.com/oneo-me/onevra/source`,
  `go.digitalxero.dev/rpm` — MIT.
- `golang.org/x/sys`, `golang.org/x/crypto`, `golang.org/x/image`,
  `golang.org/x/net`, `golang.org/x/text`,
  `github.com/klauspost/compress`, `github.com/ulikunitz/xz`,
  `github.com/cloudflare/circl`, `github.com/ProtonMail/go-crypto` —
  BSD-3-Clause.
- `github.com/ebitengine/purego` — Apache-2.0.
- `github.com/go-text/typesetting` — Unlicense / BSD.
- `github.com/goccy/linuxwasm2go` — GPL-2.0-only, see "The kernel" above.

## GPL source offer

The GPL-2.0 components above (the Linux kernel, BusyBox and unkernel's
programs, as translated by linux-wasm) are distributed under the GNU
General Public License version 2; the full text is
[licenses/unkernel-GPL-2.0.txt](licenses/unkernel-GPL-2.0.txt). Their
complete corresponding source, at the exact revisions built, is linked
in "The kernel" section above. In addition, for three years from the
date of distribution, the Vessel contributors will provide the complete
corresponding source of those components to anyone who asks via the
project repository: <https://github.com/issueye/go_dao>. Vessel's own
code is MIT licensed and its source is in the same repository.
