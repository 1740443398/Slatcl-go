import { useCallback, useEffect, useMemo, useState } from "react";
import { ServerService } from "../../bindings/slatcl-go";
import { Btn, Card, Empty, Field, Ico, Slider, toast } from "../ui";

/** 核心类别，对应 FastMirror 的 tag 与 net 版的 CoreKind。 */
const KINDS = [
  { id: 1, label: "插件服", desc: "能装插件，不能装模组" },
  { id: 2, label: "模组服", desc: "能装模组，不能装插件" },
  { id: 0, label: "原版", desc: "只能玩原版，不能装插件或模组" },
  { id: 3, label: "基岩版", desc: "给手机/主机玩家用的基岩版服务端" },
  { id: 4, label: "代理端", desc: "群组服转发，不承载游戏世界" },
] as const;

/** 内存规格预设，对应 net 版「选择实例规格」。 */
const SPECS = [
  { mb: 1024, label: "1024 MB", desc: "2~5 人小服" },
  { mb: 2048, label: "2048 MB", desc: "10~20 人" },
  { mb: 4096, label: "4096 MB", desc: "20~50 人" },
  { mb: 8192, label: "8192 MB", desc: "整合包 / 50+ 人" },
] as const;

interface CoreRow {
  name: string;
  kind: number;
  kindText: string;
  ability: string;
  description: string;
  homepage: string;
  versions: string[];
  recommend: boolean;
}

interface BuildRow {
  coreName: string;
  mcVersion: string;
  build: string;
  url: string;
  sha1: string;
  updateTime: string;
}

/**
 * CoreWizard —— 对齐 net 版 PageServerMain 的六步开服向导。
 *
 * 步骤：类别 → 服务端 → 版本 → 规格 → 确认 → 创建
 */
export default function CoreWizard({ onDone }: { onDone: () => void }) {
  const [step, setStep] = useState(0);
  const [cores, setCores] = useState<CoreRow[]>([]);
  const [loadingCores, setLoadingCores] = useState(true);
  const [coresErr, setCoresErr] = useState("");

  const [kind, setKind] = useState<number | null>(null);
  const [core, setCore] = useState<CoreRow | null>(null);
  const [mcVersion, setMcVersion] = useState("");
  const [builds, setBuilds] = useState<BuildRow[]>([]);
  const [loadingBuilds, setLoadingBuilds] = useState(false);
  const [spec, setSpec] = useState<number>(2048);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);

  // 拉核心列表
  const loadCores = useCallback(async () => {
    setLoadingCores(true);
    setCoresErr("");
    try {
      const list = (await ServerService.Cores()) as unknown as CoreRow[];
      setCores(list ?? []);
    } catch (e) {
      setCoresErr(String(e));
    } finally {
      setLoadingCores(false);
    }
  }, []);

  useEffect(() => {
    void loadCores();
  }, [loadCores]);

  // 拉某核心在某版本下的构建
  const loadBuilds = useCallback(async (coreName: string, ver: string) => {
    setLoadingBuilds(true);
    setBuilds([]);
    try {
      const list = (await ServerService.CoreBuilds(coreName, ver)) as unknown as BuildRow[];
      setBuilds(list ?? []);
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setLoadingBuilds(false);
    }
  }, []);

  const kindCores = useMemo(
    () => (kind === null ? [] : cores.filter((c) => c.kind === kind)),
    [cores, kind],
  );

  const stepTitles = ["选择实例类别", "选择实例服务端", "选择实例版本", "选择实例规格", "确认信息并创建"];

  // 选好核心后，默认用它的第一个版本
  const pickCore = (c: CoreRow) => {
    setCore(c);
    setMcVersion(c.versions[0] ?? "");
    setBuilds([]);
    setStep(2);
  };

  const pickVersion = (v: string) => {
    setMcVersion(v);
    if (core) void loadBuilds(core.name, v);
  };

  const doCreate = async () => {
    if (!core) return;
    const finalName = name.trim() || `${core.name}-${mcVersion}`;
    setBusy(true);
    setProgress({ done: 0, total: 0 });
    try {
      const build = builds[0]?.build ?? "";
      await ServerService.CreateFromCore(finalName, core.name, mcVersion, build);
      toast("服务端已创建", "ok");
      onDone();
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy(false);
      setProgress(null);
    }
  };

  const canNext =
    (step === 0 && kind !== null) ||
    (step === 1 && core !== null) ||
    (step === 2 && !!mcVersion) ||
    (step === 3 && spec > 0);

  return (
    <div className="page-stack">
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">下载核心</div>
          <div className="page-note">数据来自 FastMirror 镜像。描述里标了每种核心能装什么。</div>
        </div>
        <div className="grow" />
        <Btn small icon={<Ico name="refresh" />} onClick={loadCores}>
          刷新
        </Btn>
      </div>

      {/* 步骤条 */}
      <div className="wizard-steps">
        {stepTitles.map((t, i) => (
          <div
            key={t}
            className={"wizard-step" + (i === step ? " on" : i < step ? " done" : "")}
            onClick={() => i < step && setStep(i)}
          >
            <span className="wizard-step-no">{i < step ? "✓" : i + 1}</span>
            <span className="wizard-step-label">{t}</span>
          </div>
        ))}
      </div>

      {/* 第 1 步：类别 */}
      {step === 0 && (
        <Card title="选择实例类别">
          <p className="hint">类别决定后面能选哪些服务端。未支持的类别会灰显。</p>
          <div className="kind-grid">
            {KINDS.map((k) => {
              const n = cores.filter((c) => c.kind === k.id).length;
              const disabled = loadingCores || n === 0;
              return (
                <button
                  key={k.id}
                  className={"kind-card" + (kind === k.id ? " on" : "") + (disabled ? " dis" : "")}
                  disabled={disabled}
                  onClick={() => {
                    setKind(k.id);
                    setCore(null);
                    setStep(1);
                  }}
                >
                  <div className="kind-name">{k.label}</div>
                  <div className="kind-desc">{k.desc}</div>
                  <div className="kind-count">{loadingCores ? "…" : `${n} 个核心`}</div>
                </button>
              );
            })}
          </div>
          {coresErr && (
            <div className="hint err" style={{ marginTop: 10 }}>
              核心列表拉取失败：{coresErr}
            </div>
          )}
        </Card>
      )}

      {/* 第 2 步：服务端 */}
      {step === 1 && (
        <Card title="选择实例服务端">
          {loadingCores ? (
            <Empty compact title="正在获取服务端列表……" />
          ) : kindCores.length === 0 ? (
            <Empty compact title="该类别下没有可用核心" desc="换个类别看看。" />
          ) : (
            <div className="core-grid">
              {kindCores.map((c, i) => (
                <button
                  key={c.name}
                  className={"core-card" + (core?.name === c.name ? " on" : "")}
                  style={{ ["--i" as string]: i }}
                  onClick={() => pickCore(c)}
                >
                  <div className="core-card-hd">
                    <span className="core-card-name">{c.name}</span>
                    {c.recommend && <span className="core-badge">推荐</span>}
                  </div>
                  <div className="core-card-desc">{c.description}</div>
                  <div className="core-card-meta">
                    {c.kindText} · {c.versions.length} 个版本
                  </div>
                </button>
              ))}
            </div>
          )}
        </Card>
      )}

      {/* 第 3 步：版本 */}
      {step === 2 && core && (
        <Card title="选择实例版本">
          <p className="hint">选一个游戏版本。</p>
          <div className="ver-chips">
            {core.versions.slice(0, 60).map((v) => (
              <button
                key={v}
                className={"ver-chip" + (mcVersion === v ? " on" : "")}
                onClick={() => pickVersion(v)}
              >
                {v}
              </button>
            ))}
          </div>
          {loadingBuilds && <div className="hint">正在获取构建……</div>}
          {!loadingBuilds && builds.length > 0 && (
            <div className="hint small" style={{ marginTop: 8 }}>
              可用构建 {builds.length} 个，将使用最新的 {builds[0].build}
            </div>
          )}
        </Card>
      )}

      {/* 第 4 步：规格 */}
      {step === 3 && (
        <Card title="选择实例规格">
          <p className="hint">按玩家人数和整合包大小挑内存。拿不准就选 2048 MB。</p>
          <div className="spec-grid">
            {SPECS.map((s) => (
              <button
                key={s.mb}
                className={"spec-card" + (spec === s.mb ? " on" : "")}
                onClick={() => setSpec(s.mb)}
              >
                <div className="spec-mem">{s.label}</div>
                <div className="spec-desc">{s.desc}</div>
              </button>
            ))}
          </div>
          <Field label="精确调节" wide={90} nowrap>
            <Slider value={spec} min={512} max={16384} step={512} suffix=" MB" onChange={setSpec} />
          </Field>
        </Card>
      )}

      {/* 第 5 步：确认 */}
      {step === 4 && core && (
        <Card title="确认信息并创建">
          <div className="confirm-list">
            <div className="confirm-row">
              <span className="confirm-k">服务端名称</span>
              <input
                className="input"
                value={name}
                placeholder={`${core.name}-${mcVersion}`}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <div className="confirm-row">
              <span className="confirm-k">核心</span>
              <span className="confirm-v">{core.name}</span>
            </div>
            <div className="confirm-row">
              <span className="confirm-k">类别</span>
              <span className="confirm-v">
                {core.kindText} · {core.ability}
              </span>
            </div>
            <div className="confirm-row">
              <span className="confirm-k">游戏版本</span>
              <span className="confirm-v">{mcVersion}</span>
            </div>
            <div className="confirm-row">
              <span className="confirm-k">内存</span>
              <span className="confirm-v">{spec} MB</span>
            </div>
            <div className="confirm-row">
              <span className="confirm-k">构建</span>
              <span className="confirm-v">{builds[0]?.build ?? "最新"}</span>
            </div>
          </div>
          <p className="hint small" style={{ marginTop: 10 }}>
            核心 jar 会在「确认并创建」时才下载，这里只做选择。
          </p>
          {progress && (
            <div className="hint small" style={{ marginTop: 8 }}>
              下载中 {progress.done}
              {progress.total > 0 ? ` / ${progress.total}` : ""} 字节
            </div>
          )}
        </Card>
      )}

      {/* 底部导航 */}
      <div className="wizard-foot">
        <Btn disabled={step === 0} onClick={() => setStep((s) => Math.max(0, s - 1))}>
          返回上一步
        </Btn>
        <div className="grow" />
        {step < 4 ? (
          <Btn variant="primary" disabled={!canNext} onClick={() => setStep((s) => s + 1)}>
            继续
          </Btn>
        ) : (
          <Btn variant="primary" disabled={busy} onClick={doCreate}>
            {busy ? "创建中…" : "确认并创建"}
          </Btn>
        )}
      </div>
    </div>
  );
}
