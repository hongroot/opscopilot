import json, os, tempfile, unittest
from pathlib import Path
from unittest.mock import patch, AsyncMock
from fastapi.testclient import TestClient
from cryptography.fernet import Fernet
from test_app import app
import ops, vault


class OpsCases(unittest.TestCase):
    def setUp(self):
        self.c = TestClient(app.app, headers={"x-studio": "1"})
        action="setup" if self.c.get("/api/session").json()["setup"] else "login"
        assert self.c.post("/api/session/"+action,json={"account":"tester","password":"test-workspace-2026"}).is_success
        self.pid = app.create("project", space="tests", name="sre")["id"]
        self.base = "/api/ops/" + self.pid

    def post(self, action, data):
        return self.c.post(self.base + "/" + action, json=data)

    def state(self):
        return self.c.get(self.base).json()

    def test_alerts(self):
        data = json.loads(Path("examples/ops.json").read_text())
        self.assertTrue(self.post("snapshot", data).json())
        x = self.state()
        self.assertEqual(x["rca"]["errors"], 3)
        self.assertIn("锁竞争", str(x["rca"]["hypotheses"]))
        a = x["alerts"][0]
        self.assertEqual(self.post("mute", dict(a, minutes=9999)).status_code, 400)
        self.post("mute", dict(a, minutes=15))
        self.assertGreater(self.state()["alerts"][0]["until"], ops.time.time())
        self.post("mute", dict(a, minutes=0))
        self.assertLessEqual(self.state()["alerts"][0]["until"], ops.time.time())

    def test_finops(self):
        ledger = json.loads(Path("examples/bill.json").read_text())
        self.assertEqual(self.post("ledger", ledger).status_code, 200)
        res = self.state()["ledger"]["lines"]
        self.assertEqual(
            sum(x["cents"] for x in res if x["currency"] == "CNY"), 1189025
        )
        self.assertEqual(sum(x["cents"] for x in res if x["currency"] == "USD"), 45699)
        ledger["rows"] = [dict(ledger["rows"][-1], amount="-1.01")]
        self.post("ledger", ledger)
        self.assertEqual(sum(x["cents"] for x in self.state()["ledger"]["lines"]), -101)
        self.assertEqual(
            self.post("ledger", dict(ledger, weights={"team": -1})).status_code, 400
        )

    def test_resources(self):
        self.post("resources", {"name": "订单服务", "body": "依赖交易数据库"})
        self.assertEqual(self.post("search", {"q": "交易"}).json()[0][1], "订单服务")
        other = app.create("project", space="tests", name="other")
        self.assertEqual(self.c.get("/api/ops/" + other["id"]).json()["resources"], [])

    def test_experts(self):
        self.assertEqual(len(ops.SPECIALISTS), 50)
        for name, group, _, _, prompt in ops.SPECIALISTS:
            self.assertEqual(ops.route(name, "mysql"), name)
            self.assertIn(prompt, ops.PERSONAS[name])
        self.assertEqual(len(ops.TEAMS),10)
        self.assertEqual(len(set(row[1] for row in ops.SPECIALISTS)),10)
        for team,members in ops.TEAMS.items():
            for name in members:
                self.assertIn(ops.PERSONAS[name],ops.PERSONAS[team])
        for q, expected in [
            ("Go 后端", "Golang"),
            ("Python", "Python"),
            ("mysql", "DBA"),
            ("FinOps", "FinOps"),
            ("前端", "前端"),
            ("全栈", "全栈"),
            ("k8s", "Kubernetes"),
        ]:
            self.assertIn(expected, ops.route("Ops Agent", q))

    def test_change_guard(self):
        with patch.dict(os.environ, OPS_APPLY="0"):
            x = self.post("prepare", {"text": "部署 checkout 到 staging"}).json()
            self.assertEqual(self.post("approve", x).status_code, 409)
            self.assertEqual(
                self.post("approve", dict(x, approved=True)).status_code, 403
            )
            self.assertEqual(
                self.post("approve", dict(x, approved=True)).status_code, 409
            )
            self.assertEqual(self.state()["audit"][0]["status"], "未授权或校验失败")

    def test_argo(self):
        remote = AsyncMock(
            side_effect=[
                {
                    "spec": {
                        "destination": {
                            "server": "https://cluster.invalid",
                            "namespace": "staging",
                        }
                    },
                    "status": {"sync": {"revision": "a" * 40}},
                },
                {},
            ]
        )
        with (
            patch.dict(
                os.environ,
                OPS_APPLY="1",
                ARGO_APPS="checkout",
                KUBE_NAMESPACE="staging",
                ARGO_DESTINATION="https://cluster.invalid",
            ),
            patch.object(ops, "remote", remote),
        ):
            x = self.post("prepare", {"text": "部署 checkout 到 staging"}).json()
            self.assertEqual(
                self.post("approve", dict(x, approved=True)).status_code, 200
            )
            self.assertEqual(
                remote.call_args.args[-1],
                dict(revision="a" * 40, dryRun=False, prune=False),
            )

    def test_dify(self):
        remote = AsyncMock(
            return_value={"workflow_run_id": "run-42", "data": {"status": "succeeded"}}
        )
        with (
            patch.dict(
                os.environ,
                OPS_APPLY="1",
                KUBE_NAMESPACE="staging",
                DIFY_COMPONENTS="redis",
            ),
            patch.object(ops, "remote", remote),
        ):
            x = self.post("prepare", {"text": "创建 redis cache 到 staging"}).json()
            self.assertEqual(
                self.post("approve", dict(x, approved=True)).json()["工作流"], "run-42"
            )
            self.assertEqual(remote.call_args.args[-1]["inputs"]["request_id"], x["id"])

    def test_encryption(self):
        with (
            tempfile.TemporaryDirectory() as folder,
            patch.dict(
                os.environ,
                DATA_DIR=folder,
                OPS_MASTER_KEY=Fernet.generate_key().decode(),
            ),
        ):
            vault.save("TOKEN", "sensitive-example")
            self.assertNotIn(b"sensitive-example", vault.location().read_bytes())
            self.assertEqual(vault.load()["TOKEN"], "sensitive-example")
            cfg = dict(
                base="https://example.invalid/v1",
                fast="test",
                persist=True,
                key="sensitive-key",
            )
            self.assertEqual(self.c.post("/api/provider", json=cfg).status_code, 200)
            self.assertNotIn("sensitive-key", self.c.get("/api/provider").text)
            self.assertNotIn(b"sensitive-key", vault.location().read_bytes())
            self.c.delete("/api/provider")
            self.assertNotIn("profile", vault.load())
            self.assertEqual(vault.load()["TOKEN"], "sensitive-example")

    def test_history(self):
        t = app.create(
            "thread",
            project=self.pid,
            name="a",
            updated=1,
            messages=[{"role": "user", "content": "hello"}],
        )
        endpoint = "/api/conversations/" + self.pid + "/" + t["id"]
        self.assertTrue(self.c.post(endpoint, json={"op": "pin"}).json()["pinned"])
        self.assertTrue(
            self.c.post(endpoint, json={"op": "archive"}).json()["archived"]
        )
        self.assertEqual(
            self.c.post(endpoint, json={"op": "rename", "name": "test"}).json()["name"],
            "test",
        )
        branch = self.c.post(endpoint, json={"op": "branch", "end": 1}).json()
        self.assertNotEqual(t["id"], branch["id"])
        self.assertEqual(branch["messages"], t["messages"])
        self.assertEqual(
            self.c.post(
                "/api/conversations/else/" + t["id"], json={"op": "pin"}
            ).status_code,
            404,
        )

    def test_observe(self):
        with patch.object(
            ops,
            "remote",
            AsyncMock(
                return_value=[
                    {
                        "labels": {"alertname": "LATENCY", "service": "web"},
                        "annotations": {"summary": "deadline exceeded"},
                    }
                ]
            ),
        ):
            self.assertEqual(self.post("sync/alert", {}).json(), 1)
            self.assertEqual(self.state()["alerts"][0]["service"], "web")

    def test_middleware(self):
        with patch.object(
            ops,
            "remote",
            AsyncMock(side_effect=[{"status": "green"}, [], {"data": ["broker"]}]),
        ):
            self.assertEqual(
                self.c.get(self.base + "/inspect/Elasticsearch").json()["集群"][
                    "status"
                ],
                "green",
            )
            self.assertEqual(
                self.c.get(self.base + "/inspect/RocketMQ").json()["data"], ["broker"]
            )

class TeamReviews(unittest.IsolatedAsyncioTestCase):
    async def test_parallel_review(self):
        import dispatch, asyncio
        messages=[{"role":"system","content":"review"},{"role":"user","content":"compare"}]
        active=peak=0
        async def member(msg,model,tools,emit):
            nonlocal active,peak
            self.assertFalse(tools)
            active+=1
            peak=max(peak,active)
            await asyncio.sleep(.01)
            active-=1
            return "独立建议",[]
        with patch("engine.chat", member):
            await dispatch.review("生产故障应急专家团", messages,"mock",lambda *args:None,AsyncMock())
        self.assertEqual(peak,3)
        self.assertEqual(messages[-1]["content"].count("独立建议"),5)

    async def test_routing(self):
        import dispatch as router
        self.assertEqual(router.recommend("Kubernetes Pod 无法调度")[0]["name"], "Kubernetes 专家")
        import dispatch
        self.assertIn("Redis 专家",[x["name"] for x in dispatch.recommend("Redis 热Key")])
        self.assertEqual(len(set(x[0] for x in ops.SPECIALISTS)),50)

    def test_category_sizes(self):
        from collections import Counter
        self.assertEqual(Counter(x[1] for x in ops.SPECIALISTS),{
            '云原生与基础设施':7,'SRE 与平台工程':8,'数据库与中间件':7,'软件研发与架构':8,
            '人工智能与大模型':8,'数据工程与分析':3,'网络安全与合规':3,'测试与质量保障':2,
            '产品与设计':2,'技术管理':2})

    async def test_team_task(self):
        import engine
        calls=[]
        async def chat(messages,model,tools,emit):
            calls.append(messages[0]["content"])
            emit("usage",12)
            emit("text","评审意见")
            return "评审意见",[]
        project=app.create("project",space="tests",name="panel")["id"]
        with patch.dict(engine.models,{"快速":"mock"}), patch("engine.chat",chat):
            await app.work(app.Run(project=project,prompt="技术路线",role="技术决策专家团"),lambda *a:None)
        self.assertEqual(len(calls),5)
        self.assertIn("汇总实际返回",calls[-1])
        self.assertEqual(app.items("thread")[0]["messages"][-1]["tokens"],60)

    async def test_review_model_isolation(self):
        import dispatch, engine, providers, asyncio
        seen = {}
        async def chat(msg, model, tools, emit):
            await asyncio.sleep(.01)
            seen[model] = providers.endpoint()[0]
            return "建议", []
        members = ops.TEAMS["技术决策专家团"]
        messages = [{"role":"system","content":"review"},{"role":"user","content":"test"}]
        old = providers.endpoint()
        with patch.dict(os.environ, REVIEW_MODELS=json.dumps({"辅助":{"base":"https://example.invalid/v1","model":"extra","key":"example-key"}})), patch.dict(engine.models,{"深度":"deep"}), patch("engine.chat",chat):
            await dispatch.review("技术决策专家团",messages,"primary",lambda *a:None,AsyncMock(),
                dict(zip(members,["辅助","深度","已移除",""])))
        self.assertEqual(seen,{"extra":"https://example.invalid/v1","deep":old[0],"primary":old[0]})
        self.assertEqual(providers.endpoint(),old)
        self.assertIn("未提供评审意见："+members[2],messages[-1]["content"])
