import json, os, runpy, unittest
from unittest.mock import patch
import httpx
import notify_channels as channels

class Notifications(unittest.IsolatedAsyncioTestCase):
    async def test_mcp_messages(self):
        sent=[]
        def receive(req):
            sent.append((req.url, json.loads(req.content)))
            return httpx.Response(200,json={"code":0} if req.url.path=="/f" else {"errcode":0})
        factory=httpx.AsyncClient
        with patch.dict(os.environ,DINGTALK_WEBHOOK="https://test.invalid/d?access_token=test",DINGTALK_SECRET="sample",FEISHU_WEBHOOK="https://test.invalid/f",FEISHU_SECRET="sample",WECOM_WEBHOOK="https://test.invalid/w"),patch.object(httpx,"AsyncClient",lambda **kw:factory(transport=httpx.MockTransport(receive),**kw)):
            tools=runpy.run_path("connectors.py")["mcp"]
            for k in ["dingtalk_post","feishu_post","wecom_post"]:
                result=await tools.call_tool(k,{"text":"告警解除"})
                self.assertIn("已提交",str(result))
            self.assertEqual(sent[0][0].params["access_token"],"test")
            self.assertTrue(sent[0][0].params["sign"])
            self.assertTrue(sent[1][1]["sign"])
            self.assertEqual(sent[2][1]["text"]["content"],"告警解除")
            await tools.call_tool("wecom_post",{"text":"长"*1000})
            self.assertEqual(len(sent),3)

    async def test_mail(self):
        with patch.dict(os.environ,SMTP_HOST="test.invalid",SMTP_USER="account",SMTP_PASSWORD="sample",SMTP_FROM="ops@example.com",SMTP_TO="a@example.com,b@example.com",SMTP_SECURITY="ssl",SMTP_PORT="465"),patch("smtplib.SMTP_SSL") as smtp,patch("smtplib.SMTP") as plain:
            tools=runpy.run_path("connectors.py")["mcp"]
            tool=next(x for x in await tools.list_tools() if x.name=="email_send")
            self.assertEqual(set(tool.inputSchema["properties"]),{"subject","text"})
            args={"subject":"故障日报","text":"已恢复"}
            for mode,client in [("ssl",smtp),("starttls",plain)]:
                os.environ["SMTP_SECURITY"]=mode
                conn=client.return_value
                conn.send_message.return_value={}
                result=await tools.call_tool("email_send",args)
                self.assertIn("已提交",str(result))
                self.assertEqual(conn.send_message.call_args.kwargs["to_addrs"],["a@example.com","b@example.com"])
                self.assertNotIn("example.com",str(conn.send_message.call_args.args[0]["To"]))
            plain.return_value.starttls.assert_called_once()
            self.assertIn("未发送",await channels.mail("hello\r\nBcc: someone@example.com","bad"))
            self.assertEqual(plain.call_count,1)
