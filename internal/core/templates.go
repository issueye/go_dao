package core

import "strings"

// Template is one built-in starting point, expressed as a vessel.yaml
// spec so applying it reuses the declarative path.
type Template struct {
	ID          string
	Name        string
	Description string
	Category    string
	YAML        string
}

// Templates returns the built-in template library. Every template
// parses as a valid spec (covered by tests) and uses images with
// linux/arm64 variants.
func Templates() []Template {
	return []Template{
		{
			ID: "alpine-shell", Name: "Alpine 终端", Category: "基础",
			Description: "最小 Alpine 实例，适合快速试命令与脚本。",
			YAML: `instances:
  - name: alpine
    image: alpine:3.22
    memoryMB: 256
    start: true
`,
		},
		{
			ID: "python-dev", Name: "Python 开发", Category: "开发",
			Description: "Python 3.13 + pip，8000 端口发布到本机。",
			YAML: `instances:
  - name: python-dev
    image: python:3.13-alpine
    memoryMB: 1024
    env:
      PYTHONUNBUFFERED: "1"
    ports:
      - guestPort: 8000
        hostPort: 8000
    start: true
`,
		},
		{
			ID: "node-dev", Name: "Node.js 开发", Category: "开发",
			Description: "Node 22，3000 端口发布到本机。",
			YAML: `instances:
  - name: node-dev
    image: node:22-alpine
    memoryMB: 1024
    env:
      NODE_ENV: development
    ports:
      - guestPort: 3000
        hostPort: 3000
    start: true
`,
		},
		{
			ID: "postgres", Name: "PostgreSQL", Category: "数据",
			Description: "PostgreSQL 17，5432 发布到本机回环，默认库 vessel。",
			YAML: `instances:
  - name: postgres
    image: postgres:17-alpine
    memoryMB: 1024
    env:
      POSTGRES_DB: vessel
      POSTGRES_USER: vessel
      POSTGRES_PASSWORD: vessel
    ports:
      - guestPort: 5432
        hostPort: 5432
    start: true
`,
		},
		{
			ID: "redis", Name: "Redis", Category: "数据",
			Description: "Redis 7，6379 发布到本机回环。",
			YAML: `instances:
  - name: redis
    image: redis:7-alpine
    memoryMB: 512
    ports:
      - guestPort: 6379
        hostPort: 6379
    start: true
`,
		},
		{
			ID: "nginx", Name: "Nginx 静态站", Category: "服务",
			Description: "Nginx 1.27，80 发布到本机 8080。",
			YAML: `instances:
  - name: nginx
    image: nginx:1.27-alpine
    memoryMB: 512
    ports:
      - guestPort: 80
        hostPort: 8080
    start: true
`,
		},
		{
			ID: "web-stack", Name: "Web + 数据库组合", Category: "组合",
			Description: "内部网络 app-net：Nginx 前端 + PostgreSQL + Redis，彼此可按别名互访。",
			YAML: `networks:
  - name: app-net
    description: Web 应用内部网络
instances:
  - name: web
    image: nginx:1.27-alpine
    memoryMB: 512
    network: app-net
    aliases: [web]
    ports:
      - guestPort: 80
        hostPort: 8080
    start: true
  - name: db
    image: postgres:17-alpine
    memoryMB: 1024
    network: app-net
    aliases: [db]
    env:
      POSTGRES_DB: vessel
      POSTGRES_USER: vessel
      POSTGRES_PASSWORD: vessel
    start: true
  - name: cache
    image: redis:7-alpine
    memoryMB: 512
    network: app-net
    aliases: [cache]
    start: true
`,
		},
		{
			ID: "sandbox", Name: "隔离沙盒", Category: "基础",
			Description: "内置基础系统、无网络，适合跑不可信脚本。",
			YAML: `instances:
  - name: sandbox
    memoryMB: 512
    start: true
`,
		},
	}
}

// FindTemplate looks up a template by ID or name (case-insensitive).
func FindTemplate(idOrName string) (Template, bool) {
	for _, t := range Templates() {
		if strings.EqualFold(t.ID, idOrName) || strings.EqualFold(t.Name, idOrName) {
			return t, true
		}
	}
	return Template{}, false
}
