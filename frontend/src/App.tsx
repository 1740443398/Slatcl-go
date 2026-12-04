import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { SettingsService, WinService } from "../bindings/slatcl-go";
import { applyTheme, DEFAULT_THEME } from "./theme";
import DownloadPage from "./pages/DownloadPage";
import LaunchPage from "./pages/LaunchPage";
import LinkPage from "./pages/LinkPage";
import LocalPage from "./pages/LocalPage";
import MotdPage from "./pages/MotdPage";
import MoreHomePage, { type MainTab } from "./pages/MoreHomePage";
import HelpPage from "./pages/HelpPage";
import SpeedPage from "./pages/SpeedPage";
import PluginPage from "./pages/PluginPage";
import ServerPage from "./pages/ServerPage";
import SetupPage from "./pages/SetupPage";
import ToolboxPage from "./pages/ToolboxPage";
import AboutPage from "./pages/AboutPage";
import FeedbackPage from "./pages/FeedbackPage";
import VotePage from "./pages/VotePage";
import InstancePage from "./pages/InstancePage";
import OtherPluginPage from "./pages/OtherPluginPage";
import LabPage, { type LabToolId } from "./pages/lab/LabPage";
import { Boundary, Ico, ThemeCtx, Toaster } from "./ui";

/* ---------------------------------------------------------------------------
   顶部标签栏。顺序、文字、图标路径全部取自 PCL 的 FormMain.xaml
   （BtnTitleSelect0 ~ 6），连 viewBox 都按原始画布给，图形比例才对得上。
   --------------------------------------------------------------------------- */

type TabId = "launch" | "download" | "link" | "setup" | "more" | "server" | "plugin";

interface TabDef {
  id: TabId;
  label: string;
  icon: string;
}

/* 顶栏标签：图标全部取自 SLATCL/PCL 原版 XAML 的 Logo 路径，
   viewBox 沿用原始画布，图形比例才和 net 版一致。 */
const TABS: TabDef[] = [
  { id: "launch", label: "启动", icon: "nav_launch" },
  { id: "download", label: "下载", icon: "nav_download" },
  { id: "link", label: "联机", icon: "nav_link" },
  { id: "setup", label: "设置", icon: "nav_setup" },
  { id: "more", label: "更多", icon: "nav_more" },
  { id: "server", label: "开服", icon: "nav_server" },
  { id: "plugin", label: "插件", icon: "nav_plugin" },
];

const ICON_MIN = "M0,0 h15 v2 h-15 v-2 Z";
const ICON_CLOSE = "M2,0 L0,2 8,10 0,18 2,20 10,12 18,20 20,18 12,10 20,2 18,0 10,8 2,0Z";
const ICON_BACK = "M10.8,2.2 L5.2,8 L10.8,13.8 L12.2,12.4 L8,8 L12.2,3.6 Z";

interface ToolDef {
  id: string;
  label: string;
  desc: string;
  icon: string;
  group?: string;
  lab?: LabToolId;
}

const TOOLS: ToolDef[] = [
  // ---- net 版 PageOtherLeft 的六项，顺序与图标完全一致 ----
  { id: "help", label: "帮助", desc: "常见问题、快捷键、版本鸣谢", icon: "other_help", group: "更多" },
  { id: "about", label: "关于与鸣谢", desc: "特别鸣谢、赞助者与法律信息", icon: "other_about", group: "更多" },
  { id: "toolbox", label: "百宝箱", desc: "人品、临时下载、总线统计", icon: "other_toolbox", group: "更多" },
  { id: "otherplugin", label: "插件", desc: "新建插件骨架、插件广场与开发文档", icon: "other_plugin", group: "更多" },
  { id: "feedback", label: "反馈", desc: "提交问题与改进建议", icon: "other_feedback", group: "更多" },
  { id: "vote", label: "新功能投票", desc: "看看大家都在要什么功能", icon: "other_vote", group: "更多" },
  // ---- Go 版扩展工具，net 版没有的一并保留 ----
  { id: "home", label: "主页", desc: "欢迎页与常用功能入口", icon: "box", group: "工具" },
  { id: "motd", label: "服务器查询", desc: "MOTD / 延迟 / 在线人数 / DNS", icon: "cloud", group: "工具" },
  { id: "local", label: "本地资源", desc: "存档、模组、投影、备份、实例", icon: "folder", group: "工具" },
  { id: "instance", label: "版本管理", desc: "概览、设置、Mod 管理与导出", icon: "inst_overall", group: "工具" },
  { id: "lab", label: "实验室工具箱", desc: "渐变字、皮肤、种子地图、翻译…", icon: "puzzle", group: "工具" },
  { id: "webmap", label: "精确种子地图", desc: "内嵌浏览器打开", icon: "map", group: "工具", lab: "seedmap" },
  { id: "translate", label: "模组翻译", desc: "整包 lang 汉化 Agent", icon: "book", group: "工具", lab: "translate" },
  { id: "speed", label: "内存优化", desc: "整理工作集、分类清理、环境信息", icon: "wrench", group: "系统" },
];

interface LabToolDef {
  id: LabToolId;
  label: string;
  desc: string;
}

const LAB_TOOLS: LabToolDef[] = [
  { id: "gradient", label: "渐变字", desc: "彩色渐变文字" },
  { id: "command", label: "命令生成", desc: "常用命令拼装" },
  { id: "recipe", label: "配方生成", desc: "数据包配方 JSON" },
  { id: "banner", label: "旗帜设计", desc: "像素预览与命令" },
  { id: "skin", label: "皮肤编辑器", desc: "64×64 像素画" },
  { id: "seedmap", label: "种子地图", desc: "生物群系示意图" },
  { id: "translate", label: "模组翻译", desc: "GLM 批量翻译" },
  { id: "launcher", label: "启动器管理", desc: "一键启停本机启动器" },
];

function Icon({ tab }: { tab: TabDef }) {
  return <Ico name={tab.icon} size={17} />;
}

export default function App() {
  const [current, setCurrent] = useState<TabId>("launch");
  const [tool, setTool] = useState("home");
  const [labTool, setLabTool] = useState<LabToolId>("gradient");
  const [theme, setTheme] = useState<"light" | "dark">("light");
  // 主题配色（PCL 16 套 HSL 主题），默认龙猫蓝
  const [themeColor, setThemeColor] = useState<string>("cat");
  const winRef = useRef<HTMLDivElement>(null);
  const tabsRef = useRef<HTMLDivElement>(null);
  const [pill, setPill] = useState({ left: 0, width: 0, ready: false });
  // 读完配置前不要回写，否则会用默认值把上次的页面覆盖掉
  const hydrated = useRef(false);
  // 页面切换方向：1=向右推进，-1=向左返回，0=无方向
  const [pageDir, setPageDir] = useState(0);
  // 动画速度（对应 PCL2 的 ModAnimation.AniSpeed），0=关闭动画
  const [animSpeed, setAnimSpeed] = useState(1);

  /**
   * 切页并记录方向，交给页面动画决定推入方向。
   * 对应 PCL2 MyPageRight 的左右分栏：向前是右侧页进场，向后是回退。
   */
  const goto = useCallback((next: TabId) => {
    setCurrent((prev) => {
      if (prev === next) return prev;
      const order: TabId[] = ["launch", "download", "link", "setup", "more", "server", "plugin"];
      const a = order.indexOf(prev);
      const b = order.indexOf(next);
      setPageDir(b > a ? 1 : -1);
      return next;
    });
  }, []);

  // 主题与上次停留的页面都存在 Settings.json，重开程序接着上次的样子
  useEffect(() => {
    SettingsService.All()
      .then((all) => {
        const a = all ?? {};
        if (a.Theme === "dark" || a.Theme === "light") {
          setTheme(a.Theme);
          WinService.SetTheme(a.Theme).catch(() => {});
        }
        // 主题配色：读 ThemeColor；兼容旧的 grass/无配置，默认龙猫蓝
        if (a.ThemeColor) setThemeColor(a.ThemeColor);
        // 动画速度：对应 PCL2 的 AniSpeed，0=关闭动画
        if (a.DebugAnim !== undefined && a.DebugAnim !== "") {
          const sp = Number(a.DebugAnim);
          if (!Number.isNaN(sp)) setAnimSpeed(Math.max(0, Math.min(10, sp)));
        }
        if (a.LastTab && TABS.some((t) => t.id === a.LastTab)) setCurrent(a.LastTab as TabId);
        if (a.LastTool && TOOLS.some((t) => t.id === a.LastTool)) setTool(a.LastTool);
      })
      .catch(() => {})
      .finally(() => {
        hydrated.current = true;
      });
  }, []);

  // 主题配色真正生效：把 PCL HSL 色阶注入 CSS 变量。
  // 依赖 theme（深浅）与 themeColor（色相），任一变化都重算。
  useLayoutEffect(() => {
    if (winRef.current) applyTheme(winRef.current, themeColor || DEFAULT_THEME, theme === "dark");
  }, [theme, themeColor]);

  // 动画速度：对齐 PCL2 的 ModAnimation.AniSpeed。
  // 0 表示关闭全部动画，1 为标准速度，越大越快。倍率写进 --anim-speed，
  // 由 CSS 里的 animation-duration: calc(...) 统一消费。
  useLayoutEffect(() => {
    const el = winRef.current;
    if (!el) return;
    const speed = Math.max(0, Math.min(10, animSpeed));
    el.style.setProperty("--anim-speed", String(speed));
    el.style.setProperty("--anim-off", speed === 0 ? "1ms" : "0ms");
    el.classList.toggle("anim-off", speed === 0);
  }, [animSpeed]);

  // 设置页切换主题后派发事件，这里即时跟随（不必重开程序）
  useEffect(() => {
    const onChange = (ev: Event) => {
      const v = (ev as CustomEvent<string>).detail;
      if (v) setThemeColor(v);
    };
    window.addEventListener("theme-color-changed", onChange);
    return () => window.removeEventListener("theme-color-changed", onChange);
  }, []);

  // 动画速度改动即时生效（与主题同理）
  useEffect(() => {
    const onSpeed = (ev: Event) => {
      const v = Number((ev as CustomEvent<string>).detail);
      if (!Number.isNaN(v)) setAnimSpeed(v);
    };
    window.addEventListener("anim-speed-changed", onSpeed);
    return () => window.removeEventListener("anim-speed-changed", onSpeed);
  }, []);

  useEffect(() => {
    if (!hydrated.current) return;
    SettingsService.Set("LastTab", current).catch(() => {});
  }, [current]);

  useEffect(() => {
    if (!hydrated.current) return;
    SettingsService.Set("LastTool", tool).catch(() => {});
  }, [tool]);

  const switchTheme = () => {
    const next = theme === "light" ? "dark" : "light";
    setTheme(next);
    SettingsService.Set("Theme", next).catch(() => {});
    // 窗口圆角外侧露出的是窗口底色，不跟着换就会留一圈白边
    WinService.SetTheme(next).catch(() => {});
  };

  /* 液态指示器：量当前激活标签的位置，让白色胶囊滑过去。 */
  useLayoutEffect(() => {
    const wrap = tabsRef.current;
    if (!wrap) return;
    const el = wrap.querySelector<HTMLElement>(`[data-tab="${current}"]`);
    if (!el) return;
    const box = wrap.getBoundingClientRect();
    const r = el.getBoundingClientRect();
    setPill({ left: r.left - box.left, width: r.width, ready: true });
  }, [current]);

  useEffect(() => {
    const onResize = () => {
      const wrap = tabsRef.current;
      if (!wrap) return;
      const el = wrap.querySelector<HTMLElement>(`[data-tab="${current}"]`);
      if (!el) return;
      const box = wrap.getBoundingClientRect();
      const r = el.getBoundingClientRect();
      setPill({ left: r.left - box.left, width: r.width, ready: true });
    };
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, [current]);

  const close = () => WinService.Close().catch(() => {});
  const minimise = () => WinService.Minimise().catch(() => {});

  const moreLeft = (
    <>
      {tool === "lab" ? (
        <>
          <div className="li back" onClick={() => setTool("home")}>
            <svg viewBox="0 0 16 16">
              <path d={ICON_BACK} />
            </svg>
            <span>返回</span>
          </div>
          <div className="group-title">实验室工具箱</div>
          {LAB_TOOLS.map((t) => (
            <div
              key={t.id}
              className={"li" + (labTool === t.id ? " active" : "")}
              title={t.desc}
              onClick={() => setLabTool(t.id)}
            >
              <span>{t.label}</span>
            </div>
          ))}
        </>
      ) : (
        <>
          {TOOLS.map((t, i) => {
            const showGroup = i === 0 || TOOLS[i - 1].group !== t.group;
            return (
              <div key={t.id}>
                {showGroup && t.group && <div className="group-title">{t.group}</div>}
                <div
                  className={"li nav-item" + (tool === t.id ? " active" : "")}
                  title={t.desc}
                  onClick={() => {
                    if (t.lab) {
                      setLabTool(t.lab);
                      setTool("lab");
                      return;
                    }
                    setTool(t.id);
                  }}
                >
                  <Ico name={t.icon} size={14} />
                  <span className="nav-item-text">{t.label}</span>
                </div>
              </div>
            );
          })}
        </>
      )}
      <div style={{ flex: 1 }} />
      <div className="nav-note">SLATCL · Go 重写版</div>
    </>
  );

  const moreRight = (
    <>
      {tool === "home" && (
        <MoreHomePage
          onTab={(t: MainTab) => goto(t)}
          onTool={(id: string) => {
            if (id === "lab") setLabTool("gradient");
            setTool(id);
          }}
        />
      )}
      {tool === "motd" && <MotdPage />}
      {tool === "local" && <LocalPage />}
      {tool === "toolbox" && <ToolboxPage />}
      {tool === "lab" && <LabPage tool={labTool} />}
      {tool === "speed" && <SpeedPage />}
      {tool === "help" && <HelpPage />}
      {tool === "about" && <AboutPage />}
      {tool === "feedback" && <FeedbackPage />}
      {tool === "vote" && <VotePage />}
      {tool === "instance" && <InstancePage />}
      {tool === "otherplugin" && <OtherPluginPage />}
    </>
  );

  const page = (() => {
    switch (current) {
      case "launch":
        return (
          <LaunchPage
            launchTick={0}
            onOpenDownload={() => goto("download")}
            onOpenSetup={() => goto("setup")}
            onOpenTool={(id) => {
              if (id === "lab") setLabTool("gradient");
              goto("more");
              setTool(id);
            }}
          />
        );
      case "download":
        return <DownloadPage />;
      case "link":
        return <LinkPage onOpenServer={() => goto("server")} />;
      case "server":
        return <ServerPage />;
      case "plugin":
        return <PluginPage />;
      case "setup":
        return <SetupPage />;
      default:
        return (
          <>
            <div className="left">{moreLeft}</div>
            <div className="right">{moreRight}</div>
          </>
        );
    }
  })();

  return (
    <ThemeCtx.Provider value={theme}>
      <div className="win" data-theme={theme} ref={winRef}>
        <div className="frame">
          <div className="titlebar">
            <div
              className="brand"
              title="SLATCL"
              onClick={() => goto("launch")}
              role="button"
              tabIndex={0}
            >
              SLATCL
            </div>

            <div className="tabwrap" ref={tabsRef} role="tablist">
              <div
                className="tab-pill"
                style={{
                  left: pill.left,
                  width: pill.width,
                  opacity: pill.ready ? 1 : 0,
                }}
              />
              {TABS.map((t) => (
                <button
                  key={t.id}
                  data-tab={t.id}
                  role="tab"
                  aria-selected={current === t.id}
                  className={"tab" + (current === t.id ? " active" : "")}
                  onClick={() => goto(t.id)}
                  title={t.label}
                >
                  <Icon tab={t} />
                  {t.label}
                </button>
              ))}
            </div>

            <button
              className="theme-toggle"
              onClick={switchTheme}
              aria-label={theme === "light" ? "切换到深色" : "切换到浅色"}
              title={theme === "light" ? "深色模式" : "浅色模式"}
            >
              {theme === "light" ? (
                <svg viewBox="0 0 20 20" aria-hidden="true">
                  <path
                    d="M15.5 12.2A6.5 6.5 0 0 1 7.8 4.5a6.5 6.5 0 1 0 7.7 7.7z"
                    fill="currentColor"
                  />
                </svg>
              ) : (
                <svg viewBox="0 0 20 20" aria-hidden="true">
                  <circle cx="10" cy="10" r="3.6" fill="currentColor" />
                  <g stroke="currentColor" strokeWidth="1.5" strokeLinecap="round">
                    <path d="M10 2v2M10 16v2M2 10h2M16 10h2M4.4 4.4l1.4 1.4M14.2 14.2l1.4 1.4M15.6 4.4l-1.4 1.4M5.8 14.2l-1.4 1.4" />
                  </g>
                </svg>
              )}
            </button>

            <div className="winbtns">
              <button className="winbtn" onClick={minimise} aria-label="最小化" title="最小化">
                <svg viewBox="0 0 15 2">
                  <path d={ICON_MIN} />
                </svg>
              </button>
              <button className="winbtn close" onClick={close} aria-label="关闭" title="关闭">
                <svg viewBox="0 0 20 20">
                  <path d={ICON_CLOSE} />
                </svg>
              </button>
            </div>
          </div>

          <div className="body">
            <div
              className={
                "body-inner page-anim" +
                (pageDir > 0 ? " dir-fwd" : pageDir < 0 ? " dir-back" : "")
              }
              key={`${current}-${tool}-${labTool}`}
            >
              <Boundary>{page}</Boundary>
            </div>
          </div>
        </div>
        <Toaster />
      </div>
    </ThemeCtx.Provider>
  );
}
