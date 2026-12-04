import { useEffect, useState } from "react";
import { LabService } from "../../../bindings/slatcl-go";
import type { LabCatalog } from "../../../bindings/slatcl-go/models";
import type { BannerPattern, CommandKind, Dye, NBTSnippet } from "../../../bindings/slatcl-go/internal/lab/models";
import BannerPage from "./BannerPage";
import CommandPage from "./CommandPage";
import GradientPage from "./GradientPage";
import LauncherPage from "./LauncherPage";
import RecipePage from "./RecipePage";
import SeedMapPage from "./SeedMapPage";
import SkinPage from "./SkinPage";
import TranslatePage from "./TranslatePage";

/** 工具箱里的八个工具，全部已迁移到 Go 版。 */
export type LabToolId =
  | "gradient"
  | "command"
  | "recipe"
  | "banner"
  | "skin"
  | "seedmap"
  | "translate"
  | "launcher";

export default function LabPage({ tool }: { tool: LabToolId }) {
  const [kinds, setKinds] = useState<CommandKind[]>([]);
  const [snippets, setSnippets] = useState<NBTSnippet[]>([]);
  const [dyes, setDyes] = useState<Dye[]>([]);
  const [patterns, setPatterns] = useState<BannerPattern[]>([]);
  const [maxLayers, setMaxLayers] = useState(6);
  const [err, setErr] = useState("");

  // 目录内容是静态的，但仍从 Go 侧取，避免前端和算法各维护一份
  useEffect(() => {
    let dead = false;
    LabService.Catalog()
      .then((c: LabCatalog) => {
        if (dead) return;
        // 生成器把切片标成可空，这里统一收敛成空数组，页面里就不用到处判空
        setKinds(c.commandKinds ?? []);
        setSnippets(c.nbtSnippets ?? []);
        setDyes(c.dyes ?? []);
        setPatterns(c.patterns ?? []);
        setMaxLayers(c.maxBannerLayer || 6);
      })
      .catch((e) => {
        if (!dead) setErr(String(e));
      });
    return () => {
      dead = true;
    };
  }, []);

  if (err) {
    return <div className="note red">工具目录加载失败：{err}</div>;
  }

  switch (tool) {
    case "gradient":
      return <GradientPage />;
    case "command":
      if (kinds.length === 0) return <div className="hint">正在准备工具目录…</div>;
      return <CommandPage kinds={kinds} snippets={snippets} />;
    case "recipe":
      return <RecipePage />;
    case "banner":
      if (dyes.length === 0) return <div className="hint">正在准备工具目录…</div>;
      return <BannerPage dyes={dyes} patterns={patterns} maxLayers={maxLayers} />;
    case "skin":
      return <SkinPage />;
    case "seedmap":
      return <SeedMapPage />;
    case "translate":
      return <TranslatePage />;
    case "launcher":
      return <LauncherPage />;
    default:
      return null;
  }
}
