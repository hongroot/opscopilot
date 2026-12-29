import React from "react";
import {diagnosisSteps} from "./diagnosis";

export function DiagnosticProgress({message,request,active,retry}) {
  const events:string[] = message.logs || [];
  const local = events.some(line=>line.includes("未使用大模型"));
  const current = diagnosisSteps.filter((_,i)=>events.some(line=>line.startsWith("第 "+(i+1)+"/3 步"))).length-1;
  const done = !local && current===2 && message.status==="completed";
  const status = local ? "未启动 · 本地模式" : done ? "分析完成" : active ? "分析中" : "分析中断";
  return <section className="diagnosis-progress" aria-label="诊断进度">
    <b role="status">故障诊断 · {status}</b>
    {diagnosisSteps.map((step,i)=>{
      const state=local ? "未执行" : done || i<current ? "已完成" : current===i ? active?"进行中":"已中断" : "待执行";
      return <div key={step} title={step} data-stage={state}>
        <span>{i+1}. {["核对告警与证据","关联日志、链路和慢查询","评估根因与验证方案"][i]}</span>
        <span>{state}</span>
      </div>
    })}
    {local && <p>本次只进行了本地检索。选择模型后重新发送，可分步分析。</p>}
    {local && retry && <button onClick={()=>retry(request)}>恢复问题并选择模型</button>}
  </section>
}
