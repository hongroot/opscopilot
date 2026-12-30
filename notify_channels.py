"""Outbound notifications to configured destinations (UI config or server env)."""
import asyncio
import base64
import hashlib
import hmac
import smtplib
import ssl
import time
from email.message import EmailMessage
from email.headerregistry import Address

import httpx

import notify_store


def signature(secret, timestamp, feishu=False):
    material = f"{timestamp}\n{secret}".encode()
    key, message = (material, b"") if feishu else (secret.encode(), material)
    return base64.b64encode(hmac.new(key, message, hashlib.sha256).digest()).decode()


def _webhook_target(key):
    url, secret, _ = notify_store.webhook(key)
    return url, secret


async def post_chat(key, text):
    if not text.strip() or len(text.encode()) > 2048:
        return "未发送，请输入 1 至 2048 字节的文本"
    url, secret = _webhook_target(key)
    if not url:
        return "未配置 Webhook"
    try:
        parsed = httpx.URL(url)
        if parsed.userinfo or not notify_store.valid_webhook(url):
            return "未发送，请配置有效的 HTTPS Webhook（本机调试除外）"
        payload = {"msgtype": "text", "text": {"content": text}}
        if key == "FEISHU_WEBHOOK":
            payload = {"msg_type": "text", "content": {"text": text}}
            if secret:
                ts = str(int(time.time()))
                payload.update(timestamp=ts, sign=signature(secret, ts, True))
        elif key == "DINGTALK_WEBHOOK":
            if secret:
                ts = str(int(time.time() * 1000))
                parsed = parsed.copy_merge_params({"timestamp": ts, "sign": signature(secret, ts)})
        async with httpx.AsyncClient(timeout=12, follow_redirects=False) as client:
            response = await client.post(str(parsed), json=payload)
            response.raise_for_status()
            data = response.json()
            code = data.get("errcode", data.get("code"))
            return "已提交" if type(code) is int and code == 0 else "服务拒绝"
    except Exception:
        return "发送结果未知，请核对群消息和机器人配置后再重试"


async def post_report(url, text, title="opscopilot 通知"):
    """定时报告/通用 Webhook：按目标域名选择钉钉/飞书/企微报文，否则通用 JSON。"""
    if not url or not text.strip():
        return "未发送，Webhook 或内容为空"
    try:
        if not notify_store.valid_webhook(url):
            raise ValueError("需 HTTPS 或本机回环地址")
        payload = {"text": text, "title": title}
        if url.startswith("https://open.feishu.cn/"):
            payload = {"msg_type": "text", "content": {"text": text[:3500]}}
        elif url.startswith("https://qyapi.weixin.qq.com/"):
            payload = {"msgtype": "text", "text": {"content": text[:600]}}
        async with httpx.AsyncClient(timeout=15) as c:
            response = await c.post(url, json=payload)
            response.raise_for_status()
            if "json" in response.headers.get("content-type", ""):
                obj = response.json()
                if obj.get("code", obj.get("errcode", 0)) != 0:
                    raise ValueError()
        return "推送已提交"
    except Exception:
        return "推送失败"


async def _post_signed_chat(key, url, secret, text):
    """按通道报文规范发送较长的报告文本（钉钉/飞书/企微）。"""
    parsed = httpx.URL(url)
    payload = None
    if key == "FEISHU_WEBHOOK":
        payload = {"msg_type": "text", "content": {"text": text[:3500]}}
        if secret:
            ts = str(int(time.time()))
            payload.update(timestamp=ts, sign=signature(secret, ts, True))
    elif key == "DINGTALK_WEBHOOK":
        content = text[:18000]
        payload = {"msgtype": "text", "text": {"content": content}}
        if secret:
            ts = str(int(time.time() * 1000))
            parsed = parsed.copy_merge_params({"timestamp": ts, "sign": signature(secret, ts)})
    elif key == "WECOM_WEBHOOK":
        payload = {"msgtype": "text", "text": {"content": text[:4000]}}
    else:
        payload = {"msgtype": "text", "text": {"content": text[:18000]}}
    async with httpx.AsyncClient(timeout=15, follow_redirects=False) as client:
        r = await client.post(str(parsed), json=payload)
        r.raise_for_status()
        data = r.json()
        code = data.get("errcode", data.get("code", 0))
        return "已提交" if isinstance(code, int) and code == 0 else f"服务拒绝({code})"


async def deliver_report(text, title="定时任务报告"):
    """把定时任务结果扇出到所有已配置通道（页面配置优先于环境变量）。

    返回 [(通道名, 结果)]；没有任何通道配置时返回空列表。
    """
    if not text or not text.strip():
        return [("内容", "结果为空，未推送")]
    results = []
    labels = {
        "DINGTALK_WEBHOOK": "钉钉",
        "FEISHU_WEBHOOK": "飞书",
        "WECOM_WEBHOOK": "企业微信",
        "REPORT_WEBHOOK": "报告Webhook",
    }
    for key, label in labels.items():
        url, secret, _ = notify_store.webhook(key)
        if not url:
            continue
        try:
            if key == "REPORT_WEBHOOK":
                res = await post_report(url, text, title)
            else:
                if not notify_store.valid_webhook(url):
                    res = "Webhook 地址无效"
                else:
                    res = await _post_signed_chat(key, url, secret or "", text)
        except Exception:
            res = "发送失败"
        results.append((label, res))
    cfg = notify_store.smtp()
    if cfg and mail_ready(cfg):
        subject = (title or "运维报告")[:60]
        body = text[:12000]
        try:
            res = await asyncio.to_thread(submit, subject, body, cfg)
        except Exception:
            res = "邮件发送失败"
        results.append(("邮件", res))
    return results


def recipients(cfg):
    values = [a.strip() for a in cfg["to"].split(",") if a.strip()]
    for value in [cfg["from"], *values]:
        if not Address(addr_spec=value).domain or not value.isascii():
            raise ValueError()
    return values


def mail_ready(cfg=None):
    cfg = cfg or notify_store.smtp()
    try:
        if not cfg:
            return False
        recipients(cfg)
        return bool(cfg["host"] and cfg["user"] and cfg["password"]
                    and cfg.get("security") in ("ssl", "starttls")
                    and 1 <= int(cfg["port"]) <= 65535)
    except Exception:
        return False


def submit(subject, text, cfg=None):
    cfg = cfg or notify_store.smtp()
    if not mail_ready(cfg):
        return "未发送，请检查 SMTP 配置"
    dest = recipients(cfg)
    msg = EmailMessage()
    msg["Subject"] = subject
    msg["From"] = cfg["from"]
    msg["To"] = "undisclosed-recipients:;"
    msg.set_content(text)
    context = ssl.create_default_context()
    host = cfg["host"]
    start = cfg["security"] == "starttls"
    port = int(cfg["port"])
    conn = smtplib.SMTP(host, port, timeout=10) if start else smtplib.SMTP_SSL(
        host, port, timeout=10, context=context)
    with conn:
        if start:
            conn.starttls(context=context)
        conn.login(cfg["user"], cfg["password"])
        refused = conn.send_message(msg, to_addrs=dest)
    return f"部分提交，{len(refused)} 个地址被拒绝" if refused else "已提交至邮件服务器"


async def mail(subject, text):
    if not subject.strip() or len(subject) > 180 or any(c in subject for c in "\r\n\0"):
        return "未发送，请输入不超过 180 字的单行主题"
    if not text.strip() or len(text) > 12000:
        return "未发送，请输入 1 至 12000 字的正文"
    try:
        return await asyncio.to_thread(submit, subject, text)
    except smtplib.SMTPAuthenticationError:
        return "SMTP 认证失败"
    except Exception:
        return "邮件提交结果未知，请核对投递记录后再重试"
