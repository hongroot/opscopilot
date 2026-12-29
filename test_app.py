import os, unittest, tempfile, json, threading, io
from http.server import BaseHTTPRequestHandler, HTTPServer
from fastapi.testclient import TestClient
from pptx import Presentation
from unittest.mock import patch

tmp = tempfile.TemporaryDirectory()
os.environ.update(
    DATA_DIR=tmp.name,
    MODEL="",
    FAST_MODEL="",
    DEEP_MODEL="",
    MCP_SERVERS="{}",
    MODEL_KEY="",
    SANDBOX="0",
)
import app, engine


class Fake(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def do_POST(self):
        req = json.loads(self.rfile.read(int(self.headers["content-length"])))
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        if req["messages"][-1]["role"] == "tool":
            assert "12.00" in req["messages"][-1]["content"]
            deltas = [{"content": "测试"}, {"content": "通过"}]
        else:
            assert req["tools"][0]["function"]["name"] == "table_summary"
            deltas = [
                dict(
                    tool_calls=[
                        dict(
                            index=0,
                            id="tc1",
                            function={"name": "table_summary", "arguments": "{}"},
                        )
                    ]
                )
            ]
        for d in deltas:
            self.wfile.write(
                ("data: " + json.dumps(dict(choices=[dict(delta=d)])) + "\n\n").encode()
            )
        self.wfile.write(b"data: [DONE]\n\n")


class Tests(unittest.TestCase):
    def setUp(self):
        self.c = TestClient(app.app, headers={"x-studio": "1"})
        action="setup" if self.c.get("/api/session").json()["setup"] else "login"
        assert self.c.post("/api/session/"+action,json={"account":"tester","password":"test-workspace-2026"}).is_success
        self.p = self.c.get("/api").json()["project"][0]
        self.f = self.c.post(
            "/api/upload/" + self.p["id"],
            files={"file": ("sample.csv", b"label,amount\nA,5\nB,7")},
        ).json()

    def run_task(self, **kw):
        data = dict(project=self.p["id"], prompt="分析", files=[self.f["id"]])
        data.update(kw)
        return [
            json.loads(s[6:])
            for s in self.c.post("/api/run", json=data).text.splitlines()
            if s
        ]

    def test_export(self):
        for level in ({}, {"permission":"默认权限"}, {"permission":"未知"}):
            self.assertNotIn("artifact",dict(self.run_task(output="pptx",**level)))
        events = self.run_task(output="pptx",permission="需确认")
        key = dict(events)["artifact"]["id"]
        p = Presentation(io.BytesIO(self.c.get("/api/file/" + key).content))
        self.assertTrue(p.slides[-1].shapes[-1].has_chart)
        for fmt in ("md", "docx"):
            self.assertIn("artifact", dict(self.run_task(output=fmt,permission="需确认")))
        self.assertNotIn(
            "artifact", dict(self.run_task(output="pptx", permission="只读"))
        )

    def test_model(self):
        with (
            HTTPServer(("127.0.0.1", 0), Fake) as srv,
            patch.dict(
                os.environ, MODEL_BASE="http://127.0.0.1:" + str(srv.server_port)
            ),
            patch.dict(engine.models, {"快速": "test"}),
        ):
            threading.Thread(target=srv.serve_forever, daemon=True).start()
            try:
                self.assertEqual(
                    "".join(x for k, x in self.run_task() if k == "text"), "测试通过"
                )
            finally:
                srv.shutdown()

    def test_scope(self):
        p = self.c.post(
            "/api/add/project", json=dict(name="另一个项目", space=self.p["space"])
        ).json()
        self.assertNotIn("chart", dict(self.run_task(project=p["id"])))
        self.assertEqual(
            self.c.post(
                "/api/run", headers={"origin": "https://other.test"}, json={}
            ).status_code,
            403,
        )

    def test_schedule(self):
        s = self.c.post(
            "/api/schedule",
            json={
                "day": 0,
                "period": "每天",
                "at": "09:00",
                "run": dict(project=self.p["id"], prompt="日报"),
            },
        ).json()
        self.c.post("/api/job/" + s["id"] + "/run")
        self.assertIn("last", app.get(s["id"]))
        self.c.post("/api/job/" + s["id"] + "/toggle")
        self.assertFalse(app.get(s["id"])["enabled"])

    def test_memory(self):
        self.c.post(
            "/api/add/memory",
            json={"name": "偏好", "body": "薄荷色", "project": self.p["id"]},
        )
        self.assertIn("薄荷色", str(self.run_task(files=[])))

    def test_bad_file(self):
        self.assertEqual(
            self.c.post(
                "/api/upload/" + self.p["id"], files={"file": ("broken.xlsx", b"abc")}
            ).status_code,
            422,
        )


class SearchTests(unittest.TestCase):
    def test_rank(self):
        from retrieval import search

        candidates = [("旅行", "周六去爬山"), ("预算", "第三季度培训预算为十万元")]
        self.assertEqual(search("培训预算", candidates)[0][1], "预算")

    def test_schedule_time(self):
        import time

        for period in ["每周", "每月", "每天"]:
            self.assertGreater(
                app.next_time(dict(at="10:00", period=period, day=1)), time.time()
            )
