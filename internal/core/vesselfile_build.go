package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	golinux "github.com/goccy/go-linux"
	golinuxnet "github.com/goccy/go-linux/net"
)

// VesselfileBuildOptions controls one Vesselfile build.
type VesselfileBuildOptions struct {
	ContextDir   string
	Args         map[string]string
	AllowNetwork bool
	NoCache      bool
	MemoryMB     int
	ImageFile    string
	Progress     func(VesselfileProgress)
}

// VesselfileProgress is a lightweight progress notice. Step is 0 for the
// preparation, or the 1-based instruction number; Done reports that the
// instruction has finished successfully.
type VesselfileProgress struct {
	Step    int
	Total   int
	Message string
	Done    bool
}

// VesselfileImageConfig is the image metadata written to the generated OCI
// image and shown in the build summary.
type VesselfileImageConfig struct {
	Env          []string `json:"env,omitempty"`
	WorkingDir   string   `json:"workingDir,omitempty"`
	User         string   `json:"user,omitempty"`
	ExposedPorts []string `json:"exposedPorts,omitempty"`
	Entrypoint   []string `json:"entrypoint,omitempty"`
	Cmd          []string `json:"cmd,omitempty"`
}

// VesselfileBuildResult is returned even on a failed build when the failure
// happened after parsing: Log and Steps tell the UI what ran.
type VesselfileBuildResult struct {
	ImageFile   string
	ImageDigest string
	ImageSize   int64
	Config      VesselfileImageConfig
	Log         string
	Steps       int
	Duration    time.Duration
	Base        string
	Cached      bool
}

// BuildVesselfile parses text, runs its instructions in a temporary go-linux
// machine, and exports the modified root filesystem as a converted image at
// opts.ImageFile. The machine is not entered in Manager.live, has no mounts
// and does not join any internal network.
func (m *Manager) BuildVesselfile(ctx context.Context, text string, opts VesselfileBuildOptions) (result VesselfileBuildResult, err error) {
	started := time.Now()
	var log strings.Builder
	total := 0
	defer func() {
		result.Log = log.String()
		result.Duration = time.Since(started)
		result.Steps = total
	}()
	addLog := func(format string, args ...any) {
		fmt.Fprintf(&log, format+"\n", args...)
	}
	report := func(step int, message string, done bool) {
		if opts.Progress != nil {
			opts.Progress(VesselfileProgress{Step: step, Total: total, Message: message, Done: done})
		}
	}

	plan, err := ParseVesselfile(text)
	if err != nil {
		addLog("解析失败: %v", err)
		return result, err
	}
	total = len(plan.Instructions)
	result.Base = plan.Base
	if strings.TrimSpace(opts.ImageFile) == "" {
		return result, errors.New("构建输出路径为空")
	}
	if opts.MemoryMB <= 0 {
		opts.MemoryMB = 512
	}

	contextDir := strings.TrimSpace(opts.ContextDir)
	if contextDir == "" {
		contextDir, err = defaultBuildContext()
		if err != nil {
			return result, err
		}
	}

	report(0, "准备基础镜像 "+plan.Base, false)
	addLog("==> 基础镜像 %s", plan.Base)

	cacheKey := ""
	if opts.NoCache {
		addLog("==> 构建缓存: 已禁用（NoCache）")
	} else if opts.AllowNetwork {
		addLog("==> 构建缓存: 允许外网的构建不使用缓存")
	} else if key, keyErr := m.buildCacheKey(plan, opts, contextDir); keyErr != nil {
		addLog("==> 构建缓存: 计算缓存键失败，跳过缓存: %v", keyErr)
	} else {
		cacheKey = key
		if entry, hit := m.lookupBuildCache(key, opts.ImageFile); hit {
			result.ImageFile = opts.ImageFile
			result.ImageSize = entry.Size
			result.ImageDigest = entry.Digest
			result.Config = entry.Config
			result.Cached = true
			addLog("==> 构建缓存命中 %s，跳过构建机", key[:12])
			report(total, "构建缓存命中", true)
			return result, nil
		}
		addLog("==> 构建缓存未命中 %s", key[:12])
	}

	var baseImage golinux.Image
	baseConfig := golinux.ImageConfig{WorkingDir: "/"}
	if plan.Base != VesselfileBase {
		img, err := m.openCachedOrPullImage(ctx, plan.Base)
		if err != nil {
			addLog("拉取基础镜像失败: %v", err)
			return result, fmt.Errorf("拉取基础镜像 %s 失败: %w", plan.Base, err)
		}
		defer img.Close()
		baseImage = img
		baseConfig = img.Config()
		if baseConfig.WorkingDir == "" {
			baseConfig.WorkingDir = "/"
		}
	}

	envList := append([]string(nil), baseConfig.Env...)
	argValues := map[string]string{}
	exposed := map[string]bool{}
	for _, p := range baseConfig.ExposedPorts {
		exposed[p] = true
	}
	workdir := path.Clean(baseConfig.WorkingDir)
	if workdir == "." || workdir == "" {
		workdir = "/"
	}
	user := baseConfig.User
	entrypoint := append([]string(nil), baseConfig.Entrypoint...)
	cmdline := append([]string(nil), baseConfig.Cmd...)

	lookup := func(name string) (string, bool) {
		if v, ok := lookPathInEnv(envList, name); ok {
			return v, true
		}
		v, ok := argValues[name]
		return v, ok
	}

	cfg := golinux.Config{
		Image: baseImage,
		Limits: golinux.Limits{
			MemoryBytes: uint64(opts.MemoryMB) << 20,
		},
		System: golinux.SystemConfig{RandomizeAddresses: true},
	}
	if opts.AllowNetwork {
		cfg.Network.Allow = []*golinuxnet.AllowPolicy{golinuxnet.AllowAll()}
		addLog("==> 构建期网络: 允许访问外网")
	} else {
		addLog("==> 构建期网络: 关闭")
	}

	vm, err := golinux.New(cfg)
	if err != nil {
		addLog("启动构建机失败: %v", err)
		return result, fmt.Errorf("启动构建机失败: %w", err)
	}
	defer vm.Close() //nolint:errcheck // the build is done; its result is reported

	for i, ins := range plan.Instructions {
		step := i + 1
		if err := ctx.Err(); err != nil {
			return result, err
		}
		label := vesStepLabel(ins)
		addLog("==> [%d/%d] %s", step, total, label)
		report(step, label, false)

		switch ins.Op {
		case "ARG":
			name, def, has := strings.Cut(ins.Args, "=")
			if v, ok := opts.Args[name]; ok {
				argValues[name] = v
			} else if has {
				argValues[name] = def
			} else {
				argValues[name] = ""
			}
		case "ENV":
			pairs, _ := parseEnvArgs(ins.Args)
			expanded := make([][2]string, 0, len(pairs))
			for _, p := range pairs {
				v, e := expandVesselfileVars(p[1], lookup)
				if e != nil {
					return result, vfErr(ins.Line, "ENV: %v", e)
				}
				expanded = append(expanded, [2]string{p[0], v})
			}
			for _, p := range expanded {
				envList = setEnvValue(envList, p[0], p[1])
			}
		case "WORKDIR":
			w, e := parseSingleWord(ins.Args)
			if e != nil {
				return result, vfErr(ins.Line, "WORKDIR: %v", e)
			}
			w, e = expandVesselfileVars(w, lookup)
			if e != nil {
				return result, vfErr(ins.Line, "WORKDIR: %v", e)
			}
			if !strings.HasPrefix(w, "/") {
				w = path.Join(workdir, w)
			}
			workdir = path.Clean(w)
			if _, e := vm.Exec(ctx, "mkdir", "-p", workdir); e != nil {
				addLog("创建 WORKDIR 失败: %v", e)
				return result, fmt.Errorf("第 %d 步 WORKDIR 创建 %s 失败: %w", step, workdir, e)
			}
		case "RUN":
			argv := ins.Argv
			if !ins.JSON {
				argv = []string{"/bin/sh", "-c", ins.Args}
			}
			env := append([]string(nil), envList...)
			for k, v := range argValues {
				if _, ok := lookPathInEnv(envList, k); !ok {
					env = append(env, k+"="+v)
				}
			}
			stdout := &buildCapBuffer{limit: 2 << 20}
			stderr := &buildCapBuffer{limit: 2 << 20}
			cmd := vm.Command(argv[0], argv[1:]...)
			cmd.Env, cmd.Dir, cmd.User = env, workdir, user
			cmd.Stdout, cmd.Stderr = stdout, stderr
			stepCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			runErr := cmd.Run(stepCtx)
			if stepCtx.Err() == context.DeadlineExceeded && ctx.Err() == nil {
				runErr = fmt.Errorf("RUN 超过 10 分钟")
			}
			cancel()
			appendBuildOutput(&log, stdout, stderr)
			if runErr != nil {
				addLog("RUN 失败: %v", runErr)
				return result, fmt.Errorf("第 %d 步 RUN 失败: %w", step, runErr)
			}
		case "COPY":
			if e := copyFromBuildContext(ctx, vm, ins, contextDir, workdir, lookup); e != nil {
				addLog("COPY 失败: %v", e)
				return result, fmt.Errorf("第 %d 步 COPY 失败: %w", step, e)
			}
		case "USER":
			w, e := parseSingleWord(ins.Args)
			if e != nil {
				return result, vfErr(ins.Line, "USER: %v", e)
			}
			w, e = expandVesselfileVars(w, lookup)
			if e != nil {
				return result, vfErr(ins.Line, "USER: %v", e)
			}
			user = w
		case "EXPOSE":
			words := strings.Fields(ins.Args)
			for i := range words {
				v, e := expandVesselfileVars(words[i], lookup)
				if e != nil {
					return result, vfErr(ins.Line, "EXPOSE: %v", e)
				}
				words[i] = v
			}
			ports, e := parseExposeArgs(strings.Join(words, " "))
			if e != nil {
				return result, vfErr(ins.Line, "EXPOSE: %v", e)
			}
			for _, p := range ports {
				exposed[p] = true
			}
		case "CMD", "ENTRYPOINT":
			argv := ins.Argv
			if ins.JSON {
				expanded := make([]string, 0, len(argv))
				for _, a := range argv {
					v, e := expandVesselfileVars(a, lookup)
					if e != nil {
						return result, vfErr(ins.Line, "%s: %v", ins.Op, e)
					}
					expanded = append(expanded, v)
				}
				argv = expanded
			} else {
				v, e := expandVesselfileVars(ins.Args, lookup)
				if e != nil {
					return result, vfErr(ins.Line, "%s: %v", ins.Op, e)
				}
				argv = []string{"/bin/sh", "-c", v}
			}
			if ins.Op == "CMD" {
				cmdline = argv
			} else {
				entrypoint = argv
			}
		default:
			return result, vfErr(ins.Line, "不支持的指令 %q", ins.Op)
		}
		report(step, label, true)
	}

	addLog("==> 清理临时进程并同步 rootfs")
	_ = vm.KillImagePrograms(ctx)
	_, _ = vm.Exec(ctx, "sync")

	ports := make([]string, 0, len(exposed))
	for p := range exposed {
		ports = append(ports, p)
	}
	sort.Strings(ports)
	result.Config = VesselfileImageConfig{
		Env:          append([]string(nil), envList...),
		WorkingDir:   workdir,
		User:         user,
		ExposedPorts: ports,
		Entrypoint:   append([]string(nil), entrypoint...),
		Cmd:          append([]string(nil), cmdline...),
	}

	report(total, "导出 rootfs 为 OCI 镜像", false)
	addLog("==> 导出 rootfs 并生成 OCI 镜像")
	n, digest, e := exportVesselfileImage(ctx, vm, result.Config, opts.ImageFile)
	if e != nil {
		addLog("导出镜像失败: %v", e)
		return result, e
	}
	result.ImageFile = opts.ImageFile
	result.ImageSize = n
	result.ImageDigest = digest
	m.storeBuildCache(cacheKey, result)
	report(total, "构建完成", true)
	addLog("构建完成: %d 字节, %s", n, digest)
	return result, nil
}

func defaultBuildContext() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("取得构建上下文目录失败: %w", err)
	}
	return wd, nil
}

func vesStepLabel(ins VesselfileInstruction) string {
	text := ins.Op
	arg := strings.TrimSpace(ins.Args)
	if len(arg) > 0 {
		arg = strings.ReplaceAll(arg, "\n", " ")
		if len(arg) > 110 {
			arg = arg[:110] + "…"
		}
		text += " " + arg
	}
	return text
}

type buildCapBuffer struct {
	bytes.Buffer
	limit     int
	truncated bool
}

func (b *buildCapBuffer) Write(p []byte) (int, error) {
	room := b.limit - b.Len()
	if room > 0 {
		if len(p) > room {
			_, _ = b.Buffer.Write(p[:room])
			b.truncated = true
		} else {
			_, _ = b.Buffer.Write(p)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

func appendBuildOutput(log *strings.Builder, stdout, stderr *buildCapBuffer) {
	if s := strings.TrimRight(stdout.String(), "\n"); s != "" {
		for _, line := range strings.Split(s, "\n") {
			log.WriteString("  | " + line + "\n")
		}
	}
	if s := strings.TrimRight(stderr.String(), "\n"); s != "" {
		for _, line := range strings.Split(s, "\n") {
			log.WriteString("  ! " + line + "\n")
		}
	}
	if stdout.truncated || stderr.truncated {
		log.WriteString("  | （输出过大，已截断）\n")
	}
}
