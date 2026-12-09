"use client";

import { useState } from "react";
import TaskCenter from "./tasks";
import {
  Activity, Bot, Boxes, BarChart3, ChevronDown,
  ChevronRight, CircleHelp, Cloud, Cpu, Database, Globe2, LayoutDashboard,
  ListTodo, Plus, RefreshCw, Search, Server, ShieldCheck,
  ShieldHalf, Workflow, Zap
} from "lucide-react";

const navigation = [
  { label: "智能运维总览", icon: LayoutDashboard, group: "main" },
  { label: "云端任务中心", icon: ListTodo, group: "main" },
  { label: "混合云资源中心", icon: Cloud, group: "infra", children: ["云账号管理", "集群管理", "资源清单"] },
  { label: "Kubernetes 运维中心", icon: Boxes, group: "infra" },
  { label: "AI GPU 与调度中心", icon: Cpu, group: "infra" },
  { label: "可观测与诊断中心", icon: Activity, group: "ops" },
  { label: "项目与域名可用性中心", icon: Globe2, group: "ops" },
  { label: "成本与容量治理中心", icon: BarChart3, group: "ops" },
  { label: "智能 Agent 工作台", icon: Bot, group: "ai" },
  { label: "统一网关与安全治理中心", icon: ShieldCheck, group: "ai" },
];

const metrics = [
  { label: "纳管集群", icon: Boxes, detail: "Kubernetes clusters" },
  { label: "节点健康", icon: Server, detail: "Node health" },
  { label: "GPU 设备", icon: Cpu, detail: "GPU inventory" },
  { label: "待处理告警", icon: Activity, detail: "Open alerts" },
  { label: "运行中任务", icon: Workflow, detail: "Durable workflows" },
  { label: "待审批变更", icon: ShieldHalf, detail: "Pending approvals" },
];

export default function HomePage() {
  const [active, setActive] = useState("智能运维总览");
  const [expanded, setExpanded] = useState(true);
  const [search, setSearch] = useState("");

  const isCluster = active === "集群管理";
  const title = isCluster ? "集群管理" : active;
  const subtitle = isCluster
    ? "安全接入并统一查看真实 Kubernetes 集群。保存凭证后状态保持未知，只有真实连接测试成功才能更新状态。"
    : "统一查看混合云基础设施、任务执行、智能诊断与安全治理状态。数据仅展示已连接数据源的真实结果。";

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-mark"><ShieldCheck size={24} /></div>
          <div><div className="brand-name">OPS AGENT</div><div className="brand-sub">4.0 · CONTROL PLANE</div></div>
        </div>
        <div className="workspace-switch"><span className="workspace-dot" /> M1 · 统一任务底座 <ChevronDown size={14} /></div>
        <div className="nav-caption">工作空间</div>
        <nav className="navigation">
          {navigation.map((item) => {
            const Icon = item.icon;
            const selected = active === item.label || (item.children?.includes(active) ?? false);
            return (
              <div key={item.label}>
                <button className={`nav-item ${selected ? "active" : ""}`} onClick={() => {
                  if (item.label === "云端任务中心") { window.location.href = "/tasks"; return; }
                  if (item.label === "Kubernetes 运维中心") { window.location.href = "/kubernetes"; return; }
                  if (item.children) setExpanded(!expanded);
                  setActive(item.children ? (active === "集群管理" ? item.label : "集群管理") : item.label);
                }}>
                  <Icon size={17} strokeWidth={1.8} />
                  <span>{item.label}</span>
                  {item.children ? (expanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />) : null}
                  {["AI GPU 与调度中心", "可观测与诊断中心", "项目与域名可用性中心", "成本与容量治理中心", "智能 Agent 工作台"].includes(item.label) && <span className="nav-tag">规划中</span>}
                </button>
                {item.children && expanded && <div className="subnav">{item.children.map((child) => <button key={child} className={active === child ? "selected" : ""} onClick={() => setActive(child)}>{child}</button>)}</div>}
              </div>
            );
          })}
        </nav>
        <div className="sidebar-bottom">
          <div className="security-note"><ShieldCheck size={16} /><div><strong>安全优先执行</strong><span>生产变更必须审批</span></div></div>
          <div className="sidebar-version">OPS AGENT 4.0 · M1 FOUNDATION</div>
        </div>
      </aside>

      <main className="main-area">
        <header className="topbar">
          <div className="breadcrumbs"><span>OPS AGENT</span><ChevronRight size={14} /><strong>{title}</strong></div>
          <div className="global-context">
            <label>租户 <select defaultValue="default"><option value="default">默认租户</option></select></label>
            <label>项目 <select defaultValue="all"><option value="all">全部项目</option></select></label>
            <label>环境 <select defaultValue="all"><option value="all">全部环境</option></select></label>
            <label>区域 <select defaultValue="unset"><option value="unset">尚未配置</option></select></label>
            <div className="user-menu"><div className="avatar">A</div><span>管理员</span><ChevronDown size={14} /></div>
          </div>
        </header>

        <div className="content">
          <div className="page-heading">
            <div><div className="eyebrow">CONTROL PLANE / M1</div><h1>{title}</h1><p>{subtitle}</p></div>
            <button className="button secondary" onClick={() => window.location.reload()}><RefreshCw size={15} /> 刷新</button>
          </div>

          {active === "云端任务中心" ? (
            <TaskCenter />
          ) : isCluster ? (
            <section className="panel">
              <div className="panel-toolbar">
                <div className="search-box"><Search size={16} /><input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="按集群名称查询" /></div>
                <select className="filter-select" defaultValue="all"><option value="all">全部接入状态</option><option value="connected">已连接</option><option value="unknown">状态未知</option><option value="error">连接异常</option></select>
                <button className="button primary" disabled><Plus size={16} /> 添加集群</button>
                <button className="button secondary" onClick={() => setSearch("")}>重置</button>
              </div>
              <div className="table-wrap">
                <table><thead><tr>{["集群", "云厂商 / 环境", "地域", "Kubernetes 版本", "真实状态", "节点", "资源发现", "最近连接测试"].map(x => <th key={x}>{x}</th>)}</tr></thead></table>
                <div className="empty-state"><div className="empty-icon"><Database size={25} /></div><strong>尚未接入集群</strong><p>当前没有已配置的 Kubernetes 集群连接。</p><span>不会使用模拟集群数据填充列表。</span></div>
              </div>
              <div className="panel-foot"><span>显示 0 个集群</span><span>连接状态仅由真实连接测试更新</span></div>
            </section>
          ) : active === "智能运维总览" ? (
            <>
              <div className="section-head"><div><h2>基础设施状态</h2><p>等待连接真实数据源后展示指标</p></div><span className="status-pill neutral"><span /> 数据源未接入</span></div>
              <div className="metric-grid">{metrics.map((m) => { const Icon = m.icon; return <div className="metric-card" key={m.label}><div className="metric-top"><span>{m.label}</span><Icon size={18} /></div><div className="metric-value">—</div><div className="metric-foot">{m.detail} · 未接入</div></div>; })}</div>
              <div className="dashboard-grid">
                <section className="panel"><div className="panel-title"><div><h2>云端任务</h2><p>Temporal 持久化工作流</p></div><span className="status-pill pending">M1 开发中</span></div><div className="panel-empty"><Workflow size={24} /><strong>任务 API 已进入开发</strong><span>接入前端任务列表后显示真实工作流状态</span></div></section>
                <section className="panel"><div className="panel-title"><div><h2>智能诊断</h2><p>证据驱动的根因分析</p></div><Bot size={19} /></div><div className="panel-empty"><CircleHelp size={24} /><strong>Agent 编排尚未接入</strong><span>不会生成未经数据源验证的诊断结论</span></div></section>
              </div>
            </>
          ) : (
            <section className="panel module-placeholder"><div className="placeholder-icon"><Zap size={22} /></div><h2>{active}</h2><p>该模块已纳入 OPS AGENT 4.0 固定产品导航，当前尚未实现。</p><span className="status-pill pending">TODO · 未实现</span></section>
          )}
          <footer className="page-footer">OPS AGENT 4.0 · 所有运行状态与资源数据必须来自真实 API · 当前版本不展示模拟基础设施数据</footer>
        </div>
      </main>
    </div>
  );
}
