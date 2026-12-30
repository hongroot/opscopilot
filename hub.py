"""One catalog for manual execution and the model's approved tool calls."""

import os, asyncio, json
from urllib.parse import urlsplit
from connectors import mcp

labels = {
    "summarize_numbers": ("本地计算", "统计数值", "", {"numbers": [120, 360, 240]}),
    "python_calc": (
        "Docker Python",
        "隔离运行",
        "SANDBOX=1",
        {"code": "print(sum(range(1, 101)))"},
    ),
    "repository_issues": ("GitHub", "读取开放议题", "GITHUB_REPO", {}),
    "dingtalk_post": ("钉钉", "发送群消息", "DINGTALK_WEBHOOK，可选 DINGTALK_SECRET", {}),
    "email_send": ("邮箱", "发送运维邮件", "SMTP_HOST、SMTP_USER、SMTP_PASSWORD、SMTP_FROM、SMTP_TO，支持 SSL 或 STARTTLS", {}),
    "feishu_post": ("飞书", "发送群消息", "FEISHU_WEBHOOK", {}),
    "wecom_post": ("企业微信", "发送群消息", "WECOM_WEBHOOK", {}),
    "database_read": (
        "数据库",
        "查询表格",
        "DATABASE_URL + DB_TABLES",
        {"table": ""} if os.getenv("DATABASE_URL") else {"table": "sales"},
    ),
    "browser_flow": (
        "浏览器自动化",
        "填写、点击和提取",
        "BROWSER_SITE",
        {}
        if os.getenv("BROWSER_SITE")
        else {
            "fill_selector": "#name",
            "text": "小李",
            "click_selector": "button",
            "read_selector": "output",
        },
    ),
    "kube_list": (
        "Kubernetes",
        "查看资源",
        "KUBE_API + KUBE_NAMESPACE + KUBE_TOKEN",
        {},
    ),
    "kube_update": (
        "Kubernetes",
        "调整副本或重启",
        "KUBE_WRITE=1 + KUBE_DEPLOYMENTS",
        {},
    ),
    "log_query": (
        "可观测性",
        "查询日志",
        "设置→数据源配置 Loki（或 LOKI_URL）",
        {"keyword": "ERROR", "since": "1h", "limit": 100},
    ),
    "trace_query": (
        "可观测性",
        "链路列表",
        "设置→数据源配置 Jaeger/Tempo（或 JAEGER_URL）",
        {"limit": 20},
    ),
    "trace_get": (
        "可观测性",
        "链路详情",
        "设置→数据源配置 Jaeger/Tempo（或 JAEGER_URL）",
        {"trace_id": ""},
    ),
}


async def builtin():
    return {t.name: t for t in await mcp.list_tools()}


def target(key):
    if key.startswith("kube_"):
        return os.getenv("KUBE_NAMESPACE", "") + " " + os.getenv("KUBE_DEPLOYMENTS", "")
    if key == "log_query":
        import datasource_store

        cfg = datasource_store.get("loki") or {}
        return "Loki " + cfg.get("url", "")
    if key in ("trace_query", "trace_get"):
        import datasource_store

        cfg = datasource_store.get("jaeger") or {}
        return "Jaeger " + (cfg.get("service") or cfg.get("url", ""))
    if key == "repository_issues":
        return os.getenv("GITHUB_REPO", "")
    if key == "browser_flow":
        return urlsplit(os.getenv("BROWSER_SITE", "")).hostname or "内置问候页"
    if key == "database_read":
        return (
            os.getenv("DB_TABLES", "")
            if os.getenv("DATABASE_URL")
            else "内存样例 sales"
        )
    if key=="email_send":
        return os.getenv("SMTP_LABEL") or os.getenv("SMTP_TO","未配置收件人")
    if key in ("feishu_post", "wecom_post", "dingtalk_post"):
        return os.getenv(key.split("_")[0].upper() + "_LABEL", "已配置的群机器人")
    return ""


async def catalog():
    from engine import servers

    tools = await builtin()
    result = []
    runtime_gate = {"log_query": "loki", "trace_query": "jaeger", "trace_get": "jaeger"}
    for key, (group, name, hint, example) in labels.items():
        registered = key in tools
        available = registered
        schema = tools[key].inputSchema if registered else {}
        if key in runtime_gate:
            import datasource_store

            available = registered and datasource_store.is_configured(runtime_gate[key])
        if key == "python_calc":
            available = os.getenv("SANDBOX") == "1"
            schema = {"properties": {"code": {"type": "string"}}, "required": ["code"]}
        demo = (key == "database_read" and not os.getenv("DATABASE_URL")) or (
            key == "browser_flow" and not os.getenv("BROWSER_SITE")
        )
        result.append(
            dict(
                id=key,
                group=group,
                name=name,
                available=available,
                registered=registered,
                hint=hint,
                example=example,
                params=schema,
                demo=demo,
                target=target(key),
            )
        )
    return dict(tools=result, servers=list(servers))


async def invoke(key, args, server=""):
    from engine import sandbox, session, servers

    if server:
        if server not in servers:
            raise ValueError()
        async with session(server) as s:
            res = await s.call_tool(key, args)
            if res.isError:
                raise ValueError()
            return "\n".join(getattr(c, "text", "") for c in res.content)[:30000]
    if key == "python_calc" and os.getenv("SANDBOX") == "1":
        return await sandbox(args["code"])
    if key not in await builtin():
        raise ValueError()
    result = await mcp.call_tool(key, args)
    # 不同 FastMCP 版本/返回类型下，进程内 call_tool 可能返回：
    # 内容列表、(内容列表, 结构化结果) 元组，或 CallToolResult。统一归一化为内容列表。
    if isinstance(result, tuple):
        result = result[0]
    if hasattr(result, "content"):
        if getattr(result, "isError", False):
            raise ValueError("工具返回错误")
        result = result.content
    texts = []
    for x in result or []:
        texts.append(getattr(x, "text", None) if not isinstance(x, str) else x)
    return "\n".join(t for t in texts if t is not None)[:30000]


def install(app):
    from fastapi import HTTPException

    @app.get("/api/hub")
    async def index():
        return await catalog()

    @app.post("/api/hub/discover")
    async def discover(data: dict):
        from engine import session, servers

        name = data.get("server")
        if name not in servers:
            raise HTTPException(400, "服务未配置")
        try:
            async with asyncio.timeout(20), session(name) as s:
                return [
                    dict(
                        id=t.name,
                        name=t.name,
                        group=name,
                        server=name,
                        available=True,
                        params=t.inputSchema,
                        example={},
                        target=t.description or "",
                    )
                    for t in (await s.list_tools()).tools
                ]
        except Exception:
            raise HTTPException(502, "无法连接 MCP，请检查地址或认证")

    @app.post("/api/hub/run")
    async def run(data: dict):
        if data.get("approved") is not True:
            raise HTTPException(403, "请先确认执行")
        if len(json.dumps(data)) > 48000:
            raise HTTPException(413, "参数过长")
        try:
            async with asyncio.timeout(40):
                return {
                    "result": await invoke(
                        data["id"], data["args"], data.get("server", "")
                    )
                }
        except TimeoutError:
            raise HTTPException(504, "请求超时，请先核对执行结果再重试")
        except Exception:
            raise HTTPException(422, "执行失败，请检查参数、服务配置和访问权限")
