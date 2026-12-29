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
        self.server.seen.append((payload["model"],self.headers.get("Authorization")))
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

        a.fill("#login-account","tester")
        a.fill("#login-password","test-workspace-2026")
        a.fill("#login-confirm","test-workspace-2026")
        a.click(".login-submit")
        a.wait_for_selector(".tiptap")
        mock.seen=[]
        pick=a.locator('.bar .pick-trigger').last
        for model in ['demo-A','demo-B']:
            pick.click()
            click("配置自定义模型")
            a.locator('.add-model input').nth(0).fill(f'http://127.0.0.1:{mock.server_port}/v1')
            a.locator('.add-model input').nth(1).fill('key-'+model)
            a.locator('.add-model input').nth(2).fill(model)
            click("测试连接")
            expect(a.locator('.add-model [role=status]')).to_contain_text("连接成功")
            click("保存并选用")
            expect(pick).to_contain_text(model)
        pick.click()
        a.screenshot(path="examples/model-picker.png")
        a.locator('.picker:popover-open button').filter(has_text="demo-A").click()
        expect(pick).to_contain_text("demo-A")
        a.fill('.tiptap','模拟请求')
        a.click('#send')
        expect(a.locator('article.assistant')).to_contain_text('return a + b')
        assert mock.seen==[(m,'Bearer key-'+m) for m in ['demo-A','demo-B','demo-A']], mock.seen
        assert 'key-demo' not in a.request.get(base+'/api').text()
        a.locator('nav button').first.click()
        a.get_by_title("选择分组").click()
        a.fill('[placeholder=搜索分组]',"测试关键词")
        expect(a.get_by_text("未找到匹配的分组")).to_be_visible()
        a.screenshot(path='examples/group-picker.png')
        a.keyboard.press("Escape")
        a.get_by_title("默认权限").click()
        toggle=a.get_by_role("switch",name="允许完全访问")
        expect(toggle).to_have_attribute("aria-checked","false")
        a.screenshot(path="examples/permission.png")
        toggle.click()
        expect(a.get_by_title("完全访问",exact=True)).to_be_visible()
        a.locator("nav button").first.click()
        expect(a.get_by_title("默认权限")).to_be_visible()
        a.set_viewport_size({'width':390,'height':844})
        a.reload()
        a.fill('.tiptap','保留草稿')
        a.get_by_title("默认权限").click()
        toggle.click()
        a.get_by_title("选择分组").click()
        a.get_by_text("新建分组",exact=True).click()
        a.get_by_label("分组名称").fill("生产巡检")
        a.screenshot(path="examples/create-group.png")
        a.get_by_text("创建并切换").click()
        expect(a.get_by_title("生产巡检",exact=True).first).to_be_visible()
        expect(a.get_by_title("默认权限")).to_be_visible()
        expect(a.locator(".tiptap")).to_have_text("保留草稿")
        a.locator("footer .pick-trigger").first.click()
        a.get_by_text("新建分组",exact=True).click()
        a.get_by_label("分组名称").fill("生产巡检")
        expect(a.get_by_text("创建并切换")).to_be_disabled()
        a.keyboard.press("Escape")
        a.reload()
        pick.click()
        a.screenshot(path="examples/model-mobile.png")
        click("配置自定义模型")
        a.locator('.add-model>button').first.click()
        expect(a.locator('.add-model>button')).to_have_count(1)
        assert not errors,errors
        print('PASS: model selection, isolated keys, groups, permissions, removal')
run()
