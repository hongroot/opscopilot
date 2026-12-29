# 多云资源关联与 MCP 接入

管理员打开「专家·技能·连接器 → 连接器 → 多云资源关联」。项目沿用工作台分组。先选项目，下载导入模板取得项目 ID。每条登记代表一个域名路径对应的集群和 Service。相同路径可登记多个环境或者多个集群。依赖填实例别名，不填写连接串。单次 JSON 导入上限 500 条，发现重复或非法数据时整批拒绝。

在同一项目新任务输入「环境=prod 排查 api.example.com/orders」，系统引用已登记的资源。域名匹配会限制任务为只读并关闭通用外部 MCP 调用。现场查询请在关联详情中明确选择绑定。域名登记不能证明 DNS、Ingress 或真实依赖关系，核对后再使用。

## 绑定已有 Streamable HTTP MCP 服务

1. 展开关联，下载 MCP 绑定模板。保留模板中的 scope 原样，包含项目 ID、环境、域名、云、账号别名、地域、集群、命名空间和 Service。
2. 将多个模板合并成一个 JSON 对象。每个键是唯一的绑定显示名，每个值是一个模板对象。同一关联可以复制多份并更换键名、resource、url、token_env、tool 和 args。resource 必须与已登记资源的 kind 和 name 完全一致。Kubernetes 以集群名为 name。
3. 在服务端设置 OPS_MCP_REGISTRY 为该 JSON 文件的绝对路径，放在静态目录之外，仅管理员可写。token_env 填服务进程中 Bearer 令牌的环境变量名称，令牌来自企业密钥管理服务。不要写入 JSON 或 URL。环境变量变更需重启，文件内容热读取。远程要求 HTTPS，本机调试可用回环 HTTP。
4. 在页面重新进入连接器，点击测试连接确认目标工具存在，再点只读查询。仅执行服务端固定参数，不接收浏览器拼接的查询。近五条调用状态展示在关联中。变更资源时核对配置，旧绑定不再匹配时不会显示。
5. 使用独立只读账号和按集群、数据源、项目隔离的服务端授权。配置文件由管理员负责核对实际 endpoint、context、数据源 UID、标签和资源范围。平台不验证目标服务实际所属云账号。禁止将同一受限服务重复开放给无限制的通用 MCP 入口。

## 工具示例

下列片段用于替换下载模板中的对应字段。保留 scope 和 readonly=true。请按安装版本的 tools/list 核对参数，尤其是 DBHub 的多数据源选择与 Grafana 的时间格式。优先使用绑定到单个授权数据源的 DBHub 端点。

```json
{
  "resource":{"kind":"MySQL","name":"orders-db"},
  "url":"https://dbhub.example.com/mcp",
  "token_env":"ORDERS_DBHUB_TOKEN",
  "tool":"search_objects",
  "args":{"object_type":"table","schema":"orders","limit":20}
}
```

```json
{
  "resource":{"kind":"Prometheus","name":"metrics-east"},
  "url":"https://grafana-mcp.example.com/mcp",
  "token_env":"ORDERS_METRICS_TOKEN",
  "tool":"query_prometheus",
  "args":{"datasourceUid":"metrics-east","expr":"sum(up{cluster=\"prod-01\",namespace=\"orders\"})","queryType":"instant","startTime":"now-5m","endTime":"now"}
}
```

Kubernetes 推荐每个集群单独部署只读 MCP Server，使用命名空间 Role 授权。pods_list_in_namespace 的 namespace 由登记记录覆盖。若使用共享多集群服务，应在 args 明确指定安装版本支持的 context 参数。此版本不安装跨云 Agent，不会主动打通内网。
