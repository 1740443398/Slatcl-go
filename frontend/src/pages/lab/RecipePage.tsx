import { useEffect, useState } from "react";
import { LabService } from "../../../bindings/slatcl-go";
import { Card, CopyButton, Field, OutputBox, PageHead, Segmented } from "./shared";

const KINDS = [
  { value: 0, label: "工作台（有序）" },
  { value: 1, label: "工作台（无序）" },
  { value: 2, label: "熔炉" },
  { value: 3, label: "切石机" },
];

interface RecipeView {
  ok: boolean;
  error?: string;
  json: string;
  suggestName: string;
}

const emptyCells = () => ["", "", "", "", "", "", "", "", ""];

// 默认铺一份钻石镐的摆法，进页面就能看到成品 JSON，不必先点「填入示例」
const sampleCells = () => [
  "minecraft:iron_ingot", "minecraft:iron_ingot", "minecraft:iron_ingot",
  "", "minecraft:stick", "",
  "", "minecraft:stick", "",
];

export default function RecipePage() {
  const [kind, setKind] = useState(0);
  const [cells, setCells] = useState<string[]>(sampleCells);
  const [output, setOutput] = useState("minecraft:iron_pickaxe");
  const [count, setCount] = useState("1");
  const [exp, setExp] = useState("0.1");
  const [cookTime, setCookTime] = useState("200");
  const [res, setRes] = useState<RecipeView | null>(null);

  // 只有熔炉需要经验与烧制时间；切换类型时也顺手清空不适用的材料格
  const onlyFirstCell = kind >= 2;

  useEffect(() => {
    let dead = false;
    LabService.Recipe({
      kind,
      cells,
      output,
      count: Number(count) || 1,
      exp: Number(exp) || 0,
      cookTime: Number(cookTime) || 200,
    })
      .then((r) => {
        if (!dead) setRes(r as unknown as RecipeView);
      })
      .catch((e) => {
        if (!dead) setRes({ ok: false, error: "生成失败：" + String(e), json: "", suggestName: "" });
      });
    return () => {
      dead = true;
    };
  }, [kind, cells, output, count, exp, cookTime]);

  const setCell = (i: number, v: string) => {
    const next = cells.slice();
    next[i] = v;
    setCells(next);
  };

  const fillSample = async () => {
    const s = await LabService.RecipeSample(kind);
    setCells(s.cells ?? emptyCells());
    setOutput(s.output);
  };

  const json = res?.ok ? res.json : "";

  return (
    <>
      <PageHead
        title="配方生成器"
        note="摆好材料、填上产物，直接生成数据包配方。文件放进 data/<命名空间>/recipe/ 目录即可生效。"
      />

      <Card title="配方设置">
        <Field label="配方类型">
          <Segmented value={kind} options={KINDS} onChange={setKind} />
        </Field>

        <Field label="产物物品">
          <input
            className="input"
            style={{ maxWidth: 320 }}
            value={output}
            placeholder="例如 minecraft:diamond_sword"
            spellCheck={false}
            onChange={(e) => setOutput(e.target.value)}
          />
        </Field>

        <Field label="产物数量">
          <input
            className="input"
            style={{ width: 90, flex: "0 0 90px" }}
            value={count}
            placeholder="1"
            spellCheck={false}
            onChange={(e) => setCount(e.target.value)}
          />
          <span className="hint small">留空按 1 处理</span>
        </Field>

        {kind === 2 && (
          <Field label="烧制参数">
            <input
              className="input"
              style={{ width: 90, flex: "0 0 90px" }}
              value={exp}
              spellCheck={false}
              onChange={(e) => setExp(e.target.value)}
            />
            <span className="hint small">经验</span>
            <input
              className="input"
              style={{ width: 100, flex: "0 0 100px" }}
              value={cookTime}
              spellCheck={false}
              onChange={(e) => setCookTime(e.target.value)}
            />
            <span className="hint small">烧制时间（刻，默认 200）</span>
          </Field>
        )}

        <Field label="材料摆放">
          <div className="craft-grid">
            {cells.map((c, i) => (
              <input
                key={i}
                className="input"
                value={c}
                disabled={onlyFirstCell && i !== 0}
                placeholder={onlyFirstCell && i !== 0 ? "—" : "空"}
                title={
                  onlyFirstCell && i !== 0
                    ? "熔炉与切石机只使用左上角一格"
                    : c || "留空表示这一格不放材料"
                }
                spellCheck={false}
                onChange={(e) => setCell(i, e.target.value)}
              />
            ))}
          </div>
        </Field>

        <div className="row wrap" style={{ marginTop: 4 }}>
          <button className="btn primary" onClick={fillSample}>
            填入示例
          </button>
          <button
            className="btn"
            onClick={() => {
              setCells(emptyCells());
              setOutput("");
            }}
          >
            清空
          </button>
          <span className="hint small">
            {onlyFirstCell ? "熔炉 / 切石机只读左上角一格" : "3×3 工作台，空格留空即可"}
          </span>
        </div>
      </Card>

      <Card title="生成结果">
        {res && !res.ok && (
          <div className="note red" style={{ marginBottom: 10 }}>
            {res.error}
          </div>
        )}
        <OutputBox text={json} height={260} />
        <div className="row wrap" style={{ marginTop: 10 }}>
          <CopyButton text={json} label="复制 JSON" />
          <span className="hint small">
            {res?.ok && res.suggestName
              ? `建议保存为 ${res.suggestName}.json，放进数据包的 data/<命名空间>/recipe/ 目录。`
              : "填好产物与材料后这里会生成 JSON"}
          </span>
        </div>
      </Card>
    </>
  );
}
