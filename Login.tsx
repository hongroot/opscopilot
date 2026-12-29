import Duty from "./Duty";
import { UsersRound } from "lucide-react";
import React, { useEffect, useState } from "react";
import {
  ArrowRight,
  Eye,
  EyeOff,
  LockKeyhole,
  UserRound,
  Terminal,
  LogOut,
  Settings,
  Brain,
  ChevronUp,
  FolderOpen,
  ChevronRight,
} from "lucide-react";
import "./login.css";
function Landscape() {
  return (
    <div className="landscape">
      <div className="login-logo">
        <Terminal />
        opscopilot
      </div>
      <div className="login-slogan">
        <div>AI OPERATIONS　 /　 01</div>
        <h2>
          云端协作，
          <br />
          从这里开始。
        </h2>
        <p>让专家、知识与工具在一个工作台协同。</p>
      </div>
      <svg viewBox="0 0 740 600" preserveAspectRatio="none" aria-hidden="true">
        <defs>
          <linearGradient id="ridge" x2="0" y2="1">
            <stop stopColor="#65b5ad" />
            <stop offset="1" stopColor="#e7f6eb" />
          </linearGradient>
          <linearGradient id="near" x2=".3" y2="1">
            <stop stopColor="#087e78" />
            <stop offset="1" stopColor="#063a42" />
          </linearGradient>
          <filter id="grain">
            <feTurbulence
              type="fractalNoise"
              baseFrequency=".72"
              numOctaves="3"
              stitchTiles="stitch"
            />
          </filter>
        </defs>
        <path
          fill="#acd9cb"
          d="M0 283L70 270 155 292 259 262 307 276 398 243 427 249 488 233 560 222 607 232 740 177V600H0Z"
        />
        <path
          fill="url(#ridge)"
          d="M0 250L64 254 135 284 194 295 281 321 365 294 405 300 496 270 542 280 740 229V600H0Z"
        />
        <path
          fill="#419f99"
          opacity=".65"
          d="M0 365Q190 345 281 365T507 321L627 278 682 285 740 264V600H0Z"
        />
        <path fill="#ebfff2" opacity=".55" d="M0 375H740V565H0Z" />
        <path
          fill="url(#near)"
          d="M0 302L81 329 116 348 234 377 322 401 389 414 255 422 49 464 0 490Z"
        />
        <path
          fill="#168984"
          d="M740 308L648 339 590 365 463 390 562 392 740 427Z"
        />
        <path
          fill="url(#near)"
          d="M740 382L571 416 514 442 394 463 263 522 0 571V600H740Z"
        />
        <path fill="#074648" d="M0 413Q89 446 128 474T265 522L437 600H0Z" />
        <g fill="none" stroke="#c0f5df" strokeWidth="1" opacity=".54">
          {Array.from({ length: 19 }, (_, i) => (
            <path
              key={i}
              d={`M-20 ${444 + i * 9} C190 ${600 + i * 6}, 446 ${329 + i * 13}, 790 ${408 + i * 9}`}
            />
          ))}
        </g>
        <g fill="#faffea">
          {[
            [169, 483],
            [416, 435],
            [631, 406],
          ].map(([x, y]) => (
            <g key={x}>
              <circle cx={x} cy={y} r="5" />
              <circle
                cx={x}
                cy={y}
                r="13"
                fill="none"
                stroke="#fff"
                opacity=".5"
              />
            </g>
          ))}
        </g>
        <rect width="100%" height="100%" filter="url(#grain)" opacity=".08" />
      </svg>
      <div className="sun" />
      <div className="land-caption">OPSCOPILOT　 /　 智能运维工作台</div>
    </div>
  );
}
export function Login({ api, Workspace }) {
  const [session, S] = useState<any>(),
    [error, E] = useState(""),
    [show, V] = useState(false),
    [busy, B] = useState(false);
  useEffect(() => {
    api("/session")
      .then(S)
      .catch(() => E("连接失败，请刷新页面重试"));
  }, []);
  if (!session)
    return <div className="loading">{error || "正在连接工作台…"}</div>;
  if (session.account && (session.member || location.hash === "#duty"))
    return <Duty api={api} session={session} />;
  if (session.account) return <Workspace account={session.account} />;
  const setup = session.setup;
  async function submit(e) {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    const account = String(data.get("account")).trim(),
      password = String(data.get("password"));
    if (password.trim().length < 10 || account.length < 2)
      return E("账号至少 2 个字符，密码至少 10 个字符");
    if (setup && data.get("confirm") !== password)
      return E("两次输入的密码不一致");
    E("");
    B(true);
    try {
      S(
        await api("/session/" + (setup ? "setup" : "login"), {
          account,
          password,
          remember: data.has("remember"),
        }),
      );
    } catch (err) {
      E(err.message);
    } finally {
      B(false);
    }
  }
  const Toggle = show ? EyeOff : Eye;
  return (
    <div className="login-shell">
      <Landscape />
      <div className="login-side">
        <form className="login-form" onSubmit={submit}>
          <div className="login-logo">
            <Terminal />
            opscopilot
          </div>
          <h1>{setup ? "创建管理员账号" : "欢迎回来"}</h1>
          <label htmlFor="login-account">账号</label>
          <div className="login-field">
            <UserRound />
            <input
              id="login-account"
              autoComplete="username"
              name="account"
              placeholder="手机号、邮箱或用户名"
              required
              maxLength={100}
            />
          </div>
          <label htmlFor="login-password">密码</label>
          <div className="login-field">
            <LockKeyhole />
            <input
              id="login-password"
              autoComplete={setup ? "new-password" : "current-password"}
              name="password"
              type={show ? "text" : "password"}
              required
              maxLength={256}
              placeholder={setup ? "设置至少 10 个字符的密码" : "输入密码"}
            />
            <button
              type="button"
              aria-label={show ? "隐藏密码" : "显示密码"}
              onClick={() => V(!show)}
            >
              <Toggle />
            </button>
          </div>
          {setup && (
            <>
              <label htmlFor="login-confirm">确认密码</label>
              <div className="login-field">
                <LockKeyhole />
                <input
                  id="login-confirm"
                  name="confirm"
                  autoComplete="new-password"
                  required
                  type={show ? "text" : "password"}
                  placeholder="再次输入密码"
                />
              </div>
            </>
          )}
          <label className="login-remember">
            <input type="checkbox" name="remember" />
            保持登录 14 天
          </label>
          {error && <div role="alert">{error}</div>}
          <button className="login-submit" disabled={busy}>
            {busy ? "正在验证…" : setup ? "创建并进入工作台" : "登录"}
            <ArrowRight />
          </button>
        </form>
      </div>
    </div>
  );
}
export function Account({ account, modal }) {
  const name =
    account.length > 6
      ? account.slice(0, 3) + "****" + account.slice(-4)
      : account;
  return (
    <div className="account-dock">
      <button popoverTarget="account-menu">
        <span className="account-icon">
          {account.slice(0, 1).toUpperCase()}
        </span>
        <strong>{name}</strong>
        <ChevronUp />
      </button>
      <div
        id="account-menu"
        popover="auto"
        onClick={(e) => e.currentTarget.hidePopover()}
      >
        <div>
          <span className="account-icon">
            {account.slice(0, 1).toUpperCase()}
          </span>
          <div>
            <strong>{name}</strong>
            <small>工作台管理员</small>
          </div>
        </div>
        <button
          onClick={() => {
            location.hash = "duty";
            location.reload();
          }}
        >
          <UsersRound />
          团队值班台
          <ChevronRight />
        </button>
        <button onClick={() => modal("设置")}>
          <Settings />
          设置
          <ChevronRight />
        </button>
        <button onClick={() => modal("资料库")}>
          <Brain />
          资料与记忆
          <ChevronRight />
        </button>
        <button onClick={() => modal("打开文件夹")}>
          <FolderOpen />
          打开文件夹
          <ChevronRight />
        </button>
        <button
          onClick={async () => {
            const r = await fetch("/api/session", {
              method: "DELETE",
              headers: { "x-studio": "1" },
            });
            if (r.ok) location.reload();
            else alert("退出失败，请重试");
          }}
        >
          <LogOut />
          退出登录
        </button>
      </div>
    </div>
  );
}
