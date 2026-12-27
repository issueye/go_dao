# Third-party notices

Vessel is a desktop front end for [go-linux](https://github.com/goccy/go-linux)
built with [MyGo](https://github.com/egoist/mygo) and
[Onevra](https://github.com/oneo-me/onevra). Vessel's own source is MIT
licensed (see `LICENSE`).

## Important: embedded Linux kernel (GPL-2.0-only)

Every Vessel binary contains **go-linux** and therefore the Linux kernel and
BusyBox initramfs from `github.com/goccy/linuxwasm2go`. Those components are
**GPL-2.0-only**. Running Vessel for yourself is not distribution; distributing
a binary, a packaged app, or a runtime pack that includes the kernel needs
careful compliance with GPL-2.0, including the complete corresponding source
and license notices. This file is not legal advice.

The detailed upstream notice is shipped at `resources/THIRD-PARTY.md`, with
license texts under `resources/licenses/`:

| Component | License | Notice / source |
| --- | --- | --- |
| go-linux (MIT，Vessel 本地兼容分支) | MIT | `resources/licenses/go-linux-LICENSE.txt` · https://github.com/goccy/go-linux · 本地修改见 `third_party/go-linux/FORK.md` |
| unkernel / Linux kernel / BusyBox | GPL-2.0-only | `resources/licenses/unkernel-GPL-2.0.txt` and `unkernel-THIRD-PARTY.md` |
| musl, Zig runtime portions | MIT | `resources/licenses/musl-COPYRIGHT.txt`, `zig-LICENSE.txt` |
| Go standard library / runtime | BSD-style | `resources/licenses/go-LICENSE.txt` |
| MyGo | MIT | `resources/licenses/mygo-LICENSE.txt` |
| Onevra | MIT | `resources/licenses/onevra-LICENSE.txt` and `onevra-components-MyGo-LICENSE.txt` |
| MyGo terminal plugin / libghostty-vt (Ghostty) | MIT | https://github.com/egoist/mygo · https://github.com/ghostty-org/ghostty |
| Lucide icons | ISC / MIT | `resources/licenses/lucide-LICENSE.txt` |
| Raise Sans 界面字体（取自 Bowel 的随附字体） | SIL OFL 1.1 | `internal/app/resources/fonts/RaiseSans.ttf` · 许可证随包见 `resources/licenses/raise-sans-OFL.txt` |
| IBM Plex Mono 等宽字体（Regular / Medium / SemiBold / Bold） | SIL OFL 1.1 | `internal/app/resources/fonts/IBMPlexMono-*.ttf` · 许可证随包见 `resources/licenses/ibm-plex-mono-OFL.txt` |
| Jost 展示字体（Medium / SemiBold / Bold，供 The Machine 等皮肤的大字使用） | SIL OFL 1.1 | `internal/app/resources/fonts/Jost-*.ttf` · 许可证随包见 `resources/licenses/jost-OFL.txt` |
| Bowel 内置皮肤数据（17 套 `skin.json` 的配色与外观参数，非 Bowel 程序代码） | MIT（各皮肤包文件内声明） | `internal/app/resources/skins/` · 原件来自 https://github.com/21stware/bowel 的 `skins/`，许可声明随包见 `resources/licenses/bowel-skins-NOTICE.txt` |
| curl 8.24.0 (stunnel/static-curl, aarch64 musl) | curl MIT；OpenSSL、nghttp2、ngtcp2、nghttp3、c-ares、zstd、brotli、libssh2、libidn2、libunistring、libpsl、zlib-ng、CA bundle 等各自许可证 | `resources/licenses/curl/` · https://github.com/stunnel/static-curl/releases/tag/8.24.0 |

`third_party/go-linux/` is a source fork of the upstream commit named in
`third_party/go-linux/FORK.md`, under the same MIT license. The fork fixes
outbound routing around fake-IP DNS ranges and adds policy-checked ICMP echo
relay on Windows plus durable per-member IP addresses on internal networks.

Vessel also embeds the static `curl` binary from stunnel/static-curl 8.24.0
(`aarch64`, musl) and provides it at `/usr/bin/curl` in Linux instances whose
image has no `curl` of its own. Its license and third-party component notices
are shipped under `resources/licenses/curl/`.

## What the runtime actually is

- Guest programs execute on an emulated arm64 Linux machine inside the Vessel
  process. Only OCI images with a `linux/arm64` variant are accepted.
- Vessel's defaults set go-linux's `System.RandomizeAddresses` to true, do not
  expose host directories, and deny egress unless a rule or internal network
  grants it. These are useful defaults, not a production-grade hard isolation
  boundary against hostile multi-tenant code.
- The JIT choices are best-effort: go-linux applies them only on arm64 Linux
  and macOS hosts and otherwise interprets the guest CPU.

## Snapshot and runtime-pack compatibility

Snapshots and `.vesselpack` archives embed converted image/runtime formats
that are specific to the go-linux build that wrote them
(`v0.1.2-0.20261214005452-3d98a3e2f75b` at the time of writing). Use the same
Vessel/go-linux build when reading them.
