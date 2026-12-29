"""Start an isolated server, exercise UI workflows and save screenshots."""

import os, sys, shutil, subprocess, tempfile, time, socket, threading, json
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from playwright.sync_api import sync_playwright, expect
from pptx import Presentation
from contextlib import ExitStack


class MockModel(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        payload = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        answer = "OK"
        if len(payload["messages"]) > 1:
            answer = "def add(a, b):\n    return a + b\n"
        if "分解为" in payload["messages"][0]["content"]:
            answer = '["核对输入","汇总结论"]'
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        self.wfile.write(
            (
                "data: "
                + json.dumps({"choices": [{"delta": {"content": answer}}]})
                + "\n\ndata: [DONE]\n\n"
            ).encode()
        )


def run():
    with ExitStack() as stack:
        tmp = stack.enter_context(tempfile.TemporaryDirectory())
        mock = stack.enter_context(HTTPServer(("127.0.0.1", 0), MockModel))
        threading.Thread(target=mock.serve_forever, daemon=True).start()
        stack.callback(mock.shutdown)
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            port = sock.getsockname()[1]
        test_docker = os.getenv("TEST_DOCKER") == "1"
        env = dict(
            os.environ,
            DATA_DIR=tmp,
            SANDBOX=str(int(test_docker)),
            MODEL="",
            FAST_MODEL="",
            DEEP_MODEL="",
            MODEL_KEY="",
            MCP_SERVERS="{}",
            REPORT_WEBHOOK="",
        )
        proc = subprocess.Popen(
            [
                sys.executable,
                "-m",
                "uvicorn",
                "app:app",
                "--port",
                str(port),
                "--log-level",
                "error",
            ],
            env=env,
        )
        stack.callback(proc.wait, 10)
        stack.callback(proc.terminate)
        for n in range(100):
            try:
                socket.create_connection(("127.0.0.1", port), timeout=0.2).close()
                break
            except OSError:
                time.sleep(0.15)
        pw = stack.enter_context(sync_playwright())
        b = pw.chromium.launch(executable_path=shutil.which("chromium"))
        base = "http://127.0.0.1:" + str(port)
        a = b.new_page(viewport={"width": 1440, "height": 940})
        a.set_default_timeout(9000)
        errors = []
        a.on("pageerror", lambda e: errors.append(str(e)))
        a.on("dialog", lambda d: d.accept())
        a.goto(base)
        click = lambda label: a.get_by_text(label, exact=True).first.click()

        def close():
            a.locator("dialog b button[title=关闭]").click()

        assert a.request.get(base+'/api').status==401
        a.wait_for_selector('#login-account')
        a.screenshot(path='examples/setup.png')
        a.fill('#login-account','ops-admin')
        for field in ['#login-password','#login-confirm']:
            a.fill(field,'sample-only-2026')
        a.click('.login-submit')
        a.wait_for_selector('.tiptap')
        click("专家·技能·连接器")
        a.locator(".market-top").get_by_text("连接器",exact=True).click()
        a.wait_for_selector(".dcards")
        a.wait_for_selector("text=98% 连接占用")
        a.screenshot(path="examples/centers.png")
        click("Observability Hub")
        a.get_by_text('DB pool timeout',exact=True).first.wait_for()
        click("预发")
        a.get_by_text('HTTP 200',exact=True).first.wait_for()
        click("生产")
        a.get_by_text('DB pool timeout',exact=True).first.wait_for()
        a.screenshot(path="examples/trace-demo.png")
        a.locator('.tracedemo').screenshot(path='examples/trace-timeout.png')
        a.locator('.tracedemo button').filter(has_text='trace-480').click()
        a.locator('.sqlbox').first.wait_for()
        a.locator('.tracedemo').screenshot(path='examples/trace-sql.png')
        a.locator('.sqlbox button').first.click()
        assert a.locator('.termlog div').count()==1
        click("Observability Hub")
        a.screenshot(path="examples/mcp-market.png")
        a.locator(".dcards").get_by_text("Jenkins",exact=True).click()
        a.wait_for_selector("input[name=url]")
        a.locator(".directory").get_by_text("连接器市场",exact=True).click()
        click("多云资源关联")
        click("新增关联")
        form=a.locator(".topo form")
        for index,value in enumerate(["prod","orders.example.com","retail","cn-east","prod-01","orders","checkout"]):
            form.locator(".grid input").nth(index).fill(value)
        form.get_by_text("添加依赖").click()
        form.get_by_label("实例名称").fill("db-01")
        click("保存关联")
        click("orders.example.com")
        a.wait_for_selector("text=MySQL · db-01")
        click("编辑")
        form.locator(".grid input").first.fill("staging")
        click("保存关联")
        a.locator(".topo i").get_by_text("staging",exact=True).first.wait_for()
        assert not errors,errors
        print("PASS topology UI")
run()
