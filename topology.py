"""Project-specific resource inventory. Remote tool arguments come from trusted deployment config."""
import asyncio,json,os,re,time,uuid
from pathlib import Path
from urllib.parse import urlsplit
from typing import Literal,Annotated
from fastapi import HTTPException
from pydantic import BaseModel,Field,StringConstraints,ConfigDict
import engine

Name=Annotated[str,StringConstraints(strip_whitespace=True,min_length=1,max_length=128,pattern=r"^[\w.：:@/-]+$")]
KName=Annotated[str,StringConstraints(max_length=63,pattern=r"^[a-z0-9]([a-z0-9-]*[a-z0-9])?$")]
Cloud=Literal["华为云 CCE","AWS EKS","Google GKE","阿里云 ACK","腾讯云 TKE","火山引擎 VKE","自建 Kubernetes"]

class Resource(BaseModel):
    kind:Literal["MySQL","PostgreSQL","Redis","MongoDB","Elasticsearch","Kafka","RocketMQ","RabbitMQ","Prometheus","Grafana","Loki","OpenTelemetry","Jenkins","Jira","禅道","其他"]
    name:Name

class Route(BaseModel):
    model_config=ConfigDict(extra="forbid")
    project:Name
    env:Name
    domain:str=Field(max_length=512)
    cloud:Cloud
    account:Name
    region:Name
    cluster:Name
    namespace:KName
    service:KName
    resources:list[Resource]=Field(max_length=100)

def normalize(r):
    r.env=r.env.lower()
    raw=r.domain.strip()
    u=urlsplit(raw if "://" in raw else "https://"+raw)
    host=(u.hostname or "").encode("idna").decode().lower().rstrip(".")
    if (u.scheme not in ("http","https") or u.netloc.lower().rstrip(".")!=u.hostname
        or len(host)>253 or not all(re.fullmatch(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?",s) for s in host.split("."))
        or u.query or u.fragment or not re.fullmatch(r"[/A-Za-z0-9_.~-]*",u.path) or ".." in u.path):
        raise ValueError()
    r.domain=host+u.path.rstrip("/")
    return r.model_dump()

def registry():
    file=os.getenv("OPS_MCP_REGISTRY")
    if not file:return {}
    try:
        return json.loads(Path(file).read_text())
    except (OSError,ValueError):
        raise HTTPException(503,"请检查 OPS_MCP_REGISTRY 配置文件")

def bindings(row):
    result={}
    for key,c in registry().items():
        if c.get("scope")!={k:row[k] for k in ("project","env","cloud","account","region","cluster","namespace","service","domain")}:continue
        if c.get("resource") not in row["resources"]+[{"kind":"Kubernetes","name":row["cluster"]}]:continue
        result[key]=c
    return result

def inventory(db,project=None):
    return [dict(json.loads(data),id=i) for i,data in db.execute("SELECT id,data FROM topology WHERE ? IS NULL OR project=? ORDER BY rowid DESC",(project,project))]

def describe(row):
    return " · ".join([row["env"],row["domain"],row["cloud"],row["account"],row["region"],row["cluster"],row["namespace"]+"/"+row["service"]]+[v["kind"]+"/"+v["name"] for v in row["resources"]])

def lookup(db,project,prompt):
    hits=[]
    matched=False
    for row in inventory(db,project):
        host,path=(row["domain"].split("/",1)+[""])[:2]
        if not re.search(r"(?<![\w.-])"+re.escape(host)+r"(?![a-z0-9.-])",prompt,re.I|re.ASCII):continue
        matched=True
        if path and not re.search(re.escape(host+"/"+path)+r"(?![a-zA-Z0-9_.~-])",prompt,re.I):continue
        hits.append(row)
    if not matched:return ""
    selected=re.search(r"(?:环境|env)\s*[=:：]\s*([a-z0-9_-]+)",prompt,re.I)
    if selected:hits=[r for r in hits if r["env"]==selected[1].lower()]
    if not hits:return "该项目下未匹配到指定环境或路径，请确认关联。"
    hits=[r for r in hits if not any(other["env"]==r["env"] and other["domain"].startswith(r["domain"]+"/") for other in hits)]
    envs={r["env"] for r in hits if re.search(r"(?<![a-z0-9_-])"+re.escape(r["env"])+r"(?![a-z0-9_-])",prompt,re.I)}
    if envs:hits=[r for r in hits if r["env"] in envs]
    return ("候选资源，需确认环境和集群，禁止自动操作" if len(hits)>1 else "项目资源登记，非实时状态")+"\n"+"\n".join(map(describe,hits[:15]))

def install(app,db,get,items):
    db.execute("CREATE TABLE IF NOT EXISTS topology(id TEXT PRIMARY KEY,project TEXT,data TEXT)")
    db.execute("CREATE TABLE IF NOT EXISTS topology_log(ts REAL,route TEXT,binding TEXT,action TEXT,status TEXT)")
    @app.get("/api/topology")
    async def catalog():
        rows=inventory(db)
        for row in rows:
            row["links"]=[dict(name=k,resource=v["resource"],tool=v["tool"]) for k,v in bindings(row).items()]
            row["audit"]=[list(e) for e in db.execute("SELECT ts,binding,action,status FROM topology_log WHERE route=? ORDER BY ts DESC LIMIT 5",(row["id"],))]
        return dict(rows=rows,projects=[dict(id=p["id"],name=p["name"]) for p in items("project")])

    @app.post("/api/topology")
    async def save(rows:list[Route],replace:str=""):
        if not 1<=len(rows)<=500 or (replace and len(rows)!=1):raise HTTPException(400,"每次导入 1 至 500 条")
        old=inventory(db)
        if replace and not any(r["id"]==replace for r in old):raise HTTPException(404,"关联不存在")
        def key(r):return tuple(r[k] for k in ("project","env","domain","cloud","account","region","cluster","namespace","service"))
        seen={key(r) for r in old if r["id"]!=replace}
        batch=[]
        for r in rows:
            get(r.project,"project")
            try:data=normalize(r)
            except (ValueError,UnicodeError,AttributeError):raise HTTPException(400,"请输入有效域名，可带路径，不含端口、参数和凭证")
            if key(data) in seen:raise HTTPException(409,"关联重复，请编辑已有记录")
            seen.add(key(data))
            batch.append((replace or uuid.uuid4().hex,r.project,json.dumps(data)))
        db.execute("SAVEPOINT routes_batch")
        try:
            db.executemany("INSERT OR REPLACE INTO topology VALUES(?,?,?)",batch)
        except Exception:
            db.execute("ROLLBACK TO routes_batch")
            raise
        finally:db.execute("RELEASE routes_batch")
        return {"count":len(batch)}

    @app.delete("/api/topology/{i}")
    async def remove(i:str):
        db.execute("DELETE FROM topology WHERE id=?",(i,))
        return {"ok":True}

    @app.post("/api/topology/{i}/{action}")
    async def inspect(i:str,action:Literal["test","query"],request:dict):
        row=next((r for r in inventory(db) if r["id"]==i),None)
        name=request.get("name")
        cfg=bindings(row).get(name) if row else None
        if not cfg or request.get("scope")!=describe(row):raise HTTPException(409,"资源或绑定已变化，请刷新")
        status="失败"
        try:
            u=urlsplit(cfg["url"])
            if u.scheme!="https" and not (u.scheme=="http" and u.hostname in ("127.0.0.1","localhost","::1")):raise ValueError()
            if cfg.get("token_env") and not os.getenv(cfg["token_env"]):raise ValueError()
            async with asyncio.timeout(25),engine.configured_session(cfg) as s:
                tools={t.name:t for t in (await s.list_tools()).tools}
                tool=tools[cfg["tool"]]
                result="连接成功 · 已发现 "+tool.name
                if action=="query":
                    if cfg.get("readonly") is not True or tool.name not in {"pods_list_in_namespace","pods_list","query_prometheus","search_objects","list_topics","get_cluster_health","prom_query","get_consumer_lag"}:raise ValueError()
                    args=dict(cfg["args"])
                    if tool.name.startswith("pods_list"):
                        args["namespace"]=row["namespace"]
                    res=await s.call_tool(tool.name,args)
                    if res.isError:raise ValueError()
                    result="\n".join(getattr(c,"text","") for c in res.content)[:12000] or "无文本结果"
            status="成功"
            return {"result":result}
        except Exception:raise HTTPException(502,"检查 MCP 服务、只读工具授权、参数和凭证")
        finally:db.execute("INSERT INTO topology_log VALUES(?,?,?,?,?)",(time.time(),i,name,action,status))
