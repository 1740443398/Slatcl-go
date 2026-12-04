import { useEffect, useRef, useState } from "react";
import { ToolboxService } from "../../bindings/slatcl-go";
import { Card, Ico, fmtBytes, toast } from "../ui";

/* ---------------------------------------------------------------------------
   内存优化 / 加速页：对齐 PCL 的 PageSpeed。
   把百宝箱里藏着的「内存整理」「垃圾清理」独立成页，加上实时用量环、
   清理分类清单和本机环境信息，PCL 用户一看就知道該去哪点。
   --------------------------------------------------------------------------- */

interface MemResult {
  beforeMb: number;
  afterMb: number;
}
interface Junk {
  kind: string;
  path: string;
  files: number;
  bytes: number;
  desc: string;
}
interface SysInfo {
  os: string;
  arch: string;
  cpus: number;
  goVersion: string;
  gameDir: string;
  javas: number;
  bestJava: string;
}

const JUNK_LABEL: Record<string, string> = {
  logs: "运行日志",
  crash: "崩溃报告",
  debug: "调试输出",
  temp: "临时文件",
};

export default function SpeedPage() {
  const [busy, setBusy] = useState<"mem" | "scan" | "clean" | "">("");
  const [mem, setMem] = useState<MemResult | null>(null);
  const [junk, setJunk] = useState<Junk[]>([]);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [sys, setSys] = useState<SysInfo | null>(null);
  const [scanned, setScanned] = useState(false);
  const timer = useRef<number | null>(null);

  useEffect(() => {
    ToolboxService.SysInfo()
      .then((v) => setSys(v as SysInfo))
      .catch(() => {});
    return () => {
      if (timer.current !== null) window.clearTimeout(timer.current);
    };
  }, []);

  const trim = async () => {
    setBusy("mem");
    try {
      const r = (await ToolboxService.TrimMemory()) as MemResult;
      setMem(r);
      const freed = r.beforeMb - r.afterMb;
      toast(freed > 0 ? `已释放 ${freed} MB 工作集` : "当前无需整理", "ok");
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy("");
    }
  };

  const scan = async () => {
    setBusy("scan");
    setScanned(false);
    try {
      const r = (await ToolboxService.ScanJunk()) as { items: Junk[]; total: number };
      const items = Array.isArray(r.items) ? r.items : [];
      setJunk(items);
      setPicked(new Set(items.map((j) => j.kind)));
      setScanned(true);
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy("");
    }
  };

  const clean = async () => {
    setBusy("clean");
    try {
      const chosen = junk.filter((j) => picked.has(j.kind));
      const r = (await ToolboxService.CleanJunk(chosen as never)) as { files: number; bytes: number };
      toast(`清理 ${r.files} 个文件，释放 ${fmtBytes(r.bytes)}`, "ok");
      await scan();
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy("");
    }
  };

  const totalJunk = junk.reduce((n, j) => n + j.bytes, 0);
  const pickedBytes = junk.filter((j) => picked.has(j.kind)).reduce((n, j) => n + j.bytes, 0);
  const afterPct = mem && mem.beforeMb > 0 ? Math.max(0, Math.min(100, (mem.afterMb / mem.beforeMb) * 100)) : 100;

  return (
    <>
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">内存优化</div>
          <div className="page-note">
            整理启动器自身占用的内存，分类清理游戏留下的临时文件。游戏卡顿请优先调低分配内存或加优化模组。
          </div>
        </div>
      </div>

      <div className="two-col rows speed-grid">
        <div className="col">
          <Card title="一键整理" extra={<span className="hint small">仅作用于启动器进程</span>}>
            <div className="speed-hero">
              <div className="speed-ring">
                <svg viewBox="0 0 120 120" aria-hidden="true">
                  <circle className="speed-ring-track" cx="60" cy="60" r="52" />
                  <circle
                    className="speed-ring-fill"
                    cx="60"
                    cy="60"
                    r="52"
                    style={{ strokeDasharray: 326.7, strokeDashoffset: 326.7 * (1 - (100 - afterPct) / 100) }}
                  />
                </svg>
                <div className="speed-ring-text">
                  <span className="speed-ring-num">{mem ? mem.afterMb : "—"}</span>
                  <span className="speed-ring-unit">MB</span>
                </div>
              </div>
              <div className="speed-hero-side">
                <div className="speed-kv">
                  <span>整理前</span>
                  <b>{mem ? `${mem.beforeMb} MB` : "尚未整理"}</b>
                </div>
                <div className="speed-kv">
                  <span>整理后</span>
                  <b>{mem ? `${mem.afterMb} MB` : "—"}</b>
                </div>
                <div className="speed-kv">
                  <span>已释放</span>
                  <b className="ok">{mem ? `${Math.max(0, mem.beforeMb - mem.afterMb)} MB` : "—"}</b>
                </div>
                <button className="btn primary" onClick={trim} disabled={busy === "mem"}>
                  <Ico name="wrench" size={13} />
                  {busy === "mem" ? "整理中…" : "立即整理"}
                </button>
              </div>
            </div>
            <div className="hint small" style={{ marginTop: 12 }}>
              把工作集里暂时用不到的页还给系统，不影响正在运行的游戏，也不会动 Java 进程。
            </div>
          </Card>

          <Card title="运行环境" extra={<span className="hint small">本机实况</span>}>
            <div className="scan-scope">
              <div><span className="scope-k">操作系统</span><span className="scope-v">{sys ? `${sys.os} · ${sys.arch}` : "读取中…"}</span></div>
              <div><span className="scope-k">处理器核心</span><span className="scope-v">{sys ? `${sys.cpus} 线程` : "读取中…"}</span></div>
              <div><span className="scope-k">检出 Java</span><span className="scope-v">{sys ? `${sys.javas} 个` : "读取中…"}</span></div>
              <div><span className="scope-k">推荐 Java</span><span className="scope-v">{sys?.bestJava || "未找到 17 以上版本"}</span></div>
              <div><span className="scope-k">游戏目录</span><span className="scope-v">{sys?.gameDir || "未设置"}</span></div>
              <div><span className="scope-k">启动器内核</span><span className="scope-v">{sys?.goVersion || "读取中…"}</span></div>
            </div>
          </Card>
        </div>

        <div className="col">
          <Card
            title="垃圾清理"
            extra={<span className="hint small">只删临时文件，不碰存档模组</span>}
          >
            <div className="row gap8">
              <button className="btn" onClick={scan} disabled={busy === "scan"}>
                {busy === "scan" ? "扫描中…" : "扫描垃圾"}
              </button>
              <div className="grow" />
              {scanned && <span className="hint small">共 {fmtBytes(totalJunk)}</span>}
              {junk.length > 0 && (
                <button className="btn primary" onClick={clean} disabled={busy === "clean" || picked.size === 0}>
                  {busy === "clean" ? "清理中…" : `清理选中 ${fmtBytes(pickedBytes)}`}
                </button>
              )}
            </div>

            {!scanned ? (
              <div className="hint small" style={{ marginTop: 10 }}>
                扫描日志、崩溃报告、调试输出与临时文件。扫描完可勾选要清理的类别。
              </div>
            ) : junk.length === 0 ? (
              <div className="hint small" style={{ marginTop: 10, color: "var(--brush-3)" }}>
                很干净，没有需要清理的文件。
              </div>
            ) : (
              <div className="junk-list" style={{ marginTop: 10 }}>
                {junk.map((j) => (
                  <label className={"junk-row" + (picked.has(j.kind) ? " on" : "")} key={j.kind}>
                    <input
                      type="checkbox"
                      className="cb"
                      checked={picked.has(j.kind)}
                      onChange={() => {
                        const next = new Set(picked);
                        if (next.has(j.kind)) next.delete(j.kind);
                        else next.add(j.kind);
                        setPicked(next);
                      }}
                    />
                    <div className="junk-main">
                      <div className="junk-name">{JUNK_LABEL[j.kind] ?? j.desc}</div>
                      <div className="junk-path" title={j.path}>{j.path}</div>
                    </div>
                    <div className="junk-size">{j.files} 个 · {fmtBytes(j.bytes)}</div>
                  </label>
                ))}
              </div>
            )}
          </Card>

          <Card title="小提示">
            <ul className="speed-tips">
              <li>内存整理只针对启动器自己，释放的是暂时用不到的工作集。</li>
              <li>游戏内存不足请在「设置 → 常规」调低分配值，或安装 Sodium 等优化模组。</li>
              <li>清理不会删除存档、模组、资源包和光影，仅处理日志与临时文件。</li>
            </ul>
          </Card>
        </div>
      </div>
    </>
  );
}
