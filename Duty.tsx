import React, { useEffect, useState } from "react";
import {
  Activity,
  UsersRound,
  RefreshCw,
  ImagePlus,
  ArrowLeft,
  LogOut,
} from "lucide-react";
import "./duty.css";
function Review({ x }) {
  const first = x.events[0],
    last = x.events[x.events.length - 1];
  const report = [
    "事件复盘 #" + x.id,
    "上报人 " +
      x.author +
      "　负责人 " +
      x.handler +
      "　处理耗时 " +
      Math.ceil(last[0] - first[0]) +
      " 秒",
    "故障现象",
    x.text,
    "初步建议（未经确认）",
    x.result,
    "修复记录",
    x.events
      .filter((e) => e[2] === "提交验证")
      .map((e) => e[3])
      .join("\n") || "历史事件未单独记录",
    last[2] === "验证通过" ? "人工恢复验证" : "历史处理结论",
    last[3],
    "处理时间线",
    x.events
      .map(([ts, n, a, m]) =>
        [new Date(ts * 1000).toLocaleString(), n, a, m].join(" · "),
      )
      .join("\n"),
  ].join("\n\n");
  return (
    <details>
      <summary>查看复盘报告</summary>
      <pre>{report}</pre>
      <button
        onClick={() => {
          const link = document.createElement("a");
          link.href = URL.createObjectURL(
            new Blob([report], { type: "text/plain;charset=utf-8" }),
          );
          link.download = "incident-" + x.id + ".txt";
          link.click();
          setTimeout(() => URL.revokeObjectURL(link.href), 1000);
        }}
      >
        下载复盘
      </button>
    </details>
  );
}
export default function Duty({ api, session }) {
  const [board, set] = useState({ items: [], model: "" }),
    [people, P] = useState([]),
    [tab, T] = useState("处理中"),
    [err, E] = useState(""),
    [busy, B] = useState(false),
    [pic, I] = useState(""),
    [text, S] = useState(""),
    [vision, V] = useState(false);
  async function load() {
    set(await api("/duty"));
    if (!session.member) P(await api("/members"));
  }
  async function run(fn) {
    if (busy) return;
    B(true);
    E("");
    try {
      await fn();
      await load();
    } catch (e) {
      E(typeof e.message === "string" ? e.message : "请检查输入");
    } finally {
      B(false);
    }
  }
  useEffect(() => {
    run(async () => {});
  }, []);
  function image(f) {
    if (!f) return;
    if (
      !["image/png", "image/jpeg", "image/webp"].includes(f.type) ||
      f.size > 2200000
    )
      return E("请选择 2.2 MB 以内的 PNG、JPEG 或 WebP 截图");
    const r = new FileReader();
    r.onload = () => I(String(r.result));
    r.readAsDataURL(f);
    E("");
  }
  const [query, Q] = useState("");
  let list = board.items.filter(
    (x) =>
      !!x.closed === (tab === "已解决") &&
      ["#" + x.id, x.text, x.author, x.handler, x.result, ...x.events.flat()]
        .join(" ")
        .toLowerCase()
        .includes(query.trim().toLowerCase()),
  );
  return (
    <div role="main" className="duty">
      <header>
        <b>
          <Activity />
          opscopilot
        </b>
        <span>
          {session.account} · {session.member ? "值班成员" : "管理员"}
        </span>
        {!session.member && (
          <button
            onClick={() => {
              location.hash = "";
              location.reload();
            }}
          >
            <ArrowLeft />
            工作台
          </button>
        )}
        <button
          onClick={async () => {
            await api("/session", null, "DELETE");
            location.hash = "";
            location.reload();
          }}
        >
          <LogOut />
          退出
        </button>
      </header>
      <section>
        <h1>团队值班台</h1>
        <nav>
          {["处理中", "已解决", ...(session.member ? [] : ["成员管理"])].map(
            (t) => (
              <button
                key={t}
                className={tab === t ? "on" : ""}
                onClick={() => T(t)}
              >
                {t === "成员管理" && <UsersRound />}
                {t}
              </button>
            ),
          )}
          <button aria-label="刷新" onClick={() => run(async () => {})}>
            <RefreshCw />
          </button>
        </nav>
        {tab !== "成员管理" && (
          <div className="lookup">
            <input
              type="search"
              value={query}
              onChange={(e) => Q(e.target.value)}
              placeholder="搜索事件编号、服务、负责人或处理记录"
            />
            <small>{list.length} 条</small>
          </div>
        )}
        {err && (
          <div role="alert" onClick={() => E("")}>
            {err}　×
          </div>
        )}
        {tab === "成员管理" ? (
          <article>
            <h3>添加值班成员</h3>
            <p>
              成员共享全部值班事件和截图，无权访问管理员工作台。请通过安全渠道分发独立密码。
            </p>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                const f = e.currentTarget;
                run(async () => {
                  await api("/members", Object.fromEntries(new FormData(f)));
                  f.reset();
                });
              }}
            >
              <input
                required
                minLength={2}
                maxLength={100}
                name="account"
                placeholder="成员账号"
              />
              <input
                required
                minLength={10}
                maxLength={256}
                name="password"
                type="password"
                autoComplete="new-password"
                placeholder="密码至少 10 位"
              />
              <button disabled={busy} className="on">
                添加成员
              </button>
            </form>
            {people.map((account) => (
              <footer key={account}>
                {account}
                <button
                  disabled={busy}
                  onClick={() =>
                    confirm("移除成员并注销其所有会话？") &&
                    run(() => api("/revoke", { account }))
                  }
                >
                  移除
                </button>
              </footer>
            ))}
          </article>
        ) : (
          <>
            {tab === "处理中" && (
              <article>
                <textarea
                  maxLength={24000}
                  placeholder="输入故障现象和日志，粘贴监控截图…"
                  value={text}
                  onChange={(e) => S(e.target.value)}
                  onPaste={(e) => image(e.clipboardData.files[0])}
                />
                {pic && (
                  <button onClick={() => I("")}>
                    <img src={pic} width="90" />
                    移除截图
                  </button>
                )}
                <footer>
                  <label>
                    <ImagePlus />
                    添加截图
                    <input
                      hidden
                      type="file"
                      accept="image/png,image/jpeg,image/webp"
                      onChange={(e) => {
                        image(e.target.files[0]);
                        e.target.value = "";
                      }}
                    />
                  </label>
                  {board.model ? (
                    <label>
                      <input
                        type="checkbox"
                        checked={vision}
                        onChange={(e) => V(e.target.checked)}
                      />
                      发送至 {board.model}
                    </label>
                  ) : (
                    <small>本地规则 · 英文 OCR</small>
                  )}
                  <button
                    className="on"
                    disabled={!text.trim() || busy}
                    onClick={() =>
                      run(async () => {
                        await api("/duty", { text, image: pic, vision });
                        I("");
                        S("");
                        V(false);
                      })
                    }
                  >
                    {busy ? "处理中…" : "分析并共享"}
                  </button>
                </footer>
                <small>全团队可见，请先遮盖密钥和敏感数据。</small>
              </article>
            )}
            {!list.length && (
              <p>{query ? "未找到匹配事件" : "暂无" + tab + "事件"}</p>
            )}
            {list.map((x) => (
              <article key={x.id}>
                <strong>
                  #{x.id}　
                  {x.closed
                    ? "已解决"
                    : x.handler
                      ? "负责人 · " + x.handler
                      : "待认领"}
                </strong>
                {x.pending && <span className="verify">待验证</span>}
                <pre>{x.text}</pre>
                {x.picture && (
                  <a
                    href={"/api/duty/" + x.id}
                    target="_blank"
                    rel="noreferrer"
                  >
                    <img
                      loading="lazy"
                      style={{ maxHeight: 180, maxWidth: "100%" }}
                      src={"/api/duty/" + x.id}
                    />
                  </a>
                )}
                <pre className="finding">{x.result}</pre>
                {x.events.map(([ts, n, a, m], i) => (
                  <p key={i}>
                    <small>{new Date(ts * 1000).toLocaleString()}　</small>
                    {n} · {a}　{m}
                  </p>
                ))}
                {x.closed ? (
                  <Review x={x} />
                ) : (
                  <form
                    onSubmit={(e) => {
                      e.preventDefault();
                      const f = e.currentTarget,
                        action =
                          (e.nativeEvent as SubmitEvent).submitter
                            ?.textContent || "留言";
                      run(async () => {
                        await api("/duty/" + x.id, {
                          action,
                          note: new FormData(f).get("note"),
                        });
                        f.reset();
                      });
                    }}
                  >
                    <input
                      name="note"
                      maxLength={2000}
                      placeholder={
                        x.pending
                          ? "填写验证依据，如错误率、探针状态或回归结果"
                          : "留言或记录已采取的修复措施"
                      }
                    />
                    {[
                      "留言",
                      ...(!x.handler
                        ? ["认领"]
                        : x.handler === session.account
                          ? [
                              "交回",
                              ...(x.pending
                                ? ["验证失败", "验证通过"]
                                : ["提交验证"]),
                            ]
                          : []),
                    ].map((a) => (
                      <button key={a} disabled={busy}>
                        {a}
                      </button>
                    ))}
                  </form>
                )}
              </article>
            ))}
          </>
        )}
      </section>
    </div>
  );
}
