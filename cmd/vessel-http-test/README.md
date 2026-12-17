# vessel-http-test

在 Vessel 的 Linux/arm64 guest 内启动一个小型 HTTP 服务，用于测试端口发布。

## 构建

```powershell
$env:GOOS = "linux"
$env:GOARCH = "arm64"
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-s -w" -o dist\arm64-http-test\vessel-http-test .\cmd\vessel-http-test
```

## 在 guest 里启动

把生成的可执行文件放进实例（例如通过宿主文件夹映射），然后运行：

```sh
chmod +x /tmp/vessel-http-test
/tmp/vessel-http-test -listen 0.0.0.0:8080
```

实例详情 →「网络」→「端口映射」→「添加端口」：

- 协议：TCP
- 宿主 IP：`127.0.0.1`（仅本机）或 `0.0.0.0`（局域网也可访问）
- 宿主端口：例如 `18080`（填 `0` 自动选空闲端口）
- 实例端口：`8080`

添加后，从宿主访问：

```powershell
curl.exe http://127.0.0.1:18080/healthz
curl.exe http://127.0.0.1:18080/api/info
```

或者用浏览器打开 `http://127.0.0.1:18080/`。

## 接口

- `/` HTML 状态页
- `/healthz` 返回 `ok`
- `/api/info` JSON：hostname、GOOS/GOARCH、请求地址和请求头等
- `/api/echo?message=hello` 返回 `echo: hello`
- `/slow?ms=2000` 延迟响应，测试 HTTP 超时/长请求

日志会打印访问者的 `RemoteAddr` 和耗时。在 guest 终端里按 Ctrl+C 优雅关闭服务。
