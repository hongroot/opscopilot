"""数据源配置中心 + Loki/Jaeger 查询链路的真实 HTTP 联调测试。"""
import json
import os
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import urlparse, parse_qs

_tmp = tempfile.TemporaryDirectory()
os.environ["DATA_DIR"] = _tmp.name

import datasource_store  # noqa: E402
import ops  # noqa: E402


class MockObs(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def _send(self, obj, code=200):
        body = json.dumps(obj).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        u = urlparse(self.path)
        if u.path.startswith("/loki/api/v1/query_range"):
            self._send({"data": {"result": [
                {"stream": {"service_name": "order"}, "values": [
                    ["1767000000000000000", "2026-12-30 ERROR order timeout trace_id=tr-001"],
                    ["1767000001000000000", "2026-12-30 INFO ok"],
                ]}
            ]}})
        elif u.path == "/api/services":
            self._send({"data": ["order", "payment"]})
        elif u.path.startswith("/api/traces/"):
            self._send({"data": [{
                "traceID": "tr-001",
                "processes": {"p1": {"serviceName": "gateway"}, "p2": {"serviceName": "order"}},
                "spans": [
                    {"spanID": "s1", "processID": "p1", "operationName": "GET /order",
                     "startTime": 1000, "duration": 5000, "references": [], "tags": []},
                    {"spanID": "s2", "processID": "p2", "operationName": "SQL query",
                     "startTime": 2000, "duration": 9000,
                     "references": [{"refType": "CHILD_OF", "spanID": "s1"}],
                     "tags": [{"key": "error", "value": "true"},
                              {"key": "http.status_code", "value": "500"}]},
                ],
            }]})
        elif u.path == "/api/traces":
            self._send({"data": [{"traceID": "tr-001"}]})
        else:
            self._send({}, 404)


class DataSourceTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.srv = HTTPServer(("127.0.0.1", 0), MockObs)
        cls.port = cls.srv.server_address[1]
        threading.Thread(target=cls.srv.serve_forever, daemon=True).start()
        cls.base = f"http://127.0.0.1:{cls.port}"

    @classmethod
    def tearDownClass(cls):
        cls.srv.shutdown()

    def setUp(self):
        # 每个用例独立配置，避免相互污染
        datasource_store.write_all({})

    def test_save_get_env_fallback_and_secret_keep(self):
        datasource_store.save("loki", {"url": self.base, "token": "secret123", "query": '{service_name=~".+"}'})
        cfg = datasource_store.get("loki")
        self.assertEqual(cfg["source"], "ui")
        self.assertEqual(cfg["token"], "secret123")
        # 状态接口不回明文
        st = datasource_store.status()["loki"]
        self.assertNotIn("secret123", json.dumps(st, ensure_ascii=False))
        self.assertTrue(st["has_secret"]["token"])
        # 再次保存留空密钥应保留旧值
        datasource_store.save("loki", {"url": self.base, "token": ""})
        self.assertEqual(datasource_store.get("loki")["token"], "secret123")

    def test_env_fallback(self):
        os.environ["JAEGER_URL"] = self.base
        try:
            cfg = datasource_store.get("jaeger")
            self.assertEqual(cfg["source"], "env")
        finally:
            os.environ.pop("JAEGER_URL", None)

    def test_log_query_parses_loki(self):
        datasource_store.save("loki", {"url": self.base})
        import asyncio
        out = asyncio.run(ops.log_query(keyword="ERROR", since="1h", limit=50))
        self.assertTrue(out["configured"])
        self.assertEqual(out["total"], 2)
        self.assertGreaterEqual(out["error_like"], 1)
        self.assertEqual(out["logs"][0]["trace"], "tr-001")
        self.assertEqual(out["logs"][0]["service"], "order")

    def test_trace_query_and_get(self):
        datasource_store.save("jaeger", {"url": self.base, "service": "order"})
        import asyncio
        lst = asyncio.run(ops.trace_query("order", 5))
        self.assertTrue(lst["configured"])
        self.assertEqual(lst["traces"][0]["trace"], "tr-001")
        detail = asyncio.run(ops.trace_get("0000000000000001"))
        self.assertTrue(detail["found"])
        self.assertEqual(detail["error_count"], 1)
        self.assertEqual(detail["duration_ms"], 10.0)  # 窗口 1000us~11000us
        slow = detail["slowest_spans"][0]
        self.assertEqual(slow["operation"], "SQL query")

    def test_unconfigured_returns_guidance(self):
        import asyncio
        out = asyncio.run(ops.log_query())
        self.assertFalse(out["configured"])
        self.assertIn("未配置", out["message"])

    def test_invalid_url_rejected(self):
        self.assertFalse(datasource_store._valid_url("http://evil.example.com"))
        self.assertTrue(datasource_store._valid_url("https://evil.example.com"))
        self.assertTrue(datasource_store._valid_url("http://192.168.1.10:3100"))


if __name__ == "__main__":
    unittest.main()
