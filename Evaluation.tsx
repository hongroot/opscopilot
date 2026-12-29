import React, { useState } from "react";
import catalog from "./specialists.json";
const cases = [
  ["Kubernetes Pod 无法调度", "Kubernetes 专家"],
  ["如何设计 SLO 和错误预算", "SRE 专家"],
  ["分析 Redis 热Key", "Redis 专家"],
  ["分析 JVM 线程阻塞", "Java 高级开发"],
  ["对比 vLLM 和 SGLang 推理", "大模型推理专家"],
  ["Flink 流处理延迟", "大数据架构师"],
  ["检查 IAM 和 RBAC", "云安全专家"],
  ["Playwright 回归测试", "自动化测试专家"],
  ["梳理产品 PRD", "高级产品经理"],
  ["技术选型和技术战略", "CTO 技术决策专家"],
];
export default function Evaluation({ api, project, tasks }) {
  const key = "evaluation:" + project;
  const [extra, set] = useState<string[][]>(() =>
    JSON.parse(localStorage.getItem(key) || "[]"),
  );
  const [results, R] = useState<string[][]>([]),
    [busy, B] = useState(false),
    [error, E] = useState("");
  const [question, Q] = useState(""),
    [name, N] = useState(catalog[0][0]);
  const tests = [...cases, ...extra];
  const answers = tasks.flatMap((t) =>
    t.messages
      .map((m, i) => ({ m, q: t.messages[i - 1] }))
      .filter(
        (x) =>
          x.m.role === "assistant" &&
          x.q?.role === "user" &&
          x.m.status === "completed" &&
          x.m.content,
      ),
  );
  const [index, I] = useState(0),
    [criteria, C] = useState(() => localStorage.getItem(key + ":points") || "");
  const points = Array.from(
    new Set(
      criteria
        .split(/[，,、\n]/)
        .map((x) => x.trim())
        .filter(Boolean),
    ),
  );
  const answer = answers[index]?.m.content || "";
  const hit = (x: string) => answer.toLowerCase().includes(x.toLowerCase());
  const save = (rows: string[][]) => {
    localStorage.setItem(key, JSON.stringify(rows));
    set(rows);
    R([]);
  };
  async function run() {
    B(true);
    E("");
    R([]);
    try {
      const rows = [];
      for (const [body] of tests) {
        const rec = await api("/dispatch", { name: "评测", body });
        rows.push(rec.map((x) => x.name));
      }
      R(rows);
    } catch (e) {
      E(String(e));
    } finally {
      B(false);
    }
  }
  return (
    <div className="eval">
      <h2>专家评测</h2>
      <p>
        使用当前推荐规则回放测试，不调用模型。自定义用例保存在此浏览器的当前项目中。
      </p>
      <section>
        <h3>调度测试 · {tests.length} 条用例</h3>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (question.trim()) {
              save([...extra, [question.trim(), name]]);
              Q("");
            }
          }}
        >
          <input
            aria-label="测试问题"
            maxLength={500}
            placeholder="输入真实任务描述"
            value={question}
            onChange={(e) => Q(e.target.value)}
          />
          <select
            aria-label="预期专家"
            value={name}
            onChange={(e) => N(e.target.value)}
          >
            {catalog.map((x) => (
              <option key={x[0]}>{x[0]}</option>
            ))}
          </select>
          <button disabled={busy || !question.trim()}>添加用例</button>
          <button type="button" disabled={busy} onClick={run}>
            {busy ? "评测中…" : "运行评测"}
          </button>
        </form>
        {error && <p role="alert">{error}</p>}
        {results.length > 0 && (
          <div role="status">
            首选命中 {results.filter((x, i) => x[0] === tests[i][1]).length} /{" "}
            {tests.length}　前四命中{" "}
            {results.filter((x, i) => x.includes(tests[i][1])).length} /{" "}
            {tests.length}
          </div>
        )}
        <div className="eval-table">
          <table>
            <thead>
              <tr>
                <th>测试问题</th>
                <th>预期专家</th>
                <th>实际首选</th>
                <th>排名</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {tests.map(([q, n], i) => (
                <tr key={i}>
                  <td>{q}</td>
                  <td>{n}</td>
                  <td>{results[i]?.[0] || "—"}</td>
                  <td>
                    {!results[i] ? "—" : results[i].indexOf(n) + 1 || "未命中"}
                  </td>
                  <td>
                    {i >= cases.length && (
                      <button
                        disabled={busy}
                        onClick={() =>
                          save(extra.filter((_, j) => j !== i - cases.length))
                        }
                      >
                        移除
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
      <section>
        <h3>历史回答 · 要点覆盖率</h3>
        {answers.length ? (
          <>
            <select
              aria-label="选择回答"
              value={index}
              onChange={(e) => I(+e.target.value)}
            >
              {answers.map(({ q }, i) => (
                <option key={i} value={i}>
                  {q.expert || "助理"} · {q.content.slice(0, 55)}
                </option>
              ))}
            </select>
            <input
              placeholder="填写预期要点，用逗号分隔"
              value={criteria}
              onChange={(e) => {
                C(e.target.value);
                localStorage.setItem(key + ":points", e.target.value);
              }}
            />
            {points.length > 0 && (
              <div role="status">
                覆盖 {points.filter(hit).length} / {points.length}　
                {points.map((x) => (
                  <span key={x}>
                    {hit(x) ? "✓" : "缺少"} {x}　
                  </span>
                ))}
              </div>
            )}
            <details>
              <summary>核对回答原文</summary>
              <pre>{answer}</pre>
            </details>
            <p>按文本匹配，不判断否定、语义或事实正确性。请结合原文复核。</p>
          </>
        ) : (
          <p>当前项目还没有已完成的回答。</p>
        )}
      </section>
    </div>
  );
}
