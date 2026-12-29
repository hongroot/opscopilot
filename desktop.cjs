const { app, BrowserWindow, dialog } = require("electron");
const { spawn } = require("node:child_process");
const path = require("node:path");
const net = require("node:net");
let proc, win;
app
  .whenReady()
  .then(async () => {
    const server = net.createServer();
    await new Promise((res) => server.listen(0, "127.0.0.1", res));
    const port = server.address().port;
    server.close();
    const url = "http://127.0.0.1:" + port;
    proc = spawn(
      process.env.PYTHON ||
        (process.platform === "win32" ? "python" : "python3"),
      ["-m", "uvicorn", "app:app", "--port", String(port)],
      {
        cwd: __dirname,
        env: {
          ...process.env,
          DATA_DIR:
            process.env.DATA_DIR || path.join(app.getPath("userData"), "data"),
        },
        stdio: "inherit",
      },
    );
    proc.on("error", (e) => {
      dialog.showErrorBox("Python", e.message);
      app.quit();
    });
    for (let i = 0; i < 80; i++) {
      try {
        let r = await fetch(url + "/api/session");
        if (r.ok) break;
      } catch {}
      await new Promise((r) => setTimeout(r, 250));
      if (i === 79) throw Error("后端启动失败，请检查 Python 依赖");
    }
    win = new BrowserWindow({
      width: 1440,
      height: 900,
      autoHideMenuBar: true,
      webPreferences: {
        sandbox: true,
        contextIsolation: true,
        nodeIntegration: false,
      },
    });
    win.webContents.setWindowOpenHandler(() => ({ action: "deny" }));
    win.webContents.on("will-navigate", (e, u) => {
      if (new URL(u).origin !== url) e.preventDefault();
    });
    win.webContents.session.setPermissionRequestHandler((_, perm, cb) =>
      cb(false),
    );
    await win.loadURL(url);
    if (process.env.STUDIO_SMOKE) {
      console.log(await win.webContents.executeJavaScript("document.title"));
      app.quit();
    }
  })
  .catch((e) => {
    dialog.showErrorBox("启动失败", String(e));
    app.quit();
  });
app.on("window-all-closed", () => app.quit());
app.on("before-quit", () => proc?.kill());
