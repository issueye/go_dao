# vessel-pty-test

一个在 Vessel 的 Linux/arm64 guest 中使用的交互式 PTY 测试程序。

它会检查伪终端（TTY）、报告终端尺寸和 `TERM`，并演示颜色、宽字符、光标/回车重绘、
`SIGWINCH`（窗口 resize）与捕获 `SIGINT`（Ctrl+C）后继续运行。

## 构建

```powershell
$env:GOOS = "linux"
$env:GOARCH = "arm64"
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-s -w" -o dist\arm64-pty-test\vessel-pty-test .\cmd\vessel-pty-test
```

`dist/arm64-pty-test/vessel-pty-test` 就是可直接放进 Vessel guest 的静态 ELF arm64
可执行文件。`dist/` 被 Git 忽略，源码才在版本控制里；可在需要时用上面的命令重建。

## 在 Vessel 中运行

1. 用宿主文件夹映射把这个文件映射进实例，或在 guest 中把它放到 `/tmp`。
2. 在「连接终端」中运行：

   ```sh
   chmod +x /tmp/vessel-pty-test
   /tmp/vessel-pty-test
   ```

3. 按提示测试：
   - `help`、`size`、`color`、`cursor`、`clear`、`title`、`exit`；
   - 在提示符处输入任意文字后按 Ctrl+C，应该出现 `[SIGINT] ... still alive`；
   - 拖拽窗口改变大小，应该出现 `[SIGWINCH] window is now ...`；
   - 普通的逐行输入、退格、方向键、Tab 等由 guest 的 PTY 和终端行编辑处理。

程序不是 TTY 运行时（例如直接从宿主管道运行）会打印诊断并以状态码 2 退出。
