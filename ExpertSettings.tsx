import React, { useState } from "react";
import catalog from "./specialists.json";
import teams from "./teams.json";
export function profile(project, name) {
  return JSON.parse(
    localStorage.getItem("expert:" + project + ":" + name) || "{}",
  );
}
export function ExpertSettings({ project, name, db, groups, tasks, close }) {
  const [p, set] = useState(() => profile(project, name));
  const change = (key, v) => set({ ...p, [key]: v });
  const messages = tasks.flatMap((t) =>
    t.messages.filter(
      (m, i) => m.role === "assistant" && t.messages[i - 1]?.expert === name,
    ),
  );
  const runs = messages.filter((m) => m.seconds != null);
  const tokens = messages.filter((m) => m.tokens != null);
  const total = tokens.reduce((n, m) => n + m.tokens, 0);
  const team = teams[name];
  return (
    <dialog
      className="expert-editor"
      ref={(el) => {
        if (el && !el.open) el.showModal();
      }}
      onCancel={close}
    >
      <b>
        {name}
        <button title="关闭配置" onClick={close}>
          ×
        </button>
      </b>
      <p>
        {team
          ? team.join(" · ")
          : catalog.find((x) => x[0] === name)?.[4] ||
            db.expert.find((x) => x.name === name)?.body}
      </p>
      <p>
        当前项目 · {messages.length} 次回复 ·{" "}
        {messages.filter((m) => m.status === "completed").length} 次完成 ·
        平均耗时{" "}
        {runs.length
          ? (runs.reduce((n, m) => n + m.seconds, 0) / runs.length).toFixed(1) +
            " 秒"
          : "暂无"}{" "}
      </p>
      <p>
        {tokens.length
          ? "已上报 " +
            total +
            " tokens · 估算费用 " +
            (p.rate
              ? "¥" + ((total * p.rate) / 1000000).toFixed(4)
              : "未填单价")
          : "暂无模型用量数据"}
      </p>
      {team && (
        <details open className="review-choice">
          <summary>成员模型分配</summary>
          <p>
            发送时，每位成员会收到任务和本轮上下文。主模型负责汇总。本地模式不发起评审，缺失的指定模型会跳过并记入执行日志。
          </p>
          {team.map((n) => (
            <label key={n}>
              {n}
              <select
                aria-label={n + "评审模型"}
                value={p.reviewers?.[n] || ""}
                onChange={(e) =>
                  change("reviewers", { ...p.reviewers, [n]: e.target.value })
                }
              >
                <option value="">跟随主模型</option>
                {Object.entries({ ...db.models, ...db.review_models }).map(
                  ([id, m]) => (
                    <option key={id} value={id} disabled={!m}>
                      {db.chat_sources?.[id] || id} · {String(m || "未配置")}
                    </option>
                  ),
                )}
                {p.reviewers?.[n] &&
                  !db.models[p.reviewers[n]] &&
                  !db.review_models?.[p.reviewers[n]] && (
                    <option disabled value={p.reviewers[n]}>
                      不可用 · {p.reviewers[n]}
                    </option>
                  )}
              </select>
            </label>
          ))}
        </details>
      )}
      <label>
        综合单价（元 / 百万 tokens）
        <input
          type="number"
          min="0"
          step="any"
          value={p.rate || ""}
          onChange={(e) => change("rate", Math.max(0, +e.target.value))}
        />
      </label>
      <label>
        默认模式
        <select
          value={p.mode || ""}
          onChange={(e) => change("mode", e.target.value)}
        >
          <option value="">跟随工作台</option>
          <option>本地</option>
          {Object.keys(db.models).map((m) => (
            <option key={m} disabled={!db.models[m]} value={m}>
              {db.chat_sources?.[m] || m} · {db.models[m] || "未配置"}
            </option>
          ))}
        </select>
      </label>
      <p>新任务默认只读，可在输入框下方单独授权。</p>
      <label>
        默认技能
        <select
          value={p.skill || ""}
          onChange={(e) => change("skill", e.target.value)}
        >
          <option value="">无</option>
          {[...groups.flat(), ...db.skill.map((x) => x.name)].map((x) => (
            <option key={x}>{x}</option>
          ))}
        </select>
      </label>
      <label>
        补充指令与工作流程
        <textarea
          maxLength={1200}
          placeholder="例如：先列证据，再给出验证步骤"
          value={p.guidance || ""}
          onChange={(e) => change("guidance", e.target.value)}
        />
      </label>
      <label>
        历史消息数（0–10）
        <input
          type="number"
          min="0"
          max="10"
          value={p.turns ?? 10}
          onChange={(e) =>
            change(
              "turns",
              Math.max(0, Math.min(10, Math.floor(+e.target.value))),
            )
          }
        />
      </label>
      {["memory", "knowledge"].map((k, i) => (
        <label key={k}>
          <input
            type="checkbox"
            checked={p[k] !== false}
            onChange={(e) => change(k, e.target.checked)}
          />
          {i ? "检索项目知识库" : "使用项目长期记忆"}
        </label>
      ))}
      <p>外部 MCP 服务 · 仅在需确认模式逐次审批</p>
      {db.servers.length ? (
        db.servers.map((n) => (
          <label key={n}>
            <input
              type="checkbox"
              checked={(p.mcp ?? db.servers).includes(n)}
              onChange={(e) =>
                change(
                  "mcp",
                  db.servers.filter((x) =>
                    x === n
                      ? e.target.checked
                      : (p.mcp ?? db.servers).includes(x),
                  ),
                )
              }
            />
            {n}
          </label>
        ))
      ) : (
        <p>尚未配置服务</p>
      )}
      <button
        className="primary"
        onClick={() => {
          localStorage.setItem(
            "expert:" + project + ":" + name,
            JSON.stringify(p),
          );
          close();
        }}
      >
        保存到此浏览器 · 下次召唤生效
      </button>
    </dialog>
  );
}
export function Router({ api, ask, busy }) {
  const [text, T] = useState(""),
    [results, R] = useState([]),
    [error, E] = useState("");
  return (
    <div className="dispatch">
      <h2>智能调度</h2>
      <p>按任务关键词推荐专家。选择后可编辑任务，发送前不会调用模型。</p>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          try {
            R(await api("/dispatch", { name: "推荐", body: text }));
            E("");
          } catch (e) {
            E(String(e));
          }
        }}
      >
        <textarea
          value={text}
          required
          maxLength={16000}
          placeholder="例如：分析 Kubernetes 集群中的 Redis 热 Key"
          onChange={(e) => {
            T(e.target.value);
            R([]);
          }}
        />
        <button disabled={!text.trim()} className="primary">
          推荐专家
        </button>
      </form>
      {error}
      {results.map((x) => (
        <button key={x.name} disabled={busy} onClick={() => ask(text, x.name)}>
          {x.name}
          <small>{x.reason}</small> →
        </button>
      ))}
      <h3>跨领域协作</h3>
      <p>
        模型模式将任务和上下文分别交给各成员评审，再由当前模型汇总，按多次调用计费。本地模式仅展示分工和资料。
      </p>
      {Object.entries(teams).map(([name, names]) => (
        <button key={name} disabled={busy} onClick={() => ask(text, name)}>
          {name}
          <small>{names.join(" · ")}</small>
        </button>
      ))}
    </div>
  );
}
