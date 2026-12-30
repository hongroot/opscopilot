export interface ThemeOption {
  id: string;
  name: string;
  color: string; // 主强调色（卡片预览/选中描边）
  ink: string; // 主按钮深色
}

export const THEMES: ThemeOption[] = [
  { id: "green", name: "青绿", color: "#0a8a6b", ink: "#1e3734" },
  { id: "indigo", name: "靛蓝", color: "#3b5bdb", ink: "#22305f" },
  { id: "ocean", name: "海蓝", color: "#0284c7", ink: "#12314a" },
  { id: "violet", name: "紫罗兰", color: "#7c3aed", ink: "#33245c" },
  { id: "orange", name: "赤橙", color: "#c2410c", ink: "#3f2513" },
  { id: "slate", name: "石墨", color: "#475569", ink: "#22303f" },
  { id: "rose", name: "品红", color: "#be185d", ink: "#431c31" },
];

const KEY = "ops-theme";
export const DEFAULT_THEME = "green";

export function getTheme(): string {
  const id = localStorage.getItem(KEY) || DEFAULT_THEME;
  return THEMES.some((t) => t.id === id) ? id : DEFAULT_THEME;
}

export function applyTheme(id: string) {
  const valid = THEMES.some((t) => t.id === id) ? id : DEFAULT_THEME;
  document.documentElement.dataset.theme = valid;
  try {
    localStorage.setItem(KEY, valid);
  } catch {
    /* 隐私模式等场景忽略持久化失败 */
  }
}

// 模块加载即应用，避免首屏主题闪烁
applyTheme(getTheme());
