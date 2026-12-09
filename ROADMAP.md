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
- [x] Initial Next.js shell with fixed nine-navigation structure and non-fabricated empty states.
- [x] Docker Compose development topology and CI workflow added.
- [x] Go dependency resolution, test and build verified by GitHub Actions.
- [x] Temporal workflow test verifies activity execution and task state projection; [ ] real Temporal server restart/recovery test.
- [x] PostgreSQL durable task projection and append-only task event history implemented.
- [ ] Audit identity, tenant scope and tamper-evident audit retention implemented.
- [ ] Authentication, authorization and tenant isolation implemented.
- [ ] Approval and policy lifecycle implemented.
- [ ] Runtime deployment verified.
