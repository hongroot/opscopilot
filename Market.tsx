import Evaluation from "./Evaluation";
import { ClipboardCheck } from "lucide-react";
import teams from "./teams.json";
import { ExpertSettings, Router } from "./ExpertSettings";
import { Settings, Waypoints } from "lucide-react";
import React, { useState } from "react";
import {
  Bot,
  Cloud,
  ChartNoAxesCombined,
  Layers,
  Server,
  Activity,
  ShieldCheck,
  PanelsTopLeft,
  Wind,
  Database,
  Workflow,
  Cpu,
  Star,
  Search,
  Link,
  Blocks,
  Hammer,
  ChevronRight,
  Plus,
} from "lucide-react";
import catalog from "./specialists.json";
import Hub from "./Hub";
import "./market.css";
const icons = [
  Cloud,
  ChartNoAxesCombined,
  Layers,
  Server,
  Activity,
  ShieldCheck,
  PanelsTopLeft,
  Wind,
  Database,
  Workflow,
  Cpu,
];
const categories = [...new Set(catalog.map((x) => x[1]))];
const colors = ["#dfeee9", "#dceafa", "#eee7f7", "#f9eadb"];
const ink = ["#167464", "#3261a6", "#75509d", "#ae6026"];
export default function Market({
  db,
  tasks,
  project,
  api,
  ask,
  add,
  groups,
  activate,
  busy,
}) {
  const [edit, Edit] = useState("");
  const [tab, T] = useState(0),
    [query, Q] = useState(""),
    [cat, C] = useState("全部"),
    [mine, M] = useState(false),
    [team, G] = useState(false),
    [sort, S] = useState("综合");
  const [stars, F] = useState<string[]>(() =>
    JSON.parse(localStorage.marketStars || "[]"),
  );
  const match = (s: string) =>
    s.toLowerCase().includes(query.trim().toLowerCase());
  const members = (g: string) => catalog.filter((x) => x[1] === g);
  const custom = db.expert.map((x) => [x.name, "自定义", "自定义", x.body]);
  const counts = new Map<string, number>();
  for (const t of tasks)
    for (const m of t.messages)
      if (m.expert) counts.set(m.expert, (counts.get(m.expert) || 0) + 1);
  const count = (n: string) => counts.get(n) || 0;
  const rows = (
    team
      ? Object.entries(teams).map(([name, list]) => [
          name,
          catalog.find((x) => x[0] === list[0])[1],
          list.join(" · "),
          "模型模式下分别评审并汇总，预计 " +
            (list.length + 1) +
            " 次模型请求。本地仅展示分工。",
        ])
      : [...catalog, ...custom]
  ).filter(
    (x) =>
      (!mine || stars.includes(x[0]) || x[1] === "自定义") &&
      (cat === "全部" || cat === x[1]) &&
      match(x.slice(0, 4).join(" ")),
  );
  if (sort === "最热") rows.sort((a, b) => count(b[0]) - count(a[0]));
  if (sort === "最新")
    rows
      .reverse()
      .sort(
        (a, b) =>
          (custom.indexOf(a) + 1 || Infinity) -
          (custom.indexOf(b) + 1 || Infinity),
      );
  const launch = (name: string) => ask("", name);
  return (
    <main className="market">
      <div className="market-top">
        {[Bot, Hammer, Link, Waypoints, ClipboardCheck].map((I, i) => (
          <button
            key={i}
            aria-pressed={tab === i}
            onClick={() => {
              T(i);
              Q("");
            }}
          >
            <I />
            {["专家", "技能", "连接器", "智能调度", "专家评测"][i]}
          </button>
        ))}
        {tab < 2 && (
          <label>
            <Search />
            <input
              type="search"
              placeholder={tab ? "搜索技能" : "搜索专家"}
              value={query}
              onChange={(e) => Q(e.target.value)}
            />
          </label>
        )}
        {!tab && (
          <button
            className="mine"
            aria-pressed={mine}
            onClick={() => {
              M(!mine);
              C("全部");
              G(false);
              Q("");
            }}
          >
            <Star />
            我的专家
          </button>
        )}
      </div>
      {edit && (
        <ExpertSettings
          {...{ project, name: edit, db, groups, tasks, close: () => Edit("") }}
        />
      )}
      {tab === 4 ? (
        <Evaluation {...{ api, project, tasks }} />
      ) : tab === 3 ? (
        <Router {...{ api, ask, busy }} />
      ) : tab === 2 ? (
        <Hub api={api} project={project} />
      ) : tab === 1 ? (
        <div className="skill-list">
          {[...groups, db.skill.map((x) => x.name)].map((g, i) => (
            <div key={i}>
              <h3>
                {
                  ["智能运维", "日常办公", "代码开发", "创意设计", "我的技能"][
                    i
                  ]
                }
              </h3>
              {g.filter(match).map((x) => (
                <button key={x} disabled={busy} onClick={() => activate(x)}>
                  <Hammer />
                  {x}
                </button>
              ))}
            </div>
          ))}
          <button onClick={() => add("skill")}>
            <Plus />
            添加技能指令
          </button>
        </div>
      ) : (
        <>
          {!mine && !query && (
            <div className="market-banners">
              {categories.map((g, i) => {
                const I = [
                  Cloud,
                  Layers,
                  ShieldCheck,
                  Cpu,
                  Activity,
                  Server,
                  Database,
                  Workflow,
                  Bot,
                  Wind,
                ][i];
                return (
                  <div key={g}>
                    <button
                      style={{ background: colors[i % 4], color: ink[i % 4] }}
                      onClick={() => C(g)}
                    >
                      <I />
                      <strong>{g}</strong>
                    </button>
                    {members(g)
                      .slice(0, 3)
                      .map((x) => (
                        <button
                          key={x[0]}
                          disabled={busy}
                          onClick={() => launch(x[0])}
                        >
                          {x[0]}
                          <ChevronRight />
                        </button>
                      ))}
                  </div>
                );
              })}
            </div>
          )}
          <div className="market-tools">
            {["专家", "专家团"].map((v, i) => (
              <button
                key={v}
                aria-pressed={team === !!i}
                onClick={() => {
                  G(!!i);
                  C("全部");
                }}
              >
                {v}
              </button>
            ))}
            <div>
              {["综合", "最热", "最新"].map((v) => (
                <button key={v} aria-pressed={sort === v} onClick={() => S(v)}>
                  {v}
                </button>
              ))}
            </div>
          </div>
          <div className="market-filters">
            {[
              "全部",
              ...(team
                ? [
                    ...new Set(
                      Object.values(teams).map(
                        (list) => catalog.find((x) => x[0] === list[0])[1],
                      ),
                    ),
                  ]
                : categories),
              ...(!team && custom.length ? ["自定义"] : []),
            ].map((v) => (
              <button key={v} aria-pressed={cat === v} onClick={() => C(v)}>
                {v}
              </button>
            ))}
            <button onClick={() => add("expert")}>
              <Plus />
              创建专家
            </button>
          </div>
          <div className="market-cards">
            {rows.map((x) => {
              const [name, g, tags, description] = x,
                i = categories.indexOf(g),
                Icon = icons[catalog.indexOf(x) % icons.length] || Bot,
                star = stars.includes(name);
              return (
                <article key={name}>
                  <button
                    className="configure"
                    aria-label={"配置" + name}
                    onClick={() => Edit(name)}
                  >
                    <Settings />
                  </button>
                  <button
                    className="favorite"
                    aria-label={(star ? "取消收藏" : "收藏") + name}
                    onClick={() => {
                      const next = star
                        ? stars.filter((v) => v !== name)
                        : [...stars, name];
                      F(next);
                      localStorage.marketStars = JSON.stringify(next);
                    }}
                  >
                    <Star fill={star ? "#f5b846" : "none"} />
                  </button>
                  <button
                    className="summon"
                    disabled={busy}
                    onClick={() => launch(name)}
                  >
                    <div>
                      <Icon
                        style={{
                          background: colors[i % 4] || "#eee",
                          color: ink[i % 4],
                        }}
                      />
                      <strong>{name}</strong>
                    </div>
                    <p>{description}</p>
                    <div>
                      {tags.split(" · ").map((t) => (
                        <span key={t}>{t}</span>
                      ))}
                    </div>
                    <footer>
                      本项目已使用 {count(name)} 次<b>召唤 ↗</b>
                    </footer>
                  </button>
                </article>
              );
            })}
          </div>
          {!rows.length && (
            <p>
              {mine
                ? "暂无匹配项。点击专家卡片上的星标即可收藏。"
                : "没有匹配的专家，请更换关键词或分类。"}
            </p>
          )}
        </>
      )}
    </main>
  );
}
