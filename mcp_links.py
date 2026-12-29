"""Workspace-admin managed MCP links, separate from global agent defaults."""
import asyncio
import json
import os
import time
import uuid
from urllib.parse import urlsplit
from fastapi import HTTPException
from pydantic import BaseModel, Field, SecretStr
import engine
import vault


class Link(BaseModel):
    project: str
    env: str = Field(pattern=r"^[\w-]{1,40}$")
    kind: str = Field(min_length=1, max_length=64)
    name: str = Field(min_length=1, max_length=80)
    url: str = Field(max_length=1024)
    token: SecretStr = SecretStr("")
    save: bool = False
    route: str = ""


def install(app, db, get):
    db.execute("CREATE TABLE IF NOT EXISTS mcp_links(id TEXT PRIMARY KEY, data TEXT)")

    def all_links():
        return [json.loads(x[0]) for x in db.execute("SELECT data FROM mcp_links ORDER BY rowid DESC")]

    def validate_scope(link):
        get(link["project"],"project")
        if link["route"]:
            row=db.execute("SELECT data FROM topology WHERE id=?", (link["route"],)).fetchone()
            if not row or json.loads(row[0])!=link["resource"]:
                raise HTTPException(409,"资源关联已变化，请重新绑定")

    def config(link):
        validate_scope(link)
        token=""
        if link["auth"]=="vault":
            token=vault.load().get("link_"+link["id"])
        if link["auth"]!="none" and not token:
            raise HTTPException(409,"凭证已失效，请重新添加")
        return dict(url=link["url"],bearer=token)

    def write(link):
        db.execute("INSERT OR REPLACE INTO mcp_links VALUES (?,?)",(link["id"],json.dumps(link)))

    def find(i):
        row=db.execute("SELECT data FROM mcp_links WHERE id=?",(i,)).fetchone()
        if not row:raise HTTPException(404,"连接不存在")
        return json.loads(row[0])

    async def discover(cfg):
        try:
            async with asyncio.timeout(18),engine.configured_session(cfg) as session:
                tools=(await session.list_tools()).tools
                return [dict(id=t.name,params=t.inputSchema,target=(t.description or "")[:600]) for t in tools]
        except Exception:
            raise HTTPException(502,"MCP 握手或工具发现失败，请检查服务地址、网络和认证")

    @app.get("/api/links")
    async def listing():
        links=all_links()
        for link in links:
            try:config(link)
            except HTTPException as e: link["error"]=e.detail
        return dict(links=links,secure=bool(os.getenv("OPS_MASTER_KEY")))

    @app.post("/api/links")
    async def connect(data:Link):
        try:
            u=urlsplit(data.url)
            if (not u.hostname or u.username is not None or u.query or u.fragment or
                (u.scheme!="https" and not (u.scheme=="http" and u.hostname in ("localhost","127.0.0.1","::1")))):
                raise ValueError()
        except ValueError:
            raise HTTPException(400,"请使用 HTTPS MCP 地址，不含账号、参数或片段。本机可用 HTTP")
        token=data.token.get_secret_value().strip()
        secure=bool(os.getenv("OPS_MASTER_KEY"))
        if data.save and token and not secure:
            raise HTTPException(400,"未配置主密钥，令牌仅支持临时测试")
        link=data.model_dump(exclude={"token","save"})
        i=uuid.uuid4().hex
        link.update(id=i,auth="vault" if token else "none",resource=None)
        if data.route:
            row=db.execute("SELECT data FROM topology WHERE id=?",(data.route,)).fetchone()
            resource=json.loads(row[0]) if row else {}
            if resource.get("project")!=data.project or resource.get("env")!=data.env:
                raise HTTPException(409,"所选资源不属于该项目和环境")
            link["resource"]=resource
        validate_scope(link)
        tools=await discover(dict(url=data.url,bearer=token))
        if data.save:
            validate_scope(link)
            if token:vault.save("link_"+i,token)
            link.update(checked=int(time.time()),count=len(tools))
            write(link)
        return dict(tools=tools)

    @app.post("/api/links/{i}/tools")
    async def refresh(i:str):
        link=find(i)
        try:
            tools=await discover(config(link))
        except HTTPException:
            db.execute("UPDATE mcp_links SET data=? WHERE id=?",(json.dumps(dict(link,checked=0,count=0)),i))
            raise
        db.execute("UPDATE mcp_links SET data=? WHERE id=?",(json.dumps(dict(link,checked=int(time.time()),count=len(tools))),i))
        return dict(tools=tools)

    @app.post("/api/links/{i}/run")
    async def run(i:str,data:dict):
        link=find(i)
        if data.get("approved") is not True or data.get("project")!=link["project"] or data.get("env")!=link["env"]:
            raise HTTPException(403,"请核对项目、环境并确认执行")
        cfg=config(link)
        try:
            async with asyncio.timeout(40),engine.configured_session(cfg) as session:
                res=await session.call_tool(data["id"],data["args"])
                if res.isError:raise ValueError()
                return {"result":"\n".join(getattr(c,"text","") for c in res.content)[:30000]}
        except Exception:raise HTTPException(502,"工具未返回成功结果，重试前请核对执行状态")

    @app.delete("/api/links/{i}")
    async def remove(i:str):
        link=find(i)
        if link["auth"]=="vault":vault.save("link_"+i,None)
        db.execute("DELETE FROM mcp_links WHERE id=?",(i,))
        return {"ok":True}
