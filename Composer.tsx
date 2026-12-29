import React, { useState, useRef } from "react";
import {
  FolderOpen,
  FolderPlus,
  Search,
  Check,
  ChevronDown,
  ShieldCheck,
  Orbit,
  Plus,
  Zap,
  Gem,
  CircleCheck,
  PenLine,
  Trash2,
} from "lucide-react";
import "./composer.css";
export function Pick({
  label,
  icon: Icon,
  children,
  side = false,
  disabled = false,
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [open, set] = useState(false);
  const hide = () => ref.current?.hidePopover();
  return (
    <>
      <button
        type="button"
        className="pick-trigger"
        disabled={disabled}
        title={label || "添加上下文"}
        aria-expanded={open}
        onClick={(e) => {
          const el = ref.current,
            rect = e.currentTarget.getBoundingClientRect();
          if (el.matches(":popover-open")) return hide();
          el.style.bottom = innerHeight - rect.top + 6 + "px";
          el.style.maxHeight = Math.max(120, rect.top - 16) + "px";
          el.style.left =
            Math.max(
              8,
              Math.min(
                innerWidth - (Icon === ShieldCheck ? 244 : 342),
                side ? rect.right - 330 : rect.left,
              ),
            ) + "px";
          el.showPopover();
          el.querySelector("input")?.focus();
        }}
      >
        <Icon />
        {label && (
          <>
            <span>{label}</span>
            <ChevronDown />
          </>
        )}
      </button>
      <div
        className={
          Icon === ShieldCheck
            ? "picker access-picker"
            : Icon === FolderOpen
              ? "picker group-picker"
              : "picker"
        }
        popover="auto"
        ref={ref}
        onToggle={(e) => set(e.currentTarget.matches(":popover-open"))}
        onClick={(e) => {
          if ((e.target as HTMLElement).closest("button")) hide();
        }}
      >
        {children}
      </div>
    </>
  );
}
export function Groups({ current, db, modal, select, add, busy }) {
  const [q, Q] = useState("");
  const [name, N] = useState<string | null>(null);
  const [saving, W] = useState(false);
  const [error, E] = useState("");
  const duplicate = db.project.some(
    (x) =>
      x.space === current.space &&
      x.name.trim().toLowerCase() === name?.trim().toLowerCase(),
  );
  const rows = db.project.filter((x) =>
    x.name.toLowerCase().includes(q.trim().toLowerCase()),
  );
  return (
    <Pick
      icon={FolderOpen}
      label={
        ["日常工作", "默认项目", "选择项目"].includes(current.name)
          ? "选择分组"
          : current.name
      }
      disabled={busy}
    >
      <label>
        <Search />
        <input
          type="search"
          placeholder="搜索分组"
          value={q}
          onChange={(e) => Q(e.target.value)}
        />
      </label>
      {!rows.length && <p>未找到匹配的分组</p>}
      {rows.map((x) => (
        <button
          key={x.id}
          onClick={() => {
            Q("");
            if (x.id !== current.id) select(x.id);
          }}
        >
          {x.name}
          {x.id === current.id && <Check />}
        </button>
      ))}
      <hr />
      {name === null ? (
        <button
          onClick={(e) => {
            e.stopPropagation();
            N(q.trim().slice(0, 80));
            E("");
          }}
        >
          <FolderPlus />
          新建分组
        </button>
      ) : (
        <form
          className="new-group"
          onClick={(e) => e.stopPropagation()}
          onSubmit={async (e) => {
            e.preventDefault();
            if (!name.trim() || duplicate || saving || busy) return;
            const menu = e.currentTarget.closest(".picker") as HTMLElement;
            W(true);
            try {
              await add("project", name.trim());
              Q("");
              N(null);
              menu.hidePopover();
            } catch {
              E("创建失败，请重新尝试。");
            } finally {
              W(false);
            }
          }}
        >
          <label>
            分组名称
            <input
              autoFocus
              maxLength={80}
              required
              value={name}
              disabled={saving}
              onChange={(e) => {
                N(e.target.value);
                E("");
              }}
            />
          </label>
          {(duplicate || error) && (
            <div role="alert">{duplicate ? "当前空间已有同名分组" : error}</div>
          )}
          <div>
            <button type="button" disabled={saving} onClick={() => N(null)}>
              取消
            </button>
            <button
              type="submit"
              disabled={saving || busy || !name.trim() || duplicate}
            >
              {saving ? "创建中…" : "创建并切换"}
            </button>
          </div>
        </form>
      )}
      <button onClick={() => modal("打开文件夹")}>
        <FolderOpen />
        选择本地文件夹
      </button>
    </Pick>
  );
}
export function Policy({ permission, A, busy }) {
  const full = permission === "需确认";
  return (
    <Pick
      label={full ? "完全访问" : "默认权限"}
      icon={ShieldCheck}
      disabled={busy}
    >
      <div className="access-info">
        {full
          ? "当前任务可导出文件、调用已配置的工具。外部操作仍需逐次确认。"
          : "当前为默认权限，仅可读取和分析资料。生成文件或使用外部工具前，请开启完全访问。"}
      </div>
      <hr />
      <button
        type="button"
        role="switch"
        aria-checked={full}
        onClick={() => A(full ? "只读" : "需确认")}
      >
        允许完全访问
        <i />
      </button>
    </Pick>
  );
}
export function ModelPick({ db, mode, local, O, Y, M, busy }) {
  const choose = (x) => {
    sessionStorage.opsLocal=x?"no":"yes";
    Y(!x);
    if (x) O(x);
  };
  const label = local
    ? "本地"
    : mode === "均衡"
      ? "均衡"
      : db.models[mode] || "选择大模型";
  return (
    <Pick label={label} icon={Orbit} side disabled={busy}>
      <button onClick={() => choose("")}>本地{local && <Check />}</button>
      {["快速", "均衡", "深度"].map((x, i) => {
        const I = [Zap, CircleCheck, Gem][i];
        const model =
          x === "均衡"
            ? db.models["快速"] && db.models["深度"] && "按输入长度切换"
            : db.models[x];
        return (
          <button
            key={x}
            disabled={!model}
            title={i === 1 ? "不足 500 字用快速，否则用深度" : model}
            onClick={() => choose(x)}
          >
            <I />
            <span>
              {i === 2 ? "极致" : x} · {model || "未配置"}
            </span>
            {!local && mode === x && <Check />}
          </button>
        );
      })}
      <hr />
      {Object.entries(db.chat_sources || {}).map(([id, host]) => (
        <button key={id} onClick={() => choose(id)}>
          <Orbit />
          <span>{db.models[id]}</span>
          <small>{String(host)}</small>
          {!local && mode === id && <Check />}
        </button>
      ))}
      <button onClick={() => M("添加模型")}>
        <PenLine />
        配置自定义模型
      </button>
      <button onClick={() => M("模型中心")}>管理快速与深度模型</button>
    </Pick>
  );
}
const vendors = {
  "自定义 OpenAI 兼容接口": "",
  "腾讯云 Token Plan": "",
  OpenAI: "https://api.openai.com/v1",
  DeepSeek: "https://api.deepseek.com",
  Kimi: "https://api.moonshot.cn/v1",
  MiniMax: "https://api.minimaxi.com/v1",
  通义千问: "https://dashscope.aliyuncs.com/compatible-mode/v1",
  Ollama: "http://127.0.0.1:11434/v1",
};
export function AddModel({ api, refresh, db, close, O, Y, mode }) {
  const [base, B] = useState(""),
    [key, K] = useState(""),
    [fast, F] = useState(""),
    [persist, P] = useState(false),
    [status, S] = useState(""),
    [busy, W] = useState(false);
  async function run(test) {
    W(true);
    S("");
    try {
      const x = await api(test ? "/provider/check" : "/chat-models", {
        base,
        key,
        fast,
        persist,
      });
      if (test) S("连接成功 · " + fast);
      else {
        await refresh();
        O(x.id);
        Y(false);
        close();
      }
    } catch (e) {
      S(e.message);
    } finally {
      W(false);
    }
  }
  return (
    <div className="add-model">
      <fieldset disabled={busy} onChange={() => S("")}>
        <label>
          供应商（OpenAI 兼容协议）
          <select
            onChange={(e) => {
              B(vendors[e.target.value]);
              K("");
              F(e.target.value==="DeepSeek"?"deepseek-flash":"");
            }}
          >
            {Object.keys(vendors).map((k) => (
              <option key={k}>{k}</option>
            ))}
          </select>
        </label>
        <label>
          接口根地址
          <input
            placeholder="https://…/v1"
            value={base}
            onChange={(e) => {
              B(e.target.value);
              K("");
            }}
          />
        </label>
        <label>
          API Key
          <input
            type="password"
            autoComplete="off"
            placeholder="本地服务可留空"
            value={key}
            onChange={(e) => K(e.target.value)}
          />
        </label>
        <label>
          模型名称
          <input
            placeholder="填写供应商提供的模型 ID"
            value={fast}
            onChange={(e) => F(e.target.value)}
          />
        </label>
        {db.secure_models ? (
          <label>
            <input
              type="checkbox"
              checked={persist}
              onChange={(e) => P(e.target.checked)}
            />{" "}
            加密保存到服务端
          </label>
        ) : (
          <p>未配置主密钥，模型和密钥仅保存在服务内存，重启后失效。</p>
        )}
        <div>
          <button
            disabled={!base.trim() || !fast.trim()}
            onClick={() => run(true)}
          >
            测试连接
          </button>
          <button onClick={close}>取消</button>
          <button
            className="primary"
            disabled={!base.trim() || !fast.trim()}
            onClick={() => run(false)}
          >
            保存并选用
          </button>
        </div>
      </fieldset>
      <p role="status">{busy ? "处理中…" : status}</p>
      {Object.keys(db.chat_sources || {}).map((id) => (
        <button
          key={id}
          onClick={async () => {
            if (confirm("移除 " + db.models[id] + "？")) {
              await api("/chat-models/" + id, undefined, "DELETE");
              if (id === mode) {
                Y(true);
                O("快速");
              }
              await refresh();
            }
          }}
        >
          <Trash2 />
          {db.models[id]} · {db.chat_sources[id]}
        </button>
      ))}
    </div>
  );
}
