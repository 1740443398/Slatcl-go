import { useState } from "react";
import { Btn, Card, Ico, toast } from "../ui";

/* ---------------------------------------------------------------------------
   更多 → 插件：对应 net 版 PageOtherPlugin。

   net 版这里有四块：插件列表、创建插件、插件广场、插件开发文档。
   真正的插件管理在顶栏「插件」页，这里是入口与概览。
   --------------------------------------------------------------------------- */

export default function OtherPluginPage({ onOpenPlugin }: { onOpenPlugin?: () => void }) {
  const [copied, setCopied] = useState("");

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
          <div className="page-title">插件</div>
          <div className="page-note">SLATCL 的插件体系：新建骨架、写脚本、装到服务端。</div>
        </div>
        <div className="grow" />
        <Btn small variant="primary" icon={<Ico name="plg_installed" />} onClick={onOpenPlugin}>
          打开插件管理
        </Btn>
      </div>

      <Card title="插件">
        <div className="hint small">
          插件装在服务端的 plugins 目录里，用 Java 编写，由启动器托管加载与权限。
          顶栏「插件」页可以逐个安装、启停与配置。
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={onOpenPlugin}>查看已安装</Btn>
          <Btn onClick={() => toast("插件骨架将在下一步生成到 plugins 目录", "info")}>新建插件骨架</Btn>
          <Btn onClick={() => toast("请到顶栏「插件 → 开服」选择服务端后打开插件目录", "info")}>
            打开插件目录
          </Btn>
          <Btn onClick={() => toast("重新扫描插件列表", "info")}>重新扫描</Btn>
        </div>
      </Card>

      <Card title="创建插件">
        <div className="hint small">
          新建插件骨架会在服务端 plugins 目录生成一个最小可编译的 Java 工程，
          包含主类、plugin.yml 与权限声明。
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={() => toast("插件骨架将在下一步生成到 plugins 目录", "info")}>新建插件骨架</Btn>
          <Btn onClick={() => toast("请到顶栏「插件 → 开服」选择服务端后打开插件目录", "info")}>
            打开插件目录
          </Btn>
        </div>
      </Card>

      <Card title="插件广场" extra={<span className="hint small">服务端托管的可下载插件</span>}>
        <div className="hint small">
          在顶栏「插件」页切换到「插件广场」即可搜索与安装。
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={onOpenPlugin}>前往插件广场</Btn>
          <Btn onClick={() => toast("发布插件需要上传到服务端审核", "info")}>怎么发布我的插件</Btn>
        </div>
      </Card>

      <Card title="插件开发文档">
        <div className="doc-table">
          <div className="doc-row">
            <span className="doc-k">插件描述文件</span>
            <span className="doc-v">plugin.yml，声明名称、版本、主类与依赖</span>
          </div>
          <div className="doc-row">
            <span className="doc-k">权限声明</span>
            <span className="doc-v">在 plugin.yml 里写 permissions，启动器会自动注入</span>
          </div>
          <div className="doc-row">
            <span className="doc-k">事件订阅</span>
            <span className="doc-v">实现服务端事件接口即可，插件宿主负责派发</span>
          </div>
          <div className="doc-row">
            <span className="doc-k">配置界面</span>
            <span className="doc-v">声明 config 段后，插件管理页会自动渲染配置项</span>
          </div>
        </div>
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn onClick={() => copy("plugin.yml", "yml")}>
            {copied === "yml" ? "已复制" : "复制 plugin.yml 模板"}
          </Btn>
          <Btn onClick={() => window.open("https://github.com/00ll00/SLATCL", "_blank")}>查看源码</Btn>
        </div>
      </Card>
    </div>
  );
}
