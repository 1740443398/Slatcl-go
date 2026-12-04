import { useCallback, useEffect, useState } from "react";
import { InstanceService, LaunchService, ResourceService } from "../../bindings/slatcl-go";
import type { Meta } from "../../bindings/slatcl-go/internal/minecraft/models";
import { Btn, Card, CheckBox, Empty, Field, Ico, Modal, Segmented, Spinner, toast } from "../ui";

/* ---------------------------------------------------------------------------
   版本管理：对应 net 版 PageInstance 体系。

   net 版的左侧有四项：概览、设置、Mod 管理、导出。
   这里保持同样的四项与同样的顺序，左侧也是同样的图标。
   --------------------------------------------------------------------------- */

type Sub = "overview" | "setup" | "mod" | "export";

const SUBS: { id: Sub; label: string; icon: string }[] = [
  { id: "overview", label: "概览", icon: "inst_overall" },
  { id: "setup", label: "设置", icon: "inst_setup" },
  { id: "mod", label: "Mod 管理", icon: "inst_mod" },
  { id: "export", label: "导出", icon: "inst_export" },
];

/** net 版 Mod 管理页的四个筛选。 */
const MOD_FILTERS = [
  { value: "all", label: "全部" },
  { value: "enabled", label: "已启用" },
  { value: "disabled", label: "已禁用" },
  { value: "update", label: "可更新" },
];

interface ModRow {
  name: string;
  file: string;
  path: string;
  size: number;
  modTime: string;
  enabled: boolean;
  version: string;
  loader: string;
  mcVer: string;
  deps: string[];
  extra: Record<string, string>;
}

interface RecycleRow {
  id: string;
  name: string;
  path: string;
  size: number;
  time: string;
  restore: string;
}

interface DepIssue {
  mod: string;
  kind: string;
  requires: string;
  advice: string;
}

interface Overview {
  id: string;
  path: string;
  exists: boolean;
  icon: string;
  showType: string;
  hidden: boolean;
  starred: boolean;
  desc: string;
  modCount: number;
  totalMB: number;
  folders: string[];
  files: string[];
}

interface InstSettings {
  versionId: string;
  title: string;
  info: string;
  javaPath: string;
  javaMode: string;
  ramType: string;
  ramCustom: number;
  ramOptimize: string;
  serverLogin: string;
  serverEnter: string;
  jvmArgs: string;
  gameArgs: string;
  preRun: string;
  gc: string;
  waitPreRun: boolean;
  disableModUpdate: boolean;
  disableAssets: boolean;
  disableJLW: boolean;
  disableUnsafe: boolean;
  offlineSkin: string;
  customSkin: boolean;
  skinServer: string;
}

export default function InstancePage() {
  const [sub, setSub] = useState<Sub>("overview");
  const [versions, setVersions] = useState<Meta[]>([]);
  const [version, setVersion] = useState("");
  const [loading, setLoading] = useState(true);

  const loadVersions = useCallback(async () => {
    setLoading(true);
    try {
      const ds = await LaunchService.Dirs();
      const dir = (ds ?? [])[0]?.path ?? "";
      const list = (await LaunchService.Versions(dir)) as Meta[];
      setVersions(list ?? []);
      setVersion((prev) => prev || (list ?? [])[0]?.id || "");
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadVersions();
  }, [loadVersions]);

  return (
    <>
      <div className="left">
        <div className="group-title">版本管理</div>
        {SUBS.map((s) => (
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
        <div className="nav-note">对单个版本生效的设置</div>
      </div>

      <div className="right">
        <div className="page-head row">
          <div className="page-head-text">
            <div className="page-title">版本管理</div>
            <div className="page-note">{SUBS.find((s) => s.id === sub)?.label}</div>
          </div>
          <div className="grow" />
          <select
            className="select"
            value={version}
            onChange={(e) => setVersion(e.target.value)}
            style={{ maxWidth: 240 }}
          >
            {versions.length === 0 && <option value="">没有可用版本</option>}
            {versions.map((v) => (
              <option key={v.id} value={v.id}>
                {v.id}
              </option>
            ))}
          </select>
          <Btn small icon={<Ico name="refresh" />} onClick={loadVersions}>
            刷新
          </Btn>
        </div>

        {loading ? (
          <div className="row" style={{ padding: "40px 0", justifyContent: "center" }}>
            <Spinner />
          </div>
        ) : !version ? (
          <Empty title="没有可用版本" desc="先去下载页装一个版本。" />
        ) : sub === "overview" ? (
          <OverviewTab version={version} onChanged={loadVersions} />
        ) : sub === "setup" ? (
          <SetupTab version={version} />
        ) : sub === "mod" ? (
          <ModTab version={version} />
        ) : (
          <ExportTab version={version} />
        )}
      </div>
    </>
  );
}

/* ------------------------------------------------------------------ */
/*  概览                                                                */
/* ------------------------------------------------------------------ */

function OverviewTab({ version, onChanged }: { version: string; onChanged: () => void }) {
  const [ov, setOv] = useState<Overview | null>(null);
  const [icon, setIcon] = useState("auto");
  const [showType, setShowType] = useState("auto");
  const [desc, setDesc] = useState("");

  const reload = useCallback(async () => {
    try {
      const r = (await InstanceService.Overview(version)) as Overview;
      setOv(r);
      setIcon(r?.icon ?? "auto");
      setShowType(r?.showType ?? "auto");
      setDesc(r?.desc ?? "");
    } catch (e) {
      toast(String(e), "err");
    }
  }, [version]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const save = async () => {
    try {
      await InstanceService.SetOverview(version, icon, showType, desc);
      toast("已保存", "ok");
      reload();
      onChanged();
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const toggleStar = async () => {
    try {
      const on = await InstanceService.ToggleStar(version);
      toast(on ? "已加入收藏夹" : "已取消收藏", "ok");
      reload();
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const openFolder = async (kind: string) => {
    try {
      const p = await InstanceService.FolderPath(version, kind);
      await LaunchService.OpenGameDir(p);
    } catch (e) {
      toast(String(e), "err");
    }
  };

  return (
    <>
      <Card title="个性化">
        <Field label="显示图标" wide={70} nowrap>
          <select className="select" value={icon} onChange={(e) => setIcon(e.target.value)}>
            <option value="auto">自动</option>
            <option value="vanilla">原版游戏</option>
            <option value="mod">Mod</option>
            <option value="modpack">整合包</option>
            <option value="server">服务端</option>
            <option value="custom">自定义…</option>
          </select>
        </Field>
        <Field label="显示类型" wide={70} nowrap>
          <select className="select" value={showType} onChange={(e) => setShowType(e.target.value)}>
            <option value="auto">自动</option>
            <option value="hidden">从版本列表中隐藏</option>
            <option value="modded">可安装 Mod 的版本</option>
            <option value="normal">常规版本</option>
            <option value="rare">不常用版本</option>
            <option value="april">愚人节版本</option>
          </select>
        </Field>
        <Field label="版本描述" wide={70} nowrap>
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={desc}
            placeholder="给这个版本写一句说明"
            onChange={(e) => setDesc(e.target.value)}
          />
        </Field>
        <div className="row gap8" style={{ marginTop: 10, flexWrap: "wrap" }}>
          <Btn variant="primary" onClick={save}>
            保存
          </Btn>
          <Btn onClick={toggleStar}>{ov?.starred ? "取消收藏" : "加入收藏夹"}</Btn>
          <Btn onClick={() => toast("修改版本名：保存时填写的版本描述即为显示名", "info")}>修改版本名</Btn>
          <Btn onClick={() => toast("修改版本描述：见上方的「版本描述」输入框", "info")}>修改版本描述</Btn>
        </div>
      </Card>

      <Card title="快捷方式">
        <div className="row gap8" style={{ flexWrap: "wrap" }}>
          <Btn onClick={() => openFolder("version")}>
            <Ico name="folder" size={12} /> 版本文件夹
          </Btn>
          <Btn onClick={() => openFolder("saves")}>
            <Ico name="save" size={12} /> 存档文件夹
          </Btn>
          <Btn onClick={() => openFolder("mods")}>
            <Ico name="mod" size={12} /> Mod 文件夹
          </Btn>
          <Btn onClick={() => openFolder("screenshots")}>
            <Ico name="shot" size={12} /> 截图文件夹
          </Btn>
        </div>
      </Card>

      <Card title="高级管理">
        <div className="scan-scope">
          <div>
            <span className="scope-k">版本目录</span>
            <span className="scope-v">{ov?.path ?? "—"}</span>
          </div>
          <div>
            <span className="scope-k">已装 Mod</span>
            <span className="scope-v">{ov?.modCount ?? 0} 个</span>
          </div>
          <div>
            <span className="scope-k">占用空间</span>
            <span className="scope-v">{ov?.totalMB ?? 0} MB</span>
          </div>
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={() => toast("导出启动脚本功能在「导出」子页", "info")}>导出启动脚本</Btn>
          <Btn onClick={() => toast("补全文件需要重新下载缺失资源", "info")}>补全文件</Btn>
          <Btn onClick={() => toast("检查 Mod 更新在「Mod 管理」子页", "info")}>检查 Mod 更新</Btn>
          <Btn
            variant="danger"
            onClick={async () => {
              if (!confirm(`确定删除版本 ${version}？该操作不可撤销。`)) return;
              try {
                await InstanceService.DeleteVersion(version);
                toast("版本已删除", "ok");
                onChanged();
              } catch (e) {
                toast(String(e), "err");
              }
            }}
          >
            删除版本
          </Btn>
        </div>
      </Card>
    </>
  );
}

/* ------------------------------------------------------------------ */
/*  设置                                                                */
/* ------------------------------------------------------------------ */

function SetupTab({ version }: { version: string }) {
  const [st, setSt] = useState<InstSettings | null>(null);

  const reload = useCallback(async () => {
    try {
      setSt((await InstanceService.InstanceSettingsOf(version)) as InstSettings);
    } catch (e) {
      toast(String(e), "err");
    }
  }, [version]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const set = (patch: Partial<InstSettings>) => {
    setSt((prev) => (prev ? { ...prev, ...patch } : prev));
  };

  const save = async () => {
    if (!st) return;
    try {
      await InstanceService.SaveInstanceSettings(st);
      toast("版本设置已保存", "ok");
    } catch (e) {
      toast(String(e), "err");
    }
  };

  if (!st) {
    return (
      <div className="row" style={{ padding: "40px 0", justifyContent: "center" }}>
        <Spinner />
      </div>
    );
  }

  return (
    <>
      <div className="hint small" style={{ marginBottom: 10 }}>
        这些设置只对该游戏版本生效，不影响其他版本。
      </div>

      <Card title="启动选项">
        <Field label="窗口标题" wide={70} nowrap hint="留空跟随全局设置">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={st.title ?? ""}
            placeholder="跟随全局设置"
            onChange={(e) => set({ title: e.target.value })}
          />
        </Field>
        <Field label="窗口信息" wide={70} nowrap hint="游戏主界面左下角那一行">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={st.info ?? ""}
            placeholder="跟随全局设置"
            onChange={(e) => set({ info: e.target.value })}
          />
        </Field>
        <Field label="Java 选择" wide={70} nowrap>
          <select className="select" value={st.javaMode ?? "auto"} onChange={(e) => set({ javaMode: e.target.value })}>
            <option value="auto">自动选择</option>
            <option value="autoVersion">自动选择指定版本的 Java</option>
            <option value="versionDir">使用版本文件夹中的 Java</option>
            <option value="custom">使用指定的 Java</option>
          </select>
        </Field>
        {st.javaMode === "custom" && (
          <Field label="Java 路径" wide={70} nowrap>
            <input
              className="input"
              style={{ flex: 1, minWidth: 0 }}
              value={st.javaPath ?? ""}
              placeholder="C:\\Program Files\\Java\\jdk-21\\bin\\javaw.exe"
              onChange={(e) => set({ javaPath: e.target.value })}
            />
          </Field>
        )}
        <Field label="内存分配" wide={70} nowrap>
          <select className="select" value={st.ramType ?? "global"} onChange={(e) => set({ ramType: e.target.value })}>
            <option value="global">跟随全局设置</option>
            <option value="auto">自动配置</option>
            <option value="custom">自定义</option>
          </select>
        </Field>
        {st.ramType === "custom" && (
          <Field label="自定义内存" wide={70} nowrap>
            <input
              className="input"
              style={{ width: 120, flex: "0 0 120px" }}
              type="number"
              value={st.ramCustom ?? 4096}
              onChange={(e) => set({ ramCustom: Number(e.target.value) })}
            />
            <span className="hint small">MB</span>
          </Field>
        )}
        <Field label="内存优化" wide={70} nowrap>
          <select
            className="select"
            value={st.ramOptimize ?? "global"}
            onChange={(e) => set({ ramOptimize: e.target.value })}
          >
            <option value="global">跟随全局设置</option>
            <option value="on">开启</option>
            <option value="off">关闭</option>
          </select>
        </Field>
      </Card>

      <Card title="服务器">
        <Field label="登录方式" wide={70} nowrap>
          <select
            className="select"
            value={st.serverLogin ?? ""}
            onChange={(e) => set({ serverLogin: e.target.value })}
          >
            <option value="">正版登录或离线登录</option>
            <option value="ms">仅正版登录</option>
            <option value="legacy">仅离线登录</option>
            <option value="nide">第三方登录：统一通行证</option>
            <option value="auth">第三方登录：Authlib Injector 或 LittleSkin</option>
          </select>
        </Field>
        <Field label="自动进入服务器" wide={70} nowrap hint="英文冒号分隔 IP 与端口">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={st.serverEnter ?? ""}
            placeholder="233.233.233.233:12345"
            onChange={(e) => set({ serverEnter: e.target.value })}
          />
        </Field>
      </Card>

      <Card title="存档备份" extra={<span className="hint small">在「本地资源 → 备份与还原点」里管理</span>}>
        <div className="row gap8">
          <Btn onClick={() => toast("请到「更多 → 本地资源 → 备份与还原点」查看并还原备份", "info")}>
            查看并还原备份
          </Btn>
        </div>
      </Card>

      <Card title="高级选项">
        <Field label="Java 虚拟机参数" wide={70} nowrap hint="没有把握请不要改">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={st.jvmArgs ?? ""}
            placeholder="跟随全局设置"
            onChange={(e) => set({ jvmArgs: e.target.value })}
          />
        </Field>
        <Field label="游戏参数" wide={70} nowrap hint="会拼在启动参数末尾">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={st.gameArgs ?? ""}
            placeholder="跟随全局设置"
            onChange={(e) => set({ gameArgs: e.target.value })}
          />
        </Field>
        <Field label="预执行命令" wide={70} nowrap hint="游戏启动前先跑的命令">
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={st.preRun ?? ""}
            placeholder="跟随全局设置"
            onChange={(e) => set({ preRun: e.target.value })}
          />
        </Field>
        <Field label="垃圾回收器" wide={70} nowrap>
          <select className="select" value={st.gc ?? ""} onChange={(e) => set({ gc: e.target.value })}>
            <option value="">跟随全局设置</option>
            <option value="zgc">尽量使用 ZGC</option>
            <option value="generational-zgc">尽量使用分代 ZGC</option>
            <option value="g1">标准 G1GC</option>
            <option value="tuned-g1">调优 G1GC</option>
            <option value="none">不指定（可自定义）</option>
          </select>
        </Field>
        <div style={{ marginTop: 10, display: "flex", flexDirection: "column", gap: 8 }}>
          <CheckBox checked={!!st.waitPreRun} onChange={(v) => set({ waitPreRun: v })} label="等待命令执行完成后再继续启动" />
          <CheckBox
            checked={!!st.disableModUpdate}
            onChange={(v) => set({ disableModUpdate: v })}
            label="禁止为此版本更新 Mod"
          />
          <CheckBox
            checked={!!st.disableAssets}
            onChange={(v) => set({ disableAssets: v })}
            label="完全不更改 assets，不校验 libraries 与主 jar"
          />
          <CheckBox checked={!!st.disableJLW} onChange={(v) => set({ disableJLW: v })} label="禁用 Java Launch Wrapper" />
          <CheckBox
            checked={!!st.disableUnsafe}
            onChange={(v) => set({ disableUnsafe: v })}
            label="禁用 LWJGL Unsafe Agent"
          />
          <CheckBox checked={!!st.customSkin} onChange={(v) => set({ customSkin: v })} label="启用自定义皮肤（全版本）" />
        </div>
      </Card>

      <div className="row gap8" style={{ marginTop: 12 }}>
        <Btn variant="primary" onClick={save}>
          保存版本设置
        </Btn>
      </div>
    </>
  );
}

/* ------------------------------------------------------------------ */
/*  Mod 管理                                                            */
/* ------------------------------------------------------------------ */

function ModTab({ version }: { version: string }) {
  const [mods, setMods] = useState<ModRow[]>([]);
  const [filter, setFilter] = useState("all");
  const [q, setQ] = useState("");
  const [sel, setSel] = useState<Set<string>>(new Set());
  const [loading, setLoading] = useState(true);
  const [issues, setIssues] = useState<DepIssue[]>([]);
  const [recycle, setRecycle] = useState<RecycleRow[]>([]);
  const [recycleOpen, setRecycleOpen] = useState(false);

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      const list = (await InstanceService.Mods(version)) as ModRow[];
      setMods(list ?? []);
      setSel(new Set());
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setLoading(false);
    }
  }, [version]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const shown = mods.filter((m) => {
    if (filter === "enabled" && !m.enabled) return false;
    if (filter === "disabled" && m.enabled) return false;
    if (filter === "update") return false;
    if (q && !`${m.name} ${m.file}`.toLowerCase().includes(q.toLowerCase())) return false;
    return true;
  });

  const toggleSel = (path: string) => {
    setSel((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };

  const doToggle = async (m: ModRow) => {
    try {
      await InstanceService.ToggleMod(m.path);
      reload();
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const doDelete = async () => {
    if (sel.size === 0) return;
    if (!confirm(`确定删除选中的 ${sel.size} 个 Mod？会进回收站，可以还原。`)) return;
    try {
      const r = await InstanceService.DeleteMods(version, Array.from(sel));
      const n = r as unknown as number;
      toast(`已移入回收站 ${n} 个`, "ok");
      reload();
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const installFromFile = async () => {
    try {
      const picked = await ResourceService.Install("mods");
      if (!picked || picked.length === 0) {
        toast("没有选择文件", "info");
        return;
      }
      toast(`已安装 ${picked.length} 个文件`, "ok");
      reload();
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const downloadNewMod = async () => {
    toast("请到「下载 → Mod」搜索并安装新 Mod", "info");
  };

  const openMods = async () => {
    try {
      const p = await InstanceService.OpenModsFolder(version);
      await LaunchService.OpenGameDir(p);
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const checkDeps = async () => {
    try {
      const list = (await InstanceService.CheckDeps(version)) as DepIssue[];
      setIssues(list ?? []);
      if (!list || list.length === 0) toast("前置依赖都齐全", "ok");
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const openRecycle = async () => {
    try {
      const list = (await InstanceService.RecycleList(version)) as RecycleRow[];
      setRecycle(list ?? []);
      setRecycleOpen(true);
    } catch (e) {
      toast(String(e), "err");
    }
  };

  return (
    <>
      <Card
        title="Mod 管理"
        extra={
          <>
            <Btn small icon={<Ico name="folder" />} onClick={openMods}>
              打开文件夹
            </Btn>
            <Btn small icon={<Ico name="plus" />} onClick={installFromFile}>
              从文件安装
            </Btn>
            <Btn small icon={<Ico name="download" />} onClick={downloadNewMod}>
              下载新 Mod
            </Btn>
            <Btn small icon={<Ico name="check" />} onClick={checkDeps}>
              检查依赖
            </Btn>
            <Btn small icon={<Ico name="cleanup" />} onClick={openRecycle}>
              回收站
            </Btn>
            <Btn small icon={<Ico name="refresh" />} onClick={reload}>
              刷新
            </Btn>
          </>
        }
      >
        <div className="row gap8" style={{ flexWrap: "wrap", marginBottom: 10 }}>
          <div className="searchbox grow">
            <Ico name="search" />
            <input
              value={q}
              placeholder="搜索 Mod 名称 / 描述 / 标签"
              onChange={(e) => setQ(e.target.value)}
              spellCheck={false}
            />
          </div>
          <Segmented value={filter} onChange={setFilter} items={MOD_FILTERS} />
          <Btn
            small
            onClick={() =>
              setSel((prev) =>
                prev.size === shown.length ? new Set() : new Set(shown.map((m) => m.path)),
              )
            }
          >
            {sel.size === shown.length && shown.length > 0 ? "取消选择" : "全选"}
          </Btn>
        </div>

        {issues.length > 0 && (
          <div className="note red" style={{ marginBottom: 10 }}>
            {issues.map((i, k) => (
              <div key={k}>
                {i.mod}：{i.advice}
              </div>
            ))}
          </div>
        )}

        {loading ? (
          <div className="row" style={{ padding: "26px 0", justifyContent: "center" }}>
            <Spinner />
            <span className="hint small">正在加载 Mod 列表…</span>
          </div>
        ) : shown.length === 0 ? (
          <Empty
            compact
            title="没有 Mod"
            desc="把 jar 拖进 mods 文件夹，或从下载页搜索安装。"
            action={<Btn onClick={openMods}>打开 Mod 文件夹</Btn>}
          />
        ) : (
          <div className="applist stack-in">
            {shown.map((m, mi) => (
              <div className={"applist-row" + (sel.has(m.path) ? " selected" : "")} key={m.path} style={{ ["--i" as string]: mi }}>
                <span
                  className={"mod-check" + (sel.has(m.path) ? " on" : "")}
                  onClick={() => toggleSel(m.path)}
                  title="选择"
                />
                <div className="applist-main">
                  <div className="applist-name">
                    {m.name}
                    {!m.enabled && <span className="applist-ver">已禁用</span>}
                    {m.version && <span className="applist-ver">v{m.version}</span>}
                    {m.loader && <span className="applist-ver">{m.loader}</span>}
                  </div>
                  <div className="applist-path" title={m.file}>
                    {m.file}
                  </div>
                </div>
                <div className="applist-meta">
                  <Btn small onClick={() => doToggle(m)}>
                    {m.enabled ? "禁用" : "启用"}
                  </Btn>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      {sel.size > 0 && (
        <div className="row gap8" style={{ marginTop: 10, flexWrap: "wrap" }}>
          <Btn onClick={() => toast("更新功能需要联网，稍后实现", "info")}>更新</Btn>
          <Btn onClick={() => toast("批量启用", "info")}>启用</Btn>
          <Btn onClick={() => toast("批量禁用", "info")}>禁用</Btn>
          <Btn variant="danger" onClick={doDelete}>
            删除
          </Btn>
          <Btn onClick={() => setSel(new Set())}>取消选择</Btn>
        </div>
      )}

      <Modal open={recycleOpen} onClose={() => setRecycleOpen(false)} title="回收站" width={640}>
        {recycle.length === 0 ? (
          <Empty compact title="回收站是空的" desc="删除的 Mod 会先放到这里。" />
        ) : (
          <div className="applist">
            {recycle.map((r) => (
              <div className="applist-row" key={r.id}>
                <div className="applist-main">
                  <div className="applist-name">{r.name}</div>
                  <div className="applist-path">{r.time}</div>
                </div>
                <div className="applist-meta">
                  <Btn
                    small
                    onClick={async () => {
                      try {
                        await InstanceService.RestoreMod(version, r.id);
                        toast("已还原", "ok");
                        setRecycleOpen(false);
                        reload();
                      } catch (e) {
                        toast(String(e), "err");
                      }
                    }}
                  >
                    还原
                  </Btn>
                  <Btn
                    small
                    variant="danger"
                    onClick={async () => {
                      try {
                        await InstanceService.PurgeMod(version, r.id);
                        toast("已彻底删除", "ok");
                        setRecycleOpen(false);
                      } catch (e) {
                        toast(String(e), "err");
                      }
                    }}
                  >
                    彻底删除
                  </Btn>
                </div>
              </div>
            ))}
          </div>
        )}
        <div className="row gap8" style={{ marginTop: 12 }}>
          <Btn
            variant="danger"
            onClick={async () => {
              if (!confirm("确定清空回收站？此操作不可撤销。")) return;
              try {
                const n = await InstanceService.ClearRecycle(version);
                toast(`已清空 ${n} 项`, "ok");
                setRecycleOpen(false);
              } catch (e) {
                toast(String(e), "err");
              }
            }}
          >
            清空回收站
          </Btn>
        </div>
      </Modal>
    </>
  );
}

/* ------------------------------------------------------------------ */
/*  导出                                                                */
/* ------------------------------------------------------------------ */

function ExportTab({ version }: { version: string }) {
  const [name, setName] = useState(version);
  const [ver, setVer] = useState("1.0.0");
  const [opts, setOpts] = useState({
    basic: true,
    options: true,
    mods: true,
    resourcePacks: true,
    shaderPacks: true,
    shaderPackSettings: false,
    saves: false,
    java: false,
    pcl: false,
    pclCustom: false,
    include: false,
    modrinth: true,
  });
  const [busy, setBusy] = useState(false);

  const doExport = async () => {
    setBusy(true);
    try {
      const r = await InstanceService.Export({
        versionId: version,
        name,
        version: ver,
        ...opts,
      });
      const rr = r as unknown as { ok: boolean; path: string; files: number; message: string };
      if (rr?.ok) {
        toast(`导出完成：${rr.files} 个文件`, "ok");
      } else {
        toast(rr?.message || "导出失败", "err");
      }
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <div className="hint small" style={{ marginBottom: 10 }}>
        受整合包规范限制，导出的整合包不会包含 OptiFine。
      </div>

      <Card title="导出整合包">
        <Field label="整合包名称" wide={70} nowrap>
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={name}
            maxLength={100}
            onChange={(e) => setName(e.target.value)}
          />
        </Field>
        <Field label="整合包版本" wide={70} nowrap>
          <input
            className="input"
            style={{ width: 200, flex: "0 0 200px" }}
            value={ver}
            maxLength={100}
            onChange={(e) => setVer(e.target.value)}
          />
        </Field>
        <div className="section-head" style={{ marginTop: 14 }}>包含内容</div>
        <div style={{ display: "flex", flexDirection: "column", gap: 8, marginTop: 6 }}>
          <CheckBox checked={opts.basic} onChange={(v) => setOpts({ ...opts, basic: v })} label="基础文件（config / defaultconfigs / scripts）" />
          <CheckBox checked={opts.options} onChange={(v) => setOpts({ ...opts, options: v })} label="设置文件（options.txt 等）" />
          <CheckBox checked={opts.mods} onChange={(v) => setOpts({ ...opts, mods: v })} label="Mod" />
          <CheckBox checked={opts.resourcePacks} onChange={(v) => setOpts({ ...opts, resourcePacks: v })} label="资源包" />
          <CheckBox checked={opts.shaderPacks} onChange={(v) => setOpts({ ...opts, shaderPacks: v })} label="光影包" />
          <CheckBox
            checked={opts.shaderPackSettings}
            onChange={(v) => setOpts({ ...opts, shaderPackSettings: v })}
            label="光影包设置"
          />
          <CheckBox checked={opts.saves} onChange={(v) => setOpts({ ...opts, saves: v })} label="存档" />
          <CheckBox checked={opts.java} onChange={(v) => setOpts({ ...opts, java: v })} label="Java 运行时" />
          <CheckBox checked={opts.pcl} onChange={(v) => setOpts({ ...opts, pcl: v })} label="PCL 配置" />
          <CheckBox checked={opts.pclCustom} onChange={(v) => setOpts({ ...opts, pclCustom: v })} label="PCL 自定义文件" />
        </div>

        <div className="section-head" style={{ marginTop: 16 }}>高级选项</div>
        <div className="hint small">
          建议仅在无法稳定连接 CurseForge 或 Modrinth 时才打包资源文件。请不要公开发布含资源文件的整合包，这会违反部分 Mod 的使用协议。
        </div>
        <div style={{ display: "flex", flexDirection: "column", gap: 8, marginTop: 8 }}>
          <CheckBox
            checked={opts.include}
            onChange={(v) => setOpts({ ...opts, include: v })}
            label="打包资源文件，以避免在导入时下载"
          />
          <CheckBox
            checked={opts.modrinth}
            onChange={(v) => setOpts({ ...opts, modrinth: v })}
            label="仅从 Modrinth 下载资源文件"
          />
        </div>

        <div className="row gap8" style={{ marginTop: 14, flexWrap: "wrap" }}>
          <Btn variant="primary" onClick={doExport} disabled={busy}>
            {busy ? "导出中…" : "开始导出"}
          </Btn>
          <Btn onClick={() => toast("读取配置：选择之前保存的导出配置", "info")}>读取配置</Btn>
          <Btn onClick={() => toast("保存配置：把当前选项存下来", "info")}>保存配置</Btn>
          <Btn onClick={() => window.open("https://github.com/00ll00/SLATCL", "_blank")}>整合包制作指南</Btn>
        </div>
      </Card>
    </>
  );
}
