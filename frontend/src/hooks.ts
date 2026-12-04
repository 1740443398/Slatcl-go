import { useEffect, useRef } from "react";

/**
 * useStagger —— 给列表子项注入交错延迟（对应 PCL2 的 AaStack）。
 *
 * PCL2 的 AaStack(Stack, Time=100, Delay=25) 会给每个子元素设置
 * opacity 0→1 的入场动画，每个元素延迟递增 25ms。
 *
 * 用法：把返回的 ref 挂到列表容器上，并在子项上写 style={{ "--i": index }}。
 */
export function useStagger<T extends HTMLElement = HTMLDivElement>(stepMs: number = 25) {
  const ref = useRef<T | null>(null);

  useEffect(() => {
    const root = ref.current;
    if (!root) return;
    const items = Array.from(root.children) as HTMLElement[];
    items.forEach((el, i) => {
      el.style.setProperty("--i", String(i));
      el.style.setProperty("--stagger", `${i * stepMs}ms`);
    });
  }, [stepMs]);

  return ref;
}

/**
 * useCountUp —— 数字滚动（PCL2 没有直接对应，但进度/计数的跳动是「顺眼」的关键）。
 *
 * 从当前值平滑过渡到目标值，缓动用 easeOut，末段收敛。
 */
export function useCountUp(target: number, durationMs: number = 400) {
  const ref = useRef<HTMLSpanElement | null>(null);
  const fromRef = useRef(target);
  const rafRef = useRef(0);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const from = fromRef.current;
    const delta = target - from;
    if (Math.abs(delta) < 0.5) {
      el.textContent = formatNum(target);
      fromRef.current = target;
      return;
    }
    const start = performance.now();
    const tick = (now: number) => {
      const t = Math.min(1, (now - start) / durationMs);
      // easeOut：1-(1-t)^3
      const eased = 1 - Math.pow(1 - t, 3);
      const val = from + delta * eased;
      el.textContent = formatNum(val);
      if (t < 1) {
        rafRef.current = requestAnimationFrame(tick);
      } else {
        fromRef.current = target;
      }
    };
    rafRef.current = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(rafRef.current);
  }, [target, durationMs]);

  return ref;
}

function formatNum(n: number): string {
  return Number.isInteger(n) ? String(n) : n.toFixed(1);
}

/**
 * useReveal —— 元素进入视口时触发入场动画（滚动淡入）。
 *
 * PCL2 用的是「页面进入即播放」的 AaStack，Web 端滚动列表用 IO 更自然。
 */
export function useReveal<T extends HTMLElement = HTMLDivElement>(threshold: number = 0.06) {
  const ref = useRef<T | null>(null);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (typeof IntersectionObserver === "undefined") {
      el.classList.add("revealed");
      return;
    }
    const io = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (e.isIntersecting) {
            e.target.classList.add("revealed");
            io.unobserve(e.target);
          }
        }
      },
      { threshold },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [threshold]);

  return ref;
}
