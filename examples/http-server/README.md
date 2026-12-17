# Vesselfile HTTP Server 示例

[`cmd/vessel-http-server`](../../cmd/vessel-http-server/main.go) 是一个只依赖 Go
标准库的小型 HTTP 服务，提供：

- `GET /`：问候语与 guest 主机名
- `GET /healthz`：健康检查，返回 `ok`
- `GET /api/info`：主机名、运行平台、运行时长与请求数（JSON）
- `GET /api/echo?message=hello`：回显文本

## 1. 编译 guest 程序

Vessel 的 guest 是 `linux/arm64`，所以把服务交叉编译成静态可执行文件，放到本目录作为
Vesselfile 的构建上下文：

```powershell
$env:GOOS = "linux"
$env:GOARCH = "arm64"
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-s -w" -o examples\http-server\vessel-http-server .\cmd\vessel-http-server
```

该二进制是构建产物，已在 `.gitignore` 中忽略；需要时重新执行上面的命令即可。

## 2. 用 Vesselfile 构建镜像

使用[本目录的 Vesselfile](Vesselfile)，构建上下文目录填本目录的绝对路径。配方会：

1. 从 `vessel-base` 开始，把静态 HTTP 服务复制到镜像的 `/app/vessel-http-server`；
2. 设置 `VESSEL_HTTP_ADDR=0.0.0.0:8080` 并执行 `chmod +x`；
3. 以 `CMD ["/app/vessel-http-server"]` 作为启动程序。Vessel 从该镜像启动实例时会自动
   运行它，输出显示在「启动命令」面板，连接终端会附着到服务日志。

## 3. 创建实例并访问

在构建结果点「用此构建创建实例」，创建并启动后，到实例详情的「网络 → 端口映射」添加：

| 协议 | 宿主 IP | 宿主端口 | 实例端口 |
| --- | --- | --- | --- |
| TCP | `127.0.0.1` | `18080`（或 `0` 自动选择） | `8080` |

然后在宿主机访问：

```powershell
curl.exe http://127.0.0.1:18080/healthz
curl.exe http://127.0.0.1:18080/api/info
curl.exe "http://127.0.0.1:18080/api/echo?message=hello"
```

也可以在 guest 终端里直接访问 `http://127.0.0.1:8080/healthz`。
