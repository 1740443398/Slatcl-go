/* ============================================================================
 * SLATCL 主题引擎 —— 逐行对齐 PCL2 ModSecret.vb 的 ThemeColors / ThemeRefresh
 *
 * PCL 用 HSL 色相动态生成整条 ColorBrush1~8 色阶，切换主题只改色相/饱和度。
 * 这里把同样的公式搬到 CSS 变量上，让 16 套主题真正生效（而不是只改配置）。
 *
 * 权威数据源：
 *   old/source_final/.../Modules/ModSecret.vb
 *     ThemeColors  : {编号 → [色相, 饱和度, 亮度修正, 顶栏色相差]}
 *     ThemeRefresh : Color1..8 = FromHSL2(H, S*系数, 亮度 + 修正)
 * ========================================================================== */

export interface ThemeDef {
  id: number;
  value: string;
  label: string;
  /** 色相 0-360 */
  h: number;
  /** 饱和度 0-100 */
  s: number;
  /** 亮度修正 */
  l: number;
  /** 顶栏色相差 */
  delta: number;
  /** 是否隐藏主题（需解锁） */
  hidden?: boolean;
}

/**
 * 16 套主题，与 PCL ThemeColors 完全一致（0-15）。
 * 编号 0-4 默认；5-14 赞助/成就解锁；15 小猫绿（自用版）。
 * 这里全部开放，让 Go 版"功能只多不少"。
 */
export const THEMES: ThemeDef[] = [
  { id: 0, value: "cat", label: "龙猫蓝", h: 210, s: 85, l: 0, delta: 0 },
  { id: 1, value: "lime", label: "甜柠青", h: 180, s: 85, l: 0, delta: 0 },
  { id: 2, value: "grass", label: "小草绿", h: 135, s: 80, l: 0, delta: 0 },
  { id: 3, value: "pineapple", label: "菠萝黄", h: 45, s: 85, l: 0, delta: 0 },
  { id: 4, value: "oak", label: "橡木棕", h: 25, s: 65, l: 0, delta: 0 },
  { id: 5, value: "gray", label: "玄素黑", h: 0, s: 0, l: 0, delta: 0, hidden: true },
  { id: 6, value: "slime", label: "滑稽彩", h: 210, s: 85, l: 0, delta: 30, hidden: true },
  { id: 7, value: "reunion", label: "铁杆粉", h: 330, s: 75, l: 0, delta: 0, hidden: true },
  { id: 8, value: "eyes", label: "神秘紫", h: 270, s: 65, l: 0, delta: 0, hidden: true },
  { id: 9, value: "gold", label: "秋仪金", h: 40, s: 75, l: 0, delta: 0, hidden: true },
  { id: 10, value: "orange", label: "活跃橙", h: 20, s: 90, l: 0, delta: 0, hidden: true },
  { id: 11, value: "red", label: "跳票红", h: 0, s: 85, l: 0, delta: 0, hidden: true },
  { id: 12, value: "geek", label: "极客蓝", h: 195, s: 80, l: 0, delta: 0, hidden: true },
  { id: 13, value: "colorful", label: "欧皇彩", h: 210, s: 85, l: 0, delta: 30, hidden: true },
  { id: 14, value: "custom", label: "自定义", h: 210, s: 85, l: 0, delta: 0, hidden: true },
  { id: 15, value: "kitten", label: "小猫绿", h: 98, s: 24, l: -7, delta: 0, hidden: true },
];

/** 默认主题：PCL 原版是龙猫蓝（编号 0）。 */
export const DEFAULT_THEME = "cat";

/** 按配置值找主题，找不到回退默认。 */
export function findTheme(value?: string | null): ThemeDef {
  return THEMES.find((t) => t.value === value) ?? THEMES[0];
}

/** HSL(0-360, 0-100, 0-100) → CSS hsl() 字符串。 */
function hsl(h: number, s: number, l: number): string {
  const H = ((h % 360) + 360) % 360;
  const S = Math.max(0, Math.min(100, s));
  const L = Math.max(0, Math.min(100, l));
  return `hsl(${H.toFixed(1)} ${S.toFixed(1)}% ${L.toFixed(1)}%)`;
}

/**
 * 按主题生成 ColorBrush1~8。
 * 完全复刻 ModSecret.vb:127-134 的系数。
 * dark 模式按 PCL 的反转规则：亮度 = 100 - 原亮度（并收窄范围）。
 */
export function themeBrushes(t: ThemeDef, dark: boolean): Record<string, string> {
  const { h, s, l } = t;
  const mk = (sat: number, light: number) =>
    hsl(h, sat, dark ? Math.max(6, Math.min(88, 100 - light)) : light);

  const brushes: Record<string, string> = {
    "--brush-1": mk(s * 0.2, 25 + l * 0.3),
    "--brush-2": mk(s, 45 + l),
    "--brush-3": mk(s, 55 + l),
    "--brush-4": mk(s, 65 + l),
    "--brush-5": mk(s, 80 + l * 0.4),
    "--brush-6": mk(s, 91 + l * 0.1),
    "--brush-7": mk(s, 95),
    "--brush-8": mk(s, 97),
  };

  // 顶栏渐变：从 ModSecret.vb:170-173 的三段 GradientStop
  const d = t.delta;
  brushes["--topbar-from"] = hsl(h - d, s, 48 + l);
  brushes["--topbar-mid"] = hsl(h, s, 54 + l);
  brushes["--topbar-to"] = hsl(h + d, s, 48 + l);

  // 彩色背景渐变（UiBackgroundColorful）
  brushes["--bg-from"] = hsl(h - 15, s * 0.8, dark ? 14 : 91);
  brushes["--bg-mid"] = hsl(h, s * 0.8, dark ? 12 : 91);
  brushes["--bg-to"] = hsl(h + 15, s * 0.8, dark ? 10 : 91);

  return brushes;
}

/** 把主题变量注入到根元素（覆盖 tokens.css 里的硬编码值）。 */
export function applyTheme(root: HTMLElement, value?: string | null, dark = false): void {
  const t = findTheme(value);
  const brushes = themeBrushes(t, dark);
  for (const [k, v] of Object.entries(brushes)) {
    root.style.setProperty(k, v);
  }
  root.dataset.themeColor = t.value;
}
