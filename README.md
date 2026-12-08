# OPS AGENT 4.0 (opscopilot)

企业级混合云智能运维与多智能体控制平面。当前仓库从 M1 持久化任务底座开始建设；功能状态以 `PROJECT_STATUS.md` 为准。

## 当前实现：M1 task foundation

- Go HTTP API
- Temporal Workflow + Worker
- Durable task submit/query/cancel API
- Next.js control-plane shell with the fixed nine business navigation areas
- Docker Compose development topology
- GitHub Actions Go and Web CI

> 安全边界：当前 M1 不执行任何 Kubernetes、云平台或主机变更。由于尚未配置真实连接器、Policy Engine、审批和隔离执行身份，任务会明确返回 `blocked`，不会伪装成已经完成运维操作。UI 中未接入的数据源显示为空状态，不填充虚构指标。

## Prerequisites

- Go 1.23+
- Node.js 22+
- Docker Engine + Docker Compose plugin

## Run locally

Start Temporal and the Go API/worker:

```bash
docker compose up --build
```

Start the web app in another terminal:

```bash
cd web
npm install
npm run dev
```

Open:

- Web UI: http://localhost:3000
- API health: http://localhost:8080/healthz
- Temporal UI: http://localhost:8088

Create a task:

```bash
curl -sS http://localhost:8080/api/v1/tasks \
  -H 'Content-Type: application/json' \
  -d '{"type":"diagnostic","description":"Inspect production cluster health"}'
```

The response includes a `task.id`. Query it:

```bash
curl -sS http://localhost:8080/api/v1/tasks/<task-id>
```

Request cancellation:

```bash
curl -X POST http://localhost:8080/api/v1/tasks/<task-id>/cancel
```

Supported task types: `diagnostic`, `recommendation`, `change`. The `change` type is only accepted into the durable workflow at this stage; no change is executed.

## Development checks

```bash
go mod tidy
go test ./...
go build ./cmd/opscopilot
```

```bash
cd web
npm install
npm run typecheck
npm run build
```

## Project documents

- [Master development prompt](MASTER_DEVELOPMENT_PROMPT.md)
- [Project status](PROJECT_STATUS.md)
- [Architecture](ARCHITECTURE.md)
- [Roadmap](ROADMAP.md)
- [Changelog](CHANGELOG.md)

## Important

The Compose topology uses Temporal's development server and is not production deployment architecture. Before exposing the API outside a trusted development network, implement OIDC authentication, tenant isolation, RBAC/ABAC, rate limiting, durable audit storage, secrets management, and production Temporal persistence.
