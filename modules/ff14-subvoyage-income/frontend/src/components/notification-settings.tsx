import { useEffect, useRef, useState, type FormEvent } from "react";
import { RiBracesLine, RiEyeLine, RiNotification3Line, RiSendPlaneLine } from "@remixicon/react";
import ReactMarkdown from "react-markdown";
import remarkBreaks from "remark-breaks";
import remarkGfm from "remark-gfm";
import * as api from "@/api/subvoyage";
import { Panel } from "@/components/presentation";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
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
  income: [ ["date", "收益日期"], ["totalGil", "当日累计估值"], ["deltaGil", "较上次估值变化"], ["itemsSummary", "道具摘要", true]],
  return: [ ["vesselCount", "返航艇数"], ["vesselList", "潜水艇列表", true],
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
  const [view, setView] = useState<"edit" | "preview">("edit");
  const [sending, setSending] = useState(false);
  const [testError, setTestError] = useState("");
  const [preview, setPreview] = useState<RenderedNotification>();
  const [previewResponse, setPreviewResponse] = useState<{ title: string; body: string; error: string }>();
  const [result, setResult] = useState<NotificationReceipt>();
  const titleInput = useRef<HTMLInputElement>(null);
  const bodyInput = useRef<HTMLTextAreaElement>(null);
  const lastField = useRef<TextField>("body");
  const variableTarget = useRef<HTMLInputElement | HTMLTextAreaElement | null>(null);
  const prefix = "subv-notice-" + kind;
  const { title, body } = template;
  const previewCurrent = previewResponse?.title === title && previewResponse.body === body;
  const previewError = previewCurrent ? previewResponse.error : "";

  useEffect(() => {
    let current = true;
    const timer = window.setTimeout(() => {
      void api.previewNotification(kind, { title, body, enabled: false }).then(message => {
        if (!current) return;
        setPreview(message);
        setPreviewResponse({ title, body, error: "" });
      }, failure => {
        if (current) setPreviewResponse({ title, body, error: api.errorText(failure, "生成通知预览失败。") });
      });
    }, 400);
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [kind, title, body]);

  function updateField(field: TextField, value: string) {
    onChange({ ...template, [field]: value });
  }

  function insertVariable(name: string, bodyOnly?: true) {
    const field = bodyOnly ? "body" : lastField.current;
    const input = field === "title" ? titleInput.current : bodyInput.current;
    const text = template[field];
    const start = input?.selectionStart ?? text.length;
    const end = input?.selectionEnd ?? start;
    const token = "{{" + name + "}}";
    const next = text.slice(0, start) + token + text.slice(end);
    if (next.length > 4000) return;
    variableTarget.current = input;
    updateField(field, next);
    requestAnimationFrame(() => input?.setSelectionRange(start + token.length, start + token.length));
  }

  async function sendTest() {
    if (sending) return;
    setSending(true);
    setTestError("");
    setResult(undefined);
    try {
      setResult(await api.testNotification(kind, template));
    } catch (failure) {
      setTestError(api.errorText(failure, "测试通知请求失败，请查看通知中心确认投递结果。"));
    } finally {
      setSending(false);
    }
  }

  const variableGroups = [
    { label: "通用变量", entries: sharedVariables },
    { label: labels[kind] + "变量", entries: variables[kind] },
  ];

  return <div className="subv-notice-workspace" data-view={view}>
    <div className="subv-notice-trigger">
      <Field orientation="horizontal">
        <Switch id={prefix + "-enabled"} checked={template.enabled} disabled={disabled}
          onCheckedChange={enabled => onChange({ ...template, enabled })}/>
        <FieldLabel htmlFor={prefix + "-enabled"}>启用{labels[kind]}通知</FieldLabel>
      </Field>
      {kind === "return" && <Field>
        <FieldLabel htmlFor={prefix + "-window"}>合并等待时间（分钟）</FieldLabel>
        <Input id={prefix + "-window"} type="number" min={0} max={60} step={1} disabled={disabled} className="subv:w-24"
          value={mergeMinutes} onChange={event => onMerge(event.target.value)}/>
        <FieldDescription>从同一部队最早的预计返航时间开始等待。填 0 时逐艘发送。</FieldDescription>
      </Field>}
    </div>

    <div className="subv-notice-view">
      <ButtonGroup aria-label="通知模板视图">
        <Button size="sm" type="button" variant={view === "edit" ? "secondary" : "outline"}
          aria-pressed={view === "edit"} aria-controls={prefix + "-editor"} onClick={() => setView("edit")}>编辑</Button>
        <Button size="sm" type="button" variant={view === "preview" ? "secondary" : "outline"}
          aria-pressed={view === "preview"} aria-controls={prefix + "-preview"} onClick={() => setView("preview")}>预览</Button>
      </ButtonGroup>
    </div>

    <div className="subv-notice-columns">
      <section className="subv-notice-editor" id={prefix + "-editor"} aria-labelledby={prefix + "-editor-label"}>
        <header className="subv-notice-section-heading">
          <h4 id={prefix + "-editor-label"}>通知模板</h4>
          <Button type="button" variant="ghost" size="sm" disabled={disabled} onClick={onRestore}>恢复默认模板</Button>
        </header>
        <FieldGroup className="subv:gap-4">
          <Field>
            <FieldLabel htmlFor={prefix + "-title"}>通知标题</FieldLabel>
            <Input ref={titleInput} id={prefix + "-title"} value={title} maxLength={4000} disabled={disabled}
              onFocus={() => { lastField.current = "title"; }} onChange={event => updateField("title", event.target.value)}/>
          </Field>
          <Field>
            <div className="subv-notice-section-heading">
              <FieldLabel htmlFor={prefix + "-body"}>通知正文（Markdown）</FieldLabel>
              <DropdownMenu>
                <DropdownMenuTrigger render={<Button type="button" variant="outline" size="sm" disabled={disabled}/>}>
                  <RiBracesLine data-icon="inline-start"/>插入变量
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="subv:w-max subv:min-w-44" finalFocus={() => {
                  const target = variableTarget.current;
                  variableTarget.current = null;
                  return target ?? true;
                }}>
                  {variableGroups.map(({ label, entries }) => <DropdownMenuGroup key={label} aria-label={label}>
                    <div className="subv:px-2 subv:py-1 subv:text-xs subv:font-medium subv:text-muted-foreground" aria-hidden="true">{label}</div>
                    {entries.map(([name, description, bodyOnly]) => <DropdownMenuItem key={name}
                      title={"{{" + name + "}}"} onClick={() => insertVariable(name, bodyOnly)}>
                      {description}
                    </DropdownMenuItem>)}
                  </DropdownMenuGroup>)}
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
            <Textarea ref={bodyInput} id={prefix + "-body"} rows={8} value={body} maxLength={4000} disabled={disabled}
              className="subv-notice-body" onFocus={() => { lastField.current = "body"; }}
              onChange={event => updateField("body", event.target.value)}/>
            <FieldDescription>变量插入最近编辑的位置，列表变量插入正文。</FieldDescription>
          </Field>
        </FieldGroup>
      </section>

      <section className="subv-notice-preview-pane" id={prefix + "-preview"} aria-labelledby={prefix + "-preview-label"}>
        <header className="subv-notice-section-heading">
          <h4 id={prefix + "-preview-label"}><RiEyeLine aria-hidden="true"/>通知预览</h4>
          <span className="subv-muted">示例数据 · 平台默认渠道</span>
        </header>
        {!previewCurrent && <p className="subv-muted" role="status">正在更新预览…</p>}
        {previewError && <Alert variant="destructive"><AlertDescription>{previewError}</AlertDescription></Alert>}
        {preview ? <article className="subv-notice-preview" aria-busy={!previewCurrent}>
          <div className="subv-notice-preview-source"><RiNotification3Line aria-hidden="true"/>潜航控制台</div>
          <h5>{preview.title}</h5>
          <div className="subv-notice-markdown">
            <ReactMarkdown skipHtml remarkPlugins={[remarkGfm, remarkBreaks]} components={{
              a: ({ href, children }) => <a href={href} target="_blank" rel="noreferrer">{children}</a>,
              img: ({ alt }) => <span>{alt || "图片"}</span>,
              table: ({ children }) => <div className="subv:overflow-x-auto"><table>{children}</table></div>,
            }}>{preview.body}</ReactMarkdown>
          </div>
        </article> : !previewError && <Skeleton className="subv-detail-skeleton" aria-hidden="true"/>}
        <div className="subv-notice-test">
          <span className="subv-muted">测试会按平台默认渠道真实投递。</span>
          <Button type="button" size="sm" variant="outline" disabled={disabled || sending || !previewCurrent || Boolean(previewError)}
            onClick={() => void sendTest()}>
            <RiSendPlaneLine data-icon="inline-start"/>{sending ? "正在发送…" : "发送测试通知"}
          </Button>
        </div>
        {testError && <Alert variant="destructive"><AlertDescription>{testError}</AlertDescription></Alert>}
        {result && <DeliveryResult result={result}/>}
      </section>
    </div>
  </div>;
}

export function NotificationSettingsPanel() {
  const [draft, setDraft] = useState<NotificationSettings>();
  const [defaults, setDefaults] = useState<NotificationSettings>();
  const [savedSettings, setSavedSettings] = useState<NotificationSettings>();
  const [kind, setKind] = useState<NotificationKind>("income");
  const [mergeMinutes, setMergeMinutes] = useState("");
  const [revision, setRevision] = useState(0);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const dirty = draft && savedSettings && (
    mergeMinutes !== String(savedSettings.mergeMinutes) ||
    noticeKinds.some(key => {
      const current = draft[key];
      const original = savedSettings[key];
      return current.title !== original.title || current.body !== original.body || current.enabled !== original.enabled;
    })
  );

  useEffect(() => {
    let current = true;
    void api.getNotificationSettings().then(({ settings, defaults }) => {
      if (!current) return;
      setDraft(settings);
      setSavedSettings(settings);
      setDefaults(defaults);
      setMergeMinutes(String(settings.mergeMinutes));
    }, failure => {
      if (current) setError(api.errorText(failure, "加载通知设置失败。"));
    });
    return () => { current = false; };
  }, [revision]);

  async function save(event: FormEvent) {
    event.preventDefault();
    if (!draft || !dirty || saving) return;
    setError("");
    setSaved(false);
    const minutes = Number(mergeMinutes);
    if (!mergeMinutes || !Number.isInteger(minutes) || minutes < 0 || minutes > 60) {
      setError("合并等待时间必须为 0–60 分钟的整数。");
      return;
    }
    setSaving(true);
    try {
      const settings = await api.saveNotificationSettings({ ...draft, mergeMinutes: minutes });
      setDraft(settings);
      setSavedSettings(settings);
      setMergeMinutes(String(settings.mergeMinutes));
      setSaved(true);
    } catch (failure) {
      setError(api.errorText(failure, "保存通知设置失败。"));
    } finally {
      setSaving(false);
    }
  }

  return <Panel title="通知配置" icon={RiNotification3Line} className="subv-notice-settings">
    <div className="subv-form">
      {draft && defaults ? <form className="subv-form" onSubmit={save} noValidate>
        <Tabs value={kind} onValueChange={value => { if (value === "income" || value === "return") setKind(value); }}>
          <TabsList aria-label="通知类型">
            {noticeKinds.map(key => <TabsTrigger key={key} value={key}
              aria-label={labels[key] + (draft[key].enabled ? "，已启用" : "，已关闭")}>
              {labels[key]}
              <span className="subv-notice-dot" data-enabled={draft[key].enabled} aria-hidden="true"/>
            </TabsTrigger>)}
          </TabsList>
          <TabsContent key={kind} value={kind} className="subv:min-w-0">
            <TemplateEditor kind={kind} template={draft[kind]}
              onChange={value => { setDraft(previous => previous && { ...previous, [kind]: value }); setSaved(false); }}
              onRestore={() => { setDraft(previous => previous && { ...previous, [kind]: { ...defaults[kind], enabled: previous[kind].enabled } }); setSaved(false); }}
              mergeMinutes={mergeMinutes} onMerge={value => { setMergeMinutes(value); setSaved(false); }} disabled={saving}/>
          </TabsContent>
        </Tabs>
        {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
        <div className="subv-notice-footer">
          <span className="subv-muted" role="status">{dirty ? "有未保存的更改" : saved ? "通知设置已保存" : ""}</span>
          <Button type="submit" disabled={saving || !dirty}>{saving ? "正在保存…" : "保存通知设置"}</Button>
        </div>
      </form> : error ? <>
        <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>
        <Button size="sm" variant="outline" onClick={() => { setError(""); setRevision(value => value + 1); }}>重试</Button>
      </>
        : <Skeleton className="subv-detail-skeleton" aria-label="正在读取通知设置"/>}
    </div>
  </Panel>;
}
