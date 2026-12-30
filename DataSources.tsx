import { useCallback, useEffect, useState } from "react";
import {
  Database,
  Search,
  Waypoints,
  Zap,
  BellRing,
  Rocket,
  Save,
  PlugZap,
  Trash2,
  CheckCircle2,
  XCircle,
  Loader2,
  ChevronLeft,
  Cloud,
} from "lucide-react";
import "./datasources.css";

type Api = (path: string, body?: any, method?: string) => Promise<any>;

const ICONS: Record<string, any> = {
  loki: Search,
  jaeger: Waypoints,
  elasticsearch: Database,
  prometheus: Zap,
  alertmanager: BellRing,
  rocketmq: Rocket,
};

interface Field {
  key: string;
  label: string;
  placeholder?: string;
  secret?: boolean;
}
interface SourceMeta {
  label: string;
  kind: string;
  fields: Field[];
}

export default function DataSources({ api }: { api: Api }) {
  const [data, setData] = useState<{ status: Record<string, any>; contract: Record<string, SourceMeta> } | null>(null);
  const [active, setActive] = useState<string | null>(null);
  const [form, setForm] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [testing, setTesting] = useState(false);

  const load = useCallback(() => {
    api("/datasources").then(setData).catch(() => {});
  }, [api]);
  useEffect(load, [load]);

  function open(key: string) {
    const st = data?.status[key] || {};
    const meta = data?.contract[key];
    const f: Record<string, string> = { url: st.url || "" };
    (meta?.fields || []).forEach((x) => {
      if (x.key === "url" || x.secret) return;
      f[x.key] = st.fields?.[x.key] ?? "";
    });
    setForm(f);
    setMsg(null);
    setActive(key);
  }

  async function save() {
    if (!active) return;
    setBusy(true);
    setMsg(null);
    try {
      const r = await api("/datasources/" + active, form, "POST");
      setData((d) => (d ? { ...d, status: r.status } : d));
      setMsg({ ok: true, text: "已保存，立即生效（无需重启）" });
    } catch (e: any) {
      setMsg({ ok: false, text: e.message || "保存失败" });
    } finally {
      setBusy(false);
    }
  }

  async function test() {
    if (!active) return;
    setTesting(true);
    setMsg(null);
    try {
      const r = await api("/datasources/" + active + "/test", form, "POST");
      setMsg({ ok: !!r.ok, text: r.detail || (r.ok ? "连接成功" : "连接失败") });
    } catch (e: any) {
      setMsg({ ok: false, text: e.message || "测试失败" });
    } finally {
      setTesting(false);
    }
  }

  async function remove() {
    if (!active) return;
    if (!confirm("确认删除该数据源配置？删除后对应 Agent 工具将不可用，环境变量仍可回退。")) return;
    setBusy(true);
    try {
      const r = await api("/datasources/" + active, undefined, "DELETE");
      setData((d) => (d ? { ...d, status: r.status } : d));
      setActive(null);
    } catch (e: any) {
      setMsg({ ok: false, text: e.message || "删除失败" });
    } finally {
      setBusy(false);
    }
  }

  if (!data) return <p className="ds-loading">加载数据源配置…</p>;

  const meta = active ? data.contract[active] : null;
  const st = active ? data.status[active] : null;
  const Icon = active ? ICONS[active] || Cloud : Database;

  return (
    <div className="ds">
      <div className="pref-note">
        在页面配置日志、链路、指标与告警数据源，<b>保存后立即生效、无需重启</b>；页面配置优先于服务器环境变量。
        配置后可在「专家·技能·连接器 → 内置与自定义工具」中看到日志/链路工具，@专家 或定时巡检会自动取数。
      </div>

      {!active ? (
        <div className="ds-grid">
          {Object.entries(data.contract).map(([key, m]) => {
            const s = data.status[key] || {};
            const I = ICONS[key] || Cloud;
            return (
              <button type="button" className={"ds-card " + (s.configured ? "on" : "")} key={key} onClick={() => open(key)}>
                <span className="ds-ico"><I size={19} /></span>
                <span className="ds-body">
                  <span className="ds-name">{m.label}</span>
                  <span className="ds-url">{s.url || "未配置"}</span>
                  <span className="ds-state">
                    {s.configured ? (
                      <><CheckCircle2 size={12} /> 已连接配置 · {s.source === "env" ? "环境变量" : "页面"}</>
                    ) : (
                      <><XCircle size={12} /> 待配置</>
                    )}
                  </span>
                </span>
                <PlugZap size={15} className="ds-go" />
              </button>
            );
          })}
        </div>
      ) : (
        <div className="ds-editor">
          <button type="button" className="ds-back" onClick={() => setActive(null)}>
            <ChevronLeft size={15} /> 全部数据源
          </button>
          <div className="ds-editor-head">
            <span className="ds-ico big"><Icon size={20} /></span>
            <div>
              <h4>{meta?.label}</h4>
              <small>{st?.configured ? (st.source === "env" ? "当前使用环境变量配置" : "当前使用页面配置") : "尚未配置"}</small>
            </div>
          </div>

          <div className="ds-fields">
            {(meta?.fields || []).map((f) => {
              const hasSecret = f.secret && st?.has_secret?.[f.key];
              return (
                <label key={f.key} className="ds-field">
                  <span>{f.label}{f.secret && hasSecret && <em>（已保存，留空不修改）</em>}</span>
                  <input
                    type={f.secret ? "password" : "text"}
                    value={form[f.key] ?? ""}
                    placeholder={f.placeholder || (hasSecret ? "••••••••" : "")}
                    autoComplete="off"
                    onChange={(e) => setForm((p) => ({ ...p, [f.key]: e.target.value }))}
                  />
                </label>
              );
            })}
          </div>

          {msg && (
            <p className={"ds-msg " + (msg.ok ? "ok" : "err")}>
              {msg.ok ? <CheckCircle2 size={14} /> : <XCircle size={14} />} {msg.text}
            </p>
          )}

          <div className="ds-actions">
            <button type="button" className="ds-ghost" onClick={test} disabled={testing || busy}>
              {testing ? <Loader2 size={15} className="spin" /> : <PlugZap size={15} />} 测试连接
            </button>
            <button type="button" className="ds-danger" onClick={remove} disabled={busy || !st?.configured}>
              <Trash2 size={15} /> 删除配置
            </button>
            <span style={{ flex: 1 }} />
            <button type="button" className="ds-primary" onClick={save} disabled={busy || !form.url?.trim()}>
              {busy ? <Loader2 size={15} className="spin" /> : <Save size={15} />} 保存
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
