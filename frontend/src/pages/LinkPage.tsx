import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { LinkService, MotdService } from "../../bindings/slatcl-go";
import { Btn, Card, Empty, Field, Ico, Spinner, fmtBytes, onEnter, toast } from "../ui";

interface LanWorld {
  motd: string;
  port: number;
  addr: string;
  seen: string;
  key: string;
}

interface MotdRes {
  ok: boolean;
  online: number;
  max: number;
  latencyMs: number;
  version: string;
  motd: string;
}

/** net 版 PageLinkLeft 的三项，顺序与图标完全一致。 */
type LinkSub = "create" | "join" | "lobby";

const LINK_SUBS: { id: LinkSub; label: string; icon: string }[] = [
  { id: "create", label: "创建房间", icon: "link_create" },
  { id: "join", label: "加入房间", icon: "link_join" },
  { id: "lobby", label: "大厅", icon: "link_lobby" },
];

export default function LinkPage({ onOpenServer }: { onOpenServer?: () => void }) {
  const [sub, setSub] = useState<LinkSub>("create");
  const [worlds, setWorlds] = useState<LanWorld[]>([]);
  const [ips, setIps] = useState<string[]>([]);
  const [err, setErr] = useState("");
  const [addr, setAddr] = useState("");
  const [probe, setProbe] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [invite, setInvite] = useState("");

  useEffect(() => {
    let dead = false;
    (async () => {
      try {
        await LinkService.Start();
        const list = (await LinkService.Worlds()) as unknown as LanWorld[];
        const local = await LinkService.LocalIPv4();
        const e = await LinkService.Err();
        if (dead) return;
        setWorlds(list ?? []);
        setIps(local ?? []);
        setErr(e);
      } catch (e) {
        if (!dead) setErr(String(e));
      }
    })();

    const off = Events.On("link:world", (ev) => {
      const w = ev.data as LanWorld;
      setWorlds((prev) => {
        const rest = prev.filter((x) => x.key !== w.key);
        return [w, ...rest].slice(0, 20);
      });
    });
    const timer = window.setInterval(() => {
      LinkService.Worlds()
        .then((l) => !dead && setWorlds((l as unknown as LanWorld[]) ?? []))
        .catch(() => {});
    }, 6000);

    return () => {
      dead = true;
      off();
      window.clearInterval(timer);
      LinkService.Stop().catch(() => {});
    };
  }, []);

  const check = async () => {
    const target = addr.trim();
    if (!target) return;
    setBusy(true);
    setProbe(null);
    try {
      const [host, port] = splitAddr(target);
      const r = await LinkService.Check(`${host}:${port}`);
      if (!r.ok) {
        setProbe({ ok: false, text: r.error ?? "连不上" });
      } else {
        // 端口通了再查一次 MOTD，顺便拿到版本与在线人数
        const m = (await MotdService.Query(target, "auto")) as unknown as MotdRes | null;
        if (m?.ok) {
          setProbe({
            ok: true,
            text: `${m.version} · ${m.online}/${m.max} 人在线 · ${r.latencyMs} ms`,
          });
        } else {
          setProbe({ ok: true, text: `端口可达 · ${r.latencyMs} ms（没拿到状态，可能是基岩版或未响应）` });
        }
      }
    } catch (e) {
      setProbe({ ok: false, text: e instanceof Error ? e.message : String(e) });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="page-split">
      <aside className="page-nav">
        <div className="group-title" style={{ padding: "0 0 4px" }}>
          联机
        </div>
        {LINK_SUBS.map((s) => (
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
        <div className="nav-note">局域网直连，无需账号</div>
      </aside>

      <div className="page-main">
        {sub === "create" && (
          <div className="two-col rows">
            <div className="col">
              <Card
                title={
                  <span>
                    局域网世界 <span className="muted">· {worlds.length}</span>
                  </span>
                }
                flush
              >
                {err ? (
                  <Empty title="无法监听广播" desc={err} compact />
                ) : worlds.length === 0 ? (
                  <Empty
                    title="还没发现世界"
                    desc="在单人游戏里按 Esc →「对局域网开放」，这里几秒内就会出现"
                    compact
                  />
                ) : (
                  <div className="rlist">
                    {worlds.map((w) => (
                      <div className="rrow" key={w.key}>
                        <span className="kind-dot world" />
                        <div className="rrow-main">
                          <div className="rrow-name">{w.motd}</div>
                          <div className="rrow-sub mono">{w.addr}</div>
                        </div>
                        <Btn
                          small
                          variant="ghost"
                          icon={<Ico name="copy" />}
                          onClick={() => {
                            navigator.clipboard?.writeText(w.addr).then(
                              () => toast("地址已复制", "ok"),
                              () => toast("复制失败", "err"),
                            );
                          }}
                        >
                          复制
                        </Btn>
                        <Btn small variant="primary" onClick={() => setAddr(w.addr)}>
                          测一下
                        </Btn>
                      </div>
                    ))}
                  </div>
                )}
              </Card>

              <Card title="本机地址" flush>
                {ips.length === 0 ? (
                  <Empty title="没有探测到局域网地址" desc="检查一下网卡是否连着路由器" compact />
                ) : (
                  <div className="rlist">
                    {ips.map((ip) => (
                      <div className="rrow" key={ip}>
                        <Ico name="box" />
                        <div className="rrow-main">
                          <div className="rrow-name mono">{ip}</div>
                          <div className="rrow-sub">朋友在你的局域网里可以连 该地址:端口</div>
                        </div>
                        <Btn
                          small
                          variant="ghost"
                          onClick={() =>
                            navigator.clipboard?.writeText(ip).then(
                              () => toast("已复制", "ok"),
                              () => toast("复制失败", "err"),
                            )
                          }
                        >
                          复制
                        </Btn>
                      </div>
                    ))}
                  </div>
                )}
              </Card>
            </div>

            <div className="col">
              <Card title="创建房间">
                <div className="hint">
                  在游戏里打开「对局域网开放」就相当于创建了一个房间，
                  启动器会自动把它列出来，朋友直接连就行。
                </div>
                <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
                  <Btn
                    variant="primary"
                    onClick={() => {
                      void LinkService.Worlds().then((l) => setWorlds((l as unknown as LanWorld[]) ?? []));
                      toast("已刷新房间列表", "ok");
                    }}
                  >
                    刷新房间列表
                  </Btn>
                  <Btn variant="primary" icon={<Ico name="play" />} onClick={onOpenServer}>
                    去开服
                  </Btn>
                </div>
              </Card>

              <Card title="邀请码">
                <Field label="邀请码" nowrap hint="把地址发给朋友，或复制整段">
                  <input
                    className="input grow"
                    value={invite || (ips[0] ? `${ips[0]}:25565` : "")}
                    placeholder={ips[0] ? `${ips[0]}:25565` : "先开一个房间"}
                    spellCheck={false}
                    onChange={(e) => setInvite(e.target.value)}
                  />
                  <Btn
                    variant="ghost"
                    icon={<Ico name="copy" />}
                    onClick={() => {
                      const t = invite || (ips[0] ? `${ips[0]}:25565` : "");
                      if (!t) return;
                      navigator.clipboard?.writeText(t).then(
                        () => toast("邀请码已复制", "ok"),
                        () => toast("复制失败", "err"),
                      );
                    }}
                  >
                    复制邀请码
                  </Btn>
                </Field>
              </Card>

              <Card title="联机小抄">
                <ul className="tips-list">
                  <li>同一个路由器下：直接连上面的本机地址 + 端口。</li>
                  <li>跨网络：需要端口映射或内网穿透，启动器不代替你做这件事。</li>
                  <li>正版服务器要关掉 online-mode=false 才允许离线账号进入。</li>
                  <li>局域网世界关掉游戏就消失，长期玩请用服务端。</li>
                </ul>
              </Card>
            </div>
          </div>
        )}

        {sub === "join" && (
          <div className="page-stack">
            <div className="page-head">
              <div className="page-head-text">
                <div className="page-title">加入房间</div>
                <div className="page-note">输入朋友给的地址或邀请码，先测通再进游戏。</div>
              </div>
            </div>
            <Card title="直连检测">
              <Field label="服务器地址" nowrap>
                <input
                  className="input grow"
                  value={addr}
                  placeholder="127.0.0.1:25565 或 play.example.com"
                  onChange={(e) => setAddr(e.target.value)}
                  onKeyDown={onEnter(check)}
                  spellCheck={false}
                />
                <Btn variant="primary" disabled={busy} onClick={check}>
                  {busy ? "检测中" : "检测"}
                </Btn>
              </Field>
              {busy && (
                <div className="pad">
                  <Spinner small />
                </div>
              )}
              {probe && (
                <div className={"probe " + (probe.ok ? "ok" : "err")}>
                  <Ico name={probe.ok ? "check" : "warn"} />
                  <span>{probe.text}</span>
                </div>
              )}
              <div className="hint small" style={{ marginTop: 10 }}>
                检测先做 TCP 握手，再发一次服务器列表查询。基岩版服务器只做端口检测。
              </div>
            </Card>
            <Card title="从列表选">
              {worlds.length === 0 ? (
                <Empty title="还没发现世界" desc="朋友的游戏开着「对局域网开放」时这里会出现。" compact />
              ) : (
                <div className="rlist">
                  {worlds.map((w) => (
                    <div className="rrow" key={w.key}>
                      <span className="kind-dot world" />
                      <div className="rrow-main">
                        <div className="rrow-name">{w.motd}</div>
                        <div className="rrow-sub mono">{w.addr}</div>
                      </div>
                      <Btn
                        small
                        variant="primary"
                        onClick={async () => {
                          setAddr(w.addr);
                          await check();
                        }}
                      >
                        加入
                      </Btn>
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>
        )}

        {sub === "lobby" && (
          <div className="page-stack">
            <div className="page-head row">
              <div className="page-head-text">
                <div className="page-title">联机大厅</div>
                <div className="page-note">服务端托管的公共房间列表。</div>
              </div>
              <div className="grow" />
              <Btn
                small
                icon={<Ico name="refresh" />}
                onClick={() => {
                  void LinkService.Worlds().then((l) => setWorlds((l as unknown as LanWorld[]) ?? []));
                  toast("已刷新", "ok");
                }}
              >
                刷新
              </Btn>
            </div>
            <Card title="大厅列表">
              {worlds.length === 0 ? (
                <Empty
                  title="大厅里还没有房间"
                  desc="等一会儿再刷新，或自己创建一个房间。"
                  action={<Btn onClick={() => setSub("create")}>创建房间</Btn>}
                />
              ) : (
                <div className="rlist">
                  {worlds.map((w) => (
                    <div className="rrow" key={w.key}>
                      <span className="kind-dot world" />
                      <div className="rrow-main">
                        <div className="rrow-name">{w.motd}</div>
                        <div className="rrow-sub mono">{w.addr}</div>
                      </div>
                      <Btn
                        small
                        variant="primary"
                        onClick={() => {
                          setAddr(w.addr);
                          setSub("join");
                        }}
                      >
                        进入
                      </Btn>
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>
        )}
      </div>
    </div>
  );
}

function splitAddr(s: string): [string, number] {
  const t = s.trim();
  const i = t.lastIndexOf(":");
  if (i > 0 && /^\d+$/.test(t.slice(i + 1))) {
    return [t.slice(0, i), Number(t.slice(i + 1))];
  }
  return [t, 25565];
}

/* 供外部复用的字节格式化（避免多页各写一份） */
export const _fmt = fmtBytes;
