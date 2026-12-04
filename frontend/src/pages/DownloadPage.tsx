import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { DownloadService, SettingsService } from "../../bindings/slatcl-go";
import LoaderInstallTab from "./LoaderInstallTab";
import { Btn, BusyBlock, Card, CheckBox, Empty, Ico, LazyImg, Modal, Progress, fmtBytes, fmtNum, fmtTime, onEnter, toast, useAsync, useDebounced } from "../ui";

type Cat = "game" | "loader" | "mod" | "modpack" | "resourcepack" | "shader" | "datapack";

interface CatDef {
  id: Cat;
  label: string;
  desc: string;
  icon: string;
  group?: string;
  /** Modrinth 的 project_type */
  mrType: string;
}

/**
 * 下载页左侧分类。
 *
 * 顺序与原版 PCL2 的 PageDownloadLeft 完全一致：
 *   原版游戏 → 「社区资源」分组 → Mod / 整合包 / 数据包 / 资源包 / 光影包
 * 图标取自原版 MyListItem 的 Logo 路径（1024 坐标系），比例才对得上。
 *
 * 「加载器安装」是 Go 版新增的，装在原版游戏之后，不挤占社区资源的位置。
 */
const CATS: CatDef[] = [
  { id: "game", label: "原版游戏", desc: "Mojang 官方清单，装完即可启动", icon: "dl_game", group: "游戏版本", mrType: "" },
  { id: "loader", label: "加载器安装", desc: "Forge · Fabric · NeoForge · OptiFine", icon: "wrench", group: "游戏版本", mrType: "" },
  { id: "mod", label: "Mod", desc: "Modrinth · CurseForge · 自动补前置", icon: "dl_mod", group: "社区资源", mrType: "mod" },
  { id: "modpack", label: "整合包", desc: "一键解包并补全文件", icon: "dl_pack", group: "社区资源", mrType: "modpack" },
  { id: "datapack", label: "数据包", desc: "塞进 datapacks 目录", icon: "dl_data", group: "社区资源", mrType: "datapack" },
  { id: "resourcepack", label: "资源包", desc: "材质与音效", icon: "dl_rpack", group: "社区资源", mrType: "resourcepack" },
  { id: "shader", label: "光影包", desc: "Iris / OptiFine 光影包", icon: "dl_shader", group: "社区资源", mrType: "shader" },
];

interface Prog {
  taskId: string;
  stage: string;
  label: string;
  file: string;
  done: number;
  total: number;
  bytes: number;
  totalBytes: number;
  speed: number;
}

interface VerItem {
  id: string;
  type: string;
  releaseTime: string;
  stable: boolean;
}

interface ManifestRes {
  items: VerItem[];
  installed: string[];
  latest: string;
  mirror: boolean;
}

interface Hit {
  project_id: string;
  slug: string;
  title: string;
  description: string;
  icon_url: string;
  downloads: number;
  follows: number;
  author: string;
  categories: string[];
  project_type: string;
  license: string;
  updated: string;
  source?: string;
}

interface VerFile {
  url: string;
  filename: string;
  size: number;
  primary: boolean;
}

interface ModVer {
  id: string;
  name: string;
  version_number: string;
  version_type: string;
  loaders: string[];
  game_versions: string[];
  date_published: string;
  downloads: number;
  files: VerFile[];
  dependencies: { project_id: string; dependency_type: string }[];
}

interface Target {
  id: string;
  label: string;
  path: string;
  kind: string;
}

/* ------------------------------------------------------------------ */
/*  全局下载任务坞：右下角悬浮按钮 + 任务面板                          */
/* ------------------------------------------------------------------ */

/** 任务坞的全局状态，页面之间共用一份。 */
let dockOpen = false;
const dockListeners = new Set<(v: boolean) => void>();

function useDockOpen() {
  const [open, setOpen] = useState(dockOpen);
  useEffect(() => {
    const fn = (v: boolean) => setOpen(v);
    dockListeners.add(fn);
    return () => {
      dockListeners.delete(fn);
    };
  }, []);
  const set = (v: boolean) => {
    dockOpen = v;
    dockListeners.forEach((fn) => fn(v));
  };
  return [open, set] as const;
}

interface Task {
  id: string;
  label: string;
  file: string;
  done: number;
  total: number;
  bytes: number;
  totalBytes: number;
  speed: number;
}

function DownloadDock() {
  const [open, setOpen] = useDockOpen();
  const [tasks, setTasks] = useState<Task[]>([]);
  const [done, setDone] = useState<string[]>([]);

  useEffect(() => {
    const off1 = Events.On("dl:progress", (ev) => {
      const p = ev.data as Prog;
      if (!p) return;
      setTasks((prev) => {
        const id = p.taskId || p.label || "task";
        const next = prev.filter((t) => t.id !== id);
        next.push({
          id,
          label: p.label || "下载中",
          file: p.file || "",
          done: p.done,
          total: p.total,
          bytes: p.bytes,
          totalBytes: p.totalBytes,
          speed: p.speed,
        });
        return next;
      });
    });
    const off2 = Events.On("dl:done", (ev) => {
      const d = ev.data as { ok: boolean; error?: string; id?: string };
      setTasks((prev) => prev.filter((t) => t.id !== (d.id ?? "")));
      setDone((prev) => [d.id ?? "任务", ...prev].slice(0, 8));
    });
    return () => {
      off1();
      off2();
    };
  }, []);

  const total = tasks.reduce((n, t) => n + (t.totalBytes || 0), 0);
  const got = tasks.reduce((n, t) => n + (t.bytes || 0), 0);
  const pct = total > 0 ? Math.min(100, (got / total) * 100) : 0;
  const speed = tasks.reduce((n, t) => n + (t.speed || 0), 0);

  if (tasks.length === 0 && !open) return null;

  return (
    <>
      <button
        className={"dl-dock" + (open ? " open" : "")}
        onClick={() => setOpen(!open)}
        title={open ? "收起下载任务" : "下载任务"}
      >
        <svg className="dl-dock-ring" viewBox="0 0 36 36" aria-hidden="true">
          <circle className="dl-dock-track" cx="18" cy="18" r="15.5" />
          <circle
            className="dl-dock-fill"
            cx="18"
            cy="18"
            r="15.5"
            style={{ strokeDasharray: 97.4, strokeDashoffset: 97.4 * (1 - pct / 100) }}
          />
        </svg>
        <Ico name="download" size={16} />
        {tasks.length > 0 && <span className="dl-dock-badge">{tasks.length}</span>}
      </button>

      {open && (
        <div className="dl-panel">
          <div className="dl-panel-hd">
            <span className="card-title">下载任务</span>
            <div className="grow" />
            {speed > 0 && <span className="hint small">{fmtBytes(speed)}/s</span>}
            <Btn small variant="ghost" onClick={() => setOpen(false)} title="收起">
              <Ico name="x" size={12} />
            </Btn>
          </div>
          <div className="dl-panel-bd">
            {tasks.length === 0 && done.length === 0 && (
              <div className="hint small" style={{ padding: "10px 2px" }}>
                当前没有下载任务。
              </div>
            )}
            {tasks.map((t) => (
              <div className="dl-task" key={t.id}>
                <Progress
                  value={t.total > 0 ? t.done : t.bytes}
                  total={t.total > 0 ? t.total : t.totalBytes}
                  label={
                    <span>
                      {t.label}
                      {t.file && <span className="muted"> · {t.file}</span>}
                    </span>
                  }
                  right={<span className="muted">{fmtBytes(t.bytes)}</span>}
                />
                <Btn
                  small
                  variant="ghost"
                  onClick={() => DownloadService.Cancel(t.id).catch(() => {})}
                >
                  取消
                </Btn>
              </div>
            ))}
            {done.map((d, i) => (
              <div className="dl-done" key={d + "-" + i}>
                <Ico name="check" size={12} />
                <span className="ellipsis">{d}</span>
              </div>
            ))}
          </div>
        </div>
      )}
    </>
  );
}

/* ------------------------------------------------------------------ */
/*  资源中心页面外壳                                                    */
/* ------------------------------------------------------------------ */

/**
 * 版本类型 → 原版 Minecraft 方块图标，映射自 PCL2 `ModDownloadLib.cs:868`：
 * release=草方块 / snapshot=命令方块 / special=金块 / 其余=圆石。
 */
function versionBlock(type: string): string {
  if (type === "release") return "/icons/Grass.png";
  if (type === "snapshot") return "/icons/CommandBlock.png";
  if (type === "special") return "/icons/GoldBlock.png";
  return "/icons/CobbleStone.png";
}

export default function DownloadPage() {
  // 上次停留的分类会被记住，重开程序接着看
  const [cat, setCat] = useState<Cat>("game");
  useEffect(() => {
    SettingsService.All()
      .then((all) => {
        const v = all?.DownloadCat;
        if (v && CATS.some((c) => c.id === v)) setCat(v as Cat);
      })
      .catch(() => {});
  }, []);
  useEffect(() => {
    SettingsService.Set("DownloadCat", cat).catch(() => {});
  }, [cat]);
  const [counts, setCounts] = useState<Record<string, number>>({});

  // 侧栏计数：已安装的版本数由 Manifest 顺带带出来
  const { data: mf } = useAsync<ManifestRes>(
    () => DownloadService.ManifestAll(true) as unknown as Promise<ManifestRes>,
    [],
  );
  useEffect(() => {
    if (!mf) return;
    setCounts((c) => ({ ...c, game: mf.installed?.length ?? 0 }));
  }, [mf]);

  // 社区资源计数：直接显示各分类下真实有多少条，
  // 避免用户以为资源很少（实际 Mod 有九万多个）。
  useEffect(() => {
    let alive = true;
    DownloadService.ResourceCounts()
      .then((r) => {
        if (!alive || !r) return;
        setCounts((c) => ({
          ...c,
          mod: r.mod,
          modpack: r.modpack,
          resourcepack: r.resourcepack,
          shader: r.shader,
          datapack: r.datapack,
        }));
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);

  return (
    <div className="page-split">
      <aside className="page-nav">
        {CATS.map((c, i) => (
          <div key={c.id}>
            {c.group && (i === 0 || CATS[i - 1].group !== c.group) && (
              <div className="group-title">{c.group}</div>
            )}
            <div
              className={"li nav-item" + (cat === c.id ? " active" : "")}
              title={c.desc}
              onClick={() => setCat(c.id)}
            >
              <Ico name={c.icon} size={14} />
              <span className="nav-item-text">{c.label}</span>
              {counts[c.id] ? <span className="nav-item-count">{fmtNum(counts[c.id])}</span> : null}
            </div>
          </div>
        ))}
        <div style={{ flex: 1 }} />
        <div className="nav-note">
          版本与资源走国内镜像
          <br />
          模组来自 Modrinth 与 CurseForge
        </div>
      </aside>
      <div className="page-main">
        {cat === "game" ? (
          <GameTab />
        ) : cat === "loader" ? (
          <LoaderInstallTab />
        ) : (
          <ProjectTab key={cat} ptype={cat} />
        )}
      </div>
      <DownloadDock />
    </div>
  );
}

/* ------------------------------------------------------------------ */
/*  游戏版本：分组折叠                                                  */
/* ------------------------------------------------------------------ */

interface Group {
  id: string;
  label: string;
  tip: string;
  types: string[];
}

/* net 版每个资源类型都有自己的一套分类清单（PageDownloadMod /
   PageDownloadPack / PageDownloadDataPack / PageDownloadResourcePack /
   PageDownloadShader 的 ComboBoxItem），这里原样搬过来。 */
const TYPE_CATEGORIES: Record<string, { value: string; label: string }[]> = {
  mod: [
    { value: "worldgen", label: "世界元素" },
    { value: "biomes", label: "生物群系" },
    { value: "dimensions", label: "维度" },
    { value: "ores", label: "矿物与资源" },
    { value: "structures", label: "天然结构" },
    { value: "technology", label: "科技" },
    { value: "transport", label: "管道与物流" },
    { value: "automation", label: "自动化" },
    { value: "energy", label: "能源" },
    { value: "redstone", label: "红石" },
    { value: "food", label: "食物与烹饪" },
    { value: "agriculture", label: "农业" },
    { value: "game-mechanics", label: "游戏机制" },
    { value: "transportation", label: "运输" },
    { value: "storage", label: "仓储" },
    { value: "magic", label: "魔法" },
    { value: "adventure", label: "冒险" },
    { value: "decoration", label: "装饰" },
    { value: "mobs", label: "生物" },
    { value: "utility", label: "实用" },
    { value: "equipment", label: "装备与工具" },
    { value: "creative", label: "创造模式" },
    { value: "optimization", label: "性能优化" },
    { value: "info", label: "信息显示" },
    { value: "social", label: "服务器" },
    { value: "library", label: "支持库" },
  ],
  modpack: [
    { value: "multiplayer", label: "多人" },
    { value: "optimization", label: "性能优化" },
    { value: "challenging", label: "硬核" },
    { value: "combat", label: "战斗" },
    { value: "quests", label: "任务" },
    { value: "technology", label: "科技" },
    { value: "magic", label: "魔法" },
    { value: "adventure", label: "冒险" },
    { value: "kitchen-sink", label: "水槽包" },
    { value: "exploration", label: "探索" },
    { value: "minigame", label: "小游戏" },
    { value: "scifi", label: "科幻" },
    { value: "skyblock", label: "空岛" },
    { value: "vanilla-like", label: "原版改良" },
    { value: "ftb", label: "FTB" },
    { value: "map-based", label: "基于地图" },
    { value: "lightweight", label: "轻量整合" },
    { value: "heavy", label: "大型整合" },
  ],
  datapack: [
    { value: "worldgen", label: "世界元素" },
    { value: "technology", label: "科技" },
    { value: "game-mechanics", label: "游戏机制" },
    { value: "transportation", label: "运输" },
    { value: "storage", label: "仓储" },
    { value: "magic", label: "魔法" },
    { value: "adventure", label: "冒险" },
    { value: "fantasy", label: "幻想" },
    { value: "decoration", label: "装饰" },
    { value: "mobs", label: "生物" },
    { value: "utility", label: "实用" },
    { value: "equipment", label: "装备与工具" },
    { value: "optimization", label: "性能优化" },
    { value: "social", label: "服务器" },
    { value: "library", label: "支持库" },
    { value: "modded", label: "Mod 相关" },
  ],
  resourcepack: [
    { value: "vanilla-like", label: "原版风" },
    { value: "realistic", label: "写实风" },
    { value: "modern", label: "现代风" },
    { value: "medieval", label: "中世纪" },
    { value: "steampunk", label: "蒸汽朋克" },
    { value: "themed", label: "主题化" },
    { value: "simplistic", label: "简洁" },
    { value: "decoration", label: "装饰" },
    { value: "combat", label: "战斗" },
    { value: "utility", label: "实用" },
    { value: "tweaks", label: "改良" },
    { value: "cursed", label: "鬼畜" },
    { value: "entities", label: "含实体" },
    { value: "audio", label: "含声音" },
    { value: "fonts", label: "含字体" },
    { value: "models", label: "含模型" },
    { value: "locale", label: "含语言" },
    { value: "gui", label: "含 UI" },
    { value: "core-shaders", label: "核心着色器" },
    { value: "animated", label: "动态效果" },
    { value: "modded", label: "兼容 Mod" },
    { value: "8x-", label: "8x 或更低" },
    { value: "16x", label: "16x" },
    { value: "32x", label: "32x" },
    { value: "48x", label: "48x" },
    { value: "64x", label: "64x" },
    { value: "128x", label: "128x" },
    { value: "256x", label: "256x" },
    { value: "512x+", label: "512x 或更高" },
  ],
  shader: [
    { value: "vanilla-like", label: "原版风" },
    { value: "fantasy", label: "幻想风" },
    { value: "realistic", label: "写实风" },
    { value: "semi-realistic", label: "半写实风" },
    { value: "cartoon", label: "卡通风" },
    { value: "colored-lighting", label: "彩色光照" },
    { value: "path-tracing", label: "路径追踪" },
    { value: "pbr", label: "PBR" },
    { value: "reflections", label: "反射" },
    { value: "potato", label: "极低" },
    { value: "low", label: "低" },
    { value: "medium", label: "中" },
    { value: "high", label: "高" },
    { value: "vanilla", label: "原版可用" },
    { value: "iris", label: "Iris" },
    { value: "optifine", label: "OptiFine" },
  ],
};

const GROUPS: Group[] = [
  { id: "release", label: "正式版", tip: "稳定版本，推荐日常使用", types: ["release"] },
  { id: "snapshot", label: "预览版", tip: "开发中的版本，可能有 bug", types: ["snapshot"] },
  { id: "old", label: "远古版", tip: "很早以前的版本，留着做怀旧", types: ["old_alpha", "old_beta"] },
];

function GameTab() {
  // 原版 PCL 的 DownloadVersion：mirror=尽量镜像 / official=优先官方 / auto=跟随全局。
  // 设置页保存后，下载页必须据此决定是否走国内镜像，否则用户改了没反应。
  const [mirror, setMirror] = useState(true);
  useEffect(() => {
    SettingsService.All()
      .then((all) => {
        const v = all?.DownloadVersion ?? all?.DownloadSource;
        if (v === "official" || v === "mojang") setMirror(false);
        else if (v === "mirror") setMirror(true);
      })
      .catch(() => {});
  }, []);
  const toggleMirror = (v: boolean) => {
    setMirror(v);
    SettingsService.Set("DownloadVersion", v ? "mirror" : "official").catch(() => {});
  };
  const [q, setQ] = useState("");
  const dq = useDebounced(q, 200);
  const [busyId, setBusyId] = useState("");
  // 默认全折叠：快照七百多条，铺开就没法看了
  const [open, setOpen] = useState<Record<string, boolean>>({});

  const { data, loading, reload } = useAsync<ManifestRes>(
    () => DownloadService.ManifestAll(mirror) as unknown as Promise<ManifestRes>,
    [mirror],
  );

  useEffect(() => {
    const off2 = Events.On("dl:done", (ev) => {
      const d = ev.data as { ok: boolean; error?: string; id: string };
      setBusyId("");
      if (d.ok) {
        toast(`${d.id} 安装完成`, "ok");
        reload();
      } else {
        toast(`${d.id} 安装失败：${d.error ?? "未知错误"}`, "err");
      }
    });
    return () => {
      off2();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const installed = useMemo(() => new Set(data?.installed ?? []), [data]);

  const rows = useMemo(() => {
    const list = data?.items ?? [];
    const k = dq.trim().toLowerCase();
    return k ? list.filter((v) => v.id.toLowerCase().includes(k)) : list;
  }, [data, dq]);

  const groups = useMemo(() => {
    return GROUPS.map((g) => ({
      ...g,
      items: rows.filter((v) => g.types.includes(v.type)),
    })).filter((g) => g.items.length > 0);
  }, [rows]);

  const install = async (v: VerItem) => {
    if (busyId) return;
    setBusyId(v.id);
    try {
      await DownloadService.Install({
        gameDir: "",
        id: v.id,
        mirror: mirror,
        threads: 16,
        skipAssets: false,
        maxAssets: 0,
      } as never);
    } catch (e) {
      setBusyId("");
      toast(e instanceof Error ? e.message : String(e), "err");
    }
  };

  return (
    <>
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">游戏版本</div>
          <div className="page-note">
            全部版本都在这里，分类折叠着放。库、资源、日志配置会一并补齐，装完直接能启动。
          </div>
        </div>
        <div className="grow" />
        <CheckBox checked={mirror} onChange={toggleMirror} label="国内镜像" />
        <Btn icon={<Ico name="refresh" />} onClick={reload} title="刷新清单" />
      </div>

      {/* 最新版本：对齐参考图顶部两张卡片 */}
      {!loading && (data?.latest || (data?.items ?? []).length > 0) && (
        <Card title="最新版本" className="latest-card">
          <div className="latest-grid">
            {(() => {
              const items = data?.items ?? [];
              const rel = items.find((v) => v.type === "release");
              const snap = items.find((v) => v.type === "snapshot");
              return [
                rel && { v: rel, label: "最新正式版", icon: versionBlock(rel.type) },
                snap && { v: snap, label: "最新预览版", icon: versionBlock(snap.type) },
              ]
                .filter(Boolean)
                .map((entry) => {
                  const e = entry as { v: VerItem; label: string; icon: string };
                  const has = installed.has(e.v.id);
                  return (
                    <div className="latest-item" key={e.v.id}>
                      <span className="latest-ico">
                        <img className="version-block" src={e.icon} alt="" draggable={false} />
                      </span>
                      <div className="latest-main">
                        <div className="latest-ver">
                          {e.v.id}
                          {has && <span className="tag green"><Ico name="check" size={11} /> 已安装</span>}
                        </div>
                        <div className="latest-desc">
                          {e.label}，发布于 {fmtTime(e.v.releaseTime)}
                        </div>
                      </div>
                      <Btn
                        small
                        variant={has ? "ghost" : "primary"}
                        disabled={!!busyId}
                        onClick={() => install(e.v)}
                      >
                        {busyId === e.v.id ? "安装中" : has ? "重装" : "安装"}
                      </Btn>
                    </div>
                  );
                });
            })()}
          </div>
        </Card>
      )}

      <Card
        title={
          <span>
            版本清单 <span className="muted">· {rows.length} 个</span>
          </span>
        }
        extra={
          <div className="searchbox">
            <Ico name="search" />
            <input
              value={q}
              placeholder="搜版本号，例如 1.20"
              onChange={(e) => setQ(e.target.value)}
              spellCheck={false}
            />
          </div>
        }
        flush
      >
        {loading ? (
          <BusyBlock label="正在获取版本清单" />
        ) : rows.length === 0 ? (
          <Empty title="没有匹配的版本" desc="换个关键词试试" compact />
        ) : (
          <div className="vlist">
            {groups.map((g) => {
              const expanded = open[g.id] ?? false;
              return (
                <div className="vgroup" key={g.id}>
                  <div
                    className={"vgroup-head" + (expanded ? " open" : "")}
                    onClick={() => setOpen((o) => ({ ...o, [g.id]: !expanded }))}
                    title={g.tip}
                  >
                    <Ico name="chevron" size={12} />
                    <span className="vgroup-title">{g.label}</span>
                    <span className="vgroup-count">{g.items.length}</span>
                    <span className="grow" />
                    <span className="vgroup-tip">{g.tip}</span>
                  </div>
                  {expanded && (
                    <div className="vgroup-body">
                      {g.items.map((v) => {
                        const has = installed.has(v.id);
                        return (
                          <div className="vrow" key={v.id}>
                            <div className="vrow-main">
                              <img className="version-block" src={versionBlock(v.type)} alt="" draggable={false} />
                              <span className="vrow-id">{v.id}</span>
                              {v.type === "release" && <span className="tag blue">正式版</span>}
                              {v.type === "snapshot" && <span className="tag">快照</span>}
                              {(v.type === "old_alpha" || v.type === "old_beta") && (
                                <span className="tag orange">旧版</span>
                              )}
                              {v.id === data?.latest && <span className="tag green">最新</span>}
                              {has && (
                                <span className="tag green">
                                  <Ico name="check" size={11} /> 已安装
                                </span>
                              )}
                            </div>
                            <div className="vrow-time">{fmtTime(v.releaseTime)}</div>
                            <Btn
                              small
                              variant={has ? "ghost" : "primary"}
                              disabled={!!busyId}
                              onClick={() => install(v)}
                            >
                              {busyId === v.id ? "安装中" : has ? "重装" : "安装"}
                            </Btn>
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </Card>
    </>
  );
}

/* ------------------------------------------------------------------ */
/*  在线资源                                                            */
/* ------------------------------------------------------------------ */

function ProjectTab({ ptype }: { ptype: Cat }) {
  // 表单用即时值 + 提交值两层，点「搜索」才真正发请求
  const [name, setName] = useState("");
  const [source, setSource] = useState("");
  const [version, setVersion] = useState("");
  const [category, setCategory] = useState("");
  const [q, setQ] = useState("");
  const [loader, setLoader] = useState("");
  const [gv, setGv] = useState("");
  const [detail, setDetail] = useState<Hit | null>(null);

  // 分页：累计已加载的结果，「加载更多」按 offset 追加
  // 每页拉 100 条：后端会把额度平分给 Modrinth 与 CurseForge（各 50，正好都在
  // 各自的单页上限内），合并去重后单页能出更多，翻页次数更少。
  const PAGE = 100;
  const [loaded, setLoaded] = useState<Hit[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [error, setError] = useState("");
  const reqRef = useRef(0);

  const def = CATS.find((c) => c.id === ptype)!;

  const fetchPage = useCallback(
    async (offset: number, append: boolean) => {
      const req = ++reqRef.current;
      if (append) setLoadingMore(true);
      else setLoading(true);
      setError("");
      try {
        const r = (await DownloadService.Search(
          q,
          def.mrType,
          loader,
          gv.trim(),
          PAGE,
          offset,
        )) as unknown as { hits: Hit[]; total_hits: number };
        if (req !== reqRef.current) return;
        const list = Array.isArray(r?.hits) ? r.hits : [];
        setTotal(r?.total_hits ?? 0);
        setLoaded((prev) => (append ? [...prev, ...list] : list));
      } catch (e) {
        if (req === reqRef.current) setError(String(e));
      } finally {
        if (req === reqRef.current) {
          setLoading(false);
          setLoadingMore(false);
        }
      }
    },
    [q, def.mrType, loader, gv],
  );

  // 筛选条件变化 → 重新拉第一页
  useEffect(() => {
    void fetchPage(0, false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [q, def.mrType, loader, gv]);

  const loadMore = () => void fetchPage(loaded.length, true);
  const reload = () => void fetchPage(0, false);

  // 来源与类型在客户端过滤：两个源后端已合并，这里按标签筛
  const hits = useMemo(() => {
    let list = loaded;
    if (source) list = list.filter((h) => (h.source || "Modrinth") === source);
    if (category) list = list.filter((h) => h.categories.includes(category));
    return list;
  }, [loaded, source, category]);

  const doSearch = () => {
    setQ(name.trim());
    setLoader(version);
    setGv("");
  };
  const reset = () => {
    setName("");
    setSource("");
    setVersion("");
    setCategory("");
    setQ("");
    setLoader("");
    setGv("");
  };

  // 固定清单是主选，实际搜到的分类补在后面，避免有些分类搜到了却选不了
  const catOptions = useMemo(() => {
    const base = TYPE_CATEGORIES[ptype] ?? [];
    const known = new Set(base.map((c) => c.value));
    const extra: { value: string; label: string }[] = [];
    loaded.forEach((h) =>
      h.categories.slice(0, 8).forEach((c) => {
        if (!known.has(c) && !extra.some((e) => e.value === c)) {
          extra.push({ value: c, label: CAT_LABEL[c] ?? c });
        }
      }),
    );
    return [...base, ...extra];
  }, [ptype, loaded]);


  return (
    <>
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">{def.label}</div>
          <div className="page-note">{def.desc}</div>
        </div>
        <div className="grow" />
        {total > 0 ? <span className="hint small">共 {fmtNum(total)} 个结果，已显示 {loaded.length}</span> : null}
      </div>

      <Card className="filter-card search-form-card">
        <div className="search-form">
          <label className="search-field">
            <span className="sf-label">名称</span>
            <div className="searchbox">
              <Ico name="search" />
              <input
                value={name}
                placeholder="搜索 Mod 名称"
                onChange={(e) => setName(e.target.value)}
                onKeyDown={onEnter(doSearch)}
                spellCheck={false}
              />
            </div>
          </label>
          <label className="search-field">
            <span className="sf-label">来源</span>
            <select className="select" value={source} onChange={(e) => setSource(e.target.value)}>
              <option value="">全部</option>
              <option value="CurseForge">CurseForge</option>
              <option value="Modrinth">Modrinth</option>
            </select>
          </label>
          <label className="search-field">
            <span className="sf-label">版本</span>
            <select className="select" value={version} onChange={(e) => setVersion(e.target.value)}>
              <option value="">全部（也可自行输入）</option>
              <option value="26.2">26.2</option>
              <option value="26.1">26.1</option>
              <option value="1.21.11">1.21.11</option>
              <option value="1.21.8">1.21.8</option>
              <option value="1.21.4">1.21.4</option>
              <option value="1.21.1">1.21.1</option>
              <option value="1.20.1">1.20.1</option>
              <option value="1.19.2">1.19.2</option>
              <option value="1.18.2">1.18.2</option>
              <option value="1.16.5">1.16.5</option>
              <option value="1.12.2">1.12.2</option>
              <option value="1.7.10">1.7.10</option>
            </select>
          </label>
          <label className="search-field">
            <span className="sf-label">类型</span>
            <select className="select" value={category} onChange={(e) => setCategory(e.target.value)}>
              <option value="">全部</option>
              {catOptions.map((c) => (
                <option key={c.value} value={c.value}>
                  {c.label}
                </option>
              ))}
            </select>
          </label>
          <div className="search-acts">
            <Btn variant="primary" icon={<Ico name="search" />} onClick={doSearch}>搜索</Btn>
            <Btn variant="ghost" onClick={reset}>重置条件</Btn>
            {ptype === "modpack" && (
              <Btn
                variant="ghost"
                icon={<Ico name="folder" />}
                onClick={async () => {
                  const p = await DownloadService.PickPack().catch(() => "");
                  if (!p) return;
                  try {
                    const r = await DownloadService.InstallMrpack("", p, "");
                    if (r) {
                      toast(
                        `已安装 ${r.name}（${r.files} 个文件，${r.overrides} 个覆盖文件）` +
                          (r.minecraft ? `，需要 Minecraft ${r.minecraft}` : ""),
                        "ok",
                      );
                    }
                  } catch (e) {
                    toast(String(e), "err");
                  }
                }}
                title="从本地 .mrpack 文件安装"
              >
                安装已有整合包
              </Btn>
            )}
          </div>
        </div>
        {ptype === "modpack" && (
          <div className="filter-row">
            <Btn
              variant="ghost"
              icon={<Ico name="folder" />}
              onClick={async () => {
                const p = await DownloadService.PickPack().catch(() => "");
                if (!p) return;
                const r = await DownloadService.InstallMrpack("", p, "").catch((e) => {
                  toast(String(e), "err");
                  return null;
                });
                if (r) {
                  toast(
                    `已安装 ${r.name}（${r.files} 个文件，${r.overrides} 个覆盖文件）` +
                      (r.minecraft ? `，需要 Minecraft ${r.minecraft}` : ""),
                    "ok",
                  );
                }
              }}
            >
              从本地 .mrpack 安装
            </Btn>
            <span className="hint small">
              本地安装会先铺 overrides，再按清单下载；加载器需要你另外装一次
            </span>
          </div>
        )}
      </Card>

      {loading ? (
        <BusyBlock label="正在获取 Mod 列表" />
      ) : error ? (
        <Empty title="取不到数据" desc={error} action={<Btn onClick={reload}>重试</Btn>} />
      ) : hits.length === 0 ? (
        <Empty title="没有结果" desc="换个关键词，或清空筛选条件" />
      ) : (
        <div className="hit-list stack-in">
          {hits.map((h, hi) => (
            <button key={h.project_id} className="hit" style={{ ["--i" as string]: hi }} onClick={() => setDetail(h)}>
              <LazyImg
                className="hit-ico"
                src={h.icon_url}
                alt={h.title}
                fallback={<Ico name="cube" size={20} />}
              />
              <div className="hit-main">
                <div className="hit-title">
                  {h.title}
                  <span className="hit-alias"> | {h.author}</span>
                </div>
                <div className="hit-desc">{h.description}</div>
                <div className="hit-meta">
                  {h.categories.slice(0, 3).map((c) => (
                    <span className="tag" key={c}>{CAT_LABEL[c] ?? c}</span>
                  ))}
                </div>
                <div className="hit-foot">
                  <span><Ico name="download" size={12} /> {fmtNum(h.downloads)}</span>
                  <span><Ico name="arrowUp" size={12} /> {fmtTime(h.updated)}</span>
                  <span className="hit-source"><Ico name="globe" size={12} /> {h.source === "CurseForge" ? "CurseForge" : "Modrinth"}</span>
                </div>
              </div>
            </button>
          ))}
        </div>
      )}

      {/* 加载更多：按 offset 追加下一页，PCL 式分页 */}
      {!loading && !error && loaded.length > 0 && (
        <div className="load-more-row">
          {loadingMore ? (
            <BusyBlock label="正在加载更多" />
          ) : loaded.length < total ? (
            <Btn onClick={loadMore} icon={<Ico name="arrowDown" size={13} />}>加载更多</Btn>
          ) : (
            <span className="hint small">已经到底了 · 共 {loaded.length} 个结果</span>
          )}
        </div>
      )}

      {/* net 版 PageResource 底部的翻页按钮组：首页 / 上一页 / 下一页 */}
      {!loading && loaded.length > 0 && (
        <div className="page-pager">
          <Btn
            small
            disabled={loaded.length <= PAGE}
            icon={<Ico name="back" size={12} />}
            onClick={() => {
              setLoaded([]);
              void fetchPage(0, false);
            }}
            title="回到第一页"
          >
            首页
          </Btn>
          <span className="hint small">
            已显示 {loaded.length} / {total > 0 ? fmtNum(total) : "?"}
          </span>
          <Btn
            small
            disabled={loaded.length >= total || loadingMore}
            icon={<Ico name="arrowDown" size={12} />}
            onClick={loadMore}
            title="加载下一页"
          >
            下一页
          </Btn>
        </div>
      )}

      {detail && (
        <DetailModal hit={detail} ptype={ptype} loader={loader} gv={gv} onClose={() => setDetail(null)} />
      )}
    </>
  );
}

/* Modrinth 分类的中文名 */
const CAT_LABEL: Record<string, string> = {
  technology: "科技",
  utility: "实用",
  gameplay: "玩法",
  worldgen: "世界生成",
  optimization: "优化",
  decoration: "装饰",
  "realistic": "写实",
  fantasy: "幻想",
  "adventure": "冒险",
  cursed: "诅咒",
  armor: "护甲",
  weapons: "武器",
  blocks: "方块",
  recipes: "配方",
  libraries: "依赖库",
  fabric: "Fabric",
  forge: "Forge",
  neoforge: "NeoForge",
  quilt: "Quilt",
  entities: "实体",
  "entity-animations": "实体动画",
  screens: "界面",
  "textures": "材质",
  shaders: "光影",
  "resource-pack": "资源包",
  "data-pack": "数据包",
  "game-mechanics": "玩法机制",
  "social": "社交",
  "misc": "杂项",
  "plugin": "插件",
};

/* ------------------------------------------------------------------ */
/*  详情弹窗                                                            */
/* ------------------------------------------------------------------ */

function DetailModal({
  hit,
  ptype,
  loader,
  gv,
  onClose,
}: {
  hit: Hit;
  ptype: Cat;
  loader: string;
  gv: string;
  onClose: () => void;
}) {
  const [proj, setProj] = useState<{
    body: string;
    title: string;
    downloads: number;
    follows: number;
    license: string;
    updated: string;
    categories: string[];
  } | null>(null);
  const [vers, setVers] = useState<ModVer[]>([]);
  const [loading, setLoading] = useState(true);
  const [installing, setInstalling] = useState("");
  const [targets, setTargets] = useState<Target[]>([]);
  const [target, setTarget] = useState("");
  const [showAll, setShowAll] = useState(false);

  useEffect(() => {
    let dead = false;
    setLoading(true);
    Promise.all([
      DownloadService.Project(hit.project_id) as unknown as Promise<{
        body: string;
        title: string;
        downloads: number;
        follows: number;
        license: string;
        updated: string;
        categories: string[];
      }>,
      DownloadService.ProjectVersions(hit.project_id, loader, gv.trim()) as unknown as Promise<ModVer[]>,
      DownloadService.Targets() as unknown as Promise<Target[]>,
    ])
      .then(([p, v, t]) => {
        if (dead) return;
        setProj(p);
        setVers(Array.isArray(v) ? v : []);
        const list = Array.isArray(t) ? t : [];
        setTargets(list);
        if (list.length > 0) setTarget(list[0].id);
      })
      .catch(() => {})
      .finally(() => !dead && setLoading(false));
    return () => {
      dead = true;
    };
  }, [hit.project_id, loader, gv]);

  const install = async (v: ModVer) => {
    setInstalling(v.id);
    try {
      if (ptype === "modpack") {
        const r = await DownloadService.InstallModpack(hit.project_id, loader, gv.trim(), target);
        toast(r ? `已安装 ${r.name}，${r.files} 个文件` : "完成", "ok");
      } else {
        const files = await DownloadService.InstallProject({
          gameDir: "",
          projectId: hit.project_id,
          projectType: ptype === "shader" ? "shader" : ptype,
          loader,
          gameVersion: gv.trim(),
          withDeps: true,
          mirror: false,
          targetVersion: target,
        } as never);
        const n = Array.isArray(files) ? files.length : 0;
        toast(`已安装 ${n} 个文件${n > 1 ? "（含前置）" : ""}`, "ok");
      }
      onClose();
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), "err");
    } finally {
      setInstalling("");
    }
  };

  const body = cleanBody(proj?.body ?? "");
  const shown = showAll ? vers : vers.slice(0, 8);

  return (
    <Modal
      open
      title={
        <span className="modal-title-row">
          <LazyImg
            className="hit-ico"
            src={hit.icon_url}
            alt={hit.title}
            fallback={<Ico name="cube" size={20} />}
          />
          <span className="modal-title-text ellipsis">{hit.title}</span>
        </span>
      }
      onClose={onClose}
      width={760}
      footer={
        <>
          <span className="hint small grow">
            {vers.length > 0 ? `${vers.length} 个可选版本` : "没有匹配版本，可清空筛选再看"}
          </span>
          <Btn variant="ghost" onClick={onClose}>
            关闭
          </Btn>
        </>
      }
    >
      {loading ? (
        <BusyBlock label="正在获取版本信息" />
      ) : (
        <>
          <div className="proj-head">
            <div className="proj-meta">
              <div className="proj-author">
                <Ico name="person" size={12} />
                {hit.author}
              </div>
              <div className="proj-stats">
                <span>
                  <Ico name="download" size={12} />
                  {fmtNum(proj?.downloads ?? hit.downloads)} 次下载
                </span>
                <span>
                  <Ico name="check" size={12} />
                  {fmtNum(proj?.follows ?? hit.follows)} 人关注
                </span>
                <span>
                  <Ico name="clock" size={12} />
                  {fmtTime(proj?.updated || hit.updated)}
                </span>
                <span>
                  <Ico name="box" size={12} />
                  {proj?.license || hit.license || "未标注协议"}
                </span>
              </div>
              <div className="proj-cats">
                {(proj?.categories ?? hit.categories).map((c) => (
                  <span className="tag" key={c}>
                    {CAT_LABEL[c] ?? c}
                  </span>
                ))}
              </div>
            </div>
          </div>

          {body && <div className="detail-body">{body.slice(0, 1200)}</div>}

          {targets.length > 0 && (
            <div className="target-row">
              <span className="hint small">安装到</span>
              <select
                className="select"
                value={target}
                onChange={(e) => setTarget(e.target.value)}
                title="装到哪个版本目录，各版本互不干扰"
              >
                {targets.map((t) => (
                  <option key={t.kind + t.id} value={t.id}>
                    {t.label}
                    {t.kind === "version" ? "（版本）" : ""}
                  </option>
                ))}
              </select>
              <span className="hint small">
                装进该版本的独立目录，其它版本不受影响
              </span>
            </div>
          )}

          <div className="detail-vers">
            {shown.map((v) => {
              const req = v.dependencies?.filter((d) => d.dependency_type === "required") ?? [];
              return (
                <div className="ver-item" key={v.id}>
                  <div className="ver-main">
                    <div className="ver-name">{v.version_number || v.name}</div>
                    <div className="ver-sub">
                      {v.game_versions.slice(0, 4).join(" / ") || "通用"}
                      {v.loaders.length > 0 && ` · ${v.loaders.join("/")}`}
                      {v.date_published && ` · ${fmtTime(v.date_published)}`}
                      {req.length > 0 && (
                        <span className="tag orange">{req.length} 个必需前置</span>
                      )}
                    </div>
                  </div>
                  <Btn
                    small
                    variant="primary"
                    disabled={!!installing}
                    onClick={() => install(v)}
                    icon={<Ico name="download" size={12} />}
                  >
                    {installing === v.id ? "安装中…" : "安装"}
                  </Btn>
                </div>
              );
            })}
            {vers.length === 0 && (
              <Empty title="没有可选版本" desc="把游戏版本或加载器清空再试" compact />
            )}
            {vers.length > 8 && (
              <div className="ver-more">
                <Btn variant="ghost" small onClick={() => setShowAll(!showAll)}>
                  {showAll ? "收起" : `展开全部 ${vers.length} 个版本`}
                </Btn>
              </div>
            )}
          </div>
        </>
      )}
    </Modal>
  );
}

/** Modrinth 的简介是 HTML，剥掉标签留下可读文字。 */
function cleanBody(raw: string): string {
  let s = raw
    .replace(/<img[^>]*>/gi, "")
    .replace(/<br\s*\/?>/gi, "\n")
    .replace(/<\/(p|div|li|h[1-6])>/gi, "\n")
    .replace(/<[^>]+>/g, "")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/[`]/g, "")
    .replace(/\n{3,}/g, "\n\n");
  try {
    s = s
      .replace(/&amp;/g, "&")
      .replace(/&lt;/g, "<")
      .replace(/&gt;/g, ">")
      .replace(/&quot;/g, '"')
      .replace(/&#39;/g, "'");
  } catch {
    /* 实体替换失败就按原样显示 */
  }
  return s.trim();
}
