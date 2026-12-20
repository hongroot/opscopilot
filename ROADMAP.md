# OPS AGENT 4.0 — Roadmap

| Milestone | Scope | Status |
|---|---|---|
| M1 | Unified task foundation and durable execution | IN_PROGRESS |
| M2 | Memory Engine and context compression | TODO |
| M3 | MCP Gateway and A2A Federation | TODO |
| M4 | Multi-Agent orchestration | TODO |
| M5 | Agent Trust and Anti-Poisoning | TODO |
| M6 | Skill Registry, evaluation and controlled evolution | TODO |
| M7 | Hybrid-cloud Kubernetes integration | IN_PROGRESS |
| M8 | GPU, Storage and Volcano | TODO |
| M9 | Observability and RCA | TODO |
| M10 | Project/domain availability | TODO |
| M11 | Voice operations and PWA | TODO |
| M12 | FinOps, unified gateway and enterprise security governance | TODO |

## Capability research

- Open-source adoption blueprint: [docs/OPEN_SOURCE_AI_SRE_LANDSCAPE.md](docs/OPEN_SOURCE_AI_SRE_LANDSCAPE.md). It maps HolmesGPT, K8sGPT, kagent, DCGM Exporter, Volcano and OpenTelemetry patterns onto M7–M12 without replacing the OPS AGENT control-plane architecture.

## M1 acceptance criteria

- [x] Go API, task endpoints, Temporal workflow and worker.
- [x] Safe behavior: no infrastructure action without connector/policy/approval.
- [x] Next.js task center, Compose topology and CI workflows.
- [x] PostgreSQL durable task projection, event history and serialized migrations.
- [x] Compose E2E verifies queued work resumes after worker outage, API restart and PostgreSQL persistence.
- [x] OIDC issuer/signature/audience verification middleware and required tenant claim extraction implemented.
- [x] Development identity is explicit and unknown auth modes fail closed.
- [x] Tenant-scoped task/event persistence and tenant-filtered repository/API methods.
- [x] RBAC role-to-action authorization and tenant attribute enforcement with deny-by-default tests.
- [x] Tenant-scoped ABAC rule matching for role, project, environment, cluster, resource kind/name and required labels; explicit deny precedence and default deny.
- [ ] Execution-time enforcement using trusted inventory attributes and canonical plan/resource digest binding.
- [x] Authentication-bound request audit identity, per-tenant SHA-256 hash chain and database append-only trigger.
- [x] Tenant-scoped audit export and streaming hash-chain verification; new events retain canonical payloads and legacy unverifiable rows are reported.
- [ ] External WORM archival, retention policy, external trust anchors and key separation.
- [x] Change-task approval request/decision lifecycle with tenant scope, 30-minute expiry, independent approver role, self-approval prevention, immutable task-intent digest binding and append-only admin revocation; approval does not execute changes.
- [x] Tenant-scoped policy rule create/list/disable APIs with ops_admin-only governance and immutable policy records; advisory preview endpoint.
- [x] Deterministic L0–L3 task risk classification; L3 requires trusted allowlist, verified rollback and verified single-resource scope and never enables execution.
- [x] Bind two-person approval requests/decisions to an immutable SHA-256 task-intent digest; reject decisions when digest verification fails.
- [x] Admin-only approval revocation through a separate append-only revocation ledger; effective approval status reflects revocation.
- [ ] Connector-generated canonical execution plan, trusted resource-context policy enforcement and pre-execution revalidation.
- [x] Compose E2E restarts the Temporal dev server process with a persistent SQLite file while work is queued and verifies workflow recovery.
- [ ] Production Temporal cluster persistence/HA, backup and disaster recovery.
- [ ] Production-grade runtime/deployment hardening.
- [x] Tenant-scoped Kubernetes cluster registry with credential references only; raw tokens and CA bundles are never stored in PostgreSQL.
- [x] Read-only Kubernetes HTTPS REST adapter for version, nodes, namespaces and pods; TLS CA verification, bounded responses, owner/dedicated-fsGroup tenant secret bundles and GET-only methods.
- [x] Initial Kubernetes web operations page with tenant cluster list, registration/disable controls, live summary, node/pod tables and explicit disconnected state.
- [x] Read-only events, workload and PVC APIs plus deterministic rule findings; event messages are length-capped and sensitive-value redacted.
- [x] Capture PodScheduled=False conditions and scheduler messages; identify Unschedulable workloads, including GPU resource shortages, without inferring beyond Kubernetes evidence.
- [ ] Add Services/EndpointSlices/Ingress and network path diagnostics; HPA/PDB analyzers; events-to-resource causal correlation.
- [ ] Add Prometheus metric correlation, CSI/storage pressure, GPU/DCGM telemetry and Volcano queue/Gang scheduling diagnostics.
- [ ] Provision a real read-only ServiceAccount credential bundle and verify against a live cluster; add full resource diagnostics and cloud connectors.

OIDC identity verification, tenant filtering and baseline RBAC are implemented as separate controls. M1 remains IN_PROGRESS until trusted execution-context policy enforcement, external WORM audit archival/retention, connector-resolved execution-plan binding, Temporal server recovery, production hardening and a real read-only connector are implemented and verified.
