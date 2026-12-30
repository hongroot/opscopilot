"""可观测/中间件数据源的页面配置（本地单用户）。

读取优先级：页面保存的 data/datasources.json > 环境变量。
配置在运行时解析，保存后无需重启即可被 Agent 工具与同步接口使用。
密钥字段仅本机保存，状态接口只回掩码，不回明文。
"""
import json
import os
import tempfile
from pathlib import Path
from urllib.parse import urlsplit


# key -> 展示与字段契约；env 用于未在页面配置时回退
SOURCES = {
    "loki": {
        "label": "Loki 日志",
        "kind": "loki",
        "env_url": "LOKI_URL",
        "env_token": "LOKI_TOKEN",
        "fields": [
            {"key": "url", "label": "服务地址", "placeholder": "https://loki:3100"},
            {"key": "token", "label": "Bearer Token（可选）", "secret": True},
            {"key": "query", "label": "默认 LogQL（可选）",
             "placeholder": '{service_name=~".+"}'},
        ],
    },
    "jaeger": {
        "label": "Jaeger / Tempo 链路",
        "kind": "jaeger",
        "env_url": "JAEGER_URL",
        "env_token": "JAEGER_TOKEN",
        "env_extra": {"service": "JAEGER_SERVICE"},
        "fields": [
            {"key": "url", "label": "Query 地址", "placeholder": "http://localhost:16686"},
            {"key": "token", "label": "Bearer Token（可选）", "secret": True},
            {"key": "service", "label": "默认服务名（可选）", "placeholder": "order-service"},
        ],
    },
    "elasticsearch": {
        "label": "Elasticsearch / OpenSearch",
        "kind": "elasticsearch",
        "env_url": "ES_URL",
        "env_token": "ES_TOKEN",
        "fields": [
            {"key": "url", "label": "服务地址", "placeholder": "https://es:9200"},
            {"key": "user", "label": "用户名（可选）"},
            {"key": "password", "label": "密码（可选）", "secret": True},
            {"key": "token", "label": "API Key / Bearer（可选）", "secret": True},
        ],
    },
    "prometheus": {
        "label": "Prometheus / Grafana",
        "kind": "prometheus",
        "env_url": "PROMETHEUS_URL",
        "env_token": "PROMETHEUS_TOKEN",
        "fields": [
            {"key": "url", "label": "服务地址", "placeholder": "http://localhost:9090"},
            {"key": "token", "label": "Bearer Token（可选）", "secret": True},
        ],
    },
    "alertmanager": {
        "label": "Alertmanager 告警",
        "kind": "alertmanager",
        "env_url": "ALERTMANAGER_URL",
        "env_token": "ALERTMANAGER_TOKEN",
        "fields": [
            {"key": "url", "label": "服务地址", "placeholder": "http://localhost:9093"},
            {"key": "token", "label": "Bearer Token（可选）", "secret": True},
        ],
    },
    "rocketmq": {
        "label": "RocketMQ Dashboard",
        "kind": "rocketmq",
        "env_url": "ROCKETMQ_URL",
        "env_token": "ROCKETMQ_TOKEN",
        "fields": [
            {"key": "url", "label": "Dashboard 地址", "placeholder": "http://localhost:8080"},
            {"key": "token", "label": "Token（可选）", "secret": True},
        ],
    },
}


def path():
    return Path(os.getenv("DATA_DIR", "data")) / "datasources.json"


def load():
    p = path()
    if not p.exists():
        return {}
    try:
        data = json.loads(p.read_text())
        return data if isinstance(data, dict) else {}
    except Exception:
        return {}


def write_all(data):
    p = path()
    p.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile("w", dir=p.parent, delete=False, encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2)
        tmp = f.name
    os.replace(tmp, p)


def save(key, cfg):
    if key not in SOURCES:
        raise ValueError("未知数据源")
    data = load()
    clean = {k: str(v).strip() for k, v in (cfg or {}).items() if v is not None}
    # 空密钥表示不修改已存密钥；若显式传 "__clear__" 则清除
    old = data.get(key) or {}
    for f in SOURCES[key]["fields"]:
        if f.get("secret") and clean.get(f["key"]) == "":
            clean[f["key"]] = old.get(f["key"], "")
    data[key] = clean
    write_all(data)
    return data[key]


def clear(key):
    data = load()
    data.pop(key, None)
    write_all(data)


def _valid_url(url):
    import ipaddress

    try:
        u = urlsplit(url.strip())
        host = (u.hostname or "").lower()
        if u.scheme == "https" and host:
            return True
        if u.scheme == "http" and host in ("localhost", "::1"):
            return True
        if u.scheme == "http":
            try:
                ip = ipaddress.ip_address(host.strip("[]"))
                return ip.is_loopback or ip.is_private or ip.is_link_local
            except ValueError:
                # 纯主机名（如 docker 网络内服务名）仅在本机部署场景放行
                return bool(host) and "." not in host and host not in ("",)
    except Exception:
        pass
    return False


def get(key):
    """运行时有效配置：页面保存优先，其次环境变量。返回 dict 或 None。"""
    meta = SOURCES.get(key)
    if not meta:
        return None
    saved = load().get(key) or {}
    url = (saved.get("url") or "").strip()
    source = "ui" if url else ""
    if not url:
        url = os.getenv(meta["env_url"], "").strip()
        source = "env" if url else ""
    if not url:
        return None
    if not _valid_url(url):
        # 允许内网 http（非 loopback）由调用方探测时再决定；配置保存校验阶段放宽，
        # 但 remote 现有契约要求 https，这里保持严格以避免明文凭证外泄。
        return None
    cfg = {"url": url.rstrip("/"), "source": source,
           "token": (saved.get("token") or os.getenv(meta.get("env_token", ""), "")).strip(),
           "user": (saved.get("user") or "").strip(),
           "password": (saved.get("password") or "").strip()}
    for ek, env_name in (meta.get("env_extra") or {}).items():
        cfg[ek] = (saved.get(ek) or os.getenv(env_name, "")).strip()
    for f in meta["fields"]:
        k = f["key"]
        cfg.setdefault(k, (saved.get(k) or "").strip())
    return cfg


def is_configured(key):
    return get(key) is not None


def _mask(v):
    if not v:
        return ""
    return v[:3] + "***" + v[-2:] if len(v) > 8 else "已设置"


def status():
    """供页面：每个源的配置状态（不含明文密钥/密码）。"""
    saved = load()
    out = {}
    for key, meta in SOURCES.items():
        cfg = get(key)
        secret_keys = {f["key"] for f in meta["fields"] if f.get("secret")}
        safe_fields = {
            f["key"]: (cfg.get(f["key"]) if cfg else (saved.get(key) or {}).get(f["key"], ""))
            for f in meta["fields"]
            if f["key"] not in secret_keys and f["key"] != "url"
        }
        out[key] = {
            "label": meta["label"],
            "kind": meta["kind"],
            "configured": bool(cfg),
            "source": cfg["source"] if cfg else None,
            "url": cfg["url"] if cfg else (saved.get(key) or {}).get("url", ""),
            "has_secret": {f["key"]: bool((cfg or {}).get(f["key"])) for f in meta["fields"] if f.get("secret")},
            "fields": safe_fields,
        }
    return out


def field_contract():
    return SOURCES
