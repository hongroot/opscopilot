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

        a.fill("#login-account","tester")
        a.fill("#login-password","test-workspace-2026")
        a.fill("#login-confirm","test-workspace-2026")
        a.click(".login-submit")
        a.wait_for_selector(".tiptap")
        a.screenshot(path="examples/home.png")
        if a.locator(".assistant-row [aria-expanded]").get_attribute("aria-expanded") == "false":
            a.locator(".assistant-row [aria-expanded]").click()
        a.get_by_role("button",name="设置",exact=True).click()
        a.locator(".pref-index").get_by_text("运维总览", exact=True).click()
        click("模型中心")
        for field, v in zip(
            a.locator(".models input").all(),
            [
                "http://127.0.0.1:" + str(mock.server_port) + "/v1",
                "test-fast",
                "test-deep",
                "example",
            ],
        ):
            field.fill(v)
        click("测试连接")
        expect(a.get_by_role("status")).to_contain_text("测试通过")
        click("启用配置")
        expect(a.get_by_role("status")).to_contain_text("已启用")
        close()
        click("文件与成果")
        a.locator("input[type=file][multiple]").set_input_files(
            {
                "name": "calculator.py",
                "mimeType": "text/plain",
                "buffer": b"def add(a, b):\n    return a - b\n",
            }
        )
        a.locator(".library button").filter(has_text="calculator.py").click()
        a.locator(".filedesk input").fill("修正加法函数")
        click("模型修改")
        expect(a.locator(".changes .add")).to_contain_text("a + b")
        click("语法检查")
        expect(a.get_by_role("status")).to_contain_text("通过")
        a.screenshot(path="examples/review.png")
        if test_docker:
            a.locator("summary").click()
            a.get_by_label("测试断言").fill("assert add(2,3)==5")
            click("运行测试")
            expect(a.get_by_role("status")).to_contain_text("退出码 0", timeout=25000)
        click("保存为新版本")
        expect(a.locator(".filedesk strong")).to_contain_text("修订")
        close()
        click("新建任务")
        a.locator("input[type=file]").set_input_files("examples/销售样例.xlsx")
        a.wait_for_selector(".badges button")
        a.get_by_title("默认权限").click()
        a.get_by_role("switch",name="允许完全访问").click()
        a.locator(".tiptap").fill("分析销售数据并制作 PPT")
        a.click("#send")
        expect(a.locator(".assistant")).to_contain_text("720.00")
        with a.expect_download() as dl:
            a.locator(".assistant a.download").click()
        path = Path(tmp) / "download.pptx"
        dl.value.save_as(path)
        assert Presentation(path).slides[-1].shapes[-1].has_chart
        click("预览")
        expect(a.locator(".filedesk pre")).to_contain_text("销售额")
        close()
        a.reload()
        if a.locator(".assistant-row [aria-expanded]").get_attribute("aria-expanded") == "false":
            a.locator(".assistant-row [aria-expanded]").click()
        a.get_by_role("button",name="设置",exact=True).click()
        a.locator(".pref-index").get_by_text("运维总览", exact=True).click()
        click("执行中心")
        a.locator(".run-card>button").first.click()
        expect(a.locator(".timeline")).to_contain_text("文件已生成")
        a.screenshot(path="examples/history.png")
        click("载入为新任务")
        expect(a.locator(".tiptap")).to_contain_text("销售数据")
        click("新建任务")
        click("本地")
        click("快速 · test-fast")
        a.locator(".tiptap").fill("请按计划执行")
        a.get_by_title("添加上下文").click()
        click("计划")
        click("用模型重新规划")
        expect(a.get_by_label("步骤1")).to_have_value("核对输入")
        a.get_by_label("步骤2").fill("整理测试报告")
        click("按计划执行")
        expect(a.locator("article.assistant").last).to_contain_text(
            "第 2/2 步 · 整理测试报告"
        )
        a.set_viewport_size({"width": 390, "height": 844})
        a.reload()
        a.click("#open")
        if a.locator(".assistant-row [aria-expanded]").get_attribute("aria-expanded") == "false":
            a.locator(".assistant-row [aria-expanded]").click()
        a.get_by_role("button",name="设置",exact=True).click()
        a.locator(".pref-index").get_by_text("运维总览", exact=True).click()
        a.locator(".ops-links").get_by_text("文件与成果", exact=True).click()
        a.locator(".library button").filter(has_text="销售样例").click()
        expect(a.locator(".sheet")).to_contain_text("销售额")
        assert a.evaluate("document.body.scrollWidth") == 390
        a.screenshot(path="examples/sheet-mobile.png")
        assert not errors, errors
        print(
            "PASS: model, code, versions, slides, preview, history, mobile. Docker:",
            test_docker,
        )


if __name__ == "__main__":
    run()
