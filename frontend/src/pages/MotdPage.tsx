import { useState } from "react";
import { MotdService } from "../../bindings/slatcl-go";
import { Btn, Card, Empty, Ico, Segmented, Spinner } from "../ui";

interface Span {
  text: string;
  color?: string;
  bold?: boolean;
  italic?: boolean;
  underline?: boolean;
  strike?: boolean;
}

interface Player {
  name: string;
  uuid: string;
}

interface DnsRecord {
  type: string;
  name: string;
  data: string;
}

interface Result {
  success: boolean;
  error?: string;
  input: string;
  kind: string;
  host: string;
  ip?: string;
  port: number;
  srvUsed?: boolean;
  records?: DnsRecord[];
  version?: string;
  protocol?: string;
  online?: number;
  max?: number;
  sample?: Player[];
  sampleCut?: boolean;
  latencyMs: number;
  favicon?: string;
  motdSpans?: Span[];
}

type Kind = "auto" | "java" | "bedrock";

function latencyClass(ms: number): string {
  if (ms < 80) return "good";
  if (ms < 200) return "mid";
  return "bad";
}

function Spans({ spans }: { spans?: Span[] }) {
  if (!spans || spans.length === 0) {
    return (
      <div className="motd-block" style={{ color: "#8b8b8b" }}>
        （服务器没有返回 MOTD）
      </div>
    );
  }
  return (
    <div className="motd-block">
      {spans.map((s, i) => (
        <span
          key={i}
          style={{
            color: s.color || "#ffffff",
            fontWeight: s.bold ? 700 : 400,
            fontStyle: s.italic ? "italic" : "normal",
            textDecoration:
              [s.underline && "underline", s.strike && "line-through"].filter(Boolean).join(" ") ||
              "none",
          }}
        >
          {s.text}
        </span>
      ))}
    </div>
  );
}

export default function MotdPage() {
  const [input, setInput] = useState("mc.hypixel.net");
  const [kind, setKind] = useState<Kind>("auto");
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<Result | null>(null);

  const doQuery = async (addr?: string, k?: Kind) => {
    const host = (addr ?? input).trim();
    const mode = k ?? kind;
    if (busy || !host) return;
    if (addr) setInput(addr);
    if (k) setKind(k);
    setBusy(true);
    setResult(null);
    try {
      const r = await MotdService.Query(host, mode);
      setResult(r as unknown as Result);
    } catch (e) {
      setResult({
        success: false,
        error: "调用失败：" + String(e),
        input: host,
        kind: mode,
        host: "",
        port: 0,
        latencyMs: -1,
      } as Result);
    } finally {
      setBusy(false);
    }
  };

  const pct =
    result && (result.max ?? 0) > 0
      ? Math.min(100, ((result.online ?? 0) / (result.max ?? 1)) * 100)
      : 0;

  return (
    <>
      <Card
        title="服务器查询"
        extra={
          <>
            <Btn small onClick={() => doQuery("mc.hypixel.net", "auto")} disabled={busy}>
              Java 示例
            </Btn>
            <Btn small onClick={() => doQuery("beecost.top:19132", "bedrock")} disabled={busy}>
              基岩示例
            </Btn>
          </>
        }
      >
        <div className="row gap8">
          <input
            className="input grow"
            value={input}
            spellCheck={false}
            placeholder="服务器地址，例如 mc.hypixel.net 或 play.example.com:25565"
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && doQuery()}
          />
          <Segmented
            value={kind}
            onChange={setKind}
            items={[
              { value: "auto", label: "自动" },
              { value: "java", label: "Java" },
              { value: "bedrock", label: "基岩" },
            ]}
          />
          <Btn
            variant="primary"
            onClick={() => doQuery()}
            disabled={busy || !input.trim()}
            icon={busy ? <Spinner small /> : <Ico name="search" />}
          >
            {busy ? "查询中" : "查询"}
          </Btn>
        </div>
        <div className="hint small" style={{ marginTop: 8 }}>
          依次查 SRV → A / AAAA / CNAME / TXT，再连测 Java 与基岩两种协议。
        </div>
      </Card>

      {result && !result.success && (
        <div className="note red" style={{ marginTop: 14 }}>{result.error || "查询失败"}</div>
      )}

      {result && result.success && (
        <>
          <Card title="服务器信息" className="motd-card">
            <div className="row" style={{ alignItems: "flex-start" }}>
              {result.favicon && (
                <img
                  src={result.favicon}
                  alt="服务器图标"
                  style={{
                    width: 52,
                    height: 52,
                    borderRadius: 6,
                    imageRendering: "pixelated",
                    flex: "0 0 52px",
                  }}
                />
              )}
              <div className="grow">
                <div style={{ fontSize: 14, fontWeight: 700, wordBreak: "break-all" }}>
                  {result.host}
                  {result.ip && result.ip !== result.host ? ` (${result.ip})` : ""}:{result.port}
                </div>
                <div className="row wrap" style={{ gap: 6, marginTop: 6 }}>
                  <span className="badge">{result.kind === "bedrock" ? "基岩版" : "Java 版"}</span>
                  {result.srvUsed && <span className="badge">SRV 解析</span>}
                  {result.version && <span className="badge gray">{result.version}</span>}
                  {result.protocol && <span className="badge gray">协议 {result.protocol}</span>}
                </div>
              </div>
              <div style={{ textAlign: "right", flex: "0 0 auto" }}>
                <div className={"latency " + latencyClass(result.latencyMs)}>
                  {result.latencyMs}
                  <span style={{ fontSize: 13, fontWeight: 400 }}> ms</span>
                </div>
                <div className="hint small">网络延迟</div>
              </div>
            </div>

            <div style={{ marginTop: 14 }}>
              <Spans spans={result.motdSpans} />
            </div>

            {typeof result.online === "number" && (
              <div style={{ marginTop: 14 }}>
                <div className="row" style={{ justifyContent: "space-between" }}>
                  <span className="hint">在线人数</span>
                  <span style={{ fontWeight: 700 }}>
                    {result.online} / {result.max}
                  </span>
                </div>
                <div className="players-bar" style={{ marginTop: 6 }}>
                  <div style={{ width: pct + "%" }} />
                </div>
              </div>
            )}

            {result.sample && result.sample.length > 0 && (
              <div style={{ marginTop: 14 }}>
                <div className="hint" style={{ marginBottom: 8 }}>
                  在线玩家{result.sampleCut ? "（仅显示前 60 位）" : ""}
                </div>
                <div>
                  {result.sample.slice(0, 60).map((p, i) => (
                    <span className="chip" key={i} title={p.name}>
                      {p.name}
                    </span>
                  ))}
                </div>
              </div>
            )}
          </Card>

          {result.records && result.records.length > 0 && (
            <Card title={`DNS 记录 · ${result.records.length} 条`} flush>
              <div className="tbl-wrap">
                <table className="tbl">
                  <thead>
                    <tr>
                      <th style={{ width: 72 }}>类型</th>
                      <th>记录名</th>
                      <th>数据</th>
                    </tr>
                  </thead>
                  <tbody>
                    {result.records.map((r, i) => (
                      <tr key={i}>
                        <td>
                          <span className="badge gray">{r.type}</span>
                        </td>
                        <td className="mono">{r.name}</td>
                        <td className="mono">{r.data}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Card>
          )}
        </>
      )}

      {!result && !busy && (
        <Card flush>
          <Empty
            title="输入服务器地址开始查询"
            desc="支持 Java 版与基岩版；域名会自动走 SRV 记录，不用自己加端口。"
          />
        </Card>
      )}
    </>
  );
}
