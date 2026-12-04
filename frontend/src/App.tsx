import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { SettingsService, WinService } from "../bindings/slatcl-go";
import { applyTheme, DEFAULT_THEME, findTheme } from "./theme";
import DownloadPage from "./pages/DownloadPage";
import LaunchPage from "./pages/LaunchPage";
import LinkPage from "./pages/LinkPage";
import MoreHomePage, { type MainTab } from "./pages/MoreHomePage";
import HelpPage from "./pages/HelpPage";
import PluginPage from "./pages/PluginPage";
import ServerPage from "./pages/ServerPage";
import SetupPage from "./pages/SetupPage";
import ToolboxPage from "./pages/ToolboxPage";
import AboutPage from "./pages/AboutPage";
import FeedbackPage from "./pages/FeedbackPage";
import VotePage from "./pages/VotePage";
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

/**
 * 顶栏标签：顺序、文字、图标路径全部取自 PCL 的 FormMain.xaml
 * （BtnTitleSelect0 ~ 6），连 viewBox 都按原始画布给，图形比例才对得上。
 *
 * 原版的设置页提供「隐藏页面」开关（HidePageDownload / HidePageLink /
 * HidePageSetup / HidePageOther 等），用户可自行决定顶栏留哪几项。
 * 所以这里保留全部页面，由 hiddenTabs 按设置过滤，功能一个不少。
 */
const TABS: TabDef[] = [
  { id: "launch", label: "启动", icon: "nav_launch" },
  { id: "download", label: "下载", icon: "nav_download" },
  { id: "link", label: "联机", icon: "nav_link" },
  { id: "setup", label: "设置", icon: "nav_setup" },
  { id: "more", label: "更多", icon: "nav_more" },
  { id: "server", label: "开服", icon: "nav_server" },
  { id: "plugin", label: "插件", icon: "nav_plugin" },
];

/** 各顶栏页面对应的「隐藏页面」设置项，与 PCL 的 HidePage* 键同名。 */
const TAB_HIDE_KEY: Record<TabId, string> = {
  launch: "HideSetupLaunch",
  download: "HidePageDownload",
  link: "HidePageLink",
  setup: "HidePageSetup",
  more: "HidePageOther",
  server: "HidePageServer",
  plugin: "HidePagePlugin",
};

const ICON_MIN = "M0,0 h15 v2 h-15 v-2 Z";
const ICON_CLOSE = "M2,0 L0,2 8,10 0,18 2,20 10,12 18,20 20,18 12,10 20,2 18,0 10,8 2,0Z";

interface ToolDef {
  id: string;
  label: string;
  desc: string;
  icon: string;
  group?: string;
  lab?: string;
}

/**
 * 更多页的左侧导航。
 *
 * 与 net 版 PageOtherLeft 的六项完全一致：帮助 / 关于与鸣谢 / 百宝箱 / 插件 / 反馈 / 新功能投票。
 *
 * Go 版多出来的工具（生成器、查询、翻译、地图、版本管理…）不再往侧栏里塞，
 * 全部收进「百宝箱」页内的卡片网格——侧栏保持原版一层，工具仍一个不少。
 */
const TOOLS: ToolDef[] = [
  { id: "help", label: "帮助", desc: "常见问题、快捷键、版本鸣谢", icon: "other_help", group: "更多" },
  { id: "about", label: "关于与鸣谢", desc: "特别鸣谢、赞助者与法律信息", icon: "other_about", group: "更多" },
  { id: "toolbox", label: "百宝箱", desc: "生成器、查询、翻译、人品、内存优化", icon: "other_toolbox", group: "更多" },
  { id: "otherplugin", label: "插件", desc: "启动器插件与服务端插件", icon: "other_plugin", group: "更多" },
  { id: "feedback", label: "反馈", desc: "提交问题与改进建议", icon: "other_feedback", group: "更多" },
  { id: "vote", label: "新功能投票", desc: "看看大家都在要什么功能", icon: "other_vote", group: "更多" },
];

function Icon({ tab }: { tab: TabDef }) {
  return <Ico name={tab.icon} size={17} />;
}

export default function App() {
  const [current, setCurrent] = useState<TabId>("launch");
  const [tool, setTool] = useState("home");
  const [labTool, setLabTool] = useState<string>("gradient");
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
  // 被隐藏的顶栏页面（对应 PCL 的 HidePage* 设置项）
  const [hiddenTabs, setHiddenTabs] = useState<Set<TabId>>(new Set());

  /** 实际显示的顶栏标签：被隐藏的过滤掉。 */
  const visibleTabs = useMemo(() => TABS.filter((t) => !hiddenTabs.has(t.id)), [hiddenTabs]);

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
        // 隐藏页面：对应 PCL 设置页的 HidePage* 开关
        const hidden = new Set<TabId>();
        for (const t of TABS) {
          if (a[TAB_HIDE_KEY[t.id]] === "1") hidden.add(t.id);
        }
        setHiddenTabs(hidden);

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

  // 隐藏页面改动即时生效（与主题同理）
  useEffect(() => {
    const onHide = (ev: Event) => {
      const v = (ev as CustomEvent<string>).detail;
      if (!v) return;
      setHiddenTabs((prev) => {
        const next = new Set(prev);
        for (const t of TABS) {
          if (t.id === v) next.add(t.id);
        }
        return next;
      });
    };
    const onShow = (ev: Event) => {
      const v = (ev as CustomEvent<string>).detail;
      if (!v) return;
      setHiddenTabs((prev) => {
        const next = new Set(prev);
        for (const t of TABS) {
          if (t.id === v) next.delete(t.id);
        }
        return next;
      });
    };
    window.addEventListener("tab-hidden-changed", onHide);
    window.addEventListener("tab-shown-changed", onShow);
    return () => {
      window.removeEventListener("tab-hidden-changed", onHide);
      window.removeEventListener("tab-shown-changed", onShow);
    };
  }, []);

  // 当前页被隐藏时自动切到第一个可见页
  useEffect(() => {
    if (hiddenTabs.size === 0) return;
    if (!hiddenTabs.has(current)) return;
    const first = TABS.find((t) => !hiddenTabs.has(t.id));
    if (first) setCurrent(first.id);
  }, [hiddenTabs, current]);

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
    // visibleTabs 变化后（用户隐藏了某个页面）位置要重算
  }, [current, visibleTabs]);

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
      {false ? (
        <></>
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
      {tool === "toolbox" && <ToolboxPage />}
      {tool === "help" && <HelpPage />}
      {tool === "about" && <AboutPage />}
      {tool === "feedback" && <FeedbackPage />}
      {tool === "vote" && <VotePage />}
      {tool === "otherplugin" && <PluginPage />}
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
            {/* 原版 ModSecret.cs:534：主题 5~13 时 ImgTitle 铺满顶栏，
                透明度 0.5（滑稽彩 13 为 0.25）。资源取自 Images/Themes/。 */}
            {findTheme(themeColor).id >= 5 && findTheme(themeColor).id <= 13 && (
              <img
                className="title-banner"
                src={`/icons/Themes/${findTheme(themeColor).id}.png`}
                style={{ opacity: findTheme(themeColor).id === 13 ? 0.25 : 0.5 }}
                alt=""
                draggable={false}
              />
            )}
            <div
              className="brand"
              title="SLATCL"
              onClick={() => goto("launch")}
              role="button"
              tabIndex={0}
            >
              {/* 原版 PCL 的顶栏手写体 logo，路径取自 FormMain.xaml 的 ShapeTitleLogo，
                  白色描边 Stroke=#FFFFFFFF / StrokeThickness=2.2 */}
              <svg viewBox="0 0 85 30" width="39" height="14" aria-hidden="true">
                <path
                  d="M26,29 L26,4 L32,4 A7,7 180 0 1 32,18L26,18 M62.5,6.5 A10,11.5 180 1 0 62.5,24.5M71,2.5 L71,27 L84.5,27"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2.2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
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
              {visibleTabs.map((t) => (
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
