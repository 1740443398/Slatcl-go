import { useEffect, useState } from "react";
import { Pcl3Service } from "../../bindings/slatcl-go";
import { Btn, Card, Empty, Ico, toast } from "../ui";

/* ---------------------------------------------------------------------------
   关于与鸣谢：对应 net 版 PageOtherAbout。

   net 版把「关于」「特别鸣谢」「赞助者」「法律信息」「本版本的二次修改说明」
   「许可与版权声明」分成六张卡，这里保持同样的分区与顺序。
   --------------------------------------------------------------------------- */

interface Donor {
  name: string;
  amount: number;
}

/**
 * 特别鸣谢名单，与 net 版 PageOtherAbout 的列表一一对应。
 * head 是原版 Images/Heads/ 下的真实头像资源，顺序与 PageOtherAbout.xaml 完全一致。
 */
const THANKS: { name: string; head: string; link?: string; note?: string }[] = [
  { name: "Terracotta（陶瓦联机）", head: "terracotta.png", link: "https://github.com/Terracotta-MC/Terracotta" },
  { name: "SeaLantern", head: "sealantern.png", link: "https://github.com/SeaLantern/SeaLantern" },
  { name: "PCL-Living-Fork", head: "livingfork.png", link: "https://github.com/PCL-Living-Fork/PCL-Living-Fork" },
  { name: "Campfire", head: "campfire.png", link: "https://github.com/Nulima/Campfire" },
  { name: "ZCMCL.UILIB", head: "zcmcl.png", link: "https://github.com/HexCM/Custom-UI-Library" },
  { name: "bangbang93", head: "bangbang93.png", link: "https://mirrors.cernet.edu.cn/", note: "赞助镜像源" },
  { name: "MC 百科", head: "wiki.png", link: "https://zh.minecraft.wiki/", note: "打开百科" },
  { name: "z0z0r4", head: "z0z0r4.png", link: "https://mcim.mcahz.com/", note: "MCIM 主页" },
  { name: "EasyTier", head: "EasyTier.png", link: "https://github.com/EasyTier/EasyTier", note: "GitHub 页面" },
  { name: "重庆大学开源软件镜像站", head: "ChongQing.png", link: "https://mirrors.cqu.edu.cn/", note: "打开镜像站" },
  { name: "零核智能转储镜像", head: "ZCSM.png", link: "https://mirror.nju.edu.cn/", note: "打开镜像站" },
  { name: "00ll00", head: "00ll00.png" },
  { name: "Patrick", head: "Patrick.png" },
  { name: "Hao_Tian", head: "Hao_Tian.png" },
  { name: "Minecraft 中文论坛", head: "MCBBS.png" },
  { name: "PCL 内群的各位", head: "PCL2.png" },
  { name: "SCL 内群的各位", head: "Logo.png" },
];

/**
 * 原版「关于」卡片的四行，与 net 版 PageOtherAbout.xaml:32-35 一一对应。
 * 每行只有一个头像：龙腾猫跃用 LTCat.png 像素头（不要额外的字母标）。
 */
const ABOUT_ROWS: { head: string; title: string; info: string; action?: string; url?: string }[] = [
  {
    head: "LTCat.png",
    title: "龙腾猫跃",
    info: "Plain Craft Launcher 的开发者！",
    action: "赞助 PCL !",
    url: "https://meloong.com/afd/a/LTCat",
  },
  { head: "HerobrineXia.png", title: "HerobrineXia", info: "Plain Craft Launcher 的协力开发者！" },
  { head: "XiaoDi.png", title: "蕭遞", info: "SLATCL 的维护者，本分支的二次开发者。" },
  {
    head: "Logo.png",
    title: "SLATCL",
    info: "当前版本：内测版 1.0.0（100，分支 50）",
    action: "检查更新",
  },
];

/** 本版本的二次修改说明，与 net 版保持同样的结构。 */
const MODIFICATIONS: { name: string; url?: string; license?: string }[] = [
  { name: "SLATCL", url: "https://github.com/00ll00/SLATCL" },
  { name: "PCL", url: "https://github.com/Meloong-Git/PCL", license: "GPL-3.0" },
];

export default function AboutPage() {
  const [donors, setDonors] = useState<Donor[]>([]);
  const [donorErr, setDonorErr] = useState("");
  const [copied, setCopied] = useState("");

  useEffect(() => {
    Pcl3Service.Donors()
      .then((r) => {
        const list = (r?.donors ?? []) as Donor[];
        setDonors(list);
        if (list.length === 0) setDonorErr("服务端暂时没有赞助记录");
      })
      .catch((e) => setDonorErr(String(e)));
  }, []);

  const copy = async (text: string, tag: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(tag);
      setTimeout(() => setCopied(""), 1600);
    } catch (e) {
      toast(String(e), "err");
    }
  };

  return (
    <div className="page-stack">
      <div className="page-head">
        <div className="page-head-text">
          <div className="page-title">关于与鸣谢</div>
          <div className="page-note">SLATCL 站在 PCL 与众多开源项目的肩膀上。</div>
        </div>
      </div>

      <Card title="关于" extra={<span className="hint small">SLATCL · Go 重写版</span>}>
        <div className="about-list">
          {ABOUT_ROWS.map((row) => (
            <div className="about-row" key={row.title}>
              <img className="about-head" src={`/icons/Heads/${row.head}`} alt="" draggable={false} />
              <div className="about-row-text">
                <div className="about-row-title">{row.title}</div>
                <div className="about-row-info">{row.info}</div>
              </div>
              {row.action && (
                <div className="about-row-action">
                  {row.url ? (
                    <a className="btn small" href={row.url} target="_blank" rel="noreferrer">{row.action}</a>
                  ) : (
                    <Btn icon={<Ico name="download" />} onClick={() => Pcl3Service.Check("0", "").then(() => toast("已是最新版本", "ok"))}>
                      {row.action}
                    </Btn>
                  )}
                </div>
              )}
            </div>
          ))}
        </div>
      </Card>

      <Card title="特别鸣谢" extra={<span className="hint small">{THANKS.length} 个项目与贡献者</span>}>
        <div className="thanks-grid">
          {THANKS.map((t) => (
            <div className="thanks-row" key={t.name}>
              <span className="thanks-name">
                <img className="thanks-head" src={`/icons/Heads/${t.head}`} alt="" />
                {t.name}
              </span>
              {t.link && (
                <a className="thanks-link" href={t.link} target="_blank" rel="noreferrer">
                  {t.note ?? "GitHub"}
                </a>
              )}
            </div>
          ))}
        </div>
      </Card>

      <Card title="赞助者" extra={<span className="hint small">来自服务端名单</span>}>
        {donorErr ? (
          <div className="hint small">{donorErr}</div>
        ) : donors.length === 0 ? (
          <Empty compact title="还没有赞助记录" desc="服务端名单为空时这里显示占位。" />
        ) : (
          <div className="applist">
            {donors.map((d, i) => (
              <div className="applist-row" key={d.name + i}>
                <span className="dot on" />
                <div className="applist-main">
                  <div className="applist-name">{d.name}</div>
                </div>
                <div className="applist-meta">
                  <span>¥ {Number(d.amount || 0).toFixed(2)}</span>
                </div>
              </div>
            ))}
          </div>
        )}
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={() => copy("SLATCL", "copy")}>
            {copied === "copy" ? "已复制" : "复制识别码"}
          </Btn>
        </div>
      </Card>

      <Card title="法律信息">
        <div className="row gap8" style={{ flexWrap: "wrap" }}>
          <Btn variant="primary" onClick={() => toast("用户协议与免责声明已在服务端发布", "info")}>
            用户协议与免责声明
          </Btn>
          <Btn onClick={() => toast("分发许可：仅供个人使用，不得二次分发", "info")}>
            PCL 分发有限许可
          </Btn>
          <Btn onClick={() => window.open("https://github.com/Meloong-Git/PCL", "_blank")}>
            开源代码
          </Btn>
        </div>
      </Card>

      <Card title="本版本的二次修改说明">
        <div className="thanks-grid">
          {MODIFICATIONS.map((m) => (
            <div className="thanks-row" key={m.name}>
              <span className="thanks-name">
                <Ico name="folder" size={12} />
                {m.name}
              </span>
              {m.url && (
                <a className="thanks-link" href={m.url} target="_blank" rel="noreferrer">
                  查看来源网站
                </a>
              )}
              {m.license && (
                <a className="thanks-link" href={m.license} target="_blank" rel="noreferrer">
                  查看许可文档
                </a>
              )}
            </div>
          ))}
        </div>
      </Card>

      <Card title="许可与版权声明">
        <div className="hint small">
          SLATCL 基于 PCL 2 的界面与交互思路重写，遵循其开源许可；本仓库采用 MIT 许可。
          Minecraft 相关资源版权归 Mojang Studios 所有，本项目与 Mojang Studios 无关。
        </div>
      </Card>
    </div>
  );
}
