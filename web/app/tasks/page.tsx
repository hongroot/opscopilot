"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { ArrowLeft, Plus, RefreshCw, Workflow } from "lucide-react";

type Task = { id:string; type:string; status:string; description:string; message?:string; created_at:string; updated_at:string };
type TaskList = { tasks:Task[]; total:number };
const statusNames:Record<string,string> = {
  queued:"排队中", running:"执行中", blocked:"安全阻断", failed:"失败",
  cancellation_requested:"取消中", cancelled:"已取消", completed:"已完成"
};

export default function TasksPage() {
  const [tasks,setTasks] = useState<Task[]>([]);
  const [total,setTotal] = useState(0);
  const [kind,setKind] = useState("diagnostic");
  const [description,setDescription] = useState("");
  const [busy,setBusy] = useState(false);
  const [error,setError] = useState("");
  const load = useCallback(async () => {
    const response = await fetch("/api/v1/tasks?limit=50&offset=0",{cache:"no-store"});
    const data = await response.json();
    if (!response.ok) throw new Error(data.message || "任务列表读取失败");
    const result = data as TaskList;
    setTasks(result.tasks || []);
    setTotal(result.total || 0);
  },[]);
  useEffect(() => {
    let alive = true;
    const refresh = async () => {
      try {
        const response = await fetch("/api/v1/tasks?limit=50&offset=0",{cache:"no-store"});
        const data = await response.json();
        if (!response.ok) throw new Error(data.message || "任务 API 暂不可用");
        if (alive) { setTasks(data.tasks || []); setTotal(data.total || 0); setError(""); }
      } catch (e) { if (alive) setError(e instanceof Error ? e.message : "任务读取失败"); }
    };
    void refresh();
    const timer = window.setInterval(() => { void refresh(); },5000);
    return () => { alive=false; window.clearInterval(timer); };
  },[]);
  async function submit(e:FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!description.trim()) return;
    setBusy(true); setError("");
    try {
      const response = await fetch("/api/v1/tasks",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({type:kind,description:description.trim()})});
      const data = await response.json();
      if (!response.ok) throw new Error(data.message || "任务创建失败");
      setDescription("");
      await load();
    } catch(e) { setError(e instanceof Error ? e.message : "任务创建失败"); }
    finally { setBusy(false); }
  }
  async function cancel(id:string) {
    setError("");
    try {
      const response = await fetch("/api/v1/tasks/"+encodeURIComponent(id)+"/cancel",{method:"POST"});
      const data = await response.json();
      if (!response.ok) throw new Error(data.message || "取消任务失败");
      await load();
    } catch(e) { setError(e instanceof Error ? e.message : "取消任务失败"); }
  }
  return <main className="task-page">
    <header className="task-page-header">
      <div><Link href="/" className="task-back"><ArrowLeft size={15}/> 返回控制台</Link><div className="eyebrow">OPS AGENT 4.0 / M1</div><h1>云端任务中心</h1><p>Temporal 持久化工作流与 PostgreSQL 任务状态 · 自动刷新间隔 5 秒</p></div>
      <button className="button secondary" onClick={()=>void load()}><RefreshCw size={15}/> 刷新</button>
    </header>
    <section className="panel">
      <div className="panel-title"><div><h2>创建运维任务</h2><p>诊断和建议任务可运行；变更任务仅登记，不会执行生产操作</p></div><span className="status-pill neutral">{total} 个任务</span></div>
      <form className="panel-toolbar task-create" onSubmit={submit}>
        <select className="filter-select" value={kind} onChange={e=>setKind(e.target.value)}>
          <option value="diagnostic">故障诊断</option><option value="recommendation">运维建议</option><option value="change">变更申请（不执行）</option>
        </select>
        <input className="task-description" value={description} onChange={e=>setDescription(e.target.value)} maxLength={4000} placeholder="例如：检查生产集群节点健康状况"/>
        <button className="button primary" disabled={busy || !description.trim()}><Plus size={15}/>{busy ? "提交中…" : "创建任务"}</button>
      </form>
      {error && <div className="task-error" role="alert">{error}</div>}
      <div className="task-table-wrap"><table className="task-table">
        <thead><tr><th>任务 ID</th><th>类型</th><th>任务描述</th><th>状态</th><th>更新时间</th><th>操作</th></tr></thead>
        <tbody>{tasks.map(t=><tr key={t.id}>
          <td className="task-id">{t.id.slice(0,12)}…</td><td>{t.type}</td>
          <td><div>{t.description}</div>{t.message && <small>{t.message}</small>}</td>
          <td><span className={"task-state state-"+t.status}>{statusNames[t.status] || t.status}</span></td>
          <td>{new Date(t.updated_at).toLocaleString("zh-CN")}</td>
          <td>{["queued","running"].includes(t.status) ? <button className="text-action" onClick={()=>void cancel(t.id)}>取消</button> : "—"}</td>
        </tr>)}</tbody>
      </table>
      {tasks.length===0 && <div className="empty-state"><div className="empty-icon"><Workflow size={24}/></div><strong>暂无任务</strong><p>创建一个诊断任务，验证 API、Temporal 和 PostgreSQL 链路</p></div>}</div>
      <div className="panel-foot"><span>共 {total} 个任务 · 当前显示 {tasks.length} 个</span><span>任务记录由服务端真实数据返回</span></div>
    </section>
  </main>;
}
