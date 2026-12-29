# opscopilot 1.2 运维与交付指南

## 打开工作台

在解压目录运行 python start.py，打开 http://127.0.0.1:8765/app 。首次启动安装 Python 依赖。已运行的云工作区在云桌面内打开 http://127.0.0.1:3000/app 。回环地址只指运行应用的那台电脑。前端和 API 同源，按个人单用户场景设计。不要将服务公开到互联网，暂不具备企业级身份认证、分租户权限或审批人分离。

## 工作台验收

1. 新建一个测试空间或项目。运维总览导入 examples/ops.json。此操作会替换该项目的监控快照并清空本地静默规则。页面初始不填充业务数据。示例数据包含三个告警，五项服务中的两项没有异常信号，健康度为 40%。此口径不是可用率或 SLO。
2. 在 HighLatency 行选择静默 60 分钟，活跃计数变成 2。静默按项目内告警名和服务名组合生效，可解除。它只影响当前工作台，不向 Alertmanager 写入静默，也不改变健康度。进入告警与链路，打开可观测链路，点击 trace-482 可下钻到关联日志。
3. 在新任务输入“分析 checkout 告警”。本地根据错误日志、异常跨度、同一 Trace 和服务名列出证据与待验证假设。点击助理选专家，或使用 Ops Agent 按关键词路由。七类专家共享同一模型，分别使用不同的角色指令。没有训练独立模型。没有模型时使用规则和检索，不会凭空生成处置结论。
4. 在知识库登记资源、责任方、依赖或运行手册，资料库上传文档或添加记忆。搜索结果可引用。RAG 使用项目内 TF-IDF，模型短期记忆采用最近十条消息，长期记忆为显式保存的项目条目。对话回复可保存前 800 字为记忆。原始文件、项目资料及任务历史为本机存储，切勿作为密码库使用。
5. FinOps 导入 examples/bill.json。使用 month、cloud、resource、team、currency、amount 标准字段。金额最多两位小数。以整数分计算，团队名为“共享”的行按 weights 权重和最大余数法分配。负数退款保留符号。空权重保留原共享行。按月份和币种分别查看，不换汇。示例 CNY 11890.25 和 USD 456.99 分开核算。重新导入会替换整个项目账本。当前为统一 JSON 导入，不直接拉取云厂商账单。
6. 输入“部署 checkout 到 staging”或“创建 redis cache 到 staging”。工作台只打开部署与编排页。生成变更单后核对命名空间、资源和动作。审批有效期五分钟，单次使用；同一项目只保留最新待审批单。测试环境默认禁止真实提交。
7. 项目会话可在消息处分支、复制、编辑重发、保存记忆。重新生成会将原输入带到分支，需要再次发送，防止工具调用自动重放。历史任务支持置顶、归档、重命名、导出 Markdown。更多 → 我的草稿可在当前浏览器标签页手动保存最近 15 条输入。精简侧栏和快捷键同样在更多中。

## 安全接入

- 复制 .env.example 为 .env，只填非敏感配置。密钥从独立的系统秘密管理器注入，或在后端使用的同一 Python 虚拟环境设置 OPS_MASTER_KEY 后调用 python vault.py ARGO_TOKEN。程序隐藏输入。python vault.py ARGO_TOKEN --delete 清除。服务启动前要准备好同一 DATA_DIR 和主密钥。用 python -c "from cryptography.fernet import Fernet;print(Fernet.generate_key().decode())" 在安全终端生成一次主密钥，将它单独托管，勿放入源码或数据包。
- 密文保存在 DATA_DIR/credentials.enc，Fernet 提供认证加密。启动时读取，已有进程环境变量优先。模型中心默认使用进程内存，只有主密钥可用时才可显式勾选加密持久化。恢复默认仅移除模型配置。密钥库不自动加密已存在的 .env、文档、告警、日志、命令输出和账本。丢失主密钥将无法解密。请单独备份。只有可信管理员可操作部署环境。
- 新增运维服务地址只由服务器配置。Alertmanager、Loki、Jaeger、Elasticsearch、RocketMQ Dashboard、Argo CD、Dify 使用 HTTPS，前缀对应 ALERTMANAGER、LOKI、JAEGER、ES、ROCKETMQ、ARGO、DIFY，分别配置前缀加 _URL 和可选 _TOKEN。不要在 URL 放凭据。采集以手动触发为准；第一次采集会替换已导入样例，后续采集只更新对应数据源。页面刷新仅重读已有数据。
- 告警使用 Alertmanager v2。Loki 需要 LOKI_QUERY，取最近一小时最多 300 条。Jaeger 需要 JAEGER_SERVICE，读取至多 20 条 Trace。日志中的 trace_id、traceId 字段用于关联。接入前应由采集端脱敏。
- K8s 复用 KUBE_API、KUBE_CA、KUBE_TOKEN 和 KUBE_NAMESPACE，读取 Pod、Service 和 Deployment。已有连接器的扩缩容、重启另受 KUBE_WRITE 和 KUBE_DEPLOYMENTS 限制。详见 CONNECTORS.md。
- MySQL 使用 MYSQL_URL，格式 mysql+pymysql://用户:密码@主机/数据库，需最小只读账号及 performance_schema 摘要访问权。Redis 使用 REDIS_URL，优先 rediss://，仅需 INFO 和 SLOWLOG GET。ES 使用 _cluster/health 和 _cat/thread_pool。RocketMQ 使用 Dashboard 的 /cluster/list.query；接口随发行版而变。当前中间件管理范围为只读检查、慢查询摘要、日志联查和申请创建。未开放任意写入、删除或执行命令。

## 变更控制

仅在确认授权的测试环境按需开启 OPS_APPLY=1。运行前需复核实际后端和目标环境。审批操作由当前单用户确认，最近 100 条提交保留在项目内，不能替代企业审计。

- Argo CD 配置 ARGO_APPS 白名单、ARGO_DESTINATION 和 KUBE_NAMESPACE。审批提交时检查实际应用目标和命名空间，取当时同步状态中的 40 位 Git SHA，调用 sync，禁止 prune。不是在预览时锁定版本。同步成功提交后需在 K8s 和 Argo CD 再核对健康状态。当前不含自动回滚。
- Dify 配置 DIFY_URL 为包含 /v1 的 API 根地址，DIFY_TOKEN 为已发布工作流密钥，DIFY_COMPONENTS 允许 mysql、redis、elasticsearch、rocketmq 的子集。examples/dify-middleware.yml 为 DSL 0.3.0 模板，需在目标 Dify 版本导入校验。工作流先验证输入（模板只允许 staging），再调用企业资源网关。占位地址 provision.example.invalid 必须替换，并在 Dify 凭据管理中配置网关鉴权。网关须对组件、名称和命名空间二次授权，按 request_id 幂等处理，并实现实际资源申请。HTTP 200、201、202 仅代表受理。此项目未内置云厂商资源网关。超时先对照工作流运行 ID 与集群状态，避免重复提交。

## Craft Anything 与参考边界

云端已安装 Craft Anything CLI 和 Linux 桌面程序 0.7.0。来源 https://github.com/storytold/craft-anything/releases/tag/v0.7.0 。Linux x86_64 官方 tar.gz 已按 GitHub 发布元数据验证 SHA-256。已注册本机 Codex MCP，重启或重连 Codex 后可用。更多 → Craft Anything 只做本机版本及 doctor 检查，未将其任意命令执行权限暴露给网页。独立安装请从上游下载适合平台的版本，确认 craft-anything-cli 在 PATH 中后运行 craft-anything-cli doctor。安装包不捆绑该独立工具。

使用干净会话访问 WorkBuddy /app 时跳转 /login/，没有读取登录后业务数据。功能根据用户截图、既有 REA 分析、公开资源特征和本项目需求独立实现，未使用原站账号、后端、专有服务或私有工作区。未实现原站全部功能或实时共享。

## 质量验证

运行 npm ci、npm run build、npm test。已安装 Python 依赖和 Chromium 后可运行 TEST_DOCKER=1 npm run acceptance。浏览器验收使用独立临时数据库和模拟模型，另需本机 python:3.12-alpine 镜像。测试涉及真实 SQLite、Docker、浏览器和文件生成。外部告警、工作流和云服务使用样例或模拟响应，未向真实生产系统提交变更。
