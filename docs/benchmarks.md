# Vessel 性能基准

基准套件分两层：微基准测纯逻辑热路径，运行时基准测真实 go-linux
实例。目的是发现回归趋势，不是跑分排名；跨机器数字不可直接比较，
同一台机器/同一 CI runner 上的变化才有意义。

## 运行

```sh
make bench           # 微基准（core + app UI 渲染）
make bench-runtime   # 运行时基准：真实实例启停、Exec、吞吐（需数分钟）
```

等价命令：

```sh
go test -run '^$' -bench . -benchmem ./internal/core ./internal/app
VESSEL_BENCH_RUNTIME=1 go test -run '^$' -bench Runtime -benchtime 3x ./internal/core
```

GitHub Actions 的 Benchmarks 工作流每周在 Ubuntu runner 上跑微基准
（`-count=3`）并上传结果 artifact，保留 90 天；手动触发时可勾选
运行时基准。对比两次结果推荐用
[benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat)。

## 基准清单

| 基准 | 测什么 | 位置 |
| --- | --- | --- |
| `BenchmarkStoreSave50Machines` | 50 实例状态原子落盘（含 fsync） | internal/core |
| `BenchmarkStoreLoad50Machines` | 状态读取与迁移 | internal/core |
| `BenchmarkNormalizeState50Machines` | 状态规范化 | internal/core |
| `BenchmarkParseVesselfile` | 80 指令 Vesselfile 解析 | internal/core |
| `BenchmarkEffectiveEgress` | 双层出站规则合并（20+20） | internal/core |
| `BenchmarkParseEnvLines` | 100 行环境变量解析 | internal/core |
| `BenchmarkOverviewFrame20Machines` | 20 实例概览页整帧渲染（无头） | internal/app |
| `BenchmarkRuntimeStartStop` | 实例冷启动+停止全周期 | internal/core（门控） |
| `BenchmarkRuntimeExecEcho` | 单次 Exec 往返延迟 | internal/core（门控） |
| `BenchmarkRuntimeExecThroughput` | Exec 输出捕获吞吐（1 MiB，含 guest `tr` 变换） | internal/core（门控） |
| `BenchmarkRuntimeExecThroughputRaw` | Exec 输出捕获吞吐（1 MiB 原始字节） | internal/core（门控） |
| `BenchmarkRuntimeExecGuestGenerate` | guest 内生成 1 MiB 并丢弃（隔离 guest CPU） | internal/core（门控） |

## 基线（2026-12-27）

环境：Linux amd64 共享 vCPU（AMD EPYC 9D25，约 1.5 核配额）、
Go 1.27.3、MyGo v0.11.1。微基准 `-benchtime 100x`，运行时基准
`-benchtime 3x`，仅作数量级参考：

| 基准 | 结果 |
| --- | --- |
| StoreSave50Machines | 13.8 ms/op（fsync 主导） |
| StoreLoad50Machines | 0.37 ms/op |
| NormalizeState50Machines | 0.13 ms/op |
| ParseVesselfile | 30 µs/op |
| EffectiveEgress | 2.1 µs/op |
| ParseEnvLines | 24 µs/op |
| OverviewFrame20Machines | 0.70 ms/op |
| RuntimeStartStop | 265 ms/op |
| RuntimeExecEcho | 4.6 ms/op |
| RuntimeExecThroughput | 2.28 MB/s |
| RuntimeExecThroughputRaw | 3.20 MB/s |
| RuntimeExecGuestGenerate | 3.42 MB/s（不跨通道） |

观察：

- 实例冷启动约 0.27 秒，Exec 往返约 5 毫秒，交互延迟健康。
- Exec 大输出的瓶颈不在通道或宿主捕获：guest 内生成 1 MiB 并丢弃
  就要约 0.30 秒，跨通道捕获只多约 0.02 秒；CPU profile 显示约
  80% 时间在 wasm2go 解释执行 guest 代码，宿主捕获约占 1%。
  amd64 宿主没有 JIT，guest 始终解释执行，这是当前吞吐上限。
  arm64 Linux/macOS 宿主默认（auto）启用 BasicBlock JIT，CPU 密集
  型 guest 程序预计快数倍；显式选择「解释执行」可关闭。
- 状态保存 13.8 毫秒主要花在 fsync 上；高频保存路径（如资源采样
  触发的活动记录）应避免无条件落盘。

## 回归判定

- 微基准在同一 runner 上连续两次周跑恶化超过 20%，开 issue 跟踪。
- 运行时基准只在手动触发时跑，发布前在目标平台（Windows amd64）
  至少跑一次并把结果记入发布说明。
- 新增热路径（每秒采样、每帧渲染、每请求处理）时同步补基准。
