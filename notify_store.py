"""页面可管理的出站通知配置（本地单用户）。

优先级：页面保存的配置 > 环境变量。配置保存在 DATA_DIR/notify.json，
该目录仅本机访问且已被 .gitignore 忽略。环境变量方式继续受支持。
"""
import json
import os
import tempfile
from pathlib import Path
from urllib.parse import urlsplit

# key -> 密钥环境变量；webhook 类型决定报文格式
WEBHOOKS = {
    "DINGTALK_WEBHOOK": {"secret_env": "DINGTALK_SECRET", "kind": "dingtalk"},
    "FEISHU_WEBHOOK": {"secret_env": "FEISHU_SECRET", "kind": "feishu"},
    "WECOM_WEBHOOK": {"secret_env": None, "kind": "wecom"},
    "REPORT_WEBHOOK": {"secret_env": None, "kind": "report"},
}
SMTP_KEY = "SMTP"


def path():
    return Path(os.getenv("DATA_DIR", "data")) / "notify.json"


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
    data = load()
    data[key] = cfg
    write_all(data)


def clear(key):
    data = load()
    data.pop(key, None)
    write_all(data)


def valid_webhook(url):
    try:
        u = urlsplit(url.strip())
        if u.scheme == "https" and u.hostname and "@" not in url.split("://", 1)[1].split("/", 1)[0]:
            return True
        if u.scheme == "http" and u.hostname in ("127.0.0.1", "localhost", "::1"):
            return True
    except Exception:
        pass
    return False


def webhook(key):
    """返回 (url, secret, source)；无配置返回 (None, None, None)。"""
    meta = WEBHOOKS.get(key)
    saved = load().get(key) or {}
    url = (saved.get("url") or "").strip()
    if url:
        secret = (saved.get("secret") or "").strip() or None
        return url, secret, "ui"
    url = os.getenv(key, "").strip()
    if url and meta:
        secret = ""
        if meta.get("secret_env"):
            secret = os.getenv(meta["secret_env"], "").strip()
        return url, secret or None, "env"
    return None, None, None


def smtp():
    """返回归一化 SMTP 配置；页面保存优先，其次环境变量。"""
    saved = load().get(SMTP_KEY) or {}
    if saved.get("host"):
        return {
            "host": saved["host"].strip(),
            "port": int(saved.get("port") or 465),
            "user": (saved.get("user") or "").strip(),
            "password": saved.get("password") or "",
            "from": (saved.get("from") or "").strip(),
            "to": (saved.get("to") or "").strip(),
            "security": saved.get("security") or "ssl",
            "source": "ui",
        }
    if os.getenv("SMTP_HOST"):
        return {
            "host": os.environ["SMTP_HOST"].strip(),
            "port": int(os.getenv("SMTP_PORT") or (587 if os.getenv("SMTP_SECURITY") == "starttls" else 465)),
            "user": os.getenv("SMTP_USER", "").strip(),
            "password": os.getenv("SMTP_PASSWORD", ""),
            "from": os.getenv("SMTP_FROM", "").strip(),
            "to": os.getenv("SMTP_TO", "").strip(),
            "security": os.getenv("SMTP_SECURITY", "ssl"),
            "source": "env",
        }
    return None


def mask_url(url):
    if not url:
        return ""
    try:
        u = urlsplit(url)
        base = f"{u.scheme}://{u.netloc}{u.path}"
        if u.query:
            # 不暴露 access_token 等查询凭证
            base += "?…"
        return base[:96]
    except Exception:
        return "已配置"


def any_push_channel():
    """是否至少配置了一个 Webhook 或可用 SMTP（供前端决定是否展示推送选项）。"""
    if any(webhook(k)[0] for k in WEBHOOKS):
        return True
    cfg = smtp()
    return bool(cfg and cfg.get("host") and cfg.get("user") and cfg.get("password")
                and cfg.get("from") and cfg.get("to"))


def status():
    """供设置页展示：只回掩码与是否配置，不回密钥。"""
    result = {}
    saved = load()
    for key in WEBHOOKS:
        url, secret, source = webhook(key)
        result[key] = {
            "configured": bool(url),
            "source": source,
            "masked": mask_url(url),
            "has_secret": bool(secret) or bool((saved.get(key) or {}).get("secret")),
        }
    cfg = smtp()
    result[SMTP_KEY] = {
        "configured": bool(cfg),
        "source": cfg["source"] if cfg else None,
        "masked": (f"{cfg['user']}@{cfg['host']} → {cfg['to']}"[:96]) if cfg else "",
        "has_password": bool(cfg and cfg["password"]),
    }
    return result
