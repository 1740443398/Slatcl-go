import { useEffect, useState } from "react";
import { CommunityService } from "../../bindings/slatcl-go";
import { Btn, Card, Empty, Field, Ico, Spinner, toast } from "../ui";

/* ---------------------------------------------------------------------------
   新功能投票：对应 net 版 PageOtherLeft 的「新功能投票」项。

   net 版展示服务端 ideas 列表（按票数倒序），并能提交新想法。
   --------------------------------------------------------------------------- */

const CATEGORIES = ["界面", "功能", "联机", "开服", "下载", "插件", "其他"];

interface Idea {
  id: string;
  title: string;
  desc: string;
  category: string;
  votes: number;
  time: number;
}

export default function VotePage() {
  const [ideas, setIdeas] = useState<Idea[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState("");
  const [title, setTitle] = useState("");
  const [desc, setDesc] = useState("");
  const [category, setCategory] = useState("功能");
  const [qq, setQq] = useState("");
  const [busy, setBusy] = useState(false);

  const load = () => {
    setLoading(true);
    CommunityService.VoteList()
      .then((r) => {
        setIdeas((r?.ideas ?? []) as Idea[]);
        setErr("");
      })
      .catch((e) => setErr(String(e)))
      .finally(() => setLoading(false));
  };

  useEffect(load, []);

  const submit = async () => {
    if (!title.trim()) {
      toast("标题不能为空", "err");
      return;
    }
    setBusy(true);
    try {
      const r = await CommunityService.SubmitVote(title.trim(), desc.trim(), category, qq.trim());
      if (r?.ok) {
        toast("建议已提交", "ok");
        setTitle("");
        setDesc("");
        load();
      } else {
        toast(r?.message || "提交失败", "err");
      }
    } catch (e) {
      toast(String(e), "err");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="page-stack">
      <div className="page-head">
        <div className="page-head-text">
          <div className="page-title">新功能投票</div>
          <div className="page-note">想要什么功能？写在这里，大家投票决定先做哪个。</div>
        </div>
        <div className="grow" />
        <Btn small icon={<Ico name="refresh" />} onClick={load}>
          刷新
        </Btn>
      </div>

      <Card title="投票列表" extra={<span className="hint small">按票数倒序</span>}>
        {loading ? (
          <div className="row" style={{ padding: "26px 0", justifyContent: "center" }}>
            <Spinner />
            <span className="hint small">正在获取投票列表…</span>
          </div>
        ) : err ? (
          <Empty title="取不到数据" desc={err} action={<Btn onClick={load}>重试</Btn>} />
        ) : ideas.length === 0 ? (
          <Empty title="还没有建议" desc="在下面提交第一个想法吧。" />
        ) : (
          <div className="vote-list">
            {ideas.map((it) => (
              <div className="vote-row" key={it.id}>
                <span className="vote-count">
                  <b>{it.votes}</b>
                  <i>票</i>
                </span>
                <div className="vote-main">
                  <div className="vote-title">
                    {it.title}
                    {it.category && <span className="tag">{it.category}</span>}
                  </div>
                  {it.desc && <div className="vote-desc">{it.desc}</div>}
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Card title="提交新想法">
        <Field label="标题" wide={70} nowrap>
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={title}
            maxLength={80}
            spellCheck={false}
            placeholder="一句话说清你想要的功能"
            onChange={(e) => setTitle(e.target.value)}
          />
        </Field>
        <Field label="分类" wide={70} nowrap>
          <select className="select" value={category} onChange={(e) => setCategory(e.target.value)}>
            {CATEGORIES.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>
        </Field>
        <Field label="详细说明" wide={70} nowrap>
          <textarea
            className="input"
            style={{ flex: 1, minWidth: 0, minHeight: 90, resize: "vertical" }}
            value={desc}
            maxLength={1000}
            spellCheck={false}
            placeholder="这个功能能解决什么问题？"
            onChange={(e) => setDesc(e.target.value)}
          />
        </Field>
        <Field label="QQ 号" wide={70} nowrap hint="选填">
          <input
            className="input"
            style={{ width: 200, flex: "0 0 200px" }}
            value={qq}
            spellCheck={false}
            placeholder="用于反馈"
            onChange={(e) => setQq(e.target.value)}
          />
        </Field>
        <div className="row gap8" style={{ marginTop: 12 }}>
          <Btn variant="primary" onClick={submit} disabled={busy}>
            <Ico name="vote" size={13} />
            {busy ? "提交中…" : "提交建议"}
          </Btn>
        </div>
      </Card>
    </div>
  );
}
