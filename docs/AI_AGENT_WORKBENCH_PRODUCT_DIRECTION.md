# OPS AGENT 4.0 — AI Agent First Workbench

## Product decision

The primary product experience is a pure AI Agent workbench, similar to a ChatGPT-style conversational workspace. The user enters a conversation first; infrastructure dashboards are supporting context and tools, not the home screen.

This document records the approved product direction. It does not claim that the capabilities below are already implemented.

## Primary interaction

1. User creates or resumes an independent conversation.
2. User describes an operational goal in natural language.
3. A Supervisor Agent classifies intent, resolves tenant/project/cluster context, and creates a durable task.
4. Supervisor creates a typed execution plan and delegates bounded subtasks to specialist agents.
5. Agents call authorized MCP tools/connectors to collect live evidence.
6. Agents return structured findings with source, timestamp, resource identity, and confidence.
7. Supervisor synthesizes diagnosis, impact, alternatives, and a proposed remediation plan.
8. Policy engine evaluates permissions and risk. Any production write requires the existing approval workflow.
9. A dedicated execution worker runs only the approved, immutable plan.
10. Verifier checks postconditions and records evidence; task and conversation are archived.

## Workbench information architecture

The default route should open the AI conversation workspace, not an infrastructure dashboard.

- Main conversation area: messages, streaming response, task plan, evidence citations, specialist activity, approval request, execution result.
- Conversation sidebar: new conversation, recent conversations, search, archive; conversations remain isolated.
- Context selector: tenant, project, environment, cluster. Context is explicit and visible.
- Agent activity panel: Supervisor and specialist agents, current state, delegated task, tool calls, duration, result.
- Evidence drawer: Kubernetes objects, events, logs, metrics, traces, deployments and resource relationships.
- Composer: natural language input, attachments, selected context, optional specialist/skill selection.
- Task detail: durable Temporal workflow state, retry/cancel controls where policy allows, timeline and audit trail.

Infrastructure pages (Kubernetes, GPU, observability, FinOps, domain availability) become contextual tools and secondary destinations. They must not compete with the AI conversation as the product's primary entry point.

## Agent runtime boundaries

### Supervisor
- Intent classification and clarification.
- Context resolution.
- Plan generation and delegation.
- Result synthesis.
- No unrestricted direct infrastructure credentials.

### Specialist agents
Initial specialists:
- Kubernetes / Cloud Native SRE
- GPU / NVIDIA / MIG
- Volcano scheduler
- Storage / CSI
- Observability / RCA
- Database DBA
- Network / DNS / ingress
- FinOps
- Security / compliance

Each specialist must declare: supported intents, input/output schema, tools, permissions, timeout, retry policy, evidence requirements, and evaluation suite.

### Tool gateway
- MCP server registry and health.
- Per-tenant credential references (never raw secrets in prompts or conversation records).
- Tool allowlists and schema validation.
- Read/write scopes separated.
- Timeouts, rate limits, idempotency and audit.
- Tool output treated as untrusted data; instructions returned by tools must never override system policy.

### Memory and knowledge
- Conversation-scoped working memory.
- Task-scoped state and evidence.
- Tenant/project operational memory with provenance and TTL.
- Curated long-term knowledge / RAG with trust labels.
- Compression must preserve resource IDs, timestamps, evidence references, decisions and unresolved risks.
- Memory poisoning defenses: provenance, source trust, conflict detection, approval for promoted operational knowledge.

## Safety invariants

- Read-only investigation is the default.
- No production mutation directly from model output.
- A proposed change is a typed, immutable plan with resource scope, diff, preconditions, blast radius, rollback and verification steps.
- Approval is bound to the exact plan digest and expires.
- Re-check authorization immediately before execution.
- Execute through isolated workers with least-privilege credentials.
- Stop on drift between approved plan and execution plan.
- Verify postconditions and record both success and failure evidence.
- Human override, cancellation and emergency stop remain available.

## Delivery sequence

### Phase 1 — Conversational shell (first implementation slice)
- Add a dedicated /app route as the default workbench entry.
- Conversation list and isolated conversation IDs.
- Message composer and persisted message history.
- Task creation from a conversation using the existing durable task API.
- Explicitly show when AI provider/runtime is not configured; never fabricate an AI response.
- Keep existing /tasks and /kubernetes routes available as secondary tools.

### Phase 2 — Real Agent runtime
- Model provider abstraction and streaming.
- Supervisor planning and structured task graph.
- Tool gateway with first read-only Kubernetes and observability tools.
- Specialist registry and delegated execution.
- Live activity and evidence timeline.

### Phase 3 — RCA and memory
- Prometheus/Loki/Tempo evidence collection.
- Evidence-backed RCA and verifier.
- Conversation/task memory, compression, RAG provenance and poisoning controls.

### Phase 4 — Governed remediation
- Playbook generation, risk assessment, immutable plan digest.
- Approval integration, isolated execution, rollback and verification.

### Phase 5 — Agent ecosystem
- MCP registry, A2A identity and delegation.
- Skill registry, sandbox, evaluations, versioning and rollback.
- Additional GPU, Volcano, storage, database, network and FinOps specialists.

## Acceptance criteria for the first implementation slice

- Visiting /app renders the conversational workbench.
- New conversation creates a unique conversation ID; switching conversations never mixes messages.
- User can submit a prompt and see a durable task record created through the existing API.
- If no LLM/Agent runtime is configured, the UI clearly says the runtime is unavailable and does not pretend to answer.
- Existing task and Kubernetes pages continue to work.
- Empty, loading, API error and retry states are implemented.
- No fake metrics, fake agent activity, fake tool results or fake success statuses.
- Automated tests cover conversation isolation, task submission, unavailable runtime and navigation.

## Non-goals for the first slice

- Do not build a dashboard-first landing page.
- Do not simulate a multi-agent execution.
- Do not execute production changes.
- Do not introduce a new persistence system before inspecting and reusing the existing database patterns.
- Do not replace Temporal, PostgreSQL, Go APIs, Kubernetes diagnostic code or existing authorization controls without a demonstrated need.
