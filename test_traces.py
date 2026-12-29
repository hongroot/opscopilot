from test_app import app
from fastapi.testclient import TestClient
from unittest.mock import patch,AsyncMock
import unittest,os,providers,engine

class TraceTest(unittest.TestCase):
    def test_demo(self):
        c=TestClient(app.app,headers={"x-studio":"1"})
        action="setup" if c.get("/api/session").json()["setup"] else "login"
        assert c.post("/api/session/"+action,json={"account":"tester","password":"test-workspace-2026"}).is_success
        for env in ["prod","staging"]:
            traces=c.get("/api/demo-hubs/"+env).json()["tools"]["trace_evidence"]["traces"]
            for t in traces:
                for s in t["spans"][1:]:
                    parent=t["spans"][s["parent"]]
                    assert parent["start"]<=s["start"] and s["start"]+s["duration"]<=parent["start"]+parent["duration"]
                for q in t["queries"]:
                    assert t["spans"][q["span"]]["duration"]==q["ms"]
        url="/api/demo-analysis/prod/trace-480"
        with patch.object(providers,"active",None),patch.dict(os.environ,DEEPSEEK_API_KEY=""),patch.object(engine,"chat",AsyncMock(return_value=("OK",[]))) as model:
            assert c.post(url).status_code==409
            os.environ["DEEPSEEK_API_KEY"]="mock"
            assert c.post(url).json()["text"]=="OK"
            assert "trace-480" in str(model.call_args) and "trace-482" not in str(model.call_args)
