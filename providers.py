import vault
from model_errors import explain

"""A single-user model profile. Disk persistence requires explicit opt-in and an external master key."""

from contextvars import ContextVar
from urllib.parse import urlsplit
import os, asyncio
from fastapi import HTTPException
from pydantic import BaseModel, Field, SecretStr
import engine


class Profile(BaseModel):
    base: str = Field(max_length=500)
    fast: str = Field(min_length=1, max_length=160)
    deep: str = Field(default="", max_length=160)
    persist: bool = False
    key: SecretStr = SecretStr("")


DEEPSEEK_BASE = "https://api.deepseek.com"
DEEPSEEK_MODEL = "deepseek-flash"
def deepseek_profile():
    key = os.getenv("DEEPSEEK_API_KEY", "").strip()
    if key:
        model = os.getenv("DEEPSEEK_MODEL") or DEEPSEEK_MODEL
        return Profile(base=DEEPSEEK_BASE, fast=model, deep=model, key=key)

defaults = engine.models.copy()
active = None
scope = ContextVar("provider", default=None)


def endpoint():
    p = scope.get()
    if p:
        return p.base, p.key.get_secret_value()
    return os.getenv("MODEL_BASE", "https://api.openai.com/v1").rstrip("/"), os.getenv(
        "MODEL_KEY", ""
    )


def info():
    return {
        "base": active.base if active else "",
        "fast": engine.models["快速"],
        "deep": engine.models["深度"],
        "persist": bool(active and active.persist),
        "secure": bool(os.getenv("OPS_MASTER_KEY")),
        "temporary": bool(active and not active.persist),
    }


def clean(p):
    p.base = p.base.strip().rstrip("/")
    p.fast = p.fast.strip()
    key = p.key.get_secret_value().strip()
    if p.base in (DEEPSEEK_BASE, DEEPSEEK_BASE+"/v1", DEEPSEEK_BASE+"/chat/completions", DEEPSEEK_BASE+"/v1/chat/completions"):
        if p.fast=="deepseek-v4-flash":
            p.fast=DEEPSEEK_MODEL
        if p.deep.strip()=="deepseek-v4-flash":
            p.deep=DEEPSEEK_MODEL
        p.base = DEEPSEEK_BASE
        if key.lower().startswith("bearer "):
            key=key[7:].strip()
        if not key and active and active.base == DEEPSEEK_BASE:
            key=active.key.get_secret_value()
        key=key or os.getenv("DEEPSEEK_API_KEY","").strip()
        if not key or not key.isascii() or not key.isprintable() or any(c.isspace() for c in key):
            raise HTTPException(400,"请填写有效的 DeepSeek API Key，不能使用 OpenAI 密钥")
    if p.base == "https://api.openai.com/v1":
        if key.lower().startswith("bearer "):
            key=key[7:].strip()
        if not key and active and active.base == p.base:
            key=active.key.get_secret_value()
        if not key:
            key=os.getenv("OPENAI_API_KEY","").strip()
        if not key:
            raise HTTPException(400,"缺少 OpenAI API Key，请输入项目密钥")
        if not key.isascii() or any(c.isspace() for c in key) or not key.isprintable():
            raise HTTPException(400,"API Key 包含空格、换行或非英文字符，请核对粘贴内容")
    p.key=SecretStr(key)
    p.deep = p.deep.strip() or p.fast
    try:
        u = urlsplit(p.base)
        if (
            not p.fast
            or not u.hostname
            or u.username
            or u.password
            or u.query
            or u.fragment
            or "\\" in p.base
        ):
            raise ValueError()
        if u.scheme != "https" and not (
            u.scheme == "http" and u.hostname in ["localhost", "127.0.0.1", "::1"]
        ):
            raise ValueError()
    except ValueError:
        raise HTTPException(400, "请填写模型名和 HTTPS 接口根地址，本机可用 HTTP")
    return p


def install(app):
    global active
    if saved := vault.load().get("profile"):
        active = clean(Profile(**saved))
        engine.models.update({"快速": active.fast, "深度": active.deep})

    elif deepseek_profile():
        active=deepseek_profile()
        engine.models.update({"快速":active.fast,"深度":active.deep})

    @app.get("/api/provider")
    async def profile():
        return info()

    @app.post("/api/provider/check")
    async def check(p: Profile):
        p = clean(p)
        token = scope.set(p)
        try:
            async with asyncio.timeout(40):
                for model in dict.fromkeys([p.fast, p.deep]):
                    answer, calls = await engine.chat(
                        [dict(role="user", content="Reply with OK only.")],
                        model,
                        [],
                        lambda *a: None,
                    )
                    if not answer.strip() or calls:
                        raise ValueError()
            return {"tested": list(dict.fromkeys([p.fast, p.deep]))}
        except Exception as exc:
            stage="快速模型" if model==p.fast else "深度模型"
            reason=explain(exc)
            if p.base==DEEPSEEK_BASE and getattr(getattr(exc,"response",None),"status_code",0)==400:
                reason += await deepseek_models(p,model)
            raise HTTPException(502,stage+" · "+reason) from None
        finally:
            scope.reset(token)

    @app.post("/api/provider")
    async def save(p: Profile):
        global active
        clean(p)
        if p.persist:
            if not os.getenv("OPS_MASTER_KEY"):
                raise HTTPException(400, "需先配置 OPS_MASTER_KEY")
            vault.save(
                "profile",
                dict(**p.model_dump(exclude={"key"}), key=p.key.get_secret_value()),
            )
        elif vault.location().exists():
            vault.save("profile", None)
        active = p
        engine.models.update({"快速": active.fast, "深度": active.deep})
        return info()

    @app.delete("/api/provider")
    async def reset():
        global active
        if vault.location().exists():
            vault.save("profile", None)
        active = None
        engine.models.update(defaults)
        return info()


def review_profiles():
    """Only named, server-managed profiles may receive team context."""
    import json
    profiles = {}
    try:
        entries = json.loads(os.getenv("REVIEW_MODELS") or "{}")
        for name, entry in entries.items():
            if not name.strip() or name in engine.models:
                continue
            profiles[name] = clean(Profile(base=entry["base"], fast=entry["model"],
                                           key=entry.get("key", "")))
    except Exception:
        import logging
        logging.warning("Invalid REVIEW_MODELS configuration; extra models disabled")
        return {}
    return profiles

# Model identifiers are separate from credentials and safe to return to the UI.
custom = {}


def catalog():
    return {**engine.models, **{k: p.fast for k, p in custom.items()}}


def resolve(mode, prompt):
    if mode in custom:
        return custom[mode], custom[mode].fast
    if mode == "均衡":
        mode = "深度" if len(prompt) >= 500 else "快速"
    return active, engine.models.get(mode)


def install_catalog(app):
    import uuid
    for key, data in vault.load().get("chat_models", {}).items():
        custom[key] = clean(Profile(**data))

    def store(updated):
        saved = {k: dict(**p.model_dump(exclude={"key"}), key=p.key.get_secret_value())
                 for k,p in updated.items() if p.persist}
        if saved or any(x.persist for x in custom.values()):
            if not os.getenv("OPS_MASTER_KEY"):
                raise HTTPException(400, "加密保存需要 OPS_MASTER_KEY")
            vault.save("chat_models", saved or None)
        custom.clear()
        custom.update(updated)

    @app.post("/api/chat-models")
    async def add_model(p: Profile):
        clean(p)
        if len(custom) >= 60:
            raise HTTPException(400,"最多保存 60 个模型")
        key = "model-" + uuid.uuid4().hex
        store({**custom,key:p})
        return {"id":key,"model":p.fast}

    @app.delete("/api/chat-models/{key}")
    async def delete_model(key: str):
        if key not in custom:
            raise HTTPException(404,"模型不存在")
        store({k:v for k,v in custom.items() if k!=key})
        return {"ok":True}

async def deepseek_models(profile,requested):
    """Read only official DeepSeek model IDs after a rejected request."""
    import httpx,re
    try:
        async with httpx.AsyncClient(timeout=5) as client:
            response=await client.get(DEEPSEEK_BASE+"/models",headers={"Authorization":"Bearer "+profile.key.get_secret_value()})
            response.raise_for_status()
            ids=[x["id"] for x in response.json()["data"] if re.fullmatch(r"deepseek-[a-z0-9.-]{1,50}", x.get("id",""))]
            if requested in ids:
                return " · 所填模型在当前账号的模型列表中"
            if ids:
                return " · 当前账号列出的模型有 "+"、".join(ids[:6])
    except Exception:
        pass
    return ""
