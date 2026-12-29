import React, { useEffect, useState } from "react";
import {
  Search,
  Settings,
  Bot,
  Keyboard,
  Brain,
  Boxes,
  Network,
  Activity,
  FolderOpen,
  PanelLeft,
  Workflow,
  MessageCircle,
  Send,
  AlarmClock,
  ShieldCheck,
  X,
  ChevronRight,
  Palette,
} from "lucide-react";
import { pages } from "./Ops";
import "./preferences.css";

const channels = [
  ["运维邮箱", "通过加密 SMTP 发送邮件", "email_send", "#08796c"],
  ["微信助理", "个人微信收发任务", "", "#16bd61"],
  ["企业微信机器人", "向企业微信群发送消息", "wecom_post", "#207af1"],
  ["QQ 机器人", "通过 QQ 接收指令和回传结果", "", "#252b39"],
  ["飞书集成", "向飞书群发送消息", "feishu_post", "#377bff"],
  ["钉钉机器人集成", "钉钉群任务通知", "dingtalk_post", "#069deb"],
  [
    "定时任务企微 bot 同步",
    "定时任务结果推送至服务端指定的群",
    "report",
    "#0879ef",
  ],
];
const menu = [
  [
    "设置",
    [
      ["通用", Settings, "项目"],
      ["外观", Palette, ""],
      ["快捷键", Keyboard, ""],
    ],
  ],
  [
    "功能",
    [
      ["个性化", PanelLeft, "运行模式"],
      ["记忆与进化", Brain, "资料库"],
      ["智能体", Boxes, ""],
      ["模型", Boxes, "模型中心"],
      ["助理", Bot, ""],
      ["设备与连接器", Network, "连接器"],
      ["对话流", Workflow, "执行中心"],
    ],
  ],
  ["运维管理", pages.map(([name, icon]) => [name, icon, "ops"] as const)],
  [
    "数据与安全",
    [
      ["执行权限", ShieldCheck, "执行权限"],
      ["文件与成果", FolderOpen, "文件与成果"],
    ],
  ],
] as const;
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
    [tab, T] = useState("助理"),
    [tools, U] = useState<any[]>([]),
    [guide, G] = useState(false);
  const [economy, Economy] = useState(localStorage.economy === "yes");
  const [compact, C] = useState(localStorage.dense === "yes");
  useEffect(() => {
    api("/hub")
      .then((x) => U(x.tools))
      .catch(() => U([]));
  }, []);
  const matches = (name: string) =>
    name.toLowerCase().includes(query.trim().toLowerCase());
  const filtered = channels.filter((x) => matches(x.join(" ")));
  const change = (n: number) => {
    const h = Math.min(72, Math.max(1, Math.round(n) || 1));
    setHours(h);
    localStorage.contextHours = String(h);
  };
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
            onChange={(e) => {
              Q(e.target.value);
              T("助理");
            }}
          />
        </label>
        {menu.map(([group, items]) => {
          const list = items.filter(
            ([name]) =>
              matches(group) ||
              matches(name) ||
              (name === "助理" &&
                (filtered.length || matches("远程通道 上下文管理"))),
          );
          return list.length ? (
            <div key={group}>
              <small>{group}</small>
              {list.map(([name, Icon, target]) => (
                <button
                  key={name}
                  className={tab === name ? "chosen" : ""}
                  onClick={() =>
                    target === "ops"
                      ? navigate(name)
                      : target
                        ? modal(target)
                        : (T(name), Q(""))
                  }
                >
                  <Icon />
                  {name}
                </button>
              ))}
            </div>
          ) : null;
        })}
      </div>
      <div className="pref-body">
        <button className="pref-close" title="关闭设置" onClick={close}>
          <X />
        </button>
        {tab === "智能体" ? (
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
            <button onClick={() => modal("助理")}>选择助理</button>
            <button onClick={() => modal("添加模型")}>添加模型</button>
          </>
        ) : tab === "外观" ? (
          <>
            <h3>外观</h3>
            <button
              className="pref-box"
              onClick={() => {
                localStorage.dense = compact ? "no" : "yes";
                document.body.classList.toggle("dense", !compact);
                C(!compact);
              }}
            >
              紧凑侧栏 · {compact ? "已开启" : "已关闭"}
            </button>
          </>
        ) : tab === "快捷键" ? (
          <>
            <h3>快捷键</h3>
            <div className="pref-box">
              Ctrl / ⌘ + J　新建任务
              <br />
              Ctrl / ⌘ + K　搜索任务
              <br />
              Ctrl / ⌘ + B　切换侧栏
            </div>
          </>
        ) : (
          <>
            <h3>远程通道</h3>
            <div className="pref-note">
              配置消息推送和定时任务通知，当前不接收群聊指令。
              <button onClick={() => G(!guide)}>配置指南</button>
            </div>
            {guide && (
              <div className="pref-box">
                在服务端配置 DINGTALK_WEBHOOK、FEISHU_WEBHOOK 或 WECOM_WEBHOOK。钉钉和飞书启用签名时分别设置 DINGTALK_SECRET 和 FEISHU_SECRET。邮箱设置 SMTP_HOST、SMTP_USER、SMTP_PASSWORD、SMTP_FROM 和 SMTP_TO。定时报告仍使用
                REPORT_WEBHOOK。重启服务后，在连接器中确认发送，或在定时任务中勾选推送。请勿把密钥粘贴到对话中。
              </div>
            )}
            <div className="pref-grid">
              {(filtered.length ? filtered : channels).map(
                ([name, desc, key, color], i) => {
                  const tool = tools.find((t) => t.id === key),
                    report = key === "report",
                    ready = report ? db.push : tool?.available;
                  const Icon = report
                    ? AlarmClock
                    : key === "feishu_post" || name.includes("钉钉")
                      ? Send
                      : MessageCircle;
                  return (
                    <div className="pref-box" key={name}>
                      <div className="pref-row">
                        <Icon style={{ color }} />
                        <strong>{name}</strong>
                        {key ? (
                          <button
                            onClick={() =>
                              ready
                                ? modal(report ? "定时任务" : "连接器")
                                : G(true)
                            }
                          >
                            {ready ? "打开" : "配置"}
                          </button>
                        ) : (
                          <small>未接入</small>
                        )}
                      </div>
                      <p>
                        {desc}
                        {key && ready ? " · 已配置" : ""}
                      </p>
                    </div>
                  );
                },
              )}
            </div>
            <div className="pref-box">
              <div className="pref-row">
                <div>
                  <strong>上下文管理</strong>
                  <p>
                    超过空闲时间后，下次发送将新建对话。历史任务和长期记忆保留。
                  </p>
                </div>
                <button
                  role="switch"
                  aria-label="上下文管理"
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
          </>
        )}
      </div>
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
