import { Ico } from "../ui";

/* ---------------------------------------------------------------------------
   「更多」首页：对齐 PCL 的 PageOther —— 进去先看到一张欢迎卡和分组入口，
   而不是一堆裸工具列表。点卡片能直接跳到对应主页面。
   --------------------------------------------------------------------------- */

export type MainTab = "launch" | "download" | "link" | "server" | "plugin" | "setup";

interface Entry {
  id: string;
  label: string;
  desc: string;
  icon: string;
  tone: string;
  tab?: MainTab;
  tool?: string;
}

const MAIN_ENTRIES: Entry[] = [
  { id: "launch", label: "启动游戏", desc: "选版本、挑 Java、分配内存，一键进世界", icon: "play", tone: "blue", tab: "launch" },
  { id: "download", label: "下载资源", desc: "游戏版本、模组、整合包，自动装到对应版本", icon: "download", tone: "cyan", tab: "download" },
  { id: "link", label: "局域网联机", desc: "发现同一个局域网里的世界，直接加入", icon: "globe", tone: "green", tab: "link" },
  { id: "server", label: "开服", desc: "Paper / 官方核心，配好参数就能开", icon: "cube", tone: "purple", tab: "server" },
];

const TOOL_ENTRIES: Entry[] = [
  { id: "local", label: "本地资源", desc: "存档、模组、光影、投影、备份与实例", icon: "folder", tone: "orange", tool: "local" },
  { id: "speed", label: "内存优化", desc: "整理工作集、分类清理垃圾、查看运行环境", icon: "wrench", tone: "blue", tool: "speed" },
  { id: "toolbox", label: "百宝箱", desc: "人品、临时下载、总线流量统计", icon: "box", tone: "green", tool: "toolbox" },
  { id: "lab", label: "实验室", desc: "渐变字、皮肤、种子地图、命令生成等", icon: "puzzle", tone: "purple", tool: "lab" },
  { id: "motd", label: "服务器查询", desc: "MOTD、延迟、在线人数与 DNS 解析", icon: "cloud", tone: "cyan", tool: "motd" },
  { id: "help", label: "帮助与关于", desc: "常见问题、快捷键、版本与鸣谢", icon: "book", tone: "orange", tool: "help" },
];

export default function MoreHomePage({
  onTab,
  onTool,
}: {
  onTab: (tab: MainTab) => void;
  onTool: (tool: string) => void;
}) {
  const open = (e: Entry) => {
    if (e.tab) onTab(e.tab);
    else if (e.tool) onTool(e.tool);
  };

  return (
    <div className="more-home">
      <section className="home-hero">
        <div className="home-hero-mark">
          <span className="home-logo">S</span>
        </div>
        <div className="home-hero-text">
          <div className="home-hello">欢迎使用 SLATCL</div>
          <div className="home-sub">一个用 Go 重写的 Minecraft 启动器 —— 单文件、免运行库，专注把每一件常用功能都做好。</div>
        </div>
        <div className="home-hero-actions">
          <button className="btn primary" onClick={() => onTab("launch")}>
            <Ico name="play" size={13} /> 立即启动
          </button>
          <button className="btn" onClick={() => onTab("download")}>
            <Ico name="download" size={13} /> 下载资源
          </button>
        </div>
      </section>

      <div className="home-section-title">常用功能</div>
      <div className="home-grid">
        {MAIN_ENTRIES.map((e) => (
          <button className="home-entry" key={e.id} onClick={() => open(e)}>
            <span className={"home-entry-ico tone-" + e.tone}>
              <Ico name={e.icon} size={20} />
            </span>
            <span className="home-entry-body">
              <span className="home-entry-title">{e.label}</span>
              <span className="home-entry-desc">{e.desc}</span>
            </span>
            <Ico name="chevron" size={13} />
          </button>
        ))}
      </div>

      <div className="home-section-title">工具与更多</div>
      <div className="home-grid">
        {TOOL_ENTRIES.map((e) => (
          <button className="home-entry" key={e.id} onClick={() => open(e)}>
            <span className={"home-entry-ico tone-" + e.tone}>
              <Ico name={e.icon} size={18} />
            </span>
            <span className="home-entry-body">
              <span className="home-entry-title">{e.label}</span>
              <span className="home-entry-desc">{e.desc}</span>
            </span>
            <Ico name="chevron" size={13} />
          </button>
        ))}
      </div>

      <div className="home-foot">
        <span>SLATCL · Go 重写版</span>
        <button className="linklike" onClick={() => onTool("help")} title="关于 SLATCL">
          关于与鸣谢
        </button>
      </div>
    </div>
  );
}
