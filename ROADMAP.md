# OPS AGENT 4.0 — Roadmap

| Milestone | Scope | Status |
|---|---|---|
| M1 | Unified task foundation and durable execution | IN_PROGRESS |
| M2 | Memory Engine and context compression | TODO |
| M3 | MCP Gateway and A2A Federation | TODO |
| M4 | Multi-Agent orchestration | TODO |
| M5 | Agent Trust and Anti-Poisoning | TODO |
| M6 | Skill Registry, evaluation and controlled evolution | TODO |
| M7 | Hybrid-cloud Kubernetes integration | TODO |
| M8 | GPU, Storage and Volcano | TODO |
| M9 | Observability and RCA | TODO |
| M10 | Project/domain availability | TODO |
| M11 | Voice operations and PWA | TODO |
| M12 | FinOps, unified gateway and enterprise security governance | TODO |

## M1 acceptance criteria

- [x] Go API bootstrap and task endpoints implemented.
- [x] Temporal workflow and worker registration implemented.
- [x] Safe behavior: no infrastructure action without connector/policy/approval.
- [x] Next.js shell with fixed nine-navigation structure and honest disconnected states.
- [x] Docker Compose development topology and CI workflows added.
- [x] Go dependency resolution, tests and build verified by GitHub Actions.
- [x] PostgreSQL durable task projection and append-only task event history implemented.
- [x] Migration serialization and concurrent startup test implemented.
- [x] Compose E2E verifies queued work resumes after worker outage, API restart, PostgreSQL persistence and task-center availability.
- [ ] Real Temporal server process restart/recovery test.
- [ ] Authentication, trusted identity propagation and tenant isolation.
- [ ] RBAC/ABAC and tenant-scoped authorization.
- [ ] Authentication-bound audit identity and tamper-evident audit retention.
- [ ] Approval and policy lifecycle.
- [ ] Production-grade runtime/deployment hardening.
- [ ] Real read-only cloud/Kubernetes connector and end-to-end diagnostic verification.

M1 remains IN_PROGRESS until the security and production-readiness criteria above are implemented and verified.
