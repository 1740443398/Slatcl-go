import { useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { CommunityService, DownloadService, ToolboxService } from "../../bindings/slatcl-go";
import { Btn, Card, Empty, Field, Ico, Modal, Progress, Spinner, fmtBytes, toast } from "../ui";

interface Luck {
  score: number;
  title: string;
  comment: string;
  date: string;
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

interface AssetStats {
  base: string;
  count: number;
  bytes: number;
  blobs: number;
  shared: boolean;
}

export default function ToolboxPage() {
  const [luck, setLuck] = useState<Luck | null>(null);
  const [junk, setJunk] = useState<Junk[]>([]);
  const [total, setTotal] = useState(0);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [mem, setMem] = useState<{ beforeMb: number; afterMb: number } | null>(null);
  const [sys, setSys] = useState<SysInfo | null>(null);
  const [stats, setStats] = useState<AssetStats | null>(null);
  const [busy, setBusy] = useState("");
  const [url, setUrl] = useState("");

  // 回声洞：随机留言 + 投稿弹窗
  const [cave, setCave] = useState<{ text: string; author: string } | null>(null);
  const [caveOpen, setCaveOpen] = useState(false);
  const [caveText, setCaveText] = useState("");
  const [caveQQ, setCaveQQ] = useState("");
  const [caveBusy, setCaveBusy] = useState(false);
  const dontClick = useRef<number>(0);
  const [dl, setDl] = useState<{ done: number; total: number; path: string } | null>(null);

  useEffect(() => {
    ToolboxService.Luck().then((l) => setLuck(l as unknown as Luck)).catch(() => {});
    ToolboxService.SysInfo().then((s) => setSys(s as unknown as SysInfo)).catch(() => {});
    DownloadService.AssetStats().then((s) => setStats(s as unknown as AssetStats)).catch(() => {});

    const off1 = Events.On("toolbox:download", (ev) => setDl(ev.data as typeof dl));
    const off2 = Events.On("toolbox:downloadDone", (ev) => {
      const d = ev.data as { ok: boolean; error?: string };
      setDl(null);
      toast(d.ok ? "下载完成" : `下载失败：${d.error ?? ""}`, d.ok ? "ok" : "err");
    });
    return () => {
      off1();
      off2();
    };
  }, []);

  const scan = async () => {
    setBusy("scan");
    try {
      const r = await ToolboxService.ScanJunk();
      const items = (r.items ?? []) as unknown as Junk[];
      setJunk(items);
      setTotal(r.total);
      setPicked(new Set(items.map((i) => i.kind)));
    } finally {
      setBusy("");
    }
  };

  const clean = async () => {
    const items = junk.filter((j) => picked.has(j.kind));
    if (items.length === 0) return;
    setBusy("clean");
    try {
      const r = await ToolboxService.CleanJunk(items as never);
      toast(`清理 ${r.files} 个文件，释放 ${fmtBytes(r.bytes)}`, "ok");
      setJunk([]);
      setTotal(0);
      setPicked(new Set());
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy("");
    }
  };

  const trim = async () => {
    setBusy("mem");
    try {
      const r = await ToolboxService.TrimMemory();
      setMem({ beforeMb: r.beforeMb, afterMb: r.afterMb });
      toast(`工作集 ${r.beforeMb} MB → ${r.afterMb} MB`, "ok");
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy("");
    }
  };

  return (
    <>
      <div className="page-head">
        <div className="page-title">百宝箱</div>
        <div className="page-note">不常用的功能收在这里：人品、内存、垃圾清理、临时下载。</div>
      </div>

      <div className="two-col rows">
        <div className="col">
          <Card title="今日人品">
            {luck ? (
              <div className="luck">
                <div className="luck-dial" style={{ ["--p" as string]: `${luck.score}` }}>
                  <div className="luck-inner">
                    <div className="luck-score">{luck.score}</div>
                    <div className="luck-unit">分</div>
                  </div>
                </div>
                <div className="luck-main">
                  <div className="luck-title">{luck.title}</div>
                  <div className="luck-comment">{luck.comment}</div>
                  <div className="hint small">按设备与日期固定计算，同一天刷新不会变 · {luck.date}</div>
                </div>
              </div>
            ) : (
              <div className="pad center">
                <Spinner />
              </div>
            )}
          </Card>

          <Card title="垃圾清理">
            <div className="row gap8">
              <Btn onClick={scan} disabled={busy === "scan"}>
                {busy === "scan" ? "扫描中…" : "扫描"}
              </Btn>
              <div className="grow" />
              {total > 0 && <span className="hint">可释放 {fmtBytes(total)}</span>}
              {junk.length > 0 && (
                <Btn variant="primary" disabled={busy === "clean"} onClick={clean}>
                  清理选中
                </Btn>
              )}
            </div>

            {junk.length === 0 ? (
              <div className="hint small" style={{ marginTop: 10 }}>
                扫描日志、崩溃报告、调试输出与顶层临时文件。只删这些，不碰存档和模组。
              </div>
            ) : (
              <div className="junk-list">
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
                      <div className="junk-name">{j.desc}</div>
                      <div className="junk-path" title={j.path}>
                        {j.path}
                      </div>
                    </div>
                    <div className="junk-size">
                      {j.files} 个 · {fmtBytes(j.bytes)}
                    </div>
                  </label>
                ))}
              </div>
            )}
          </Card>

          <Card title="内存优化">
            <div className="hint">
              把启动器自身已用不到的工作集还给系统。它不会也不能动 Java 进程，游戏卡顿时请先调低分配内存或加模组优化。
            </div>
            <div className="row gap8" style={{ marginTop: 10 }}>
              <Btn onClick={trim} disabled={busy === "mem"}>
                {busy === "mem" ? "整理中…" : "立即整理"}
              </Btn>
              {mem && (
                <span className="hint">
                  {mem.beforeMb} MB → {mem.afterMb} MB（释放 {mem.beforeMb - mem.afterMb} MB）
                </span>
              )}
            </div>
          </Card>
        </div>

        <div className="col">
          <Card title="下载自定义文件" extra={<span className="hint small">net 版同名功能</span>}>
            <Field label="下载地址" nowrap>
              <input
                className="input grow"
                value={url}
                placeholder="https://…"
                onChange={(e) => setUrl(e.target.value)}
                spellCheck={false}
              />
              <Btn
                variant="primary"
                disabled={!url.trim()}
                onClick={async () => {
                  try {
                    const p = await ToolboxService.Download(url.trim(), "");
                    if (p) toast("已开始下载：" + p, "info");
                  } catch (e) {
                    toast(String(e), "err");
                  }
                }}
              >
                开始下载
              </Btn>
            </Field>
            {dl && (
              <Progress
                value={dl.done}
                total={dl.total}
                label={<span className="mono small">{dl.path}</span>}
                right={
                  <span className="muted">
                    {fmtBytes(dl.done)} / {fmtBytes(dl.total)}
                  </span>
                }
              />
            )}
            <div className="hint small">会弹出保存位置选择，下载完直接可用。</div>
          </Card>

          <Card title="回声洞" extra={<span className="hint small">来自服务端的随机留言</span>}>
            <div className="cave-box">
              {cave ? (
                <>
                  <div className="cave-text">{cave.text}</div>
                  <div className="cave-from">{cave.author || "匿名"}</div>
                </>
              ) : (
                <div className="hint small">还没有取到留言，点下面刷新试试。</div>
              )}
            </div>
            <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
              <Btn
                icon={<Ico name="refresh" />}
                onClick={async () => {
                  try {
                    const r = await CommunityService.RandomCave();
                    setCave(r?.cave ?? null);
                    if (!r?.cave) toast("服务端暂时没有可用的留言", "info");
                  } catch (e) {
                    toast(String(e), "err");
                  }
                }}
              >
                换一条
              </Btn>
              <Btn onClick={() => setCaveOpen(true)}>投稿</Btn>
            </div>
          </Card>

          <Card title="其他">
            <div className="row gap8" style={{ flexWrap: "wrap" }}>
              <Btn
                onClick={async () => {
                  try {
                    const jr = await ToolboxService.ScanJunk();
                    const items = jr?.items ?? [];
                    if (items.length === 0) {
                      toast("没有可清理的垃圾文件", "info");
                      return;
                    }
                    const r = await ToolboxService.CleanJunk(items);
                    toast(`已清理 ${r?.files ?? 0} 个文件，释放 ${fmtBytes(r?.bytes ?? 0)}`, "ok");
                  } catch (e) {
                    toast(String(e), "err");
                  }
                }}
              >
                清理游戏垃圾
              </Btn>
              <Btn
                variant="danger"
                onClick={() => {
                  const n = (dontClick.current = (dontClick.current ?? 0) + 1);
                  toast(
                    n >= 5
                      ? "说了别点…好吧，你赢了，什么都没有发生。"
                      : `你点了 ${n} 次。真的没什么好看的。`,
                    "info",
                  );
                }}
              >
                千万别点
              </Btn>
            </div>
          </Card>

          <Card title="环境信息" flush>
            {sys ? (
              <div className="kv-list">
                <KV k="系统" v={`${sys.os} · ${sys.arch} · ${sys.cpus} 核`} />
                <KV k="运行时" v={sys.goVersion} />
                <KV k="探测到 Java" v={`${sys.javas} 个`} />
                <KV k="推荐 Java" v={sys.bestJava || "未找到 17+"} />
                <KV k="游戏目录" v={sys.gameDir || "未设置"} mono />
              </div>
            ) : (
              <div className="pad center">
                <Spinner />
              </div>
            )}
          </Card>

          <Card title="共享内存总线">
            {stats && stats.shared ? (
              <>
                <div className="kv-list">
                  <KV k="监听地址" v={stats.base} mono />
                  <KV k="已服务对象" v={`${stats.count} 次`} />
                  <KV k="绕过 IPC 流量" v={fmtBytes(stats.bytes)} />
                  <KV k="在册对象" v={`${stats.blobs} 个`} />
                </div>
                <div className="hint small" style={{ marginTop: 8 }}>
                  截图、投影体素、种子地图等大块数据走页面文件映射 + 回环 HTTP，不再序列化成 base64 塞进 IPC。
                </div>
              </>
            ) : (
              <Empty title="总线未监听" desc="回环端口被占用时会退化成 data URL" compact />
            )}
          </Card>
        </div>
      </div>

      <Modal open={caveOpen} title="投稿到回声洞" onClose={() => setCaveOpen(false)} width={520}>
        <div className="hint small" style={{ marginBottom: 8 }}>
          留一句话，可能会出现在别人的百宝箱里。最多 200 字，内容公开可见。
        </div>
        <textarea
          className="input"
          style={{ width: "100%", minHeight: 100, resize: "vertical" }}
          value={caveText}
          maxLength={200}
          placeholder="写点什么…"
          onChange={(e) => setCaveText(e.target.value)}
        />
        <Field label="QQ 号" wide={64} nowrap hint="选填，仅用于联系">
          <input
            className="input"
            style={{ width: 180, flex: "0 0 180px" }}
            value={caveQQ}
            placeholder="选填"
            spellCheck={false}
            onChange={(e) => setCaveQQ(e.target.value)}
          />
        </Field>
        <div className="row gap8" style={{ marginTop: 12 }}>
          <Btn
            variant="primary"
            disabled={caveBusy || !caveText.trim()}
            onClick={async () => {
              setCaveBusy(true);
              try {
                const r = await CommunityService.SubmitCave(caveText.trim(), "", caveQQ.trim());
                if (r?.ok) {
                  toast("留言已投稿", "ok");
                  setCaveText("");
                  setCaveQQ("");
                  setCaveOpen(false);
                } else {
                  toast(r?.message || "投稿失败", "err");
                }
              } catch (e) {
                toast(String(e), "err");
              } finally {
                setCaveBusy(false);
              }
            }}
          >
            {caveBusy ? "提交中…" : "投稿"}
          </Btn>
        </div>
      </Modal>
    </>
  );
}

function KV({ k, v, mono }: { k: string; v: string; mono?: boolean }) {
  return (
    <div className="kv">
      <span className="kv-k">{k}</span>
      <span className={"kv-v" + (mono ? " mono" : "")} title={v}>
        {v}
      </span>
    </div>
  );
}
