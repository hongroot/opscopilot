import React, { useState, useEffect } from "react";
import { Network, Plus, ChevronRight } from "lucide-react";
import "./topology.css";
const clouds = [
  "华为云 CCE",
  "AWS EKS",
  "Google GKE",
  "阿里云 ACK",
  "腾讯云 TKE",
  "火山引擎 VKE",
  "自建 Kubernetes",
];
const types = [
  "MySQL",
  "PostgreSQL",
  "Redis",
  "MongoDB",
  "Elasticsearch",
  "Kafka",
  "RocketMQ",
  "RabbitMQ",
  "Prometheus",
  "Grafana",
  "Loki",
  "OpenTelemetry",
  "Jenkins",
  "Jira",
  "禅道",
  "其他",
];
const fields = {
  env: "环境",
  domain: "域名 / 路径前缀",
  account: "云账号别名",
  region: "地域",
  cluster: "集群名称或 ID",
  namespace: "命名空间",
  service: "Service 名称",
};
const blank = {
  cloud: clouds[0],
  resources: [],
  env: "prod",
  domain: "",
  account: "",
  region: "",
  cluster: "",
  namespace: "",
  service: "",
};
const scope = (r) =>
  [
    r.env,
    r.domain,
    r.cloud,
    r.account,
    r.region,
    r.cluster,
    r.namespace + "/" + r.service,
    ...r.resources.map((x) => x.kind + "/" + x.name),
  ].join(" · ");
export default function Topology({ api, project }) {
  const [data, D] = useState({ projects: [], rows: [] }),
    [p, P] = useState(project || ""),
    [env, F] = useState(""),
    [q, Q] = useState(""),
    [draft, S] = useState<any>(),
    [msg, M] = useState(""),
    [busy, B] = useState(false),
    [result, R] = useState<any>();
  async function refresh() {
    const d = await api("/topology");
    D(d);
    if (!p) P(d.projects[0]?.id);
  }
  useEffect(() => {
    refresh().catch((e) => M(e.message));
  }, []);
  async function run(fn) {
    B(true);
    M("");
    R(null);
    try {
      await fn();
      await refresh();
    } catch (e) {
      M(
        e.message.includes("object Object")
          ? "请检查字段格式、项目 ID 和 Kubernetes 名称"
          : e.message,
      );
    } finally {
      B(false);
    }
  }
  const rows = data.rows.filter((r) => r.project === p),
    visible = rows.filter(
      (r) =>
        (!env || r.env === env) &&
        scope(r).toLowerCase().includes(q.trim().toLowerCase()),
    );
  function edit(r) {
    const { links, audit, ...d } = r;
    S(d);
    M("");
    R(null);
  }
  function download(obj, file) {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(
      new Blob([JSON.stringify(obj, null, 2)], { type: "application/json" }),
    );
    a.download = file;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 500);
  }
  return (
    <div className="topo">
      <div className="tbar">
        <b>
          <Network size={18} /> 多云资源关联
        </b>
        {!draft && (
          <button
            className="primary"
            disabled={!p || busy}
            onClick={() => edit({ ...blank, project: p })}
          >
            <Plus size={15} />
            新增关联
          </button>
        )}
      </div>
      {msg && <div role="status">{msg}</div>}
      {draft ? (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            const { id, ...item } = draft;
            run(async () => {
              await api("/topology" + (id ? "?replace=" + id : ""), [item]);
              P(item.project);
              F("");
              Q("");
              S(null);
              M("已保存关联");
            });
          }}
        >
          <div className="grid">
            <label>
              所属项目
              <select
                value={draft.project}
                onChange={(e) => S({ ...draft, project: e.target.value })}
              >
                {data.projects.map((x) => (
                  <option key={x.id} value={x.id}>
                    {x.name}
                  </option>
                ))}
              </select>
            </label>
            <label>
              云平台
              <select
                value={draft.cloud}
                onChange={(e) => S({ ...draft, cloud: e.target.value })}
              >
                {clouds.map((c) => (
                  <option key={c}>{c}</option>
                ))}
              </select>
            </label>
            {Object.entries(fields).map(([k, v]) => (
              <label key={k}>
                {v}
                <input
                  required
                  placeholder={
                    k === "domain"
                      ? "api.example.com/orders"
                      : k === "env"
                        ? "prod / staging / test"
                        : v
                  }
                  value={draft[k]}
                  onChange={(e) => S({ ...draft, [k]: e.target.value })}
                />
              </label>
            ))}
          </div>
          <div className="tbar">
            <b>数据库、中间件与监控</b>
            <button
              type="button"
              onClick={() =>
                S({
                  ...draft,
                  resources: [...draft.resources, { kind: types[0], name: "" }],
                })
              }
            >
              ＋ 添加依赖
            </button>
          </div>
          {draft.resources.map((v, i) => {
            const update = (patch) =>
              S({
                ...draft,
                resources: draft.resources.map((r, j) =>
                  j === i ? { ...r, ...patch } : r,
                ),
              });
            return (
              <div className="tbar" key={i}>
                <select
                  aria-label="资源类型"
                  value={v.kind}
                  onChange={(e) => update({ kind: e.target.value })}
                >
                  {types.map((t) => (
                    <option key={t}>{t}</option>
                  ))}
                </select>
                <input
                  aria-label="实例名称"
                  required
                  placeholder="实例 ID 或别名"
                  value={v.name}
                  onChange={(e) => update({ name: e.target.value })}
                />
                <button
                  type="button"
                  onClick={() =>
                    S({
                      ...draft,
                      resources: draft.resources.filter((_, j) => i !== j),
                    })
                  }
                >
                  移除
                </button>
              </div>
            );
          })}
          <small>
            只登记资源标识，不填写密码。更改关联后需重新核对服务端 MCP 绑定。
          </small>
          <div className="tbar">
            <button type="button" onClick={() => S(null)}>
              取消
            </button>
            <button disabled={busy} className="primary">
              保存关联
            </button>
          </div>
        </form>
      ) : (
        <>
          <div className="tbar">
            <select
              aria-label="项目"
              value={p}
              onChange={(e) => {
                P(e.target.value);
                F("");
                R(null);
                M("");
              }}
            >
              {data.projects.map((x) => (
                <option key={x.id} value={x.id}>
                  {x.name}
                </option>
              ))}
            </select>
            <select
              aria-label="环境"
              value={env}
              onChange={(e) => F(e.target.value)}
            >
              <option value="">全部环境</option>
              {Array.from(new Set(rows.map((r) => r.env))).map((t) => (
                <option key={t}>{t}</option>
              ))}
            </select>
            <input
              type="search"
              placeholder="搜索域名、集群或中间件"
              value={q}
              onChange={(e) => Q(e.target.value)}
            />
          </div>
          {!visible.length && (
            <p>
              {rows.length
                ? "没有匹配的关联"
                : "关联域名与 Kubernetes 服务，按环境查找上下游资源。"}
            </p>
          )}
          {visible.map((r) => (
            <details key={r.id}>
              <summary>
                <ChevronRight size={15} />
                <i>{r.env}</i>
                <strong>{r.domain}</strong> {r.cluster} / {r.service}{" "}
                <small>
                  {r.links.length ? r.links.length + " 个 MCP 绑定" : "未绑定"}
                </small>
              </summary>
              <p>
                {r.cloud} · {r.account} · {r.region}　{r.namespace} /{" "}
                {r.service}
              </p>
              <div>
                {r.resources.map((v, i) => (
                  <i key={i}>
                    {v.kind} · {v.name}
                  </i>
                ))}
              </div>
              {r.links.map((l) => (
                <div key={l.name} className="tbar">
                  <b>
                    {l.name} · {l.tool}
                  </b>
                  {["test", "query"].map((a) => (
                    <button
                      key={a}
                      disabled={busy}
                      onClick={() =>
                        run(async () =>
                          R({
                            id: r.id,
                            text: (
                              await api("/topology/" + r.id + "/" + a, {
                                name: l.name,
                                scope: scope(r),
                              })
                            ).result,
                          }),
                        )
                      }
                    >
                      {a === "test" ? "测试连接" : "只读查询"}
                    </button>
                  ))}
                </div>
              ))}
              {result?.id === r.id && <pre>{result.text}</pre>}
              {r.audit.map(([ts, n, a, s], i) => (
                <small key={i}>
                  {new Date(ts * 1000).toLocaleString()} · {n} · {a} · {s}
                </small>
              ))}
              <div className="tbar">
                <button onClick={() => edit(r)}>编辑</button>
                <button
                  onClick={() => {
                    const { id, links, audit, resources, ...scope } = r;
                    download(
                      {
                        [id]: {
                          scope,
                          resource: { kind: "Kubernetes", name: r.cluster },
                          url: "https://change-me.invalid/mcp",
                          token_env: "K8S_MCP_TOKEN",
                          readonly: true,
                          tool: "pods_list_in_namespace",
                          args: { namespace: r.namespace },
                        },
                      },
                      "mcp-" + id + ".json",
                    );
                  }}
                >
                  下载 MCP 绑定模板
                </button>
                <button
                  disabled={busy}
                  onClick={() =>
                    confirm("仅移除关联，不删除云资源。继续？") &&
                    run(() => api("/topology/" + r.id, null, "DELETE"))
                  }
                >
                  移除关联
                </button>
              </div>
            </details>
          ))}
          <div className="tbar">
            <small>{visible.length} 条关联</small>
            <button
              onClick={() =>
                download(
                  [
                    {
                      ...blank,
                      project: p,
                      domain: "orders.example.com",
                      account: "ops",
                      region: "cn-east",
                      cluster: "prod-01",
                      namespace: "orders",
                      service: "api",
                      resources: [{ kind: "Redis", name: "cache-01" }],
                    },
                  ],
                  "resources.json",
                )
              }
            >
              导入模板
            </button>
            <label className="upload">
              批量导入
              <input
                type="file"
                accept=".json"
                onChange={(e) => {
                  const f = e.target.files[0];
                  e.target.value = "";
                  if (f)
                    run(async () => {
                      const batch = JSON.parse(await f.text());
                      if (
                        !Array.isArray(batch) ||
                        batch.some((x) => x.project !== p)
                      )
                        throw Error("仅可导入当前项目的关联数组");
                      M(
                        "已导入 " +
                          (await api("/topology", batch)).count +
                          " 条",
                      );
                    });
                }}
              />
            </label>
          </div>
        </>
      )}
    </div>
  );
}
