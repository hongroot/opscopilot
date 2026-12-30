import { Mark } from "./Centers";
import { BrandMark, brandHex, brandColor, brandOf } from "./BrandLogo";
import React, { useState, useEffect } from "react";
import {
  Cloud,
  Database,
  MessagesSquare,
  GitBranch,
  Activity,
  Boxes,
  Plug,
  Search,
  ArrowLeft,
} from "lucide-react";
import "./directory.css";
const groups = [
  ["消息通知", MessagesSquare, "#087d70", "钉钉|飞书|企业微信|邮箱"],
  [
    "研发协作",
    GitBranch,
    "#395dc1",
    "Jenkins|Jira|禅道|GitLab|GitHub|Argo CD|Dify",
  ],
  [
    "可观测性",
    Activity,
    "#bd6024",
    "ELK|OpenTelemetry|Prometheus|Grafana|Loki|Jaeger|Tempo|Alertmanager",
  ],
  ["云原生", Boxes, "#4665cb", "Kubernetes|Rancher|Karmada|Helm|Docker"],
  [
    "数据库",
    Database,
    "#087695",
    "DBHub|MySQL|PostgreSQL|MongoDB|Elasticsearch|ClickHouse|Oracle|SQL Server|TiDB",
  ],
  ["中间件", Boxes, "#8055ba", "Redis|Kafka|RocketMQ|RabbitMQ|Nacos|ZooKeeper"],
  [
    "云平台",
    Cloud,
    "#2b759e",
    "华为云 CCE|AWS EKS|Google GKE|阿里云 ACK|腾讯云 TKE|火山引擎 VKE",
  ],
  ["扩展", Plug, "#526260", "自定义 MCP"],
] as const;
const all = groups.flatMap(([group, Icon, color, names]) =>
  names.split("|").map((name) => ({ group, Icon, color, name })),
);
export default function Directory({ api, project, catalog, choose }) {
  const [group, G] = useState("全部"),
    [q, Q] = useState(""),
    [kind, K] = useState(""),
    [db, D] = useState<any>({ links: [], projects: [], rows: [] }),
    [busy, B] = useState(false),
    [msg, M] = useState(""),
    [list, L] = useState<any>(),
    [p, P] = useState(project),
    [env, E] = useState("prod"),
    [only, A] = useState(false);
  async function refresh() {
    const [d, t] = await Promise.all([api("/links"), api("/topology")]);
    D({ ...t, ...d });
    if (!p) P(t.projects[0]?.id);
  }
  useEffect(() => {
    refresh().catch((e) => M(e.message));
  }, []);
  function open(n) {
    K(n);
    M("");
    L(null);
  }
  async function run(fn) {
    B(true);
    M("");
    L(null);
    try {
      await fn();
    } catch (e) {
      M(e.message);
    } finally {
      B(false);
      await refresh().catch((e) => M(e.message));
    }
  }
  const links = (n) => db.links.filter((x) => x.kind === n && x.project === p);
  const local = (n) => catalog.tools.filter((x) => x.group === n);
  const cards = all.filter(
    (x) =>
      (group === "全部" || group === x.group) &&
      (!only ||
        links(x.name).length ||
        local(x.name).some((t) => t.available)) &&
      (
        x.name +
        x.group +
        links(x.name)
          .map((l) => l.name)
          .join(" ")
      )
        .toLowerCase()
        .includes(q.trim().toLowerCase()),
  );
  return (
    <div className="directory">
      <div className="drow">
        <b>
          {kind ? (
            <button disabled={busy} onClick={() => open("")}>
              <ArrowLeft size={16} />
              连接器市场
            </button>
          ) : (
            "MCP 连接器市场"
          )}
        </b>
        <select
          disabled={busy}
          aria-label="连接项目"
          value={p}
          onChange={(e) => {
            P(e.target.value);
            L(null);
            M("");
          }}
        >
          {db.projects.map((v) => (
            <option key={v.id} value={v.id}>
              {v.name}
            </option>
          ))}
        </select>
        {!kind && (
          <button aria-pressed={only} onClick={() => A(!only)}>
            已配置
          </button>
        )}
      </div>
      {!kind ? (
        <>
          <div className="dsearch">
            <Search size={17} />
            <input
              placeholder="搜索 MCP、服务或实例"
              value={q}
              onChange={(e) => Q(e.target.value)}
            />
          </div>
          <div className="dtabs">
            {["全部", ...groups.map((g) => g[0])].map((n) => (
              <button key={n} aria-pressed={n === group} onClick={() => G(n)}>
                {n}
              </button>
            ))}
          </div>
          <div className="dcards">
            {cards.map(({ name, Icon, color, group }) => {
              const l = links(name),
                native = local(name),
                isJenkins = name === "Jenkins",
                isZentao = name === "禅道",
                hex = brandHex(name),
                tile = hex || color;
              return (
                <button key={name} onClick={() => open(name)}>
                  <span
                    style={{
                      color: brandColor(name) || color,
                      background: tile + "14",
                    }}
                  >
                    {isJenkins ? (
                      <Mark i={4} />
                    ) : isZentao ? (
                      <Mark i={5} />
                    ) : brandOf(name) ? (
                      <BrandMark name={name} size={21} />
                    ) : (
                      <Icon size={21} />
                    )}
                  </span>
                  <div>
                    <strong>{name}</strong>
                    <small>
                      {native.length ? "内置工具 · " : ""}
                      {l.length
                        ? l.length + " 个实例"
                        : native.some((t) => t.available)
                          ? "已启用"
                          : native.length
                            ? "待配置"
                            : "接入 MCP 服务"}
                    </small>
                  </div>
                </button>
              );
            })}
          </div>
          {!cards.length && <p>没有匹配的连接器</p>}
        </>
      ) : (
        <>
          <h3>{kind}</h3>
          {local(kind).map((t) => (
            <button key={t.id} className="dlink" onClick={() => choose(t)}>
              内置 · {t.name}　{t.available ? "打开工具" : "查看配置要求"} ›
            </button>
          ))}
          {links(kind).map((x) => (
            <div key={x.id} className="dinstance">
              <div className="drow">
                <strong>
                  {x.name} · {x.env}
                </strong>
                <button
                  disabled={busy}
                  onClick={() =>
                    run(async () => {
                      let d = await api("/links/" + x.id + "/tools", {});
                      L({ ...d, x });
                    })
                  }
                >
                  检测并查看工具
                </button>
                <button
                  disabled={busy}
                  onClick={() =>
                    confirm("移除此 MCP 连接？") &&
                    run(() => api("/links/" + x.id, null, "DELETE"))
                  }
                >
                  移除
                </button>
              </div>
              <small>
                {x.resource?.domain} {x.resource?.cluster}{" "}
                {x.error ||
                  (!x.checked
                    ? "上次检测失败"
                    : new Date(x.checked * 1000).toLocaleString() +
                      " 验证 · " +
                      x.count +
                      " 个工具")}
              </small>
            </div>
          ))}
          {list && (
            <div className="dinstance">
              已发现 {list.tools.length} 个工具
              {list.tools.map((t) =>
                list.x ? (
                  <button
                    key={t.id}
                    className="dlink"
                    onClick={() =>
                      choose({
                        ...t,
                        link: list.x,
                        server: list.x.id,
                        group: kind + " · " + list.x.name + " · " + list.x.env,
                        name: t.id,
                        available: true,
                        target:
                          list.x.url +
                          " " +
                          (list.x.resource?.domain || "") +
                          " " +
                          t.target,
                      })
                    }
                  >
                    {t.id} ›
                  </button>
                ) : (
                  <small key={t.id}>{t.id}</small>
                ),
              )}
            </div>
          )}
          <form
            key={kind + p}
            onSubmit={(e) => {
              e.preventDefault();
              const f = e.currentTarget,
                save =
                  (e.nativeEvent as SubmitEvent).submitter?.getAttribute(
                    "value",
                  ) === "save";
              run(async () => {
                const d = await api("/links", {
                  ...Object.fromEntries(new FormData(f)),
                  kind,
                  project: p,
                  env,
                  save,
                });
                if (save) {
                  f.reset();
                  M("已保存，请在实例中选择工具");
                } else L(d);
              });
            }}
          >
            <b>添加远程 MCP 实例</b>
            <p>
              使用 Streamable HTTP 服务端点。业务系统的普通 API
              地址不能直接使用。请仅连接可信服务。
            </p>
            <div className="drow">
              <label>
                实例名称
                <input required name="name" placeholder={kind + " 值班实例"} />
              </label>
              <label>
                环境
                <input
                  required
                  value={env}
                  onChange={(e) => E(e.target.value.toLowerCase())}
                />
              </label>
            </div>
            <label>
              关联资源
              <select key={p + env} name="route">
                <option value="">仅登记项目和环境</option>
                {db.rows
                  .filter((r) => r.project === p && r.env === env)
                  .map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.domain} · {r.cluster} / {r.namespace} / {r.service}
                    </option>
                  ))}
              </select>
            </label>
            <label>
              MCP URL
              <input
                required
                type="url"
                name="url"
                placeholder="https://mcp.example.com/mcp"
              />
            </label>
            <label>
              Bearer Token（可选）
              <input
                type="password"
                autoComplete="new-password"
                name="token"
                placeholder={
                  db.secure
                    ? "凭证加密存储"
                    : "未设置 OPS_MASTER_KEY，带令牌时仅可测试"
                }
              />
            </label>
            <small>
              项目和资源用于标识连接。请在服务端限制实际权限，工具调用前需人工确认。
            </small>
            <div className="drow">
              <button disabled={busy} value="test">
                测试连接
              </button>
              <button disabled={busy} className="save" value="save">
                测试并保存
              </button>
            </div>
          </form>
        </>
      )}
      {busy && <p>正在连接…</p>}
      {msg && <p role="status">{msg}</p>}
    </div>
  );
}
