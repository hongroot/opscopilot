import TraceView from "./TraceView";
import React, { useEffect, useState } from "react";
import { ArrowUpRight, RefreshCw, X, ShipWheel } from "lucide-react";
import "./centers.css";
const hubs = [
  ["DBHub", "数据库与缓存", "dbhub_instances", "#087c79", "DBHub"],
  [
    "Observability Hub",
    "指标、日志与链路",
    "observe_trace",
    "#ca6024",
    "Grafana",
    "Prometheus",
    "Loki",
    "OpenTelemetry",
    "Tempo",
    "ELK",
  ],
  [
    "Kubernetes Hub",
    "多云集群与工作负载",
    "k8s_clusters",
    "#305dd3",
    "Kubernetes",
    "Rancher",
    "Karmada",
  ],
  [
    "Cloud Hub",
    "云账号、资源与账单",
    "cloud_costs",
    "#7150c8",
    "华为云 CCE",
    "AWS EKS",
    "Google GKE",
    "阿里云 ACK",
    "腾讯云 TKE",
    "火山引擎 VKE",
  ],
  ["Jenkins MCP", "构建与变更", "jenkins_builds", "#b44d38", "Jenkins"],
  ["禅道 MCP", "缺陷与工单", "zentao_issues", "#2464b6", "禅道"],
];
export function Mark({ i }) {
  if (i === 4) return <img width="35" height="40" src="/jenkins.svg" alt="" />;
  const color = hubs[i][3];
  return (
    <svg width="42" height="42" viewBox="0 0 48 48" fill="none" aria-hidden>
      {i === 0 ? (
        <>
          {[25, 16, 7].map((y, j) => (
            <g key={y}>
              <path
                d={`M6 ${y + 5}v6c0 10 36 10 36 0v-6`}
                fill={["#075b62", "#008780", "#0bb9a3"][j]}
              />
              <ellipse
                cx="24"
                cy={y + 5}
                rx="18"
                ry="6.7"
                fill={j === 2 ? "#54dec1" : "white"}
              />
            </g>
          ))}
        </>
      ) : i === 1 ? (
        <g strokeWidth="5" strokeLinecap="round">
          <path d="M5 21a19 19 0 0 1 36-6" stroke="#ffae40" />
          <path d="M7 34a19 19 0 0 0 36-8" stroke="#ee642c" />
          <path
            d="M5 27h10l5-12 6 18 5-11h11"
            stroke={color}
            strokeWidth="3.5"
            strokeLinejoin="round"
          />
        </g>
      ) : i === 2 ? (
        <>
          <path d="M24 2 41 10 46 29 34 45H14L2 29 7 10Z" fill="#376ee9" />
          <ShipWheel
            x="7"
            y="7"
            width="34"
            height="34"
            color="white"
            strokeWidth="1.7"
          />
        </>
      ) : i === 3 ? (
        <>
          <path
            d="M11 37C-1 36-2 18 11 16 18-3 44 6 40 25L31 37Z"
            fill="#a695ff"
          />
          <path d="M9 37 23 21C34 7 52 22 43 33Q40 37 34 37Z" fill="#6950dd" />
          <path
            d="m17 30 10-11 6 7"
            stroke="white"
            strokeWidth="3.5"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </>
      ) : (
        <>
          <rect x="3" y="3" width="42" height="42" rx="13" fill="#236dd0" />
          <path d="M11 13h26L22 28h-9l10-9H11Z" fill="white" />
          <path d="M37 35H11l15-15h9L25 29h12Z" fill="#6ff0eb" />
        </>
      )}
    </svg>
  );
}
export default function Centers({ api, open }) {
  const [i, I] = useState(-1),
    [d, D] = useState<any>(),
    [error, E] = useState(""),
    [version, V] = useState(0),
    [env, S] = useState("prod");
  useEffect(() => {
    let active = true;
    D(null);
    E("");
    api("/demo-hubs/" + env)
      .then((x) => {
        if (active) D(x.tools);
      })
      .catch((e) => {
        if (active) E(e.message);
      });
    return () => {
      active = false;
    };
  }, [env, version]);
  const prod = env === "prod",
    row = i >= 0 ? hubs[i] : null;
  function metric(k) {
    const r = d[hubs[k][2]].rows;
    return [
      () => r[0][2] + "% 连接占用",
      () => r[0][3] + " · P99",
      () =>
        r.length +
        " 集群 · " +
        r.filter((x) => x[3] !== "4/4").length +
        " 异常",
      () =>
        "¥" +
        r.reduce((s, x) => s + x[3], 0).toLocaleString("en-US") +
        " / 本月",
      () => r[0][0] + " · " + r[0][3],
      () => r.filter((x) => x[4] !== "已通过").length + " 待跟进",
    ][k]();
  }
  const detail = row && d?.[row[2]];
  return (
    <div className="centers">
      <div className="chead">
        <strong>管理中心</strong>
        <span>模拟数据</span>
        <small>
          订单中心 ·{" "}
          {prod ? "orders.example.com" : "staging.orders.example.com"}
        </small>
        <div>
          {["生产", "预发"].map((v, k) => (
            <button
              key={v}
              aria-pressed={prod === !k}
              onClick={() => S(k ? "staging" : "prod")}
            >
              {v}
            </button>
          ))}
        </div>
        <button aria-label="重新调用模拟工具" onClick={() => V(version + 1)}>
          <RefreshCw size={15} />
        </button>
      </div>
      <div className="cgrid">
        {hubs.map(([title, desc, key, color], k) => (
          <button
            key={key}
            style={{ "--ink": color } as any}
            className={"cblock " + (k > 3 ? "compact" : "")}
            aria-pressed={k === i}
            onClick={() => I(k === i ? -1 : k)}
          >
            <Mark i={k} />
            <div>
              <strong>{title}</strong>
              <small>{desc}</small>
            </div>
            <b>{d ? metric(k) : "—"}</b>
            <ArrowUpRight size={15} />
          </button>
        ))}
      </div>
      {error && <p role="alert">{error}</p>}
      {detail && (
        <div className="cdetail">
          <div className="chead">
            <strong>{row[0]}</strong>
            <small>
              {row[2]} · {env}
            </small>
            <button aria-label="关闭详情" onClick={() => I(-1)}>
              <X size={17} />
            </button>
          </div>
          <div style={{ overflowX: "auto" }}>
            <table>
              <thead>
                <tr>
                  {detail.columns.map((v) => (
                    <th key={v}>{v}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {detail.rows.map((r, j) => (
                  <tr key={j}>
                    {r.map((v, l) => (
                      <td key={l}>{v}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p>{detail.note}</p>
          {i < 2 && (
            <TraceView
              key={env + i}
              env={env}
              api={api}
              db={i === 0}
              traces={d.trace_evidence.traces}
            />
          )}
          <div className="cactions">
            配置真实连接{" "}
            {row.slice(4).map((n) => (
              <button key={n} onClick={() => open(n)}>
                {n} ↗
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
