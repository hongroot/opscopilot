# OPS AGENT 4.0 (opscopilot)

企业级混合云智能运维与多智能体控制平面。当前仓库从 M1 持久化任务底座开始建设；功能状态以 `PROJECT_STATUS.md` 为准。

## 当前实现：M1 task foundation

- Go HTTP API
- Temporal Workflow + Worker
- PostgreSQL task projection and append-only task event history
- Task list/query APIs backed by PostgreSQL
- Durable task submit/query/cancel API
- Next.js control-plane shell with the fixed nine business navigation areas
- Task center connected to PostgreSQL-backed APIs for task creation, listing, cancellation and status polling
- Docker Compose development topology with persistent Temporal SQLite state for server-restart recovery testing
- GitHub Actions Go and Web CI (Go CI provisions PostgreSQL 16 for repository integration tests)

> 安全边界：当前 M1 不执行任何 Kubernetes、云平台或主机变更。仓库已有 RBAC、租户级 ABAC 策略管理、双人审批、计划摘要绑定、审批撤销和审计验证；但策略预览仍是 advisory-only，尚未接入可信资源清单、真实连接器和隔离 Executor，因此变更任务仍明确返回 `blocked`。UI 中未接入的数据源显示为空状态，不填充虚构指标。

## Prerequisites

- Go 1.23+
- Node.js 22+
- Docker Engine + Docker Compose plugin

## Run locally

Start PostgreSQL, Temporal, the Go API, Worker and Next.js UI together:

```bash
docker compose up --build
```


Open:

- Web UI and live task center: http://localhost:3000
- API health: http://localhost:8080/healthz (checks PostgreSQL)
- Task list: http://localhost:8080/api/v1/tasks?limit=25&offset=0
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

The Go CI pipeline provisions PostgreSQL 16 and runs the persistence lifecycle integration test when `DATABASE_URL` is set. The workflow test suite verifies that Temporal runs the task workflow and that the safe-blocked result is persisted by the registered activity. The Compose stack also builds and runs the web UI and proxies `/api/v1/*` to the Go API.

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

The Compose topology uses a local-development PostgreSQL password (`opscopilot_dev`) and Temporal's development server with a persistent SQLite file volume. The SQLite volume is only for local/CI recovery tests; replace development credentials and use a production Temporal deployment before any shared environment. The task database stores tenant-scoped task metadata and tenant-tagged event history, with creator subject attribution. OIDC-backed requests are tenant-filtered; role-to-action authorization is enforced for task operations. Tenant-scoped ABAC rules support project, environment, cluster, resource and label selectors with explicit-deny/default-deny behavior. Policy preview is advisory-only and cannot authorize execution. Change tasks support a durable two-person approval request/decision flow bound to an immutable SHA-256 task-intent digest; the requester cannot approve their own request and approvals do not execute infrastructure changes. The L0–L3 classifier is conservative, and even L3 does not enable execution. Admins can revoke an active approval through an append-only revocation ledger and export/verify tenant audit chains. Request audit intents/outcomes are written to a per-tenant SHA-256 hash chain, and the database rejects audit-row updates/deletes. Execution-time policy enforcement against trusted resource inventory, connector-generated execution-plan binding, external WORM archival, retention policy, external trust anchors and key separation remain in progress.

The Compose topology uses Temporal's development server and is not production deployment architecture. The Compose topology remains development-only. Before production exposure, complete execution-time ABAC enforcement with trusted resource context, connector-resolved execution-plan binding, audit retention and external WORM archival/trust anchors, rate limiting, Vault/KMS integration, production Temporal HA/persistence/backups, real connector security and deployment hardening.
