import { useState } from "react";
import { CommunityService } from "../../bindings/slatcl-go";
import { Btn, Card, Field, Ico, toast } from "../ui";

/* ---------------------------------------------------------------------------
   反馈：对应 net 版 PageOtherLeft 的「反馈」项。

   net 版走服务端 feedback 接口，字段有标题、内容、分类、QQ、联系方式，
   还会附带启动器版本、系统信息与日志。这里保持同样的字段。
   --------------------------------------------------------------------------- */

const CATEGORIES = ["崩溃", "界面", "下载", "联机", "开服", "插件", "其他"];

export default function FeedbackPage() {
  const [title, setTitle] = useState("");
  const [content, setContent] = useState("");
  const [category, setCategory] = useState("其他");
  const [qq, setQq] = useState("");
  const [contact, setContact] = useState("");
  const [withLog, setWithLog] = useState(true);
  const [busy, setBusy] = useState(false);
  const [submitted, setSubmitted] = useState("");
  const [err, setErr] = useState("");

  const submit = async () => {
    if (!title.trim()) {
      setErr("标题不能为空");
      return;
    }
    setBusy(true);
    setErr("");
    try {
      const r = await CommunityService.SubmitFeedback(
        title.trim(),
        content.trim(),
        category,
        qq.trim(),
        contact.trim(),
        "SLATCL-Go 1.0.0",
        navigator.userAgent,
        withLog ? "（未附带日志）" : "",
      );
      if (r?.ok) {
        setSubmitted(r.id || "");
        setTitle("");
        setContent("");
        toast("反馈已提交", "ok");
      } else {
        setErr(r?.message || "提交失败");
      }
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  };

  const track = async () => {
    if (!submitted) return;
    try {
      const r = await CommunityService.Track(submitted);
      toast(r?.item?.reply ? `已回复：${r.item.reply}` : "还在处理中", "info");
    } catch (e) {
      toast(String(e), "err");
    }
  };

  return (
    <div className="page-stack">
      <div className="page-head">
        <div className="page-head-text">
          <div className="page-title">反馈</div>
          <div className="page-note">遇到问题或想要改进？把细节说清楚，回复会回到你的联系方式。</div>
        </div>
      </div>

      <Card title="提交反馈">
        <Field label="标题" wide={70} nowrap>
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={title}
            maxLength={100}
            spellCheck={false}
            placeholder="一句话概括问题"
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
        <Field label="详细描述" wide={70} nowrap>
          <textarea
            className="input"
            style={{ flex: 1, minWidth: 0, minHeight: 120, resize: "vertical" }}
            value={content}
            maxLength={4000}
            spellCheck={false}
            placeholder="怎么复现的？期望是什么？实际发生了什么？"
            onChange={(e) => setContent(e.target.value)}
          />
        </Field>
        <Field label="QQ 号" wide={70} nowrap hint="留空则不留联系方式，只在站内查看">
          <input
            className="input"
            style={{ width: 200, flex: "0 0 200px" }}
            value={qq}
            spellCheck={false}
            placeholder="用于接收回复"
            onChange={(e) => setQq(e.target.value)}
          />
        </Field>
        <Field label="其他联系方式" wide={70} nowrap>
          <input
            className="input"
            style={{ flex: 1, minWidth: 0 }}
            value={contact}
            spellCheck={false}
            placeholder="邮箱 / Telegram 等"
            onChange={(e) => setContact(e.target.value)}
          />
        </Field>
        <label className="checkline">
          <input type="checkbox" checked={withLog} onChange={(e) => setWithLog(e.target.checked)} />
          附带启动日志（不含账号凭据）
        </label>
        {err && <div className="note red" style={{ marginTop: 10 }}>{err}</div>}
        <div className="row gap8" style={{ marginTop: 12, flexWrap: "wrap" }}>
          <Btn variant="primary" onClick={submit} disabled={busy}>
            <Ico name="feedback" size={13} />
            {busy ? "提交中…" : "提交"}
          </Btn>
          {submitted && (
            <Btn onClick={track}>查询处理进度（{submitted}）</Btn>
          )}
        </div>
      </Card>
    </div>
  );
}
