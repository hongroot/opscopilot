import React, { useState as use, useEffect } from "react";
import {
  Activity,
  TriangleAlert,
  Database,
  Cloud,
  BookOpen,
  Workflow,
  Layers,
  Network,
  Server,
  RefreshCw,
  ArrowUpRight,
  Plus,
  ShieldCheck,
  Bot,
  ChartNoAxesCombined,
  Boxes,
  ScrollText,
} from "lucide-react";
export const pages = [
  ["运维总览", Activity],
  ["告警与链路", Network],
  ["K8s 集群", Boxes],
  ["中间件", Database],
  ["部署与编排", Workflow],
  ["FinOps", ChartNoAxesCombined],
  ["知识库", BookOpen],
  ["专家与技能", Bot],
] as const;
export const experts = [
  "云原生专家",
  "DBA 数据库专家",
  "Golang 后端专家",
  "Python 后端专家",
  "全栈开发专家",
  "前端专家",
  "FinOps 专家",
];
const fmt = (n) =>
  new Date(n * 1000).toLocaleString("zh-CN", { hour12: false });
const unique = (a) => Array.from(new Set<string>(a));
function Table({ heads, rows }) {
  return (
    <div className="otable">
      <table>
        <thead>
          <tr>
            {heads.map((h) => (
              <th key={h}>{h}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={i}>
              {r.map((v, j) => (
                <td key={j}>{v ?? "—"}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      {!rows.length && <div className="empty">暂无记录</div>}
    </div>
  );
}
function Card({ title, action = null, children }: any) {
  return (
    <section className="ocard">
      <div className="ocard-title">
        <b>{title}</b>
        {action}
      </div>
      {children}
    </section>
  );
}
export function Ops({ children, page, project, api, modal, ask, navigate, initial, db }) {
  const [lastSearch, LS] = use(false),
    [d, set] = use<any>(),
    [tab, T] = use("告警总览"),
    [q, Q] = use(""),
    [out, O] = use<any>(),
    [error, E] = use(""),
    [busy, B] = use(false),
    [line, L] = use(initial || ""),
    [proposal, P] = use<any>(),
    [period, F] = use(""),
    [currency, C] = use(""),
    [selected, S] = use(""),
    [hits, H] = use<any[]>([]);
  const path = "/ops/" + project.id;
  const load = async () => set(await api(path));
  async function act(fn) {
    E("");
    B(true);
    try {
      await fn();
    } catch (e) {
      E(String(e.message || e));
    } finally {
      B(false);
    }
  }
  useEffect(() => {
    act(load);
    let timer = setInterval(() => set((x) => (x ? { ...x } : x)), 15000);
    return () => clearInterval(timer);
  }, []);
  if (!d) return <main className="ops">{error || "读取项目…"}</main>;
  const alerts = d.alerts || [],
    logs = d.logs || [],
    spans = d.spans || [],
    now = Date.now() / 1000,
    active = alerts.filter((x) => !(x.until > now)),
    critical = active.filter((x) =>
      ["critical", "P0", "P1"].includes(x.severity),
    ),
    services = unique([...alerts, ...logs, ...spans].map((x) => x.service));
  const health = services.map((s) => [
    s,
    alerts.filter((x) => x.service === s).length,
    spans.filter((x) => x.service === s && x.error).length,
    logs.filter(
      (x) =>
        x.service === s &&
        /error|exception|timeout|fatal|失败/i.test(x.message),
    ).length,
  ]);
  const healthy = health.filter((x) => !x[1] && !x[2] && !x[3]).length;
  const stats = [
    [
      "活跃告警",
      d.at ? active.length : "—",
      "未静默 · 严重 " + critical.length,
    ],
    [
      "服务健康度",
      services.length
        ? Math.round((100 * healthy) / services.length) + "%"
        : "—",
      healthy + " / " + services.length + " 个服务无异常信号",
    ],
    [
      "异常跨度",
      d.at ? spans.filter((x) => x.error).length : "—",
      unique(spans.map((x) => x.trace)).length + " 条链路",
    ],
    ["错误日志", d.at ? d.rca.errors : "—", "已收集 " + logs.length + " 条"],
  ];
  const filter = (x) =>
    JSON.stringify(x).toLowerCase().includes(q.toLowerCase());
  const sync = async (source) => {
    if (
      d.source === "导入快照" &&
      !confirm("采集将替换当前导入快照，确定继续？")
    )
      return;
    await api(path + "/sync/" + source, {});
    await load();
  };
  const importJson = (kind, label) => (
    <label className="oupload">
      {label}
      <input
        hidden
        type="file"
        accept=".json"
        onChange={(e) => {
          let file = e.target.files?.[0];
          e.target.value = "";
          if (file && confirm("用此文件替换当前项目的" + label.slice(2) + "？"))
            act(async () => {
              let x = JSON.parse(await file.text());
              await api(path + "/" + kind, x);
              await load();
              F("");
              C("");
            });
        }}
      />
    </label>
  );
  const mute = (x) => (
    <select
      aria-label={"静默 " + x.name}
      value=""
      onChange={(e) => {
        let minutes = Number(e.target.value);
        act(async () => {
          await api(path + "/mute", { ...x, minutes });
          await load();
        });
      }}
    >
      <option value="" disabled>
        {x.until > now ? "静默至 " + fmt(x.until) : "设置静默"}
      </option>
      {[0, 15, 60, 240].map((t) => (
        <option key={t} value={t}>
          {t ? t + " 分钟" : "解除"}
        </option>
      ))}
    </select>
  );
  const alarmTable = (
    <Table
      heads={["级别", "告警 / 服务", "说明", "工作台抑制"]}
      rows={alerts.filter(filter).map((x) => [
        <span className={"tag " + (critical.includes(x) ? "red" : "")}>
          {x.severity}
        </span>,
        <button
          onClick={() =>
            ask(
              "分析 " +
                x.service +
                " 的 " +
                x.name +
                " 告警，给出证据与验证步骤",
              "Ops Agent",
            )
          }
        >
          {x.name} · {x.service} ↗
        </button>,
        x.detail,
        mute(x),
      ])}
    />
  );
  const rca = (
    <Card
      title="根因分析 · 待验证"
      action={
        <button
          onClick={() =>
            ask("分析项目异常，关联日志与链路并输出排查步骤", "云原生专家")
          }
        >
          交给专家 <ArrowUpRight />
        </button>
      }
    >
      {d.rca.hypotheses.map((v, i) => (
        <p key={i}>{v}</p>
      ))}
      {d.rca.evidence.map((x, i) => (
        <pre key={i}>{x}</pre>
      ))}
    </Card>
  );
  const collector = (
    <div className="oline">
      {importJson("snapshot", "导入快照")}
      <a href="/ops.json" download>
        示例格式
      </a>
      {[
        ["alert", "告警", "ALERTMANAGER_URL"],
        ["log", "日志", "LOKI_URL"],
        ["trace", "链路", "JAEGER_URL"],
      ].map(([s, v, k]) => (
        <button
          key={s}
          disabled={busy || !d.sources.includes(k)}
          title={"需要 " + k}
          onClick={() => act(() => sync(s))}
        >
          采集{v}
        </button>
      ))}
    </div>
  );
  const inspect = (item) =>
    act(async () => {
      S(item);
      O(null);
      O(await api(path + "/inspect/" + item));
    });
  const view = () => {
    switch (page) {
      case "运维总览":
        return (
          <>
            {collector}
            <div className="okpis">
              {stats.map(([label, v, info], i) => (
                <button key={i} onClick={() => navigate("告警与链路")}>
                  <span>{label}</span>
                  <strong>{v}</strong>
                  <small>{info}</small>
                </button>
              ))}
            </div>
            <Card
              title="告警概览"
              action={
                <button onClick={() => navigate("告警与链路")}>
                  查看链路 ↗
                </button>
              }
            >
              {alarmTable}
            </Card>
            <div className="osplit">
              <Card title="项目健康度">
                <Table
                  heads={["服务", "告警", "异常跨度", "错误日志"]}
                  rows={health}
                />
                <p>
                  按当前样本计算无异常信号的服务比例，已静默的告警仍计入健康度。
                </p>
              </Card>
              {rca}
            </div>
          </>
        );
      case "告警与链路":
        return (
          <>
            {collector}
            <div className="oline">
              {["告警总览", "可观测链路", "日志分析", "根因分析"].map((x) => (
                <button
                  className={tab === x ? "on" : ""}
                  key={x}
                  onClick={() => {
                    T(x);
                    Q("");
                  }}
                >
                  {x}
                </button>
              ))}
            </div>
            {tab === "根因分析" ? (
              rca
            ) : (
              <Card title={tab}>
                <input
                  placeholder="按服务、Trace ID 或关键词搜索"
                  value={q}
                  onChange={(e) => Q(e.target.value)}
                />
                {tab === "告警总览" ? (
                  <>
                    {alarmTable}
                    <p>仅影响本工作台活跃计数，不改变上游告警路由。</p>
                  </>
                ) : tab === "日志分析" ? (
                  <>
                    <p>错误、超时与异常信号共 {d.rca.errors} 条</p>
                    <Table
                      heads={["时间", "服务", "Trace ID", "日志内容"]}
                      rows={logs
                        .filter(filter)
                        .map((x) => [x.at, x.service, x.trace, x.message])}
                    />
                  </>
                ) : (
                  <Table
                    heads={["Trace ID", "调用方向", "耗时", "结果"]}
                    rows={spans.filter(filter).map((x) => [
                      <button
                        onClick={() => {
                          Q(x.trace);
                          T("日志分析");
                        }}
                      >
                        {x.trace} ↗
                      </button>,
                      (x.parent || "入口") + " → " + x.service,
                      x.ms + " ms",
                      x.error ? "异常" : "正常",
                    ])}
                  />
                )}
              </Card>
            )}
          </>
        );
      case "K8s 集群":
      case "中间件": {
        const kube = page === "K8s 集群";
        return (
          <>
            <Card
              title={
                kube
                  ? "Kubernetes · " + (d.namespace || "尚未设置命名空间")
                  : "实例状态与慢查询"
              }
              action={<button onClick={() => modal("连接器")}>连接器 ↗</button>}
            >
              <div className="oline">
                {(kube
                  ? ["deployments", "pods", "services", "ArgoCD"]
                  : ["MySQL", "Redis", "Elasticsearch", "RocketMQ"]
                ).map((x) => (
                  <button
                    className={selected === x ? "on" : ""}
                    key={x}
                    disabled={busy}
                    onClick={() => inspect(x)}
                  >
                    {x}
                  </button>
                ))}
              </div>
              <p>
                {kube
                  ? "只读查看命名空间资源。扩缩容与滚动重启需在连接器中授权。"
                  : "MySQL 查看慢查询统计与 SQL 摘要，Redis 显示慢命令耗时，Elasticsearch 查看健康与线程池，RocketMQ 读取 Dashboard 集群信息。"}
              </p>
              <p>
                已配置服务项 · {d.sources.join("、") || "无，配置步骤见 OPS.md"}
              </p>
              {out && Array.isArray(out) && out.every((x) => x.name) ? (
                <Table
                  heads={Object.keys(out[0] || {})}
                  rows={out.map((x) => Object.values(x))}
                />
              ) : (
                out && <pre>{JSON.stringify(out, null, 2).slice(0, 30000)}</pre>
              )}
            </Card>
            <Card title="专家协作">
              <div className="oline">
                <button
                  onClick={() =>
                    ask(
                      "分析 " +
                        (selected || page) +
                        " 的性能异常及优化方案" +
                        (out ? "\n" + JSON.stringify(out).slice(0, 5000) : ""),
                      kube ? "云原生专家" : "DBA 数据库专家",
                    )
                  }
                >
                  带入新任务
                </button>
                <button onClick={() => navigate("部署与编排")}>
                  部署与编排
                </button>
              </div>
            </Card>
          </>
        );
      }
      case "部署与编排":
        return (
          <>
            <Card
              title="一句话生成变更单"
              action={
                <span className="tag">
                  {d.apply ? "已开启审批执行" : "仅预览"}
                </span>
              }
            >
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  act(async () => {
                    P(await api(path + "/prepare", { text: line }));
                    O(null);
                  });
                }}
              >
                <input
                  required
                  placeholder="部署 checkout 到 staging"
                  value={line}
                  onChange={(e) => {
                    L(e.target.value);
                    P(null);
                  }}
                />
                <div className="oline">
                  {[
                    "部署 checkout 到 staging",
                    "创建 redis cache 到 staging",
                  ].map((x) => (
                    <button
                      type="button"
                      key={x}
                      onClick={() => {
                        L(x);
                        P(null);
                      }}
                    >
                      {x}
                    </button>
                  ))}
                  <button className="on" disabled={busy}>
                    生成变更单
                  </button>
                </div>
              </form>
              <p>
                Argo CD 同步到指定集群和命名空间。中间件创建调用已发布的 Dify
                工作流，需预先配置执行器。{" "}
                <a href="/dify-middleware.yml" download>
                  下载 Dify 工作流模板
                </a>
              </p>
              {proposal && (
                <>
                  <pre>{JSON.stringify(proposal.plan, null, 2)}</pre>
                  <p>
                    审批有效期至 {fmt(proposal.expires)}
                    。提交后可能产生费用或影响可用性。
                  </p>
                  <button
                    className="primary"
                    disabled={!d.apply || busy}
                    onClick={() => {
                      if (
                        confirm(
                          "批准本次实际变更？\n" +
                            JSON.stringify(proposal.plan),
                        )
                      )
                        act(async () => {
                          try {
                            O(
                              await api(path + "/approve", {
                                id: proposal.id,
                                approved: true,
                              }),
                            );
                          } finally {
                            P(null);
                            await load();
                          }
                        });
                    }}
                  >
                    批准并执行
                  </button>
                </>
              )}
              {out && <pre>{JSON.stringify(out, null, 2)}</pre>}
            </Card>
            <Card title="变更记录">
              <Table
                heads={["时间", "动作", "目标", "结果"]}
                rows={d.audit.map((x) => [
                  fmt(x.at),
                  x.plan.action,
                  x.plan.namespace + "/" + x.plan.name,
                  x.status,
                ])}
              />
            </Card>
          </>
        );
      case "FinOps": {
        const rows = d.ledger.lines || [],
          months = unique(rows.map((x) => x.month))
            .sort()
            .reverse(),
          month = period || months[0],
          units = unique(
            rows.filter((x) => x.month === month).map((x) => x.currency),
          ),
          unit = currency || units[0],
          lines = rows.filter((x) => x.month === month && x.currency === unit);
        const sum = (a) => a.reduce((n, x) => n + x.cents, 0),
          money = (n) => (n / 100).toFixed(2) + " " + (unit || ""),
          total = sum(lines);
        const group = (k) =>
          unique(lines.map((x) => x[k]))
            .map((x) => [x, sum(lines.filter((a) => a[k] === x))])
            .sort((a, b) => Number(b[1]) - Number(a[1]));
        return (
          <>
            <div className="oline">
              {importJson("ledger", "导入账单")}
              <a href="/bill.json" download>
                账单模板
              </a>
              <select
                value={month || ""}
                onChange={(e) => {
                  F(e.target.value);
                  C("");
                }}
              >
                {months.map((x) => (
                  <option key={x}>{x}</option>
                ))}
              </select>
              <select value={unit || ""} onChange={(e) => C(e.target.value)}>
                {units.map((x) => (
                  <option key={x}>{x}</option>
                ))}
              </select>
              <button
                onClick={() =>
                  ask("按项目归因并检查成本异常和分摊比例", "FinOps 专家")
                }
              >
                分析账单 ↗
              </button>
            </div>
            <Card title="本期成本">
              <h2>{lines.length ? money(total) : "等待导入"}</h2>
              <p>
                共享成本 {money(sum(lines.filter((x) => x.shared)))} ·{" "}
                {group("cloud").length} 个云来源
              </p>
              {d.ledger.raw && (
                <form
                  className="oline"
                  onSubmit={(e) => {
                    e.preventDefault();
                    let raw = String(
                      new FormData(e.currentTarget).get("weights"),
                    );
                    act(async () => {
                      await api(path + "/ledger", {
                        ...d.ledger.raw,
                        weights: JSON.parse(raw),
                      });
                      await load();
                    });
                  }}
                >
                  <input
                    key={JSON.stringify(d.ledger.raw.weights)}
                    name="weights"
                    aria-label="共享权重"
                    defaultValue={JSON.stringify(d.ledger.raw.weights)}
                  />
                  <button>按权重重新分摊</button>
                </form>
              )}
            </Card>
            <div className="osplit">
              {["cloud", "team"].map((k) => (
                <Card key={k} title={k === "cloud" ? "云厂商归因" : "团队分摊"}>
                  {group(k).map(([v, n]) => (
                    <div key={v} className="cost">
                      <span>{v}</span>
                      <progress
                        max={Math.max(
                          1,
                          ...group(k).map((x) => Math.abs(Number(x[1]))),
                        )}
                        value={Math.abs(Number(n))}
                      />
                      <b>{money(n)}</b>
                    </div>
                  ))}
                </Card>
              ))}
            </div>
            <Card title="明细追溯">
              <input
                placeholder="搜索资源或团队"
                value={q}
                onChange={(e) => Q(e.target.value)}
              />
              <Table
                heads={["云", "资源", "团队", "类型", "金额"]}
                rows={lines
                  .filter(filter)
                  .slice(0, 200)
                  .map((x) => [
                    x.cloud,
                    x.resource,
                    x.team,
                    x.shared ? "共享" : "直接",
                    money(x.cents),
                  ])}
              />
              <small>最多展示 200 条明细</small>
            </Card>
          </>
        );
      }
      case "知识库":
        return (
          <>
            <Card
              title="知识搜索"
              action={
                <button onClick={() => modal("资料库")}>
                  文档与长期记忆 ↗
                </button>
              }
            >
              <form
                className="oline"
                onSubmit={(e) => {
                  e.preventDefault();
                  act(async () => {
                    H(await api(path + "/search", { q }));
                    LS(true);
                  });
                }}
              >
                <input
                  required
                  placeholder="搜索项目文档、记忆、资源和运行手册"
                  value={q}
                  onChange={(e) => Q(e.target.value)}
                />
                <button className="on">搜索</button>
              </form>
              {lastSearch && !hits.length && (
                <p>没有匹配的资料。请更换关键词或先添加项目文档。</p>
              )}
              {hits.map(([score, name, body], i) => (
                <div key={i}>
                  <b>
                    {name} · 相关度 {score.toFixed(2)}
                  </b>
                  <p>{body}</p>
                  <button
                    onClick={() =>
                      ask(
                        "结合资料「" + name + "」回答：" + q + "\n" + body,
                        "Ops Agent",
                      )
                    }
                  >
                    引用并提问 ↗
                  </button>
                </div>
              ))}
            </Card>
            <Card title="企业资源登记">
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  let form = e.currentTarget;
                  act(async () => {
                    await api(
                      path + "/resources",
                      Object.fromEntries(new FormData(form)),
                    );
                    form.reset();
                    await load();
                  });
                }}
              >
                <input
                  required
                  name="name"
                  placeholder="资源名称，如支付服务 / 生产集群"
                />
                <textarea
                  required
                  name="body"
                  placeholder="负责人、环境、文档地址、依赖与排障步骤。不要填写凭据。"
                />
                <button className="primary">保存到项目</button>
              </form>
              {d.resources.map((x) => (
                <div key={x.id}>
                  <h5>{x.name}</h5>
                  <p>{x.body}</p>
                  <button
                    onClick={() => {
                      if (confirm("移除该资源？"))
                        act(async () => {
                          await api(path + "/resources", { remove: x.id });
                          await load();
                        });
                    }}
                  >
                    移除
                  </button>
                </div>
              ))}
            </Card>
          </>
        );
      case "专家与技能":
        return (
          <>
            <div className="oline">
              {["助理", "调用技能", "连接器", "模型中心"].map((x) => (
                <button key={x} onClick={() => modal(x)}>
                  {x} ↗
                </button>
              ))}
            </div>
            <div className="osplit">
              {Object.entries(d.profiles).map(([name, body]) => (
                <Card key={name} title={name}>
                  <p>{String(body)}</p>
                  <button onClick={() => ask("", name)}>
                    发起对话 <ArrowUpRight />
                  </button>
                </Card>
              ))}
            </div>
            <p>
              当前项目的长期记忆与最近十条对话参与模型上下文。专家使用角色指令，共享当前模型。
              {d.vault
                ? "已配置加密主密钥。"
                : "未配置加密主密钥，模型凭据仅保留在内存。"}
            </p>
          </>
        );
    }
  };
  return (
    <main className="ops">
      <div className="otop">
        <div>
          <small>{project.name}　/　opscopilot</small>
          <h2>{page}</h2>
        </div>
        <div className="oline">
          {["运维总览", "告警与链路"].includes(page) && (
            <small>
              {d.at ? d.source + " · " + fmt(d.at) : "暂无采集数据"}
            </small>
          )}
          <button onClick={() => act(load)} title="重新读取项目">
            <RefreshCw />
          </button>
          <button className="on" onClick={() => ask("", "Ops Agent")}>
            <Plus />
            新建任务
          </button>
        </div>
      </div>
      {children}
      {busy && <p>正在读取…</p>}
      {error && <p role="alert">{error}</p>}
      {view()}
    </main>
  );
}
