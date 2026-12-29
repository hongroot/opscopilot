# opscopilot连接器

从「更多 → 连接器」或「专家 · 技能 · 连接器 → MCP 连接器」进入。点选工具，填写参数，检查弹出的执行目标和参数后再批准。无需模型，直接执行的结果显示在面板里。工具的“已启用”代表配置已加载，实际连通性要执行后才能确认。未配置数据库、浏览器时提供隔离样例。可在云桌面内使用 http://127.0.0.1:3000/ 访问当前工作区的运行版本。

## 本机设置

复制 .env.example 为 .env，只启用所需的配置并重启后端。系统环境变量优先。不要提交 .env 或将凭据粘贴进聊天、工具参数或截图中。默认仅在本机运行，连接器不是多用户授权系统。不要将端口直接开放到公网。手动工具独立于对话输入框的权限选项，调用前单独确认。对话中调用需配置模型并选择「需确认」，同意后执行结果会回传模型。执行历史不保证能撤销操作。定时任务不能触发这些交互工具。

| 工具 | 设置与操作 |
| --- | --- |
| 本地计算 | 输入数值数组，例如 [120,360,240]，得到数量、总和和均值。 |
| Docker Python | 安装 Docker 并运行 docker pull python:3.12-alpine 后设置 SANDBOX=1。容器无网络，无宿主目录挂载，执行上限 12 秒。只运行自己审核的代码。 |
| GitHub | GITHUB_REPO 填 owner/repository，私有仓库另设只读 GITHUB_TOKEN。请求最新 20 条开放记录，过滤掉 PR。 |
| 飞书 | FEISHU_WEBHOOK 填群机器人地址，FEISHU_LABEL 填群名以便确认。仅支持普通文本机器人。 |
| 企业微信 | WECOM_WEBHOOK 填群机器人地址，WECOM_LABEL 填群名。批准后真实发送。 |
| 自定义 MCP | MCP_SERVERS 填 JSON，格式见 .env.example。只支持可信的 Streamable HTTP 服务。点击获取工具，检查参数结构并填 JSON，批准后执行。只显示文本结果。内置适配器无需另起 MCP。 |
| 数据库 | DATABASE_URL 支持 sqlite:////绝对路径、postgresql://用户:密码@主机/数据库 或 mysql://用户:密码@主机/数据库。连接串中的特殊字符需 URL 编码。必须设置 DB_TABLES，以英文逗号分隔允许的表名。使用只读账号。留空表名查看已授权表，填表名读取列与记录，筛选列与值执行精确匹配，每次最多 100 行。不接受任意 SQL。 |
| 浏览器自动化 | 安装 Chromium，或在虚拟环境执行 python -m playwright install chromium。可设置 CHROMIUM_PATH。BROWSER_SITE 指定可信站点根地址。使用独立 Chromium 会话，输入站内路径和 CSS 选择器，依次填写、点击、读取。仅允许同源 GET/HEAD，不跟随重定向，不连接 WebSocket。不沿用已有登录态，不能完成需要第三方资源或 POST 的流程。仅适用于自己的测试页面。 |
| Kubernetes | 配置 KUBE_API、KUBE_TOKEN、KUBE_NAMESPACE，私有 CA 另填 KUBE_CA。默认仅查询本命名空间的 Pods、Services 和 Deployments，每类最多 100 个。使用专用最小权限服务账号，读取需 list。写操作还需 KUBE_WRITE=1 和 KUBE_DEPLOYMENTS 白名单，逗号分隔。只给指定资源的 deployments/scale 和 deployments 授予所需 patch 权限。副本数范围 1 到 KUBE_MAX_REPLICAS，默认上限 5。滚动重启会修改 Pod 模板时间戳。提交成功后需再查状态确认就绪。 |

## 验证

在已安装 requirements.txt 的环境运行 python -m unittest test_app test_hub。测试使用隔离数据、模拟网络响应和替身集群，不发送真实消息。可另用工作台内置示例验证浏览器操作和查询。要把内置适配器单独提供给其他 MCP 客户端，执行 python connectors.py，只监听本机 8788。配置真实服务后需设置不少于 24 字符的 CONNECTOR_TOKEN，并在调用端配置对应 Bearer 令牌。不要将当前服务接回自身造成重复工具。

## 消息通知 MCP

在「专家·技能·连接器 → 连接器」选择通道并核对发送预览。智能体仅在「需确认」权限下获得这些内置工具。外部直接调用独立 MCP 服务的客户端应自行执行审批，务必限制 CONNECTOR_TOKEN 的访问范围。下列通道只发送纯文本，不接收指令或邮件。定时任务的 REPORT_WEBHOOK 仍独立配置。

| 通道 | MCP 工具 | 服务端配置 |
|---|---|---|
| 钉钉 | dingtalk_post(text) | DINGTALK_WEBHOOK、DINGTALK_LABEL，机器人开启加签时设置 DINGTALK_SECRET |
| 飞书 | feishu_post(text) | FEISHU_WEBHOOK、FEISHU_LABEL，机器人开启签名校验时设置 FEISHU_SECRET |
| 企业微信 | wecom_post(text) | WECOM_WEBHOOK、WECOM_LABEL |
| 邮箱 | email_send(subject, text) | SMTP_HOST、SMTP_USER、SMTP_PASSWORD、SMTP_FROM、SMTP_TO，建议设置 SMTP_LABEL |

各群使用 HTTPS 机器人地址。标签填写易识别的项目、环境与接收组。每种渠道当前绑定一个固定目标，多个收件地址在 SMTP_TO 中用英文逗号分隔，最多 30 个。使用邮箱服务的 SMTP 授权码。SMTP_SECURITY 默认 ssl，端口默认 465。使用 starttls 时指定 587 或由服务端提供的端口。证书验证始终开启。

配置可通过服务端环境变量注入，或在已设置独立 OPS_MASTER_KEY 的环境执行 python vault.py SMTP_PASSWORD 等命令交互式录入。切勿把 Webhook、授权码写入对话。保存后重启应用及独立 MCP 进程。已启用仅代表配置存在，实际发送前请核对收件范围。超时应先核对送达情况再决定是否重试。

## 连接器市场与实例

打开「专家·技能·连接器 → 连接器 → 连接器市场」。卡片是服务类型，已配置筛选按当前项目列出保存的实例和已启用的全局内置工具。钉钉、飞书、企业微信、邮箱可直接选择卡片里的内置配置入口。

已有远程服务时，选择项目和服务类型，填写实例名称、环境、Streamable HTTP MCP URL，按需选择已有域名资源。仅支持 HTTPS 和本机回环 HTTP。请勿填写数据库连接串、云控制台地址或普通 REST API。带令牌保存前需要在服务端设置 OPS_MASTER_KEY。先测试连接再保存。进入实例点击「检测并查看工具」，选择具体工具，按其 JSON Schema 填参，确认后调用。

新建的实例仅供管理员手动调用，不自动加入通用智能体工具列表。项目与环境是管理标签，真实资源权限由目标 MCP 服务端账号约束。绑定的域名或集群关联改变后，原实例会拒绝调用，需要重新绑定。原有服务端 MCP_SERVERS 配置仍在「内置与自定义工具」页签中。
