import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { AccountService, LaunchService, Pcl3Service } from "../../bindings/slatcl-go";
import type { Account } from "../../bindings/slatcl-go/internal/account/models";
import type {
  GameDir,
  Java,
  LaunchOptions,
  Meta,
} from "../../bindings/slatcl-go/internal/minecraft/models";
import { Btn, Card, CheckBox, Empty, Field, Ico, Modal, Segmented, toast } from "../ui";

/* ---------------------------------------------------------------------------
   启动页：左边版本列表，右边启动设置与日志。
   命令拼装在 Go 侧完成，这里负责选参数、看预览、按启动。
   账号走 AccountService：有微软账号就用它的 token，否则按离线规则算 UUID。
   --------------------------------------------------------------------------- */

const MEM_PRESETS = [1024, 2048, 4096, 6144, 8192];

/** 路径太长时只留末尾几段，开头用省略号，Windows 上比截尾部更有用。 */
function tailPath(p: string, keep = 18): string {
  if (!p) return "";
  if (p.length <= keep + 6) return p;
  // 盘符 + 省略 + 末尾，两头都留着才看得出这是哪个盘上的哪个目录
  return p.slice(0, 3) + "…" + p.slice(p.length - keep);
}

/** 头像块：微软账号显示皮肤头，离线账号显示首字母，免得列表一片空白。 */
function Avatar({ acc }: { acc?: Account | null }) {
  if (acc?.skinUrl) {
    return (
      <span className="acct-ava">
        <img src={acc.skinUrl} alt="" draggable={false} />
      </span>
    );
  }
  const ch = (acc?.name ?? "P").trim().slice(0, 1).toUpperCase();
  return <span className={"acct-ava" + (acc?.type === "microsoft" ? " ms" : "")}>{ch}</span>;
}

/** 主页大头像：没有皮肤贴图时给一个 Minecraft 风格的像素头，避免空白。 */
function PixelAvatar({ acc }: { acc?: Account | null }) {
  if (acc?.skinUrl) {
    return (
      <span className="home-ava">
        <img src={acc.skinUrl} alt="" draggable={false} />
      </span>
    );
  }
  return (
    <span className="home-ava">
      <svg viewBox="0 0 16 16" aria-hidden="true">
        <rect width="16" height="16" fill="#c4a07a" />
        <rect x="0" y="0" width="16" height="4" fill="#8d8d8d" />
        <rect x="0" y="4" width="2" height="7" fill="#8d8d8d" />
        <rect x="14" y="4" width="2" height="7" fill="#8d8d8d" />
        <rect x="3" y="6" width="3" height="2" fill="#fff" />
        <rect x="10" y="6" width="3" height="2" fill="#fff" />
        <rect x="4" y="6" width="2" height="2" fill="#3b5b9a" />
        <rect x="11" y="6" width="2" height="2" fill="#3b5b9a" />
        <rect x="5" y="11" width="6" height="1" fill="#8a6248" />
        <rect x="6" y="12" width="4" height="1" fill="#a87a5c" />
      </svg>
    </span>
  );
}

/* ---- 账号管理弹窗：离线新增 / 微软设备代码登录 ---- */
function AccountModal({
  open,
  initialMode,
  onClose,
  onChanged,
}: {
  open: boolean;
  initialMode?: "offline" | "ms" | "nide";
  onClose: () => void;
  onChanged: () => void;
}) {
  const [accs, setAccs] = useState<Account[]>([]);
  const [activeId, setActiveId] = useState("");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [code, setCode] = useState("");
  const [uri, setUri] = useState("");
  const [waiting, setWaiting] = useState(false);
  const timer = useRef<number | null>(null);

  /* net 版有三种登录：正版、离线、统一通行证。这里给统一通行证单独一组表单。 */
  const [loginMode, setLoginMode] = useState<"offline" | "ms" | "nide">("offline");
  const [nideBase, setNideBase] = useState("https://littleskin.cn/api/yggdrasil");
  const [nideUser, setNideUser] = useState("");
  const [nidePass, setNidePass] = useState("");
  const [nideRemember, setNideRemember] = useState(true);
  const [nideBusy, setNideBusy] = useState(false);

  const reload = useCallback(async () => {
    try {
      const r = await AccountService.List();
      setAccs(r.accounts ?? []);
      setActiveId(r.active ?? "");
    } catch {
      /* 读失败不打断界面 */
    }
  }, []);

  useEffect(() => {
    if (open) {
      reload();
      if (initialMode) setLoginMode(initialMode);
    }
  }, [open, reload, initialMode]);

  // 关掉弹窗就停轮询，避免后台一直发请求
  useEffect(() => {
    if (!open) {
      setWaiting(false);
      setCode("");
      setUri("");
      if (timer.current) {
        window.clearInterval(timer.current);
        timer.current = null;
      }
    }
  }, [open]);

  useEffect(() => () => {
    if (timer.current) window.clearInterval(timer.current);
  }, []);

  const addOffline = async () => {
    const n = name.trim();
    if (!n) return;
    try {
      await AccountService.AddOffline(n);
      setName("");
      await reload();
      onChanged();
      toast(`已添加离线账号 ${n}`, "ok");
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const use = async (id: string) => {
    try {
      await AccountService.SetActive(id);
      await reload();
      onChanged();
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const del = async (id: string) => {
    try {
      await AccountService.Remove(id);
      await reload();
      onChanged();
    } catch (e) {
      toast(String(e), "err");
    }
  };

  const startMS = async () => {
    setBusy(true);
    try {
      const dc = await AccountService.StartMS();
      if (!dc) {
        toast("没有拿到设备代码，检查网络连接", "err");
        return;
      }
      setCode(dc.userCode);
      setUri(dc.verificationUri);
      setWaiting(true);
      LaunchService.OpenURL(dc.verificationUri).catch(() => {});
      if (timer.current) window.clearInterval(timer.current);
      const gap = Math.max(2, dc.interval || 5) * 1000;
      timer.current = window.setInterval(async () => {
        try {
          const a = await AccountService.PollMS(dc.deviceCode);
          if (!a) return;
          if (timer.current) window.clearInterval(timer.current);
          timer.current = null;
          setWaiting(false);
          setCode("");
          setUri("");
          await reload();
          onChanged();
          toast(`已登录 ${a.name}`, "ok");
        } catch (e) {
          if (timer.current) window.clearInterval(timer.current);
          timer.current = null;
          setWaiting(false);
          toast(String(e), "err");
        }
      }, gap);
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal open={open} title="账号管理" onClose={onClose}>
      <div className="acct-list">
        {accs.length === 0 && (
          <div className="hint small" style={{ padding: "6px 2px 10px" }}>
            还没有账号。加一个离线昵称就能直接启动，也可以登录微软正版账号。
          </div>
        )}
        {accs.map((a) => (
          <div
            key={a.id}
            className={"acct-row" + (a.id === activeId ? " on" : "")}
            onClick={() => use(a.id)}
          >
            <Avatar acc={a} />
            <span className="acct-name">{a.name}</span>
            <span className={"acct-tag" + (a.type === "microsoft" ? " ms" : "")}>
              {a.type === "microsoft" ? "微软" : "离线"}
            </span>
            <span className="acct-uuid" title={a.uuid}>
              {a.uuid.slice(0, 8)}
            </span>
            <Btn
              small
              variant="ghost"
              title="删除这个账号"
              icon={<Ico name="trash" />}
              onClick={() => del(a.id)}
            />
          </div>
        ))}
      </div>

      {/* 登录方式切换：对齐 net 版 PageLaunchLeft 的三枚胶囊 */}
      <div className="acct-modes">
        <button
          className={"acct-mode" + (loginMode === "ms" ? " on" : "")}
          onClick={() => setLoginMode("ms")}
        >
          <Ico name="check" /> 正版
        </button>
        <button
          className={"acct-mode" + (loginMode === "offline" ? " on" : "")}
          onClick={() => setLoginMode("offline")}
        >
          <Ico name="person" /> 离线
        </button>
        <button
          className={"acct-mode" + (loginMode === "nide" ? " on" : "")}
          onClick={() => setLoginMode("nide")}
        >
          <Ico name="link" /> 统一通行证
        </button>
      </div>

      {loginMode === "offline" && (
        <div className="acct-add">
          <input
            className="input"
            placeholder="离线昵称，最多 16 字"
            value={name}
            maxLength={16}
            spellCheck={false}
            onChange={(e) => setName(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") addOffline();
            }}
          />
          <Btn variant="primary" onClick={addOffline} disabled={!name.trim()}>
            添加离线
          </Btn>
        </div>
      )}

      {loginMode === "ms" && (
        <div className="acct-ms">
          <div className="row">
            <Btn onClick={startMS} disabled={busy || waiting} icon={<Ico name="check" />}>
              {waiting ? "等待授权…" : "微软账号登录"}
            </Btn>
          </div>

          {code && (
            <div className="acct-code">
              在浏览器输入 <b>{code}</b> 完成授权
              <Btn small variant="ghost" onClick={() => LaunchService.OpenURL(uri).catch(() => {})}>
                重新打开
              </Btn>
            </div>
          )}
          {waiting && (
            <div className="hint small" style={{ marginTop: 6 }}>
              授权页已打开，输入上面的代码后这段提示会自己消失。
            </div>
          )}
        </div>
      )}

      {loginMode === "nide" && (
        <div className="acct-nide">
          <label className="acct-field">
            <span className="acct-label">认证服务器</span>
            <input
              className="input"
              value={nideBase}
              spellCheck={false}
              placeholder="https://littleskin.cn/api/yggdrasil"
              onChange={(e) => setNideBase(e.target.value)}
            />
          </label>
          <div className="acct-hintrow">
            <button
              className="linklike"
              onClick={() => setNideBase("https://littleskin.cn/api/yggdrasil")}
            >
              LittleSkin
            </button>
            <button
              className="linklike"
              onClick={() => setNideBase("https://authserver.nide8.com/authserver")}
            >
              统一通行证
            </button>
            <button
              className="linklike"
              onClick={() => {
                AccountService.DetectAuthlib(nideBase)
                  .then((r) =>
                    toast(
                      r?.isAuthlib
                        ? `识别为 Authlib Injector：${r.serverName || r.implementationName || "未知"}`
                        : `按原版 Yggdrasil 处理：${r?.apiServer || nideBase}`,
                      "info",
                    ),
                  )
                  .catch((e) => toast(String(e), "err"));
              }}
            >
              探测类型
            </button>
          </div>
          <label className="acct-field">
            <span className="acct-label">邮箱 / 用户名</span>
            <input
              className="input"
              value={nideUser}
              spellCheck={false}
              placeholder="注册该认证服务器时用的账号"
              onChange={(e) => setNideUser(e.target.value)}
            />
          </label>
          <label className="acct-field">
            <span className="acct-label">密码</span>
            <input
              className="input"
              type="password"
              value={nidePass}
              spellCheck={false}
              placeholder="只在本机用于换取令牌"
              onChange={(e) => setNidePass(e.target.value)}
            />
          </label>
          <label className="checkline">
            <input
              type="checkbox"
              checked={nideRemember}
              onChange={(e) => setNideRemember(e.target.checked)}
            />
            记住密码
          </label>
          <div className="row gap8" style={{ marginTop: 10, flexWrap: "wrap" }}>
            <Btn
              variant="primary"
              disabled={nideBusy || !nideUser.trim() || !nidePass}
              onClick={async () => {
                setNideBusy(true);
                try {
                  const a = await AccountService.AddNide(nideBase.trim(), nideUser.trim(), nidePass);
                  setNideUser("");
                  setNidePass("");
                  await reload();
                  onChanged();
                  toast(`已登录 ${a?.name ?? nideUser}`, "ok");
                } catch (e) {
                  toast(String(e), "err");
                } finally {
                  setNideBusy(false);
                }
              }}
            >
              {nideBusy ? "登录中…" : "登录"}
            </Btn>
            <Btn
              onClick={() =>
                LaunchService.OpenURL(
                  nideBase.includes("littleskin")
                    ? "https://littleskin.cn/auth/register"
                    : nideBase.replace(/\/api\/yggdrasil.*$/, "") + "/auth/register",
                ).catch(() => {})
              }
            >
              注册账号
            </Btn>
          </div>
          <div className="hint small" style={{ marginTop: 8 }}>
            密码只用于向该认证服务器换取访问令牌，不会上传到别处。
          </div>
        </div>
      )}
    </Modal>
  );
}

export default function LaunchPage({
  launchTick = 0,
  onOpenDownload,
  onOpenSetup,
  onOpenTool,
}: {
  launchTick?: number;
  onOpenDownload?: () => void;
  onOpenSetup?: () => void;
  onOpenTool?: (id: string) => void;
}) {
  const [dirs, setDirs] = useState<GameDir[]>([]);
  const [gameDir, setGameDir] = useState("");
  const [versions, setVersions] = useState<Meta[]>([]);
  const [version, setVersion] = useState("");
  const [javas, setJavas] = useState<Java[]>([]);
  const [javaPath, setJavaPath] = useState("");

  const [accs, setAccs] = useState<Account[]>([]);
  const [activeId, setActiveId] = useState("");
  const [acctOpen, setAcctOpen] = useState(false);
  const [acctMode, setAcctMode] = useState<"offline" | "ms" | "nide">("offline");
  // 左栏顶部的两枚胶囊：正版 / 离线。点一下切换下面的表单
  const [loginKind, setLoginKind] = useState<"ms" | "offline">("ms");
  const [verOpen, setVerOpen] = useState(false);
  const foldRef = useRef<HTMLDetailsElement>(null);

  // 服务端公告：启动页顶部横幅下方展示
  const [notices, setNotices] = useState<{ title: string; content: string }[]>([]);
  const [greeting, setGreeting] = useState("你好");
  // 横幅一言：命中一言 API 就替换，拿不到就保留下面这句兜底
  const [quote, setQuote] = useState("日出江花红胜火，春来江水绿如蓝。");
  const [quoteFrom, setQuoteFrom] = useState("—— 白居易《忆江南·江南好》");

  const [player, setPlayer] = useState("Player");
  const [mem, setMem] = useState(4096);
  const [width, setWidth] = useState("1280");
  const [height, setHeight] = useState("720");
  const [fullscreen, setFullscreen] = useState(false);

  const [running, setRunning] = useState(false);
  const [logs, setLogs] = useState<string[]>([]);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [preview, setPreview] = useState("");

  const logRef = useRef<HTMLDivElement>(null);
  const autoScroll = useRef(true);

  const current = useMemo(() => versions.find((v) => v.id === version) ?? null, [versions, version]);
  const activeAcc = useMemo(() => accs.find((a) => a.id === activeId) ?? null, [accs, activeId]);

  // 按时间问候 + 拉取服务端公告（Byethost 挑战在 Go 侧自动处理）
  useEffect(() => {
    const h = new Date().getHours();
    setGreeting(h < 11 ? "早上好" : h < 14 ? "中午好" : h < 18 ? "下午好" : "晚上好");
    Pcl3Service.Status()
      .then((s) => {
        if (!s?.online) return;
        return Pcl3Service.Check("1.0.0", "release")
          .then((c) => setNotices((c?.notices ?? []).map((n) => ({
            title: n.title || "公告",
            content: n.content || "",
          }))));
      })
      .catch(() => {});
  }, []);

  // 横幅上的一言：hitokoto API，取不到就静默保留默认文案
  useEffect(() => {
    let dead = false;
    fetch("https://v1.hitokoto.cn/?c=d&encode=json")
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error("hitokoto"))))
      .then((d) => {
        if (dead || !d?.hitokoto) return;
        setQuote(d.hitokoto);
        const who = d.from_who ? `${d.from_who} ` : "";
        const from = d.from ? `《${d.from}》` : "一言";
        setQuoteFrom(`—— ${who}${from}`);
      })
      .catch(() => {});
    return () => { dead = true; };
  }, []);

  const loadAccounts = useCallback(async () => {
    try {
      const r = await AccountService.List();
      const list = r.accounts ?? [];
      setAccs(list);
      setActiveId(r.active ?? "");
      // 胶囊跟着当前账号走：微软/通行证是「正版」，其余是「离线」
      const cur = list.find((a) => a.id === (r.active ?? ""));
      if (cur) setLoginKind(cur.type === "offline" ? "offline" : "ms");
    } catch {
      /* 账号读不出来不影响离线启动 */
    }
  }, []);

  /* ---- 初始化：设置 → 目录 → 版本 → Java → 账号 ---- */
  useEffect(() => {
    let dead = false;
    (async () => {
      try {
        const saved = await LaunchService.Settings();
        const [ds, js, ls] = await Promise.all([
          LaunchService.Dirs(),
          LaunchService.Javas(),
          LaunchService.Logs(),
        ]);
        if (dead) return;
        setJavas(js ?? []);
        setLogs(ls ?? []);

        const list = ds ?? [];
        setDirs(list);
        const pick = list.find((d) => d.path === saved.gameDir) ?? list[0];
        const dir = pick?.path ?? saved.gameDir ?? "";
        setGameDir(dir);

        if (saved.player) setPlayer(saved.player);
        if (saved.memoryMb) setMem(saved.memoryMb);
        if (saved.width) setWidth(String(saved.width));
        if (saved.height) setHeight(String(saved.height));

        if (dir) {
          const vs = await LaunchService.Versions(dir);
          if (dead) return;
          setVersions(vs ?? []);
          const v = (vs ?? []).find((x) => x.id === saved.version) ?? (vs ?? [])[0];
          if (v) setVersion(v.id);
        }
        if (js && js.length > 0) setJavaPath(js[0].path);
        await loadAccounts();
      } catch (e) {
        if (!dead) setErr(String(e));
      }
    })();
    return () => {
      dead = true;
    };
  }, [loadAccounts]);

  /* ---- 事件：日志与运行状态 ---- */
  useEffect(() => {
    const offLog = Events.On("launch:log", (ev) => {
      const d = ev.data as { line: string } | null;
      if (d?.line) {
        setLogs((prev) => {
          const next = [...prev, d.line];
          return next.length > 1200 ? next.slice(next.length - 1200) : next;
        });
      }
    });
    const offState = Events.On("launch:state", (ev) => {
      const d = ev.data as { running: boolean } | null;
      if (d) setRunning(d.running);
    });
    LaunchService.Running()
      .then((r) => setRunning(!!r))
      .catch(() => {});
    return () => {
      offLog();
      offState();
    };
  }, []);

  /* ---- 日志自动滚到底，用户手动往上翻时不打扰 ---- */
  useEffect(() => {
    const el = logRef.current;
    if (!el || !autoScroll.current) return;
    el.scrollTop = el.scrollHeight;
  }, [logs]);

  /* ---- 换目录重新扫版本 ---- */
  const switchDir = useCallback(async (dir: string) => {
    setGameDir(dir);
    setVersions([]);
    setVersion("");
    setErr("");
    try {
      const vs = await LaunchService.Versions(dir);
      setVersions(vs ?? []);
      if (vs && vs.length > 0) setVersion(vs[0].id);
      else setErr("这个目录下没有找到版本");
    } catch (e) {
      setErr(String(e));
    }
  }, []);

  /* ---- 版本要求的 Java 大版本 ---- */
  const needMajor = current?.javaMajor && current.javaMajor > 0 ? current.javaMajor : 8;

  const javaMismatch = useMemo(() => {
    if (!javaPath) return "";
    const j = javas.find((x) => x.path === javaPath);
    if (!j) return "";
    if (j.major > 0 && j.major < needMajor) {
      return `当前 Java ${j.major} 低于该版本要求的 ${needMajor}，可能启动失败`;
    }
    return "";
  }, [javaPath, javas, needMajor]);

  /* ---- 拼装启动参数：身份来自账号服务 ---- */
  const buildOptions = async (): Promise<LaunchOptions> => {
    let name = player.trim() || "Player";
    let uuid = "";
    let accessToken = "0";
    let userType = "legacy";
    try {
      const la = await AccountService.ForLaunch(name);
      name = la.name || name;
      uuid = la.uuid || "";
      accessToken = la.accessToken || "0";
      userType = la.userType || "legacy";
    } catch {
      /* 账号服务异常就退回纯离线参数 */
    }
    return {
      gameDir,
      versionId: version,
      javaPath,
      playerName: name,
      memoryMb: mem,
      width: Number(width) || 1280,
      height: Number(height) || 720,
      extraJvm: [],
      extraGame: [],
      fullscreen,
      uuid,
      accessToken,
      userType,
    };
  };

  const doPreview = async () => {
    try {
      const r = await LaunchService.Preview(await buildOptions());
      setPreview(
        r.ok && r.prepared ? `${r.prepared.exe}\n${r.prepared.args?.join(" ")}` : r.error || "",
      );
      if (!r.ok) setErr(r.error || "拼装失败");
    } catch (e) {
      setErr(String(e));
    }
  };

  const doStart = async () => {
    setErr("");
    setBusy(true);
    autoScroll.current = true;
    try {
      const r = await LaunchService.Start(await buildOptions());
      if (!r.ok) {
        setErr(r.error || "启动失败");
        return;
      }
      setRunning(true);
      await LaunchService.SaveSettings({
        gameDir,
        version,
        player: activeAcc?.name || player,
        memoryMb: mem,
        width: Number(width) || 1280,
        height: Number(height) || 720,
      });
      toast("游戏已启动", "ok");
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  };

  const doStop = async () => {
    await LaunchService.Stop().catch(() => false);
    setRunning(false);
  };

  // 标题栏的「▷ 启动」按钮：信号变化就发起启动
  const launchSeen = useRef(0);
  useEffect(() => {
    if (launchTick <= 0 || launchTick === launchSeen.current) return;
    launchSeen.current = launchTick;
    if (running) {
      void doStop();
    } else if (version && javaPath) {
      void doStart();
    } else if (!version) {
      toast("还没有可用的游戏版本，请先下载", "err");
      onOpenDownload?.();
    } else {
      toast("没有找到可用的 Java，请先在设置里指定", "err");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [launchTick]);

  const pickDir = async () => {
    const r = await LaunchService.PickDir();
    if (r.ok && r.path) {
      setDirs((prev) => [{ path: r.path, label: "手动选择", versions: 0, exists: true }, ...prev]);
      await switchDir(r.path);
    }
  };

  const pickJava = async () => {
    const r = await LaunchService.PickJava();
    if (r.ok && r.path) {
      setJavas((prev) => [
        { path: r.path, home: "", version: "手动指定", major: 0, arch: "", vendor: "手动", source: "手动" },
        ...prev,
      ]);
      setJavaPath(r.path);
    }
  };

  return (
    <>
      <div className="left home-left">
        {/* 顶部两枚胶囊：正版 / 离��。选中为实心药丸，未选中为描边 + 彩字 */}
        <div className="home-badges">
          <button
            className={"home-badge" + (loginKind === "ms" ? " on" : "")}
            onClick={() => setLoginKind("ms")}
            title="正版账号（微软 / 统一通行证）"
          >
            <Ico name="login_ms" /> 正版
          </button>
          <button
            className={"home-badge" + (loginKind === "offline" ? " on" : "")}
            onClick={() => setLoginKind("offline")}
            title="离线账号"
          >
            <Ico name="login_offline" /> 离线
          </button>
        </div>

        {/* 中部：正版显示人形剪影占位，离线显示像素小人 */}
        <div className="home-profile">
          {loginKind === "ms" ? (
            activeAcc ? (
              <PixelAvatar acc={activeAcc} />
            ) : (
              <div className="home-ava-empty" aria-hidden="true">
                <Ico name="person" size={54} />
              </div>
            )
          ) : (
            <PixelAvatar acc={activeAcc} />
          )}
        </div>

        {loginKind === "ms" ? (
          <>
            {/* 正版：账号下拉 + 登录按钮 */}
            <div className="home-account">
              <select
                className="home-account-sel"
                value={activeAcc?.id ?? ""}
                onChange={async (e) => {
                  const id = e.target.value;
                  if (!id) {
                    setAcctOpen(true);
                    setAcctMode("ms");
                    return;
                  }
                  try {
                    await AccountService.SetActive(id);
                    await loadAccounts();
                  } catch (err) {
                    toast(String(err), "err");
                  }
                }}
              >
                <option value="">添加新账号</option>
                {accs
                  .filter((a) => a.type !== "offline")
                  .map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name}
                    </option>
                  ))}
              </select>
              <Btn onClick={() => { setAcctOpen(true); setAcctMode("ms"); }}>登录</Btn>
            </div>

            <div className="home-links">
              <button
                className="linklike"
                onClick={() =>
                  LaunchService.OpenURL(
                    "https://www.xbox.com/zh-CN/games/store/minecraft-java-bedrock-edition-for-pc/9nxp44l49shj",
                  ).catch(() => {})
                }
              >
                » 购买正版
              </button>
              <button
                className="linklike"
                onClick={() => LaunchService.OpenURL("https://www.minecraft.net/").catch(() => {})}
              >
                » 前往官网
              </button>
            </div>
          </>
        ) : (
          /* 离线：游戏用户名输入框 */
          <div className="home-account">
            <input
              className="home-account-sel"
              value={player}
              maxLength={16}
              spellCheck={false}
              placeholder="游戏用户名"
              onChange={(e) => setPlayer(e.target.value)}
            />
          </div>
        )}

        <div style={{ flex: 1 }} />

        {/* 底部两个整宽按钮 */}
        <div className="home-launch">
          {!version ? (
            <button className="home-bigbtn home-bigbtn-dl" onClick={() => onOpenDownload?.()}>
              <span>下载游戏</span>
              <small>未找到可用的游戏版本</small>
            </button>
          ) : (
            <button
              className="home-bigbtn home-bigbtn-dl"
              onClick={running ? doStop : doStart}
              disabled={!javaPath || busy}
            >
              <span>{running ? "停止游戏" : busy ? "准备中…" : "启动游戏"}</span>
              <small>
                {current ? `${current.id}${current.loader ? "-" + current.loader : ""}` : "未选择版本"}
              </small>
            </button>
          )}
          {/* 版本选择保留为次链接：原版 net SLATCL 底部只有单个启动按钮，
              这里不额外占一个大按钮，避免 UI 与原版不一致，同时功能不丢。 */}
          <button className="home-verlink" onClick={() => setVerOpen(true)}>
            版本选择 / 游戏目录
          </button>
        </div>
      </div>

      <div className="right">
        {/* 欢迎横幅：问候 + 账号 + 当前版本 */}
        <section className="launch-hero">
          <div className="launch-hero-text">
            <div className="launch-hello">{greeting}</div>
            <div className="launch-sub">
              SLATCL · 内测版 1.0.0
            </div>
          </div>
          <div className="launch-quote">
            {quote}
            <span>{quoteFrom}</span>
          </div>
        </section>

        {/* 服务端公告：来自 slatcl.byethost8.com */}
        <Card title="公告">
          {notices.length === 0 ? (
            <div className="hint small">暂无公告</div>
          ) : (
            <div className="notice-list">
              {notices.map((n, i) => (
                <div className="notice-row" key={i}>
                  <div className="notice-row-title">{n.title}</div>
                  <div className="notice-row-content">{n.content}</div>
                </div>
              ))}
            </div>
          )}
        </Card>

        {/* 社区与反馈：外链入口 */}
        <Card title="社区与反馈">
          <div className="quick-links">
            <Btn onClick={() => LaunchService.OpenURL("https://github.com/").catch(() => {})}>GitHub 仓库</Btn>
            <Btn onClick={() => LaunchService.OpenURL("https://slatcl.byethost8.com/").catch(() => {})}>反馈问题</Btn>
            <Btn onClick={() => LaunchService.OpenURL("https://slatcl.byethost8.com/").catch(() => {})}>新功能投票</Btn>
            <Btn className="muted" onClick={() => onOpenTool?.("help")}>更新日志</Btn>
          </div>
        </Card>

        {/* 三栏信息条：当前版本 / 游戏目录 / 今日人品 */}
        <div className="home-info-strip">
          <div className="info-cell">
            <span className="info-k">当前版本</span>
            <span className="info-v">{current ? `${current.id}${current.loader ? "-" + current.loader : ""}` : "未选择"}</span>
          </div>
          <div className="info-cell">
            <span className="info-k">游戏目录</span>
            <span className="info-v" title={gameDir}>{tailPath(gameDir, 12) || ".minecraft"}</span>
          </div>
          <div className="info-cell">
            <span className="info-k">今日人品</span>
            <button className="info-v linklike" onClick={() => toast(`今日人品：${Math.floor(Math.random() * 100) + 1}`, "ok")}>点我查看</button>
          </div>
        </div>

        {/* 快捷工具：一键跳转真实功能页 */}
        <Card title="快捷工具">
          <div className="quick-links">
            <Btn onClick={() => onOpenDownload?.()}>基岩版</Btn>
            <Btn onClick={() => onOpenTool?.("toolbox")}>今日人品</Btn>
            <Btn onClick={() => onOpenTool?.("speed")}>内存优化</Btn>
            <Btn onClick={() => LaunchService.OpenGameDir(gameDir).catch(() => {})}>打开目录</Btn>
            <Btn onClick={() => onOpenSetup?.()}>启动器设置</Btn>
          </div>
        </Card>

        {/* 投影预览：下载到启动器目录 */}
        <Card title="投影预览" className="proj-card">
          <div className="hint small" style={{ marginBottom: 10 }}>
            投影预览可以在游戏外查看 Litematica / .nbt / .schem 投影文件。
            首次使用需要先下载（约 394 MB），下载后会自动解压到启动器目录。
          </div>
          <Btn onClick={() => onOpenDownload?.()}>下载投影预览</Btn>
        </Card>

        {/* 版本与启动设置：折叠收起，保持首页清爽（点开仍可改全部参数） */}
        <details ref={foldRef} className="launch-settings-fold">
          <summary>版本与启动设置（账号 / Java / 内存 / 窗口 / 启动）</summary>
          <Card
          title={
            <div className="ver-head-plain">
              <div className="ver-title">{current?.id ?? "未选择版本"}</div>
              <div className="ver-sub">
                {current
                  ? [
                      current.type === "release" ? "正式版" : current.type === "snapshot" ? "快照" : "旧版本",
                      current.loader || "原版",
                      current.releaseTime?.slice(0, 10),
                    ]
                      .filter(Boolean)
                      .join(" · ")
                  : "在左侧选择一个版本"}
              </div>
            </div>
          }
          extra={
            <Btn
              variant="primary"
              className="start-btn"
              onClick={doStart}
              disabled={!version || !javaPath || running || busy}
              icon={<Ico name="play" />}
            >
              {running ? "运行中" : busy ? "准备中…" : "启动游戏"}
            </Btn>
          }
        >
          <Field label="账号" wide={56} nowrap>
            <div className="acct-pick">
              <Avatar acc={activeAcc} />
              <select
                className="input"
                style={{ flex: 1, minWidth: 0 }}
                value={activeId}
                onChange={(e) => {
                  const id = e.target.value;
                  AccountService.SetActive(id)
                    .then(() => loadAccounts())
                    .catch((ex) => toast(String(ex), "err"));
                }}
              >
                <option value="">离线昵称（下方填写）</option>
                {accs.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name} · {a.type === "microsoft" ? "微软" : "离线"}
                  </option>
                ))}
              </select>
              <Btn onClick={() => setAcctOpen(true)}>管理</Btn>
            </div>
          </Field>

          {!activeId && (
            <Field label="昵称" wide={56} nowrap hint="离线账号，UUID 按名字生成">
              <input
                className="input"
                style={{ flex: 1, maxWidth: 220 }}
                value={player}
                spellCheck={false}
                onChange={(e) => setPlayer(e.target.value)}
              />
            </Field>
          )}

          <Field label="Java" wide={56} nowrap>
            <select
              className="input"
              style={{ flex: 1, minWidth: 0 }}
              value={javaPath}
              onChange={(e) => setJavaPath(e.target.value)}
            >
              <option value="">未选择</option>
              {javas.map((j) => (
                <option key={j.path} value={j.path}>
                  {`Java ${j.major || "?"}${j.arch ? ` ${j.arch} 位` : ""} · ${j.vendor || "未知"}`}
                  {j.home ? ` · ${tailPath(j.home, 14)}` : ""}
                </option>
              ))}
            </select>
            <Btn onClick={pickJava} title="手动指定 java.exe">
              指定
            </Btn>
          </Field>

          <Field label="内存" wide={56} nowrap>
            <Segmented
              value={mem}
              onChange={setMem}
              items={MEM_PRESETS.map((m) => ({
                value: m,
                label: m >= 1024 ? `${m / 1024} G` : `${m} M`,
              }))}
            />
          </Field>

          <Field label="窗口" wide={56} nowrap>
            <input
              className="input"
              style={{ width: 84, flex: "0 0 84px" }}
              value={width}
              spellCheck={false}
              onChange={(e) => setWidth(e.target.value)}
            />
            <span className="arrow">×</span>
            <input
              className="input"
              style={{ width: 84, flex: "0 0 84px" }}
              value={height}
              spellCheck={false}
              onChange={(e) => setHeight(e.target.value)}
            />
            <CheckBox checked={fullscreen} onChange={setFullscreen} label="全屏" />
          </Field>

          <div className="launch-acts">
            {running ? (
              <Btn onClick={doStop} icon={<Ico name="stop" />}>
                结束游戏
              </Btn>
            ) : (
              <Btn onClick={doPreview} disabled={!version}>
                预览命令
              </Btn>
            )}
            <Btn
              variant="ghost"
              icon={<Ico name="folder" />}
              onClick={() => LaunchService.OpenGameDir(gameDir).catch(() => {})}
            >
              打开游戏目录
            </Btn>
            <span className="grow" />
            {javaMismatch && <span className="hint small warn">{javaMismatch}</span>}
          </div>

          {err && <div className="note red" style={{ marginTop: 10 }}>{err}</div>}
          {preview && (
            <textarea
              className="outbox"
              readOnly
              value={preview}
              spellCheck={false}
              style={{ height: 88, marginTop: 10 }}
            />
          )}
          </Card>
        </details>

        <Card
          className="log-card"
          title="启动日志"
          extra={
            <Btn
              small
              variant="ghost"
              icon={<Ico name="trash" />}
              onClick={() => {
                LaunchService.ClearLogs().catch(() => {});
                setLogs([]);
              }}
            >
              清空
            </Btn>
          }
        >
          <div
            className="log-box"
            ref={logRef}
            onScroll={(e) => {
              const el = e.currentTarget;
              autoScroll.current = el.scrollHeight - el.scrollTop - el.clientHeight < 24;
            }}
          >
            {logs.length === 0 ? (
              <div className="log-empty">还没有日志。点「启动游戏」后这里会实时显示游戏输出。</div>
            ) : (
              logs.map((l, i) => (
                <div className={"log-line" + (/ERROR|Exception|Caused by/i.test(l) ? " err" : "")} key={i}>
                  {l}
                </div>
              ))
            )}
          </div>
        </Card>
      </div>

      <Modal open={verOpen} title="版本选择" onClose={() => setVerOpen(false)} width={560}>
        <div className="dir-pick">
          <div className="dir-path" title={gameDir || "还没有找到 .minecraft"}>
            {tailPath(gameDir) || "还没有找到 .minecraft"}
          </div>
          <Btn small onClick={pickDir}>切换目录</Btn>
        </div>
        {dirs.length > 1 && (
          <div className="dir-list">
            {dirs.map((d) => (
              <div
                key={d.path}
                className={"dir-item" + (d.path === gameDir ? " on" : "")}
                title={d.path}
                onClick={() => switchDir(d.path)}
              >
                <span className="dir-label">{d.label}</span>
                <span className="dir-count">{d.versions} 个版本</span>
              </div>
            ))}
          </div>
        )}
        <div className="group-title" style={{ marginTop: 12 }}>已安装版本</div>
        <div className="ver-list ver-list-modal">
          {versions.length === 0 && (
            <Empty
              compact
              title="没有可用版本"
              desc="确认目录选对了，或者先下载一个版本"
              action={
                onOpenDownload ? (
                  <Btn small variant="primary" icon={<Ico name="download" />} onClick={() => {
                    setVerOpen(false);
                    onOpenDownload();
                  }}>去下载</Btn>
                ) : undefined
              }
            />
          )}
          {versions.map((v) => (
            <div
              key={v.id}
              className={"ver-row" + (v.id === version ? " active" : "") + (v.broken ? " broken" : "")}
              title={v.broken ? v.brokenWhy : v.path}
              onClick={() => {
                if (v.broken) return;
                setVersion(v.id);
                setVerOpen(false);
              }}
            >
              <span className="ver-name">{v.id}</span>
              {v.loader && <span className="ver-tag">{v.loader}</span>}
              {v.broken && <span className="ver-bad">损坏</span>}
            </div>
          ))}
        </div>
      </Modal>

      <AccountModal
        open={acctOpen}
        initialMode={acctMode}
        onClose={() => setAcctOpen(false)}
        onChanged={loadAccounts}
      />
    </>
  );
}
