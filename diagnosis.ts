export const diagnosisSteps = [
  "核对告警时间窗、服务和环境，列出已有证据及缺口。缺少数据时不得虚构观测值。",
  "按 Trace ID 和时间关联日志、Span 与慢 SQL，区分直接故障、相邻请求及未证实的变更。",
  "按证据强弱列出根因假设、反证和只读验证步骤，注明来源。模拟数据须标明模拟。"
];

export function sampleEvidence({demo,env,tools}:any) {
  if (!demo || env !== "prod") throw Error("未取得模拟数据");
  const lines = ["【模拟排障 · checkout / prod】仅分析以下 MCP 样本，不代表实际生产环境。"];
  for (const key of ["observe_trace","dbhub_instances","k8s_clusters","jenkins_builds"]) {
    const {columns,rows}=tools[key];
    lines.push(columns.join(" / "), ...rows.slice(0,key==="observe_trace"?3:1).map(row=>row.join(" / ")));
  }
  for(const t of tools.trace_evidence.traces){
    lines.push(t.id+" · "+t.time,
      t.spans.map(s=>s.service+" "+s.op+" "+s.duration+"ms").join(" / "),
      ...t.logs.filter(l=>l.level!=="INFO").map(l=>l.level+" "+l.message),
      ...t.queries.map(q=>q.sql+" · "+q.ms+"ms · 扫描 "+q.examined+" 行"));
  }
  return lines.join("\n");
}
