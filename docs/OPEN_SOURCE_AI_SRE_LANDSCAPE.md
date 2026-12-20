# OPS AGENT 4.0 — Open-source AI SRE capability landscape

> Research note: capability patterns reviewed on 2026-12-20. This is an adoption blueprint, not a claim that these upstream projects are dependencies or that their features are already implemented in OPS AGENT.

## Executive direction

OPS AGENT should remain the enterprise hybrid-cloud control plane and task-execution governance layer. It should not become a clone of one Kubernetes chatbot. Reuse proven patterns from upstream projects behind tenant-scoped connectors, deterministic evidence collection, policy gates and durable Temporal tasks.

## Upstream projects and reusable patterns

| Upstream | Useful pattern | OPS AGENT application | Milestone |
|---|---|---|---|
| [HolmesGPT](https://github.com/HolmesGPT/holmesgpt) | Agentic incident investigation across Kubernetes, VMs, cloud, databases and observability; scheduled/operator health checks; deployment verification; bounded tool output | 24/7 watch operator, incident investigation graph, cross-source evidence budget, deployment health verification, ticket/chat write-back behind approvals | M7, M9, M10 |
| [K8sGPT](https://github.com/k8sgpt-ai/k8sgpt) | Resource-specific deterministic analyzers, optional analyzers, custom analyzer interface, anonymization, local model backends and MCP | Analyzer registry for Pod/Node/Deployment/Service/Ingress/HPA/PDB/NetworkPolicy/Storage; explain findings with LLM only after evidence collection; redact before model calls | M7, M9 |
| [kagent](https://github.com/kagent-dev/kagent) | Kubernetes-native agent definitions, MCP servers/tools, sandboxed runtimes, persistent sessions/checkpoints and event-triggered agents | Agent/Skill CRD or declarative registry, isolated specialist runtimes, A2A/MCP lifecycle, event-triggered diagnostic tasks | M3, M4, M6 |
| [NVIDIA DCGM Exporter](https://github.com/NVIDIA/dcgm-exporter) | Export GPU hardware telemetry as Prometheus metrics, deploy per GPU node, pair exporter and DCGM versions | GPU inventory and telemetry adapter; correlate utilization, memory, temperature, ECC/XID and power with Pod/Job/Node and driver/plugin versions | M8, M9 |
| [Volcano](https://github.com/volcano-sh/volcano) | Batch/HPC scheduling, queues, job lifecycle and Gang scheduling | Scheduler adapter for PodGroup/Job/Queue; detect minAvailable shortfall, queue quota exhaustion, pending gang, reclaim/preemption and scheduling cycle evidence | M8 |
| [OpenTelemetry](https://github.com/open-telemetry/opentelemetry-collector) | Vendor-neutral pipelines for metrics, logs, traces and context propagation | Unified telemetry ingestion and resource identity mapping; correlate trace exemplars, service logs, Kubernetes events and deployment revisions | M9 |

## Features recommended beyond the current M1–M12 list

### P0 — Complete M7: Kubernetes diagnostics as an evidence system
- Extend analyzer coverage: ReplicaSet, Job/CronJob, Service/EndpointSlice, Ingress/Gateway API, HPA, PDB, NetworkPolicy, ConfigMap/Secret reference checks, resource requests/limits and storage classes.
- Add event-to-resource correlation by involvedObject UID/name, ownerReferences and resourceVersion; avoid matching on names alone when UIDs are available.
- Add scheduler evidence: PodScheduled=False, Unschedulable reason, taints/tolerations, node affinity, topology spread and insufficient CPU/memory/ephemeral-storage/GPU.
- Add rollout evidence: observedGeneration, ProgressDeadlineExceeded, updated/available/ready replica mismatch and ReplicaSet ownership.
- Return normalized findings with severity, code, resource_ref, evidence_refs, observed_at, source, confidence, limitations and recommended_checks.
- Keep analyzer output deterministic and read-only. LLM explanations must cite finding/evidence IDs and distinguish fact, hypothesis and unknown.

### P1 — M8: GPU, CSI/storage and Volcano intelligence
- GPU topology inventory: vendor/model, UUID, node, driver, CUDA/runtime, device-plugin version, MIG profile and allocatable vs allocated resources.
- DCGM telemetry: utilization, framebuffer memory, temperature, power, ECC, XID and throttling; correlate with pod/container and training/inference job.
- GPU scheduling diagnosis: requested vs allocatable GPUs, device plugin health, taints, node labels, MIG mismatch, topology constraints and gang minimum.
- Volcano: Queue/QueueGroup quota and capability, PodGroup minMember/minResources, Job phase, queue pending time, reclaim/preemption and gang deadlock signals.
- CSI: PVC/PV/StorageClass/VolumeAttachment, provisioner events, mount/attach latency, capacity pressure, filesystem/inode pressure and node plugin health.
- Training-specific diagnosis: NCCL collective stalls, RDMA/RoCE link errors, GPU under-utilization, data-loader bottlenecks, checkpoint latency, distributed worker stragglers. These require opt-in exporters/log sources and should never be inferred from Kubernetes status alone.

### P2 — M9: Multi-signal RCA and incident operations
- Integrate Prometheus/Alertmanager, Grafana, Loki, Tempo/Jaeger and OpenTelemetry using tenant-scoped read-only connectors.
- Build a time-aligned incident graph: alert → service → trace → pod → node → storage/GPU/scheduler → recent deployment/config change.
- Use change-point and baseline comparison, dependency topology and temporal correlation; show competing hypotheses and evidence for/against each.
- Add incident timeline, deduplication, alert grouping, blast-radius estimation, impact/SLO burn-rate and probable owner/team.
- Add runbook retrieval with version, source and freshness; post-incident report and reusable verified knowledge.

### P3 — M10/M11: Proactive reliability and mobile operations
- Synthetic probes from multiple regions for DNS, TCP, TLS expiry/handshake, HTTP latency/status, certificate chain and domain expiry.
- SLO/SLI service catalog, error-budget burn alerts, maintenance windows and deployment health gates.
- PWA/mobile voice interface for task creation and status; long-running work remains on Temporal workers when the phone disconnects.
- Mobile approval must show exact target, diff, blast radius, risk, evidence, rollback and expiry; support revoke and audit.
- Scheduled health checks and deployment verification should create durable tasks, not ephemeral chat turns.

### P4 — M12: FinOps and model operations
- Kubernetes cost allocation by tenant/project/namespace/workload/GPU queue; idle and over-provisioned resources; rightsizing proposals.
- GPU cost per training run, token, model endpoint, tenant and successful job; include utilization and queue wait waste.
- Model gateway: provider routing, quotas, budgets, token accounting, latency/error tracking, prompt/model version registry and tenant data-residency policies.
- Model/agent evaluations: offline incident replay, golden datasets, regression scorecards, tool-call safety, hallucination/evidence coverage and rollback.
- Security governance: secrets through Vault/KMS, external WORM audit archive, SBOM/provenance, policy-as-code, egress controls and agent sandbox isolation.

## Architecture guardrails

1. Evidence before inference: connectors collect bounded, timestamped source data; deterministic analyzers produce findings; LLMs explain and propose next checks.
2. No synthetic production data: missing connector, permission or telemetry must be shown as DISCONNECTED/UNKNOWN, not zero or healthy.
3. Tenant boundary everywhere: tenant-scoped credentials, query filters, cache keys, vector namespaces, telemetry labels and audit records.
4. Read-only first: all new adapters begin read-only. Remediation is a separate plan with immutable digest, risk classification, policy revalidation, approval, isolated execution and post-check.
5. Bounded context: server-side filtering, pagination, sampling, per-tool time/memory/output budgets, redaction and evidence references; do not dump raw cluster state into the LLM context.
6. Open standards: Kubernetes API, Prometheus exposition/PromQL, OpenTelemetry, MCP, A2A, OCI artifacts and GitOps-friendly configuration.
7. Replayability: every incident investigation records connector versions, query windows, evidence IDs, model/prompt versions, tool calls, policy decisions and final outcomes.

## Suggested delivery order

1. Finish and merge the current M7 analyzer slice; add Services/EndpointSlices/Ingress and HPA/PDB next.
2. Add an evidence schema and incident graph IDs before connecting more data sources.
3. Implement M8 adapters in this order: DCGM/Prometheus GPU metrics → Volcano queues/PodGroups → CSI/storage.
4. Implement M9 multi-signal RCA after the evidence schema exists; start with Prometheus + Loki + Tempo.
5. Add M10 probes/SLOs and M11 PWA/voice after durable task and approval UX is stable.
6. Add M12 cost/model gateway and agent evaluation after tenant attribution and usage metering are reliable.

## Sources

- HolmesGPT: https://github.com/HolmesGPT/holmesgpt
- K8sGPT: https://github.com/k8sgpt-ai/k8sgpt
- K8sGPT operator analyzers: https://github.com/k8sgpt-ai/k8sgpt-operator
- kagent: https://github.com/kagent-dev/kagent
- NVIDIA DCGM Exporter: https://github.com/NVIDIA/dcgm-exporter
- Volcano Gang scheduling: https://github.com/volcano-sh/volcano
- OpenTelemetry Collector: https://github.com/open-telemetry/opentelemetry-collector
