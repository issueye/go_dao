# vessel.yaml 声明式规格

用一份 YAML 描述工作区的网络与实例，可版本控制、可分享、可用 MCP 应用。

## 格式

```yaml
networks:
  - name: backend            # 网络名（应用时按名称创建或更新）
    description: 后端网络
    egress:                  # 网络级出站防火墙
      - effect: allow        # allow / deny
        host: example.com
        ports: [443]
        allowPrivate: false
instances:
  - name: web                # 实例名（按名称 upsert，不删除未声明条目）
    image: alpine:3.22       # OCI 引用；省略为内置基础系统
    memoryMB: 512
    jit: ""                  # 空=自动，no/region/basic
    network: backend         # 引用上面定义的网络名
    aliases: [web]
    env:
      MODE: demo
    egress: []               # 实例级出站规则，格式同上
    ports:
      - guestPort: 80
        hostPort: 8080       # 0=自动分配
        hostIP: 127.0.0.1    # 默认回环
        proto: tcp           # tcp / udp
    mounts:
      - host: /path/on/host  # 宿主机绝对路径（本机相关）
        guest: /data
        readOnly: true
    start: true              # 应用后启动
    autoStart: true          # 随 Vessel 启动
    restart: on-failure      # 自动重启: on-failure / always，省略为不重启
    healthcheck:             # 健康检查（可选）
      command: wget -qO- http://127.0.0.1/ || exit 1
      intervalSec: 30
      retries: 3
```

## 语义

- **Upsert**：网络与实例按名称（不区分大小写）创建或更新；已有实例保留 ID
  与固定 IP。文件里删掉的名字不会从工作区删除——删除仍是显式操作。
- **严格解析**：未知字段、重复名称、引用不存在的网络都会报错，不会部分应用
  网络之外的条目（实例引用错误时已创建的网络保留，可修正后重跑）。
- **导出**：「打包 → 声明式规格 → 导出当前工作区」或 MCP
  `vessel_export_spec` 把当前状态写回 YAML；挂载的宿主机路径原样导出，
  分享前请检查。

## 入口

- 界面：「打包 → 声明式规格」粘贴/编辑、应用、导出、保存到产物目录。
- MCP：`vessel_apply_spec`（写）、`vessel_export_spec`（只读）。
