import { useEffect, useState } from "react";
import { LauncherService } from "../../../bindings/slatcl-go";
import type { Entry } from "../../../bindings/slatcl-go/internal/launcher/models";
import { Card, PageHead } from "./shared";

/* ---------------------------------------------------------------------------
   启动器管理：扫描本机装过的启动器，一个面板全管起来。
   扫描范围是桌面、下载、程序目录、AppData 与卸载注册表，
   全部走系统 API 取路径，不写死任何用户目录。
   --------------------------------------------------------------------------- */

export default function LauncherPage() {
  const [list, setList] = useState<Entry[]>([]);
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState("点「扫描本机」开始");
  const [err, setErr] = useState("");
  const [toast, setToast] = useState("");
  const [scanned, setScanned] = useState(false);

  useEffect(() => {
    if (!toast) return;
    const id = window.setTimeout(() => setToast(""), 2000);
    return () => window.clearTimeout(id);
  }, [toast]);

  const scan = async () => {
    setBusy(true);
    setErr("");
    try {
      const rows = await LauncherService.Scan();
      setList(rows ?? []);
      setScanned(true);
      const running = (rows ?? []).filter((r) => r.running).length;
      setNote(
        rows && rows.length > 0
          ? `找到 ${rows.length} 个启动器${running ? `，其中 ${running} 个正在运行` : ""}`
          : "没有找到启动器，可以点「手动添加」直接选一个 exe",
      );
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    scan();
    // 只在首次挂载时扫一次，后续手动触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const launch = async (e: Entry) => {
    const msg = await LauncherService.Launch(e.path, e.name);
    if (msg) {
      setErr(msg);
      return;
    }
    setToast(`已启动 ${e.name}`);
    setList((prev) =>
      prev.map((x) => (x.path === e.path ? { ...x, running: true, count: (x.count ?? 0) + 1 } : x)),
    );
  };

  const launchAll = async () => {
    const targets = list.filter((e) => !e.running);
    if (targets.length === 0) {
      setToast("都已经在运行了");
      return;
    }
    for (const e of targets) {
      await LauncherService.Launch(e.path, e.name);
    }
    setToast(`已启动 ${targets.length} 个`);
    scan();
  };

  const killAll = async () => {
    const n = await LauncherService.KillAll();
    setToast(n > 0 ? `已结束 ${n} 个进程` : "没有需要关闭的进程");
    scan();
  };

  const add = async () => {
    const r = await LauncherService.Add();
    if (!r.ok) {
      if (r.error && r.error !== "已取消") setErr(r.error);
      return;
    }
    setList((prev) => {
      if (prev.some((x) => x.path.toLowerCase() === r.path.toLowerCase())) {
        setToast("这个已经在列表里了");
        return prev;
      }
      return [{ name: r.name, path: r.path, version: "", count: 0, lastUsed: "", running: false }, ...prev];
    });
    setNote(`已手动添加 ${r.name}`);
  };

  const dirOf = (p: string) => p.replace(/[\\/][^\\/]+$/, "");

  return (
    <div>
      <PageHead
        title="启动器管理"
        note="自动扫描本机装过的 Minecraft 启动器：桌面、下载、程序目录、AppData 与卸载注册表都会看。扫到之后可以一键启动、全部关闭，也能看到用了几次。"
      />

      <Card>
        <div className="row gap8" style={{ marginBottom: 12 }}>
          <button className="btn primary" onClick={scan} disabled={busy}>
            {busy ? "扫描中…" : "扫描本机"}
          </button>
          <button className="btn" onClick={launchAll} disabled={busy || list.length === 0}>
            一键启动全部
          </button>
          <button className="btn" onClick={killAll} disabled={busy || list.length === 0}>
            全部关闭
          </button>
          <button className="btn" onClick={add} disabled={busy}>
            手动添加
          </button>
        </div>
        <div className="hint small" style={{ marginBottom: 12 }}>{note}</div>

        {err && <div className="note red" style={{ marginBottom: 10 }}>{err}</div>}
        {toast && <div className="note green" style={{ marginBottom: 10 }}>{toast}</div>}

        {list.length === 0 && scanned ? (
          <div className="empty-inline">
            <div className="t">没有找到启动器</div>
            <div className="d">
              常见启动器（PCL2、HMCL、官方启动器、BakaXL 等）都会按 exe 文件名匹配。
              装在特别路径下的可以点「手动添加」。
            </div>
          </div>
        ) : (
          <div className="applist">
            {list.map((e) => (
              <div className="applist-row" key={e.path}>
                <span className={"dot" + (e.running ? " on" : "")} title={e.running ? "运行中" : "未运行"} />
                <div className="applist-main">
                  <div className="applist-name">
                    {e.name}
                    {e.version && <span className="applist-ver">{e.version}</span>}
                  </div>
                  <div className="applist-path" title={e.path}>
                    {dirOf(e.path)}
                  </div>
                </div>
                <div className="applist-meta">
                  {e.count ? `用过 ${e.count} 次` : "还没用过"}
                  {e.lastUsed && <span className="applist-last">最近 {e.lastUsed}</span>}
                </div>
                <div className="applist-acts">
                  <button className="btn sm" onClick={() => launch(e)} disabled={e.running}>
                    {e.running ? "运行中" : "启动"}
                  </button>
                  <button
                    className="btn sm"
                    onClick={() => LauncherService.OpenFolder(e.path).catch(() => {})}
                    title="在资源管理器里定位"
                  >
                    目录
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Card title="扫描范围">
        <div className="scan-scope">
          <div>
            <span className="scope-k">桌面 / 下载 / 程序目录</span>
            <span className="scope-v">向下两层，便携版通常就放在这几处</span>
          </div>
          <div>
            <span className="scope-k">AppData 与 Program Files</span>
            <span className="scope-v">向下两层，官方启动器与安装版都在这里</span>
          </div>
          <div>
            <span className="scope-k">卸载注册表</span>
            <span className="scope-v">读取 DisplayName / InstallLocation / DisplayIcon</span>
          </div>
          <div>
            <span className="scope-k">匹配规则</span>
            <span className="scope-v">
              PCL / HMCL / MinecraftLauncher / BakaXL / Prism / MultiMC / ATLauncher / CurseForge
            </span>
          </div>
        </div>
        <div className="hint small" style={{ marginTop: 10 }}>
          一键启动会把列表里所有未运行的启动器依次拉起来；全部关闭只结束这些启动器本身的进程，不动游戏进程。
        </div>
      </Card>
    </div>
  );
}
