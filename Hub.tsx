import Directory from "./Directory";
import Topology from "./Topology";
import React, { useState, useEffect } from "react";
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
  Waypoints,
  ChevronRight,
  ArrowLeft,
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
export default function Hub({ api, project = "" }) {
  const [view, V] = useState(0);
  const [catalog, set] = useState<any>(),
    [tool, T] = useState<any>(),
    [custom, C] = useState<any[]>([]),
    [out, O] = useState(""),
    [busy, B] = useState(false);
  useEffect(() => {
    api("/hub")
      .then(set)
      .catch((e) => O(e.message));
  }, []);
  function choose(t) {
    O("");
    T(t);
  }
  async function discover(server) {
    B(true);
    O("");
    C([]);
    try {
      let a = await api("/hub/discover", { server });
      C(a);
      if (!a.length) O("服务未提供工具");
    } catch (e) {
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
              {tool.demo ? "连接实际服务需设置" : "请在服务器配置"}{" "}
              <code>{tool.hint}</code> 并重启。详见 CONNECTORS.md。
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
      {busy && <p>正在执行…</p>}
      {out && <pre role="status">{out}</pre>}
    </div>
  );
}
