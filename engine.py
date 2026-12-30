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

    # 只读连接器：默认「只读 / 仅导出」档也允许模型自动调用并直接执行，
    # 这样 @专家 的集群巡检、无人值守定时任务才能真正读取实时状态。
    # 写/副作用工具（扩缩容、发群消息、邮件、浏览器自动化等）不在此列，
    # 仍只在「需确认」档挂载并逐次人工确认。
    AUTO_READONLY_TOOLS = {
        "kube_list",
        "repository_issues",
        "database_read",
        "inspect_middleware",
        "summarize_numbers",
        "log_query",
        "trace_query",
        "trace_get",
    }
    local_tools = {}
    all_local = await builtin()

    def tool_spec(key, t):
        return dict(
            type="function",
            function=dict(name=key, description=t.description, parameters=t.inputSchema),
        )

    if permission == "需确认":
        local_tools = dict(all_local)
        for key, t in local_tools.items():
            if (
                key == "database_read"
                and not os.getenv("DATABASE_URL")
                or key == "browser_flow"
                and not os.getenv("BROWSER_SITE")
            ):
                local_tools[key] = None
                continue
            tools.append(tool_spec(key, t))
    elif permission in ("只读", "仅导出"):
        for key in sorted(AUTO_READONLY_TOOLS):
            t = all_local.get(key)
            if not t:
                continue
            # 未配置真实数据库时不挂示例/内存样例工具，避免把样例当真实数据
            if key == "database_read" and not os.getenv("DATABASE_URL"):
                continue
            local_tools[key] = t
            tools.append(tool_spec(key, t))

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
    # 有可用工具时，强约束模型“先取数再回答”，避免 flash 类弱模型只回文字、
    # 甚至脑补“本地模式/连接器不可用”的拒答。
    if tools:
        directive = (
            "\n\n【工具使用要求】你已连接实时工具（如 kube_list、log_query、"
            "trace_query/trace_get、database_read、inspect_middleware）。"
            "凡涉及当前集群健康、日志、调用链/延迟、数据库或中间件状态，"
            "必须先调用对应工具取得真实返回，再基于返回数据作答；"
            "严禁在未调用工具时声称“无法访问/本地模式/连接器未启用”，"
            "也不得把通用检查框架冒充为实时巡检结论。"
        )
        if messages and messages[0].get("role") == "system":
            messages[0]["content"] = str(messages[0].get("content", "")) + directive
        else:
            messages.insert(0, {"role": "system", "content": directive.strip()})

    nudged = False
    last_user = ""
    for _m in reversed(messages):
        if _m.get("role") == "user":
            last_user = str(_m.get("content", ""))
            break
    live_intent = bool(
        re.search(
            r"k8s|kubernetes|集群|巡检|日志|log\s*query|链路|trace|延迟|耗时|p9[59]|"
            r"数据库|慢查询|\bsql\b|中间件|redis|mysql|postgres|elastic|rocketmq|"
            r"kafka|rabbitmq|工单|itsm|gpu|显存|pod|deployment|节点|告警|监控|副本",
            last_user,
            re.I,
        )
    )
    for n in range(6):
        # 首轮缓冲文本：若模型直接调工具则丢弃开场白；若纯文本则结束后回放，
        # 若弱模型首轮“光说不练”，丢弃拒答并强制纠正一次。
        buffered = []

        def chat_emit(k, v, _n=n, _buf=buffered):
            if _n == 0 and tools and k == "text":
                _buf.append(v)
                return
            emit(k, v)

        content, calls = await chat(
            messages, model, tools if n < 5 else [], chat_emit
        )
        if not calls:
            if tools and not nudged and n == 0 and live_intent:
                nudged = True
                emit("step", "模型首轮未发起工具调用，已要求先调用实时工具")
                messages.append(
                    dict(role="assistant", content=content or "".join(buffered))
                )
                messages.append(
                    dict(
                        role="user",
                        content=(
                            "你还没有调用任何工具。涉及实时数据的问题必须立即调用合适的工具"
                            "（集群用 kube_list，日志用 log_query，链路用 trace_query/trace_get，"
                            "数据库用 database_read，中间件用 inspect_middleware），"
                            "拿到真实返回后再输出结论；现在请直接发起工具调用。"
                        ),
                    )
                )
                continue
            if buffered:
                emit("text", "".join(buffered))
            return
        if n == 5 or len(calls) > 6:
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
            elif permission in ("只读", "仅导出") and local_tools.get(key):
                # 只读档：local_tools 仅包含 AUTO_READONLY_TOOLS 中真实注册的工具
                result = await invoke(key, args)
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
