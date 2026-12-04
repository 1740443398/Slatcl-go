import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { ServerService } from "../../bindings/slatcl-go";
import {
  Btn,
  Card,
  Empty,
  Field,
  Ico,
  Modal,
  Progress,
  Spinner,
  Switch,
  fmtBytes,
  fmtTime,
  onEnter,
  toast,
  useAsync,
} from "../ui";

interface SrvInfo {
  name: string;
  path: string;
  type: string;
  version: string;
  jar: string;
  port: number;
  motd: string;
  onlineMode: boolean;
  maxPlayers: number;
  plugins: number;
  memoryMb: number;
  modified: string;
  hasEula: boolean;
  worldSizeMb: number;
}

/** net 版 PageServerLeft 的五项，顺序与图标完全一致。 */
type SrvSub = "servers" | "download" | "console" | "status" | "templates";

const SRV_SUBS: { id: SrvSub; label: string; icon: string }[] = [
  { id: "servers", label: "服务端", icon: "srv_versions" },
  { id: "download", label: "下载核心", icon: "srv_download" },
  { id: "console", label: "控制台", icon: "srv_console" },
  { id: "status", label: "状态", icon: "srv_status" },
  { id: "templates", label: "模板", icon: "srv_templates" },
];

export default function ServerPage() {
  const { data, loading, reload } = useAsync<SrvInfo[]>(
    () => ServerService.List() as unknown as Promise<SrvInfo[]>,
    [],
  );
  const list = useMemo(() => data ?? [], [data]);
  const [sel, setSel] = useState("");
  const [createOpen, setCreateOpen] = useState(false);
  const [sub, setSub] = useState<SrvSub>("servers");

  useEffect(() => {
    if (!sel && list.length > 0) setSel(list[0].name);
  }, [list, sel]);

  const current = list.find((s) => s.name === sel) ?? null;

  return (
    <div className="page-split">
      <aside className="page-nav">
        <div className="group-title" style={{ padding: "0 0 4px" }}>
          开服
        </div>
        {SRV_SUBS.map((s) => (
          <div
            key={s.id}
            className={"li nav-item" + (sub === s.id ? " active" : "")}
            onClick={() => setSub(s.id)}
          >
            <Ico name={s.icon} size={14} />
            <span className="nav-item-text">{s.label}</span>
          </div>
        ))}

        {sub === "servers" && (
          <>
            <div className="page-head row" style={{ marginBottom: 8, marginTop: 6 }}>
              <div className="group-title" style={{ padding: 0 }}>
                本地服务端
              </div>
              <div className="grow" />
              <button
                className="iconbtn"
                title="刷新"
                onClick={reload}
                aria-label="刷新服务端列表"
              >
                <Ico name="refresh" />
              </button>
            </div>
            {loading ? (
              <div className="pad center">
                <Spinner small />
              </div>
            ) : list.length === 0 ? (
              <div className="hint small" style={{ padding: "4px 10px" }}>
                还没有服务端
              </div>
            ) : (
              list.map((s) => (
                <div
                  key={s.name}
                  className={"li" + (sel === s.name ? " active" : "")}
                  onClick={() => setSel(s.name)}
                  title={s.path}
                >
                  <span className="ellipsis">{s.name}</span>
                </div>
              ))
            )}
            <div style={{ flex: 1 }} />
            <Btn small variant="primary" icon={<Ico name="plus" />} onClick={() => setCreateOpen(true)}>
              新建服务端
            </Btn>
          </>
        )}
      </aside>

      <div className="page-main">
        {sub === "servers" &&
          (!current ? (
            <Empty
              title="选一个服务端，或新建一个"
              desc="Paper 适合装插件，Vanilla 最接近官方。两者都会自动写好 eula 与基础配置。"
              action={<Btn onClick={() => setCreateOpen(true)}>新建服务端</Btn>}
            />
          ) : (
            <ServerDetail key={current.name} info={current} onChanged={reload} />
          ))}

        {sub === "download" && <CoreDownloadTab />}
        {sub === "console" && <ConsoleTab server={current} />}
        {sub === "status" && <StatusTab server={current} onRefresh={reload} />}
        {sub === "templates" && <TemplatesTab onPick={(n) => { setCreateOpen(true); }} />}
      </div>

      <CreateModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        onDone={(name) => {
          setCreateOpen(false);
          setSel(name);
          reload();
        }}
      />
    </div>
  );
}

/* ------------------------------------------------------------------ */
/*  下载核心                                                            */
/* ------------------------------------------------------------------ */

function CoreDownloadTab() {
  const [versions, setVersions] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [picked, setPicked] = useState("");

  const load = useCallback(async () => {
    try {
      const list = (await ServerService.PaperVersions()) as unknown as string[];
      setVersions(list ?? []);
    } catch (e) {
      toast(String(e), "err");
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="page-stack">
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">下载核心</div>
          <div className="page-note">Paper 系列服务端核心，支持插件。</div>
        </div>
        <div className="grow" />
        <Btn small icon={<Ico name="refresh" />} onClick={load}>
          刷新
        </Btn>
      </div>

      <Card title="选择核心版本">
        {versions.length === 0 ? (
          <Empty compact title="没有取到版本列表" desc="检查网络后点刷新重试。" />
        ) : (
          <>
            <div className="applist">
              {versions.slice(0, 80).map((v) => (
                <div className={"applist-row" + (picked === v ? " selected" : "")} key={v}>
                  <span
                    className={"mod-check" + (picked === v ? " on" : "")}
                    onClick={() => setPicked(v)}
                  />
                  <div className="applist-main">
                    <div className="applist-name">{v}</div>
                  </div>
                </div>
              ))}
            </div>
            <div className="row gap8" style={{ marginTop: 12 }}>
              <Btn
                variant="primary"
                disabled={!picked || busy}
                onClick={async () => {
                  setBusy(true);
                  try {
                    await ServerService.Create(picked, "paper", "");
                    toast("核心已下载并创建服务端", "ok");
                  } catch (e) {
                    toast(String(e), "err");
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                {busy ? "下载中…" : "下载并创建"}
              </Btn>
            </div>
          </>
        )}
      </Card>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/*  控制台                                                              */
/* ------------------------------------------------------------------ */

function ConsoleTab({ server }: { server: SrvInfo | null }) {
  const [logs, setLogs] = useState<string[]>([]);
  const [cmd, setCmd] = useState("");
  const [running, setRunning] = useState(false);

  useEffect(() => {
    const load = async () => {
      try {
        setLogs(((await ServerService.Logs()) as unknown as string[]) ?? []);
        setRunning(!!(await ServerService.Running()));
      } catch {
        /* 服务未启动时忽略 */
      }
    };
    void load();
    const t = setInterval(load, 1500);
    return () => clearInterval(t);
  }, []);

  return (
    <div className="page-stack">
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">服务器控制台</div>
          <div className="page-note">{server ? server.name : "未选择服务端"}</div>
        </div>
        <div className="grow" />
        <Btn small onClick={() => ServerService.Logs().then((l) => setLogs((l ?? []) as string[]))}>
          刷新
        </Btn>
        <Btn small onClick={() => setLogs([])}>
          清空输出
        </Btn>
        {running && (
          <Btn small variant="danger" onClick={() => ServerService.Stop().then(() => setRunning(false))}>
            停止服务器
          </Btn>
        )}
      </div>

      <Card title="输出">
        <pre className="console-out">
          {logs.length === 0 ? "（暂无输出）" : logs.join("\n")}
        </pre>
        <div className="row gap8" style={{ marginTop: 10 }}>
          <input
            className="input grow"
            value={cmd}
            placeholder="say 你好 / list / stop"
            spellCheck={false}
            onChange={(e) => setCmd(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && cmd.trim()) {
                void ServerService.Send(cmd.trim());
                setCmd("");
              }
            }}
          />
          <Btn
            variant="primary"
            disabled={!cmd.trim() || !server}
            onClick={async () => {
              await ServerService.Send(cmd.trim());
              setCmd("");
            }}
          >
            发送
          </Btn>
        </div>
      </Card>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/*  状态                                                                */
/* ------------------------------------------------------------------ */

function StatusTab({ server, onRefresh }: { server: SrvInfo | null; onRefresh: () => void }) {
  const [running, setRunning] = useState(false);
  const [props, setProps] = useState<Record<string, string>>({});

  const load = useCallback(async () => {
    try {
      setRunning(!!(await ServerService.Running()));
      if (!server) {
        setProps({});
        return;
      }
      const p = (await ServerService.Props(server.name)) as unknown as Record<string, string>;
      setProps(p ?? {});
    } catch {
      /* 忽略 */
    }
  }, [server]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="page-stack">
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">运行状态</div>
          <div className="page-note">服务端进程与运行参数</div>
        </div>
        <div className="grow" />
        <Btn small icon={<Ico name="refresh" />} onClick={() => { void load(); onRefresh(); }}>
          刷新状态
        </Btn>
      </div>

      <Card title="概况">
        <div className="scan-scope">
          <div>
            <span className="scope-k">服务端</span>
            <span className="scope-v">{server?.name ?? "未选择"}</span>
          </div>
          <div>
            <span className="scope-k">进程</span>
            <span className="scope-v">{running ? "运行中" : "已停止"}</span>
          </div>
          <div>
            <span className="scope-k">类型</span>
            <span className="scope-v">{server?.type ?? "—"}</span>
          </div>
          <div>
            <span className="scope-k">游戏版本</span>
            <span className="scope-v">{server?.version ?? "—"}</span>
          </div>
          <div>
            <span className="scope-k">端口</span>
            <span className="scope-v">{server?.port ?? "—"}</span>
          </div>
          <div>
            <span className="scope-k">内存</span>
            <span className="scope-v">{server?.memoryMb ?? 0} MB</span>
          </div>
        </div>
      </Card>

      <Card title="运行参数">
        <div className="doc-table">
          {Object.entries(props).length === 0 ? (
            <div className="hint small">没有可读到的运行参数。</div>
          ) : (
            Object.entries(props).map(([k, v]) => (
              <div className="doc-row" key={k}>
                <span className="doc-k">{k}</span>
                <span className="doc-v">{v}</span>
              </div>
            ))
          )}
        </div>
      </Card>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/*  模板                                                                */
/* ------------------------------------------------------------------ */

const TEMPLATES: { id: string; label: string; desc: string }[] = [
  { id: "paper", label: "Paper", desc: "插件服首选，性能与兼容性都最好" },
  { id: "vanilla", label: "Vanilla", desc: "官方核心，最接近原版" },
  { id: "purpur", label: "Purpur", desc: "Paper 的分支，额外特性更多" },
  { id: "fabric", label: "Fabric", desc: "轻量服务端，可装 Fabric 模组" },
];

function TemplatesTab({ onPick }: { onPick: (id: string) => void }) {
  return (
    <div className="page-stack">
      <div className="page-head">
        <div className="page-head-text">
          <div className="page-title">快速模板</div>
          <div className="page-note">选一个模板快速建服，参数会自动配好。</div>
        </div>
      </div>

      <div className="home-grid">
        {TEMPLATES.map((t) => (
          <button className="home-entry" key={t.id} onClick={() => onPick(t.id)}>
            <span className={"home-entry-ico tone-blue"}>
              <Ico name="srv_templates" size={18} />
            </span>
            <span className="home-entry-body">
              <span className="home-entry-title">{t.label}</span>
              <span className="home-entry-desc">{t.desc}</span>
            </span>
            <Ico name="chevron" size={13} />
          </button>
        ))}
      </div>
    </div>
  );
}

function ServerDetail({ info, onChanged }: { info: SrvInfo; onChanged: () => void }) {
  const [props, setProps] = useState<Record<string, string>>({});
  const [running, setRunning] = useState(false);
  const [logs, setLogs] = useState<string[]>([]);
  const [cmd, setCmd] = useState("");
  const [mem, setMem] = useState(info.memoryMb || 4096);
  const [saving, setSaving] = useState(false);
  const logRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    ServerService.Props(info.name)
      .then((p) => setProps((p ?? {}) as Record<string, string>))
      .catch(() => {});
    ServerService.Running().then(setRunning).catch(() => {});
    ServerService.Logs().then((l) => setLogs(l ?? [])).catch(() => {});
  }, [info.name]);

  useEffect(() => {
    const offLog = Events.On("srv:log", (ev) => {
      const d = ev.data as { line: string };
      setLogs((prev) => [...prev.slice(-700), d.line]);
    });
    const offState = Events.On("srv:state", (ev) => {
      const d = ev.data as { running: boolean; code: number };
      setRunning(d.running);
      if (!d.running) toast(`服务端已停止（退出码 ${d.code}）`, "info");
    });
    return () => {
      offLog();
      offState();
    };
  }, []);

  useEffect(() => {
    const el = logRef.current;
    if (!el) return;
    // 只有原本就在底部时才自动滚，用户上翻看日志时不打扰
    if (el.scrollHeight - el.scrollTop - el.clientHeight < 80) {
      el.scrollTop = el.scrollHeight;
    }
  }, [logs]);

  const set = (k: string, v: string) => setProps((p) => ({ ...p, [k]: v }));

  const save = async () => {
    setSaving(true);
    try {
      await ServerService.SaveProps(info.name, {
        motd: props.motd ?? "",
        "server-port": props["server-port"] ?? "25565",
        "online-mode": props["online-mode"] ?? "false",
        "max-players": props["max-players"] ?? "20",
        "view-distance": props["view-distance"] ?? "8",
        "simulation-distance": props["simulation-distance"] ?? "6",
      });
      toast("配置已保存，重启服务端生效", "ok");
      onChanged();
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <div className="page-head row">
        <div>
          <div className="page-title">
            {info.name}
            {running ? <span className="tag green">运行中</span> : <span className="tag">已停止</span>}
          </div>
          <div className="page-note mono">{info.path}</div>
        </div>
        <div className="grow" />
        <select
          className="select narrow"
          value={mem}
          onChange={(e) => setMem(Number(e.target.value))}
          title="分配给服务端的内存"
        >
          {[1024, 2048, 4096, 6144, 8192, 12288].map((m) => (
            <option key={m} value={m}>
              {m / 1024} GB
            </option>
          ))}
        </select>
        {running ? (
          <Btn
            variant="danger"
            icon={<Ico name="stop" />}
            onClick={async () => {
              await ServerService.Stop();
              setRunning(false);
            }}
          >
            停止
          </Btn>
        ) : (
          <Btn
            variant="primary"
            icon={<Ico name="play" />}
            onClick={async () => {
              try {
                await ServerService.Start(info.name, mem);
                setRunning(true);
                toast("服务端启动中，日志会自动滚动", "info");
              } catch (e) {
                toast(String(e), "err");
              }
            }}
          >
            启动
          </Btn>
        )}
      </div>

      <div className="two-col">
        <div className="col">
          <Card title="基础配置">
            <Field label="MOTD" nowrap>
              <input
                className="input grow"
                value={props.motd ?? ""}
                onChange={(e) => set("motd", e.target.value)}
                placeholder="服务器列表里显示的介绍"
              />
            </Field>
            <Field label="端口" nowrap>
              <input
                className="input narrow"
                value={props["server-port"] ?? "25565"}
                onChange={(e) => set("server-port", e.target.value.replace(/\D/g, ""))}
                spellCheck={false}
              />
              <span className="hint small">改完要重启；路由器上还要做端口映射</span>
            </Field>
            <Field label="最大人数" nowrap>
              <input
                className="input narrow"
                value={props["max-players"] ?? "20"}
                onChange={(e) => set("max-players", e.target.value.replace(/\D/g, ""))}
                spellCheck={false}
              />
            </Field>
            <Field label="正版验证" nowrap>
              <Switch
                checked={(props["online-mode"] ?? "false") === "true"}
                onChange={(v) => set("online-mode", v ? "true" : "false")}
                label={(props["online-mode"] ?? "false") === "true" ? "只允许正版" : "允许离线账号"}
              />
            </Field>
            <Field label="视距" nowrap>
              <input
                className="input narrow"
                value={props["view-distance"] ?? "8"}
                onChange={(e) => set("view-distance", e.target.value.replace(/\D/g, ""))}
                spellCheck={false}
              />
              <span className="hint small">越大越吃带宽与内存</span>
            </Field>
            <div className="row gap8" style={{ marginTop: 6 }}>
              <Btn variant="primary" disabled={saving} onClick={save}>
                {saving ? "保存中…" : "保存配置"}
              </Btn>
              <Btn variant="ghost" onClick={() => ServerService.OpenFolder(info.name)}>
                打开目录
              </Btn>
              {!info.hasEula && (
                <Btn
                  variant="ghost"
                  onClick={async () => {
                    await ServerService.AcceptEULA(info.name);
                    toast("已同意 EULA", "ok");
                    onChanged();
                  }}
                >
                  同意 EULA
                </Btn>
              )}
            </div>
          </Card>

          <Card title="概况" flush>
            <div className="kv-list">
              <KV k="服务端" v={info.jar || "未识别"} mono />
              <KV k="插件" v={`${info.plugins} 个`} />
              <KV k="世界大小" v={info.worldSizeMb > 0 ? `${info.worldSizeMb} MB` : "还没有生成"} />
              <KV k="最后修改" v={fmtTime(info.modified)} />
            </div>
          </Card>
        </div>

        <div className="col">
          <Card
            title="控制台"
            extra={
              <span className="hint small">
                {running ? "回车发送命令" : "启动后可输入命令"}
              </span>
            }
            flush
          >
            <div className="console" ref={logRef}>
              {logs.length === 0 ? (
                <div className="console-empty">还没有日志。点「启动」后这里会滚动输出。</div>
              ) : (
                logs.map((l, i) => (
                  <div
                    key={i}
                    className={
                      "console-line" +
                      (/ERROR|Exception|FAILED|Could not/i.test(l) ? " err" : "") +
                      (l.startsWith(">") ? " cmd" : "")
                    }
                  >
                    {l}
                  </div>
                ))
              )}
            </div>
            <div className="console-in">
              <input
                value={cmd}
                disabled={!running}
                placeholder="say 你好 / list / stop"
                onChange={(e) => setCmd(e.target.value)}
                onKeyDown={onEnter(async () => {
                  const t = cmd.trim();
                  if (!t) return;
                  setCmd("");
                  try {
                    await ServerService.Send(t);
                  } catch (e) {
                    toast(String(e), "err");
                  }
                })}
                spellCheck={false}
              />
              <Btn
                small
                variant="primary"
                disabled={!running || !cmd.trim()}
                onClick={async () => {
                  const t = cmd.trim();
                  if (!t) return;
                  setCmd("");
                  try {
                    await ServerService.Send(t);
                  } catch (e) {
                    toast(String(e), "err");
                  }
                }}
              >
                发送
              </Btn>
            </div>
          </Card>
        </div>
      </div>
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

function CreateModal({
  open,
  onClose,
  onDone,
}: {
  open: boolean;
  onClose: () => void;
  onDone: (name: string) => void;
}) {
  const [name, setName] = useState("");
  const [kind, setKind] = useState("paper");
  const [ver, setVer] = useState("");
  const [vers, setVers] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [prog, setProg] = useState<{ done: number; total: number } | null>(null);

  useEffect(() => {
    if (!open || vers.length > 0) return;
    const run = kind === "paper" ? ServerService.PaperVersions() : ServerService.PaperVersions();
    run.then((v) => {
      setVers(v ?? []);
      if (!ver && v && v.length > 0) setVer(v[0]);
    });
  }, [open, kind, vers.length, ver]);

  useEffect(() => {
    const off = Events.On("srv:progress", (ev) => setProg(ev.data as { done: number; total: number }));
    return () => off();
  }, []);

  return (
    <Modal
      open={open}
      title="新建服务端"
      onClose={onClose}
      footer={
        <>
          <Btn variant="ghost" onClick={onClose}>
            取消
          </Btn>
          <Btn
            variant="primary"
            disabled={busy || !name.trim() || !ver}
            onClick={async () => {
              setBusy(true);
              try {
                const info = await ServerService.Create(name.trim(), kind, ver);
                if (info) {
                  toast("服务端已创建", "ok");
                  onDone(name.trim());
                }
              } catch (e) {
                toast(e instanceof Error ? e.message : String(e), "err");
              } finally {
                setBusy(false);
                setProg(null);
              }
            }}
          >
            {busy ? "创建中…" : "创建"}
          </Btn>
        </>
      }
    >
      <Field label="名称">
        <input
          className="input"
          value={name}
          placeholder="例如 亲友服 / 生电服"
          onChange={(e) => setName(e.target.value)}
        />
      </Field>
      <Field label="服务端类型">
        <select className="select" value={kind} onChange={(e) => setKind(e.target.value)}>
          <option value="paper">Paper（推荐，可装插件）</option>
          <option value="vanilla">Vanilla（官方原版）</option>
        </select>
      </Field>
      <Field label="游戏版本">
        <select className="select" value={ver} onChange={(e) => setVer(e.target.value)}>
          {vers.length === 0 && <option value="">加载中…</option>}
          {vers.map((v) => (
            <option key={v} value={v}>
              {v}
            </option>
          ))}
        </select>
      </Field>
      {prog && prog.total > 0 && (
        <Progress
          value={prog.done}
          total={prog.total}
          label="下载服务端"
          right={`${fmtBytes(prog.done)} / ${fmtBytes(prog.total)}`}
        />
      )}
      <div className="hint small">
        创建时会下载服务端 jar、写好 eula.txt 与 server.properties，并挑一个空闲端口。
      </div>
    </Modal>
  );
}
