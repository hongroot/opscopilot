"""Outbound notifications to server-configured destinations only."""
import asyncio
import base64
import hashlib
import hmac
import os
import smtplib
import ssl
import time
from email.message import EmailMessage
from email.headerregistry import Address

import httpx


def signature(secret, timestamp, feishu=False):
    material = f"{timestamp}\n{secret}".encode()
    key, message = (material, b"") if feishu else (secret.encode(), material)
    return base64.b64encode(hmac.new(key, message, hashlib.sha256).digest()).decode()


async def post_chat(key, text):
    if not text.strip() or len(text.encode()) > 2048:
        return "未发送，请输入 1 至 2048 字节的文本"
    try:
        url = httpx.URL(os.environ[key])
        if url.scheme != "https" or not url.host or url.userinfo:
            return "未发送，请配置 HTTPS Webhook"
        payload = {"msgtype": "text", "text": {"content": text}}
        if key == "FEISHU_WEBHOOK":
            payload = {"msg_type": "text", "content": {"text": text}}
            if secret := os.getenv("FEISHU_SECRET"):
                ts = str(int(time.time()))
                payload.update(timestamp=ts, sign=signature(secret, ts, True))
        elif key == "DINGTALK_WEBHOOK" and (secret := os.getenv("DINGTALK_SECRET")):
            ts = str(int(time.time() * 1000))
            url = url.copy_merge_params({"timestamp": ts, "sign": signature(secret, ts)})
        async with httpx.AsyncClient(timeout=12, follow_redirects=False) as client:
            response = await client.post(url, json=payload)
            response.raise_for_status()
            data = response.json()
            code = data.get("errcode", data.get("code"))
            return "已提交" if type(code) is int and code == 0 else "服务拒绝"
    except Exception:
        return "发送结果未知，请核对群消息和机器人配置后再重试"


def recipients():
    values = [a.strip() for a in os.environ["SMTP_TO"].split(",")]
    if not 1 <= len(values) <= 30:
        raise ValueError()
    for value in [os.environ["SMTP_FROM"], *values]:
        if not Address(addr_spec=value).domain or not value.isascii():
            raise ValueError()
    return values


def mail_ready():
    try:
        recipients()
        return bool(os.environ["SMTP_HOST"] and os.environ["SMTP_USER"]
                    and os.environ["SMTP_PASSWORD"]
                    and os.getenv("SMTP_SECURITY", "ssl") in ("ssl", "starttls")
                    and 1 <= int(os.getenv("SMTP_PORT", "465")) <= 65535)
    except Exception:
        return False


def submit(subject, text):
    if not mail_ready():
        return "未发送，请检查 SMTP 配置"
    dest = recipients()
    msg = EmailMessage()
    msg["Subject"] = subject
    msg["From"] = os.environ["SMTP_FROM"]
    msg["To"] = "undisclosed-recipients:;"
    msg.set_content(text)
    context = ssl.create_default_context()
    host = os.environ["SMTP_HOST"]
    start = os.getenv("SMTP_SECURITY") == "starttls"
    port = int(os.getenv("SMTP_PORT", "587" if start else "465"))
    conn = smtplib.SMTP(host, port, timeout=10) if start else smtplib.SMTP_SSL(
        host, port, timeout=10, context=context)
    with conn:
        if start:
            conn.starttls(context=context)
        conn.login(os.environ["SMTP_USER"], os.environ["SMTP_PASSWORD"])
        refused = conn.send_message(msg, to_addrs=dest)
    return f"部分提交，{len(refused)} 个地址被拒绝" if refused else "已提交至邮件服务器"


async def mail(subject, text):
    if not subject.strip() or len(subject)>180 or any(c in subject for c in "\r\n\0"):
        return "未发送，请输入不超过 180 字的单行主题"
    if not text.strip() or len(text)>12000:
        return "未发送，请输入 1 至 12000 字的正文"
    try:
        return await asyncio.to_thread(submit, subject, text)
    except smtplib.SMTPAuthenticationError:
        return "SMTP 认证失败"
    except Exception:
        return "邮件提交结果未知，请核对投递记录后再重试"
