# OPS AGENT 4.0 (opscopilot)

企业级混合云智能运维与多智能体控制平面。当前仓库从 M1 持久化任务底座开始建设；功能状态以 `PROJECT_STATUS.md` 为准。

## macOS 本地运行

启动 Docker Desktop 后，在仓库根目录执行 `bash scripts/run-mac.sh`。脚本构建并启动开发环境，检查 API、Web 和 Worker 进程，成功后打开 http://127.0.0.1:3000 。停止服务可执行 `bash scripts/run-mac.sh stop`，数据卷会保留。默认端口 3000、5432、7233、8080 和 8088 需空闲。开发版 Compose 默认只绑定本机回环地址，已有远程访问配置需检查 OPS_BIND_IP。脚本不配置集群凭证。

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

> 安全边界：当前不执行任何 Kubernetes、云平台或主机变更。已接入 Kubernetes 只读 REST 连接器代码与租户级集群注册，但只有在挂载匹配的只读 ServiceAccount 凭据包后才会读取真实集群；未配置时明确显示 DISCONNECTED。仓库已有 RBAC、租户级 ABAC、双人审批、任务摘要绑定、审批撤销和审计验证；策略预览仍是 advisory-only，变更任务仍返回 `blocked`。UI 不填充虚构指标。 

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

## Kubernetes read-only connector (initial slice)

The API exposes tenant-scoped cluster registration and read-only discovery. The web console is available at `/kubernetes` from the fixed Kubernetes navigation item:

- Cluster registry and registration form (ops_admin-only operations enforced by the API).
- Live summary, nodes and pods tables; missing credentials display DISCONNECTED, never sample data.

API endpoints:

- `POST /api/v1/kubernetes/clusters` — register `cluster_id`, `display_name` and `credential_ref` (ops_admin only).
- `GET /api/v1/kubernetes/clusters` — list clusters in the authenticated tenant.
- `GET /api/v1/kubernetes/clusters/{id}/summary` — live server version, node/namespace/pod counts and pod phases.
- `GET /api/v1/kubernetes/clusters/{id}/nodes` and `/pods` — bounded read-only resource lists with a `truncated` indicator.
- `GET /api/v1/kubernetes/clusters/{id}/events`, `/workloads` and `/storage` — Kubernetes events (Normal/Warning), Deployments/StatefulSets/DaemonSets and PVCs; diagnostics separately prioritizes Warning events.
- `GET /api/v1/kubernetes/clusters/{id}/diagnostics` — deterministic rule findings for NotReady nodes, failed/pending/unschedulable pods, scheduler placement blockers, CrashLoopBackOff, image-pull failures, OOMKilled, repeated restarts, Warning events, unready workloads and unbound PVCs.
- `POST /api/v1/kubernetes/clusters/{id}/disable` — disable a cluster registration (ops_admin only).

No kubeconfig, bearer token or CA bundle is accepted by an API request or stored in PostgreSQL. The database stores only a safe `credential_ref`. The connector loads a mounted JSON secret bundle from:

```text
$K8S_CREDENTIALS_DIR/<sha256(tenant_id)>/<credential_ref>.json
```

The default `K8S_CREDENTIALS_DIR` is `/var/run/secrets/opscopilot/kubernetes`. Mount this directory read-only into the API container. Each bundle must be an regular file readable only by its owner (0400/0600) or a dedicated pod fsGroup (0440/0640); group write and all world access are rejected and contain:

```json
{
  "api_server": "https://kubernetes.example.internal:6443",
  "bearer_token": "<read-only-service-account-token>",
  "ca_pem": "-----BEGIN CERTIFICATE-----\\n...\\n-----END CERTIFICATE-----"
}
```

Provision the bundle out-of-band; never paste the token into a task or chat. The API server must be an HTTPS origin and its CA is verified. For short-lived ServiceAccount tokens, provision/rotate the bundle with your secret-management process (for example, a controlled `kubectl create token opscopilot-readonly -n opscopilot-system` flow); the connector reloads the bundle on each request. The connector disables redirects, limits response sizes, uses bounded GET requests only and has no Kubernetes create/update/patch/delete methods.

The ServiceAccount should have only the following cluster-wide read permissions for this initial adapter:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: opscopilot-readonly
rules:
  - apiGroups: [""]
    resources: ["nodes", "namespaces", "pods", "events", "persistentvolumeclaims"]
    verbs: ["get", "list"]
  - apiGroups: ["apps"]
    resources: ["deployments", "statefulsets", "daemonsets"]
    verbs: ["get", "list"]
  - nonResourceURLs: ["/version"]
    verbs: ["get"]
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: opscopilot-readonly
  namespace: opscopilot-system
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: opscopilot-readonly
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: opscopilot-readonly
subjects:
  - kind: ServiceAccount
    name: opscopilot-readonly
    namespace: opscopilot-system
```

If the tenant-scoped bundle is absent or invalid, the API reports DISCONNECTED/unavailable rather than returning sample cluster data. This initial connector covers version, nodes, namespaces, pods, events, common workloads and PVCs. Diagnostic findings are deterministic rules, not an AI RCA claim. Broader resources, live-cluster acceptance, metrics correlation and storage/Volcano/GPU integration remain in progress.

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

The Compose topology uses Temporal's development server and is not production deployment architecture. The Compose topology remains development-only. Before production exposure, complete trusted inventory-backed ABAC enforcement, connector-resolved execution-plan binding, audit retention and external WORM archival/trust anchors, rate limiting, Vault/KMS integration, production Temporal HA/persistence/backups, live read-only cluster verification, cloud connectors and deployment hardening.
