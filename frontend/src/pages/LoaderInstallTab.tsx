// 加载器安装向导：对齐 net 版 PageDownloadInstall.xaml。
// 七张卡片（Forge / NeoForge / Fabric / Fabric API / OptiFine / OptiFabric / LiteLoader），
// 顶部选游戏版本，每张卡选加载器版本，底部「开始下载」。
// 图标全部使用 PCL 原版 images/Blocks/*.png，不做手绘近似。
import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { DownloadService } from "../../bindings/slatcl-go";
import { Btn, BusyBlock, Card, Field, Ico, toast } from "../ui";

type LoaderKind =
  | "forge"
  | "neoforge"
  | "fabric"
  | "fabric-api"
  | "optifine"
  | "optifabric"
  | "liteloader";

interface LoaderVersion {
  id: string;
  value: string;
  stable: boolean;
  note: string;
}

interface LoaderVersionsResult {
  kind: string;
  gameVer: string;
  versions: LoaderVersion[];
  tip: string;
}

interface LoaderDef {
  kind: LoaderKind;
  name: string;
  icon: string;
  desc: string;
  /** Fabric API / OptiFabric 走 Modrinth 项目安装，不是独立版本 JSON */
  modrinth?: string;
}

const LOADERS: LoaderDef[] = [
  { kind: "forge", name: "Forge", icon: "loader-forge.png", desc: "兼容 Mod 最多的经典加载器" },
  { kind: "neoforge", name: "NeoForge", icon: "loader-neoforge.png", desc: "Forge 社区分叉，新版本主力" },
  { kind: "fabric", name: "Fabric", icon: "loader-fabric.png", desc: "轻量、更新快，适合性能优化" },
  {
    kind: "fabric-api",
    name: "Fabric API",
    icon: "loader-fabric.png",
    desc: "大多数 Fabric Mod 的前置库",
    modrinth: "P7dR8mSH",
  },
  { kind: "optifine", name: "OptiFine", icon: "loader-optifine.png", desc: "画质与帧数优化，兼容部分光影" },
  {
    kind: "optifabric",
    name: "OptiFabric",
    icon: "loader-optifabric.png",
    desc: "让 OptiFine 与 Fabric 共存",
    modrinth: "u6dRKJwZ",
  },
  { kind: "liteloader", name: "LiteLoader", icon: "loader-liteloader.png", desc: "仅支持 1.12.2 及更早版本" },
];

/** 原版 PageDownloadInstall 的四条提示，按触发条件显示。 */
const TIPS: Record<string, { text: string; tone: "red" | "yellow" }> = {
  fabricAPI: { text: "如果不安装 Fabric API，大多数 Mod 都会无法使用！", tone: "red" },
  optifabric: { text: "必须安装 OptiFabric 才能正常使用 OptiFine！", tone: "red" },
  optifabricOld: {
    text: "安装结束后，请在 Mod 下载中搜索 OptiFabric Origins 并下载，否则 OptiFine 会无法使用！",
    tone: "yellow",
  },
  modOptiFine: { text: "OptiFine 与一部分 Mod 的兼容性不佳，请谨慎安装。", tone: "yellow" },
};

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

export default function LoaderInstallTab() {
  const [games, setGames] = useState<string[]>([]);
  const [gameVer, setGameVer] = useState("");
  const [sel, setSel] = useState<Record<string, string>>({});
  const [versions, setVersions] = useState<Record<string, LoaderVersion[]>>({});
  const [tips, setTips] = useState<Record<string, string>>({});
  const [loadingGames, setLoadingGames] = useState(true);
  const [loadingKind, setLoadingKind] = useState<string>("");
  const [prog, setProg] = useState<Prog | null>(null);
  const [busy, setBusy] = useState(false);
  const selRef = useRef(sel);
  selRef.current = sel;
  const gameRef = useRef(gameVer);
  gameRef.current = gameVer;

  // 游戏版本下拉
  useEffect(() => {
    let alive = true;
    setLoadingGames(true);
    DownloadService.LoaderGameVersions()
      .then((list) => {
        if (!alive) return;
        const arr = (list ?? []).filter(Boolean);
        setGames(arr);
        // 默认选一个较新的正式版：排除 pre/snapshot/rc 以及 26w14a 这类周快照。
        // 正式版形如 1.21.4 / 26.1（纯数字与点），不含字母。
        const stable = (v: string) => /^[\d.]+$/.test(v);
        const def = arr.find(stable) ?? arr[0] ?? "";
        setGameVer(def);
      })
      .catch((e) => toast("获取游戏版本失败：" + e.message))
      .finally(() => alive && setLoadingGames(false));
    return () => {
      alive = false;
    };
  }, []);

  // 游戏版本变了 → 逐个加载每种加载器的可选版本
  useEffect(() => {
    if (!gameVer) return;
    let alive = true;
    setVersions({});
    setTips({});
    setSel({});
    (async () => {
      for (const def of LOADERS) {
        if (!alive) break;
        setLoadingKind(def.kind);
        try {
          const r = (await DownloadService.LoaderVersions(def.kind, gameVer)) as LoaderVersionsResult | null;
          if (!alive || !r) continue;
          setVersions((m) => ({ ...m, [def.kind]: r.versions ?? [] }));
          if (r.tip) setTips((m) => ({ ...m, [def.kind]: r.tip }));
          // 默认选第一项
          if (r.versions?.length) {
            setSel((s) => ({ ...s, [def.kind]: r.versions[0].value }));
          }
        } catch {
          /* 单个加载器失败不影响其他卡片 */
        }
      }
      if (alive) setLoadingKind("");
    })();
    return () => {
      alive = false;
    };
  }, [gameVer]);

  // 进度事件
  useEffect(() => {
    let off1: (() => void) | void;
    let off2: (() => void) | void;
    try {
      off1 = Events.On("dl:progress", (ev) => setProg(ev.data as Prog));
      off2 = Events.On("dl:done", (ev) => {
        const p = ev.data as { ok: boolean; error?: string; note?: string } | undefined;
        if (!p) return;
        setBusy(false);
        setProg(null);
        if (p.ok) toast(p.note ?? "加载器安装完成", "ok");
        else toast("安装失败：" + (p.error ?? "未知错误"), "err");
      });
    } catch {
      /* 事件系统未就绪时忽略 */
    }
    return () => {
      try {
        off1?.();
        off2?.();
      } catch {
        /* noop */
      }
    };
  }, []);

  const start = useCallback(async () => {
    const gv = gameRef.current;
    if (!gv) {
      toast("请先选择游戏版本", "err");
      return;
    }
    const chosen = LOADERS.filter((d) => !d.modrinth && selRef.current[d.kind]);
    if (!chosen.length) {
      toast("请至少选择一个加载器版本", "err");
      return;
    }
    setBusy(true);
    for (const d of chosen) {
      try {
        await DownloadService.InstallLoader(d.kind, gv, selRef.current[d.kind]);
        toast("已开始安装 " + d.name + "，进度见下载任务", "ok");
      } catch (e: unknown) {
        setBusy(false);
        toast(`安装 ${d.name} 失败：${(e as Error).message}`);
        return;
      }
    }
    // 多个加载器任务并行启动，全部提交后解除按钮锁
    setBusy(false);
  }, []);

  const showTip = (d: LoaderDef) => {
    if (d.kind === "fabric") return TIPS.fabricAPI.text;
    if (d.kind === "optifine") return TIPS.modOptiFine.text;
    if (d.kind === "optifabric") return TIPS.optifabric.text;
    return tips[d.kind] ?? "";
  };

  return (
    <div className="loader-install">
      <Card
        title="选择游戏版本"
        extra={
          loadingGames ? (
            <BusyBlock label="读取版本" />
          ) : (
            <span className="muted">共 {games.length} 个版本</span>
          )
        }
      >
        <Field label="游戏版本" wide={96}>
          <select className="input" value={gameVer} onChange={(e) => setGameVer(e.target.value)}>
            <option value="">请选择版本</option>
            {games.map((g) => (
              <option key={g} value={g}>
                {g}
              </option>
            ))}
          </select>
        </Field>
        <div className="hint small">下载的加载器会应用到所选的游戏版本上。</div>
      </Card>

      {LOADERS.map((d) => {
        const list = versions[d.kind] ?? [];
        const isLoading = loadingKind === d.kind;
        const tip = showTip(d);
        return (
          <Card
            key={d.kind}
            title={
              <span className="loader-card-title">
                <img src={"/icons/" + d.icon} alt="" className="loader-card-ico" />
                {d.name}
              </span>
            }
            extra={<span className="muted loader-card-desc">{d.desc}</span>}
          >
            {d.modrinth ? (
              <div className="hint small">
                {d.name} 会作为 Mod 安装到目标版本的 mods 目录，请在「Mod」分类中搜索项目名下载。
              </div>
            ) : (
              <Field label="加载器版本" wide={96}>
                {isLoading ? (
                  <BusyBlock label={`正在获取 ${d.name} 版本`} />
                ) : list.length ? (
                  <div className="row gap8">
                    <select
                      className="input"
                      value={sel[d.kind] ?? ""}
                      onChange={(e) => setSel((s) => ({ ...s, [d.kind]: e.target.value }))}
                    >
                      {list.map((v) => (
                        <option key={v.value} value={v.value}>
                          {v.id}
                          {v.note ? ` · ${v.note}` : ""}
                          {v.stable ? "" : " (快照)"}
                        </option>
                      ))}
                    </select>
                    <Btn small className="loader-clear" title="清除选择" onClick={() => setSel((s) => ({ ...s, [d.kind]: "" }))}>
                      清除
                    </Btn>
                  </div>
                ) : (
                  <span className="muted">该版本暂无可用 {d.name}</span>
                )}
              </Field>
            )}
            {tip && (
              <div className={"hint " + (tip.includes("谨慎") ? "warn" : "small")}>
                <Ico name="info" size={12} /> {tip}
              </div>
            )}
          </Card>
        );
      })}

      {prog && (
        <Card title="安装进度">
          <BusyBlock label={prog.label || "正在安装"} value={prog.total ? Math.round((prog.done / prog.total) * 100) : undefined} />
        </Card>
      )}

      <div className="loader-start-bar">
        <Btn variant="primary" className="lg" onClick={start} disabled={busy || !gameVer}>
          <Ico name="dl_game" size={16} /> {busy ? "正在安装…" : "开始下载"}
        </Btn>
      </div>
    </div>
  );
}
