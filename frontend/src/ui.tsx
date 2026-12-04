import {
  Component,
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";
import { PCL } from "./pcl-icons";

/* ---------------------------------------------------------------------------
   统一的控件层。所有页面只从这里拿组件，避免各页自己写一套导致割裂。
   --------------------------------------------------------------------------- */

export function Card({
  title,
  extra,
  children,
  className,
  flush,
}: {
  title?: ReactNode;
  extra?: ReactNode;
  children: ReactNode;
  className?: string;
  flush?: boolean;
}) {
  return (
    <section className={"card card-v2" + (className ? " " + className : "")}>
      {(title || extra) && (
        <header className="card-hd">
          <div className="card-title">{title}</div>
          <div className="card-extra">{extra}</div>
        </header>
      )}
      <div className={"card-bd" + (flush ? " flush" : "")}>{children}</div>
    </section>
  );
}

export function Field({
  label,
  children,
  wide,
  nowrap,
  hint,
}: {
  label: ReactNode;
  children: ReactNode;
  wide?: number;
  nowrap?: boolean;
  hint?: ReactNode;
}) {
  return (
    <div className="field">
      <div className="field-label" style={wide ? { flex: `0 0 ${wide}px` } : undefined}>
        {label}
      </div>
      <div className={"field-ctl" + (nowrap ? " nowrap" : "")}>
        {children}
        {hint && <span className="hint small">{hint}</span>}
      </div>
    </div>
  );
}

type BtnVariant = "primary" | "ghost" | "danger" | "plain";

export function Btn({
  children,
  onClick,
  variant = "plain",
  small,
  disabled,
  title,
  icon,
  className,
  type,
}: {
  children?: ReactNode;
  onClick?: () => void;
  variant?: BtnVariant;
  small?: boolean;
  disabled?: boolean;
  title?: string;
  icon?: ReactNode;
  className?: string;
  type?: "button" | "submit";
}) {
  return (
    <button
      type={type ?? "button"}
      title={title}
      disabled={disabled}
      onClick={onClick}
      className={
        "btn" +
        (small ? " sm" : "") +
        (variant !== "plain" ? " " + variant : "") +
        (className ? " " + className : "")
      }
    >
      {icon}
      {children}
    </button>
  );
}

export function Segmented<T extends string | number>({
  value,
  items,
  onChange,
  size,
}: {
  value: T;
  items: { value: T; label: ReactNode; title?: string }[];
  onChange: (v: T) => void;
  size?: "sm";
}) {
  return (
    <div className={"seg" + (size === "sm" ? " sm" : "")} role="tablist">
      {items.map((it) => (
        <button
          key={String(it.value)}
          role="tab"
          aria-selected={value === it.value}
          title={it.title}
          className={"seg-btn" + (value === it.value ? " on" : "")}
          onClick={() => onChange(it.value)}
        >
          {it.label}
        </button>
      ))}
    </div>
  );
}

export function Switch({
  checked,
  onChange,
  label,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label?: string;
}) {
  return (
    <label className="switch">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span className="switch-track">
        <span className="switch-dot" />
      </span>
      {label && <span className="switch-label">{label}</span>}
    </label>
  );
}

/**
 * CheckBox —— 对齐 PCL2 的 MyCheckBox（方框 + 勾选标记）。
 *
 * 原版动效：边框 150ms 收缩，勾选标记 300ms 回弹、延迟 105ms（EaseOutBack）。
 */
export function CheckBox({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label?: ReactNode;
  disabled?: boolean;
}) {
  return (
    <label className={"check-box" + (checked ? " on" : "") + (disabled ? " dis" : "")}>
      <input
        type="checkbox"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span className="check-ring">
        <svg className="check-tick" viewBox="0 0 16 16" aria-hidden="true">
          <path d="M3 8.5 6.2 12 13 4.5" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </span>
      {label != null && <span className="check-label">{label}</span>}
    </label>
  );
}

/**
 * RadioBox —— 对齐 PCL2 的 MyRadioBox（圆形边框 + 圆点）。
 *
 * 原版动效：边框 150ms 收缩→8→回弹（300ms / 延迟 90ms），圆点 390ms 回弹出现。
 */
export function RadioBox({
  checked,
  onChange,
  label,
  name,
  disabled,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label?: ReactNode;
  name?: string;
  disabled?: boolean;
}) {
  return (
    <label className={"radio-box" + (checked ? " on" : "") + (disabled ? " dis" : "")}>
      <input
        type="radio"
        name={name}
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span className="radio-ring">
        <span className="radio-dot" />
      </span>
      {label != null && <span className="radio-label">{label}</span>}
    </label>
  );
}

/**
 * Slider —— 对齐 PCL2 的 MySlider。
 *
 * 原版规格（MySlider.xaml）：16px 高、4px 轨道、10px 圆形滑块，
 * 拖动时在滑块上方弹出数值气泡（Popup Animation=Fade）。
 */
export function Slider({
  value,
  min = 0,
  max = 100,
  step = 1,
  onChange,
  suffix = "",
  tip,
}: {
  value: number;
  min?: number;
  max?: number;
  step?: number;
  onChange: (v: number) => void;
  suffix?: string;
  tip?: ReactNode;
}) {
  const [drag, setDrag] = useState(false);
  const [hover, setHover] = useState(false);
  const trackRef = useRef<HTMLDivElement | null>(null);
  const pct = max > min ? ((value - min) / (max - min)) * 100 : 0;

  const pick = (clientX: number) => {
    const el = trackRef.current;
    if (!el) return;
    const r = el.getBoundingClientRect();
    const ratio = Math.min(1, Math.max(0, (clientX - r.left) / Math.max(1, r.width)));
    const raw = min + ratio * (max - min);
    const snapped = Math.round(raw / step) * step;
    onChange(Math.min(max, Math.max(min, snapped)));
  };

  const showTip = drag || hover;

  return (
    <div className="slider-wrap">
      <div
        ref={trackRef}
        className={"slider" + (drag ? " dragging" : "")}
        onMouseDown={(e) => {
          setDrag(true);
          pick(e.clientX);
        }}
        onMouseMove={(e) => {
          if (drag) pick(e.clientX);
        }}
        onMouseUp={() => setDrag(false)}
        onMouseLeave={() => {
          setDrag(false);
          setHover(false);
        }}
        onMouseEnter={() => setHover(true)}
        role="slider"
        aria-valuemin={min}
        aria-valuemax={max}
        aria-valuenow={value}
        tabIndex={0}
      >
        <div className="slider-track" />
        <div className="slider-fill" style={{ width: `${pct}%` }} />
        <div className="slider-dot" style={{ left: `${pct}%` }} />
      </div>
      {showTip && (
        <div className="slider-tip" style={{ left: `${pct}%` }}>
          {value}
          {suffix}
        </div>
      )}
      {tip != null && <span className="hint small slider-hint">{tip}</span>}
    </div>
  );
}

export function Progress({
  value,
  total,
  label,
  right,
  indeterminate,
}: {
  value: number;
  total: number;
  label?: ReactNode;
  right?: ReactNode;
  indeterminate?: boolean;
}) {
  const pct = total > 0 ? Math.min(100, (value / total) * 100) : 0;
  return (
    <div className="progress-wrap">
      {(label || right) && (
        <div className="progress-meta">
          <span className="progress-label">{label}</span>
          <span className="progress-right">{right}</span>
        </div>
      )}
      <div className={"progress" + (indeterminate ? " indet" : "")}>
        <div
          className="progress-fill"
          style={indeterminate ? undefined : { width: `${pct}%` }}
        />
      </div>
    </div>
  );
}

export function Empty({
  title,
  desc,
  action,
  compact,
}: {
  title: string;
  desc?: ReactNode;
  action?: ReactNode;
  compact?: boolean;
}) {
  return (
    <div className={"empty-state" + (compact ? " compact" : "")}>
      <div className="empty-ico" aria-hidden="true">
        <svg viewBox="0 0 48 48">
          <path
            d="M8 12h13l4 5h15v23H8z"
            fill="none"
            stroke="currentColor"
            strokeWidth="2.4"
            strokeLinejoin="round"
          />
          <path d="M8 22h32" stroke="currentColor" strokeWidth="1.6" opacity=".45" />
        </svg>
      </div>
      <div className="empty-title">{title}</div>
      {desc && <div className="empty-desc">{desc}</div>}
      {action && <div className="empty-action">{action}</div>}
    </div>
  );
}

export function Spinner({ small }: { small?: boolean }) {
  return <span className={"spinner" + (small ? " sm" : "")} aria-label="加载中" />;
}

export function Modal({
  open,
  title,
  onClose,
  children,
  footer,
  width,
}: {
  open: boolean;
  title: ReactNode;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
  width?: number;
}) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;
  // 挂到 body 上：页面容器带 transform 时 position:fixed 会被限制住，
  // 弹窗就盖不住标题栏，顶栏的标签会穿透到弹窗上面。
  return createPortal(
    <div className="modal-mask" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal" style={width ? { width } : undefined} role="dialog" aria-modal="true">
        <header className="modal-title">
          <span className="modal-title-text">{title}</span>
          <button className="modal-x" onClick={onClose} aria-label="关闭">
            <svg viewBox="0 0 16 16">
              <path
                d="M3 3 L13 13 M13 3 L3 13"
                stroke="currentColor"
                strokeWidth="1.8"
                strokeLinecap="round"
              />
            </svg>
          </button>
        </header>
        <div className="modal-body">{children}</div>
        {footer && <div className="modal-foot">{footer}</div>}
      </div>
    </div>,
    document.body,
  );
}

/* ---- 轻提示 ---- */

export type ToastKind = "ok" | "err" | "info";
interface ToastItem {
  id: number;
  kind: ToastKind;
  text: string;
}

let seq = 0;
const toastListeners = new Set<(t: ToastItem) => void>();

export function toast(text: string, kind: ToastKind = "info") {
  const item = { id: ++seq, kind, text };
  toastListeners.forEach((fn) => fn(item));
}

export function Toaster() {
  const [items, setItems] = useState<ToastItem[]>([]);

  useEffect(() => {
    const fn = (t: ToastItem) => {
      setItems((prev) => [...prev.slice(-3), t]);
      window.setTimeout(() => {
        setItems((prev) => prev.filter((x) => x.id !== t.id));
      }, 3200);
    };
    toastListeners.add(fn);
    return () => {
      toastListeners.delete(fn);
    };
  }, []);

  return (
    <div className="toaster" aria-live="polite">
      {items.map((t) => (
        <div key={t.id} className={"toast " + t.kind}>
          <span className="toast-dot" />
          <span>{t.text}</span>
        </div>
      ))}
    </div>
  );
}

/* ---- 图标 ---- */

const PATHS: Record<string, string> = {
  search: "M7 2a5 5 0 1 0 3.1 8.9l3 3 1.4-1.4-3-3A5 5 0 0 0 7 2zm0 2a3 3 0 1 1 0 6 3 3 0 0 1 0-6z",
  plus: "M8 2v12M2 8h12",
  play: "M4 2.5 13 8l-9 5.5z",
  stop: "M4 4h8v8H4z",
  trash: "M3 5h10M6 5V3h4v2M5 5l.7 8h4.6L11 5",
  folder: "M2 4h4l1.2 1.5H14V13H2z",
  refresh: "M13 8a5 5 0 1 1-1.5-3.5M13 2v3h-3",
  download: "M8 2v8m0 0 3-3m-3 3L5 7M3 13h10",
  check: "M3 8.5 6.2 12 13 4.5",
  warn: "M8 2 15 14H1zM8 6v4M8 12h.01",
  cube: "M8 1.5 14.5 5v6L8 14.5 1.5 11V5zM8 7.5 14.5 5M8 7.5 1.5 5M8 7.5v7",
  chevron: "M6 3.5 10.5 8 6 12.5",
  back: "M10 3.5 5.5 8 10 12.5",
  x: "M3 3 13 13M13 3 3 13",
  upload: "M8 14V6m0 0 3 3M8 6 5 9M3 3h10",
  copy: "M5 5h8v9H5zM3 3h8v2M3 3v9h2",
  box: "M3 4h10v9H3zM3 7h10",
  clock: "M8 2a6 6 0 1 0 0 12A6 6 0 0 0 8 2zm0 2.5V8l2.5 1.5",
  restart: "M3 8a5 5 0 1 0 2-4M3 2v4h4",
  layers: "M8 2 15 6l-7 4-7-4zM2 10l6 3 6-3",
  book: "M3 3h4a2 2 0 0 1 2 2v8a2 2 0 0 0-2-2H3zM13 3H9a2 2 0 0 0-2 2v8a2 2 0 0 1 2-2h4z",
  sun: "M8 5.5A2.5 2.5 0 1 0 8 10.5 2.5 2.5 0 1 0 8 5.5M8 1v2M8 13v2M1 8h2M13 8h2M3 3l1.4 1.4M11.6 11.6 13 13M13 3l-1.4 1.4M4.4 11.6 3 13",
  gear: "M8 6.2A1.8 1.8 0 1 0 8 9.8 1.8 1.8 0 1 0 8 6.2M8 1.5l1 1.6 1.9-.4.6 1.9 1.9.6-.4 1.9 1.6 1-.9 1.7.9 1.7-1.6 1 .4 1.9-1.9.6-.6 1.9-1.9-.4-1 1.6-1-1.6-1.9.4-.6-1.9-1.9-.6.4-1.9-1.6-1 .9-1.7-.9-1.7 1.6-1-.4-1.9 1.9-.6.6-1.9 1.9.4z",
  wrench: "M10.5 2a4 4 0 0 0-3.9 5L2 11.6 4.4 14l4.6-4.6A4 4 0 0 0 14 5.5L11.8 7.7 8.3 4.2z",
  person: "M8 8a2.6 2.6 0 1 0 0-5.2A2.6 2.6 0 1 0 8 8M3 14a5 5 0 0 1 10 0",
  cloud: "M4.5 12a3 3 0 0 1-.2-6 4 4 0 0 1 7.6 1.2A2.6 2.6 0 0 1 11.8 12z",
  globe: "M8 14A6 6 0 1 0 8 2a6 6 0 0 0 0 12M2.2 8h11.6M8 2c1.7 2 2.4 4 2.4 6S9.7 12 8 14C6.3 12 5.6 10 5.6 8S6.3 4 8 2",
  puzzle: "M6 2h4v2.2a1.3 1.3 0 1 0 2.6 0V2H15v4h-2.2a1.3 1.3 0 1 0 0 2.6H15V13h-4v-2.2a1.3 1.3 0 1 0-2.6 0V13H2V9h2.2a1.3 1.3 0 1 0 0-2.6H2V2z",
  arrowDown: "M8 2v9M4.5 8 8 11.5 11.5 8M3 14h10",
  arrowUp: "M8 14V5M4.5 8 8 4.5 11.5 8M3 2h10",
  info: "M8 1.5a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM8 7v4.5M8 4.6h.01",
  help: "M8 1.5a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM6.2 6a1.9 1.9 0 1 1 2.6 1.8c-.6.3-.8.7-.8 1.4M8 11.6h.01",
  feedback: "M2 3h12v9H6l-3 2.5V12H2zM5 6h6M5 8.5h4",
  vote: "M3 13V8M6.7 13V4M10.3 13V9.5M14 13V2M2 13h12",
  toolbox: "M2 6h12v8H2zM6 6V4h4v2M2 10h12M7 9h2",
  image: "M2 3h12v10H2zM2 11l3.5-3 2.5 2 2.5-3L14 10M11 5.5h.01",
  data: "M8 2c3.3 0 6 1.1 6 2.5S11.3 7 8 7 2 5.9 2 4.5 4.7 2 8 2zM2 4.5v7c0 1.4 2.7 2.5 6 2.5s6-1.1 6-2.5v-7M2 8c0 1.4 2.7 2.5 6 2.5s6-1.1 6-2.5",
  shop: "M2 6h12l-1-3H3zM3 6v8h10V6M6 14V9h4v5",
  doc: "M4 2h6l3 3v9H4zM10 2v3h3M6 8h5M6 10.5h5",
  installed: "M8 1.5a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM5 8l2 2 4-4",
  gift: "M3 6h10v8H3zM2 4h12v2H2zM8 4v10M8 4C6 4 4.5 3.6 4.5 2.7 4.5 2 5.4 1.7 6.3 2.2 7 2.6 7.6 3.4 8 4zM8 4c2 0 3.5-.4 3.5-1.3 0-.7-.9-1-1.8-.5-.7.4-1.3 1.2-1.7 1.8z",
  link: "M6.5 9.5 9.5 6.5M6 4.5l1.5-1.5a3 3 0 0 1 4.2 4.2L10 9M10 11.5 8.5 13a3 3 0 0 1-4.2-4.2L6 7",
  github: "M8 1.6a6.4 6.4 0 0 0-2 12.5c.3.1.4-.1.4-.3v-1c-1.7.4-2.1-.7-2.1-.7-.3-.7-.7-.9-.7-.9-.5-.4 0-.4 0-.4.6 0 .9.6.9.6.5.9 1.4.6 1.7.5.1-.4.2-.6.4-.8-1.3-.1-2.7-.7-2.7-3 0-.7.2-1.2.6-1.6-.1-.1-.3-.8.1-1.6 0 0 .5-.2 1.7.6a5.8 5.8 0 0 1 3 0c1.2-.8 1.7-.6 1.7-.6.4.8.2 1.5.1 1.6.4.4.6.9.6 1.6 0 2.3-1.4 2.9-2.7 3 .2.2.4.6.4 1.2v1.8c0 .2.1.4.4.3A6.4 6.4 0 0 0 8 1.6z",
  pickaxe: "M2 12.5 11.5 3M9 2.5l4.5 4.5M4 4l1.2 1.2M6.5 2l1 1M12 10l1.5 1.5",
};

/**
 * 加载动效块：镐子摆动 + 百分比递增，对齐参考图「正在获取 Mod 列表 - 30%」。
 * 传 value 走受控进度，不传则自动爬到 94% 停住，等调用方收起。
 */
export function BusyBlock({ label, value }: { label: string; value?: number }) {
  const [p, setP] = useState(value ?? 4);
  useEffect(() => {
    if (value !== undefined) {
      setP(value);
      return;
    }
    let v = 4;
    const id = window.setInterval(() => {
      v = v >= 94 ? 94 : v + Math.max(1, (94 - v) * 0.06);
      setP(Math.round(v));
    }, 140);
    return () => window.clearInterval(id);
  }, [value]);
  return (
    <div className="busy-block" role="status" aria-live="polite">
      <svg className="busy-pick" viewBox="0 0 16 16" aria-hidden="true">
        <path d={PATHS.pickaxe} />
      </svg>
      <div className="busy-text">
        {label} - {p}%
      </div>
    </div>
  );
}

export function Ico({ name, size = 14 }: { name: keyof typeof PATHS | string; size?: number }) {
  // 优先用 PCL 原版矢量图标（实心填充），语义名命中即替换。
  // PCL 自绘图标是 1024 坐标系，FontAwesome 是 24 坐标系，各自带 viewBox。
  const pcl = PCL[name];
  if (pcl) {
    return (
      <svg
        className={"ico ico-pcl" + (pcl.kind === "fa" ? " ico-fa" : "")}
        viewBox={pcl.viewBox}
        width={size}
        height={size}
        aria-hidden="true"
        fill="currentColor"
      >
        <path d={pcl.d} />
      </svg>
    );
  }
  const d = PATHS[name] ?? "";
  return (
    <svg
      className="ico"
      viewBox="0 0 16 16"
      width={size}
      height={size}
      aria-hidden="true"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {name === "play" || name === "stop" ? <path d={d} fill="currentColor" stroke="none" /> : <path d={d} />}
    </svg>
  );
}

/* ---- 格式化 ---- */

export function fmtBytes(n: number): string {
  if (!n || n < 0) return "0 B";
  if (n >= 1 << 30) return (n / (1 << 30)).toFixed(2) + " GB";
  if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1) + " MB";
  if (n >= 1 << 10) return (n / (1 << 10)).toFixed(0) + " KB";
  return n + " B";
}

export function fmtNum(n: number): string {
  if (n >= 1e8) return (n / 1e8).toFixed(1) + " 亿";
  if (n >= 1e4) return (n / 1e4).toFixed(1) + " 万";
  return String(n);
}

export function fmtTime(s: string | null | undefined): string {
  if (!s) return "";
  const d = new Date(s);
  if (Number.isNaN(d.getTime())) return "";
  const diff = Date.now() - d.getTime();
  if (diff < 60_000) return "刚刚";
  if (diff < 3600_000) return Math.floor(diff / 60_000) + " 分钟前";
  if (diff < 86400_000) return Math.floor(diff / 3600_000) + " 小时前";
  if (diff < 30 * 86400_000) return Math.floor(diff / 86400_000) + " 天前";
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

/* ---- 小工具 ---- */

export function useDebounced<T>(value: T, delay = 320): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = window.setTimeout(() => setV(value), delay);
    return () => window.clearTimeout(t);
  }, [value, delay]);
  return v;
}

export function useAsync<T>(fn: () => Promise<T>, deps: unknown[]): {
  data: T | null;
  loading: boolean;
  error: string;
  reload: () => void;
} {
  const [data, setData] = useState<T | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [tick, setTick] = useState(0);
  const fnRef = useRef(fn);
  fnRef.current = fn;

  useEffect(() => {
    let dead = false;
    setLoading(true);
    fnRef
      .current()
      .then((r) => {
        if (!dead) {
          setData(r);
          setError("");
        }
      })
      .catch((e: unknown) => {
        if (!dead) setError(e instanceof Error ? e.message : String(e));
      })
      .finally(() => {
        if (!dead) setLoading(false);
      });
    return () => {
      dead = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick]);

  return { data, loading, error, reload: () => setTick((t) => t + 1) };
}

/** 页面级主题上下文：深浅色由 App 注入，组件不各写一套。 */
export const ThemeCtx = createContext<"light" | "dark">("light");
export const useTheme = () => useContext(ThemeCtx);

/** 图片懒加载包装，避免一次性拉几十张图标。 */
export function LazyImg({
  src,
  alt,
  className,
  fallback,
}: {
  src?: string | null;
  alt: string;
  className?: string;
  fallback?: ReactNode;
}) {
  const [ok, setOk] = useState(true);
  if (!src || !ok) {
    return <div className={"img-fallback " + (className ?? "")}>{fallback}</div>;
  }
  return (
    <img className={className} src={src} alt={alt} loading="lazy" onError={() => setOk(false)} />
  );
}

/** 键盘回车提交。 */
export function onEnter(fn: () => void) {
  return (e: React.KeyboardEvent) => {
    if (e.key === "Enter" && !e.nativeEvent.isComposing) {
      e.preventDefault();
      fn();
    }
  };
}

/** 批量选择的状态管理。 */
export function useSelection<T extends { path: string }>(items: T[]) {
  const [sel, setSel] = useState<Set<string>>(new Set());
  const toggle = useCallback((p: string) => {
    setSel((prev) => {
      const next = new Set(prev);
      if (next.has(p)) next.delete(p);
      else next.add(p);
      return next;
    });
  }, []);
  const clear = useCallback(() => setSel(new Set()), []);
  const all = useCallback(() => setSel(new Set(items.map((i) => i.path))), [items]);
  return { sel, toggle, clear, all, setSel };
}

/* ---- 错误兜底：任何一个页面炸了都不该让整个窗口变白 ---- */

export class Boundary extends Component<{ children: ReactNode }, { err: Error | null }> {
  state = { err: null as Error | null };

  static getDerivedStateFromError(err: Error) {
    return { err };
  }

  componentDidCatch(err: Error) {
    // 控制台留一份，方便开发时定位
    console.error("[slatcl]", err);
  }

  render() {
    if (!this.state.err) return this.props.children;
    return (
      <div className="page-main">
        <div className="empty-state">
          <div className="empty-title">这个页面出错了</div>
          <div className="empty-desc mono" style={{ whiteSpace: "pre-wrap", userSelect: "text" }}>
            {String(this.state.err?.stack || this.state.err?.message || this.state.err)}
          </div>
          <div className="empty-action">
            <Btn variant="primary" onClick={() => this.setState({ err: null })}>
              重试
            </Btn>
          </div>
        </div>
      </div>
    );
  }
}
