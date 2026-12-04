import { useEffect, useMemo, useState } from "react";
import { DownloadService, ServerService } from "../../bindings/slatcl-go";
import { Btn, Card, Empty, Ico, LazyImg, Spinner, fmtBytes, fmtNum, toast, useAsync, useDebounced } from "../ui";

/**
 * 服务端插件（Minecraft jar）管理。
 *
 * 注意：这不是原版 PCL 的「插件系统」。原版插件系统是启动器插件
 * （PCL\Plugins 下的 plugin.json + main.xaml），在 PluginPage 里。
 * 这里是 Go 版多出来的服务端插件能力，作为扩展工具收进百宝箱，
 * 不占用原版开服页与插件页的一层侧栏。
 */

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

type Kind = "installed" | "store" | "create" | "doc";

const KINDS: { id: Kind; label: string; icon: string }[] = [
  { id: "installed", label: "已安装", icon: "plg_installed" },
  { id: "store", label: "插件广场", icon: "plg_store" },
  { id: "create", label: "创建插件", icon: "plg_create" },
  { id: "doc", label: "开发文档", icon: "plg_doc" },
];

/** 服务端 jar 插件管理，供百宝箱展开区复用。 */
export function ServerPluginsBody() {
  const { data } = useAsync<SrvInfo[]>(
    () => ServerService.List() as unknown as Promise<SrvInfo[]>,
    [],
  );
  const servers = useMemo(() => data ?? [], [data]);
  const [sel, setSel] = useState("");
  const [kind, setKind] = useState<Kind>("installed");

  useEffect(() => {
    if (!sel && servers.length > 0) setSel(servers[0].name);
  }, [servers, sel]);

  return (
    <div className="page-stack">
      <div className="seg seg-top">
        {KINDS.map((k) => (
          <button
            key={k.id}
            className={"seg-btn" + (kind === k.id ? " on" : "")}
            onClick={() => setKind(k.id)}
          >
            <Ico name={k.icon} size={13} /> {k.label}
          </button>
        ))}
      </div>

      {kind === "installed" ? (
        <>
          {servers.length > 1 && (
            <Card title="选择服务端" flush>
              <div className="filter-row" style={{ padding: "8px 12px" }}>
                {servers.map((s) => (
                  <button
                    key={s.name}
                    className={"seg-btn" + (sel === s.name ? " on" : "")}
                    onClick={() => setSel(s.name)}
                  >
                    {s.name}
                  </button>
                ))}
              </div>
            </Card>
          )}
          {!sel ? (
            <Empty title="还没有服务端" desc="插件依附于服务端，请先在「开服」里创建一个" />
          ) : (
            <InstalledBody key={sel} server={sel} />
          )}
        </>
      ) : kind === "store" ? (
        <StoreBody server={sel} />
      ) : kind === "create" ? (
        <CreateBody />
      ) : (
        <DocBody />
      )}
    </div>
  );
}

function InstalledBody({ server }: { server: string }) {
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
        <div className="page-note">Paper / Spigot 插件；装完要重启服务端。标了「已禁用」的不会加载。</div>
      </div>

      <div className="two-col">
        <div className="col">
          <Card
            title="已安装"
            extra={<Btn small variant="ghost" icon={<Ico name="refresh" />} onClick={reload} />}
            flush
          >
            {loading ? (
              <div className="pad center"><Spinner /></div>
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
                    <Btn small variant="ghost" onClick={async () => {
                      try {
                        await ServerService.TogglePlugin(p.path);
                        reload();
                      } catch (e) { toast(String(e), "err"); }
                    }}>{p.enabled ? "禁用" : "启用"}</Btn>
                    <Btn small variant="danger" onClick={async () => {
                      if (!window.confirm(`删除插件 ${p.name}？`)) return;
                      await ServerService.DeletePlugin(p.path);
                      reload();
                    }}>删除</Btn>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>

        <div className="col">
          <Card title="在线安装" extra={
            <div className="searchbox">
              <Ico name="search" />
              <input value={q} placeholder="搜插件，例如 Essentials" onChange={(e) => setQ(e.target.value)} />
            </div>
          } flush>
            <div className="filter-row" style={{ padding: "10px 12px 0" }}>
              <input className="input narrow" value={gv} placeholder="服务端版本，如 1.20.1"
                onChange={(e) => setGv(e.target.value)} spellCheck={false} />
              <span className="hint small">留空则装最新</span>
            </div>
            {searching ? (
              <div className="pad center"><Spinner /></div>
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
                    <Btn small variant="primary" disabled={!!installing} onClick={() => install(h)}>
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

function StoreBody({ server }: { server: string }) {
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
            <input value={q} placeholder="搜插件，例如 Essentials" onChange={(e) => setQ(e.target.value)} spellCheck={false} />
          </div>
          <input className="input narrow" value={gv} placeholder="服务端版本，如 1.20.1"
            onChange={(e) => setGv(e.target.value)} spellCheck={false} />
        </div>
        <div className="hint small" style={{ marginTop: 6 }}>
          没选服务端时无法安装，请先在「已安装」里选一个。
        </div>
      </Card>

      <Card title="搜索结果">
        {loading ? (
          <div className="pad center"><Spinner /></div>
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
                <Btn small variant="primary" disabled={!!installing || !server} onClick={async () => {
                  setInstalling(h.project_id);
                  try {
                    const files = await ServerService.InstallPlugin(server, h.project_id, gv.trim());
                    toast(`已安装 ${(files ?? []).length} 个文件，重启服务端生效`, "ok");
                  } catch (e) {
                    toast(e instanceof Error ? e.message : String(e), "err");
                  } finally { setInstalling(""); }
                }}>{installing === h.project_id ? "安装中" : "安装"}</Btn>
              </div>
            ))}
          </div>
        )}
      </Card>
    </div>
  );
}

function CreateBody() {
  const [copied, setCopied] = useState("");
  const copy = async (text: string, tag: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(tag);
      setTimeout(() => setCopied(""), 1600);
    } catch (e) { toast(String(e), "err"); }
  };
  const YML = `name: MyPlugin
version: 1.0.0
main: com.example.myplugin.Main
api-version: 1.20
description: 我的第一个服务端插件
permissions:
  myplugin.use:
    description: 使用主功能
    default: op
`;
  return (
    <div className="page-stack">
      <Card title="新建插件骨架">
        <div className="hint small">骨架包含主类、plugin.yml 与权限声明。生成后用 JDK 21 编译成 jar，放进服务端 plugins 目录即可加载。</div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn variant="primary" onClick={() => toast("骨架生成器需要服务端目录，稍后在「已安装」里操作", "info")}>新建插件骨架</Btn>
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

function DocBody() {
  return (
    <Card title="接口一览">
      <div className="doc-table">
        {[
          ["plugin.yml", "插件描述文件，声明 name / version / main / api-version / permissions"],
          ["权限", "在 permissions 里声明，插件宿主自动注册与校验"],
          ["事件", "实现对应事件接口即可，宿主按注册顺序派发"],
          ["配置", "声明 config 段后，插件管理页会渲染出配置界面"],
          ["日志", "插件日志会转发到服务端控制台，带插件名前缀"],
        ].map(([k, v]) => (
          <div className="doc-row" key={k}>
            <span className="doc-k">{k}</span>
            <span className="doc-v">{v}</span>
          </div>
        ))}
      </div>
    </Card>
  );
}
