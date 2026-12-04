import { useState } from "react";
import { SettingsService } from "../../bindings/slatcl-go";
import type { SettingsInfo } from "../../bindings/slatcl-go/models";
import { Card, Ico, toast, useAsync } from "../ui";

/* ---------------------------------------------------------------------------
   帮助与关于：对齐 PCL 的 PageOtherHelp / PageOtherAbout。
   常见问题折叠 + 快捷键 + 版本鸣谢。
   --------------------------------------------------------------------------- */

interface QA {
  q: string;
  a: string;
}

const FAQS: QA[] = [
  {
    q: "启动游戏时提示找不到 Java 怎么办？",
    a: "到「设置 → Java」点「重新扫描」，程序会查注册表、PATH 与常见安装目录。若装在特殊位置，点「手动添加」选中 java.exe 即可。Minecraft 1.17 以上需要 Java 17。",
  },
  {
    q: "下载的模组装到哪里去了？",
    a: "在模组详情里用「安装到」选择目标版本，文件会放进该版本的独立 mods 目录，不会污染其它版本。没有可选目标时，请先到「游戏版本」装一个版本。",
  },
  {
    q: "窗口四周有一圈白边 / 深色模式下边是白的",
    a: "顶栏右侧的月亮按钮可切换深浅主题，窗口底色会跟着变。若仍残留，重开一次程序即可。",
  },
  {
    q: "种子地图为什么打不开 / 转不动？",
    a: "种子地图需要先用「游戏版本」装好对应版本以生成群系数据。打开后可按住地图拖动平移、滚轮缩放，右下角可复位中心点。",
  },
  {
    q: "皮肤编辑器怎么导入现成皮肤？",
    a: "点「文件 → 打开 PNG」选择一张 64×64 的皮肤贴图，左边选部位、中间放大画、右边调颜色，顶上的小人可以拖着转视角。改完保存成 PNG，放进版本的 skin 目录即可。",
  },
  {
    q: "为什么有的按钮点了没反应？",
    a: "个别功能需要本机具备对应条件：开服需要 Java，翻译需要在设置里填 GLM 的 API Key。若确实异常，可在「设置 → 关于」查看程序目录与配置文件位置。",
  },
];

const KEYS: { k: string; d: string }[] = [
  { k: "Esc", d: "关闭当前弹窗" },
  { k: "Enter", d: "确认搜索 / 输入框提交" },
  { k: "鼠标拖动", d: "种子地图平移、皮肤 3D 小人旋转" },
  { k: "鼠标滚轮", d: "种子地图缩放" },
];

export default function HelpPage() {
  const [open, setOpen] = useState<number | null>(0);
  const [query, setQuery] = useState("");
  const { data: info } = useAsync<SettingsInfo>(
    () => SettingsService.Info() as unknown as Promise<SettingsInfo>,
    [],
  );

  // 搜索帮助：问题与答案都参与匹配，空串时展示全部。
  const q = query.trim().toLowerCase();
  const filtered = q
    ? FAQS.map((item, i) => ({ item, i })).filter(
        ({ item }) => item.q.toLowerCase().includes(q) || item.a.toLowerCase().includes(q),
      )
    : FAQS.map((item, i) => ({ item, i }));

  return (
    <>
      <div className="page-head row">
        <div className="page-head-text">
          <div className="page-title">帮助与关于</div>
          <div className="page-note">常见问题、快捷键与版本信息。遇到问题先在这里找一找。</div>
        </div>
      </div>

      <div className="help-search">
        <Ico name="search" size={14} />
        <input
          className="input"
          placeholder="搜索帮助"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setOpen(null);
          }}
        />
        {query && (
          <button className="btn sm" title="清除搜索" onClick={() => setQuery("")}>
            清除
          </button>
        )}
      </div>

      <div className="two-col rows help-grid">
        <div className="col">
          <Card
            title="常见问题"
            extra={<span className="hint small">{q ? `找到 ${filtered.length} 条` : "点问题展开答案"}</span>}
            flush
          >
            <div className="faq-list">
              {filtered.length ? (
                filtered.map(({ item, i }) => {
                  const on = open === i;
                  return (
                    <div className={"faq" + (on ? " open" : "")} key={i}>
                      <div className="faq-q" onClick={() => setOpen(on ? null : i)}>
                        <Ico name="chevron" size={12} />
                        <span>{item.q}</span>
                      </div>
                      {on && <div className="faq-a">{item.a}</div>}
                    </div>
                  );
                })
              ) : (
                <div className="hint small" style={{ padding: "14px 16px" }}>
                  没有匹配的帮助条目，换个关键词试试。
                </div>
              )}
            </div>
          </Card>
        </div>

        <div className="col">
          <Card title="快捷键">
            <div className="keymap">
              {KEYS.map((x) => (
                <div className="keymap-row" key={x.k}>
                  <kbd>{x.k}</kbd>
                  <span>{x.d}</span>
                </div>
              ))}
            </div>
          </Card>

          <Card title="关于 SLATCL">
            <div className="scan-scope">
              <div><span className="scope-k">程序</span><span className="scope-v">SLATCL · Go 重写版</span></div>
              <div><span className="scope-k">配置文件</span><span className="scope-v">{info?.path || "读取中…"}</span></div>
              <div><span className="scope-k">程序目录</span><span className="scope-v">{info?.dir || "读取中…"}</span></div>
            </div>
            <div className="about-note">
              SLATCL 由社区爱好者维护，界面与交互参考 PCL2。单文件发布，不依赖 .NET 与 Java 运行库；
              启动游戏时才需要本机安装 Java。站点问题联系 QQ：1740443398。
            </div>
            <div className="row gap8" style={{ marginTop: 10 }}>
              <button
                className="btn"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText("QQ：1740443398");
                    toast("已复制联系方式", "ok");
                  } catch {
                    toast("QQ：1740443398", "info");
                  }
                }}
              >
                <Ico name="copy" size={12} /> 复制联系方式
              </button>
            </div>
          </Card>
        </div>
      </div>
    </>
  );
}
