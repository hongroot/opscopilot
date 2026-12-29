import os, asyncio, shutil, re, ssl, datetime
from typing import Literal
from urllib.parse import urlsplit, urljoin
from pathlib import Path
import httpx


def database(
    table: str = "", column: str = "", value: str = "", limit: int = 20
) -> dict:
    """查看允许访问的数据表，或按列精确匹配并读取最多 100 行。空表名列出表。"""
    from sqlalchemy import create_engine, inspect, select, MetaData, Table, URL
    from sqlalchemy.engine import make_url

    raw = os.getenv("DATABASE_URL")
    if raw:
        url = make_url(raw)
        if url.get_backend_name() not in ["sqlite", "postgresql", "mysql"]:
            raise ValueError("unsupported database")
        if url.get_backend_name() == "sqlite":
            url = URL.create(
                "sqlite",
                database=Path(url.database).resolve().as_uri(),
                query={"mode": "ro", "uri": "true"},
            )
        elif url.get_backend_name() == "postgresql":
            url = url.set(drivername="postgresql+psycopg")
        else:
            url = url.set(drivername="mysql+pymysql")
    else:
        url = "sqlite://"
    engine = create_engine(url)
    try:
        with engine.connect() as c:
            if not raw:
                c.exec_driver_sql("create table sales(region text, amount integer)")
                c.exec_driver_sql(
                    "insert into sales values ('上海',120),('北京',360),('重庆',240)"
                )
            if c.dialect.name == "sqlite":
                c.exec_driver_sql("pragma query_only=ON")
            elif c.dialect.name == "postgresql":
                c.exec_driver_sql("SET TRANSACTION READ ONLY")
                c.exec_driver_sql("SET LOCAL statement_timeout = '8s'")
            else:
                c.exec_driver_sql("START TRANSACTION READ ONLY")
            allowed = set(os.getenv("DB_TABLES", "").split(",")) if raw else {"sales"}
            names = sorted(set(inspect(c).get_table_names()) & allowed)
            if not table:
                return {"tables": names}
            if table not in names:
                raise ValueError("table unavailable")
            t = Table(table, MetaData(), autoload_with=c, resolve_fks=False)
            query = select(t)
            if column:
                field = t.c[column]
                query = query.where(field == field.type.python_type(value))
            rows = c.execute(query.limit(max(1, min(100, limit)))).mappings()
            return {
                "columns": list(t.c.keys()),
                "rows": [
                    {k: str(v)[:500] if v is not None else None for k, v in row.items()}
                    for row in rows
                ],
            }
    finally:
        engine.dispose()


def origin(url):
    u = urlsplit(url)
    if u.scheme not in ("http", "https") or u.username or u.password or not u.hostname:
        raise ValueError("invalid origin")
    return u.scheme, u.hostname, u.port or (443 if u.scheme == "https" else 80)


async def browser_flow(
    path: str = "/",
    fill_selector: str = "",
    text: str = "",
    click_selector: str = "",
    read_selector: str = "body",
) -> dict:
    """在指定网站的新会话中按顺序打开页面、填写、点击并读取 CSS 选择器对应的文字。"""
    from playwright.async_api import async_playwright

    site = os.getenv("BROWSER_SITE", "https://example.invalid")
    demo = not os.getenv("BROWSER_SITE")
    target = urljoin(site, path)
    if origin(target) != origin(site):
        raise ValueError("different origin")
    async with async_playwright() as pw:
        browser = await pw.chromium.launch(
            executable_path=os.getenv("CHROMIUM_PATH") or shutil.which("chromium"),
            headless=True,
        )
        try:
            ctx = await browser.new_context(
                service_workers="block", accept_downloads=False
            )

            async def route(r):
                req = r.request
                if demo:
                    if req.url == target:
                        return await r.fulfill(
                            content_type="text/html; charset=utf-8",
                            body="""<title>问候测试</title><input id="name"><button onclick="document.querySelector('output').textContent='你好，'+document.querySelector('input').value">提交</button><output>等待填写</output>""",
                        )
                    return await r.abort()
                if (
                    origin(req.url) != origin(site)
                    or req.method not in ("GET", "HEAD")
                    or req.resource_type in ("image", "media", "font")
                ):
                    return await r.abort()
                response = await r.fetch(max_redirects=0, timeout=8000)
                if 300 <= response.status < 400:
                    return await r.abort()
                await r.fulfill(response=response)

            await ctx.route("**/*", route)

            async def block_socket(ws):
                await ws.close()

            await ctx.route_web_socket("**/*", block_socket)
            page = await ctx.new_page()
            page.set_default_timeout(5000)
            await page.goto(target, wait_until="domcontentloaded", timeout=12000)
            if fill_selector:
                await page.locator(fill_selector).fill(text)
            if click_selector:
                await page.locator(click_selector).click()
            result = await page.locator(read_selector).first.inner_text()
            return {"title": await page.title(), "text": result[:10000]}
        finally:
            await browser.close()


def kube_name(name):
    if not re.fullmatch("[a-z0-9](?:[-a-z0-9.]{0,251}[a-z0-9])?", name):
        raise ValueError("invalid resource")
    return name


async def kube_request(route, patch=None):
    base = os.environ["KUBE_API"].rstrip("/")
    if origin(base)[0] != "https":
        raise ValueError("HTTPS required")
    ca = os.getenv("KUBE_CA")
    headers = {"Authorization": "Bearer " + os.environ["KUBE_TOKEN"]}
    async with httpx.AsyncClient(
        verify=ssl.create_default_context(cafile=ca), headers=headers, timeout=12
    ) as client:
        if patch is None:
            r = await client.get(base + route, params={"limit": 100})
        else:
            r = await client.patch(
                base + route,
                json=patch,
                headers={"Content-Type": "application/merge-patch+json"},
            )
        r.raise_for_status()
        return r.json()


async def kube_list(
    resource: Literal["pods", "services", "deployments"] = "deployments",
) -> list:
    """查看当前命名空间内 Pod、Service 或 Deployment 状态，最多 100 个。"""
    ns = kube_name(os.environ["KUBE_NAMESPACE"])
    prefix = "/apis/apps/v1" if resource == "deployments" else "/api/v1"
    data = await kube_request(f"{prefix}/namespaces/{ns}/{resource}")
    return [
        dict(
            name=x["metadata"]["name"],
            phase=x.get("status", {}).get("phase"),
            ready=x.get("status", {}).get("readyReplicas"),
            replicas=x.get("spec", {}).get("replicas"),
            type=x.get("spec", {}).get("type"),
        )
        for x in data["items"]
    ]


async def kube_update(
    deployment: str, action: Literal["scale", "restart"], replicas: int = 1
) -> dict:
    """对允许管理的 Deployment 设置副本数或发起滚动重启。"""
    ns = kube_name(os.environ["KUBE_NAMESPACE"])
    if (
        deployment not in os.getenv("KUBE_DEPLOYMENTS", "").split(",")
        or os.getenv("KUBE_WRITE") != "1"
    ):
        raise ValueError("not permitted")
    path = f"/apis/apps/v1/namespaces/{ns}/deployments/{kube_name(deployment)}"
    if action == "scale":
        if not 1 <= replicas <= int(os.getenv("KUBE_MAX_REPLICAS", "5")):
            raise ValueError("replica limit")
        path += "/scale"
        patch = {"spec": {"replicas": replicas}}
    elif action == "restart":
        patch = {
            "spec": {
                "template": {
                    "metadata": {
                        "annotations": {
                            "kubectl.kubernetes.io/restartedAt": datetime.datetime.now(
                                datetime.timezone.utc
                            ).isoformat()
                        }
                    }
                }
            }
        }
    else:
        raise ValueError()
    data = await kube_request(path, patch)
    return {
        "namespace": ns,
        "name": data["metadata"]["name"],
        "submitted": action,
        "replicas": data.get("spec", {}).get("replicas"),
    }
