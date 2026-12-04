import { useState } from "react";
import { PluginService } from "../../bindings/slatcl-go";
import { PclPluginCreate, PclPluginInstalled } from "./PclPluginTabs";
import { Btn, Card, Empty, Ico, Spinner, toast, useAsync } from "../ui";

/**
 * 启动器插件系统 —— 原版 PCL 的插件页。
 *
 * 插件是 PCL\Plugins 下的独立文件夹，包含 plugin.json 清单与 main.xaml 界面。
 * 安装插件不需要重新编译启动器，插件只能使用清单声明的权限。
 *
 * 侧栏四项与 net 版 PagePluginLeft.xaml 完全一致：
 * 已安装 / 创建插件 / 插件广场 / 开发文档。
 *
 * 服务端 jar 插件不在这里——那是另一套东西，已收进百宝箱。
 */

type PlgSub = "installed" | "create" | "store" | "doc";

const PLG_SUBS: { id: PlgSub; label: string; icon: string }[] = [
  { id: "installed", label: "已安装", icon: "plg_installed" },
  { id: "create", label: "创建插件", icon: "plg_create" },
  { id: "store", label: "插件广场", icon: "plg_store" },
  { id: "doc", label: "开发文档", icon: "plg_doc" },
];

interface StoreEntry {
  repoFullName: string;
  name: string;
  description: string;
  author: string;
  homepage: string;
  stars: number;
  updatedAt: string;
  branch: string;
  pluginId: string;
  version: string;
  templateVersion: number;
  displayName: string;
}

export default function PluginPage() {
  const [sub, setSub] = useState<PlgSub>("installed");

  return (
    <div className="page-split">
      <aside className="page-nav">
        <div className="group-title" style={{ padding: "0 0 4px" }}>
          插件
        </div>
        {PLG_SUBS.map((s) => (
          <div
            key={s.id}
            className={"li nav-item" + (sub === s.id ? " active" : "")}
            onClick={() => setSub(s.id)}
          >
            <Ico name={s.icon} size={14} />
            <span className="nav-item-text">{s.label}</span>
          </div>
        ))}
        <div style={{ flex: 1 }} />
        <div className="nav-note">插件放在 PCL\Plugins 目录
不用重新编译启动器，清单声明权限</div>
      </aside>

      <div className="page-main">
        {sub === "installed" ? (
          <PclPluginInstalled />
        ) : sub === "create" ? (
          <PclPluginCreate onDone={() => setSub("installed")} />
        ) : sub === "store" ? (
          <PluginStoreTab />
        ) : (
          <PluginDocTab />
        )}
      </div>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/*  插件广场（GitHub 源 + 安装审计）                                     */
/* ------------------------------------------------------------------ */

function PluginStoreTab() {
  const { data, loading, reload } = useAsync<StoreEntry[]>(
    () => PluginService.StoreList() as unknown as Promise<StoreEntry[]>,
    [],
  );
  const entries = data ?? [];
  const [installing, setInstalling] = useState("");
  const [q, setQ] = useState("");

  const filtered = entries.filter((e) => {
    const t = q.trim().toLowerCase();
    return !t || `${e.name} ${e.displayName} ${e.description} ${e.author}`.toLowerCase().includes(t);
  });

  return (
    <div className="page-stack">
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">插件广场</div>
          <div className="page-note">
            只收录基于官方模板创建、带 .pcl-plugin.json 标记的仓库。安装前自动做安全审计。
          </div>
        </div>
        <div className="grow" />
        <Btn small icon={<Ico name="refresh" />} onClick={reload}>刷新</Btn>
        <Btn small icon={<Ico name="template" />} onClick={() => window.open("https://github.com/1740443398/pcl-plugin-template", "_blank")}>
          怎么发布我的插件
        </Btn>
      </div>

      <Card title="搜索">
        <div className="filter-row">
          <div className="searchbox grow">
            <Ico name="search" />
            <input value={q} placeholder="搜插件名称或作者" onChange={(e) => setQ(e.target.value)} spellCheck={false} />
          </div>
        </div>
        <div className="hint small" style={{ marginTop: 6 }}>
          安装时会自动审计插件内容，命中危险模式的会被拒绝。只装你信任的来源。
        </div>
      </Card>

      <Card title={`全部插件 · ${filtered.length}`}>
        {loading ? (
          <div className="pad center"><Spinner /></div>
        ) : filtered.length === 0 ? (
          <Empty title="没有找到插件" desc="换个关键词，或点「刷新」重新拉取" compact />
        ) : (
          <div className="plug-list">
            {filtered.map((e) => (
              <div className="plug-row" key={e.repoFullName}>
                <span className="hit-ico sm">
                  <Ico name="plg_installed" size={18} />
                </span>
                <div className="plug-main">
                  <div className="plug-name">
                    {e.displayName || e.name}
                    {e.version && <span className="muted small"> · {e.version}</span>}
                  </div>
                  <div className="plug-desc">{e.description || "暂无描述"}</div>
                  <div className="plug-meta">
                    {e.author} · ★ {e.stars} · 模板 v{e.templateVersion}
                  </div>
                </div>
                <Btn small icon={<Ico name="source" />} onClick={() => window.open(e.homepage, "_blank")}>GitHub</Btn>
                <Btn
                  small
                  variant="primary"
                  icon={<Ico name="download" size={12} />}
                  disabled={!!installing}
                  onClick={async () => {
                    setInstalling(e.repoFullName);
                    try {
                      const id = await PluginService.StoreInstall(e.repoFullName, e.branch);
                      toast(`已安装 ${id}，重启启动器生效`, "ok");
                    } catch (err) {
                      toast(err instanceof Error ? err.message : String(err), "err");
                    } finally {
                      setInstalling("");
                    }
                  }}
                >
                  {installing === e.repoFullName ? "安装中" : "安装"}
                </Btn>
              </div>
            ))}
          </div>
        )}
      </Card>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/*  开发文档（对齐原版 PageOtherPlugin 的四张表）                        */
/* ------------------------------------------------------------------ */

const DOC_TABLES: { title: string; cols: [string, string, string]; rows: string[][] }[] = [
  {
    title: "一、plugin.json 清单字段",
    cols: ["字段", "类型", "说明"],
    rows: [
      ["id", "String 必填", "唯一标识，反域名格式，如 com.example.hello"],
      ["name", "String 必填", "显示名称，也是默认的标题栏文字"],
      ["version", "String 必填", "版本号，如 1.0.0"],
      ["author", "String", "作者名"],
      ["description", "String", "一句话说明，显示在插件卡片上"],
      ["entry", "String", "入口 XAML 文件名，默认 main.xaml"],
      ["icon", "String", "头像文件名，留空自动生成首字母头像"],
      ["configPage", "String", "配置页 XAML，留空则不显示「设置」按钮"],
      ["category", "String", "分类，用于列表分组"],
      ["homepage", "String", "主页地址，显示「主页」按钮"],
      ["titlebar", "Boolean", "为 true 时在标题栏加入口"],
      ["needNetwork", "Boolean", "声明需要网络，影响审计提示"],
      ["needPlayerData", "Boolean", "声明要读玩家数据，供用户判断"],
      ["minVersionCode", "Integer", "最低启动器版本码，低于此值拒绝加载"],
    ],
  },
  {
    title: "二、main.xaml 可用控件",
    cols: ["控件", "常用属性", "说明"],
    rows: [
      ["MyCard", "Title", "卡片容器，最外层通常用它"],
      ["MyButton", "Text", "按钮，事件用 AddHandler 或 Handles"],
      ["MyTextBox", "Text, HintText", "输入框"],
      ["MyComboBox", "Items, SelectedIndex", "下拉框，配合 MyComboBoxItem"],
      ["MyCheckBox", "Text, Checked", "复选框"],
      ["MyListItem", "Title, Info", "列表项，Type 可设 RadioBox"],
      ["MyIconButton", "Logo, ToolTip", "图标按钮，Logo 是 SVG path"],
      ["MyHint", "Text, Theme", "提示条，Theme 可为 Blue/Green/Yellow/Red"],
      ["MyImage", "Source", "图片，可读插件目录内的文件"],
      ["MySlider", "Value, Min, Max", "滑块"],
      ["TextBlock", "Text, FontSize", "文本，必须设 TextWrapping=Wrap"],
      ["Grid / StackPanel", "-", "布局容器，不要写死 Height"],
    ],
  },
  {
    title: "三、可用主题资源",
    cols: ["资源", "类型", "说明"],
    rows: [
      ["ColorBrush1", "Brush", "正文文字"],
      ["ColorBrush2", "Brush", "次要文字"],
      ["ColorBrush3", "Brush", "强调与标题"],
      ["ColorBrushGray1", "Brush", "浅色背景块"],
      ["ColorBrushGray2", "Brush", "分隔线与占位"],
      ["ColorBrushGray3", "Brush", "小字说明"],
      ["ColorBrushBackground", "Brush", "页面背景"],
    ],
  },
  {
    title: "四、安全审计规则",
    cols: ["模式", "级别", "说明"],
    rows: [
      ["进程执行", "危险", "插件不能启动外部程序。这是硬限制。"],
      ["注册表写入", "危险", "插件不能写注册表。"],
      ["本地文件读取", "危险", "插件不能访问插件目录之外的本地路径。"],
      ["远程代码", "危险", "插件不能动态执行代码或创建 ActiveX 对象。"],
      ["路径穿越", "危险", "插件不能引用插件目录之外的路径。"],
      ["网络访问", "注意", "插件会向外部地址发请求，确认域名可信。"],
      ["剪贴板", "注意", "插件可能读写剪贴板。"],
      ["输入模拟", "注意", "插件可能模拟键鼠输入。"],
    ],
  },
];

function PluginDocTab() {
  return (
    <div className="page-stack">
      <Card title="插件开发文档">
        <div className="hint small">
          完整的清单字段、可用控件与排查方法。照着写就能做出能用的插件。
        </div>
      </Card>
      {DOC_TABLES.map((t) => (
        <Card key={t.title} title={t.title}>
          <div className="doc-table">
            {t.rows.map((r) => (
              <div className="doc-row" key={r[0]}>
                <span className="doc-k">{r[0]}</span>
                <span className="doc-v"><b>{r[1]}</b> — {r[2]}</span>
              </div>
            ))}
          </div>
        </Card>
      ))}
    </div>
  );
}
