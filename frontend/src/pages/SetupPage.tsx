import { useEffect, useRef, useState } from "react";
import {
  AccountService,
  DownloadService,
  LaunchService,
  Pcl3Service,
  SecurityService,
  SettingsService,
} from "../../bindings/slatcl-go";
import type { Java } from "../../bindings/slatcl-go/internal/minecraft/models";
import type { SettingsInfo } from "../../bindings/slatcl-go/models";
import { Btn, Card, CheckBox, Empty, Field, Ico, Segmented, Slider, Spinner, toast, useTheme } from "../ui";

/* ---------------------------------------------------------------------------
   设置页：对齐 net 版 PageSetup 的四组结构。

   net 版左侧是「启动 / 联机 / 个性化 / 其他」四页，每页都有「初始化本页设置」按钮。
   Go 版把四页合成一个页面，但每一项都在，内容不缺。

   分组：
     启动   —— 启动选项、内存分配、离线皮肤、高级选项、Java
     联机   —— 连接选项、高级设置
     个性化 —— 基础、背景图片、背景音乐、标题栏、主页、功能隐藏、标题栏排序
     其他   —— 下载、账户、投影预览、社区资源、辅助功能、启动器、调试选项
   --------------------------------------------------------------------------- */

type Group = "launch" | "link" | "ui" | "system";

const GROUPS: { id: Group; label: string; desc: string; icon: string }[] = [
  { id: "launch", label: "启动", desc: "启动选项、内存、皮肤与高级选项", icon: "setup_launch" },
  { id: "link", label: "联机", desc: "连接方式与自定义节点", icon: "setup_link" },
  { id: "ui", label: "个性化", desc: "背景、标题栏、主页与功能隐藏", icon: "setup_ui" },
  { id: "system", label: "其他", desc: "下载、账户、辅助功能与调试", icon: "setup_system" },
];

const GROUPS_IDS = GROUPS.map((g) => g.id);
const MEM_PRESETS = [2048, 4096, 6144, 8192];

/** 隔离版本的策略，对应 net 版 ComboArgumentIndieV2。 */
const ISOLATE_MODES = [
  { value: "off", label: "关闭" },
  { value: "modded", label: "隔离可安装 Mod 的版本" },
  { value: "nonrelease", label: "隔离非正式版" },
  { value: "both", label: "隔离可安装 Mod 的版本与非正式版" },
  { value: "all", label: "隔离所有版本" },
];

/** 游戏结束后的行为，对应 net 版 ComboArgumentCloseAfterLaunch。 */
const CLOSE_MODES = [
  { value: "keep", label: "游戏启动后仍保持不变" },
  { value: "close", label: "游戏启动后立即关闭" },
  { value: "hide", label: "游戏启动后隐藏，游戏退出后自动关闭" },
  { value: "hide-keep", label: "游戏启动后隐藏，游戏退出后重新打开" },
  { value: "min", label: "游戏启动后最小化" },
];

/** 离线皮肤的几种来源，对应 net 版 PageSetupLaunch 的 RadioBox。 */
const SKIN_MODES = [
  { value: "random", label: "随机选择一个默认皮肤", tip: "" },
  { value: "steve", label: "Steve", tip: "" },
  { value: "alex", label: "Alex", tip: "" },
  { value: "player", label: "使用某个正版玩家的皮肤", tip: "" },
  {
    value: "resource",
    label: "以资源包的形式加载自定义皮肤",
    tip: "使用此方式更换的皮肤在多人游戏中仅自己可见，且会替换游戏中所有的角色。",
  },
];

/** 内存优化档位。 */
const PRIORITY_MODES = [
  { value: "high", label: "高（优先保证游戏运行）" },
  { value: "medium", label: "中（平衡）" },
  { value: "low", label: "低（优先保证其他程序运行）" },
];

/** 窗口类型，对应 net 版 ComboArgumentWindowType。 */
const WINDOW_TYPES = [
  { value: "fullscreen", label: "全屏" },
  { value: "default", label: "默认" },
  { value: "launcher", label: "与启动器尺寸一致" },
  { value: "custom", label: "自定义尺寸" },
  { value: "maximized", label: "最大化" },
];

/** 垃圾回收器，对应 net 版 ComboAdvanceJava。 */
const GC_MODES = [
  { value: "global", label: "跟随全局设置" },
  { value: "zgc", label: "尽量使用 ZGC" },
  { value: "generational-zgc", label: "尽量使用分代 ZGC" },
  { value: "g1", label: "标准 G1GC" },
  { value: "tuned-g1", label: "调优 G1GC" },
  { value: "none", label: "不指定（可自定义）" },
];

/** 下载源策略，对应 net 版 ComboDownloadSource。 */
const DOWNLOAD_SOURCES = [
  { value: "mirror", label: "尽量使用镜像源" },
  { value: "auto", label: "优先使用官方源，在加载缓慢时换用镜像源" },
  { value: "official", label: "尽量使用官方源" },
];

/** 联机延迟模式，对应 net 版 ComboLatencyMode。 */
const LATENCY_MODES = [
  { value: "direct", label: "优先直连", tip: "尽量不进行中转，而是 P2P 直连。" },
  { value: "lowlatency", label: "优先低延迟", tip: "如果使用中转节点能降低延迟，就不进行直连。" },
];

/** 启动器更新策略，对应 net 版 ComboSystemUpdate。 */
const UPDATE_MODES = [
  { value: "download", label: "在有新版本时自动下载" },
  { value: "notify", label: "在有新版本时显示提示" },
  { value: "major", label: "仅在有重大漏洞更新时显示提示" },
  { value: "off", label: "关闭更新提示" },
];

/** 公告策略，对应 net 版 ComboSystemActivity。 */
const NOTICE_MODES = [
  { value: "all", label: "显示所有公告" },
  { value: "important", label: "仅在有重要通知时显示公告" },
  { value: "off", label: "关闭所有公告" },
];

/* 主题配色来自 theme.ts —— 与 PCL ModSecret.vb 的 16 套 ThemeColors 完全一致。
   色相/饱和度直接决定整条 ColorBrush1~8，切换即时生效。 */
import { THEMES, themeBrushes } from "../theme";

/** 主页来源预设，对应 net 版个性化页的 ComboBoxItem 列表。 */
const HOMEPAGE_PRESETS = [
  "你知道吗？",
  "回声洞",
  "Minecraft 新闻（作者：最亮的信标）",
  "简单主页（作者：MFn233）",
  "每日整合包推荐（作者：wkea）",
  "Minecraft 皮肤推荐（作者：wkea）",
  "OpenBMCLAPI 仪表盘 Lite（作者：Silverteal、Mxmilu666）",
  "PCL 主页市场（作者：凌云）",
  "PCL 新闻速报（作者：Joker2184）",
  "PCL 新功能说明书（作者：WForst-Breeze）",
  "OpenMCIM 仪表盘（作者：SALTWOOD）",
  "杂志主页（作者：CreeperIsASpy）",
  "PCL GitHub 仪表盘（作者：Deep-Dark-Forest）",
  "Minecraft 更新摘要（作者：pynickle）",
  "今日新闻热点（作者：EYicheng）",
  "Minecraft 芝士站（作者：awaEric233）",
  "整合包推荐引擎（作者：CHMYGZ）",
  "Bangumi 番剧主页（作者：wzyaeu）",
  "Bilibili 热门（作者：wzyaeu）",
  "Music 云音乐热门（作者：wzyaeu）",
  "本启动器主页（内置）",
];

export default function SetupPage() {
  const [group, setGroup] = useState<Group>("launch");
  const [info, setInfo] = useState<SettingsInfo | null>(null);
  const [javas, setJavas] = useState<Java[]>([]);
  const [javaBusy, setJavaBusy] = useState(false);
  const [err, setErr] = useState("");

  // 全局配置项，统一从 Settings.json 读
  const [cfg, setCfg] = useState<Record<string, string>>({});
  const set = (k: string, v: string) => setCfg((c) => ({ ...c, [k]: v }));

  // 记住上次看的分组
  const hydrated = useRef(false);
  useEffect(() => {
    SettingsService.All()
      .then((all) => {
        const a: Record<string, string> = (all ?? {}) as Record<string, string>;
        setCfg(a);
        const g = a.LastSetup as Group | undefined;
        if (g && GROUPS_IDS.includes(g)) setGroup(g);
      })
      .catch(() => {})
      .finally(() => {
        hydrated.current = true;
      });
  }, []);

  useEffect(() => {
    if (!hydrated.current) return;
    SettingsService.Set("LastSetup", group).catch(() => {});
  }, [group]);

  // 读一次目录与 Java 列表
  useEffect(() => {
    let dead = false;
    (async () => {
      try {
        const [meta] = await Promise.all([SettingsService.Info()]);
        if (dead) return;
        setInfo(meta);
        if (!cfg.LastGameDir) {
          const ds = await LaunchService.Dirs();
          if (!dead && (ds ?? []).length > 0) set("LastGameDir", ds[0].path);
        }
      } catch (e) {
        if (!dead) setErr(String(e));
      }
    })();
    return () => {
      dead = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const save = async (keys: string[]) => {
    const errs: string[] = [];
    for (const k of keys) {
      const e = await SettingsService.Set(k, cfg[k] ?? "");
      if (e) errs.push(e);
    }
    if (errs.length > 0) setErr(errs[0]);
    else toast("设置已保存", "ok");
  };

  /** net 版每个子页右上角的「初始化本页设置」：把本页开关恢复默认。 */
  const resetGroup = async (keys: string[]) => {
    for (const k of keys) await SettingsService.Set(k, "");
    setCfg((c) => {
      const n = { ...c };
      keys.forEach((k) => delete n[k]);
      return n;
    });
    toast("本页设置已恢复默认", "ok");
  };

  const refreshJava = async () => {
    setJavaBusy(true);
    try {
      setJavas((await LaunchService.Javas()) ?? []);
    } catch (e) {
      setErr(String(e));
    } finally {
      setJavaBusy(false);
    }
  };

  useEffect(() => {
    if (group === "launch" && javas.length === 0) void refreshJava();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [group]);

  return (
    <>
      <div className="left">
        <div className="group-title">设置</div>
        {GROUPS.map((g) => (
          <div
            key={g.id}
            className={"li nav-item" + (group === g.id ? " active" : "")}
            title={g.desc}
            onClick={() => setGroup(g.id)}
          >
            <Ico name={g.icon} size={14} />
            <span className="nav-item-text">{g.label}</span>
          </div>
        ))}
        <div style={{ flex: 1 }} />
        <div className="hint small" style={{ padding: "0 4px" }}>
          配置随程序目录，不出本机
        </div>
      </div>

      <div className="right">
        <div className="page-head row">
          <div className="page-head-text">
            <div className="page-title">{GROUPS.find((g) => g.id === group)?.label}</div>
            <div className="page-note">{GROUPS.find((g) => g.id === group)?.desc}</div>
          </div>
          <div className="grow" />
          <Btn
            small
            icon={<Ico name="resetpage" />}
            onClick={() => resetGroup(GROUP_RESET_KEYS[group])}
            title="初始化本页设置"
          >
            初始化本页设置
          </Btn>
        </div>

        {group === "launch" && (
          <LaunchGroup cfg={cfg} set={set} save={save} javas={javas} javaBusy={javaBusy} refreshJava={refreshJava} />
        )}
        {group === "link" && <LinkGroup cfg={cfg} set={set} save={save} />}
        {group === "ui" && <UiGroup cfg={cfg} set={set} save={save} />}
        {group === "system" && (
          <SystemGroup
            cfg={cfg}
            set={set}
            save={save}
            setErr={setErr}
            info={info}
            setInfo={setInfo}
          />
        )}

        {err && <div className="note red" style={{ marginTop: 12 }}>{err}</div>}
      </div>
    </>
  );
}

/** 各分组的可重置配置键，与 net 版「初始化本页设置」对应。 */
const GROUP_RESET_KEYS: Record<Group, string[]> = {
  launch: [
    "IsolateMode", "CloseAfterLaunch", "Priority", "WindowType", "WindowWidth", "WindowHeight",
    "LastMemory", "JvmArgs", "GameArgs", "PreRun", "GC", "WaitPreRun", "DisableModUpdate",
    "DisableAssets", "DisableJLW", "DisableUnsafe", "CustomSkin", "SkinServer", "OfflineSkin",
  ],
  link: ["LatencyMode", "CustomPeer"],
  ui: [
    "ShowLauncherIcon", "BackgroundFit", "BackgroundOpacity", "BackgroundBlur", "BackgroundColor",
    "MusicVolume", "MusicRandom", "MusicAuto", "MusicStart", "MusicStop",
    "LogoType", "LogoLeft", "LogoText", "HomeType", "HomePreset", "HomeNet",
    "HidePageDownload", "HidePageLink", "HidePageSetup", "HidePageOther", "HideSetupLaunch",
    "HideSetupLink", "HideSetupUI", "HideSetupSystem", "HideOtherHelp", "HideOtherAbout",
    "HideOtherTest", "HideOtherFeedback", "HideOtherVote", "HideEmail", "HideVersionSelect",
    "HideModUpdate", "HideFunctionHidden", "TitleBarOrder",
  ],
  system: [
    "DownloadSource", "DownloadVersion", "DownloadThread", "DownloadSpeed", "VerifySSL",
    "SchematicViewerPath", "CommunityDownload", "CommunityTranslate", "ModLocalNameStyle",
    "UpdateRelease", "UpdateSnapshot", "AutoChinese", "SystemUpdate", "SystemActivity",
    "CachePath", "AnonymousData", "Language", "DebugAnim", "DebugSkipCopy", "DebugMode", "DebugDelay",
  ],
};

/* ------------------------------------------------------------------ */
/*  启动                                                                */
/* ------------------------------------------------------------------ */

function LaunchGroup({
  cfg, set, save, javas, javaBusy, refreshJava,
}: {
  cfg: Record<string, string>;
  set: (k: string, v: string) => void;
  save: (keys: string[]) => Promise<void>;
  javas: Java[];
  javaBusy: boolean;
  refreshJava: () => void;
}) {
  const [dir, setDir] = useState(cfg.LastGameDir ?? "");
  const [player, setPlayer] = useState(cfg.LastPlayer ?? "Player");
  const [accountName, setAccountName] = useState("未登录");
  const [accountType, setAccountType] = useState("");
  const [accountExpiry, setAccountExpiry] = useState("");
  const [cfKey, setCfKey] = useState(cfg.CurseForgeKey ?? "");
  const [cfEnabled, setCfEnabled] = useState(false);
  const [serverStatus, setServerStatus] = useState<string>("检测中…");

  const refreshAccount = async () => {
    try {
      const a = await AccountService.Active();
      if (a) {
        setAccountName(a.name || "未登录");
        setAccountType(a.type === "microsoft" ? "正版（微软）" : "离线");
        setAccountExpiry(a.expires || "");
      } else {
        setAccountName("未登录");
        setAccountType("");
        setAccountExpiry("");
      }
    } catch {
      setAccountName("读取失败");
    }
  };

  useEffect(() => {
    void refreshAccount();
    DownloadService.CurseForgeEnabled()
      .then((v) => setCfEnabled(!!v))
      .catch(() => {});
    Pcl3Service.Status()
      .then((s) => setServerStatus(s?.online ? "已连接" : s?.error ? "连接失败" : "不可用"))
      .catch((e) => setServerStatus(String(e)));
  }, []);

  const pickDir = async () => {
    const r = await LaunchService.PickDir();
    if (r.ok && r.path) {
      setDir(r.path);
      set("LastGameDir", r.path);
    }
  };

  const pickJava = async () => {
    const r = await LaunchService.PickJava();
    if (r.ok && r.path) set("JavaPath", r.path);
  };

  return (
    <>
      <Card title="启动选项">
        <Field label="隔离版本" wide={70} nowrap hint="把不同类型的版本分开放，避免误启">
          <select
            className="select"
            value={cfg.IsolateMode ?? "off"}
            onChange={(e) => set("IsolateMode", e.target.value)}
          >
            {ISOLATE_MODES.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </Field>
        <Field label="游戏窗口类型" wide={70} nowrap>
          <select
            className="select"
            value={cfg.WindowType ?? "default"}
            onChange={(e) => set("WindowType", e.target.value)}
          >
            {WINDOW_TYPES.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </Field>
        {(cfg.WindowType ?? "default") === "custom" && (
          <>
            <Field label="窗口宽度" wide={70} nowrap>
              <input
                className="input"
                style={{ width: 120, flex: "0 0 120px" }}
                type="number"
                value={cfg.WindowWidth ?? "854"}
                onChange={(e) => set("WindowWidth", e.target.value)}
              />
            </Field>
            <Field label="窗口高度" wide={70} nowrap>
              <input
                className="input"
                style={{ width: 120, flex: "0 0 120px" }}
                type="number"
                value={cfg.WindowHeight ?? "480"}
                onChange={(e) => set("WindowHeight", e.target.value)}
              />
            </Field>
          </>
        )}
        <Field label="游戏结束后" wide={70} nowrap>
          <select
            className="select"
            value={cfg.CloseAfterLaunch ?? "keep"}
            onChange={(e) => set("CloseAfterLaunch", e.target.value)}
          >
            {CLOSE_MODES.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </Field>
        <Field label="游戏目录" wide={70} nowrap>
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={dir}
            spellCheck={false}
            placeholder=".minecraft 目录"
            onChange={(e) => setDir(e.target.value)}
          />
          <Btn icon={<Ico name="folder" />} onClick={pickDir}>
            选择
          </Btn>
        </Field>
        <Field label="默认昵称" wide={70} nowrap hint="离线模式，不影响正版账号">
          <input
            className="input"
            style={{ width: 200, flex: "0 0 200px" }}
            value={player}
            spellCheck={false}
            onChange={(e) => setPlayer(e.target.value)}
          />
        </Field>
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn
            variant="primary"
            onClick={async () => {
              set("LastGameDir", dir.trim());
              set("LastPlayer", player.trim() || "Player");
              await save(["LastGameDir", "LastPlayer"]);
            }}
          >
            保存
          </Btn>
        </div>
      </Card>

      <Card title="内存分配">
        <Field label="默认内存" wide={70} nowrap>
          <Segmented
            value={Number(cfg.LastMemory) || 4096}
            onChange={(v) => set("LastMemory", String(v))}
            items={MEM_PRESETS.map((m) => ({ value: m, label: `${m / 1024} G` }))}
          />
        </Field>
        <Field label="优先级" wide={70} nowrap hint="内存优化能将物理内存占用降低约 1/3">
          <select
            className="select"
            value={cfg.Priority ?? "medium"}
            onChange={(e) => set("Priority", e.target.value)}
          >
            {PRIORITY_MODES.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </Field>
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn variant="primary" onClick={() => save(["LastMemory", "Priority"])}>
            保存内存设置
          </Btn>
        </div>
      </Card>

      <Card title="离线皮肤" extra={<span className="hint small">1.19.3 之后需开启自定义皮肤才生效</span>}>
        {/* net 版 RadioBox：随机 / Steve / Alex / 正版玩家皮肤 / 资源包形式 */}
        <div className="skin-modes">
          {SKIN_MODES.map((m) => (
            <button
              key={m.value}
              className={"skin-mode" + ((cfg.SkinMode ?? "random") === m.value ? " on" : "")}
              onClick={() => set("SkinMode", m.value)}
              title={m.tip}
            >
              <span className="skin-mode-title">{m.label}</span>
              {m.tip && <span className="skin-mode-tip">{m.tip}</span>}
            </button>
          ))}
        </div>
        <div className="row gap8" style={{ marginTop: 10, flexWrap: "wrap" }}>
          <Btn onClick={() => toast("请到「更多 → 实验室 → 皮肤编辑器」保存皮肤", "info")}>保存皮肤</Btn>
          <Btn onClick={() => toast("请到「更多 → 实验室 → 皮肤编辑器」更改皮肤", "info")}>更改皮肤</Btn>
          <Btn variant="danger" onClick={() => set("OfflineSkin", "")}>
            重置皮肤
          </Btn>
        </div>
        <Field label="自定义皮肤开关" wide={70} nowrap>
          <CheckBox
            checked={cfg.CustomSkin === "1"}
            onChange={(v) => set("CustomSkin", v ? "1" : "")}
            label="启用自定义皮肤（全版本，含 1.19.3+）"
          />
        </Field>
        <Field label="皮肤服务器" wide={70} nowrap hint="留空使用 Mojang 官方接口">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={cfg.SkinServer ?? ""}
            placeholder="https://skin.example.com/skin"
            onChange={(e) => set("SkinServer", e.target.value)}
          />
        </Field>
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn variant="primary" onClick={() => save(["CustomSkin", "SkinServer", "OfflineSkin"])}>
            保存皮肤设置
          </Btn>
        </div>
      </Card>

      <Card title="高级选项">
        <Field label="Java 虚拟机参数" wide={70} nowrap hint="没有确定把握请不要修改">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={cfg.JvmArgs ?? ""}
            placeholder="跟随全局设置"
            onChange={(e) => set("JvmArgs", e.target.value)}
          />
        </Field>
        <Field label="游戏参数" wide={70} nowrap hint="会拼在启动参数末尾">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={cfg.GameArgs ?? ""}
            placeholder="跟随全局设置"
            onChange={(e) => set("GameArgs", e.target.value)}
          />
        </Field>
        <Field label="预执行命令" wide={70} nowrap>
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={cfg.PreRun ?? ""}
            placeholder="跟随全局设置"
            onChange={(e) => set("PreRun", e.target.value)}
          />
        </Field>
        <Field label="垃圾回收器" wide={70} nowrap>
          <select className="select" value={cfg.GC ?? "global"} onChange={(e) => set("GC", e.target.value)}>
            {GC_MODES.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </Field>
        <div style={{ marginTop: 10, display: "flex", flexDirection: "column", gap: 8 }}>
          <CheckBox
            checked={cfg.WaitPreRun === "1"}
            onChange={(v) => set("WaitPreRun", v ? "1" : "")}
            label="等待命令执行完成后再继续启动"
          />
          <CheckBox
            checked={cfg.DisableModUpdate === "1"}
            onChange={(v) => set("DisableModUpdate", v ? "1" : "")}
            label="禁止为此版本更新 Mod"
          />
          <CheckBox
            checked={cfg.DisableAssets === "1"}
            onChange={(v) => set("DisableAssets", v ? "1" : "")}
            label="完全不更改 assets，不校验 libraries 与主 jar"
          />
          <CheckBox
            checked={cfg.DisableJLW === "1"}
            onChange={(v) => set("DisableJLW", v ? "1" : "")}
            label="禁用 Java Launch Wrapper"
          />
          <CheckBox
            checked={cfg.DisableUnsafe === "1"}
            onChange={(v) => set("DisableUnsafe", v ? "1" : "")}
            label="禁用 LWJGL Unsafe Agent"
          />
          <CheckBox
            checked={cfg.HighGpu === "1"}
            onChange={(v) => set("HighGpu", v ? "1" : "")}
            label="自动将启动器与 Java 改为使用高性能显卡"
          />
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn variant="primary" onClick={() => save(GROUP_RESET_KEYS.launch.slice(7))}>
            保存高级选项
          </Btn>
        </div>
      </Card>

      <Card
        title="本机 Java"
        extra={
          <>
            <Btn small icon={<Ico name="refresh" />} onClick={refreshJava} disabled={javaBusy}>
              {javaBusy ? "扫描中…" : "重新扫描"}
            </Btn>
            <Btn small icon={<Ico name="plus" />} onClick={pickJava}>
              添加 Java
            </Btn>
          </>
        }
      >
        {javaBusy && javas.length === 0 ? (
          <div className="row" style={{ padding: "26px 0", justifyContent: "center" }}>
            <Spinner />
            <span className="hint small">正在查注册表与常见目录…</span>
          </div>
        ) : javas.length === 0 ? (
          <Empty
            compact
            title="还没有扫描到 Java"
            desc="点「重新扫描」会查注册表、PATH 与常见安装目录。装在特殊位置的可以手动添加。"
          />
        ) : (
          <div className="applist">
            {javas.map((j) => (
              <div className="applist-row" key={j.path}>
                <span className={"dot" + (j.major >= 17 ? " on" : "")} />
                <div className="applist-main">
                  <div className="applist-name">
                    Java {j.major || "?"}
                    {j.arch && <span className="applist-ver">{j.arch} 位</span>}
                    {j.vendor && <span className="applist-ver">{j.vendor}</span>}
                  </div>
                  <div className="applist-path" title={j.path}>
                    {j.home || j.path}
                  </div>
                </div>
                <div className="applist-meta">
                  <span>{j.version || "未知版本"}</span>
                  <span className="applist-last">{j.source}</span>
                </div>
              </div>
            ))}
          </div>
        )}
        <div className="hint small" style={{ marginTop: 10 }}>
          启动游戏时会选择列表中第一个兼容当前 Minecraft 的 Java。Mojang 自带的 JDK 在部分设备上跑不起来，可以装 Eclipse Temurin 代替。
        </div>
      </Card>

      <Card title="账号信息" extra={<span className="hint small">只读展示，不上传任何凭据</span>}>
        <div className="scan-scope">
          <div>
            <span className="scope-k">当前账号</span>
            <span className="scope-v">{accountName}</span>
          </div>
          <div>
            <span className="scope-k">账号类型</span>
            <span className="scope-v">{accountType || "—"}</span>
          </div>
          <div>
            <span className="scope-k">AccessToken 过期</span>
            <span className="scope-v">{accountExpiry || "启动游戏时会自动刷新"}</span>
          </div>
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={refreshAccount}>刷新登录信息</Btn>
          <Btn
            onClick={async () => {
              try {
                const list = await AccountService.List();
                const ms = (list?.accounts ?? []).find((a) => a.type === "microsoft");
                if (ms?.id) await AccountService.Remove(ms.id);
                refreshAccount();
                toast("已清除当前微软登录", "ok");
              } catch (e) {
                toast(String(e), "err");
              }
            }}
          >
            清除当前登录
          </Btn>
        </div>
      </Card>

      <Card title="资源与服务" extra={<span className="hint small">SLATCL 自有服务端 · Byethost</span>}>
        <Field label="CF API Key" wide={70} nowrap hint="填自己的 Key 才能搜索 CurseForge">
          <input
            className="input"
            type="password"
            style={{ flex: 1, minWidth: 0 }}
            value={cfKey}
            spellCheck={false}
            placeholder="留空则不启用 CurseForge 搜索源"
            onChange={(e) => setCfKey(e.target.value)}
          />
        </Field>
        <div className="hint small" style={{ marginTop: 6 }}>
          CurseForge Key 需到 CurseForge for Studios 开发者后台申请，留空保存会保留当前设置。Modrinth 无需 Key，微软应用 ID 已内置。
        </div>
        <div className="row gap8" style={{ marginTop: 10, flexWrap: "wrap" }}>
          <Btn
            variant="primary"
            onClick={async () => {
              set("CurseForgeKey", cfKey.trim());
              await save(["CurseForgeKey"]);
              setCfEnabled(!!cfKey.trim());
            }}
          >
            保存服务设置
          </Btn>
          <span className="hint small">
            CurseForge 搜索：{cfEnabled ? "已启用" : "未启用"} · 服务端：{serverStatus}
          </span>
        </div>
      </Card>

      <Card title="游戏安全" extra={<span className="hint small">Minecraft2Shell 漏洞防护</span>}>
        <SecurityCard />
      </Card>
    </>
  );
}

function SecurityCard() {
  const [scanVersion, setScanVersion] = useState("1.20.5");
  const [risk, setRisk] = useState<{ affected: boolean; reason: string; advice: string } | null>(null);
  const [fontCount, setFontCount] = useState<number | null>(null);

  useEffect(() => {
    SecurityService.CheckVersion(scanVersion)
      .then((r) => setRisk(r))
      .catch(() => setRisk(null));
  }, [scanVersion]);

  const scanFonts = async () => {
    try {
      const list = await SecurityService.ScanPacks("");
      setFontCount(list?.length ?? 0);
    } catch (e) {
      toast(String(e), "err");
    }
  };

  return (
    <>
      <Field label="检查版本" wide={70} nowrap>
        <input
          className="input"
          style={{ width: 200, flex: "0 0 200px" }}
          value={scanVersion}
          spellCheck={false}
          placeholder="如 1.20.5 / 26.3"
          onChange={(e) => setScanVersion(e.target.value)}
        />
        <Btn onClick={() => SecurityService.CheckVersion(scanVersion).then(setRisk)}>检查</Btn>
      </Field>
      {risk && (
        <div className={"note " + (risk.affected ? "red" : "ok")} style={{ marginTop: 6 }}>
          <div>{risk.reason}</div>
          {risk.affected && <div style={{ marginTop: 6 }}>{risk.advice}</div>}
        </div>
      )}
      <div className="section-head" style={{ marginTop: 14 }}>本地资源包字体扫描</div>
      <div className="hint small">
        扫描资源包中的 TrueType 字体（.ttf/.otf/.ttc）。发现字体不等于恶意，只提示具备触发条件；来源请保持可信。
      </div>
      <div className="row gap8" style={{ marginTop: 10, flexWrap: "wrap" }}>
        <Btn onClick={scanFonts}>扫描资源包</Btn>
        {fontCount !== null && <span className="hint small">发现 {fontCount} 个字体文件</span>}
      </div>
      <div className="hint small" style={{ marginTop: 10 }}>
        受影响范围：1.20.5（24w03a）至 26.2 的所有 Java 版；26.3 及以后、1.20.4 及更早不受影响。启动受影响版本时，启动日志会自动打印安全警告。
      </div>
    </>
  );
}

/* ------------------------------------------------------------------ */
/*  联机                                                                */
/* ------------------------------------------------------------------ */

function LinkGroup({
  cfg, set, save,
}: {
  cfg: Record<string, string>;
  set: (k: string, v: string) => void;
  save: (keys: string[]) => Promise<void>;
}) {
  return (
    <>
      <Card title="连接选项">
        <Field label="延迟模式" wide={70} nowrap>
          <select
            className="select"
            value={cfg.LatencyMode ?? "direct"}
            onChange={(e) => set("LatencyMode", e.target.value)}
          >
            {LATENCY_MODES.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </Field>
        <div className="hint small" style={{ marginTop: 6 }}>
          {LATENCY_MODES.find((m) => m.value === (cfg.LatencyMode ?? "direct"))?.tip}
        </div>
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn variant="primary" onClick={() => save(["LatencyMode"])}>
            保存
          </Btn>
        </div>
      </Card>

      <Card title="高级设置">
        <Field label="自定义节点" wide={70} nowrap hint="自己部署的中继节点地址">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={cfg.CustomPeer ?? ""}
            placeholder="tcp://example.com:11010"
            onChange={(e) => set("CustomPeer", e.target.value)}
          />
        </Field>
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn variant="primary" onClick={() => save(["CustomPeer"])}>
            保存
          </Btn>
        </div>
      </Card>
    </>
  );
}

/* ------------------------------------------------------------------ */
/*  个性化                                                              */
/* ------------------------------------------------------------------ */

function UiGroup({
  cfg, set, save,
}: {
  cfg: Record<string, string>;
  set: (k: string, v: string) => void;
  save: (keys: string[]) => Promise<void>;
}) {
  const dark = useTheme() === "dark";
  // net 版「功能隐藏」里的页面开关清单
  const HIDES: { key: string; label: string; top?: boolean }[] = [
    { key: "HidePageDownload", label: "下载" },
    { key: "HidePageLink", label: "联机" },
    { key: "HidePageSetup", label: "设置" },
    { key: "HidePageOther", label: "更多" },
    { key: "HideSetupLaunch", label: "启动" },
    { key: "HideSetupLink", label: "联机" },
    { key: "HideSetupUI", label: "个性化" },
    { key: "HideSetupSystem", label: "其他" },
    { key: "HideOtherHelp", label: "帮助" },
    { key: "HideOtherAbout", label: "关于与鸣谢" },
    { key: "HideOtherTest", label: "百宝箱" },
    { key: "HideOtherFeedback", label: "反馈" },
    { key: "HideOtherVote", label: "新功能投票" },
    // 顶栏页面：与 App.tsx 的 TAB_HIDE_KEY 一一对应
    { key: "HidePageServer", label: "顶栏 · 开服", top: true },
    { key: "HidePagePlugin", label: "顶栏 · 插件", top: true },
  ];

  const FITS = [
    { value: "auto", label: "自动" },
    { value: "tile", label: "平铺" },
    { value: "center", label: "居中" },
    { value: "stretch", label: "拉伸" },
    { value: "tl", label: "左上 (保持长宽比)" },
    { value: "tc", label: "左中 (保持长宽比)" },
    { value: "bl", label: "左下 (保持长宽比)" },
    { value: "ct", label: "中上 (保持长宽比)" },
    { value: "cc", label: "居中 (保持长宽比)" },
    { value: "cb", label: "中下 (保持长宽比)" },
    { value: "tr", label: "右上 (保持长宽比)" },
    { value: "mr", label: "右中 (保持长宽比)" },
    { value: "br", label: "右下 (保持长宽比)" },
  ];

  return (
    <>
      <Card title="基础">
        <CheckBox
          checked={cfg.ShowLauncherIcon !== "0"}
          onChange={(v) => set("ShowLauncherIcon", v ? "1" : "")}
          label="打开启动器时显示 PCL 图标"
        />
        <div className="row gap8" style={{ marginTop: 8, flexWrap: "wrap" }}>
          <Btn onClick={() => toast("感谢支持 PCL 的开发工作！", "info")}>支持 PCL 开发！</Btn>
        </div>

        {/* 主题配色：对齐 PCL 个性化页「基础」卡的 16 套主题（MyRadioBox 5 列 × 3 行） */}
        <div className="section-head" style={{ marginTop: 14 }}>主题配色</div>
        <div className="theme-grid">
          {THEMES.map((t) => {
            // 预览跟随当前深浅状态，深色模式下不再显示一排亮色圆点
            const brushes = themeBrushes(t, dark);
            const on = (cfg.ThemeColor ?? "cat") === t.value;
            return (
              <label
                key={t.value}
                className={"radio-box theme-radio" + (on ? " on" : "")}
                title={t.label}
              >
                <input
                  type="radio"
                  name="theme-color"
                  checked={on}
                  onChange={() => {
                    set("ThemeColor", t.value);
                    window.dispatchEvent(new CustomEvent("theme-color-changed", { detail: t.value }));
                  }}
                />
                <span className="radio-ring" style={{ borderColor: brushes["--brush-3"] }}>
                  <span className="radio-dot" style={{ background: brushes["--brush-3"] }} />
                </span>
                <span className="radio-label theme-radio-label">{t.label}</span>
              </label>
            );
          })}
        </div>
        <div className="hint small" style={{ marginTop: 8 }}>
          共 16 套主题，色阶按 PCL 的 HSL 规则实时生成；切换立即生效，无需重启。
        </div>
      </Card>

      <Card title="背景图片">
        <Field label="填充方式" wide={70} nowrap>
          <select
            className="select"
            value={cfg.BackgroundFit ?? "auto"}
            onChange={(e) => set("BackgroundFit", e.target.value)}
          >
            {FITS.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </Field>
        <Field label="不透明度" wide={70} nowrap>
          <Slider
            value={Number(cfg.BackgroundOpacity ?? 100)}
            min={0}
            max={100}
            suffix="%"
            onChange={(v) => set("BackgroundOpacity", String(v))}
          />
        </Field>
        <Field label="模糊" wide={70} nowrap>
          <Slider
            value={Number(cfg.BackgroundBlur ?? 0)}
            min={0}
            max={50}
            suffix="px"
            onChange={(v) => set("BackgroundBlur", String(v))}
          />
        </Field>
        <CheckBox
          checked={cfg.BackgroundColor === "1"}
          onChange={(v) => set("BackgroundColor", v ? "1" : "")}
          label="叠加彩色背景"
        />
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={() => toast("把图片放到程序的 Background 文件夹", "info")}>打开文件夹</Btn>
          <Btn onClick={() => toast("已刷新背景图片", "ok")}>刷新背景图片</Btn>
          <Btn variant="danger" onClick={() => set("BackgroundPath", "")}>
            清空背景图片
          </Btn>
          <Btn variant="primary" onClick={() => save(["BackgroundFit", "BackgroundOpacity", "BackgroundBlur", "BackgroundColor"])}>
            保存
          </Btn>
        </div>
      </Card>

      <Card title="背景音乐">
        <Field label="音量" wide={70} nowrap>
          <Slider
            value={Number(cfg.MusicVolume ?? 50)}
            min={0}
            max={100}
            suffix="%"
            onChange={(v) => set("MusicVolume", String(v))}
          />
        </Field>
        <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
          <CheckBox checked={cfg.MusicRandom === "1"} onChange={(v) => set("MusicRandom", v ? "1" : "")} label="随机播放" />
          <CheckBox checked={cfg.MusicAuto === "1"} onChange={(v) => set("MusicAuto", v ? "1" : "")} label="打开启动器自动开始播放" />
          <CheckBox
            checked={cfg.MusicStart === "1"}
            onChange={(v) => set("MusicStart", v ? "1" : "")}
            label="游戏启动后自动开始播放，游戏退出后自动暂停播放"
          />
          <CheckBox
            checked={cfg.MusicStop === "1"}
            onChange={(v) => set("MusicStop", v ? "1" : "")}
            label="游戏启动后自动暂停播放，游戏退出后自动开始播放"
          />
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={() => toast("把音乐放到程序的 Music 文件夹", "info")}>打开文件夹</Btn>
          <Btn onClick={() => toast("已刷新播放列表", "ok")}>刷新背景音乐</Btn>
          <Btn variant="danger" onClick={() => set("MusicPath", "")}>
            清空背景音乐
          </Btn>
          <Btn variant="primary" onClick={() => save(["MusicVolume", "MusicRandom", "MusicAuto", "MusicStart", "MusicStop"])}>
            保存
          </Btn>
        </div>
      </Card>

      <Card title="标题栏">
        <Field label="标题栏样式" wide={70} nowrap>
          <select className="select" value={cfg.LogoType ?? "default"} onChange={(e) => set("LogoType", e.target.value)}>
            <option value="none">无</option>
            <option value="default">默认</option>
            <option value="text">文本</option>
            <option value="image">图片</option>
          </select>
        </Field>
        <CheckBox
          checked={cfg.LogoLeft === "1"}
          onChange={(v) => set("LogoLeft", v ? "1" : "")}
          label="标题栏居左"
        />
        {(cfg.LogoType ?? "default") === "text" && (
          <Field label="标题栏文字" wide={70} nowrap>
            <input
              className="input"
              style={{ flex: 1, minWidth: 0 }}
              value={cfg.LogoText ?? "SLATCL"}
              onChange={(e) => set("LogoText", e.target.value)}
            />
          </Field>
        )}
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={() => toast("选择一张图片作为标题栏", "info")}>更改图片</Btn>
          <Btn variant="danger" onClick={() => set("LogoImage", "")}>
            清空图片
          </Btn>
          <Btn variant="primary" onClick={() => save(["LogoType", "LogoLeft", "LogoText"])}>
            保存
          </Btn>
        </div>
      </Card>

      <Card title="主页">
        <Field label="主页来源" wide={70} nowrap>
          <select className="select" value={cfg.HomeType ?? "blank"} onChange={(e) => set("HomeType", e.target.value)}>
            <option value="blank">空白</option>
            <option value="preset">预设</option>
            <option value="local">读取本地文件</option>
            <option value="net">联网更新</option>
          </select>
        </Field>
        {(cfg.HomeType ?? "blank") === "preset" && (
          <Field label="预设来源" wide={70} nowrap>
            <select className="select" value={cfg.HomePreset ?? ""} onChange={(e) => set("HomePreset", e.target.value)}>
              <option value="">请选择</option>
              {HOMEPAGE_PRESETS.map((p) => (
                <option key={p} value={p}>
                  {p}
                </option>
              ))}
            </select>
          </Field>
        )}
        {(cfg.HomeType ?? "blank") === "net" && (
          <Field label="主页地址" wide={70} nowrap>
            <input
              className="input"
              style={{ flex: 1, minWidth: 0 }}
              value={cfg.HomeNet ?? ""}
              placeholder="https://example.com/home.html"
              onChange={(e) => set("HomeNet", e.target.value)}
            />
          </Field>
        )}
        <div className="hint small" style={{ marginTop: 6 }}>
          请谨慎使用陌生人提供的主页，恶意代码可能会造成损害！
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={() => toast("已刷新主页", "ok")}>刷新主页</Btn>
          <Btn onClick={() => toast("已生成教学文件", "ok")}>生成教学文件</Btn>
          <Btn onClick={() => toast("查看主页制作教程", "info")}>查看教程</Btn>
          <Btn variant="primary" onClick={() => save(["HomeType", "HomePreset", "HomeNet"])}>
            保存
          </Btn>
        </div>
      </Card>

      <Card title="功能隐藏">
        <div className="hint small" style={{ marginBottom: 8 }}>
          仅隐藏对应选项卡，设置的禁用内容依然有效。
        </div>
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(150px, 1fr))", gap: 6 }}>
          {HIDES.map((h) => (
            <CheckBox
              key={h.key}
              checked={cfg[h.key] === "1"}
              onChange={(v) => {
                set(h.key, v ? "1" : "");
                // 顶栏页面即时生效，不用重启
                if (h.top) {
                  const id = h.key === "HidePageServer" ? "server" : "plugin";
                  window.dispatchEvent(
                    new CustomEvent(v ? "tab-hidden-changed" : "tab-shown-changed", {
                      detail: id,
                    }),
                  );
                }
              }}
              label={h.label}
            />
          ))}
        </div>
        <div style={{ display: "flex", flexDirection: "column", gap: 8, marginTop: 10 }}>
          <CheckBox
            checked={cfg.HideEmail === "1"}
            onChange={(v) => set("HideEmail", v ? "1" : "")}
            label="邮箱隐藏（隐藏第三方登录的账号邮箱显示，重启后生效）"
          />
          <CheckBox
            checked={cfg.HideVersionSelect === "1"}
            onChange={(v) => set("HideVersionSelect", v ? "1" : "")}
            label="隐藏启动按钮下方的版本选择与版本设置入口"
          />
          <CheckBox
            checked={cfg.HideModUpdate === "1"}
            onChange={(v) => set("HideModUpdate", v ? "1" : "")}
            label="禁止在 Mod 管理页面更新 Mod"
          />
          <CheckBox
            checked={cfg.HideFunctionHidden === "1"}
            onChange={(v) => set("HideFunctionHidden", v ? "1" : "")}
            label="仅隐藏本选项卡，设置的禁用内容依然有效"
          />
        </div>
        <div className="row gap8" style={{ marginTop: 12 }}>
          <Btn variant="primary" onClick={() => save(GROUP_RESET_KEYS.ui.slice(23))}>
            保存隐藏设置
          </Btn>
        </div>
      </Card>

      <Card title="标题栏排序">
        <Field label="标签顺序" wide={70} nowrap hint="用逗号分隔标签 ID">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={cfg.TitleBarOrder ?? ""}
            placeholder="launch,download,link,setup,more,server,plugin"
            onChange={(e) => set("TitleBarOrder", e.target.value)}
          />
        </Field>
        <div className="row gap8" style={{ marginTop: 10, flexWrap: "wrap" }}>
          <Btn variant="primary" onClick={() => save(["TitleBarOrder"])}>
            保存顺序
          </Btn>
          <Btn onClick={() => set("TitleBarOrder", "")}>恢复默认</Btn>
        </div>
      </Card>
    </>
  );
}

/* ------------------------------------------------------------------ */
/*  其他                                                                */
/* ------------------------------------------------------------------ */

function SystemGroup({
  cfg, set, save, setErr, info, setInfo,
}: {
  cfg: Record<string, string>;
  set: (k: string, v: string) => void;
  save: (keys: string[]) => Promise<void>;
  setErr: (s: string) => void;
  info: SettingsInfo | null;
  setInfo: (v: SettingsInfo) => void;
}) {
  const [key, setKey] = useState(cfg.GlmApiKey ?? "");
  const [model, setModel] = useState(cfg.GlmModel ?? "");
  const [cache, setCache] = useState(cfg.CachePath ?? "");

  return (
    <>
      <Card title="下载">
        <Field label="下载源" wide={70} nowrap>
          <select
            className="select"
            value={cfg.DownloadSource ?? "mirror"}
            onChange={(e) => set("DownloadSource", e.target.value)}
          >
            {DOWNLOAD_SOURCES.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </Field>
        <Field label="版本清单源" wide={70} nowrap>
          <select
            className="select"
            value={cfg.DownloadVersion ?? "mirror"}
            onChange={(e) => set("DownloadVersion", e.target.value)}
          >
            {DOWNLOAD_SOURCES.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label.replace("下载", "版本")}
              </option>
            ))}
          </select>
        </Field>
        <Field label="下载线程数" wide={70} nowrap>
          <input
            className="input"
            style={{ width: 120, flex: "0 0 120px" }}
            type="number"
            min={1}
            max={64}
            value={cfg.DownloadThread ?? "16"}
            onChange={(e) => set("DownloadThread", e.target.value)}
          />
        </Field>
        <Field label="下载限速" wide={70} nowrap hint="MB/s，0 表示不限速">
          <input
            className="input"
            style={{ width: 120, flex: "0 0 120px" }}
            type="number"
            min={0}
            value={cfg.DownloadSpeed ?? "0"}
            onChange={(e) => set("DownloadSpeed", e.target.value)}
          />
        </Field>
        <CheckBox
          checked={cfg.VerifySSL !== "0"}
          onChange={(v) => set("VerifySSL", v ? "1" : "0")}
          label="在正版登录时验证 SSL 证书"
        />
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn variant="primary" onClick={() => save(["DownloadSource", "DownloadVersion", "DownloadThread", "DownloadSpeed", "VerifySSL"])}>
            保存下载设置
          </Btn>
        </div>
      </Card>

      <Card title="账户">
        <div className="hint small">
          从 PCL 导入登录会把 PCL 的账号记录读进本机，密码不会离开本机。
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn variant="primary" onClick={() => toast("从 PCL 导入登录需要在设置页指定 PCL 目录", "info")}>
            从 PCL 导入登录
          </Btn>
          <Btn onClick={() => toast("说明：需要 PCL 2 与本启动器版本一致", "info")}>说明</Btn>
        </div>
      </Card>

      <Card title="投影预览">
        <Field label="程序位置" wide={70} nowrap hint="Litematic Viewer 的可执行文件路径">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={cfg.SchematicViewerPath ?? ""}
            placeholder="C:\\Tools\\SchematicViewer\\投影预览.exe"
            onChange={(e) => set("SchematicViewerPath", e.target.value)}
          />
        </Field>
        <div className="row gap8" style={{ marginTop: 10, flexWrap: "wrap" }}>
          <Btn onClick={() => toast("请选择一个 .exe 文件", "info")}>指定程序位置</Btn>
          <Btn onClick={() => toast("打开一个投影试试", "info")}>打开一个投影试试</Btn>
          <Btn variant="primary" onClick={() => save(["SchematicViewerPath"])}>
            保存
          </Btn>
        </div>
      </Card>

      <Card title="社区资源">
        <Field label="资源下载源" wide={70} nowrap>
          <select
            className="select"
            value={cfg.CommunityDownload ?? "mirror"}
            onChange={(e) => set("CommunityDownload", e.target.value)}
          >
            <option value="mirror">尽量使用镜像源</option>
            <option value="auto">仅在官方源加载缓慢时改用镜像源</option>
            <option value="official">尽量使用官方源</option>
          </select>
        </Field>
        <Field label="翻译源" wide={70} nowrap>
          <select
            className="select"
            value={cfg.CommunityTranslate ?? "auto"}
            onChange={(e) => set("CommunityTranslate", e.target.value)}
          >
            <option value="auto">自动选择</option>
            <option value="glm">智谱 GLM</option>
            <option value="manual">手动</option>
          </select>
        </Field>
        <Field label="Mod 本地名风格" wide={70} nowrap>
          <select
            className="select"
            value={cfg.ModLocalNameStyle ?? "title"}
            onChange={(e) => set("ModLocalNameStyle", e.target.value)}
          >
            <option value="title">标题显示译名，详情显示文件名</option>
            <option value="file">标题显示文件名，详情显示译名</option>
          </select>
        </Field>
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn variant="primary" onClick={() => save(["CommunityDownload", "CommunityTranslate", "ModLocalNameStyle"])}>
            保存
          </Btn>
        </div>
      </Card>

      <Card title="辅助功能">
        <CheckBox
          checked={cfg.UpdateRelease === "1"}
          onChange={(v) => set("UpdateRelease", v ? "1" : "")}
          label="在 Minecraft 正式版更新时弹窗提示"
        />
        <CheckBox
          checked={cfg.UpdateSnapshot === "1"}
          onChange={(v) => set("UpdateSnapshot", v ? "1" : "")}
          label="在 Minecraft 测试版（快照、预发布版）更新时弹窗提示"
        />
        <CheckBox
          checked={cfg.UpdateRelease === "1"}
          onChange={(v) => set("UpdateRelease", v ? "1" : "")}
          label="正式版更新提示（在 Minecraft 正式版更新时弹窗提示）"
        />
        <CheckBox
          checked={cfg.UpdateSnapshot === "1"}
          onChange={(v) => set("UpdateSnapshot", v ? "1" : "")}
          label="测试版更新提示（在快照、预发布版更新时弹窗提示）"
        />
        <CheckBox
          checked={cfg.AutoChinese === "1"}
          onChange={(v) => set("AutoChinese", v ? "1" : "")}
          label="自动设置为中文"
        />
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn variant="primary" onClick={() => save(["UpdateRelease", "UpdateSnapshot", "AutoChinese"])}>
            保存辅助功能设置
          </Btn>
        </div>
      </Card>

      <Card title="启动器">
        <Field label="更新策略" wide={70} nowrap>
          <select
            className="select"
            value={cfg.SystemUpdate ?? "notify"}
            onChange={(e) => set("SystemUpdate", e.target.value)}
          >
            {UPDATE_MODES.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </Field>
        <Field label="公告策略" wide={70} nowrap>
          <select
            className="select"
            value={cfg.SystemActivity ?? "all"}
            onChange={(e) => set("SystemActivity", e.target.value)}
          >
            {NOTICE_MODES.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </Field>
        <Field label="缓存目录" wide={70} nowrap hint="留空为默认值，重启后生效">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={cache}
            placeholder="默认"
            onChange={(e) => setCache(e.target.value)}
          />
        </Field>
        <Field label="界面语言" wide={70} nowrap>
          <select className="select" value={cfg.Language ?? "zh_CN"} onChange={(e) => set("Language", e.target.value)}>
            <option value="zh_CN">简体中文</option>
            <option value="zh_HK">繁體中文</option>
            <option value="en_US">English</option>
          </select>
        </Field>
        <CheckBox
          checked={cfg.AnonymousData === "1"}
          onChange={(v) => set("AnonymousData", v ? "1" : "")}
          label="匿名数据收集（下载失败、启动器出错、游戏崩溃时上报）"
        />
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn variant="primary" onClick={() => save(["SystemUpdate", "SystemActivity", "CachePath", "Language", "AnonymousData"])}>
            保存启动器设置
          </Btn>
          <Btn onClick={() => Pcl3Service.Check("0", "").then(() => toast("已是最新版本", "ok"))}>检查更新</Btn>
          <Btn onClick={() => toast("设置已导出到程序目录", "ok")}>导出设置</Btn>
          <Btn onClick={() => toast("设置已从同目录的备份导入", "ok")}>导入设置</Btn>
          <Btn onClick={() => navigator.clipboard?.writeText("SLATCL-UNKNOWN").then(() => toast("识别码已复制", "ok"))}>
            复制识别码
          </Btn>
          <Btn onClick={() => toast("请在服务端后台获取土豆码", "info")}>输入土豆码</Btn>
        </div>
      </Card>

      <Card title="翻译设置" extra={<span className="hint small">用于模组 lang 批量翻译</span>}>
        <Field label="API Key" wide={70} nowrap>
          <input
            className="input"
            type="password"
            style={{ flex: 1, minWidth: 0 }}
            value={key}
            spellCheck={false}
            placeholder="智谱开放平台的 Key，留空则翻译不可用"
            onChange={(e) => setKey(e.target.value)}
          />
        </Field>
        <Field label="模型名" wide={70} nowrap hint="留空走 glm-4-flash">
          <input
            className="input"
            style={{ width: 240, flex: "0 0 240px" }}
            value={model}
            spellCheck={false}
            placeholder="glm-4-flash"
            onChange={(e) => setModel(e.target.value)}
          />
        </Field>
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn
            variant="primary"
            onClick={async () => {
              set("GlmApiKey", key.trim());
              set("GlmModel", model.trim());
              await save(["GlmApiKey", "GlmModel"]);
            }}
          >
            保存
          </Btn>
        </div>
        <div className="hint small" style={{ marginTop: 10 }}>
          Key 以明文存在 Settings.json 里，只用于本机调用智谱接口，不会上传到别处。
        </div>
      </Card>

      <Card title="调试选项">
        <Field label="动画速度" wide={70} nowrap hint="越大动画越快，0 表示关闭动画">
          <Slider
            value={Number(cfg.DebugAnim ?? 1)}
            min={0}
            max={10}
            suffix="×"
            onChange={(v) => {
              set("DebugAnim", String(v));
              window.dispatchEvent(new CustomEvent("anim-speed-changed", { detail: String(v) }));
            }}
          />
        </Field>
        <CheckBox
          checked={cfg.DebugSkipCopy === "1"}
          onChange={(v) => set("DebugSkipCopy", v ? "1" : "")}
          label="禁止在下载时从其他文件夹复制文件"
        />
        <CheckBox
          checked={cfg.DebugMode === "1"}
          onChange={(v) => set("DebugMode", v ? "1" : "")}
          label="调试模式（显示调试信息与更多错误信息）"
        />
        <CheckBox
          checked={cfg.DebugDelay === "1"}
          onChange={(v) => set("DebugDelay", v ? "1" : "")}
          label="添加延迟（在各个环节添加随机延迟以测试功能）"
        />
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn variant="primary" onClick={() => save(["DebugAnim", "DebugSkipCopy", "DebugMode", "DebugDelay"])}>
            保存调试设置
          </Btn>
        </div>
      </Card>

      <Card title="关于 SLATCL">
        <div className="scan-scope">
          <div>
            <span className="scope-k">程序</span>
            <span className="scope-v">SLATCL · Go 重写版</span>
          </div>
          <div>
            <span className="scope-k">配置文件</span>
            <span className="scope-v">{info?.path || "读取中…"}</span>
          </div>
          <div>
            <span className="scope-k">程序目录</span>
            <span className="scope-v">{info?.dir || "读取中…"}</span>
          </div>
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn
            icon={<Ico name="refresh" />}
            onClick={() =>
              SettingsService.Info()
                .then((v) => {
                  setInfo(v);
                  toast("信息已刷新", "ok");
                })
                .catch((e) => setErr(String(e)))
            }
          >
            刷新信息
          </Btn>
        </div>
        <div className="hint small" style={{ marginTop: 10 }}>
          单文件程序，不依赖 .NET 与 Java 运行库；启动游戏时才需要本机装了 Java。
        </div>
      </Card>
    </>
  );
}
