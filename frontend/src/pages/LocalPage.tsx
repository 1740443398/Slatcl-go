import { useEffect, useMemo, useRef, useState } from "react";
import { LaunchService, ResourceService, SettingsService } from "../../bindings/slatcl-go";
import {
  Btn,
  Card,
  Empty,
  Field,
  Ico,
  Modal,
  Spinner,
  Switch,
  fmtBytes,
  fmtTime,
  onEnter,
  toast,
  useAsync,
  useDebounced,
  useSelection,
} from "../ui";

type Tab =
  | "saves"
  | "screenshots"
  | "mods"
  | "resourcepacks"
  | "shaderpacks"
  | "schematics"
  | "backups"
  | "instances";

const TABS: { id: Tab; label: string; desc: string; installable?: boolean }[] = [
  { id: "saves", label: "世界存档", desc: "备份、打开目录、快速进入" },
  { id: "mods", label: "模组", desc: "启停、删除、装新模组", installable: true },
  { id: "resourcepacks", label: "资源包", desc: "材质与音效", installable: true },
  { id: "shaderpacks", label: "光影", desc: "Iris / OptiFine 光影包", installable: true },
  { id: "screenshots", label: "截图", desc: "游戏内截图浏览" },
  { id: "schematics", label: "投影", desc: "Litematica / Sponge / 结构文件", installable: true },
  { id: "backups", label: "备份与还原点", desc: "世界备份、环境快照" },
  { id: "instances", label: "实例", desc: "隔离的玩法环境" },
];

interface Item {
  name: string;
  path: string;
  size: number;
  modTime: string;
  enabled: boolean;
  kind: string;
  detail: string;
  extra: Record<string, string> | null;
}

interface Backup {
  name: string;
  path: string;
  size: number;
  time: string;
  kind: string;
  target: string;
  entries: number;
}

interface Instance {
  name: string;
  path: string;
  version: string;
  mods: number;
  size: number;
  created: string;
  isolated: boolean;
}

const TAB_IDS = TABS.map((t) => t.id);

export default function LocalPage() {
  const [tab, setTab] = useState<Tab>("mods");

  // 记住上次看的分类（读完再回写，别用默认值盖掉）
  const hydrated = useRef(false);
  useEffect(() => {
    SettingsService.All()
      .then((all) => {
        const t = (all ?? {}).LastLocal as Tab | undefined;
        if (t && TAB_IDS.includes(t)) setTab(t);
      })
      .catch(() => {})
      .finally(() => {
        hydrated.current = true;
      });
  }, []);

  useEffect(() => {
    if (!hydrated.current) return;
    SettingsService.Set("LastLocal", tab).catch(() => {});
  }, [tab]);
  return (
    <div className="page-split">
      <aside className="page-nav">
        <div className="group-title">本地资源</div>
        {TABS.map((t) => (
          <div
            key={t.id}
            className={"li" + (tab === t.id ? " active" : "")}
            title={t.desc}
            onClick={() => setTab(t.id)}
          >
            <span>{t.label}</span>
          </div>
        ))}
        <div style={{ flex: 1 }} />
        <div className="nav-note">所有操作直接作用于当前游戏目录</div>
      </aside>
      <div className="page-main">
        {tab === "schematics" ? (
          <SchematicTab />
        ) : tab === "backups" ? (
          <BackupTab />
        ) : tab === "instances" ? (
          <InstanceTab />
        ) : (
          <FileTab key={tab} kind={tab} />
        )}
      </div>
    </div>
  );
}

/* ------------------------------- 文件列表 ------------------------------- */

function FileTab({ kind }: { kind: Exclude<Tab, "schematics" | "backups" | "instances"> }) {
  const [q, setQ] = useState("");
  const dq = useDebounced(q, 200);
  const { data, loading, reload } = useAsync<Item[]>(
    () => ResourceService.Scan(kind) as unknown as Promise<Item[]>,
    [kind],
  );
  const items = useMemo(() => data ?? [], [data]);
  const rows = useMemo(() => {
    if (!dq.trim()) return items;
    const k = dq.trim().toLowerCase();
    return items.filter((i) => i.name.toLowerCase().includes(k) || i.detail.toLowerCase().includes(k));
  }, [items, dq]);
  const { sel, toggle, clear, all } = useSelection(rows);

  const confirmDelete = async () => {
    const paths = [...sel];
    if (paths.length === 0) return;
    if (!window.confirm(`确定删除选中的 ${paths.length} 项？此操作不可撤销。`)) return;
    const [n, bad] = await ResourceService.Delete(paths);
    const fails = bad ?? [];
    toast(fails.length ? `已删除 ${n} 项，${fails.length} 项失败` : `已删除 ${n} 项`, fails.length ? "err" : "ok");
    clear();
    reload();
  };

  const install = async () => {
    try {
      const out = await ResourceService.Install(kind);
      toast(`已安装 ${(out ?? []).length} 个文件`, "ok");
      reload();
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), "err");
    }
  };

  const meta = TABS.find((t) => t.id === kind)!;

  return (
    <>
      <div className="page-head row">
        <div>
          <div className="page-title">{meta.label}</div>
          <div className="page-note">{meta.desc}</div>
        </div>
        <div className="grow" />
        <div className="searchbox">
          <Ico name="search" />
          <input value={q} placeholder="筛选名称" onChange={(e) => setQ(e.target.value)} />
        </div>
        <Btn icon={<Ico name="refresh" />} onClick={reload} title="刷新" />
        {meta.installable && (
          <Btn variant="primary" icon={<Ico name="plus" />} onClick={install}>
            安装文件
          </Btn>
        )}
      </div>

      {sel.size > 0 && (
        <div className="selbar">
          <span>已选 {sel.size} 项</span>
          <Btn small variant="ghost" onClick={all}>
            全选
          </Btn>
          <Btn small variant="ghost" onClick={clear}>
            取消
          </Btn>
          <div className="grow" />
          <Btn small variant="danger" icon={<Ico name="trash" />} onClick={confirmDelete}>
            删除
          </Btn>
        </div>
      )}

      <Card flush>
        {loading ? (
          <div className="pad center">
            <Spinner />
          </div>
        ) : rows.length === 0 ? (
          <Empty
            title={`还没有${meta.label}`}
            desc={meta.installable ? "点右上角「安装文件」把本地文件放进来" : "启动游戏后会出现在这里"}
          />
        ) : (
          <div className="rlist">
            {rows.map((it, i) => (
              <div
                className={"rrow" + (it.enabled ? "" : " off")}
                key={it.path}
                style={{ animationDelay: `${Math.min(i, 18) * 12}ms` }}
              >
                <input
                  type="checkbox"
                  className="cb"
                  checked={sel.has(it.path)}
                  onChange={() => toggle(it.path)}
                  aria-label={`选择 ${it.name}`}
                />
                <div className="rrow-main">
                  <div className="rrow-name">
                    {it.name}
                    {!it.enabled && <span className="tag">已禁用</span>}
                    {it.extra?.loader && <span className="tag blue">{it.extra.loader}</span>}
                  </div>
                  <div className="rrow-sub">{it.detail}</div>
                </div>
                <div className="rrow-meta">
                  <span>{fmtBytes(it.size)}</span>
                  <span className="muted">{fmtTime(it.modTime)}</span>
                </div>
                <div className="rrow-acts">
                  {kind === "saves" && (
                    <>
                      <Btn
                        small
                        variant="ghost"
                        onClick={async () => {
                          try {
                            const b = await ResourceService.BackupWorld(it.name);
                            toast(b ? `已备份 ${it.name}` : "备份失败", b ? "ok" : "err");
                          } catch (e) {
                            toast(String(e), "err");
                          }
                        }}
                      >
                        备份
                      </Btn>
                      <Btn small variant="ghost" onClick={() => ResourceService.OpenFolder(it.path)}>
                        打开
                      </Btn>
                    </>
                  )}
                  {kind !== "saves" && kind !== "screenshots" && (
                    <Btn
                      small
                      variant="ghost"
                      title={it.enabled ? "禁用后游戏不再加载" : "重新启用"}
                      onClick={async () => {
                        try {
                          await ResourceService.Toggle(it.path);
                          reload();
                        } catch (e) {
                          toast(String(e), "err");
                        }
                      }}
                    >
                      {it.enabled ? "禁用" : "启用"}
                    </Btn>
                  )}
                  <Btn
                    small
                    variant="ghost"
                    icon={<Ico name="folder" />}
                    title="在资源管理器中显示"
                    onClick={() => ResourceService.Reveal(it.path)}
                  />
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>
    </>
  );
}

/* -------------------------------- 备份 -------------------------------- */

function BackupTab() {
  const { data, loading, reload } = useAsync<Backup[]>(
    () => ResourceService.Backups() as unknown as Promise<Backup[]>,
    [],
  );
  const [label, setLabel] = useState("");
  const [busy, setBusy] = useState(false);
  const rows = data ?? [];

  const snapshot = async () => {
    setBusy(true);
    try {
      const b = await ResourceService.Snapshot(label || "手动还原点");
      toast(b ? `已保存还原点（${b.entries} 个文件）` : "保存失败", b ? "ok" : "err");
      setLabel("");
      reload();
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <div className="page-head">
        <div className="page-title">备份与还原点</div>
        <div className="page-note">
          世界备份是存档的完整压缩包；还原点保存 mods / config / 关键配置，改坏环境时整套恢复。
        </div>
      </div>

      <Card title="新建还原点">
        <div className="filter-row">
          <input
            className="input grow"
            value={label}
            placeholder="给这次环境起个名字，例如「装了 40 个模组之后」"
            onChange={(e) => setLabel(e.target.value)}
            onKeyDown={onEnter(snapshot)}
          />
          <Btn variant="primary" disabled={busy} onClick={snapshot}>
            {busy ? "保存中…" : "保存当前环境"}
          </Btn>
          <Btn variant="ghost" onClick={reload} icon={<Ico name="refresh" />} />
        </div>
        <div className="hint small">
          备份写在游戏目录的 PCL\backups 下，跟着游戏目录一起搬家，不会散落在别处。
        </div>
      </Card>

      <Card title={`已有备份 · ${rows.length}`} flush>
        {loading ? (
          <div className="pad center">
            <Spinner />
          </div>
        ) : rows.length === 0 ? (
          <Empty title="还没有备份" desc="在「世界存档」里点备份，或上面新建一个还原点" />
        ) : (
          <div className="rlist">
            {rows.map((b, i) => (
              <div className="rrow" key={b.path} style={{ animationDelay: `${i * 12}ms` }}>
                <span className={"kind-dot " + b.kind} />
                <div className="rrow-main">
                  <div className="rrow-name">
                    {b.kind === "world" ? `世界 · ${b.target}` : b.target}
                    <span className="tag">{b.kind === "world" ? "存档备份" : "环境还原点"}</span>
                  </div>
                  <div className="rrow-sub">
                    {fmtTime(b.time)} · {b.entries} 个文件 · {fmtBytes(b.size)}
                  </div>
                </div>
                <div className="rrow-acts">
                  <Btn
                    small
                    variant="ghost"
                    onClick={async () => {
                      if (!window.confirm("还原会覆盖当前同名文件，确定继续？")) return;
                      try {
                        await ResourceService.Restore(b.path);
                        toast("已还原", "ok");
                      } catch (e) {
                        toast(String(e), "err");
                      }
                    }}
                  >
                    还原
                  </Btn>
                  <Btn
                    small
                    variant="ghost"
                    icon={<Ico name="folder" />}
                    onClick={() => ResourceService.OpenFolder(b.path)}
                  />
                  <Btn
                    small
                    variant="danger"
                    onClick={async () => {
                      if (!window.confirm("永久删除这个备份？")) return;
                      await ResourceService.DeleteBackups([b.path]);
                      reload();
                    }}
                  >
                    删除
                  </Btn>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>
    </>
  );
}

/* -------------------------------- 实例 -------------------------------- */

function InstanceTab() {
  const { data, loading, reload } = useAsync<Instance[]>(
    () => ResourceService.Instances() as unknown as Promise<Instance[]>,
    [],
  );
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [ver, setVer] = useState("");
  const [vers, setVers] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open || vers.length > 0) return;
    (async () => {
      const dirs = await LaunchService.Dirs();
      const gd = (dirs ?? [])[0]?.path ?? "";
      const list = await LaunchService.Versions(gd);
      setVers((list ?? []).map((v) => v.id));
      if (!ver && list && list.length > 0) setVer(list[0].id);
    })().catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const rows = data ?? [];

  return (
    <>
      <div className="page-head row">
        <div>
          <div className="page-title">实例</div>
          <div className="page-note">
            实例是隔离的游戏目录：模组、存档、配置各管一份，库与资源用目录联接指回主目录，不重复占空间。
          </div>
        </div>
        <div className="grow" />
        <Btn variant="primary" icon={<Ico name="plus" />} onClick={() => setOpen(true)}>
          新建实例
        </Btn>
      </div>

      <Card flush>
        {loading ? (
          <div className="pad center">
            <Spinner />
          </div>
        ) : rows.length === 0 ? (
          <Empty
            title="还没有实例"
            desc="想同时玩原版和大型整合包时，建两个实例最省心"
            action={<Btn onClick={() => setOpen(true)}>新建一个</Btn>}
          />
        ) : (
          <div className="inst-grid">
            {rows.map((it, i) => (
              <div className="inst-card" key={it.path} style={{ animationDelay: `${i * 30}ms` }}>
                <div className="inst-top">
                  <div className="inst-name">{it.name}</div>
                  <span className="tag blue">{it.version || "未锁定版本"}</span>
                </div>
                <div className="inst-meta">
                  <span>{it.mods} 个模组</span>
                  <span className="dotsep" />
                  <span>{fmtBytes(it.size)}</span>
                  <span className="dotsep" />
                  <span>{fmtTime(it.created)}</span>
                </div>
                <div className="inst-path" title={it.path}>
                  {it.path}
                </div>
                <div className="inst-acts">
                  <Btn small variant="ghost" onClick={() => ResourceService.OpenFolder(it.path)}>
                    打开目录
                  </Btn>
                  <Btn
                    small
                    variant="danger"
                    onClick={async () => {
                      if (!window.confirm(`删除实例「${it.name}」？目录里的模组与存档会一起删掉。`)) return;
                      try {
                        await ResourceService.DeleteInstance(it.name);
                        toast("已删除", "ok");
                        reload();
                      } catch (e) {
                        toast(String(e), "err");
                      }
                    }}
                  >
                    删除
                  </Btn>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Modal
        open={open}
        title="新建实例"
        onClose={() => setOpen(false)}
        footer={
          <>
            <Btn variant="ghost" onClick={() => setOpen(false)}>
              取消
            </Btn>
            <Btn
              variant="primary"
              disabled={busy || !name.trim() || !ver}
              onClick={async () => {
                setBusy(true);
                try {
                  await ResourceService.CreateInstance(name.trim(), ver);
                  toast("实例已创建", "ok");
                  setOpen(false);
                  setName("");
                  reload();
                } catch (e) {
                  toast(String(e), "err");
                } finally {
                  setBusy(false);
                }
              }}
            >
              创建
            </Btn>
          </>
        }
      >
        <Field label="实例名称">
          <input
            className="input"
            value={name}
            placeholder="例如 原版生存 / 机械动力"
            onChange={(e) => setName(e.target.value)}
          />
        </Field>
        <Field label="基于版本">
          <select className="select" value={ver} onChange={(e) => setVer(e.target.value)}>
            {vers.length === 0 && <option value="">没有可用版本</option>}
            {vers.map((v) => (
              <option key={v} value={v}>
                {v}
              </option>
            ))}
          </select>
        </Field>
        <div className="hint small">
          实例会复制该版本的 json 与 jar，并把 libraries / assets 指向主目录。
        </div>
      </Modal>
    </>
  );
}

/* -------------------------------- 投影 -------------------------------- */

interface SchemItem extends Item {}

interface SchemView {
  path: string;
  name: string;
  format: string;
  size: [number, number, number];
  blocks: number;
  regions: number;
  truncated: boolean;
  palette: { name: string; color: string; count: number }[];
  png: string;
  surface: string;
}

interface Surface {
  size: [number, number, number];
  colors: string[];
  columns: { x: number; z: number; y: number; c: number }[];
}

function SchematicTab() {
  const { data, loading, reload } = useAsync<SchemItem[]>(
    () => ResourceService.SchematicList() as unknown as Promise<SchemItem[]>,
    [],
  );
  const [view, setView] = useState<SchemView | null>(null);
  const [surface, setSurface] = useState<Surface | null>(null);
  const [busy, setBusy] = useState(false);
  const [layer, setLayer] = useState(999);
  const [spin, setSpin] = useState(true);

  const rows = data ?? [];

  useEffect(() => {
    if (!view?.surface) {
      setSurface(null);
      return;
    }
    let dead = false;
    fetch(view.surface)
      .then((r) => r.json())
      .then((s: Surface) => {
        if (!dead) {
          setSurface(s);
          setLayer(999);
        }
      })
      .catch(() => toast("体素数据加载失败", "err"));
    return () => {
      dead = true;
    };
  }, [view?.surface]);

  const open = async (path: string) => {
    setBusy(true);
    try {
      const v = (await ResourceService.OpenSchematic(path, 720)) as unknown as SchemView;
      setView(v);
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), "err");
    } finally {
      setBusy(false);
    }
  };

  const pick = async () => {
    const p = await ResourceService.PickSchematic().catch(() => "");
    if (p) open(p);
  };

  return (
    <>
      <div className="page-head row">
        <div>
          <div className="page-title">投影</div>
          <div className="page-note">Litematica / Sponge / 结构文件，点一下解析成体素预览</div>
        </div>
        <div className="grow" />
        <Btn icon={<Ico name="refresh" />} onClick={reload} title="重新扫描" />
        <Btn variant="primary" icon={<Ico name="plus" />} onClick={pick}>
          打开文件
        </Btn>
      </div>

      <div className="schem-wrap">
        <Card className="schem-list" title="文件" extra={<span className="hint small">{rows.length} 个</span>} flush>
          {loading ? (
            <div className="pad center">
              <Spinner />
            </div>
          ) : rows.length === 0 ? (
            <Empty
              compact
              title="还没有投影文件"
              desc="放到 schematics 目录，或点右上角「打开文件」选一个"
              action={<Btn small onClick={pick}>选文件</Btn>}
            />
          ) : (
            <div className="schem-items">
              {rows.map((it) => (
                <div
                  key={it.path}
                  className={"schem-item" + (view?.path === it.path ? " on" : "")}
                  onClick={() => open(it.path)}
                >
                  <Ico name="cube" />
                  <div className="schem-item-main">
                    <div className="schem-item-name">{it.name}</div>
                    <div className="schem-item-sub">{fmtBytes(it.size)}</div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card
          className="schem-view"
          title={
            view ? (
              <span className="schem-title">
                {view.name}
                <span className="tag blue">{view.format}</span>
                {view.truncated && <span className="tag orange">已截断</span>}
              </span>
            ) : (
              "预览"
            )
          }
          extra={
            view ? (
              <>
                <Switch checked={spin} onChange={setSpin} label="自动旋转" />
                <Btn small variant="ghost" onClick={() => ResourceService.Reveal(view.path)}>
                  定位文件
                </Btn>
              </>
            ) : undefined
          }
        >
          {!view ? (
            <Empty title="选一个投影看预览" desc="左侧列出游戏目录里的投影文件，点一下就能解析" />
          ) : busy ? (
            <div className="pad center">
              <Spinner />
            </div>
          ) : (
            <>
              <div className="schem-stage">
                {surface ? (
                  <VoxelView surface={surface} layer={layer} spin={spin} />
                ) : (
                  <div className="pad center">
                    <Spinner />
                  </div>
                )}
              </div>

              <div className="schem-ctl">
                <span className="hint small">高度</span>
                <input
                  type="range"
                  min={0}
                  max={Math.max(0, (surface?.size[1] ?? 1) - 1)}
                  value={layer >= (surface?.size[1] ?? 1) ? (surface?.size[1] ?? 1) - 1 : layer}
                  onChange={(e) => setLayer(Number(e.target.value))}
                />
                <span className="mono small">
                  {layer >= (surface?.size[1] ?? 1) ? "全部" : `${layer + 1} / ${surface?.size[1] ?? 0}`}
                </span>
                <div className="grow" />
                <span className="hint small">
                  {view.size[0]} × {view.size[1]} × {view.size[2]} · {view.blocks} 个方块
                </span>
              </div>

              <div className="schem-stats">
                <div className="stat-col">
                  <div className="stat-title">方块构成</div>
                  <div className="pal-list">
                    {view.palette.slice(0, 10).map((p) => (
                      <div className="pal-row" key={p.name}>
                        <span className="pal-dot" style={{ background: p.color }} />
                        <span className="pal-name">{p.name}</span>
                        <span className="pal-count">{p.count}</span>
                      </div>
                    ))}
                  </div>
                </div>
                <div className="stat-col">
                  <div className="stat-title">等轴测图</div>
                  <img className="schem-png" src={view.png} alt={`${view.name} 预览`} />
                </div>
              </div>
            </>
          )}
        </Card>
      </div>
    </>
  );
}

/** 体素视图：列数据挤成柱子，画家算法排序，鼠标拖动旋转。 */
function VoxelView({
  surface,
  layer,
  spin,
}: {
  surface: Surface;
  layer: number;
  spin: boolean;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const [angle, setAngle] = useState(0.6);
  const drag = useRef<{ x: number; a: number } | null>(null);

  useEffect(() => {
    if (!spin) return;
    let raf = 0;
    const tick = () => {
      setAngle((a) => a + 0.004);
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [spin]);

  useEffect(() => {
    const cv = ref.current;
    if (!cv) return;
    const dpr = window.devicePixelRatio || 1;
    const w = cv.clientWidth;
    const h = cv.clientHeight;
    if (w === 0 || h === 0) return;
    cv.width = Math.round(w * dpr);
    cv.height = Math.round(h * dpr);
    const ctx = cv.getContext("2d");
    if (!ctx) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);

    const [sx, sy, sz] = surface.size;
    const maxY = layer >= sy ? sy : layer + 1;
    const cols = surface.columns.filter((c) => c.y < maxY);
    if (cols.length === 0) return;

    // 自适应缩放：把最大的水平半径塞进画布
    const span = Math.max(sx, sz, 1);
    const tile = Math.max(2.2, Math.min(9, (w * 0.62) / (span * 1.42), (h * 0.52) / (maxY + span * 0.5)));

    const cos = Math.cos(angle);
    const sin = Math.sin(angle);
    const cx = w / 2;
    const cy = h * 0.58;

    const project = (x: number, z: number, y: number) => {
      const rx = x * cos - z * sin;
      const rz = x * sin + z * cos;
      return {
        sx: cx + (rx - rz) * tile * 0.86,
        sy: cy + (rx + rz) * tile * 0.42 - y * tile * 0.92,
        depth: rx + rz,
      };
    };

    const ordered = cols
      .map((c) => ({ ...c, p: project(c.x, c.z, c.y) }))
      .sort((a, b) => a.p.depth - b.p.depth);

    const shade = (hex: string, k: number) => {
      const h = hex.replace("#", "");
      const r = parseInt(h.slice(0, 2), 16) * k;
      const g = parseInt(h.slice(2, 4), 16) * k;
      const b = parseInt(h.slice(4, 6), 16) * k;
      return `rgb(${Math.min(255, r) | 0},${Math.min(255, g) | 0},${Math.min(255, b) | 0})`;
    };

    for (const c of ordered) {
      const color = surface.colors[c.c] ?? "#9a9a9a";
      const px = c.p.sx;
      const py = c.p.sy;
      const tw = tile;
      const th = tile * 0.5;
      const depth = tile * 0.9;

      // 左侧面
      ctx.beginPath();
      ctx.moveTo(px - tw, py);
      ctx.lineTo(px, py + th);
      ctx.lineTo(px, py + th + depth);
      ctx.lineTo(px - tw, py + depth);
      ctx.closePath();
      ctx.fillStyle = shade(color, 0.62);
      ctx.fill();

      // 右侧面
      ctx.beginPath();
      ctx.moveTo(px + tw, py);
      ctx.lineTo(px, py + th);
      ctx.lineTo(px, py + th + depth);
      ctx.lineTo(px + tw, py + depth);
      ctx.closePath();
      ctx.fillStyle = shade(color, 0.8);
      ctx.fill();

      // 顶面
      ctx.beginPath();
      ctx.moveTo(px, py - th);
      ctx.lineTo(px + tw, py);
      ctx.lineTo(px, py + th);
      ctx.lineTo(px - tw, py);
      ctx.closePath();
      ctx.fillStyle = shade(color, 1);
      ctx.fill();
    }
  }, [surface, layer, angle]);

  return (
    <canvas
      ref={ref}
      className="voxel-canvas"
      onMouseDown={(e) => {
        drag.current = { x: e.clientX, a: angle };
      }}
      onMouseMove={(e) => {
        if (!drag.current) return;
        setAngle(drag.current.a + (e.clientX - drag.current.x) * 0.01);
      }}
      onMouseUp={() => {
        drag.current = null;
      }}
      onMouseLeave={() => {
        drag.current = null;
      }}
    />
  );
}
