"""数据源连通性探测：保存前/保存后真实请求一次，返回可读结果。"""
import asyncio

import httpx

PROBES = {
    "loki": ("GET", "/loki/api/v1/status/buildinfo"),
    "jaeger": ("GET", "/api/services"),
    "elasticsearch": ("GET", "/_cluster/health"),
    "prometheus": ("GET", "/api/v1/status/buildinfo"),
    "alertmanager": ("GET", "/api/v2/status"),
    "rocketmq": ("GET", "/cluster/list.query"),
}


async def probe(key, cfg, timeout=8):
    spec = PROBES.get(key)
    if not spec:
        return {"ok": False, "detail": "暂不支持该类型的连通性测试"}
    url = (cfg or {}).get("url", "").strip().rstrip("/")
    if not url:
        return {"ok": False, "detail": "地址为空"}
    method, route = spec
    headers = {}
    auth = None
    token = (cfg or {}).get("token", "").strip()
    if token:
        headers["Authorization"] = "Bearer " + token
    user = (cfg or {}).get("user", "").strip()
    password = (cfg or {}).get("password", "").strip()
    if user:
        auth = (user, password)
    try:
        async with httpx.AsyncClient(timeout=timeout, headers=headers, auth=auth) as c:
            r = await c.request(method, url + route)
        if r.status_code < 400:
            extra = ""
            try:
                obj = r.json()
                if key == "loki" and obj.get("version"):
                    extra = f"（Loki {obj['version']}）"
                elif key == "prometheus" and obj.get("data", {}).get("version"):
                    extra = f"（Prometheus {obj['data']['version']}）"
                elif key == "elasticsearch":
                    extra = f"（集群 {obj.get('cluster_name', '?')}，状态 {obj.get('status', '?')}）"
            except Exception:
                pass
            return {"ok": True, "detail": f"连接成功 HTTP {r.status_code}{extra}"}
        return {"ok": False, "detail": f"HTTP {r.status_code}：{r.text[:120]}"}
    except httpx.ConnectError:
        return {"ok": False, "detail": "无法连接，请确认地址与端口、网络可达性"}
    except httpx.TimeoutException:
        return {"ok": False, "detail": "连接超时（8s）"}
    except Exception as e:
        return {"ok": False, "detail": type(e).__name__ + ": " + str(e)[:120]}
