# Agentic RAG 企业知识库

依据 `docs/开发规范与技术选型.md` 初始化的 React + Go 工程基线。

## 目录

```text
apps/web/                          React 19 + TypeScript strict + Vite
apps/api/                          Go + Gin，API / Worker 入口
apps/TeamFlow/                     原 TeamFlow 独立 Go 模块，迁移参考
backend/                           原 Python Agent，保持原样
archive/frontend-legacy-20260921/   原 Vue 前端，完整本地归档
docs/                              技术选型与开发规范
```

归档目录默认被 Git 忽略，旧源码与依赖仍保留在磁盘中。不要删除唯一备份。

当前包路径、引用修复与后续目录建议见[目录结构与引用维护](docs/目录结构与引用维护.md)。

## Monorepo 与交付

根目录提供跨应用验证命令；每个部署单元仍独立拥有自己的依赖与构建配置：

```powershell
# 首次使用时先安装前端锁定依赖
cd apps/web
npm ci
cd ../..

npm run check
```

GitHub Actions 会在 `main` 的推送和拉取请求上运行 Web、Go API 与 Python Agent 门禁。
推送 `v*` 标签将构建并发布 GitHub Release 产物。当前执行配置见
[CI](.github/workflows/ci.yml) 与 [Release](.github/workflows/release.yml)。

## 本地启动

### Docker MySQL 与 Redis

Windows 使用 Docker Desktop 的 Linux 容器模式。首次启用 WSL / 虚拟机平台后，必须重启系统才能启动 Docker 引擎。
本地 `.env.docker.local`（被 Git 忽略）配置 `MYSQL_ROOT_PASSWORD` 和 `MYSQL_APP_PASSWORD`；后者须与 `apps/api/.env` 中 `app` 用户的数据库密码一致，Python 的 `backend/.env` 使用对应的 MySQL 账号密码。

```powershell
npm run infra:up
```

Compose 固定 MySQL 8.4.9 和 Redis 7.4.12，端口仅绑定本机，数据保存到独立命名卷。
空 MySQL 数据卷首次启动时，自动在 `agentic_rag_dev` 应用 Go 的三条现有迁移，并将根目录已有的 `agentic_rag.sql` 导入独立的 `agentic_rag` 库；须先准备此本地备份文件。已有数据卷不会再次导入或重新迁移，也不会自动写入演示账号。
停止使用 `npm run infra:down`；保留数据卷，勿使用 `down -v`。
初始化失败时先查看 `docker compose --env-file .env.docker.local -f compose.dev.yaml logs mysql`，修正配置并检查已有表后再处理，不删除数据卷来掩盖失败。

Elasticsearch 继续使用项目上一级目录的 `elasticsearch-9.5.4`；`backend/.env` 的 `ES_CA_CERT` 应指向该目录 `config/certs/http_ca.crt` 的实际绝对路径。
依赖就绪后，根目录运行 `npm run dev` 启动 Web / Go，另一个终端运行 `npm run agent:dev` 启动 Python Agent。

### 应用进程

环境：Node.js 22.12+（已验证 24.20.0）、Go 1.26+（已验证 1.26.4）。
安装前端依赖、准备好 Go 的本地 `.env` 和开发数据库后，在根目录运行 `npm run dev` 可同时启动前后端；任一进程退出时会停止本次启动的另一进程，Ctrl+C 同时停止两者。也可分别开启终端执行以下命令。

终端一：

```powershell
cd apps/api
go mod download
go run ./cmd/api -config config.yaml
```

终端二：

```powershell
cd apps/web
npm ci
npm run dev
```

打开 http://127.0.0.1:5173（前端 Vite）。Go 开发配置监听 `127.0.0.1:7800`，可在根目录用 `npm run go:dev` 启动。
Vite 默认将 `/api` 转发至 `http://127.0.0.1:7800`；如需连接其他 Go 端口，在 `apps/web/.env.local`
设置 `API_PROXY_TARGET`，然后重启 Vite。
本机 `8080` 已被 `ApplicationWebServer` 占用，其 HTML 404 并非 Go 登录接口的响应。开发配置与 Vite 代理统一使用独立的 `7800`，避免 `localhost` 在 IPv4/IPv6 之间解析到不同服务。浏览器请求仍保持同源 `/api/v1/...`，由 Vite 转发。
Go 的 `apps/api/config.yaml` 指定加载本地 `.env` 并选择独立开发库；
进程环境变量优先级最高；如改动 `API_ADDR`，须同步修改 Vite 的 `API_PROXY_TARGET`。可用 `curl.exe -i -X POST http://127.0.0.1:5173/api/v1/auth/login -H 'Content-Type: application/json' -H 'Origin: http://127.0.0.1:5173' -H 'X-CSRF-Guard: 1' --data '{}'` 验证代理：应收到 Go 的 JSON 400 参数校验错误，而非 HTML 404。
凭据设置、完整字段和生产启动方式见 [`apps/api/README.md`](apps/api/README.md#配置加载)。
生产静态文件由 `npm run build` 输出到 `apps/web/dist`；实际部署需配置同源 `/api` 反向代理。

## 核心功能演示（2026-11-24）

前端已接入当前 Go 公开核心接口：注册/登录、团队/项目/任务 CRUD、分页、任务版本冲突处理，以及聊天会话/历史/SSE。打开 `/login` 登录；`/app/teams` 依次进入团队→项目→任务，`/chat` 查看问答。登录、协作及问答共用浅色基础框架。访问令牌仅存内存，刷新页面通过 HttpOnly Cookie 恢复登录；会话最长 7 天，同账号新登录使旧设备下线，退出同时撤销服务端会话。

Go 使用独立开发库 `agentic_rag_dev`，准备方式见 [`apps/api/scripts/README.md`](apps/api/scripts/README.md)。现有本地种子账号 `alice` / `DevPassw0rd!` 仅用于开发演示。根目录运行 `npm run dev`，或分别运行 `npm run go:dev` 和 `npm run web:dev`；Web 监听 `127.0.0.1:5173` 并代理 API 到 `127.0.0.1:7800`。聊天还需准备并启动 Python Agent 及 MySQL/ES/模型配置；依赖未就绪时会显示真实后端错误。

知识库、数据源、检索测试、历史日志页面保留静态预览，不计入本轮真实功能。当前后端也不提供成员管理、任务状态流转或负责人分配的公开接口。

真实 HTTP 与 React DOM 联调已覆盖协作主流程和登录恢复、并发续期、退出撤销、错误密码、503、迟到响应隔离；类型检查、生产构建和 Go vet/test/build 的历史验证通过。2026-12-01 按用户要求删除与当前鉴权和业务页面不匹配的旧路由测试及两份旧 E2E 文件，保留 HTTP 与服务连通性测试（共 4 条）。Web CI 继续执行类型检查、现有单元测试和生产构建，仅在存在 E2E 用例文件时安装 Chromium 并运行 E2E；当前没有自动路由或浏览器旅程回归覆盖，真实浏览器/模型问答仍未验收。主包仍有超过 500 kB 的构建提示。完整证据与限制见 [`docs/TeamFlow前端功能实现完成清单.md`](docs/TeamFlow前端功能实现完成清单.md)。以下初始化记录属于历史基线，不代表当前全部功能状态。

手动验收：打开 `/app/teams`，未登录时应进入登录页；注册后登录应回到团队列表；刷新仍保持身份；打开 `/chat` 应保留同一侧栏；点击退出后刷新仍显示登录页。手机检查菜单开关、Escape 关闭及表单可用性。现有演示页面收纳到“功能演示”，内容仍是样例，不属于真实管理能力。

## 已完成的初始化

- React Router 懒加载、TanStack Query Provider、统一 HTTP 响应类型与取消信号。
- Tailwind CSS 和基础样式；预留文档指定的业务模块目录。
- 安装并锁定 Zustand、ECharts、Vitest、React Testing Library、Playwright，尚未实现聊天状态或统计图表。
- Gin API、Zap 结构化日志、请求 ID、统一 JSON 错误、优雅关闭。
- GORM/MySQL、Redis、RabbitMQ 的依赖与注入边界，尚未建立连接。
- OpenAPI 健康检查契约、单元测试、浏览器冒烟测试及 CI。

`GET /api/v1/health/live` 返回 200；`GET /api/v1/health/ready` 当前固定返回 503，
因为业务依赖尚未接入。Worker 入口执行 `go run ./cmd/worker` 会明确提示未实现并退出，
不会消费消息。依赖版本见 `package.json` / `package-lock.json` 和 `go.mod` / `go.sum`。

## 验证

```powershell
cd apps/web
npm run typecheck
npm test
npm run build
# 恢复适配当前业务的 E2E 用例后，再安装 Chromium 并运行：
node node_modules/@playwright/test/cli.js install chromium
npm run test:e2e
```

```powershell
cd apps/api
go test ./...
go vet ./...
go build ./...
```

当前保留的前端单元测试覆盖 HTTP 响应解包、取消信号、HTTP 错误及服务连接成功/失败；后端测试验证真实路由的状态码与响应。
旧浏览器冒烟和 TeamFlow 占位旅程用例已删除；当前直接执行 `npm run test:e2e` 会因没有用例而失败，不应将 CI 跳过 E2E 视为浏览器验收通过。后续按技术规范完善资源映射、AgentClient/SSE、上传、
可靠任务和 Compose；不得将预留目录或已安装依赖理解为业务能力已完成。
Python 代码和依赖未改动，旧流程运行仍沿用 `backend` 的现有配置。

初始化验证结果：前端 3 项单元测试、TypeScript 检查和生产构建通过；Go 测试、
vet 和编译通过。本机 Playwright 缺少匹配版本的 Chromium，下载未获授权，
浏览器冒烟测试尚未通过验证。npm scripts 直接调用 Node 入口，以兼容本项目路径中的 `&&`。
