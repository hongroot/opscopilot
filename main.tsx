import {DiagnosticProgress} from "./DiagnosticProgress";
import {diagnosisSteps,sampleEvidence} from "./diagnosis";
import {Login,Account} from "./Login";
import {AddModel,Groups,Pick,Policy,ModelPick} from "./Composer";
import {profile} from "./ExpertSettings";
import Market from "./Market";
import catalog from "./specialists.json";
import {Preferences,LocalFolder} from "./Preferences";
import {Settings as Gear} from "lucide-react";
import {
  Ellipsis,
  Pin,
  Archive,
  Copy,
  GitBranch,
  PenLine,
  RotateCcw,
  BookmarkPlus,
  Keyboard,
  History,
  CornerDownLeft,
} from "lucide-react";
import { Ops, pages, experts } from "./Ops";
import {
  Terminal,
  Activity,
  Network,
  Database,
  Layers,
  Cloud,
  WalletCards,
  Workflow,
} from "lucide-react";
import "./ops.css";
import { Runs, Files, ModelPanel, Plan } from "./Workspace";
import { ListChecks, Files as FolderFiles, Settings2, Eye } from "lucide-react";
import Hub from "./Hub";
import React, { useState as state, useEffect, useRef } from "react";
import { createRoot } from "react-dom/client";
import { useEditor, EditorContent } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import Placeholder from "@tiptap/extension-placeholder";
import MD from "react-markdown";
import gfm from "remark-gfm";
import {
  PanelLeft,
  Search,
  Funnel,
  MessageCirclePlus,
  Bot,
  Share2,
  Blocks,
  AlarmClockCheck,
  BookOpen,
  Shapes,
  Coffee,
  CodeXml,
  Palette,
  FileText,
  Wallet,
  ChartPie,
  SearchCheck,
  Presentation,
  Notebook,
  ChevronDown,
  ChevronRight,
  Plus,
  Zap,
  Mic,
  Send,
  FolderOpen,
  ShieldCheck,
  X,
  Square,
  Trash2,
  Check,
  Paperclip,
  Download,
  Clock,
  ArrowLeft,
} from "lucide-react";
import "./style.css";
const groups = [
  ["故障诊断", "集群巡检", "慢查询分析", "成本归因", "部署应用", "创建中间件"],
  [
    "文档处理",
    "金融服务",
    "数据分析及可视化",
    "深度研究",
    "幻灯",
    "产品策划",
    "会议纪要",
  ],
  ["代码审查", "调试", "前端开发", "单元测试", "技术文档", "架构设计"],
  ["海报设计", "品牌创意", "界面设计", "插画构思", "视频脚本", "创意文案"],
];
const opsPrompts = [
  "分析告警、异常日志与关联链路，给出根因假设和验证步骤",
  "检查 Kubernetes 集群健康状况和异常副本",
  "分析 MySQL 慢查询，给出索引和锁等待排查步骤",
  "分析混合云账单与分摊成本",
  "部署 checkout 到 staging",
  "创建 redis cache 到 staging",
];
const desc = [
  "提炼关键结论和待办事项",
  "对比财务指标并解释变化",
  "分析表格趋势并给出图表",
  "整理研究报告，标明依据",
  "制作一份包含大纲和图表的 PPT",
  "撰写产品需求文档",
  "整理会议结论、责任人和期限",
];
const icons = [
  FileText,
  Wallet,
  ChartPie,
  SearchCheck,
  Presentation,
  Share2,
  Notebook,
];
const templates = [
  ["K8s 集群巡检", "云原生专家", "根据提供的集群数据，检查节点、异常 Pod 和资源压力，列出证据、风险级别和只读验证步骤。"],
  ["告警根因分析", "Ops Agent", "关联告警、链路和最近变更，整理故障时间线，区分已确认原因与待验证假设。"],
  ["MySQL 慢查询", "DBA 数据库专家", "分析附件中的慢查询日志，按累计耗时排序，给出索引建议及 EXPLAIN 验证方法。"],
  ["混合云成本分析", "FinOps 专家", "按项目和云厂商汇总账单，标出未分摊费用并解释主要成本变化。"],
  ["代码审查", "软件工程师", "审查附带代码，按影响排序列出问题、修复建议和回归用例。"],
  ["项目周报", "写作编辑", "依据本周项目资料整理周报，列出已完成事项、风险、负责人和下周计划。"],
  ["数据分析", "数据分析师", "检查表格缺失值与异常值，汇总关键趋势并给出适合的图表。"],
  ["界面设计", "设计顾问", "根据提供的需求梳理主要使用路径，设计桌面和移动端布局，说明空状态和错误提示。"],
];
const narrow = () => innerWidth <= 760;
async function api(path = "", payload?: any, method?: string) {
  const r = await fetch("/api" + path, {
    method: method || (payload ? "POST" : "GET"),
    headers: {
      "x-studio": "1",
      ...(!payload || payload instanceof FormData
        ? {}
        : { "Content-Type": "application/json" }),
    },
    body: payload instanceof FormData ? payload : JSON.stringify(payload),
  });
  if(r.status===401 && !path.startsWith("/session")) location.reload();
  if (!r.ok) throw Error((await r.json()).detail || "服务异常");
  return path === "/run" ? r : await r.json();
}
function Chart({ data }) {
  let [name, points] = data,
    max = Math.max(1, ...points.map((x) => Math.abs(x[1])));
  return (
    <div className="chart">
      <b>
        {name} · 前 {points.length} 项
      </b>
      {points.map(([label, n], i) => (
        <div key={i}>
          <span>{label}</span>
          <div>
            <i
              style={{
                width: (Math.abs(n) / max) * 100 + "%",
                background: n < 0 ? "#dd845b" : "",
              }}
            />
          </div>
          {n.toLocaleString()}
        </div>
      ))}
    </div>
  );
}
function CraftPanel() {
  const [v, V] = state<any>(null);
  useEffect(() => {
    api("/craft-status").then(V);
  }, []);
  if (!v) return <p>检查当前工作区…</p>;
  if (!v.installed)
    return <p>当前服务器未安装 Craft Anything。安装说明见 OPS.md。</p>;
  return (
    <div>
      <p>{v.version}</p>
      <p>MCP 自检 · {v.mcp ? "通过" : "未通过"}</p>
      <p>Codex 注册 · {v.codex ? "已注册" : "未注册"}</p>
      <p>用于开发时核对公开页面，不会自动向外部服务发送当前项目文件。</p>
    </div>
  );
}
document.body.classList.toggle("dense",localStorage.dense==="yes");
function App({account}) {
  const [assistantExpanded, setAssistantExpanded] = state(false);
  const [hours,setHours]=state(Number(localStorage.contextHours)||6);
  const [enabled,setEnabled]=state(localStorage.contextEnabled==="yes");
  const [selectedTask, Choose] = state(""),
    [renamed, Rename] = state(""),
    [archive, ArchiveView] = state(false);

  const [page, Page] = state(""),
    [initial, Initial] = state("");
  function navigate(x, line = "") {
    Page(x);
    Initial(line);
    close();
  }
  function ask(text, role) {
    if (busy) {
      E("请等待当前任务结束");
      return;
    }
    fresh();
    R(role);
    const pref=profile(project,role);
    if(pref.mode){Y(pref.mode==="本地"||!db.models[pref.mode]);if(pref.mode!=="本地")O(pref.mode)}

    if(pref.skill)K(pref.skill);
    content(text);
  }

  const [priorPlan, Prior] = state([]);
  const [preview, Preview] = state<any>(null);
  const [db, set] = state<any>(),
    [project, P] = state(localStorage.project || ""),
    [closed, C] = state(narrow()),
    [tab, T] = state(0),
    [modal, M] = state(""),
    [thread, H] = state(""),
    [busy, B] = state(false),
    [draft, D] = state(""),
    [live, L] = state<any[]>([]),
    [files, F] = state<string[]>([]),
    [role, R] = state("Ops Agent"),
    [skill, K] = state(""),
    [mode, O] = state("快速"),
    [permission, A] = state("只读"),
    [out, U] = state("自动"),
    [ref, V] = state(""),
    [search, S] = state(""),
    [fold, G] = state(false),
    [spaces, W] = state(false),
    [err, E] = state(""),
    [local, Y] = state(true),
    [period, Q] = state("每天"),
    [filter, J] = state(""),
    [recording, Z] = state(false);
  const scroller = useRef<HTMLDivElement>(null),
    input = useRef<HTMLInputElement>(null),
    dialog = useRef<HTMLDialogElement>(null),
    bottom = useRef<HTMLDivElement>(null);
  const initialized = useRef(false);
  const refresh = async () => {
    let d = await api();
    if (!initialized.current) {
      initialized.current = true;
      Y(!d.models["快速"] || sessionStorage.opsLocal==="yes");
    }
    set(d);
    if (!d.project.some((x) => x.id === localStorage.project)) {
      localStorage.project = d.project[0].id;
      P(localStorage.project);
    }
  };
  useEffect(() => {
    let fail = (e) => {
      e.preventDefault();
      E(e.reason?.message || "操作失败");
    };
    window.addEventListener("unhandledrejection", fail);
    refresh();
    const timer = setInterval(() => {
      if (!document.hidden) refresh();
    }, 30000);
    return () => {
      clearInterval(timer);
      window.removeEventListener("unhandledrejection", fail);
    };
  }, []);
  useEffect(() => {
    if (modal !== "文件与成果") Preview(null);
    S("");
    if (modal) dialog.current?.showModal();
    else dialog.current?.close();
  }, [modal]);
  useEffect(() => {
    if (err) {
      const t = setTimeout(() => E(""), 5000);
      return () => clearTimeout(t);
    }
  }, [err]);
  useEffect(() => {
    bottom.current?.scrollIntoView({ block: "nearest" });
  }, [live, thread]);
  const [mention, showMention] = state<{from:number,to:number,q:string}|null>(null);
  const [cursor, highlight] = state(0);
  function matchExpert({editor}) {
    const {empty,$from,from}=editor.state.selection;
    const hit=empty && $from.parent.textBetween(0,$from.parentOffset).match(/(?:^|[^a-zA-Z0-9._%+-])([@＠]([^@＠\s]*))$/u);
    showMention(hit ? {from:from-hit[1].length,to:from,q:hit[2].toLowerCase()} : null);
    highlight(0);
  }
  useEffect(()=>{
    if(mention) document.querySelector('.expert-menu [aria-selected=true]')?.scrollIntoView({block:"nearest"});
  },[cursor,mention]);
  const editor = useEditor({
    onSelectionUpdate:matchExpert,
    onBlur:()=>showMention(null),
    extensions: [
      StarterKit,
      Placeholder.configure({
        placeholder: "今天帮你做些什么？ @ 选择专家， / 调用技能与指令",
      }),
    ],
    editorProps: { attributes: { "aria-label": "任务内容", role: "textbox" } },
    onUpdate: ({ editor }) => {
      let text = editor.getText();
      D(text);
      matchExpert({editor});
      if (text.endsWith("/") && /(^|\s)\/$/.test(text)) M("调用技能");
    },
  });
  useEffect(() => {
    const keys = (e: KeyboardEvent) => {
      if (!db || busy || modal || !(e.ctrlKey || e.metaKey)) return;
      if (e.key.toLowerCase() === "k") {
        e.preventDefault();
        M("搜索任务");
      }
      if (e.key.toLowerCase() === "b") {
        e.preventDefault();
        C((v) => !v);
      }
      if (e.key.toLowerCase() === "j") {
        e.preventDefault();
        fresh();
      }
    };
    window.addEventListener("keydown", keys);
    return () => window.removeEventListener("keydown", keys);
  }, [db, busy, modal]);
  if (!db) return <div className="loading">{err || "正在打开工作台…"}</div>;
  const matches=mention ? Array.from(new Set<string>([
    ...catalog.map(x=>x[0]), ...experts, ...db.expert.map(x=>x.name),
    "写作编辑","数据分析师","软件工程师","设计顾问","Ops Agent"
  ])).filter(name=>name.toLowerCase().replace(/\s/g,"").includes(mention.q)) : [];
  function mentionExpert(name:string){
    if(!mention || !name || busy) return;
    editor.chain().focus().deleteRange({from:mention.from,to:mention.to}).run();
    R(name);
    showMention(null);
  }

  const current = db.project.find((x) => x.id === project) || db.project[0],
    here = (x) => x.project === current.id,
    space = db.space.find((x) => x.id === current.space),
    tasks = db.thread
      .filter(here)
      .sort(
        (a, b) =>
          Number(!!b.pinned) - Number(!!a.pinned) || b.updated - a.updated,
      ),
    task = tasks.find((x) => x.id === thread),
    docs = db.file.filter(here),
    logs = busy ? live : task?.messages || [],
    jobs = db.schedule.filter(here);
  const chosen = tasks.find((x) => x.id === selectedTask);
  function details(t) {
    Choose(t.id);
    Rename(t.name);
    M("管理任务");
  }
  async function modify(op, end = 0, target = chosen) {
    if (!target || busy) return;
    const saved = await api("/conversations/" + project + "/" + target.id, {
      op,
      end,
      name: renamed.slice(0, 100),
    });
    await refresh();
    close();
    if (op === "branch") {
      ArchiveView(false);
      open(saved.id);
    } else if (op === "archive" && target.id === thread) fresh();
  }
  function downloadChat(t) {
    const text =
      "# " +
      t.name +
      "\n\n" +
      t.messages
        .map(
          (m) =>
            "## " +
            (m.role === "user" ? "我" : "opscopilot") +
            "\n\n" +
            m.content,
        )
        .join("\n\n");
    const link = document.createElement("a");
    link.href = URL.createObjectURL(
      new Blob([text], { type: "text/markdown;charset=utf-8" }),
    );
    link.download = t.name.replace(/[^a-z0-9一-鿿_-]/gi, "_") + ".md";
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 5000);
  }
  async function editFrom(i) {
    if (!task || busy) return;
    const msg = logs[i];
    await modify("branch", i, task);
    content(msg.content);
    F((msg.files || []).filter((id) => docs.some((x) => x.id === id)));
    R(msg.expert || "Ops Agent");
    K(msg.skill || "");
    E("原对话已保留，编辑后发送到新分支");
  }
  function close() {
    M("");
    if (narrow()) C(true);
  }
  function content(x = "") {
    editor?.commands.setContent(
      x
        ? {
            type: "doc",
            content: [
              { type: "paragraph", content: [{ type: "text", text: x }] },
            ],
          }
        : "",
    );
    D(x);
    editor?.commands.focus("end");
  }
  function fresh() {
    if (busy) return;
    A("只读");
    Page("");
    H("");
    ArchiveView(false);
    Prior([]);
    F([]);
    K("");
    V("");
    U("自动");
    content();
    close();
  }
  function select(id) {
    if (busy) return;
    localStorage.project = id;
    P(id);
    const text=draft;
    fresh();
    if(text) content(text);
  }
  function open(id) {
    if (!busy) {
      fresh();
      H(id);
    }
  }
  function useSkill(x) {
    K(x);
    close();
    let v = draft.replace(/\/$/, "");
    content(
      v ||
        opsPrompts[groups[0].indexOf(x)] ||
        (desc[groups[1].indexOf(x)] || "请完成" + x) + "：",
    );
    if (x === "幻灯") U("pptx");
  }
  async function add(kind, name = "", body = "", sp = current.space) {
    name = name || prompt("名称")?.trim();
    if (!name) return;
    if (["memory", "skill", "expert"].includes(kind)) {
      body = body || prompt("内容或指令")?.trim();
      if (!body) return;
    }
    let x = await api("/add/" + kind, { name, body, project, space: sp });
    if (kind === "space") return add("project", "默认项目", "", x.id);
    await refresh();
    if (kind === "project") select(x.id);
  }
  async function remove(x) {
    if (confirm("删除「" + x.name + "」？")) {
      await api("/" + x.id, undefined, "DELETE");
      if (x.id === thread) fresh();
      F(files.filter((id) => id !== x.id));
      await refresh();
    }
  }
  async function upload(list: FileList) {
    for (let file of Array.from(list)) {
      let f = new FormData();
      f.append("file", file);
      let x = await api("/upload/" + project, f);
      F((a) => [...a, x.id].slice(-10));
      await refresh();
    }
  }
  const {memory,knowledge,turns,guidance,mcp,reviewers}=profile(project,role);
  const payload = {
    memory,knowledge,turns,guidance,mcp,reviewers,economy:localStorage.economy==="yes",
    project,
    prompt: draft.trim(),
    thread,
    files,
    role,
    skill,
    mode,
    permission,
    output: out,
    local,
    ref,
  };
  const diagnostic = skill==="故障诊断" || /根因|故障诊断|模拟排障/.test(draft);
  function selectDiagnosticModel(){
    if (!db.models["快速"]) return M("模型中心");
    O("快速"); Y(false); sessionStorage.removeItem("opsLocal");
  }
  function recoverDiagnosis(request){
    if (draft.trim() && !confirm("用这条问题替换当前草稿？")) return;
    R(request.expert || "Ops Agent");
    K(request.skill || "故障诊断");
    F((request.files || []).filter(id=>docs.some(x=>x.id===id)));
    content(request.content);
    selectDiagnosticModel();
  }
  async function loadSample() {
    const before = editor.getText();
    try {
      const evidence = sampleEvidence(await api("/demo-hubs/prod"));
      if (editor.getText()!==before) return E("输入已改变，请重新加载样本");
      K("故障诊断");
      content((before.trim() || opsPrompts[0])+"\n"+evidence);
    } catch { E("MCP 模拟取证失败，请重试"); }
  }
  async function submit(plan: string[] = []) {
    if (!payload.prompt || busy) return;
    if (diagnostic && local && !plan.length && !confirm("当前为本地模式，只能检索资料。确定只做本地检索？取消可选择模型进行三步分析。")) {
      selectDiagnosticModel();
      return;
    }
    if (diagnostic && !local && !plan.length) plan = diagnosisSteps;
    if (diagnostic && !local && !db.models[mode] && mode!=="均衡") return M("模型中心");
    if (
      /^(部署|发布)\s*[a-z0-9.-]+\s*(到|至)\s*[a-z0-9.-]+$|^创建\s*(mysql|redis|elasticsearch|rocketmq)\s+/i.test(
        payload.prompt,
      )
    ) {
      navigate("部署与编排", payload.prompt);
      return;
    }
    B(true);
    close();
    const expired=enabled && task && Date.now()/1000-task.updated>=hours*3600;
    let base = [...(expired?[]:logs), { role: "user", content: draft, files, skill, expert: role }],
      m: any = { role: "assistant", content: "", logs: [], artifacts: [] };
    L([...base, m]);
    content();
    F([]);
    V("");
    try {
      const stream = (await api("/run", { ...payload, thread:expired?"":thread, plan })).body
        .pipeThrough(new TextDecoderStream())
        .getReader();
      let buf = "";
      while (true) {
        let { done, value } = await stream.read();
        if (done) break;
        buf += value;
        let parts = buf.split("\n\n");
        buf = parts.pop()!;
        for (let line of parts) {
          if (!line.startsWith("data: ")) continue;
          let [k, v] = JSON.parse(line.slice(6));
          if (k === "thread") H(v);
          if (k === "step") m.logs.push(v);
          if (k === "chart") m.chart = v;
          if (k === "text") m.content += v;
          if (k === "artifact") m.artifacts.push(v);
          if (k === "error") throw Error(v);
          if (k === "approve") {
            let ok = confirm(
              "批准执行 " + v.tool + "？\n" + JSON.stringify(v.args, null, 2),
            );
            await api("/confirm/" + v.id + "/" + ok, {});
          }
          L([...base, { ...m }]);
        }
      }
    } catch (e) {
      E(e.message);
      content(payload.prompt);
    } finally {
      try {
        await refresh();
      } finally {
        B(false);
      }
    }
  }
  function voice() {
    let Win = window as any,
      Rec = Win.SpeechRecognition || Win.webkitSpeechRecognition;
    if (!Rec) return E("请使用支持语音识别的浏览器");
    if (
      recording ||
      !confirm("使用浏览器语音服务？音频可能发送给浏览器服务商。")
    )
      return;
    let r = new Rec();
    r.lang = "zh-CN";
    r.onresult = (e) => content(draft + e.results[0][0].transcript);
    r.onerror = () => E("无法识别，请检查麦克风权限");
    r.onend = () => Z(false);
    r.start();
    Z(true);
  }
  function renderFile(x) {
    return (
      <a className="download" key={x.id} href={"/api/file/" + x.id}>
        <Download size={16} />
        {x.name}
      </a>
    );
  }
  function del(x) {
    return (
      <button title="删除" onClick={() => remove(x)}>
        <Trash2 />
      </button>
    );
  }
  function options(list, active, fn) {
    return list.map((x) => (
      <button
        key={x}
        onClick={() => {
          fn(x);
          close();
        }}
      >
        {x}
        {active === x && <Check />}
      </button>
    ));
  }
  function topic(title, arr, fn) {
    return (
      <>
        <h5>{title}</h5>
        {arr.map((x) => (
          <div className="pair" key={x.id}>
            <button onClick={() => fn(x)}>{x.name}</button>
            {del(x)}
          </div>
        ))}
      </>
    );
  }
  function panel() {
    switch (modal) {
      case "设置": return <Preferences {...{api,modal:M,navigate,close,db,hours,setHours,enabled,setEnabled}}/>;
      case "打开文件夹": return <LocalFolder {...{upload,modal:M,close}}/>;
      case "发现": {
        const matches = templates.filter(t => t.join(" ").toLowerCase().includes(search.trim().toLowerCase()));
        return <>
          <input type="search" aria-label="搜索任务模板" placeholder="搜索任务模板或助理" value={search} onChange={e => S(e.target.value)} />
          {!matches.length && <p>没有匹配的模板，请换个关键词。</p>}
          {matches.map(([title, expert, prompt]) =>
            <button key={title} className="recipe" disabled={busy} onClick={() => ask(prompt, expert)}>
              <strong>{title}</strong><small>{expert}</small><span>{prompt}</span>
            </button>)}
        </>;
      }
      case "管理任务":
        return chosen ? (
          <div className="threadmenu">
            <form
              className="line"
              onSubmit={(e) => {
                e.preventDefault();
                modify("rename");
              }}
            >
              <input
                aria-label="任务名称"
                value={renamed}
                maxLength={100}
                onChange={(e) => Rename(e.target.value)}
              />
              <button disabled={busy || !renamed.trim()}>重命名</button>
            </form>
            <button disabled={busy} onClick={() => modify("pin")}>
              <Pin />
              {chosen.pinned ? "取消置顶" : "置顶任务"}
            </button>
            <button disabled={busy} onClick={() => modify("archive")}>
              <Archive />
              {chosen.archived ? "移回任务列表" : "归档任务"}
            </button>
            <button
              disabled={busy}
              onClick={() => modify("branch", chosen.messages.length)}
            >
              <GitBranch />
              创建对话分支
            </button>
            <button onClick={() => downloadChat(chosen)}>
              <Download />
              导出 Markdown 对话
            </button>
            <button
              disabled={busy}
              onClick={async () => {
                await remove(chosen);
                close();
              }}
            >
              <Trash2 />
              删除任务
            </button>
          </div>
        ) : (
          <p>任务已移除</p>
        );
      case "引用对话":
      case "搜索任务":
        return (
          <>
            <input
              placeholder="输入关键词"
              value={search}
              onChange={(e) => S(e.target.value)}
            />
            {!tasks.length && <p>当前项目还没有任务。</p>}
            {tasks
              .filter((t) =>
                (t.name + JSON.stringify(t.messages))
                  .toLowerCase()
                  .includes(search.toLowerCase()),
              )
              .map((t) => (
                <div className="pair" key={t.id}>
                  <button
                    onClick={() => {
                      if (modal === "引用对话") {
                        V(t.id);
                        close();
                        content(draft.replace(/@$/, ""));
                      } else open(t.id);
                    }}
                  >
                    {t.name}
                  </button>
                  {del(t)}
                </div>
              ))}
          </>
        );
      case "筛选任务":
        return options(
          ["全部", "今天", "最近七天", "有附件", "有成果"],
          filter,
          (x) => J(x === "全部" ? "" : x),
        );
      case "项目":
        return (
          <>
            {db.space.map((s) => (
              <div key={s.id}>
                <h5>{s.name}</h5>
                {db.project
                  .filter((p) => p.space === s.id)
                  .map((p) => (
                    <button key={p.id} onClick={() => select(p.id)}>
                      {p.name}
                      {p.id === project && <Check />}
                    </button>
                  ))}
                <button onClick={() => add("project", "", "", s.id)}>
                  <Plus />
                  新建项目
                </button>
              </div>
            ))}
            <button className="primary" onClick={() => add("space")}>
              新建空间
            </button>
          </>
        );
      case "助理":
        return (
          <>
            {options(
              [
                "Ops Agent",
                ...new Set([...catalog.map(x=>x[0]), ...experts]),
                "写作编辑",
                "数据分析师",
                "软件工程师",
                "设计顾问",
              ],
              role,
              R,
            )}
            {topic("自定义专家", db.expert, (x) => {
              R(x.name);
              close();
            })}
            <button onClick={() => add("expert")}>
              <Plus />
              创建专家
            </button>
          </>
        );
      case "专家 · 技能 · 连接器":
        return (
          <>
            {["助理", "调用技能", "连接器"].map((x, i) => (
              <button key={x} onClick={() => M(x)}>
                {["专家与角色", "技能市场", "MCP 连接器"][i]}
                <ChevronRight />
              </button>
            ))}
          </>
        );
      case "调用技能":
        return (
          <>
            {groups.map((g, i) => (
              <div key={i}>
                <h5>{["智能运维", "日常办公", "代码开发", "创意设计"][i]}</h5>
                <div className="grid">{options(g, skill, useSkill)}</div>
              </div>
            ))}
            {topic("我的技能", db.skill, (x) => useSkill(x.name))}
            <button onClick={() => add("skill")}>
              <Plus />
              添加技能指令
            </button>
          </>
        );
      case "执行计划":
        return (
          <Plan
            api={api}
            payload={payload}
            send={submit}
            models={{...db.models,均衡:db.models[draft.trim().length>=500?"深度":"快速"]}}
            initial={priorPlan}
          />
        );
      case "添加模型": return <AddModel {...{api,refresh,db,close,O,Y,mode}}/>;
      case "模型中心":
        return <ModelPanel api={api} refresh={refresh} activate={() => { O("快速"); Y(false); sessionStorage.removeItem("opsLocal"); }} />;
      case "文件与成果":
        return (
          <Files
            api={api}
            project={project}
            initial={preview}
            items={[...docs, ...db.artifact.filter(here)]}
            refresh={refresh}
            db={db}
            upload={() => input.current.click()}
          />
        );
      case "执行中心":
        return (
          <Runs
            api={api}
            project={project}
            refresh={refresh}
            go={open}
            busy={busy}
            reuse={(r) => {
              fresh();
              Prior(r.plan || []);
              F(r.files.filter((id) => docs.some((x) => x.id === id)));
              R(r.role);
              K(r.skill);
              A("只读");
              O(r.mode);
              U(r.output);
              Y(r.local || !db.models[r.mode]);
              V(tasks.some((x) => x.id === r.ref) ? r.ref : "");
              content(r.prompt);
            }}
          />
        );
      case "连接器":
        return <Hub api={api} project={project} />;
      case "资料库":
        return (
          <>
            <p>{current.name} · 项目资料会参与检索，附件可手动选择。</p>
            <button className="primary" onClick={() => input.current.click()}>
              <Plus />
              导入文件
            </button>
            <h5>文档与数据</h5>
            {docs.map((x) => (
              <div className="pair" key={x.id}>
                <button
                  onClick={() =>
                    F(
                      files.includes(x.id)
                        ? files.filter((i) => i !== x.id)
                        : [...files, x.id].slice(-10),
                    )
                  }
                >
                  {files.includes(x.id) && <Check />}
                  {x.name}
                </button>
                {renderFile({ ...x, name: "" })}
                {del(x)}
              </div>
            ))}
            {topic("长期记忆", db.memory.filter(here), (x) => alert(x.body))}
            <button onClick={() => add("memory")}>
              <Plus />
              记住一条偏好
            </button>
            <h5>生成的文件</h5>
            {db.artifact.filter(here).map((x) => (
              <div className="pair" key={x.id}>
                {renderFile(x)}
                {del(x)}
              </div>
            ))}
            <button onClick={close}>完成选择</button>
          </>
        );
      case "定时任务":
      case "自动化":
        return (
          <>
            <p>
              按服务器时间（{db.timezone}
              ）执行，结果保存在任务列表。自动化禁用外部工具。
            </p>
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                let f = new FormData(e.currentTarget);
                await api("/schedule", {
                  period,
                  push: f.get("push") === "on",
                  at: f.get("at"),
                  day: Number(f.get("day") || 0),
                  run: { ...payload, prompt: f.get("prompt") },
                });
                await refresh();
                E("已创建定时任务");
              }}
            >
              <textarea
                placeholder="例如：汇总本周项目资料，导出 PPT"
                name="prompt"
                required
                defaultValue={draft}
              />
              <div className="pair">
                <select value={period} onChange={(e) => Q(e.target.value)}>
                  {["每天", "每周", "每月"].map((x) => (
                    <option key={x}>{x}</option>
                  ))}
                </select>
                {period !== "每天" && (
                  <select name="day">
                    {Array.from(
                      { length: period === "每周" ? 7 : 28 },
                      (_, i) => (
                        <option key={i} value={period === "每周" ? i : i + 1}>
                          {period === "每周"
                            ? "周" + "一二三四五六日"[i]
                            : i + 1 + "日"}
                        </option>
                      ),
                    )}
                  </select>
                )}
                <input required type="time" name="at" defaultValue="09:00" />
              </div>
              {db.push && (
                <label>
                  <input
                    type="checkbox"
                    style={{ width: "auto" }}
                    name="push"
                  />{" "}
                  将结果发送至已配置的推送地址
                </label>
              )}
              <button className="primary">
                创建 · {local ? "本地处理" : "模型处理"}
              </button>
            </form>
            {jobs.map((x) => (
              <section key={x.id}>
                <h5>{x.run.prompt}</h5>
                <small>
                  {x.delivery} {x.period} ·{" "}
                  {new Date(x.next * 1000).toLocaleString()}
                </small>
                <div className="pair">
                  {["run", "toggle"].map((a, i) => (
                    <button
                      key={a}
                      onClick={async () => {
                        await api("/job/" + x.id + "/" + a, {});
                        await refresh();
                      }}
                    >
                      {i ? (x.enabled ? "暂停" : "恢复") : "立即执行"}
                    </button>
                  ))}
                  {x.last && <button onClick={() => open(x.last)}>结果</button>}
                  <button onClick={() => remove({ ...x, name: x.run.prompt })}>
                    <Trash2 />
                  </button>
                </div>
              </section>
            ))}
          </>
        );
      case "运行模式":
        return (
          <>
            <p>
              本地模式可处理表格和检索文档。模型模式会发送提示词、近十条消息和相关项目资料。
            </p>
            <button
              onClick={() => {
                Y(true);
                close();
              }}
            >
              本地处理 {local && <Check />}
            </button>
            <button onClick={() => M("模型中心")}>
              配置模型
              <ChevronRight />
            </button>
            {["快速", "深度"].map((x) => (
              <button
                key={x}
                disabled={!db.models[x]}
                onClick={() => {
                  O(x);
                  Y(false);
                  close();
                }}
              >
                {x} · {db.models[x] || "未配置模型"}
                {!local && mode === x && <Check />}
              </button>
            ))}
          </>
        );
      case "执行权限":
        return <p>新任务默认只读。点击输入框下方的「默认权限」可为当前任务开启完全访问，允许导出文件及逐次确认的外部工具调用。新建任务或切换分组时自动恢复只读。</p>;
      case "导出格式":
        return options(["自动", "pptx", "docx", "md", "仅文本"], out, U);
      case "Craft Anything":
        return <CraftPanel />;
      case "我的草稿": {
        const list = JSON.parse(
          sessionStorage.getItem("drafts-" + project) || "[]",
        );
        return (
          <>
            <p>草稿只存放在当前浏览器标签页，关闭后清除。</p>
            <button
              disabled={!draft.trim()}
              onClick={() => {
                sessionStorage.setItem(
                  "drafts-" + project,
                  JSON.stringify(
                    [{ text: draft, role, files, skill }, ...list].slice(0, 15),
                  ),
                );
                close();
                E("已保存草稿");
              }}
            >
              保存当前输入
            </button>
            {list.map((x, i) => (
              <div className="pair" key={i}>
                <button
                  disabled={busy}
                  onClick={() => {
                    fresh();
                    content(x.text);
                    R(x.role);
                    K(x.skill);
                    F(x.files.filter((id) => docs.some((d) => d.id === id)));
                  }}
                >
                  {x.text.slice(0, 72)}
                </button>
                <button
                  title="删除草稿"
                  onClick={() => {
                    sessionStorage.setItem(
                      "drafts-" + project,
                      JSON.stringify(list.filter((_, j) => j !== i)),
                    );
                    S(String(Date.now()));
                  }}
                >
                  <Trash2 />
                </button>
              </div>
            ))}
          </>
        );
      }
      case "更多":
        return (
          <>
            {[
              "我的草稿",
              "运行模式",
              "导出格式",
              "连接器",
              "搜索任务",
              "资料库",
              "专家 · 技能 · 连接器",
            ].map((x) => (
              <button key={x} onClick={() => M(x)}>
                {x}
                <ChevronRight />
              </button>
            ))}
            <button onClick={() => M("Craft Anything")}>
              <Terminal />
              Craft Anything
            </button>
            <h5>快捷键</h5>
            <p>Ctrl / ⌘ + J 新建任务　·　K 搜索　·　B 切换侧栏</p>
            <h5>灵感</h5>
            {options(
              [
                "提炼项目中的待办事项",
                "分析表格并生成 PPT",
                "整理本周项目简报",
              ],
              null,
              content,
            )}
          </>
        );
    }
  }
  const visible = tasks
    .filter((t) => !!t.archived === archive)
    .filter(
      (t) =>
        !filter ||
        (filter === "今天" &&
          new Date(t.updated * 1000).toDateString() ===
            new Date().toDateString()) ||
        (filter === "最近七天" && Date.now() / 1000 - t.updated < 604800) ||
        (filter === "有附件" && t.messages.some((m) => m.files?.length)) ||
        (filter === "有成果" && t.messages.some((m) => m.artifacts?.length)),
    );
  return (
    <div className={closed ? "closed" : ""}>
      <button id="open" title="展开侧栏" onClick={() => C(false)}>
        <PanelLeft />
      </button>
      <aside>
        <header>
          <button className="brand" onClick={fresh}>opscopilot<small>1.2.0</small></button>
          <button className="app-toggle" popoverTarget="app-picker">发现应用<ChevronDown /></button>
        </header>
        <nav>
          <button
            className={!page && !thread ? "active" : ""}
            disabled={busy}
            onClick={fresh}
          >
            <MessageCirclePlus />
            新建任务
          </button>
          <div className="assistant-row">
            <button aria-expanded={assistantExpanded} onClick={() => setAssistantExpanded(v => !v)}><Bot/><span>助理</span><small className="beta">BETA</small></button>
            {assistantExpanded && <>
            <button aria-label="打开文件夹" data-tip="打开文件夹" onClick={()=>M("打开文件夹")}><FolderOpen/></button>
            <button aria-label="设置" data-tip="设置" onClick={()=>M("设置")}><Gear/></button>
            </>}
          </div>
          <button className={page==="市场"?"active":""} onClick={() => navigate("市场")}>
            <Blocks />专家·技能·连接器
          </button>
          <button onClick={() => M("定时任务")}>
            <AlarmClockCheck />定时任务
          </button>
          <button onClick={() => M("资料库")}>
            <BookOpen />
            资料库
          </button>
          <button onClick={() => M("发现")}><Shapes />发现</button>
        </nav>
        <div className="taskhead">
          {archive ? "已归档" : "历史任务"}
          <button title="收起侧栏" onClick={() => C(true)}><PanelLeft /></button>
          <button
            title="切换归档任务"
            onClick={() => {
              ArchiveView(!archive);
              G(false);
            }}
          >
            <Archive />
          </button>
          <button title="搜索任务" onClick={() => M("搜索任务")}>
            <Search />
          </button>
          <button title="筛选任务" onClick={() => M("筛选任务")}>
            <Funnel />
          </button>
        </div>
        <section>
          <button onClick={() => G(!fold)}>
            任务 ({visible.length}) {filter}
            {fold ? <ChevronRight /> : <ChevronDown />}
          </button>
          {!fold &&
            visible.map((t) => (
              <div
                className={
                  "taskitem " + (thread === t.id && !page ? "active" : "")
                }
                key={t.id}
              >
                <button onClick={() => open(t.id)} title={t.name}>
                  {t.pinned && <Pin />}
                  <span>{t.name}</span>
                </button>
                <button title="管理任务" onClick={() => details(t)}>
                  <Ellipsis />
                </button>
              </div>
            ))}
          <button onClick={() => W(!spaces)}>
            空间 ({db.space.length})<ChevronDown />
          </button>
          {spaces &&
            db.space.map((s) => (
              <button
                key={s.id}
                onClick={() =>
                  select(
                    db.project.find((x) => x.space === s.id)?.id || current.id,
                  )
                }
              >
                {s.name}
              </button>
            ))}
        </section>
        <Account account={account} modal={M}/>
      </aside>
      {page==="市场" ? <Market {...{db,project,tasks,api,ask,add,groups,busy}} activate={x=>{Page("");useSkill(x)}}/> : page ? (
        <Ops
          key={page + project}
          project={current}
          page={page}
          initial={initial}
          db={db}
          api={api}
          modal={M}
          ask={ask}
          navigate={navigate}
        >
          <div className="ops-links" role="navigation" aria-label="运维功能">
            <div>
              <strong>运行与交付</strong>
              {pages.slice(0, 6).map(([name, Icon]) => (
                <button key={name} aria-current={page === name ? "page" : undefined} onClick={() => navigate(name)}>
                  <Icon />{name}
                </button>
              ))}
            </div>
            <div>
              <strong>智能协作</strong>
              {pages.slice(6).map(([name, Icon]) => (
                <button key={name} aria-current={page === name ? "page" : undefined} onClick={() => navigate(name)}>
                  <Icon />{name}
                </button>
              ))}
          {[
            ["执行中心", ListChecks],
            ["文件与成果", FolderFiles],
            ["自动化", AlarmClockCheck],
            ["模型中心", Settings2],
            ["更多", Shapes],
          ].map(([name, I]: any) => (
            <button key={name} onClick={() => M(name)}>
              <I />
              {name}
            </button>
          ))}
            </div>
          </div>
        </Ops>
      ) : (
        <main className={logs.length ? "chat" : ""}>
          <div className="wrap">
            {!logs.length ? (
              <>
                <div className="hero">
                  <div className="mark">
                    <Terminal />
                  </div>
                  <h1>opscopilot</h1>
                </div>
                <div className="tabs">
                  {[Activity, Coffee, CodeXml, Palette].map((I, i) => (
                    <button
                      key={i}
                      className={tab === i ? "on" : ""}
                      onClick={() => {
                        T(i);
                        scroller.current!.scrollLeft = 0;
                      }}
                    >
                      <I />
                      {["智能运维", "日常办公", "代码开发", "创意设计"][i]}
                    </button>
                  ))}
                </div>
                <div className="row">
                  <div className="chips" ref={scroller}>
                    {groups[tab].map((x, i) => {
                      let I =
                        tab === 0
                          ? [
                              Activity,
                              Layers,
                              Database,
                              WalletCards,
                              Cloud,
                              Workflow,
                            ][i]
                          : icons[i];
                      return (
                        <button key={x} onClick={() => useSkill(x)}>
                          <I />
                          {x}
                        </button>
                      );
                    })}
                  </div>
                  <img className="cat" src="/cat.svg" alt="智能助理" />
                  <button
                    className="next"
                    title="更多指令"
                    onClick={() => {
                      let e = scroller.current!;
                      e.scrollTo({
                        left:
                          e.scrollLeft + e.clientWidth >= e.scrollWidth - 2
                            ? 0
                            : e.scrollLeft + e.clientWidth * 0.65,
                        behavior: "smooth",
                      });
                    }}
                  >
                    <ChevronRight />
                  </button>
                </div>
              </>
            ) : (
              <div className="history">
                {task && (
                  <div className="threadbar">
                    <span>{task.name}</span>
                    <button title="管理当前任务" onClick={() => details(task)}>
                      <Ellipsis />
                    </button>
                  </div>
                )}
                {logs.map((m, i) => (
                  <article className={m.role} key={i}>
                    {m.role === "user" ? (
                      <>
                        {m.content}
                        {m.files
                          ?.map((id) => docs.find((x) => x.id === id))
                          .filter(Boolean)
                          .map(renderFile)}
                      </>
                    ) : (
                      <>
                        <strong>opscopilot</strong>
                        {m.status && m.status !== "completed" && (
                          <small>
                            {m.status === "failed" ? "执行失败" : "已取消"}
                          </small>
                        )}
                        {(logs[i-1]?.skill==="故障诊断" || /根因|故障诊断|模拟排障/.test(logs[i-1]?.content||"")) &&
                          <DiagnosticProgress message={m} request={logs[i-1]} active={busy && i===logs.length-1}
                            retry={!busy && i===logs.length-1 ? recoverDiagnosis : null}/>}
                        {m.logs?.map((x, j) => (
                          <small key={j}>
                            <span>·</span> {x}
                          </small>
                        ))}
                        <MD
                          remarkPlugins={[gfm]}
                          components={{
                            img: () => null,
                            a: ({ href, children }) => (
                              <a
                                href={
                                  /^https?:/.test(href || "") ? href : undefined
                                }
                                target="_blank"
                                rel="noreferrer"
                              >
                                {children}
                              </a>
                            ),
                          }}
                        >
                          {m.content}
                        </MD>
                        {m.chart && <Chart data={m.chart} />}
                        {m.artifacts?.map((x) => (
                          <div className="line" key={x.id}>
                            {renderFile(x)}
                            <button
                              onClick={() => {
                                Preview(x);
                                M("文件与成果");
                              }}
                            >
                              <Eye />
                              预览
                            </button>
                          </div>
                        ))}
                        {busy && i === logs.length - 1 && <em>处理中…</em>}
                      </>
                    )}
                    {!busy && task && (
                      <div className="message-actions">
                        <button
                          title="复制"
                          onClick={async () => {
                            await navigator.clipboard.writeText(m.content);
                            E("已复制");
                          }}
                        >
                          <Copy />
                        </button>
                        <button
                          title="从此处分支"
                          onClick={() => modify("branch", i + 1, task)}
                        >
                          <GitBranch />
                        </button>
                        {m.role === "user" ? (
                          <button
                            title="编辑并重发"
                            onClick={() => editFrom(i)}
                          >
                            <PenLine />
                          </button>
                        ) : (
                          <>
                            {i > 0 && logs[i - 1].role === "user" && (
                              <button
                                title="重新生成前检查输入"
                                onClick={() => editFrom(i - 1)}
                              >
                                <RotateCcw />
                              </button>
                            )}
                            <button
                              title="保存为项目记忆"
                              onClick={async () => {
                                if (
                                  confirm(
                                    "将此回复前 800 字保存到当前项目记忆？",
                                  )
                                ) {
                                  await add(
                                    "memory",
                                    task.name,
                                    m.content.slice(0, 800),
                                  );
                                  E("已保存到项目记忆");
                                }
                              }}
                            >
                              <BookmarkPlus />
                            </button>
                          </>
                        )}
                      </div>
                    )}
                  </article>
                ))}
                <div ref={bottom} />
              </div>
            )}
            <div className="base">
              <div
                className="box"
                onDrop={(e) => {
                  if (e.dataTransfer.files.length) {
                    e.preventDefault();
                    upload(e.dataTransfer.files);
                  }
                }}
                onDragOver={(e) => e.preventDefault()}
              >
                <div className="badges">
                  {role !== "Ops Agent" && (
                    <button onClick={() => R("Ops Agent")}>
                      {role}
                      <X />
                    </button>
                  )}
                  {skill && (
                    <button onClick={() => K("")}>
                      {skill}
                      <X />
                    </button>
                  )}
                  {diagnostic && <>
                    {local ? <button disabled={busy} onClick={()=>{
                      if (!db.models["快速"]) return M("模型中心");
                      O("快速"); Y(false); sessionStorage.removeItem("opsLocal");
                    }}>{db.models["快速"]?"切换模型分析":"配置模型分析"}</button> :
                      <span title={diagnosisSteps.join("\n")}>取证 → 关联 → 根因验证</span>}
                    {!draft.includes("【模拟排障") && <button disabled={busy} onClick={loadSample}>＋ MCP 模拟证据</button>}
                  </>}
                  {ref && (
                    <button onClick={() => V("")}>
                      引用 · {tasks.find((t) => t.id === ref)?.name}
                      <X />
                    </button>
                  )}
                  {docs
                    .filter((f) => files.includes(f.id))
                    .map((f) => (
                      <button
                        key={f.id}
                        onClick={() => F(files.filter((i) => i !== f.id))}
                      >
                        <Paperclip />
                        {f.name}
                        <X />
                      </button>
                    ))}
                </div>
                {mention && !busy && <div className="expert-menu" role="listbox" aria-label="选择专家" onMouseDown={e=>e.preventDefault()}>
                  <small>{matches.length ? "选择专家 · "+matches.length : "未找到匹配的专家"}</small>
                  {matches.map((name,i)=><button key={name} role="option" aria-selected={cursor===i} onClick={()=>mentionExpert(name)}>
                    <Bot/>{name}
                  </button>)}
                </div>}
                <EditorContent
                  editor={editor}
                  onKeyDownCapture={(e) => {
                    if (e.nativeEvent.isComposing || e.keyCode===229) return;
                    if(mention && !busy && !e.shiftKey && ["ArrowDown","ArrowUp","Enter","Escape"].includes(e.key)){
                      e.preventDefault();
                      e.stopPropagation();
                      if(e.key==="Escape") showMention(null);
                      else if(e.key==="Enter") mentionExpert(matches[cursor]);
                      else if(matches.length) highlight((cursor+(e.key==="ArrowDown"?1:-1)+matches.length)%matches.length);
                      return;
                    }
                    if (
                      e.key === "Enter" &&
                      !e.shiftKey &&
                      !e.nativeEvent.isComposing
                    ) {
                      e.preventDefault();
                      e.stopPropagation();
                      submit();
                    }
                  }}
                />
                <div className="bar">
                  <Pick label="" icon={Plus} disabled={busy}>
                    <button onClick={()=>input.current.click()}><Plus/>上传文件</button>
                    <button onClick={()=>M("引用对话")}><History/>引用对话</button>
                    <button onClick={()=>M("助理")}><Bot/>选择助理</button>
                    <button onClick={()=>M("导出格式")}><Download/>导出格式 · {out}</button>
                    <button disabled={!draft.trim()} onClick={()=>M("执行计划")}><ListChecks/>计划</button>
                  </Pick>
                  <ModelPick {...{db,mode,local,O,Y,M,busy}}/>
                  <button title="语音输入" onClick={voice}>
                    {recording ? "录音中" : <Mic />}
                  </button>
                  {busy ? (
                    <button
                      id="send"
                      title="停止"
                      onClick={() => api("/stop/" + thread, {})}
                    >
                      <Square />
                    </button>
                  ) : (
                    <button
                      id="send"
                      title="发送"
                      onClick={() => submit()}
                      disabled={!draft.trim()}
                    >
                      <Send />
                    </button>
                  )}
                </div>
              </div>
              <footer>
                <Groups {...{current,db,modal:M,select,add,busy}}/>
                <Policy {...{permission,A,busy}}/>
              </footer>
            </div>
          </div>
        </main>
      )}
      <input
        type="file"
        hidden
        multiple
        accept=".go,.log,.yaml,.csv,.xlsx,.docx,.pptx,.pdf,.md,.txt,.json,.js,.ts,.py"
        ref={input}
        onChange={(e) => {
          if (e.target.files) upload(e.target.files);
          e.target.value = "";
        }}
      />
      <dialog
        aria-label={modal || undefined} className={modal === "设置"?"settings-dialog":modal === "文件与成果" ? "wide" : ""}
        ref={dialog}
        onCancel={() => M("")}
      >
        <b>
          {modal}
          <button title="关闭" onClick={close}>
            <X />
          </button>
        </b>
        {panel()}
        {err && <p>{err}</p>}
      </dialog>
          <div id="app-picker" popover="auto" onClick={e => {
            if ((e.target as Element).closest("button")) e.currentTarget.hidePopover();
          }}>

            {["项目", "文件与成果", "执行中心", "连接器", "模型中心", "Craft Anything", "更多"].map(name =>
              <button key={name} onClick={() => M(name)}>{name}<ChevronRight /></button>)}
          </div>

      {err && !modal && <div className="toast">{err}</div>}
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<Login api={api} Workspace={App}/>);
