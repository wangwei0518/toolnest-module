import type { Company, Credential, Dashboard, NotificationKind, NotificationReceipt, NotificationSettings,
  NotificationTemplate, RenderedNotification, Report, TrendPoint } from "@/types";
import { getModuleApiClient } from "./client";

const base = "/modules/ff14-subvoyage-income";
export function companies() {
  return getModuleApiClient().get<Company[]>(base + "/companies");
}
export function dashboard(companyId: string, month: string) {
  const params = new URLSearchParams({ companyId, month });
  return getModuleApiClient().get<Dashboard>(base + "/dashboard?" + params);
}
export function report(companyId: string, date: string) {
  return getModuleApiClient().get<Report | null>(base + "/reports/" + date + "?" + new URLSearchParams({ companyId }));
}
export function deleteReport({ companyId, date, generatedAt }: Report) {
  const params = new URLSearchParams({ companyId, generatedAt });
  return getModuleApiClient().delete<void>(base + "/reports/" + date + "?" + params);
}
export function webhookStatus() {
  return getModuleApiClient().get<{ configured: boolean }>(base + "/webhook");
}
export function createWebhookToken() {
  return getModuleApiClient().post<Credential>(base + "/webhook/token");
}
export function rotateWebhookToken() {
  return getModuleApiClient().put<Credential>(base + "/webhook/token");
}
export function publicUrl() {
  return new URL(webBase() + "/public/reports", window.location.origin).toString();
}
export function iconUrl(id: number) {
  return webBase() + "/items/" + id + "/icon";
}
function webBase() {
  return (import.meta.env.VITE_API_BASE ?? "/api/v1").replace(/\/$/, "") + base;
}
export function errorText(error: unknown, fallback: string) {
  const value = error as { response?: { status?: number; data?: { message?: string } } } | null;
  if (value?.response?.status === 403) return "请使用平台管理员账号查看或配置潜航控制台。";
  return value?.response?.data?.message || fallback;
}

export function trend(companyId: string, from: string, to: string) {
  return getModuleApiClient().get<TrendPoint[]>(base + "/trend?" + new URLSearchParams({ companyId, from, to }));
}

const noticeSettingsPath = base + "/notification-settings";
export function getNotificationSettings() {
  return getModuleApiClient().get<{ settings: NotificationSettings; defaults: NotificationSettings }>(noticeSettingsPath);
}
export function saveNotificationSettings(settings: NotificationSettings) {
  return getModuleApiClient().put<NotificationSettings>(noticeSettingsPath, settings);
}
export function previewNotification(kind: NotificationKind, template: NotificationTemplate) {
  return getModuleApiClient().post<RenderedNotification>(noticeSettingsPath + "/preview", { kind, template });
}
export function testNotification(kind: NotificationKind, template: NotificationTemplate) {
  return getModuleApiClient().post<NotificationReceipt>(noticeSettingsPath + "/test", { kind, template });
}
