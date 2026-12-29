"""Never include raw upstream messages, URLs, headers or request bodies in diagnostics."""
import httpx
import json
import ssl

class StreamFailure(Exception):
    def __init__(self, error):
        self.code = error_code(error)

def error_code(error):
    if not isinstance(error,dict):
        return ""
    return str(error.get("code") or error.get("type") or "")

def explain(exc):
    if isinstance(exc,(TimeoutError,httpx.TimeoutException)):
        return "请求超时，请检查服务端到模型接口的网络或稍后重试"
    if isinstance(exc,httpx.ProxyError):
        return "代理连接失败，请检查服务端代理配置"
    if isinstance(exc,httpx.ConnectError):
        if isinstance(exc.__cause__,ssl.SSLError) or "CERTIFICATE_VERIFY_FAILED" in str(exc):
            return "TLS 证书验证失败，请检查证书链和代理配置"
        return "无法连接模型服务，请检查 DNS、网络出口和代理"
    if isinstance(exc,httpx.RemoteProtocolError):
        return "上游中断响应，请检查流式传输和网关超时"
    if isinstance(exc,json.JSONDecodeError):
        return "流式响应内容无效，请检查网关是否返回标准 SSE 数据"
    if isinstance(exc,(StreamFailure,httpx.HTTPStatusError)):
        status=0
        if isinstance(exc,StreamFailure):
            code=exc.code
        else:
            status=exc.response.status_code
            if status==400:
                return explain_400(exc.response)
            if status==429:
                return explain_429(exc.response)
            try:
                code=error_code(exc.response.json().get("error"))
            except Exception:
                code=""
        reason={
            "invalid_api_key":"API Key 无效或已撤销，请在模型供应商平台核对项目密钥",
            "insufficient_quota":"API 可用额度不足，请检查 API 账单、余额及用量上限。ChatGPT 订阅不包含 API 额度",
            "billing_hard_limit_reached":"已达到 API 计费上限，请检查用量限制",
            "model_not_found":"模型不存在或当前项目无访问权限，请核对模型 ID 和项目权限",
            "unsupported_country_region_territory":"上游不支持当前服务所在区域",
            "rate_limit_exceeded":"请求速率超限，请稍后重试",
            "insufficient_permissions":"密钥权限不足，请检查项目及 Chat Completions 调用权限",
        }.get(code)
        fallback={
            400:"请求参数不兼容，请检查模型是否支持 Chat Completions 流式调用",
            401:"模型服务认证失败，请检查 API Key 和所属项目",
            402:"请检查 API 账户付款状态",
            403:"访问被拒绝，请检查项目授权、网络策略及服务区域",
            404:"接口或模型不存在，请检查接口根地址与模型 ID",
            429:"请求受限，请核对速率限制及 API 可用额度",
        }.get(status,"上游服务异常，请稍后重试" if status>=500 else "模型服务未接受本次请求")
        return (f"HTTP {status} · " if status else "流式调用失败 · ")+(reason or fallback)
    return "未收到有效文本，请核对模型的流式 Chat Completions 支持"


def explain_429(response):
    import re
    try:
        body = response.json()
        error = body.get("error", body)
        if not isinstance(error, dict):
            error = {"message": str(error)}
    except (ValueError, AttributeError):
        error = {}
    codes = (str(error.get("code")), str(error.get("type")))
    message = str(error.get("message", "")).lower()
    headers = response.headers
    retry = headers.get("retry-after", "")
    hints = []
    if re.fullmatch(r"\d{1,7}(?:\.\d{1,3})?", retry):
        hints.append(f"建议等待 {retry} 秒后再试")
    for kind, label in (("requests","请求次数"), ("tokens","Token")):
        if headers.get("x-ratelimit-remaining-"+kind) == "0":
            reset = headers.get("x-ratelimit-reset-"+kind,"")
            hints.append(label+"已达速率上限"+("，重置时间 "+reset if re.fullmatch(r"[0-9hms.]{1,24}",reset) else ""))
    if "insufficient_quota" in codes or "billing_hard_limit_reached" in codes or "exceeded your current quota" in message:
        detail = "API 额度不足或达到计费上限，请检查 API 余额与组织用量限制"
    elif "rate_limit_exceeded" in codes or "rate limit reached" in message or hints:
        detail = "请求受限，可能触发速率限制"
        if hints:
            detail += " · " + " · ".join(hints)
    else:
        detail = "上游未明确说明限制原因，请检查 API 余额和用量限制"
    rid = headers.get("x-request-id", "")
    if re.fullmatch(r"req_[0-9a-fA-F-]{8,64}",rid):
        detail += " · 请求编号 " + rid
    return "HTTP 429 · " + detail


def explain_400(response):
    import re
    try:
        body=response.json()
        err=body.get("error",body)
        message=str(err.get("message","")).lower()
        field=err.get("param")
    except (ValueError,AttributeError):
        message=""
        field=None
    if "model" in message and any(x in message for x in ("not exist","unknown","not found","invalid model","unavailable","not supported")):
        reason="模型 ID 不可用，请核对供应商和模型名称"
    elif "context length" in message or "too many tokens" in message:
        reason="输入超出上下文限制，请缩短消息"
    elif "balance" in message:
        reason="请检查供应商账户余额"
    else:
        reason="上游拒绝请求，暂未识别具体参数"
        for key in ("reasoning_content","thinking","stream","tools","messages","model","temperature","max_tokens"):
            if field==key or re.search(r"\b"+key+r"\b",message):
                reason="请检查请求字段 "+key+" 与所选模型的兼容性"
                break
    match=re.search(r"request_id:\s*([a-f0-9-]{32,36})\b",message)
    return "HTTP 400 · "+reason+(" · 请求编号 "+match[1] if match else "")
