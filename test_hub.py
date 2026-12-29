import os, sqlite3, json, tempfile, unittest, asyncio
from unittest.mock import patch, AsyncMock
from pathlib import Path
import httpx
from fastapi import FastAPI
from fastapi.testclient import TestClient
import adapters, hub, connectors, engine


class Tests(unittest.IsolatedAsyncioTestCase):
    def test_permissions(self):
        a = FastAPI()
        hub.install(a)
        with TestClient(a) as c:
            self.assertEqual(
                c.post(
                    "/api/hub/run", json={"id": "summarize_numbers", "args": {}}
                ).status_code,
                403,
            )
            self.assertEqual(
                c.post(
                    "/api/hub/run",
                    json={"id": "no_such_tool", "args": {}, "approved": True},
                ).status_code,
                422,
            )

    def test_sqlite(self):
        with tempfile.TemporaryDirectory() as base:
            path = Path(base) / "report.db"
            db = sqlite3.connect(path)
            db.executescript(
                "create table users(name text);create table other(n int);insert into users values('hello');"
            )
            db.close()
            with patch.dict(
                os.environ, DATABASE_URL="sqlite:///" + str(path), DB_TABLES="users"
            ):
                self.assertEqual(adapters.database()["tables"], ["users"])
                self.assertEqual(
                    adapters.database("users", "name", "hello")["rows"],
                    [{"name": "hello"}],
                )
                self.assertFalse(
                    adapters.database("users", "name", "' or 1=1 --")["rows"]
                )
                with self.assertRaises(ValueError):
                    adapters.database("other")

    async def test_site(self):
        with patch.dict(os.environ, BROWSER_SITE="https://example.invalid"):
            with self.assertRaises(ValueError):
                await adapters.browser_flow("https://another.invalid/")

    async def test_kube(self):
        fake = AsyncMock(
            side_effect=[
                {"items": [{"metadata": {"name": "api"}, "spec": {"replicas": 2}}]},
                {"metadata": {"name": "api"}},
                {"metadata": {"name": "api"}},
            ]
        )
        with (
            patch.dict(
                os.environ,
                KUBE_NAMESPACE="dev",
                KUBE_WRITE="1",
                KUBE_DEPLOYMENTS="api",
                KUBE_MAX_REPLICAS="5",
            ),
            patch.object(adapters, "kube_request", fake),
        ):
            self.assertEqual((await adapters.kube_list())[0]["replicas"], 2)
            await adapters.kube_update("api", "scale", 3)
            self.assertEqual(
                fake.call_args.args,
                (
                    "/apis/apps/v1/namespaces/dev/deployments/api/scale",
                    {"spec": {"replicas": 3}},
                ),
            )
            await adapters.kube_update("api", "restart")
            self.assertIn("template", fake.call_args.args[1]["spec"])
            for name, n in [("api", 0), ("api", 6), ("unknown", 2)]:
                with self.assertRaises(ValueError):
                    await adapters.kube_update(name, "scale", n)
            self.assertEqual(fake.call_count, 3)

    async def test_github_and_chats(self):
        import runpy

        seen = []

        def reply(req):
            seen.append(req)
            if req.method == "GET":
                return httpx.Response(
                    200,
                    json=[
                        {"title": "keep", "html_url": "a"},
                        {"title": "skip", "html_url": "b", "pull_request": {}},
                    ],
                )
            return httpx.Response(200, json={"code": 0})

        factory = httpx.AsyncClient
        with (
            patch.dict(
                os.environ,
                GITHUB_REPO="example/demo",
                GITHUB_TOKEN="",
                FEISHU_WEBHOOK="https://test.invalid/f",
                WECOM_WEBHOOK="https://test.invalid/w",
            ),
            patch.object(
                httpx,
                "AsyncClient",
                lambda **kw: factory(transport=httpx.MockTransport(reply), **kw),
            ),
        ):
            tools = runpy.run_path("connectors.py")
            self.assertEqual(
                await tools["repository_issues"](), [dict(title="keep", url="a")]
            )
            for fn in ("feishu_post", "wecom_post"):
                self.assertEqual(await tools[fn]("样例"), "已提交")
            self.assertEqual(json.loads(seen[1].content)["content"]["text"], "样例")
            self.assertEqual(json.loads(seen[2].content)["text"]["content"], "样例")

    async def test_model_approval(self):
        ask = AsyncMock(return_value=False)
        chat = AsyncMock(
            side_effect=[
                (
                    "",
                    [
                        {
                            "id": "id1",
                            "function": {
                                "name": "summarize_numbers",
                                "arguments": '{"numbers":[1,2]}',
                            },
                        }
                    ],
                ),
                ("done", []),
            ]
        )
        with (
            patch.object(engine, "chat", chat),
            patch.object(engine, "servers", {}),
            patch.object(hub, "invoke", AsyncMock()) as invoked,
        ):
            await engine.agent([], "mock", "", "需确认", lambda *args: None, ask)
            ask.assert_awaited_once()
            invoked.assert_not_awaited()
