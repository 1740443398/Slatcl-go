import { useEffect, useState } from "react";
import { LabService } from "../../../bindings/slatcl-go";
import {
  Card,
  ColorPicker,
  CopyButton,
  Field,
  OutputBox,
  PageHead,
  Segmented,
  useDebounced,
} from "./shared";

/** 常用配色，一键套用。 */
const PRESETS: { name: string; from: string; to: string }[] = [
  { name: "红 → 蓝", from: "#FF6B6B", to: "#4D96FF" },
  { name: "金 → 紫", from: "#FFD93D", to: "#9B5DE5" },
  { name: "青 → 绿", from: "#00F5D4", to: "#00BB8F" },
  { name: "橙 → 粉", from: "#FF9F1C", to: "#FF4D9D" },
];

const FORMATS = [
  { value: 0, label: "§ 颜色码" },
  { value: 1, label: "& 颜色码" },
  { value: 2, label: "tellraw" },
  { value: 3, label: "title" },
  { value: 4, label: "纯文本" },
];

interface GradientView {
  ok: boolean;
  error?: string;
  output: string;
  chars: number;
  length: number;
  preview: { text: string; color: string }[];
}

export default function GradientPage() {
  const [text, setText] = useState("SLATCL 启动器");
  const [start, setStart] = useState("#FF6B6B");
  const [end, setEnd] = useState("#4D96FF");
  const [loopBack, setLoopBack] = useState(false);
  const [rgb, setRgb] = useState(true);
  const [format, setFormat] = useState(0);
  const [res, setRes] = useState<GradientView | null>(null);

  const dText = useDebounced(text, 90);
  const dStart = useDebounced(start, 90);
  const dEnd = useDebounced(end, 90);

  useEffect(() => {
    let dead = false;
    LabService.Gradient({
      text: dText,
      startHex: dStart,
      endHex: dEnd,
      loopBack,
      rgb,
      format,
    })
      .then((r) => {
        if (!dead) setRes(r as unknown as GradientView);
      })
      .catch((e) => {
        if (!dead) {
          setRes({
            ok: false,
            error: "生成失败：" + String(e),
            output: "",
            chars: 0,
            length: 0,
            preview: [],
          });
        }
      });
    return () => {
      dead = true;
    };
  }, [dText, dStart, dEnd, loopBack, rgb, format]);

  const output = res?.ok ? res.output : "";

  return (
    <>
      <PageHead
        title="渐变字生成器"
        note="输入一段文字，程序会在两个颜色之间逐字插值。生成结果可直接粘进告示牌、书、tellraw 或计分板。"
      />

      <Card title="文字与配色">
        <Field label="文字内容">
          <input
            className="input"
            value={text}
            placeholder="要渐变的文字，例如：欢迎来到服务器"
            onChange={(e) => setText(e.target.value)}
          />
        </Field>

        <Field label="起止颜色" nowrap>
          <ColorPicker value={start} onChange={setStart} />
          <span className="arrow">→</span>
          <ColorPicker value={end} onChange={setEnd} />
        </Field>

        <Field label="常用配色">
          {PRESETS.map((p) => (
            <button
              key={p.name}
              className="btn sm"
              onClick={() => {
                setStart(p.from);
                setEnd(p.to);
              }}
            >
              {p.name}
            </button>
          ))}
        </Field>

        <Field label="颜色模式">
          <Segmented
            value={rgb ? 0 : 1}
            options={[
              { value: 0, label: "RGB 精确（1.16+）" },
              { value: 1, label: "16 色吸附（旧版兼容）" },
            ]}
            onChange={(v) => setRgb(v === 0)}
          />
        </Field>

        <Field label="输出格式">
          <Segmented value={format} options={FORMATS} onChange={setFormat} />
        </Field>

        <Field label="附加选项">
          <label className="check">
            <input
              type="checkbox"
              checked={loopBack}
              onChange={(e) => setLoopBack(e.target.checked)}
            />
            首尾循环（两端同色，中间过渡）
          </label>
        </Field>
      </Card>

      <Card title="效果预览">
        <div className="preview-strip">
          {res && res.preview.length > 0 ? (
            res.preview.map((s, i) => (
              <span key={i} style={{ color: s.color }}>
                {s.text === " " ? "\u00a0" : s.text}
              </span>
            ))
          ) : (
            <span style={{ color: "#8c8c8c" }}>（先输入文字）</span>
          )}
        </div>
        <div className="hint small" style={{ marginTop: 8 }}>
          预览用真实颜色渲染，方便在粘进游戏前先确认过渡是否顺眼。
        </div>
      </Card>

      <Card title="生成结果">
        {res && !res.ok && <div className="note red" style={{ marginBottom: 10 }}>{res.error}</div>}
        <OutputBox text={output} height={150} />
        <div className="row wrap" style={{ marginTop: 10 }}>
          <CopyButton text={output} label="复制结果" />
          <button className="btn" onClick={() => setText("")} disabled={!text}>
            清空
          </button>
          <span className="hint small">
            {res && res.ok
              ? `共 ${res.chars} 个字符，输出 ${res.length} 个字符`
              : "先在上方输入文字"}
          </span>
        </div>
      </Card>
    </>
  );
}
