import json,os,tempfile,threading,socket,time,unittest
from pathlib import Path
from unittest.mock import patch
from fastapi.testclient import TestClient
from mcp.server.fastmcp import FastMCP
import uvicorn
import topology
from test_app import app

class Registry(unittest.TestCase):
    def test_registry(self):
        client=TestClient(app.app,headers={"x-studio":"1"})
        url="/api/topology"
        self.assertEqual(client.get(url).status_code,401)
        action="setup" if client.get("/api/session").json()["setup"] else "login"
        assert client.post("/api/session/"+action,json={"account":"tester","password":"test-workspace-2026"}).is_success
        p=app.create("project",name="test",space="test")["id"]
        base=dict(project=p,env="prod",domain="api.example.com",cloud="AWS EKS",account="a",region="sg",cluster="east",namespace="orders",service="checkout")
        row=dict(base,resources=[dict(kind="Redis",name="cache")])
        stage=dict(row,env="test",cluster="west")
        self.assertEqual(client.post(url,json=[row,stage]).status_code,200)
        assert client.post(url,json=[dict(row,env="dev"),row]).status_code==409
        assert len(topology.inventory(app.db,p))==2
        assert "候选" in topology.lookup(app.db,p,"api.example.com")
        assert "west" not in topology.lookup(app.db,p,"prod api.example.com")
        assert "未匹配" in topology.lookup(app.db,p,"环境=dev api.example.com")
        assert not topology.lookup(app.db,"unrelated","api.example.com")
        assert client.post(url,json=[dict(row,domain="api.example.com/pay",service="pay")]).is_success
        assert "checkout" not in topology.lookup(app.db,p,"prod api.example.com/pay/1")
        assert client.post(url,json=[dict(row,domain="a:b@host")]).status_code==400
        with socket.socket() as sock:
            sock.bind(("127.0.0.1",0))
            port=sock.getsockname()[1]
        m=FastMCP("demo",stateless_http=True,json_response=True)
        @m.tool()
        def pods_list_in_namespace(namespace:str)->str:
            return "pod-in-"+namespace
        server=uvicorn.Server(uvicorn.Config(m.streamable_http_app(),host="127.0.0.1",port=port,log_level="error"))
        t=threading.Thread(target=server.run,daemon=True)
        t.start()
        try:
            for _ in range(100):
                if server.started:break
                time.sleep(.05)
            with tempfile.TemporaryDirectory() as tmp,patch.dict(os.environ,OPS_MCP_REGISTRY=tmp+"/config"):
                Path(tmp+"/config").write_text(json.dumps(dict(k8s=dict(scope=base,resource=dict(kind="Kubernetes",name="east"),url=f"http://127.0.0.1:{port}/mcp",tool="pods_list_in_namespace",args={},readonly=True))))
                rows=client.get(url).json()["rows"]
                prod=next(r for r in rows if r["links"])
                cfg=dict(name="orders",kind="Kubernetes",project=p,env="prod",route=prod["id"],url=f"http://127.0.0.1:{port}/mcp",save=True)
                assert client.post("/api/links",json=dict(cfg,env="staging")).status_code==409
                assert client.post("/api/links",json=dict(cfg,url="https://a:b@host/mcp")).status_code==400
                assert client.post("/api/links",json=cfg).is_success
                link=client.get("/api/links").json()["links"][0]
                assert "token" not in link
                endpoint="/api/links/"+link["id"]
                assert client.post(endpoint+"/tools",json={}).json()["tools"][0]["id"]=="pods_list_in_namespace"
                call=dict(project=p,env="prod",id="pods_list_in_namespace",args=dict(namespace="orders"))
                assert client.post(endpoint+"/run",json=call).status_code==403
                assert "pod-in-orders" in client.post(endpoint+"/run",json=dict(call,approved=True)).text
                route=url+"/"+prod["id"]
                body=dict(name="k8s",scope=topology.describe(prod))
                assert client.post(route+"/test",json=body).is_success
                res=client.post(route+"/query",json=body)
                assert "pod-in-orders" in res.text,res.text
                assert client.post(route+"/query",json=dict(body,scope="wrong")).status_code==409
                assert client.post(url+"?replace="+prod["id"],json=[dict(row,region="changed")]).is_success
                assert client.post(route+"/query",json=body).status_code==409
                assert client.post(endpoint+"/tools",json={}).status_code==409
                assert client.delete(endpoint).is_success
                assert client.delete(route).is_success
        finally:
            server.should_exit=True
            t.join(5)
