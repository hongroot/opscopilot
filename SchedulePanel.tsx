import { useMemo, useState } from "react";
import type { ComponentType } from "react";
import {
  CalendarClock,
  Repeat,
  Clock,
  CalendarRange,
  Folder,
  ShieldCheck,
  BellRing,
  Pencil,
  Play,
  Pause,
  Trash2,
  Check,
  Info,
  Inbox,
  Plus,
  Newspaper,
  FileText,
  Container,
  ClipboardList,
  ScrollText,
  Database,
  Server,
  TrendingDown,
  Sparkles,
} from "lucide-react";
import "./schedule.css";

type IconType = ComponentType<{ size?: number | string; className?: string }>;

const WEEK = "一二三四五六日";
const PERIODS = ["每天", "工作日", "每周", "每月"] as const;
const jsToPy = (jsDay: number) => (jsDay + 6) % 7; // JS 周日0 -> Python 周日6

function describe(x: any): string {
  const p = x.period || "每天";
  let head = "每天";
  if (p === "工作日") head = "工作日（周一至周五）";
  else if (p === "每周") {
    const wd: number[] = Array.isArray(x.weekdays) && x.weekdays.length
      ? x.weekdays
      : [Number(x.day) || 0];
    head = "每周" + wd.slice().sort((a, b) => a - b).map((i) => "周" + WEEK[i]).join("、");
  } else if (p === "每月") head = `每月 ${Number(x.day) || 1} 日`;
  const tail = ` · ${x.at || "09:00"}` + (x.end ? ` · 至 ${x.end}` : " · 长期有效");
  return head + tail;
}

type Api = (path: string, body?: any, method?: string) => Promise<any>;

/* ============================ 常用任务模板（对齐 WorkBuddy） ============================ */

export interface TaskTemplate {
  name: string;
  desc: string;
  meta: string;
  icon: IconType;
  tint: "green" | "blue" | "orange" | "violet" | "cyan";
  // 以下字段直接作为 ScheduleForm 的 initial（无 id => 新建）
  group: string;
  period: string;
  at: string;
  weekdays?: number[];
  end?: string | null;
  push?: boolean;
  run: { prompt: string; permission: "只读" | "仅导出" };
}

export const TEMPLATE_GROUPS: { title: string; hint: string; items: TaskTemplate[] }[] = [
  {
    title: "AI 与效率",
    hint: "让 Agent 按时采集、汇总并推送",
    items: [
      {
        name: "每日 AI 新闻推送",
        desc: "汇总过去 24 小时 AI 重要动态，精选 3-5 条并附来源",
        meta: "每天 09:00",
        icon: Newspaper,
        tint: "violet",
        group: "AI 资讯",
        period: "每天",
        at: "09:00",
        push: true,
        run: {
          permission: "只读",
          prompt:
            "你是 AI 资讯编辑。请汇总过去 24 小时内 AI 领域的重要动态，重点关注：大模型发布与能力更新、AI coding / 编程智能体、开源模型与工具、具身智能、AI 基础设施与重要行业事件。优先通过当前可用的联网检索、网页读取或 MCP 搜索工具获取真实信息，筛选 3-5 条最有价值的新闻；每条包含标题、2-3 句事件摘要、值得关注的原因、来源名称与链接。注意去重，避免与历史推送内容重复。若当前环境没有任何实时联网数据源，必须如实说明「本次无法获取当天新闻」，不要编造或使用过期信息。最后输出一段可直接发送到群或邮件的精简播报（600 字以内）。",
        },
      },
      {
        name: "每周工作周报",
        desc: "周五汇总本周资料、任务与执行记录，生成可汇报周报",
        meta: "每周五 17:00",
        icon: FileText,
        tint: "blue",
        group: "工作周报",
        period: "每周",
        at: "17:00",
        weekdays: [4],
        push: true,
        run: {
          permission: "仅导出",
          prompt:
            "生成本周工作周报。汇总你能访问到的本周资料库更新、定时任务执行记录、连接器巡检结果与已完成 / 进行中事项，按「本周进展 / 风险与异常 / 下周计划」组织，所有结论以实际查询到的数据为准，缺失项明确标注。语言简洁、适合直接汇报，并在权限允许时导出为 DOCX 或 PPTX。",
        },
      },
    ],
  },
  {
    title: "运维巡检与自动化",
    hint: "结合已配置的 Kubernetes、数据库、中间件与通知通道",
    items: [
      {
        name: "K8s 集群每日巡检",
        desc: "调用 K8s 连接器核对 Pod / Service / Deployment 健康与副本",
        meta: "每天 08:30",
        icon: Container,
        tint: "blue",
        group: "运维巡检",
        period: "每天",
        at: "08:30",
        push: true,
        run: {
          permission: "只读",
          prompt:
            "对当前配置的 Kubernetes 命名空间做每日健康巡检。使用 kube_list 工具分别查询 pods、services、deployments（resource 参数分别传 pods、services、deployments）。逐项核对：① Pod phase 非 Running 或存在异常；② Deployment 的 ready 与 replicas 不一致、期望副本未就绪；③ Service 类型异常或缺少可用后端。输出结构化巡检报告：总体结论（健康 / 有异常）、异常明细表（资源类型、名称、现象、建议动作）、今日需人工跟进事项。只做只读检查，不要调用扩缩容或重启等写操作。若 K8s 连接器未配置或调用失败，如实输出配置缺失或错误原因。",
        },
      },
      {
        name: "运维日报",
        desc: "结合集群实时状态与当日任务记录，生成今日运维日报",
        meta: "工作日 18:00",
        icon: ClipboardList,
        tint: "green",
        group: "运维巡检",
        period: "工作日",
        at: "18:00",
        push: true,
        run: {
          permission: "只读",
          prompt:
            "生成今日运维日报：先用 kube_list 查询当前命名空间 pods、services、deployments 的实时状态，再汇总今日定时任务执行结果与可访问的变更 / 故障记录。按「集群概况 / 今日完成与变更 / 异常与处置 / 待跟进风险」四部分输出。所有数据必须来自实际工具查询，未配置或查不到的项标注「无数据 / 未配置」，不要臆造。",
        },
      },
      {
        name: "日志异常扫描",
        desc: "检索资料库近期日志，聚类 ERROR / 超时 / OOM 高频异常",
        meta: "每天 07:30",
        icon: ScrollText,
        tint: "orange",
        group: "运维巡检",
        period: "每天",
        at: "07:30",
        run: {
          permission: "只读",
          prompt:
            "在当前项目资料库中检索近期导入的应用日志、报错文本与事故记录，识别 ERROR、Exception、panic、timeout、OOM、5xx、连接失败等关键异常；按错误类型聚类，统计出现频次与代表样例，按严重程度排序，给出可能根因与修复建议。若资料库中没有日志类资料，明确提示需要先导入日志文件，不要凭空生成日志内容。",
        },
      },
      {
        name: "数据库慢查询巡检",
        desc: "检查慢 SQL 与连接异常，输出 Top 问题与优化建议",
        meta: "每周一 09:30",
        icon: Database,
        tint: "cyan",
        group: "运维巡检",
        period: "每周",
        at: "09:30",
        weekdays: [0],
        run: {
          permission: "只读",
          prompt:
            "做一次数据库巡检：优先使用已配置的数据库 / 中间件工具（database_read、inspect_middleware 的 MySQL 等）获取真实指标与慢查询。输出连接数与容量概览、Top 慢 SQL 或异常查询、缺失索引 / 锁等待等风险与优化建议。若数据库连接器未配置或工具不可用，列出所需环境配置（如 DATABASE_URL、MYSQL_URL），并明确本次未执行真实查询，不要编造指标。",
        },
      },
      {
        name: "中间件健康巡检",
        desc: "检查 MySQL / Redis / ES / RocketMQ 状态与诊断摘要",
        meta: "每周三 10:00",
        icon: Server,
        tint: "green",
        group: "运维巡检",
        period: "每周",
        at: "10:00",
        weekdays: [2],
        run: {
          permission: "只读",
          prompt:
            "通过 inspect_middleware 工具依次检查已配置的 MySQL、Redis、Elasticsearch、RocketMQ（service 参数传对应名称）的健康状态与诊断摘要。逐个汇总：是否正常、关键风险指标、处置建议；未配置的中间件直接跳过并在报告末尾列出。工具返回「服务未配置或查询失败」时如实记录，不要编造。",
        },
      },
      {
        name: "成本与容量优化",
        desc: "基于副本与负载识别冗余，给出保守降本建议（只建议不变更）",
        meta: "每周一 10:30",
        icon: TrendingDown,
        tint: "orange",
        group: "成本优化",
        period: "每周",
        at: "10:30",
        weekdays: [0],
        run: {
          permission: "只读",
          prompt:
            "基于 kube_list 的 deployments 结果（名称、期望 replicas、ready 副本）与工作负载清单做容量与成本分析：识别副本数偏高、长期冗余、测试 / 临时环境未回收等降本机会，按「可立即收紧 / 需观察 / 不建议调整」三级给出保守建议与影响说明。只做只读分析，严禁执行 scale 等写操作。若集群未配置则如实说明。",
        },
      },
      {
        name: "每周运维周报",
        desc: "汇总一周巡检与任务运行，输出可用性与维护建议",
        meta: "每周五 17:30",
        icon: CalendarRange,
        tint: "blue",
        group: "运维巡检",
        period: "每周",
        at: "17:30",
        weekdays: [4],
        push: true,
        run: {
          permission: "仅导出",
          prompt:
            "生成每周运维周报。汇总你能访问到的本周 K8s 巡检结果、各定时任务运行情况与异常处置记录，输出：本周可用性概况、重复异常 Top、容量与副本变化、下周维护与优化建议。数据须来自实际记录或查询，缺失项如实标注；可整理为正式报告并在权限允许时导出 DOCX / PPTX。",
        },
      },
    ],
  },
];

export function TaskTemplateGallery({ onPick }: { onPick: (t: TaskTemplate) => void }) {
  return (
    <section className="sch-tpl" aria-label="常用任务模板">
      <div className="sch-tpl-head">
        <h4>试试这些常用任务</h4>
        <p>点击卡片即可自动填充名称、提示词与调度，保存前可自由修改。</p>
      </div>
      {TEMPLATE_GROUPS.map((g) => (
        <div className="sch-tpl-group" key={g.title}>
          <div className="sch-tpl-group-title">
            <Sparkles size={14} />
            <strong>{g.title}</strong>
            <span>{g.hint}</span>
          </div>
          <div className="sch-tpl-grid">
            {g.items.map((t) => {
              const Icon = t.icon;
              return (
                <button
                  type="button"
                  className={"sch-tpl-card " + t.tint}
                  key={t.name}
                  onClick={() => onPick(t)}
                >
                  <span className="sch-tpl-ico">
                    <Icon size={19} />
                  </span>
                  <span className="sch-tpl-body">
                    <span className="sch-tpl-name">{t.name}</span>
                    <span className="sch-tpl-desc">{t.desc}</span>
                    <span className="sch-tpl-meta">
                      <Repeat size={11} /> {t.meta}
                      {t.push && <em>· 结果推送</em>}
                    </span>
                  </span>
                </button>
              );
            })}
          </div>
        </div>
      ))}
    </section>
  );
}

/* ============================ 新建 / 编辑表单（独立弹窗） ============================ */

export function ScheduleForm({
  api,
  db,
  base,
  draft,
  initial,
  toast,
  onDone,
  onCancel,
  openSettings,
  groupOptions = [],
}: {
  api: Api;
  db: any;
  base: any;
  draft: string;
  initial?: any | null;
  toast: (msg: string) => void;
  onDone: () => Promise<void> | void;
  onCancel: () => void;
  openSettings: () => void;
  groupOptions?: string[];
}) {
  const editingId = initial?.id || null;
  const initialName =
    initial?.name && initial.name !== initial?.run?.prompt?.slice(0, 24) ? initial.name : "";
  const todayWd = jsToPy(new Date().getDay());
  const [name, setName] = useState(initialName);
  const [prompt, setPrompt] = useState(initial?.run?.prompt || draft || "");
  const [period, setPeriod] = useState<string>(initial?.period || "每天");
  const [at, setAt] = useState(initial?.at || "21:10");
  const [weekdays, setWeekdays] = useState<number[]>(
    Array.isArray(initial?.weekdays) && initial.weekdays.length
      ? initial.weekdays
      : [todayWd],
  );
  const [monthDay, setMonthDay] = useState(Number(initial?.day) || 1);
  const [endMode, setEndMode] = useState<"long" | "date">(initial?.end ? "date" : "long");
  const [endDate, setEndDate] = useState(initial?.end || "");
  const [group, setGroup] = useState(initial?.group || "默认分组");
  const [perm, setPerm] = useState(initial?.run?.permission === "仅导出" ? "仅导出" : "只读");
  const [push, setPush] = useState(!!initial?.push);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const valid =
    prompt.trim().length > 0 &&
    /^\d{2}:\d{2}$/.test(at) &&
    (period !== "每周" || weekdays.length > 0) &&
    (endMode === "long" || !!endDate);

  function toggleWd(i: number) {
    setWeekdays((w) =>
      w.includes(i)
        ? w.length > 1
          ? w.filter((x) => x !== i)
          : w
        : [...w, i].sort(),
    );
  }

  function buildSpec() {
    return {
      name: name.trim(),
      period,
      at,
      day: period === "每月" ? monthDay : weekdays[0] ?? 0,
      weekdays: period === "每周" ? weekdays : undefined,
      end: endMode === "date" ? endDate : null,
      group: group.trim() || "默认分组",
      push,
      run: { ...base, prompt: prompt.trim(), permission: perm },
    };
  }

  async function submit() {
    if (!valid || busy) return;
    setBusy(true);
    setError("");
    try {
      if (editingId) {
        await api("/job/" + editingId, buildSpec());
        toast("定时任务已更新");
      } else {
        await api("/schedule", buildSpec());
        toast("已创建定时任务");
      }
      await onDone();
    } catch (e: any) {
      setError(e.message || "保存失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="sch-form">
      <input
        className="sch-name"
        placeholder="输入任务名称"
        value={name}
        onChange={(e) => setName(e.target.value)}
        maxLength={60}
      />

      <div className="sch-prompt-wrap">
        <textarea
          className="sch-prompt"
          placeholder="添加提示词，例如：汇总本周项目资料并导出 PPT"
          value={prompt}
          onChange={(e) => setPrompt(e.target.value)}
          rows={5}
        />
      </div>
      <span className="sch-modelhint">
        <CalendarClock size={14} />
        {base?.local === false ? "模型处理" : "本地处理"}
      </span>

      <div className="sch-optionbar">
        <label className="sch-opt">
          <Folder size={15} />
          <input
            list="sch-group-list-form"
            value={group}
            placeholder="选择分组"
            onChange={(e) => setGroup(e.target.value)}
            maxLength={40}
          />
        </label>
        <datalist id="sch-group-list-form">
          {groupOptions.map((g) => (
            <option key={g} value={g} />
          ))}
        </datalist>
        <div className="sch-perm">
          <ShieldCheck size={15} className={perm === "仅导出" ? "warn" : ""} />
          {["只读", "仅导出"].map((p) => (
            <button
              type="button"
              key={p}
              className={perm === p ? "on" : ""}
              onClick={() => setPerm(p)}
              title={
                p === "只读"
                  ? "只能检索、统计与读取资料"
                  : "允许生成并导出文件，仍不能执行外部写入"
              }
            >
              {p === "仅导出" ? "允许导出文件" : "只读"}
            </button>
          ))}
        </div>
      </div>
      <p className="sch-perm-note">
        <Info size={13} />
        定时任务无人值守，不支持「逐次确认」，默认只读；「允许导出」可生成 PPTX/DOCX
        等成果。按服务器时区（{db.timezone || "本地"}）执行。
      </p>

      {/* 重复 / 时间 / 有效期 */}
      <div className="sch-rulebar">
        <label className="sch-field">
          <Repeat size={15} />
          <span>重复：</span>
          <select value={period} onChange={(e) => setPeriod(e.target.value)}>
            {PERIODS.map((p) => (
              <option key={p} value={p}>
                {p}
              </option>
            ))}
          </select>
        </label>

        <label className="sch-field">
          <Clock size={15} />
          <span>时间：</span>
          <input type="time" value={at} onChange={(e) => setAt(e.target.value)} />
        </label>

        <label className="sch-field">
          <CalendarRange size={15} />
          <span>有效期：</span>
          <select
            value={endMode}
            onChange={(e) => setEndMode(e.target.value as "long" | "date")}
          >
            <option value="long">长期有效</option>
            <option value="date">指定日期</option>
          </select>
        </label>
      </div>

      {period === "每周" && (
        <div className="sch-weekdays">
          {WEEK.split("").map((w, i) => (
            <button
              type="button"
              key={i}
              className={weekdays.includes(i) ? "on" : ""}
              onClick={() => toggleWd(i)}
            >
              周{w}
            </button>
          ))}
        </div>
      )}
      {period === "每月" && (
        <div className="sch-inline">
          <span>每月执行日期</span>
          <select value={monthDay} onChange={(e) => setMonthDay(+e.target.value)}>
            {Array.from({ length: 28 }, (_, i) => i + 1).map((d) => (
              <option key={d} value={d}>
                {d} 日
              </option>
            ))}
          </select>
        </div>
      )}
      {endMode === "date" && (
        <div className="sch-inline">
          <span>截止日期（当天仍会执行）</span>
          <input type="date" value={endDate} onChange={(e) => setEndDate(e.target.value)} />
        </div>
      )}

      {db.push && (
        <label className="sch-push">
          <BellRing size={15} />
          <input
            type="checkbox"
            checked={push}
            onChange={(e) => setPush(e.target.checked)}
          />
          执行完成后推送结果到已配置的通知通道
        </label>
      )}

      <button type="button" className="sch-help-link" onClick={openSettings}>
        <BellRing size={14} /> 如何获取通知？
      </button>

      {error && <p className="sch-error">{error}</p>}

      <div className="sch-foot">
        <button type="button" className="sch-ghost" onClick={onCancel}>
          取消
        </button>
        <button type="button" className="sch-primary" disabled={!valid || busy} onClick={submit}>
          {busy ? "保存中…" : editingId ? "确定" : "确定"}
        </button>
      </div>
    </div>
  );
}

/* ============================ 任务列表管理页 ============================ */

export function ScheduleManager({
  jobs,
  groupOptions: groupProp,
  api,
  toast,
  refresh,
  openResult,
  removeJob,
  onCreate,
  onEdit,
  onUseTemplate,
  openSettings,
}: {
  jobs: any[];
  groupOptions?: string[];
  api: Api;
  toast: (msg: string) => void;
  refresh: () => Promise<void>;
  openResult: (id: string) => void;
  removeJob: (x: any) => void;
  onCreate: () => void;
  onEdit: (x: any) => void;
  onUseTemplate: (t: TaskTemplate) => void;
  openSettings: () => void;
}) {
  const groupOptions = useMemo(
    () => groupProp || Array.from(new Set(jobs.map((j) => j.group).filter(Boolean))),
    [groupProp, jobs],
  );

  async function jobAction(x: any, action: string) {
    try {
      await api(`/job/${x.id}/${action}`, {});
      await refresh();
      if (action === "run") toast("已触发，任务在后台执行");
    } catch (e: any) {
      toast(e.message || "操作失败");
    }
  }

  return (
    <div className="sch sch-manager">
      <div className="sch-mgr-bar">
        <div className="sch-mgr-sub">
          <span className="sch-count">{jobs.length}</span> 个定时任务 · 按服务器时区执行
          <button type="button" className="sch-help-link" onClick={openSettings}>
            <BellRing size={13} /> 通知配置
          </button>
        </div>
        <button type="button" className="sch-new" onClick={onCreate}>
          <Plus size={16} strokeWidth={2.4} /> 新建定时任务
        </button>
      </div>

      {jobs.length === 0 ? (
        <div className="sch-empty">
          <Inbox size={30} />
          <p>还没有定时任务，创建一个让 Agent 自动巡检与汇报。</p>
          <button type="button" className="sch-new" onClick={onCreate}>
            <Plus size={16} strokeWidth={2.4} /> 新建定时任务
          </button>
        </div>
      ) : (
        <div className="sch-jobs">
          {jobs.map((x) => {
            const expired = x.expired || (!x.enabled && !x.next && x.end);
            const paused = !x.enabled && !expired;
            return (
              <section className={"sch-job" + (expired ? " expired" : "")} key={x.id}>
                <div className="sch-job-main">
                  <div className="sch-job-title">
                    <strong>{x.name || x.run?.prompt}</strong>
                    {x.group && <span className="sch-group-tag">{x.group}</span>}
                    <span
                      className={
                        "sch-status " + (expired ? "end" : paused ? "pause" : "run")
                      }
                    >
                      <i />
                      {expired ? "已到期" : paused ? "已暂停" : "运行中"}
                    </span>
                  </div>
                  <small className="sch-job-rule">
                    <Repeat size={12} /> {describe(x)}
                  </small>
                  <small className="sch-job-next">
                    {x.next ? "下次执行：" + new Date(x.next * 1000).toLocaleString() : "无后续执行时间"}
                  </small>
                  {x.delivery && <small className="sch-delivery">推送：{x.delivery}</small>}
                </div>
                <div className="sch-job-actions">
                  {!expired && (
                    <button title="立即执行" onClick={() => jobAction(x, "run")}>
                      <Play size={14} />
                    </button>
                  )}
                  {!expired && (
                    <button
                      title={x.enabled ? "暂停" : "恢复"}
                      onClick={() => jobAction(x, "toggle")}
                    >
                      {x.enabled ? <Pause size={14} /> : <Play size={14} />}
                    </button>
                  )}
                  <button title="编辑" onClick={() => onEdit(x)}>
                    <Pencil size={14} />
                  </button>
                  {x.last && (
                    <button title="查看结果" onClick={() => openResult(x.last)}>
                      <Check size={14} />
                    </button>
                  )}
                  <button className="danger" title="删除" onClick={() => removeJob(x)}>
                    <Trash2 size={14} />
                  </button>
                </div>
              </section>
            );
          })}
        </div>
      )}

      <TaskTemplateGallery onPick={onUseTemplate} />
    </div>
  );
}
