import { useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { SettingsService, TranslateService } from "../../../bindings/slatcl-go";
import type { PackPickResult, PickResult } from "../../../bindings/slatcl-go/models";
import { Card, Field, OutputBox, PageHead, Segmented } from "./shared";

/* ---------------------------------------------------------------------------
   模组翻译 = 整包汉化 Agent

   主模式：选整个模组（jar/zip）或资源目录，自动扫描所有 lang 文件，
   收集全部待译条目，带术语一致性批量送模型，输出完整汉化包。
   次要模式：只翻单个语言文件（适合快速改一条）。

   模型走 OpenAI 兼容端点，由用户在设置里配置，不再默认用智谱 Key。
   --------------------------------------------------------------------------- */

type Mode = "pack" | "single";

const MODES = [
  { value: "pack" as const, label: "整包汉化（推荐）" },
  { value: "single" as const, label: "单文件翻译" },
];

const LANGS = [
  { value: "zh_cn", label: "简体中文" },
  { value: "zh_tw", label: "繁体中文" },
  { value: "en_us", label: "英语" },
  { value: "ja_jp", label: "日语" },
  { value: "ko_kr", label: "韩语" },
];

const SCOPES = [
  { value: 0, label: "只翻空条目" },
  { value: 1, label: "全部重翻" },
];

export default function TranslatePage() {
  const [mode, setMode] = useState<Mode>("pack");

  // 单文件模式
  const [info, setInfo] = useState<PickResult | null>(null);
  const [scope, setScope] = useState(0);
  const [hasResult, setHasResult] = useState(false);

  // 整包模式
  const [pack, setPack] = useState<PackPickResult | null>(null);
  const [packBusy, setPackBusy] = useState(false);
  const [packOut, setPackOut] = useState("");

  const [lang, setLang] = useState("zh_cn");
  const [progress, setProgress] = useState({ done: 0, total: 0 });
  const [busy, setBusy] = useState(false);
  const [preview, setPreview] = useState("");
  const [note, setNote] = useState("待开始");
  const [err, setErr] = useState("");
  const [toast, setToast] = useState("");

  // 模型配置弹窗
  const [cfgOpen, setCfgOpen] = useState(false);
  const [endpoint, setEndpoint] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [model, setModel] = useState("");
  const [cfgReady, setCfgReady] = useState(false);
  const keyRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    SettingsService.All()
      .then((all) => {
        const a = all ?? {};
        setEndpoint(a.TranslateEndpoint ?? "");
        setApiKey(a.TranslateAPIKey ?? "");
        setModel(a.TranslateModel ?? "");
        setCfgReady(!!(a.TranslateAPIKey ?? ""));
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    const off = Events.On("toolkit:translate", (ev) => {
      const d = ev.data as { done: number; total: number } | null;
      if (d) setProgress({ done: d.done, total: d.total });
    });
    return () => off();
  }, []);

  useEffect(() => {
    if (!toast) return;
    const id = window.setTimeout(() => setToast(""), 2200);
    return () => window.clearTimeout(id);
  }, [toast]);

  useEffect(() => {
    if (cfgOpen) keyRef.current?.focus();
  }, [cfgOpen]);

  const saveCfg = async () => {
    const errs = [
      await SettingsService.Set("TranslateEndpoint", endpoint.trim()),
      await SettingsService.Set("TranslateAPIKey", apiKey.trim()),
      await SettingsService.Set("TranslateModel", model.trim()),
    ].filter(Boolean);
    if (errs.length > 0) { setErr(errs[0]); return; }
    setCfgReady(!!apiKey.trim());
    setCfgOpen(false);
    setToast("模型配置已保存");
  };

  /* ---- 整包模式 ---- */
  const pickPack = async (asDir: boolean) => {
    setErr("");
    const r = asDir
      ? await TranslateService.PickLangDir()
      : await TranslateService.PickPackForTranslate();
    if (!r.ok) {
      if (r.error && r.error !== "已取消") setErr(r.error);
      return;
    }
    setPack(r);
    setPackOut("");
    setNote(`已扫描 ${r.files?.length ?? 0} 个语言文件，共 ${r.total ?? 0} 条待译`);
    const rows = r.preview ?? [];
    setPreview(rows.map((e) => `${e.key} = ${e.text}`).join("\n"));
  };

  const startPack = async () => {
    if (!pack) { setErr("请先选择一个模组包或语言目录"); return; }
    if (!cfgReady) { setCfgOpen(true); setErr("请先配置模型 Key"); return; }
    setPackBusy(true);
    setErr("");
    setNote("整包汉化中…");
    setProgress({ done: 0, total: pack.total ?? 0 });
    try {
      const r = await TranslateService.TranslatePack({
        path: pack.path,
        code: lang,
        endpoint: endpoint.trim(),
        apiKey: apiKey.trim(),
        model: model.trim(),
      });
      if (!r.ok) { setErr(r.error || "整包汉化失败"); setNote("失败"); return; }
      setPackOut(r.outPath || "");
      setNote(`完成：更新 ${r.changed} 条，共 ${r.total} 条，输出 ${r.outPath}`);
      const rows = r.preview ?? [];
      setPreview(rows.map((e) => `${e.key} = ${e.text}`).join("\n"));
    } catch (e) {
      setErr(String(e));
      setNote("失败");
    } finally {
      setPackBusy(false);
    }
  };

  /* ---- 单文件模式 ---- */
  const pick = async () => {
    setErr("");
    const r = await TranslateService.Pick();
    if (!r.ok) {
      if (r.error && r.error !== "已取消") setErr(r.error);
      return;
    }
    setInfo(r);
    setHasResult(false);
    setProgress({ done: 0, total: 0 });
    setNote(`已载入 ${r.total} 条`);
    const rows = r.preview ?? [];
    setPreview(rows.map((e) => `${e.key} = ${e.text}`).join("\n") +
      (r.total > rows.length ? `\n…… 共 ${r.total} 条` : ""));
  };

  const startSingle = async () => {
    if (!info) { setErr("先选一个语言文件"); return; }
    setBusy(true);
    setErr("");
    setNote("正在翻译…");
    setProgress({ done: 0, total: 0 });
    try {
      const r = await TranslateService.Translate({
        path: info.path,
        code: lang,
        onlyMissing: scope === 0,
      });
      if (!r.ok) { setErr(r.error || "翻译失败"); setNote("失败"); return; }
      setHasResult(true);
      setNote(`完成，更新 ${r.changed} 条，共 ${r.total} 条`);
      const rows = r.preview ?? [];
      setPreview(rows.map((e) => `${e.key} = ${e.text}`).join("\n") +
        (r.total > rows.length ? `\n…… 共 ${r.total} 条` : ""));
    } catch (e) {
      setErr(String(e));
      setNote("失败");
    } finally {
      setBusy(false);
    }
  };

  const saveSingle = async () => {
    if (!info) return;
    const r = await TranslateService.SaveTarget({ path: info.path, code: lang, onlyMissing: false });
    if (r.ok) setToast("译文已保存");
    else if (r.error && r.error !== "已取消") setErr(r.error);
  };

  const running = mode === "pack" ? packBusy : busy;
  const pct = progress.total > 0 ? Math.round((progress.done / progress.total) * 100) : 0;

  return (
    <div>
      <PageHead
        title="模组翻译 · 整包汉化"
        note="整包模式会把整个模组里的所有语言文件一次性汉化，术语保持一致，输出完整汉化包；不再只翻单个文件。模型走 OpenAI 兼容端点，可配置更强的模型。"
      />

      <Card title="工作模式">
        <Field label="模式">
          <Segmented value={mode} options={MODES} onChange={setMode} />
        </Field>
        <Field label="目标语言">
          <Segmented value={lang} options={LANGS} onChange={setLang} />
        </Field>
      </Card>

      {mode === "pack" ? (
        <Card title="整包汉化 Agent" extra={<span className="hint small">扫描 → 术语一致翻译 → 输出完整包</span>}>
          <Field label="模组来源" nowrap>
            <input className="input" style={{ flex: 1, minWidth: 0 }} value={pack?.path ?? ""} readOnly placeholder="选择模组 jar/zip 或语言目录" spellCheck={false} />
            <button className="btn" onClick={() => pickPack(false)}>选择模组</button>
            <button className="btn" onClick={() => pickPack(true)}>选择目录</button>
          </Field>
          {pack && (
            <div className="hint small" style={{ marginTop: 4 }}>
              发现 {pack.files?.length ?? 0} 个语言文件 · {pack.total ?? 0} 条待译
            </div>
          )}
          <div className="row gap8" style={{ marginTop: 10, flexWrap: "wrap" }}>
            <button className="btn primary" onClick={startPack} disabled={packBusy || !pack}>
              {packBusy ? "汉化中…" : "开始整包汉化"}
            </button>
            <button className="btn sm" onClick={() => setCfgOpen(true)}>模型配置</button>
            <span className={"hint small" + (note.startsWith("完成") ? " ok" : "")}>{note}</span>
          </div>
          {packOut && <div className="hint small ok" style={{ marginTop: 8 }}>输出：{packOut}</div>}
        </Card>
      ) : (
        <Card title="选择文件">
          <Field label="语言文件" nowrap>
            <input className="input" style={{ flex: 1, minWidth: 0 }} value={info?.path ?? ""} readOnly placeholder="点右侧按钮选文件" spellCheck={false} />
            <button className="btn" onClick={pick}>选择文件</button>
          </Field>
          <Field label="翻译范围">
            <Segmented value={scope} options={SCOPES} onChange={setScope} />
            {info && <span className="hint small">空条目 {info.missing} 条</span>}
          </Field>
          <div className="row gap8" style={{ marginTop: 4, flexWrap: "wrap" }}>
            <button className="btn primary" onClick={startSingle} disabled={busy || !info}>
              {busy ? "翻译中…" : "开始翻译"}
            </button>
            <button className="btn" onClick={saveSingle} disabled={!hasResult || busy}>保存译文</button>
            <span className={"hint small" + (note.startsWith("完成") ? " ok" : "")}>{note}</span>
          </div>
        </Card>
      )}

      {running && (
        <div className="pbar" role="progressbar" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100}>
          <div className="pbar-fill" style={{ width: `${pct}%` }} />
          <span className="pbar-text">{progress.done} / {progress.total || "?"}</span>
        </div>
      )}

      <div className="hint small">
        {cfgReady ? "模型已配置。" : "尚未配置模型 Key，点「模型配置」填写 OpenAI 兼容端点与 Key。"}
        {" "}Key 只存在本机 Settings.json，不会上传到别处。
      </div>

      {err && <div className="note red" style={{ marginTop: 8 }}>{err}</div>}
      {toast && <div className="note green" style={{ marginTop: 8 }}>{toast}</div>}

      <Card title="预览">
        <OutputBox text={preview || "选好来源后这里会显示前 30 条原文"} height={220} />
      </Card>

      {cfgOpen && (
        <div className="modal-mask" onClick={() => setCfgOpen(false)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <div className="modal-title">模型配置（OpenAI 兼容）</div>
            <div className="modal-body">
              <Field label="接口地址">
                <input ref={keyRef} className="input" value={endpoint} placeholder="https://api.openai.com/v1/chat/completions" spellCheck={false} onChange={(e) => setEndpoint(e.target.value)} />
              </Field>
              <Field label="API Key">
                <input className="input" type="password" value={apiKey} placeholder="sk-..." spellCheck={false} onChange={(e) => setApiKey(e.target.value)} />
              </Field>
              <Field label="模型名">
                <input className="input" value={model} placeholder="gpt-4o-mini / deepseek-chat / ..." spellCheck={false} onChange={(e) => setModel(e.target.value)} />
              </Field>
              <div className="hint small">
                任何兼容 OpenAI chat/completions 协议的端点都可用。留空端点走官方地址，留空模型走 gpt-4o-mini。
              </div>
            </div>
            <div className="modal-foot">
              <button className="btn" onClick={() => setCfgOpen(false)}>取消</button>
              <button className="btn primary" onClick={saveCfg}>保存</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
