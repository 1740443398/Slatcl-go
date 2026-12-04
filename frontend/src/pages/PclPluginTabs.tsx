import { useCallback, useEffect, useState } from "react";
import { PluginService } from "../../bindings/slatcl-go";
import { Btn, Card, CheckBox, Empty, Ico, Modal, toast } from "../ui";

interface PluginManifest {
  id: string;
  name: string;
  version: string;
  author: string;
  description: string;
  entry: string;
  icon: string;
  configPage: string;
  category: string;
  homepage: string;
  minVersionCode: number;
  needNetwork: boolean;
  needPlayerData: boolean;
  needExecute: boolean;
  runtime: string;
  permissions: string[];
}

interface PluginRow {
  manifest: PluginManifest;
  directory: string;
  entryPath: string;
  iconPath: string;
  enabled: boolean;
  failureReason: string;
  id: string;
  name: string;
  version: string;
}

/**
 * PclPluginInstalled —— 对应 net 版 PageOtherPlugin 的「已安装」子页。
 *
 * 扫描 PCL\Plugins 下的独立插件目录，每个插件含 plugin.json 清单与 main.xaml 界面。
 * 单个插件加载失败只标记原因，不影响其它插件。
 */
export function PclPluginInstalled() {
  const [plugins, setPlugins] = useState<PluginRow[]>([]);
  const [loading, setLoading] = useState(true);
  const [detail, setDetail] = useState<PluginRow | null>(null);
  const [entry, setEntry] = useState("");
  const [editing, setEditing] = useState(false);
  const [scaffoldOpen, setScaffoldOpen] = useState(false);
  const [scaffoldId, setScaffoldId] = useState("com.example.demo");
  const [scaffoldName, setScaffoldName] = useState("示例插件");
  const [busy, setBusy] = useState(false);
  const [draft, setDraft] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const list = (await PluginService.Scan()) as unknown as PluginRow[];
      setPlugins(list ?? []);
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const openDetail = async (p: PluginRow) => {
    setDetail(p);
    setEditing(false);
    try {
      const raw = (await PluginService.ReadEntry(p.id)) as unknown as string;
      setEntry(raw ?? "");
      setDraft(raw ?? "");
    } catch (e) {
      setEntry("");
      setDraft("");
      toast(String(e), "err");
    }
  };

  const saveEntry = async () => {
    if (!detail) return;
    try {
      await PluginService.WriteEntry(detail.id, draft);
      toast("已保存，回到「已安装」重新扫描即可看到效果", "ok");
      setEditing(false);
      void load();
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const toggle = async (p: PluginRow, enabled: boolean) => {
    try {
      await PluginService.SetEnabled(p.id, enabled);
      void load();
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const remove = async (p: PluginRow) => {
    try {
      await PluginService.Remove(p.id);
      toast("插件已删除", "ok");
      setDetail(null);
      void load();
    } catch (e) {
      toast(String(e), "err");
    }
  };

  return (
    <div className="page-stack">
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">已安装</div>
          <div className="page-note">
            插件是独立文件夹，包含 plugin.json 清单与 main.xaml 界面。安装插件不需要重新编译启动器。
            插件只能声明并使用清单里写明的权限，无法读取账号凭据。
          </div>
        </div>
        <div className="grow" />
        <Btn small icon={<Ico name="folder" />} onClick={() => PluginService.OpenFolder()}>
          打开插件目录
        </Btn>
        <Btn small icon={<Ico name="refresh" />} onClick={load}>
          重新扫描
        </Btn>
        <Btn small variant="primary" icon={<Ico name="plg_create" />} onClick={() => setScaffoldOpen(true)}>
          新建插件骨架
        </Btn>
      </div>

      {loading ? (
        <Empty compact title="正在扫描插件……" />
      ) : plugins.length === 0 ? (
        <Empty
          title="还没有安装插件"
          desc="点「新建插件骨架」会生成一份可直接运行的示例，照着改 main.xaml 就能做出自己的插件。"
        />
      ) : (
        <div className="pcl-plug-grid">
          {plugins.map((p, i) => (
            <div
              key={p.id}
              className={"pcl-plug" + (p.failureReason ? " bad" : "")}
              style={{ ["--i" as string]: i }}
              onClick={() => void openDetail(p)}
            >
              <div className="pcl-plug-hd">
                <span className="pcl-plug-name">{p.name || p.id}</span>
                <span className="pcl-plug-ver">v{p.version || "?"}</span>
              </div>
              <div className="pcl-plug-desc">
                {p.failureReason || p.manifest?.description || "（没有描述）"}
              </div>
              <div className="pcl-plug-foot">
                <span className="pcl-plug-author">{p.manifest?.author || "未知作者"}</span>
                <span className="pcl-plug-perm">
                  {p.manifest?.permissions?.length || 0} 项权限
                </span>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* 新建插件骨架 */}
      <Modal
        open={scaffoldOpen}
        title="新建插件骨架"
        onClose={() => setScaffoldOpen(false)}
        width={520}
        footer={
          <>
            <Btn onClick={() => setScaffoldOpen(false)}>取消</Btn>
            <Btn
              variant="primary"
              disabled={busy || !scaffoldId.trim()}
              onClick={async () => {
                setBusy(true);
                try {
                  await PluginService.CreateScaffold(scaffoldId, scaffoldName);
                  toast("示例插件已生成，可以在「已安装」里看到它", "ok");
                  setScaffoldOpen(false);
                  void load();
                } catch (e) {
                  toast(String(e), "err");
                } finally {
                  setBusy(false);
                }
              }}
            >
              {busy ? "生成中…" : "生成"}
            </Btn>
          </>
        }
      >
        <div className="page-stack" style={{ gap: 10 }}>
          <div className="hint small">
            生成 plugin.json 清单 + main.xaml 界面 + config.xaml 配置页，
            改完文件回到「已安装」点「重新扫描」即可看到效果。
          </div>
          <div className="field">
            <div className="field-label" style={{ flex: "0 0 70px" }}>
              插件标识
            </div>
            <input
              className="input"
              value={scaffoldId}
              placeholder="com.example.demo"
              onChange={(e) => setScaffoldId(e.target.value)}
            />
          </div>
          <div className="field">
            <div className="field-label" style={{ flex: "0 0 70px" }}>
              插件名称
            </div>
            <input className="input" value={scaffoldName} onChange={(e) => setScaffoldName(e.target.value)} />
          </div>
        </div>
      </Modal>

      {/* 插件详情 */}
      <Modal
        open={!!detail}
        title={detail?.name || ""}
        onClose={() => setDetail(null)}
        width={720}
        footer={
          detail ? (
            <>
              <Btn
                variant="danger"
                onClick={() => {
                  if (confirm(`确定删除插件「${detail.name}」？该操作不可撤销。`)) void remove(detail);
                }}
              >
                删除插件
              </Btn>
              <div className="grow" />
              <Btn onClick={() => setDetail(null)}>关闭</Btn>
              {editing ? (
                <>
                  <Btn onClick={() => setEditing(false)}>取消</Btn>
                  <Btn variant="primary" onClick={saveEntry}>
                    保存
                  </Btn>
                </>
              ) : (
                <Btn variant="primary" onClick={() => setEditing(true)}>
                  编辑界面
                </Btn>
              )}
            </>
          ) : null
        }
      >
        {detail && (
          <div className="page-stack" style={{ gap: 10 }}>
            <div className="confirm-list">
              <div className="confirm-row">
                <span className="confirm-k">标识</span>
                <span className="confirm-v">{detail.id}</span>
              </div>
              <div className="confirm-row">
                <span className="confirm-k">版本</span>
                <span className="confirm-v">{detail.version}</span>
              </div>
              <div className="confirm-row">
                <span className="confirm-k">作者</span>
                <span className="confirm-v">{detail.manifest?.author || "—"}</span>
              </div>
              <div className="confirm-row">
                <span className="confirm-k">分类</span>
                <span className="confirm-v">{detail.manifest?.category || "—"}</span>
              </div>
              <div className="confirm-row">
                <span className="confirm-k">入口</span>
                <span className="confirm-v">{detail.manifest?.entry || "main.xaml"}</span>
              </div>
              <div className="confirm-row">
                <span className="confirm-k">权限</span>
                <span className="confirm-v">
                  {detail.manifest?.needNetwork && "网络 "}
                  {detail.manifest?.needPlayerData && "玩家数据 "}
                  {detail.manifest?.needExecute && "执行程序 "}
                  {!detail.manifest?.needNetwork &&
                    !detail.manifest?.needPlayerData &&
                    !detail.manifest?.needExecute &&
                    "无（仅显示界面）"}
                </span>
              </div>
            </div>

            <div className="row gap8">
              <CheckBox
                checked={detail.enabled}
                onChange={(v) => void toggle(detail, v)}
                label={detail.enabled ? "已启用" : "已停用"}
              />
            </div>

            <div className="section-head">界面文件</div>
            {editing ? (
              <textarea
                className="input code-area"
                rows={14}
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                spellCheck={false}
              />
            ) : (
              <pre className="code-view">{entry || "（读不到界面文件）"}</pre>
            )}
          </div>
        )}
      </Modal>
    </div>
  );
}

/**
 * PclPluginCreate —— 对应 net 版 PageOtherPlugin 的「创建插件」子页。
 */
export function PclPluginCreate({ onDone }: { onDone: () => void }) {
  const [id, setId] = useState("com.example.demo");
  const [name, setName] = useState("示例插件");
  const [busy, setBusy] = useState(false);

  const create = async () => {
    setBusy(true);
    try {
      await PluginService.CreateScaffold(id, name);
      toast("示例插件已生成，可以在「已安装」里看到它", "ok");
      onDone();
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="page-stack">
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">创建插件</div>
          <div className="page-note">
            点下方按钮会生成一份可直接运行的插件骨架：plugin.json 清单 + main.xaml 界面。
            生成后到插件目录里改文件，回到「已安装」点重新扫描即可看到效果。
          </div>
        </div>
        <div className="grow" />
        <Btn small icon={<Ico name="folder" />} onClick={() => PluginService.OpenFolder()}>
          打开插件目录
        </Btn>
      </div>

      <Card title="新建插件骨架">
        <div className="field">
          <div className="field-label" style={{ flex: "0 0 70px" }}>
            插件标识
          </div>
          <input
            className="input"
            value={id}
            placeholder="com.example.demo"
            onChange={(e) => setId(e.target.value)}
          />
        </div>
        <div className="field">
          <div className="field-label" style={{ flex: "0 0 70px" }}>
            插件名称
          </div>
          <input className="input" value={name} onChange={(e) => setName(e.target.value)} />
        </div>
        <div className="row gap8" style={{ marginTop: 12 }}>
          <Btn variant="primary" disabled={busy || !id.trim()} onClick={create}>
            {busy ? "生成中…" : "新建插件骨架"}
          </Btn>
        </div>
      </Card>

      <Card title="清单字段">
        <div className="hint small">
          id（必填，反域名格式）、name（必填）、version（必填）之外的可选字段：
          description、entry、icon、configPage、category、homepage、minVersionCode、
          needNetwork、needPlayerData、needExecute、permissions、titlebar。
        </div>
      </Card>
    </div>
  );
}
