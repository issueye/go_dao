# Vessel 的 go-linux 本地兼容分支

本目录是 [goccy/go-linux](https://github.com/goccy/go-linux) 的精简源码副本，基于
上游 `main` 的 `3d98a3e2f75b075e1b0c9b2f0e686f8514aa236f`
（`v0.1.2-0.20261214005452-3d98a3e2f75b`），沿用上游 MIT 许可证（见 `LICENSE`）。
Vessel 在根目录 `go.mod` 中用 `replace` 指向这里；除以下兼容性改动和对应测试外，
运行时源码与上游一致。上游说明保存在 `README.upstream.md`，许可证与第三方声明一并保留。

## 1. 出站地址不再被内部网段误捕获

上游的 `Network` 把 `198.18.0.0/15` 整个网段都当成内部成员，但 Clash/Mihomo 等代理的
fake-IP DNS 也会把公网域名解析到这个测试保留网段。实例加入 Vessel 的 `default` 网络后，
访问这些 fake-IP 会被当成访问不存在的内部成员并直接拒绝。

`network.go` 现在只拦截真正分配给成员的地址（`ownsAddress`）：已连接成员仍走进程内网络，
已分配但断开连接的成员仍拒绝访问；同网段中尚未分配的外部地址则交给普通出站后端，继续由
Vessel 的允许/拒绝规则判定。TCP、UDP 以及新增的 ICMP Echo 都遵循这一区分。

## 2. 允许的 ICMP Echo（`ping`）由 Windows 宿主代发

上游用户态网络栈只应答网关和 DNS 的 Echo，发往外网的请求不会离开宿主。本分支增加：

- `internal/netstack/stack.go`：可选的 `Echoer` 接口与异步代发；只在宿主确实收到 Echo
  Reply 时向 Guest 回包，保留原始标识符、序号与数据并重算校验和。后端明确拒绝时沿用
  原来的 ICMP Prohibited 应答。
- `internal/egress/egress.go`：`Backend.Echo` 复用实例的出站策略。只有不限端口的允许规则
  才覆盖 ICMP；按域名允许的规则只覆盖 Guest 通过该域名解析到的地址；私网地址仍需
  `AllowPrivateIP`，拒绝规则优先。
- `internal/egress/echo_windows.go`：通过系统 `iphlpapi.dll` 的 `IcmpSendEcho` 代发 IPv4
  Echo，不需管理员权限或原始套接字，并遵循宿主的路由与代理。超时或策略拒绝不会伪造回复。
- `internal/egress/echo_other.go`：其他宿主保留原有的拒绝行为。

因此 Windows 上 `allow www.baidu.com`（端口留空）后，Guest 内
`ping -c 4 www.baidu.com` 与 `wget http://www.baidu.com/` 均可工作；未获允许的目标仍
无法 ping 或连接。

## 3. 每个内部成员可持有自己的固定 IP

Vessel 在 `internal/core/ipam.go` 中为每个内部网络分配独立的 `172.30.x.0/24`，并把成员
地址持久化到工作区，启动时通过 `NetworkConfig.Address` 传给 go-linux。上游只支持从
`198.18.0.0/15` 顺序自动编号，地址仅在宿主侧使用，Guest 的 `eth0` 只有共享的
`10.0.2.15`。本分支为此补充：

- `linux.go` / `network.go`：`NetworkConfig.Address` 可请求一个 IPv4 成员地址，校验其
  合法且未被占用；不指定时仍按上游从 `198.18.0.0/15` 分配最小空闲地址，兼容旧调用。
  成员查找不再限定于 `198.18.0.0/15`，任意已分配地址都映射到对应成员：TCP 进入成员的
  端口，ICMP Echo 对已连接成员直接由虚拟网络应答，断开成员的地址不再回落到宿主机，
  未分配地址才按出站规则转发。
- `linux.go`：启动 Guest 后在 `eth0` 上添加对应的 `/32` 地址别名，`ip addr` 可见该 IP。
  访问其他成员或外部目的地址时由 Guest 内核选择源地址，两种地址都经默认路由进入用户态栈。
- `internal/netstack/stack.go` / `tcp.go`：TCP/UDP 流键记录 Guest 实际源 IP，回包发回该
  源地址而不是固定的 `guestIP`。这样从 `172.30.x.y` 别名或绑定该地址发出的连接，其应答
  也能正确返回；使用主地址 `10.0.2.15` 的流量仍按原方式工作。

## 4. 可配置 `oci.Pull` 的拉取地址

上游 `oci.Pull` 对没有显式注册表的 Docker Hub 引用固定连接
`registry-1.docker.io`，无法使用镜像加速地址。本分支为 `oci.Options` 增加
`Registry` 字段，并新增 `oci.NormalizeRegistry`：

- 接受 `host[:port]` 或 `http(s)://host[:port][/前缀]`；裸主机默认 HTTPS，回环地址默认
  HTTP；拒绝非 http(s) 协议、凭据、查询串和片段。
- 只有逻辑注册表为 `registry-1.docker.io` 的引用（包含 `alpine:3.22`、
  `docker.io/...`、`registry-1.docker.io/...`）把请求发往该地址；缓存的引用记录仍使用
  原逻辑引用。明确指定 `ghcr.io` 等其他注册表的引用不受影响。
- Manifest、blob 与 Bearer token 流程沿用原实现，测试见
  `oci/registry_override_test.go`。

## 5. 挂载可配置文件属主 UID/GID

上游把所有 9P 挂载的文件属主固定报告为 `DefaultOwner = 1000`，并在
`Tsetattr` 中丢弃 uid/gid 的 `chown` 请求。这对普通编辑器足够，但
MySQL 等会切换到专用用户、再对数据目录文件执行 `chmod` 的程序会得到
`EPERM`。

- `mount.go`：`Mount.Owner *MountOwner{UID, GID}`；`nil` 仍使用上游默认
  1000，保持兼容。`resolvedMount` 将 owner 传给 9P server。
- `internal/p9/server.go`：`Export` 保存 owner；`Server.AddOwned` 为每个
  export 设置 UID/GID；`Tgetattr` 回复该 owner，而不是固定常量。
  `Add` 仍使用默认 1000。`chown` 仍保持“接受但忽略”的上游语义。
- 测试：`mount_owner_test.go` 验证挂载文件报告 `999:999`，并验证该 UID
  可以对该文件执行 `chmod 600`。

## 6. Exec 输出捕获的宿主侧微优化

`cmd.go` 的流拷贝缓冲从 32 KiB 提到 64 KiB（会话帧载荷上限），
`limitedBuffer` 首次写入时按预算预分配至多 256 KiB，避免大输出
收集时反复扩容拷贝。宿主捕获本身只占 Exec 大输出耗时的约 1%，
瓶颈在 Guest 解释执行；arm64 宿主靠默认开启的 BasicBlock JIT
（Vessel 应用层 `parseJITFor` 的 auto 模式）获得数倍提升。

## 7. 本地镜像导入记录引用

上游 `oci.Load` 把 docker save tar / OCI 布局转换进缓存，但不记录
引用，导入的镜像在缓存列表里没有名字。本分支增加：

- `oci.LoadAs(path, ref, opts)`：同 `Load`，并把 ref 记录为该镜像的
  引用，`Open`/`Find`/`List` 可按引用找到它。
- `oci.Tag(name, ref, opts)`：给缓存镜像添加新引用（docker tag）。
- `oci.LoadConverted(path, ref, opts)`：把已转换的 `.img` 文件
  （`WriteTo` 写出、`Read` 读入的格式）校验后存入缓存并记录引用，
  缓存条目以内容哈希命名。

- `NetworkConfig.Joins []NetworkJoin`：机器同时加入多个 Network。
  单网卡模型不变：每个网络做名称解析与成员 TCP 转发，请求地址
  以 eth0 /32 别名呈现；成员别名存入 member（原从 config 读取）。
  上游只有单个 Join。

- `net.AllowPolicy.Hits()` / `DenyPolicy.Hits()`：规则决定裁决
  （名称解析或连接）的次数，链式副本共享计数；netrule.Rule 新增
  OnHit 回调。上游无命中统计。

## 8. framebuffer 与 evdev 输入宿主设备

上游宿主把 kwfb/kwinput 钩子桩成 ENODEV，guest 没有 /dev/fb0 与
/dev/input。本分支按 unkernel 宿主（display.ts/input.ts）的语义实现：

- `Config.Display{Enabled, Width, Height}`：零值无显示，行为与上游
  一致；开启后 guest 有 /dev/fb0 与键盘/相对鼠标/绝对平板三 evdev。
- `Machine.Frame()` 复制当前帧缓冲（XRGB8888/ARGB8888，无 vsync，
  中途读可能撕裂）；`SendKey/SendMouseButton/SendTabletButton/
  MoveMouse/MovePointer/Wheel/ReleaseAllInput/InputOpen` 注入输入，
  按下只在设备被 guest 打开时投递，关闭时自动释放已按下键钮。
- 快照保存显示/输入状态（含文件头），恢复时 Display 设置须与快照
  一致，否则报错（与 Network 同规则）。
- virtio-gpu、声音仍为 ENODEV 桩；桌面 UI 未接。

## 验证

在本目录运行：

```powershell
go test -count=1 ./internal/egress ./internal/netstack ./oci .
```
