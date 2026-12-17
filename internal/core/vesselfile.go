package core

import (
	"encoding/json"
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode"
)

// VesselfileBase is the special FROM target for go-linux's built-in BusyBox
// system. It is not an OCI image reference.
const VesselfileBase = "vessel-base"

// VesselfileInstruction is one normalized line of a Vesselfile.
// Argv is non-nil only for the JSON (exec) form of RUN, CMD and ENTRYPOINT.
type VesselfileInstruction struct {
	Op   string
	Line int
	Args string
	Argv []string
	JSON bool
}

// VesselfilePlan is a parsed and syntactically validated Vesselfile.
type VesselfilePlan struct {
	Base         string
	Instructions []VesselfileInstruction
}

type vesFileError struct {
	Line int
	Msg  string
}

func (e *vesFileError) Error() string {
	return fmt.Sprintf("Vesselfile 第 %d 行: %s", e.Line, e.Msg)
}

func vfErr(line int, format string, args ...any) error {
	return &vesFileError{Line: line, Msg: fmt.Sprintf(format, args...)}
}

// ParseVesselfile parses the v1 Vesselfile subset. Unknown instructions,
// malformed arguments and ordering mistakes are errors carrying a line number.
func ParseVesselfile(text string) (*VesselfilePlan, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")

	plan := &VesselfilePlan{}
	var buf []string
	start := 0
	flush := func(line int) error {
		raw := strings.TrimSpace(strings.Join(buf, " "))
		buf = nil
		start = 0
		if raw == "" || strings.HasPrefix(raw, "#") {
			return nil
		}
		cut := strings.IndexFunc(raw, unicode.IsSpace)
		op := raw
		args := ""
		if cut >= 0 {
			op = raw[:cut]
			args = strings.TrimSpace(raw[cut:])
		}
		op = strings.ToUpper(op)
		if op == "FROM" {
			if plan.Base != "" {
				return vfErr(line, "只支持一条 FROM")
			}
			if len(plan.Instructions) > 0 {
				return vfErr(line, "FROM 必须是第一条指令")
			}
			parts := strings.Fields(args)
			if len(parts) != 1 {
				return vfErr(line, "FROM 需要一个镜像引用，不能有多余参数（v1 不支持多阶段构建）")
			}
			plan.Base = parts[0]
			return nil
		}
		if plan.Base == "" {
			return vfErr(line, "第一条非注释指令必须是 FROM")
		}
		ins, err := parseVesselfileInstruction(op, args, line)
		if err != nil {
			return err
		}
		plan.Instructions = append(plan.Instructions, ins)
		return nil
	}

	for i, line := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(line)
		if start > 0 && (trimmed == "" || strings.HasPrefix(trimmed, "#")) {
			continue
		}
		if start == 0 {
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			start = lineNo
		}
		trimmedRight := strings.TrimRight(line, " \t")
		if strings.HasSuffix(trimmedRight, "\\") {
			buf = append(buf, strings.TrimSpace(strings.TrimSuffix(trimmedRight, "\\")))
			continue
		}
		buf = append(buf, strings.TrimSpace(line))
		if err := flush(lineNo); err != nil {
			return nil, err
		}
	}
	if start > 0 {
		return nil, vfErr(start, "续行在文件末尾没有结束")
	}
	if plan.Base == "" {
		return nil, vfErr(1, "缺少 FROM 指令")
	}
	return plan, nil
}

func parseVesselfileInstruction(op, args string, line int) (VesselfileInstruction, error) {
	ins := VesselfileInstruction{Op: op, Line: line, Args: args}
	switch op {
	case "ARG":
		words, err := splitVesselfileWords(args)
		if err != nil {
			return ins, vfErr(line, "ARG: %v", err)
		}
		if len(words) != 1 {
			return ins, vfErr(line, "ARG 需要恰好一个 NAME[=default]")
		}
		name, def, has := strings.Cut(words[0], "=")
		if !validEnvName(name) {
			return ins, vfErr(line, "ARG 变量名无效: %q", name)
		}
		// Keep the parsed pieces in Args for the evaluator; the raw text is
		// still useful in logs.
		ins.Args = name
		if has {
			ins.Args = name + "=" + def
		}
	case "ENV":
		if _, err := parseEnvArgs(args); err != nil {
			return ins, vfErr(line, "ENV: %v", err)
		}
	case "WORKDIR":
		if _, err := parseSingleWord(args); err != nil {
			return ins, vfErr(line, "WORKDIR: %v", err)
		}
	case "USER":
		if _, err := parseSingleWord(args); err != nil {
			return ins, vfErr(line, "USER: %v", err)
		}
	case "RUN":
		if strings.HasPrefix(strings.TrimSpace(args), "[") {
			argv, err := parseJSONArgs(args)
			if err != nil {
				return ins, vfErr(line, "RUN: %v", err)
			}
			ins.Argv, ins.JSON = argv, true
		} else if strings.TrimSpace(args) == "" {
			return ins, vfErr(line, "RUN 需要一条命令")
		}
	case "CMD", "ENTRYPOINT":
		if strings.TrimSpace(args) == "" {
			return ins, vfErr(line, "%s 需要一个参数", op)
		}
		if strings.HasPrefix(strings.TrimSpace(args), "[") {
			argv, err := parseJSONArgs(args)
			if err != nil {
				return ins, vfErr(line, "%s: %v", op, err)
			}
			ins.Argv, ins.JSON = argv, true
		}
	case "COPY":
		words, err := splitVesselfileWords(args)
		if err != nil {
			return ins, vfErr(line, "COPY: %v", err)
		}
		if len(words) < 2 {
			return ins, vfErr(line, "COPY 需要至少一个源路径和一个目标路径")
		}
		for _, w := range words {
			if strings.HasPrefix(w, "--") {
				return ins, vfErr(line, "COPY 的选项 %s 不在 v1 支持范围内", w)
			}
			if w == "" {
				return ins, vfErr(line, "COPY 路径不能为空")
			}
		}
	case "EXPOSE":
		if _, err := parseExposeArgs(args); err != nil {
			return ins, vfErr(line, "EXPOSE: %v", err)
		}
	default:
		return ins, vfErr(line, "不支持的指令 %q（v1 支持 FROM/ARG/ENV/WORKDIR/RUN/COPY/USER/EXPOSE/CMD/ENTRYPOINT）", op)
	}
	return ins, nil
}

func parseSingleWord(s string) (string, error) {
	words, err := splitVesselfileWords(s)
	if err != nil {
		return "", err
	}
	if len(words) != 1 || strings.TrimSpace(words[0]) == "" {
		return "", fmt.Errorf("需要恰好一个参数")
	}
	return words[0], nil
}

func parseEnvArgs(s string) ([][2]string, error) {
	words, err := splitVesselfileWords(s)
	if err != nil {
		return nil, err
	}
	if len(words) == 0 {
		return nil, fmt.Errorf("需要 KEY=value")
	}
	pairs := make([][2]string, 0, len(words))
	for _, w := range words {
		key, value, ok := strings.Cut(w, "=")
		if !ok || !validEnvName(key) {
			return nil, fmt.Errorf("需要 KEY=value 形式，变量名无效: %q", w)
		}
		pairs = append(pairs, [2]string{key, value})
	}
	return pairs, nil
}

func validEnvName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

// splitVesselfileWords splits an instruction's arguments like a shell would
// for quoting and backslash escapes. It does not expand variables or run
// command substitution.
func splitVesselfileWords(s string) ([]string, error) {
	var words []string
	var b strings.Builder
	inWord, escaped := false, false
	var quote rune
	for _, r := range s {
		if escaped {
			b.WriteRune(r)
			escaped = false
			inWord = true
			continue
		}
		if quote != 0 {
			switch {
			case quote == '\'' && r == '\'':
				quote = 0
			case quote == '"' && r == '"':
				quote = 0
			case quote == '"' && r == '\\':
				escaped = true
			default:
				b.WriteRune(r)
			}
			continue
		}
		switch {
		case r == '\'' || r == '"':
			quote = r
			inWord = true
		case r == '\\':
			escaped = true
			inWord = true
		case unicode.IsSpace(r):
			if inWord {
				words = append(words, b.String())
				b.Reset()
				inWord = false
			}
		default:
			b.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("引号没有闭合")
	}
	if escaped {
		b.WriteRune('\\')
	}
	if inWord {
		words = append(words, b.String())
	}
	return words, nil
}

func parseJSONArgs(s string) ([]string, error) {
	var argv []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(s)), &argv); err != nil {
		return nil, fmt.Errorf("JSON 参数无效: %w", err)
	}
	if len(argv) == 0 {
		return nil, fmt.Errorf("JSON 参数数组不能为空")
	}
	return argv, nil
}

func parseExposeArgs(s string) ([]string, error) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return nil, fmt.Errorf("需要一个端口")
	}
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		portPart, proto, ok := strings.Cut(f, "/")
		if !ok {
			proto = "tcp"
		}
		proto = strings.ToLower(proto)
		p, err := strconv.Atoi(portPart)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("端口无效: %q", f)
		}
		if proto != "tcp" && proto != "udp" {
			return nil, fmt.Errorf("协议只能是 tcp 或 udp: %q", f)
		}
		out = append(out, fmt.Sprintf("%d/%s", p, proto))
	}
	return out, nil
}

// expandVesselfileVars expands $NAME and ${NAME} with lookup. $$ is a literal
// dollar sign. Undefined variables are an error so typos cannot silently
// produce paths under /.
func expandVesselfileVars(s string, lookup func(string) (string, bool)) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '$' {
			b.WriteByte(s[i])
			i++
			continue
		}
		if i+1 < len(s) && s[i+1] == '$' {
			b.WriteByte('$')
			i += 2
			continue
		}
		start := i
		if i+1 < len(s) && s[i+1] == '{' {
			end := strings.IndexByte(s[i+2:], '}')
			if end < 0 {
				return "", fmt.Errorf("变量引用缺少 }: %q", s[start:])
			}
			name := s[i+2 : i+2+end]
			value, ok := lookup(name)
			if !ok {
				return "", fmt.Errorf("未定义的变量 %s", name)
			}
			b.WriteString(value)
			i += 2 + end + 1
			continue
		}
		j := i + 1
		for j < len(s) && (s[j] == '_' || s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || j > i+1 && s[j] >= '0' && s[j] <= '9') {
			j++
		}
		if j == i+1 {
			b.WriteByte('$')
			i++
			continue
		}
		name := s[i+1 : j]
		value, ok := lookup(name)
		if !ok {
			return "", fmt.Errorf("未定义的变量 %s", name)
		}
		b.WriteString(value)
		i = j
	}
	return b.String(), nil
}

// lookPathInEnv returns the value of key in a KEY=value list (last wins).
func lookPathInEnv(env []string, key string) (string, bool) {
	prefix := key + "="
	value, ok := "", false
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			value, ok = strings.TrimPrefix(kv, prefix), true
		}
	}
	return value, ok
}

func setEnvValue(env []string, key, value string) []string {
	prefix := key + "="
	found := false
	for i := range env {
		if strings.HasPrefix(env[i], prefix) {
			env[i] = prefix + value
			found = true
		}
	}
	if !found {
		env = append(env, prefix+value)
	}
	// Remove older duplicates, keeping the last occurrence.
	out := make([]string, 0, len(env))
	seen := map[string]bool{}
	for i := len(env) - 1; i >= 0; i-- {
		k, _, _ := strings.Cut(env[i], "=")
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, env[i])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func cleanGuestPath(p string) (string, error) {
	if p == "" || strings.ContainsRune(p, '\x00') || strings.Contains(p, "\n") {
		return "", fmt.Errorf("路径无效")
	}
	clean := path.Clean("/" + p)
	return clean, nil
}
