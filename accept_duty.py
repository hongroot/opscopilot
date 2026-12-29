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
        click("团队值班台")
        click("成员管理")
        a.fill('.duty [name=account]','oncall')
        a.fill('.duty [name=password]','example-only-2026')
        click("添加成员")
        a.wait_for_selector('footer')
        m=b.new_page()
        m.on('pageerror',lambda e:print(e,flush=True))
        m.set_default_timeout(7000)
        m.goto(base)
        m.fill('#login-account','oncall')
        m.fill('#login-password','example-only-2026')
        m.click('.login-submit')
        m.wait_for_selector('.duty')
        for path in ('','/members'):
            assert m.request.get(base+'/api'+path).status in (401,403)
        m.fill('textarea','checkout · 服务异常')
        from PIL import Image,ImageDraw,ImageFont
        shot=Image.new("RGB",(760,120),"white")
        ImageDraw.Draw(shot).text((24,22),"Error: CrashLoopBackOff",font=ImageFont.truetype("DejaVuSans.ttf",42),fill="black")
        path=Path(tmp)/"error.png"
        shot.save(path)
        m.set_input_files("input[type=file]",path)
        m.wait_for_selector('button img')
        m.get_by_text('分析并共享').click()
        m.wait_for_selector('.finding, [role=alert]',timeout=25000)
        assert '容器日志' in m.inner_text('.finding')
        m.get_by_text('认领',exact=True).click()
        m.wait_for_selector('text=负责人')
        m.fill('[name=note]','探针已修复')
        url=base+'/api/duty/1'
        headers={'x-studio':'1'}
        assert m.request.post(url,headers=headers,data=dict(action="验证通过",note="skip")).status==409
        m.get_by_text('提交验证',exact=True).click()
        m.wait_for_selector('.verify')
        assert a.request.post(url,headers=headers,data=dict(action="验证通过",note="skip")).status==403
        m.fill('[name=note]','仍有重启')
        m.get_by_text('验证失败',exact=True).click()
        m.wait_for_selector('.verify',state='detached')
        m.fill('[name=note]','调整探针延迟')
        m.get_by_text('提交验证',exact=True).click()
        m.wait_for_selector('.verify')
        m.fill('[name=note]','连续十分钟无重启')
        m.get_by_text('验证通过',exact=True).click()
        m.wait_for_selector('text=暂无处理中事件')
        a.click('[aria-label=刷新]')
        click("已解决")
        a.wait_for_selector('text=探针已修复')
        a.fill("[type=search]","unknown-test-id")
        a.wait_for_selector("text=未找到匹配事件")
        a.fill("[type=search]","调整探针延迟")
        click("查看复盘报告")
        with a.expect_download() as download:
            click("下载复盘")
        report=download.value.path().read_text()
        assert all(v in report for v in ['仍有重启','调整探针延迟','连续十分钟无重启'])
        click("成员管理")
        click("移除")
        a.wait_for_selector('footer',state='detached')
        assert m.request.get(base+'/api/duty').status==401
        print('PASS: team access, image, assignment, resolution, revocation')
run()
