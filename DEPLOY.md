# opscopilot 1.2 Web 打包与部署

适用于 `workbench/opscopilot-1.2` 分支。前端由 Vite 编译到 dist，FastAPI 同时提供页面和 API。服务使用 SQLite、文件目录和进程内任务状态，请用单实例、单进程运行。此版本面向单用户，禁止直接暴露到公网。主分支的 Go 服务有独立的部署方式。

## 1. Linux 构建机

准备 Git、Bash、GNU tar、sha256sum、Node.js 24、npm 和 Python 3.12（含 venv）。首次安装需要访问 npm 和 PyPI。使用全新目录，避免开发环境中的密钥参与测试。

```bash
git clone --single-branch --branch workbench/opscopilot-1.2 https://github.com/hongroot/opscopilot.git
cd opscopilot
python3.12 -m venv .venv
source .venv/bin/activate
python -m pip install -r requirements.txt
bash package-web.sh
```

脚本要求工作区干净。从 HEAD 导出到临时目录，运行 npm ci、npm run build、npm test，输出 `releases/opscopilot-<提交号>.tar.gz` 和同名 .sha256 文件。将两者一起复制到部署机的空目录。压缩包包含网页、Python 源码、依赖清单、示例和文档，不含运行数据、真实 .env、虚拟环境或 node_modules。GitHub 自带的源码 ZIP 不含 dist。要直接运行源码，可在上面的虚拟环境中执行以下命令。

```bash
npm ci
npm run build
python -m uvicorn app:app --host 127.0.0.1 --port 3000 --workers 1
```

## 2. 部署预构建包

在 Linux 部署机使用专用普通用户。需要 Python 3.12 和 venv，无需 Node.js。以下命令在只存放一个版本包及校验文件的目录中执行。

```bash
set -e
sha256sum -c *.tar.gz.sha256
pkg=$(ls opscopilot-*.tar.gz)
base="$HOME/opscopilot"
release="$base/${pkg%.tar.gz}"
umask 077
mkdir -p "$base/data" "$base/config"
mkdir "$release"
tar -xzf "$pkg" -C "$release"
cd "$release"
python3.12 -m venv .venv
.venv/bin/python -m pip install -r requirements.txt
.venv/bin/python -m pip check
if [ ! -e "$base/config/runtime.env" ]; then
  .venv/bin/python -c 'from cryptography.fernet import Fernet; print("OPS_MASTER_KEY="+Fernet.generate_key().decode())' > "$base/config/runtime.env"
fi
ln -s "$base/config/runtime.env" .env
ln -sfn "$release" "$base/current"
export DATA_DIR="$base/data"
.venv/bin/python -m uvicorn app:app --host 127.0.0.1 --port 3000 --workers 1
```

已有部署请复用原主密钥，切勿重新生成。将 runtime.env 单独备份到密钥管理系统。丢失主密钥将无法解密 data/credentials.enc。建议把配置文件权限设为 600，数据目录设为 700。

## 3. 验收和模型配置

在部署机另开终端执行以下检查。页面应返回 200，会话接口应返回 JSON。

```bash
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3000/app
curl -fsS http://127.0.0.1:3000/api/session
```

远程访问可在个人电脑运行 `ssh -N -L 3000:127.0.0.1:3000 用户名@部署机`，再打开 http://127.0.0.1:3000/app 。首次启动请创建管理员账号，包内没有演示账号或密码。

1. 在模型中心选择 DeepSeek，填写 API Key 及供应商可用的模型 ID。测试通过后勾选「加密保存配置」，再点「启用配置」。只测试连接不会启用模型。重启后检查模型名称是否仍在。
2. 新建任务，输入 @ 选择专家，点击「故障诊断」和「＋ MCP 模拟证据」。确认样本和模型后发送，检查证据核对、关联分析和根因验证三步状态。模型调用可能计费。模拟证据不能作为生产结论。
3. 若显示「本地」，检查模型是否启用、主密钥是否正确、DATA_DIR 是否指向原目录。前端 404 时检查当前目录下是否有 dist/index.html。外部 MCP 服务和浏览器等可选依赖见 CONNECTORS.md、OPS.md。

## 4. 可选的 systemd 用户服务

先用 Ctrl+C 停止前台进程。以部署用户执行以下命令。

```bash
mkdir -p ~/.config/systemd/user
cat > ~/.config/systemd/user/opscopilot.service <<'UNIT'
[Unit]
Description=opscopilot Web
After=network.target

[Service]
WorkingDirectory=%h/opscopilot/current
Environment=DATA_DIR=%h/opscopilot/data
ExecStart=%h/opscopilot/current/.venv/bin/python -m uvicorn app:app --host 127.0.0.1 --port 3000 --workers 1
Restart=on-failure
UMask=0077

[Install]
WantedBy=default.target
UNIT
systemctl --user daemon-reload
systemctl --user enable --now opscopilot
systemctl --user status opscopilot
journalctl --user -u opscopilot -n 50
```

需要退出登录后持续运行时，由管理员为该用户启用 linger。服务会读取当前目录的 .env 软链接。

## 5. 升级和回滚

升级前等待任务结束，停止服务并备份整个数据目录。记录旧版本路径，妥善保管备份。

```bash
base="$HOME/opscopilot"
systemctl --user stop opscopilot
readlink -f "$base/current" > "$base/previous"
umask 077
tar -C "$base" -czf "$base/data-$(date +%Y%m%d-%H%M%S).tar.gz" data
```

用新版本重复第 2 节到切换 current 软链接为止，跳过前台启动，执行 `systemctl --user start opscopilot` 并重复验收。若需要回滚，确认旧程序兼容当前数据库后执行以下命令。若不兼容，先在停服状态下另存现有数据，再恢复升级前备份，注意升级后的新增记录需要单独迁移。

```bash
base="$HOME/opscopilot"
systemctl --user stop opscopilot
ln -sfn "$(cat "$base/previous")" "$base/current"
systemctl --user start opscopilot
```
