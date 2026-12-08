import { useEffect, useRef, useState, type FormEvent } from "react";
import ReactMarkdown from "react-markdown";
import remarkBreaks from "remark-breaks";
import remarkGfm from "remark-gfm";
import * as api from "@/api/subvoyage";
import { Panel } from "@/components/presentation";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import type { NotificationKind, NotificationReceipt, NotificationSettings, NotificationTemplate, RenderedNotification } from "@/types";

type Variable = readonly [name: string, label: string, bodyOnly?: true];
type TextField = keyof RenderedNotification;

const sharedVariables: Variable[] = [
  ["companyName", "部队名称"], ["companyId", "部队 ID"], ["companyWorld", "服务器"],
];
const variables: Record<NotificationKind, Variable[]> = {
  income: [...sharedVariables, ["date", "收益日期"], ["totalGil", "当日累计估值"], ["deltaGil", "较上次估值变化"], ["itemsSummary", "道具摘要", true]],
  return: [...sharedVariables, ["vesselCount", "返航艇数"], ["vesselList", "潜水艇列表", true],
    ["firstReturnAt", "最早预计返航"], ["lastReturnAt", "最晚预计返航"]],
};
const noticeKinds = ["income", "return"] as const;
const labels = { income: "收益上报", return: "潜水艇返航" };
const channelLabels: Record<string, string> = { web_internal: "站内通知", qqbot: "QQBot", email: "邮件", webhook: "Webhook", wechat: "微信" };
const deliveryLabels: Record<string, string> = { sent: "已送达", success: "已送达", failed: "投递失败", skipped: "已跳过", pending: "待投递" };

function DeliveryResult({ result }: { result: NotificationReceipt }) {
  const delivered = result.deliveries.some(delivery => ["sent", "success"].includes(delivery.status));
  return <Alert variant={result.state === "failed" || result.state === "unknown" ? "destructive" : "default"} role="status">
    <AlertTitle>{result.state === "processed" ? (delivered ? "平台已返回投递结果" : "测试通知未送达") : "测试通知结果"}</AlertTitle>
    <AlertDescription>
      {result.message && <p>{result.message}</p>}
      {result.deliveries.length > 0 && <ul>
        {result.deliveries.map((delivery, index) =>
          <li key={delivery.channel + index}>{channelLabels[delivery.channel] ?? "其他渠道"} · {deliveryLabels[delivery.status] ?? "状态未知"}</li>)}
      </ul>}
      {result.notification_id && <p>通知中心记录已生成。</p>}
    </AlertDescription>
  </Alert>;
}

function TemplateEditor({ kind, template, onChange, onRestore, mergeMinutes, onMerge, disabled }: {
  kind: NotificationKind;
  template: NotificationTemplate;
  onChange: (value: NotificationTemplate) => void;
  onRestore: () => void;
  mergeMinutes: string;
  onMerge: (value: string) => void;
  disabled: boolean;
}) {
  const [pending, setPending] = useState<"preview" | "test">();
  const [error, setError] = useState("");
  const [preview, setPreview] = useState<RenderedNotification>();
  const [result, setResult] = useState<NotificationReceipt>();
  const titleInput = useRef<HTMLInputElement>(null);
  const bodyInput = useRef<HTMLTextAreaElement>(null);
  const lastField = useRef<TextField>("body");
  const busy = disabled || pending !== undefined;
  const prefix = "subv-notice-" + kind;

  function clearFeedback() {
    setError("");
    setPreview(undefined);
    setResult(undefined);
  }

  function updateField(field: TextField, value: string) {
    clearFeedback();
    onChange({ ...template, [field]: value });
  }

  function insertVariable(name: string, bodyOnly?: true) {
    const field = bodyOnly ? "body" : lastField.current;
    const input = field === "title" ? titleInput.current : bodyInput.current;
    const text = template[field];
    const start = input?.selectionStart ?? text.length;
    const end = input?.selectionEnd ?? start;
    const token = "{{" + name + "}}";
    updateField(field, text.slice(0, start) + token + text.slice(end));
    requestAnimationFrame(() => {
      input?.focus();
      input?.setSelectionRange(start + token.length, start + token.length);
    });
  }

  async function inspect(action: "preview" | "test") {
    setPending(action);
    clearFeedback();
    try {
      if (action === "preview") {
        setPreview(await api.previewNotification(kind, template));
      } else {
        setResult(await api.testNotification(kind, template));
      }
    } catch (failure) {
      setError(api.errorText(failure, action === "preview" ? "生成通知预览失败。" : "测试通知请求失败，请查看通知中心确认投递结果。"));
    } finally {
      setPending(undefined);
    }
  }

  return <FieldGroup>
    <Field orientation="horizontal">
      <Switch id={prefix + "-enabled"} checked={template.enabled} disabled={disabled}
        onCheckedChange={enabled => onChange({ ...template, enabled })}/>
      <FieldLabel htmlFor={prefix + "-enabled"}>启用{labels[kind]}通知</FieldLabel>
    </Field>
    {kind === "return" && <Field>
      <FieldLabel htmlFor={prefix + "-window"}>合并等待时间（分钟）</FieldLabel>
      <Input id={prefix + "-window"} type="number" min={0} max={60} step={1} disabled={disabled}
        value={mergeMinutes} onChange={event => onMerge(event.target.value)}/>
      <FieldDescription>从同一部队最早的预计返航时间开始等待。填 0 时逐艘发送。</FieldDescription>
    </Field>}
    <Field>
      <FieldLabel htmlFor={prefix + "-title"}>通知标题</FieldLabel>
      <Input ref={titleInput} id={prefix + "-title"} value={template.title} maxLength={4000} disabled={busy}
        onFocus={() => { lastField.current = "title"; }} onChange={event => updateField("title", event.target.value)}/>
    </Field>
    <Field>
      <FieldLabel htmlFor={prefix + "-body"}>通知正文（Markdown）</FieldLabel>
      <Textarea ref={bodyInput} id={prefix + "-body"} rows={7} value={template.body} maxLength={4000} disabled={busy}
        onFocus={() => { lastField.current = "body"; }} onChange={event => updateField("body", event.target.value)}/>
      <FieldDescription>点击占位符插入最近编辑的位置。列表类占位符插入正文。</FieldDescription>
      <div className="subv-actions" aria-label="可用占位符">
        {variables[kind].map(([name, label, bodyOnly]) => <Button key={name} type="button" size="sm" variant="outline" disabled={busy}
          title={"{{" + name + "}}"} onClick={() => insertVariable(name, bodyOnly)}>{label}</Button>)}
      </div>
    </Field>
    <div className="subv-actions">
      <Button type="button" variant="outline" disabled={busy} onClick={() => void inspect("preview")}>
        {pending === "preview" ? "正在生成预览…" : "预览"}
      </Button>
      <Button type="button" variant="outline" disabled={busy} onClick={() => void inspect("test")}>
        {pending === "test" ? "正在发送…" : "发送测试通知"}
      </Button>
      <Button type="button" variant="ghost" disabled={busy} onClick={() => { clearFeedback(); onRestore(); }}>恢复默认模板</Button>
    </div>
    {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
    {result && <DeliveryResult result={result}/>}
    {preview && <section className="subv-notice-preview" aria-label="通知预览" aria-live="polite">
      <h4>{preview.title}</h4>
      <div className="subv-notice-markdown">
        <ReactMarkdown skipHtml remarkPlugins={[remarkGfm, remarkBreaks]} components={{
          a: ({ href, children }) => <a href={href} target="_blank" rel="noreferrer">{children}</a>,
          img: ({ alt }) => <span>{alt || "图片"}</span>,
          table: ({ children }) => <div className="subv:overflow-x-auto"><table>{children}</table></div>,
        }}>{preview.body}</ReactMarkdown>
      </div>
    </section>}
  </FieldGroup>;
}

export function NotificationSettingsPanel() {
  const [draft, setDraft] = useState<NotificationSettings>();
  const [defaults, setDefaults] = useState<NotificationSettings>();
  const [mergeMinutes, setMergeMinutes] = useState("");
  const [revision, setRevision] = useState(0);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    let current = true;
    void api.getNotificationSettings().then(({ settings, defaults }) => {
      if (!current) return;
      setDraft(settings);
      setDefaults(defaults);
      setMergeMinutes(String(settings.mergeMinutes));
    }, failure => {
      if (current) setError(api.errorText(failure, "加载通知设置失败。"));
    });
    return () => { current = false; };
  }, [revision]);

  async function save(event: FormEvent) {
    event.preventDefault();
    if (!draft || saving) return;
    setError("");
    setSaved(false);
    const minutes = Number(mergeMinutes);
    if (!mergeMinutes || !Number.isInteger(minutes) || minutes < 0 || minutes > 60) {
      setError("合并等待时间必须为 0–60 分钟的整数。");
      return;
    }
    setSaving(true);
    try {
      setDraft(await api.saveNotificationSettings({ ...draft, mergeMinutes: minutes }));
      setMergeMinutes(String(minutes));
      setSaved(true);
    } catch (failure) {
      setError(api.errorText(failure, "保存通知设置失败。"));
    } finally {
      setSaving(false);
    }
  }

  return <Panel title="通知配置" className="subv-settings-panel">
    <div className="subv-form">
      <p className="subv-muted">通知使用平台默认渠道。预览和测试使用当前模板草稿与示例数据，测试会真实投递。</p>
      {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
      {draft && defaults ? <form className="subv-form" onSubmit={save} noValidate>
        <Tabs defaultValue="income">
          <TabsList aria-label="通知类型">
            {noticeKinds.map(kind => <TabsTrigger key={kind} value={kind}>{labels[kind]}</TabsTrigger>)}
          </TabsList>
          {noticeKinds.map(kind => <TabsContent key={kind} value={kind} className="subv:pt-4">
            <TemplateEditor kind={kind} template={draft[kind]}
              onChange={value => { setDraft(previous => previous && { ...previous, [kind]: value }); setSaved(false); }}
              onRestore={() => { setDraft(previous => previous && { ...previous, [kind]: { ...defaults[kind], enabled: previous[kind].enabled } }); setSaved(false); }}
              mergeMinutes={mergeMinutes} onMerge={value => { setMergeMinutes(value); setSaved(false); }} disabled={saving}/>
          </TabsContent>)}
        </Tabs>
        <div className="subv-actions">
          <Button type="submit" disabled={saving}>{saving ? "正在保存…" : "保存通知设置"}</Button>
          {saved && <span role="status">通知设置已保存</span>}
        </div>
      </form> : error
        ? <Button size="sm" variant="outline" onClick={() => { setError(""); setRevision(value => value + 1); }}>重试</Button>
        : <Skeleton className="subv-detail-skeleton" aria-label="正在读取通知设置"/>}
    </div>
  </Panel>;
}
