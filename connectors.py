"""Optional localhost-only MCP adapters. Enable endpoints with environment variables."""

import settings

import os, re, httpx
from mcp.server.fastmcp import FastMCP

mcp = FastMCP(
    "Studio",
    host="127.0.0.1",
    port=int(os.getenv("CONNECTOR_PORT", "8788")),
    stateless_http=True,
    json_response=True,
)


@mcp.tool()
def summarize_numbers(numbers: list[float]) -> dict:
    """计算数值统计，全部在本机执行。"""
    return {
        "count": len(numbers),
        "sum": sum(numbers),
        "mean": sum(numbers) / len(numbers) if numbers else None,
    }


if os.getenv("GITHUB_REPO"):

    @mcp.tool()
    async def repository_issues() -> list:
        """读取配置仓库的最近 20 条开放议题。"""
        repo = os.environ["GITHUB_REPO"]
        if not re.fullmatch(r"[\w.-]+/[\w.-]+", repo):
            raise ValueError("仓库名无效")
        token = os.getenv("GITHUB_TOKEN", "")
        async with httpx.AsyncClient() as client:
            r = await client.get(
                "https://api.github.com/repos/" + repo + "/issues?per_page=20",
                headers={"Authorization": "Bearer " + token} if token else {},
            )
            r.raise_for_status()
            return [
                dict(title=x["title"], url=x["html_url"])
                for x in r.json()
                if "pull_request" not in x
            ]


from notify_channels import post_chat as send, mail, mail_ready


if os.getenv("DINGTALK_WEBHOOK"):

    @mcp.tool()
    async def dingtalk_post(text: str) -> str:
        """向预设钉钉群发送纯文本运维通知，最多 2048 字节。"""
        return await send("DINGTALK_WEBHOOK", text)


if mail_ready():

    @mcp.tool()
    async def email_send(subject: str, text: str) -> str:
        """向预设运维邮箱发送纯文本邮件，需提供主题和正文。"""
        return await mail(subject, text)


if os.getenv("FEISHU_WEBHOOK"):

    @mcp.tool()
    async def feishu_post(text: str) -> str:
        """向配置的飞书群发送文本。"""
        return await send("FEISHU_WEBHOOK", text)


if os.getenv("WECOM_WEBHOOK"):

    @mcp.tool()
    async def wecom_post(text: str) -> str:
        """向配置的企业微信群发送文本。"""
        return await send("WECOM_WEBHOOK", text)


from adapters import browser_flow, database, kube_list, kube_update
import asyncio


@mcp.tool()
async def database_read(
    table: str = "", column: str = "", value: str = "", limit: int = 20
) -> dict:
    """列出允许访问的数据表，或按列精确筛选记录。"""
    return await asyncio.to_thread(database, table, column, value, limit)


mcp.tool()(browser_flow)
if all(os.getenv(x) for x in ["KUBE_API", "KUBE_TOKEN", "KUBE_NAMESPACE"]):
    mcp.tool()(kube_list)
    if os.getenv("KUBE_WRITE") == "1" and os.getenv("KUBE_DEPLOYMENTS"):
        mcp.tool()(kube_update)

from typing import Literal

if any(os.getenv(k) for k in ["MYSQL_URL", "REDIS_URL", "ES_URL", "ROCKETMQ_URL"]):

    @mcp.tool()
    async def inspect_middleware(
        service: Literal["MySQL", "Redis", "Elasticsearch", "RocketMQ"],
    ) -> str:
        """读取已配置中间件的运行状态和诊断摘要，敏感内容可能发送至当前模型。"""
        import ops, json

        try:
            return json.dumps(
                await ops.middleware(service), ensure_ascii=False, default=str
            )[:10000]
        except Exception:
            return "服务未配置或查询失败"


@mcp.tool()
async def log_query(
    keyword: str = "",
    service: str = "",
    since: str = "1h",
    limit: int = 200,
) -> str:
    """按关键词、服务名和时间窗查询 Loki 日志（如 15m/1h/24h），返回异常计数与日志，可用 trace 字段下钻链路。"""
    import ops, json

    try:
        data = await ops.log_query(keyword, service, since, limit)
        return json.dumps(data, ensure_ascii=False, default=str)[:14000]
    except Exception:
        return "日志查询失败：请检查 Loki 数据源配置与连通性"


@mcp.tool()
async def trace_query(service: str = "", limit: int = 20) -> str:
    """列出 Jaeger/Tempo 最近链路摘要（traceId、跨度、错误数、最慢跨度）。"""
    import ops, json

    try:
        data = await ops.trace_query(service, limit)
        return json.dumps(data, ensure_ascii=False, default=str)[:12000]
    except Exception:
        return "链路查询失败：请检查 Jaeger/Tempo 数据源配置与连通性"


@mcp.tool()
async def trace_get(trace_id: str) -> str:
    """按 traceId 获取完整调用链时间线、错误跨度与最慢跨度，用于延迟与根因分析。"""
    import ops, json

    try:
        data = await ops.trace_get(trace_id)
        return json.dumps(data, ensure_ascii=False, default=str)[:14000]
    except Exception:
        return "链路详情查询失败：请检查 traceId 或 Jaeger 配置"


if __name__ == "__main__":
    import uvicorn, secrets

    service = mcp.streamable_http_app()
    token = os.getenv("CONNECTOR_TOKEN", "")
    if (
        any(
            os.getenv(x)
            for x in [
                "MYSQL_URL",
                "REDIS_URL",
                "ES_URL",
                "ROCKETMQ_URL",
                "GITHUB_REPO",
                "DINGTALK_WEBHOOK",
                "SMTP_HOST",
                "FEISHU_WEBHOOK",
                "WECOM_WEBHOOK",
                "KUBE_API",
                "BROWSER_SITE",
                "DATABASE_URL",
            ]
        )
        and len(token) < 24
    ):
        raise SystemExit("启用外部服务前需设置至少 24 字符的 CONNECTOR_TOKEN")

    async def guard(scope, receive, send):
        if token and scope["type"] == "http":
            auth = dict(scope["headers"]).get(b"authorization", b"")
            if not secrets.compare_digest(auth, ("Bearer " + token).encode()):
                from starlette.responses import Response

                return await Response(status_code=403)(scope, receive, send)
        await service(scope, receive, send)

    uvicorn.run(guard, host="127.0.0.1", port=int(os.getenv("CONNECTOR_PORT", "8788")))
