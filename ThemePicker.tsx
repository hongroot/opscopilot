import { useState } from "react";
import { Check } from "lucide-react";
import { THEMES, getTheme, applyTheme } from "./theme";

export default function ThemePicker() {
  const [active, setActive] = useState(getTheme());

  function choose(id: string) {
    setActive(id);
    applyTheme(id);
  }

  return (
    <>
      <h3>外观 · 全部主题</h3>
      <div className="pref-note">
        选择一套专业配色，全站按钮、链接、高亮与选中态立即换色并自动记住，刷新或重启后保持。
        主题只改变强调色，不影响布局与数据。
      </div>
      <div className="theme-grid">
        {THEMES.map((t) => {
          const on = active === t.id;
          return (
            <button
              type="button"
              key={t.id}
              className={"theme-card" + (on ? " active" : "")}
              style={{ ["--tc" as any]: t.color, ["--ti" as any]: t.ink }}
              onClick={() => choose(t.id)}
              aria-pressed={on}
            >
              <span className="theme-preview">
                <span className="tp-bar" />
                <span className="tp-line" />
                <span className="tp-line short" />
                <span className="tp-btn" />
              </span>
              <span className="theme-meta">
                <span className="theme-dot" />
                {t.name}
                {on && <Check size={15} className="theme-check" />}
              </span>
            </button>
          );
        })}
      </div>
      <p className="theme-note">
        如需深色模式或插画壁纸皮肤，可后续单独补充；当前提供适合运维工作台的多套浅色配色。
      </p>
    </>
  );
}
