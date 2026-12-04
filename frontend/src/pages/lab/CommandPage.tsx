import { useEffect, useMemo, useState } from "react";
import { LabService } from "../../../bindings/slatcl-go";
import type { CommandKind, NBTSnippet } from "../../../bindings/slatcl-go/internal/lab/models";
import { Card, CopyButton, Field, OutputBox, PageHead, useDebounced } from "./shared";

interface CommandView {
  ok: boolean;
  error?: string;
  command: string;
}

export default function CommandPage({
  kinds,
  snippets,
}: {
  kinds: CommandKind[];
  snippets: NBTSnippet[];
}) {
  const [kind, setKind] = useState(0);
  const [args, setArgs] = useState<string[]>([]);
  const [nbt, setNbt] = useState("");
  const [res, setRes] = useState<CommandView | null>(null);

  // 切换命令类型时，把参数重置成该类型的默认值
  useEffect(() => {
    const params = kinds[kind]?.params ?? [];
    setArgs(params.map((p) => p.default));
  }, [kind, kinds]);

  const dArgs = useDebounced(args, 80);
  const dNbt = useDebounced(nbt, 80);

  useEffect(() => {
    let dead = false;
    LabService.Command({ kind, args: dArgs, nbt: dNbt })
      .then((r) => {
        if (!dead) setRes(r as unknown as CommandView);
      })
      .catch((e) => {
        if (!dead) setRes({ ok: false, error: "生成失败：" + String(e), command: "" });
      });
    return () => {
      dead = true;
    };
  }, [kind, dArgs, dNbt]);

  const params = useMemo(() => kinds[kind]?.params ?? [], [kinds, kind]);
  const command = res?.ok ? res.command : "";

  return (
    <>
      <PageHead
        title="命令生成器"
        note="不用记语法：选命令、填参数，自动拼出完整命令。NBT 片段可以一键插入，省去手写大括号。"
      />

      <Card title="命令设置">
        <Field label="命令类型">
          <select
            className="input"
            style={{ maxWidth: 260 }}
            value={kind}
            onChange={(e) => setKind(Number(e.target.value))}
          >
            {kinds.map((k, i) => (
              <option key={k.name} value={i}>
                {k.name}
              </option>
            ))}
          </select>
          <span className="hint small">{kinds[kind]?.hint}</span>
        </Field>

        {params.map((p, i) => (
          <Field key={kind + "-" + p.label} label={p.label}>
            <input
              className="input"
              style={{ maxWidth: 320 }}
              value={args[i] ?? ""}
              placeholder={p.placeholder}
              spellCheck={false}
              onChange={(e) => {
                const next = args.slice();
                next[i] = e.target.value;
                setArgs(next);
              }}
            />
          </Field>
        ))}

        <Field label="NBT 附加">
          <input
            className="input"
            value={nbt}
            placeholder="可选，点下方快捷片段一键插入"
            spellCheck={false}
            onChange={(e) => setNbt(e.target.value)}
          />
        </Field>

        <Field label="快捷片段">
          {snippets.map((s) => (
            <button key={s.name} className="btn sm" onClick={() => setNbt(s.snippet)}>
              {s.name}
            </button>
          ))}
          <button className="btn sm" onClick={() => setNbt("")} disabled={!nbt}>
            清除
          </button>
        </Field>
      </Card>

      <Card title="生成结果">
        {res && !res.ok && (
          <div className="note red" style={{ marginBottom: 10 }}>
            {res.error}
          </div>
        )}
        <OutputBox text={command} height={90} />
        <div className="row wrap" style={{ marginTop: 10 }}>
          <CopyButton text={command} label="复制命令" />
          <span className="hint small">
            {command
              ? `共 ${command.length} 个字符。在游戏里按 T 打开聊天框粘贴即可执行；权限不足时请用管理员执行。`
              : "参数填齐后这里会出现命令"}
          </span>
        </div>
      </Card>
    </>
  );
}
