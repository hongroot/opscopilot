import settings
from model_errors import StreamFailure
import os, json, httpx, asyncio, re, uuid
from mcp import ClientSession
from mcp.client.streamable_http import streamable_http_client
from contextlib import asynccontextmanager

models = {
    k: os.getenv(v, os.getenv("MODEL", ""))
    for k, v in [("快速", "FAST_MODEL"), ("深度", "DEEP_MODEL")]
}
servers = json.loads(os.getenv("MCP_SERVERS", "{}"))


@asynccontextmanager
async def session(name):
    async with configured_session(servers[name]) as s:
        yield s


@asynccontextmanager
async def configured_session(cfg):
    token = cfg.get("bearer") or os.getenv(cfg.get("token_env", ""), "")
    async with httpx.AsyncClient(
        headers={"Authorization": "Bearer " + token} if token else {}, timeout=30
    ) as c:
        async with streamable_http_client(cfg["url"], http_client=c) as (r, w, _):
            async with ClientSession(r, w) as s:
                await s.initialize()
                yield s


async def chat(messages, model, tools, emit):
    from providers import endpoint

    base, key = endpoint()
    payload = dict(model=model, messages=messages, stream=True)
    if tools and base=="https://api.deepseek.com" and (model.startswith("deepseek-v4-") or model=="deepseek-flash"):
        payload["thinking"]={"type":"disabled"}
    if tools:
        payload["tools"] = tools
    async with httpx.AsyncClient(timeout=100) as c:
        async with c.stream(
            "POST",
            base + "/chat/completions",
            headers={"Authorization": "Bearer " + key} if key else {},
            json=payload,
        ) as r:
            if not r.is_success:
                await r.aread()
                r.raise_for_status()
            calls = {}
            content = ""
            async for line in r.aiter_lines():
                if not line.startswith("data:"):
                    continue
                data = line[5:].strip()
                if data == "[DONE]":
                    break
                if not data:
                    continue
                obj = json.loads(data)
                if "error" in obj:
                    raise StreamFailure(obj["error"])
                tokens = (obj.get("usage") or {}).get("total_tokens")
                if isinstance(tokens, int) and tokens > 0:
                    emit("usage",tokens)
                if not obj.get("choices"):
                    continue
                d = obj["choices"][0].get("delta") or {}
                if d.get("content"):
                    content += d["content"]
                    emit("text", d["content"])
                for t in d.get("tool_calls", []):
                    call = calls.setdefault(
                        t.get("index", 0),
                        dict(
                            id="", type="function", function=dict(name="", arguments="")
                        ),
                    )
                    if t.get("id"):
                        call["id"] = t["id"]
                    for k in ("name", "arguments"):
                        call["function"][k] += t.get("function", {}).get(k) or ""
            if not content and not calls:
                raise ValueError("空响应")
            return content, list(calls.values())


async def agent(messages, model, stats, permission, emit, confirm, mcp=None):
    tools = (
        [
            dict(
                type="function",
                function=dict(
                    name="table_summary",
                    description="返回已选表格的准确统计",
                    parameters={"type": "object", "properties": {}},
                ),
            )
        ]
        if stats
        else []
    )
    if permission == "需确认" and os.getenv("SANDBOX") == "1":
        tools.append(
            dict(
                type="function",
                function=dict(
                    name="python_calc",
                    description="离线 Python 计算，无文件和网络",
                    parameters={
                        "type": "object",
                        "properties": {"code": {"type": "string"}},
                        "required": ["code"],
                    },
                ),
            )
        )
    from hub import builtin, invoke, target

    local_tools = {}
    if permission == "需确认":
        local_tools = await builtin()
        for key, t in local_tools.items():
            if (
                key == "database_read"
                and not os.getenv("DATABASE_URL")
                or key == "browser_flow"
                and not os.getenv("BROWSER_SITE")
            ):
                local_tools[key] = None
                continue
            tools.append(
                dict(
                    type="function",
                    function=dict(
                        name=key, description=t.description, parameters=t.inputSchema
                    ),
                )
            )
    links = {}
    if permission == "需确认":
        for name in servers:
            if mcp is not None and name not in mcp:
                continue
            async with session(name) as s:
                for t in (await s.list_tools()).tools[:20]:
                    alias = "external_" + str(len(links))
                    links[alias] = (name, t.name)
                    tools.append(
                        dict(
                            type="function",
                            function=dict(
                                name=alias,
                                description=f"{name}.{t.name} {t.description}"[:800],
                                parameters=t.inputSchema,
                            ),
                        )
                    )
    for n in range(5):
        content, calls = await chat(messages, model, tools if n < 4 else [], emit)
        if not calls:
            return
        if n == 4 or len(calls) > 6:
            raise ValueError("调用次数超限")
        messages.append(dict(role="assistant", content=content, tool_calls=calls))
        for call in calls:
            f = call["function"]
            key = f["name"]
            args = json.loads(f["arguments"] or "{}")
            if key == "table_summary":
                result = stats
            elif permission == "需确认" and (
                local_tools.get(key)
                or key in links
                or (key == "python_calc" and os.getenv("SANDBOX") == "1")
            ):
                if not await confirm(
                    str(links.get(key, key)) + " " + target(key), args
                ):
                    result = "用户拒绝执行"
                elif key == "python_calc" or key in local_tools:
                    result = await invoke(key, args)
                else:
                    host, tool = links[key]
                    async with session(host) as s:
                        result = (await s.call_tool(tool, args)).model_dump_json()
            else:
                raise ValueError("未授权的工具")
            emit("step", "工具返回 · " + str(links.get(key, key)))
            messages.append(
                dict(role="tool", tool_call_id=call["id"], content=result[:12000])
            )


async def sandbox(code, report=False):
    name = "studio-" + uuid.uuid4().hex
    p = await asyncio.create_subprocess_exec(
        "docker",
        "run",
        "--rm",
        "--pull=never",
        "--name",
        name,
        "--network=none",
        "--read-only",
        "--cap-drop=ALL",
        "--security-opt=no-new-privileges",
        "--memory=128m",
        "--pids-limit=24",
        "--cpus=.5",
        "--user=65534",
        "python:3.12-alpine",
        "python",
        "-I",
        "-B",
        "-c",
        code[:20000],
        stdout=-1,
        stderr=-2,
    )
    try:
        async with asyncio.timeout(12):
            buf = bytearray()
            while chunk := await p.stdout.read(4096):
                buf.extend(chunk)
                if len(buf) > 16000:
                    break
            output = buf[:16000].decode(errors="replace")
            if report:
                if len(buf) > 16000:
                    return {"message": "输出超限，已终止", "output": output}
                status = await p.wait()
                return {
                    "message": f"进程退出码 {status}",
                    "output": output,
                    "exit": status,
                }
            return output
    finally:
        if p.returncode is None:
            await (
                await asyncio.create_subprocess_exec(
                    "docker", "rm", "-f", name, stdout=-3, stderr=-3
                )
            ).wait()
            await p.wait()
