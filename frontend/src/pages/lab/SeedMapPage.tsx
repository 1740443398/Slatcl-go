import { useCallback, useEffect, useRef, useState } from "react";
import { SeedMapService } from "../../../bindings/slatcl-go";
import type { Result } from "../../../bindings/slatcl-go/internal/seedmap/models";
import { Card, Field, PageHead, Segmented } from "./shared";

/* ---------------------------------------------------------------------------
   种子地图：左边参数，右边可拖动的近似群系图。
   图由 Go 侧算完直接给 data URL，前端只负责显示；缩放交给 CSS 的
   image-rendering: pixelated，保证 1 格就是 1 个清晰的方块。
   地图可以按住拖动平移、滚轮缩放，坐标会跟着走。
   --------------------------------------------------------------------------- */

const SIDES = [
  { value: 64, label: "64 格" },
  { value: 128, label: "128 格" },
  { value: 256, label: "256 格" },
  { value: 512, label: "512 格" },
];

/** 一个区块是 16 个方块。 */
const BLOCKS = 16;

export default function SeedMapPage() {
  const [seed, setSeed] = useState("0");
  const [cx, setCx] = useState("0");
  const [cz, setCz] = useState("0");
  const [side, setSide] = useState(128);
  const [structures, setStructures] = useState(true);

  const [res, setRes] = useState<Result | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [toast, setToast] = useState("");

  /** 视图变换：缩放倍数与平移量（像素）。 */
  const [zoom, setZoom] = useState(1);
  const [off, setOff] = useState({ x: 0, y: 0 });
  const [cursor, setCursor] = useState<{ x: number; z: number } | null>(null);

  const timer = useRef<number | null>(null);
  const drag = useRef<{ px: number; py: number; ox: number; oy: number } | null>(null);
  const viewRef = useRef<HTMLDivElement>(null);
  const dragging = useRef(false);

  const generate = useCallback(async () => {
    setBusy(true);
    setErr("");
    try {
      const r = await SeedMapService.Render({
        seed,
        centerX: Number(cx) || 0,
        centerZ: Number(cz) || 0,
        side,
        showStructures: structures,
      });
      if (!r.ok) {
        setErr(r.error || "生成失败");
        setRes(null);
      } else {
        setRes(r);
      }
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  }, [seed, cx, cz, side, structures]);

  // 进页面先给一张种子 0 的图，不至于对着白框发呆
  useEffect(() => {
    generate();
    // 只在首次挂载时跑；后续由按钮或参数变化触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 参数改动后延迟重算，拖动滑块或连敲数字时不会算一串废图
  useEffect(() => {
    if (timer.current !== null) window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      generate();
    }, 260);
    return () => {
      if (timer.current !== null) window.clearTimeout(timer.current);
    };
  }, [side, structures, generate]);

  useEffect(() => {
    if (!toast) return;
    const id = window.setTimeout(() => setToast(""), 1800);
    return () => window.clearTimeout(id);
  }, [toast]);

  /** 光标处对应的方块坐标。 */
  const cursorAt = useCallback(
    (clientX: number, clientY: number) => {
      const box = viewRef.current?.getBoundingClientRect();
      if (!box || !res) return null;
      const cx0 = Number(cx) || 0;
      const cz0 = Number(cz) || 0;
      // 图中心对应 (cx, cz)
      const dx = (clientX - box.left - box.width / 2 - off.x) / (box.width * zoom);
      const dz = (clientY - box.top - box.height / 2 - off.y) / (box.height * zoom);
      return {
        x: Math.round(cx0 + dx * side * BLOCKS),
        z: Math.round(cz0 + dz * side * BLOCKS),
      };
    },
    [cx, cz, side, res, zoom, off],
  );

  const onPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    e.currentTarget.setPointerCapture(e.pointerId);
    dragging.current = true;
    drag.current = { px: e.clientX, py: e.clientY, ox: off.x, oy: off.y };
  };

  const onPointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const c = cursorAt(e.clientX, e.clientY);
    if (c) setCursor(c);
    if (!drag.current) return;
    setOff({
      x: drag.current.ox + (e.clientX - drag.current.px),
      y: drag.current.oy + (e.clientY - drag.current.py),
    });
  };

  const onPointerUp = (e: React.PointerEvent<HTMLDivElement>) => {
    const d = drag.current;
    drag.current = null;
    dragging.current = false;
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {
      /* 指针已释放 */
    }
    if (!d) return;
    // 拖动距离换算成方块数，回填中心坐标
    const dx = e.clientX - d.px;
    const dy = e.clientY - d.py;
    const box = viewRef.current?.getBoundingClientRect();
    const w = box?.width ?? 520;
    const perPx = (side * BLOCKS) / (w * zoom);
    const nx = (Number(cx) || 0) - dx * perPx;
    const nz = (Number(cz) || 0) - dy * perPx;
    setCx(String(Math.round(nx)));
    setCz(String(Math.round(nz)));
    setOff({ x: 0, y: 0 });
  };

  const onWheel = (e: React.WheelEvent<HTMLDivElement>) => {
    e.preventDefault();
    const next = Math.min(6, Math.max(0.5, zoom * (e.deltaY < 0 ? 1.18 : 1 / 1.18)));
    setZoom(Math.round(next * 100) / 100);
  };

  const reset = () => {
    setZoom(1);
    setOff({ x: 0, y: 0 });
  };

  const exportPNG = async () => {
    if (!res) return;
    const name = `seedmap_${(seed || "0").replace(/[\\/:*?"<>|]/g, "_")}.png`;
    const r = await SeedMapService.Export(res.png, name);
    if (r.ok) setToast("已导出");
    else if (r.error && r.error !== "已取消") setErr(r.error);
  };

  return (
    <div>
      <PageHead
        title="种子地图"
        note="输入种子和中心坐标，按噪声推算这一带的生物群系与结构分布。地图可以按住拖动平移、滚轮缩放，白十字是村庄，黑点是要塞。这是路线规划用的近似图，不是逐方块地形；要逐方块精度请用「精确地图」。"
      />

      <div className="split">
        <div className="split-side">
          <Card title="参数">
            <Field label="种子">
              <input
                className="input"
                style={{ maxWidth: 300 }}
                value={seed}
                spellCheck={false}
                placeholder="数字或文字都行"
                onChange={(e) => setSeed(e.target.value)}
              />
              <span className="hint small">文字种子会按 Java 版的哈希规则压成整数</span>
            </Field>

            <Field label="中心坐标">
              <input
                className="input"
                style={{ width: 110, flex: "0 0 110px" }}
                value={cx}
                spellCheck={false}
                placeholder="X"
                onChange={(e) => setCx(e.target.value)}
              />
              <input
                className="input"
                style={{ width: 110, flex: "0 0 110px" }}
                value={cz}
                spellCheck={false}
                placeholder="Z"
                onChange={(e) => setCz(e.target.value)}
              />
              <span className="hint small">方块坐标，留空按 0</span>
            </Field>

            <Field label="地图范围">
              <Segmented value={side} options={SIDES} onChange={setSide} />
            </Field>

            <Field label="显示选项">
              <label className="check">
                <input
                  type="checkbox"
                  checked={structures}
                  onChange={(e) => setStructures(e.target.checked)}
                />
                标出村庄与要塞
              </label>
            </Field>

            <div className="row gap8" style={{ marginTop: 4, flexWrap: "wrap" }}>
              <button className="btn primary" onClick={generate} disabled={busy}>
                {busy ? "计算中…" : "生成地图"}
              </button>
              <button className="btn" onClick={exportPNG} disabled={!res}>
                导出 PNG
              </button>
              <button
                className="btn"
                onClick={() => SeedMapService.OpenExact(seed).catch((e) => setErr(String(e)))}
              >
                精确地图
              </button>
            </div>

            {err && <div className="note red" style={{ marginTop: 10 }}>{err}</div>}
            {toast && <div className="hint small ok" style={{ marginTop: 8 }}>{toast}</div>}
          </Card>

          <Card title="图例">
            <div className="legend">
              {(res?.legend ?? []).map((b) => (
                <span className="legend-item" key={b.name}>
                  <span className="legend-dot" style={{ background: b.hex }} />
                  {b.name}
                </span>
              ))}
            </div>
            {res && res.side !== 0 && (
              <div className="stat-line" style={{ marginTop: 10 }}>
                <span>种子整数 {res.seedInt}</span>
                <span>范围 {res.side} × {res.side} 格</span>
                {structures && (
                  <>
                    <span>村庄 {res.village}</span>
                    <span>要塞 {res.fortress}</span>
                  </>
                )}
              </div>
            )}
          </Card>
        </div>

        <div className="split-main">
          <Card
            title="群系图"
            extra={
              <>
                <span className="hint small">
                  {cursor ? `光标 X ${cursor.x} · Z ${cursor.z}` : "按住拖动可平移"}
                </span>
                <button className="btn sm" onClick={reset} disabled={zoom === 1 && !off.x && !off.y}>
                  复位
                </button>
              </>
            }
            flush
          >
            <div
              className={"map-view" + (dragging.current ? " dragging" : "")}
              ref={viewRef}
              onPointerDown={onPointerDown}
              onPointerMove={onPointerMove}
              onPointerUp={onPointerUp}
              onPointerCancel={onPointerUp}
              onWheel={onWheel}
            >
              {res ? (
                <img
                  src={res.png}
                  alt="种子地图"
                  className="map-img draggable"
                  style={{ transform: `translate(${off.x}px, ${off.y}px) scale(${zoom})` }}
                  draggable={false}
                />
              ) : (
                <div className="map-placeholder">
                  {busy ? "正在计算…" : "还没有图"}
                </div>
              )}
              {busy && <div className="map-busy">正在计算…</div>}
            </div>

            <div className="tips" style={{ marginTop: 12 }}>
              <div className="tips-title">怎么读这张图</div>
              <ul>
                <li>一格 = 一个区块 = 16 方块，所以 128 格的图覆盖 2048 方块见方。</li>
                <li>按住左键拖动可以平移地图，滚轮缩放，坐标会跟着鼠标走。</li>
                <li>颜色只区分大类，看不出山地高度与洞穴，但找方向够用。</li>
                <li>需要逐方块精度时点「精确地图」，会开一个独立窗口，不跳浏览器。</li>
              </ul>
            </div>
          </Card>
        </div>
      </div>
    </div>
  );
}
