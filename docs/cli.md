# Vessel CLI

同一二进制的无头命令行模式，与桌面应用共享工作区
（`VESSEL_DATA_DIR` 可指定目录）。

```bash
vessel list                          # 列出实例
vessel create web --image nginx:1.27-alpine --memory 512
vessel exec web -- nginx -t          # 一次性启动、执行、停止
vessel rm web
vessel images                        # 镜像缓存
vessel pull alpine:3.22
vessel apply -f vessel.yaml          # 应用声明式规格（-f - 读 stdin）
vessel export-spec > vessel.yaml     # 导出规格
vessel templates                     # 内置模板
vessel apply-template web-stack
vessel version
vessel --mcp-stdio                   # MCP stdio 服务
vessel                               # 打开桌面应用
```

## 模型与限制

- 实例运行状态在进程内存中。CLI 的 `exec` 是**一次性**的：启动实例、
  执行命令（退出码透传）、停止。长期运行的实例请用桌面应用或 MCP 会话。
- `apply` / `apply-template` 只同步配置（`start: true` 在 CLI 进程内
  启动后随进程退出而停止）；要让实例常驻，在桌面应用中启动。
- 不要与桌面应用同时对同一工作区写入（状态文件无跨进程锁）。
