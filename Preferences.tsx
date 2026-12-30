import React, { useEffect, useState } from "react";
import {
  Search,
  Settings,
  Keyboard,
  Brain,
  Boxes,
  Network,
  FolderOpen,
  Workflow,
  Send,
  AlarmClock,
  ShieldCheck,
  X,
  ChevronRight,
  Palette,
  Zap,
  RotateCcw,
  Info,
  Mail,
  Check,
  Database,
} from "lucide-react";
import { pages } from "./Ops";
import DataSources from "./DataSources";
import ThemePicker from "./ThemePicker";
import { applyTheme } from "./theme";
import "./preferences.css";

type Channel = {
  name: string;
  desc: string;
  color: string;
  tool: string;
  cfg: string;
  kind: "smtp" | "webhook";
  secret?: boolean;
  report?: boolean;
};
const channels: Channel[] = [
  {
    name: "运维邮箱",
    desc: "通过加密 SMTP 发送邮件",
    color: "#08796c",
    tool: "email_send",
    cfg: "SMTP",
    kind: "smtp",
  },
  {
    name: "企业微信机器人",
    desc: "向企业微信群发送消息",
    color: "#207af1",
    tool: "wecom_post",
    cfg: "WECOM_WEBHOOK",
    kind: "webhook",
  },
  {
    name: "飞书集成",
    desc: "向飞书群发送消息",
    color: "#377bff",
    tool: "feishu_post",
    cfg: "FEISHU_WEBHOOK",
    kind: "webhook",
    secret: true,
  },
  {
    name: "钉钉机器人集成",
    desc: "钉钉群任务通知",
    color: "#069deb",
    tool: "dingtalk_post",
    cfg: "DINGTALK_WEBHOOK",
    kind: "webhook",
    secret: true,
  },
  {
    name: "定时任务推送",
    desc: "定时任务结果推送至服务端指定的群或通用 Webhook",
    color: "#0879ef",
    tool: "report",
    cfg: "REPORT_WEBHOOK",
    kind: "webhook",
    report: true,
  },
];

const smtpDefaults = {
  host: "",
  port: "465",
  user: "",
  password: "",
  from: "",
  to: "",
  security: "ssl",
};
type NavItem = {
  n: string;
  I: any;
  go: string; // tab:<面板> | modal:<弹窗> | nav:<主页面>
  kw?: string;
};
const menu: { group: string; items: NavItem[] }[] = [
  {
    group: "设置",
    items: [
      { n: "通用", I: Settings, go: "tab:通用", kw: "上下文 空闲 重置 版本 数据" },
      { n: "外观", I: Palette, go: "tab:外观", kw: "主题 配色 颜色 皮肤 青绿 靛蓝 深色" },
      { n: "快捷键", I: Keyboard, go: "tab:快捷键", kw: "快捷 按键 J K B" },
    ],
  },
  {
    group: "助理与智能",
    items: [
      { n: "远程通道", I: Send, go: "tab:远程通道", kw: "钉钉 飞书 企微 企业微信 邮箱 SMTP 推送 通知 机器人 webhook" },
      { n: "智能体", I: Boxes, go: "tab:智能体", kw: "经济模式 助理 专家" },
      { n: "运行模式", I: Zap, go: "modal:运行模式", kw: "本地 快速 深度 模型模式" },
      { n: "模型中心", I: Boxes, go: "modal:模型中心", kw: "模型 key provider" },
    ],
  },
  {
    group: "连接与知识",
    items: [
      { n: "数据源", I: Database, go: "tab:数据源", kw: "Loki Jaeger Tempo ELK OpenSearch Prometheus Alertmanager RocketMQ 日志 链路 指标 监控 观测 连接 测试" },
      { n: "设备与连接器", I: Network, go: "modal:连接器", kw: "MCP 连接器 实例" },
      { n: "执行中心", I: Workflow, go: "modal:执行中心", kw: "对话流 执行记录 计划" },
      { n: "资料库", I: Brain, go: "modal:资料库", kw: "记忆 进化 知识 文档" },
      { n: "文件与成果", I: FolderOpen, go: "modal:文件与成果", kw: "导出 附件 成果" },
    ],
  },
  {
    group: "数据与安全",
    items: [
      { n: "执行权限", I: ShieldCheck, go: "modal:执行权限", kw: "只读 完全访问 审批 确认" },
    ],
  },
  {
    group: "运维管理",
    items: pages.map(([name, icon]) => ({
      n: name,
      I: icon,
      go: "nav:" + name,
    })),
  },
];
export function Preferences({
  api,
  modal,
  navigate,
  close,
  db,
  hours,
  setHours,
  enabled,
  setEnabled,
}) {
  const [query, Q] = useState(""),
    [tab, T] = useState<string>(() => {
      // 一次性深链：如定时任务里的「如何配置通知」直达远程通道
      const deep = sessionStorage.getItem("ops-prefs-tab");
      if (deep) sessionStorage.removeItem("ops-prefs-tab");
      return deep || "通用";
    }),
    [guide, G] = useState(false),
    [resetMsg, RMsg] = useState(""),
    [notify, N] = useState<Record<string, any>>({}),
    [cfgName, setCfgName] = useState<string>(""),
    [form, setForm] = useState<Record<string, string>>({}),
    [busy, B] = useState(false),
    [msg, M] = useState<{ ok: boolean; text: string } | null>(null);
  const [economy, Economy] = useState(localStorage.economy === "yes");
  const refreshNotify = () =>
    api("/notify/channels").then(N).catch(() => {});
  useEffect(() => {
    refreshNotify();
  }, []);
  const q = query.trim().toLowerCase();
  const matches = (name: string) => name.toLowerCase().includes(q);
  const hay = (c: Channel) =>
    `${c.name} ${c.desc} ${c.cfg}`.toLowerCase();
  const channelHit = channels.some((c) => hay(c).includes(q));
  const filtered = channels.filter((c) => hay(c).includes(q));
  const change = (n: number) => {
    const h = Math.min(72, Math.max(1, Math.round(n) || 1));
    setHours(h);
    localStorage.contextHours = String(h);
  };
  function openItem(it: NavItem) {
    if (it.go.startsWith("modal:")) modal(it.go.slice(6));
    else if (it.go.startsWith("nav:")) navigate(it.go.slice(4));
    else T(it.go.slice(4));
  }
  function resetPrefs() {
    if (
      !window.confirm(
        "恢复默认偏好？将清除经济模式与上下文自动截断设置，并把主题恢复为默认青绿。",
      )
    )
      return;
    ["economy", "contextEnabled", "contextHours"].forEach((k) =>
      localStorage.removeItem(k),
    );
    localStorage.removeItem("ops-theme");
    applyTheme("green");
    Economy(false);
    setEnabled(false);
    setHours(6);
    RMsg("已恢复默认偏好");
    setTimeout(() => RMsg(""), 2500);
  }
  const activeChannel = channels.find((c) => c.name === cfgName) || null;
  function openEditor(c: Channel) {
    setCfgName(c.name);
    M(null);
    if (c.kind === "smtp") {
      setForm({ ...smtpDefaults });
    } else {
      setForm({ url: "", secret: "" });
    }
  }
  function closeEditor() {
    setCfgName("");
    M(null);
  }
  async function saveCfg() {
    if (!activeChannel) return;
    B(true);
    M(null);
    try {
      const payload =
        activeChannel.kind === "smtp"
          ? { ...form }
          : { url: form.url, secret: form.secret };
      await api(`/notify/channels/${activeChannel.cfg}`, payload);
      await refreshNotify();
      M({ ok: true, text: "配置已保存。可点「发送测试消息」验证。" });
    } catch (e: any) {
      M({ ok: false, text: e.message || "保存失败" });
    } finally {
      B(false);
    }
  }
  async function testCfg() {
    if (!activeChannel) return;
    B(true);
    M(null);
    try {
      // 有未保存的编辑内容时先保存，保证测试的是当前填写值
      if (activeChannel.kind === "smtp" ? form.host || form.to : form.url) {
        const payload =
          activeChannel.kind === "smtp" ? { ...form } : { url: form.url, secret: form.secret };
        await api(`/notify/channels/${activeChannel.cfg}`, payload);
        await refreshNotify();
      }
      const r = await api(`/notify/channels/${activeChannel.cfg}/test`, {}, "POST");
      const ok = /已提交|推送已提交/.test(r.result || "");
      M({ ok, text: r.result || "测试完成" });
    } catch (e: any) {
      M({ ok: false, text: e.message || "测试失败" });
    } finally {
      B(false);
    }
  }
  async function deleteCfg() {
    if (!activeChannel) return;
    if (!window.confirm("删除该通道在本页面保存的配置？环境变量配置不受影响。")) return;
    B(true);
    try {
      await api(`/notify/channels/${activeChannel.cfg}`, null, "DELETE");
      await refreshNotify();
      setForm(activeChannel.kind === "smtp" ? { ...smtpDefaults } : { url: "", secret: "" });
      M({ ok: true, text: "已删除页面配置" });
    } catch (e: any) {
      M({ ok: false, text: e.message });
    } finally {
      B(false);
    }
  }
  return (
    <div className="prefs">
      <div className="pref-index">
        <label>
          <Search />
          <input
            type="search"
            aria-label="搜索设置项"
            placeholder="搜索设置项"
            value={query}
            onChange={(e) => Q(e.target.value)}
          />
        </label>
        {menu.map((group) => {
          const list = group.items.filter((it) =>
            q
              ? matches(group.group) ||
                matches(it.n) ||
                (it.kw || "").toLowerCase().includes(q) ||
                (it.n === "远程通道" && channelHit)
              : true,
          );
          return list.length ? (
            <div key={group.group}>
              <small>{group.group}</small>
              {list.map((it) => (
                <button
                  key={it.n}
                  className={
                    it.go === "tab:" + tab ? "chosen" : ""
                  }
                  onClick={() => openItem(it)}
                >
                  <it.I />
                  {it.n}
                </button>
              ))}
            </div>
          ) : null;
        })}
        {q &&
          !menu.some((g) =>
            g.items.some((it) =>
              matches(g.group) ||
              matches(it.n) ||
              (it.kw || "").toLowerCase().includes(q) ||
              (it.n === "远程通道" && channelHit),
            ),
          ) && <p className="pref-note">没有匹配的设置项</p>}
      </div>
      <div className="pref-body">
        <button className="pref-close" title="关闭设置" onClick={close}>
          <X />
        </button>
        {tab === "通用" ? (
          <>
            <h3>通用</h3>
            <div className="pref-box">
              <div className="pref-row">
                <div>
                  <strong>上下文自动截断</strong>
                  <p>
                    超过空闲时间后，下次发送将新建对话。历史任务和长期记忆保留。
                  </p>
                </div>
                <button
                  role="switch"
                  aria-label="上下文自动截断"
                  aria-checked={enabled}
                  onClick={() => {
                    localStorage.contextEnabled = enabled ? "no" : "yes";
                    setEnabled(!enabled);
                  }}
                />
              </div>
              <div className="pref-row timer">
                <strong>自动截断上下文时间</strong>
                <div>
                  <button
                    disabled={!enabled || hours <= 1}
                    onClick={() => change(hours - 1)}
                  >
                    −
                  </button>
                  <input
                    aria-label="空闲小时数"
                    type="number"
                    min="1"
                    max="72"
                    disabled={!enabled}
                    value={hours}
                    onChange={(e) => change(+e.target.value)}
                  />
                  <button
                    disabled={!enabled || hours >= 72}
                    onClick={() => change(hours + 1)}
                  >
                    +
                  </button>{" "}
                  小时
                </div>
              </div>
            </div>
            <div className="pref-box">
              <div className="pref-row">
                <div>
                  <strong>恢复默认偏好</strong>
                  <p>
                    清除经济模式与上下文设置，并把主题恢复为默认青绿，不影响任务、项目和数据。
                  </p>
                </div>
                <button className="pref-secondary" onClick={resetPrefs}>
                  <RotateCcw size={15} />
                  恢复默认
                </button>
              </div>
              {resetMsg && <p className="pref-ok">{resetMsg}</p>}
            </div>
            <div className="pref-box pref-about">
              <Info size={18} />
              <p>
                opscopilot 1.2.0 · 本地单用户工作台。数据存储在本机
                data 目录（SQLite 与文件夹），仅绑定 127.0.0.1，请勿暴露到公网。
              </p>
            </div>
          </>
        ) : tab === "外观" ? (
          <ThemePicker />
        ) : tab === "快捷键" ? (
          <>
            <h3>快捷键</h3>
            <div className="pref-box pref-keys">
              <div>
                <kbd>Ctrl / ⌘</kbd> + <kbd>J</kbd>
                <span>新建任务</span>
              </div>
              <div>
                <kbd>Ctrl / ⌘</kbd> + <kbd>K</kbd>
                <span>搜索任务</span>
              </div>
              <div>
                <kbd>Ctrl / ⌘</kbd> + <kbd>B</kbd>
                <span>切换侧栏</span>
              </div>
              <p>快捷键在设置等弹窗打开时不触发。</p>
            </div>
          </>
        ) : tab === "智能体" ? (
          <>
            <h3>智能体</h3>
            <div className="pref-box">
              <div className="pref-row">
                <div>
                  <strong>经济模式</strong>
                  <p>
                    保留最近四条消息，较早消息每条最多传入 240
                    字。原始记录不变。
                  </p>
                </div>
                <button
                  role="switch"
                  aria-label="经济模式"
                  aria-checked={economy}
                  onClick={() => {
                    localStorage.economy = economy ? "no" : "yes";
                    Economy(!economy);
                  }}
                />
              </div>
            </div>
            <div className="pref-actions">
              <button onClick={() => modal("助理")}>选择助理专家</button>
              <button onClick={() => modal("运行模式")}>
                切换运行模式
                <ChevronRight />
              </button>
              <button onClick={() => modal("模型中心")}>
                配置模型
                <ChevronRight />
              </button>
              <button onClick={() => modal("添加模型")}>添加模型</button>
            </div>
          </>
        ) : tab === "数据源" ? (
          <DataSources api={api} />
        ) : (
          <>
            <h3>远程通道</h3>
            <div className="pref-note">
              在页面直接配置推送地址，保存后立即生效，也可用服务器环境变量（页面配置优先）。当前不接收群聊指令。
              <button onClick={() => G(!guide)}>环境变量指南</button>
            </div>
            {guide && (
              <div className="pref-box">
                也可在服务端配置 DINGTALK_WEBHOOK、FEISHU_WEBHOOK 或 WECOM_WEBHOOK；钉钉/飞书签名密钥分别为
                DINGTALK_SECRET、FEISHU_SECRET。邮箱使用 SMTP_HOST、SMTP_PORT、SMTP_SECURITY、SMTP_USER、SMTP_PASSWORD、SMTP_FROM、SMTP_TO。定时报告使用
                REPORT_WEBHOOK。环境变量在服务启动时读取。请勿把密钥粘贴到对话中。
              </div>
            )}

            {activeChannel ? (
              <ChannelEditor
                channel={activeChannel}
                status={notify[activeChannel.cfg] || {}}
                form={form}
                setForm={setForm}
                busy={busy}
                msg={msg}
                onSave={saveCfg}
                onTest={testCfg}
                onDelete={deleteCfg}
                onClose={closeEditor}
              />
            ) : (
              <div className="pref-grid">
                {(q ? filtered : channels).map((c) => {
                  const st = notify[c.cfg] || {};
                  const configured = !!st.configured;
                  const Icon = c.kind === "smtp" ? Mail : c.report ? AlarmClock : Send;
                  return (
                    <div className="pref-box channel-card" key={c.name}>
                      <div className="pref-row">
                        <span
                          className="channel-ic"
                          style={{ color: c.color, background: c.color + "14" }}
                        >
                          <Icon size={17} />
                        </span>
                        <strong>{c.name}</strong>
                        <span className={"channel-state " + (configured ? "on" : "off")}>
                          {configured ? (
                            <>
                              <Check size={12} /> 已配置
                            </>
                          ) : (
                            "待配置"
                          )}
                        </span>
                        <button onClick={() => openEditor(c)}>
                          {configured ? "编辑" : "配置"}
                        </button>
                      </div>
                      <p>{c.desc}</p>
                      {configured && st.masked && (
                        <p className="channel-masked" title={st.masked}>
                          {st.source === "env" ? "环境变量 · " : "页面保存 · "}
                          {st.masked}
                        </p>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
            {q && !filtered.length && !activeChannel && (
              <p className="pref-note">没有匹配的通道，可尝试「钉钉 / 飞书 / 邮箱」等关键词。</p>
            )}
          </>
        )}
      </div>
    </div>
  );
}

function ChannelEditor({
  channel: c,
  status,
  form,
  setForm,
  busy,
  msg,
  onSave,
  onTest,
  onDelete,
  onClose,
}: {
  channel: Channel;
  status: any;
  form: Record<string, string>;
  setForm: (f: Record<string, string>) => void;
  busy: boolean;
  msg: { ok: boolean; text: string } | null;
  onSave: () => void;
  onTest: () => void;
  onDelete: () => void;
  onClose: () => void;
}) {
  const set = (k: string, v: string) => setForm({ ...form, [k]: v });
  const isSmtp = c.kind === "smtp";
  return (
    <div className="pref-box channel-editor">
      <div className="ce-head">
        <button className="ce-back" onClick={onClose} aria-label="返回通道列表">
          <ChevronRight className="flip" size={16} />
          返回
        </button>
        <strong>{c.name} · 配置</strong>
        {status.configured && (
          <span className="channel-state on">
            <Check size={12} />
            当前{status.source === "env" ? "使用环境变量" : "已启用"}
          </span>
        )}
      </div>

      {isSmtp ? (
        <div className="ce-grid">
          <label>
            SMTP 主机
            <input
              value={form.host}
              placeholder="smtp.exmail.qq.com"
              onChange={(e) => set("host", e.target.value)}
            />
          </label>
          <label className="ce-port">
            端口
            <input
              type="number"
              value={form.port}
              onChange={(e) => set("port", e.target.value)}
            />
          </label>
          <label className="ce-span2">
            安全方式
            <select
              value={form.security}
              onChange={(e) => set("security", e.target.value)}
            >
              <option value="ssl">SSL/TLS（通常 465）</option>
              <option value="starttls">STARTTLS（通常 587）</option>
            </select>
          </label>
          <label>
            登录账号
            <input value={form.user} autoComplete="off" onChange={(e) => set("user", e.target.value)} />
          </label>
          <label>
            密码 / 授权码
            <input
              type="password"
              value={form.password}
              autoComplete="new-password"
              placeholder={status.has_password ? "已保存，留空不修改" : "邮箱授权码"}
              onChange={(e) => set("password", e.target.value)}
            />
          </label>
          <label>
            发件人邮箱
            <input value={form.from} onChange={(e) => set("from", e.target.value)} />
          </label>
          <label>
            收件人（多个用逗号分隔）
            <input value={form.to} onChange={(e) => set("to", e.target.value)} />
          </label>
        </div>
      ) : (
        <div className="ce-grid">
          <label className="ce-span2">
            Webhook 地址
            <input
              value={form.url}
              placeholder={
                c.report
                  ? "https://open.feishu.cn/open-apis/bot/v2/hook/… 或通用 JSON 地址"
                  : "https://oapi.dingtalk.com/robot/send?access_token=…"
              }
              onChange={(e) => set("url", e.target.value)}
            />
          </label>
          {c.secret && (
            <label className="ce-span2">
              签名密钥（可选）
              <input
                type="password"
                value={form.secret}
                autoComplete="new-password"
                placeholder={status.has_secret ? "已保存，留空不修改" : "机器人安全设置中的加签密钥"}
                onChange={(e) => set("secret", e.target.value)}
              />
            </label>
          )}
          {c.cfg === "WECOM_WEBHOOK" && (
            <p className="ce-hint">企业微信群机器人无需加签密钥，直接粘贴 Webhook 地址即可。</p>
          )}
        </div>
      )}

      <div className="ce-actions">
        <button className="primary" onClick={onSave} disabled={busy}>
          保存配置
        </button>
        <button onClick={onTest} disabled={busy}>
          <Send size={14} /> 发送测试消息
        </button>
        {status.configured && (
          <button className="danger" onClick={onDelete} disabled={busy}>
            删除页面配置
          </button>
        )}
        {busy && <span className="ce-busy">处理中…</span>}
      </div>
      {msg && <p className={"ce-msg " + (msg.ok ? "ok" : "err")}>{msg.text}</p>}
    </div>
  );
}

export function LocalFolder({ upload, modal, close }) {
  const [list, L] = useState<File[]>([]),
    [chosen, S] = useState<File[]>([]),
    [busy, B] = useState(false),
    [msg, M] = useState("");
  return (
    <>
      <p>选择本地文件夹，勾选后才会上传到当前项目。最多选择 10 个文件。</p>
      <input
        type="file"
        {...{ webkitdirectory: "" }}
        onChange={(e) => {
          const files = Array.from(e.target.files || []).filter(
            (f) =>
              !f.webkitRelativePath.split("/").some((x) => x.startsWith(".")) &&
              /\.(go|log|yaml|csv|xlsx|docx|pptx|pdf|md|txt|json|js|ts|py)$/i.test(
                f.name,
              ),
          );
          L(files);
          S([]);
          M(files.length ? "" : "没有可导入的文档或代码。");
        }}
        disabled={busy}
      />
      {list.map((f) => (
        <label className="local-file" key={f.webkitRelativePath}>
          <input
            type="checkbox"
            disabled={busy || (chosen.length >= 10 && !chosen.includes(f))}
            checked={chosen.includes(f)}
            onChange={() =>
              S(
                chosen.includes(f)
                  ? chosen.filter((x) => x !== f)
                  : [...chosen, f],
              )
            }
          />
          {f.webkitRelativePath}
        </label>
      ))}
      {msg && <p>{msg}</p>}
      {list.length > 0 && (
        <button
          className="primary"
          disabled={busy || !chosen.length}
          onClick={async () => {
            B(true);
            try {
              for (const f of chosen) {
                await upload([f]);
                S((prev) => prev.filter((x) => x !== f));
              }
              close();
            } catch (e) {
              M(String(e));
            } finally {
              B(false);
            }
          }}
        >
          导入并附加所选文件（{chosen.length}）
        </button>
      )}
      <button onClick={() => modal("文件与成果")} disabled={busy}>
        <FolderOpen />
        查看项目文件与成果
        <ChevronRight />
      </button>
    </>
  );
}
