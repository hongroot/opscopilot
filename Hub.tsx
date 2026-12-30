import Directory from "./Directory";
import Topology from "./Topology";
import React, { useState, useEffect, useRef } from "react";
import {
  Mail,
  Calculator,
  Container,
  GitBranch,
  Send,
  MessagesSquare,
  Database,
  Globe,
  Network,
  Activity,
  Plug,
  Waypoints,
  ChevronRight,
  ArrowLeft,
  Copy,
  Check,
  XCircle,
  TriangleAlert,
  CheckCircle2,
} from "lucide-react";
const icons = [
  Calculator,
  Container,
  GitBranch,
  Send,
  Mail,
  Send,
  MessagesSquare,
  Database,
  Globe,
  Network,
  Network,
];
const fields = {
  numbers: "数值数组",
  code: "Python 代码",
  subject: "邮件主题",
  text: "文本",
  table: "表名（留空列出表）",
  column: "筛选列",
  value: "匹配值",
  limit: "最多行数",
  path: "站内路径",
  fill_selector: "输入框 CSS 选择器",
  click_selector: "点击目标 CSS 选择器",
  read_selector: "读取区域 CSS 选择器",
  resource: "资源类型",
  deployment: "Deployment 名称",
  action: "操作",
  replicas: "副本数",
};
type LogState = "running" | "done" | "error";
function logLevel(line: string) {
  if (/\b(ERROR|ERR|FATAL|FAIL(?:ED)?|异常|失败|错误|超时|timeout)\b/i.test(line))
    return "err";
  if (/\b(WARN(?:ING)?|警告)\b/i.test(line)) return "warn";
  if (/\b(SUCCESS|OK|PASS(?:ED)?|成功|通过|完成)\b/i.test(line)) return "ok";
  return "";
}
type Visual = { Icon: any; color: string };
const builtinVisual: Record<string, Visual> = {
  summarize_numbers: { Icon: Calculator, color: "#087d70" },
  python_calc: { Icon: Container, color: "#4665cb" },
  repository_issues: { Icon: GitBranch, color: "#395dc1" },
  dingtalk_post: { Icon: Send, color: "#087d70" },
  email_send: { Icon: Mail, color: "#087d70" },
  feishu_post: { Icon: MessagesSquare, color: "#087d70" },
  wecom_post: { Icon: MessagesSquare, color: "#087d70" },
  database_read: { Icon: Database, color: "#087695" },
  browser_flow: { Icon: Globe, color: "#2b759e" },
  kube_list: { Icon: Network, color: "#4665cb" },
  kube_update: { Icon: Container, color: "#4665cb" },
};
function toolVisual(tool?: any): Visual {
  if (!tool) return { Icon: Plug, color: "#526260" };
  if (builtinVisual[tool.id]) return builtinVisual[tool.id];
  const text = String(tool.group || "") + " " + String(tool.name || "");
  if (/钉钉|飞书|企业微信|邮箱|mail|邮件|通知|消息/i.test(text))
    return { Icon: MessagesSquare, color: "#087d70" };
  if (/Kubernetes|K8s|kube|Rancher|Karmada|Helm|Docker|容器|集群|副本/i.test(text))
    return { Icon: Container, color: "#4665cb" };
  if (/Jenkins|Jira|禅道|GitLab|GitHub|Argo|Dify|研发|构建|工单|议题/i.test(text))
    return { Icon: GitBranch, color: "#395dc1" };
  if (/MySQL|Postgres|Mongo|Redis|SQL|数据库|DBHub|ClickHouse|Oracle|TiDB|Elastic|Kafka|RocketMQ|RabbitMQ|Nacos|ZooKeeper|中间件/i.test(text))
    return { Icon: Database, color: "#087695" };
  if (/Prometheus|Grafana|Loki|Tempo|Jaeger|ELK|OpenTelemetry|Alertmanager|监控|链路|日志|可观测|指标/i.test(text))
    return { Icon: Activity, color: "#bd6024" };
  if (/AWS|GCP|Google|Azure|华为云|阿里云|腾讯云|火山|云账号|账单|Cloud/i.test(text))
    return { Icon: Globe, color: "#2b759e" };
  if (/浏览器|browser|自动化|填写|点击/i.test(text))
    return { Icon: Globe, color: "#2b759e" };
  if (tool.link || tool.server) return { Icon: Waypoints, color: "#7150c8" };
  return { Icon: Plug, color: "#526260" };
}
const levelIcon = {
  err: XCircle,
  warn: TriangleAlert,
  ok: CheckCircle2,
} as const;
function LogConsole({
  title,
  subtitle,
  visual,
  state,
  text,
}: {
  title: string;
  subtitle?: string;
  visual: Visual;
  state: LogState;
  text: string;
}) {
  const body = useRef<HTMLDivElement>(null);
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    const el = body.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [text, state]);
  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      /* 剪贴板不可用时忽略 */
    }
  }
  const lines = text.split("\n");
  const status =
    state === "running"
      ? ["running", "执行中"]
      : state === "error"
        ? ["error", "执行失败"]
        : ["done", "执行完成"];
  const VIcon = visual.Icon;
  return (
    <section className={"logconsole " + state} aria-label="MCP 执行日志">
      <div className="lc-head">
        <span
          className="lc-badge"
          style={{ color: visual.color, background: visual.color + "1f" }}
        >
          <VIcon size={17} strokeWidth={2} />
        </span>
        <span className="lc-titles">
          <strong className="lc-name" title={title}>
            {title}
          </strong>
          {subtitle && (
            <small className="lc-sub" title={subtitle}>
              {subtitle}
            </small>
          )}
        </span>
        <span className={"lc-pill " + status[0]}>
          {state === "running" && <i className="lc-spinner" />}
          {status[1]}
        </span>
        <button
          type="button"
          className="lc-copy"
          onClick={copy}
          disabled={!text}
          aria-label="复制日志"
          title="复制日志"
        >
          {copied ? <Check size={14} /> : <Copy size={14} />}
        </button>
      </div>
      <div className="lc-body" ref={body} role="log" aria-live="polite">
        {state === "running" && !text ? (
          <div className="lc-running">
            <i className="lc-spinner" />
            正在调用 MCP 工具，等待返回…
          </div>
        ) : (
          lines.map((line, j) => {
            const lv = logLevel(line) || (state === "error" ? "err" : "");
            const Mark = lv ? levelIcon[lv] : null;
            return (
              <div key={j} className={"lc-line " + lv}>
                <span className="lc-no">{String(j + 1).padStart(2, "0")}</span>
                <span className="lc-mark">
                  {Mark && <Mark size={13} strokeWidth={2.2} />}
                </span>
                <span className="lc-text">{line === "" ? " " : line}</span>
              </div>
            );
          })
        )}
      </div>
    </section>
  );
}
export default function Hub({ api, project = "" }) {
  const [view, V] = useState(0);
  const [catalog, set] = useState<any>(),
    [tool, T] = useState<any>(),
    [custom, C] = useState<any[]>([]),
    [out, O] = useState(""),
    [bad, setBad] = useState(false),
    [busy, B] = useState(false);
  useEffect(() => {
    api("/hub")
      .then(set)
      .catch((e) => {
        setBad(true);
        O(e.message);
      });
  }, []);
  function choose(t) {
    O("");
    setBad(false);
    T(t);
  }
  async function discover(server) {
    B(true);
    O("");
    setBad(false);
    C([]);
    try {
      let a = await api("/hub/discover", { server });
      C(a);
      if (!a.length) O("服务未提供工具");
    } catch (e) {
      setBad(true);
      O(e.message);
    } finally {
      B(false);
    }
  }
  async function run(e) {
    e.preventDefault();
    const data = new FormData(e.target);
    let args: any = {};
    try {
      if (tool.server) args = JSON.parse(String(data.get("args")));
      else
        for (let [key, v] of data.entries()) {
          if (v === "") continue;
          const type = tool.params.properties[key].type;
          args[key] =
            type === "array"
              ? JSON.parse(String(v))
              : type === "integer"
                ? Number(v)
                : v;
        }
      if (
        !confirm(
          "确认执行 " +
            tool.group +
            " · " +
            tool.name +
            "？\n" +
            tool.target +
            "\n" +
            JSON.stringify(args, null, 2),
        )
      )
        return;
      B(true);
      O("");
      setBad(false);
      const result = (
        await api(tool.link ? "/links/" + tool.link.id + "/run" : "/hub/run", {
          project: tool.link?.project,
          env: tool.link?.env,
          id: tool.id,
          args,
          approved: true,
          server: tool.server,
        })
      ).result;
      O(result || "执行结束，无文本返回");
    } catch (e) {
      setBad(true);
      O(e.message);
    } finally {
      B(false);
    }
  }
  return (
    <div className="hub">
      {!tool && catalog && (
        <>
          <div className="hubviews">
            {["连接器市场", "多云资源关联", "内置与自定义工具"].map(
              (label, index) => (
                <button
                  key={label}
                  aria-pressed={view === index}
                  onClick={() => {
                    V(index);
                    O("");
                  }}
                >
                  {label}
                </button>
              ),
            )}
          </div>
          {view === 0 && (
            <Directory
              api={api}
              project={project}
              catalog={catalog}
              choose={choose}
            />
          )}
          {view === 1 && <Topology api={api} project={project} />}
          {view === 2 && (
            <>
              <p>可单独调用工具。已配置的群消息和邮件会在确认后真实发送。</p>
              {catalog.tools.map((x, i) => {
                const Icon = icons[i];
                return (
                  <button key={x.id} onClick={() => choose(x)} disabled={busy}>
                    <Icon />
                    <span>
                      {x.group}
                      <small>{x.name}</small>
                    </span>
                    <em className={x.available ? "yes" : ""}>
                      {x.demo ? "示例" : x.available ? "已启用" : "待配置"}
                    </em>
                    <ChevronRight />
                  </button>
                );
              })}
              <h5>
                <Waypoints size={17} /> 自定义 MCP
              </h5>
              {!catalog.servers.length && (
                <p>在服务端设置 MCP_SERVERS，重启后可选择服务器。</p>
              )}
              {catalog.servers.map((s) => (
                <button key={s} disabled={busy} onClick={() => discover(s)}>
                  {s} · 获取工具
                </button>
              ))}
              {custom.map((t) => (
                <button key={t.id} onClick={() => choose(t)}>
                  {t.name}
                  <ChevronRight />
                </button>
              ))}
            </>
          )}
        </>
      )}
      {tool && (
        <>
          <button disabled={busy} onClick={() => choose(null)}>
            <ArrowLeft />
            {tool.group} · {tool.name}
          </button>
          <p>{tool.target}</p>
          {tool.available &&
            (tool.id.endsWith("_post") || tool.id === "email_send") && (
              <p>
                发送前请核对目标，移除密钥和敏感日志。
                {tool.id === "email_send"
                  ? "正文最多 12000 字。"
                  : "群消息最多 2048 字节。"}
              </p>
            )}
          {(!tool.available || tool.demo) && (
            <p>
              {tool.demo
                ? "连接实际服务需设置"
                : tool.hint && tool.hint.includes("数据源")
                  ? "请在「设置 → 数据源」中配置，保存后即时生效，无需重启："
                  : "请在服务器配置"}{" "}
              <code>{tool.hint}</code>
              {tool.hint && tool.hint.includes("数据源") ? "" : " 并重启。详见 CONNECTORS.md。"}
            </p>
          )}
          {tool.available && (
            <form onSubmit={run}>
              {tool.server ? (
                <>
                  <pre>{JSON.stringify(tool.params, null, 2)}</pre>
                  <label>
                    参数 JSON
                    <textarea name="args" defaultValue="{}" />
                  </label>
                </>
              ) : (
                Object.entries(tool.params.properties || {}).map(
                  ([k, v]: [string, any]) => {
                    let val = tool.example[k] ?? v.default ?? v.enum?.[0] ?? "";
                    let props = {
                      name: k,
                      required: tool.params.required?.includes(k),
                      defaultValue: Array.isArray(val)
                        ? JSON.stringify(val)
                        : val,
                    };
                    return (
                      <label key={k}>
                        {fields[k] || k}
                        {v.enum ? (
                          <select {...props}>
                            {v.enum.map((x) => (
                              <option key={x}>{x}</option>
                            ))}
                          </select>
                        ) : ["text", "code"].includes(k) ? (
                          <textarea {...props} />
                        ) : (
                          <input
                            type={v.type === "integer" ? "number" : "text"}
                            {...props}
                          />
                        )}
                      </label>
                    );
                  },
                )
              )}
              <button className="primary" disabled={busy}>
                确认并执行
              </button>
            </form>
          )}
        </>
      )}
      {(busy || out) && (
        <LogConsole
          visual={toolVisual(tool)}
          title={tool ? tool.name || tool.group : "MCP 服务"}
          subtitle={tool ? tool.group : "自定义 MCP 工具发现"}
          state={busy ? "running" : bad ? "error" : "done"}
          text={out}
        />
      )}
    </div>
  );
}
