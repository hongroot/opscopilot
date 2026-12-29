import React, { useEffect, useState } from "react";
import {
  FileCode2,
  FileText,
  Download,
  ChevronRight,
  Clock3,
  ArrowLeft,
  CheckCircle2,
  Play,
  Pause,
  Square,
  GitCompareArrows,
} from "lucide-react";
const names = {
  running: "执行中",
  pausing: "等待暂停",
  paused: "已暂停",
  approval: "待审批",
  completed: "已完成",
  cancelled: "已取消",
  failed: "失败",
  interrupted: "服务中断",
};
const time = (t) =>
  new Date(t * 1000).toLocaleString("zh-CN", { hour12: false });
export function Runs({ api, project, go, reuse, refresh, busy }) {
  const [rows, set] = useState<any[]>([]),
    [q, Q] = useState(""),
    [status, S] = useState(""),
    [detail, D] = useState("");
  const load = async () => set(await api("/executions/" + project));
  useEffect(() => {
    load();
    let timer = setInterval(load, 1800);
    return () => clearInterval(timer);
  }, [project]);
  const visible = rows.filter(
    (x) => (!status || x.status === status) && x.name.includes(q),
  );
  async function action(path) {
    await api(path, {});
    await load();
    await refresh();
  }
  return (
    <section className="runs">
      <div className="pair">
        <input
          placeholder="搜索最近 100 次执行"
          value={q}
          onChange={(e) => Q(e.target.value)}
        />
        <select value={status} onChange={(e) => S(e.target.value)}>
          <option value="">全部状态</option>
          {Object.entries(names).map(([k, n]) => (
            <option key={k} value={k}>
              {n}
            </option>
          ))}
        </select>
      </div>
      {!visible.length && (
        <p>暂无匹配的执行记录。发送一条任务后，进度会显示在这里。</p>
      )}
      {visible.map((x) => (
        <section className="run-card" key={x.id}>
          <button onClick={() => D(x.id === detail ? "" : x.id)}>
            <span className={"pill " + x.status}>{names[x.status]}</span>
            <span>{x.name}</span>
            <ChevronRight />
          </button>
          <small>
            {time(x.started)} · {x.scheduled ? "自动化" : "手动"} ·{" "}
            {x.steps.length} 条事件
          </small>
          {detail === x.id && (
            <>
              <div className="timeline">
                {x.steps.map((s, i) => (
                  <div key={i}>
                    <time>{time(s.at).split(" ").pop()}</time>
                    {s.label}
                  </div>
                ))}
              </div>
              {x.approval && (
                <>
                  <pre>
                    {x.approval.tool +
                      "\n" +
                      JSON.stringify(x.approval.args, null, 2)}
                  </pre>
                  <div className="line">
                    <button
                      onClick={() =>
                        action("/confirm/" + x.approval.id + "/false")
                      }
                    >
                      拒绝
                    </button>
                    <button
                      onClick={() => {
                        if (confirm("确认批准以上工具参数？"))
                          action("/confirm/" + x.approval.id + "/true");
                      }}
                    >
                      批准执行
                    </button>
                  </div>
                </>
              )}
              {!x.ended && (
                <p>暂停将在下一个执行阶段生效，已提交的工具调用不会撤销。</p>
              )}
              <div className="line">
                {x.ended ? (
                  <>
                    <button
                      disabled={busy}
                      onClick={async () => {
                        await refresh();
                        go(x.thread);
                      }}
                    >
                      查看对话
                    </button>
                    <button disabled={busy} onClick={() => reuse(x.request)}>
                      载入为新任务
                    </button>
                  </>
                ) : (
                  <>
                    {x.status !== "approval" && (
                      <button
                        onClick={() =>
                          action(
                            "/control/" +
                              x.thread +
                              "/" +
                              (x.status === "running" ? "pause" : "resume"),
                          )
                        }
                      >
                        {x.status === "running" ? (
                          <>
                            <Pause />
                            暂停
                          </>
                        ) : (
                          <>
                            <Play />
                            继续
                          </>
                        )}
                      </button>
                    )}
                    <button onClick={() => action("/stop/" + x.thread)}>
                      <Square />
                      停止
                    </button>
                  </>
                )}
              </div>
            </>
          )}
        </section>
      ))}
    </section>
  );
}

export function ModelPanel({ api, refresh, activate }) {
  const [p, P] = useState<any>({ base: "", fast: "", deep: "", key: "" }),
    [note, N] = useState(""),
    [wait, W] = useState(false);
  useEffect(() => {
    api("/provider").then((x) => {
      P(x.base || x.fast ? { ...x, key: "" } : {...x,base:"https://api.deepseek.com",fast:"deepseek-flash",deep:"",key:""});
      if (x.temporary) N("当前使用临时配置。修改时请重新输入密钥。");
    });
  }, []);
  async function apply(op) {
    W(true);
    N("");
    try {
      if (op === "reset") {
        let x = await api("/provider", undefined, "DELETE");
        P({ ...x, key: "" });
        N("已恢复服务器配置");
      } else if (op === "test") {
        let x = await api("/provider/check", p);
        N("流式连接测试通过 · " + x.tested.join("、") + " · 点击启用配置后生效");
      } else {
        if (!confirm("新配置会影响后续模型任务，包括定时任务。确定启用？"))
          return;
        await api("/provider", p);
        P({ ...p, key: "" });
        activate();
        N("已启用并切换至快速模型 · " + p.fast);
      }
      await refresh();
    } catch (e) {
      N(e.message);
    } finally {
      W(false);
    }
  }
  return (
    <div className="models">
      <p>
        支持 OpenAI
        兼容的流式对话接口。默认仅保留在内存中。启用加密存储后可在重启时恢复。
      </p>
      <div className="line">
        {Object.entries({
          OpenAI: "https://api.openai.com/v1",
          DeepSeek: "https://api.deepseek.com",
          通义千问: "https://dashscope.aliyuncs.com/compatible-mode/v1",
          Ollama: "http://127.0.0.1:11434/v1",
        }).map(([k, v]) => (
          <button
            key={k}
            onClick={() =>
              P({ secure: p.secure, base: v, key: "", fast: k==="DeepSeek"?"deepseek-flash":k==="OpenAI"?"gpt-4.1-mini":"", deep: "" })
            }
          >
            {k}
          </button>
        ))}
      </div>
      {Object.entries({
        base: "接口根地址",
        fast: "快速模型 ID",
        deep: "深度模型 ID（留空沿用快速）",
        key: "API Key（本机服务可留空）",
      }).map(([k, label]) => (
        <label key={k}>
          {label}
          <input
            autoComplete="off"
            type={k === "key" ? "password" : "text"}
            value={p[k]}
            onChange={(e) =>
              P({
                ...p,
                [k]: e.target.value,
                ...(k === "base" ? { key: "" } : {}),
              })
            }
          />
        </label>
      ))}
      <label>
        <input
          type="checkbox"
          style={{ width: "auto" }}
          disabled={!p.secure}
          checked={!!p.persist}
          onChange={(e) => P({ ...p, persist: e.target.checked })}
        />{" "}
        加密保存配置 {p.secure ? "" : "（服务端尚未设置 OPS_MASTER_KEY）"}
      </label>
      <p>
        {p.base==="https://api.deepseek.com" && <a href="https://platform.deepseek.com/api_keys" target="_blank" rel="noreferrer">获取 DeepSeek API Key ↗　</a>}测试将向上方地址发送简短请求，可能计费。Ollama 地址指向运行后端的电脑。
      </p>
      <div className="line">
        <button
          disabled={wait || !p.fast || !p.base}
          onClick={() => apply("test")}
        >
          测试连接
        </button>
        <button
          disabled={wait || !p.fast || !p.base}
          onClick={() => apply("apply")}
        >
          启用配置
        </button>
        <button disabled={wait} onClick={() => apply("reset")}>
          恢复默认
        </button>
      </div>
      <p role="status">{wait ? "正在处理…" : note}</p>
    </div>
  );
}

export function Files({ api, project, items, initial, refresh, db, upload }) {
  const [file, F] = useState<any>(initial),
    [view, V] = useState<any>(),
    [code, C] = useState(""),
    [instruction, I] = useState(""),
    [diff, D] = useState<any>(),
    [note, N] = useState(""),
    [tests, S] = useState(""),
    [wait, W] = useState(false),
    [q, Q] = useState(""),
    [mode, M] = useState("快速");
  useEffect(() => {
    if (!file) return;
    let stale = false;
    V(null);
    N("");
    I("");
    S("");
    D(null);
    api("/view/" + project + "/" + file.id)
      .then((x) => {
        if (!stale) {
          V(x);
          C(x.body);
        }
      })
      .catch((e) => N(e.message));
    return () => {
      stale = true;
    };
  }, [file?.id]);
  function edit(v) {
    C(v);
    D(null);
    N("");
  }
  async function op(action) {
    if (
      action === "suggest" &&
      !confirm("将当前编辑内容和修改目标发送至所选模型？")
    )
      return;
    if (
      action === "test" &&
      !confirm("在隔离容器运行当前 Python 文件和测试代码？")
    )
      return;
    W(true);
    N("");
    try {
      const data = await api("/review/" + file.id + "/" + action, {
        project,
        code,
        instruction,
        tests,
        mode,
      });
      if (action === "diff") D(data);
      else if (action === "suggest") {
        edit(data.code);
        D(
          await api("/review/" + file.id + "/diff", {
            project,
            code: data.code,
          }),
        );
      } else if (action === "save") {
        await refresh();
        F(data);
      } else N(data.message + (data.output ? "\n" + data.output : ""));
    } catch (e) {
      N(e.message);
    } finally {
      W(false);
    }
  }
  if (!file)
    return (
      <div className="library">
        <div className="line">
          <input
            value={q}
            placeholder="按名称筛选项目文件"
            onChange={(e) => Q(e.target.value)}
          />
          <button onClick={upload}>上传文件</button>
        </div>
        {["项目文件", "生成与修订"].map((title, i) => (
          <section key={title}>
            <h5>{title}</h5>
            {items
              .filter((x) => !!x.path === !!i && x.name.includes(q))
              .map((x) => (
                <button key={x.id} onClick={() => F(x)}>
                  {/\.(ts|js|py|json)$/i.test(x.name) ? (
                    <FileCode2 />
                  ) : (
                    <FileText />
                  )}
                  {x.name}
                  <ChevronRight />
                </button>
              ))}
          </section>
        ))}
        <p>
          打开 Python、JS、TS、JSON、Markdown
          或文本文件可编辑副本和审阅差异。Office 文件提供文字或表格预览。
        </p>
      </div>
    );
  return (
    <section className="filedesk">
      <div className="line">
        <button
          disabled={wait}
          onClick={() => {
            if (
              !view?.editable ||
              view.body === code ||
              confirm("放弃未保存的编辑？")
            )
              F(null);
          }}
        >
          <ArrowLeft />
          全部文件
        </button>
        <strong>{file.name}</strong>
        <a className="download" href={"/api/file/" + file.id}>
          <Download size={16} />
          下载
        </a>
      </div>
      {view?.editable ? (
        <>
          <div className="line">
            <input
              placeholder="描述修改目标，如补充输入校验"
              value={instruction}
              onChange={(e) => I(e.target.value)}
            />
            <select value={mode} onChange={(e) => M(e.target.value)}>
              <option>快速</option>
              <option>深度</option>
            </select>
            <button
              disabled={wait || !db.models[mode] || !instruction.trim()}
              onClick={() => op("suggest")}
            >
              模型修改
            </button>
          </div>
          {!db.models[mode] && (
            <small>启用模型后可生成修改建议。现在可直接编辑下方副本。</small>
          )}
          <textarea
            className="source"
            aria-label="编辑副本"
            disabled={wait}
            spellCheck={false}
            value={code}
            onChange={(e) => edit(e.target.value)}
          />
          <div className="line">
            <button disabled={wait} onClick={() => edit(view.body)}>
              还原
            </button>
            {[".py", ".json"].includes(view.ext) && (
              <button disabled={wait} onClick={() => op("check")}>
                语法检查
              </button>
            )}
            <button disabled={wait} onClick={() => op("diff")}>
              <GitCompareArrows />
              查看差异
            </button>
            <button
              className="commit"
              disabled={wait || !diff?.lines.length}
              onClick={() => op("save")}
            >
              保存为新版本
            </button>
          </div>
          {diff && (
            <>
              <b>
                +{diff.added}　−{diff.removed}
              </b>
              <pre className="changes">
                {diff.lines.map((x, i) => (
                  <span
                    key={i}
                    className={
                      i < 2
                        ? ""
                        : x.startsWith("+")
                          ? "add"
                          : x.startsWith("-")
                            ? "remove"
                            : ""
                    }
                  >
                    {x.replace(/\n$/, "")}
                  </span>
                ))}
              </pre>
            </>
          )}
          {view.ext === ".py" && (
            <details>
              <summary>Python 隔离测试</summary>
              {db.sandbox ? (
                <>
                  <textarea
                    aria-label="测试断言"
                    placeholder="在源文件后执行，例如 assert add(2,3) == 5"
                    value={tests}
                    onChange={(e) => S(e.target.value)}
                  />
                  <button disabled={wait || !tests} onClick={() => op("test")}>
                    运行测试
                  </button>
                </>
              ) : (
                <p>在服务端设置 SANDBOX=1 并准备 Docker 镜像。</p>
              )}
            </details>
          )}
        </>
      ) : view?.rows.length ? (
        <div className="sheet">
          <table>
            <tbody>
              {view.rows.map((row, i) => (
                <tr key={i}>
                  {row.map((v, j) => (
                    <td key={j}>{v}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
          <small>最多预览前 101 行</small>
        </div>
      ) : (
        view && (
          <pre>
            {view.body || "没有可提取的文字"}
            {view.truncated && "…（部分预览）"}
          </pre>
        )
      )}
      {(note || wait) && <pre role="status">{wait ? "正在处理…" : note}</pre>}
    </section>
  );
}
export function Plan({ api, payload, send, models, initial }) {
  const [steps, S] = useState<string[]>(
    initial?.length
      ? initial
      : [
          "梳理需求、现有资料和缺失信息",
          "结合证据完成任务，给出可检查的成果",
          "检查结果和限制，整理最终答复",
        ],
  );
  const [busy, B] = useState(false),
    [note, N] = useState("");
  const local = payload.local || !models[payload.mode];
  async function generate() {
    B(true);
    N("");
    try {
      S(
        (await api("/plan", { prompt: payload.prompt, mode: payload.mode }))
          .steps,
      );
    } catch (e) {
      N(e.message);
    } finally {
      B(false);
    }
  }
  return (
    <div className="plan">
      <h5>{payload.prompt}</h5>
      <p>
        {local ? "本地处理" : models[payload.mode]} · {payload.files.length}{" "}
        个选中附件 · {payload.permission} ·{" "}
        {payload.permission === "只读" ? "不导出" : payload.output}
      </p>
      {local ? (
        <>
          <p>
            本地处理按固定顺序运行。切换至已配置的模型可拆解和编辑任务步骤。
          </p>
          <ol>
            <li>检索当前项目资料和记忆</li>
            <li>汇总表格数据或提取相关文字</li>
            <li>按输出设置保存结果</li>
          </ol>
        </>
      ) : (
        <>
          <p>
            生成计划只发送任务描述。确认后按顺序调用模型，每步可使用上一步结果，最多五步，可能额外计费。
          </p>
          <button onClick={generate} disabled={busy}>
            {busy ? "正在规划…" : "用模型重新规划"}
          </button>
          {steps.map((x, i) => (
            <div className="line" key={i}>
              <span>{i + 1}</span>
              <input
                aria-label={"步骤" + (i + 1)}
                maxLength={500}
                value={x}
                onChange={(e) =>
                  S(steps.map((s, j) => (i === j ? e.target.value : s)))
                }
              />
              <button
                disabled={i === 0}
                onClick={() => {
                  const s = [...steps];
                  [s[i - 1], s[i]] = [s[i], s[i - 1]];
                  S(s);
                }}
              >
                上移
              </button>
              <button
                disabled={steps.length === 1}
                onClick={() => S(steps.filter((s, j) => i !== j))}
              >
                删除
              </button>
            </div>
          ))}
          <button
            disabled={steps.length >= 5}
            onClick={() => S([...steps, ""])}
          >
            ＋ 新增步骤
          </button>
        </>
      )}
      <p>{note}</p>
      <button
        className="primary"
        disabled={busy || (!local && steps.some((x) => !x.trim()))}
        onClick={() => send(local ? [] : steps)}
      >
        按计划执行
      </button>
    </div>
  );
}
