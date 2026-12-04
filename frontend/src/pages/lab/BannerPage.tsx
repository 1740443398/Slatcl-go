import { useEffect, useRef, useState } from "react";
import { LabService } from "../../../bindings/slatcl-go";
import type { BannerPattern, Dye } from "../../../bindings/slatcl-go/internal/lab/models";
import { Card, CopyButton, Field, OutputBox, PageHead, Segmented } from "./shared";

interface Layer {
  pattern: string;
  color: number;
}

interface BannerView {
  ok: boolean;
  error?: string;
  command: string;
  grid: string[];
}

/** 把 20×40 的染料序号表画成 160×320 的像素图。 */
function BannerCanvas({ grid, dyes }: { grid: string[]; dyes: string[] }) {
  const ref = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const cv = ref.current;
    if (!cv) return;
    const ctx = cv.getContext("2d");
    if (!ctx) return;
    const cell = 8;
    ctx.clearRect(0, 0, cv.width, cv.height);
    for (let y = 0; y < grid.length; y++) {
      const row = grid[y];
      for (let x = 0; x < row.length; x++) {
        // 网格里的字符就是染料序号，取不到时退回底色
        const idx = parseInt(row[x], 16);
        ctx.fillStyle = dyes[idx] ?? "#ffffff";
        ctx.fillRect(x * cell, y * cell, cell, cell);
      }
    }
  }, [grid, dyes]);

  return <canvas ref={ref} className="banner-canvas" width={160} height={320} />;
}

export default function BannerPage({
  dyes,
  patterns,
  maxLayers,
}: {
  dyes: Dye[];
  patterns: BannerPattern[];
  maxLayers: number;
}) {
  const [base, setBase] = useState(0);
  const [pattern, setPattern] = useState(patterns[0]?.id ?? "stripe_bottom");
  const [color, setColor] = useState(14);
  const [layers, setLayers] = useState<Layer[]>([]);
  const [form, setForm] = useState(0);
  const [res, setRes] = useState<BannerView | null>(null);

  useEffect(() => {
    let dead = false;
    LabService.Banner({ base, layers, form })
      .then((r) => {
        if (!dead) setRes(r as unknown as BannerView);
      })
      .catch((e) => {
        if (!dead) setRes({ ok: false, error: "生成失败：" + String(e), command: "", grid: [] });
      });
    return () => {
      dead = true;
    };
  }, [base, layers, form]);

  const full = layers.length >= maxLayers;

  const add = () => {
    if (full) return;
    setLayers([...layers, { pattern, color }]);
  };

  const dyeName = (i: number) => dyes[i]?.name ?? "未知";
  const patternName = (id: string) => patterns.find((p) => p.id === id)?.name ?? id;

  const command = res?.ok ? res.command : "";

  return (
    <>
      <PageHead
        title="旗帜设计器"
        note="选底色、叠图案，最多 6 层。右侧是像素示意，游戏内以实际渲染为准；下方命令可直接在游戏里执行。"
      />

      <div className="split">
        <div className="split-main stack">
          <Card title="图案层">
            <Field label="底色">
              <select
                className="input"
                style={{ maxWidth: 220 }}
                value={base}
                onChange={(e) => setBase(Number(e.target.value))}
              >
                {dyes.map((d, i) => (
                  <option key={d.hex} value={i}>
                    {d.name}
                  </option>
                ))}
              </select>
              <span className="swatch static" style={{ background: dyes[base]?.hex }} />
            </Field>

            <Field label="图案">
              <select
                className="input"
                style={{ maxWidth: 220 }}
                value={pattern}
                onChange={(e) => setPattern(e.target.value)}
              >
                {patterns.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </Field>

            <Field label="图案颜色">
              <select
                className="input"
                style={{ maxWidth: 220 }}
                value={color}
                onChange={(e) => setColor(Number(e.target.value))}
              >
                {dyes.map((d, i) => (
                  <option key={d.hex} value={i}>
                    {d.name}
                  </option>
                ))}
              </select>
              <span className="swatch static" style={{ background: dyes[color]?.hex }} />
            </Field>

            <div className="row wrap">
              <button className="btn primary" onClick={add} disabled={full}>
                添加这一层
              </button>
              <button
                className="btn"
                onClick={() => setLayers(layers.slice(0, -1))}
                disabled={layers.length === 0}
              >
                撤销最后一层
              </button>
              <button className="btn" onClick={() => setLayers([])} disabled={layers.length === 0}>
                清空图案
              </button>
              <span className="hint small">
                {layers.length} / {maxLayers} 层
              </span>
            </div>
          </Card>

          <Card title="图层顺序（从下往上）">
            {layers.length === 0 ? (
              <div className="hint small">还没有图案层，只有底色 {dyeName(base)}。</div>
            ) : (
              <div className="layer-list">
                {layers.map((l, i) => (
                  <div className="layer-row" key={i}>
                    <span className="layer-idx">{i + 1}</span>
                    <span className="swatch static sm" style={{ background: dyes[l.color]?.hex }} />
                    <span className="layer-name">{patternName(l.pattern)}</span>
                    <span className="hint small">{dyeName(l.color)}</span>
                    <span className="grow" />
                    <button
                      className="btn sm"
                      title="删除这一层"
                      onClick={() => setLayers(layers.filter((_, j) => j !== i))}
                    >
                      删除
                    </button>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>

        <div className="split-side">
          <div className="banner-frame">
            <BannerCanvas grid={res?.grid ?? []} dyes={dyes.map((d) => d.hex)} />
          </div>
          <div className="hint small" style={{ textAlign: "center", marginTop: 6 }}>
            像素示意
          </div>
        </div>
      </div>

      <Card title="生成命令">
        <Field label="命令形式">
          <Segmented
            value={form}
            options={[
              { value: 0, label: "give 命令" },
              { value: 1, label: "setblock 命令" },
            ]}
            onChange={setForm}
          />
        </Field>
        {res && !res.ok && (
          <div className="note red" style={{ marginBottom: 10 }}>
            {res.error}
          </div>
        )}
        <OutputBox text={command} height={76} />
        <div className="row wrap" style={{ marginTop: 10 }}>
          <CopyButton text={command} label="复制命令" />
          <span className="hint small">give 给到最近的玩家，setblock 放在脚下。</span>
        </div>
      </Card>
    </>
  );
}
