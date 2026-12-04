import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { SkinService } from "../../../bindings/slatcl-go";
import { Card, PageHead } from "./shared";

/* ---------------------------------------------------------------------------
   皮肤编辑器

   坐标系说明（这是最容易写错的地方）：
   - 64×64 贴图里 y=16..19 那一行是「顶面/底面」，y=20 起才是正/背/侧。
     老代码把 y=16 当成正面起点，贴图会整体错位四像素。这里全部按官方模板重排。
   - 手臂模型 Steve 宽 4 像素、Alex 宽 3 像素，UV 区域随之改变。
   - 高清皮肤（128/256）只需把所有 UV 乘以 scale = 宽度 / 64。
   --------------------------------------------------------------------------- */

type Model = "steve" | "alex";
type Face = "top" | "bottom" | "front" | "back" | "left" | "right";
type UV = [number, number, number, number];
type BoxKind = "head" | "body" | "armR" | "armL" | "legR" | "legL";

interface BoxDef {
  kind: BoxKind;
  layer: 0 | 1;
  label: string;
  layerId?: string;
  w: number; h: number; d: number;
  ox: number; oy: number; oz: number;
  uv: Record<Face, UV>;
}

interface HitFace {
  pts: [number, number][];
  uv: UV;
  depth: number;
  box: BoxDef;
  face: Face;
}

const BASE = 64;

/** 官方 64×64 UV 模板。所有矩形是 [x, y, w, h]，基准分辨率 64。 */
const TPL: Record<string, Record<Face, UV>> = {
  head: {
    top: [8, 0, 8, 8], bottom: [16, 0, 8, 8],
    right: [0, 8, 8, 8], front: [8, 8, 8, 8], left: [16, 8, 8, 8], back: [24, 8, 8, 8],
  },
  hat: {
    top: [40, 0, 8, 8], bottom: [48, 0, 8, 8],
    right: [32, 8, 8, 8], front: [40, 8, 8, 8], left: [48, 8, 8, 8], back: [56, 8, 8, 8],
  },
  body: {
    top: [20, 16, 8, 4], bottom: [16, 16, 8, 4],
    right: [16, 20, 4, 12], front: [20, 20, 8, 12], left: [28, 20, 4, 12], back: [32, 20, 8, 12],
  },
  jacket: {
    top: [20, 32, 8, 4], bottom: [16, 32, 8, 4],
    right: [16, 36, 4, 12], front: [20, 36, 8, 12], left: [28, 36, 4, 12], back: [32, 36, 8, 12],
  },
  armRSteve: {
    top: [44, 16, 4, 4], bottom: [48, 16, 4, 4],
    right: [52, 20, 4, 12], front: [44, 20, 4, 12], left: [40, 20, 4, 12], back: [48, 20, 4, 12],
  },
  armLSteve: {
    top: [36, 48, 4, 4], bottom: [40, 48, 4, 4],
    right: [44, 52, 4, 12], front: [36, 52, 4, 12], left: [32, 52, 4, 12], back: [40, 52, 4, 12],
  },
  armRAlex: {
    top: [44, 16, 3, 4], bottom: [47, 16, 3, 4],
    right: [51, 20, 3, 12], front: [44, 20, 3, 12], left: [40, 20, 3, 12], back: [47, 20, 3, 12],
  },
  armLAlex: {
    top: [36, 48, 3, 4], bottom: [39, 48, 3, 4],
    right: [43, 52, 3, 12], front: [36, 52, 3, 12], left: [32, 52, 3, 12], back: [39, 52, 3, 12],
  },
  sleeveRSteve: {
    top: [44, 32, 4, 4], bottom: [48, 32, 4, 4],
    right: [52, 36, 4, 12], front: [44, 36, 4, 12], left: [40, 36, 4, 12], back: [48, 36, 4, 12],
  },
  sleeveLSteve: {
    top: [52, 48, 4, 4], bottom: [56, 48, 4, 4],
    right: [60, 52, 4, 12], front: [52, 52, 4, 12], left: [48, 52, 4, 12], back: [56, 52, 4, 12],
  },
  sleeveRAlex: {
    top: [44, 32, 3, 4], bottom: [47, 32, 3, 4],
    right: [51, 36, 3, 12], front: [44, 36, 3, 12], left: [40, 36, 3, 12], back: [47, 36, 3, 12],
  },
  sleeveLAlex: {
    top: [52, 48, 3, 4], bottom: [55, 48, 3, 4],
    right: [59, 52, 3, 12], front: [52, 52, 3, 12], left: [48, 52, 3, 12], back: [55, 52, 3, 12],
  },
  legR: {
    top: [4, 16, 4, 4], bottom: [8, 16, 4, 4],
    right: [12, 20, 4, 12], front: [4, 20, 4, 12], left: [0, 20, 4, 12], back: [8, 20, 4, 12],
  },
  legL: {
    top: [20, 48, 4, 4], bottom: [24, 48, 4, 4],
    right: [28, 52, 4, 12], front: [20, 52, 4, 12], left: [16, 52, 4, 12], back: [24, 52, 4, 12],
  },
  pantsR: {
    top: [4, 32, 4, 4], bottom: [8, 32, 4, 4],
    right: [12, 36, 4, 12], front: [4, 36, 4, 12], left: [0, 36, 4, 12], back: [8, 36, 4, 12],
  },
  pantsL: {
    top: [4, 48, 4, 4], bottom: [8, 48, 4, 4],
    right: [12, 52, 4, 12], front: [4, 52, 4, 12], left: [0, 52, 4, 12], back: [8, 52, 4, 12],
  },
};

const LAYER_INFO: { id: string; label: string }[] = [
  { id: "hat", label: "帽子层" },
  { id: "jacket", label: "衣服层" },
  { id: "rsleeve", label: "右袖层" },
  { id: "lsleeve", label: "左袖层" },
  { id: "rpants", label: "右裤层" },
  { id: "lpants", label: "左裤层" },
];

const PART_INFO: { kind: BoxKind; label: string; layer: 0 | 1; layerId?: string }[] = [
  { kind: "head", label: "头", layer: 0 },
  { kind: "body", label: "身", layer: 0 },
  { kind: "armR", label: "右臂", layer: 0 },
  { kind: "armL", label: "左臂", layer: 0 },
  { kind: "legR", label: "右腿", layer: 0 },
  { kind: "legL", label: "左腿", layer: 0 },
  { kind: "head", label: "帽", layer: 1, layerId: "hat" },
  { kind: "body", label: "衣", layer: 1, layerId: "jacket" },
  { kind: "armR", label: "右袖", layer: 1, layerId: "rsleeve" },
  { kind: "armL", label: "左袖", layer: 1, layerId: "lsleeve" },
  { kind: "legR", label: "右裤", layer: 1, layerId: "rpants" },
  { kind: "legL", label: "左裤", layer: 1, layerId: "lpants" },
];

const FACES: { id: Face; label: string }[] = [
  { id: "front", label: "正" },
  { id: "back", label: "背" },
  { id: "left", label: "左" },
  { id: "right", label: "右" },
  { id: "top", label: "顶" },
  { id: "bottom", label: "底" },
];

const QUICK = [
  "#000000", "#FFFFFF", "#8B8B8B", "#3F3F3F", "#B02E26", "#F9801D", "#FED83D", "#80C71F",
  "#169C9C", "#3C44AA", "#8932B8", "#F38BAA", "#835432", "#5E7C16", "#F9FFFE", "#C74EBD",
];

const MODEL_OPTIONS = [
  { value: "steve" as const, label: "Steve · 粗胳膊" },
  { value: "alex" as const, label: "Alex · 细胳膊" },
];

const PREVIEW_OPTIONS = [
  { value: "normal" as const, label: "标准" },
  { value: "ysm" as const, label: "YSM 风格" },
];

/** 按模型/图层生成 3D 盒体。UV 已经乘好后端的像素缩放。 */
function buildBoxes(model: Model, scale: number, hidden: Record<string, boolean>, ysm: boolean): BoxDef[] {
  const armW = model === "alex" ? 3 : 4;
  const armKey = model === "alex" ? "Alex" : "Steve";
  const grow = ysm ? 1.2 : 0.5; // 外层比本体大一点，YSM 风格更夸张，突出立体多层
  const S = (m: Record<Face, UV>): Record<Face, UV> => {
    const out = {} as Record<Face, UV>;
    for (const k of Object.keys(m) as Face[]) {
      const u = m[k];
      out[k] = [u[0] * scale, u[1] * scale, u[2] * scale, u[3] * scale];
    }
    return out;
  };

  const base: BoxDef[] = [
    { kind: "head", layer: 0, label: "头", w: 8, h: 8, d: 8, ox: -4, oy: 20, oz: -4, uv: S(TPL.head) },
    { kind: "body", layer: 0, label: "身", w: 8, h: 12, d: 4, ox: -4, oy: 8, oz: -2, uv: S(TPL.body) },
    { kind: "armR", layer: 0, label: "右臂", w: armW, h: 12, d: 4, ox: 4, oy: 8, oz: -2, uv: S(TPL["armR" + armKey]) },
    {
      kind: "armL", layer: 0, label: "左臂", w: armW, h: 12, d: 4,
      ox: -4 - armW, oy: 8, oz: -2, uv: S(TPL["armL" + armKey]),
    },
    { kind: "legR", layer: 0, label: "右腿", w: 4, h: 12, d: 4, ox: 0, oy: 0, oz: -2, uv: S(TPL.legR) },
    { kind: "legL", layer: 0, label: "左腿", w: 4, h: 12, d: 4, ox: -4, oy: 0, oz: -2, uv: S(TPL.legL) },
  ];

  const outer: BoxDef[] = [];
  const add = (
    kind: BoxKind, layerId: string, label: string,
    w: number, h: number, d: number, ox: number, oy: number, oz: number, uvKey: string,
  ) => {
    if (hidden[layerId]) return;
    outer.push({ kind, layer: 1, layerId, label, w: w + grow, h: h + grow, d: d + grow, ox: ox - grow / 2, oy: oy - grow / 2, oz: oz - grow / 2, uv: S(TPL[uvKey]) });
  };
  add("head", "hat", "帽层", 8, 8, 8, -4, 20, -4, "hat");
  add("body", "jacket", "衣层", 8, 12, 4, -4, 8, -2, "jacket");
  add("armR", "rsleeve", "右袖", armW, 12, 4, 4, 8, -2, "sleeveR" + armKey);
  add("armL", "lsleeve", "左袖", armW, 12, 4, -4 - armW, 8, -2, "sleeveL" + armKey);
  add("legR", "rpants", "右裤", 4, 12, 4, 0, 0, -2, "pantsR");
  add("legL", "lpants", "左裤", 4, 12, 4, -4, 0, -2, "pantsL");

  return [...base, ...outer];
}

function uvKeyOf(box: BoxDef): string {
  if (box.layer === 1) {
    if (box.layerId === "hat") return "hat";
    if (box.layerId === "jacket") return "jacket";
    if (box.layerId === "rsleeve") return "sleeveR";
    if (box.layerId === "lsleeve") return "sleeveL";
    if (box.layerId === "rpants") return "pantsR";
    return "pantsL";
  }
  if (box.kind === "armR" || box.kind === "armL") return box.kind;
  return box.kind;
}

/** 当前要编辑的 UV 矩形。高清皮肤由 scale 自动放大。 */
function currentUV(box: BoxDef, face: Face, scale: number): UV {
  let key = uvKeyOf(box);
  if (box.kind === "armR" || box.kind === "armL") {
    const model: Model = box.w === 3 ? "alex" : "steve";
    if (box.layer === 0) key = box.kind + (model === "alex" ? "Alex" : "Steve");
    else key = (box.kind === "armR" ? "sleeveRAlex" : "sleeveLAlex");
    if (model === "steve") key = box.layer === 0 ? box.kind + "Steve" : box.kind === "armR" ? "sleeveRSteve" : "sleeveLSteve";
  }
  const uv = TPL[key]?.[face] ?? TPL.head[face];
  return [uv[0] * scale, uv[1] * scale, uv[2] * scale, uv[3] * scale];
}

function zoomOf(w: number) {
  return Math.max(6, Math.min(48, Math.floor(320 / w)));
}

function pointInQuad(p: [number, number], q: [number, number][]) {
  let sign = 0;
  for (let i = 0; i < 4; i++) {
    const a = q[i], b = q[(i + 1) % 4];
    const cross = (b[0] - a[0]) * (p[1] - a[1]) - (b[1] - a[1]) * (p[0] - a[0]);
    if (Math.abs(cross) < 1e-9) continue;
    const s = cross > 0 ? 1 : -1;
    if (sign === 0) sign = s;
    else if (s !== sign) return false;
  }
  return true;
}

/** 屏幕点反算回贴图坐标：先解 2×2 线性方程，再做 0..1 范围检查。 */
function screenToUV(p: [number, number], pts: [number, number][], uv: UV): [number, number] | null {
  const ax = pts[2][0] - pts[3][0], ay = pts[2][1] - pts[3][1];
  const bx = pts[0][0] - pts[3][0], by = pts[0][1] - pts[3][1];
  const det = ax * by - ay * bx;
  if (Math.abs(det) < 1e-6) return null;
  const vx = p[0] - pts[3][0], vy = p[1] - pts[3][1];
  const u = (vx * by - vy * bx) / det;
  const v = (ax * vy - ay * vx) / det;
  if (u < 0 || u > 1 || v < 0 || v > 1) return null;
  return [Math.floor(uv[0] + u * uv[2]), Math.floor(uv[1] + v * uv[3])];
}

function hexToRgb(hex: string): [number, number, number] {
  const h = hex.replace("#", "");
  const n = parseInt(h.length === 3 ? h.split("").map((c) => c + c).join("") : h, 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

/** 画一张 Classic 风格默认皮肤，打开就有东西看、有东西改。 */
function drawDefaultSkin(ctx: CanvasRenderingContext2D) {
  const skin = "#F9C49A", hair = "#3B2B1D", eye = "#3F3F3F";
  const shirt = "#00AAAA", shirtDark = "#009090", pants = "#3F3FAA", pantsDark = "#36368F", shoe = "#4A3A2A";
  ctx.clearRect(0, 0, 64, 64);
  const fill = (x: number, y: number, w: number, h: number, c: string) => {
    ctx.fillStyle = c;
    ctx.fillRect(x, y, w, h);
  };
  fill(8, 0, 8, 8, hair); fill(16, 0, 8, 8, hair);
  fill(0, 8, 8, 8, skin); fill(8, 8, 8, 8, skin); fill(16, 8, 8, 8, skin); fill(24, 8, 8, 8, skin);
  fill(0, 8, 8, 2, hair); fill(8, 8, 8, 2, hair); fill(16, 8, 8, 2, hair); fill(24, 8, 8, 2, hair);
  fill(9, 12, 2, 1, eye); fill(14, 12, 2, 1, eye); fill(12, 14, 2, 1, "#B9785F");
  // 躯干：顶面在 y=16，正面在 y=20
  fill(20, 16, 8, 4, shirt); fill(16, 16, 8, 4, shirtDark);
  fill(16, 20, 4, 12, shirtDark); fill(20, 20, 8, 12, shirt);
  fill(28, 20, 4, 12, shirt); fill(32, 20, 8, 12, shirtDark);
  // 右臂
  fill(44, 16, 4, 4, shirt); fill(48, 16, 4, 4, shirtDark);
  fill(40, 20, 4, 12, shirt); fill(44, 20, 4, 12, shirt);
  fill(48, 20, 4, 12, shirtDark); fill(52, 20, 4, 12, shirtDark);
  // 左臂
  fill(36, 48, 4, 4, shirt); fill(40, 48, 4, 4, shirtDark);
  fill(32, 52, 4, 12, shirt); fill(36, 52, 4, 12, shirt);
  fill(40, 52, 4, 12, shirtDark); fill(44, 52, 4, 12, shirtDark);
  // 右腿
  fill(4, 16, 4, 4, pants); fill(8, 16, 4, 4, pantsDark);
  fill(0, 20, 4, 12, pantsDark); fill(4, 20, 4, 12, pants);
  fill(8, 20, 4, 12, pantsDark); fill(12, 20, 4, 12, pants);
  fill(0, 28, 4, 4, shoe); fill(4, 28, 4, 4, shoe);
  // 左腿
  fill(20, 48, 4, 4, pants); fill(24, 48, 4, 4, pantsDark);
  fill(16, 52, 4, 12, pantsDark); fill(20, 52, 4, 12, pants);
  fill(24, 52, 4, 12, pantsDark); fill(28, 52, 4, 12, pants);
  fill(16, 60, 4, 4, shoe); fill(20, 60, 4, 4, shoe);
}

/** 64×32 旧皮肤补齐成 64×64：把右臂/右腿的贴图复制到左臂/左腿。 */
async function normalizeLegacy(dataURL: string): Promise<string> {
  const img = new Image();
  await new Promise<void>((resolve, reject) => {
    img.onload = () => resolve();
    img.onerror = () => reject(new Error("皮肤图片解码失败"));
    img.src = dataURL;
  });
  if (img.width !== 64 || img.height !== 32) return dataURL;
  const c = document.createElement("canvas");
  c.width = 64;
  c.height = 64;
  const ctx = c.getContext("2d");
  if (!ctx) return dataURL;
  ctx.imageSmoothingEnabled = false;
  ctx.drawImage(img, 0, 0);
  const copy = (sx: number, sy: number, dx: number, dy: number, w: number, h: number) =>
    ctx.drawImage(img, sx, sy, w, h, dx, dy, w, h);
  // 左臂 = 右臂的镜像写法（旧格式左右共用一套贴图）
  copy(44, 16, 36, 48, 4, 4); copy(48, 16, 40, 48, 4, 4);
  copy(40, 20, 32, 52, 4, 12); copy(44, 20, 36, 52, 4, 12);
  copy(48, 20, 40, 52, 4, 12); copy(52, 20, 44, 52, 4, 12);
  // 左腿 = 右腿
  copy(4, 16, 20, 48, 4, 4); copy(8, 16, 24, 48, 4, 4);
  copy(0, 20, 16, 52, 4, 12); copy(4, 20, 20, 52, 4, 12);
  copy(8, 20, 24, 52, 4, 12); copy(12, 20, 28, 52, 4, 12);
  return c.toDataURL("image/png");
}

export default function SkinPage() {
  const mainRef = useRef<HTMLCanvasElement>(null);
  const mainCtx = useRef<CanvasRenderingContext2D | null>(null);
  const viewRef = useRef<HTMLCanvasElement>(null);
  const viewCtx = useRef<CanvasRenderingContext2D | null>(null);
  const modelRef = useRef<HTMLCanvasElement>(null);
  const hitsRef = useRef<HitFace[]>([]);

  const undoStack = useRef<string[]>([]);
  const redoStack = useRef<string[]>([]);
  const lastPos = useRef<[number, number] | null>(null);
  const drawing = useRef(false);
  const drawing3D = useRef(false);
  const [revision, setRevision] = useState(0);

  const [dim, setDim] = useState({ w: 64, h: 64 });
  const [model, setModel] = useState<Model>("steve");
  const [preview, setPreview] = useState<"normal" | "ysm">("normal");
  const [color, setColor] = useState("#3C44AA");
  const [tool, setTool] = useState<"pen" | "eraser" | "pick" | "fill">("pen");
  const [brush, setBrush] = useState(1);
  const [kind, setKind] = useState<BoxKind>("head");
  const [layer, setLayer] = useState<0 | 1>(0);
  const [face, setFace] = useState<Face>("front");
  const [showGrid, setShowGrid] = useState(true);
  const [hidden, setHidden] = useState<Record<string, boolean>>({});
  const [yaw, setYaw] = useState(-30);
  const [pitch, setPitch] = useState(12);
  const [path, setPath] = useState("");
  const [toast, setToast] = useState("");
  const [err, setErr] = useState("");
  const [canUndo, setCanUndo] = useState(false);
  const [canRedo, setCanRedo] = useState(false);

  const scale = dim.w / BASE;
  const boxes = useMemo(() => buildBoxes(model, scale, hidden, preview === "ysm"), [model, scale, hidden, preview]);
  const editingBox = useMemo(
    () => boxes.find((b) => b.kind === kind && b.layer === layer) ?? boxes[0],
    [boxes, kind, layer],
  );
  const uv = useMemo(() => currentUV(editingBox, face, scale), [editingBox, face, scale]);
  const zoom = zoomOf(uv[2]);

  useEffect(() => {
    const c = mainRef.current;
    if (!c) return;
    c.width = 64;
    c.height = 64;
    const ctx = c.getContext("2d", { willReadFrequently: true });
    if (!ctx) return;
    ctx.imageSmoothingEnabled = false;
    mainCtx.current = ctx;
    drawDefaultSkin(ctx);
    setRevision((r) => r + 1);
    const v = viewRef.current;
    if (v) viewCtx.current = v.getContext("2d");
  }, []);

  useEffect(() => {
    paintView();
    paintModel();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [revision, uv[0], uv[1], uv[2], uv[3], zoom, showGrid, yaw, pitch, model, preview, hidden]);

  useEffect(() => {
    if (!toast) return;
    const id = window.setTimeout(() => setToast(""), 2000);
    return () => window.clearTimeout(id);
  }, [toast]);

  /* ---- 2D 放大画布 ---- */
  function paintView() {
    const view = viewRef.current;
    const main = mainRef.current;
    if (!view || !main) return;
    if (!viewCtx.current) viewCtx.current = view.getContext("2d");
    const ctx = viewCtx.current;
    if (!ctx) return;
    ctx.imageSmoothingEnabled = false;
    ctx.clearRect(0, 0, view.width, view.height);
    ctx.drawImage(main, uv[0], uv[1], uv[2], uv[3], 0, 0, uv[2] * zoom, uv[3] * zoom);
    if (showGrid) {
      ctx.save();
      ctx.strokeStyle = "rgba(255,255,255,0.22)";
      ctx.lineWidth = 1;
      for (let x = 0; x <= uv[2]; x++) {
        ctx.beginPath(); ctx.moveTo(x * zoom + 0.5, 0); ctx.lineTo(x * zoom + 0.5, uv[3] * zoom); ctx.stroke();
      }
      for (let y = 0; y <= uv[3]; y++) {
        ctx.beginPath(); ctx.moveTo(0, y * zoom + 0.5); ctx.lineTo(uv[2] * zoom, y * zoom + 0.5); ctx.stroke();
      }
      ctx.strokeStyle = "rgba(19,112,243,0.7)";
      ctx.strokeRect(0.5, 0.5, uv[2] * zoom - 1, uv[3] * zoom - 1);
      ctx.restore();
    }
  }

  /* ---- 3D 预览 ---- */
  function paintModel() {
    const cv = modelRef.current;
    const ctx = cv?.getContext("2d");
    const main = mainRef.current;
    if (!ctx || !main || !cv) return;
    const W = cv.width, H = cv.height;
    ctx.clearRect(0, 0, W, H);
    const yawR = (yaw * Math.PI) / 180;
    const pitchR = (pitch * Math.PI) / 180;
    const modelScale = Math.min(5.2, (H - 30) / 36);
    const cx = W / 2, cy = H / 2 + 12;
    const proj = (x: number, y: number, z: number) => {
      const rx = x * Math.cos(yawR) - z * Math.sin(yawR);
      const rz = x * Math.sin(yawR) + z * Math.cos(yawR);
      const ry = y * Math.cos(pitchR) - rz * Math.sin(pitchR);
      const rz2 = y * Math.sin(pitchR) + rz * Math.cos(pitchR);
      return { sx: cx + rx * modelScale, sy: cy - ry * modelScale, depth: rz2 };
    };

    const faces: HitFace[] = [];
    for (const b of boxes) {
      const x0 = b.ox, x1 = b.ox + b.w, y0 = b.oy, y1 = b.oy + b.h, z0 = b.oz, z1 = b.oz + b.d;
      const quads: { pts: [number, number, number][]; face: Face; normal: [number, number, number] }[] = [
        { pts: [[x0, y0, z1], [x1, y0, z1], [x1, y1, z1], [x0, y1, z1]], face: "front", normal: [0, 0, 1] },
        { pts: [[x1, y0, z0], [x0, y0, z0], [x0, y1, z0], [x1, y1, z0]], face: "back", normal: [0, 0, -1] },
        { pts: [[x1, y0, z1], [x1, y0, z0], [x1, y1, z0], [x1, y1, z1]], face: "right", normal: [1, 0, 0] },
        { pts: [[x0, y0, z0], [x0, y0, z1], [x0, y1, z1], [x0, y1, z0]], face: "left", normal: [-1, 0, 0] },
        { pts: [[x0, y1, z1], [x1, y1, z1], [x1, y1, z0], [x0, y1, z0]], face: "top", normal: [0, 1, 0] },
        { pts: [[x0, y0, z0], [x1, y0, z0], [x1, y0, z1], [x0, y0, z1]], face: "bottom", normal: [0, -1, 0] },
      ];
      for (const q of quads) {
        const n = q.normal;
        const nz2 = n[0] * Math.sin(yawR) + n[2] * Math.cos(yawR);
        const nz3 = n[1] * Math.sin(pitchR) + nz2 * Math.cos(pitchR);
        if (nz3 <= 0.02) continue;
        const p = q.pts.map(([x, y, z]) => proj(x, y, z));
        faces.push({
          pts: p.map((v) => [v.sx, v.sy] as [number, number]),
          uv: currentUV(b, q.face, scale),
          depth: p.reduce((s, v) => s + v.depth, 0) / 4,
          box: b,
          face: q.face,
        });
      }
    }
    faces.sort((a, b) => a.depth - b.depth);
    hitsRef.current = faces;

    for (const f of faces) {
      ctx.save();
      ctx.beginPath();
      f.pts.forEach(([px, py], i) => (i === 0 ? ctx.moveTo(px, py) : ctx.lineTo(px, py)));
      ctx.closePath();
      ctx.clip();
      // pts[3] 是左上，对应 UV 左上角；pts[2] 是右上，pts[0] 是左下。
      // 这样贴图在 Y 方向才不会倒过来。
      const ux = f.uv[0], uy = f.uv[1], uw = f.uv[2], uh = f.uv[3];
      const e1x = (f.pts[2][0] - f.pts[3][0]) / uw;
      const e1y = (f.pts[2][1] - f.pts[3][1]) / uw;
      const e2x = (f.pts[0][0] - f.pts[3][0]) / uh;
      const e2y = (f.pts[0][1] - f.pts[3][1]) / uh;
      ctx.transform(e1x, e1y, e2x, e2y, f.pts[3][0], f.pts[3][1]);
      ctx.imageSmoothingEnabled = false;
      ctx.drawImage(main, ux, uy, uw, uh, 0, 0, uw, uh);
      ctx.restore();
      ctx.beginPath();
      f.pts.forEach(([px, py], i) => (i === 0 ? ctx.moveTo(px, py) : ctx.lineTo(px, py)));
      ctx.closePath();
      ctx.strokeStyle = "rgba(0,0,0,0.26)";
      ctx.lineWidth = 1;
      ctx.stroke();
    }
  }

  /* ---- 绘制 ---- */
  const pushUndo = useCallback(() => {
    const c = mainRef.current;
    if (!c) return;
    undoStack.current.push(c.toDataURL());
    if (undoStack.current.length > 50) undoStack.current.shift();
    redoStack.current = [];
    setCanUndo(true);
    setCanRedo(false);
  }, []);

  const dab = (x: number, y: number) => {
    const ctx = mainCtx.current;
    if (!ctx) return;
    if (x < 0 || y < 0 || x >= dim.w || y >= dim.h) return;
    const off = Math.floor((brush - 1) / 2);
    const s = Math.max(1, Math.round(brush * scale));
    if (tool === "eraser") ctx.clearRect(x - off, y - off, s, s);
    else {
      ctx.fillStyle = color;
      ctx.fillRect(x - off, y - off, s, s);
    }
  };

  const strokeTo = (x: number, y: number) => {
    const from = lastPos.current;
    if (!from) {
      dab(x, y);
      lastPos.current = [x, y];
      return;
    }
    const dx = x - from[0], dy = y - from[1];
    const steps = Math.max(Math.abs(dx), Math.abs(dy));
    if (steps === 0) return;
    for (let i = 1; i <= steps; i++) {
      dab(Math.round(from[0] + (dx * i) / steps), Math.round(from[1] + (dy * i) / steps));
    }
    lastPos.current = [x, y];
  };

  const floodFill = (sx: number, sy: number, hex: string) => {
    const ctx = mainCtx.current;
    if (!ctx || sx < 0 || sy < 0 || sx >= dim.w || sy >= dim.h) return;
    const img = ctx.getImageData(0, 0, dim.w, dim.h);
    const d = img.data;
    const at = (x: number, y: number) => (y * dim.w + x) * 4;
    const s = at(sx, sy);
    const target = [d[s], d[s + 1], d[s + 2], d[s + 3]];
    const rgb = hexToRgb(hex);
    if (target[0] === rgb[0] && target[1] === rgb[1] && target[2] === rgb[2] && target[3] === 255) return;
    const stack: [number, number][] = [[sx, sy]];
    const seen = new Set<number>();
    while (stack.length) {
      const [x, y] = stack.pop()!;
      const key = y * dim.w + x;
      if (seen.has(key)) continue;
      seen.add(key);
      const i = at(x, y);
      if (d[i] !== target[0] || d[i + 1] !== target[1] || d[i + 2] !== target[2] || d[i + 3] !== target[3]) continue;
      d[i] = rgb[0]; d[i + 1] = rgb[1]; d[i + 2] = rgb[2]; d[i + 3] = 255;
      if (x > 0) stack.push([x - 1, y]);
      if (x < dim.w - 1) stack.push([x + 1, y]);
      if (y > 0) stack.push([x, y - 1]);
      if (y < dim.h - 1) stack.push([x, y + 1]);
    }
    ctx.putImageData(img, 0, 0);
  };

  const viewPos = (e: React.PointerEvent<HTMLCanvasElement>): [number, number] => {
    const cv = viewRef.current!;
    const r = cv.getBoundingClientRect();
    const px = (e.clientX - r.left) * (cv.width / r.width);
    const py = (e.clientY - r.top) * (cv.height / r.height);
    return [uv[0] + Math.floor(px / zoom), uv[1] + Math.floor(py / zoom)];
  };

  const onViewDown = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (e.button === 2) return;
    const [x, y] = viewPos(e);
    if (tool === "pick") {
      const d = mainCtx.current?.getImageData(x, y, 1, 1).data;
      if (!d || d[3] === 0) {
        setToast("这格是透明的");
        return;
      }
      setColor("#" + [d[0], d[1], d[2]].map((v) => v.toString(16).padStart(2, "0")).join("").toUpperCase());
      setTool("pen");
      return;
    }
    e.currentTarget.setPointerCapture(e.pointerId);
    if (tool === "fill") {
      pushUndo();
      floodFill(x, y, color);
    } else {
      pushUndo();
      drawing.current = true;
      lastPos.current = null;
      strokeTo(x, y);
    }
    setRevision((r) => r + 1);
  };

  const onViewMove = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (!drawing.current) return;
    strokeTo(...viewPos(e));
    setRevision((r) => r + 1);
  };

  const endView = (e: React.PointerEvent<HTMLCanvasElement>) => {
    drawing.current = false;
    lastPos.current = null;
    try { e.currentTarget.releasePointerCapture(e.pointerId); } catch { /* 已释放 */ }
  };

  /* ---- 3D 直接在小人上画 ---- */
  const modelDrag = useRef<{ x: number; y: number; yaw: number; pitch: number } | null>(null);

  const onModelDown = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const cv = modelRef.current;
    if (!cv) return;
    const r = cv.getBoundingClientRect();
    const p: [number, number] = [
      (e.clientX - r.left) * (cv.width / r.width),
      (e.clientY - r.top) * (cv.height / r.height),
    ];
    // hits 按深度从远到近，倒着找最靠前的面
    for (let i = hitsRef.current.length - 1; i >= 0; i--) {
      const h = hitsRef.current[i];
      if (!pointInQuad(p, h.pts)) continue;
      const mapped = screenToUV(p, h.pts, h.uv);
      if (!mapped) continue;
      setKind(h.box.kind);
      setLayer(h.box.layer);
      setFace(h.face);
      if (tool === "pick") {
        const d = mainCtx.current?.getImageData(mapped[0], mapped[1], 1, 1).data;
        if (d && d[3] !== 0) {
          setColor("#" + [d[0], d[1], d[2]].map((v) => v.toString(16).padStart(2, "0")).join("").toUpperCase());
          setTool("pen");
        }
        return;
      }
      pushUndo();
      if (tool === "fill") floodFill(mapped[0], mapped[1], color);
      else {
        drawing3D.current = true;
        lastPos.current = mapped;
        dab(mapped[0], mapped[1]);
      }
      setRevision((v) => v + 1);
      e.currentTarget.setPointerCapture(e.pointerId);
      return;
    }
    // 没点中模型：旋转视角
    e.currentTarget.setPointerCapture(e.pointerId);
    modelDrag.current = { x: e.clientX, y: e.clientY, yaw, pitch };
  };

  const onModelMove = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (drawing3D.current) {
      const cv = modelRef.current!;
      const r = cv.getBoundingClientRect();
      const p: [number, number] = [
        (e.clientX - r.left) * (cv.width / r.width),
        (e.clientY - r.top) * (cv.height / r.height),
      ];
      let best: HitFace | null = null;
      for (const h of hitsRef.current) {
        if (h.box.kind !== kind || h.box.layer !== layer || h.face !== face) continue;
        if (pointInQuad(p, h.pts)) best = h;
      }
      if (best) {
        const mapped = screenToUV(p, best.pts, best.uv);
        if (mapped) {
          strokeTo(...mapped);
          setRevision((v) => v + 1);
        }
      }
      return;
    }
    if (!modelDrag.current) return;
    const dx = e.clientX - modelDrag.current.x;
    const dy = e.clientY - modelDrag.current.y;
    setYaw(Math.round(((modelDrag.current.yaw + dx * 0.6) % 360 + 360) % 360));
    setPitch(Math.max(-70, Math.min(70, Math.round(modelDrag.current.pitch + dy * 0.4))));
  };

  const endModel = (e: React.PointerEvent<HTMLCanvasElement>) => {
    drawing3D.current = false;
    modelDrag.current = null;
    lastPos.current = null;
    try { e.currentTarget.releasePointerCapture(e.pointerId); } catch { /* 已释放 */ }
  };

  /* ---- 撤销 / 重做 / 文件 ---- */
  const applyImage = useCallback(async (dataURL: string, w?: number, h?: number) => {
    const ctx = mainCtx.current;
    if (!ctx) return;
    const img = new Image();
    await new Promise<void>((resolve, reject) => {
      img.onload = () => resolve();
      img.onerror = () => reject(new Error("图像加载失败"));
      img.src = dataURL;
    });
    const width = w ?? img.width, height = h ?? img.height;
    const c = mainRef.current;
    if (c) {
      c.width = width;
      c.height = height;
    }
    ctx.imageSmoothingEnabled = false;
    ctx.clearRect(0, 0, width, height);
    ctx.drawImage(img, 0, 0);
    setDim({ w: width, h: height });
    setRevision((r) => r + 1);
  }, []);

  const undo = async () => {
    const prev = undoStack.current.pop();
    if (!prev) { setCanUndo(false); return; }
    redoStack.current.push(mainRef.current?.toDataURL() ?? "");
    await applyImage(prev);
    setCanUndo(undoStack.current.length > 0);
    setCanRedo(true);
  };

  const redo = async () => {
    const next = redoStack.current.pop();
    if (!next) { setCanRedo(false); return; }
    undoStack.current.push(mainRef.current?.toDataURL() ?? "");
    await applyImage(next);
    setCanRedo(redoStack.current.length > 0);
    setCanUndo(true);
  };

  const open = async () => {
    setErr("");
    const r = await SkinService.Open();
    if (!r.ok) {
      if (r.error && r.error !== "已取消") setErr(r.error);
      return;
    }
    const fixed = await normalizeLegacy(r.dataUrl);
    await applyImage(fixed, fixed === r.dataUrl ? r.width : 64, fixed === r.dataUrl ? r.height : 64);
    if (fixed !== r.dataUrl) setToast("旧版 64×32 皮肤已自动补齐为 64×64");
    else setToast("已载入");
    setPath(r.path);
    undoStack.current = [];
    redoStack.current = [];
    setCanUndo(false);
    setCanRedo(false);
  };

  const save = async (saveAs: boolean) => {
    const c = mainRef.current;
    if (!c) return;
    setErr("");
    const r = await SkinService.Save(c.toDataURL(), saveAs);
    if (r.ok) { setPath(r.path); setToast("已保存"); }
    else if (r.error && r.error !== "已取消") setErr(r.error);
  };

  const upload = async () => {
    const c = mainRef.current;
    if (!c) return;
    setErr("");
    try {
      const r = await SkinService.UploadToMojang(c.toDataURL(), model);
      if (r.ok) setToast(`已上传到 Mojang（${r.model} 模型）`);
      else setErr(r.error || "上传失败");
    } catch (e) {
      setErr(String(e));
    }
  };

  const clearAll = () => {
    pushUndo();
    mainCtx.current?.clearRect(0, 0, dim.w, dim.h);
    setRevision((r) => r + 1);
  };

  const mirrorAll = () => {
    pushUndo();
    const c = mainRef.current, ctx = mainCtx.current;
    if (!c || !ctx) return;
    const tmp = document.createElement("canvas");
    tmp.width = dim.w; tmp.height = dim.h;
    tmp.getContext("2d")?.drawImage(c, 0, 0);
    ctx.clearRect(0, 0, dim.w, dim.h);
    ctx.save();
    ctx.translate(dim.w, 0);
    ctx.scale(-1, 1);
    ctx.drawImage(tmp, 0, 0);
    ctx.restore();
    setRevision((r) => r + 1);
  };

  const selectedLayerId = LAYER_INFO.find((l) => l.id === editingBox.layerId)?.label ?? "本体";

  return (
    <div>
      <PageHead
        title="皮肤编辑器"
        note="支持 Steve / Alex 双模型、第二层立体皮肤、高清贴图与直接在 3D 小人上落笔。可导出 PNG，也可一键上传到 Mojang 正版账号。"
      />

      <div className="skin-editor">
        {/* 左侧：模型、部位、工具 */}
        <Card title="模型与部位" className="skin-panel">
          <div className="section-head">手臂模型</div>
          <div className="skin-tools" style={{ gridTemplateColumns: "1fr" }}>
            {MODEL_OPTIONS.map((o) => (
              <button
                key={o.value}
                className={"skin-part" + (model === o.value ? " on" : "")}
                onClick={() => setModel(o.value)}
              >
                {o.label}
              </button>
            ))}
          </div>

          <div className="section-head" style={{ marginTop: 12 }}>3D 预览</div>
          <div className="skin-tools" style={{ gridTemplateColumns: "1fr 1fr" }}>
            {PREVIEW_OPTIONS.map((o) => (
              <button
                key={o.value}
                className={"skin-part" + (preview === o.value ? " on" : "")}
                onClick={() => setPreview(o.value)}
              >
                {o.label}
              </button>
            ))}
          </div>

          <div className="section-head" style={{ marginTop: 12 }}>部位 / 图层</div>
          <div className="skin-parts">
            {PART_INFO.map((p, i) => (
              <button
                key={i}
                className={"skin-part" + (kind === p.kind && layer === p.layer ? " on" : "")}
                onClick={() => { setKind(p.kind); setLayer(p.layer); }}
              >
                {p.label}
              </button>
            ))}
          </div>

          <div className="section-head" style={{ marginTop: 12 }}>面</div>
          <div className="skin-brush">
            {FACES.map((f) => (
              <button
                key={f.id}
                className={"seg-btn" + (face === f.id ? " on" : "")}
                onClick={() => setFace(f.id)}
              >
                {f.label}
              </button>
            ))}
          </div>
          <div className="hint small" style={{ marginTop: 6 }}>
            当前：{selectedLayerId} · {uv[2]} × {uv[3]} 像素
          </div>

          <div className="section-head" style={{ marginTop: 12 }}>叠加层</div>
          <div className="skin-layers">
            {LAYER_INFO.map((l) => (
              <label className="check" key={l.id}>
                <input
                  type="checkbox"
                  checked={!hidden[l.id]}
                  onChange={(e) => setHidden((h) => ({ ...h, [l.id]: !e.target.checked }))}
                />
                {l.label}
              </label>
            ))}
          </div>

          <div className="section-head" style={{ marginTop: 12 }}>工具</div>
          <div className="skin-tools">
            {(["pen", "eraser", "fill", "pick"] as const).map((t) => (
              <button
                key={t}
                className={"btn sm" + (tool === t ? " primary" : "")}
                onClick={() => setTool(t)}
              >
                {t === "pen" ? "画笔" : t === "eraser" ? "橡皮" : t === "fill" ? "填充" : "吸色"}
              </button>
            ))}
          </div>

          <div className="section-head" style={{ marginTop: 12 }}>笔刷</div>
          <div className="skin-brush">
            {[1, 2, 3, 4].map((n) => (
              <button key={n} className={"seg-btn" + (brush === n ? " on" : "")} onClick={() => setBrush(n)}>
                {n} px
              </button>
            ))}
          </div>

          <label className="check" style={{ marginTop: 10 }}>
            <input type="checkbox" checked={showGrid} onChange={(e) => setShowGrid(e.target.checked)} />
            像素网格
          </label>
        </Card>

        {/* 中间：3D + 2D + 文件 */}
        <div className="skin-center">
          <Card
            title="3D 预览 · 可直接落笔"
            extra={
              <div className="row gap6">
                <button className="btn sm" onClick={undo} disabled={!canUndo}>撤销</button>
                <button className="btn sm" onClick={redo} disabled={!canRedo}>重做</button>
                <button className="btn sm" onClick={mirrorAll}>镜像</button>
                <button className="btn sm" onClick={clearAll}>清空</button>
              </div>
            }
          >
            <div className="skin-model-row">
              <canvas
                ref={modelRef}
                className="skin-model"
                width={190}
                height={210}
                onPointerDown={onModelDown}
                onPointerMove={onModelMove}
                onPointerUp={endModel}
                onPointerCancel={endModel}
              />
              <div className="skin-2d">
                <canvas
                  ref={viewRef}
                  className="skin-view"
                  width={uv[2] * zoom}
                  height={uv[3] * zoom}
                  onPointerDown={onViewDown}
                  onPointerMove={onViewMove}
                  onPointerUp={endView}
                  onPointerCancel={endView}
                  onContextMenu={(e) => e.preventDefault()}
                />
                <div className="hint small">当前：{selectedLayerId} · {uv[2]} × {uv[3]} 像素</div>
              </div>
            </div>
            <div className="hint small" style={{ marginTop: 8 }}>
              在 3D 小人上直接画；点空白处拖动旋转视角。高清贴图会按比例预览。
            </div>
          </Card>

          <Card title="文件与上传">
            <div className="row gap8" style={{ flexWrap: "wrap" }}>
              <button className="btn primary" onClick={() => save(false)}>保存</button>
              <button className="btn" onClick={() => save(true)}>另存为</button>
              <button className="btn" onClick={open}>打开 PNG</button>
              <button className="btn" onClick={upload} title="上传到当前微软账号的 Mojang 皮肤">上传 Mojang</button>
            </div>
            <div className="hint small" style={{ marginTop: 8 }}>
              {path ? `当前文件：${path}` : "还没有关联文件，保存时会让你选位置"}
            </div>
            {err && <div className="note red" style={{ marginTop: 8 }}>{err}</div>}
          </Card>
        </div>

        {/* 右侧：颜色 */}
        <Card title="颜色" className="skin-panel">
          <div className="row gap8">
            <label className="swatch" style={{ background: color }} title="选择颜色">
              <input type="color" value={color} onChange={(e) => { setColor(e.target.value.toUpperCase()); setTool("pen"); }} />
            </label>
            <input
              className="input"
              style={{ width: 110, flex: "0 0 110px" }}
              value={color}
              spellCheck={false}
              onChange={(e) => setColor(e.target.value.toUpperCase())}
            />
          </div>
          <div className="palette" style={{ marginTop: 12 }}>
            {QUICK.map((hex) => (
              <button
                key={hex}
                className={"palette-cell" + (color.toUpperCase() === hex ? " on" : "")}
                style={{ background: hex }}
                title={hex}
                onClick={() => { setColor(hex); setTool("pen"); }}
              />
            ))}
          </div>
          <div className="section-head" style={{ marginTop: 14 }}>提示</div>
          <ul className="skin-tips">
            <li>3D 小人上直接落笔</li>
            <li>空白处拖动：旋转视角</li>
            <li>Steve / Alex 随时切换</li>
            <li>上传需微软账号登录</li>
          </ul>
          {toast && <div className="hint small ok" style={{ marginTop: 8 }}>{toast}</div>}
        </Card>
      </div>

      <canvas ref={mainRef} style={{ display: "none" }} />
    </div>
  );
}
