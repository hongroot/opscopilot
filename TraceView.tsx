import React, { useState } from "react";
import "./traceview.css";
export default function TraceView({ traces, api, env, db }) {
  const [index, I] = useState(db ? 1 : 0),
    [span, S] = useState(-1),
    [response, R] = useState<any>(),
    [busy, B] = useState(false);
  const t = traces[index],
    total = t.spans[0].duration;
  const choose = (id) => S(id === span ? -1 : id);
  const depth = (s) => (s.parent === null ? 0 : 1 + depth(t.spans[s.parent]));
  const logs = t.logs.filter((l) => span < 0 || l.span === span);
  async function analyze() {
    B(true);
    R(null);
    try {
      R(await api("/demo-analysis/" + env + "/" + t.id, {}));
    } catch (e) {
      R({ text: e.message });
    } finally {
      B(false);
    }
  }
  return (
    <div className="tracedemo">
      <div className="trtools">
        <strong>链路跟踪图</strong>
        {traces.map((v, i) => (
          <button
            key={v.id}
            disabled={busy}
            aria-pressed={index === i}
            onClick={() => {
              I(i);
              S(-1);
              R(null);
            }}
          >
            {v.id} · {v.spans[0].duration} ms
          </button>
        ))}
      </div>
      <small>
        模拟数据　{t.time}　{t.spans.length} 个 Span　{t.logs.at(-1).message}
        　点击节点筛选日志
      </small>
      <div className="water">
        <div className="tick">
          <span>服务 / 操作</span>
          <span>0</span>
          <span>{total / 2} ms</span>
          <span>{total} ms</span>
        </div>
        {t.spans.map((s) => (
          <button
            key={s.id}
            aria-pressed={span === s.id}
            onClick={() => choose(s.id)}
            className="spanrow"
            title={s.op + " · 起点 " + s.start + " ms"}
          >
            <span style={{ paddingLeft: depth(s) * 10 }}>
              {depth(s) > 0 ? "└ " : ""}
              {s.service} · {s.op}
            </span>
            <div>
              <i
                style={{
                  left: (s.start / total) * 100 + "%",
                  width: (s.duration / total) * 100 + "%",
                  background: s.failed
                    ? "#e66855"
                    : s.service === "MySQL"
                      ? "#7863d6"
                      : "#129b89",
                }}
              />
            </div>
            <b>{s.duration} ms</b>
          </button>
        ))}
      </div>
      <div className="trtools">
        <strong>日志 · {logs.length}</strong>
        {span >= 0 && <button onClick={() => S(-1)}>清除筛选</button>}
      </div>
      <div className="termlog">
        {logs.length
          ? logs.map((l) => (
              <div key={l.span}>
                <time>+{l.offset}ms</time>
                <b className={l.level}>{l.level}</b> {t.spans[l.span].service}　
                {l.message}
              </div>
            ))
          : "该节点没有独立日志"}
      </div>
      <h4>MySQL 查询 · 模拟慢查询阈值 200 ms</h4>
      {!t.queries.length && (
        <p>获取连接超时，未执行 SQL。切换到 trace-480 查看同一时段的慢查询。</p>
      )}
      {t.queries.map((q) => (
        <div key={q.span} className="sqlbox" data-focus={span === q.span}>
          <button onClick={() => choose(q.span)}>
            Span {q.span} · {q.slow ? "慢查询" : "正常"} · {q.ms} ms
          </button>{" "}
          扫描 {q.examined.toLocaleString()} 行 / 返回 {q.rows} 行
          <pre>{q.sql}</pre>
        </div>
      ))}
      <div className="trtools">
        <button disabled={busy} onClick={analyze}>
          {busy ? "分析中…" : "用 DeepSeek 分析此链路"}
        </button>
        <a
          href="https://platform.deepseek.com/api_keys"
          target="_blank"
          rel="noreferrer"
        >
          创建 API Key ↗
        </a>
      </div>
      <small>仅发送当前模拟链路、日志与 SQL，按 API 用量计费。</small>
      {response && (
        <pre>
          {response.model} {response.text}
        </pre>
      )}
    </div>
  );
}
