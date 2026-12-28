# OPS AGENT 4.0 — Autonomous AI SRE Platform

## Approved product direction

OPS AGENT 4.0 is an autonomous, enterprise-grade AI SRE platform. Its defining capability is continuous and proactive operations: agents patrol infrastructure, detect anomalies and incidents, gather evidence, diagnose root causes, propose remediation, and execute only within explicitly authorized policy boundaries.

The conversational AI workbench remains the primary human interaction surface, but the product is not merely a chat application. The core product is the persistent SRE control loop operating across hybrid cloud, Kubernetes, GPU compute, storage, scheduling, databases, networks, observability and business availability.

This specification describes the target architecture and delivery requirements. It does not claim that planned capabilities are already implemented.

## Product principles

1. Proactive first: scheduled patrols, event-triggered investigations, SLO/burn-rate detection and capacity signals initiate work without requiring a user prompt.
2. Conversation as control surface: users can ask questions, inspect ongoing patrols, approve plans, pause agents and investigate incidents.
3. Evidence before conclusions: every diagnosis links to timestamped metrics, logs, events, traces, resource identities and change history.
4. Bounded autonomy: agents may act autonomously only within explicit, scoped, revocable policies.
5. Human control: approval gates, emergency stop, audit, rollback and post-change verification are mandatory.
6. Durable execution: long-running work is persisted and recoverable; browser or phone disconnection never stops cloud-side jobs.
7. Business-aware SRE: prioritize customer-facing service health, SLOs and project impact, not just infrastructure resource status.
8. Honest operation: never fabricate telemetry, agent activity, successful actions or integrations.

## Core autonomous SRE loop

1. Discover assets and continuously reconcile inventory and dependency relationships.
2. Run scheduled and event-triggered patrols.
3. Detect anomalies, alerts, SLO burn, capacity risks and configuration drift.
4. Create an incident or proactive risk task with deduplication and correlation.
5. Collect evidence from Kubernetes, cloud APIs, Prometheus, Loki, Tempo, events, deployment history, GPU/DCGM, storage and scheduler systems.
6. Build an impact graph across project, service, ingress, workload, pod, node, GPU, storage and dependencies.
7. Delegate bounded investigations to specialist agents.
8. Produce a ranked root-cause hypothesis with supporting and contradicting evidence, confidence and unknowns.
9. Generate remediation options with blast radius, preconditions, expected effects, rollback and verification.
10. Evaluate policy, autonomy level, identity, scope, maintenance window, risk and approval requirements.
11. Execute only an authorized immutable plan through an isolated execution worker.
12. Verify postconditions and business/SLO recovery; stop, rollback or escalate if verification fails.
13. Archive timeline, evidence, decisions and outcome; propose curated memory updates subject to trust controls.

## Autonomy and authorization model

Autonomy is explicit per tenant, environment, resource scope, action class and time window. It is never inferred from an agent's confidence.

- L0 Observe: inventory, telemetry, patrol and alert; no change.
- L1 Recommend: investigate and generate remediation plans; human approval required for every write.
- L2 Guarded auto-remediation: only pre-approved, allowlisted, low-blast-radius playbooks may execute automatically under strict preconditions, rate limits, budgets and maintenance windows. All other changes require approval.
- L3 Delegated operations: broader autonomy only for specifically designated scopes and action classes, with explicit administrative enablement, policy tests, continuous monitoring, rollback and emergency stop. Never means unrestricted cluster or cloud administrator access.

Every action policy must define:
- Tenant, project, environment, cluster and resource selectors.
- Allowed tools and action types; explicit deny rules.
- Read/write separation and least-privilege credentials.
- Risk ceiling, blast-radius ceiling and concurrency limits.
- Preconditions, idempotency key, timeout and retry policy.
- Approval requirements and approver quorum.
- Maintenance windows, rate limits and change budgets.
- Rollback method and verification predicates.
- Expiry, revocation and emergency stop behavior.

The policy engine re-checks authorization immediately before execution. A plan is immutable and digest-bound to approval. Any scope, parameter or resource drift invalidates the approval and stops execution. Model output alone can never authorize a production mutation.

## Primary user experience

The default /app route opens a ChatGPT-like AI SRE workbench with persistent operational context.

- Conversation list: independent conversations, search, archive and task-linked history.
- Composer: natural-language requests, attachments and explicit project/environment/cluster context.
- Supervisor view: plan, task graph, assigned specialist agents and current state.
- Live activity: patrols, incident investigations, tool calls, waiting approvals and verification.
- Evidence drawer: source, timestamp, resource identity, query/window and raw evidence links.
- Incident view: severity, affected services, SLO impact, root-cause hypotheses and timeline.
- Remediation view: proposed diff, risk, blast radius, preconditions, approval and rollback.
- Autonomy center: policy scopes, L0-L3 settings, playbook allowlists, budgets, schedules and emergency stop.
- Memory/knowledge center: operational memory, provenance, trust level, retention and correction.
- Secondary workspaces: infrastructure inventory, Kubernetes, GPU/scheduler, observability, domain availability, FinOps, security and audit.

The home experience should surface active incidents, patrol findings, pending approvals and SRE recommendations in the conversational workspace. It must not become a wall of unrelated dashboards.

## Autonomous patrol engine

Patrols are durable, versioned workflows, not browser timers.

Required capabilities:
- Cron and interval schedules, timezone handling, one-time runs and event-triggered runs.
- Per-tenant/project/environment/cluster scope.
- Patrol templates: cluster health, node health, GPU/DCGM, Volcano queues and Gang scheduling, CSI/storage, certificates/DNS/HTTP, SLOs, database health, security drift and cost/capacity.
- Concurrency controls, jitter, deduplication, suppression windows and maintenance windows.
- Retry with backoff, timeout, cancellation, pause/resume and missed-run handling.
- Run history, evidence, findings, notifications and ownership.
- Schedule changes and execution history audited.
- Temporal is the durable orchestration foundation; jobs continue when users close the browser or phone.

## Supervisor and specialist agents

Supervisor responsibilities:
- Receive user requests, alerts and patrol findings.
- Resolve identity and operational context.
- Correlate/deduplicate incidents and prioritize by business impact.
- Build typed task graphs and delegate bounded work.
- Enforce budgets, deadlines and policy boundaries.
- Synthesize evidence-backed diagnosis and remediation options.
- Escalate uncertainty and approval requirements.

Initial specialist agents:
- Kubernetes / Cloud Native SRE
- GPU / NVIDIA / MIG / DCGM
- Volcano scheduler
- Storage / CSI
- Observability / RCA / SLO
- Database DBA (MySQL, PostgreSQL, Redis, Elasticsearch, RocketMQ)
- Network / DNS / ingress / TLS
- Hybrid cloud (AWS, Azure, GCP and private cloud)
- FinOps / capacity
- Security / compliance
- Deployment / GitOps (ArgoCD, Jenkins)

Each specialist declares supported intents, typed schemas, tools, permissions, evidence requirements, timeout, retry policy, cost budget and evaluation suite. Agents have no ambient credentials and cannot expand their own privileges.

## MCP, connectors and execution plane

- MCP registry, server health, versioning and tenant-scoped configuration.
- A2A identity, authenticated delegation and traceable agent-to-agent messages.
- Per-tenant credential references; never place raw secrets in prompts, logs or conversation history.
- Tool allowlists, strict schemas, input validation and output size limits.
- Tool output is untrusted data and cannot override policy or system instructions.
- Separate read-only investigation connectors from write-capable execution connectors.
- Isolated workers, short-lived credentials, network restrictions and command allowlists.
- Idempotency, rate limits, circuit breakers, concurrency locks and audit.
- Initial integrations: Kubernetes, Prometheus, Alertmanager, Grafana, Loki, Tempo, OpenTelemetry, DCGM Exporter, Volcano, CSI, ArgoCD, Jenkins and cloud provider APIs.

## Evidence-based RCA and business impact

RCA must not be a free-form model guess. It should:
- Build a time-bounded evidence bundle.
- Correlate alerts, events, metrics, logs, traces, deployments and infrastructure changes.
- Traverse a resource/dependency graph.
- Rank hypotheses and show supporting/contradicting evidence.
- State confidence, uncertainty and missing data.
- Identify affected projects, services, domains and SLOs.
- Produce a reproducible investigation record.

## Memory, RAG and continuous improvement

- Conversation-scoped working memory.
- Task and incident state persisted independently.
- Tenant/project operational memory with provenance, TTL and access control.
- Curated runbooks, architecture docs and incident postmortems.
- Compression preserves IDs, timestamps, evidence references, decisions and unresolved risks.
- Trust labels, source provenance, conflict detection and poisoning defenses.
- Skill registry with sandbox tests, evaluation datasets, versioning, canary rollout and rollback.
- Outcome feedback may propose skill/knowledge improvements but cannot silently rewrite production policy or grant new permissions.

## Security and reliability invariants

- Multi-tenant isolation and explicit context binding.
- OIDC, RBAC, ABAC and policy enforcement on every tool/action.
- Secrets encrypted at rest and short-lived where possible.
- Tamper-evident audit of prompts, plans, tool calls, approvals and outcomes, with sensitive data redaction.
- Approval bound to immutable plan digest and expiry.
- Reauthorization immediately before execution.
- Rollback and postcondition verification required for write playbooks.
- Human cancellation, pause and emergency stop.
- Rate limits, budgets, circuit breakers and blast-radius controls.
- No fake data or simulated success in production views.
- High availability and recovery for Temporal, database, workers and connector services.

## Delivery roadmap

### Phase 1 — Conversational control surface and durable incident/task model
- Make /app the conversation-first AI SRE workbench.
- Persist independent conversations and messages.
- Link conversations to durable Temporal tasks/incidents.
- Display patrol/agent status honestly; no simulated agents.
- Keep existing /tasks and /kubernetes capabilities as secondary routes.

### Phase 2 — Autonomous patrol foundation
- Schedule CRUD, pause/resume, run-now and run history.
- Temporal-backed scheduled and event-triggered workflows.
- Initial read-only cluster health and workload patrol.
- Alert ingestion, deduplication and incident creation.
- Notifications and audit.

### Phase 3 — Real Supervisor and specialist runtime
- Model provider abstraction and streaming.
- Typed plans/task graphs and specialist registry.
- MCP gateway, read-only Kubernetes and Prometheus/Loki tools.
- Live activity, budgets, deadlines and evidence timeline.

### Phase 4 — Evidence-based RCA and service impact
- Resource/dependency graph.
- Prometheus/Loki/Tempo correlation.
- Deployment-change correlation.
- SLO and business impact analysis.
- RCA verifier and reproducible incident reports.

### Phase 5 — Guarded remediation
- Versioned playbook registry and sandbox.
- Immutable plan, preconditions, risk and blast-radius calculation.
- Approval and policy integration.
- Isolated execution workers with least privilege.
- Rollback, verification and audit.

### Phase 6 — GPU, scheduler, storage and hybrid-cloud SRE
- DCGM, XID/ECC, driver/CUDA compatibility and MIG.
- Volcano Queue/PodGroup/Gang.
- CSI, PVC, attach/mount and storage health.
- AWS/Azure/GCP/private cloud connectors.
- Capacity forecasting and FinOps attribution.

### Phase 7 — Memory, A2A and skill lifecycle
- Operational memory and RAG trust/provenance.
- Memory compression and poisoning defenses.
- A2A delegation and agent identity.
- Skill sandbox, evaluations, versioning and rollback.

### Phase 8 — Policy-bounded autonomous operations
- Per-scope L0-L3 autonomy policies.
- Allowlisted low-risk auto-remediation.
- Change budgets, maintenance windows and emergency stop.
- Progressive rollout and continuous safety evaluation.

## First implementation acceptance criteria

- /app is the default AI SRE workbench.
- Conversations are isolated and persisted.
- A user prompt creates a durable task linked to its conversation.
- Patrol schedules persist in the backend and execute in Temporal independent of browser state.
- A first read-only cluster patrol produces real timestamped evidence and findings.
- Alert/patrol events create deduplicated incidents.
- If the LLM, connector or data source is unavailable, UI reports unavailable rather than fabricating output.
- No production write occurs without a matching explicit policy authorization.
- Existing task, Kubernetes, approval, audit and tenant isolation tests remain passing.
- Integration tests cover schedule persistence, worker restart/recovery, duplicate events, authorization denial and incident evidence.

## Non-goals

- Dashboard-first product positioning.
- Chat-only assistant with no persistent operational loop.
- Simulated multi-agent activity or fake telemetry.
- Unrestricted autonomous production access.
- Model-generated shell commands executed without typed policy validation and isolation.
- Replacing Temporal, PostgreSQL, Go APIs or existing security controls without evidence and migration plan.
