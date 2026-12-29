"""Deterministic read-only MCP fixtures. Never consult the real connector registry."""
from typing import Literal
import json
from mcp.server.fastmcp import FastMCP

demo = FastMCP("opscopilot-demo")
Env = Literal["prod", "staging"]
clouds = ["阿里云 ACK", "腾讯云 TKE", "华为云 CCE", "AWS EKS", "Google GKE", "火山引擎 VKE"]
codes = ["ack", "tke", "cce", "eks", "gke", "vke"]


def result(columns, rows, note):
    return dict(columns=columns.split(), rows=rows, note=note)


@demo.tool()
def dbhub_instances(env: Env) -> dict:
    """列出订单服务依赖及连接使用率。"""
    prod = env == "prod"
    return result("数据库 实例 活跃连接 连接上限 状态", [
        ["MySQL", f"orders-{env}", 98 if prod else 18, 100, "接近上限" if prod else "正常"],
        ["Redis", f"cache-{env}", 42, 500, "正常"],
        ["PostgreSQL", f"billing-{env}", 22, 200, "正常"],
        ["MongoDB", f"audit-{env}", 14, 150, "正常"]],
        "订单库连接占用 98%，建议核对应用连接池与慢查询。" if prod else "订单库连接占用 18%，未触发阈值。")


@demo.tool()
def observe_trace(env: Env) -> dict:
    """按 Trace ID 关联监控、日志和链路。"""
    prod = env == "prod"
    return result("时间 数据源 信号 观测值", [
        ["14:02", "Prometheus", "checkout P99", "2.84 s" if prod else "182 ms"],
        ["14:03", "Loki", "checkout", "DB pool timeout" if prod else "HTTP 200"],
        ["14:03", "Tempo", "MySQL · 获取连接", "2.41 s" if prod else "12 ms"]],
        "trace-482 · 耗时集中在等待数据库连接，需核对连接池配置。" if prod else "trace-481 · 请求在 182 ms 内完成。")


@demo.tool()
def k8s_clusters(env: Env) -> dict:
    """查询多云集群及 checkout 工作负载。"""
    return result("云平台 集群 命名空间 就绪副本 重启次数",
        [[c, f"{codes[i]}-{env}", "orders", "3/4" if i==0 and env=="prod" else "4/4",
          3 if i==0 and env=="prod" else 0] for i,c in enumerate(clouds)],
        "ack-prod 的 checkout 有一个副本未就绪，需核对探针事件。" if env=="prod" else "六个集群的 checkout 副本均就绪。")


@demo.tool()
def cloud_costs(env: Env) -> dict:
    """按云账号查询本月累计成本，单位为人民币。"""
    rows=[[c.split()[0], f"{codes[i]}-{env}", 12+i*2, n if env=="prod" else n//5]
          for i,(c,n) in enumerate(zip(clouds,[12860,8740,6160,10500,4560,5220]))]
    return result("云平台 账号别名 资源数 月累计费用（元）",rows,
                  f"六个云账号合计 ¥{sum(r[-1] for r in rows):,}，费用为演示数据。")


@demo.tool()
def jenkins_builds(env: Env) -> dict:
    """查询 checkout 构建与变更历史。"""
    return result("构建号 完成时间 版本 状态 变更",[
        ["#318","13:58","v2.8.1","成功","调整数据库连接池"] if env=="prod" else
        ["#319","14:20","v2.8.2-rc","成功","限制并发连接"],
        ["#317","11:40","v2.8.0","成功","更新探针配置"]],
        "构建成功不代表发布成功，请核对集群中的实际镜像版本。")


@demo.tool()
def zentao_issues(env: Env) -> dict:
    """查询服务工单与跟进记录。"""
    return result("工单 优先级 标题 负责人 状态",[
        ["#482","P1","订单接口超时","平台组","处理中"],
        ["#483","P2","核对构建 #318 的连接池配置","后端组","待确认"]]
        if env=="prod" else [["#484","P2","验证连接池修复","测试组","已通过"]],
        "仅查询模拟工单，不会修改真实禅道。")


def install(app):
    @app.get("/api/demo-hubs/{env}")
    async def inspect(env: Env):
        results={}
        for tool in await demo.list_tools():
            parts=await demo.call_tool(tool.name,{"env":env})
            results[tool.name]=json.loads(parts[0].text)
        return dict(demo=True,env=env,tools=results)


@demo.tool()
def trace_evidence(env: Env) -> dict:
    """生成有父子关系的模拟 Span、日志和参数化 SQL。"""
    traces=[]
    for idx in range(2):
        error=env=="prod" and idx==0
        slow=env=="prod" and idx==1
        trace=("trace-482" if error else "trace-481" if not idx else "trace-480" if slow else "trace-479")
        total=2840 if error else 2680 if slow else 182
        spans=[]
        logs=[]
        # Start offsets and durations in milliseconds.
        def span(parent,service,op,start,duration,failed=False):
            id=len(spans)
            spans.append(dict(id=id,parent=parent,service=service,op=op,start=start,duration=duration,failed=failed))
            return id
        def log(id,level,message):
            s=spans[id]
            logs.append(dict(span=id,trace=trace,level=level,message=message,offset=s["start"]+s["duration"]))
        span(None,"gateway","POST /checkout",0,total,error)
        span(0,"checkout","提交订单",8,total-20,error)
        span(1,"Redis","GET cart",14,6)
        span(1,"inventory","校验库存",24,48)
        span(1,"orders","查询订单",80,total-118,error)
        span(4,"MySQL","等待连接",86,2410 if error else 12,error)
        log(2,"INFO","cart cache hit")
        log(3,"INFO","stock check OK")
        log(5,"ERROR" if error else "INFO","DB pool timeout · 98/100 active" if error else "connection acquired")
        queries=[]
        if not error:
            for op,start,duration,sql,examined,rows in [
                ("查询订单",100,2180 if slow else 25,
                 "SELECT id, status FROM orders WHERE tenant_id = ? AND status = ? ORDER BY created_at DESC LIMIT 20",186240 if slow else 20,20),
                ("查询明细",2285 if slow else 126,245 if slow else 10,
                 "SELECT order_id, SUM(quantity) FROM order_items WHERE order_id IN (?, ?, ?) GROUP BY order_id",32400 if slow else 12,3)]:
                id=span(4,"MySQL",op,start,duration)
                queries.append(dict(trace=trace,span=id,sql=sql,ms=duration,examined=examined,rows=rows,slow=duration>=200))
                log(id,"WARN" if duration>=200 else "INFO",f"SQL {duration} ms · rows_examined={examined}")
        log(4,"ERROR" if error else "INFO","connection unavailable" if error else "orders fetched")
        log(0,"ERROR" if error else "INFO","HTTP 504" if error else "HTTP 200")
        traces.append(dict(id=trace,time="14:03:05" if not idx else "14:03:03",spans=spans,logs=logs,queries=queries))
    return {"traces":traces}


def install_analysis(app):
    import providers,engine,asyncio,os
    from fastapi import HTTPException

    @app.post("/api/demo-analysis/{env}/{trace}")
    async def analysis(env:Env,trace:str):
        record=next((v for v in trace_evidence(env)["traces"] if v["id"]==trace),None)
        if not record:raise HTTPException(404,"未找到该环境的模拟链路")
        profile=providers.active
        if not profile or profile.base!=providers.DEEPSEEK_BASE:
            profile=providers.deepseek_profile()
        if not profile:
            raise HTTPException(409,"请在模型中心选择 DeepSeek，测试连接并启用配置。")
        token=providers.scope.set(profile)
        try:
            async with asyncio.timeout(50):
                text,_=await engine.chat([dict(role="system",content="你是 SRE。中文简短分析模拟链路。引用 Span ID 和耗时，区分连接等待与 SQL 耗时，说明证据不足处，并建议只读验证步骤。"),dict(role="user",content=json.dumps(record,ensure_ascii=False))],profile.fast,[],lambda *_:None)
                if not text:raise ValueError()
                return dict(text=text,model=profile.fast)
        except Exception as exc:
            from model_errors import explain
            raise HTTPException(502,"DeepSeek · "+explain(exc)) from None
        finally:providers.scope.reset(token)
