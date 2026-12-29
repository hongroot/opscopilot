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
        a.goto(base + "/app")
        click = lambda label: a.get_by_text(label, exact=True).first.click()

        def close():
            a.locator("dialog b button[title=关闭]").click()

        a.fill("#login-account","tester")
        a.fill("#login-password","test-workspace-2026")
        a.fill("#login-confirm","test-workspace-2026")
        a.click(".login-submit")
        a.wait_for_selector(".tiptap")
        a.screenshot(path="examples/ops-home.png")
        if a.locator(".assistant-row [aria-expanded]").get_attribute("aria-expanded") == "false":
            a.locator(".assistant-row [aria-expanded]").click()
        a.get_by_role("button",name="设置",exact=True).click()
        a.locator(".pref-index").get_by_text("运维总览", exact=True).click()
        a.locator("main input[type=file]").set_input_files("examples/ops.json")
        expect(a.locator(".okpis strong").first).to_have_text("3")
        a.screenshot(path="examples/ops-dashboard.png", full_page=True)
        a.get_by_label("静默 HighLatency").select_option("60")
        expect(a.locator(".okpis strong").first).to_have_text("2")
        click("告警与链路")
        click("可观测链路")
        click("trace-482 ↗")
        expect(a.locator("table")).to_contain_text("Lock wait timeout")
        click("FinOps")
        a.locator("main input[type=file]").set_input_files("examples/bill.json")
        expect(a.locator(".ocard h2")).to_have_text("11890.25 CNY")
        a.screenshot(path="examples/ops-cost.png")
        click("知识库")
        a.locator("input[name=name]").fill("支付服务")
        a.locator("textarea[name=body]").fill("结账系统调用订单数据库")
        click("保存到项目")
        a.get_by_text("支付服务", exact=True).wait_for()
        a.locator(".ops input[placeholder*=搜索]").fill("结账")
        click("搜索")
        a.get_by_text("引用并提问 ↗", exact=True).wait_for()
        a.locator("nav").get_by_text("新建任务", exact=True).click()
        a.locator(".tiptap").fill("部署 checkout 到 staging")
        a.click("#send")
        click("生成变更单")
        expect(a.locator(".ops pre")).to_contain_text("Argo CD")
        expect(a.get_by_text("批准并执行")).to_be_disabled()
        a.locator("nav").get_by_text("新建任务", exact=True).click()
        a.locator(".tiptap").fill("分析 checkout 告警")
        a.click("#send")
        expect(a.locator("article.assistant")).to_contain_text("锁竞争")
        a.get_by_title("管理当前任务").click()
        a.get_by_label("任务名称").fill("排查报告")
        click("重命名")
        expect(a.locator(".threadbar")).to_contain_text("排查报告")
        a.get_by_title("管理当前任务").click()
        click("置顶任务")
        a.get_by_title("从此处分支").last.click()
        expect(a.locator(".threadbar")).to_contain_text("分支")
        a.get_by_title("管理当前任务").click()
        click("归档任务")
        a.get_by_title("切换归档任务").click()
        expect(a.locator(".taskitem").first).to_contain_text("分支")
        a.set_viewport_size({"width": 390, "height": 844})
        a.reload()
        a.click("#open")
        if a.locator(".assistant-row [aria-expanded]").get_attribute("aria-expanded") == "false":
            a.locator(".assistant-row [aria-expanded]").click()
        a.get_by_role("button",name="设置",exact=True).click()
        a.locator(".pref-index").get_by_text("运维总览", exact=True).click()
        a.wait_for_selector(".okpis")
        a.screenshot(path="examples/ops-mobile.png")
        assert a.evaluate("document.body.scrollWidth") == 390
        assert not errors, errors
        print(
            "PASS: incident, mute, traces, FinOps, RAG, deployment preview, local assistant, task actions, mobile"
        )


if __name__ == "__main__":
    run()
