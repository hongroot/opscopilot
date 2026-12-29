import os
from pathlib import Path
import socket
import subprocess
import sys
import time
import urllib.request
import webbrowser

os.chdir(Path(__file__).resolve().parent)
for port in (3000, 8765, 0):
    with socket.socket() as sock:
        try:
            sock.bind(("127.0.0.1", port))
        except OSError:
            continue
        port = sock.getsockname()[1]
        break
else:
    sys.exit("无法绑定本机端口")
url = f"http://127.0.0.1:{port}/app"
print("正在启动 opscopilot，请保持窗口打开。", url, flush=True)
client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
with subprocess.Popen([sys.executable, "start.py"], env=dict(os.environ, OPSCOPILOT_LOCAL_PORT=str(port))) as process:
    try:
        while process.poll() is None:
            try:
                with client.open(url, timeout=1) as response:
                    if b"<title>opscopilot" in response.read(2048):
                        print("服务已启动", url, flush=True)
                        webbrowser.open(url)
                        break
            except OSError:
                pass
            time.sleep(.5)
        sys.exit(process.wait())
    except KeyboardInterrupt:
        if process.poll() is None:
            process.terminate()
