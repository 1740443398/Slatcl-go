import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { Card as UICard } from "../../ui";

/* ---------------------------------------------------------------------------
   实验室工具的公共骨架。数值全部对齐 PCL 的 LabUi：
   字段行 = 112px 标签列 + 自适应控件列，行距 10，控件高 34。
   --------------------------------------------------------------------------- */

/** 一行「标签 + 控件」。labelWidth 可按需放宽，默认 112。 */
export function Field({
  label,
  children,
  wide,
  nowrap,
}: {
  label: string;
  children: ReactNode;
  wide?: number;
  /** 一行内必须放下的场景（如两个颜色框），不给换行 */
  nowrap?: boolean;
}) {
  return (
    <div className="field">
      <div className="field-label" style={wide ? { flex: `0 0 ${wide}px` } : undefined}>
        {label}
      </div>
      <div className={"field-ctl" + (nowrap ? " nowrap" : "")}>{children}</div>
    </div>
  );
}

/** 卡片：统一走 ui.tsx 的 card-v2（头身分离、支持右上角操作区）。 */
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
    <UICard title={title} extra={extra} className={className} flush={flush}>
      {children}
    </UICard>
  );
}

/** 页首标题 + 说明，对应 LabUi.Title / LabUi.Note。 */
export function PageHead({ title, note }: { title: string; note: string }) {
  return (
    <div className="page-head">
      <div className="page-title">{title}</div>
      <div className="page-note">{note}</div>
    </div>
  );
}

/** 只读输出框。用 textarea 而不是 div，方便直接选中局部内容。 */
export function OutputBox({ text, height = 120 }: { text: string; height?: number }) {
  return (
    <textarea
      className="outbox"
      readOnly
      value={text}
      style={{ height }}
      spellCheck={false}
    />
  );
}

/** 单选胶囊组，替代原生下拉，点一下就能换。 */
export function Segmented<T extends string | number>({
  value,
  options,
  onChange,
}: {
  value: T;
  options: { value: T; label: string }[];
  onChange: (v: T) => void;
}) {
  return (
    <div className="seg" role="group">
      {options.map((o) => (
        <button
          key={String(o.value)}
          type="button"
          className={"seg-btn" + (o.value === value ? " on" : "")}
          aria-pressed={o.value === value}
          onClick={() => onChange(o.value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

/** 颜色选择：小色块打开系统取色器，右侧同步显示十六进制文本。 */
export function ColorPicker({
  value,
  onChange,
  width = 96,
}: {
  value: string;
  onChange: (v: string) => void;
  width?: number;
}) {
  return (
    <>
      <label className="swatch" style={{ background: value }} title="选择颜色">
        <input
          type="color"
          value={/^#[0-9a-fA-F]{6}$/.test(value) ? value : "#ffffff"}
          onChange={(e) => onChange(e.target.value.toUpperCase())}
        />
      </label>
      <input
        className="input"
        style={{ width, flex: `0 0 ${width}px` }}
        value={value}
        spellCheck={false}
        onChange={(e) => onChange(e.target.value)}
      />
    </>
  );
}

/** 复制到剪贴板。WebView2 下 navigator.clipboard 偶尔不可用，退回 execCommand。 */
async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    /* 继续走降级方案 */
  }
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}

/** 复制按钮：点完短暂变成「已复制」，不弹窗。 */
export function CopyButton({
  text,
  label = "复制结果",
  primary = true,
}: {
  text: string;
  label?: string;
  primary?: boolean;
}) {
  const [state, setState] = useState<"idle" | "ok" | "fail">("idle");
  const timer = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (timer.current !== null) window.clearTimeout(timer.current);
    };
  }, []);

  const onClick = useCallback(async () => {
    const ok = await copyText(text);
    setState(ok ? "ok" : "fail");
    if (timer.current !== null) window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setState("idle"), 1600);
  }, [text]);

  return (
    <button
      className={"btn" + (primary ? " primary" : "")}
      onClick={onClick}
      disabled={!text}
      title={state === "fail" ? "复制失败，请手动选中" : label}
    >
      {state === "ok" ? "已复制" : state === "fail" ? "复制失败" : label}
    </button>
  );
}

/** 输入变化后延迟触发，避免每敲一个字都过一次 IPC。 */
export function useDebounced<T>(value: T, delay = 120): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const id = window.setTimeout(() => setV(value), delay);
    return () => window.clearTimeout(id);
  }, [value, delay]);
  return v;
}
