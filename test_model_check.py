import httpx, unittest, os
from unittest.mock import patch
from test_app import app
from fastapi.testclient import TestClient
import providers

class ModelCheck(unittest.TestCase):
    def test_safe_diagnostics(self):
        client=TestClient(app.app,headers={"x-studio":"1"})
        action="setup" if client.get("/api/session").json()["setup"] else "login"
        assert client.post("/api/session/"+action,json={"account":"tester","password":"test-workspace-2026"}).is_success
        profile=dict(base="https://api.openai.com/v1",key=" Bearer sample-only ",fast="gpt-4.1-mini")
        real=httpx.AsyncClient
        for status,code,expected in [(429,"insufficient_quota","额度不足"),(429,"rate_limit_exceeded","速率"),(401,"invalid_api_key","密钥"),(404,"model_not_found","模型不存在"),(403,"","访问被拒绝"),(200,"","tested")]:
            def reply(req):
                assert req.headers["authorization"]=="Bearer sample-only"
                if status==200:
                    return httpx.Response(200,text='data: {"choices":[{"delta":{"content":"OK"}}]}\n\ndata: [DONE]\n')
                return httpx.Response(status,json=dict(error=dict(code=code,message="secret-should-not-appear")))
            with patch.object(httpx,"AsyncClient",lambda **kw:real(transport=httpx.MockTransport(reply),**kw)):
                r=client.post("/api/provider/check",json=profile)
                self.assertIn(expected,r.text)
                self.assertNotIn("secret",r.text)
                self.assertEqual(r.status_code,200 if status==200 else 502)
        with patch.object(providers,"active",None),patch.dict(os.environ,OPENAI_API_KEY=""):
            assert client.post("/api/provider/check",json=dict(profile,key="")).status_code==400

    def test_429_details(self):
        from model_errors import explain_429
        for error,headers,hint in [
            ({"code":"other","type":"insufficient_quota"},{}, "额度不足"),
            ({"message":"You exceeded your current quota. secret"},{}, "额度不足"),
            ({},{"retry-after":"30"},"30 秒"),
            ({},{"x-ratelimit-remaining-tokens":"0","x-ratelimit-reset-tokens":"5s"},"5s"),
            ({},{"x-request-id":"req_abcdef1234"},"req_abcdef1234"),
            ({"message":"secret"},{"retry-after":"secret"},"未明确")]:
            result=explain_429(httpx.Response(429,json={"error":error},headers=headers))
            self.assertIn(hint,result)
            self.assertNotIn("secret",result)

    def test_deepseek_400(self):
        client=TestClient(app.app,headers={"x-studio":"1"})
        action="setup" if client.get("/api/session").json()["setup"] else "login"
        assert client.post("/api/session/"+action,json={"account":"tester","password":"test-workspace-2026"}).is_success
        real=httpx.AsyncClient
        def reply(req):
            if req.method=="GET":
                assert str(req.url)=="https://api.deepseek.com/models"
                return httpx.Response(200,json={"data":[{"id":"deepseek-flash"}]})
            import json
            assert json.loads(req.content)==dict(model="deepseek-flash",stream=True,messages=[dict(role="user",content="Reply with OK only.")])
            return httpx.Response(400,json={"error":{"message":"sensitive","param":"stream"}})
        with patch.object(httpx,"AsyncClient",lambda **kw:real(transport=httpx.MockTransport(reply),**kw)):
            r=client.post("/api/provider/check",json=dict(base="https://api.deepseek.com/v1",key="mock",fast="deepseek-v4-flash"))
            assert "stream" in r.text and "模型列表" in r.text and "sensitive" not in r.text,r.text
