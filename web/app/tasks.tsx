"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import { AlertCircle, Clock3, Plus, RefreshCw, ShieldAlert, Workflow } from "lucide-react";

type Task = {
  id: string;
  type: string;
  status: string;
  description: string;
  message?: string;
  created_at: string;
  updated_at: string;
};

type ApiError = { message?: string };

const statusLabel: Record<string, string> = {
  queued: "排队中",
  running: "运行中",
  blocked: "安全阻断",
  failed: "执行失败",
  cancellation_requested: "取消请求中",
  cancelled: "已取消",
  completed: "已完成",
};

export default function TaskCenter() {
  const [tasks, setTasks] = useState<Task[]>([]);
  const [total, setTotal] = useState(0);
  const [type, setType] = useState("diagnostic");
  const [description, setDescription] = useState("");
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const loadTasks = useCallback(async () => {
    try {
      const response = await fetch("/api/tasks?limit=50&offset=0", { cache: "no-store" });
      const data = await response.json();
      if (!response.ok) throw new Error((data as ApiError).message ?? "任务列表加载失败");
      setTasks(data.tasks ?? []);
      setTotal(data.total ?? 0);
      setError("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "无法连接任务 API");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadTasks();
    const timer = window.setInterval(() => void loadTasks(), 5000);
    return () => window.clearInterval(timer);
  }, [loadTasks]);

  async function createTask(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!description.trim()) return;
    setSubmitting(true);
    setError("");
    setNotice("");
    try {
      const response = await fetch("/api/tasks", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ type, description: description.trim() }),
      });
      const data = await response.json();
      if (!response.ok) throw new Error((data as ApiError).message ?? "任务提交失败");
      setDescription("");
      setNotice(`任务已持久化并提交：${data.task.id}`);
      await loadTasks();
    } catch (err) {
      setError(err instanceof Error ? err.message : "任务提交失败");
    } finally {
      setSubmitting(false);
    }
  }

  async function cancelTask(id: string) {
    setError("");
    try {
      const response = await fetch(`/api/tasks/${encodeURIComponent(id)}/cancel`, { method: "POST" });
      const data = await response.json();
      if (!response.ok) throw new Error((data as ApiError).message ?? "取消请求失败");
      setNotice(`已发送取消请求：${id}`);
      await loadTasks();
    } catch (err) {
      setError(err instanceof Error ? err.message : "取消请求失败");
    }
  }

  return (
    <div className="task-center">
      <section className="panel task-create-panel">
        <div className="panel-title">
          <div><h2>创建运维任务</h2><p>任务进入 Temporal 持久化工作流，并记录在 PostgreSQL</p></div>
          <span className="status-pill neutral">M1 · Durable Execution</span>
        </div>
        <form className="task-form" onSubmit={createTask}>
          <label>任务类型
            <select value={type} onChange={(event) => setType(event.target.value)}>
              <option value="diagnostic">故障诊断</option>
              <option value="recommendation">优化建议</option>
              <option value="change">变更申请（当前只记录，不执行）</option>
            </select>
          </label>
          <label className="task-description">任务描述
            <textarea value={description} onChange={(event) => setDescription(event.target.value)} maxLength={4000} required placeholder="例如：分析 production 集群中 Pending Pod 的原因" />
          </label>
          <div className="task-form-foot">
            <span>凭证不得放入任务描述或参数；生产变更尚未开放执行</span>
            <button className="button primary" disabled={submitting || !description.trim()}><Plus size={15} />{submitting ? "提交中…" : "提交任务"}</button>
          </div>
        </form>
      </section>

      {error && <div className="task-alert error"><AlertCircle size={16} />{error}</div>}
      {notice && <div className="task-alert success">{notice}</div>}

      <section className="panel task-list-panel">
        <div className="panel-title">
          <div><h2>任务执行记录</h2><p>共 {total} 个任务 · 自动刷新间隔 5 秒</p></div>
          <button className="button secondary" onClick={() => void loadTasks()}><RefreshCw size={14} />刷新</button>
        </div>
        {loading ? <div className="panel-empty"><Clock3 size={22} /><strong>正在加载任务</strong></div> :
          tasks.length === 0 ? <div className="panel-empty"><Workflow size={24} /><strong>暂无任务记录</strong><span>提交任务后，这里会显示真实持久化状态</span></div> :
          <div className="task-table-wrap"><table className="task-table"><thead><tr><th>任务 ID</th><th>类型</th><th>任务描述</th><th>状态</th><th>创建时间</th><th>操作</th></tr></thead><tbody>
            {tasks.map((task) => <tr key={task.id}>
              <td className="task-id">{task.id}</td>
              <td>{task.type === "diagnostic" ? "故障诊断" : task.type === "recommendation" ? "优化建议" : "变更申请"}</td>
              <td className="task-desc"><strong>{task.description}</strong>{task.message && <span>{task.message}</span>}</td>
              <td><span className={`task-status ${task.status}`}>{statusLabel[task.status] ?? task.status}</span></td>
              <td>{new Date(task.created_at).toLocaleString()}</td>
              <td>{["queued", "running"].includes(task.status) ? <button className="text-button" onClick={() => void cancelTask(task.id)}>请求取消</button> : <span className="muted">—</span>}</td>
            </tr>)}
          </tbody></table></div>
        }
      </section>
      <div className="task-safety-note"><ShieldAlert size={16} /><span>安全边界：当前任务 Worker 仅验证工作流和状态持久化。没有已配置的云/Kubernetes Connector、审批与隔离执行器，因此任务会以“安全阻断”结束，不会执行基础设施变更。</span></div>
    </div>
  );
}
