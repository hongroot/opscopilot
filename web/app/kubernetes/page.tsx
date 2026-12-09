"use client";

import { FormEvent, useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { Activity, ArrowLeft, Boxes, CircleAlert, Cloud, Database, Plus, RefreshCw, Server, ShieldCheck, X } from "lucide-react";

type Cluster = { cluster_id:string; display_name:string; credential_ref:string; enabled:boolean; created_at:string };
type Summary = { cluster_id:string; server_version:string; node_count:number; ready_node_count:number; namespace_count:number; pod_count:number; pod_phases:Record<string,number>; truncated:boolean };
type Node = { name:string; ready:boolean; kubelet_version:string };
type Pod = { name:string; namespace:string; phase:string; node_name:string; container_restarts:number };
type APIError = Error & { code?:string };

async function readAPI<T>(path:string):Promise<T>{
  const response=await fetch(path,{cache:"no-store"});
  const data=await response.json();
  if(!response.ok){
    const error=new Error(data.message||"Kubernetes API 请求失败") as APIError;
    error.code=data.error||data.code;
    throw error;
  }
  return data as T;
}

export default function KubernetesPage(){
  const [clusters,setClusters]=useState<Cluster[]>([]);
  const [selectedId,setSelectedId]=useState("");
  const [summary,setSummary]=useState<Summary|null>(null);
  const [nodes,setNodes]=useState<Node[]>([]);
  const [pods,setPods]=useState<Pod[]>([]);
  const [truncatedNodes,setTruncatedNodes]=useState(false);
  const [truncatedPods,setTruncatedPods]=useState(false);
  const [connection,setConnection]=useState<"unknown"|"checking"|"connected"|"disconnected"|"error">("unknown");
  const [loadingClusters,setLoadingClusters]=useState(false);
  const [loadingDetails,setLoadingDetails]=useState(false);
  const [error,setError]=useState("");
  const [detailError,setDetailError]=useState("");
  const [showCreate,setShowCreate]=useState(false);
  const [creating,setCreating]=useState(false);
  const [clusterId,setClusterId]=useState("");
  const [displayName,setDisplayName]=useState("");
  const [credentialRef,setCredentialRef]=useState("");
  const detailRequest=useRef(0);

  const loadClusters=useCallback(async()=>{
    setLoadingClusters(true);
    try{
      const data=await readAPI<{clusters:Cluster[]}>("/api/v1/kubernetes/clusters?limit=100&offset=0");
      const next=data.clusters||[];
      setClusters(next);
      setSelectedId(current=>current&&next.some(c=>c.cluster_id===current)?current:(next[0]?.cluster_id||""));
      setError("");
    }catch(e){setError(e instanceof Error?e.message:"集群列表读取失败");}
    finally{setLoadingClusters(false);}
  },[]);

  const loadDetails=useCallback(async(id:string)=>{
    const requestId=++detailRequest.current;
    if(!id){setSummary(null);setNodes([]);setPods([]);setConnection("unknown");setLoadingDetails(false);return;}
    setLoadingDetails(true);setConnection("checking");setDetailError("");
    setSummary(null);setNodes([]);setPods([]);setTruncatedNodes(false);setTruncatedPods(false);
    const base="/api/v1/kubernetes/clusters/"+encodeURIComponent(id);
    try{
      const [s,n,p]=await Promise.all([
        readAPI<{summary:Summary}>(base+"/summary"),
        readAPI<{nodes:Node[];truncated:boolean}>(base+"/nodes?limit=100"),
        readAPI<{pods:Pod[];truncated:boolean}>(base+"/pods?limit=100")
      ]);
      if(requestId!==detailRequest.current)return;
      setSummary(s.summary);setNodes(n.nodes||[]);setPods(p.pods||[]);
      setTruncatedNodes(!!n.truncated);setTruncatedPods(!!p.truncated);
      setConnection("connected");
    }catch(e){
      if(requestId!==detailRequest.current)return;
      const apiError=e as APIError;
      setSummary(null);setNodes([]);setPods([]);
      setConnection(apiError.code==="kubernetes_disconnected"?"disconnected":"error");
      setDetailError(e instanceof Error?e.message:"集群读取失败");
    }finally{if(requestId===detailRequest.current)setLoadingDetails(false);}
  },[]);

  useEffect(()=>{void loadClusters();},[loadClusters]);
  useEffect(()=>{void loadDetails(selectedId);},[selectedId,loadDetails]);

  async function createCluster(e:FormEvent<HTMLFormElement>){
    e.preventDefault();setCreating(true);setError("");
    try{
      const response=await fetch("/api/v1/kubernetes/clusters",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({cluster_id:clusterId.trim(),display_name:displayName.trim(),credential_ref:credentialRef.trim()})});
      const data=await response.json();
      if(!response.ok)throw new Error(data.message||"集群注册失败");
      setShowCreate(false);setClusterId("");setDisplayName("");setCredentialRef("");
      await loadClusters();setSelectedId(clusterId.trim());
    }catch(e){setError(e instanceof Error?e.message:"集群注册失败");}
    finally{setCreating(false);}
  }

  async function disableCluster(){
    if(!selectedId||!window.confirm("确认停用该集群注册？这不会修改 Kubernetes 集群本身。"))return;
    setError("");
    try{
      const response=await fetch("/api/v1/kubernetes/clusters/"+encodeURIComponent(selectedId)+"/disable",{method:"POST"});
      const data=await response.json();
      if(!response.ok)throw new Error(data.message||"停用失败");
      await loadClusters();
    }catch(e){setError(e instanceof Error?e.message:"停用失败");}
  }

  const selected=clusters.find(c=>c.cluster_id===selectedId);
  const connectionLabel={unknown:"尚未验证",checking:"连接测试中",connected:"已连接",disconnected:"DISCONNECTED",error:"连接异常"}[connection];

  return <main className="k8s-page">
    <header className="k8s-header">
      <div>
        <Link href="/" className="task-back"><ArrowLeft size={15}/> 返回控制台</Link>
        <div className="eyebrow">OPS AGENT 4.0 / M7</div>
        <h1>Kubernetes 运维中心</h1>
        <p>租户隔离的集群注册与只读资源发现 · 数据来自真实 Kubernetes API · 注册/停用仅 ops_admin 可执行</p>
      </div>
      <div className="k8s-header-actions">
        <Link href="/tasks" className="button secondary">云端任务中心</Link>
        <button className="button secondary" onClick={()=>{void loadClusters();if(selectedId)void loadDetails(selectedId);}} disabled={loadingClusters||loadingDetails}><RefreshCw size={15}/> 刷新</button>
        <button className="button primary" onClick={()=>setShowCreate(true)}><Plus size={15}/> 注册集群</button>
      </div>
    </header>

    {error&&<div className="k8s-alert" role="alert"><CircleAlert size={16}/>{error}</div>}

    {showCreate&&<div className="k8s-modal-backdrop" role="presentation" onMouseDown={e=>{if(e.target===e.currentTarget)setShowCreate(false);}}>
      <section className="k8s-modal" role="dialog" aria-modal="true" aria-labelledby="k8s-create-title">
        <div className="k8s-modal-head"><div><h2 id="k8s-create-title">注册 Kubernetes 集群</h2><p>只登记凭证引用，不在此处上传或输入任何密钥</p></div><button className="icon-button" onClick={()=>setShowCreate(false)} aria-label="关闭"><X size={18}/></button></div>
        <form onSubmit={createCluster} className="k8s-form">
          <label>集群 ID<input required maxLength={64} pattern="[A-Za-z0-9][A-Za-z0-9._-]{0,63}" value={clusterId} onChange={e=>setClusterId(e.target.value)} placeholder="prod-sg-01"/></label>
          <label>显示名称<input required maxLength={120} value={displayName} onChange={e=>setDisplayName(e.target.value)} placeholder="Singapore Production"/></label>
          <label>凭证引用<input required maxLength={64} pattern="[A-Za-z0-9][A-Za-z0-9._-]{0,63}" value={credentialRef} onChange={e=>setCredentialRef(e.target.value)} placeholder="prod-sg-01"/></label>
          <p className="k8s-form-note">凭证包由平台管理员预先挂载到 API 服务的租户隔离目录。数据库只保存引用，不保存 Token、CA 或 kubeconfig。</p>
          <div className="k8s-modal-actions"><button type="button" className="button secondary" onClick={()=>setShowCreate(false)}>取消</button><button className="button primary" disabled={creating||!clusterId.trim()||!displayName.trim()||!credentialRef.trim()}>{creating?"注册中…":"注册集群"}</button></div>
        </form>
      </section>
    </div>}

    <div className="k8s-layout">
      <section className="panel k8s-cluster-panel">
        <div className="panel-title"><div><h2>已注册集群</h2><p>{clusters.length} 个集群 · 当前租户</p></div><span className="status-pill neutral">{loadingClusters?"同步中":"实时查询"}</span></div>
        <div className="k8s-cluster-list">
          {clusters.map(cluster=><button key={cluster.cluster_id} className={"k8s-cluster-item "+(selectedId===cluster.cluster_id?"selected":"")} onClick={()=>setSelectedId(cluster.cluster_id)}>
            <span className="k8s-cluster-icon"><Boxes size={18}/></span>
            <span className="k8s-cluster-text"><strong>{cluster.display_name}</strong><small>{cluster.cluster_id}</small></span>
            <span className={"k8s-mini-state "+(selectedId===cluster.cluster_id?connection:"unknown")}>{selectedId===cluster.cluster_id?connectionLabel:"未验证"}</span>
          </button>)}
          {clusters.length===0&&!loadingClusters&&<div className="k8s-empty"><Database size={24}/><strong>尚未注册集群</strong><span>注册集群后，连接测试成功才会显示真实资源。</span></div>}
        </div>
        <div className="k8s-side-foot"><ShieldCheck size={14}/> 所有查询均为只读操作</div>
      </section>

      <div className="k8s-detail">
        {!selected&&<section className="panel k8s-no-selection"><Cloud size={28}/><strong>选择或注册一个集群</strong><span>没有已注册集群，系统不会生成模拟资源。</span></section>}
        {selected&&<>
          <section className="panel">
            <div className="panel-title k8s-selected-head">
              <div><div className="eyebrow">CLUSTER / {selected.cluster_id}</div><h2>{selected.display_name}</h2><p>凭证引用：{selected.credential_ref}</p></div>
              <div className="k8s-selected-actions"><span className={"status-pill "+(connection==="connected"?"success":connection==="disconnected"?"warning":"neutral")}><span/>{connectionLabel}</span><button className="button secondary danger-button" onClick={()=>void disableCluster()}>停用集群</button></div>
            </div>
            {detailError&&<div className={"k8s-connection-message "+(connection==="disconnected"?"disconnected":"error")}><CircleAlert size={17}/><div><strong>{connection==="disconnected"?"凭证未配置 · DISCONNECTED":"集群连接失败"}</strong><p>{detailError}</p><small>请检查租户隔离凭证包、API Server 地址、CA 和只读 ServiceAccount RBAC。</small></div></div>}
            {loadingDetails&&<div className="k8s-loading">正在读取真实 Kubernetes API…</div>}
            {summary&&<div className="k8s-summary-grid">
              <div><span>Kubernetes 版本</span><strong>{summary.server_version||"未知"}</strong></div>
              <div><span>节点健康</span><strong>{summary.ready_node_count} / {summary.node_count}</strong></div>
              <div><span>Namespaces</span><strong>{summary.namespace_count}</strong></div>
              <div><span>Pods</span><strong>{summary.pod_count}</strong></div>
            </div>}
            {summary&&<div className="k8s-phase-row"><span>Pod 阶段</span>{Object.entries(summary.pod_phases||{}).map(([phase,count])=><span key={phase} className="k8s-phase">{phase} <b>{count}</b></span>)}{summary.truncated&&<small>汇总结果已截断</small>}</div>}
          </section>

          <section className="panel">
            <div className="panel-title"><div><h2><Server size={15}/> 节点清单</h2><p>只读取节点名称、Ready 状态和 Kubelet 版本</p></div><span className="status-pill neutral">{nodes.length} 条</span></div>
            <div className="k8s-table-wrap"><table className="k8s-table"><thead><tr><th>节点</th><th>Ready</th><th>Kubelet</th></tr></thead><tbody>
              {nodes.map(node=><tr key={node.name}><td>{node.name}</td><td><span className={"k8s-ready "+(node.ready?"yes":"no")}>{node.ready?"Ready":"NotReady"}</span></td><td>{node.kubelet_version||"—"}</td></tr>)}
            </tbody></table>{nodes.length===0&&!loadingDetails&&<div className="k8s-table-empty">暂无可显示的真实节点数据</div>}{truncatedNodes&&<div className="k8s-truncated">当前最多显示 100 个节点，结果已截断。</div>}</div>
          </section>

          <section className="panel">
            <div className="panel-title"><div><h2><Activity size={15}/> Pod 清单</h2><p>只读取 Pod 阶段、所在节点和容器重启次数</p></div><span className="status-pill neutral">{pods.length} 条</span></div>
            <div className="k8s-table-wrap"><table className="k8s-table"><thead><tr><th>Pod</th><th>Namespace</th><th>阶段</th><th>所在节点</th><th>容器重启</th></tr></thead><tbody>
              {pods.map(pod=><tr key={pod.namespace+"/"+pod.name}><td>{pod.name}</td><td>{pod.namespace}</td><td><span className="k8s-phase">{pod.phase||"Unknown"}</span></td><td>{pod.node_name||"—"}</td><td>{pod.container_restarts}</td></tr>)}
            </tbody></table>{pods.length===0&&!loadingDetails&&<div className="k8s-table-empty">暂无可显示的真实 Pod 数据</div>}{truncatedPods&&<div className="k8s-truncated">当前最多显示 100 个 Pod，结果已截断。</div>}</div>
          </section>
        </>}
      </div>
    </div>
    <footer className="page-footer">OPS AGENT 4.0 · Kubernetes connector is read-only · no production mutations are exposed</footer>
  </main>;
}
