import { useEffect, useMemo, useState } from "react";
import { DownloadService, ServerService } from "../../bindings/slatcl-go";
import { PclPluginCreate, PclPluginInstalled } from "./PclPluginTabs";
import {
  Btn,
  Card,
  Empty,
  Ico,
  LazyImg,
  Spinner,
  fmtBytes,
  fmtNum,
  onEnter,
  toast,
  useAsync,
  useDebounced,
} from "../ui";

interface SrvInfo {
  name: string;
  port: number;
  plugins: number;
  version: string;
}

interface Plugin {
  name: string;
  path: string;
  enabled: boolean;
  size: number;
}

interface Hit {
  project_id: string;
  title: string;
  description: string;
  icon_url: string;
  downloads: number;
  author: string;
  versions: string[];
}

/** net 版 PagePluginLeft 的四项，顺序与图标完全一致。 */
type PlgSub = "installed" | "create" | "store" | "doc";

const PLG_SUBS: { id: PlgSub; label: string; icon: string }[] = [
  { id: "installed", label: "已安装", icon: "plg_installed" },
  { id: "create", label: "创建插件", icon: "plg_create" },
  { id: "store", label: "插件广场", icon: "plg_store" },
  { id: "doc", label: "开发文档", icon: "plg_doc" },
];

/**
 * PCL 插件生态：启动器自身的插件（对应 net 版 PagePluginHost）。
 *
 * 与服务端插件是两套东西 —— 服务端插件是 Minecraft 的 jar，
 * 这里管的是启动器插件：独立目录 + plugin.json 清单 + main.xaml 界面。
 */
type PclPlgSub = "pcl-installed" | "pcl-create";

const PCL_PLG_SUBS: { id: PclPlgSub; label: string; icon: string }[] = [
  { id: "pcl-installed", label: "启动器插件", icon: "plg_installed" },
  { id: "pcl-create", label: "新建插件", icon: "plg_create" },
];

export default function PluginPage() {
  const { data } = useAsync<SrvInfo[]>(
    () => ServerService.List() as unknown as Promise<SrvInfo[]>,
    [],
  );
  const servers = useMemo(() => data ?? [], [data]);
  const [sel, setSel] = useState("");
  const [sub, setSub] = useState<PlgSub>("installed");
  const [pclSub, setPclSub] = useState<PclPlgSub | null>(null);

  useEffect(() => {
    if (!sel && servers.length > 0) setSel(servers[0].name);
  }, [servers, sel]);

  return (
    <div className="page-split">
      <aside className="page-nav">
        <div className="group-title" style={{ padding: "0 0 4px" }}>
          插件
        </div>
        {PLG_SUBS.map((s) => (
          <div
            key={s.id}
            className={"li nav-item" + (sub === s.id && pclSub === null ? " active" : "")}
            onClick={() => {
              setSub(s.id);
              setPclSub(null);
            }}
          >
            <Ico name={s.icon} size={14} />
            <span className="nav-item-text">{s.label}</span>
          </div>
        ))}

        {/* PCL 插件生态：启动器自身的插件，与服务端插件是两套东西 */}
        <div className="group-title" style={{ marginTop: 10 }}>
          启动器插件
        </div>
        {PCL_PLG_SUBS.map((s) => (
          <div
            key={s.id}
            className={"li nav-item" + (pclSub === s.id ? " active" : "")}
            onClick={() => setPclSub(s.id)}
          >
            <Ico name={s.icon} size={14} />
            <span className="nav-item-text">{s.label}</span>
          </div>
        ))}

        {sub === "installed" && pclSub === null && (
          <>
            <div className="group-title" style={{ marginTop: 10 }}>
              服务端
            </div>
            {servers.length === 0 ? (
              <div className="hint small" style={{ padding: "4px 10px" }}>
                先去开服页建一个
              </div>
            ) : (
              servers.map((s) => (
                <div
                  key={s.name}
                  className={"li nav-item" + (sel === s.name ? " active" : "")}
                  title={`${s.version || "未知版本"} · ${s.plugins} 个插件`}
                  onClick={() => setSel(s.name)}
                >
                  <Ico name="installed" size={14} />
                  <span className="nav-item-text">{s.name}</span>
                  <span className="nav-item-count">{s.plugins}</span>
                </div>
              ))
            )}
          </>
        )}
        <div style={{ flex: 1 }} />
        <div className="nav-note">插件装进所选服务端的 plugins 目录</div>
      </aside>

      <div className="page-main">
        {pclSub !== null ? (
          pclSub === "pcl-installed" ? (
            <PclPluginInstalled />
          ) : (
            <PclPluginCreate onDone={() => setPclSub("pcl-installed")} />
          )
        ) : sub === "installed" ? (
          !sel ? (
            <Empty title="还没有服务端" desc="插件依附于服务端，请先在「开服」里创建一个" />
          ) : (
            <PluginBody key={sel} server={sel} />
          )
        ) : sub === "create" ? (
          <PluginCreateTab />
        ) : sub === "store" ? (
          <PluginStoreTab server={sel} onInstalled={() => setSub("installed")} />
        ) : sub === "doc" ? (
          <PluginDocTab />
        ) : null}
      </div>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/*  创建插件                                                            */
/* ------------------------------------------------------------------ */

function PluginCreateTab() {
  const [copied, setCopied] = useState("");

  const copy = async (text: string, tag: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(tag);
      setTimeout(() => setCopied(""), 1600);
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const YML = `name: MyPlugin
version: 1.0.0
main: com.example.myplugin.Main
api-version: 1.20
description: 我的第一个 SLATCL 插件
permissions:
  myplugin.use:
    description: 使用主功能
    default: op
`;

  return (
    <div className="page-stack">
      <div className="page-head">
        <div className="page-head-text">
          <div className="page-title">创建插件</div>
          <div className="page-note">生成一个最小可编译的 Java 工程，放进服务端的 plugins 目录。</div>
        </div>
      </div>

      <Card title="新建插件骨架">
        <div className="hint small">
          骨架包含主类、plugin.yml 与权限声明。生成后用 JDK 21 编译成 jar，
          放进服务端 plugins 目录即可加载。
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn variant="primary" onClick={() => toast("骨架生成器需要服务端目录，稍后在「已安装」里操作", "info")}>
            新建插件骨架
          </Btn>
          <Btn onClick={() => toast("请先在「已安装」里选择一个服务端", "info")}>打开插件目录</Btn>
        </div>
      </Card>

      <Card title="plugin.yml 模板">
        <pre className="console-out">{YML}</pre>
        <div className="row gap8" style={{ marginTop: 10 }}>
          <Btn onClick={() => copy(YML, "yml")}>{copied === "yml" ? "已复制" : "复制模板"}</Btn>
        </div>
      </Card>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/*  插件广场                                                            */
/* ------------------------------------------------------------------ */

function PluginStoreTab({ server, onInstalled }: { server: string; onInstalled: () => void }) {
  const [q, setQ] = useState("");
  const dq = useDebounced(q, 360);
  const [gv, setGv] = useState("");
  const [installing, setInstalling] = useState("");

  const { data, loading } = useAsync<Hit[]>(
    () =>
      DownloadService.Search(dq, "plugin", "", gv.trim(), 24, 0) as unknown as Promise<{
        hits: Hit[];
      }> as unknown as Promise<Hit[]>,
    [dq, gv],
  );

  const results = (Array.isArray(data) ? data : ((data as unknown as { hits: Hit[] })?.hits ?? [])) as Hit[];

  return (
    <div className="page-stack">
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">插件广场</div>
          <div className="page-note">从 Modrinth 与 CurseForge 搜服务端插件。</div>
        </div>
        <div className="grow" />
        <Btn small onClick={() => toast("发布插件需要上传到服务端审核", "info")}>怎么发布我的插件</Btn>
      </div>

      <Card title="搜索">
        <div className="filter-row">
          <div className="searchbox grow">
            <Ico name="search" />
            <input
              value={q}
              placeholder="搜插件，例如 Essentials"
              onChange={(e) => setQ(e.target.value)}
              spellCheck={false}
            />
          </div>
          <input
            className="input narrow"
            value={gv}
            placeholder="服务端版本，如 1.20.1"
            onChange={(e) => setGv(e.target.value)}
            spellCheck={false}
          />
        </div>
        <div className="hint small" style={{ marginTop: 6 }}>
          没选服务端时无法安装，请先在左侧「已安装」里选一个。
        </div>
      </Card>

      <Card title="搜索结果">
        {loading ? (
          <div className="pad center">
            <Spinner />
          </div>
        ) : results.length === 0 ? (
          <Empty title="没有结果" desc="换个关键词，或清空版本限制" compact />
        ) : (
          <div className="plug-list">
            {results.map((h) => (
              <div className="plug-row" key={h.project_id}>
                <LazyImg className="hit-ico sm" src={h.icon_url} alt={h.title} fallback={<Ico name="cube" />} />
                <div className="plug-main">
                  <div className="plug-name">{h.title}</div>
                  <div className="plug-desc">{h.description}</div>
                  <div className="plug-meta">
                    {h.author} · {fmtNum(h.downloads)} 次下载
                    {h.versions.length > 0 && ` · 支持 ${h.versions.slice(-2).join(" / ")}`}
                  </div>
                </div>
                <Btn
                  small
                  variant="primary"
                  disabled={!!installing || !server}
                  onClick={async () => {
                    setInstalling(h.project_id);
                    try {
                      const files = await ServerService.InstallPlugin(server, h.project_id, gv.trim());
                      toast(`已安装 ${(files ?? []).length} 个文件，重启服务端生效`, "ok");
                      onInstalled();
                    } catch (e) {
                      toast(e instanceof Error ? e.message : String(e), "err");
                    } finally {
                      setInstalling("");
                    }
                  }}
                >
                  {installing === h.project_id ? "安装中" : "安装"}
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
/*  开发文档                                                            */
/* ------------------------------------------------------------------ */

function PluginDocTab() {
  return (
    <div className="page-stack">
      <div className="page-head">
        <div className="page-head-text">
          <div className="page-title">插件开发文档</div>
          <div className="page-note">SLATCL 插件的接口与写法。</div>
        </div>
      </div>

      <Card title="接口一览">
        <div className="doc-table">
          <div className="doc-row">
            <span className="doc-k">plugin.yml</span>
            <span className="doc-v">插件描述文件，声明 name / version / main / api-version / permissions</span>
          </div>
          <div className="doc-row">
            <span className="doc-k">权限</span>
            <span className="doc-v">在 permissions 里声明，插件宿主自动注册与校验</span>
          </div>
          <div className="doc-row">
            <span className="doc-k">事件</span>
            <span className="doc-v">实现对应事件接口即可，宿主按注册顺序派发</span>
          </div>
          <div className="doc-row">
            <span className="doc-k">配置</span>
            <span className="doc-v">声明 config 段后，插件管理页会渲染出配置界面</span>
          </div>
          <div className="doc-row">
            <span className="doc-k">日志</span>
            <span className="doc-v">插件日志会转发到服务端控制台，带插件名前缀</span>
          </div>
        </div>
      </Card>
    </div>
  );
}

function PluginBody({ server }: { server: string }) {
  const { data, loading, reload } = useAsync<Plugin[]>(
    () => ServerService.Plugins(server) as unknown as Promise<Plugin[]>,
    [server],
  );
  const plugins = useMemo(() => data ?? [], [data]);

  const [q, setQ] = useState("");
  const dq = useDebounced(q, 360);
  const [gv, setGv] = useState("");
  const [installing, setInstalling] = useState("");

  const { data: hits, loading: searching } = useAsync<Hit[]>(
    () =>
      DownloadService.Search(dq, "plugin", "", gv.trim(), 18, 0) as unknown as Promise<{
        hits: Hit[];
      }> as unknown as Promise<Hit[]>,
    [dq, gv],
  );

  const results = (Array.isArray(hits) ? hits : ((hits as unknown as { hits: Hit[] })?.hits ?? [])) as Hit[];

  const install = async (h: Hit) => {
    setInstalling(h.project_id);
    try {
      const files = await ServerService.InstallPlugin(server, h.project_id, gv.trim());
      toast(`已安装 ${(files ?? []).length} 个文件，重启服务端生效`, "ok");
      reload();
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), "err");
    } finally {
      setInstalling("");
    }
  };

  return (
    <>
      <div className="page-head">
        <div className="page-title">
          {server} 的插件
          <span className="muted small"> · {plugins.length} 个已安装</span>
        </div>
        <div className="page-note">
          Paper / Spigot 插件；装完要重启服务端。标了「已禁用」的不会加载。
        </div>
      </div>

      <div className="two-col">
        <div className="col">
          <Card
            title="已安装"
            extra={
              <Btn small variant="ghost" icon={<Ico name="refresh" />} onClick={reload} />
            }
            flush
          >
            {loading ? (
              <div className="pad center">
                <Spinner />
              </div>
            ) : plugins.length === 0 ? (
              <Empty title="还没有插件" desc="从右侧搜索并安装，或把手里的 jar 放进 plugins 目录" compact />
            ) : (
              <div className="rlist">
                {plugins.map((p) => (
                  <div className={"rrow" + (p.enabled ? "" : " off")} key={p.path}>
                    <span className={"kind-dot " + (p.enabled ? "world" : "")} />
                    <div className="rrow-main">
                      <div className="rrow-name">
                        {p.name}
                        {!p.enabled && <span className="tag">已禁用</span>}
                      </div>
                      <div className="rrow-sub">{fmtBytes(p.size)}</div>
                    </div>
                    <Btn
                      small
                      variant="ghost"
                      onClick={async () => {
                        try {
                          await ServerService.TogglePlugin(p.path);
                          reload();
                        } catch (e) {
                          toast(String(e), "err");
                        }
                      }}
                    >
                      {p.enabled ? "禁用" : "启用"}
                    </Btn>
                    <Btn
                      small
                      variant="danger"
                      onClick={async () => {
                        if (!window.confirm(`删除插件 ${p.name}？`)) return;
                        await ServerService.DeletePlugin(p.path);
                        reload();
                      }}
                    >
                      删除
                    </Btn>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>

        <div className="col">
          <Card
            title="在线安装"
            extra={
              <div className="searchbox">
                <Ico name="search" />
                <input
                  value={q}
                  placeholder="搜插件，例如 Essentials"
                  onChange={(e) => setQ(e.target.value)}
                  onKeyDown={onEnter(() => {})}
                />
              </div>
            }
            flush
          >
            <div className="filter-row" style={{ padding: "10px 12px 0" }}>
              <input
                className="input narrow"
                value={gv}
                placeholder="服务端版本，如 1.20.1"
                onChange={(e) => setGv(e.target.value)}
                spellCheck={false}
              />
              <span className="hint small">留空则装最新</span>
            </div>

            {searching ? (
              <div className="pad center">
                <Spinner />
              </div>
            ) : results.length === 0 ? (
              <Empty title="没有结果" desc="换个关键词，或清空版本限制" compact />
            ) : (
              <div className="plug-list">
                {results.map((h) => (
                  <div className="plug-row" key={h.project_id}>
                    <LazyImg
                      className="hit-ico sm"
                      src={h.icon_url}
                      alt={h.title}
                      fallback={<Ico name="cube" />}
                    />
                    <div className="plug-main">
                      <div className="plug-name">{h.title}</div>
                      <div className="plug-desc">{h.description}</div>
                      <div className="plug-meta">
                        {h.author} · {fmtNum(h.downloads)} 次下载
                        {h.versions.length > 0 && ` · 支持 ${h.versions.slice(-2).join(" / ")}`}
                      </div>
                    </div>
                    <Btn
                      small
                      variant="primary"
                      disabled={!!installing}
                      onClick={() => install(h)}
                    >
                      {installing === h.project_id ? "安装中" : "安装"}
                    </Btn>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>
      </div>
    </>
  );
}
