/**
 * PCL2 动效引擎（对齐 ModAnimation.cs 的 Fluent 缓动体系）
 *
 * PCL2 自研动画引擎的核心是一组 Fluent 曲线：
 *   EaseIn(p)      = t^p
 *   EaseOut(p)     = 1 - (1-t)^p
 *   EaseInOut(p)   = 前半段 EaseIn、后半段 EaseOut，中间点可配
 *   EaseBack(p)    = 带回弹的 EaseOut
 * Power 档位（AniEasePower）：Weak=2 / Middle=3 / Strong=4 / ExtraStrong=5
 *
 * Web 端用 cubic-bezier 逼近这些曲线；EaseBack 用 overshoot 表达回弹。
 */

/** 档位 → 指数。 */
export type EasePower = "weak" | "middle" | "strong" | "extra";

const POWER: Record<EasePower, number> = {
  weak: 2,
  middle: 3,
  strong: 4,
  extra: 5,
};

export function powerOf(p: EasePower): number {
  return POWER[p] ?? 3;
}

/** EaseIn：起步慢，后段加速。 */
export function easeIn(p: EasePower = "middle"): string {
  const n = powerOf(p);
  // 逼近 t^n 的控制点：n 越大起步越慢
  return `cubic-bezier(${round(0.5 - 0.5 / n)}, ${round(0)}, ${round(1 - 1 / n)}, 1)`;
}

/** EaseOut：起步快，收尾慢（PCL 里最常用）。 */
export function easeOut(p: EasePower = "middle"): string {
  const n = powerOf(p);
  // 逼近 1-(1-t)^n：n 越大越突兀、越"利落"
  return `cubic-bezier(${round(1 / n)}, ${round(0)}, ${round(1 - 0.4 / n)}, ${round(1)})`;
}

/** EaseInOut：两段式，中点最慢。 */
export function easeInOut(p: EasePower = "middle"): string {
  const n = powerOf(p);
  // n 越大中段越平缓
  const mid = 0.5 + (n - 3) * 0.04;
  return `cubic-bezier(${round(1 - mid)}, ${round(0)}, ${round(mid)}, 1)`;
}

/** EaseBack：带回弹的 EaseOut，末端越界后回正。 */
export function easeBack(p: EasePower = "middle"): string {
  const n = powerOf(p);
  // 回弹幅度随 Power 档位增强
  const overshoot = 1.4 + (n - 2) * 0.18;
  return `cubic-bezier(${round(0.34)}, ${round(overshoot)}, ${round(0.64)}, 1)`;
}

/** EaseInFluent(Weak) 等价，用于淡入起始。 */
export const EASE = {
  linear: "linear",
  in: easeIn(),
  inWeak: easeIn("weak"),
  out: easeOut(),
  outWeak: easeOut("weak"),
  outStrong: easeOut("strong"),
  outExtra: easeOut("extra"),
  inOut: easeInOut(),
  back: easeBack(),
  backWeak: easeBack("weak"),
} as const;

function round(n: number): number {
  return Math.round(n * 1000) / 1000;
}

/**
 * PCL2 动效时长表（毫秒），全部来自 ModAnimation.cs 的实际调用参数。
 * 命名沿用原版语义，便于逐项对照。
 */
export const ANI = {
  /** 默认时长：AaX/AaY/AaOpacity 等的默认 Time=400 */
  default: 400,
  /** 页面入场 */
  pageIn: { opacity: 100, translate: 250, translateBack: 350, stagger: 25 },
  /** 页面退场 */
  pageOut: { opacity: 70, translate: 70, stagger: 15 },
  /** 滚动区横移 */
  scrollIn: 350,
  scrollOut: 90,
  /** 按钮 */
  btn: { hover: 100, press: 80, release: 300, releaseSlow: 800, bg: 100, bgBack: 200 },
  /** 单选框 */
  radio: { border: 150, dot: 390, dotDelay: 90 },
  /** 复选框 */
  check: { border: 150, tick: 300, tickDelay: 105 },
  /** 列表项勾选框 */
  listItem: { checkH: 200, checkHBack: 300, hover: 200 },
  /** 卡片 */
  card: { color: 90, height: 150 },
  /** 列表逐项入场 */
  stack: { time: 100, delay: 25 },
} as const;

/**
 * 生成交错延迟的 CSS 自定义属性，供列表项使用。
 * 例：style={{ "--i": index }} + CSS transition-delay: calc(var(--i) * 25ms)
 */
export function staggerStyle(index: number, stepMs: number = ANI.stack.delay): React.CSSProperties {
  return { ["--i" as string]: index, ["--stagger" as string]: `${index * stepMs}ms` } as React.CSSProperties;
}
