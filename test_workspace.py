import asyncio, unittest, os, uuid
from unittest.mock import patch, AsyncMock
from fastapi.testclient import TestClient
import test_app
from test_app import app, engine
import providers


class Workflows(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        self.p = app.create(
            "project", name="workflows", space=app.items("space")[0]["id"]
        )["id"]
        self.c = TestClient(app.app, headers={"x-studio": "1"})
        action="setup" if self.c.get("/api/session").json()["setup"] else "login"
        assert self.c.post("/api/session/"+action,json={"account":"tester","password":"test-workspace-2026"}).is_success

    def tearDown(self):
        self.c.close()

    def test_review_and_isolation(self):
        blob = b"def add(a,b): return a-b"
        key = self.c.post(
            "/api/upload/" + self.p, files={"file": ("code.py", blob)}
        ).json()["id"]
        doc = {"project": self.p, "code": "def add(a,b): return a+b"}
        link = "/api/review/" + key + "/"
        self.assertEqual(
            self.c.post(link + "save", json={**doc, "code": "def !"}).status_code, 422
        )
        self.assertEqual(
            self.c.post(link + "save", json={**doc, "project": "another"}).status_code,
            404,
        )
        self.assertEqual(self.c.post(link + "diff", json=doc).json()["added"], 1)
        self.assertEqual(
            self.c.post(
                link + "test", json={**doc, "tests": "assert False"}
            ).status_code,
            403,
        )
        new = self.c.post(link + "save", json=doc).json()
        self.assertEqual(new["parent"], key)
        self.assertEqual(self.c.get("/api/file/" + key).content, blob)
        self.assertEqual(self.c.get("/api/file/" + new["id"]).text, doc["code"])

    def test_provider(self):
        cfg = dict(base="http://example.org", key="private-example-token", fast="mock")
        self.assertEqual(self.c.post("/api/provider", json=cfg).status_code, 400)
        try:
            cfg.update(base="https://example.org/v1")
            self.assertEqual(self.c.post("/api/provider", json=cfg).status_code, 200)
            self.assertNotIn(
                cfg["key"], self.c.get("/api/provider").text + self.c.get("/api").text
            )
            self.assertEqual(engine.models["深度"], "mock")
        finally:
            self.c.delete("/api/provider")

    async def test_pause_resume_plan(self):
        started = asyncio.Event()
        release = asyncio.Event()
        calls = []

        async def simulate(messages, model, stats, permission, emit, confirm, mcp=None):
            calls.append(messages[-1]["content"])
            started.set()
            await release.wait()
            emit("text", "首轮结论")

        with (
            patch.dict(engine.models, {"快速": "mock"}),
            patch.object(app, "agent", simulate),
        ):
            task = asyncio.create_task(
                app.work(
                    app.Run(project=self.p, prompt="总结", plan=["读取", "总结"]),
                    lambda *a: None,
                )
            )
            await asyncio.wait_for(started.wait(), 2)
            key = (await app.executions(self.p))[0]["thread"]
            await app.control(key, "pause")
            release.set()
            await asyncio.sleep(0.02)
            self.assertEqual((await app.executions(self.p))[0]["status"], "paused")
            self.assertEqual(len(calls), 1)
            await app.control(key, "resume")
            await task
            self.assertIn("首轮结论", calls[1])
            rec = (await app.executions(self.p))[0]
            self.assertEqual((rec["status"], rec["finished_steps"]), ("completed", 2))

    async def test_stop_and_approval(self):
        entered = asyncio.Event()

        async def simulate(messages, model, stats, permission, emit, confirm, mcp=None):
            entered.set()
            await confirm("test", {})

        with (
            patch.dict(engine.models, {"快速": "mock"}),
            patch.object(app, "agent", simulate),
        ):
            task = asyncio.create_task(
                app.work(app.Run(project=self.p, prompt="请求审批"), lambda *a: None)
            )
            await asyncio.wait_for(entered.wait(), 2)
            record = (await app.executions(self.p))[0]
            self.assertEqual(record["status"], "approval")
            await app.stop(record["thread"])
            await task
            record = (await app.executions(self.p))[0]
            self.assertNotIn("approval", record)
            self.assertEqual(record["status"], "cancelled")

    async def test_interruption(self):
        x = app.create(
            "execution", project=self.p, status="running", thread="interrupted"
        )
        async with app.life(app.app):
            self.assertEqual(app.get(x["id"])["status"], "interrupted")

    async def test_failed_run(self):
        with (
            patch.dict(engine.models, {"快速": "mock"}),
            patch.object(app, "agent", AsyncMock(side_effect=RuntimeError())),
        ):
            await app.work(app.Run(project=self.p, prompt="失败"), lambda *a: None)
            self.assertEqual((await app.executions(self.p))[0]["status"], "failed")

    async def test_planning(self):
        with (
            patch.dict(engine.models, {"快速": "mock"}),
            patch.object(
                engine, "chat", AsyncMock(return_value=('["分析","交付"]', []))
            ),
        ):
            self.assertEqual(
                (await app.plan({"mode": "快速", "prompt": "编写日报"}))["steps"],
                ["分析", "交付"],
            )
