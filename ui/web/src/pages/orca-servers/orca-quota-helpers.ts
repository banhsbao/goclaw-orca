export interface OrcaQuotaWindow {
  usedPercent: number;
  windowMinutes: number;
  resetsAt: number;
  resetDescription: string;
}

export interface OrcaRateLimit {
  provider: string;
  status: string;
  error: string | null;
  updatedAt: number;
  session?: OrcaQuotaWindow | null;
  weekly?: OrcaQuotaWindow | null;
  monthly?: OrcaQuotaWindow | null;
  fableWeekly?: OrcaQuotaWindow | null;
}

export type QuotaWindowKey = "session" | "weekly" | "monthly" | "fableWeekly";
export type QuotaLevel = "normal" | "warning" | "destructive";

export const QUOTA_WINDOW_KEYS: readonly QuotaWindowKey[] = ["session", "weekly", "monthly", "fableWeekly"];

export function quotaLevel(percent: number): QuotaLevel {
  if (percent >= 90) return "destructive";
  if (percent >= 70) return "warning";
  return "normal";
}

export function clampPercent(percent: number): number {
  if (!Number.isFinite(percent)) return 0;
  return Math.min(100, Math.max(0, percent));
}

export function buildQuotaWindows(limit: OrcaRateLimit): { key: QuotaWindowKey; window: OrcaQuotaWindow }[] {
  return QUOTA_WINDOW_KEYS.flatMap((key) => {
    const window = limit[key];
    return window ? [{ key, window }] : [];
  });
}
