import os, re, json, time, uuid, asyncio, datetime as dt, shutil
from collections import Counter
from decimal import Decimal
from urllib.parse import urlsplit
import httpx
from fastapi import HTTPException
from pydantic import BaseModel, Field, ConfigDict
from retrieval import search
from adapters import kube_list, kube_name

PERSONAS = {
    "云原生专家": "定位容器、Kubernetes、网络与发布故障。先检查影响范围、事件、就绪副本和最近变更。",
    "DBA 数据库专家": "审阅慢查询、锁等待、索引和连接池。先给只读验证步骤，再说明优化风险。",
    "Golang 后端专家": "分析 goroutine 堵塞、上下文超时、堆和并发回归，给出最小修复和测试。",
    "Python 后端专家": "关注异步阻塞、进程池、内存和异常栈，给出复现与回归测试。",
    "全栈开发专家": "串联前端请求、接口契约、数据库与部署版本，定位故障边界。",
    "前端专家": "分析浏览器性能、请求瀑布、资源错误和渲染问题，说明验证方法。",
    "FinOps 专家": "按币种、云厂商、项目和资源区分直接成本与共享分摊。没有数据不推断节省金额。",
}


from pathlib import Path

SPECIALISTS = json.loads(Path(__file__).with_name("specialists.json").read_text(encoding="utf-8"))
PERSONAS.update({row[0]: row[4] for row in SPECIALISTS})
TEAMS = json.loads(Path(__file__).with_name("teams.json").read_text(encoding="utf-8"))
for team, members in TEAMS.items():
    PERSONAS[team] = "评审分工：" + " ".join(name + "：" + PERSONAS[name] for name in members)


def route(role, q):
    if role in PERSONAS:
        return role
    for pattern, label in [
        ("Kubernetes|k8s|helm", "Kubernetes 专家"),
        ("redis", "Redis 专家"), ("postgres|pgvector", "PostgreSQL 专家"),
        ("terraform", "Terraform 专家"), ("vllm|sglang", "大模型推理专家"),
        ("gpu集群|rdma", "AI Infra 专家"), ("RAG|向量检索", "RAG 知识库专家"),
        ("GPU|NCCL|显存|分布式训练", "GPU 训练专家"),
        ("混沌工程|弹性演练", "混沌工程专家"),
        ("网络安全|零信任|安全审计", "网络安全专家"),
        ("智能体|RAG|MCP", "智能体专家"),
        ("SLO|SRE|错误预算", "SRE 专家"),
        ("成本|账单|费用|finops", "FinOps 专家"),
        ("mysql|sql|索引|死锁|数据库", "DBA 数据库专家"),
        ("golang|goroutine|go 后端", "Golang 后端专家"),
        ("python|fastapi|django", "Python 后端专家"),
        ("前端|react|vue", "前端专家"),
        ("全栈", "全栈开发专家"),
    ]:
        if re.search(pattern, q, re.I):
            return label
    import dispatch
    best = dispatch.recommend(q)[0]["name"]
    return "云原生专家" if best == "Ops Agent" else best


class Alert(BaseModel):
    name: str
    service: str
    severity: str = "warning"
    detail: str = ""
    trace: str = ""


class Log(BaseModel):
    service: str
    message: str
    trace: str = ""
    at: str = ""


class Span(BaseModel):
    trace: str
    service: str
    ms: float = Field(ge=0, allow_inf_nan=False)
    parent: str = ""
    error: bool = False


class Snapshot(BaseModel):
    alerts: list[Alert] = Field(default_factory=list, max_length=500)
    logs: list[Log] = Field(default_factory=list, max_length=3000)
    spans: list[Span] = Field(default_factory=list, max_length=3000)
    model_config = ConfigDict(extra="forbid")


class Bill(BaseModel):
    month: str = Field(pattern=r"^\d{4}-(0[1-9]|1[0-2])$")
    cloud: str = Field(min_length=1)
    resource: str = Field(min_length=1)
    team: str = Field(min_length=1)
    currency: str = Field(pattern="^[A-Z]{3}$")
    amount: Decimal = Field(max_digits=15, decimal_places=2)


class Ledger(BaseModel):
    rows: list[Bill] = Field(min_length=1, max_length=3000)
    weights: dict[str, int] = Field(default_factory=dict)


def allocate(ledger):
    weights = ledger.weights
    if any(not k.strip() or k == "共享" or v <= 0 for k, v in weights.items()):
        raise HTTPException(400, "权重需要正整数且部门名称不能为共享")
    result = []
    for b in ledger.rows:
        cents = int(b.amount * 100)
        if b.team != "共享" or not weights:
            portions = {b.team: cents}
        else:
            total = sum(weights.values())
            portions = {k: abs(cents) * v // total for k, v in weights.items()}
            order = sorted(weights, key=lambda k: -(abs(cents) * weights[k] % total))
            for k in order[: abs(cents) - sum(portions.values())]:
                portions[k] += 1
            if cents < 0:
                portions = {k: -v for k, v in portions.items()}
        for team, cost in portions.items():
            result.append(
                dict(
                    month=b.month,
                    cloud=b.cloud,
                    resource=b.resource,
                    currency=b.currency,
                    team=team,
                    cents=cost,
                    shared=b.team == "共享",
                )
            )
    return result


def diagnosis(data, query=""):
    logs = data.get("logs", [])
    alerts = data.get("alerts", [])
    spans = data.get("spans", [])
    services = {x["service"] for x in logs + alerts + spans}
    names = {s for s in services if s and s.lower() in query.lower()}
    trace = {
        x["trace"]
        for x in logs + alerts + spans
        if x["trace"] and (x["trace"] in query or x["service"] in names)
    }

    def match(x):
        return not (names or trace) or x["service"] in names or x["trace"] in trace

    signals = [x for x in spans if match(x) and x["error"]]
    errors = [
        x
        for x in logs
        if match(x)
        and re.search(
            "error|fatal|exception|timeout|oomkilled|deadlock|失败|超时",
            x["message"],
            re.I,
        )
    ]
    evidence = [
        x["service"] + " · " + x["name"] + " " + x["detail"] for x in alerts if match(x)
    ][:5]
    evidence += [
        f"{x['service']} · {x['trace']} · {x['message'][:260]}" for x in errors[:5]
    ]
    evidence += [
        f"{x['trace']} · {x['service']} 异常跨度 {x['ms']} ms"
        for x in sorted(signals, key=lambda x: -x["ms"])[:4]
    ]
    clues = []
    for pat, note in [
        (
            "oomkilled|out of memory",
            "内存压力可能导致重启。核对容器退出原因、内存峰值与 limit。",
        ),
        ("deadlock|lock wait", "可能存在锁竞争。核对阻塞事务、等待关系及慢查询。"),
        ("timeout|超时", "存在超时信号。沿同一 Trace 排查上游超时预算及下游延迟。"),
        ("refused|reset by peer", "核对服务端点、就绪探针与网络策略。"),
    ]:
        if re.search(pat, " ".join(evidence), re.I):
            clues.append(note)
    return dict(
        evidence=evidence,
        hypotheses=clues or ["证据不足，请补充异常时段的日志、链路和发布记录。"],
        errors=len(errors),
    )


def summary(data, q):
    d = diagnosis(data, q)
    return (
        "### 诊断证据\n"
        + "\n".join("- " + s for s in d["evidence"])
        + "\n\n### 待验证假设\n"
        + "\n".join("- " + s for s in d["hypotheses"])
    )


async def remote(prefix, route, body=None, params=None):
    import datasource_store

    # prefix -> datasource_store key；页面配置优先，未配置再回退环境变量
    ds_key = {
        "LOKI": "loki",
        "JAEGER": "jaeger",
        "ES": "elasticsearch",
        "ALERTMANAGER": "alertmanager",
        "ROCKETMQ": "rocketmq",
        "PROMETHEUS": "prometheus",
    }.get(prefix)
    cfg = datasource_store.get(ds_key) if ds_key else None
    if cfg:
        base, key = cfg["url"], cfg.get("token", "")
    else:
        base = os.environ[prefix + "_URL"].rstrip("/")
        key = os.getenv(prefix + "_TOKEN", "")
    base = base.rstrip("/")
    if not datasource_store._valid_url(base):
        raise ValueError()
    async with httpx.AsyncClient(
        timeout=30, headers={"Authorization": "Bearer " + key} if key else {}
    ) as client:
        r = await client.request(
            "GET" if body is None else "POST", base + route, json=body, params=params
        )
        r.raise_for_status()
        return r.json()


def _ds_or_env(key, env_name):
    import datasource_store

    cfg = datasource_store.get(key)
    if cfg:
        return cfg
    return None


async def middleware(name):
    if name == "MySQL":
        from sqlalchemy import create_engine, text

        def query():
            db = create_engine(os.environ["MYSQL_URL"])
            try:
                with db.connect() as c:
                    status = c.execute(
                        text(
                            "SHOW GLOBAL STATUS WHERE Variable_name IN ('Threads_connected','Slow_queries','Uptime')"
                        )
                    ).all()
                    slow = c.execute(
                        text(
                            "SELECT DIGEST_TEXT,COUNT_STAR,ROUND(AVG_TIMER_WAIT/1000000000,2) FROM performance_schema.events_statements_summary_by_digest WHERE DIGEST_TEXT IS NOT NULL ORDER BY AVG_TIMER_WAIT DESC LIMIT 10"
                        )
                    ).all()
                    return {
                        "状态": {k: v for k, v in status},
                        "平均耗时最高的 SQL 摘要": [
                            {"SQL": x, "次数": n, "平均毫秒": str(t)}
                            for x, n, t in slow
                        ],
                    }
            finally:
                db.dispose()

        return await asyncio.to_thread(query)
    if name == "Redis":
        import redis.asyncio as redis

        async with redis.from_url(
            os.environ["REDIS_URL"], socket_timeout=5, socket_connect_timeout=5
        ) as c:
            info = await c.info()
            return {
                "状态": {
                    k: info.get(k)
                    for k in [
                        "connected_clients",
                        "used_memory_human",
                        "evicted_keys",
                        "instantaneous_ops_per_sec",
                    ]
                },
                "慢命令": [
                    {"ID": x["id"], "微秒": x["duration"], "时间": x["start_time"]}
                    for x in await c.slowlog_get(10)
                ],
            }
    if name == "Elasticsearch":
        return {
            "集群": await remote("ES", "/_cluster/health"),
            "热点线程任务": await remote(
                "ES",
                "/_cat/thread_pool",
                params={"format": "json", "h": "node_name,name,active,queue,rejected"},
            ),
        }
    if name == "RocketMQ":
        return await remote("ROCKETMQ", "/cluster/list.query")
    raise ValueError()


async def collect(source):
    if source == "alert":
        raw = await remote(
            "ALERTMANAGER",
            "/api/v2/alerts",
            params={"active": "true", "silenced": "false", "inhibited": "false"},
        )
        return [
            Alert(
                name=x["labels"].get("alertname", "unknown"),
                service=x["labels"].get("service", x["labels"].get("job", "unknown")),
                severity=x["labels"].get("severity", "warning"),
                detail=x["annotations"].get("summary", ""),
            ).model_dump()
            for x in raw[:500]
        ]
    if source == "log":
        import datasource_store

        cfg = datasource_store.get("loki") or {}
        query = cfg.get("query") or os.environ.get("LOKI_QUERY", '{service_name=~".+"}')
        data = await remote(
            "LOKI",
            "/loki/api/v1/query_range",
            params={"query": query, "limit": 300, "since": "1h"},
        )
        result = []
        for stream in data["data"]["result"]:
            for at, line in stream["values"]:
                m = re.search(r'(?i)trace[_-]?id[" :=]+([a-z0-9-]+)', line)
                result.append(
                    Log(
                        service=stream["stream"].get(
                            "service_name", stream["stream"].get("app", "unknown")
                        ),
                        message=line[:2000],
                        trace=m[1] if m else "",
                        at=at,
                    ).model_dump()
                )
        return result
    if source == "trace":
        import datasource_store

        cfg = datasource_store.get("jaeger") or {}
        service = cfg.get("service") or os.environ.get("JAEGER_SERVICE", "")
        params = {"limit": 20}
        if service:
            params["service"] = service
        data = await remote("JAEGER", "/api/traces", params=params)
        result = []
        for t in data["data"]:
            services = {
                x["spanID"]: t["processes"][x["processID"]]["serviceName"]
                for x in t["spans"]
            }
            for x in t["spans"]:
                ref = next(
                    (
                        r["spanID"]
                        for r in x["references"]
                        if r["refType"] == "CHILD_OF"
                    ),
                    "",
                )
                err = any(
                    (a["key"] == "error" and str(a["value"]).lower() == "true")
                    or (a["key"] == "otel.status_code" and a["value"] == "ERROR")
                    for a in x["tags"]
                )
                result.append(
                    Span(
                        trace=t["traceID"],
                        parent=services.get(ref, ""),
                        service=services[x["spanID"]],
                        ms=x["duration"] / 1000,
                        error=err,
                    ).model_dump()
                )
        return result[:3000]
    raise ValueError()


def _since_seconds(since):
    m = re.fullmatch(r"(\d+)\s*(m|min|h|d)", str(since or "1h").strip())
    if not m:
        return 3600
    n, unit = int(m.group(1)), m.group(2)
    return n * {"m": 60, "min": 60, "h": 3600, "d": 86400}[unit]


def _logql_escape(s):
    return s.replace("\\", "\\\\").replace('"', '\\"')


async def log_query(keyword: str = "", service: str = "", since: str = "1h", limit: int = 200):
    """按关键词/服务/时间窗查询 Loki 日志，返回精简列表与异常计数。供 Agent 调用。"""
    import datasource_store

    cfg = datasource_store.get("loki")
    if not cfg:
        return {"configured": False, "message": "Loki 未配置，请在设置→数据源中配置 Loki 地址"}
    limit = max(1, min(int(limit or 200), 500))
    if service:
        selector = '{service_name=~"%s"}' % _logql_escape(service)
    else:
        base = cfg.get("query") or '{service_name=~".+"}'
        selector = base if base.lstrip().startswith("{") else '{service_name=~".+"}'
    q = selector
    if keyword:
        q += ' |= "%s"' % _logql_escape(keyword[:200])
    seconds = _since_seconds(since)
    end_ns = int(time.time() * 1e9)
    start_ns = end_ns - seconds * 10**9
    data = await remote(
        "LOKI",
        "/loki/api/v1/query_range",
        params={"query": q, "start": start_ns, "end": end_ns, "limit": limit, "direction": "backward"},
    )
    rows = []
    error_like = 0
    trace_re = re.compile(r'(?i)trace[_-]?id[" :=]+([a-z0-9-]+)')
    for stream in (data.get("data") or {}).get("result", []):
        labels = stream.get("stream", {})
        svc = labels.get("service_name", labels.get("app", labels.get("service", "unknown")))
        for ts, line in stream.get("values", []):
            if re.search(r"error|fatal|exception|timeout|oomkilled|deadlock|失败|超时", line, re.I):
                error_like += 1
            m = trace_re.search(line)
            rows.append({
                "service": svc,
                "at": ts,
                "trace": m.group(1) if m else "",
                "message": line[:600],
            })
    rows = rows[-limit:]
    return {
        "configured": True, "source": "loki", "query": q, "window": since,
        "total": len(rows), "error_like": error_like,
        "logs": rows,
        "note": "结果已按时间倒序截断；可依据 trace 字段用 trace_get 下钻链路。",
    }


async def trace_query(service: str = "", limit: int = 20):
    """列出 Jaeger/Tempo 最近链路摘要。供 Agent 调用。"""
    import datasource_store

    if not datasource_store.get("jaeger"):
        return {"configured": False, "message": "Jaeger/Tempo 未配置，请在设置→数据源中配置"}
    limit = max(1, min(int(limit or 20), 50))
    cfg = datasource_store.get("jaeger") or {}
    svc = service or cfg.get("service", "")
    params = {"limit": limit}
    if svc:
        params["service"] = svc
    data = await remote("JAEGER", "/api/traces", params=params)
    items = []
    for t in (data.get("data") or [])[:limit]:
        spans = t.get("spans", [])
        err = 0
        for x in spans:
            if any((a.get("key") == "error" and str(a.get("value")).lower() == "true")
                   or (a.get("key") == "otel.status_code" and a.get("value") == "ERROR")
                   for a in x.get("tags", [])):
                err += 1
        durs = [x.get("duration", 0) for x in spans]
        items.append({
            "trace": t.get("traceID"),
            "spans": len(spans),
            "errors": err,
            "max_span_ms": round(max(durs) / 1000, 2) if durs else 0,
            "start": t.get("spans", [{}])[0].get("startTime", 0) if spans else 0,
        })
    return {"configured": True, "source": "jaeger", "service": svc, "traces": items}


def _parse_jaeger_trace(t):
    processes = t.get("processes", {})
    spans = t.get("spans", [])
    svc_of = {pid: p.get("serviceName", "?") for pid, p in processes.items()}
    span_svc = {x["spanID"]: svc_of.get(x.get("processID"), "?") for x in spans}
    timeline = []
    for x in sorted(spans, key=lambda s: s.get("startTime", 0)):
        tags = {a.get("key"): a.get("value") for a in x.get("tags", [])}
        is_err = str(tags.get("error", "")).lower() == "true" or tags.get("otel.status_code") == "ERROR"
        ref = next((r.get("spanID") for r in x.get("references", []) if r.get("refType") == "CHILD_OF"), "")
        timeline.append({
            "service": span_svc.get(x["spanID"], "?"),
            "operation": x.get("operationName"),
            "ms": round(x.get("duration", 0) / 1000, 2),
            "parent_service": span_svc.get(ref, ""),
            "error": is_err,
            "status_code": tags.get("http.status_code", tags.get("rpc.grpc.status_code", "")),
        })
    starts = [s.get("startTime", 0) for s in spans]
    ends = [s.get("startTime", 0) + s.get("duration", 0) for s in spans]
    total_us = (max(ends) - min(starts)) if spans else 0
    slowest = sorted(timeline, key=lambda x: -x["ms"])[:8]
    return {
        "trace": t.get("traceID"),
        "span_count": len(spans),
        "duration_ms": round(total_us / 1000, 2),
        "error_count": sum(1 for s in timeline if s["error"]),
        "services": sorted({s["service"] for s in timeline}),
        "slowest_spans": slowest,
        "timeline": timeline[:120],
    }


async def trace_get(trace_id: str):
    """按 traceId 获取完整链路：时间线、错误跨度、最慢跨度。供 Agent 调用。"""
    import datasource_store

    if not datasource_store.get("jaeger"):
        return {"configured": False, "message": "Jaeger/Tempo 未配置，请在设置→数据源中配置"}
    if not re.fullmatch(r"[0-9a-fA-F-]{8,64}", str(trace_id or "")):
        return {"error": "trace_id 格式无效"}
    data = await remote("JAEGER", "/api/traces/" + trace_id.strip())
    traces = data.get("data") or []
    if not traces:
        return {"trace": trace_id, "found": False}
    result = _parse_jaeger_trace(traces[0])
    result["found"] = True
    return result


def intent(text):
    m = re.fullmatch(
        r"(?:部署|发布)\s*([a-z0-9.-]+)\s*(?:到|至)\s*([a-z0-9.-]+)", text.strip()
    )
    if m:
        return dict(
            action="Argo CD 同步", name=kube_name(m[1]), namespace=kube_name(m[2])
        )
    m = re.fullmatch(
        r"创建\s*(mysql|redis|elasticsearch|rocketmq)\s+([a-z0-9.-]+)\s*(?:到|至)\s*([a-z0-9.-]+)",
        text.strip(),
        re.I,
    )
    if m:
        return dict(
            action="Dify 创建中间件",
            component=m[1].lower(),
            name=kube_name(m[2]),
            namespace=kube_name(m[3]),
        )
    raise HTTPException(
        400, "示例：部署 checkout 到 staging，或 创建 redis cache 到 staging"
    )


async def change(plan, token):
    ns = plan["namespace"]
    name = plan["name"]
    if ns != os.getenv("KUBE_NAMESPACE") or os.getenv("OPS_APPLY") != "1":
        raise HTTPException(403, "未授权的命名空间或未开启 OPS_APPLY")
    if plan["action"] == "Argo CD 同步":
        if name not in os.getenv("ARGO_APPS", "").split(","):
            raise HTTPException(403, "应用未授权")
        url = "/api/v1/applications/" + name
        app = await remote("ARGO", url)
        dest = app["spec"]["destination"]
        if (
            dest.get("namespace") != ns
            or not os.getenv("ARGO_DESTINATION")
            or (dest.get("server") or dest.get("name")) != os.getenv("ARGO_DESTINATION")
        ):
            raise HTTPException(409, "目标集群不匹配")
        revision = app["status"]["sync"]["revision"]
        if not revision or not re.fullmatch("[a-f0-9]{40}", revision):
            raise HTTPException(409, "需要确定的 Git 提交")
        await remote(
            "ARGO",
            url + "/sync",
            {"revision": revision, "prune": False, "dryRun": False},
        )
        return {
            "状态": "已提交同步，请核对 Argo CD 健康状态与 Kubernetes 副本",
            "提交": revision,
        }
    if plan["component"] not in os.getenv("DIFY_COMPONENTS", "").split(","):
        raise HTTPException(403, "组件未授权")
    result = await remote(
        "DIFY",
        "/workflows/run",
        {
            "inputs": {
                "component": plan["component"],
                "instance": name,
                "namespace": ns,
                "request_id": token,
            },
            "user": "opscopilot",
            "response_mode": "blocking",
        },
    )
    return {
        "工作流": result.get("workflow_run_id"),
        "状态": result["data"]["status"],
        "说明": "请在目标集群复核资源就绪状态",
    }


def install(app, db, get, items):
    db.execute(
        "create table if not exists ops (project text,kind text,body text,primary key(project,kind))"
    )

    def read(p, k, default=None):
        get(p, "project")
        row = db.execute(
            "select body from ops where project=? and kind=?", (p, k)
        ).fetchone()
        return json.loads(row[0]) if row else default

    def save(p, k, v):
        get(p, "project")
        db.execute(
            "insert or replace into ops values(?,?,?)",
            (p, k, json.dumps(v, ensure_ascii=False)),
        )

    def state(p):
        d = read(p, "snapshot", {})
        muted = read(p, "mute", {})
        for a in d.get("alerts", []):
            a["until"] = muted.get(a["name"] + "|" + a["service"], 0)
        return d

    async def safe(coro):
        try:
            async with asyncio.timeout(45):
                return await coro
        except HTTPException:
            raise
        except Exception:
            raise HTTPException(
                502,
                "请求未确认，请检查服务配置、权限或目标状态。变更操作请先核对结果。",
            )

    @app.get("/api/craft-status")
    async def craft_status():
        exe = shutil.which("craft-anything-cli")
        if not exe:
            return {"installed": False}

        async def check(command):
            proc = await asyncio.create_subprocess_exec(
                exe, command, stdout=-1, stderr=-3
            )
            try:
                return (
                    (await asyncio.wait_for(proc.communicate(), 15))[0].decode().strip()
                )
            finally:
                if proc.returncode is None:
                    proc.kill()
                    await proc.wait()

        version = await safe(check("--version"))
        try:
            checks = {
                r["name"]: r["status"]
                for r in json.loads(await check("doctor"))["checks"]
            }
        except Exception:
            checks = {}
        return dict(
            installed=True,
            version=version,
            mcp=checks.get("mcp:self-test") == "ok",
            codex=checks.get("registration:codex") == "ok",
        )

    @app.get("/api/ops/{p}")
    async def dashboard(p: str):
        d = state(p)
        return dict(
            **d,
            rca=diagnosis(d),
            profiles=PERSONAS,
            ledger=read(p, "ledger", {}),
            resources=read(p, "resources", []),
            audit=read(p, "audit", []),
            sources=[
                k
                for k in [
                    "ALERTMANAGER_URL",
                    "JAEGER_URL",
                    "LOKI_URL",
                    "REDIS_URL",
                    "MYSQL_URL",
                    "ES_URL",
                    "ROCKETMQ_URL",
                    "KUBE_API",
                    "ARGO_URL",
                    "DIFY_URL",
                ]
                if os.getenv(k)
            ],
            namespace=os.getenv("KUBE_NAMESPACE", ""),
            apply=os.getenv("OPS_APPLY") == "1",
            vault=bool(os.getenv("OPS_MASTER_KEY")),
        )

    @app.post("/api/ops/{p}/snapshot")
    async def upload(p: str, d: Snapshot):
        snap = d.model_dump()
        if len(json.dumps(snap)) > 4500000:
            raise HTTPException(413, "快照过大")
        save(p, "snapshot", dict(**snap, source="导入快照", at=time.time()))
        save(p, "mute", {})
        return True

    @app.post("/api/ops/{p}/sync/{source}")
    async def sync(p: str, source: str):
        target = {"log": "logs", "alert": "alerts", "trace": "spans"}.get(source)
        if not target:
            raise HTTPException(400)
        get(p, "project")
        rows = await safe(collect(source))
        snap = read(p, "snapshot", {})
        if snap.get("source") != "实时采集快照":
            snap = {}
            save(p, "mute", {})
        snap.update(source="实时采集快照", at=time.time())
        snap[target] = rows
        snap[target + "At"] = time.time()
        save(p, "snapshot", snap)
        return len(rows)

    @app.post("/api/ops/{p}/mute")
    async def mute(p: str, x: dict):
        d = state(p)
        if not any(
            a["name"] == x["name"] and a["service"] == x["service"]
            for a in d.get("alerts", [])
        ):
            raise HTTPException(404)
        if x.get("minutes") not in [0, 15, 60, 240]:
            raise HTTPException(400)
        rules = read(p, "mute", {})
        rules[x["name"] + "|" + x["service"]] = time.time() + x["minutes"] * 60
        save(p, "mute", rules)
        return True

    @app.post("/api/ops/{p}/ledger")
    async def billing(p: str, d: Ledger):
        if len(d.weights) > 30 or len(d.rows) * max(len(d.weights), 1) > 30000:
            raise HTTPException(413)
        save(p, "ledger", dict(raw=d.model_dump(mode="json"), lines=allocate(d)))
        return True

    @app.post("/api/ops/{p}/resources")
    async def resource(p: str, x: dict):
        resources = read(p, "resources", [])
        if x.get("remove"):
            resources = [r for r in resources if r["id"] != x["remove"]]
        else:
            if not x.get("name") or not x.get("body"):
                raise HTTPException(400)
            resources.insert(
                0,
                dict(
                    name=str(x["name"])[:120],
                    body=str(x["body"])[:4000],
                    id=uuid.uuid4().hex,
                ),
            )
        save(p, "resources", resources)
        return True

    @app.post("/api/ops/{p}/search")
    async def lookup(p: str, x: dict):
        corpus = [(r["name"], r["body"]) for r in read(p, "resources", [])]
        for f in items("file") + items("memory"):
            if f["project"] == p:
                corpus.extend(
                    (f["name"], f["body"][i : i + 800])
                    for i in range(0, len(f["body"]), 750)
                )
        return await asyncio.to_thread(search, str(x["q"])[:500], corpus, 8)

    @app.get("/api/ops/{p}/inspect/{item}")
    async def inspect(p: str, item: str):
        get(p, "project")
        if item in ("pods", "services", "deployments"):
            return await safe(kube_list(item))
        if item == "ArgoCD":
            data = await safe(remote("ARGO", "/api/v1/applications"))
            return [
                dict(
                    name=x["metadata"]["name"],
                    health=x["status"]["health"]["status"],
                    sync=x["status"]["sync"]["status"],
                )
                for x in data["items"]
                if x["metadata"]["name"] in os.getenv("ARGO_APPS", "").split(",")
            ]
        return await safe(middleware(item))

    @app.post("/api/ops/{p}/prepare")
    async def prepare(p: str, x: dict):
        try:
            plan = intent(x["text"])
        except (KeyError, TypeError, ValueError):
            raise HTTPException(400, "资源名称格式错误")
        proposal = dict(plan=plan, id=uuid.uuid4().hex, expires=time.time() + 300)
        save(p, "proposal", proposal)
        return proposal

    @app.post("/api/ops/{p}/approve")
    async def approve(p: str, x: dict):
        proposal = read(p, "proposal")
        if (
            not proposal
            or proposal["id"] != x.get("id")
            or proposal["expires"] < time.time()
            or x.get("approved") is not True
        ):
            raise HTTPException(409, "请重新生成变更单并确认")
        save(p, "proposal", None)
        record = dict(**proposal, at=time.time(), status="提交中")
        save(p, "audit", [record] + read(p, "audit", [])[:99])
        try:
            result = await safe(change(proposal["plan"], proposal["id"]))
            record["status"] = str(result.get("状态", "已提交"))[:100]
            return result
        except HTTPException as e:
            record["status"] = (
                "未授权或校验失败"
                if e.status_code in (403, 409)
                else "结果未知，需核实"
            )
            raise
        finally:
            save(
                p,
                "audit",
                [record if r["id"] == record["id"] else r for r in read(p, "audit")],
            )

    def enrich(r, context, corpus):
        for x in (read(r.project, "resources", []) if getattr(r,"knowledge",True) else []):
            corpus.append((x["name"], x["body"]))
        expert = route(r.role, r.prompt)
        if r.role not in ("Ops Agent", "通用助理", *PERSONAS):
            return "", ""
        d = state(r.project)
        analysis = ""
        if expert == "FinOps 专家":
            totals = Counter()
            for b in read(r.project, "ledger", {}).get("lines", []):
                totals[b["month"], b["cloud"], b["currency"], b["team"]] += b["cents"]
            if totals:
                analysis = (
                    "### 分摊结果\n"
                    + "\n".join(
                        "- " + " / ".join(k) + f" · {v / 100:.2f}"
                        for k, v in totals.items()
                    )[:4000]
                )
        elif d and re.search(
            "告警|异常|故障|根因|日志|链路|超时|排查|分析|诊断|健康", r.prompt
        ):
            analysis = "数据来源 · " + d["source"] + "\n\n" + summary(d, r.prompt)
        if analysis:
            context.insert(0, analysis)
        return expert, analysis

    return enrich
