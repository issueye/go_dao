package app

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"vessel/internal/core"

	"vessel/internal/formatx"
)

// Headless CLI: vessel <command> operates on the same workspace as
// the desktop app (VESSEL_DATA_DIR overrides). Instances live in
// process memory, so exec/run start the instance, run, and stop it
// within one invocation; long-running instances belong to the
// desktop app or an MCP session.

const cliUsage = `Vessel — 本地 Linux 运行时工作台

用法:
  vessel                      打开桌面应用
  vessel --mcp-stdio          MCP stdio 服务（无头）
  vessel <命令> [参数]         命令行模式（无头，共享桌面工作区）

命令:
  list                        列出实例
  create <名称> [--image 引用] [--memory MB]  创建实例
  rm <名称>                   删除实例配置
  exec <名称> -- <命令...>     启动实例、执行命令、停止（一次性）
  images                      列出镜像缓存
  pull <引用>                 拉取 OCI 镜像
  apply -f <vessel.yaml>      应用声明式规格（- 表示 stdin）
  export-spec                 导出工作区为 vessel.yaml
  templates                   列出内置模板
  apply-template <ID>         应用内置模板
  version                     显示版本
  help                        显示本帮助

环境变量: VESSEL_DATA_DIR 指定工作区目录。
注意: 实例运行状态在进程内存中；CLI 的 exec 为一次性启动执行，
长期运行请用桌面应用或 MCP。不要与桌面应用同时写同一工作区。
`

func isCLICommand(arg string) bool {
	switch arg {
	case "list", "ps", "create", "rm", "exec", "run", "images", "pull",
		"apply", "export-spec", "templates", "apply-template",
		"version", "--version", "-v", "help", "--help", "-h":
		return true
	}
	return false
}

func runCLI(args []string) int {
	if len(args) == 0 {
		fmt.Print(cliUsage)
		return 0
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "--help", "-h":
		fmt.Print(cliUsage)
		return 0
	case "version", "--version", "-v":
		fmt.Printf("Vessel %s\n", core.AppVersion)
		return 0
	case "templates":
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "ID\t名称\t分类\t说明")
		for _, t := range core.Templates() {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", t.ID, t.Name, t.Category, t.Description)
		}
		_ = w.Flush()
		return 0
	}

	a, cleanup, err := bootstrapHeadless()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vessel:", err)
		return 1
	}
	defer cleanup()
	ctx := context.Background()

	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "vessel:", err)
		return 1
	}
	find := func(name string) *core.MachineSpec {
		for i := range a.state.Machines {
			if strings.EqualFold(a.state.Machines[i].Name, name) || a.state.Machines[i].ID == name {
				return &a.state.Machines[i]
			}
		}
		return nil
	}

	switch cmd {
	case "list", "ps":
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "名称\t镜像\t内存\tIP\t网络")
		netName := map[string]string{}
		for _, n := range a.state.Networks {
			netName[n.ID] = n.Name
		}
		machines := append([]core.MachineSpec(nil), a.state.Machines...)
		sort.Slice(machines, func(i, j int) bool { return machines[i].Name < machines[j].Name })
		for _, m := range machines {
			fmt.Fprintf(w, "%s\t%s\t%dMB\t%s\t%s\n", m.Name, m.ImageText(), m.MemoryMB, m.IPAddress, netName[m.NetworkID])
		}
		_ = w.Flush()
		return 0
	case "create":
		if len(rest) == 0 {
			return fail(fmt.Errorf("用法: vessel create <名称> [--image 引用] [--memory MB]"))
		}
		name := rest[0]
		if find(name) != nil {
			return fail(fmt.Errorf("实例 %q 已存在", name))
		}
		spec := core.MachineSpec{ID: core.NewID("machine"), Name: name, MemoryMB: 512, CreatedAt: time.Now()}
		for i := 1; i < len(rest); i++ {
			switch rest[i] {
			case "--image":
				i++
				if i < len(rest) {
					spec.ImageRef = rest[i]
				}
			case "--memory":
				i++
				if i < len(rest) {
					fmt.Sscanf(rest[i], "%d", &spec.MemoryMB)
				}
			default:
				return fail(fmt.Errorf("未知参数 %q", rest[i]))
			}
		}
		a.state.Machines = append(a.state.Machines, spec)
		core.NormalizeState(&a.state)
		a.saveState()
		fmt.Printf("已创建实例 %s\n", name)
		return 0
	case "rm":
		if len(rest) == 0 {
			return fail(fmt.Errorf("用法: vessel rm <名称>"))
		}
		m := find(rest[0])
		if m == nil {
			return fail(fmt.Errorf("实例 %q 不存在", rest[0]))
		}
		kept := a.state.Machines[:0]
		for _, other := range a.state.Machines {
			if other.ID != m.ID {
				kept = append(kept, other)
			}
		}
		a.state.Machines = kept
		core.NormalizeState(&a.state)
		a.saveState()
		fmt.Printf("已删除实例 %s\n", rest[0])
		return 0
	case "exec", "run":
		if len(rest) < 2 {
			return fail(fmt.Errorf("用法: vessel exec <名称> -- <命令...>"))
		}
		m := find(rest[0])
		if m == nil {
			return fail(fmt.Errorf("实例 %q 不存在（先 vessel create 或 apply）", rest[0]))
		}
		argv := rest[1:]
		if argv[0] == "--" {
			argv = argv[1:]
		}
		if len(argv) == 0 {
			return fail(fmt.Errorf("缺少要执行的命令"))
		}
		spec := *m
		startCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		_, err := a.engine.Start(startCtx, spec)
		cancel()
		if err != nil {
			return fail(fmt.Errorf("启动 %s 失败: %w", spec.Name, err))
		}
		defer func() { _ = a.engine.Stop(spec.ID) }()
		result, err := a.engine.Exec(ctx, spec.ID, strings.Join(argv, " "))
		if err != nil {
			return fail(err)
		}
		fmt.Print(result.Stdout)
		fmt.Fprint(os.Stderr, result.Stderr)
		return result.ExitCode
	case "images":
		images, err := a.engine.Images()
		if err != nil {
			return fail(err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "引用\t大小\tID")
		for _, img := range images {
			fmt.Fprintf(w, "%s\t%s\t%s\n", strings.Join(img.References, ", "), formatx.Bytes(img.Size), shortenHash(img.ID, 12))
		}
		_ = w.Flush()
		return 0
	case "pull":
		if len(rest) == 0 {
			return fail(fmt.Errorf("用法: vessel pull <引用>"))
		}
		pullCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		if err := a.engine.PullImage(pullCtx, rest[0]); err != nil {
			return fail(err)
		}
		fmt.Printf("已拉取 %s\n", rest[0])
		return 0
	case "apply":
		path := ""
		for i := 0; i < len(rest); i++ {
			if rest[i] == "-f" && i+1 < len(rest) {
				path = rest[i+1]
				i++
			}
		}
		if path == "" {
			return fail(fmt.Errorf("用法: vessel apply -f <vessel.yaml>"))
		}
		var raw []byte
		var err error
		if path == "-" {
			raw, err = readAllStdin()
		} else {
			raw, err = os.ReadFile(path)
		}
		if err != nil {
			return fail(err)
		}
		result, err := a.applySpecText(string(raw))
		if err != nil {
			return fail(err)
		}
		fmt.Printf("已应用: 网络 +%d/~%d，实例 +%d/~%d\n",
			len(result.CreatedNetworks), len(result.UpdatedNetworks),
			len(result.CreatedInstances), len(result.UpdatedInstances))
		return 0
	case "export-spec":
		text, err := core.ExportSpec(&a.state)
		if err != nil {
			return fail(err)
		}
		fmt.Print(text)
		return 0
	case "apply-template":
		if len(rest) == 0 {
			return fail(fmt.Errorf("用法: vessel apply-template <ID>"))
		}
		tmpl, ok := core.FindTemplate(rest[0])
		if !ok {
			return fail(fmt.Errorf("模板 %q 不存在（vessel templates 查看）", rest[0]))
		}
		result, err := a.applySpecText(tmpl.YAML)
		if err != nil {
			return fail(err)
		}
		fmt.Printf("已应用模板 %s: 实例 +%d/~%d\n", tmpl.ID,
			len(result.CreatedInstances), len(result.UpdatedInstances))
		return 0
	}
	fmt.Fprintf(os.Stderr, "vessel: 未知命令 %q\n\n%s", cmd, cliUsage)
	return 2
}

func readAllStdin() ([]byte, error) {
	var buf strings.Builder
	tmp := make([]byte, 32<<10)
	for {
		n, err := os.Stdin.Read(tmp)
		buf.Write(tmp[:n])
		if err != nil {
			break
		}
	}
	return []byte(buf.String()), nil
}
