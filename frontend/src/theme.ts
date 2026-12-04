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
 *
 * 编号与 net 版 ModSecret.vb 的 ThemeColors 逐项对齐：
 *   0 龙猫蓝 / 1 甜柠青 / 2 小草绿 / 3 菠萝黄 / 4 橡木棕 / 5 玄素黑
 *   6 铁杆粉 / 7 神秘紫 / 8 秋仪金 / 9 活跃橙 / 10 跳票红 / 11 极客蓝
 *   12 滑稽彩 / 13 欧皇彩 / 14 自定义 / 15 小猫绿
 *
 * 编号 0-4 默认；5-14 赞助/成就解锁；15 小猫绿（自用版）。
 * 这里全部开放，让 Go 版「功能只多不少」。
 */
export const THEMES: ThemeDef[] = [
  { id: 0, value: "cat", label: "龙猫蓝", h: 210, s: 85, l: 0, delta: 0 },
  { id: 1, value: "lime", label: "甜柠青", h: 180, s: 85, l: 0, delta: 0 },
  { id: 2, value: "grass", label: "小草绿", h: 135, s: 80, l: 0, delta: 0 },
  { id: 3, value: "pineapple", label: "菠萝黄", h: 45, s: 85, l: 0, delta: 0 },
  { id: 4, value: "oak", label: "橡木棕", h: 25, s: 65, l: 0, delta: 0 },
  { id: 5, value: "gray", label: "玄素黑", h: 0, s: 0, l: 0, delta: 0, hidden: true },
  { id: 6, value: "reunion", label: "铁杆粉", h: 330, s: 75, l: 0, delta: 0, hidden: true },
  { id: 7, value: "eyes", label: "神秘紫", h: 270, s: 65, l: 0, delta: 0, hidden: true },
  { id: 8, value: "gold", label: "秋仪金", h: 40, s: 75, l: 0, delta: 0, hidden: true },
  { id: 9, value: "orange", label: "活跃橙", h: 20, s: 90, l: 0, delta: 0, hidden: true },
  { id: 10, value: "red", label: "跳票红", h: 0, s: 85, l: 0, delta: 0, hidden: true },
  { id: 11, value: "geek", label: "极客蓝", h: 195, s: 80, l: 0, delta: 0, hidden: true },
  { id: 12, value: "slime", label: "滑稽彩", h: 210, s: 85, l: 0, delta: 30, hidden: true },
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

/* ---------------------------------------------------------------------------
   PCL 的 HSL 转换：ModBase.MyColor.Hue / FromHSL / FromHSL2
   --------------------------------------------------------------------------- */

/**
 * 色相分区亮度补偿系数，每 30° 一档，覆盖 0-360°。
 *
 * PCL 的 FromHSL2 不是标准 HSL：黄色天生亮、蓝色天生暗，
 * 直接用标准 HSL 会让 16 套主题的色阶观感忽明忽暗。
 * 这组系数把每个色相的「天生亮度」拉平，所以龙猫蓝的 Color1
 * 正好是 RGB(52,61,74)，而不是标准 HSL 给出的偏亮结果。
 */
const CENT = [
  +0.1, -0.06, -0.3, // 0, 30, 60
  -0.19, -0.15, -0.24, // 90, 120, 150
  -0.32, -0.09, +0.18, // 180, 210, 240
  +0.05, -0.12, -0.02, // 270, 300, 330
  +0.1, -0.06, // 360 与 0 同档
];

/** PCL 的 Hue(v1, v2, vH)，HSL 里的单通道色相求解。 */
function hue(v1: number, v2: number, vH: number): number {
  let h = vH;
  if (h < 0) h += 1;
  if (h > 1) h -= 1;
  if (h < 0.16667) return v1 + (v2 - v1) * 6 * h;
  if (h < 0.5) return v2;
  if (h < 0.66667) return v1 + (v2 - v1) * (4 - h * 6);
  return v1;
}

/**
 * PCL 的 FromHSL(h, s, l) → RGB。
 *
 * @param h 色相 0-360
 * @param s 饱和度 0-100
 * @param l 亮度 0-50（WPF 风格，FromHSL2 传进来的就是 0-50）
 */
function fromHSL(h: number, s: number, l: number): [number, number, number] {
  if (s === 0) {
    const v = l * 2.55;
    return [v, v, v];
  }
  const H = h / 360;
  let S = s / 100;
  let L = l / 100;
  S = L < 0.5 ? S * L + L : S * (1 - L) + L;
  L = 2 * L - S;
  return [255 * hue(L, S, H + 1 / 3), 255 * hue(L, S, H), 255 * hue(L, S, H - 1 / 3)];
}

/**
 * PCL 的 FromHSL2(h, s, l) → RGB，带色相分区亮度补偿。
 *
 * @param h 色相 0-360
 * @param s 饱和度 0-100
 * @param l 亮度 0-100
 */
export function fromHSL2(h: number, s: number, l: number): [number, number, number] {
  if (s === 0) {
    const v = l * 2.55;
    return [v, v, v];
  }
  const H = ((h % 360) + 360) % 360;
  const center = H / 30;
  const intCenter = Math.floor(center);
  const c =
    50 -
    ((1 - center + intCenter) * CENT[intCenter] + (center - intCenter) * CENT[intCenter + 1]) * s;
  const L = (l < c ? l / c : 1 + (l - c) / (100 - c)) * 50;
  return fromHSL(H, s, L);
}

/** RGB → CSS rgb() 字符串。 */
function rgb(c: [number, number, number]): string {
  const r = Math.max(0, Math.min(255, Math.round(c[0])));
  const g = Math.max(0, Math.min(255, Math.round(c[1])));
  const b = Math.max(0, Math.min(255, Math.round(c[2])));
  return `rgb(${r} ${g} ${b})`;
}

/** 两个 RGB 按比例混合，对应 PCL 的 ColorN * a + ColorM * b。 */
function mix(a: [number, number, number], b: [number, number, number], wa: number, wb: number): [number, number, number] {
  return [a[0] * wa + b[0] * wb, a[1] * wa + b[1] * wb, a[2] * wa + b[2] * wb];
}

/** HSL(0-360, 0-100, 0-100) → CSS hsl() 字符串。仅用于非 ColorBrush 的中间色。 */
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
  // 亮色：完全走 PCL 的 FromHSL2（含色相分区补偿），与原版逐像素一致。
  // 暗色：原版 PCL2 与 net 版都没有暗色主题，这里是 Go 版自带的派生模式，
  //       做法与之前一致（亮度反转并收窄），亮色路径不受影响。
  const mk = (sat: number, light: number) =>
    dark
      ? hsl(h, sat, Math.max(6, Math.min(88, 100 - light)))
      : rgb(fromHSL2(h, sat, light));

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

  // ColorBg0 = Color4 * 0.4 + Color5 * 0.4 + ColorGray4 * 0.2
  // 原版用它做控件描边与轨道色，跟着主题走，不能写死。
  if (!dark) {
    const c4 = fromHSL2(h, s, 65 + l);
    const c5 = fromHSL2(h, s, 80 + l * 0.4);
    const gray4: [number, number, number] = [166, 166, 166];
    brushes["--brush-bg0"] = rgb(mix(c4, c5, 0.4, 0.4).map((v, i) => v + gray4[i] * 0.2) as [number, number, number]);
    // ColorBg1 = MyColor(190, Color7)：透明度 190/255 的 Color7
    const c7 = fromHSL2(h, s, 95);
    brushes["--brush-bg1"] = `rgb(${Math.round(c7[0])} ${Math.round(c7[1])} ${Math.round(c7[2])} / 0.745)`;
    // ColorSemiTransparent = MyColor(1, Color8)
    const c8 = fromHSL2(h, s, 97);
    brushes["--semi-transparent"] = `rgb(${Math.round(c8[0])} ${Math.round(c8[1])} ${Math.round(c8[2])} / 0.004)`;
  }

  // 顶栏渐变：从 ModSecret.vb:170-173 的三段 GradientStop
  const d = t.delta;
  brushes["--topbar-from"] = dark ? hsl(h - d, s, 48 + l) : rgb(fromHSL2(h - d, s, 48 + l));
  brushes["--topbar-mid"] = dark ? hsl(h, s, 54 + l) : rgb(fromHSL2(h, s, 54 + l));
  brushes["--topbar-to"] = dark ? hsl(h + d, s, 48 + l) : rgb(fromHSL2(h + d, s, 48 + l));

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
