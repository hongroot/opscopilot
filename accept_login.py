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
        a.click('[popovertarget=account-menu]')
        a.screenshot(path='examples/account.png')
        click("退出登录")
        a.wait_for_selector('#login-account')
        assert a.request.get(base+'/api').status==401
        assert a.locator('#login-confirm').count()==0
        a.screenshot(path='examples/login.png')
        a.set_viewport_size({'width':390,'height':844})
        a.screenshot(path='examples/login-mobile.png')
        a.fill('#login-account','ops-admin')
        a.fill('#login-password','bad-password')
        a.click('.login-submit')
        expect(a.get_by_role("alert")).to_contain_text("不正确")
        a.fill('#login-password','sample-only-2026')
        a.check('.login-remember input')
        a.click('.login-submit')
        a.wait_for_selector('.tiptap')
        a.reload()
        a.wait_for_selector('.tiptap')
        assert not errors,errors
        print('PASS: setup, logout, API guard, password, login, reload')
run()
