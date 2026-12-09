export interface CompanyProfile {
  companyName: string | null;
  companyWorld: string | null;
  companyRank: number | null;
  companyGrandCompany: string | null;
  companyLeaderName: string | null;
  companyTotalMembers: number | null;
}
export interface Company extends CompanyProfile {
  companyId: string;
  alias: string;
}
export interface Item {
  itemId: number;
  name: string;
  quantity: number;
  npcUnitPriceGil: number | null;
  subtotalGil: number | null;
}
export interface VesselPart {
  position: "hull" | "stern" | "bow" | "bridge";
  itemId: number;
  name: string;
  condition: number | null;
  repairMaterials: number;
}
export interface Vessel {
  slot: number;
  name: string;
  nextCompletionTimestamp: number | null;
  parts?: VesselPart[] | null;
}
export interface Report extends CompanyProfile {
  companyId: string;
  date: string;
  generatedAt: string;
  trigger: "manual" | "completion";
  totalGil: number;
  items: Item[];
  submersibles: Vessel[] | null;
}
export interface Fleet {
  generatedAt: string;
  submersibles: Vessel[];
}
export interface TrendPoint {
  date: string;
  totalGil: number;
}
export type IncomeSummary = Pick<Report, "date" | "generatedAt" | "trigger" | "totalGil">;
export interface Dashboard {
  company: Company;
  latest: Report | null;
  today: string;
  now: string;
  month: string;
  months: string[];
  todayReport: Report | null;
  currentIncome: IncomeSummary | null;
  previousIncomeTotalGil: number | null;
  yesterdayTotalGil: number | null;
  fleet: Fleet | null;
  reports: Report[];
  trend: TrendPoint[];
}
export interface Credential {
  token: string;
}
export type NotificationKind = "income" | "return";

export interface RenderedNotification {
  title: string;
  body: string;
}

export interface NotificationTemplate extends RenderedNotification {
  enabled: boolean;
}

export interface NotificationSettings {
  income: NotificationTemplate;
  return: NotificationTemplate;
  mergeMinutes: number;
}

export interface NotificationReceipt {
  notification_id: string | null;
  deliveries: { channel: string; status: string }[];
  state: "processed" | "skipped" | "failed" | "unknown";
  message?: string;
}
